package support

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

const customerFulfillmentOrderScopeLimitedContextKey = "customer_fulfillment_order_scope_limited"
const customerFinanceScopeLimitedContextKey = "customer_finance_scope_limited"

func AuthorizationMiddleware(authz AuthzService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path := strings.TrimPrefix(c.Request().URL.Path, "/app")
			if path == "/api/bom/material-warehouses" && c.Request().Method == http.MethodGet {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
				}
				if actor.AccountType == AccountTypeChannelCustomer || !actor.Can("bom.read") || !actor.Can("stock.read") {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "仅限有 BOM 和库存查看权限的内部员工"})
				}
				return next(c)
			}
			if isPaymentVoucherPath(path) {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
				}
				if actor.AccountType == AccountTypeChannelCustomer || (!actor.Can("orders.read") && !actor.Can("orders.write") && !actor.Can("finance.read")) {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "需要内部订单或财务查看权限"})
				}
				c.Set("payment_voucher_authorized", true)
				return next(c)
			}
			if isOrderResolutionRequest(c.Request().Method, path) {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, 401, map[string]string{"error": "请先登录"})
				}
				if actor.AccountType == AccountTypeChannelCustomer {
					return permissionJSONError(c, 403, map[string]string{"error": "订单处理仅供内部员工使用"})
				}
				allowed := actor.Can("orders.resolve")
				if c.Request().Method == http.MethodGet || strings.Contains(path, "/steps/") || strings.HasSuffix(path, "/resolution/balance") {
					allowed = allowed || actor.Can("orders.read") || actor.Can("production.resolve") || actor.Can("stock.resolve") || actor.Can("finance.resolve")
				}
				if !allowed {
					return permissionJSONError(c, 403, map[string]string{"error": "没有订单处理权限"})
				}
				// The handler additionally checks the stored step's role and ownership.
				return next(c)
			}
			if isInternalCustomerStockRequest(path) || (path == "/api/orders" && c.QueryParam("shipping_return_batch_id") != "") {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "auth required"})
				}
				if actor.AccountType == AccountTypeChannelCustomer {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "履约设置及内部录单仅供员工使用"})
				}
			}
			if strings.HasPrefix(path, "/api/finance/") || strings.HasPrefix(path, "/orders/") || (strings.HasPrefix(path, "/api/orders/") && strings.Contains(path, "sales-order")) {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || (ok && actor.AccountType == AccountTypeChannelCustomer) {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "请通过客户订单及往来账单查看"})
				}
			}
			if strings.HasPrefix(c.Request().URL.Path, "/api/product-settings/customer-catalog") || strings.HasPrefix(c.Request().URL.Path, "/api/product-customer-references") {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || (ok && actor.AccountType == AccountTypeChannelCustomer) {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "客户目录维护仅供内部人员使用"})
				}
			}
			if strings.HasPrefix(path, "/api/spec-pricing-groups") {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
				}
				if actor.AccountType == AccountTypeChannelCustomer {
					return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "规格计价组仅供内部人员使用"})
				}
			}
			if isProductCatalogFeatureSelectionReadRequest(c.Request().Method, c.Request().URL.Path) {
				if err := authorizeProductCatalogFeatureSelectionRead(c, authz); err != nil {
					return err
				}
				return next(c)
			}
			if isFulfillmentOrderListRequest(c.Request().Method, c.Request().URL.Path, c.QueryParam("scope")) {
				if err := authorizeFulfillmentOrderList(c, authz); err != nil {
					return err
				}
				return next(c)
			}
			if isFulfillmentOrderDetailRequest(c.Request().Method, c.Request().URL.Path) {
				if err := authorizeFulfillmentOrderList(c, authz); err != nil {
					return err
				}
				return next(c)
			}
			if isCustomerFinanceReadRequest(c.Request().Method, c.Request().URL.Path) {
				if err := authorizeCustomerFinanceRead(c, authz); err != nil {
					return err
				}
				return next(c)
			}
			if strings.HasPrefix(c.Request().URL.Path, "/api/customer-processing/portal/") {
				actor, ok, err := CurrentActor(c, authz)
				if err != nil || !ok {
					return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "auth required"})
				}
				if actor.AccountType == AccountTypeChannelCustomer {
					c.Set(customerFulfillmentOrderScopeLimitedContextKey, true)
				} else if actor.Can("orders.write") || actor.Can("stock.write") {
					c.Set("portal_internal_allowed", true)
				}
			}
			if strings.HasPrefix(strings.TrimPrefix(c.Request().URL.Path, "/app"), "/api/production/workstation/material-issue/") {
				permissions := []string{"production.read", "stock.read"}
				if c.Request().Method != http.MethodGet && (strings.HasSuffix(c.Request().URL.Path, "/submit") || strings.HasSuffix(c.Request().URL.Path, "/draft") || strings.HasSuffix(c.Request().URL.Path, "/confirm") || strings.HasSuffix(c.Request().URL.Path, "/cancel")) {
					permissions = []string{"production.run", "stock.write"}
				}
				for _, permission := range permissions {
					if err := requireCurrentPermission(c, authz, permission); err != nil {
						return err
					}
				}
				return next(c)
			}
			permission := requiredPermissionForRequest(c.Request().Method, c.Request().URL.Path)
			if stockPermission := operationCompletionStockPermission(c.Request().Method, c.Request().URL.Path); stockPermission != "" {
				if err := requireCurrentPermission(c, authz, stockPermission); err != nil {
					return err
				}
			}
			if permission == "" {
				return next(c)
			}
			if err := requireCurrentPermission(c, authz, permission); err != nil {
				return err
			}
			return next(c)
		}
	}
}

