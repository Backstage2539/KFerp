package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
	production "orderapp/internal/infrastructure/postgres/production"
)

// Independent bookings must each be weighable before the roast is shared with
// another job or a shipment. Partial receipts keep the same FIFO commitments.
func verifyGrindReservationRounding(t *testing.T, ctx context.Context, repo Repository, cmd app.CreateProcessingRequestCommand, expected app.ProcessingStockSource, smallRoasts []app.ProcessingRequest) {
	t.Helper()
	one := cmd
	supplier := expected
	supplier.SupplierRequestItemID = smallRoasts[0].Items[0].ID
	one.StockSource, one.Qty = &supplier, 1
	for i := 0; i < 2; i++ {
		one.IdempotencyKey = fmt.Sprintf("one-bag-%d", i)
		p, e := repo.PreviewProcessingRequest(ctx, one)
		if e != nil || p.StockInput.RequiredG != 11 {
			t.Fatalf("each 10g bag must reserve 11g: %+v %v", p.StockInput, e)
		}
		if _, e = repo.CreateProcessingRequest(ctx, one); e != nil {
			t.Fatal(e)
		}
	}
	rows, e := repo.ListProcessingWorkOrderTypesForCustomer(ctx, cmd.CustomerID)
	if e != nil {
		t.Fatal(e)
	}
	balances := map[int64]int64{}
	for _, typ := range rows {
		if typ.ID == cmd.WorkOrderTypeID {
			for _, src := range typ.Sources {
				if src.SupplierRequestItemID > 0 {
					balances[src.SupplierRequestItemID] = src.AvailableQtyG
				}
			}
		}
	}
	p, e := repo.PreviewProcessingRequest(ctx, one)
	if e != nil || balances[smallRoasts[0].Items[0].ID] != 78 || balances[smallRoasts[1].Items[0].ID] != 100 || p.StockInput.AvailableG != 78 {
		t.Fatalf("two distinct 11g commitments must leave 78g, other roast 100g: list=%v, preview=%+v %v", balances, p.StockInput, e)
	}
	up, e := repo.GetProcessingRequest(ctx, cmd.CustomerID, smallRoasts[0].ID)
	if e != nil || up.Items[0].SupplyReservedQty != .022 {
		t.Fatalf("upstream commitments: %+v %v", up.Items, e)
	}

	item := smallRoasts[0].Items[0]
	var work int64
	if e := repo.pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.work_orders(work_order_no,status,output_type,output_product_id,customer_id) VALUES('WO-SMALL','running','product',$1,$2) RETURNING id`, repo.schema), expected.ProductID, cmd.CustomerID).Scan(&work); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.pool.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_request_items SET linked_work_order_id=$1 WHERE id=$2", repo.schema), work, item.ID); e != nil {
		t.Fatal(e)
	}
	for _, receipt := range []struct {
		batch     string
		g, second int64
		remaining float64
	}{{"PARTIAL-21", 21, 10, .001}, {"PARTIAL-1", 1, 11, 0}} {
		var batch int64
		if e := repo.pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES($1,'finished_product',$2,$3,$4,$5,$6,$6) RETURNING id`, repo.schema), receipt.batch, expected.ProductID, expected.BomSpecID, expected.BomVariantID, cmd.CustomerID, receipt.g).Scan(&batch); e != nil {
			t.Fatal(e)
		}
		tx, e := repo.pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for range 2 {
			if e = production.RecordCustomerProcessingSupplyBatchTx(ctx, tx, repo.schema, work, batch, cmd.CustomerID, item.TargetWarehouse); e != nil {
				_ = tx.Rollback(ctx)
				t.Fatal(e)
			}
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		var held []int64
		e = repo.pool.QueryRow(ctx, fmt.Sprintf(`SELECT array_agg(grams ORDER BY id) FROM (SELECT s.id,SUM(h.source_g)::bigint grams FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=s.id WHERE s.supplier_request_item_id=$1 GROUP BY s.id) t`, repo.schema), item.ID).Scan(&held)
		if e != nil || len(held) != 2 || held[0] != 11 || held[1] != receipt.second {
			t.Fatalf("%s holds %+v %v", receipt.batch, held, e)
		}
		up, e := repo.GetProcessingRequest(ctx, cmd.CustomerID, smallRoasts[0].ID)
		if e != nil || up.Items[0].SupplyReservedQty != receipt.remaining {
			t.Fatalf("%s unreceived commitment %+v %v", receipt.batch, up.Items, e)
		}
	}
}
