package productcreator

import (
	"context"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/productcreator"
	"orderapp/internal/interfaces/http/support"
)

type RecipeService interface {
	GreenReceiptOptions(context.Context, int64, string) (any, error)
	BindGreenReceiptMaterial(context.Context, int64, int64, int64, string) error
	FrozenProcessingRecipes(context.Context, int64) (any, error)
	CustomerRecipeSource(context.Context, int64) (any, error)
	CustomerRecipeTargets(context.Context, int64) (any, error)
	ReviewCustomerRecipe(context.Context, app.RecipeSwitch, bool, string) (any, error)
}

func registerRecipes(e *echo.Echo, d Dependencies) {
	const base = "/api/product-creator/customer-recipes"
	e.GET(base+"/green-materials", func(c echo.Context) error {
		if err := requireCreatorPermissions(c, d.Authz, []string{"materials.read", "products.read"}); err != nil || c.Response().Committed {
			return err
		}
		owner, err := strconv.ParseInt(c.QueryParam("customer_id"), 10, 64)
		if err != nil || owner <= 0 {
			return c.JSON(400, map[string]string{"error": "请选择客户"})
		}
		data, err := d.Recipes.GreenReceiptOptions(c.Request().Context(), owner, c.QueryParam("q"))
		if err != nil {
			return productCreatorError(c, err)
		}
		return c.JSON(200, data)
	})
	e.POST(base+"/green-materials", func(c echo.Context) error {
		if err := requireCreatorPermissions(c, d.Authz, []string{"materials.write", "products.read"}); err != nil || c.Response().Committed {
			return err
		}
		var cmd struct {
			Owner    int64 `json:"customer_id"`
			Product  int64 `json:"product_id"`
			Material int64 `json:"material_id"`
		}
		if err := c.Bind(&cmd); err != nil || cmd.Owner <= 0 || cmd.Material <= 0 || cmd.Product <= 0 {
			return c.JSON(400, map[string]string{"error": "请选择客户、销售商品及原料"})
		}
		if err := d.Recipes.BindGreenReceiptMaterial(c.Request().Context(), cmd.Owner, cmd.Product, cmd.Material, support.ActorOf(c)); err != nil {
			return productCreatorError(c, err)
		}
		return c.JSON(200, map[string]bool{"saved": true})
	})
	e.GET(base+"/confirmed", func(c echo.Context) error {
		if err := requireCreatorPermissions(c, d.Authz, []string{"bom.read", "materials.read", "products.read"}); err != nil || c.Response().Committed {
			return err
		}
		id, err := strconv.ParseInt(c.QueryParam("request_id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, map[string]string{"error": "请选择客户工单"})
		}
		data, err := d.Recipes.FrozenProcessingRecipes(c.Request().Context(), id)
		if err != nil {
			return productCreatorError(c, err)
		}
		return c.JSON(http.StatusOK, data)
	})
	for _, op := range []string{"source", "targets"} {
		e.GET(base+"/"+op, func(c echo.Context) error {
			if err := requireCreatorPermissions(c, d.Authz, []string{"bom.read", "materials.read", "products.read"}); err != nil || c.Response().Committed {
				return err
			}
			id, err := strconv.ParseInt(c.QueryParam("material_id"), 10, 64)
			if err != nil || id < 0 || (id == 0 && op == "source") {
				return c.JSON(400, map[string]string{"error": "请选择工厂半成品"})
			}
			var data any
			if op == "source" {
				data, err = d.Recipes.CustomerRecipeSource(c.Request().Context(), id)
			} else {
				data, err = d.Recipes.CustomerRecipeTargets(c.Request().Context(), id)
			}
			if err != nil {
				return productCreatorError(c, err)
			}
			return c.JSON(http.StatusOK, data)
		})
	}
	for _, op := range []string{"preview", "publish"} {
		e.POST(base+"/"+op, func(c echo.Context) error {
			if err := requireCreatorPermissions(c, d.Authz, []string{"bom.write", "materials.write", "products.write"}); err != nil || c.Response().Committed {
				return err
			}
			var cmd app.RecipeSwitch
			if err := c.Bind(&cmd); err != nil {
				return c.JSON(400, map[string]string{"error": "配方数据无效"})
			}
			data, err := d.Recipes.ReviewCustomerRecipe(c.Request().Context(), cmd, op == "publish", support.ActorOf(c))
			if err != nil {
				return productCreatorError(c, err)
			}
			return c.JSON(http.StatusOK, data)
		})
	}
}
