package customerportal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	greenapp "orderapp/internal/application/greenbatch"
	"regexp"
	"strconv"
	"strings"
	"time"

	customerportalapp "orderapp/internal/application/customerportal"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool   *pgxpool.Pool
	schema string
}

type txQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var passwordLoginPhoneRe = regexp.MustCompile(`^1\d{10}$`)

const (
	projectedMiniBindingPasswordSource    = "erp-password-login"
	projectedMiniBindingPhoneVerifySource = "phone-verify-login"
)

func NewRepository(pool *pgxpool.Pool, schema string) Repository {
	return Repository{pool: pool, schema: schema}
}

func (r Repository) CreateLoginSession(ctx context.Context, cmd customerportalapp.CreateLoginSessionCommand) (customerportalapp.LoginResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	miniUserID, active, err := r.upsertMiniUserTx(ctx, tx, strings.TrimSpace(cmd.OpenID), strings.TrimSpace(cmd.UnionID), strings.TrimSpace(cmd.Phone), strings.TrimSpace(cmd.Nickname))
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if !active {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniUserDisabled
	}
	result, err := r.createMiniSessionTx(ctx, tx, miniUserID, 0)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	return result, nil
}

func (r Repository) CreatePhoneVerifiedLoginSession(ctx context.Context, cmd customerportalapp.CreatePhoneVerifiedLoginSessionCommand) (customerportalapp.LoginResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	phone := strings.TrimSpace(cmd.Phone)
	if phone == "" {
		return customerportalapp.LoginResult{}, fmt.Errorf("phone required")
	}
	{
		result, handled, err := r.identifyWechatEmployeeTx(ctx, tx, cmd)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		if handled {
			if err := tx.Commit(ctx); err != nil {
				return customerportalapp.LoginResult{}, err
			}
			return result, nil
		}
	}
	var employeeID int64
	var matches int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),COALESCE(min(e.id),0) FROM %s.company_employees e LEFT JOIN %s.employee_login_passwords p ON p.employee_id=e.id WHERE e.active AND e.account_type='channel_customer' AND e.phone=$1 AND NOT COALESCE(p.login_disabled,false)`, r.schema, r.schema), phone).Scan(&matches, &employeeID); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if matches != 1 {
		employeeID = 0
		if !cmd.Registration {
			return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
		}
	}
	if !cmd.Registration {
		var hasBinding bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.customer_erp_user_bindings b JOIN %[1]s.customers c ON c.id=b.customer_id AND c.active JOIN %[1]s.customer_portal_profiles p ON p.customer_id=c.id AND p.enabled WHERE b.employee_id=$1 AND b.status='active')`, r.schema), employeeID).Scan(&hasBinding); err != nil {
			return customerportalapp.LoginResult{}, err
		}
		if !hasBinding {
			return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
		}
	}
	if cmd.Registration && ((!cmd.Identify && !customerportalapp.ValidRegistrationNickname(cmd.Nickname)) || len(cmd.CredentialHash) != 64) {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
	}

	miniUserID, active, err := r.upsertMiniUserTx(ctx, tx, strings.TrimSpace(cmd.OpenID), strings.TrimSpace(cmd.UnionID), strings.TrimSpace(cmd.Phone), strings.TrimSpace(cmd.Nickname))
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if !active {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniUserDisabled
	}
	if cmd.CredentialHash != "" {
		if len(cmd.CredentialHash) != 64 {
			return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.mini_phone_credentials(credential_hash) VALUES($1) ON CONFLICT DO NOTHING`, r.schema), cmd.CredentialHash)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		if tag.RowsAffected() != 1 {
			return customerportalapp.LoginResult{}, customerportalapp.ErrPhoneCredentialUsed
		}
	}
	if cmd.Registration {
		if cmd.Identify && strings.TrimSpace(cmd.Nickname) == "" {
			cmd.Nickname = "微信用户"
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.mini_registrations(mini_user_id,nickname,verified_phone,verified_at) VALUES($1,$2,$3,now()) ON CONFLICT(mini_user_id) DO UPDATE SET nickname=CASE WHEN $4 AND NULLIF(trim(mini_registrations.nickname),'') IS NOT NULL THEN mini_registrations.nickname ELSE EXCLUDED.nickname END,verified_phone=EXCLUDED.verified_phone,verified_at=now(),updated_at=now(),last_seen_at=now()`, r.schema), miniUserID, strings.TrimSpace(cmd.Nickname), phone, cmd.Identify)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		if err = r.auditRegistrationTx(ctx, tx, miniUserID, "verify_phone"); err != nil {
			return customerportalapp.LoginResult{}, err
		}
	}
	projectedSource := projectedMiniBindingSource(projectedMiniBindingPhoneVerifySource, employeeID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_user_bindings(mini_user_id, customer_id, role, status, approved_by)
		SELECT $1, b.customer_id, COALESCE(NULLIF(b.role,''),'member'), 'approved', $3
		FROM %s.customer_erp_user_bindings b
		JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		WHERE b.employee_id=$2 AND b.status='active'
		ON CONFLICT(mini_user_id, customer_id) DO UPDATE SET
			role=CASE
				WHEN customer_portal_user_bindings.status='approved'
				 AND NOT (
					customer_portal_user_bindings.approved_by IN ('erp-password-login','phone-verify-login')
					OR customer_portal_user_bindings.approved_by LIKE 'erp-password-login:%%'
					OR customer_portal_user_bindings.approved_by LIKE 'phone-verify-login:%%'
				 )
				THEN customer_portal_user_bindings.role
				ELSE EXCLUDED.role
			END,
			status='approved',
			approved_by=CASE
				WHEN customer_portal_user_bindings.status='approved'
				 AND NOT (
					customer_portal_user_bindings.approved_by IN ('erp-password-login','phone-verify-login')
					OR customer_portal_user_bindings.approved_by LIKE 'erp-password-login:%%'
					OR customer_portal_user_bindings.approved_by LIKE 'phone-verify-login:%%'
				 )
				THEN customer_portal_user_bindings.approved_by
				ELSE EXCLUDED.approved_by
			END
	`, r.schema, r.schema, r.schema, r.schema), miniUserID, employeeID, projectedSource); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_portal_user_bindings
		SET status='revoked'
		WHERE mini_user_id=$1
		  AND (
			approved_by IN ('erp-password-login','phone-verify-login')
			OR approved_by LIKE 'erp-password-login:%%'
			OR approved_by LIKE 'phone-verify-login:%%'
		  )
		  AND customer_id NOT IN (
		    SELECT b.customer_id
		    FROM %s.customer_erp_user_bindings b
		    JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		    JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		    WHERE b.employee_id=$2 AND b.status='active'
		  )
	`, r.schema, r.schema, r.schema, r.schema), miniUserID, employeeID); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	bindings, err := r.listBindingsTx(ctx, tx, miniUserID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if len(bindings) == 0 && !cmd.Registration {
		return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
	}
	if err := r.expireMiniUserSessionsTx(ctx, tx, miniUserID); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	result, err := r.createMiniSessionTx(ctx, tx, miniUserID, 0)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if !cmd.Registration && cmd.CredentialHash != "" {
		if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, fmt.Sprintf("mini-user:%d", miniUserID), "mini_user", &miniUserID, "phone_login", nil, nil, nil, postgresinfra.AuditMeta{"employee_id": employeeID}); err != nil {
			return customerportalapp.LoginResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	return result, nil
}

func (r Repository) upsertMiniUserTx(ctx context.Context, tx pgx.Tx, openID, unionID, phone, nickname string) (int64, bool, error) {
	if openID == "" {
		return 0, false, fmt.Errorf("openid required")
	}
	var miniUserID int64
	var active bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.mini_users(openid, unionid, phone, nickname, active, last_login_at)
		VALUES($1,$2,$3,$4,true,now())
		ON CONFLICT(openid) DO UPDATE SET
			unionid=CASE WHEN mini_users.active AND EXCLUDED.unionid<>'' THEN EXCLUDED.unionid ELSE mini_users.unionid END,
			phone=CASE WHEN mini_users.active AND EXCLUDED.phone<>'' THEN EXCLUDED.phone ELSE mini_users.phone END,
			nickname=CASE WHEN mini_users.active AND EXCLUDED.nickname<>'' THEN EXCLUDED.nickname ELSE mini_users.nickname END,
			last_login_at=CASE WHEN mini_users.active THEN now() ELSE mini_users.last_login_at END
		RETURNING id, active
	`, r.schema), openID, unionID, phone, nickname).Scan(&miniUserID, &active); err != nil {
		return 0, false, err
	}
	return miniUserID, active, nil
}

func (r Repository) createMiniSessionTx(ctx context.Context, tx pgx.Tx, miniUserID, preferredCustomerID int64) (customerportalapp.LoginResult, error) {
	bindings, err := r.listBindingsTx(ctx, tx, miniUserID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	currentCustomerID := preferredCustomerID
	if currentCustomerID == 0 && len(bindings) == 1 {
		currentCustomerID = bindings[0].CustomerID
	}
	token, err := randomToken(24)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.mini_sessions(token, mini_user_id, current_customer_id, expire_at)
		VALUES($1,$2,NULLIF($3,0),'infinity'::timestamptz)
	`, r.schema), token, miniUserID, currentCustomerID); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	capabilities, err := r.capabilitiesForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	themeKey, err := r.themeForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	entryMode, err := r.miniappEntryModeForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	profile, err := r.registrationTx(ctx, tx, miniUserID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	return customerportalapp.LoginResult{
		Registration: profile, RegistrationComplete: profile != nil,
		Token:             token,
		MiniUserID:        miniUserID,
		CurrentCustomerID: currentCustomerID,
		Bindings:          bindings,
		Capabilities:      capabilities,
		ThemeKey:          themeKey,
		MiniappEntryMode:  entryMode,
	}, nil
}

