package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
)

// RoastBatchPlan is the frozen production graph approved with one processing request.
// Traditional roast plans allocate whole outputs. Recursive plans carry only
// the quantities to manufacture after applying the customer’s physical holds.
type RoastBatchPlan struct {
	Recursive        bool             `json:"recursive,omitempty"`
	RequestID        int64            `json:"request_id"`
	CustomerID       int64            `json:"customer_id"`
	InputG           int64            `json:"input_g"`
	Custom           bool             `json:"custom,omitempty"`
	RoastedG         int64            `json:"roasted_g"`
	RoastMaterialID  int64            `json:"roast_material_id"`
	RoastOperationID int64            `json:"roast_operation_id"`
	Nodes            []RoastBatchNode `json:"nodes"`
}

type RoastBatchNode struct {
	MaterialSnapshot json.RawMessage `json:"material_snapshot,omitempty"`
	RequestItemID    int64           `json:"request_item_id"`
	OutputType       string          `json:"output_type"`
	OutputID         int64           `json:"output_id"`
	BomVersionID     int64           `json:"bom_version_id"`
	BomSpecID        int64           `json:"bom_spec_id"`
	BomVariantID     int64           `json:"bom_variant_id"`
	Qty              float64         `json:"qty"`
	Unit             string          `json:"unit"`
	Fill             bool            `json:"fill"`
}

func (p RoastBatchPlan) checkSelection(selected map[int64]bool) error {
	if p.RequestID <= 0 || p.CustomerID <= 0 || len(p.Nodes) == 0 {
		return errors.New("客户加工单缺少已确认的加工方案")
	}
	if !p.Recursive && (p.InputG <= 0 || p.RoastedG <= 0 || p.RoastMaterialID <= 0 || p.RoastOperationID <= 0 || len(p.Nodes) < 2) {
		return errors.New("客户烘焙工单缺少已确认的加工方案")
	}
	for _, n := range p.Nodes {
		if !selected[n.RequestItemID] {
			return errors.New("同一客户烘焙工单的所有产出必须一起排产，请选中整单")
		}
		if n.OutputID <= 0 || n.BomVersionID <= 0 || n.Qty <= 0 {
			return errors.New("客户烘焙工单的加工规格或生产量不完整")
		}
	}
	return nil
}

// Each material task belongs to one request, even when the same bean appears
// in several requests or already exists as stock in the customer's warehouse.
type roastPlanItem struct {
	RoastBatchNode
	Recursive        bool
	RootID           int64
	Physical         []processingPhysicalHold
	RequestID        int64
	InputG           int64
	Custom           bool
	RoastOperationID int64
	Priority         int
}

