package customerportal

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
)

type miniIncreaseErrorService struct{ fakeService }

func (s miniIncreaseErrorService) IncreaseProcessingRequest(context.Context, string, app.ProcessingIncreaseCommand) (app.ProcessingRequest, error) {
	return app.ProcessingRequest{}, s.err
}

func TestMiniIncreaseReportsKnownErrorsWithoutLeakingInternalDetails(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		want string
	}{
		{errors.New("工序已经开始，工单已锁定"), 409, "工序已经开始，工单已锁定"},
		{errors.New("工单数量已变化，请重新核对"), 409, "工单数量已变化，请重新核对"},
		{errors.New("找不到这张客户工单"), 404, "找不到这张客户工单"},
		{errors.New("请输入大于原数量的新数量并重新提交"), 400, "请输入大于原数量的新数量并重新提交"},
		{fmt.Errorf("commit: %w", &pgconn.PgError{Code: "40001", Message: "internal_project"}), 409, "工单已被其他操作修改，请刷新后重试"},
		{&app.ProcessingMaterialsUnavailableError{}, 409, "新增数量所需物料不足"},
		{errors.New("sql: 工单数量已变化，请重新核对; internal_project"), 500, "internal error"},
	} {
		e := echo.New()
		RegisterRoutes(e, Dependencies{CustomerPortal: miniIncreaseErrorService{fakeService{err: tc.err}}})
		req := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests/7/increase", strings.NewReader(`{"qty":11,"expected_qty":10,"item_id":20,"idempotency_key":"increase"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer test-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) || strings.Contains(rec.Body.String(), "internal_project") {
			t.Errorf("input %q: got %d %s", tc.err, rec.Code, rec.Body.String())
		}
	}
}