func (r Repository) CreatePasswordLoginSession(ctx context.Context, cmd customerportalapp.CreatePasswordLoginSessionCommand) (customerportalapp.LoginResult, error) {
	login := strings.TrimSpace(cmd.Login)
	if login == "" {
		return customerportalapp.LoginResult{}, fmt.Errorf("login required")
	}
	password := strings.TrimSpace(cmd.Password)
	if password == "" {
		return customerportalapp.LoginResult{}, fmt.Errorf("password required")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	loginColumn := "e.name=$1"
	if passwordLoginPhoneRe.MatchString(login) {
		loginColumn = "e.phone=$1"
	}
	var employeeID int64
	var employeeName, employeePhone, accountType, passwordHash string
	var loginDisabled bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT e.id,
		       COALESCE(e.name,''),
		       COALESCE(e.phone,''),
		       COALESCE(NULLIF(e.account_type,''),'internal_employee'),
		       COALESCE(p.password_hash,''),
		       COALESCE(p.login_disabled,false)
		FROM %s.company_employees e
		LEFT JOIN %s.employee_login_passwords p ON p.employee_id=e.id
		WHERE e.active=true AND %s
		ORDER BY e.id
		LIMIT 1
	`, r.schema, r.schema, loginColumn), login).Scan(&employeeID, &employeeName, &employeePhone, &accountType, &passwordHash, &loginDisabled)
	if err == pgx.ErrNoRows {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
	}
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if strings.TrimSpace(accountType) != "channel_customer" {
		if accountType != "internal_employee" && accountType != "green_external" {
			return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
		}
		if loginDisabled {
			return customerportalapp.LoginResult{}, customerportalapp.ErrMiniAccountLoginDisabled
		}
		if passwordHash == "" || passwordHash != erpPasswordHash(password) {
			return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
		}
		roles, permissions, err := r.employeeMiniAccessTx(ctx, tx, employeeID)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		roles, permissions = greenAccess(accountType, roles, permissions)
		if !canEnterEmployeeMini(roles, permissions) {
			return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
		}
		miniUserID, err := r.upsertEmployeeMiniUserTx(ctx, tx, employeeID, employeeName, employeePhone)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		result, err := r.createStaffSession(ctx, tx, miniUserID, accountType)
		if err != nil {
			return customerportalapp.LoginResult{}, err
		}
		result.AccountType = miniStaffType(accountType)
		result.EmployeeID = employeeID
		result.EmployeeName = strings.TrimSpace(employeeName)
		result.Roles = roles
		result.Permissions = permissions
		if err := tx.Commit(ctx); err != nil {
			return customerportalapp.LoginResult{}, err
		}
		return result, nil
	}
	if loginDisabled {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniAccountLoginDisabled
	}
	if passwordHash == "" || passwordHash != erpPasswordHash(password) {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniInvalidLogin
	}

	bindingRows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.customer_id
		FROM %s.customer_erp_user_bindings b
		JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		WHERE b.employee_id=$1 AND b.status='active'
		ORDER BY b.id
	`, r.schema, r.schema, r.schema), employeeID)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	activeCustomerIDs := make([]int64, 0, 1)
	for bindingRows.Next() {
		var customerID int64
		if err := bindingRows.Scan(&customerID); err != nil {
			bindingRows.Close()
			return customerportalapp.LoginResult{}, err
		}
		activeCustomerIDs = append(activeCustomerIDs, customerID)
	}
	if err := bindingRows.Err(); err != nil {
		bindingRows.Close()
		return customerportalapp.LoginResult{}, err
	}
	bindingRows.Close()
	if len(activeCustomerIDs) == 0 {
		return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
	}

	openID := fmt.Sprintf("erp-employee:%d", employeeID)
	nickname := strings.TrimSpace(employeeName)
	if nickname == "" {
		nickname = strings.TrimSpace(employeePhone)
	}
	var miniUserID int64
	var active bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.mini_users(openid, phone, nickname, active, last_login_at)
		VALUES($1,$2,$3,true,now())
		ON CONFLICT(openid) DO UPDATE SET
			phone=CASE WHEN mini_users.active AND EXCLUDED.phone<>'' THEN EXCLUDED.phone ELSE mini_users.phone END,
			nickname=CASE WHEN mini_users.active AND EXCLUDED.nickname<>'' THEN EXCLUDED.nickname ELSE mini_users.nickname END,
			last_login_at=CASE WHEN mini_users.active THEN now() ELSE mini_users.last_login_at END
		RETURNING id, active
	`, r.schema), openID, strings.TrimSpace(employeePhone), nickname).Scan(&miniUserID, &active); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if !active {
		return customerportalapp.LoginResult{}, customerportalapp.ErrMiniUserDisabled
	}
	projectedSource := projectedMiniBindingSource(projectedMiniBindingPasswordSource, employeeID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_user_bindings(mini_user_id, customer_id, role, status, approved_by)
		SELECT $1, b.customer_id, COALESCE(NULLIF(b.role,''),'member'), 'approved', $3
		FROM %s.customer_erp_user_bindings b
		JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		WHERE b.employee_id=$2 AND b.status='active'
		ON CONFLICT(mini_user_id, customer_id) DO UPDATE SET
			role=CASE
				WHEN customer_portal_user_bindings.status='approved'
				 AND NOT (
					customer_portal_user_bindings.approved_by IN ('erp-password-login','phone-verify-login')
					OR customer_portal_user_bindings.approved_by LIKE 'erp-password-login:%%'
					OR customer_portal_user_bindings.approved_by LIKE 'phone-verify-login:%%'
				 )
				THEN customer_portal_user_bindings.role
				ELSE EXCLUDED.role
			END,
			status='approved',
			approved_by=CASE
				WHEN customer_portal_user_bindings.status='approved'
				 AND NOT (
					customer_portal_user_bindings.approved_by IN ('erp-password-login','phone-verify-login')
					OR customer_portal_user_bindings.approved_by LIKE 'erp-password-login:%%'
					OR customer_portal_user_bindings.approved_by LIKE 'phone-verify-login:%%'
				 )
				THEN customer_portal_user_bindings.approved_by
				ELSE EXCLUDED.approved_by
			END
	`, r.schema, r.schema, r.schema, r.schema), miniUserID, employeeID, projectedSource); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_portal_user_bindings
		SET status='revoked'
		WHERE mini_user_id=$1
		  AND (
			approved_by IN ('erp-password-login','phone-verify-login')
			OR approved_by LIKE 'erp-password-login:%%'
			OR approved_by LIKE 'phone-verify-login:%%'
		  )
		  AND customer_id NOT IN (
		    SELECT b.customer_id
		    FROM %s.customer_erp_user_bindings b
		    JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		    JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		    WHERE b.employee_id=$2 AND b.status='active'
		  )
	`, r.schema, r.schema, r.schema, r.schema), miniUserID, employeeID); err != nil {
		return customerportalapp.LoginResult{}, err
	}

	if err := r.expireMiniUserSessionsTx(ctx, tx, miniUserID); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	result, err := r.createMiniSessionTx(ctx, tx, miniUserID, 0)
	if err != nil {
		return customerportalapp.LoginResult{}, err
	}
	if len(result.Bindings) == 0 {
		return customerportalapp.LoginResult{}, customerportalapp.ErrCustomerBindingNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.LoginResult{}, err
	}
	return result, nil
}

func (r Repository) CurrentContextByToken(ctx context.Context, token string) (customerportalapp.CurrentContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var miniUserID, sessionCustomerID int64
	var openID string
	var sessionCreatedAt time.Time
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT s.mini_user_id, COALESCE(s.current_customer_id,0), COALESCE(u.openid,''), s.created_at
		FROM %s.mini_sessions s
		JOIN %s.mini_users u ON u.id=s.mini_user_id
		WHERE s.token=$1 AND s.expire_at>now() AND u.active=true
		FOR UPDATE OF s
	`, r.schema, r.schema), token).Scan(&miniUserID, &sessionCustomerID, &openID, &sessionCreatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
		}
		return customerportalapp.CurrentContext{}, err
	}
	isWechatEmployee := strings.HasPrefix(openID, wechatEmployeePrefix)
	if strings.HasPrefix(openID, "erp-internal-employee:") || isWechatEmployee {
		identity := strings.TrimPrefix(openID, "erp-internal-employee:")
		phoneHash := ""
		if isWechatEmployee {
			parts := strings.Split(strings.TrimPrefix(openID, wechatEmployeePrefix), ":")
			identity = ""
			if len(parts) == 2 {
				identity, phoneHash = parts[0], parts[1]
			}
		}
		employeeID, parseErr := strconv.ParseInt(identity, 10, 64)
		if parseErr != nil || employeeID <= 0 {
			if err := r.expireMiniSessionTx(ctx, tx, token); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
		}
		var employeeName, accountType string
		var securityUpdatedAt time.Time
		query := fmt.Sprintf(`
			SELECT COALESCE(e.name,''), e.account_type, lp.updated_at
			FROM %s.company_employees e
			JOIN %s.employee_login_passwords lp ON lp.employee_id=e.id
			WHERE e.id=$1
			  AND e.active=true
			  AND e.account_type IN ('internal_employee','green_external')
			  AND COALESCE(lp.login_disabled,false)=false
		`, r.schema, r.schema)
		if isWechatEmployee {
			query = fmt.Sprintf(`SELECT COALESCE(e.name,''), e.account_type, 'epoch'::timestamptz FROM %[1]s.company_employees e LEFT JOIN %[1]s.employee_login_passwords lp ON lp.employee_id=e.id WHERE e.id=$1 AND e.active AND e.account_type IN ('internal_employee','green_external') AND NOT COALESCE(lp.login_disabled,false) AND encode(sha256(convert_to(trim(e.phone),'UTF8')),'hex')=$2 AND (SELECT count(*) FROM %[1]s.company_employees c WHERE c.active AND c.phone=e.phone AND c.account_type IN ('internal_employee','channel_customer','green_external'))=1`, r.schema)
		}
		var err error
		if isWechatEmployee {
			err = tx.QueryRow(ctx, query, employeeID, phoneHash).Scan(&employeeName, &accountType, &securityUpdatedAt)
		} else {
			err = tx.QueryRow(ctx, query, employeeID).Scan(&employeeName, &accountType, &securityUpdatedAt)
		}
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && sessionCreatedAt.Before(securityUpdatedAt)) {
			if err := r.expireMiniSessionTx(ctx, tx, token); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
		}
		if err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		roles, permissions, err := r.employeeMiniAccessTx(ctx, tx, employeeID)
		if err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		roles, permissions = greenAccess(accountType, roles, permissions)
		if (accountType == "green_external") != strings.HasPrefix(token, "gx_") || !canEnterEmployeeMini(roles, permissions) {
			if err := r.expireMiniSessionTx(ctx, tx, token); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return customerportalapp.CurrentContext{}, err
			}
			return customerportalapp.CurrentContext{}, customerportalapp.ErrCustomerBindingNotFound
		}
		if err := tx.Commit(ctx); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		return customerportalapp.CurrentContext{
			MiniUserID: miniUserID, AccountType: miniStaffType(accountType), EmployeeID: employeeID,
			EmployeeName: employeeName, Roles: roles, Permissions: permissions,
			Bindings: []customerportalapp.CustomerBinding{}, Capabilities: []customerportalapp.Capability{},
			ThemeKey: customerportalapp.PortalThemeCleanOps, MiniappEntryMode: customerportalapp.MiniappEntryModeServices,
		}, nil
	}
	projectedValidation, err := r.validateProjectedMiniBindingsTx(ctx, tx, miniUserID, openID, sessionCreatedAt)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	if projectedValidation.invalidatesSession(openID, sessionCustomerID) {
		if err := r.expireMiniSessionTx(ctx, tx, token); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
	}
	bindings, err := r.listBindingsTx(ctx, tx, miniUserID)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	var currentCustomerID int64
	var currentCustomerName string
	for _, binding := range bindings {
		if binding.CustomerID == sessionCustomerID {
			currentCustomerID = binding.CustomerID
			currentCustomerName = binding.CustomerName
			break
		}
	}
	if currentCustomerID == 0 && len(bindings) == 1 {
		currentCustomerID = bindings[0].CustomerID
		currentCustomerName = bindings[0].CustomerName
	}
	if currentCustomerID != sessionCustomerID {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.mini_sessions
			SET current_customer_id=NULLIF($2,0)
			WHERE token=$1
		`, r.schema), token, currentCustomerID); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
	}
	capabilities, err := r.capabilitiesForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	themeKey, err := r.themeForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	entryMode, err := r.miniappEntryModeForCustomerTx(ctx, tx, currentCustomerID)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	var currentCustomerContact, currentCustomerPhone, currentCustomerAddress string
	var businessContactName, businessContactPhone string
	if currentCustomerID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(c.contact,''), COALESCE(c.phone,''), COALESCE(c.address,''),
			       COALESCE(e.name,''), COALESCE(e.phone,'')
			FROM %s.customers c
			LEFT JOIN %s.company_employees e ON e.id=NULLIF(c.responsible_employee_id,0)
			WHERE c.id=$1
		`, r.schema, r.schema), currentCustomerID).Scan(
			&currentCustomerContact, &currentCustomerPhone, &currentCustomerAddress,
			&businessContactName, &businessContactPhone,
		); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
	}
	profile, err := r.registrationTx(ctx, tx, miniUserID)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	if profile != nil {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.mini_registrations SET last_seen_at=now() WHERE mini_user_id=$1`, r.schema), miniUserID); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	return customerportalapp.CurrentContext{
		Registration: profile, RegistrationComplete: profile != nil,
		MiniUserID:             miniUserID,
		CurrentCustomerID:      currentCustomerID,
		CurrentCustomerName:    currentCustomerName,
		CurrentCustomerContact: currentCustomerContact,
		CurrentCustomerPhone:   currentCustomerPhone,
		CurrentCustomerAddress: currentCustomerAddress,
		BusinessContactName:    businessContactName,
		BusinessContactPhone:   businessContactPhone,
		Bindings:               bindings,
		Capabilities:           capabilities,
		ThemeKey:               themeKey,
		MiniappEntryMode:       entryMode,
	}, nil
}

type projectedMiniBindingValidation struct {
	hasProjectedBindings bool
	validSessionBindings map[int64]struct{}
	invalidBindings      map[int64]struct{}
	staleSessionBindings map[int64]struct{}
}

func newProjectedMiniBindingValidation() projectedMiniBindingValidation {
	return projectedMiniBindingValidation{
		validSessionBindings: make(map[int64]struct{}),
		invalidBindings:      make(map[int64]struct{}),
		staleSessionBindings: make(map[int64]struct{}),
	}
}

func (v projectedMiniBindingValidation) invalidForCustomer(customerID int64) bool {
	if customerID <= 0 {
		return false
	}
	if _, ok := v.invalidBindings[customerID]; ok {
		return true
	}
	_, ok := v.staleSessionBindings[customerID]
	return ok
}

func (v projectedMiniBindingValidation) invalidatesSession(openID string, currentCustomerID int64) bool {
	if v.invalidForCustomer(currentCustomerID) {
		return true
	}
	if !strings.HasPrefix(strings.TrimSpace(openID), "erp-employee:") {
		return false
	}
	// A password-projected mini user must always retain at least one live,
	// session-fresh ERP projection. Historical revoked projections for another
	// customer must not invalidate a newly authenticated customer session.
	return !v.hasProjectedBindings || len(v.validSessionBindings) == 0
}

func (r Repository) validateProjectedMiniBindingsTx(ctx context.Context, tx pgx.Tx, miniUserID int64, openID string, sessionCreatedAt time.Time) (projectedMiniBindingValidation, error) {
	validation := newProjectedMiniBindingValidation()
	type projectedBinding struct {
		customerID int64
		source     string
		status     string
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT customer_id, COALESCE(approved_by,''), COALESCE(status,'')
		FROM %s.customer_portal_user_bindings
		WHERE mini_user_id=$1
		  AND (
			approved_by IN ('erp-password-login','phone-verify-login')
			OR approved_by LIKE 'erp-password-login:%%'
			OR approved_by LIKE 'phone-verify-login:%%'
		  )
		ORDER BY id
	`, r.schema), miniUserID)
	if err != nil {
		return validation, err
	}
	projectedBindings := make([]projectedBinding, 0)
	for rows.Next() {
		var binding projectedBinding
		if err := rows.Scan(&binding.customerID, &binding.source, &binding.status); err != nil {
			rows.Close()
			return validation, err
		}
		projectedBindings = append(projectedBindings, binding)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return validation, err
	}
	rows.Close()
	validation.hasProjectedBindings = len(projectedBindings) > 0

	for _, binding := range projectedBindings {
		if binding.status != "approved" {
			validation.invalidBindings[binding.customerID] = struct{}{}
			continue
		}
		employeeID, sourceOK := projectedMiniBindingEmployeeID(openID, binding.source)
		securityUpdatedAt, live, err := r.projectedMiniBindingSecurityUpdatedAtTx(ctx, tx, employeeID, binding.customerID)
		if err != nil {
			return validation, err
		}
		if live && strings.HasPrefix(binding.source, projectedMiniBindingPhoneVerifySource+":") {
			var uniquePhone bool
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.mini_users u JOIN %[1]s.company_employees e ON e.id=$2 AND e.phone=u.phone WHERE u.id=$1 AND (SELECT count(*) FROM %[1]s.company_employees x WHERE x.phone=u.phone AND x.active AND x.account_type IN ('channel_customer','internal_employee'))=1)`, r.schema), miniUserID, employeeID).Scan(&uniquePhone)
			if err != nil {
				return validation, err
			}
			if !uniquePhone {
				live = false
			}
		}
		if !sourceOK || !live {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.customer_portal_user_bindings
				SET status='revoked'
				WHERE mini_user_id=$1 AND customer_id=$2 AND status='approved' AND approved_by=$3
			`, r.schema), miniUserID, binding.customerID, binding.source); err != nil {
				return validation, err
			}
			validation.invalidBindings[binding.customerID] = struct{}{}
			continue
		}
		if sessionCreatedAt.Before(securityUpdatedAt) {
			validation.staleSessionBindings[binding.customerID] = struct{}{}
			continue
		}
		validation.validSessionBindings[binding.customerID] = struct{}{}
	}
	return validation, nil
}

