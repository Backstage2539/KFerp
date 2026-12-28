package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	authzapp "orderapp/internal/application/authz"
	catalogapp "orderapp/internal/application/catalog"
	"orderapp/internal/interfaces/http/support"
)

func TestMaterialAssignmentsRequireActor(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{Catalog: catalogapp.NewService(&productSettingsRepo{})})
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		if got := materialAssignmentStatus(e, method, `"owner_customer_id":42,"use_default_material_group":true`); got != http.StatusUnauthorized {
			t.Errorf("%s material assignment without actor: got %d want 401", method, got)
		}
	}
}

func materialAssignmentStatus(e *echo.Echo, method, fields string) int {
	path := "/api/business-group-assignments"
	if method == http.MethodPut {
		path += "/65"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(`{"group_id":30,"group_item_id":31,"usage_key":" Material_Catalog ","object_key":"material","object_id":50,`+fields+`}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code
}

type assignmentActor struct {
	support.AuthzService
	actor authzapp.Actor
	bound int64
}

func (a assignmentActor) ActorByEmployeeID(context.Context, int64) (authzapp.Actor, error) {
	return a.actor, nil
}
func (a assignmentActor) ResolveBoundCustomerID(_ context.Context, id int64) (int64, error) {
	if id != 100 || a.bound < 0 {
		return 0, errors.New("未绑定")
	}
	return a.bound, nil
}

func TestMaterialAssignmentPermissionAndOwner(t *testing.T) {
	const own = `"owner_customer_id":42,"use_default_material_group":true`
	const channel = support.AccountTypeChannelCustomer
	for _, tc := range []struct {
		name, account, permission, fields string
		bound                             int64
		status                            int
	}{
		{"staff read only", "employee", "materials.read", own, 0, 403},
		{"staff write", "employee", "materials.write", own, 0, 200},
		{"bound default", channel, "materials.write", own, 42, 200},
		{"bound custom", channel, "materials.write", `"owner_customer_id":42,"customer_catalog_node_id":300`, 42, 200},
		{"wrong owner", channel, "materials.write", own, 43, 403},
		{"missing owner", channel, "materials.write", `"customer_catalog_node_id":300`, 42, 403},
		{"factory", channel, "materials.write", `"owner_customer_id":0`, 42, 403},
		{"no binding", channel, "materials.write", own, 0, 403},
		{"disabled", channel, "materials.write", own, -1, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := echo.New()
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error {
					c.Set("employee_id", int64(100))
					return next(c)
				}
			})
			a := assignmentActor{actor: authzapp.Actor{AccountType: tc.account, Permissions: []string{tc.permission}}, bound: tc.bound}
			RegisterRoutes(e, Dependencies{Catalog: catalogapp.NewService(&productSettingsRepo{}), Authz: a, Materials: a})
			for _, method := range []string{http.MethodPost, http.MethodPut} {
				if got := materialAssignmentStatus(e, method, tc.fields); got != tc.status {
					t.Errorf("%s got %d want %d", method, got, tc.status)
				}
			}
		})
	}
}
