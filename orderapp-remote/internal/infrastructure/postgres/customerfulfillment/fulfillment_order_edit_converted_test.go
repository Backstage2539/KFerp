package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
	domain "orderapp/internal/domain/freight"
	sp "orderapp/internal/infrastructure/postgres/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestFulfillmentOrderEditConvertedSaleKeepsFreight(t *testing.T) {
	f := newFulfillmentEditFixture(t)
	ctx := context.Background()
	id := f.request.OrderID
	v, err := f.svc.FulfillmentOrderEdit(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	q := v.Fees
	q.Freight.Protocol = domain.OrderProtocol
	q.Freight.Policy.Scene = "sale"
	q.Freight.ChargeMode = "auto_current"
	q.Freight.Status = "auto_current"
	q.Freight.CurrentReceivableCents = 2710
	q.Freight.Token = domain.Token(*q.Freight)
	q.ShippingFeeCents = 2710
	q.ServiceFeeCents = 0
	q.FeeQuoteToken = app.FulfillmentFeeQuoteToken(q)
	err = pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		for _, s := range []struct {
			sql  string
			args []any
		}{
			{"ALTER TABLE %s.orders ADD COLUMN IF NOT EXISTS resolution_credit_cents bigint DEFAULT 0, ADD COLUMN IF NOT EXISTS resolution_shipping_credit_cents bigint DEFAULT 0", nil},
			{"UPDATE %s.customer_fee_items SET amount=0 WHERE source_type='order' AND source_id=$1 AND fee_type='direct_ship_service'", []any{id}},
			{"UPDATE %s.fulfillment_order_fee_snapshots SET quote_json=$2 WHERE order_id=$1", []any{id, q}},
			{"UPDATE %s.order_freight_snapshots SET snapshot_json=$2 WHERE order_id=$1", []any{id, q.Freight}},
			{"UPDATE %s.orders SET total_amount=120,shipping_amount=27.10,grand_total=147.10,resolution_credit_cents=12000 WHERE id=$1", []any{id}},
			{"UPDATE %s.order_items SET unit_price=30,line_total=120,line_total_before_discount=120 WHERE order_id=$1", []any{id}},
		} {
			if _, err := tx.Exec(ctx, fmt.Sprintf(s.sql, f.schema), s.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(703))
			c.Set("actor", "employee:703")
			return next(c)
		}
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: salesapp.NewService(sp.NewRepository(f.pool, f.schema)), Authz: fulfillmentEditTestAuthz{}, FulfillmentEditor: f.svc})
	path := fmt.Sprintf("/api/orders/%d/fulfillment", id)
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		return w
	}
	w := send("GET", path, nil)
	if w.Code != 200 {
		t.Fatalf("load converted order: %d %s", w.Code, w.Body.String())
	}
	var got app.FulfillmentOrderEditContext
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.CanEdit || got.PriceOnly || !strings.Contains(got.EditBlockReason, "保留原运费") || got.GoodsTotalCents != 0 || len(got.Items) != 1 || got.Items[0].Qty != 4 || got.Items[0].UnitPrice != 0 || got.Items[0].LineAmount != 0 || got.Items[0].BaseLineAmount != 0 || got.Fees.ShippingFeeCents != 2710 || got.Fees.ServiceFeeCents != 0 || got.Freight == nil || !got.Freight.EditLocked || got.Freight.ServiceFeeCents != 0 || got.Freight.DueFreightCents != 2710 {
		t.Fatalf("invalid projection %s", w.Body.String())
	}
	c := editCommand(got)
	c.Items[0].Qty++
	w = send("POST", path+"/preview", c)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "保留原运费") {
		t.Fatalf("preview %d %s", w.Code, w.Body.String())
	}
	c = editCommand(got)
	c.PreviewToken = "stale"
	c.ReceiverName = "修改收件人"
	w = send("PATCH", path, c)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "保留原运费") {
		t.Fatalf("patch %d %s", w.Code, w.Body.String())
	}
	w = send("PATCH", fmt.Sprintf("/api/orders/%d/recipient", id), map[string]any{"customer_id": got.CustomerID, "edit_revision": got.EditRevision, "receiver_name": c.ReceiverName, "receiver_phone": got.ReceiverPhone, "receiver_address": got.ReceiverAddress})
	if w.Code != 409 || !strings.Contains(w.Body.String(), "保留原运费") {
		t.Fatalf("recipient %d %s", w.Code, w.Body.String())
	}
	var intact bool
	if err = f.pool.QueryRow(ctx, fmt.Sprintf("SELECT o.receiver_name<>$2 AND o.grand_total=147.10 AND o.shipping_amount=27.10 AND i.line_total=120 FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id WHERE o.id=$1", f.schema), id, c.ReceiverName).Scan(&intact); err != nil || !intact {
		t.Fatal("original sale changed", err)
	}
	if _, err = f.pool.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET resolution_credit_cents=11999 WHERE id=$1", f.schema), id); err != nil {
		t.Fatal(err)
	}
	if w = send("GET", path, nil); w.Code != 400 || !strings.Contains(w.Body.String(), "费用快照无效") {
		t.Fatalf("partial credit %d %s", w.Code, w.Body.String())
	}
}
