package production

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestProcessingWeightedOutputAggregatesSeparatePhysicalReceipts(t *testing.T) {
	first := processingOutputTake(2, 0, 0, 750, 1000)
	if first.quantity != 0 || first.grams != 750 || first.units != 0 {
		t.Fatalf("partial kg %+v", first)
	}
	next := processingOutputTake(2, 0, 750, 1500, 1000)
	if next.quantity != 2 || next.grams != 1250 || next.units != 0 {
		t.Fatalf("complete 2kg across batches %+v", next)
	}
	grams := processingOutputTake(600, 0, 0, 800, 1)
	if grams.quantity != 600 || grams.grams != 600 || grams.units != 0 {
		t.Fatal(grams)
	}
}

func TestProcessingWeightedOutputReservesPhysicalGramsAndHonorsGrindingHolds(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() }()
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.processing_job_request_items(id bigint,inventory_unit text,request_id bigint,product_id bigint,bom_spec_id bigint,linked_work_order_id bigint,target_warehouse text,status text);
 CREATE TABLE %[1]s.processing_job_requests(id bigint,customer_id bigint);
 CREATE TABLE %[1]s.customer_processing_production_demands(request_item_id bigint,customer_id bigint,linked_running_item_id bigint,product_id bigint,bom_spec_id bigint,spec_g bigint,id bigserial);
 CREATE TABLE %[1]s.stock_batches(id bigint PRIMARY KEY,owner_customer_id bigint,batch_code text,item_type text,item_id bigint,bom_spec_id bigint,spec_g bigint,qty_g bigint,qty_units bigint DEFAULT 0,quality_status text DEFAULT 'unchecked');
 CREATE TABLE %[1]s.customer_processing_output_reservations(id bigint PRIMARY KEY,customer_id bigint,request_id bigint,request_item_id bigint,order_id bigint,order_item_id bigint,processing_request_item_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,reserved_qty bigint,converted_qty bigint DEFAULT 0,converted_native_qty numeric DEFAULT 0,released_qty bigint DEFAULT 0,converted_stock_batch_id bigint,converted_batch_code text,status text DEFAULT 'reserved',created_at timestamptz DEFAULT now(),updated_at timestamptz);
 CREATE TABLE %[1]s.customer_processing_output_conversions(output_reservation_id bigint,processing_request_item_id bigint,order_id bigint,order_item_id bigint,stock_batch_id bigint,batch_code text,warehouse text,converted_qty bigint, UNIQUE(output_reservation_id,stock_batch_id,batch_code));
 CREATE TABLE %[1]s.order_stock_batch_allocations(order_id bigint,order_item_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,need_g bigint,need_units bigint,batch_id bigint,batch_code text,allocated_g bigint,allocated_units bigint,warehouse text,request_id bigint,operator text);
 CREATE TABLE %[1]s.customer_direct_ship_request_orders(id bigint,request_id bigint,order_id bigint);
 CREATE TABLE %[1]s.customer_direct_ship_request_allocations(request_id bigint,request_item_id bigint,request_order_id bigint,order_id bigint,order_item_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,warehouse_code text,batch_id bigint,batch_code text,allocated_qty bigint,allocated_units bigint,allocated_g bigint,status text);
 CREATE TABLE %[1]s.customer_processing_supply_reservations(id bigint,status text,customer_id bigint,supplier_request_item_id bigint,component_type text,required_g bigint,required_units bigint DEFAULT 0,supplier_unit_factor numeric,source_received_qty numeric DEFAULT 0,converted_g bigint DEFAULT 0,converted_units bigint DEFAULT 0,created_at timestamptz);
 CREATE TABLE %[1]s.customer_processing_supply_batch_holds(reservation_id bigint,stock_batch_id bigint,source_g bigint,source_units bigint DEFAULT 0,warehouse text,UNIQUE(reservation_id,stock_batch_id));
 CREATE TABLE %[1]s.orders(id bigint,order_no text);
 CREATE TABLE %[1]s.audit_logs(actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb);
 INSERT INTO %[1]s.processing_job_requests VALUES(1,8);
 INSERT INTO %[1]s.processing_job_request_items VALUES(3,'kg',1,10,11,99,'cust-8','planned');
 INSERT INTO %[1]s.customer_processing_production_demands(request_item_id,customer_id,linked_running_item_id,product_id,bom_spec_id,spec_g)VALUES(3,8,9,10,11,0);
 INSERT INTO %[1]s.stock_batches(id,owner_customer_id,batch_code,item_type,item_id,bom_spec_id,spec_g,qty_g) VALUES(20,8,'FG1','finished_product',10,11,0,1000),(21,8,'FG2','finished_product',10,11,0,1500);
 INSERT INTO %[1]s.customer_processing_supply_reservations(id,status,customer_id,supplier_request_item_id,component_type,required_g,supplier_unit_factor,created_at) VALUES(1,'reserved',8,3,'material',245,980,now()-interval '1 minute'),(2,'reserved',8,3,'material',490,980,now()+interval '1 minute');
 INSERT INTO %[1]s.customer_processing_output_reservations(id,customer_id,request_id,request_item_id,order_id,order_item_id,processing_request_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,reserved_qty)VALUES(1,8,4,6,12,13,3,10,11,14,0,2);
 INSERT INTO %[1]s.customer_direct_ship_request_orders VALUES(7,4,12);INSERT INTO %[1]s.orders VALUES(12,'');
 `, schema))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, receipt := range []struct {
		batch string
		grams int64
	}{{"FG1", 1000}, {"FG1", 1000}, {"FG2", 1500}, {"FG2", 1500}} {
		if err = allocateCustomerProcessingOutputReservationsTx(ctx, tx, schema, 9, 10, 11, 14, 0, 0, receipt.batch, "cust-8", "测试", receipt.grams); err != nil {
			t.Fatal(err)
		}
		batch := int64(20)
		if receipt.batch == "FG2" {
			batch = 21
		}
		if err = RecordCustomerProcessingSupplyBatchTx(ctx, tx, schema, 99, batch, 8, "cust-8"); err != nil {
			t.Fatal(err)
		}
	}
	var early, late int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT sum(source_g) FILTER(WHERE reservation_id=1),sum(source_g) FILTER(WHERE reservation_id=2) FROM %s.customer_processing_supply_batch_holds`, schema)).Scan(&early, &late); err != nil || early != 250 || late != 250 {
		t.Fatalf("older/newer production commitments %d/%d, want 250/250, err=%v", early, late, err)
	}
	var one, two, u, converted int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT sum(allocated_g) filter(where batch_id=20),sum(allocated_g) filter(where batch_id=21),sum(allocated_units),(select converted_qty from %[1]s.customer_processing_output_reservations) FROM %[1]s.order_stock_batch_allocations`, schema)).Scan(&one, &two, &u, &converted)
	if err != nil || one != 750 || two != 1250 || u != 0 || converted != 2 {
		t.Fatalf("real grams=%d/%d units=%d qty=%d err=%v", one, two, u, converted, err)
	}
	t.Run("old piece shortfall rejects void late and wrong-variant promises on replay", func(t *testing.T) {
		_, e := tx.Exec(ctx, fmt.Sprintf(`
		  ALTER TABLE %[1]s.orders ADD COLUMN customer_id bigint DEFAULT 8, ADD COLUMN is_void bool DEFAULT false;
		  ALTER TABLE %[1]s.customer_processing_output_reservations ADD COLUMN shortfall_qty bigint DEFAULT 0, ADD COLUMN shortfall_reason text DEFAULT '';
		  INSERT INTO %[1]s.orders(id,order_no,is_void) VALUES(15,'',true);
		  INSERT INTO %[1]s.stock_batches(id,owner_customer_id,batch_code,item_type,item_id,bom_spec_id,spec_g,qty_g,qty_units)VALUES(22,8,'PIECES','finished_product',10,11,0,0,4);
		  INSERT INTO %[1]s.customer_processing_output_reservations(id,customer_id,request_id,request_item_id,order_id,order_item_id,processing_request_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,reserved_qty,released_qty,status,shortfall_qty,created_at) VALUES
		  (5,8,4,6,12,13,3,10,11,14,0,5,1,'shortfall',4,'2025-01-01'),(6,8,4,6,15,13,3,10,11,14,0,5,0,'shortfall',5,'2025-01-01'),
		  (7,8,4,6,12,13,3,10,11,14,0,5,0,'shortfall',5,'2026-01-01'),(8,8,4,6,12,13,3,10,11,99,0,5,0,'shortfall',5,'2025-01-01');`, schema))
		if e != nil {
			t.Fatal(e)
		}
		cutoff := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
		for range 2 {
			if e = allocateProcessingBatchTx(ctx, tx, schema, 9, 10, 11, 14, 0, 4, "PIECES", "cust-8", "核对", &cutoff, 0); e != nil {
				t.Fatal(e)
			}
		}
		var total, entries, short int64
		if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT sum(allocated_units),count(*),(SELECT shortfall_qty FROM %[1]s.customer_processing_output_reservations WHERE id=5 AND status='converted' AND converted_qty=4 AND released_qty=1) FROM %[1]s.order_stock_batch_allocations WHERE batch_id=22`, schema)).Scan(&total, &entries, &short); e != nil || total != 4 || entries != 1 || short != 0 {
			t.Fatalf("real piece allocation %d rows=%d short=%d error=%v", total, entries, short, e)
		}
	})
}

