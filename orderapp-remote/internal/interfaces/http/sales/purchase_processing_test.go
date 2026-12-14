package sales

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	app "orderapp/internal/application/sales"
	"strings"
	"testing"
)

type purchaseQuoteRepository struct {
	catalogFormRepository
	got app.PurchaseProcessingRequest
}

func (r *purchaseQuoteRepository) PopulatePurchaseProcessingOptions(context.Context, int64, []app.ProductBOMSpecOption) error {
	return nil
}
func (r *purchaseQuoteRepository) FactoryProcessingRoutes(context.Context, int64, int64, int64) ([]app.PurchaseProcessingRoute, error) {
	return nil, nil
}
func (r *purchaseQuoteRepository) QuotePurchaseProcessing(_ context.Context, v app.PurchaseProcessingRequest) (app.PurchaseProcessingQuote, error) {
	r.got = v
	return app.PurchaseProcessingQuote{Token: "server", PurchaseProcessingEstimate: app.PurchaseProcessingEstimate{InputGrams: 908, WholeUnits: 8, Bags: 90}, Fee: 108}, nil
}
func TestPurchaseQuoteHTTPRequiresEmployeeAndMapsSalesAndProcessingSeparately(t *testing.T) {
	repo := &purchaseQuoteRepository{}
	for _, allowed := range []bool{false, true} {
		e := echo.New()
		if allowed {
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error { c.Set("basic_auth_admin", true); return next(c) }
			})
		}
		registerOrderAPI(e, app.NewService(repo), nil)
		req := httptest.NewRequest("POST", "/api/order/purchase-processing/quote", strings.NewReader(`{"customer_id":7,"product_id":1,"bom_spec_id":230,"bom_variant_id":3420,"purchased_units":10,"processed_units":2,"target_variant_id":1923}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if !allowed {
			if rec.Code != 401 || repo.got.CustomerID != 0 {
				t.Fatalf("匿名试算 %d", rec.Code)
			}
			continue
		}
		var q app.PurchaseProcessingQuote
		if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != 200 || repo.got.Processed != 2 || repo.got.Purchased != 10 || repo.got.TargetVariantID != 1923 || q.Fee != 108 || q.InputGrams != 908 {
			t.Fatalf("试算 %d %s %+v", rec.Code, rec.Body.String(), repo.got)
		}
	}
}
