package customerportal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestAdminPreviewCustomerContextAndAudit(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	repo := NewRepository(pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.company_employees (id bigint primary key, name text, phone text)`, schema)); err != nil {
		t.Fatal(err)
	}
	var a, b, inactive int64
	for _, c := range []struct {
		name   string
		active bool
		id     *int64
	}{{"甲", true, &a}, {"乙", true, &b}, {"停用", false, &inactive}} {
		if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name,active) VALUES($1,$2) RETURNING id`, schema), c.name, c.active).Scan(c.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_portal_profiles(customer_id,enabled) VALUES($1,true),($2,true),($3,true)`, schema), a, b, inactive); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled,config_json) VALUES($1,'product_order',true,'{}')`, schema), a); err != nil {
		t.Fatal(err)
	}
	ca, err := repo.AdminPreviewCustomer(ctx, a)
	if err != nil || ca.CurrentCustomerID != a || ca.CurrentCustomerName != "甲" || !ca.HasCapability("product_order") {
		t.Fatalf("customer A: %+v %v", ca, err)
	}
	cb, err := repo.AdminPreviewCustomer(ctx, b)
	if err != nil || cb.CurrentCustomerID != b || cb.HasCapability("product_order") {
		t.Fatalf("customer B: %+v %v", cb, err)
	}
	if _, err = repo.AdminPreviewCustomer(ctx, inactive); err == nil {
		t.Fatal("inactive customer accepted")
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_portal_profiles SET enabled=false WHERE customer_id=$1`, schema), b); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.AdminPreviewCustomer(ctx, b); err == nil {
		t.Fatal("disabled customer portal accepted")
	}
	if err = repo.AdminPreviewAudit(ctx, 15, a, "enter"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE actor='employee:15' AND entity_type='customer_preview' AND entity_id=$1 AND action='enter' AND meta->>'employee_id'='15' AND meta->>'customer_id'=$2`, schema), a, fmt.Sprint(a)).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count=%d err=%v", count, err)
	}
}

func TestWechatAdminPreviewSecurity(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	var employeeID, customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.company_employees(name,phone,account_type,department_id,active) VALUES('admin','13960009998','internal_employee',(SELECT id FROM %s.company_departments WHERE active LIMIT 1),true) RETURNING id`, schema, schema)).Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.employee_roles(employee_id,role_code) VALUES($1,'admin')`, schema), employeeID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('客户甲') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	seedEnabledCustomerPortalProfiles(t, ctx, pool, schema, customerID)
	login, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("d", 64), OpenID: "verified-wx", Phone: "13960009998"})
	if err != nil || login.AccountType != "employee" {
		t.Fatalf("wechat login: %+v %v", login, err)
	}
	svc := app.NewService(repo, nil)
	preview, err := svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.Me(ctx, preview.Token)
	if err != nil || current.AccountType != "preview" || current.MiniUserID != 0 || current.CurrentCustomerID != customerID || len(current.Bindings) != 0 {
		t.Fatalf("preview context: %+v %v", current, err)
	}
	if err = svc.EndAdminPreview(ctx, preview.Token); err != nil {
		t.Fatal(err)
	}
	if current, err = svc.Me(ctx, login.Token); err != nil || current.AccountType != "employee" {
		t.Fatalf("employee session changed: %+v %v", current, err)
	}
	second, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("e", 64), OpenID: "other-wx", Phone: "13960009998"})
	if err != nil {
		t.Fatal(err)
	}
	preview, err = svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.LogoutPreviewEmployee(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, login.Token); err == nil {
		t.Fatal("logged-out employee session accepted")
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("derived preview survived employee logout")
	}
	if _, err = svc.Me(ctx, second.Token); err != nil {
		t.Fatalf("other device was logged out: %v", err)
	}
	var logoutAudit int
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='mini_employee_session' AND action='logout' AND entity_id=$1`, schema), employeeID).Scan(&logoutAudit); err != nil || logoutAudit != 1 {
		t.Fatalf("logout audit count=%d err=%v", logoutAudit, err)
	}
	login = second
	preview, err = svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_portal_profiles SET enabled=false WHERE customer_id=$1`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_portal_profiles SET enabled=true WHERE customer_id=$1`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("disabled and reenabled portal revived idle preview")
	}
	preview, err = svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.employee_roles WHERE employee_id=$1 AND role_code='admin'`, schema), employeeID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.employee_roles(employee_id,role_code) VALUES($1,'admin')`, schema), employeeID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("removed and restored admin revived idle preview")
	}
	preview, err = svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_portal_profiles SET enabled=false WHERE customer_id=$1`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("disabled customer portal remained accessible")
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_portal_profiles SET enabled=true WHERE customer_id=$1`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("preview resumed after customer portal was disabled")
	}
	preview, err = svc.StartAdminPreview(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.employee_roles WHERE employee_id=$1 AND role_code='admin'`, schema), employeeID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, preview.Token); err == nil {
		t.Fatal("revoked admin retained preview access")
	}
}

