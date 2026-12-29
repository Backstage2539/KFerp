package customerportal

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	infra "orderapp/internal/infrastructure/postgres"
)

// Resolve scope from the parent record, including after successful arrangement
// so a retry can still look up the operation's idempotency key.
func (r Repository) ProcessingPlanningCustomerID(ctx context.Context, id int64) (int64, error) {
	var customer int64
	err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT customer_id FROM %s.processing_job_requests WHERE id=$1 AND dynamic_parent_id=0 AND dynamic_plan IS NOT NULL", r.schema), id).Scan(&customer)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, app.ErrWorkOrderTypeUnavailable
	}
	return customer, err
}

// Persist the customer's complete target and estimate. This must not create
// demands, supply links, stock holds, plans or production work orders.
func (r Repository) saveProcessingOrderTx(ctx context.Context, tx pgx.Tx, c app.CreateProcessingRequestCommand, hash string, prep preparedProcessingRequest, state dynamicState) (int64, error) {
	if c.PendingRequestID != 0 || !prep.Preview.ConfigurationValid || !prep.Preview.CanSubmit || len(prep.Resolved) == 0 {
		return 0, app.ErrWorkOrderTypeUnavailable
	}
	id, _, err := r.persistProcessingTx(ctx, tx, c, hash, prep, true)
	if err != nil {
		return 0, err
	}
	status := processingPendingStatus(state.Plan)
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET dynamic_plan=$2,status=$3,material_reservation_validated=false,roast_batch=$4 WHERE id=$1", r.schema), id, state, status, prep.Preview.RoastBatch)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_request_items SET status=$2 WHERE request_id=$1", r.schema), id, status)
	return id, err
}

// A fixed recipe or multi-output roast is one indivisible allocation. Keep
// original product/spec/recipe identities across rechecks. Available supply
// and the resulting operations are intentionally recomputed by production.
func newFixedOrder(cmd app.CreateProcessingRequestCommand, prep preparedProcessingRequest) (dynamicState, error) {
	view := prep.Preview
	if len(view.Items) == 0 || !view.ConfigurationValid {
		return dynamicState{}, app.ErrWorkOrderTypeUnavailable
	}
	p := app.ProcessingPlan{FixedBatch: true, TargetQty: 1, Unit: "批"}
	if len(view.Items) == 1 && prep.Roast == nil {
		p.TargetQty, p.Unit = view.Items[0].Qty, view.Items[0].InventoryUnit
	}
	p.PendingQty, p.SnapshotQty = p.TargetQty, p.TargetQty
	if view.MaterialsReady {
		p.ReadyQty = p.TargetQty
	}
	for _, m := range view.Materials {
		n := app.ProcessingPlanNode{Name: m.MaterialName, Unit: m.Unit, OwnerType: m.OwnerType, Required: float64(m.RequiredUnits), Available: float64(m.AvailableUnits), Shortage: float64(m.ShortageUnits)}
		if m.RequiredG > 0 {
			n.Unit = "kg"
			n.Required = float64(m.RequiredG) / 1000
			n.Available = float64(m.AvailableG-m.VirtualAvailableG) / 1000
			n.Shortage = float64(m.ShortageG) / 1000
		}
		n.Used = min(n.Required, n.Available)
		if u := m.Upstream; u != nil && u.OutputG > 0 {
			n.Operation = "前道加工"
			n.Produce = float64(u.OutputG) / 1000
			n.Shortage = 0
			p.Nodes = append(p.Nodes, n, app.ProcessingPlanNode{Depth: 1, Name: u.MaterialName, Unit: "kg", OwnerType: m.OwnerType, Required: float64(u.RequiredG) / 1000, Available: float64(u.AvailableG) / 1000, Used: float64(min(u.RequiredG, u.AvailableG)) / 1000, Shortage: float64(u.ShortageG) / 1000})
		} else {
			p.Nodes = append(p.Nodes, n)
		}
	}
	var lines []any
	for _, item := range prep.Resolved {
		lines = append(lines, []any{item.LineNo, item.ProductID, item.BomVersionID, item.Qty, item.MaterialSnapshot})
	}
	recipe, err := dynamicDigest(prep.Warehouse, prep.Identities, lines)
	cmd.ReplacesRequestID = 0 // The replacement has already been linked on order submission.
	return dynamicState{OrderOnly: true, Recipe: recipe, Input: cmd.ProcessingWorkOrderInput, Items: cmd.Items, Plan: p}, err
}

