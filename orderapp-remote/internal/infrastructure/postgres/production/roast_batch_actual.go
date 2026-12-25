package production

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	infra "orderapp/internal/infrastructure/postgres"
)

type roastShortfall struct {
	Name       string           `json:"name,omitempty"`
	Downstream []roastShortfall `json:"downstream,omitempty"`
	Required   int64            `json:"required"`
	Delivered  int64            `json:"delivered"`
	Unit       string           `json:"unit"`
	Planned    float64          `json:"planned"`
	Suggested  float64          `json:"suggested"`
	Minimum    int64            `json:"minimum"`
	OutputUnit string           `json:"output_unit"`
}

func ensureRoastBatchReadyTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, snapshot string) error {
	if !strings.Contains(snapshot, `"roast_request_id"`) {
		return nil
	}
	var short struct {
		Shortfall *roastShortfall `json:"roast_shortfall"`
	}
	if err := json.Unmarshal([]byte(snapshot), &short); err != nil {
		return err
	}
	if s := short.Shortfall; s != nil {
		return fmt.Errorf("本批前道只交付 %d %s，需要 %d %s，请在生产工单中核对少产差额", s.Delivered, s.Unit, s.Required, s.Unit)
	}
	var waiting bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.work_order_dependencies d JOIN %[1]s.work_orders upstream ON upstream.id=d.depends_on_work_order_id
 JOIN %[1]s.work_orders child ON child.id=d.work_order_id WHERE d.work_order_id=$1 AND
 (upstream.customer_id<>child.customer_id OR (upstream.sales_spec_snapshot_json->>'roast_request_id') IS DISTINCT FROM (child.sales_spec_snapshot_json->>'roast_request_id')
 OR d.delivered_g<d.required_g OR d.delivered_units<d.required_units))`, schema), workID).Scan(&waiting); err != nil {
		return err
	}
	if waiting {
		return fmt.Errorf("本次烘焙批次尚未备齐，不能使用往期库存代替")
	}
	return nil
}

// The shared PJ row serializes sibling receipts. Read measured receipts rather
// than incrementing totals, so retries and split completions cannot double count.
func refreshRoastActualsTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, closed bool) error {
	var batch, owner int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce((to_jsonb(w)->'sales_spec_snapshot_json'->>'roast_request_id')::bigint,0),coalesce((to_jsonb(w)->>'customer_id')::bigint,0) FROM %s.work_orders w WHERE id=$1`, schema), workID).Scan(&batch, &owner); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	if batch <= 0 {
		return nil
	}
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.processing_job_requests WHERE id=$1 AND customer_id=$2 FOR UPDATE`, schema), batch, owner).Scan(&batch); err != nil {
		return err
	}
	if closed {
		if err := recordRoastShortfallsTx(ctx, tx, schema, workID, batch, owner); err != nil {
			return err
		}
	}
	var actual int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`WITH roast AS (
 SELECT id,status FROM %[1]s.work_orders WHERE sales_spec_snapshot_json->>'roast_request_id'=$1::bigint::text AND customer_id=$2 AND sales_spec_snapshot_json?'roast_input_g'
 ),actual AS (
 SELECT sum(finished_g)::bigint AS grams FROM %[1]s.production_material_receipts m JOIN roast ON roast.id=m.work_order_id
 ),used AS (
 SELECT coalesce(sum(r.consumed_g),0)::bigint grams,coalesce(bool_and(w.status IN ('completed','cancelled','stopped')),false) done
 FROM %[1]s.work_order_dependencies d JOIN roast ON roast.id=d.depends_on_work_order_id
 JOIN %[1]s.work_orders w ON w.id=d.work_order_id AND w.customer_id=$2
 LEFT JOIN %[1]s.work_order_material_reservations r ON r.work_order_id=w.id AND r.component_type='material' AND r.component_id=d.component_id
 WHERE d.component_type='material'
 )
 UPDATE %[1]s.processing_job_requests p SET roast_batch=coalesce(p.roast_batch,'{}'::jsonb)||jsonb_build_object('actual_output_g',actual.grams,
 'actual_remaining_g',CASE WHEN used.done AND NOT EXISTS(SELECT 1 FROM roast WHERE status NOT IN ('completed','stopped')) THEN greatest(0,actual.grams-used.grams) END)
 FROM actual,used WHERE p.id=$1 AND p.customer_id=$2 AND actual.grams IS NOT NULL RETURNING actual.grams`, schema), batch, owner).Scan(&actual)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err == nil && closed && actual > 0 {
		return refreshRoastFillTx(ctx, tx, schema, batch, actual)
	}
	return err
}

func recordRoastShortfallsTx(ctx context.Context, tx pgx.Tx, schema string, workID, batch, owner int64) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT w.id,w.planned_inventory_qty::float8,w.inventory_unit,
 CASE WHEN d.required_units>0 THEN d.required_units ELSE d.required_g END,CASE WHEN d.required_units>0 THEN d.delivered_units ELSE d.delivered_g END,
 CASE WHEN d.required_units>0 THEN '袋' ELSE 'g' END,
 coalesce((SELECT min((v->>'minimum_qty')::bigint) FROM jsonb_array_elements(i.processing_minimums_json) v),0)
 FROM %[1]s.work_order_dependencies d JOIN %[1]s.work_orders w ON w.id=d.work_order_id
 JOIN %[1]s.production_plan_items i ON i.id=w.production_plan_item_id
 WHERE d.depends_on_work_order_id=$1 AND w.sales_spec_snapshot_json->>'roast_request_id'=$2::bigint::text AND w.customer_id=$3 AND w.status='released'
 AND (d.required_g>d.delivered_g OR d.required_units>d.delivered_units) ORDER BY w.id FOR UPDATE OF w`, schema), workID, batch, owner)
	if err != nil {
		return err
	}
	type affected struct {
		id int64
		s  roastShortfall
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (affected, error) {
		var a affected
		s := &a.s
		err := row.Scan(&a.id, &s.Planned, &s.OutputUnit, &s.Required, &s.Delivered, &s.Unit, &s.Minimum)
		return a, err
	})
	if err != nil {
		return err
	}
	for _, a := range list {
		s := a.s
		f := math.Max(1, productionWeightUnitGrams(s.OutputUnit))
		s.Suggested = math.Floor(s.Planned*f*float64(s.Delivered)/float64(s.Required)+1e-8) / f
		if s.Downstream, err = projectRoastDownstreamTx(ctx, tx, schema, a.id, s, 0); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json||jsonb_build_object('roast_shortfall',$2::jsonb) WHERE id=$1`, schema), a.id, s); err != nil {
			return err
		}
	}
	return nil
}

// Show subsequent effects before confirming a cut. A later node is not
// actually resized until its own measured upstream receipt is available.
func projectRoastDownstreamTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, source roastShortfall, depth int) ([]roastShortfall, error) {
	if depth > 16 {
		return nil, fmt.Errorf("烘焙工单的生产依赖异常")
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT w.id,coalesce(to_jsonb(w)->>'output_name',to_jsonb(w)->>'product_name',''),w.planned_inventory_qty::float8,w.inventory_unit,
 CASE WHEN d.required_units>0 THEN d.required_units ELSE d.required_g END,
 coalesce((SELECT min((v->>'minimum_qty')::bigint) FROM jsonb_array_elements(i.processing_minimums_json) v),0)
 FROM %[1]s.work_order_dependencies d JOIN %[1]s.work_orders w ON w.id=d.work_order_id
 JOIN %[1]s.production_plan_items i ON i.id=w.production_plan_item_id
 WHERE d.depends_on_work_order_id=$1 AND w.status='released' AND w.sales_spec_snapshot_json?'roast_request_id'
 ORDER BY (w.sales_spec_snapshot_json->>'roast_priority')::bigint,w.id`, schema), workID)
	if err != nil {
		return nil, err
	}
	type child struct {
		id int64
		s  roastShortfall
	}
	children, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (child, error) {
		var c child
		err := row.Scan(&c.id, &c.s.Name, &c.s.Planned, &c.s.OutputUnit, &c.s.Required, &c.s.Minimum)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	remaining := int64(math.Round(source.Suggested * math.Max(1, productionWeightUnitGrams(source.OutputUnit))))
	var out []roastShortfall
	for _, c := range children {
		s := c.s
		s.Delivered = min(s.Required, remaining)
		remaining -= s.Delivered
		if s.Required <= s.Delivered {
			continue
		}
		f := math.Max(1, productionWeightUnitGrams(s.OutputUnit))
		s.Suggested = math.Floor(s.Planned*f*float64(s.Delivered)/float64(s.Required)+1e-8) / f
		out = append(out, s)
		rest, err := projectRoastDownstreamTx(ctx, tx, schema, c.id, s, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, rest...)
	}
	return out, nil
}