func buildManufacturingExpansionTx(ctx context.Context, tx pgx.Tx, schema string, roots []app.ProductionPlanItem, newOrderPreview ...bool) (manufacturingExpansion, error) {
	ids := []int64{}
	byItem := map[int64]app.ProductionPlanItem{}
	for i := range roots {
		if roots[i].ID == 0 {
			roots[i].ID = -int64(i + 1)
		}
		if id := roots[i].ProcessingRequestItemID; id > 0 {
			ids = append(ids, id)
			byItem[id] = roots[i]
		}
	}
	if len(ids) == 0 {
		return buildStandardManufacturingExpansionTx(ctx, tx, schema, roots, newOrderPreview...)
	}
	has, err := schemaColumnExistsTx(ctx, tx, schema, "processing_job_requests", "roast_plan")
	if err != nil {
		return manufacturingExpansion{}, err
	}
	if !has {
		return buildStandardManufacturingExpansionTx(ctx, tx, schema, roots, newOrderPreview...)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.customer_id,r.roast_plan FROM %[1]s.processing_job_requests r WHERE r.roast_plan IS NOT NULL AND r.roast_plan<>'{}'::jsonb AND EXISTS(SELECT 1 FROM %[1]s.processing_job_request_items i WHERE i.request_id=r.id AND i.id=ANY($1::bigint[])) ORDER BY r.id`, schema), ids)
	if err != nil {
		return manufacturingExpansion{}, err
	}
	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (RoastBatchPlan, error) {
		var plan RoastBatchPlan
		var id, owner int64
		if err := row.Scan(&id, &owner, &plan); err != nil {
			return plan, err
		}
		if plan.RequestID != id || plan.CustomerID != owner {
			return plan, errors.New("烘焙工单的客户或单号与冻结方案不一致")
		}
		return plan, nil
	})
	if err != nil {
		return manufacturingExpansion{}, err
	}
	if len(plans) == 0 {
		return buildStandardManufacturingExpansionTx(ctx, tx, schema, roots, newOrderPreview...)
	}
	selected := map[int64]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	combined := map[int64]bool{}
	for _, p := range plans {
		if err = p.checkSelection(selected); err != nil {
			return manufacturingExpansion{}, err
		}
		for _, n := range p.Nodes {
			combined[n.RequestItemID] = true
		}
	}
	other := []app.ProductionPlanItem{}
	for _, r := range roots {
		if !combined[r.ProcessingRequestItemID] {
			other = append(other, r)
		}
	}
	e := manufacturingExpansion{Roots: map[string]app.ProductionPlanItem{}, Bases: map[string]manufacturingOutputBOMPlanBasis{}, Specs: map[string]int64{}, Owners: map[string]int64{}, Supplies: map[string][]pendingMaterialSupply{}}
	if len(other) > 0 {
		e, err = buildStandardManufacturingExpansionTx(ctx, tx, schema, other, newOrderPreview...)
		if err != nil {
			return e, err
		}
	}
	e.RoastItems = map[string]roastPlanItem{}
	for _, p := range plans {
		if p.Recursive {
			if err = e.addRecursiveProcessingTx(ctx, tx, schema, p, byItem); err != nil {
				return e, err
			}
			continue
		}
		if err = e.addRoastBatchTx(ctx, tx, schema, p, byItem); err != nil {
			return e, err
		}
	}
	return e, nil
}

// Read the version fixed by the customer request, including archived BOMs.
// Never walk today's default binding to decide which recipe to manufacture.
func roastMaterialBasisTx(ctx context.Context, tx pgx.Tx, schema string, n RoastBatchNode) (manufacturingOutputBOMPlanBasis, error) {
	b := manufacturingOutputBOMPlanBasis{OutputType: n.OutputType, OutputID: n.OutputID, VersionID: n.BomVersionID}
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.id,coalesce(v.version_no,''),m.name,coalesce(nullif(m.unit,''),'g'),v.output_qty,v.output_unit,pr.id,pr.name
 FROM %[1]s.production_bom_versions v JOIN %[1]s.production_boms b ON b.id=v.bom_id AND b.output_type='material'
 JOIN %[1]s.materials m ON b.output_material_id=m.id JOIN %[1]s.process_routes pr ON pr.id=v.process_route_id
 WHERE v.id=$1 AND m.id=$2`, schema), n.BomVersionID, n.OutputID).Scan(&b.BOMID, &b.VersionNo, &b.OutputName, &b.InventoryUnit, &b.OutputQty, &b.OutputUnit, &b.ProcessRouteID, &b.ProcessRouteName)
	if err != nil {
		return b, fmt.Errorf("读取客户工单半成品冻结配方失败: %w", err)
	}
	if b.InventoryUnit != n.Unit {
		return b, fmt.Errorf("%s 库存单位与冻结工单不一致", b.OutputName)
	}
	snap, err := buildMaterialSnapshotForBomVersionVariantTx(ctx, tx, schema, ProduceRunRow{Product: b.OutputName, ProductID: b.OutputID}, b.VersionID, 0, false)
	b.Snapshot = string(snap)
	return b, err
}

