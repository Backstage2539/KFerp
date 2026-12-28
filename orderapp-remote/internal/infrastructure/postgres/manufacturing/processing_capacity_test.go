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

func TestProcessingCapacityPostgres(t *testing.T) {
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
	schema := fmt.Sprintf("test_capacity_%d", time.Now().UnixNano())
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
 INSERT INTO %[1]s.manufacturing_operations(id,code,name) VALUES(42,'PACK','包装'),(43,'ROAST','烘焙');`)
	var exists bool
	if err = db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM information_schema.columns WHERE table_schema=$1 AND table_name='manufacturing_workstations' AND column_name='minimum_rules')", schema).Scan(&exists); err != nil || exists {
		t.Fatalf("obsolete configuration on new site: %t %v", exists, err)
	}
	// Existing installations may retain this column for history and rollback.
	exec(`ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN minimum_rules jsonb NOT NULL DEFAULT '[{"operation_id":42,"unit":"袋","minimum_qty":999}]'`)
	repo := NewRepository(db, schema)
	cmd := app.SaveManufacturingWorkstationCommand{Name: "A", Code: "A", Status: "active", PrimaryEmployeeID: 10, ApplicableOperationIDs: []int64{42, 43}, Actor: "tester"}
	a, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil || a.WorkstationRevision != 1 {
		t.Fatalf("create %+v %v", a, err)
	}
	cmd.Name, cmd.Code = "B", "B"
	b, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	exec(fmt.Sprintf(`INSERT INTO %%s.manufacturing_workstation_capacities(workstation_id,batch_size_unit,scheduling_mode,batch_size_qty,status) VALUES(%d,'袋','quantity',0,'active'),(%d,'件','quantity',1,'active'),(%d,'kg','batch',4,'active'),(%d,'g','batch',4000,'active'),(%d,'kg','batch',6,'inactive'),(%d,'kg','batch',3.5,'active')`, a.ID, b.ID, b.ID, a.ID, a.ID, a.ID))
	cmd.ID, cmd.Code, cmd.Name = a.ID, "A", "旧客户端"
	old, err := repo.SaveManufacturingWorkstation(ctx, cmd)
	if err != nil || old.WorkstationRevision != 2 {
		t.Fatalf("legacy %+v %v", old, err)
	}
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
	check := func(op int64, unit string, want bool) {
		t.Helper()
		got, err := HasProcessingCapacity(ctx, tx, schema, op, unit)
		if err != nil || got != want {
			t.Fatalf("capacity op=%d unit=%s got %v, want %v, err %v", op, unit, got, want, err)
		}
	}
	check(42, "袋", true)
	check(42, "盒", true)
	check(42, "kg", false)
	check(999, "袋", false)
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstations SET status='inactive' WHERE id=$1", schema), b.ID); err != nil {
		t.Fatal(err)
	}
	check(42, "袋", true)
	check(42, "盒", false)
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_operations SET status='inactive' WHERE id=42", schema)); err != nil {
		t.Fatal(err)
	}
	check(42, "袋", false)
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var audited bool
	if err = db.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT FROM %[1]s.audit_logs WHERE actor='tester' AND entity_id=$1 AND action='update' AND meta->'applicable_operation_ids'='[42,43]' AND NOT (meta ?| ARRAY['previous_minimum_rules','minimum_rules']))`, schema), a.ID).Scan(&audited); err != nil || !audited {
		t.Fatalf("audit=%v %v", audited, err)
	}
	var legacy int
	if err = db.QueryRow(ctx, fmt.Sprintf(`SELECT (minimum_rules->0->>'minimum_qty')::int FROM %s.manufacturing_workstations WHERE id=$1`, schema), a.ID).Scan(&legacy); err != nil || legacy != 999 {
		t.Fatalf("legacy data changed: %d %v", legacy, err)
	}
}
