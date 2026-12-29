package production

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	app "orderapp/internal/application/production"
	stockapp "orderapp/internal/application/stock"
	postgrescustomerportal "orderapp/internal/infrastructure/postgres/customerportal"
	prodpg "orderapp/internal/infrastructure/postgres/production"
	stockpg "orderapp/internal/infrastructure/postgres/stock"
)

func TestProcessingDraftCannotTransferAnotherPlansReservedMaterial(t *testing.T) {
	pool, s := newProductionFlowTestDB(t)
	ctx := context.Background()
	seedMultilevelMaterialOutputFlow(t, ctx, pool, s)
	if err := postgrescustomerportal.EnsureSchema(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	seedProductionFlowWIPBatch(t, ctx, pool, s, 1730, 30, "BEANS", "生豆", 10000)
	seedProductionFlowWIPBatch(t, ctx, pool, s, 1720, 20, "PACK", "包装袋", 0)
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 UPDATE %[1]s.material_batch_locations SET warehouse='raw_materials' WHERE material_batch_id IN(1720,1730);
 UPDATE %[1]s.material_batch_locations SET qty_units=700 WHERE material_batch_id=1720;
 UPDATE %[1]s.material_batches SET remaining_units=700,qty_units=700 WHERE id=1720;
 UPDATE %[1]s.materials SET is_semi_finished=true,purchase_price=0 WHERE id=10;
 INSERT INTO %[1]s.production_bom_version_items(version_id,material_id,component_type,consume_unit,qty_per_unit,ratio_pct) VALUES(200,20,'material','unit',645,0);`, s))
	e := newProductionFlowTestEcho(pool, s)
	registerStockEntryAPI(e, app.NewService(prodpg.NewRepository(pool, s)), stockapp.NewService(stockpg.NewRepository(pool, s)))
	r := loadLegacyMaterialDraft(t, pool, s, e, 1)
	var p app.ProductionPlanDetail
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &p) != nil || len(p.ComponentSources) != 2 {
		t.Fatal(r.Body.String())
	}
	var pack, beans app.ProductionPlanComponentSource
	for _, source := range p.ComponentSources {
		if source.ComponentID == 20 {
			pack = source
		} else {
			beans = source
		}
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 INSERT INTO %[1]s.customers(id,name,active) VALUES(310,'测试客户',true);
 UPDATE %[1]s.production_plan_items SET processing_request_item_id=20,customer_id=310 WHERE id=%[2]d;
 UPDATE %[1]s.production_plan_component_sources SET allocation_mode='manual',allocations_json='[{"warehouse":"raw_materials","owner_customer_id":310,"qty_units":645}]' WHERE component_id=20;
 UPDATE %[1]s.materials SET owner_customer_id=310 WHERE id IN(20,30);
 UPDATE %[1]s.material_batches SET owner_customer_id=310 WHERE id IN(1720,1730);
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,target_product_id,target_qty,status)
 VALUES(19,310,'CP-19',1,1,'submitted');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_id,production_plan_id,production_plan_item_id,status)
 VALUES(20,19,1,%[3]d,%[2]d,'planned');
 INSERT INTO %[1]s.customer_processing_material_reservations(
   request_id,request_item_id,customer_id,source_owner_type,source_customer_id,source_warehouse_code,
   production_plan_id,production_plan_item_id,material_id,required_g,reserved_g,required_units,reserved_units)
 VALUES(19,20,310,'customer',310,'raw_materials',%[3]d,%[2]d,20,0,0,645,645),
       (19,20,310,'customer',310,'raw_materials',%[3]d,%[2]d,30,1250,1250,0,0);`, s, pack.ProductionPlanItemID, p.ID))
	base := fmt.Sprintf("/api/production-plans/%d", p.ID)
	options := func(source int64) app.PlanMaterialTransferOptions {
		t.Helper()
		var opt app.PlanMaterialTransferOptions
		result := serveMultilevelProductionJSON(t, e, http.MethodGet, fmt.Sprintf("%s/material-transfer-options?source_id=%d", base, source), nil)
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &opt) != nil {
			t.Fatal(result.Body.String())
		}
		return opt
	}
	if opt := options(pack.ID); len(opt.Options) != 1 || opt.Options[0].TransferableUnits != 700 {
		t.Fatalf("own reservation should remain transferable: %+v", opt)
	}
	currentToken := func() string {
		t.Helper()
		r := serveMultilevelProductionJSON(t, e, http.MethodGet, base, nil)
		var current app.ProductionPlanDetail
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &current) != nil {
			t.Fatal(r.Body.String())
		}
		return current.DraftToken
	}
	create := func(sourceID int64, batch string, grams, units int64) int64 {
		t.Helper()
		body := map[string]any{"draft_token": currentToken(), "idempotency_key": "move-" + batch,
			"items": []map[string]any{{"source_id": sourceID, "warehouse": "raw_materials", "owner_customer_id": 310,
				"batches": []map[string]any{{"batch_code": batch, "qty_units": units, "qty_g": grams}}}}}
		r := serveMultilevelProductionJSON(t, e, http.MethodPost, base+"/material-transfers", body)
		var transfer app.PlanMaterialTransferResult
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &transfer) != nil || len(transfer.Documents) != 1 {
			t.Fatal(r.Body.String())
		}
		return transfer.Documents[0].ID
	}
	draft := create(pack.ID, "PACK", 0, 600)
	// A second plan once overwrote the plan columns while leaving the old work
	// order intact. Even spare stock in this warehouse must not mask that conflict.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 INSERT INTO %[1]s.production_plans(id,plan_no,status) VALUES(41,'P41','submitted');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,customer_id,processing_request_item_id) VALUES(266,41,310,20);
 INSERT INTO %[1]s.work_orders(id,work_order_no,production_plan_id,production_plan_item_id,status) VALUES(186,'OLD',41,266,'released');
 UPDATE %[1]s.customer_processing_material_reservations SET work_order_id=186 WHERE material_id=20;`, s))
	if opt := options(pack.ID); len(opt.Options) != 0 || len(opt.Warehouses) != 0 || !strings.Contains(opt.Source.AdjustmentMessage, "代加工预留") {
		t.Errorf("cross-plan reservation was offered: %+v", opt)
	}
	if opt := options(beans.ID); len(opt.Options) != 1 || opt.Options[0].TransferableG != 10000 {
		t.Errorf("unrelated source was blocked: %+v", opt)
	}
	// Automatic preview should keep unrelated lines. A manually selected
	// batch for the remaining 45 units cannot bypass the ownership check.
	cmd := app.PlanMaterialTransferCommand{DraftToken: currentToken(), IdempotencyKey: "extra-pack"}
	r = serveMultilevelProductionJSON(t, e, http.MethodPost, base+"/material-transfers/preview", cmd)
	var preview app.PlanMaterialTransferPreview
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &preview) != nil || len(preview.Groups) != 1 || len(preview.Unavailable) != 1 || preview.Unavailable[0].SourceID != pack.ID || !strings.Contains(preview.Unavailable[0].Reason, "代加工预留") {
		t.Errorf("unexpected preview %d: %s", r.Code, r.Body.String())
	}
	cmd.Items = []app.PlanMaterialTransferItem{{SourceID: pack.ID, Warehouse: "raw_materials", OwnerCustomerID: 310, Batches: []app.PlanMaterialTransferBatch{{BatchCode: "PACK", QtyUnits: 45}}}}
	r = serveMultilevelProductionJSON(t, e, http.MethodPost, base+"/material-transfers", cmd)
	if r.Code < 400 || r.Code >= 500 || !strings.Contains(r.Body.String(), "代加工预留") {
		t.Errorf("manual transfer returned %d: %s", r.Code, r.Body.String())
	}
	r = serveMultilevelProductionJSON(t, e, http.MethodPost, fmt.Sprintf("/api/stock-documents/%d/submit", draft), map[string]any{})
	if r.Code < 400 || r.Code >= 500 || !strings.Contains(r.Body.String(), "代加工预留") {
		t.Fatalf("cross-plan draft posting returned %d: %s", r.Code, r.Body.String())
	}
	assertProductionFlowCount(t, pool, s, "material_batch_locations", "material_batch_id=1720 AND warehouse='raw_materials' AND qty_units=700", 1)
	assertProductionFlowCount(t, pool, s, "stock_entries", fmt.Sprintf("id=%d AND status='draft'", draft), 1)

	// A different material on the same request can still move. Replaying
	// a confirmed document after a later conflict must not move stock again.
	confirmed := create(beans.ID, "BEANS", 1250, 0)
	confirm := func() {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, http.MethodPost, fmt.Sprintf("/api/stock-documents/%d/submit", confirmed), map[string]any{})
		if res.Code != 200 {
			t.Fatal(res.Body.String())
		}
		assertProductionFlowCount(t, pool, s, "material_batch_locations", "material_batch_id=1730 AND warehouse='wip' AND qty_g=1250", 1)
	}
	confirm()
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.customer_processing_material_reservations SET production_plan_id=41 WHERE material_id=30", s))
	if opt := options(beans.ID); opt.Source.AdjustmentMessage == "" || len(opt.PendingDocuments) != 1 || opt.PendingDocuments[0].Status != "submitted" {
		t.Fatalf("missing plan conflict or confirmed document: %+v", opt)
	}
	confirm()
}
