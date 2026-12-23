package customerportal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	postgresinfra "orderapp/internal/infrastructure/postgres"
)

const wechatEmployeePrefix = "wechat-internal-employee:"

func verifiedPhoneDigest(phone string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(phone)))
	return hex.EncodeToString(h[:])
}

// Only called after the server has exchanged the one-use WeChat phone code.
func (r Repository) identifyWechatEmployeeTx(ctx context.Context, tx pgx.Tx, cmd app.CreatePhoneVerifiedLoginSessionCommand) (app.LoginResult, bool, error) {
	var count int
	var id int64
	var kind, name string
	var disabled bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),COALESCE(min(e.id),0),COALESCE(min(e.account_type),''),COALESCE(min(e.name),''),COALESCE(bool_or(COALESCE(lp.login_disabled,false) OR NOT e.active),false) FROM %[1]s.company_employees e LEFT JOIN %[1]s.employee_login_passwords lp ON lp.employee_id=e.id WHERE (e.active OR e.account_type='green_external') AND e.phone=$1 AND ($2 OR e.account_type='green_external') AND e.account_type IN ('internal_employee','channel_customer','green_external')`, r.schema), strings.TrimSpace(cmd.Phone), cmd.Identify || !cmd.Registration).Scan(&count, &id, &kind, &name, &disabled)
	if err != nil {
		return app.LoginResult{}, false, err
	}
	if count > 1 {
		return app.LoginResult{}, false, app.ErrMiniInvalidLogin
	}
	if count == 0 {
		return app.LoginResult{}, false, nil
	}
	if disabled {
		return app.LoginResult{}, false, app.ErrMiniAccountLoginDisabled
	}
	if kind != "internal_employee" && kind != "green_external" {
		return app.LoginResult{}, false, nil
	}
	if len(cmd.CredentialHash) != 64 {
		return app.LoginResult{}, false, app.ErrMiniInvalidLogin
	}
	roles, perms, err := r.employeeMiniAccessTx(ctx, tx, id)
	if err != nil {
		return app.LoginResult{}, false, err
	}
	roles, perms = greenAccess(kind, roles, perms)
	if !canEnterEmployeeMini(roles, perms) {
		return app.LoginResult{}, false, app.ErrCustomerBindingNotFound
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.mini_phone_credentials(credential_hash) VALUES($1) ON CONFLICT DO NOTHING`, r.schema), cmd.CredentialHash)
	if err != nil {
		return app.LoginResult{}, false, err
	}
	if tag.RowsAffected() != 1 {
		return app.LoginResult{}, false, app.ErrPhoneCredentialUsed
	}
	openid := fmt.Sprintf("%s%d:%s", wechatEmployeePrefix, id, verifiedPhoneDigest(cmd.Phone))
	miniID, active, err := r.upsertMiniUserTx(ctx, tx, openid, "", cmd.Phone, name)
	if err != nil {
		return app.LoginResult{}, false, err
	}
	if !active {
		return app.LoginResult{}, false, app.ErrMiniUserDisabled
	}
	// Both identifiers originate from this same server-side WeChat code exchange.
	// The employee's stable business account remains independent of the WeChat ID.
	if cmd.OpenID != "" && cmd.UnionID != "" {
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.mini_wechat_identities(mini_user_id,openid,unionid)
			VALUES($1,$2,$3) ON CONFLICT(mini_user_id,openid) DO UPDATE SET unionid=excluded.unionid`, r.schema), miniID, cmd.OpenID, cmd.UnionID)
		if err != nil {
			return app.LoginResult{}, false, err
		}
	}
	result, err := r.createStaffSession(ctx, tx, miniID, kind)
	if err != nil {
		return app.LoginResult{}, false, err
	}
	result.AccountType = miniStaffType(kind)
	result.EmployeeID = id
	result.EmployeeName = name
	result.Roles = roles
	result.Permissions = perms
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, fmt.Sprintf("mini-user:%d", miniID), "mini_user", &miniID, "phone_employee_login", nil, nil, nil, postgresinfra.AuditMeta{"employee_id": id}); err != nil {
		return app.LoginResult{}, false, err
	}
	return result, true, nil
}

func miniStaffType(kind string) string {
	if kind == "green_external" {
		return kind
	}
	return "employee"
}
func greenAccess(kind string, roles, permissions []string) ([]string, []string) {
	if kind != "green_external" {
		return roles, permissions
	}
	var r, p []string
	for _, v := range roles {
		if v == "green_batch_manager" || v == "green_batch_operator" {
			r = append(r, v)
		}
	}
	if len(r) > 0 {
		for _, v := range permissions {
			if v == "green_batches.write" || v == "green_batches.configure" {
				p = append(p, v)
			}
		}
	}
	return r, p
}
func (r Repository) createStaffSession(ctx context.Context, tx pgx.Tx, id int64, kind string) (app.LoginResult, error) {
	if kind != "green_external" {
		return r.createMiniSessionTx(ctx, tx, id, 0)
	}
	token, err := randomToken(24)
	if err != nil {
		return app.LoginResult{}, err
	}
	token = "gx_" + token
	_, err = tx.Exec(ctx, "INSERT INTO "+r.schema+".mini_sessions(token,mini_user_id,expire_at) VALUES($1,$2,'infinity')", token, id)
	return app.LoginResult{MiniUserID: id, Token: token, AccountType: kind, Bindings: []app.CustomerBinding{}, Capabilities: []app.Capability{}}, err
}
