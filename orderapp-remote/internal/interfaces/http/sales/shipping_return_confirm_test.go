package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	msg "orderapp/internal/application/messagecenter"
	app "orderapp/internal/application/sales"
)

func confirmReturnRequest(repo *returnAPIRepo, messages MessagePublisher, id, body string, employee bool) *httptest.ResponseRecorder {
	e := echo.New()
	if employee {
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				c.Set("employee_id", int64(7))
				c.Set("operator_employee", "发货员")
				return next(c)
			}
		})
	}
	registerOrderShippingExcelRoutes(e, app.NewService(repo), messages)
	req := httptest.NewRequest(http.MethodPost, "/api/orders/shipping-return-batches/"+id+"/confirm", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	e.ServeHTTP(out, req)
	return out
}

func confirmReturnBody(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"row_id":%d,"order_id":%d,"version":"v%d","tracking_no":"SF%d","actual_cents":%d}`, i+1, i+11, i+1, i+1, i*50)
	}
	return `{"items":[` + strings.Join(items, ",") + `]}`
}

func TestShippingReturnConfirmChecksBeforeDispatch(t *testing.T) {
	repo := &returnAPIRepo{}
	body := confirmReturnBody(2)
	if res := confirmReturnRequest(repo, nil, "7", body, false); res.Code != http.StatusForbidden {
		t.Fatalf("unbound employee got %d %s", res.Code, res.Body)
	}
	for _, id := range []string{"0", "-2", "abc"} {
		if res := confirmReturnRequest(repo, nil, id, body, true); res.Code != http.StatusBadRequest {
			t.Fatalf("invalid batch %s got %d", id, res.Code)
		}
	}
	invalid := []string{"{}", confirmReturnBody(0), confirmReturnBody(51), body + "{}"}
	for _, p := range [][2]string{
		{`"row_id":2`, `"row_id":1`}, {`"order_id":12`, `"order_id":11`},
		{`"row_id":2`, `"row_id":0`}, {`"order_id":12`, `"order_id":-1`},
		{`"SF2"`, `"SF1"`}, {`"SF2"`, `"sf1"`}, {`"SF2"`, `"SF3,SF4"`}, {`"SF2"`, `" "`},
		{`"v2"`, `" "`}, {`"actual_cents":50`, `"actual_cents":-1`},
		{`,"actual_cents":0`, ``}, {`"actual_cents":50`, `"actual_cents":null`},
		{`"actual_cents":50`, `"actual_cents":1.5`}, {`"actual_cents":50`, `"actual_cents":50,"force":true`},
	} {
		invalid = append(invalid, strings.Replace(body, p[0], p[1], 1))
	}
	for _, input := range invalid {
		res := confirmReturnRequest(repo, nil, "7", input, true)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid request %s got %d %s", input, res.Code, res.Body)
		}
	}
	if len(repo.confirmed) != 0 {
		t.Fatalf("invalid batch partially posted: %+v", repo.confirmed)
	}
}

type confirmReturnCall struct {
	actor   string
	batchID int64
	choice  app.ShippingReturnChoice
}

func (r *returnAPIRepo) ConfirmShippingReturn(_ context.Context, actor string, batchID int64, choice app.ShippingReturnChoice) (app.FillShipmentTrackingResult, error) {
	r.confirmed = append(r.confirmed, confirmReturnCall{actor, batchID, choice})
	switch choice.RowID {
	case 2:
		return app.FillShipmentTrackingResult{}, app.ShippingReturnConflict("订单已变化，请重新核对")
	case 3:
		return app.FillShipmentTrackingResult{}, errors.New("SQLSTATE 00000: internal query")
	case 4:
		return app.FillShipmentTrackingResult{}, nil // exact replay
	default:
		return app.FillShipmentTrackingResult{Updated: 1, OrderIDs: []int64{choice.OrderID}}, nil
	}
}

type returnConfirmPublisher struct{ orders []int64 }

func (p *returnConfirmPublisher) Publish(_ context.Context, cmd msg.PublishCommand) (int64, error) {
	p.orders = append(p.orders, cmd.SourceID)
	return 1, nil
}

func TestShippingReturnConfirmOutcomes(t *testing.T) {
	repo := &returnAPIRepo{}
	pub := &returnConfirmPublisher{}
	res := confirmReturnRequest(repo, pub, "7", confirmReturnBody(5), true)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "SQLSTATE") || strings.Contains(res.Body.String(), "internal query") {
		t.Fatalf("results %d %s", res.Code, res.Body)
	}
	var data struct {
		Results []app.ShippingReturnOutcome `json:"results"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil || len(data.Results) != 5 || len(repo.confirmed) != 5 {
		t.Fatalf("results %s %v", res.Body, err)
	}
	for i, r := range data.Results {
		call := repo.confirmed[i]
		if call.actor != "发货员" || call.batchID != 7 || call.choice.RowID != int64(i+1) || call.choice.OrderID != int64(i+11) || call.choice.Version != fmt.Sprintf("v%d", i+1) || call.choice.TrackingNo != fmt.Sprintf("SF%d", i+1) || call.choice.ActualCents != int64(i*50) {
			t.Fatalf("wrong reviewed row %#v", call)
		}
		ok := i == 0 || i == 3 || i == 4
		if r.RowID != call.choice.RowID || r.OrderID != call.choice.OrderID || r.Success != ok || (r.Error == "") != ok {
			t.Fatalf("outcome %d = %+v", i, r)
		}
	}
	if data.Results[1].Error != "订单已变化，请重新核对" || !reflect.DeepEqual(pub.orders, []int64{11, 15}) {
		t.Fatalf("outcomes %#v notifications %v", data.Results, pub.orders)
	}
	if msg := data.Results[2].Error; !strings.Contains(msg, "批次 7") || !strings.Contains(msg, "管理员") || strings.Contains(msg, "重试") {
		t.Fatalf("unexpected failure should point to the batch for investigation: %q", msg)
	}
	repo = &returnAPIRepo{}
	if res = confirmReturnRequest(repo, nil, "7", confirmReturnBody(50), true); res.Code != http.StatusOK || len(repo.confirmed) != 50 {
		t.Fatalf("50 orders got %d, processed %d", res.Code, len(repo.confirmed))
	}
}