func (e *manufacturingExpansion) addRoastBatchTx(ctx context.Context, tx pgx.Tx, schema string, p RoastBatchPlan, byItem map[int64]app.ProductionPlanItem) error {
	keys := make([]string, len(p.Nodes))
	refs := map[string]domain.ManufacturingItemRef{}
	inputs := map[string][]materialConsumptionNeed{}
	var roastKey string
	for i, n := range p.Nodes {
		ref := domain.ManufacturingItemRef{Type: n.OutputType, ID: n.OutputID, BomSpecID: n.BomSpecID, BomVariantID: n.BomVariantID, Unit: n.Unit}
		id := ref.Key()
		if _, ok := refs[id]; ok {
			return errors.New("同一烘焙工单重复分配同一规格，请合并后再排产")
		}
		root := byItem[n.RequestItemID]
		if root.CustomerID != p.CustomerID {
			return errors.New("客户烘焙工单的货主与计划不一致")
		}
		row := roastPlanItem{RoastBatchNode: n, RequestID: p.RequestID, Priority: i + 1}
		var item app.ProductionPlanItem
		switch n.OutputType {
		case "product":
			if root.ProductID != n.OutputID || root.BomVersionID != n.BomVersionID || root.BomSpecID != n.BomSpecID || root.BomVariantID != n.BomVariantID || math.Abs(root.PlannedInventoryQty-n.Qty) > 0.000001 || root.InventoryUnit != n.Unit {
				return fmt.Errorf("%s 与客户确认的商品、规格、数量或单位不一致", root.ProductName)
			}
			item = root
			ref.Name = root.ProductName
			ref.Scope = fmt.Sprintf("root:%d", root.ID)
			e.Roots[ref.Key()] = item
			e.Specs[ref.Key()] = item.SpecG
		case "material":
			b, err := roastMaterialBasisTx(ctx, tx, schema, n)
			if err != nil {
				return err
			}
			item, err = insertManufacturingOutputProductionPlanItemTx(ctx, tx, schema, 0, b, n.Qty, []app.ProductionPlanItem{root})
			if err != nil {
				return err
			}
			ref.Name = b.OutputName
			ref.Scope = fmt.Sprintf("roast:%d", p.RequestID)
			b.FrozenProcessRouteSnapshot = item.ProcessSnapshotJSON
			e.Bases[ref.Key()] = b
			if n.OutputID == p.RoastMaterialID {
				roastKey = ref.Key()
				if item.PlannedOutputG != p.RoastedG {
					return fmt.Errorf("预计熟豆与冻结产量不符，请核对烘焙档位")
				}
				row.InputG = p.InputG
				row.Custom = p.Custom
				row.RoastOperationID = p.RoastOperationID
				item.PlannedG = p.InputG
			}
		default:
			return errors.New("不支持的烘焙产出类型")
		}
		k := ref.Key()
		keys[i] = k
		refs[id] = ref
		e.RoastItems[k] = row
		e.Owners[k] = p.CustomerID
		e.Plan.Nodes = append(e.Plan.Nodes, domain.ManufacturingPlanNode{Item: ref, RequiredQty: n.Qty, ShortageQty: n.Qty, Action: domain.ManufacturingSupplyManufacture, BOMVersionID: n.BomVersionID, TargetWarehouse: item.TargetWarehouse})
		needs, err := productionPlanItemConsumptionNeeds(item)
		if err != nil {
			return err
		}
		inputs[k] = needs
	}
	return e.connectRoastBatch(keys, roastKey, refs, inputs)
}

