package customerportal

import (
	"context"
	"github.com/labstack/echo/v4"
	"net/http"
	portalapp "orderapp/internal/application/customerportal"
	app "orderapp/internal/application/greenbatch"
	"strconv"
)

type greenTablesStore interface {
	Tables(context.Context) ([]app.Table, error)
	Table(context.Context, string) (app.Table, error)
	SaveTable(context.Context, string, app.Table, bool) (app.Table, error)
	Records(context.Context, string, int) ([]app.Record, error)
	SaveRecord(context.Context, string, string, app.RecordSave, bool) (app.Record, error)
	BindTable(context.Context, string, string, app.Binding) (app.Config, error)
	TagCandidates(context.Context, string, string, int, bool) ([]app.Tag, error)
	SetTagVisibility(context.Context, string, app.TagVisibility) error
}

func greenBody(c echo.Context, v any) error {
	c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 1<<20)
	return c.Bind(v)
}
func greenPage(c echo.Context) int {
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil || page < 1 || page > 10000000 {
		return 1
	}
	return page
}
func registerGreenTables(g *echo.Group, store greenTablesStore, route func(string, greenHandler) echo.HandlerFunc) {
	g.GET("/tables", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext) error {
		v, err := store.Tables(c.Request().Context())
		return greenResult(c, 200, v, err)
	}))
	g.GET("/tables/:table", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext) error {
		v, err := store.Table(c.Request().Context(), c.Param("table"))
		return greenResult(c, 200, v, err)
	}))
	table := func(create bool) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, e portalapp.CurrentContext) error {
			var cmd app.Table
			if greenBody(c, &cmd) != nil {
				return greenResult(c, 400, nil, app.ErrInvalid)
			}
			status := 201
			if !create {
				cmd.ID = c.Param("table")
				status = 200
			}
			v, err := store.SaveTable(c.Request().Context(), miniEmployeeActor(e), cmd, create)
			return greenResult(c, status, v, err)
		})
	}
	g.POST("/tables", table(true))
	g.PUT("/tables/:table", table(false))
	g.GET("/tables/:table/rows", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext) error {
		v, err := store.Records(c.Request().Context(), c.Param("table"), greenPage(c))
		return greenResult(c, 200, v, err)
	}))
	record := func(create bool) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, e portalapp.CurrentContext) error {
			var cmd app.RecordSave
			if greenBody(c, &cmd) != nil {
				return greenResult(c, 400, nil, app.ErrInvalid)
			}
			status := 201
			if !create {
				cmd.ID = c.Param("row")
				status = 200
			}
			v, err := store.SaveRecord(c.Request().Context(), miniEmployeeActor(e), c.Param("table"), cmd, create)
			return greenResult(c, status, v, err)
		})
	}
	g.POST("/tables/:table/rows", record(true))
	g.PUT("/tables/:table/rows/:row", record(false))
	g.PUT("/dimensions/:field/table", route(app.Write, func(c echo.Context, e portalapp.CurrentContext) error {
		var b app.Binding
		if greenBody(c, &b) != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.BindTable(c.Request().Context(), miniEmployeeActor(e), c.Param("field"), b)
		return greenResult(c, 200, v, err)
	}))
	g.GET("/tags/deleted", route(app.Configure, func(c echo.Context, _ portalapp.CurrentContext) error {
		v, err := store.TagCandidates(c.Request().Context(), c.QueryParam("field"), c.QueryParam("q"), greenPage(c), true)
		return greenResult(c, 200, v, err)
	}))
	g.PUT("/tags/visibility", route(app.Configure, func(c echo.Context, e portalapp.CurrentContext) error {
		var cmd app.TagVisibility
		if greenBody(c, &cmd) != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		err := store.SetTagVisibility(c.Request().Context(), miniEmployeeActor(e), cmd)
		return greenResult(c, 200, map[string]bool{"deleted": cmd.Deleted}, err)
	}))
}
