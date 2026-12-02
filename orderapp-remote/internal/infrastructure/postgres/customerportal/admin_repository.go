package customerportal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	customerportalapp "orderapp/internal/application/customerportal"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
)

func (r Repository) ListPortalAdminCustomers(ctx context.Context, query customerportalapp.PortalAdminCustomerQuery) ([]customerportalapp.PortalAdminCustomer, error) {
	limit := query.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := strings.TrimSpace(query.Query)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT c.id,
		       COALESCE(c.name,''),
		       COALESCE(NULLIF(c.customer_type,''),'retail'),
		       COALESCE(c.phone,''),
		       COALESCE(c.company_name,''),
		       COALESCE(p.display_name,''),
		       COALESCE(p.default_sender_id,0),
		       COALESCE(p.enabled,false),
		       COALESCE(p.status,'active'),
		       COALESCE(NULLIF(p.theme_key,''),'coffee_factory'),
		       COALESCE(NULLIF(p.miniapp_entry_mode,''),'services'),
		       COALESCE(p.capability_template_key,''),
		       COALESCE((SELECT COUNT(*)::int FROM %s.customer_portal_user_bindings b WHERE b.customer_id=c.id AND b.status='approved'),0),
		       eb.employee_id,
		       eb.employee_name,
		       eb.employee_phone,
		       eb.role,
		       eb.status,
		       eb.updated_by,
		       eb.updated_at
		FROM %s.customers c
		JOIN %s.customer_portal_profiles p ON p.customer_id=c.id AND p.enabled=true
		LEFT JOIN LATERAL (
			SELECT b.employee_id,
			       COALESCE(e.name,'') AS employee_name,
			       COALESCE(e.phone,'') AS employee_phone,
			       b.role,
			       b.status,
			       b.updated_by,
			       to_char(b.updated_at,'YYYY-MM-DD HH24:MI') AS updated_at
			FROM %s.customer_erp_user_bindings b
			JOIN %s.company_employees e ON e.id=b.employee_id
			LEFT JOIN %s.employee_login_passwords p ON p.employee_id=e.id
			WHERE b.customer_id=c.id
			  AND b.status='active'
			  AND e.active=true
			  AND e.account_type='channel_customer'
			  AND COALESCE(p.login_disabled,false)=false
			ORDER BY b.updated_at DESC, b.id DESC
			LIMIT 1
		) eb ON true
		WHERE c.active=true
		  AND ($1='' OR c.name ILIKE '%%' || $1 || '%%' OR c.phone ILIKE '%%' || $1 || '%%' OR c.company_name ILIKE '%%' || $1 || '%%')
		ORDER BY c.name, c.id
		LIMIT $2
	`, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema), q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]customerportalapp.PortalAdminCustomer, 0)
	for rows.Next() {
		var row customerportalapp.PortalAdminCustomer
		var employeeID sql.NullInt64
		var employeeName, employeePhone, role, status, updatedBy, updatedAt sql.NullString
		if err := rows.Scan(&row.ID, &row.Name, &row.CustomerType, &row.Phone, &row.CompanyName, &row.DisplayName, &row.DefaultSenderID, &row.PortalEnabled, &row.PortalStatus, &row.ThemeKey, &row.MiniappEntryMode, &row.CapabilityTemplateKey, &row.BindingCount, &employeeID, &employeeName, &employeePhone, &role, &status, &updatedBy, &updatedAt); err != nil {
			return nil, err
		}
		row.ERPBinding = nullableERPBinding(row.ID, employeeID, employeeName, employeePhone, role, status, updatedBy, updatedAt)
		row.ThemeKey = customerportalapp.NormalizePortalThemeKey(row.ThemeKey)
		row.MiniappEntryMode = customerportalapp.NormalizeMiniappEntryMode(row.MiniappEntryMode)
		row.Warehouses = r.portalCustomerWarehouses(ctx, row.ID)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) ListCapabilityTemplates(ctx context.Context) ([]customerportalapp.CapabilityTemplate, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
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
		ORDER BY sort_order, parent_template_key, template_key
	`, r.schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]customerportalapp.CapabilityTemplate, 0)
	for rows.Next() {
		template, err := scanCapabilityTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, template)
	}
	return out, rows.Err()
}

