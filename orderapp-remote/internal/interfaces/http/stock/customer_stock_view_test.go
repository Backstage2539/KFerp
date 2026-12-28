package stock

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	stockapp "orderapp/internal/application/stock"
)

type customerStockQueryRepo struct {
	*fakeStockRepo
	id int64
	q  string
}

func (r *customerStockQueryRepo) ListLedger(_ context.Context, q stockapp.LedgerQuery) (stockapp.LedgerResult, error) {
	r.id, r.q = q.CustomerID, q.Q
	return stockapp.LedgerResult{}, nil
}
func (r *customerStockQueryRepo) ListBatches(_ context.Context, q stockapp.BatchQuery) (stockapp.BatchResult, error) {
	r.id, r.q = q.CustomerID, q.Q
	return stockapp.BatchResult{}, nil
}
func (r *customerStockQueryRepo) ListMaterialBatches(_ context.Context, q stockapp.MaterialBatchQuery) (stockapp.MaterialBatchResult, error) {
	r.id, r.q = q.CustomerID, q.Q
	return stockapp.MaterialBatchResult{}, nil
}
func (r *customerStockQueryRepo) ListOutboundLogs(_ context.Context, q stockapp.OutboundLogQuery) (stockapp.OutboundLogResult, error) {
	r.id, r.q = q.CustomerID, q.Q
	return stockapp.OutboundLogResult{}, nil
}
func (r *customerStockQueryRepo) ListWarehouseInventory(_ context.Context, q stockapp.WarehouseInventoryQuery) (stockapp.WarehouseInventoryResult, error) {
	r.id, r.q = q.CustomerID, q.Q
	return stockapp.WarehouseInventoryResult{}, nil
}

func TestCustomerStockViewFiltersStayIndependentOfSearch(t *testing.T) {
	repo := &customerStockQueryRepo{fakeStockRepo: &fakeStockRepo{}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{Stock: stockapp.NewService(repo)})
	for _, endpoint := range []string{"batches", "material-batches", "ledger", "outbound-logs", "warehouse-inventory"} {
		for _, tc := range []struct {
			query  string
			want   int64
			status int
		}{
			{"&customer_id=12", 12, 200}, {"", 0, 200}, {"&customer_id=bad", 0, 400},
		} {
			repo.id = -1
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock/"+endpoint+"?q=abc"+tc.query, nil))
			if rec.Code != tc.status || (tc.status == 200 && (repo.id != tc.want || repo.q != "abc")) || (tc.status == 400 && repo.id != -1) {
				t.Fatalf("%s%s: status %d owner=%d search=%s", endpoint, tc.query, rec.Code, repo.id, repo.q)
			}
		}
	}
}
