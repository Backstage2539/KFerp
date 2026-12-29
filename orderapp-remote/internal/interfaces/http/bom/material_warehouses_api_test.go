package bom

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	bomapp "orderapp/internal/application/bom"
)

func TestBOMMaterialWarehousesRequireOwner(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{Bom: bomapp.NewService(&apiFakeRepo{})})
	for _, query := range []string{"", "?owner_customer_id=", "?owner_customer_id=-1", "?owner_customer_id=x", "?owner_customer_id=0&owner_customer_id=41"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bom/material-warehouses"+query, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("query %q: status=%d want=400", query, rec.Code)
		}
	}
}
