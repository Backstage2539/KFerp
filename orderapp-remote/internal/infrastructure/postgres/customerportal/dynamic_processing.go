package customerportal

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/application/sales"
	infra "orderapp/internal/infrastructure/postgres"
	prod "orderapp/internal/infrastructure/postgres/production"
)

type dynamicState struct {
	OrderOnly bool                               `json:"order_only,omitempty"`
	Items     []app.ProcessingRequestItemCommand `json:"items,omitempty"`
	Plan      app.ProcessingPlan                 `json:"plan"`
	Input     app.ProcessingWorkOrderInput       `json:"input"`
	Recipe    string                             `json:"recipe"`
	Actions   map[string]string                  `json:"actions,omitempty"`
}
type dynamicPreview struct {
	cmd          app.CreateProcessingRequestCommand
	state        dynamicState
	book         *dynamicBook
	run          *dynamicRun
	locked       *sales.ProcessingQuote
	preview      app.ProcessingRequestPreview
	prepared     preparedProcessingRequest
	parentItem   int64
	firstIsBatch bool
	replay       bool
}

func (r Repository) dynamicEnabledTx(ctx context.Context, tx pgx.Tx, customer int64) (bool, error) {
	// The catalogue is read in a read-only transaction. The submit path
	// separately locks the binding and verifies the complete priced revision.
	var id int64
	err := tx.QueryRow(ctx, fmt.Sprintf("SELECT coalesce((to_jsonb(p)->>'processing_price_template_id')::bigint,0) FROM %s.customer_portal_profiles p WHERE p.customer_id=$1", r.schema), customer).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || id == 0 {
		return false, err
	}
	var enabled bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.outsource_template_rules WHERE version_id=(
 SELECT v.id FROM %[1]s.outsource_template_versions v JOIN %[1]s.outsource_templates t ON t.id=v.template_id WHERE v.template_id=$1 AND t.active AND v.status='published' ORDER BY v.version_no DESC LIMIT 1) AND pricing_json->>'dynamic_processing'='true')`, r.schema), id).Scan(&enabled)
	return enabled, err
}
func dynamicDigest(v ...any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func (d *dynamicPreview) prepare(x *dynamicRun, locked *sales.ProcessingQuote) (preparedProcessingRequest, error) {
	b := d.book
	o := b.root.identity
	quote, err := sales.CalculateDynamicProcessingQuote(b.meta, b.rules, []sales.DynamicProcessingItem{x.item}, locked)
	if err != nil {
		return preparedProcessingRequest{}, app.ProcessingPricingConfigurationError{Reason: err.Error()}
	}
	q := x.item.Qty
	need := int64(math.Ceil(q*portalProcessingWeightUnitGrams(o.InventoryUnit) - 1e-8))
	row := app.ProcessingRequestItem{LineNo: 1, ProductID: o.ProductID, ParentProductID: o.ProductID, BomSpecID: o.BomSpecID, BomVariantID: o.BomVariantID, ProductName: o.ProductName, SpecName: o.SpecName, InventoryUnit: o.InventoryUnit, Qty: q, NeedG: need, TargetWarehouse: b.warehouse, BomVersionID: o.BomVersionID, BomVersionNo: o.BomVersionNo, BomSourceProductID: o.ProductID, MaterialSnapshot: string(b.root.raw), Operations: x.ops, Materials: x.materials, MaxProducibleQty: x.plan.ReadyQty}
	for _, op := range x.ops {
		row.OperationStepIDs = append(row.OperationStepIDs, op.StepID)
	}
	resolved := prod.CustomerProcessingResolvedItem{LineNo: 1, ProductID: o.ProductID, ParentProductID: o.ProductID, ProductName: o.ProductName, Qty: q, BomVersionID: o.BomVersionID, BomVersionNo: o.BomVersionNo, BomSourceProductID: o.ProductID, MaterialSnapshot: string(b.root.raw), Materials: x.needs, NeedG: need}
	preview := app.ProcessingRequestPreview{ConfigurationValid: true, CanSubmit: true, MaterialsReady: !x.short, Materials: x.materials, Items: []app.ProcessingRequestItem{row}, PricingQuote: &quote, ProcessingPlan: &x.plan}
	return preparedProcessingRequest{Preview: preview, PrivateProduct: true, TypeName: d.prepared.TypeName, Resolved: []prod.CustomerProcessingResolvedItem{resolved}, Identities: map[int]portalProcessingOutputIdentity{1: o}, SourcesByKey: b.sources, Warehouse: b.warehouse}, nil
}

func (r Repository) pendingDynamicTx(ctx context.Context, tx pgx.Tx, d *dynamicPreview, submit bool) error {
	c := d.cmd
	if !c.ManageBatches || c.CreatedByMiniUserID != 0 {
		return app.ErrWorkOrderTypeUnavailable
	}
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT r.dynamic_plan,r.pricing_quote,i.id,r.material_reservation_validated,r.note,coalesce(r.expected_completion_date::text,'')
 FROM %[1]s.processing_job_requests r JOIN %[1]s.processing_job_request_items i ON i.request_id=r.id AND i.line_no=1
 WHERE r.customer_id=$1 AND r.id=$2 AND r.dynamic_parent_id=0 AND r.dynamic_plan IS NOT NULL FOR UPDATE OF r,i`, r.schema), c.CustomerID, c.PendingRequestID).Scan(&d.state, &d.locked, &d.parentItem, &d.firstIsBatch, &d.cmd.Note, &d.cmd.ExpectedCompletionDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrWorkOrderTypeUnavailable
	}
	if err != nil {
		return err
	}
	if submit {
		if c.IdempotencyKey == "" {
			return app.ProcessingQuantityError("请刷新后重试")
		}
		hash, err := processingRequestHash(c)
		if err != nil {
			return err
		}
		if saved, ok := d.state.Actions[c.IdempotencyKey]; ok {
			if saved != hash {
				return app.ErrProcessingRequestIdempotency
			}
			d.replay = true
			return nil
		}
		if d.state.Actions == nil {
			d.state.Actions = map[string]string{}
		}
		d.state.Actions[c.IdempotencyKey] = hash
	}
	var ids []int64
	for _, batch := range d.state.Plan.Batches {
		ids = append(ids, batch.ID)
	}
	items, err := r.processingRequestItemRows(ctx, tx, c.CustomerID, ids)
	if err != nil {
		return err
	}
	if _, _, err = refreshDynamicProgress(c.PendingRequestID, &d.state.Plan, items); err != nil {
		return err
	}
	if d.state.Plan.PendingQty <= 0 || (d.locked == nil && !d.state.Plan.FixedBatch) {
		return app.ProcessingQuantityError("此申请已无待补数量，请刷新")
	}
	if d.state.OrderOnly && !(c.ProductionPlanning || c.ClosePending) {
		return app.ErrWorkOrderTypeUnavailable
	}
	d.cmd.ProcessingWorkOrderInput = d.state.Input
	if d.state.Plan.FixedBatch {
		d.cmd.Items = d.state.Items
		d.cmd.PricingRequestID = c.PendingRequestID
		return nil
	}
	d.cmd.Qty = d.state.Plan.PendingQty
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET status='released',returned_g=reserved_g,returned_units=reserved_units,updated_at=now()
 WHERE request_id=$1 AND request_item_id=$2 AND customer_id=$3 AND status='reserved' AND coalesce(work_order_id,0)=0`, r.schema), c.PendingRequestID, d.parentItem, c.CustomerID)
	return err
}

func (r Repository) dynamicPreviewTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand, submit bool) (*dynamicPreview, error) {
	d := &dynamicPreview{cmd: cmd}
	if cmd.PendingRequestID > 0 {
		if err := r.pendingDynamicTx(ctx, tx, d, submit); err != nil {
			return nil, err
		}
		if d.replay || cmd.ClosePending {
			return d, nil
		}
		if d.state.Plan.FixedBatch {
			return d, r.checkFixedOrderTx(ctx, tx, d, cmd.PendingRequestID, submit)
		}
	}
	c := d.cmd
	if !c.DynamicProcessing || len(c.Items) > 0 || c.StockSource != nil || c.RoastBatch != nil || c.ReplacesRequestID != 0 || c.ProductID <= 0 || c.BomSpecID <= 0 {
		return nil, app.ErrWorkOrderTypeUnavailable
	}
	p, err := r.processingWorkOrderTypeTx(ctx, tx, c.CustomerID, c.WorkOrderTypeID, c.TypeVersionID)
	if err != nil {
		return nil, err
	}
	if p.ProductID != c.ProductID || p.BomSpecID != c.BomSpecID || p.BomVariantID <= 0 {
		return nil, app.ErrWorkOrderTypeUnavailable
	}
	o, err := r.privateProcessingOutputTx(ctx, tx, c.CustomerID, p)
	if err != nil {
		return nil, err
	}
	b, err := r.loadDynamicBook(ctx, tx, c.CustomerID, o, submit)
	if err != nil {
		return nil, err
	}
	d.book = b
	d.prepared.TypeName = p.Name
	if d.locked != nil {
		b.meta.TemplateID = d.locked.TemplateID
		b.meta.TemplateVersionID = d.locked.TemplateVersionID
	} else {
		b.meta.TemplateID, err = r.processingTemplateIDTx(ctx, tx, c.CustomerID)
		if err != nil {
			return nil, err
		}
	}
	b.rules, err = r.loadProcessingRulesTx(ctx, tx, &b.meta, true)
	if err != nil {
		return nil, err
	}
	if !sales.DynamicProcessingEnabled(b.rules) {
		return nil, app.ProcessingQuantityError("计费模板已变化，请刷新商品后重新试算")
	}
	deps := map[string]any{}
	for k, v := range b.recipes {
		deps[k] = []any{v.identity, v.raw, v.ops}
	}
	identity, err := dynamicDigest(deps, b.warehouse)
	if err != nil {
		return nil, err
	}
	if d.locked != nil && d.state.Recipe != identity {
		return nil, app.ProcessingQuantityError("原申请配方或目标仓已变更，请核对后关闭剩余量并重新申请")
	}
	x, err := b.assess(c.Qty)
	if err != nil {
		return nil, err
	}
	if err = r.validatePrivateProductMaterialPricesTx(ctx, tx, x.materials, b.rules); err != nil {
		return nil, err
	}
	d.run = x
	d.prepared, err = d.prepare(x, d.locked)
	if err != nil {
		return nil, err
	}
	d.preview = d.prepared.Preview
	if d.locked != nil {
		x.plan.Batches = d.state.Plan.Batches
		x.plan.ClosedQty = d.state.Plan.ClosedQty
		d.preview.CanSubmit = x.plan.ReadyQty > 0
	}
	if c.FulfillmentOrder {
		// An ERP estimate is tied to the product, recipe and price version, not
		// to today's on-hand balance. Production checks its own stock revision.
		x.plan.PendingQty = c.Qty
		x.plan.Revision, err = dynamicDigest(c.CustomerID, c.WorkOrderTypeID, c.TypeVersionID, c.Qty, identity, b.meta, b.rules)
	} else {
		x.plan.Revision, err = dynamicDigest(c.CustomerID, cmd.PendingRequestID, c.WorkOrderTypeID, c.TypeVersionID, identity, x.plan, b.sources, d.preview.PricingQuote)
	}
	if err != nil {
		return nil, err
	}
	if d.locked == nil {
		d.state = dynamicState{OrderOnly: c.FulfillmentOrder, Plan: x.plan, Recipe: identity, Input: c.ProcessingWorkOrderInput}
		d.state.Input.PlanRevision = ""
		d.locked = d.preview.PricingQuote
	}
	return d, nil
}

func (r Repository) scheduleDynamicTx(ctx context.Context, tx pgx.Tx, d *dynamicPreview, parent int64, qty float64, hash, actor string) (int64, error) {
	c := d.cmd
	prep, x := d.prepared, d.run
	if parent != 0 {
		var err error
		c.IdempotencyKey, hash, c.Qty = "", "", qty
		x, err = d.book.compute(qty)
		if err != nil {
			return 0, err
		}
		if x.short {
			return 0, app.ProcessingQuantityError("物料不足，请重新试算")
		}
		prep, err = d.prepare(x, d.locked)
		if err != nil {
			return 0, err
		}
	}
	id, item, err := r.persistProcessingTx(ctx, tx, c, hash, prep, false)
	if err != nil {
		return 0, err
	}
	for i := range x.nodes {
		x.nodes[i].RequestItemID = item
	}
	plan := prod.RoastBatchPlan{Recursive: true, RequestID: id, CustomerID: c.CustomerID, Nodes: x.nodes}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET roast_plan=$2,dynamic_parent_id=$3 WHERE id=$1", r.schema), id, plan, parent)
	if err != nil {
		return 0, err
	}
	if err = prod.AutoPlanProcessingUpstreamTx(ctx, tx, r.schema, c.CustomerID, []int64{item}, actor); err != nil {
		return 0, err
	}
	d.state.Plan.Batches = append(d.state.Plan.Batches, app.ProcessingPlanBatch{ID: id, RequestNo: fmt.Sprintf("PJ-%010d", id), Qty: qty, Status: "awaiting_schedule"})
	return id, nil
}

func (r Repository) createDynamicTx(ctx context.Context, tx pgx.Tx, c app.CreateProcessingRequestCommand, hash string) (int64, error) {
	id := c.PendingRequestID
	actor := c.CreatedBy
	if actor == "" {
		actor = portalMiniActor(c.CreatedByMiniUserID)
	}
	d, err := r.dynamicPreviewTx(ctx, tx, c, true)
	if err != nil || d.replay {
		return id, err
	}
	state := &d.state
	p := &state.Plan
	action := "processing_plan"
	qty := 0.0
	if p.FixedBatch && !c.ClosePending {
		return id, r.arrangeFixedOrderTx(ctx, tx, c, d)
	}
	if c.ClosePending {
		if c.PlanRevision == "" || c.PlanRevision != p.Revision {
			return 0, app.ProcessingQuantityError("待补数量已变化，请刷新后重试")
		}
		p.ClosedQty += p.PendingQty
		p.PendingQty = 0
		action = "close_pending"
	} else {
		if c.PlanRevision == "" || c.PlanRevision != d.run.plan.Revision {
			return 0, app.ProcessingQuantityError("库存、配方或计费已变化，请重新试算")
		}
		if c.FulfillmentOrder {
			return r.saveProcessingOrderTx(ctx, tx, c, hash, d.prepared, d.state)
		}
		if id == 0 {
			qty = d.run.plan.ReadyQty
			if d.run.short {
				id, d.parentItem, err = r.persistProcessingTx(ctx, tx, d.cmd, hash, d.prepared, true)
				if err != nil {
					return 0, err
				}
			}
		} else {
			qty = c.Qty
			if err := validateProcessingQuantity(qty, p.Unit); err != nil {
				return 0, err
			}
			if qty > d.run.plan.ReadyQty {
				return 0, app.ProcessingQuantityError("本批次超过可生产量，请重新试算")
			}
			p.Nodes = d.run.plan.Nodes
			p.SnapshotQty = d.run.plan.TargetQty
			action = "release_batch"
		}
		if qty > 0 {
			batchID, err := r.scheduleDynamicTx(ctx, tx, d, id, qty, hash, actor)
			if err != nil {
				return 0, err
			}
			if id == 0 {
				id = batchID
			}
		}
		scale := processingQuantityScale(p.Unit)
		p.PendingQty = math.Round((d.cmd.Qty-qty)*scale) / scale
		p.ReadyQty = 0
		if p.PendingQty > 0 {
			// The child has consumed its share of the in-memory supply. Only hold
			// the remaining physical materials, never a predicted upstream output.
			left, err := d.book.assess(p.PendingQty)
			if err != nil {
				return 0, err
			}
			p.SnapshotQty = left.plan.TargetQty
			p.Nodes = left.plan.Nodes
			p.ReadyQty = left.plan.ReadyQty
			if !state.OrderOnly {
				if err = r.reserveProcessingItemTx(ctx, tx, c.CustomerID, id, d.parentItem, prod.CustomerProcessingResolvedItem{Materials: left.needs}, d.prepared); err != nil {
					return 0, err
				}
			}
		}
	}
	p.Revision, err = dynamicDigest(id, p.PendingQty, p.ClosedQty, p.Batches, state.Recipe)
	if err != nil {
		return 0, err
	}
	if d.parentItem > 0 && !d.firstIsBatch {
		status := processingPendingStatus(*p)
		if p.PendingQty == 0 {
			status = "planned"
			if len(p.Batches) == 0 {
				status = "cancelled"
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET material_reservation_validated=false,status=$2 WHERE id=$1", r.schema), id, status); err != nil {
			return 0, err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_request_items SET status=$2 WHERE request_id=$1", r.schema), id, status); err != nil {
			return 0, err
		}
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET dynamic_plan=$2 WHERE id=$1", r.schema), id, state); err != nil {
		return 0, err
	}
	var templateID int64
	if d.locked != nil {
		templateID = d.locked.TemplateVersionID
	}
	meta := infra.AuditMeta{"customer_id": c.CustomerID, "assigned_qty": qty, "pending_qty": p.PendingQty, "closed_qty": p.ClosedQty, "batches": p.Batches, "template_version_id": templateID, "request_no": fmt.Sprintf("PJ-%010d", id), "unit": p.Unit}
	if c.ProductionPlanning {
		meta["source"] = "production_planning"
	}
	err = infra.AuditInsertTx(ctx, tx, r.schema, actor, "processing_job_request", &id, action, nil, nil, nil, meta)
	return id, err
}

// A running batch counts at its assigned quantity. Once completed only the
// accepted receipts count. The same calculation governs reads, rechecks and
// writes so repeated refreshes cannot reopen the same shortfall twice.
func refreshDynamicProgress(id int64, p *app.ProcessingPlan, items map[int64][]app.ProcessingRequestItem) (float64, int, error) {
	committed, received, done := p.ClosedQty, 0.0, 0
	for i := range p.Batches {
		batch := &p.Batches[i]
		if len(items[batch.ID]) != 1 {
			return 0, 0, app.ProcessingQuantityError("生产批次与原申请不一致，请核对")
		}
		row := items[batch.ID][0]
		batch.Status = row.Status
		batch.ActualQty = row.ActualInboundQty
		received += row.ActualInboundQty
		switch row.Status {
		case "completed":
			committed += row.ActualInboundQty
			done++
		default:
			committed += batch.Qty
		}
	}
	scale := processingQuantityScale(p.Unit)
	pending := max(0, math.Round((p.TargetQty-committed)*scale)/scale)
	if pending != p.PendingQty {
		p.ReadyQty = 0
	}
	p.PendingQty = pending
	revision, err := dynamicDigest(id, p.TargetQty, pending, p.ClosedQty, p.Batches)
	p.Revision = revision
	return received, done, err
}

func (r Repository) hydrateDynamicBatches(ctx context.Context, customerID int64, rows []app.ProcessingRequest) error {
	var ids []int64
	for i := range rows {
		row := &rows[i]
		if row.ProcessingPlan == nil {
			continue
		}
		for j := range row.Items {
			row.Items[j].CanIncrease = false
		}
		for _, batch := range row.ProcessingPlan.Batches {
			if batch.ID != row.ID {
				ids = append(ids, batch.ID)
			}
		}
	}
	items, err := r.processingRequestItemRows(ctx, r.pool, customerID, ids)
	if err != nil {
		return err
	}
	for i := range rows {
		row := &rows[i]
		p := row.ProcessingPlan
		if p == nil {
			continue
		}
		items[row.ID] = row.Items
		actual, done, err := refreshDynamicProgress(row.ID, p, items)
		if err != nil {
			return err
		}
		row.ActualInboundQty = actual
		if len(p.Batches) == 1 && p.Batches[0].ID == row.ID && p.PendingQty == 0 {
			continue
		}
		row.RemainingReservableQty = 0
		switch {
		case p.PendingQty > 0:
			row.Status = processingPendingStatus(*p)
			if row.RoastBatch != nil {
				row.CanReplaceRoast = row.ReplacedByRequestID == 0
			}
		case len(p.Batches) == 0:
			row.Status = "cancelled"
			row.CanReplaceRoast = false
		case done == len(p.Batches):
			row.Status = "completed"
		case actual > 0:
			row.Status = "partially_completed"
		default:
			row.Status = "planned"
		}
		if row.Status != "completed" {
			row.CompletedAt = ""
		}
		for j := range row.Items {
			row.Items[j].ActualInboundQty = actual
			row.Items[j].Status = row.Status
		}
	}
	return nil
}

func processingPendingStatus(p app.ProcessingPlan) string {
	if p.ReadyQty >= p.PendingQty && p.PendingQty > 0 {
		return "awaiting_schedule"
	}
	return "awaiting_materials"
}
