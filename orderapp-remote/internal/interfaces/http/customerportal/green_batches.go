package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
	"strconv"

	"github.com/labstack/echo/v4"
	portalapp "orderapp/internal/application/customerportal"
	app "orderapp/internal/application/greenbatch"
)

type GreenBatchStore interface {
	greenTablesStore
	Tags(context.Context, string, string, int) ([]app.Tag, error)
	SetTag(context.Context, string, app.TagChange, bool) (app.Tag, error)
	Preview(context.Context, app.Save) (string, error)
	Config(context.Context) (app.Config, error)
	Change(context.Context, string, app.Change) (app.Config, error)
	List(context.Context, string, int) ([]app.Batch, error)
	Get(context.Context, string) (app.Batch, error)
	Delete(context.Context, string, string, int) error
	Renumber(context.Context, string, string, app.RenumberCommand) (app.Batch, error)
	Save(context.Context, string, int64, string, app.Save) (app.Batch, error)
	AddPhoto(context.Context, string, string, []byte) (string, error)
	Photo(context.Context, string) (string, []byte, error)
}

func greenResult(c echo.Context, status int, v any, err error) error {
	if err == nil {
		return c.JSON(status, v)
	}
	switch {
	case errors.Is(err, app.ErrInvalid):
		status = 400
	case errors.Is(err, app.ErrMissing):
		status = 404
	case errors.Is(err, app.ErrConflict), errors.Is(err, app.ErrReferenced):
		status = 409
	default:
		return miniInternalError(c)
	}
	return c.JSON(status, map[string]string{"error": err.Error()})
}

func greenBatchQuery(c echo.Context) (app.BatchQuery, error) {
	q := app.BatchQuery{
		Search: c.QueryParam("q"), Stage: c.QueryParam("stage"),
		Sort: c.QueryParam("sort"), Order: c.QueryParam("order"), Cursor: c.QueryParam("cursor"),
	}
	if raw := c.QueryParam("filters"); raw != "" && json.Unmarshal([]byte(raw), &q.Filters) != nil {
		return q, app.ErrInvalid
	}
	if raw := c.QueryParam("date_ranges"); raw != "" && (json.Unmarshal([]byte(raw), &q.DateRanges) != nil || q.DateRanges == nil) {
		return q, app.ErrInvalid
	}
	if len(q.Filters)+len(q.DateRanges) > 100 {
		return q, app.ErrInvalid
	}
	return q, nil
}

type greenHandler func(echo.Context, portalapp.CurrentContext, GreenBatchStore) error

