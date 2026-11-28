package production

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	app "orderapp/internal/application/production"
	stockapp "orderapp/internal/application/stock"
	prodpg "orderapp/internal/infrastructure/postgres/production"
	stockpg "orderapp/internal/infrastructure/postgres/stock"
	"testing"
)

func TestProcessingPlanTransfersItsOwnReservedCoffeeAcrossTwoBatches(t *testing.T) {
	pool, s := newProductionFlowTestDB(t)
	ctx := context.Background()
	seedMultilevelMaterialOutputFlow(t, ctx, pool, s)
	for i, q := range []int64{10000, 1765} {
		seedProductionFlowWIPBatch(t, ctx, pool, s, int64(1730+i), 30, fmt.Sprintf("OWN-%d", i), "生豆", q)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %[1]s.material_batch_locations SET warehouse='raw_materials' WHERE material_batch_id IN(1730,1731);UPDATE %[1]s.materials SET is_semi_finished=true,purchase_price=0 WHERE id=10;`, s))
	e := newProductionFlowTestEcho(pool, s)
	registerStockEntryAPI(e, app.NewService(prodpg.NewRepository(pool, s)), stockapp.NewService(stockpg.NewRepository(pool, s)))
	r := serveMultilevelProductionJSON(t, e, http.MethodPost, "/api/production-plans", map[string]any{"source_type": "stock", "items": []map[string]any{{"output_type": "material", "output_material_id": 10, "output_qty": 9.412, "target_warehouse": "wip"}}})
	var p app.ProductionPlanDetail
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &p) != nil || len(p.ComponentSources) != 1 {
		t.Fatal(r.Body.String())
	}
	source := p.ComponentSources[0]
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`INSERT INTO %[1]s.customers(id,name,active) VALUES(310,'测试客户',true);
 UPDATE %[1]s.production_plan_items SET processing_request_item_id=20,customer_id=310 WHERE id=%[2]d;
 UPDATE %[1]s.materials SET owner_customer_id=310 WHERE id=30;UPDATE %[1]s.material_batches SET owner_customer_id=310 WHERE id IN (1730,1731);
 CREATE TABLE %[1]s.customer_processing_material_reservations(id bigserial primary key,component_type text default 'material', material_id bigint,component_product_id bigint default 0,material_batch_id bigint default 0,finished_stock_batch_id bigint default 0,request_item_id bigint,customer_id bigint,source_customer_id bigint,source_warehouse_code text,source_owner_type text default 'customer',work_order_id bigint default 0, reserved_g bigint,reserved_units bigint default 0,consumed_g bigint default 0,consumed_units bigint default 0,returned_g bigint default 0,returned_units bigint default 0,status text default 'reserved');
 INSERT INTO %[1]s.customer_processing_material_reservations(material_id,request_item_id,customer_id,source_customer_id,source_warehouse_code,reserved_g) VALUES(30,20,310,310,'raw_materials',11765);`, s, source.ProductionPlanItemID))
	general, err := stockpg.NewRepository(pool, s).ListTransferOptions(ctx, stockapp.TransferOptionsQuery{Warehouse: "raw_materials", ItemType: "material", ItemID: 30})
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range general.Rows {
		if candidate.OwnerCustomerID == 310 && candidate.AvailableG != 0 {
			t.Fatalf("ordinary transfer offered reserved beans: %+v", candidate)
		}
	}
	var opt app.PlanMaterialTransferOptions
	optResp := serveMultilevelProductionJSON(t, e, http.MethodGet, fmt.Sprintf("/api/production-plans/%d/material-transfer-options?source_id=%d&warehouse=raw_materials", p.ID, source.ID), nil)
	if optResp.Code != 200 || json.Unmarshal(optResp.Body.Bytes(), &opt) != nil {
		t.Fatal(optResp.Body.String())
	}
	var g int64
	for _, b := range opt.Options {
		g += b.TransferableG
	}
	if g != 11765 {
		t.Fatalf("plan transfer options=%+v, want 11765g booked for its own two batches", opt.Options)
	}
	// A reservation for another request of the very same customer remains protected.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`INSERT INTO %s.customer_processing_material_reservations(material_id,material_batch_id,request_item_id,customer_id,source_customer_id,source_warehouse_code,reserved_g) VALUES(30,1731,21,310,310,'raw_materials',200)`, s))
	held := serveMultilevelProductionJSON(t, e, http.MethodGet, fmt.Sprintf("/api/production-plans/%d/material-transfer-options?source_id=%d&warehouse=raw_materials", p.ID, source.ID), nil)
	var restricted app.PlanMaterialTransferOptions
	if held.Code != 200 || json.Unmarshal(held.Body.Bytes(), &restricted) != nil || len(restricted.Options) != 2 || restricted.Options[1].TransferableG != 1565 {
		t.Fatalf("another item's 200g was not protected: %s", held.Body.String())
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET status='released' WHERE request_item_id=21`, s))
	rr := serveMultilevelProductionJSON(t, e, http.MethodGet, fmt.Sprintf("/api/production-plans/%d", p.ID), nil)
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &p) != nil {
		t.Fatal(rr.Body.String())
	}
	url := fmt.Sprintf("/api/production-plans/%d/material-transfers", p.ID)
	body := map[string]any{"draft_token": p.DraftToken, "idempotency_key": "own-processing-two-lots", "items": []map[string]any{{"source_id": source.ID, "warehouse": "raw_materials", "owner_customer_id": 310, "batches": []map[string]any{{"batch_code": "OWN-0", "qty_g": 10000}, {"batch_code": "OWN-1", "qty_g": 1765}}}}}
	pre := serveMultilevelProductionJSON(t, e, http.MethodPost, url+"/preview", body)
	var preview app.PlanMaterialTransferPreview
	if pre.Code != 200 || json.Unmarshal(pre.Body.Bytes(), &preview) != nil || len(preview.Groups) != 1 {
		t.Fatalf("preview %s", pre.Body.String())
	}
	created := serveMultilevelProductionJSON(t, e, http.MethodPost, url, body)
	var doc app.PlanMaterialTransferResult
	if created.Code != 200 || json.Unmarshal(created.Body.Bytes(), &doc) != nil || len(doc.Documents) != 1 {
		t.Fatalf("create %s", created.Body.String())
	}
	receiptURL := fmt.Sprintf("/api/stock-documents/%d/submit", doc.Documents[0].ID)
	for attempt := 0; attempt < 2; attempt++ {
		receipt := serveMultilevelProductionJSON(t, e, http.MethodPost, receiptURL, map[string]any{})
		if receipt.Code != 200 {
			t.Fatalf("own reserved transfer posting: %s", receipt.Body.String())
		}
	}
	assertProductionFlowCount(t, pool, s, "material_batch_locations", "warehouse='wip' AND ((material_batch_id=1730 AND qty_g=10000) OR (material_batch_id=1731 AND qty_g=1765))", 2)

}
