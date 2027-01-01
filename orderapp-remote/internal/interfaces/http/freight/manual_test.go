package freight

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestManualFreightRequiresExplicitValidInput(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, nil, "unused", nil)
	const base = `{"order_id":7,"customer_id":3,"tracking_no":"SF789"`
	for _, tc := range []struct{ action, body string }{
		{"preview", base + "}"}, {"preview", base + `,"actual_cents":null}`},
		{"preview", base + `,"actual_cents":-1}`}, {"preview", base + `,"actual_cents":1.2}`},
		{"preview", base + `,"actual_cents":1000000000000}`},
		{"preview", `{"order_id":7,"customer_id":3,"tracking_no":"SF1、SF2","actual_cents":100}`},
		{"preview", `{"order_id":7,"tracking_no":"SF1","actual_cents":100}`},
		{"confirm", base + `,"actual_cents":0}`},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/settings/logistics/manual-freight/"+tc.action, strings.NewReader(tc.body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Fatalf("body %s: got %d %s", tc.body, rec.Code, rec.Body)
		}
	}
}
