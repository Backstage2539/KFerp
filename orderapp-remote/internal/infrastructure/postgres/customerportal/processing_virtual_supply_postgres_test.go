package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	prod "orderapp/internal/infrastructure/postgres/production"
	"testing"
)

func TestProcessingVirtualRoastSupportsGroundCoffeeAndSharedBudget(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	// This output is frozen in kilograms; the component stock for the foil bag
	// and the customer-owned stock for beans come from different owners.
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_version_variants SET inventory_unit='kg',spec_name_snapshot='散装熟豆' WHERE id=$1`, schema), f.BomVariantID)
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.CreateProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "roast10", Items: []app.ProcessingRequestItemCommand{{ProductID: f.ProductID, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID, Qty: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(row.Items) != 1 {
		t.Fatal(row)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var powderID, grindBOM, versionID int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished)VALUES('GD-A','粉 A','raw','kg','kg',$1,true) RETURNING id`, schema), f.CustomerID).Scan(&powderID); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.production_boms(code,name,output_type,output_material_id,status) VALUES('GD-A','粉 A','material',$1,'active') RETURNING id`, schema), powderID).Scan(&grindBOM); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,material_loss_rate) VALUES($1,'1','published',1,'kg',0.02) RETURNING id`, schema), grindBOM).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,component_product_id,component_bom_spec_id,consume_unit,ratio_pct)VALUES($1,0,0,'finished_product',$2,$3,'ratio_pct',100)`, schema), versionID, f.ProductID, f.BomSpecID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default)VALUES('material',$1,$2,$3,true)`, schema), powderID, grindBOM, versionID); err != nil {
		t.Fatal(err)
	}
	sources, err := repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID, powderID, "material", 0)
	if err != nil || len(sources) != 1 || sources[0].AvailableG != 9800 {
		t.Fatalf("virtual powder want 9800: %+v %v", sources, err)
	}
	var consumer int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.processing_job_request_items(request_id,line_no)VALUES($1,2)RETURNING id`, schema), row.ID).Scan(&consumer); err != nil {
		t.Fatal(err)
	}
	s := sources[0]
	s.AvailableG = 4900
	if err = repo.reserveProcessingVirtualSourceTx(ctx, tx, f.CustomerID, consumer, prod.CustomerProcessingNeed{MaterialID: powderID, ComponentType: "material"}, s); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, spec int64
		kind     string
		qty      int64
	}{{powderID, 0, "material", 4900}, {f.ProductID, f.BomSpecID, "finished_product", 5000}} {
		got, e := repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID, tc.id, tc.kind, tc.spec)
		if e != nil || len(got) != 1 || got[0].AvailableG != tc.qty {
			t.Fatalf("shared %s balance = %+v %v", tc.kind, got, e)
		}
	}
	other, e := repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID+100, powderID, "material", 0)
	if e != nil || len(other) != 0 {
		t.Fatalf("another customer = %+v %v", other, e)
	}

	// The actual roast is reserved as roast. Only the milling receipt may create real powder.
	s = sources[0]
	s.AvailableG = 4900
	if err = repo.reserveProcessingVirtualSourceTx(ctx, tx, f.CustomerID, consumer, prod.CustomerProcessingNeed{MaterialID: powderID, ComponentType: "material"}, s); err != nil {
		t.Fatal(err)
	}
	var roastWO, batchID int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.work_orders(work_order_no,status,output_type,output_product_id,customer_id)VALUES('ROAST-A','completed','product',$1,$2) RETURNING id`, schema), f.ProductID, f.CustomerID).Scan(&roastWO); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_request_items SET linked_work_order_id=$2 WHERE id=$1`, schema), row.Items[0].ID, roastWO); err != nil {
		t.Fatal(err)
	}
	warehouse := row.Items[0].TargetWarehouse
	addBatch := func(code string, g int64) int64 {
		t.Helper()
		var id int64
		e := tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g)VALUES($1,'finished_product',$2,$3,$4,$5,$6,$6)RETURNING id`, schema), code, f.ProductID, f.BomSpecID, f.BomVariantID, f.CustomerID, g).Scan(&id)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_g)VALUES('finished_product',$1,$2,$7,$3,$4,$5,$6)`, schema), f.ProductID, f.BomSpecID, f.CustomerID, code, warehouse, g, f.BomVariantID); e != nil {
			t.Fatal(e)
		}
		return id
	}
	batchID = addBatch("REAL-ROAST-A", 10000)
	for range 2 {
		if err = prod.RecordCustomerProcessingSupplyBatchTx(ctx, tx, schema, roastWO, batchID, f.CustomerID, warehouse); err != nil {
			t.Fatal(err)
		}
	}
	var received, converted int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT sum(source_received_qty)::bigint,sum(converted_g)::bigint FROM %s.customer_processing_supply_reservations WHERE consumer_request_item_id=$1`, schema), consumer).Scan(&received, &converted); err != nil || received != 10 || converted != 0 {
		t.Fatalf("real roast without any actual powder: %d %d %v", received, converted, err)
	}
	actual, err := repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID, powderID, "material", 0)
	if err != nil || len(actual) != 0 {
		t.Fatalf("committed actual roast was free again: %+v %v", actual, err)
	}
	addBatch("EXTRA-ROAST-A", 1000)
	actual, err = repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID, powderID, "material", 0)
	if err != nil || len(actual) != 1 || !actual[0].Grounded || actual[0].AvailableG != 980 {
		t.Fatalf("grounded 1kg roast should yield 980g: %+v %v", actual, err)
	}
	actual[0].AvailableG = 490
	if err = repo.reserveProcessingVirtualSourceTx(ctx, tx, f.CustomerID, consumer, prod.CustomerProcessingNeed{MaterialID: powderID, ComponentType: "material"}, actual[0]); err != nil {
		t.Fatal(err)
	}
	actual, err = repo.processingVirtualSourcesTx(ctx, tx, f.CustomerID, powderID, "material", 0)
	if err != nil || len(actual) != 1 || actual[0].AvailableG != 490 {
		t.Fatalf("physical remaining: %+v %v", actual, err)
	}
}