func TestProcessingGrindBOMMeasuresBulkFinishedCoffeeByRealGrams(t *testing.T) {
	snapshot := `[{"material_id":1157,"material_name":"熟豆 A","unit":"kg","component_type":"finished_product","source":"finished_product","component_product_id":1157,"component_bom_spec_id":466,"component_bom_variant_id":4030,"qty_per_unit":1,"consume_unit":"kg","output_qty":0.98,"output_unit":"kg"}]`
	for _, tc := range []struct{ outputG, inputG int64 }{{9800, 10000}, {980, 1000}, {490, 500}} {
		n, _, err := materialSnapshotNeedsTx(ProduceRunRow{NeedG: tc.outputG, InputG: tc.outputG, OutputType: "material", MaterialSnapshot: snapshot}, InvQty{LooseG: tc.outputG})
		if err != nil || len(n) != 1 {
			t.Fatalf("needs %+v %v", n, err)
		}
		g, units := manufacturingNeedCanonicalQuantities(n[0])
		if g != tc.inputG || units != 0 || n[0].QtyDecimal != float64(tc.inputG)/1000 {
			t.Fatalf("%dg ground requires %dg roasted beans, got %dg/%d pieces, display %f kg", tc.outputG, tc.inputG, g, units, n[0].QtyDecimal)
		}
	}
}
