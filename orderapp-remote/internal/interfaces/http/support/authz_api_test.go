package support

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authzapp "orderapp/internal/application/authz"

	"github.com/labstack/echo/v4"
)

type fakeAuthzService struct {
	actor       authzapp.Actor
	roles       []authzapp.Role
	assignments map[int64][]string
	assigned    authzapp.AssignmentCommand
}

func (f *fakeAuthzService) ActorByEmployeeID(ctx context.Context, employeeID int64) (authzapp.Actor, error) {
	f.actor.EmployeeID = employeeID
	return f.actor, nil
}

func (f *fakeAuthzService) ListRoles(ctx context.Context) ([]authzapp.Role, error) {
	return f.roles, nil
}

func (f *fakeAuthzService) AssignEmployeeRoles(ctx context.Context, cmd authzapp.AssignmentCommand) error {
	f.assigned = cmd
	return nil
}

func (f *fakeAuthzService) ListEmployeeRoles(ctx context.Context) (map[int64][]string, error) {
	return f.assignments, nil
}

func TestAuthMeReturnsCurrentActorPermissionsAndViews(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{
		Name:            "销售",
		Permissions:     []string{"orders.read"},
		AllowedViewKeys: []string{"orders"},
	}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(7))
			return next(c)
		}
	})
	registerAuthzAPI(e, authz)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["name"] != "销售" {
		t.Fatalf("name=%v", body["name"])
	}
}