func reconcileProcessingOutputPath(path string) bool {
	path = strings.TrimPrefix(path, "/app")
	return strings.HasPrefix(path, "/api/produce/work-orders/") && strings.HasSuffix(path, "/reconcile-processing-output")
}

func operationCompletionStockPermission(method, path string) string {
	if method == http.MethodPost && reconcileProcessingOutputPath(path) {
		return "stock.write"
	}
	path = strings.TrimPrefix(path, "/app")
	if strings.HasPrefix(path, "/api/job-cards/") && strings.HasSuffix(path, "/wip-top-up") {
		if method == http.MethodGet {
			return "stock.read"
		}
		if method == http.MethodPost {
			return "stock.write"
		}
	}
	if path == "/api/packaging-remainders" && method == http.MethodGet {
		return "stock.read"
	}
	if strings.HasPrefix(path, "/api/production-plans/") {
		if strings.HasSuffix(path, "/packaging-remainders") || strings.HasSuffix(path, "/packaging-remainders/recheck") || strings.HasSuffix(path, "/packaging-remainders/resolve-discrepancies") {
			if method == http.MethodGet {
				return "stock.read"
			}
			if method == http.MethodPost {
				return "stock.write"
			}
		}
		if method == http.MethodGet && strings.HasSuffix(path, "/material-transfer-options") || method == http.MethodPost && strings.HasSuffix(path, "/material-transfers/preview") {
			return "stock.read"
		}
		if method == http.MethodPost && (strings.HasSuffix(path, "/material-transfers") || strings.HasSuffix(path, "/semi-finished-stock/transfer-to-wip")) {
			return "stock.write"
		}
	}
	if method == http.MethodGet && strings.HasPrefix(path, "/api/job-cards/") && strings.HasSuffix(path, "/start-preview") || method == http.MethodPost && path == "/api/production/workstation/start/preview" {
		return "stock.read"
	}
	if method == http.MethodPost && (path == "/api/production/workstation/start/submit" || strings.HasPrefix(path, "/api/job-cards/") && (strings.HasSuffix(path, "/start") || strings.HasSuffix(path, "/material-adjustments") || strings.HasSuffix(path, "/start-reversal"))) {
		return "stock.write"
	}

	if method == http.MethodGet && (strings.HasSuffix(path, "/completion-preview") || strings.HasSuffix(path, "/conversion-preview") || path == "/api/production/process-balances" || path == "/api/production/records") {
		return "stock.read"
	}
	if method == http.MethodPost && ((strings.HasPrefix(path, "/api/job-cards/") && (strings.HasSuffix(path, "/complete") || strings.HasSuffix(path, "/execution-batches/complete-all"))) || (strings.HasPrefix(path, "/api/produce/job-cards/") && strings.HasSuffix(path, "/correct-output")) || path == "/api/production/legacy-review/submit" || path == "/api/production/operation-conversion") {
		return "stock.write"
	}
	if strings.HasPrefix(path, "/api/production/legacy-review") {
		return "stock.read"
	}
	return ""
}