func (r Repository) projectedMiniBindingSecurityUpdatedAtTx(ctx context.Context, tx pgx.Tx, employeeID, customerID int64) (time.Time, bool, error) {
	if employeeID <= 0 || customerID <= 0 {
		return time.Time{}, false, nil
	}
	var updatedAt time.Time
	// Only version rows whose updates are authentication/authorization events.
	// Employee, customer, and portal-profile updated_at also move for ordinary
	// name, contact, address, theme, and capability edits; using those broad
	// timestamps here would incorrectly revoke otherwise valid mini sessions.
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT GREATEST(b.updated_at, COALESCE(lp.updated_at, '-infinity'::timestamptz))
		FROM %s.customer_erp_user_bindings b
		JOIN %s.company_employees e ON e.id=b.employee_id
		LEFT JOIN %s.employee_login_passwords lp ON lp.employee_id=e.id
		JOIN %s.customers c ON c.id=b.customer_id
		JOIN %s.customer_portal_profiles p ON p.customer_id=c.id
		WHERE b.employee_id=$1
		  AND b.customer_id=$2
		  AND b.status='active'
		  AND e.active=true
		  AND e.account_type='channel_customer'
		  AND COALESCE(lp.login_disabled,false)=false
		  AND c.active=true
		  AND p.enabled=true
		LIMIT 1
	`, r.schema, r.schema, r.schema, r.schema, r.schema), employeeID, customerID).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return updatedAt, true, nil
}

func projectedMiniBindingSource(source string, employeeID int64) string {
	return fmt.Sprintf("%s:%d", strings.TrimSpace(source), employeeID)
}

func projectedMiniBindingEmployeeID(openID, source string) (int64, bool) {
	openID = strings.TrimSpace(openID)
	source = strings.TrimSpace(source)
	switch {
	case source == projectedMiniBindingPasswordSource:
		return parseProjectedMiniBindingEmployeeID(strings.TrimPrefix(openID, "erp-employee:"), strings.HasPrefix(openID, "erp-employee:"))
	case strings.HasPrefix(source, projectedMiniBindingPasswordSource+":"):
		employeeID, ok := parseProjectedMiniBindingEmployeeID(strings.TrimPrefix(source, projectedMiniBindingPasswordSource+":"), true)
		if !ok || openID != fmt.Sprintf("erp-employee:%d", employeeID) {
			return 0, false
		}
		return employeeID, true
	case strings.HasPrefix(source, projectedMiniBindingPhoneVerifySource+":"):
		return parseProjectedMiniBindingEmployeeID(strings.TrimPrefix(source, projectedMiniBindingPhoneVerifySource+":"), true)
	default:
		// Legacy bare phone-verify-login has no immutable employee identity.
		return 0, false
	}
}

func parseProjectedMiniBindingEmployeeID(value string, allowed bool) (int64, bool) {
	if !allowed {
		return 0, false
	}
	employeeID, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return employeeID, err == nil && employeeID > 0
}

func (r Repository) expireMiniSessionTx(ctx context.Context, tx pgx.Tx, token string) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.mini_sessions
		SET expire_at=now()
		WHERE token=$1 AND expire_at>now()
	`, r.schema), strings.TrimSpace(token))
	return err
}

