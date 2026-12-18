package production

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"orderapp/internal/infrastructure/postgres/operationnotes"
)

func ensureTaskCustomerNotes(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	if err := operationnotes.EnsureSchema(ctx, pool, schema); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.job_card_customer_notes (
 job_card_id bigint NOT NULL REFERENCES %[1]s.job_cards(id) ON DELETE CASCADE,
 customer_id bigint NOT NULL,customer_name text NOT NULL,
 revision bigint NOT NULL REFERENCES %[1]s.customer_operation_note_versions(id),
 PRIMARY KEY(job_card_id,customer_id));

 -- Use the same structured source identities as the workstation, including later supplier allocations.
 CREATE OR REPLACE FUNCTION %[1]s.current_task_customer_notes(work_id bigint,op_id bigint)
 RETURNS TABLE(customer_id bigint,customer_name text,revision bigint)
 LANGUAGE sql STABLE AS $fn$
 WITH RECURSIVE downstream(id) AS (
 SELECT work_id UNION SELECT d.work_order_id FROM %[1]s.work_order_dependencies d JOIN downstream x ON d.depends_on_work_order_id=x.id
 ),plans(id) AS (
 SELECT w.production_plan_item_id FROM %[1]s.work_orders w JOIN downstream x ON w.id=x.id WHERE w.production_plan_item_id>0
 UNION SELECT a.production_plan_item_id FROM %[1]s.production_supply_allocations a JOIN downstream x ON a.supplier_work_order_id=x.id WHERE a.status='reserved' AND a.work_order_id>0
 ), sources AS (
 SELECT s.item,0 AS priority FROM %[1]s.work_orders w CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(w.related_orders_snapshot_json,'null'::jsonb),'[]')) s(item) WHERE w.id=work_id
 UNION ALL SELECT s.item,1 FROM %[1]s.production_plan_items p JOIN plans ON p.id=plans.id CROSS JOIN LATERAL jsonb_array_elements(COALESCE(p.demand_sources_json,'[]')) s(item)
 WHERE EXISTS(SELECT 1 FROM %[1]s.work_orders w WHERE w.id=work_id AND w.production_plan_item_id>0)
 ),order_lines AS (
 SELECT DISTINCT ON ((item->>'order_item_id')::bigint) item FROM sources WHERE (item->>'order_item_id')::bigint>0 ORDER BY (item->>'order_item_id')::bigint,priority
 ), customers AS (
 SELECT (item->>'customer_id')::bigint id, max(item->>'customer_name') name FROM order_lines GROUP BY 1
 )
 SELECT c.id,coalesce(c.name,''),v.id FROM customers c CROSS JOIN LATERAL (
 SELECT id,note,image_ids FROM %[1]s.customer_operation_note_versions n WHERE n.customer_id=c.id AND n.operation_id=op_id ORDER BY n.id DESC LIMIT 1
 ) v WHERE v.note<>'' OR cardinality(v.image_ids)>0
 $fn$;

 CREATE OR REPLACE FUNCTION %[1]s.capture_task_customer_notes() RETURNS trigger LANGUAGE plpgsql AS $fn$
 BEGIN
 IF NEW.status IN ('pending','ready','released') AND OLD.status NOT IN ('pending','ready','released') THEN
 DELETE FROM %[1]s.job_card_customer_notes WHERE job_card_id=NEW.id;
 ELSIF OLD.status IN ('pending','ready','released') AND NEW.status IN ('running','paused','completed')
 AND EXISTS(SELECT 1 FROM %[1]s.customer_operation_note_versions WHERE operation_id=NEW.operation_id) THEN
 INSERT INTO %[1]s.job_card_customer_notes SELECT NEW.id,n.* FROM %[1]s.current_task_customer_notes(NEW.work_order_id,NEW.operation_id) n;
 END IF;
 RETURN NEW;
 END $fn$;
 CREATE OR REPLACE TRIGGER capture_customer_notes AFTER UPDATE OF status ON %[1]s.job_cards
 FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status) EXECUTE FUNCTION %[1]s.capture_task_customer_notes();`, schema))
	return err
}