func TestAuthMeTreatsBasicAuthAsAdminFallback(t *testing.T) {
	e := echo.New()
	e.Use(BasicAuth("boss", "secret", "public", nil))
	registerAuthzAPI(e, &fakeAuthzService{})

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.SetBasicAuth("boss", "secret")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"basic_auth_admin":true`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestAuthorizationMiddlewareDeniesMissingPermission(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"orders.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(3))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	e.GET("/api/settings/sender", func(c echo.Context) error { return c.NoContent(http.StatusOK) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings/sender", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403", rec.Code)
	}
}

func TestAuthorizationMiddlewareStopsDeniedRequestBeforeHandler(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"orders.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(3))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	called := false
	e.GET("/api/settings/sender", func(c echo.Context) error {
		called = true
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings/sender", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("authorization middleware called the protected handler after denying permission")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("denied response must be one valid JSON object, got %q: %v", rec.Body.String(), err)
	}
	if body["error"] != "permission denied" {
		t.Fatalf("denied response body = %#v", body)
	}
}

func TestAuthorizationMiddlewareAllowsFulfillmentOrderListForCustomerWorkbench(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"customer_processing.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(7))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	e.GET("/api/orders", func(c echo.Context) error {
		if !CustomerFulfillmentOrderScopeLimited(c) {
			return c.JSON(http.StatusInternalServerError, map[string]any{"error": "scope marker missing"})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/orders?scope=fulfillment&customer_id=152", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthorizationMiddlewareAllowsFulfillmentOrderDetailForCustomerWorkbench(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"customer_processing.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(7))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	e.GET("/api/orders/:id/detail", func(c echo.Context) error {
		if !CustomerFulfillmentOrderScopeLimited(c) {
			return c.JSON(http.StatusInternalServerError, map[string]any{"error": "scope marker missing"})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/orders/88/detail", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthorizationMiddlewareAllowsMatchingPermission(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"settings.write"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(3))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	e.GET("/api/settings/sender", func(c echo.Context) error { return c.NoContent(http.StatusOK) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings/sender", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCustomerPortalAdminAPIRequiresCustomerPermissions(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/customer-portal/admin/customers", "customers.read"},
		{http.MethodGet, "/api/customer-portal/admin/customers/147", "customers.read"},
		{http.MethodPut, "/api/customer-portal/admin/customers/147/visibility", "customers.write"},
	}
	for _, tc := range cases {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestCustomerExternalUserAPIRequiresCustomerPermissions(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/customer-fulfillment/147/external-users", "customers.read"},
		{http.MethodPost, "/api/customer-fulfillment/147/external-users", "customers.write"},
		{http.MethodPost, "/api/customer-fulfillment/147/external-users/23/password/reset", "customers.write"},
		{http.MethodPost, "/api/customer-fulfillment/147/external-users/23/login-enabled", "customers.write"},
		{http.MethodGet, "/api/customer-fulfillment/147/overview", "stock.read"},
		{http.MethodPost, "/api/customer-fulfillment/147/custody", "stock.write"},
	}
	for _, tc := range cases {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestMessageCenterAPIRequiresOrderReadPermission(t *testing.T) {
	if got := requiredPermissionForRequest(http.MethodGet, "/api/message-center/notifications"); got != "orders.read" {
		t.Fatalf("message center GET permission = %q, want orders.read", got)
	}
	if got := requiredPermissionForRequest(http.MethodPost, "/api/message-center/notifications/11/read"); got != "orders.read" {
		t.Fatalf("message center read permission = %q, want orders.read", got)
	}
	if got := requiredPermissionForRequest(http.MethodGet, "/api/message-center/rules"); got != "settings.write" {
		t.Fatalf("message center rules permission = %q, want settings.write", got)
	}
}

func TestProductionConfigurationAPIPermissionsSeparateReadAndWrite(t *testing.T) {
	for _, tc := range []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/production-boms?status=all", "bom.read"},
		{http.MethodGet, "/api/product-creator/modules", "products.read"},
		{http.MethodGet, "/api/product-creator/templates", "products.read"},
		{http.MethodPost, "/api/product-creator/templates/12/publish", "settings.write"},
		{http.MethodPost, "/api/product-creator/runs", "products.write"},
		{http.MethodPut, "/api/product-creator/runs/18/draft", "products.write"},
		{http.MethodPost, "/api/production-boms", "bom.write"},
		{http.MethodPut, "/api/production-boms/11", "bom.write"},
		{http.MethodPost, "/api/production-bom-versions/103/publish", "bom.write"},
		{http.MethodGet, "/api/production-bom-spec-templates", "bom.read"},
		{http.MethodPost, "/api/production-bom-spec-templates", "bom.write"},
		{http.MethodPost, "/api/production-bom-spec-templates/103/copy", "bom.write"},
		{http.MethodPut, "/api/production-bom-spec-template-versions/103/draft", "bom.write"},
		{http.MethodPost, "/api/production-bom-spec-template-versions/103/publish", "bom.write"},
		{http.MethodGet, "/api/production-bom-spec-template-versions/103/rollout-preview", "bom.read"},
		{http.MethodPost, "/api/production-bom-spec-template-versions/103/rollout", "bom.write"},
		{http.MethodPut, "/api/products/7/default-production-bom", "bom.write"},
		{http.MethodGet, "/api/products/7/production-bom-binding", "bom.read"},
		{http.MethodGet, "/api/products/7/bom-spec-migration", "products.read"},
		{http.MethodPost, "/api/products/7/bom-spec-migration/cutover", "products.write"},
		{http.MethodGet, "/api/products/7/bom-spec-options", "products.read"},
		{http.MethodGet, "/api/product-bom-spec-migrations/7", "products.read"},
		{http.MethodPost, "/api/product-bom-spec-migrations/7/cutover", "products.write"},
		{http.MethodPost, "/api/product-business-identities/resolve", "products.write"},
		{http.MethodGet, "/api/process-routes?status=active", "bom.read"},
		{http.MethodPost, "/api/process-routes", "bom.write"},
		{http.MethodPost, "/api/process-routes/9/publish", "bom.write"},
		{http.MethodGet, "/api/process-templates?product_id=7", "bom.read"},
		{http.MethodGet, "/api/manufacturing-operations", "bom.read"},
		{http.MethodPost, "/api/manufacturing-operations", "bom.write"},
		{http.MethodGet, "/api/manufacturing-workstations", "bom.read"},
		{http.MethodPost, "/api/manufacturing-workstations/9/deactivate", "bom.write"},
		{http.MethodGet, "/api/manufacturing-workstation-capacities?workstation_id=9", "bom.read"},
		{http.MethodPost, "/api/manufacturing-workstation-capacities", "bom.write"},
	} {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestPR584BusinessGroupFeatureSelectionPermissionsFollowOwningFeature(t *testing.T) {
	for _, tc := range []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/business-group-feature-selections/product_catalog", "products.read"},
		{http.MethodPut, "/api/business-group-feature-selections/product_catalog", "products.write"},
		{http.MethodGet, "/api/business-group-feature-selections/material_catalog", "materials.read"},
		{http.MethodPut, "/api/business-group-feature-selections/material_catalog", "materials.write"},
		{http.MethodGet, "/api/business-group-feature-selections/production_bom", "bom.read"},
		{http.MethodPut, "/api/business-group-feature-selections/production_bom", "bom.write"},
		{http.MethodGet, "/api/business-group-feature-selections/warehouse_inventory", "stock.read"},
		{http.MethodPut, "/api/business-group-feature-selections/warehouse_inventory", "stock.write"},
	} {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s permission=%q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestPR584BusinessGroupFeatureSelectionWriteRejectsProductReadOnlyActor(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"products.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(3))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	called := false
	e.PUT("/api/business-group-feature-selections/:feature_key", func(c echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/business-group-feature-selections/product_catalog", strings.NewReader(`{"group_template_ids":[]}`)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("products.read actor reached product_catalog feature selection write handler")
	}
}

func TestPR584ProductCatalogFeatureSelectionReadAllowsProductsOrCostingReader(t *testing.T) {
	for _, permission := range []string{"products.read", "costing.read"} {
		t.Run(permission, func(t *testing.T) {
			e := echo.New()
			authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{permission}}}
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error {
					c.Set("employee_id", int64(3))
					return next(c)
				}
			})
			e.Use(AuthorizationMiddleware(authz))
			called := false
			e.GET("/api/business-group-feature-selections/:feature_key", func(c echo.Context) error {
				called = true
				return c.NoContent(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/business-group-feature-selections/product_catalog", nil))
			if rec.Code != http.StatusOK || !called {
				t.Fatalf("permission=%s status=%d called=%t body=%s", permission, rec.Code, called, rec.Body.String())
			}
		})
	}
}

func TestProductionExecutionAPIPermissionsSeparateReadAndRun(t *testing.T) {
	for _, tc := range []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/production/workstation-overview", "production.read"},
		{http.MethodPost, "/api/production/workstation/tasks/91/exception", "production.run"},
		{http.MethodPost, "/api/production/processing-requests/88/preview", "production.run"},
		{http.MethodPost, "/api/production/processing-requests/88/arrange", "production.run"},
		{http.MethodPost, "/app/api/production/processing-requests/88/preview", "production.run"},
		{http.MethodPost, "/app/api/production/processing-requests/88/arrange", "production.run"},
		{http.MethodGet, "/api/job-cards/91", "production.read"},
		{http.MethodPost, "/api/job-cards/91/start", "production.run"},
		{http.MethodPost, "/api/produce/job-cards/91/correct-output", "production.run"},
		{http.MethodPatch, "/api/job-cards/91", "production.run"},
		{http.MethodGet, "/api/work-orders/88", "production.read"},
		{http.MethodPost, "/api/work-orders/88/start", "production.run"},
		{http.MethodDelete, "/api/work-orders/88", "production.run"},
	} {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestProductionExecutionWriteRejectsReadOnlyActor(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"production.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(3))
			return next(c)
		}
	})
	e.Use(AuthorizationMiddleware(authz))
	called := false
	e.POST("/api/job-cards/:id/start", func(c echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/job-cards/91/start", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("read-only production actor reached a production execution write handler")
	}
}

func TestRequiredPermissionForInternalAccounts(t *testing.T) {
	if got := requiredPermissionForRequest(http.MethodGet, "/api/auth/internal-accounts"); got != "" {
		t.Fatalf("GET /api/auth/internal-accounts middleware permission = %q, want empty", got)
	}
}

func TestBeanListPublicationPermissionsSeparatePublishAndDraft(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodPost, "/api/costing/bean-list/publications", "auth.manage"},
		{http.MethodPost, "/api/costing/bean-list/publications/8/withdraw", "auth.manage"},
		{http.MethodPost, "/api/costing/bean-list/drafts", "costing.read"},
		{http.MethodGet, "/api/costing/bean-list/publications", "costing.read"},
	}
	for _, tc := range cases {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/drip-price-templates"},
		{http.MethodPost, "/api/drip-price-templates"},
		{http.MethodPut, "/api/drip-price-templates/8"},
		{http.MethodPost, "/api/drip-price-templates/8/deactivate"},
	} {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != "" {
			t.Fatalf("%s %s permission = %q, want empty because route is removed", tc.method, tc.path, got)
		}
	}
}

func TestPricingRuleTrialPermissionIsReadOnly(t *testing.T) {
	if got := requiredPermissionForRequest(http.MethodPost, "/api/costing/pricing-rule-trial"); got != "costing.read" {
		t.Fatalf("POST /api/costing/pricing-rule-trial permission = %q, want costing.read", got)
	}
	if got := requiredPermissionForRequest(http.MethodPost, "/api/costing/pricing-rule-trials"); got != "costing.read" {
		t.Fatalf("POST /api/costing/pricing-rule-trials permission = %q, want costing.read", got)
	}
	if got := requiredPermissionForRequest(http.MethodPost, "/api/product-creator/pricing/runs/2/nodes/price/execute"); got != "costing.write" {
		t.Fatalf("pricing workflow write permission = %q, want costing.write", got)
	}
	if got := requiredPermissionForRequest(http.MethodPost, "/api/product-creator/runs/2/nodes/purchase/execute"); got != "products.write" {
		t.Fatalf("general workflow route permission = %q, want products.write", got)
	}
}

func TestContractStampingAPIRequiresOrderPermissions(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/contracts", "orders.read"},
		{http.MethodPost, "/api/contracts", "orders.write"},
		{http.MethodPost, "/api/contracts/7/stamped", "orders.write"},
		{http.MethodGet, "/api/settings/sales-order/seals", "orders.write"},
	}
	for _, tc := range cases {
		if got := requiredPermissionForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s permission = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestMiniAPIHasNoEmployeePermissionBoundary(t *testing.T) {
	if got := requiredPermissionForRequest(http.MethodGet, "/api/mini/me"); got != "" {
		t.Fatalf("GET /api/mini/me permission = %q, want empty", got)
	}
	if got := requiredPermissionForRequest(http.MethodGet, "/api/customers"); got != "customers.read" {
		t.Fatalf("GET /api/customers permission = %q, want customers.read", got)
	}
}

func TestCompanyProfileAPIRequiresSettingsPermission(t *testing.T) {
	if got := requiredPermissionForRequest(http.MethodPost, "/api/company/profile"); got != "settings.write" {
		t.Fatalf("company profile permission = %q, want settings.write", got)
	}
}

func TestAssignEmployeeRolesAPIRequiresAuthManage(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: []string{"auth.manage"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(1))
			return next(c)
		}
	})
	registerAuthzAPI(e, authz)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/employee-roles", strings.NewReader(`{"employee_id":9,"role_codes":["sales","production"]}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if authz.assigned.EmployeeID != 9 || len(authz.assigned.RoleCodes) != 2 {
		t.Fatalf("assigned=%+v", authz.assigned)
	}
}