func (r Repository) expireMiniUserSessionsTx(ctx context.Context, tx pgx.Tx, miniUserID int64) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.mini_sessions
		SET expire_at=now()
		WHERE mini_user_id=$1 AND expire_at>now()
	`, r.schema), miniUserID)
	return err
}

func (r Repository) upsertEmployeeMiniUserTx(ctx context.Context, tx pgx.Tx, employeeID int64, name, phone string) (int64, error) {
	var miniUserID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.mini_users(openid, phone, nickname, active, last_login_at)
		VALUES($1,$2,$3,true,now())
		ON CONFLICT(openid) DO UPDATE SET phone=EXCLUDED.phone,nickname=EXCLUDED.nickname,last_login_at=now()
		RETURNING id
	`, r.schema), fmt.Sprintf("erp-internal-employee:%d", employeeID), strings.TrimSpace(phone), strings.TrimSpace(name)).Scan(&miniUserID)
	return miniUserID, err
}

func (r Repository) employeeMiniAccessTx(ctx context.Context, q txQuerier, employeeID int64) ([]string, []string, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT er.role_code, rp.permission_code
		FROM %s.employee_roles er
		LEFT JOIN %s.auth_role_permissions rp ON rp.role_code=er.role_code
		WHERE er.employee_id=$1
		ORDER BY er.role_code, rp.permission_code
	`, r.schema, r.schema), employeeID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	roles, permissions := []string{}, []string{}
	for rows.Next() {
		var role string
		var permission *string
		if err := rows.Scan(&role, &permission); err != nil {
			return nil, nil, err
		}
		if !containsString(roles, role) {
			roles = append(roles, role)
		}
		if permission != nil && !containsString(permissions, *permission) {
			permissions = append(permissions, *permission)
		}
	}
	return roles, permissions, rows.Err()
}

func canEnterEmployeeMini(roles, permissions []string) bool {
	return containsString(permissions, greenapp.Write) || ((containsString(roles, "admin") || containsString(roles, "sales")) && containsString(permissions, "orders.read") && containsString(permissions, "orders.write"))
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (r Repository) SwitchCurrentCustomer(ctx context.Context, token string, customerID int64) (customerportalapp.CurrentContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var miniUserID, sessionCustomerID int64
	var openID string
	var sessionCreatedAt time.Time
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT s.mini_user_id, COALESCE(s.current_customer_id,0), COALESCE(u.openid,''), s.created_at
		FROM %s.mini_sessions s
		JOIN %s.mini_users u ON u.id=s.mini_user_id
		WHERE s.token=$1 AND s.expire_at>now() AND u.active=true
		FOR UPDATE OF s
	`, r.schema, r.schema), token).Scan(&miniUserID, &sessionCustomerID, &openID, &sessionCreatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
		}
		return customerportalapp.CurrentContext{}, err
	}
	projectedValidation, err := r.validateProjectedMiniBindingsTx(ctx, tx, miniUserID, openID, sessionCreatedAt)
	if err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	if projectedValidation.invalidatesSession(openID, sessionCustomerID) || projectedValidation.invalidForCustomer(customerID) {
		if err := r.expireMiniSessionTx(ctx, tx, token); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return customerportalapp.CurrentContext{}, err
		}
		return customerportalapp.CurrentContext{}, customerportalapp.ErrMiniSessionNotFound
	}
	var bound int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT 1
		FROM %s.customer_portal_user_bindings b
		JOIN %s.customers c ON c.id=b.customer_id AND c.active=true
		JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		WHERE b.mini_user_id=$1 AND b.customer_id=$2 AND b.status='approved'
	`, r.schema, r.schema, r.schema), miniUserID, customerID).Scan(&bound); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.CurrentContext{}, customerportalapp.ErrCustomerBindingNotFound
		}
		return customerportalapp.CurrentContext{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.mini_sessions
		SET current_customer_id=$2
		WHERE token=$1
	`, r.schema), token, customerID); err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.CurrentContext{}, err
	}
	return r.CurrentContextByToken(ctx, token)
}

