package sales

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
)

func TestOrderVoucherVisibility(t *testing.T) {
	ed := &OrderEditData{ID: 15, PaymentVoucherAssetID: 18, PaymentVoucher: &app.SalesOrderAsset{ID: 18, Kind: "payment_voucher", ObjectKey: "sales_order_assets/payment_voucher/proof.png"}}
	if data := customerEditDataForAPI(ed, false); data["payment_voucher"] == nil {
		t.Fatal("staff must see their voucher")
	}
	data := customerEditDataForAPI(ed, true)
	for _, k := range []string{"payment_voucher_asset_id", "payment_voucher"} {
		if _, ok := data[k]; ok {
			t.Errorf("customer received employee voucher field %q", k)
		}
	}
}

func TestERPPaymentVoucherFileRequiresLogin(t *testing.T) {
	root := t.TempDir()
	name := "付款 01 #2?%20.png"
	dir := filepath.Join(root, "sales_order_assets", "payment_voucher")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := "\x89PNG\r\n\x1a\nproof"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(support.BasicAuth("order", "secret", "public", nil), support.AuthorizationMiddleware(nil))
	registerSalesOrderSettingsRoutes(e, app.NewService(nil), root)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, loggedIn := range []bool{false, true} {
			req := httptest.NewRequest(method, "/assets/sales_order_assets/payment_voucher/"+url.PathEscape(name), nil)
			if loggedIn {
				req.SetBasicAuth("order", "secret")
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if !loggedIn {
				if rec.Code != http.StatusUnauthorized || rec.Body.String() == data {
					t.Fatalf("%s anonymous: %d", method, rec.Code)
				}
				continue
			}
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, no-store" || method == http.MethodGet && rec.Body.String() != data {
				t.Fatalf("%s authenticated: %d %v", method, rec.Code, rec.Header())
			}
		}
	}
}
