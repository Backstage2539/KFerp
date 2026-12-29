package bom

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	bomapp "orderapp/internal/application/bom"

	"github.com/labstack/echo/v4"
)

type ownerTemplateRepo struct {
	*apiFakeRepo
	bomapp.ProductionBomSpecRepository
	templates []bomapp.ProductionBomSpecTemplate
}

func (r *ownerTemplateRepo) ListProductionBomSpecTemplates(context.Context, ...int64) ([]bomapp.ProductionBomSpecTemplate, error) {
	return r.templates, nil
}
func (r *ownerTemplateRepo) GetProductionBomSpecTemplate(_ context.Context, id, _ int64) (bomapp.ProductionBomSpecTemplate, error) {
	return r.templates[id-1], nil
}

func TestSpecTemplateOwnerAPI(t *testing.T) {
	repo := &ownerTemplateRepo{apiFakeRepo: &apiFakeRepo{}, templates: []bomapp.ProductionBomSpecTemplate{
		{ID: 1, OwnerCustomerID: 0}, {ID: 2, OwnerCustomerID: 41}, {ID: 3, OwnerCustomerID: 42},
	}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{Bom: bomapp.NewService(repo)})
	for _, tc := range []struct {
		query  string
		status int
		ids    []int64
	}{
		{"", 200, []int64{1, 2, 3}},
		{"?owner_customer_id=0", 200, []int64{1}},
		{"?owner_customer_id=42", 200, []int64{3}},
		{"?owner_customer_id=42&include_factory=true", 200, []int64{1, 3}},
		{"?owner_customer_id=43", 200, []int64{}},
		{"?owner_customer_id=-1", 400, nil},
		{"?owner_customer_id=invalid", 400, nil},
		{"/2?owner_customer_id=42", 404, nil},
		{"/3?owner_customer_id=42", 200, nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/production-bom-spec-templates"+tc.query, nil))
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d", rec.Code, tc.status)
			}
			if rec.Code == http.StatusNotFound && !strings.Contains(rec.Body.String(), "规格与包材模板") {
				t.Fatalf("unexpected template name: %s", rec.Body.String())
			}
			if tc.ids == nil {
				return
			}
			var rows []bomapp.ProductionBomSpecTemplate
			if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rows == nil || len(rows) != len(tc.ids) {
				t.Fatalf("expected ids %v, got %s", tc.ids, rec.Body.String())
			}
			for i, id := range tc.ids {
				if rows[i].ID != id {
					t.Fatalf("expected ids %v, got %s", tc.ids, rec.Body.String())
				}
			}
		})
	}
}

func (r *ownerTemplateRepo) RolloutBomIDsForOwner(_ context.Context, owner int64) (map[int64]bool, error) {
	return map[int64]bool{1: owner == 41, 2: owner == 42}, nil
}
func (r *ownerTemplateRepo) PreviewSpecTemplateRollout(context.Context, int64) (bomapp.TemplateRolloutPreview, error) {
	return bomapp.TemplateRolloutPreview{Rows: []bomapp.TemplateRolloutRow{{BomID: 1}, {BomID: 2}}}, nil
}
func (r *ownerTemplateRepo) ApplySpecTemplateRollout(context.Context, bomapp.TemplateRolloutCommand) (bomapp.TemplateRolloutResult, error) {
	return bomapp.TemplateRolloutResult{}, nil
}
func TestSpecTemplateOwnerRolloutAPI(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{Bom: bomapp.NewService(&ownerTemplateRepo{apiFakeRepo: &apiFakeRepo{}})})
	prefix := "/api/production-bom-spec-template-versions/7/rollout"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", prefix+"-preview?owner_customer_id=42", nil))
	var preview bomapp.TemplateRolloutPreview
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil || len(preview.Rows) != 1 || preview.Rows[0].BomID != 2 {
		t.Errorf("unexpected owner preview %s", rec.Body.String())
	}
	for _, tc := range []struct {
		id     int
		status int
	}{{1, 400}, {2, 200}} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", prefix+"?owner_customer_id=42", strings.NewReader(fmt.Sprintf(`{"targets":[{"bom_id":%d,"expected_version_id":8}]}`, tc.id)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		e.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("bom %d got %d: %s", tc.id, rec.Code, rec.Body.String())
		}
	}
}
