package customerportal

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	customer "orderapp/internal/application/customer"
	portal "orderapp/internal/application/customerportal"
)

type delegationHTTP struct {
	previewHTTPService
	admin   bool
	current portal.CurrentContext
}

func (s *delegationHTTP) Me(ctx context.Context, token string) (portal.CurrentContext, error) {
	if token == "staff" {
		user := portal.CurrentContext{AccountType: "employee", EmployeeID: 15, MiniUserID: 511}
		if s.admin {
			user.Roles = []string{"admin"}
		}
		return user, nil
	}
	if token == "admin-preview.delegate" {
		return s.current, nil
	}
	return s.previewHTTPService.Me(ctx, token)
}
func (s *delegationHTTP) StartCustomerDelegation(_ context.Context, token string, id int64) (portal.AdminPreviewSession, error) {
	if token != "staff" || (id != 74 && !(s.admin && (id == 75 || id == 77))) {
		return portal.AdminPreviewSession{}, portal.ErrAdminPreviewDenied
	}
	return portal.AdminPreviewSession{Token: "admin-preview.delegate"}, nil
}
func delegationRequest(e *echo.Echo, token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestCustomerDelegationDirectoryAndExplicitEntry(t *testing.T) {
	owner, other := 15, 16
	customers := &miniEmployeeCustomersFake{listResult: customer.ListResult{Rows: []customer.CustomerRow{
		{ID: 74, Name: "负责客户", ResponsibleEmployeeID: &owner, PortalEnabled: true, Active: true},
		{ID: 75, Name: "他人客户", ResponsibleEmployeeID: &other, PortalEnabled: true, Active: true},
		{ID: 76, Name: "未开通", ResponsibleEmployeeID: &owner, Active: true},
		{ID: 77, Name: "未分配客户", PortalEnabled: true, Active: true},
		{ID: 78, Name: "停用客户", ResponsibleEmployeeID: &owner, PortalEnabled: true},
	}}}
	svc := &delegationHTTP{}
	e := echo.New()
	registerAdminPreviewAPI(e, svc, customers)
	const entry = "/api/mini/employee/customer-preview"
	for _, admin := range []bool{false, true} {
		svc.admin = admin
		r := delegationRequest(e, "staff", "GET", entry+"/customers?q=客户", "")
		var directory struct {
			Rows []struct {
				ID     int64 `json:"id"`
				CanAct bool  `json:"can_act_for_customer"`
			} `json:"rows"`
		}
		wantIDs := []int64{74}
		if admin {
			wantIDs = append(wantIDs, 75, 77)
		}
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &directory) != nil || len(directory.Rows) != len(wantIDs) ||
			customers.listActor.EmployeeID != 15 || customers.listActor.IsAdmin != admin {
			t.Fatalf("directory admin=%t: %d %s actor=%+v", admin, r.Code, r.Body, customers.listActor)
		}
		for i, row := range directory.Rows {
			if row.ID != wantIDs[i] || !row.CanAct {
				t.Errorf("admin=%t expected writable customer %d, got %+v", admin, wantIDs[i], row)
			}
		}
		for _, payload := range []string{`{"customer_id":75,"act_for_customer":true,"employee_id":16,"is_admin":true}`, `{"customer_id":77,"act_for_customer":true}`} {
			response := delegationRequest(e, "staff", "POST", entry, payload)
			if admin && response.Code != 200 || !admin && response.Code != 403 {
				t.Errorf("entry admin=%t %s: %d %s", admin, payload, response.Code, response.Body)
			}
		}
	}
	for _, tc := range []struct {
		token, body string
		status      int
	}{
		{"staff", `{"customer_id":74,"act_for_customer":true}`, 200},
		{"employee", `{"customer_id":74}`, 200},
	} {
		r := delegationRequest(e, tc.token, "POST", entry, tc.body)
		if r.Code != tc.status || r.Code == 200 && strings.Contains(r.Body.String(), "admin-preview.delegate") != (tc.token == "staff") {
			t.Errorf("entry %s: %d %s", tc.body, r.Code, r.Body.String())
		}
	}
}