func isProductCatalogFeatureSelectionReadRequest(method, path string) bool {
	return method == http.MethodGet && (strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(path), "/app"), "/api/spec-pricing-groups") || strings.TrimSpace(path) == "/api/business-group-feature-selections/product_catalog" || strings.TrimSpace(path) == "/api/product-settings/customer-catalog" || strings.TrimSpace(path) == "/api/product-customer-references")
}

func authorizeProductCatalogFeatureSelectionRead(c echo.Context, authz AuthzService) error {
	actor, ok, err := CurrentActor(c, authz)
	if err != nil {
		return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": err.Error()})
	}
	if !ok {
		return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "auth required"})
	}
	if actor.Can("products.read") || actor.Can("costing.read") {
		return nil
	}
	return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "permission denied", "permission": "products.read or costing.read"})
}

func CustomerFulfillmentOrderScopeLimited(c echo.Context) bool {
	v, _ := c.Get(customerFulfillmentOrderScopeLimitedContextKey).(bool)
	return v
}

func CustomerFinanceScopeLimited(c echo.Context) bool {
	v, _ := c.Get(customerFinanceScopeLimitedContextKey).(bool)
	return v
}

func isFulfillmentOrderListRequest(method, path, scope string) bool {
	path = strings.TrimSpace(path)
	return method == http.MethodGet &&
		(path == "/api/orders" || path == "/app/api/orders") &&
		strings.TrimSpace(scope) == "fulfillment"
}

func isFulfillmentOrderDetailRequest(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/app")
	suffix := "/detail"
	if strings.HasSuffix(path, "/copy-details") {
		suffix = "/copy-details"
	}
	if strings.HasSuffix(path, "/confirmation") {
		suffix = "/confirmation"
	}
	if !strings.HasPrefix(path, "/api/orders/") || !strings.HasSuffix(path, suffix) {
		return false
	}
	idPart := strings.TrimSuffix(strings.TrimPrefix(path, "/api/orders/"), suffix)
	if idPart == "" || strings.Contains(idPart, "/") {
		return false
	}
	id, err := strconv.ParseInt(idPart, 10, 64)
	return err == nil && id > 0
}

func isCustomerFinanceReadRequest(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/app")
	if path == "/api/finance/expenses" {
		return true
	}
	if !strings.HasPrefix(path, "/api/finance/reports/") {
		return false
	}
	if strings.HasSuffix(path, "/accountant-handoff.xlsx") {
		return false
	}
	if strings.Contains(path, "/close") {
		return false
	}
	return true
}

func authorizeFulfillmentOrderList(c echo.Context, authz AuthzService) error {
	actor, ok, err := CurrentActor(c, authz)
	if err != nil {
		return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": err.Error()})
	}
	if !ok {
		return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "auth required"})
	}
	if actor.AccountType == AccountTypeChannelCustomer {
		if !actor.Can("customer_processing.read") {
			return permissionJSONError(c, 403, map[string]string{"error": "permission denied"})
		}
		c.Set(customerFulfillmentOrderScopeLimitedContextKey, true)
		return nil
	}
	if actor.Can("orders.read") {
		return nil
	}
	if actor.Can("customer_processing.read") {
		c.Set(customerFulfillmentOrderScopeLimitedContextKey, true)
		return nil
	}
	return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "permission denied", "permission": "orders.read"})
}