func TestListEmployeeRolesAPIRequiresAuthManage(t *testing.T) {
	e := echo.New()
	authz := &fakeAuthzService{
		actor:       authzapp.Actor{Permissions: []string{"auth.manage"}},
		assignments: map[int64][]string{9: {"sales"}},
	}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(1))
			return next(c)
		}
	})
	registerAuthzAPI(e, authz)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/employee-roles", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"9":["sales"]`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestCustomerWorkspaceMiddlewareNeverGrantsInternalOverrideToCustomer(t *testing.T) {
	for _, accountType := range []string{AccountTypeChannelCustomer, "internal_employee"} {
		t.Run(accountType, func(t *testing.T) {
			e := echo.New()
			authz := &fakeAuthzService{actor: authzapp.Actor{AccountType: accountType, Permissions: []string{"customer_processing.read", "customer_processing.submit", "orders.write"}}}
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error { c.Set("employee_id", int64(3)); return next(c) }
			})
			e.Use(AuthorizationMiddleware(authz))
			e.GET("/api/customer-processing/portal/workspace", func(c echo.Context) error {
				internal, _ := c.Get("portal_internal_allowed").(bool)
				customer := accountType == AccountTypeChannelCustomer
				if internal == customer || CustomerFulfillmentOrderScopeLimited(c) != customer {
					t.Fatal("incorrect customer/internal boundary")
				}
				return c.NoContent(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customer-processing/portal/workspace?customer_id=999", nil))
			if rec.Code != 200 {
				t.Fatal(rec.Code, rec.Body.String())
			}
		})
	}
}