func (r Repository) checkFixedOrderTx(ctx context.Context, tx pgx.Tx, d *dynamicPreview, id int64, submit bool) error {
	prep, err := r.prepareProcessingRequestTx(ctx, tx, d.cmd, submit)
	if err != nil {
		return err
	}
	checked, err := newFixedOrder(d.cmd, prep)
	if err != nil {
		return err
	}
	if checked.Recipe != d.state.Recipe {
		return app.ProcessingQuantityError("原订单的配方、规格或目标仓已变化，请核对订单")
	}
	p := &checked.Plan
	p.Revision, err = dynamicDigest(id, d.state.Recipe, p, prep.Preview.PricingQuote, prep.SourcesByKey)
	if err != nil {
		return err
	}
	d.prepared = prep
	d.preview = prep.Preview
	d.preview.ProcessingPlan = p
	return nil
}

// Promote the original lines in place so multi-product references, billing
// and batch dependencies continue to refer to the original request.
func (r Repository) arrangeFixedOrderTx(ctx context.Context, tx pgx.Tx, c app.CreateProcessingRequestCommand, d *dynamicPreview) error {
	plan := d.preview.ProcessingPlan
	if !c.ProductionPlanning || !d.preview.CanSubmit || !d.preview.MaterialsReady || c.Qty != plan.TargetQty || c.PlanRevision == "" || c.PlanRevision != plan.Revision {
		return app.ProcessingQuantityError("请重新核料，固定配方须齐料后整单安排")
	}
	var no string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
 UPDATE %[1]s.processing_job_requests SET status='awaiting_schedule', material_reservation_validated=true,
 dynamic_plan=jsonb_build_object('actions',$3::jsonb)
 WHERE customer_id=$1 AND id=$2 AND status IN ('awaiting_schedule','awaiting_materials')
 AND NOT material_reservation_validated AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_production_demands WHERE request_id=$2)
 RETURNING request_no`, r.schema), c.CustomerID, c.PendingRequestID, d.state.Actions).Scan(&no)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrWorkOrderTypeUnavailable
	}
	if err != nil {
		return err
	}
	var ids []int64
	for _, item := range d.prepared.Preview.Items {
		var itemID int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`
 UPDATE %s.processing_job_request_items SET status='awaiting_schedule',operation_selection=$3,updated_at=now()
 WHERE request_id=$1 AND line_no=$2 AND product_id=$4 AND target_qty=$5 AND status IN ('awaiting_schedule','awaiting_materials')
 AND linked_work_order_id=0 AND production_plan_id=0 RETURNING id`, r.schema), c.PendingRequestID, item.LineNo, item.Operations, item.ProductID, item.Qty).Scan(&itemID)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.ErrWorkOrderTypeUnavailable
		}
		if err != nil {
			return err
		}
		ids = append(ids, itemID)
	}
	if err = r.refreshProcessingRequestQuoteTx(ctx, tx, c.CustomerID, c.PendingRequestID, d.prepared); err != nil {
		return err
	}
	if err = r.activateProcessingTx(ctx, tx, d.cmd, d.prepared, c.PendingRequestID, no, ids, c.CreatedBy); err != nil {
		return err
	}
	return infra.AuditInsertTx(ctx, tx, r.schema, c.CreatedBy, "processing_job_request", &c.PendingRequestID, "release_batch", nil, nil, nil, infra.AuditMeta{"customer_id": c.CustomerID, "source": "production_planning", "request_no": no, "assigned_qty": c.Qty, "unit": plan.Unit, "item_ids": ids})
}
