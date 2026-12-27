package support

import (
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"
)

const paymentVoucherDir = "sales_order_assets/payment_voucher/"

func isPaymentVoucherPath(requestPath string) bool {
	return strings.HasPrefix(path.Clean(strings.TrimPrefix(requestPath, "/app")), "/assets/"+paymentVoucherDir)
}

// ServePaymentVoucher is called after ERP permission or employee order scope checks.
// Use the bytes as the source of truth, since phone uploads often have no MIME type.
func ServePaymentVoucher(c echo.Context, assetDir, key string) error {
	c.Response().Header().Set("Cache-Control", "private, no-store")
	name, ok := strings.CutPrefix(key, paymentVoucherDir)
	if !ok || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return c.NoContent(http.StatusNotFound)
	}
	filePath := filepath.Join(assetDir, filepath.FromSlash(key))
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		return c.NoContent(http.StatusNotFound)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return c.NoContent(http.StatusNotFound)
	}
	defer f.Close()
	var buf [512]byte
	n, _ := f.Read(buf[:])
	kind := http.DetectContentType(buf[:n])
	switch kind {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp", "application/pdf":
	default:
		return c.NoContent(http.StatusUnsupportedMediaType)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	header := c.Response().Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set(echo.HeaderContentType, kind)
	http.ServeContent(c.Response(), c.Request(), name, info.ModTime(), f)
	return nil
}