func registerGreenBatches(e *echo.Echo, portal Service, store GreenBatchStore) {
	route := func(permission string, h greenHandler) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Response().Header().Set("Cache-Control", "private, no-store")
			token := miniTokenFromHeader(c.Request().Header.Get("Authorization"))
			if token == "" {
				return miniEmployeeAuthError(c, errMiniEmployeeLoginRequired)
			}
			if portal == nil {
				return miniInternalError(c)
			}
			employee, err := portal.Me(c.Request().Context(), token)
			if err != nil {
				return miniEmployeeAuthError(c, err)
			}
			if (employee.AccountType != "employee" && employee.AccountType != "green_external") || employee.EmployeeID <= 0 || !containsMiniRole(employee.Permissions, app.Write) || !containsMiniRole(employee.Permissions, permission) {
				return miniEmployeeAuthError(c, errMiniEmployeeForbidden)
			}
			if store == nil {
				return miniInternalError(c)
			}
			ledger := store
			if employee.AccountType == "green_external" {
				base, ok := store.(pg.Store)
				if !ok {
					return miniInternalError(c)
				}
				scoped, err := base.External(c.Request().Context(), employee.EmployeeID)
				if err != nil {
					return miniInternalError(c)
				}
				ledger = scoped
			}
			return h(c, employee, ledger)
		}
	}
	g := e.Group("/api/mini/employee/green")
	registerGreenTables(g, route)
	config := func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.Config(c.Request().Context())
		return greenResult(c, 200, v, err)
	}
	g.GET("/tags", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		page, _ := strconv.Atoi(c.QueryParam("page"))
		if page < 1 {
			page = 1
		}
		if page > 10000000 {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.Tags(c.Request().Context(), c.QueryParam("field"), c.QueryParam("q"), page)
		return greenResult(c, 200, v, err)
	}))
	tagHandler := func(manage bool) greenHandler {
		return func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
			var cmd app.TagChange
			c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 32768)
			if err := c.Bind(&cmd); err != nil {
				return greenResult(c, 400, nil, app.ErrInvalid)
			}
			v, err := store.SetTag(c.Request().Context(), miniEmployeeActor(employee), cmd, manage)
			return greenResult(c, 200, v, err)
		}
	}
	g.POST("/tags", route(app.Write, tagHandler(false)))
	g.PUT("/tags", route(app.Configure, tagHandler(true)))
	g.POST("/preview", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.Save
		c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 1<<20)
		if err := c.Bind(&cmd); err != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		no, err := store.Preview(c.Request().Context(), cmd)
		return greenResult(c, 200, map[string]string{"no": no}, err)
	}))
	g.GET("/config", route(app.Write, config))
	g.GET("/settings", route(app.Configure, config))
	g.PUT("/config", route(app.Configure, func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
		c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 1<<20)
		var cmd app.Change
		if err := c.Bind(&cmd); err != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.Change(c.Request().Context(), miniEmployeeActor(employee), cmd)
		return greenResult(c, 200, v, err)
	}))
	g.GET("/export", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		repo, ok := store.(interface {
			Export(context.Context, bool) ([]byte, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		data, err := repo.Export(c.Request().Context(), c.QueryParam("photos") == "1")
		if err != nil {
			return greenResult(c, 500, nil, err)
		}
		c.Response().Header().Set("Content-Disposition", "attachment; filename=green-batches.xlsx")
		return c.Blob(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
	}))
	g.GET("/list", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		q, err := greenBatchQuery(c)
		if err != nil {
			return greenResult(c, 400, nil, err)
		}
		repo, ok := store.(interface {
			Query(context.Context, app.BatchQuery) (app.BatchPage, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		v, err := repo.Query(c.Request().Context(), q)
		return greenResult(c, 200, v, err)
	}))
	g.GET("/sum", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		q, err := greenBatchQuery(c)
		if err != nil {
			return greenResult(c, 400, nil, err)
		}
		repo, ok := store.(interface {
			Sum(context.Context, app.BatchQuery, string) (app.BatchSum, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		v, err := repo.Sum(c.Request().Context(), q, c.QueryParam("field"))
		return greenResult(c, 200, v, err)
	}))
	g.GET("/batches", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		page, _ := strconv.Atoi(c.QueryParam("page"))
		if page < 1 {
			page = 1
		}
		if page > 10000000 {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.List(c.Request().Context(), c.QueryParam("q"), page)
		return greenResult(c, 200, v, err)
	}))
	g.GET("/batches/:no", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		v, err := store.Get(c.Request().Context(), c.Param("no"))
		return greenResult(c, 200, v, err)
	}))
	save := route(app.Write, func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.Save
		c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 1<<20)
		if err := c.Bind(&cmd); err != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.Save(c.Request().Context(), miniEmployeeActor(employee), employee.EmployeeID, c.Param("no"), cmd)
		return greenResult(c, 200, v, err)
	})
	g.POST("/batches/:no/renumber", route(app.Write, func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
		var cmd app.RenumberCommand
		c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, 1<<20)
		if err := c.Bind(&cmd); err != nil {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		v, err := store.Renumber(c.Request().Context(), miniEmployeeActor(employee), c.Param("no"), cmd)
		return greenResult(c, 200, v, err)
	}))
	g.DELETE("/batches/:no", route(app.Write, func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
		version, err := strconv.Atoi(c.QueryParam("version"))
		if err != nil || version < 1 {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		err = store.Delete(c.Request().Context(), miniEmployeeActor(employee), c.Param("no"), version)
		return greenResult(c, 200, map[string]bool{"deleted": true}, err)
	}))
	g.POST("/batches", save)
	g.PUT("/batches/:no", save)
	g.POST("/photos", route(app.Write, func(c echo.Context, employee portalapp.CurrentContext, store GreenBatchStore) error {
		const limit = 8 << 20
		c.Request().Body = http.MaxBytesReader(c.Response().Writer, c.Request().Body, limit+(64<<10))
		file, err := c.FormFile("file")
		if err != nil || file.Size <= 0 || file.Size > limit {
			return c.JSON(400, map[string]string{"error": "请选择 8 MB 以内的图片"})
		}
		f, err := file.Open()
		if err != nil {
			return miniInternalError(c)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil || len(data) > limit {
			return greenResult(c, 400, nil, app.ErrInvalid)
		}
		ctx := c.Request().Context()
		mime, compact, err := compactGreenPhoto(ctx, data)
		if err != nil {
			return greenResult(c, 400, nil, err)
		}
		id, err := store.AddPhoto(ctx, miniEmployeeActor(employee), mime, compact)
		return greenResult(c, 201, map[string]string{"id": id}, err)
	}))
	g.GET("/photos/:id", route(app.Write, func(c echo.Context, _ portalapp.CurrentContext, store GreenBatchStore) error {
		mime, data, err := store.Photo(c.Request().Context(), c.Param("id"))
		if err != nil {
			return greenResult(c, 200, nil, err)
		}
		if c.QueryParam("view") == "compact" && len(data) >= greenPhotoLimit {
			mime, data, err = compactGreenPhoto(c.Request().Context(), data)
			if err != nil {
				return greenResult(c, 400, nil, err)
			}
		}
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")
		return c.Blob(200, mime, data)
	}))
}
