package bom

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	bomapp "orderapp/internal/application/bom"
	bomhttp "orderapp/internal/interfaces/http/bom"
)

func TestSpecTemplateOwnerScopePostgres(t *testing.T) {
	ctx, pool, schema := newPR600SpecTemplatePublishTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_spec_templates(code,name,owner_customer_id)
	    VALUES ('f','A',0),('b','B',41),('c','C',42)`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	for _, tc := range []struct{ filter, want []int64 }{
		{nil, []int64{0, 41, 42}}, {[]int64{0}, []int64{0}},
		{[]int64{42}, []int64{42}}, {[]int64{42, 0}, []int64{0, 42}},
		{[]int64{43}, []int64{}},
	} {
		rows, err := repo.ListProductionBomSpecTemplatesForOwners(ctx, tc.filter)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, row := range rows {
			got = append(got, row.OwnerCustomerID)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("owners %v got %v, want %v", tc.filter, got, tc.want)
		}
	}
}

func TestSpecTemplateOwnerRolloutPostgres(t *testing.T) {
	f, version := newRolloutFixture(t)
	factory, err := f.repo.RolloutBomIDsForOwner(f.ctx, 0)
	if err != nil || !factory[f.first.ID] {
		t.Fatalf("missing factory BOM: %v %v", factory, err)
	}
	other := int64(42)
	customer, err := f.repo.RolloutBomIDsForOwner(f.ctx, other)
	if err != nil || customer[f.first.ID] {
		t.Fatalf("unexpected customer BOM: %v %v", customer, err)
	}
	cmd := bomapp.TemplateRolloutCommand{OwnerCustomerID: &other, VersionID: version, Targets: []bomapp.TemplateRolloutTarget{{BomID: f.first.ID, ExpectedVersionID: f.first.LatestVersionID}}, Actor: "test"}
	res, err := f.repo.ApplySpecTemplateRollout(f.ctx, cmd)
	if err != nil || len(res.Rows) != 1 || res.Rows[0].Status != "failed" || !strings.Contains(res.Rows[0].Reason, "归属") {
		t.Fatalf("scope guard: %+v %v", res, err)
	}
}

func TestSpecTemplateOwnerSameNameAndAuditPostgres(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customers(id,name) VALUES(41,'甲'),(42,'乙')", schema)); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	for _, owner := range []int64{0, 41, 42} {
		template, err := repo.CreateProductionBomSpecTemplate(ctx, bomapp.CreateProductionBomSpecTemplateCommand{Name: "挂耳包装", OwnerCustomerID: owner, Actor: "template-owner"})
		if err != nil || template.OwnerCustomerID != owner {
			t.Fatalf("create for owner %d: %+v %v", owner, template, err)
		}
		var logged int64
		err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((meta->>'owner_customer_id')::bigint,-1)
			FROM %s.audit_logs WHERE entity_type='production_bom_spec_template' AND entity_id=$1 AND action='create'`, schema), template.ID).Scan(&logged)
		if err != nil || logged != owner {
			t.Errorf("owner %d logged as %d: %v", owner, logged, err)
		}
		rows, err := repo.ListProductionBomSpecTemplatesForOwners(ctx, []int64{owner})
		if err != nil || len(rows) != 1 || rows[0].ID != template.ID {
			t.Fatalf("scoped lookup for owner %d: %+v %v", owner, rows, err)
		}
		rows, err = repo.ListProductionBomSpecTemplates(ctx, template.Versions[0].ID)
		if err != nil || len(rows) != 1 || rows[0].ID != template.ID {
			t.Fatalf("version lookup for owner %d: %+v %v", owner, rows, err)
		}
	}
}

func TestSpecTemplateOwnerDraftAPIRequiresMatchingOutputPostgres(t *testing.T) {
	f, version := newRolloutFixture(t)
	if _, err := f.pool.Exec(f.ctx, fmt.Sprintf(`
		UPDATE %[1]s.production_bom_spec_templates SET owner_customer_id=41;
		UPDATE %[1]s.products SET customer_id=41 WHERE id=%[2]d;
		INSERT INTO %[1]s.products(id,name,customer_id) VALUES(8101,'其他客户商品',42),(8102,'同客户商品',41);
	`, f.schema, f.productID)); err != nil {
		t.Fatal(err)
	}
	var material int64
	if err := f.pool.QueryRow(f.ctx, fmt.Sprintf("SELECT main_input_material_id FROM %s.production_bom_versions WHERE id=$1", f.schema), f.second.LatestVersionID).Scan(&material); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	bomhttp.RegisterRoutes(e, bomhttp.Dependencies{Bom: bomapp.NewService(f.repo)})
	body := fmt.Sprintf(`{"name":"挂耳","output_type":"product","output_product_id":8101,"specification_mode":"spec_group","output_qty":1,"version_id":%d,"source_version_id":%d,"spec_template_version_id":%d,"main_input_material_id":%d}`, f.second.LatestVersionID, f.first.LatestVersionID, version, material)
	const ownerError = "规格与包材模板不属于该商品的客户"
	for _, tc := range []struct {
		method     string
		id         int64
		path, body string
		status     int
		wantError  string
	}{
		{http.MethodPut, f.second.ID, "", body, 400, ownerError},
		{http.MethodPut, f.second.ID, "/draft-workspace", body, 400, ownerError},
		{http.MethodPost, f.first.ID, "/replacement-draft", body, 400, ownerError},
		{http.MethodPut, f.first.ID, "/draft-workspace", strings.Replace(body, "8101", fmt.Sprint(f.productID), 1), 400, "草稿版本不属于当前 BOM"},
		{http.MethodPut, f.second.ID, "", strings.Replace(body, "8101", "8102", 1), 200, ""},
	} {
		req := httptest.NewRequest(tc.method, fmt.Sprintf("/api/production-boms/%d%s", tc.id, tc.path), strings.NewReader(tc.body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.wantError) {
			t.Errorf("%s %s: %d %.130s", tc.method, req.URL.Path, rec.Code, rec.Body.String())
		}
	}
	var count int
	if err := f.pool.QueryRow(f.ctx, fmt.Sprintf("SELECT count(*) FROM %s.production_boms WHERE output_product_id=8101", f.schema)).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cross-owner output persisted: %d %v", count, err)
	}
}