func (r Repository) ConfirmRoastShortfall(ctx context.Context, c app.ConfirmRoastShortfallCommand) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = LockProcessingWorkOrderTx(ctx, tx, r.schema, c.ID); err != nil {
		return err
	}
	var s roastShortfall
	var planItemID, requestItemID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT production_plan_item_id,processing_request_item_id,sales_spec_snapshot_json->'roast_shortfall'
 FROM %s.work_orders WHERE id=$1 AND status='released' AND running_item_id=0 AND sales_spec_snapshot_json?'roast_request_id' AND sales_spec_snapshot_json?'roast_shortfall'`, r.schema), c.ID).Scan(&planItemID, &requestItemID, &s)
	if err == pgx.ErrNoRows {
		return fmt.Errorf("当前工单已开工或差额已处理，请刷新")
	}
	if err != nil {
		return err
	}
	if c.Suggested != s.Suggested || s.Suggested <= 0 || s.Suggested >= s.Planned || strings.TrimSpace(c.Note) == "" {
		return fmt.Errorf("实际数量已变化，请重新核对差额并填写调整原因")
	}
	downstream, err := projectRoastDownstreamTx(ctx, tx, r.schema, c.ID, s, 0)
	if err != nil {
		return err
	}
	for _, line := range append(downstream, s) {
		if line.Suggested <= 0 || line.Suggested < float64(line.Minimum) {
			return fmt.Errorf("%s 本批最多生产 %g %s，低于最低生产量 %d %s，请先调整下游工单", line.Name, line.Suggested, line.OutputUnit, line.Minimum, line.OutputUnit)
		}
	}
	if err = resizeProcessingPlanTx(ctx, tx, r.schema, planItemID, c.ID, requestItemID, s.Planned, s.Suggested); err != nil {
		return err
	}
	// The binding stays attached to the actual received lot. Any unused
	// portion is released through normal completion, never replaced by FIFO.
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_order_dependencies SET required_g=ceil(required_g*$2::numeric/$3),required_units=ceil(required_units*$2::numeric/$3)
 WHERE work_order_id=$1 AND delivered_g>=ceil(required_g*$2::numeric/$3) AND delivered_units>=ceil(required_units*$2::numeric/$3)`, r.schema), c.ID, s.Suggested, s.Planned)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("本批入库数量已变更，请刷新后核对")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_item_dependencies SET required_g=ceil(required_g*$2::numeric/$3),required_units=ceil(required_units*$2::numeric/$3) WHERE production_plan_item_id=$1`, r.schema), planItemID, s.Suggested, s.Planned); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET sales_spec_snapshot_json=(sales_spec_snapshot_json-'roast_shortfall')||jsonb_build_object('roast_confirmed_shortfall',$2::jsonb) WHERE id=$1`, r.schema), c.ID, s); err != nil {
		return err
	}
	if err = infra.AuditInsertTx(ctx, tx, r.schema, c.Operator, "work_order", &c.ID, "confirm_roast_shortfall", infra.StrPtr("planned_inventory_qty"), infra.StrPtr(fmt.Sprint(s.Planned)), infra.StrPtr(fmt.Sprint(s.Suggested)), infra.AuditMeta{"note": c.Note, "required": s.Required, "delivered": s.Delivered, "unit": s.Unit, "output_unit": s.OutputUnit, "downstream": downstream}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