func (r Repository) SaveCapabilityTemplate(ctx context.Context, cmd customerportalapp.SaveCapabilityTemplateCommand) (customerportalapp.CapabilityTemplate, error) {
	roleCodes, err := json.Marshal(cmd.Template.ERPRoleCodes)
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	permissions, err := json.Marshal(cmd.Template.ERPPermissions)
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	viewKeys, err := json.Marshal(cmd.Template.ERPViewKeys)
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	capabilities, err := json.Marshal(cmd.Template.Capabilities)
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldTemplate customerportalapp.CapabilityTemplate
	var oldPermissionsRaw, oldViewKeysRaw []byte
	oldExists := true
	oldStored := true
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT active, erp_permissions, erp_view_keys
		FROM %s.customer_capability_templates
		WHERE template_key=$1
		FOR UPDATE
	`, r.schema), cmd.Template.Key).Scan(&oldTemplate.Active, &oldPermissionsRaw, &oldViewKeysRaw)
	if err == pgx.ErrNoRows {
		oldExists = false
		oldStored = false
		err = nil
		if defaultTemplate, ok := customerportalapp.CustomerCapabilityTemplateByKey(cmd.Template.Key); ok {
			oldTemplate = defaultTemplate
			oldExists = true
		}
	}
	if err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	if oldStored {
		oldTemplate.ERPPermissions = decodeStringSlice(oldPermissionsRaw)
		oldTemplate.ERPViewKeys = decodeStringSlice(oldViewKeysRaw)
	}

	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_capability_templates(
			template_key, parent_template_key, label, description, theme_key, miniapp_entry_mode,
			erp_role_codes, erp_permissions, erp_view_keys, capabilities_json,
			active, sort_order, updated_at, updated_by
		)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb,$10::jsonb,$11,$12,now(),$13)
		ON CONFLICT(template_key) DO UPDATE SET
			parent_template_key=excluded.parent_template_key,
			label=excluded.label,
			description=excluded.description,
			theme_key=excluded.theme_key,
			miniapp_entry_mode=excluded.miniapp_entry_mode,
			erp_role_codes=excluded.erp_role_codes,
			erp_permissions=excluded.erp_permissions,
			erp_view_keys=excluded.erp_view_keys,
			capabilities_json=excluded.capabilities_json,
			active=excluded.active,
			sort_order=excluded.sort_order,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema),
		cmd.Template.Key,
		strings.TrimSpace(cmd.Template.ParentTemplateKey),
		strings.TrimSpace(cmd.Template.Label),
		strings.TrimSpace(cmd.Template.Description),
		customerportalapp.NormalizePortalThemeKey(cmd.Template.ThemeKey),
		customerportalapp.NormalizeMiniappEntryMode(cmd.Template.MiniappEntryMode),
		string(roleCodes),
		string(permissions),
		string(viewKeys),
		string(capabilities),
		cmd.Template.Active,
		cmd.Template.SortOrder,
		strings.TrimSpace(cmd.UpdatedBy),
	); err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	if oldExists && (oldTemplate.Active != cmd.Template.Active || oldTemplate.ExposesERPWorkbench() != cmd.Template.ExposesERPWorkbench()) {
		if err := postgresinfra.ExpireCapabilityTemplateERPSessions(ctx, tx, r.schema, cmd.Template.Key); err != nil {
			return customerportalapp.CapabilityTemplate{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	return r.capabilityTemplateByKey(ctx, cmd.Template.Key)
}

func (r Repository) capabilityTemplateByKey(ctx context.Context, key string) (customerportalapp.CapabilityTemplate, error) {
	row := r.pool.QueryRow(ctx, fmt.Sprintf(`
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
	`, r.schema), customerportalapp.NormalizeCapabilityTemplateKey(key))
	return scanCapabilityTemplate(row)
}

type capabilityTemplateScanner interface {
	Scan(dest ...any) error
}

func scanCapabilityTemplate(row capabilityTemplateScanner) (customerportalapp.CapabilityTemplate, error) {
	var template customerportalapp.CapabilityTemplate
	var roleCodesRaw, permissionsRaw, viewKeysRaw, capabilitiesRaw []byte
	if err := row.Scan(
		&template.Key,
		&template.ParentTemplateKey,
		&template.Label,
		&template.Description,
		&template.ThemeKey,
		&template.MiniappEntryMode,
		&roleCodesRaw,
		&permissionsRaw,
		&viewKeysRaw,
		&capabilitiesRaw,
		&template.Active,
		&template.SortOrder,
		&template.UpdatedAt,
		&template.UpdatedBy,
	); err != nil {
		return customerportalapp.CapabilityTemplate{}, err
	}
	template.ERPRoleCodes = decodeStringSlice(roleCodesRaw)
	template.ERPPermissions = decodeStringSlice(permissionsRaw)
	template.ERPViewKeys = decodeStringSlice(viewKeysRaw)
	if len(capabilitiesRaw) > 0 {
		_ = json.Unmarshal(capabilitiesRaw, &template.Capabilities)
	}
	if template.Capabilities == nil {
		template.Capabilities = []customerportalapp.CapabilityOption{}
	}
	return template, nil
}

func decodeStringSlice(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return []string{}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (r Repository) PortalAdminDetail(ctx context.Context, customerID int64) (customerportalapp.PortalAdminDetail, error) {
	customer, err := r.portalAdminCustomer(ctx, customerID)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	bindings, err := r.portalAdminBindings(ctx, customerID)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	capabilities, err := r.portalAdminCapabilities(ctx, customerID)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	options, err := r.processingPriceTemplateOptions(ctx)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	return customerportalapp.PortalAdminDetail{
		ProcessingPriceTemplates: options,
		Customer:                 customer,
		Bindings:                 bindings,
		Capabilities:             capabilities,
	}, nil
}

func (r Repository) UpdatePortalVisibility(ctx context.Context, cmd customerportalapp.UpdatePortalVisibilityCommand) (customerportalapp.PortalAdminDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var customerName string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.customers WHERE id=$1`, r.schema), cmd.CustomerID).Scan(&customerName); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.PortalAdminDetail{}, customerportalapp.ErrPortalCustomerNotFound
		}
		return customerportalapp.PortalAdminDetail{}, err
	}
	oldProfile, err := portalProfileAuditSnapshotTx(ctx, tx, r.schema, cmd.CustomerID)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, display_name, default_sender_id, enabled, status, theme_key, miniapp_entry_mode, capability_template_key, updated_at, updated_by)
		VALUES($1,$2,$3,$4,'active',$5,$6,$7,now(),$8)
		ON CONFLICT(customer_id) DO UPDATE SET
			display_name=excluded.display_name,
			default_sender_id=excluded.default_sender_id,
			enabled=excluded.enabled,
			status='active',
			theme_key=excluded.theme_key,
			miniapp_entry_mode=excluded.miniapp_entry_mode,
			capability_template_key=excluded.capability_template_key,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema), cmd.CustomerID, strings.TrimSpace(cmd.DisplayName), cmd.DefaultSenderID, cmd.Enabled, customerportalapp.NormalizePortalThemeKey(cmd.ThemeKey), customerportalapp.NormalizeMiniappEntryMode(cmd.MiniappEntryMode), customerportalapp.NormalizeCapabilityTemplateKey(cmd.CapabilityTemplateKey), strings.TrimSpace(cmd.UpdatedBy)); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if cmd.ProcessingPriceTemplateID != nil {
		if err := r.bindProcessingPriceTemplateTx(ctx, tx, cmd.CustomerID, *cmd.ProcessingPriceTemplateID, cmd.UpdatedBy); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	if oldProfile.exists && oldProfile.enabled != cmd.Enabled {
		if err := postgresinfra.ExpireCustomerSecuritySessions(ctx, tx, r.schema, cmd.CustomerID); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	nextTemplateKey := customerportalapp.NormalizeCapabilityTemplateKey(cmd.CapabilityTemplateKey)
	if oldProfile.exists && oldProfile.capabilityTemplateKey != nextTemplateKey {
		if err := postgresinfra.ExpireCustomerERPSessions(ctx, tx, r.schema, cmd.CustomerID); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	for _, capability := range cmd.Capabilities {
		raw, err := json.Marshal(map[string]any{})
		if err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
		if capability.Config != nil {
			raw, err = json.Marshal(capability.Config)
			if err != nil {
				return customerportalapp.PortalAdminDetail{}, err
			}
		}
		if err := auditPortalCapabilityTx(ctx, tx, r.schema, cmd, capability, raw); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled, config_json, updated_at)
			VALUES($1,$2,$3,$4::jsonb,now())
			ON CONFLICT(customer_id, capability_code) DO UPDATE SET
				enabled=excluded.enabled,
				config_json=excluded.config_json,
				updated_at=now()
		`, r.schema), cmd.CustomerID, capability.Code, capability.Enabled, string(raw)); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	if cmd.Template.Key != "" {
		if err := r.grantTemplateERPRolesTx(ctx, tx, cmd.CustomerID, cmd.Template); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	if err := auditPortalProfileVisibilityTx(ctx, tx, r.schema, cmd, oldProfile); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	return r.PortalAdminDetail(ctx, cmd.CustomerID)
}

func (r Repository) ApplyCapabilityTemplate(ctx context.Context, cmd customerportalapp.ApplyCapabilityTemplateCommand) (customerportalapp.PortalAdminDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	oldProfile, err := portalProfileAuditSnapshotTx(ctx, tx, r.schema, cmd.CustomerID)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}

	var customerName, displayName string
	var defaultSenderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(c.name,''),
		       COALESCE(p.display_name,''),
		       COALESCE(p.default_sender_id,0)
		FROM %s.customers c
		LEFT JOIN %s.customer_portal_profiles p ON p.customer_id=c.id
		WHERE c.id=$1 AND c.active=true
	`, r.schema, r.schema), cmd.CustomerID).Scan(&customerName, &displayName, &defaultSenderID); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.PortalAdminDetail{}, customerportalapp.ErrPortalCustomerNotFound
		}
		return customerportalapp.PortalAdminDetail{}, err
	}

	displayName = firstNonEmpty(displayName, customerName)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, display_name, default_sender_id, enabled, status, theme_key, miniapp_entry_mode, capability_template_key, updated_at, updated_by)
		VALUES($1,$2,$3,true,'active',$4,$5,$6,now(),$7)
		ON CONFLICT(customer_id) DO UPDATE SET
			display_name=excluded.display_name,
			default_sender_id=excluded.default_sender_id,
			enabled=true,
			status='active',
			theme_key=excluded.theme_key,
			miniapp_entry_mode=excluded.miniapp_entry_mode,
			capability_template_key=excluded.capability_template_key,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema), cmd.CustomerID, displayName, defaultSenderID, customerportalapp.NormalizePortalThemeKey(cmd.Template.ThemeKey), customerportalapp.NormalizeMiniappEntryMode(cmd.Template.MiniappEntryMode), cmd.Template.Key, strings.TrimSpace(cmd.UpdatedBy)); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if oldProfile.exists && !oldProfile.enabled {
		if err := postgresinfra.ExpireCustomerSecuritySessions(ctx, tx, r.schema, cmd.CustomerID); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	if oldProfile.exists && oldProfile.capabilityTemplateKey != cmd.Template.Key {
		if err := postgresinfra.ExpireCustomerERPSessions(ctx, tx, r.schema, cmd.CustomerID); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	for _, capability := range cmd.Template.Capabilities {
		raw, err := json.Marshal(map[string]any{})
		if err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
		if capability.Config != nil {
			raw, err = json.Marshal(capability.Config)
			if err != nil {
				return customerportalapp.PortalAdminDetail{}, err
			}
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled, config_json, updated_at)
			VALUES($1,$2,$3,$4::jsonb,now())
			ON CONFLICT(customer_id, capability_code) DO UPDATE SET
				enabled=excluded.enabled,
				config_json=excluded.config_json,
				updated_at=now()
		`, r.schema), cmd.CustomerID, capability.Code, capability.Enabled, string(raw)); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}
	if err := r.grantTemplateERPRolesTx(ctx, tx, cmd.CustomerID, cmd.Template); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	return r.PortalAdminDetail(ctx, cmd.CustomerID)
}

func (r Repository) UpsertPortalERPBinding(ctx context.Context, cmd customerportalapp.UpsertPortalERPBindingCommand) (customerportalapp.PortalAdminDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var customerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id
		FROM %s.customers
		WHERE id=$1 AND active=true
	`, r.schema), cmd.CustomerID).Scan(&customerID); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.PortalAdminDetail{}, customerportalapp.ErrPortalCustomerNotFound
		}
		return customerportalapp.PortalAdminDetail{}, err
	}

	var employeeID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT e.id
		FROM %s.company_employees e
		LEFT JOIN %s.employee_login_passwords p ON p.employee_id=e.id
		WHERE e.id=$1 AND e.active=true AND e.account_type='channel_customer' AND COALESCE(p.login_disabled,false)=false
	`, r.schema, r.schema), cmd.EmployeeID).Scan(&employeeID); err != nil {
		if err == pgx.ErrNoRows {
			return customerportalapp.PortalAdminDetail{}, fmt.Errorf("login-enabled channel customer account required")
		}
		return customerportalapp.PortalAdminDetail{}, err
	}

	status := "active"
	if strings.TrimSpace(cmd.Status) == "inactive" {
		status = "inactive"
	}
	if status == "active" {
		var otherCustomerID int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT customer_id
			FROM %s.customer_erp_user_bindings
			WHERE employee_id=$1 AND status='active' AND customer_id<>$2
			LIMIT 1
		`, r.schema), cmd.EmployeeID, customerID).Scan(&otherCustomerID)
		if err == nil && otherCustomerID > 0 {
			return customerportalapp.PortalAdminDetail{}, fmt.Errorf("erp account already bound to another customer")
		}
		if err != nil && err != pgx.ErrNoRows {
			return customerportalapp.PortalAdminDetail{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.customer_erp_user_bindings
			SET status='inactive', updated_at=now(), updated_by=$3
			WHERE customer_id=$1 AND status='active' AND employee_id<>$2
		`, r.schema), customerID, cmd.EmployeeID, strings.TrimSpace(cmd.UpdatedBy)); err != nil {
			return customerportalapp.PortalAdminDetail{}, err
		}
	}

	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, role, status, updated_by, updated_at)
		VALUES($1,$2,'customer',$3,$4,now())
		ON CONFLICT(employee_id, customer_id) DO UPDATE SET
			role='customer',
			status=excluded.status,
			updated_by=excluded.updated_by,
			updated_at=now()
	`, r.schema), customerID, cmd.EmployeeID, status, strings.TrimSpace(cmd.UpdatedBy)); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.PortalAdminDetail{}, err
	}
	return r.PortalAdminDetail(ctx, customerID)
}

