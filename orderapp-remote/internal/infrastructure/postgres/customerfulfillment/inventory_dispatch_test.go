package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
	portal "orderapp/internal/infrastructure/postgres/customerportal"
	salespg "orderapp/internal/infrastructure/postgres/sales"
)

func TestInventoryDispatchPhysicalOnlyUsesExactSpecAndRechecksBeforeReservation(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if err := portal.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	configurePR703StockFees(t, pool, schema, 7031)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %[1]s.finished_inventory SET onhand_units=40 WHERE product_id=910 AND bom_spec_id=7031;
		UPDATE %[1]s.finished_inventory SET onhand_loose_g=2000
		WHERE product_id=911 AND spec_g=1000 AND warehouse='DEV-E2E-A1';
		INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status)
		VALUES('BAGGED-A','finished_product',910,7031,7032,501,40,40,'passed');
		INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,warehouse,owner_customer_id,source_batch_code,qty_change_units,qty_after_units)
		VALUES('finished_product',910,7031,7032,'DEV-E2E-A1',501,'BAGGED-A',40,40);
		INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,material_reservation_validated) VALUES(8510,501,'PJ-BAGGED',true);
		INSERT INTO %[1]s.processing_job_request_items(id,request_id,line_no,product_id,bom_spec_id,bom_variant_id,product_name,inventory_unit,target_qty,target_warehouse)
		VALUES(8510,8510,1,910,7031,7032,'袋装豆','袋',10,'DEV-E2E-A1');
	`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	service := app.NewService(repo)
	service.UseSalesOrderService(salesapp.NewService(salespg.NewRepository(pool, schema)))

	command := func(key string, qty int64, physical bool) app.MiniDirectShipCommand {
		return app.MiniDirectShipCommand{
			CustomerID: 501, PhysicalStockOnly: physical, FulfillmentMode: "stock", FreightProtocol: "deferred_freight_v1",
			IdempotencyKey: key, RecipientName: "张女士", RecipientPhone: "13800000000",
			Province: "云南省", City: "大理市", DetailAddress: "验收路1号", Actor: "employee:703",
			Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: qty}},
		}
	}
	preview := func(cmd *app.MiniDirectShipCommand) app.MiniDirectShipPreview {
		t.Helper()
		p, err := service.PreviewMiniDirectShip(ctx, *cmd)
		if err != nil {
			t.Fatal(err)
		}
		cmd.PriceQuoteToken, cmd.FeeQuoteToken = p.PriceQuoteToken, p.FeeQuoteToken
		return p
	}
	regular, strict := command("regular", 41, false), command("over-physical", 41, true)
	if p := preview(&regular); !p.CanSubmit || len(p.ProductionAllocations) != 1 {
		t.Fatalf("regular dispatch lost projected supply: %+v", p)
	}
	if p := preview(&strict); p.CanSubmit || p.NeedsTopup || p.PhysicalAvailableQty == nil || *p.PhysicalAvailableQty != 40 || len(p.ProductionAllocations) != 0 {
		t.Fatalf("physical-only dispatch used projected supply or lost its availability: %+v", p)
	}
	stale := command("race-loser", 36, true)
	if p := preview(&stale); !p.CanSubmit {
		t.Fatalf("fresh preview blocked: %+v", p)
	}
	order := command("six-bags", 6, true)
	if p := preview(&order); !p.CanSubmit || p.PhysicalAvailableQty == nil || *p.PhysicalAvailableQty != 40 {
		t.Fatalf("first dispatch preview: %+v", p)
	}
	first, err := service.SubmitMiniDirectShip(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := service.SubmitMiniDirectShip(ctx, order)
	if err != nil || first.ID != replayed.ID {
		t.Fatalf("replayed dispatch changed: first %d, again %+v, error %v", first.ID, replayed, err)
	}
	otherMode := order
	otherMode.PhysicalStockOnly = false
	if _, err = service.SubmitMiniDirectShip(ctx, otherMode); !errors.Is(err, app.ErrMiniDirectShipIdempotency) {
		t.Fatalf("idempotency key accepted a different stock promise: %v", err)
	}
	if _, err = service.SubmitMiniDirectShip(ctx, stale); !errors.Is(err, app.ErrPhysicalDispatchStockInsufficient) {
		t.Fatalf("stale simultaneous dispatch accepted physical stock already reserved: %v", err)
	}
	items := append(order.Items, app.MiniDirectShipItemCommand{ProductID: 910, BomSpecID: 7999}, app.MiniDirectShipItemCommand{ProductID: 911, SpecG: 1000})
	quantities, err := repo.ListInventoryDispatchAvailable(ctx, 501, items)
	if err != nil || len(quantities) != 3 || quantities[0] != 34 || quantities[1] != 0 || quantities[2] != 0 {
		t.Fatalf("exact available stock = %v, error %v", quantities, err)
	}
	var reserved, onHand, virtual int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT
		(SELECT COALESCE(sum(allocated_qty),0) FROM %[1]s.customer_direct_ship_request_allocations WHERE request_id=$1),
		(SELECT onhand_units FROM %[1]s.finished_inventory WHERE product_id=910 AND bom_spec_id=7031),
		(SELECT count(*) FROM %[1]s.customer_processing_output_reservations)`, schema), first.ID).Scan(&reserved, &onHand, &virtual)
	if err != nil || reserved != 6 || onHand != 40 || virtual != 0 {
		t.Fatalf("actual 40 bags must remain until the warehouse sends: reserved=%d physical=%d projected reservations=%d error=%v", reserved, onHand, virtual, err)
	}

	var orderID, lineID, carrierID int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT r.order_id,i.id FROM %[1]s.customer_direct_ship_request_orders r
		JOIN %[1]s.order_items i ON i.order_id=r.order_id WHERE r.request_id=$1`, schema), first.ID).Scan(&orderID, &lineID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET confirmation_status='accepted' WHERE id=$1", schema), orderID); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.logistics_companies(name,active) VALUES ('测试快递',true) RETURNING id", schema)).Scan(&carrierID); err != nil {
		t.Fatal(err)
	}
	sales := salespg.NewRepository(pool, schema)
	parcelCommand := salesapp.ProcessingParcelCommand{
		CustomerID: 501, OrderID: orderID, CarrierID: carrierID, TrackingNo: "DEV-BAGGED-SIX",
		Actor: "warehouse", Items: []salesapp.ProcessingParcelItem{{OrderItemID: lineID, Qty: 6}},
	}
	sent, err := sales.ShipProcessingParcel(ctx, parcelCommand)
	if err != nil || !sent.Complete {
		t.Fatalf("ship six bags: %+v %v", sent, err)
	}
	repeated, err := sales.ShipProcessingParcel(ctx, parcelCommand)
	if err != nil || sent.ID != repeated.ID {
		t.Fatalf("shipment replay: %+v %+v %v", sent, repeated, err)
	}
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT onhand_units FROM %s.finished_inventory WHERE product_id=910 AND bom_spec_id=7031`, schema)).Scan(&onHand)
	if err != nil || onHand != 34 {
		t.Fatalf("after warehouse dispatch: physical=%d error=%v", onHand, err)
	}
}
