package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func (directShipCustomerSession) Me(context.Context, string) (portal.CurrentContext, error) {
	return portal.CurrentContext{MiniUserID: 17, CurrentCustomerID: 501, Capabilities: []portal.Capability{{Code: portal.CapabilityDirectShip, Enabled: true}}}, nil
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
	form, err := sales.CustomerOrderCatalog(ctx, 501, []int64{tables[0].ID})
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
	for _, ch := range []struct {
		name, base string
		qty        int64
		price      float64
	}{{"employee", "/api/customer-fulfillment/501/direct-ship", 24, 55}, {"customer", "/api/mini/direct-ship", 48, 51}} {
		t.Run(ch.name, func(t *testing.T) {
			e := echo.New()
			if ch.name == "employee" {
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
			cmd := app.MiniDirectShipCommand{FreightProtocol: "deferred_freight_v1", FulfillmentMode: "on_demand", IdempotencyKey: "TIER-" + ch.name, RecipientName: "测试", RecipientPhone: "13800000000", Province: "云南省", City: "大理市", DetailAddress: "测试路1号", Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: ch.qty}}}
			call := func(path string, want int, out any) {
				t.Helper()
				body, err := json.Marshal(cmd)
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(http.MethodPost, ch.base+path, bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer test-session")
				rec := httptest.NewRecorder()
				start := time.Now()
				e.ServeHTTP(rec, req)
				t.Logf("%s %s %v", ch.name, path, time.Since(start).Round(time.Millisecond))
				if rec.Code != want {
					t.Fatalf("%s got %d: %s", path, rec.Code, rec.Body.String())
				}
				if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
					t.Fatal(err)
				}
			}
			var p app.MiniDirectShipPreview
			call("/preview", 200, &p)
			total := float64(ch.qty) * ch.price
			if !p.CanSubmit || len(p.Items) != 1 || p.Items[0].UnitPrice != ch.price || p.TotalAmount != total {
				t.Fatalf("preview %+v", p)
			}
			cmd.PriceQuoteToken, cmd.FeeQuoteToken = p.PriceQuoteToken, p.FeeQuoteToken
			var result app.MiniDirectShipRequest
			call("/requests", 201, &result)
			var price, amount float64
			var publicationID int64
			if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT unit_price,line_total,bean_list_publication_id FROM %s.order_items WHERE order_id=$1", f.schema), result.OrderID).Scan(&price, &amount, &publicationID); err != nil || price != ch.price || amount != total || publicationID != tables[0].ID {
				t.Fatalf("saved %v/%v error %v", price, amount, err)
			}
		})
	}
}