func (r Repository) grantTemplateERPRolesTx(ctx context.Context, tx pgx.Tx, customerID int64, template customerportalapp.CapabilityTemplate) error {
	roleCodes := make([]string, 0, len(template.ERPRoleCodes))
	seen := map[string]bool{}
	for _, roleCode := range template.ERPRoleCodes {
		roleCode = strings.TrimSpace(roleCode)
		if roleCode == "" || seen[roleCode] {
			continue
		}
		seen[roleCode] = true
		roleCodes = append(roleCodes, roleCode)
	}
	if len(roleCodes) == 0 {
		return nil
	}
	var hasAuthRoles, hasEmployeeRoles, hasBindings bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL, to_regclass($2) IS NOT NULL, to_regclass($3) IS NOT NULL`,
		fmt.Sprintf("%s.auth_roles", r.schema),
		fmt.Sprintf("%s.employee_roles", r.schema),
		fmt.Sprintf("%s.customer_erp_user_bindings", r.schema),
	).Scan(&hasAuthRoles, &hasEmployeeRoles, &hasBindings); err != nil {
		return err
	}
	if !hasAuthRoles || !hasEmployeeRoles || !hasBindings {
		return nil
	}
	for _, roleCode := range roleCodes {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.employee_roles(employee_id, role_code)
			SELECT b.employee_id, r.code
			FROM %s.customer_erp_user_bindings b
			JOIN %s.auth_roles r ON r.code=$2
			WHERE b.customer_id=$1 AND b.status='active'
			ON CONFLICT DO NOTHING
		`, r.schema, r.schema, r.schema), customerID, roleCode); err != nil {
			return err
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

type portalProfileAuditSnapshot struct {
	exists                bool
	displayName           string
	defaultSenderID       int64
	enabled               bool
	capabilityTemplateKey string
}

func portalProfileAuditSnapshotTx(ctx context.Context, tx pgx.Tx, schema string, customerID int64) (portalProfileAuditSnapshot, error) {
	var row portalProfileAuditSnapshot
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(display_name,''),
		       COALESCE(default_sender_id,0),
		       COALESCE(enabled,false),
		       COALESCE(capability_template_key,'')
		FROM %s.customer_portal_profiles
		WHERE customer_id=$1
	`, schema), customerID).Scan(&row.displayName, &row.defaultSenderID, &row.enabled, &row.capabilityTemplateKey)
	if err == pgx.ErrNoRows {
		return row, nil
	}
	if err != nil {
		return row, err
	}
	row.exists = true
	return row, nil
}

func auditPortalProfileVisibilityTx(ctx context.Context, tx pgx.Tx, schema string, cmd customerportalapp.UpdatePortalVisibilityCommand, old portalProfileAuditSnapshot) error {
	meta := postgresinfra.AuditMeta{"customer_id": cmd.CustomerID}
	actor := strings.TrimSpace(cmd.UpdatedBy)
	if err := auditPortalProfileTextField(ctx, tx, schema, actor, cmd.CustomerID, old.exists, "display_name", old.displayName, strings.TrimSpace(cmd.DisplayName), meta); err != nil {
		return err
	}
	if err := auditPortalProfileIntField(ctx, tx, schema, actor, cmd.CustomerID, old.exists, "default_sender_id", old.defaultSenderID, cmd.DefaultSenderID, meta); err != nil {
		return err
	}
	if err := auditPortalProfileBoolField(ctx, tx, schema, actor, cmd.CustomerID, old.exists, "enabled", old.enabled, cmd.Enabled, meta); err != nil {
		return err
	}
	if err := auditPortalProfileTextField(ctx, tx, schema, actor, cmd.CustomerID, old.exists, "capability_template_key", old.capabilityTemplateKey, customerportalapp.NormalizeCapabilityTemplateKey(cmd.CapabilityTemplateKey), meta); err != nil {
		return err
	}
	return nil
}

func auditPortalCapabilityTx(ctx context.Context, tx pgx.Tx, schema string, cmd customerportalapp.UpdatePortalVisibilityCommand, capability customerportalapp.CapabilityOption, raw []byte) error {
	var oldEnabled bool
	var oldRaw []byte
	oldExists := true
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT enabled,config_json FROM %s.customer_service_capabilities
		WHERE customer_id=$1 AND capability_code=$2
	`, schema), cmd.CustomerID, capability.Code).Scan(&oldEnabled, &oldRaw)
	if err == pgx.ErrNoRows {
		oldExists = false
	} else if err != nil {
		return err
	}
	oldValue := ""
	if oldExists {
		oldValue = portalCapabilityAuditValue(oldEnabled, oldRaw)
	}
	newValue := portalCapabilityAuditValue(capability.Enabled, raw)
	if oldExists && oldValue == newValue {
		return nil
	}
	var oldPtr *string
	if oldExists {
		oldPtr = postgresinfra.StrPtr(oldValue)
	}
	actor := strings.TrimSpace(cmd.UpdatedBy)
	return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_service_capability", &cmd.CustomerID, "update", postgresinfra.StrPtr(capability.Code), oldPtr, postgresinfra.StrPtr(newValue), postgresinfra.AuditMeta{
		"customer_id": cmd.CustomerID, "capability_code": capability.Code,
	})
}

