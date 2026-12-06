package productcreator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authzapp "orderapp/internal/application/authz"
	app "orderapp/internal/application/productcreator"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type publisherAuthz struct {
	support.AuthzService
	actor authzapp.Actor
}

func (a publisherAuthz) ActorByEmployeeID(context.Context, int64) (authzapp.Actor, error) {
	return a.actor, nil
}

type publicationRecorder struct{ calls []int64 }

func (p *publicationRecorder) EnableProcessingForRun(_ context.Context, id int64, _ string) ([]int64, error) {
	p.calls = append(p.calls, id)
	return []int64{88}, nil
}

func TestEnableProcessingForPublishedRunRequiresSettingsWrite(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		permissions := []string{"products.write"}
		if allowed {
			permissions = append(permissions, "settings.write")
		}
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				c.Set("employee_id", int64(12))
				return next(c)
			}
		})
		publisher := &publicationRecorder{}
		RegisterRoutes(e, Dependencies{Creator: app.NewService(&memoryRepository{}), Authz: publisherAuthz{actor: authzapp.Actor{Name: "员工", Permissions: permissions}}, ProcessingPublication: publisher})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/product-creator/runs/72/enable-processing", nil))
		if allowed {
			if rec.Code != http.StatusOK || len(publisher.calls) != 1 || publisher.calls[0] != 72 || !strings.Contains(rec.Body.String(), `"processing_type_ids":[88]`) {
				t.Fatalf("authorized publication %d %q %v", rec.Code, rec.Body.String(), publisher.calls)
			}
		} else if rec.Code != http.StatusForbidden || len(publisher.calls) != 0 {
			t.Fatalf("unauthorized request reached publication: %d %q %v", rec.Code, rec.Body.String(), publisher.calls)
		}
	}
}
