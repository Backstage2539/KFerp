package manufacturing

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/manufacturing"
)

func TestProcessingMinimumsPostgres(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("ORDERAPP_TEST_DATABASE_URL required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := fmt.Sprintf("test_minimum_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA %s")
	defer db.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	for i := 0; i < 2; i++ {
		if err := EnsureSchema(ctx, db, schema); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE %[1]s.audit_logs(id bigserial primary key,actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb,created_at timestamptz);
 CREATE TABLE %[1]s.company_employees(id bigint,name text,active boolean,account_type text);
 INSERT INTO %[1]s.company_employees VALUES(10,'内部',true,'internal_employee');
 INSERT INTO %[1]s.manufacturing_operations(id,code,name) VALUES(42,'PACK','包装'),(43,'ROAST','烘焙');
 CREATE TABLE %[1]s.production_plan_items(id bigint primary key,processing_minimums_json jsonb default '[]');
 INSERT INTO %[1]s.production_plan_items(id) VALUES(100);`)
	repo := NewRepository(db, schema)
	cmd := app.SaveManufacturingWorkstationCommand{Name: "A", Code: "A", Status: "active", PrimaryEmployeeID: 10, ApplicableOperationIDs: []int64{42, 43}, Actor: "tester", MinimumRules: []app.MinimumRule{
		{OperationID: 42, ProcessingSpec: app.ProcessingSpec{Unit: "袋"}, MinimumQty: 100},
	}}
	a, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil || len(a.MinimumRules) != 1 || a.WorkstationRevision != 1 {
		t.Fatalf("create %+v %v", a, err)
	}
	cmd.Name, cmd.Code = "B", "B"
	cmd.MinimumRules[0].MinimumQty = 150
	b, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	exec(fmt.Sprintf(`INSERT INTO %%s.manufacturing_workstation_capacities(workstation_id,batch_size_unit,scheduling_mode,batch_size_qty,status) VALUES(%d,'袋','quantity',0,'active'),(%d,'件','quantity',1,'active'),(%d,'kg','batch',4,'active'),(%d,'g','batch',4000,'active'),(%d,'kg','batch',6,'inactive'),(%d,'kg','batch',3.5,'active')`, a.ID, b.ID, b.ID, a.ID, a.ID, a.ID))
	cmd.ID, cmd.Code, cmd.Name = a.ID, "A", "旧客户端"
	cmd.MinimumRules = nil
	old, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil || !slices.Equal(a.MinimumRules, old.MinimumRules) || old.WorkstationRevision != 2 {
		t.Fatalf("legacy %+v %v", old, err)
	}
	cmd.MinimumRules = []app.MinimumRule{}
	cmd.WorkstationRevision = 1
	if _, err = repo.SaveManufacturingWorkstation(ctx, cmd); err == nil || !strings.Contains(err.Error(), "刷新") {
		t.Fatalf("stale %v", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sizes, err := RoastCapacityGrams(ctx, tx, schema, 43)
	if err != nil || !slices.Equal(sizes, []int64{3500, 4000}) {
		t.Fatalf("presets %+v %v", sizes, err)
	}
	spec := ProcessingSpec{Kind: "filter", WeightG: 10, Unit: "袋"}
	rules, err := ProcessingMinimums(ctx, tx, schema, 42, spec)
	if err != nil || len(rules) != 2 || rules[0].MinimumQty != 100 || rules[1].MinimumQty != 150 {
		t.Fatalf("rules %+v %v", rules, err)
	}
	if err = FreezePlanMinimums(ctx, tx, schema, 100, rules); err != nil {
		t.Fatal(err)
	}
	if err = FreezePlanMinimums(ctx, tx, schema, 100, rules[:1]); err == nil {
		t.Error("changed frozen snapshot")
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	cmd.WorkstationRevision = old.WorkstationRevision
	cleared, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil || len(cleared.MinimumRules) != 0 || cleared.PrimaryEmployeeID != 10 {
		t.Fatalf("clear %+v %v", cleared, err)
	}
	var audited bool
	if err = db.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT FROM %s.audit_logs WHERE actor='tester' AND entity_id=$1 AND (meta->'previous_minimum_rules'->0->>'minimum_qty')='100' AND meta->'minimum_rules'='[]')`, schema), a.ID).Scan(&audited); err != nil || !audited {
		t.Fatalf("audit=%v %v", audited, err)
	}
	if err = repo.DeactivateManufacturingWorkstation(ctx, app.TemplateStatusCommand{ID: b.ID, Actor: "tester"}); err != nil {
		t.Fatal(err)
	}
	second, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Rollback(ctx)
	if rules, err = ProcessingMinimums(ctx, second, schema, 42, spec); err != nil || len(rules) != 0 {
		t.Fatalf("disabled station %+v %v", rules, err)
	}
}