func portalCapabilityAuditValue(enabled bool, raw []byte) string {
	config := map[string]any{}
	_ = json.Unmarshal(raw, &config)
	value, _ := json.Marshal(map[string]any{"enabled": enabled, "config": config})
	return string(value)
}

func auditPortalProfileTextField(ctx context.Context, tx pgx.Tx, schema, actor string, customerID int64, oldExists bool, field, oldValue, newValue string, meta postgresinfra.AuditMeta) error {
	oldValue = strings.TrimSpace(oldValue)
	newValue = strings.TrimSpace(newValue)
	if oldExists && oldValue == newValue {
		return nil
	}
	if !oldExists && newValue == "" {
		return nil
	}
	var oldPtr *string
	if oldExists {
		oldPtr = postgresinfra.StrPtr(oldValue)
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_portal_profile", &customerID, "update", postgresinfra.StrPtr(field), oldPtr, postgresinfra.StrPtr(newValue), meta)
}

func auditPortalProfileBoolField(ctx context.Context, tx pgx.Tx, schema, actor string, customerID int64, oldExists bool, field string, oldValue, newValue bool, meta postgresinfra.AuditMeta) error {
	if oldExists && oldValue == newValue {
		return nil
	}
	var oldPtr *string
	if oldExists {
		oldPtr = postgresinfra.StrPtr(fmt.Sprintf("%t", oldValue))
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_portal_profile", &customerID, "update", postgresinfra.StrPtr(field), oldPtr, postgresinfra.StrPtr(fmt.Sprintf("%t", newValue)), meta)
}

func auditPortalProfileIntField(ctx context.Context, tx pgx.Tx, schema, actor string, customerID int64, oldExists bool, field string, oldValue, newValue int64, meta postgresinfra.AuditMeta) error {
	if oldExists && oldValue == newValue {
		return nil
	}
	if !oldExists && newValue == 0 {
		return nil
	}
	var oldPtr *string
	if oldExists {
		oldPtr = postgresinfra.StrPtr(fmt.Sprintf("%d", oldValue))
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_portal_profile", &customerID, "update", postgresinfra.StrPtr(field), oldPtr, postgresinfra.StrPtr(fmt.Sprintf("%d", newValue)), meta)
}

func (r Repository) portalAdminCustomer(ctx context.Context, customerID int64) (customerportalapp.PortalAdminCustomer, error) {
	var row customerportalapp.PortalAdminCustomer
	var employeeID sql.NullInt64
	var employeeName, employeePhone, role, status, updatedBy, updatedAt sql.NullString
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT c.id,
		       COALESCE(c.name,''),
		       COALESCE(NULLIF(c.customer_type,''),'retail'),
		       COALESCE(c.phone,''),
		       COALESCE(c.company_name,''),
		       COALESCE(p.display_name,''),
		       COALESCE(p.default_sender_id,0),
		       COALESCE(p.enabled,false),
		       COALESCE(p.status,'active'),
		       COALESCE(NULLIF(p.theme_key,''),'coffee_factory'),
		       COALESCE(NULLIF(p.miniapp_entry_mode,''),'services'),
		       COALESCE(p.capability_template_key,''),
		       COALESCE((SELECT COUNT(*)::int FROM %s.customer_portal_user_bindings b WHERE b.customer_id=c.id AND b.status='approved'),0),
		       eb.employee_id,
		       eb.employee_name,
		       eb.employee_phone,
		       eb.role,
		       eb.status,
		       eb.updated_by,
		       eb.updated_at,COALESCE((to_jsonb(p)->>'processing_price_template_id')::bigint,0)
		FROM %s.customers c
		LEFT JOIN %s.customer_portal_profiles p ON p.customer_id=c.id
		LEFT JOIN LATERAL (
			SELECT b.employee_id,
			       COALESCE(e.name,'') AS employee_name,
			       COALESCE(e.phone,'') AS employee_phone,
			       b.role,
			       b.status,
			       b.updated_by,
			       to_char(b.updated_at,'YYYY-MM-DD HH24:MI') AS updated_at
			FROM %s.customer_erp_user_bindings b
			JOIN %s.company_employees e ON e.id=b.employee_id
			LEFT JOIN %s.employee_login_passwords p ON p.employee_id=e.id
			WHERE b.customer_id=c.id
			  AND b.status='active'
			  AND e.active=true
			  AND e.account_type='channel_customer'
			  AND COALESCE(p.login_disabled,false)=false
			ORDER BY b.updated_at DESC, b.id DESC
			LIMIT 1
		) eb ON true
		WHERE c.id=$1
		`, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema), customerID).Scan(&row.ID, &row.Name, &row.CustomerType, &row.Phone, &row.CompanyName, &row.DisplayName, &row.DefaultSenderID, &row.PortalEnabled, &row.PortalStatus, &row.ThemeKey, &row.MiniappEntryMode, &row.CapabilityTemplateKey, &row.BindingCount, &employeeID, &employeeName, &employeePhone, &role, &status, &updatedBy, &updatedAt, &row.ProcessingPriceTemplateID)
	if err == nil {
		row.ThemeKey = customerportalapp.NormalizePortalThemeKey(row.ThemeKey)
		row.MiniappEntryMode = customerportalapp.NormalizeMiniappEntryMode(row.MiniappEntryMode)
		row.ERPBinding = nullableERPBinding(row.ID, employeeID, employeeName, employeePhone, role, status, updatedBy, updatedAt)
		row.Warehouses = r.portalCustomerWarehouses(ctx, row.ID)
	}
	if err == pgx.ErrNoRows {
		return customerportalapp.PortalAdminCustomer{}, customerportalapp.ErrPortalCustomerNotFound
	}
	return row, err
}

func (r Repository) portalCustomerWarehouses(ctx context.Context, customerID int64) []customerportalapp.CustomerWarehouse {
	if customerID <= 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT code,
		       name,
		       kind
		FROM %s.warehouses
		WHERE active=true AND customer_id=$1
		ORDER BY sort_order, code
	`, r.schema), customerID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]customerportalapp.CustomerWarehouse, 0)
	for rows.Next() {
		var row customerportalapp.CustomerWarehouse
		if err := rows.Scan(&row.Code, &row.Name, &row.Kind); err != nil {
			return nil
		}
		out = append(out, row)
	}
	return out
}

