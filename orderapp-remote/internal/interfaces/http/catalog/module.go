package catalog

import (
	"context"
	catalogapp "orderapp/internal/application/catalog"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type MaterialCustomerScope interface {
	ResolveBoundCustomerID(context.Context, int64) (int64, error)
}

type Dependencies struct {
	Authz     support.AuthzService
	Materials MaterialCustomerScope
	Catalog   *catalogapp.Service
}

func RegisterRoutes(e *echo.Echo, deps Dependencies) {
	h := productHandler{catalog: deps.Catalog, authz: deps.Authz, materials: deps.Materials}
	h.registerProductRoutes(e)
}