func authorizeCustomerFinanceRead(c echo.Context, authz AuthzService) error {
	actor, ok, err := CurrentActor(c, authz)
	if err != nil {
		return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": err.Error()})
	}
	if !ok {
		return permissionJSONError(c, http.StatusUnauthorized, map[string]string{"error": "auth required"})
	}
	if actor.Can("finance.read") {
		return nil
	}

	return permissionJSONError(c, http.StatusForbidden, map[string]string{"error": "permission denied", "permission": "finance.read"})
}

func requiredPermissionForRequest(method, path string) string {
	if isInternalCustomerProcessingRequest(path) {
		if method == http.MethodGet {
			return "stock.read"
		}
		return "stock.write"
	}
	if method == http.MethodPost && reconcileProcessingOutputPath(path) {
		return "production.run"
	}
	if strings.HasPrefix(path, "/app/api/production-plans/") || strings.HasPrefix(path, "/app/api/production/processing-requests/") ||
		path == "/app/api/packaging-remainders" || (strings.HasPrefix(path, "/app/api/job-cards/") && strings.HasSuffix(path, "/wip-top-up")) {
		path = strings.TrimPrefix(path, "/app")
	}
	if method == http.MethodPost && strings.HasPrefix(path, "/api/production-plans/") && strings.HasSuffix(path, "/material-transfers/preview") {
		return "production.read"
	}
	if path == "/api/packaging-remainders" && method == http.MethodGet {
		return "production.read"
	}
	if strings.HasPrefix(path, "/api/order/freight/") || path == "/api/order/shipping-destination/resolve" {
		return "orders.write"
	}

	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/api/") {
		return ""
	}
	if strings.HasPrefix(path, "/api/auth/") {
		return ""
	}
	if strings.HasPrefix(path, "/api/req/") || strings.HasPrefix(path, "/api/migrate/") {
		return "requirements.manage"
	}
	if strings.HasPrefix(path, "/api/audit") {
		return "audit.read"
	}
	if strings.HasPrefix(path, "/api/ui-settings") {
		if method == http.MethodGet {
			return ""
		}
		return "settings.write"
	}
	if strings.HasPrefix(path, "/api/product-creator/templates") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "settings.write"
	}
	if strings.HasPrefix(path, "/api/product-creator/modules") {
		return "products.read"
	}
	if strings.HasPrefix(path, "/api/product-creator/pricing/") {
		if method == http.MethodGet {
			return "costing.read"
		}
		return "costing.write"
	}
	if strings.HasPrefix(path, "/api/product-creator/runs") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	if strings.HasPrefix(path, "/api/company/external-users") {
		return "auth.manage"
	}
	if path == "/api/company/profile" {
		return "settings.write"
	}
	if path == "/api/settings/sales-order/seals" && method == http.MethodGet {
		return "orders.write"
	}
	if strings.HasPrefix(path, "/api/company/") {
		return "company.manage"
	}
	if strings.HasPrefix(path, "/api/settings/") || strings.HasPrefix(path, "/api/outsource/") {
		return "settings.write"
	}
	if permission, ok := businessGroupFeatureSelectionPermission(method, path); ok {
		return permission
	}
	if path == "/api/product-settings/customer-catalog/migration" {
		return "auth.manage"
	}
	if strings.HasPrefix(path, "/api/product-customer-references") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	if strings.HasPrefix(path, "/api/spec-pricing-groups") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	if strings.HasPrefix(path, "/api/product-settings") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	// The collection aliases are kept for clients rolling over to the
	// parent-product + BOM-spec identity.  Unlike the canonical /api/products
	// routes, their prefix does not otherwise reach the product permission
	// branch below, so classify them explicitly before route registration can
	// expose a state-changing cutover without products.write.
	if strings.HasPrefix(path, "/api/product-bom-spec-migrations") ||
		path == "/api/product-business-identities/resolve" {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	if strings.HasPrefix(path, "/api/production-bom") ||
		(strings.HasPrefix(path, "/api/products/") &&
			(strings.HasSuffix(path, "/default-production-bom") || strings.HasSuffix(path, "/production-bom-binding"))) {
		if method == http.MethodGet {
			return "bom.read"
		}
		return "bom.write"
	}
	if strings.HasPrefix(path, "/api/process-routes") ||
		strings.HasPrefix(path, "/api/process-templates") ||
		strings.HasPrefix(path, "/api/manufacturing-operations") ||
		strings.HasPrefix(path, "/api/manufacturing-workstations") ||
		strings.HasPrefix(path, "/api/manufacturing-workstation-capacities") {
		if method == http.MethodGet {
			return "bom.read"
		}
		return "bom.write"
	}
	if strings.HasPrefix(path, "/api/products/inventory") {
		if method == http.MethodGet {
			return "stock.read"
		}
		return "stock.write"
	}
	if strings.HasPrefix(path, "/api/products") {
		if method == http.MethodGet {
			return "products.read"
		}
		return "products.write"
	}
	if strings.HasPrefix(path, "/api/customers") {
		if method == http.MethodGet {
			return "customers.read"
		}
		return "customers.write"
	}
	if strings.HasPrefix(path, "/api/customer-portal/admin/wechat/") {
		if method == http.MethodGet {
			return "settings.write"
		}
		return "settings.write"
	}
	if strings.HasPrefix(path, "/api/customer-portal/admin/") {
		if method == http.MethodGet {
			return "customers.read"
		}
		return "customers.write"
	}
	if strings.HasPrefix(path, "/api/customer-processing/portal") {
		if method == http.MethodGet {
			return "customer_processing.read"
		}
		return "customer_processing.submit"
	}
	if isCustomerExternalUserPath(path) {
		if method == http.MethodGet {
			return "customers.read"
		}
		return "customers.write"
	}
	if strings.HasPrefix(path, "/api/customer-fulfillment/") && strings.Contains(path, "/direct-ship/") {
		return "stock.write"
	}
	if strings.HasPrefix(path, "/api/customer-fulfillment/") && (strings.Contains(path, "/shipping-policies") || strings.Contains(path, "/freight/")) {
		if method == http.MethodGet || strings.HasSuffix(path, "/preview") {
			return "customers.read"
		}
		return "customers.write"
	}
	if strings.HasPrefix(path, "/api/customer-fulfillment/") && (strings.HasSuffix(path, "/settings") || strings.Contains(path, "/fees")) {
		if method == http.MethodGet || strings.HasSuffix(path, "/fees/preview") {
			return "customers.read"
		}
		return "customers.write"
	}
	if method == http.MethodGet && strings.HasPrefix(path, "/api/customer-fulfillment/") {
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) == 6 && parts[3] == "processing-history" && parts[4] == "bill" {
			return "finance.read"
		}
	}
	if strings.HasPrefix(path, "/api/customer-fulfillment") {
		if method == http.MethodGet {
			return "stock.read"
		}
		return "stock.write"
	}
	if strings.HasPrefix(path, "/api/sample-requests") {
		return "samples.read"
	}
	if strings.HasPrefix(path, "/api/message-center/rules") || strings.HasPrefix(path, "/api/message-center/external") {
		return "settings.write"
	}
	if strings.HasPrefix(path, "/api/message-center") {
		return "orders.read"
	}
	if strings.HasPrefix(path, "/api/orders/") && strings.HasSuffix(path, "/confirmation") {
		return "orders.read"
	}
	if path == "/api/fulfillment/order" {
		return "orders.write"
	}
	if method == http.MethodGet && strings.HasPrefix(path, "/api/order/pending-request/") && strings.HasSuffix(path, "/status") {
		requestID := strings.TrimSuffix(strings.TrimPrefix(path, "/api/order/pending-request/"), "/status")
		if requestID != "" && !strings.Contains(requestID, "/") {
			return "orders.write"
		}
	}
	if strings.HasPrefix(path, "/api/order/form") || path == "/api/order/catalog" || path == "/api/order-operation-options" {
		return "orders.write"
	}
	if path == "/api/share-resources" {
		return "orders.write"
	}
	if strings.HasPrefix(path, "/api/contracts") {
		if method == http.MethodGet {
			return "orders.read"
		}
		return "orders.write"
	}
	if strings.HasPrefix(path, "/api/order") {
		if method == http.MethodGet {
			return "orders.read"
		}
		return "orders.write"
	}
	if strings.HasPrefix(path, "/api/orders") {
		if method == http.MethodGet {
			return "orders.read"
		}
		return "orders.write"
	}
	if strings.HasPrefix(path, "/api/stock/") {
		if method == http.MethodGet {
			return "stock.read"
		}
		return "stock.write"
	}
	if strings.HasPrefix(path, "/api/purchase/") {
		if method == http.MethodGet {
			return "purchase.read"
		}
		return "purchase.write"
	}
	if strings.HasPrefix(path, "/api/materials") {
		if method == http.MethodGet {
			return "materials.read"
		}
		return "materials.write"
	}
	if strings.HasPrefix(path, "/api/bom") {
		if method == http.MethodGet {
			return "bom.read"
		}
		return "bom.write"
	}
	if isBeanListPublicationPDFRequest(path) {
		return "costing.read"
	}
	if strings.HasPrefix(path, "/api/costing/bean-list/publications") {
		if method == http.MethodGet {
			return "costing.read"
		}
		return "auth.manage"
	}
	if strings.HasPrefix(path, "/api/costing/bean-list/drafts") {
		return "costing.read"
	}
	if path == "/api/costing/pricing-rule-trial" || path == "/api/costing/pricing-rule-trials" {
		return "costing.read"
	}
	if strings.HasPrefix(path, "/api/costing/") {
		if method == http.MethodGet {
			return "costing.read"
		}
		return "costing.write"
	}
	if strings.HasPrefix(path, "/api/finance/employees") {
		return "finance.write"
	}
	if strings.HasPrefix(path, "/api/finance/settings/closing-mode") {
		return "finance.close_mode.manage"
	}
	if strings.HasPrefix(path, "/api/finance/reports/") && strings.Contains(path, "/close") {
		return "finance.close"
	}
	if strings.HasPrefix(path, "/api/finance/adjustments") {
		return "finance.close"
	}
	if path == "/api/finance/customer-processing-billing/preview" || path == "/api/finance/customer-processing-billing/reprice/preview" {
		return "finance.read"
	}
	if strings.HasPrefix(path, "/api/finance/") {
		if method == http.MethodGet {
			return "finance.read"
		}
		return "finance.write"
	}
	if strings.HasPrefix(path, "/api/production-plans") ||
		strings.HasPrefix(path, "/api/production-schedule") ||
		strings.HasPrefix(path, "/api/production-roster") ||
		strings.HasPrefix(path, "/api/production-capacity-calendar") ||
		strings.HasPrefix(path, "/api/production/") ||
		strings.HasPrefix(path, "/api/job-cards/") ||
		strings.HasPrefix(path, "/api/work-orders/") {
		if method == http.MethodGet {
			return "production.read"
		}
		return "production.run"
	}
	if strings.HasPrefix(path, "/api/produce/allocations") {
		return "stock.read"
	}
	if strings.HasPrefix(path, "/api/produce/machines") {
		if method == http.MethodGet {
			return "production.read"
		}
		return "settings.write"
	}
	if strings.HasPrefix(path, "/api/produce/running/finish") ||
		strings.HasPrefix(path, "/api/produce/running/cancel") ||
		strings.HasPrefix(path, "/api/produce/start") {
		return "production.run"
	}
	if strings.HasPrefix(path, "/api/produce/") {
		if method == http.MethodGet {
			return "production.read"
		}
		return "production.run"
	}
	return ""
}