func (r Repository) portalBeanListVersionOptions(ctx context.Context, customerID int64) []customerportalapp.BeanListVersionOption {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, list_type, version_no, to_char(published_at,'YYYY-MM-DD HH24:MI'), config_json, content_json
		FROM %s.bean_list_publications
		WHERE owner_type='customer' AND owner_key=$1 AND status='published'
		ORDER BY published_at DESC, id DESC
	`, r.schema), fmt.Sprintf("%d", customerID))
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]customerportalapp.BeanListVersionOption, 0)
	for rows.Next() {
		var row customerportalapp.BeanListSummary
		var configJSON, contentJSON []byte
		if err := rows.Scan(&row.ID, &row.ListType, &row.VersionNo, &row.PublishedAt, &configJSON, &contentJSON); err != nil {
			return nil
		}
		if err := parseBeanListDisplaySummary(configJSON, contentJSON, &row); err != nil {
			return nil
		}
		out = append(out, customerportalapp.BeanListVersionOption{
			ID:          row.ID,
			ListType:    row.ListType,
			VersionNo:   row.VersionNo,
			Title:       row.Title,
			PublishedAt: row.PublishedAt,
			CacheKey:    row.CacheKey,
		})
	}
	return out
}

func nullableERPBinding(customerID int64, employeeID sql.NullInt64, employeeName, employeePhone, role, status, updatedBy, updatedAt sql.NullString) *customerportalapp.PortalERPBinding {
	if !employeeID.Valid || employeeID.Int64 <= 0 {
		return nil
	}
	return &customerportalapp.PortalERPBinding{
		CustomerID:   customerID,
		EmployeeID:   employeeID.Int64,
		EmployeeName: strings.TrimSpace(employeeName.String),
		Phone:        strings.TrimSpace(employeePhone.String),
		Role:         firstNonEmpty(role.String, "customer"),
		Status:       firstNonEmpty(status.String, "active"),
		UpdatedBy:    strings.TrimSpace(updatedBy.String),
		UpdatedAt:    strings.TrimSpace(updatedAt.String),
	}
}

func (r Repository) ListMallProducts(ctx context.Context) ([]customerportalapp.MallProduct, []customerportalapp.MallProductOption, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT m.id, m.product_id, m.bom_spec_id, m.bom_variant_id, COALESCE(p.name,''), m.spec_name, m.inventory_unit,
		       COALESCE(NULLIF(p.product_kind,''),'roasted'), COALESCE(NULLIF(m.title,''), p.name, ''), m.subtitle, m.description,
		       m.image_url, m.spec_g, m.unit_price, m.template_key, m.status, m.sort_order,
		       to_char(m.updated_at,'YYYY-MM-DD HH24:MI')
		FROM %s.mall_products m
		JOIN %s.products p ON p.id=m.product_id
		WHERE p.active=true
		ORDER BY m.sort_order, m.id
	`, r.schema, r.schema))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	mallRows := make([]customerportalapp.MallProduct, 0)
	for rows.Next() {
		var row customerportalapp.MallProduct
		if err := rows.Scan(&row.ID, &row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.ProductName, &row.SpecName, &row.InventoryUnit,
			&row.ProductKind, &row.Title, &row.Subtitle, &row.Description, &row.ImageURL, &row.SpecG, &row.UnitPrice, &row.TemplateKey, &row.Status, &row.SortOrder, &row.UpdatedAt); err != nil {
			return nil, nil, err
		}
		row.TemplateKey = customerportalapp.NormalizeMallTemplateKey(row.TemplateKey)
		row.Status = customerportalapp.NormalizeMallProductStatus(row.Status)
		mallRows = append(mallRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	for idx := range mallRows {
		if mallRows[idx].BomSpecID <= 0 {
			continue
		}
		identity, identityErr := r.resolveMallOutputIdentity(ctx, r.pool, mallRows[idx].ProductID, mallRows[idx].BomSpecID, 0)
		if identityErr != nil {
			if errors.Is(identityErr, errMallBOMSpecIdentity) {
				continue
			}
			return nil, nil, identityErr
		}
		mallRows[idx].ProductID = identity.ProductID
		mallRows[idx].BomSpecID = identity.BomSpecID
		mallRows[idx].BomVariantID = identity.BomVariantID
		mallRows[idx].SpecName = identity.SpecName
		mallRows[idx].InventoryUnit = identity.InventoryUnit
		mallRows[idx].SpecG = 0
	}

	productOptions, err := r.listMallProductOptions(ctx)
	if err != nil {
		return nil, nil, err
	}
	return mallRows, productOptions, nil
}

func (r Repository) SaveMallProduct(ctx context.Context, cmd customerportalapp.SaveMallProductCommand) (customerportalapp.MallProduct, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return customerportalapp.MallProduct{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	identity, err := r.resolveMallOutputIdentity(ctx, tx, cmd.ProductID, cmd.BomSpecID, cmd.BomVariantID)
	if err != nil {
		return customerportalapp.MallProduct{}, err
	}
	if identity.Canonical {
		cmd.ProductID = identity.ProductID
		cmd.BomSpecID = identity.BomSpecID
		cmd.BomVariantID = identity.BomVariantID
		cmd.SpecG = 0
	} else if cmd.SpecG <= 0 {
		return customerportalapp.MallProduct{}, fmt.Errorf("spec required")
	}
	id := cmd.ID
	action := "update"
	if cmd.ID > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.mall_products(
				id,product_id,bom_spec_id,bom_variant_id,spec_name,inventory_unit,
				title,subtitle,description,image_url,spec_g,unit_price,template_key,status,sort_order,updated_at,updated_by
			)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,now(),$16)
			ON CONFLICT(id) DO UPDATE SET
				product_id=excluded.product_id,
				bom_spec_id=excluded.bom_spec_id,
				bom_variant_id=excluded.bom_variant_id,
				spec_name=excluded.spec_name,
				inventory_unit=excluded.inventory_unit,
				title=excluded.title,
				subtitle=excluded.subtitle,
				description=excluded.description,
				image_url=excluded.image_url,
				spec_g=excluded.spec_g,
				unit_price=excluded.unit_price,
				template_key=excluded.template_key,
				status=excluded.status,
				sort_order=excluded.sort_order,
				updated_at=now(),
				updated_by=excluded.updated_by
		`, r.schema), cmd.ID, cmd.ProductID, cmd.BomSpecID, cmd.BomVariantID, identity.SpecName, identity.InventoryUnit,
			cmd.Title, cmd.Subtitle, cmd.Description, cmd.ImageURL, cmd.SpecG, cmd.UnitPrice,
			customerportalapp.NormalizeMallTemplateKey(cmd.TemplateKey), customerportalapp.NormalizeMallProductStatus(cmd.Status), cmd.SortOrder, strings.TrimSpace(cmd.Actor)); err != nil {
			return customerportalapp.MallProduct{}, err
		}
	} else {
		action = "create"
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.mall_products(
			product_id,bom_spec_id,bom_variant_id,spec_name,inventory_unit,
			title,subtitle,description,image_url,spec_g,unit_price,template_key,status,sort_order,updated_at,updated_by
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,now(),$15)
		RETURNING id
	`, r.schema), cmd.ProductID, cmd.BomSpecID, cmd.BomVariantID, identity.SpecName, identity.InventoryUnit,
			cmd.Title, cmd.Subtitle, cmd.Description, cmd.ImageURL, cmd.SpecG, cmd.UnitPrice,
			customerportalapp.NormalizeMallTemplateKey(cmd.TemplateKey), customerportalapp.NormalizeMallProductStatus(cmd.Status), cmd.SortOrder, strings.TrimSpace(cmd.Actor)).Scan(&id); err != nil {
			return customerportalapp.MallProduct{}, err
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, strings.TrimSpace(cmd.Actor), "mall_product", &id, action, nil, nil, postgresinfra.StrPtr(customerportalapp.NormalizeMallProductStatus(cmd.Status)), postgresinfra.AuditMeta{
		"product_id": cmd.ProductID, "bom_spec_id": cmd.BomSpecID, "bom_variant_id": cmd.BomVariantID,
	}); err != nil {
		return customerportalapp.MallProduct{}, err
	}
	row, err := r.mallProductByIDQuery(ctx, tx, id)
	if err != nil {
		return customerportalapp.MallProduct{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.MallProduct{}, err
	}
	return row, nil
}

