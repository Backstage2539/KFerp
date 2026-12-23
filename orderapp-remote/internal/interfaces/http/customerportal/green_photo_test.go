package customerportal

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math/rand"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

type testPhotoStore struct {
	GreenBatchStore
	data []byte
	mime string
}

func (s *testPhotoStore) Photo(context.Context, string) (string, []byte, error) {
	return s.mime, s.data, nil
}
func (s *testPhotoStore) AddPhoto(_ context.Context, _, mime string, data []byte) (string, error) {
	s.mime = mime
	s.data = data
	return "photo", nil
}

func TestGreenPhotoDelivery(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1400, 1000))
	rng := rand.New(rand.NewSource(812))
	rng.Read(img.Pix)
	var original bytes.Buffer
	if err := png.Encode(&original, img); err != nil {
		t.Fatal(err)
	}
	store := &testPhotoStore{mime: "image/png", data: original.Bytes()}
	portal := employeePortalService()
	portal.me.Permissions = []string{"green_batches.write"}
	e := echo.New()
	registerGreenBatches(e, portal, store)
	endpoint := "/api/mini/employee/green/photos"
	get := func(suffix string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", endpoint+"/photo"+suffix, nil)
		req.Header.Set("Authorization", "Bearer test")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	checkCompact := func(t *testing.T, mime string, data []byte) {
		t.Helper()
		if len(data) >= 300000 || len(data) == 0 {
			t.Fatalf("compact size %d, source %d", len(data), original.Len())
		}
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
		if mime != "image/jpeg" || err != nil || kind != "jpeg" || cfg.Width*5 != cfg.Height*7 {
			t.Fatalf("invalid compact photo %s %v %v", mime, cfg, err)
		}
		t.Logf("source=%d B compact=%d B dimensions=%dx%d", original.Len(), len(data), cfg.Width, cfg.Height)
	}
	t.Run("legacy display", func(t *testing.T) {
		rec := get("?view=compact")
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		checkCompact(t, rec.Header().Get("Content-Type"), rec.Body.Bytes())
		if !bytes.Equal(get("").Body.Bytes(), original.Bytes()) {
			t.Fatal("legacy original changed")
		}
	})
	t.Run("new upload", func(t *testing.T) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "photo.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(original.Bytes()); err != nil {
			t.Fatal(err)
		}
		form.Close()
		req := httptest.NewRequest("POST", endpoint, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Authorization", "Bearer test")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 201 {
			t.Fatal(rec.Code)
		}
		checkCompact(t, store.mime, store.data)
		if !bytes.Equal(get("?view=compact").Body.Bytes(), store.data) {
			t.Fatal("compact image re-encoded")
		}
	})
}
