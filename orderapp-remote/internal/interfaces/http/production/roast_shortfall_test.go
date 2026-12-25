package production

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/production"
)

type roastShortfallRepository struct {
	app.Repository
	confirmed app.ConfirmRoastShortfallCommand
}

func (r *roastShortfallRepository) ConfirmRoastShortfall(_ context.Context, c app.ConfirmRoastShortfallCommand) error {
	r.confirmed = c
	return nil
}
func TestConfirmRoastShortfallAPI(t *testing.T) {
	e := echo.New()
	r := &roastShortfallRepository{}
	registerWorkOrderAPI(e, app.NewService(r))
	for _, v := range []struct {
		body   string
		status int
	}{{`{"suggested":98}`, 400}, {`{"suggested":120,"note":"核对实产后调量"}`, 200}} {
		req := httptest.NewRequest(http.MethodPost, "/api/produce/work-orders/9/confirm-roast-shortfall", strings.NewReader(v.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != v.status {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	if r.confirmed.ID != 9 || r.confirmed.Suggested != 120 || r.confirmed.Note == "" {
		t.Fatal(r.confirmed)
	}
}
