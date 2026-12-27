package customerportal

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v4"
	sales "orderapp/internal/application/sales"
)

func TestMiniEmployeeVoucherPreview(t *testing.T) {
	root := t.TempDir()
	dir := "sales_order_assets/payment_voucher/"
	if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\n" + "image data")
	pdf := []byte("%PDF-1.5\n")
	for key, data := range map[string][]byte{dir + "付款 #1.png": png, dir + "proof.pdf": pdf, dir + "other.html": []byte("<html>"), "outside.png": png} {
		if err := os.WriteFile(filepath.Join(root, key), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "outside.png"), filepath.Join(root, dir, "link.png")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode string
		want int
	}{
		{"image", 200}, {"pdf", 200}, {"anonymous", 401}, {"customer", 403}, {"no-read", 403}, {"other-order", 404}, {"missing", 404}, {"unbound", 404}, {"mismatched", 404}, {"kind", 404}, {"traversal", 404}, {"symlink", 404}, {"html", 415},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			portal := employeePortalService()
			portal.me.Permissions = []string{"orders.read"}
			asset := &sales.SalesOrderAsset{Kind: "payment_voucher", ID: 11, ObjectKey: dir + "付款 #1.png", ContentType: "application/octet-stream"}
			ed := &sales.OrderEditData{ID: 42, CustomerID: 8, PaymentVoucherAssetID: 11, PaymentVoucher: asset}
			fake := &miniEmployeeSalesFake{listResult: &sales.OrderListResult{Rows: []sales.OrderRow{{ID: 42, CustomerID: 8}}}, orderFormResult: &sales.OrderFormData{EditData: ed}}
			wantData, wantType := png, "image/png"
			switch tc.mode {
			case "pdf":
				asset.ObjectKey = dir + "proof.pdf"
				wantType = "application/pdf"
				wantData = pdf
			case "customer":
				portal.me.AccountType = "customer"
			case "no-read":
				portal.me.Permissions = []string{"stock.read"}
			case "other-order":
				fake.listResult.Rows = nil
			case "missing":
				asset.ObjectKey = dir + "absent.png"
			case "unbound":
				ed.PaymentVoucher = nil
			case "mismatched":
				ed.PaymentVoucherAssetID = 12
			case "kind":
				asset.Kind = "seal"
			case "traversal":
				asset.ObjectKey = dir + "../../outside.png"
			case "symlink":
				asset.ObjectKey = dir + "link.png"
			case "html":
				asset.ObjectKey = dir + "other.html"
			}
			e := echo.New()
			registerMiniEmployeePaymentVoucherAPI(e, portal, fake, root)
			req := httptest.NewRequest(http.MethodGet, "/api/mini/employee/orders/42/payment-voucher?asset_id=999", nil)
			if tc.mode != "anonymous" {
				req.Header.Set("Authorization", "Bearer token")
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d want %d body %q", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == 200 {
				if !bytes.Equal(rec.Body.Bytes(), wantData) || rec.Header().Get("Content-Type") != wantType || rec.Header().Get("Cache-Control") != "private, no-store" || fake.listQuery.Scope != "mine" || fake.listQuery.EmployeeID != 7 {
					t.Fatalf("wrong file, scope or headers: %v, %v", fake.listQuery, rec.Header())
				}
			} else if bytes.Contains(rec.Body.Bytes(), png) {
				t.Fatal("unexpected file")
			}
		})
	}
}
