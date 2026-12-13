package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	employeehttp "orderapp/internal/interfaces/http/customerfulfillment"
	minihttp "orderapp/internal/interfaces/http/customerportal"
)

type directShipCustomerSession struct{ minihttp.Service }

func (directShipCustomerSession) Me(context.Context, string) (portal.CurrentContext, error) {
	return portal.CurrentContext{MiniUserID: 17, CurrentCustomerID: 501, Capabilities: []portal.Capability{{Code: portal.CapabilityDirectShip, Enabled: true}}}, nil
}

func TestDirectShipQuantityTiersPreviewAndSubmitAcrossChannels(t *testing.T) {
	f := newOnDemandFulfillmentEditFixture(t)
	ctx := context.Background()
	// The bound snapshot has the same spec identity on all three quantity rows.
	_, err := f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.bean_list_publications SET content_json=jsonb_build_object('price_rows',(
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
				e.ServeHTTP(rec, req)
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
			if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT unit_price,line_total FROM %s.order_items WHERE order_id=$1", f.schema), result.OrderID).Scan(&price, &amount); err != nil || price != ch.price || amount != total {
				t.Fatalf("saved %v/%v error %v", price, amount, err)
			}
		})
	}
}
