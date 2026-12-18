package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	green "orderapp/internal/application/greenbatch"
	"strings"
	"testing"
)

func TestGreenBatchOnlyEmployeeLoginAndRevocation(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	phone := "13960009991"
	var id int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active) VALUES('加工员工',$1,'internal_employee',(SELECT id FROM %[1]s.company_departments LIMIT 1),true) RETURNING id", schema), phone).Scan(&id); err != nil {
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
		if err != nil || me.AccountType != "employee" || len(me.Permissions) != 1 || me.Permissions[0] != green.Write {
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
