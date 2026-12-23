package company

import (
	"errors"
	"fmt"
	"net/http"
	support "orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"

	companyapp "orderapp/internal/application/company"

	"github.com/labstack/echo/v4"
)

const employeePhoneAlreadyUsedMessage = "该手机号已被其他员工或客户外部账号使用"

type DepartmentItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type EmployeeItem struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	DepartmentID int64  `json:"department_id"`
	Department   string `json:"department"`
	Active       bool   `json:"active"`
}

type EmployeeUpsertReq struct {
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	DepartmentID int64  `json:"department_id"`
	Active       *bool  `json:"active"`
}

type DepartmentUpsertReq struct {
	Name   string `json:"name"`
	Active *bool  `json:"active"`
}

func registerCompanyStaffPages(e *echo.Echo) {
	e.GET("/company/departments", func(c echo.Context) error {
		return support.VueShellRedirect(c, "departments")
	})

	e.GET("/company/employees", func(c echo.Context) error {
		return support.VueShellRedirect(c, "employees")
	})
}

func registerCompanyStaffAPI(e *echo.Echo, companySvc *companyapp.Service) {
	e.GET("/api/company/departments", func(c echo.Context) error {
		rows, err := companySvc.ListDepartments(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, departmentItemsFromApp(rows))
	})
	// DEV-050: department maintenance API
	e.POST("/api/company/departments", func(c echo.Context) error {
		var req DepartmentUpsertReq
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		id, err := companySvc.CreateDepartment(c.Request().Context(), companyapp.DepartmentCommand{
			Name:   req.Name,
			Active: activeOrDefault(req.Active),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"id": id})
	})
	e.PUT("/api/company/departments/:id", func(c echo.Context) error {
		id, err := parseCompanyIDParam(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		var req DepartmentUpsertReq
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		err = companySvc.UpdateDepartment(c.Request().Context(), id, companyapp.DepartmentCommand{
			Name:   req.Name,
			Active: activeOrDefault(req.Active),
		})
		if err != nil && strings.Contains(err.Error(), "not found") {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})

	for _, path := range []string{"/api/company/employees", "/api/company/external-users"} {
		external := path == "/api/company/external-users"
		e.GET(path, func(c echo.Context) error {
			departmentID := int64(0)
			if v := strings.TrimSpace(c.QueryParam("department_id")); v != "" {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
					departmentID = n
				}
			}
			rows, err := companySvc.ListEmployees(c.Request().Context(), departmentID, external)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			return c.JSON(http.StatusOK, employeeItemsFromApp(rows))
		})

		e.POST(path, func(c echo.Context) error {
			var req EmployeeUpsertReq
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
			}
			id, err := companySvc.CreateEmployee(c.Request().Context(), companyapp.EmployeeCommand{External: external,
				Name:         req.Name,
				Phone:        req.Phone,
				DepartmentID: req.DepartmentID,
				Active:       activeOrDefault(req.Active),
			})
			if errors.Is(err, companyapp.ErrEmployeePhoneAlreadyUsed) {
				return c.JSON(http.StatusConflict, map[string]string{"error": employeePhoneAlreadyUsedMessage})
			}
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			}
			return c.JSON(http.StatusOK, map[string]any{"id": id})
		})

		e.PUT(path+"/:id", func(c echo.Context) error {
			id, err := parseCompanyIDParam(c)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			}
			var req EmployeeUpsertReq
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
			}
			err = companySvc.UpdateEmployee(c.Request().Context(), id, companyapp.EmployeeCommand{External: external,
				Name:         req.Name,
				Phone:        req.Phone,
				DepartmentID: req.DepartmentID,
				Active:       activeOrDefault(req.Active),
			})
			if errors.Is(err, companyapp.ErrEmployeePhoneAlreadyUsed) {
				return c.JSON(http.StatusConflict, map[string]string{"error": employeePhoneAlreadyUsedMessage})
			}
			if err != nil && strings.Contains(err.Error(), "not found") {
				return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
			}
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			}
			return c.JSON(http.StatusOK, map[string]any{"ok": true})
		})
	}
}

func activeOrDefault(v *bool) bool {
	if v == nil {
		return true
	}
	return *v
}

func parseCompanyIDParam(c echo.Context) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("id required")
	}
	return id, nil
}

func departmentItemsFromApp(rows []companyapp.Department) []DepartmentItem {
	out := make([]DepartmentItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, DepartmentItem{ID: row.ID, Name: row.Name, Active: row.Active})
	}
	return out
}

func employeeItemsFromApp(rows []companyapp.Employee) []EmployeeItem {
	out := make([]EmployeeItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, EmployeeItem{
			ID:           row.ID,
			Name:         row.Name,
			Phone:        row.Phone,
			DepartmentID: row.DepartmentID,
			Department:   row.Department,
			Active:       row.Active,
		})
	}
	return out
}