func businessGroupFeatureSelectionPermission(method, path string) (string, bool) {
	const prefix = "/api/business-group-feature-selections/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	featureKey := strings.TrimSpace(strings.TrimPrefix(path, prefix))
	if featureKey == "" || strings.Contains(featureKey, "/") {
		return "", false
	}
	readPermission := ""
	writePermission := ""
	switch strings.ToLower(featureKey) {
	case "product_catalog":
		readPermission, writePermission = "products.read", "products.write"
	case "material_catalog":
		readPermission, writePermission = "materials.read", "materials.write"
	case "production_bom":
		readPermission, writePermission = "bom.read", "bom.write"
	case "warehouse_inventory":
		readPermission, writePermission = "stock.read", "stock.write"
	default:
		// The handler rejects unknown feature keys. Requiring settings.write here
		// also keeps an unknown future key from becoming an unguarded write.
		return "settings.write", true
	}
	if method == http.MethodGet {
		return readPermission, true
	}
	return writePermission, true
}

func isCustomerExternalUserPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) >= 4 &&
		parts[0] == "api" &&
		parts[1] == "customer-fulfillment" &&
		parts[2] != "" &&
		parts[3] == "external-users"
}

func isBeanListPublicationPDFRequest(path string) bool {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/app")
	if !strings.HasPrefix(path, "/api/costing/bean-list/publications/") || !strings.HasSuffix(path, "/pdf") {
		return false
	}
	idPart := strings.TrimSuffix(strings.TrimPrefix(path, "/api/costing/bean-list/publications/"), "/pdf")
	if idPart == "" || strings.Contains(idPart, "/") {
		return false
	}
	id, err := strconv.ParseInt(idPart, 10, 64)
	return err == nil && id > 0
}

