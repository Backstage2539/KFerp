package support

import (
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	"orderapp/internal/application/authz"
	"testing"
)

func TestPaymentVoucherAccess(t *testing.T) {
	const route = "/assets/sales_order_assets/"
	for _, tc := range []struct {
		role, file string
		want       int
	}{
		{"anonymous", "payment_code/qr.png", 200},
		{"anonymous", "payment_voucher/receipt.png", 401},
		{"anonymous", "payment_code/../payment_voucher/receipt.png", 401},
		{"orders.read", "payment_voucher/receipt.png", 200},
		{"finance.read", "payment_voucher/receipt.png", 200},
		{"stock.read", "payment_voucher/receipt.png", 403},
		{"customer", "payment_voucher/receipt.png", 403},
		{"admin", "payment_voucher/receipt.png", 200},
	} {
		t.Run(tc.role+tc.file, func(t *testing.T) {
			e := echo.New()
			actor := authz.Actor{Permissions: []string{tc.role}}
			if tc.role == "customer" {
				actor.AccountType = AccountTypeChannelCustomer
				actor.Permissions = []string{"orders.read"}
			}
			if tc.role == "anonymous" || tc.role == "admin" {
				e.Use(BasicAuth("order", "secret", "public", nil))
			} else {
				e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c echo.Context) error { c.Set("employee_id", int64(9)); return next(c) }
				})
			}
			e.Use(AuthorizationMiddleware(&fakeAuthzService{actor: actor}))
			e.GET(route+"*", func(c echo.Context) error { return c.NoContent(http.StatusOK) })
			req := httptest.NewRequest(http.MethodGet, route+tc.file, nil)
			if tc.role == "admin" {
				req.SetBasicAuth("order", "secret")
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d want %d", rec.Code, tc.want)
			}
		})
	}
}