func (r Repository) ListBindings(ctx context.Context, miniUserID int64) ([]customerportalapp.CustomerBinding, error) {
	return r.listBindingsTx(ctx, r.pool, miniUserID)
}

func (r Repository) CapabilitiesForCustomer(ctx context.Context, customerID int64) ([]customerportalapp.Capability, error) {
	return r.capabilitiesForCustomerTx(ctx, r.pool, customerID)
}

func (r Repository) listBindingsTx(ctx context.Context, q txQuerier, miniUserID int64) ([]customerportalapp.CustomerBinding, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT b.customer_id, COALESCE(NULLIF(p.display_name,''), c.name, ''), b.role, b.status
		FROM %s.customer_portal_user_bindings b
		JOIN %s.customers c ON c.id=b.customer_id
		JOIN %s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
		WHERE b.mini_user_id=$1 AND b.status='approved' AND c.active=true
		ORDER BY b.id
	`, r.schema, r.schema, r.schema), miniUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]customerportalapp.CustomerBinding, 0)
	for rows.Next() {
		var row customerportalapp.CustomerBinding
		if err := rows.Scan(&row.CustomerID, &row.CustomerName, &row.Role, &row.Status); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) capabilitiesForCustomerTx(ctx context.Context, q txQuerier, customerID int64) ([]customerportalapp.Capability, error) {
	if customerID <= 0 {
		return []customerportalapp.Capability{}, nil
	}
	if template, ok, err := r.capabilityTemplateForCustomerTx(ctx, q, customerID); err != nil {
		return nil, err
	} else if ok {
		return r.effectiveFulfillmentCapabilitiesTx(ctx, q, customerID, capabilityOptionsToCapabilities(template.Capabilities))
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT capability_code, enabled, config_json
		FROM %s.customer_service_capabilities
		WHERE customer_id=$1
		ORDER BY capability_code
	`, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]customerportalapp.Capability, 0)
	for rows.Next() {
		var row customerportalapp.Capability
		var raw []byte
		if err := rows.Scan(&row.Code, &row.Enabled, &raw); err != nil {
			return nil, err
		}
		row.Config = map[string]any{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &row.Config)
			if row.Config == nil {
				row.Config = map[string]any{}
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return r.effectiveFulfillmentCapabilitiesTx(ctx, q, customerID, out)
}

func (r Repository) themeForCustomerTx(ctx context.Context, q txQuerier, customerID int64) (string, error) {
	if customerID <= 0 {
		return customerportalapp.PortalThemeCoffeeFactory, nil
	}
	if template, ok, err := r.capabilityTemplateForCustomerTx(ctx, q, customerID); err != nil {
		return "", err
	} else if ok {
		return customerportalapp.NormalizePortalThemeKey(template.ThemeKey), nil
	}
	var raw string
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(theme_key,''),'coffee_factory')
		FROM %s.customer_portal_profiles
		WHERE customer_id=$1
	`, r.schema), customerID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return customerportalapp.PortalThemeCoffeeFactory, nil
	}
	if err != nil {
		return "", err
	}
	return customerportalapp.NormalizePortalThemeKey(raw), nil
}

func (r Repository) miniappEntryModeForCustomerTx(ctx context.Context, q txQuerier, customerID int64) (string, error) {
	if customerID <= 0 {
		return customerportalapp.MiniappEntryModeServices, nil
	}
	if template, ok, err := r.capabilityTemplateForCustomerTx(ctx, q, customerID); err != nil {
		return "", err
	} else if ok {
		return customerportalapp.NormalizeMiniappEntryMode(template.MiniappEntryMode), nil
	}
	var raw string
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(miniapp_entry_mode,''),'services')
		FROM %s.customer_portal_profiles
		WHERE customer_id=$1
	`, r.schema), customerID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return customerportalapp.MiniappEntryModeServices, nil
	}
	if err != nil {
		return "", err
	}
	return customerportalapp.NormalizeMiniappEntryMode(raw), nil
}