func (r Repository) ensureMallProductPublicCatalog(ctx context.Context, productID int64) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1
			FROM %s.products
			WHERE id=$1 AND active=true
			  AND %s
		)
	`, r.schema, mallProductPublicCatalogSQL("")), productID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("mall product unavailable")
	}
	return nil
}

func (r Repository) UpdateMallProductImage(ctx context.Context, cmd customerportalapp.UpdateMallProductImageCommand) (customerportalapp.MallProduct, error) {
	if _, err := r.pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.mall_products
		SET image_url=$2, updated_at=now(), updated_by=$3
		WHERE id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.ImageURL), strings.TrimSpace(cmd.Actor)); err != nil {
		return customerportalapp.MallProduct{}, err
	}
	return r.mallProductByID(ctx, cmd.ID)
}

func (r Repository) mallProductByID(ctx context.Context, id int64) (customerportalapp.MallProduct, error) {
	return r.mallProductByIDQuery(ctx, r.pool, id)
}

func (r Repository) mallProductByIDQuery(ctx context.Context, q portalQueryRower, id int64) (customerportalapp.MallProduct, error) {
	var row customerportalapp.MallProduct
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT m.id,m.product_id,m.bom_spec_id,m.bom_variant_id,COALESCE(p.name,''),m.spec_name,m.inventory_unit,
		       COALESCE(NULLIF(p.product_kind,''),'roasted'),COALESCE(NULLIF(m.title,''),p.name,''),m.subtitle,m.description,
		       m.image_url, m.spec_g, m.unit_price, m.template_key, m.status, m.sort_order,
		       to_char(m.updated_at,'YYYY-MM-DD HH24:MI')
		FROM %s.mall_products m
		JOIN %s.products p ON p.id=m.product_id
		WHERE m.id=$1
	`, r.schema, r.schema), id).Scan(&row.ID, &row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.ProductName, &row.SpecName, &row.InventoryUnit,
		&row.ProductKind, &row.Title, &row.Subtitle, &row.Description, &row.ImageURL, &row.SpecG, &row.UnitPrice, &row.TemplateKey, &row.Status, &row.SortOrder, &row.UpdatedAt)
	if err != nil {
		return customerportalapp.MallProduct{}, err
	}
	row.TemplateKey = customerportalapp.NormalizeMallTemplateKey(row.TemplateKey)
	row.Status = customerportalapp.NormalizeMallProductStatus(row.Status)
	return row, nil
}