func TestCustomerAccountCannotUseInternalFinanceOrLegacyDocumentURLs(t *testing.T) {
	for _, customer := range []bool{true, false} {
		accountType := "internal_employee"
		if customer {
			accountType = AccountTypeChannelCustomer
		}
		e := echo.New()
		authz := &fakeAuthzService{actor: authzapp.Actor{AccountType: accountType, Permissions: []string{"finance.read", "orders.read", "customer_processing.read"}}}
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(7)); return next(c) }
		})
		e.Use(AuthorizationMiddleware(authz))
		for _, path := range []string{"/api/finance/expenses", "/api/finance/reports/monthly", "/orders/1/sales-order-latest.pdf", "/orders/combined/sales-orders/1.pdf"} {
			e.GET(path, func(c echo.Context) error { return c.NoContent(200) })
			r := httptest.NewRecorder()
			e.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
			want := 200
			if customer {
				want = 403
			}
			if r.Code != want {
				t.Fatalf("customer=%v path=%s status=%d body=%s", customer, path, r.Code, r.Body.String())
			}
		}
	}
}

func TestSampleAPIPermission(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if got := requiredPermissionForRequest(method, "/api/sample-requests/4/confirm"); got != "samples.read" {
			t.Fatalf("sample permission=%s", got)
		}
	}
}