func TestCustomerDelegationBusinessRoutesAndPrincipal(t *testing.T) {
	svc := &delegationHTTP{}
	if err := json.Unmarshal([]byte(`{"account_type":"preview","current_customer_id":74,"acting_employee_id":15,"mini_user_id":511,"can_act_for_customer":true}`), &svc.current); err != nil {
		t.Fatal(err)
	}
	svc.current.Capabilities = []portal.Capability{{Code: portal.CapabilityDirectShip, Enabled: true}, {Code: portal.CapabilitySettlement, Enabled: true}}
	f := &miniCustomerFulfillmentFake{}
	e := echo.New()
	registerAdminPreviewAPI(e, svc, nil)
	registerMiniCustomerFulfillmentAPI(e, svc, f, nil, "")
	request := func(method, path, body string, want int) {
		t.Helper()
		r := delegationRequest(e, "admin-preview.delegate", method, path, body)
		if r.Code != want {
			t.Errorf("%s %s got %d want %d: %s", method, path, r.Code, want, r.Body.String())
		}
	}
	spoof := `{"customer_id":999,"actor":"fake","employee_id":78,"mini_user_id":1,"employee_adjustment":true}`
	request("POST", "/api/mini/direct-ship/preview", spoof, 200)
	request("POST", "/api/mini/direct-ship/requests", spoof, 201)
	request("POST", "/api/mini/direct-ship/requests/23/cancel", "{}", 200)
	request("POST", "/api/mini/customer-account/settlements/5/confirm", `{"statement_revision":"ok"}`, 200)
	request("POST", "/api/mini/customer-account/settlements/5/disputes", `{"statement_revision":"ok","reason":"金额"}`, 201)
	if c := f.submitCmd; c.CustomerID != 74 || c.MiniUserID != 511 || c.EmployeeID != 15 || c.Actor != "employee:15" || c.EmployeeAdjustment || f.previewCmd.Actor != c.Actor || f.cancelCustomerID != 74 || f.cancelActor != c.Actor || f.confirmCmd.CustomerID != 74 || f.confirmCmd.Actor != c.Actor || f.disputeCmd.Actor != c.Actor {
		t.Errorf("wrong business identity: %+v %+v", c, f.confirmCmd)
	}
	request("POST", "/api/mini/product-orders", spoof, 403)
	svc.current.Capabilities = nil
	request("POST", "/api/mini/direct-ship/requests", spoof, 403)
	if f.calls != 5 {
		t.Errorf("business calls %d", f.calls)
	}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/mini/processing-history/:section", 204}, {"GET", "/api/mini/share-settings", 204}, {"GET", "/api/mini/price-table-entries/:key", 204}, {"GET", "/api/pages/:key", 204}, {"GET", "/api/pages/:key/images/:asset", 204},
		{"GET", "/api/mini/processing/catalog", 204}, {"POST", "/api/mini/processing-requests", 204},
		{"POST", "/api/customer-recipient/parse", 204}, {"POST", "/api/mini/recipient-addresses", 204},
		{"PUT", "/api/mini/recipient-addresses/:id", 204}, {"DELETE", "/api/mini/recipient-addresses/:id", 204},
		{"POST", "/api/mini/mall/orders", 204}, {"POST", "/api/mini/resale-bean-lists/publications", 204},
		{"GET", "/api/mini/employee/orders", 403}, {"GET", "/api/customers", 403}, {"POST", "/api/mini/current-customer", 403},
		{"PUT", "/api/mini/registration", 403}, {"POST", "/api/mini/official-account/binding-codes", 403},
		{"POST", "/api/mini/unknown", 403}, {"GET", "/api/mini/unknown", 403},
	} {
		e.Add(tc.method, tc.path, func(c echo.Context) error { return c.NoContent(204) })
		request(tc.method, strings.NewReplacer(":id", "2", ":key", "entry", ":asset", "photo", ":section", "charges").Replace(tc.path), "{}", tc.want)
	}
}