// Only the upstream batch fixed in this request can cover a downstream input.
// Raw green beans and packaging remain sourced through the PJ physical holds.
func (e *manufacturingExpansion) connectRoastBatch(keys []string, roastKey string, refs map[string]domain.ManufacturingItemRef, inputs map[string][]materialConsumptionNeed) error {
	if roastKey == "" {
		return errors.New("客户烘焙工单缺少共同的烘焙批次")
	}
	consumed := map[string]float64{}
	parents := map[string]string{}
	for _, k := range keys {
		for _, need := range inputs[k] {
			typ, id, _ := manufacturingNeedIdentity(need)
			spec, variant := manufacturingNeedBOMSpecIdentity(need)
			ref, ok := refs[manufacturingItemIdentityKey(typ, id, spec)]
			if !ok {
				continue
			}
			if variant > 0 && variant != ref.BomVariantID {
				return fmt.Errorf("%s 的半成品规格版本与冻结工单不一致", ref.Name)
			}
			g, n := manufacturingNeedCanonicalQuantities(need)
			qty := manufacturingQtyFromCanonical(g, n, ref.Unit)
			s := ref.Key()
			consumed[s] += qty
			if qty <= 0 || consumed[s]-e.RoastItems[s].Qty > 0.000001 {
				return fmt.Errorf("%s 分配量超出本批产量，请核对加工方案", ref.Name)
			}
			if parents[k] != "" && parents[k] != s {
				return errors.New("同一加工节点对应多个批次来源，请核对冻结配方")
			}
			parents[k] = s
			e.Plan.Edges = append(e.Plan.Edges, domain.ManufacturingSupplyEdge{ConsumerKey: k, SupplierKey: s, RequiredQty: qty, ShortageQty: qty})
		}
	}
	for _, k := range keys {
		for depth := 0; k != roastKey; depth++ {
			if depth >= len(keys) || parents[k] == "" {
				return errors.New("加工规格未关联到本次烘焙批次，请核对冻结配方")
			}
			k = parents[k]
		}
	}
	return nil
}

func persistRoastPlanItemsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, e manufacturingExpansion, items map[string]app.ProductionPlanItem, result []app.ProductionPlanItem) error {
	if len(e.RoastItems) == 0 {
		return nil
	}
	for k, n := range e.RoastItems {
		it := items[k]
		var snap map[string]json.RawMessage
		if err := json.Unmarshal([]byte(defaultJSONObject(it.SalesSpecSnapshotJSON)), &snap); err != nil {
			return err
		}
		if snap == nil {
			snap = map[string]json.RawMessage{}
		}
		set := func(key string, value any) { snap[key], _ = json.Marshal(value) }
		if n.Recursive {
			set("processing_recursive_request_id", n.RequestID)
			set("processing_upstream_reserved", true)
		} else {
			set("roast_request_id", n.RequestID)
			set("roast_priority", n.Priority)
			set("roast_fill", n.Fill)
		}
		if n.OutputType == "material" || n.Recursive && it.ProcessingRequestItemID == 0 {
			set("processing_consumer_request_item_id", n.RequestItemID)
			set("processing_graph_key", k)
		}
		if n.InputG > 0 {
			set("roast_input_g", n.InputG)
			if n.Custom {
				set("roast_custom", true)
			}
			set("roast_operation_id", n.RoastOperationID)
			it.PlannedG = n.InputG
		}
		raw, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		it.SalesSpecSnapshotJSON = string(raw)
		items[k] = it
		for i := range result {
			if result[i].ID == it.ID {
				result[i] = it
				break
			}
		}
		if planID == 0 {
			continue
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items SET sales_spec_snapshot_json=$2::jsonb,planned_g=$3 WHERE id=$1`, schema), it.ID, raw, it.PlannedG); err != nil {
			return err
		}
		if n.Recursive {
			if it.ProcessingRequestItemID == 0 {
				if err = linkRecursiveProcessingHoldsTx(ctx, tx, schema, it, n); err != nil {
					return err
				}
			}
		} else if n.OutputType == "material" {
			needs, err := productionPlanItemConsumptionNeeds(it)
			if err != nil {
				return err
			}
			for _, need := range needs {
				if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET production_plan_item_id=$1,updated_at=now() WHERE production_plan_id=$2 AND request_item_id=$3 AND component_type='material' AND material_id=$4 AND status='reserved'`, schema), it.ID, planID, n.RequestItemID, need.MaterialID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