func (r Repository) portalAdminBindings(ctx context.Context, customerID int64) ([]customerportalapp.PortalUserBinding, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT b.mini_user_id,
		       COALESCE(u.openid,''),
		       COALESCE(u.phone,''),
		       COALESCE(u.nickname,''),
		       b.role,
		       b.status,
		       to_char(b.created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.customer_portal_user_bindings b
		JOIN %s.mini_users u ON u.id=b.mini_user_id
		WHERE b.customer_id=$1
		ORDER BY b.status, b.id
	`, r.schema, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]customerportalapp.PortalUserBinding, 0)
	for rows.Next() {
		var row customerportalapp.PortalUserBinding
		if err := rows.Scan(&row.MiniUserID, &row.OpenID, &row.Phone, &row.Nickname, &row.Role, &row.Status, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) portalAdminCapabilities(ctx context.Context, customerID int64) ([]customerportalapp.CapabilityOption, error) {
	capabilities, err := r.capabilitiesForCustomerTx(ctx, r.pool, customerID)
	if err != nil {
		return nil, err
	}
	labels := map[string]customerportalapp.CapabilityOption{}
	for _, option := range customerportalapp.DefaultCapabilityOptions() {
		labels[option.Code] = option
	}
	out := make([]customerportalapp.CapabilityOption, 0, len(capabilities))
	for _, capability := range capabilities {
		option := labels[capability.Code]
		option.Code, option.Enabled, option.Config = capability.Code, capability.Enabled, capability.Config
		out = append(out, option)
	}
	return out, nil
}
