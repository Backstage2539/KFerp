package sales

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	salesapp "orderapp/internal/application/sales"

	"github.com/labstack/echo/v4"
)

type templateEditorRepo struct {
	fakeBillingSalesRepository
	saved []salesapp.SaveOutsourceTemplateCommand
}

func (*templateEditorRepo) ListProcessingOperationOptions(context.Context) ([]salesapp.ProcessingOperationOption, error) {
	return []salesapp.ProcessingOperationOption{{ID: 8, Name: "烘焙"}}, nil
}

func (*templateEditorRepo) ListProcessingFactoryMaterialOptions(context.Context) ([]salesapp.ProcessingMaterialOption, error) {
	return []salesapp.ProcessingMaterialOption{{ID: 9, Name: "厂供生豆", Unit: "kg"}}, nil
}

func (r *templateEditorRepo) SaveOutsourceTemplate(_ context.Context, cmd salesapp.SaveOutsourceTemplateCommand) error {
	r.saved = append(r.saved, cmd)
	return nil
}

func TestOutsourceTemplateEditorAPI(t *testing.T) {
	repo := &templateEditorRepo{}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("operator_employee", "价格维护员")
			return next(c)
		}
	})
	registerOutsourceSettingsRoutes(e, salesapp.NewService(repo))
	type response struct {
		OK         bool
		Error      string
		Rows       []salesapp.OutsourceTemplate
		Operations []salesapp.ProcessingOperationOption
		Materials  []salesapp.ProcessingMaterialOption
	}
	request := func(method, body string, status int) response {
		t.Helper()
		req := httptest.NewRequest(method, "/api/outsource/templates", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var result response
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != status || result.OK != (status == http.StatusOK) {
			t.Fatalf("%s status=%d response=%s", method, rec.Code, rec.Body)
		}
		return result
	}

	list := request(http.MethodGet, "", http.StatusOK)
	if len(list.Rows) != 1 || list.Rows[0].CurrentVersionNo != 2 || len(list.Rows[0].Rules) != 1 ||
		len(list.Operations) != 1 || list.Operations[0].ID != 8 || len(list.Materials) != 1 || list.Materials[0].ID != 9 || list.Materials[0].Unit != "kg" {
		t.Fatalf("missing template or editor options: %+v", list)
	}
	const draft = `{"name":" 新模板 ","is_default":true,"roast_unit_price":5,"rules":[
        {"name":"烘焙","fee_type":"roasting","basis":"actual_output_kg","operation_id":8,"billing_unit":"kg","unit_price":8,"tiers":[{"min_quantity":0,"unit_price":8},{"min_quantity":10,"unit_price":7.5}]},
        {"name":"原料","fee_type":"material","basis":"factory_material_consumed","material_id":9,"billing_unit":"kg","unit_price":24.5`
	const withMaterialTier = draft + `,"tiers":[{"min_quantity":0,"unit_price":24.5}]}]}`
	bad := request(http.MethodPost, withMaterialTier, http.StatusBadRequest)
	if !strings.Contains(bad.Error, "固定单价") || len(repo.saved) != 0 {
		t.Fatalf("unexpected material pricing validation: %+v saved=%d", bad, len(repo.saved))
	}
	request(http.MethodPost, draft+`}]}`, http.StatusOK)
	if len(repo.saved) != 1 {
		t.Fatalf("published %d times", len(repo.saved))
	}
	got := repo.saved[0]
	if got.Name != "新模板" || !got.IsDefault || got.Actor != "价格维护员" || got.RoastUnitPrice != 5 || len(got.Rules) != 2 {
		t.Fatalf("template command %+v", got)
	}
	roast, material := got.Rules[0], got.Rules[1]
	if roast.OperationID != 8 || len(roast.Tiers) != 2 || roast.Tiers[1].MinQuantity != 10 || roast.Tiers[1].UnitPrice != 7.5 ||
		material.MaterialID != 9 || material.UnitPrice != 24.5 || len(material.Tiers) != 0 {
		t.Fatalf("rules %+v", got.Rules)
	}
}
