package customerfulfillment

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	app "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
	salespg "orderapp/internal/infrastructure/postgres/sales"
)

// Count work on the actual SQL path, independent of test machine speed.
type confirmationQueries struct {
	processing, commercial, details int
}

func (q *confirmationQueries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	switch {
	case strings.Contains(d.SQL, "purchase_processing->>'default_grams'"):
		q.processing++
	case strings.Contains(d.SQL, "FROM applicable_publications") && len(d.Args) > 1 && d.Args[1] == "commercial":
		q.commercial++
	case strings.Contains(d.SQL, "SELECT id, request_no, status, recipient_name"):
		q.details++
	}
	return ctx
}
func (*confirmationQueries) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOnDemandConfirmationQueries(t *testing.T) {
	f := newOnDemandFulfillmentEditFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_fulfillment_settings
        SET purchase_processing=jsonb_set(purchase_processing,'{enabled}','true') WHERE customer_id=501;
        INSERT INTO %[1]s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id)
        SELECT customer_id,'product_order',product_type_key,publication_id
        FROM %[1]s.customer_order_price_table_bindings WHERE customer_id=501 AND usage_code='direct_ship'`, f.schema)); err != nil {
		t.Fatal(err)
	}
	var queries confirmationQueries
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = &queries
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := app.NewService(NewRepository(pool, f.schema))
	svc.UseSalesOrderService(salesapp.NewService(salespg.NewRepository(pool, f.schema)))
	check := func(stage string, want confirmationQueries) {
		t.Helper()
		if queries != want {
			t.Errorf("%s queries %+v, want %+v", stage, queries, want)
		}
		queries = confirmationQueries{}
	}
	cat, err := svc.MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "on_demand"})
	if err != nil || len(cat.ProductFamilies) != 1 {
		t.Fatalf("catalog families=%d err=%v", len(cat.ProductFamilies), err)
	}
	check("catalog", confirmationQueries{commercial: 1})
	cmd := app.MiniDirectShipCommand{
		CustomerID: 501, FreightProtocol: "deferred_freight_v1", FulfillmentMode: "on_demand",
		IdempotencyKey: "TEST-PERF-1", Actor: "employee:703", RecipientName: "测试", RecipientPhone: "13800000000",
		Province: "云南省", City: "大理市", DetailAddress: "测试路1号",
		Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: 4}},
	}
	start := time.Now()
	preview, err := svc.PreviewMiniDirectShip(ctx, cmd)
	if err != nil || !preview.CanSubmit || preview.TotalAmount != 120 {
		t.Fatalf("preview amount=%v err=%v", preview.TotalAmount, err)
	}
	t.Logf("preview %v", time.Since(start))
	check("preview", confirmationQueries{commercial: 1})
	cmd.PriceQuoteToken, cmd.FeeQuoteToken = preview.PriceQuoteToken, preview.FeeQuoteToken
	start = time.Now()
	saved, err := svc.SubmitMiniDirectShip(ctx, cmd)
	if err != nil || saved.OrderID == 0 || len(saved.Packages) != 1 {
		t.Fatalf("submit id=%d err=%v", saved.OrderID, err)
	}
	t.Logf("submit %v", time.Since(start))
	check("submit", confirmationQueries{commercial: 1, details: 1})
	replay, err := svc.SubmitMiniDirectShip(ctx, cmd)
	if err != nil || replay.ID != saved.ID || replay.TotalAmount != saved.TotalAmount || replay.OrderID != saved.OrderID {
		t.Fatalf("replay id=%d total=%v err=%v", replay.ID, replay.TotalAmount, err)
	}
	check("replay", confirmationQueries{details: 1})
	if _, err = svc.MiniProductOrderCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501}); err != nil {
		t.Fatal(err)
	}
	check("product order", confirmationQueries{commercial: 1, processing: 1})
	// The existing line and the replacement catalog both support processing.
	if _, err = svc.FulfillmentOrderEdit(ctx, saved.OrderID); err != nil {
		t.Fatal(err)
	}
	if queries.processing != 2 {
		t.Fatalf("edit processing lookups=%d, want 2", queries.processing)
	}
}
