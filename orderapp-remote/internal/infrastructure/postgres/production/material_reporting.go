package production

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

func componentReportingOperation(p app.OperationCompletionPreview) bool {
	if p.MaterialConsumptionPolicy != "bom_start_v1" || p.PredecessorRequired || p.Execution.ReportingType == "incoming" || p.Execution.ReportingType == "piece" {
		return false
	}
	return strings.Contains(p.OperationName, "挂耳") || (isPackagingOperationName(p.OperationName) && app.OperationUnitFactor(p.OutputUnit) > 0)
}

type componentReportPlan struct {
	materials   []app.OperationMaterialUse
	weightG     float64
	allocations []packagingInputComponentRequest
	returns     []app.ComponentReturn
}

// Older weight-packaging clients send the physical weight only. Distribute that
// weight cumulatively in whole grams; new clients identify every issued lot.
func weightReportActuals(p app.OperationCompletionPreview, qty float64) ([]app.ComponentActual, error) {
	target := qty * app.OperationUnitFactor(p.InputUnit)
	available := 0.0
	for _, in := range p.StartedInputs {
		for _, c := range in.Components {
			if c.Unit == "g" {
				available += c.RemainingQty
			}
		}
	}
	if available <= 0 || target < 0 || math.Abs(target-math.Round(target)) > 1e-7 || target > available+1e-7 {
		return nil, fmt.Errorf("实际投入超过已领重量或精度无效，请核对用料")
	}
	var actuals []app.ComponentActual
	cumulative, assigned := 0.0, 0.0
	for _, in := range p.StartedInputs {
		for _, c := range in.Components {
			if c.RemainingQty <= 0 {
				continue
			}
			used := math.Round(c.RemainingQty * target / available)
			if c.Unit == "g" {
				cumulative += c.RemainingQty
				next := math.Round(cumulative * target / available)
				used = next - assigned
				assigned = next
			}
			actuals = append(actuals, app.ComponentActual{ID: c.ID, Qty: used})
		}
	}
	return actuals, nil
}

func planComponentReport(p app.OperationCompletionPreview, cmd app.JobCardActionCommand, finish bool) (componentReportPlan, error) {
	var plan componentReportPlan
	submitted := make(map[int64]float64, len(cmd.ComponentActuals))
	for _, row := range cmd.ComponentActuals {
		if _, dup := submitted[row.ID]; dup || row.ID <= 0 || row.Qty < 0 || math.IsNaN(row.Qty) || math.IsInf(row.Qty, 0) || row.Qty != math.Trunc(row.Qty) {
			return plan, fmt.Errorf("实际用料无效或批次重复")
		}
		submitted[row.ID] = row.Qty
	}
	for _, in := range p.StartedInputs {
		req := packagingInputComponentRequest{InputID: in.ID, ByLot: true, Components: map[string]float64{}}
		// Keep the legacy header in its original unit. Physical consumption
		// and cost always come from the individual lot allocations.
		var issuedWeight, usedWeight float64
		allUsed := true
		for _, c := range in.Components {
			if c.RemainingQty == 0 {
				continue
			}
			qty, ok := submitted[c.ID]
			if !ok {
				return plan, fmt.Errorf("请逐项确认%s的实际用量", c.Name)
			}
			delete(submitted, c.ID)
			if qty > c.RemainingQty {
				return plan, fmt.Errorf("%s 超过已领余额，请先补料", c.Name)
			}
			if qty > 0 {
				req.Components[strconv.FormatInt(c.ID, 10)] = qty
				// The ledger row is authoritative for quantity, lot and owner.
				// Preserve the original BOM identity for downstream audit readers.
				used := app.OperationMaterialUse{Key: c.Key, Name: c.Name, Warehouse: c.Warehouse, OwnerCustomerID: c.OwnerCustomerID, Unit: c.Unit, Qty: qty}
				for _, issued := range p.StartedMaterials {
					if issued.Key == c.Key && issued.Warehouse == c.Warehouse && issued.OwnerCustomerID == c.OwnerCustomerID {
						used = issued
						used.Qty = qty
						if factor := app.OperationUnitFactor(issued.Unit); c.Unit == "g" && factor > 0 {
							used.Qty = qty / factor
						}
						break
					}
				}
				plan.materials = append(plan.materials, used)
			}
			if c.Unit == "g" {
				issuedWeight += c.RemainingQty
				usedWeight += qty
			}
			left := c.RemainingQty - qty
			if left > 0 {
				allUsed = false
				if finish {
					plan.returns = append(plan.returns, app.ComponentReturn{ID: c.ID, Qty: left})
				}
			}
		}
		plan.weightG += usedWeight
		if finish || allUsed {
			req.InputQty = in.RemainingQty
		} else if issuedWeight > 0 {
			portion := in.RemainingQty * usedWeight / issuedWeight
			if app.OperationUnitFactor(in.Unit) == 0 {
				req.InputQty = math.Floor(portion)
			} else {
				req.InputQty = math.Round(portion*1e8) / 1e8
			}
		}
		if req.InputQty > 0 || len(req.Components) > 0 {
			plan.allocations = append(plan.allocations, req)
		}
	}
	if len(submitted) > 0 {
		return plan, fmt.Errorf("物料批次已变化，请刷新核对")
	}
	if cmd.ActualOutputQty > 0 && plan.weightG <= 0 {
		return plan, fmt.Errorf("有合格产出时须填写实际使用的原料重量")
	}
	if len(plan.returns) > 0 && !cmd.ReturnUnused {
		return plan, fmt.Errorf("请确认将未用余料退回在制仓")
	}
	return plan, nil
}

func (r Repository) postComponentReportTx(ctx context.Context, tx pgx.Tx, p app.OperationCompletionPreview, wo app.WorkOrderRow, cmd app.JobCardActionCommand, event int64, plan componentReportPlan) (float64, error) {
	cost := 0.0
	var err error
	if len(plan.allocations) > 0 {
		cost, err = r.allocatePackagingComponentsTx(ctx, tx, cmd.ID, event, plan.allocations)
		if err != nil {
			return 0, err
		}
	}
	if len(plan.returns) == 0 {
		return cost, nil
	}
	ids := make([]int64, 0, len(p.StartedInputs))
	for _, in := range p.StartedInputs {
		ids = append(ids, in.ID)
	}
	components, err := r.lockIssuedComponentsTx(ctx, tx, ids)
	if err != nil {
		return 0, err
	}
	remaining := map[int64]float64{}
	for _, row := range plan.returns {
		remaining[row.ID] = row.Qty
	}
	cmd.RemainderWarehouse = "wip"
	return cost, r.returnCompletionRemaindersTx(ctx, tx, p, wo, cmd, event, components, remaining)
}
