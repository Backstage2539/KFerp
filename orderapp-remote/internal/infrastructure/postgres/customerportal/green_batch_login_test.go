package customerportal

import (
	authapp "orderapp/internal/application/authz"
	companyapp "orderapp/internal/application/company"
	authpg "orderapp/internal/infrastructure/postgres/authz"
	companypg "orderapp/internal/infrastructure/postgres/company"

	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	green "orderapp/internal/application/greenbatch"
	"strings"
	"testing"
)

func TestGreenBatchOnlyEmployeeLoginAndRevocation(t *testing.T) {
	testGreenLoginAndRevocation(t, "internal_employee", "employee")
}
func TestGreenExternalUserLoginAndRevocation(t *testing.T) {
	testGreenLoginAndRevocation(t, "green_external", "green_external")
}
func testGreenLoginAndRevocation(t *testing.T, kind, wantType string) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	phone := "13960009991"
	var id int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active) VALUES('加工员工',$1,$2,(SELECT id FROM %[1]s.company_departments LIMIT 1),true) RETURNING id", schema), phone, kind).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.employee_roles(employee_id,role_code) VALUES($1,'green_batch_operator')", schema), id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.employee_login_passwords(employee_id,password_hash) VALUES($1,$2)", schema), id, customerPortalTestPasswordHash("green-test")); err != nil {
		t.Fatal(err)
	}
	password, err := repo.CreatePasswordLoginSession(ctx, app.CreatePasswordLoginSessionCommand{Login: phone, Password: "green-test"})
	if err != nil {
		t.Fatal(err)
	}
	wx, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("e", 64), OpenID: "green-employee", Phone: phone})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{password.Token, wx.Token} {
		me, err := repo.CurrentContextByToken(ctx, token)
		if err != nil || me.AccountType != wantType || (kind == "green_external") != strings.HasPrefix(token, "gx_") || len(me.Permissions) != 1 || me.Permissions[0] != green.Write {
			t.Fatalf("unexpected grant: %+v %v", me.Permissions, err)
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("DELETE FROM %s.employee_roles WHERE employee_id=$1", schema), id); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{password.Token, wx.Token} {
		if _, err := repo.CurrentContextByToken(ctx, token); err == nil {
			t.Fatal("revoked session accepted")
		}
	}
}

func TestGreenExternalDirectoryAndPermissions(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	staff := companyapp.NewService(companypg.NewRepository(pool, schema))
	var dept int64
	if err := pool.QueryRow(ctx, "SELECT id FROM "+schema+".company_departments LIMIT 1").Scan(&dept); err != nil {
		t.Fatal(err)
	}
	cmd := companyapp.EmployeeCommand{External: true, Name: "外部用户甲", Phone: "13960009987", DepartmentID: dept, Active: true}
	id, err := staff.CreateEmployee(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	for _, external := range []bool{false, true} {
		rows, err := staff.ListEmployees(ctx, 0, external)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range rows {
			if r.ID == id {
				found = true
			}
		}
		if found != external {
			t.Fatal("wrong account directory")
		}
	}
	auth := authpg.NewRepository(pool, schema)
	if err = auth.AssignEmployeeRoles(ctx, authapp.AssignmentCommand{EmployeeID: id, RoleCodes: []string{"sales"}}); err == nil {
		t.Fatal("outside role")
	}
	if err = auth.AssignEmployeeRoles(ctx, authapp.AssignmentCommand{EmployeeID: id, RoleCodes: []string{"green_batch_manager"}}); err != nil {
		t.Fatal(err)
	}
	portal := NewRepository(pool, schema)
	login, err := portal.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Registration: true, CredentialHash: strings.Repeat("f", 64), OpenID: "external-ledger-test", Phone: cmd.Phone})
	if err != nil {
		t.Fatal(err)
	}
	me, err := portal.CurrentContextByToken(ctx, login.Token)
	if err != nil || me.AccountType != "green_external" || len(me.Permissions) != 2 {
		t.Fatal(me.Permissions, err)
	}
	cmd.Active = false
	if err = staff.UpdateEmployee(ctx, id, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err = portal.CurrentContextByToken(ctx, login.Token); err == nil {
		t.Fatal("disabled account")
	}
}