func TestOrderCopyDetailsReadPermission(t *testing.T) {
	for _, path := range []string{"/api/orders/42/copy-details", "/app/api/orders/42/copy-details"} {
		if !isFulfillmentOrderDetailRequest(http.MethodGet, path) {
			t.Fatalf("copy must follow scoped detail permission: %s", path)
		}
		if isFulfillmentOrderDetailRequest(http.MethodPost, path) {
			t.Fatal("copy is read only")
		}
	}
}

func TestOrderCopyDetailsAuthorizationMiddleware(t *testing.T) {
	for _, tc := range []struct {
		permissions []string
		status      int
		limited     bool
	}{
		{[]string{"orders.read"}, 200, false}, {[]string{"customer_processing.read"}, 200, true}, {[]string{"finance.read"}, 403, false},
	} {
		e := echo.New()
		authz := &fakeAuthzService{actor: authzapp.Actor{Permissions: tc.permissions}}
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(7)); return next(c) }
		})
		e.Use(AuthorizationMiddleware(authz))
		e.GET("/api/orders/:id/copy-details", func(c echo.Context) error {
			if CustomerFulfillmentOrderScopeLimited(c) != tc.limited {
				t.Fatal("incorrect order scope")
			}
			return c.NoContent(200)
		})
		r := httptest.NewRecorder()
		e.ServeHTTP(r, httptest.NewRequest("GET", "/api/orders/42/copy-details", nil))
		if r.Code != tc.status {
			t.Fatalf("permissions %v: %d", tc.permissions, r.Code)
		}
	}
}
