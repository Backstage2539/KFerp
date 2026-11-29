package production

import (
	"context"
	"fmt"
	app "orderapp/internal/application/production"
	"testing"
)

func TestOperationReceiptOwnerForCustomerMaterialInWIP(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() })
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`CREATE TABLE %[1]s.warehouses(code text,active bool,customer_id bigint);
 INSERT INTO %[1]s.warehouses VALUES ('wip',true,0),('own',true,310),('other',true,311),('finished_goods',true,0);
 CREATE TABLE %[1]s.materials(id bigint,owner_customer_id bigint);
 INSERT INTO %[1]s.materials VALUES(167,310),(168,311),(169,0);`, schema))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, tt := range []struct {
		typ, warehouse            string
		material, owner, expected int64
		ok                        bool
	}{
		{"material", "wip", 167, 310, 310, true}, {"material", "own", 167, 310, 310, true},
		{"material", "other", 167, 310, 0, false}, {"material", "finished_goods", 167, 310, 0, false},
		{"material", "wip", 168, 310, 0, false}, {"material", "wip", 169, 310, 0, false},
		{"material", "wip", 167, 0, 310, true}, {"material", "wip", 169, 0, 0, true},
		{"product", "wip", 0, 310, 0, false}, {"product", "other", 0, 310, 0, false},
	} {
		wo := app.WorkOrderRow{OutputType: tt.typ, OutputMaterialID: tt.material}
		got, err := operationReceiptOwnerTx(ctx, tx, schema, wo, true, tt.warehouse, tt.owner)
		if (err == nil) != tt.ok || got != tt.expected {
			t.Errorf("%+v got owner %d err %v", tt, got, err)
		}
	}
}