func (r Repository) capabilityTemplateForCustomerTx(ctx context.Context, q txQuerier, customerID int64) (customerportalapp.CapabilityTemplate, bool, error) {
	var raw string
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(capability_template_key,'')
		FROM %s.customer_portal_profiles
		WHERE customer_id=$1 AND enabled=true
	`, r.schema), customerID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return customerportalapp.CapabilityTemplate{}, false, nil
	}
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, false, err
	}
	key := customerportalapp.NormalizeCapabilityTemplateKey(raw)
	if strings.TrimSpace(raw) != "" && key == "" {
		return customerportalapp.CapabilityTemplate{}, false, customerportalapp.ErrCapabilityTemplateInvalid
	}
	if key == "" {
		return customerportalapp.CapabilityTemplate{}, false, nil
	}
	return r.capabilityTemplateForKeyTx(ctx, q, key)
}

func (r Repository) capabilityTemplateForKeyTx(ctx context.Context, q txQuerier, key string) (customerportalapp.CapabilityTemplate, bool, error) {
	key = customerportalapp.NormalizeCapabilityTemplateKey(key)
	if key == "" {
		return customerportalapp.CapabilityTemplate{}, false, customerportalapp.ErrCapabilityTemplateInvalid
	}
	row := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT template_key,
		       parent_template_key,
		       label,
		       description,
		       theme_key,
		       miniapp_entry_mode,
		       erp_role_codes,
		       erp_permissions,
		       erp_view_keys,
		       capabilities_json,
		       active,
		       sort_order,
		       to_char(updated_at,'YYYY-MM-DD HH24:MI'),
		       updated_by
		FROM %s.customer_capability_templates
		WHERE template_key=$1
	`, r.schema), key)
	template, err := scanCapabilityTemplate(row)
	if err == nil {
		if !template.Active {
			return customerportalapp.CapabilityTemplate{}, false, customerportalapp.ErrCapabilityTemplateInvalid
		}
		return template, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return customerportalapp.CapabilityTemplate{}, false, err
	}
	if template, ok := customerportalapp.CustomerCapabilityTemplateByKey(key); ok && template.Active {
		return template, true, nil
	}
	return customerportalapp.CapabilityTemplate{}, false, customerportalapp.ErrCapabilityTemplateInvalid
}

