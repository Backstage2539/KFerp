package stock

import (
	"context"
	"fmt"
	"testing"

	stockapp "orderapp/internal/application/stock"
)

func TestCustomerCustodyReceiptKeepsOwnerAndRejectsChangedReplay(t *testing.T) {
	pool, schema := setupUnifiedStockDocumentTest(t)
	ctx := context.Background()
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`INSERT INTO %[1]s.materials(id,code,name,unit,owner_customer_id) VALUES(91,'BEAN-A','生豆 A','kg',777);
 INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,active) VALUES('client_raw','客户原料仓','raw',777,true)`, schema))
	svc := stockapp.NewService(NewRepository(pool, schema))
	cmd := stockapp.CustomerMaterialReceipt{CustomerID: 777, MaterialID: 91, Warehouse: "client_raw", LotNo: "A-01", Unit: "kg", QtyG: 11765, RequestKey: "delivery-1"}
	first, err := svc.ReceiveCustomerMaterial(ctx, cmd, "库管")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ReceiveCustomerMaterial(ctx, cmd, "库管")
	if err != nil || second.ID != first.ID || len(first.Items) != 1 || first.Items[0].BatchCode == "" {
		t.Fatalf("receipt replay: %v %+v", err, second)
	}
	for _, search := range []string{first.EntryNo, cmd.LotNo} {
		result, err := svc.ListStockDocuments(ctx, stockapp.StockDocumentQuery{
			Q: search, Purpose: stockapp.PurposeCustomerReceipt, Status: "submitted", Limit: 20,
		})
		if err != nil || result.Total != 1 || len(result.Rows) != 1 || result.Rows[0].ID != first.ID {
			t.Fatalf("find posted customer receipt by %q: %+v, %v", search, result, err)
		}
	}
	cmd.QtyG++
	if _, err = svc.ReceiveCustomerMaterial(ctx, cmd, "库管"); err == nil {
		t.Fatal("changed duplicate accepted")
	}
	wrongUnit := cmd
	wrongUnit.RequestKey = "unit-error"
	wrongUnit.Unit, wrongUnit.QtyG, wrongUnit.QtyUnits = "袋", 0, 2
	if _, err = svc.ReceiveCustomerMaterial(ctx, wrongUnit, "库管"); err == nil {
		t.Fatal("weight-based customer material received as bags")
	}
	cmd.RequestKey = "other"
	cmd.CustomerID = 778
	if _, err = svc.ReceiveCustomerMaterial(ctx, cmd, "库管"); err == nil {
		t.Fatal("wrong owner accepted")
	}
	var grams, ledger, audit int
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT sum(remaining_g) FROM %[1]s.material_batches WHERE owner_customer_id=777),(SELECT count(*) FROM %[1]s.stock_ledger_entries WHERE owner_customer_id=777 AND warehouse='client_raw'),(SELECT count(*) FROM %[1]s.audit_logs WHERE actor='库管')`, schema)).Scan(&grams, &ledger, &audit); err != nil || grams != 11765 || ledger != 1 || audit == 0 {
		t.Fatalf("receipt movements %d %d %d %v", grams, ledger, audit, err)
	}

	// Two different deliveries of the same material may be posted concurrently.
	start := make(chan struct{})
	results := make(chan error, 6)
	for i := 0; i < cap(results); i++ {
		go func(index int) {
			<-start
			cmd := stockapp.CustomerMaterialReceipt{CustomerID: 777, MaterialID: 91, Warehouse: "client_raw", LotNo: fmt.Sprint(index), Unit: "kg", QtyG: 1, RequestKey: fmt.Sprintf("parallel-%d", index)}
			_, err := svc.ReceiveCustomerMaterial(ctx, cmd, "库管")
			results <- err
		}(i)
	}
	close(start)
	for i := 0; i < cap(results); i++ {
		if err := <-results; err != nil {
			t.Errorf("parallel delivery: %v", err)
		}
	}
}
