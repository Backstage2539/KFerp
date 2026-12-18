package customer

import (
	"bytes"
	"github.com/labstack/echo/v4"
	"mime/multipart"
	"net/http/httptest"
	customerapp "orderapp/internal/application/customer"
	"testing"
)

func TestOperationNoteRejectsInvalidImageAtomically(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{Customer: customerapp.NewService(&fakeCustomerRepo{})})
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("revision", "0")
	form.WriteField("text", "自定义背标")
	form.WriteField("keep", "[]")
	f, _ := form.CreateFormFile("images", "bad.png")
	f.Write([]byte("invalid image"))
	form.Close()
	req := httptest.NewRequest("PUT", "/api/customers/1/operation-notes/2", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("invalid image response %d %s", rec.Code, rec.Body.String())
	}
}