func capabilityOptionsToCapabilities(options []customerportalapp.CapabilityOption) []customerportalapp.Capability {
	out := make([]customerportalapp.Capability, 0, len(options))
	for _, option := range options {
		config := map[string]any{}
		for key, value := range option.Config {
			config[key] = value
		}
		out = append(out, customerportalapp.Capability{
			Code:    strings.TrimSpace(option.Code),
			Enabled: option.Enabled,
			Config:  config,
		})
	}
	return out
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func erpPasswordHash(raw string) string {
	sum := sha256.Sum256([]byte("orderapp-mobile-auth:" + raw))
	return hex.EncodeToString(sum[:])
}

// FulfillmentModes loads capability configuration without touching prices or catalogs.
func (r Repository) FulfillmentModes(ctx context.Context, id int64) ([]string, error) {
	var exists bool
	if e := r.pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", r.schema+".customer_fulfillment_settings").Scan(&exists); e != nil {
		return nil, e
	}
	out := []string{}
	if !exists {
		return out, nil
	}
	rows, e := r.pool.Query(ctx, fmt.Sprintf(`SELECT m->>'mode' FROM %s.customer_fulfillment_settings s CROSS JOIN LATERAL jsonb_array_elements(s.modes_json) m WHERE customer_id=$1 AND m->>'enabled'='true' AND m->>'mode' IN ('stock','on_demand') ORDER BY m->>'mode' DESC`, r.schema), id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var mode string
		if e = rows.Scan(&mode); e != nil {
			return nil, e
		}
		out = append(out, mode)
	}
	return out, rows.Err()
}
