package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	employeehttp "orderapp/internal/interfaces/http/customerfulfillment"
	minihttp "orderapp/internal/interfaces/http/customerportal"
)

type directShipCustomerSession struct{ minihttp.Service }

func (directShipCustomerSession) Me(_ context.Context, token string) (portal.CurrentContext, error) {
	current := portal.CurrentContext{MiniUserID: 17, CurrentCustomerID: 501, Capabilities: []portal.Capability{{Code: portal.CapabilityDirectShip, Enabled: true}}}
	if token == "admin-preview.delegate" {
		current.AccountType = "preview"
		current.CanActForCustomer = true
		current.ActingEmployeeID = 701
		current.MiniUserID = 817
	}
	return current, nil
}

type scopedDirectShipTestSales struct{ salespg.Repository }

func (scopedDirectShipTestSales) OrderForm(context.Context, int64) (salesapp.OrderFormData, error) {
	return salesapp.OrderFormData{}, fmt.Errorf("direct ship loaded the global sales order form")
}

func TestDirectShipQuantityTiersPreviewAndSubmitAcrossChannels(t *testing.T) {
	f := newOnDemandFulfillmentEditFixture(t)
	ctx := context.Background()
	sales := salesapp.NewService(scopedDirectShipTestSales{salespg.NewRepository(f.pool, f.schema)})
	f.svc.UseSalesOrderService(sales)
	// A newer unbound version of the same spec must not enter the scoped catalog.
	if _, err := f.pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.bean_list_publications(list_type,version_no,status,owner_type,owner_key,publication_purpose,config_json,content_json,changelog,actor)
    SELECT list_type,'NEW-UNBOUND',status,owner_type,owner_key,publication_purpose,config_json,content_json,changelog,actor FROM %[1]s.bean_list_publications WHERE version_no='EDIT-ON-DEMAND'`, f.schema)); err != nil {
		t.Fatal(err)
	}
	tables, err := f.repo.CustomerOrderPriceTables(ctx, 501, "direct_ship")
	if err != nil || len(tables) != 1 {
		t.Fatalf("bindings %+v, error %v", tables, err)
	}
	form, err := sales.CustomerOrderCatalog(ctx, salesapp.CustomerOrderCatalogQuery{CustomerID: 501, PublicationIDs: []int64{tables[0].ID}})
	if err != nil || len(form.BeanListVersionOptions) == 0 {
		t.Fatalf("catalog options %+v, error %v", form.BeanListVersionOptions, err)
	}
	for _, option := range form.BeanListVersionOptions {
		if option.ID != tables[0].ID {
			t.Fatalf("unbound option %+v", option)
		}
	}
	for _, product := range form.Products {
		for _, tier := range product.Tiers {
			if tier.PublicationID > 0 && tier.PublicationID != tables[0].ID {
				t.Fatalf("unbound tier %+v", tier)
			}
		}
	}
	// The bound snapshot has the same spec identity on all three quantity rows.
	_, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.bean_list_publications SET content_json=jsonb_build_object('price_rows',(
		SELECT jsonb_agg((content_json->'price_rows'->0) || jsonb_build_object('min_qty',lo,'max_qty',hi,'final_unit_price',price) ORDER BY lo)
		FROM (VALUES (1,23,61),(24,47,55),(48,NULL,51)) AS t(lo,hi,price)
	)) WHERE version_no='EDIT-ON-DEMAND'`, f.schema))
	if err != nil {
		t.Fatal(err)
	}
	edit, err := f.svc.FulfillmentOrderEdit(ctx, f.request.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("replacement line", func(t *testing.T) {
		cmd := editCommand(edit)
		cmd.Items[0].ItemID = 0
		cmd.Items[0].Qty = 23
		preview, err := f.svc.PreviewFulfillmentOrderEdit(ctx, cmd)
		if err != nil || len(preview.Items) != 1 || preview.Items[0].UnitPrice != 61 {
			t.Fatalf("new line price %+v, error %v", preview.Items, err)
		}
	})
	checkChannel := func(name, base string, qty int64, price float64) {
		t.Helper()
		t.Run(fmt.Sprintf("%s-%d-%g", name, qty, price), func(t *testing.T) {
			testDirectShipTierAPI(t, f, tables[0].ID, name, base, qty, price)
		})
	}
	const employee = "/api/customer-fulfillment/501/direct-ship"
	const mini = "/api/mini/direct-ship"
	checkChannel("employee", employee, 24, 55)
	checkChannel("customer", mini, 48, 51)
	// The active BOM has a new variant ID for the same 454g spec.
	// Keep the old variant on both the bound price row and its sales snapshot.
	_, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.bean_list_publications SET content_json=jsonb_build_object('price_rows',(
        SELECT jsonb_agg(jsonb_set(content_json->'price_rows'->0,'{effective_sales_spec,bom_variant_id}','3420')
          || jsonb_build_object('bom_variant_id',3420,'min_qty',lo,'max_qty',hi,'final_unit_price',price) ORDER BY lo)
        FROM (VALUES (1,23,55),(24,47,49),(48,NULL,46)) AS t(lo,hi,price)
    )) WHERE version_no='EDIT-ON-DEMAND'`, f.schema))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := f.svc.MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "on_demand"})
	if err != nil || len(catalog.ProductFamilies) != 1 {
		t.Fatalf("catalog %+v error %v", catalog, err)
	}
	specs := catalog.ProductFamilies[0]["specs"].([]map[string]any)
	if len(specs) != 1 || specs[0]["bom_spec_id"] != int64(7031) || specs[0]["bom_variant_id"] != int64(7032) {
		t.Fatalf("catalog must select current published variant: %+v", specs)
	}
	tablePreview, err := f.svc.MiniOrderPriceTablePreview(ctx, app.MiniOrderPriceTablePreviewQuery{CustomerID: 501, UsageCode: "direct_ship"})
	if err != nil || len(tablePreview.Rows) != 3 || tablePreview.Rows[0].BomVariantID != 7032 || tablePreview.Rows[0].PublicationID != tables[0].ID {
		t.Fatalf("table preview %+v err %v", tablePreview, err)
	}
	checkChannel("employee", employee, 1, 55)
	checkChannel("employee", employee, 24, 49)
	checkChannel("customer", mini, 48, 46)
	checkChannel("delegate", mini, 23, 55)
}

func testDirectShipTierAPI(t *testing.T, f fulfillmentEditFixture, boundPublicationID int64, channel, base string, qty int64, expectedPrice float64) {
	t.Helper()
	ctx := context.Background()
	token := "test-session"
	if channel == "delegate" {
		token = "admin-preview.delegate"
	}
	e := echo.New()
	if channel == "employee" {
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				c.Set("employee_id", int64(703))
				c.Set("operator_employee", "测试员工")
				return next(c)
			}
		})
		employeehttp.RegisterRoutes(e, employeehttp.Dependencies{CustomerFulfillment: f.svc})
	} else {
		minihttp.RegisterRoutes(e, minihttp.Dependencies{CustomerPortal: directShipCustomerSession{}, CustomerFulfillment: f.svc})
	}
	cmd := app.MiniDirectShipCommand{FreightProtocol: "deferred_freight_v1", FulfillmentMode: "on_demand", IdempotencyKey: fmt.Sprintf("TIER-%s-%d-%g", channel, qty, expectedPrice), RecipientName: "测试", RecipientPhone: "13800000000", Province: "云南省", City: "大理市", DetailAddress: "测试路1号", Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: qty}}}
	call := func(path string, want int, out any) {
		t.Helper()
		body, err := json.Marshal(struct {
			app.MiniDirectShipCommand
			CustomerID int64  `json:"customer_id"`
			EmployeeID int64  `json:"employee_id"`
			Actor      string `json:"actor"`
		}{cmd, 502, 999, "wrong-actor"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, base+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		start := time.Now()
		e.ServeHTTP(rec, req)
		t.Logf("%s %s %v", channel, path, time.Since(start).Round(time.Millisecond))
		if rec.Code != want {
			t.Fatalf("%s got %d: %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	badStatus := http.StatusBadRequest
	if channel != "employee" {
		badStatus = http.StatusConflict
	}
	cmd.Items[0].SalesUnit = "盒"
	var rejection map[string]string
	call("/preview", badStatus, &rejection)
	if !strings.Contains(rejection["error"], "单位") || !strings.Contains(rejection["error"], "重新选择") {
		t.Errorf("wrong unit should explain how to correct the order: %v", rejection)
	}
	cmd.Items[0].SalesUnit = "袋"
	cmd.Items[0].BomVariantID = 3420
	call("/preview", http.StatusBadRequest, &rejection)
	cmd.Items[0].BomVariantID = 7032
	var p app.MiniDirectShipPreview
	call("/preview", 200, &p)
	total := float64(qty) * expectedPrice
	if !p.CanSubmit || len(p.Items) != 1 || p.Items[0].UnitPrice != expectedPrice || p.TotalAmount != total {
		t.Fatalf("preview %+v", p)
	}
	cmd.PriceQuoteToken, cmd.FeeQuoteToken = p.PriceQuoteToken, p.FeeQuoteToken
	var result app.MiniDirectShipRequest
	call("/requests", 201, &result)
	var price, amount float64
	var publicationID, variantID int64
	if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT unit_price,line_total,bean_list_publication_id,bom_variant_id FROM %s.order_items WHERE order_id=$1", f.schema), result.OrderID).Scan(&price, &amount, &publicationID, &variantID); err != nil || variantID != 7032 || price != expectedPrice || amount != total || publicationID != boundPublicationID {
		t.Fatalf("saved %v/%v error %v", price, amount, err)
	}

	if channel == "delegate" {
		var matched int
		err := f.pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.customer_direct_ship_requests r
             JOIN %[1]s.orders o ON o.id=$2 AND o.customer_id=r.customer_id
             JOIN %[1]s.audit_logs a ON a.entity_id=r.id AND a.entity_type='customer_direct_ship_request'
             WHERE r.id=$1 AND r.customer_id=501 AND r.employee_id=701 AND r.mini_user_id=817
             AND a.action='submit' AND a.actor='employee:701' AND r.created_by=a.actor`, f.schema), result.ID, result.OrderID).Scan(&matched)
		if err != nil || matched != 1 {
			t.Fatalf("delegated order attribution: matches=%d err=%v", matched, err)
		}
	}
}
