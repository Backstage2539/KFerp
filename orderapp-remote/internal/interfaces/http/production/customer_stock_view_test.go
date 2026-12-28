package production

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	stockapp "orderapp/internal/application/stock"

	"github.com/labstack/echo/v4"
)

func TestCustomerStockDocumentDetailOnlyIncludesMatchingLines(t *testing.T) {
	repo := &stockDocumentAPIRepo{detail: stockapp.StockDocumentDetail{
		StockDocumentRow: stockapp.StockDocumentRow{ItemCount: 3, TotalQtyUnits: 21, TotalCost: 101},
		Items: []stockapp.StockDocumentItemRow{
			{OwnerCustomerID: 11, ItemName: "甲豆", QtyUnits: 2, TotalCost: 10},
			{TargetOwnerCustomerID: 11, ItemName: "转入甲", QtyUnits: 3, TotalCost: 12},
			{OwnerCustomerID: 12, ItemName: "乙豆", QtyUnits: 16, TotalCost: 79, CostUnavailable: true},
		},
	}}
	e := echo.New()
	registerStockEntryAPI(e, nil, stockapp.NewService(repo))
	for _, tc := range []struct {
		query  string
		status int
		want   []string
	}{
		{"?customer_id=11", 200, []string{"甲豆", "转入甲", "\"total_qty_units\":5", "\"total_cost\":22", "\"item_count\":2"}},
		{"?customer_id=13", 404, nil},
		{"?customer_id=invalid", 400, nil},
		{"", 200, []string{"甲豆", "乙豆", "转入甲", "\"total_qty_units\":21"}},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock-documents/11"+tc.query, nil))
		body := rec.Body.String()
		if rec.Code != tc.status || (tc.query != "" && strings.Contains(body, "乙豆")) {
			t.Fatalf("detail %s status=%d body=%s", tc.query, rec.Code, body)
		}
		for _, want := range tc.want {
			if !strings.Contains(body, want) {
				t.Fatalf("missing %s in %s", want, body)
			}
		}
	}
}

type customerDocumentQueryRepo struct {
	*stockDocumentAPIRepo
	query stockapp.StockDocumentQuery
}

func (r *customerDocumentQueryRepo) ListStockDocuments(_ context.Context, q stockapp.StockDocumentQuery) (stockapp.StockDocumentResult, error) {
	r.query = q
	return stockapp.StockDocumentResult{}, nil
}

func TestCustomerStockDocumentListScopesSearchAndPagination(t *testing.T) {
	repo := &customerDocumentQueryRepo{stockDocumentAPIRepo: &stockDocumentAPIRepo{}}
	e := echo.New()
	registerStockEntryAPI(e, nil, stockapp.NewService(repo))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock-documents?customer_id=11&q=SE&limit=50&offset=100", nil))
	if rec.Code != 200 || repo.query.CustomerID != 11 || repo.query.Q != "SE" || repo.query.Limit != 50 || repo.query.Offset != 100 {
		t.Fatalf("status %d query %+v", rec.Code, repo.query)
	}
}
