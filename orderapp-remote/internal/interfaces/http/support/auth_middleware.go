package support

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

func BasicAuth(user, pass, schema string, pool *pgxpool.Pool, eligibility ...ERPWorkbenchLoginEligibility) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path := c.Path()
			requestPath := c.Request().URL.Path
			if !isPaymentVoucherPath(requestPath) && (isAuthPublicPath(path) || isAuthPublicPath(requestPath) || isLoginPagePath(path) || isLoginPagePath(requestPath) || isPublicUnauthenticatedPath(path) || isPublicUnauthenticatedPath(requestPath)) {
				return next(c)
			}
			authz := strings.TrimSpace(c.Request().Header.Get("Authorization"))
			if shouldBypassBasicAuthForRecipientParse(path, authz) || shouldBypassBasicAuthForRecipientParse(requestPath, authz) {
				// This one endpoint accepts either an ERP employee session token or
				// an employee mini-program token. Its handler performs both checks.
				return next(c)
			}

			if u, p, ok := c.Request().BasicAuth(); ok {
				if subtle.ConstantTimeCompare([]byte(u), []byte(user)) == 1 && subtle.ConstantTimeCompare([]byte(p), []byte(pass)) == 1 {
					c.Set("actor", u)
					c.Set("basic_auth_admin", true)
					return next(c)
				}
			}

			if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
				token := strings.TrimSpace(authz[7:])
				if eid, ename, err := resolveEmployeeBySessionToken(c, pool, schema, token, eligibility...); err == nil && eid > 0 {
					c.Set("employee_id", eid)
					if ename != "" {
						c.Set("operator_employee", ename)
						c.Set("actor", ename)
					}
					return next(c)
				}
			}

			if shouldAdvertiseBasicAuthChallenge(path, requestPath, authz) {
				c.Response().Header().Set("WWW-Authenticate", `Basic realm="orderapp"`)
				return c.NoContent(http.StatusUnauthorized)
			}
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "auth required"})
		}
	}
}

func shouldBypassBasicAuthForRecipientParse(path, authorization string) bool {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/app")
	if path != "/api/customer-recipient/parse" {
		return false
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(authorization)), "bearer ")
}

func shouldAdvertiseBasicAuthChallenge(path, requestPath, authz string) bool {
	authz = strings.TrimSpace(authz)
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return false
	}
	return !isAPIPath(path) && !isAPIPath(requestPath) && !isContractFilePath(path) && !isContractFilePath(requestPath)
}

func isLoginPagePath(path string) bool {
	path = strings.TrimSpace(path)
	return path == "/login" || path == "/app/login"
}

func isContractFilePath(path string) bool {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/app")
	return path == "/contracts" || strings.HasPrefix(path, "/contracts/")
}

func isAPIPath(path string) bool {
	path = strings.TrimSpace(path)
	return strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/app/api/")
}

func isPublicUnauthenticatedPath(path string) bool {
 path = strings.TrimPrefix(path, "/app")
 if strings.HasPrefix(path,"/api/pages/") || strings.HasPrefix(path,"/api/page-auth/") || strings.HasPrefix(path,"/p/") { return true }
	return path == "/api/wechat/official-account/callback" || path == "/app/api/wechat/official-account/callback" || strings.HasPrefix(path, "/api/mini/") ||
		strings.HasPrefix(path, "/public/bean-list/") ||
		strings.HasPrefix(path, "/share/") ||
		(strings.HasPrefix(path, "/assets/sales_order_assets/") && !isPaymentVoucherPath(path)) ||
		strings.HasPrefix(path, "/assets/mall_products/") ||
		path == "/vue-shell" ||
		strings.HasPrefix(path, "/vue-shell/")
}

func isAuthPublicPath(path string) bool {
	switch path {
	case "/api/auth/login", "/api/auth/sms/send":
		return true
	default:
		return false
	}
}

func ActorOf(c echo.Context) string {
	if v := c.Get("operator_employee"); v != nil {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if v := c.Get("actor"); v != nil {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return "unknown"
}
