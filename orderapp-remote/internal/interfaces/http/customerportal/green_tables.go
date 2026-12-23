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
	Tables(context.Context, string) ([]app.Table, error)
	Table(context.Context, string, string) (app.Table, error)
	SaveTable(context.Context, string, app.Table, bool) (app.Table, error)
	Records(context.Context, string, int) ([]app.Record, error)
	ArchiveCorrections(context.Context, string, string, int) ([]app.RowCorrection, error)
	SetColumnOrder(context.Context, string, string, string, app.ColumnLayout) (int, error)
	MoveInstanceRow(context.Context, string, string, string, string, app.RowMove) (int, error)
	Instance(context.Context, string, string, int, bool) (app.TableInstance, error)
	SelectTemplate(context.Context, string, string, string, app.TemplateChoice) error
	SaveInstanceRow(context.Context, string, string, string, app.RecordSave, bool) (app.Record, error)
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
func registerGreenTables(g *echo.Group, route func(string, greenHandler) echo.HandlerFunc) {
	list := func(scope string) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
			v, err := store.Tables(c.Request().Context(), scope)
			return greenResult(c, 200, v, err)
		})
	}
	read := func(scope string) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
			v, err := store.Table(c.Request().Context(), c.Param("table"), scope)
			return greenResult(c, 200, v, err)
		})
	}
	g.GET("/templates", list("template"))
	g.GET("/templates/:table", read("template"))
	g.GET("/tables", list("archive"))
	g.GET("/tables/:table", read("archive"))
	table := func(create bool) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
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
	g.POST("/templates", table(true))
	g.PUT("/templates/:table", table(false))
	g.GET("/tables/:table/rows", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.Records(c.Request().Context(), c.Param("table"), greenPage(c))
		return greenResult(c, 200, v, err)
	}))
	g.GET("/tables/:table/rows/:row/corrections", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.ArchiveCorrections(c.Request().Context(), c.Param("table"), c.Param("row"), greenPage(c))
		return greenResult(c, 200, v, err)
	}))
	// Old clients may inspect the archive, but can no longer create shared business data.
	obsolete := route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		return c.JSON(409, map[string]string{"error": "共用表已归档，请更新小程序后从批次卡片录入"})
	})
	g.POST("/tables", obsolete)
	g.PUT("/tables/:table", obsolete)
	g.POST("/tables/:table/rows", obsolete)
	g.PUT("/tables/:table/rows/:row", obsolete)
	g.PUT("/dimensions/:field/table", obsolete)
	const instance = "/batches/:no/tables/:field"
	g.PUT(instance+"/column-order", route(app.Write, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
		var layout app.ColumnLayout
		if greenBody(c, &layout) != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		rev, err := store.SetColumnOrder(c.Request().Context(), miniEmployeeActor(e), c.Param("no"), c.Param("field"), layout)
		return greenResult(c, 200, map[string]int{"revision": rev}, err)
	}))
	g.GET(instance, route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.Instance(c.Request().Context(), c.Param("no"), c.Param("field"), greenPage(c), c.QueryParam("order") == "position")
		return greenResult(c, 200, v, err)
	}))
	g.PUT(instance, route(app.Write, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.TemplateChoice
		if greenBody(c, &cmd) != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		err := store.SelectTemplate(c.Request().Context(), miniEmployeeActor(e), c.Param("no"), c.Param("field"), cmd)
		return greenResult(c, 200, map[string]bool{"saved": err == nil}, err)
	}))
	record := func(create bool) echo.HandlerFunc {
		return route(app.Write, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
			var cmd app.RecordSave
			if greenBody(c, &cmd) != nil {
				return greenResult(c, 400, nil, app.ErrInvalid)
			}
			status := 201
			if !create {
				cmd.ID = c.Param("row")
				status = 200
			}
			v, err := store.SaveInstanceRow(c.Request().Context(), miniEmployeeActor(e), c.Param("no"), c.Param("field"), cmd, create)
			return greenResult(c, status, v, err)
		})
	}
	g.PUT(instance+"/rows/:row/position", route(app.Write, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.RowMove
		if greenBody(c, &cmd) != nil || !app.ValidRecordID(cmd.TargetID) || cmd.Revision < 1 {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		rev, err := store.MoveInstanceRow(c.Request().Context(), miniEmployeeActor(e), c.Param("no"), c.Param("field"), c.Param("row"), cmd)
		return greenResult(c, 200, map[string]int{"revision": rev}, err)
	}))
	g.POST(instance+"/rows", record(true))
	g.PUT(instance+"/rows/:row", record(false))
	g.GET("/tags/deleted", route(app.Configure, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.TagCandidates(c.Request().Context(), c.QueryParam("field"), c.QueryParam("q"), greenPage(c), true)
		return greenResult(c, 200, v, err)
	}))
	g.PUT("/tags/visibility", route(app.Configure, func(c echo.Context, e portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.TagVisibility
		if greenBody(c, &cmd) != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		err := store.SetTagVisibility(c.Request().Context(), miniEmployeeActor(e), cmd)
		return greenResult(c, 200, map[string]bool{"deleted": cmd.Deleted}, err)
	}))
}
