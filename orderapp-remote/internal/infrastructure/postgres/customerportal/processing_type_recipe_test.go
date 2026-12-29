package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	productionapp "orderapp/internal/application/production"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	"orderapp/internal/infrastructure/postgres/productcreator"
	dbprod "orderapp/internal/infrastructure/postgres/production"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	httpfulfillment "orderapp/internal/interfaces/http/customerfulfillment"
)

// Exercises the public request entry points, including first use with no generated product or BOM.
func TestPublishedTypeCreatesCustomerRecipeOnlyOnSuccessfulSubmission(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	if err := manufacturing.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := dbsales.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec(`INSERT INTO %s.product_unit_definitions(code,name,unit_type,active) VALUES('袋','袋','package',true) ON CONFLICT(code) DO UPDATE SET active=true,deleted_at=NULL`)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)`, f.CustomerID)
	exec(`INSERT INTO %s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('RAW','客户生豆仓','raw',true,true,$1)`, f.CustomerID)
	exec(`UPDATE %s.materials SET kind='green_bean',owner_customer_id=$1 WHERE id=$2`, f.CustomerID, f.BeanID)
	exec(`UPDATE %s.materials SET kind='packaging' WHERE id=$1`, f.BagID)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1,remaining_g=12000 WHERE material_id=$2`, f.CustomerID, f.BeanID)
	exec(`UPDATE %s.material_batch_locations SET warehouse='RAW',qty_g=12000 WHERE material_id=$1`, f.BeanID)
	route := func(name string) (int64, int64) {
		r := id(`INSERT INTO %s.process_routes(name,status) VALUES($1,'active') RETURNING id`, name)
		op := id(`INSERT INTO %s.manufacturing_operations(name) VALUES($1) RETURNING id`, name)
		w := id(`INSERT INTO %s.manufacturing_workstations(name) VALUES($1) RETURNING id`, name)
		unit := "kg"
		if name == "咖啡豆分装" || name == "制作挂耳" {
			unit = "袋"
		}
		cp := id(`INSERT INTO %s.manufacturing_workstation_capacities(workstation_id,name,batch_size_qty,batch_size_unit,standard_minutes) VALUES($1,$2,1,$3,30) RETURNING id`, w, name, unit)
		exec(`INSERT INTO %s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES($1,$2)`, w, op)
		step := id(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq,standard_cost_capacity_id) VALUES($1,$2,$3,1,$4) RETURNING id`, r, name, op, cp)
		return r, step
	}
	repo := NewRepository(pool, schema)
	if err := productcreator.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	publish := func(c app.ProcessingWorkOrderType) app.ProcessingWorkOrderType {
		t.Helper()
		c.AllCustomers = true
		published, e := repo.SaveWorkOrderType(ctx, c, true, "test")
		if e != nil {
			t.Fatalf("publish %s: %v", c.Name, e)
		}
		return published
	}
	roastRoute, roastStep := route("烘焙")
	roast := publish(app.ProcessingWorkOrderType{Name: "咖啡代烘焙", InputKind: "green", OutputKind: "bulk_roasted", OutputUnit: "kg", OutputGrams: 1000, YieldRate: .85, RouteID: roastRoute, OperationStepID: roastStep})
	cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "type-roast", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{WorkOrderTypeID: roast.ID, TypeVersionID: roast.VersionID, StockSource: &app.ProcessingStockSource{InventoryType: "green_bean", ItemID: f.BeanID}, Qty: 10}}
	preview, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || !preview.CanSubmit || preview.StockInput.RequiredG != 11765 || len(preview.Items[0].Operations) != 1 {
		t.Fatalf("roast preview %v, %v", preview, err)
	}
	countRecipes := func() int64 { return id(`SELECT count(*) FROM %s.customer_processing_type_recipes`) }
	if countRecipes() != 0 || id(`SELECT count(*) FROM %s.products WHERE sku_code LIKE 'CPO-%%'`) != 0 {
		t.Fatal("preview persisted BOM or product")
	}
	cmd.Qty = 11
	var short *app.ProcessingMaterialsUnavailableError
	if _, err = repo.CreateProcessingRequest(ctx, cmd); !errors.As(err, &short) {
		t.Fatalf("shortage: %v", err)
	}
	if countRecipes() != 0 || id(`SELECT count(*) FROM %s.products WHERE sku_code LIKE 'CPO-%%'`) != 0 {
		t.Fatal("failed request left partial generation")
	}
	cmd.Qty = 5
	type response struct {
		job app.ProcessingRequest
		err error
	}
	ch := make(chan response, 2)
	for i := 0; i < 2; i++ {
		go func(c app.CreateProcessingRequestCommand) {
			j, e := repo.CreateProcessingRequest(ctx, c)
			ch <- response{j, e}
		}(cmd)
	}
	first, second := <-ch, <-ch
	if first.err != nil || second.err != nil || first.job.ID != second.job.ID {
		t.Fatalf("concurrent first submissions: %+v / %+v", first, second)
	}
	job := first.job
	if job.WorkOrderTypeName != roast.Name || job.TypeVersionID != roast.VersionID || job.Items[0].BomVersionID <= 0 || job.Items[0].MaterialReservedG != 5883 {
		t.Fatalf("roast: %+v", job)
	}
	if origin := id(`SELECT source_spec_template_version_id FROM %s.production_bom_versions WHERE id=$1`, job.Items[0].BomVersionID); origin != roast.SpecTemplateVersionID {
		t.Fatalf("missing real template provenance: %d", origin)
	}
	if old, e := repo.CreateProcessingRequest(ctx, cmd); e != nil || old.ID != job.ID {
		t.Fatalf("replay: %v / %v", old.ID, e)
	}
	cmd.Qty = 1
	if _, e := repo.CreateProcessingRequest(ctx, cmd); !errors.Is(e, app.ErrProcessingRequestIdempotency) {
		t.Fatalf("mismatching replay: %v", e)
	}
	cmd.IdempotencyKey = "second-roast"
	next, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil || next.Items[0].BomVariantID != job.Items[0].BomVariantID || countRecipes() != 1 {
		t.Fatalf("reuse: %+v / %v", next, err)
	}
	legacy := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, Items: []app.ProcessingRequestItemCommand{{ProductID: job.Items[0].ProductID, BomSpecID: job.Items[0].BomSpecID, Qty: 1}}}
	if _, e := repo.PreviewProcessingRequest(ctx, legacy); !errors.Is(e, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("explicit product bypassed published type: %v", e)
	}
	other := id(`INSERT INTO %s.customers(name) VALUES('其他客户') RETURNING id`)
	exec(`INSERT INTO %s.customer_portal_profiles(customer_id,display_name) VALUES($1,'其他客户')`, other)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)`, other)
	bad := cmd
	bad.CustomerID = other
	if _, e := repo.PreviewProcessingRequest(ctx, bad); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) {
		t.Fatalf("foreign beans: %v", e)
	}
	roast.Name = "代客烘焙新版"
	updated, e := repo.SaveWorkOrderType(ctx, roast, true, "test")
	if e != nil || updated.VersionID == roast.VersionID {
		t.Fatalf("publish new type version: %+v %v", updated, e)
	}
	if _, e := repo.PreviewProcessingRequest(ctx, cmd); !errors.Is(e, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("stale publication: %v", e)
	}
	changed, e := repo.IncreaseProcessingRequest(ctx, app.ProcessingIncreaseCommand{RequestID: job.ID, ItemID: job.Items[0].ID, CustomerID: f.CustomerID, ExpectedQty: 5, Qty: 6, IdempotencyKey: "old-version-increase"})
	if e != nil || changed.TypeVersionID != job.TypeVersionID || changed.WorkOrderTypeName != job.WorkOrderTypeName || changed.Items[0].MaterialReservedG != 7059 {
		t.Fatalf("old version increase: %+v %v", changed, e)
	}
	futureCmd := cmd
	futureCmd.TypeVersionID = updated.VersionID
	futureCmd.Qty = 2
	futureCmd.IdempotencyKey = "future-roast-2"
	future, e := repo.CreateProcessingRequest(ctx, futureCmd)
	if e != nil {
		t.Fatal(e)
	}
	expected := app.ProcessingStockSource{InventoryType: "expected_roasted", ItemID: future.Items[0].ProductID, ProductID: future.Items[0].ProductID, BomSpecID: future.Items[0].BomSpecID, BomVariantID: future.Items[0].BomVariantID, SupplierRequestItemID: future.Items[0].ID}
	source := app.ProcessingStockSource{InventoryType: "finished_product", ItemID: job.Items[0].ProductID, ProductID: job.Items[0].ProductID, BomSpecID: job.Items[0].BomSpecID, BomVariantID: job.Items[0].BomVariantID}
	exec(`UPDATE %s.warehouses SET is_virtual=true WHERE code='PR600-CUSTOMER-FINISHED'`)
	exec(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES('ROAST-RECEIPT','finished_product',$1,$2,$3,$4,10000,10000)`, source.ProductID, source.BomSpecID, source.BomVariantID, f.CustomerID)
	exec(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_g) VALUES('finished_product',$1,$2,$3,$4,'ROAST-RECEIPT','PR600-CUSTOMER-FINISHED',10000)`, source.ProductID, source.BomSpecID, source.BomVariantID, f.CustomerID)
	// Two independent upstream roasts with the same product and frozen variant.
	smallRoasts := make([]app.ProcessingRequest, 2)
	for i := range smallRoasts {
		c := futureCmd
		c.Qty, c.IdempotencyKey = .1, fmt.Sprintf("rounding-roast-%d", i)
		small, e := repo.CreateProcessingRequest(ctx, c)
		if e != nil {
			t.Fatal(e)
		}
		smallRoasts[i] = small
	}
	for _, x := range []struct {
		kind, name string
		grams, qty int64
	}{{"bagged", "咖啡豆分装", 250, 8}, {"drip", "制作挂耳", 10, 196}} {
		r, step := route(x.name)
		template := id(`INSERT INTO %s.production_bom_spec_templates(code,name) VALUES($1,$2) RETURNING id`, x.kind, x.name)
		version := id(`INSERT INTO %s.production_bom_spec_template_versions(template_id,version_no,status,published_at) VALUES($1,'1','published',now()) RETURNING id`, template)
		spec := id(`INSERT INTO %s.production_bom_spec_template_variants(version_id,spec_key,name,inventory_unit,logistics_weight_g) VALUES($1,'one',$2,'袋',$3) RETURNING id`, version, fmt.Sprintf("%d g/袋", x.grams), x.grams+1)
		exec(`INSERT INTO %s.production_bom_spec_template_variant_items(variant_id,is_main_input,consume_unit,qty_per_unit) VALUES($1,true,'main_input_unit',$2)`, spec, float64(x.grams)/1000)
		exec(`INSERT INTO %s.production_bom_spec_template_variant_items(variant_id,material_id,consume_unit,qty_per_unit) VALUES($1,$2,'fixed_qty',1)`, spec, f.BagID)
		c := app.ProcessingWorkOrderType{Name: x.name, InputKind: "roasted", OutputKind: x.kind, OutputUnit: "袋", OutputGrams: x.grams, YieldRate: 1, RouteID: r, OperationStepID: step, SpecTemplateVersionID: version, SpecTemplateVariantID: spec}
		if x.kind == "drip" {
			c.GrindRouteID, c.GrindStepID = route("研磨")
			c.GrindYieldRate = .98
		}
		if x.kind == "drip" {
			price := id(`INSERT INTO %s.outsource_templates(name) VALUES('研磨与制袋价格') RETURNING id`)
			pv := id(`INSERT INTO %s.outsource_template_versions(template_id,version_no) VALUES($1,1) RETURNING id`, price)
			exec(`INSERT INTO %[1]s.outsource_template_rules(version_id,name,fee_type,basis,unit_price,pricing_json) SELECT $1,'研磨投料','labor','actual_input_kg',10,jsonb_build_object('operation_id',operation_id) FROM %[1]s.process_route_operations WHERE id=$2`, pv, c.GrindStepID)
			exec(`INSERT INTO %[1]s.outsource_template_rules(version_id,name,fee_type,basis,unit_price,pricing_json) SELECT $1,'制袋投料','processing','actual_input_kg',10,jsonb_build_object('operation_id',operation_id) FROM %[1]s.process_route_operations WHERE id=$2`, pv, c.OperationStepID)
			exec(`UPDATE %s.customer_portal_profiles SET processing_price_template_id=$1 WHERE customer_id=$2`, price, f.CustomerID)
		}
		c = publish(c)
		cmd.IdempotencyKey = x.kind
		cmd.ProcessingWorkOrderInput = app.ProcessingWorkOrderInput{WorkOrderTypeID: c.ID, TypeVersionID: c.VersionID, StockSource: &source, Qty: float64(x.qty)}
		p, e := repo.PreviewProcessingRequest(ctx, cmd)
		if e != nil || !p.CanSubmit || p.StockInput.RequiredG != 2000 {
			t.Fatalf("%s preview: %+v %v", x.name, p, e)
		}
		if x.kind == "bagged" {
			t.Run("ERP retains the customer's depleted roasted product only as a shortage", func(t *testing.T) {
				order := cmd
				order.IdempotencyKey, order.FulfillmentOrder = "depleted-roasted", true
				exec("UPDATE %s.stock_batches SET remaining_g=0 WHERE batch_code='ROAST-RECEIPT'")
				defer exec("UPDATE %s.stock_batches SET remaining_g=10000,quality_status='unchecked' WHERE batch_code='ROAST-RECEIPT'")
				if _, e := repo.PreviewProcessingRequest(ctx, cmd); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) {
					t.Fatalf("miniapp must retain its positive-stock rule: %v", e)
				}
				mini, e := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
				if e != nil {
					t.Fatal(e)
				}
				for _, typ := range mini {
					for _, s := range typ.Sources {
						if s.ProcessingStockSource == source {
							t.Fatal("depleted product leaked to miniapp list")
						}
					}
				}
				view, e := repo.PreviewProcessingRequest(ctx, order)
				if e != nil || !view.CanSubmit || view.MaterialsReady || view.StockInput == nil || view.StockInput.AvailableG != 0 || view.StockInput.RequiredG != 2000 {
					t.Fatalf("ERP should warn and allow a depleted source: %+v %v", view.StockInput, e)
				}
				handler := echo.New()
				handler.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c echo.Context) error {
						c.Set("employee_id", int64(9))
						c.Set("basic_auth_admin", true)
						return next(c)
					}
				})
				httpfulfillment.RegisterRoutes(handler, httpfulfillment.Dependencies{CustomerFulfillment: batchCustomerScope{upstreamCustomerScope{customer: f.CustomerID}}, SharedProcessing: app.NewService(repo, nil)})
				visible := func() bool {
					t.Helper()
					rec := httptest.NewRecorder()
					handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/customer-processing/internal/%d/work-order-types", f.CustomerID), nil))
					var body struct{ Rows []app.ProcessingWorkOrderType }
					if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
						t.Fatalf("ERP catalog: %d %s", rec.Code, rec.Body.String())
					}
					for _, typ := range body.Rows {
						if typ.ID != c.ID {
							continue
						}
						for _, s := range typ.Sources {
							if s.ProcessingStockSource == source {
								if s.AvailableQtyG != 0 {
									t.Fatalf("depleted source should have zero grams, got %d", s.AvailableQtyG)
								}
								return true
							}
						}
					}
					return false
				}
				if !visible() {
					t.Fatal("depleted source missing from ERP catalog")
				}
				cross := order
				cross.CustomerID = other
				if _, e := repo.PreviewProcessingRequest(ctx, cross); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) {
					t.Fatalf("another customer could select the source: %v", e)
				}
				altered := source
				altered.BomVariantID++
				forged := order
				forged.StockSource = &altered
				if _, e := repo.PreviewProcessingRequest(ctx, forged); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) {
					t.Fatalf("mismatched variant accessible: %v", e)
				}
				exec("UPDATE %s.stock_ledger_entries SET warehouse='RAW' WHERE source_batch_code='ROAST-RECEIPT'")
				if _, e := repo.PreviewProcessingRequest(ctx, order); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) || visible() {
					t.Fatalf("wrong warehouse accessible: %v", e)
				}
				exec("UPDATE %s.stock_ledger_entries SET warehouse='PR600-CUSTOMER-FINISHED' WHERE source_batch_code='ROAST-RECEIPT'")
				exec("UPDATE %s.stock_batches SET quality_status='hold' WHERE batch_code='ROAST-RECEIPT'")
				if _, e := repo.PreviewProcessingRequest(ctx, order); !errors.Is(e, app.ErrProcessingStockRouteUnavailable) || visible() {
					t.Fatalf("held batch accessible: %v", e)
				}
				exec("UPDATE %s.stock_batches SET quality_status='unchecked' WHERE batch_code='ROAST-RECEIPT'")
				pending, e := repo.CreateProcessingRequest(ctx, order)
				if e != nil || pending.Status != "awaiting_materials" || len(pending.Items) != 1 || pending.Items[0].MaterialReservedG != 0 {
					t.Fatalf("ERP submission: %q %v", pending.Status, e)
				}
				check := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, ManageBatches: true, ProductionPlanning: true, ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: pending.ID}}
				q, e := repo.PreviewProcessingRequest(ctx, check)
				if e != nil || q.CanSubmit || q.ProcessingPlan == nil || q.ProcessingPlan.ReadyQty != 0 {
					t.Fatalf("cannot plan while depleted: %v", e)
				}
				exec("UPDATE %s.stock_batches SET remaining_g=10000 WHERE batch_code='ROAST-RECEIPT'")
				q, e = repo.PreviewProcessingRequest(ctx, check)
				if e != nil || !q.CanSubmit || q.ProcessingPlan == nil || q.ProcessingPlan.ReadyQty != float64(x.qty) {
					t.Fatalf("production recheck after refill: %v", e)
				}
			})
		}
		j, e := repo.CreateProcessingRequest(ctx, cmd)
		if e != nil || j.WorkOrderTypeName != x.name || len(j.Items) != 1 {
			t.Fatalf("%s submit %+v %v", x.name, j, e)
		}
		if len(j.Items[0].Operations) != len(p.Items[0].Operations) {
			t.Fatalf("%s operations %+v, %+v", x.name, j.Items[0], p.Items[0])
		}
		if x.kind == "drip" {
			if p.PricingQuote == nil || j.PricingQuote == nil || p.PricingQuote.TotalAmount != 39.6 || j.PricingQuote.TotalAmount != 39.6 {
				t.Fatalf("expected 2kg grinding + 1.96kg packing: %+v / %+v", p.PricingQuote, j.PricingQuote)
			}
			key := fmt.Sprintf("product:%d:bom_spec:%d::customer:%d::target:%s", j.Items[0].ProductID, j.Items[0].BomSpecID, f.CustomerID, j.Items[0].TargetWarehouse)
			plan, e := dbprod.NewRepository(pool, schema).CreateProductionPlan(ctx, productionapp.CreateProductionPlanCommand{SourceType: "erp_order", CustomerID: f.CustomerID, From: "2020-01-01", To: "2099-01-01", Selected: map[string]bool{key: true}, Operator: "测试", RequestID: "plan-type-drip"})
			if e != nil || len(plan.Items) != 2 {
				t.Fatalf("typed grind + drip production plan: %+v %v", plan.Items, e)
			}
		}
		futureUse := cmd
		futureUse.StockSource = &expected
		futureUse.Qty = float64(x.qty) / 2
		wantRequired := int64(1000)
		if x.kind == "drip" {
			futureUse.Qty = 49
			wantRequired = 500
		}
		futureUse.IdempotencyKey = "use-future-" + x.kind
		fp, e := repo.PreviewProcessingRequest(ctx, futureUse)
		if e != nil || !fp.CanSubmit || fp.StockInput.RequiredG != wantRequired {
			t.Fatalf("future %s: %+v %v", x.kind, fp, e)
		}
		wantG := int64(2000)
		if x.kind == "drip" {
			wantG = 500
		}
		if fp.StockInput.AvailableG != wantG {
			t.Fatalf("future balance %s: %+v", x.kind, fp.StockInput)
		}
		fj, e := repo.CreateProcessingRequest(ctx, futureUse)
		if e != nil {
			t.Fatalf("use exact upstream: %v", e)
		}
		if linked := id(`SELECT supplier_request_item_id FROM %s.customer_processing_supply_reservations WHERE consumer_request_item_id=$1`, fj.Items[0].ID); linked != future.Items[0].ID {
			t.Fatalf("wrong upstream %d", linked)
		}
		if x.kind == "bagged" {
			// 1.5kg is received against a 2kg roast, 1kg was promised to packing.
			// This leaves 500g received and free, plus 500g expected and free.
			wh := future.Items[0].TargetWarehouse
			wo := id(`INSERT INTO %s.work_orders(work_order_no,status,output_type,output_product_id,customer_id) VALUES('WO-FUTURE','running','product',$1,$2) RETURNING id`, expected.ProductID, f.CustomerID)
			exec(`UPDATE %s.processing_job_request_items SET linked_work_order_id=$1 WHERE id=$2`, wo, expected.SupplierRequestItemID)
			entry := id(`INSERT INTO %s.stock_entries(entry_no,entry_type,status,work_order_id) VALUES('REC-FUTURE','finished_receipt','submitted',$1) RETURNING id`, wo)
			exec(`INSERT INTO %s.stock_entry_items(stock_entry_id,item_type,product_id,bom_spec_id,bom_variant_id,owner_customer_id,to_warehouse,qty_g) VALUES($1,'finished_product',$2,$3,$4,$5,$6,1500)`, entry, expected.ProductID, expected.BomSpecID, expected.BomVariantID, f.CustomerID, wh)
			batch := id(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES('FUTURE-RECEIPT','finished_product',$1,$2,$3,$4,1500,1500) RETURNING id`, expected.ProductID, expected.BomSpecID, expected.BomVariantID, f.CustomerID)
			exec(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_g) VALUES('finished_product',$1,$2,$3,$4,'FUTURE-RECEIPT',$5,1500)`, expected.ProductID, expected.BomSpecID, expected.BomVariantID, f.CustomerID, wh)
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			for range 2 {
				if e = dbprod.RecordCustomerProcessingSupplyBatchTx(ctx, tx, schema, wo, batch, f.CustomerID, wh); e != nil {
					_ = tx.Rollback(ctx)
					t.Fatal(e)
				}
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			types, e := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
			if e != nil {
				t.Fatal(e)
			}
			matches := map[string]int64{}
			for _, typ := range types {
				if typ.ID == c.ID {
					for _, s := range typ.Sources {
						if s.ItemID == expected.ItemID && (s.InventoryType != "expected_roasted" || s.SupplierRequestItemID == expected.SupplierRequestItemID) {
							matches[s.InventoryType] = s.AvailableQtyG
							if s.InventoryType == "expected_roasted" && s.SourceRequestNo != future.RequestNo {
								t.Fatalf("upstream number: %+v", s)
							}
						}
					}
				}
			}
			if matches["expected_roasted"] != 500 || matches["finished_product"] != 500 {
				t.Fatalf("partial receipts reused or counted twice: %v", matches)
			}
		}
		if x.kind == "drip" {
			verifyGrindReservationRounding(t, ctx, repo, cmd, expected, smallRoasts)
		}

		if x.kind == "drip" {
			futureUse.Qty = 1
			futureUse.IdempotencyKey = "exhausted-future"
			if p, e := repo.PreviewProcessingRequest(ctx, futureUse); e == nil && p.CanSubmit {
				t.Fatalf("reused future roast: %+v", p)
			}
		}
	}
}