func isInternalCustomerProcessingRequest(path string) bool {
	return strings.HasPrefix(strings.TrimPrefix(path, "/app"), "/api/customer-processing/internal/")
}

func isInternalCustomerStockRequest(path string) bool {
	path = strings.TrimPrefix(path, "/app")
	return isInternalCustomerProcessingRequest(path) || path == "/api/stock/customer-material-receipts" || strings.HasPrefix(path, "/api/orders/shipping-return-") ||
		strings.HasPrefix(path, "/api/orders/") && (strings.HasSuffix(path, "/shipping-return-selection") || strings.HasSuffix(path, "/shipping-correction")) ||
		path == "/api/orders/shipping-tracking-excel" ||
		strings.HasPrefix(path, "/api/stock/virtual-warehouses") ||
		strings.HasPrefix(path, "/api/settings/logistics/") ||
		strings.HasPrefix(path, "/api/customer-fulfillment/")
}

func isOrderResolutionRequest(method, path string) bool {
	parts := strings.Split(strings.TrimPrefix(path, "/api/orders/"), "/")
	if !strings.HasPrefix(path, "/api/orders/") || len(parts) < 2 || parts[1] != "resolution" {
		return false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		return false
	}
	if method == http.MethodGet {
		return len(parts) == 2 || len(parts) == 3 && parts[2] == "targets"
	}
	if method != http.MethodPost {
		return false
	}
	if len(parts) == 3 {
		return parts[2] == "preview" || parts[2] == "submit" || parts[2] == "draft" || parts[2] == "balance"
	}
	if len(parts) == 4 && (parts[3] == "withdraw" || parts[3] == "refresh") {
		n, e := strconv.ParseInt(parts[2], 10, 64)
		return e == nil && n > 0
	}
	if len(parts) == 5 && parts[3] == "steps" {
		a, e := strconv.ParseInt(parts[2], 10, 64)
		b, f := strconv.ParseInt(parts[4], 10, 64)
		return e == nil && f == nil && a > 0 && b > 0
	}
	return false
}