func TestCustomerDelegationPostgresEmployeeAuditAndReassignment(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	var employeeID, customerID, otherID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active) VALUES('销售','13960009997','internal_employee',(SELECT id FROM %[1]s.company_departments WHERE active LIMIT 1),true) RETURNING id", schema)).Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO "+schema+".employee_roles(employee_id,role_code) VALUES($1,'sales')", employeeID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO "+schema+".customers(name,responsible_employee_id) VALUES('归属客户',$1) RETURNING id", employeeID).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO "+schema+".customers(name) VALUES('其他客户') RETURNING id").Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	seedEnabledCustomerPortalProfiles(t, ctx, pool, schema, customerID, otherID)
	if _, err := pool.Exec(ctx, "INSERT INTO "+schema+".customer_service_capabilities(customer_id,capability_code,enabled,config_json) VALUES($1,$2,true,'{}')", customerID, app.CapabilityDirectShip); err != nil {
		t.Fatal(err)
	}
	login, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("f", 64), OpenID: "responsible-employee", Phone: "13960009997"})
	if err != nil || login.AccountType != "employee" {
		t.Fatalf("employee session: %v", err)
	}
	svc := app.NewService(repo, nil)
	if _, err = svc.StartCustomerDelegation(ctx, login.Token, otherID); err == nil {
		t.Fatal("unassigned customer allowed")
	}
	if _, err = svc.StartAdminPreview(ctx, login.Token, customerID); err == nil {
		t.Fatal("legacy admin-only endpoint allowed")
	}
	issued, err := svc.StartCustomerDelegation(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.Me(ctx, issued.Token)
	if err != nil || !current.CanActForCustomer || current.ActingEmployeeID != employeeID || current.MiniUserID != login.MiniUserID || current.CurrentCustomerID != customerID {
		t.Fatalf("delegation context: %+v %v", current, err)
	}
	row, err := svc.SaveRecipientAddress(ctx, issued.Token, app.SaveCustomerRecipientAddressCommand{CustomerID: otherID, RecipientName: "门店", Phone: "13800138000", DetailAddress: "测试路", Actor: "forged"})
	if err != nil || row.CustomerID != customerID {
		t.Fatalf("save: %+v %v", row, err)
	}
	batch, err := svc.CreateDirectShipBatch(ctx, issued.Token, app.CreateDirectShipBatchCommand{CustomerID: otherID, SourceName: "代发单", TotalRows: 1})
	if err != nil {
		t.Fatal(err)
	}
	var audited bool
	if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM "+schema+".audit_logs WHERE actor=$1 AND entity_type='direct_ship_import_batch' AND entity_id=$2 AND meta->>'customer_id'=$3)", fmt.Sprintf("employee:%d", employeeID), batch.ID, fmt.Sprint(customerID)).Scan(&audited); err != nil || !audited {
		t.Fatalf("missing import audit: %v", err)
	}
	if err = svc.EndAdminPreview(ctx, issued.Token); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE actor=$1 AND meta->>'customer_id'=$2 AND ((entity_type='customer_delegation' AND action IN ('enter','exit') AND meta->>'employee_id'=$3 AND meta->>'employee_name'='销售' AND meta->>'customer_name'='归属客户') OR (entity_type='customer_recipient_address' AND action='create_recipient_address' AND entity_id=$4))", fmt.Sprintf("employee:%d", employeeID), fmt.Sprint(customerID), fmt.Sprint(employeeID), row.ID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("audit count=%d err=%v", count, err)
	}
	issued, err = svc.StartCustomerDelegation(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".customers SET responsible_employee_id=0 WHERE id=$1", customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".customers SET responsible_employee_id=$2 WHERE id=$1", customerID, employeeID); err != nil {
		t.Fatal(err)
	}
	if err = svc.DeleteRecipientAddress(ctx, issued.Token, row.ID, row.Revision); err == nil {
		t.Fatal("session still active after reassignment and restoration")
	}
	issued, err = svc.StartCustomerDelegation(ctx, login.Token, customerID)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.LogoutPreviewEmployee(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, issued.Token); err == nil {
		t.Fatal("delegation survived employee logout")
	}
}

func TestCustomerDelegationPostgresAdminScopeAuditAndRevocation(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	svc := app.NewService(repo, nil)
	var adminID, ownerID, assignedID, unassignedID int64
	addEmployee := "INSERT INTO " + schema + ".company_employees(name,phone,account_type,department_id,active) VALUES($1,$2,'internal_employee',(SELECT id FROM " + schema + ".company_departments WHERE active LIMIT 1),true) RETURNING id"
	if err := pool.QueryRow(ctx, addEmployee, "管理员", "13960009996").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, addEmployee, "其他负责人", "13960009995").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO "+schema+".employee_roles(employee_id,role_code) VALUES($1,'sales'),($1,'admin')", adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO "+schema+".customers(name,responsible_employee_id) VALUES('他人客户',$1) RETURNING id", ownerID).Scan(&assignedID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO "+schema+".customers(name) VALUES('未分配客户') RETURNING id").Scan(&unassignedID); err != nil {
		t.Fatal(err)
	}
	seedEnabledCustomerPortalProfiles(t, ctx, pool, schema, assignedID, unassignedID)
	login, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("a", 64), OpenID: "admin-delegate", Phone: "13960009996"})
	if err != nil || login.AccountType != "employee" {
		t.Fatalf("admin employee login: %v", err)
	}
	assigned, err := svc.StartCustomerDelegation(ctx, login.Token, assignedID)
	if err != nil {
		t.Fatalf("admin cannot act for another employee's customer: %v", err)
	}
	unassigned, err := svc.StartCustomerDelegation(ctx, login.Token, unassignedID)
	if err != nil {
		t.Fatalf("admin cannot act for unassigned customer: %v", err)
	}
	current, err := svc.Me(ctx, assigned.Token)
	if err != nil || !current.CanActForCustomer || current.ActingEmployeeID != adminID || current.ResponsibleEmployeeID != ownerID || current.CurrentCustomerID != assignedID || current.EmployeeID != 0 || len(current.Roles) != 0 {
		t.Fatalf("wrong admin delegation context: %+v %v", current, err)
	}
	row, err := svc.SaveRecipientAddress(ctx, assigned.Token, app.SaveCustomerRecipientAddressCommand{CustomerID: unassignedID, Actor: fmt.Sprintf("employee:%d", ownerID), RecipientName: "门店", Phone: "13800138000", DetailAddress: "测试路"})
	if err != nil || row.CustomerID != assignedID {
		t.Fatalf("address escaped selected customer: %+v %v", row, err)
	}
	if rows, err := svc.ListRecipientAddresses(ctx, unassigned.Token); err != nil || len(rows) != 0 {
		t.Fatalf("unassigned customer address book: %d rows, err=%v", len(rows), err)
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE actor=$1 AND meta->>'customer_id'=$2 AND entity_type='customer_recipient_address' AND action='create_recipient_address' AND entity_id=$3", fmt.Sprintf("employee:%d", adminID), fmt.Sprint(assignedID), row.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("admin address audit count=%d err=%v", count, err)
	}
	if _, err = pool.Exec(ctx, "DELETE FROM "+schema+".employee_roles WHERE employee_id=$1 AND role_code='admin'", adminID); err != nil {
		t.Fatal(err)
	}
	if err = svc.DeleteRecipientAddress(ctx, assigned.Token, row.ID, row.Revision); !errors.Is(err, app.ErrAdminPreviewDenied) {
		t.Fatalf("expected revoked admin write to be denied, got %v", err)
	}
	if _, err = svc.StartCustomerDelegation(ctx, login.Token, assignedID); !errors.Is(err, app.ErrAdminPreviewDenied) {
		t.Fatalf("expected ordinary employee delegation to be denied, got %v", err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO "+schema+".employee_roles(employee_id,role_code) VALUES($1,'admin')", adminID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, unassigned.Token); !errors.Is(err, app.ErrAdminPreviewDenied) {
		t.Fatalf("expected restored role to require a new session, got %v", err)
	}
}
