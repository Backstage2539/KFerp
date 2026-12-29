package bom

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	bomapp "orderapp/internal/application/bom"
	bomdomain "orderapp/internal/domain/bom"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	postgresbomgraph "orderapp/internal/infrastructure/postgres/bomgraph"
	postgresproductspecmigration "orderapp/internal/infrastructure/postgres/productspecmigration"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool                     *pgxpool.Pool
	schema                   string
	refreshPrivateProcessing func(context.Context, pgx.Tx, int64, int64, string) error
}

var ErrLegacyProductionBomGroupsReadonly = fmt.Errorf("production BOM groups are legacy readonly")

func NewRepository(pool *pgxpool.Pool, schema string) Repository {
	return Repository{pool: pool, schema: schema}
}

func (r Repository) WithPrivateProcessingBOMRefresh(refresh func(context.Context, pgx.Tx, int64, int64, string) error) Repository {
	r.refreshPrivateProcessing = refresh
	return r
}

func (r Repository) List(ctx context.Context) ([]bomapp.ListItem, error) {
	if err := repairLegacyProductionBomBindings(ctx, r.pool, r.schema); err != nil {
		return nil, err
	}
	q := fmt.Sprintf(`
		SELECT
			p.id,
			COALESCE(p.customer_id,0),
			p.name,
			COALESCE(p.roast_level, ''),
			COALESCE(NULLIF(p.product_kind,''),'roasted_bean'),
			COALESCE(NULLIF(b.yield_rate,0), 0),
			COALESCE(NULLIF(b.status,''), CASE WHEN b.product_id IS NULL THEN 'missing' ELSE 'active' END),
			COALESCE((SELECT COUNT(*) FROM %[1]s.product_bom_items bi WHERE bi.product_id = p.id), 0),
			COALESCE((
				SELECT COUNT(*)
				FROM %[1]s.order_items oi
				JOIN %[1]s.orders o ON o.id=oi.order_id
				WHERE oi.product_id=p.id AND COALESCE(o.is_void,false)=false
			),0) AS order_usage_count,
			COALESCE(to_char(b.updated_at,'YYYY-MM-DD HH24:MI'), '-')
		FROM %[1]s.products p
		LEFT JOIN %[1]s.product_bom b ON b.product_id = p.id
		WHERE p.active = true
		ORDER BY p.name
	`, r.schema)
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]bomapp.ListItem, 0)
	for rows.Next() {
		var item bomapp.ListItem
		var fallback float64
		if err := rows.Scan(&item.ProductID, &item.CustomerID, &item.Product, &item.RoastLevel, &item.ProductKind, &fallback, &item.Status, &item.ItemCount, &item.OrderUsageCount, &item.UpdatedAt); err != nil {
			return nil, err
		}
		source, err := resolveEffectiveBomSource(ctx, r.pool, r.schema, item.ProductID)
		if err != nil {
			return nil, err
		}
		summary, err := loadBomSummaryForSource(ctx, r.pool, r.schema, source)
		if err != nil {
			return nil, err
		}
		if summary.YieldRate > 0 {
			fallback = summary.YieldRate
		}
		item.YieldRate = resolveBomYieldRate(item.RoastLevel, fallback)
		item.Status = summary.Status
		item.ItemCount = summary.ItemCount
		item.UpdatedAt = summary.UpdatedAt
		applyBomSourceToListItem(&item, source)
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r Repository) Detail(ctx context.Context, productID int64) (bomapp.Detail, error) {
	if err := repairLegacyProductionBomBindings(ctx, r.pool, r.schema); err != nil {
		return bomapp.Detail{}, err
	}
	source, err := resolveEffectiveBomSource(ctx, r.pool, r.schema, productID)
	if err != nil {
		return bomapp.Detail{}, err
	}

	summary, err := loadBomSummaryForSource(ctx, r.pool, r.schema, source)
	if err != nil {
		return bomapp.Detail{}, err
	}
	items, total, err := listBomItemsForSource(ctx, r.pool, r.schema, source)
	if err != nil {
		return bomapp.Detail{}, err
	}
	detail := bomapp.Detail{
		ProductID:   productID,
		ProductName: source.ProductName,
		RoastLevel:  source.RoastLevel,
		YieldRate:   resolveBomYieldRate(source.RoastLevel, summary.YieldRate),
		Status:      summary.Status,
		Items:       bomItemsToApp(items),
		TotalRatio:  total,
		UpdatedAt:   summary.UpdatedAt,
	}
	applyBomSourceToDetail(&detail, source)
	return detail, nil
}

func (r Repository) Products(ctx context.Context) ([]bomapp.Option, error) {
	queryer := bomQueryer(r.pool)
	if tx, ok := postgresinfra.TransactionFromContext(ctx); ok {
		queryer = tx
	}
	return listProductionBomProductOptions(ctx, queryer, r.schema, nil)
}

func listProductionBomProductOptions(ctx context.Context, q bomQueryer, schema string, productIDs []int64) ([]bomapp.Option, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT p.id,
		       ('SKU-' || lpad(p.id::text,6,'0')),
		       p.name,
		       COALESCE(p.customer_id,0),
		       ''::text AS inventory_unit,
		       false AS inventory_unit_explicit,
		       COALESCE(p.roast_level,''),
		       COALESCE(NULLIF(p.product_kind,''),'roasted_bean'),
		       COALESCE(p.drip_bag_grams,10)::float8,
		       COALESCE(p.drip_box_bag_count,10),
		       COALESCE((
		         SELECT COUNT(*)
		         FROM %[1]s.order_items oi
		         JOIN %[1]s.orders o ON o.id=oi.order_id
		         WHERE oi.product_id=p.id AND COALESCE(o.is_void,false)=false
		       ),0),
		       'bom_spec'::text,
		       true
		FROM %[1]s.products p
		WHERE p.active=true
		  AND COALESCE(p.parent_product_id,0)=0
		  AND ($1::bigint[] IS NULL OR p.id=ANY($1))
		ORDER BY p.name
	`, schema), productIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.Option, 0)
	for rows.Next() {
		var opt bomapp.Option
		if err := rows.Scan(&opt.ID, &opt.ProductCode, &opt.Name, &opt.CustomerID, &opt.InventoryUnit, &opt.InventoryUnitExplicit, &opt.RoastLevel, &opt.ProductKind, &opt.DripBagGrams, &opt.DripBoxBagCount, &opt.OrderUsageCount, &opt.SpecIdentityMode, &opt.BomSpecAuthoritative); err != nil {
			return nil, err
		}
		out = append(out, opt)
	}
	return out, rows.Err()
}

func (r Repository) Materials(ctx context.Context) ([]bomapp.Option, error) {
	queryer := bomQueryer(r.pool)
	if tx, ok := postgresinfra.TransactionFromContext(ctx); ok {
		queryer = tx
	}
	return listProductionBomMaterialOptions(ctx, queryer, r.schema, nil)
}

func listProductionBomMaterialOptions(ctx context.Context, q bomQueryer, schema string, materialIDs []int64) ([]bomapp.Option, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT m.id,m.name,COALESCE(NULLIF(m.unit,''),'kg'),COALESCE(NULLIF(code,''),''),COALESCE(m.owner_customer_id,0) FROM %s.materials m WHERE m.deprecated_at IS NULL AND ($1::bigint[] IS NULL OR m.id=ANY($1)) ORDER BY m.name,m.id`, schema), materialIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.Option, 0)
	for rows.Next() {
		var opt bomapp.Option
		if err := rows.Scan(&opt.ID, &opt.Name, &opt.InventoryUnit, &opt.ProductCode, &opt.CustomerID); err != nil {
			return nil, err
		}
		out = append(out, opt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var companyExists, customersExist bool
	_ = q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".company_profile").Scan(&companyExists)
	_ = q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".customers").Scan(&customersExist)
	factoryName := "本公司"
	if companyExists {
		_ = q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(NULLIF(company_name,''),'本公司') FROM %s.company_profile WHERE id=1`, schema)).Scan(&factoryName)
	}
	for i := range out {
		if out[i].CustomerID == 0 {
			out[i].OwnerName = factoryName
			continue
		}
		out[i].OwnerName = fmt.Sprintf("客户 #%d", out[i].CustomerID)
		if customersExist {
			_ = q.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s.customers WHERE id=$1`, schema), out[i].CustomerID).Scan(&out[i].OwnerName)
		}
	}
	return out, nil
}

func (r Repository) BagSpecMappings(ctx context.Context) ([]bomapp.BagSpecMapping, error) {
	rows, err := postgresinfra.ListBagSpecMappings(ctx, r.pool, r.schema)
	if err != nil {
		return nil, err
	}
	return bagSpecMappingsToApp(rows), nil
}

func (r Repository) SyncProductYield(ctx context.Context, cmd bomapp.SyncProductYieldCommand) error {
	if err := ensureBomEditable(ctx, r.pool, r.schema, cmd.ProductID); err != nil {
		return err
	}
	yieldRate := 1.0
	q := "INSERT INTO " + r.schema + ".product_bom(product_id,yield_rate,status,updated_at) VALUES($1,$2,'active',now()) ON CONFLICT (product_id) DO UPDATE SET yield_rate=excluded.yield_rate, status='active', updated_at=now()"
	_, err := r.pool.Exec(ctx, q, cmd.ProductID, yieldRate)
	if err == nil {
		action := "sync_yield"
		if cmd.ExpectedLossRate != nil {
			action = "save_expected_loss_rate"
		}
		postgresinfra.AuditInsert(ctx, r.pool, r.schema, cmd.Actor, "product_bom", &cmd.ProductID, action, postgresinfra.StrPtr("expected_loss_rate"), nil, postgresinfra.StrPtr("0.0000"), postgresinfra.AuditMeta{"product_id": cmd.ProductID, "status": "active", "yield_rate": yieldRate, "expected_loss_rate": 0})
	}
	return err
}

func (r Repository) DeactivateBom(ctx context.Context, cmd bomapp.DeactivateBomCommand) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureBomEditable(ctx, tx, r.schema, cmd.ProductID); err != nil {
		return err
	}
	var active bool
	if err := tx.QueryRow(ctx, "SELECT active FROM "+r.schema+".products WHERE id=$1", cmd.ProductID).Scan(&active); err != nil {
		return fmt.Errorf("product not found")
	}
	if active {
		return fmt.Errorf("商品仍为启用状态，需先停用商品后再失效 BOM")
	}
	yieldRate := 1.0
	if _, err := tx.Exec(ctx, "INSERT INTO "+r.schema+".product_bom(product_id,yield_rate,status,updated_at) VALUES($1,$2,'inactive',now()) ON CONFLICT (product_id) DO UPDATE SET status='inactive', updated_at=now()", cmd.ProductID, yieldRate); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product_bom", &cmd.ProductID, "deactivate", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("inactive"), postgresinfra.AuditMeta{"product_id": cmd.ProductID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) SaveItem(ctx context.Context, cmd bomapp.SaveItemCommand) error {
	if err := r.SyncProductYield(ctx, bomapp.SyncProductYieldCommand{ProductID: cmd.ProductID, Actor: cmd.Actor}); err != nil {
		return err
	}
	_, total, err := listBomItems(ctx, r.pool, r.schema, cmd.ProductID)
	if err != nil {
		return err
	}

	if cmd.ComponentType == "material" && cmd.ConsumeUnit == "ratio_pct" {
		var oldRatio float64
		_ = r.pool.QueryRow(ctx,
			"SELECT COALESCE(ratio_pct,0) FROM "+r.schema+".product_bom_items WHERE product_id=$1 AND component_type='material' AND material_id=$2",
			cmd.ProductID, cmd.MaterialID).Scan(&oldRatio)
		if total-oldRatio+cmd.RatioPct > 100.0001 {
			return fmt.Errorf("ratio sum exceed 100%%")
		}
	}

	if cmd.ComponentType == "finished_product" {
		q := "INSERT INTO " + r.schema + ".product_bom_items(product_id,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,updated_at) VALUES($1,0,$2,$3,$4,$5,$6,0,now()) ON CONFLICT (product_id,component_product_id,component_spec_g,consume_unit) WHERE component_type='finished_product' DO UPDATE SET component_product_id=excluded.component_product_id, component_spec_g=excluded.component_spec_g, consume_unit=excluded.consume_unit, qty_per_unit=excluded.qty_per_unit, ratio_pct=excluded.ratio_pct, updated_at=now()"
		_, err = r.pool.Exec(ctx, q, cmd.ProductID, cmd.ComponentType, cmd.ComponentProductID, cmd.ComponentSpecG, cmd.ConsumeUnit, cmd.QtyPerUnit)
		if err == nil {
			auditBomItemSave(ctx, r.pool, r.schema, cmd)
		}
		return err
	}

	q := "INSERT INTO " + r.schema + ".product_bom_items(product_id,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot,updated_at) VALUES($1,$2,'material',0,$3,$4,$5,$6,COALESCE((SELECT purchase_price FROM " + r.schema + ".materials WHERE id=$2),0),now()) ON CONFLICT (product_id,material_id) WHERE component_type='material' DO UPDATE SET component_spec_g=excluded.component_spec_g, consume_unit=excluded.consume_unit, qty_per_unit=excluded.qty_per_unit, ratio_pct=excluded.ratio_pct, unit_cost_snapshot=excluded.unit_cost_snapshot, updated_at=now()"
	_, err = r.pool.Exec(ctx, q, cmd.ProductID, cmd.MaterialID, cmd.ComponentSpecG, cmd.ConsumeUnit, cmd.QtyPerUnit, cmd.RatioPct)
	if err == nil {
		auditBomItemSave(ctx, r.pool, r.schema, cmd)
	}
	return err
}

func (r Repository) DeleteItem(ctx context.Context, cmd bomapp.DeleteItemCommand) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureBomEditable(ctx, tx, r.schema, cmd.ProductID); err != nil {
		return err
	}
	var row struct {
		ID                 int64
		ProductID          int64
		MaterialID         int64
		ComponentType      string
		ComponentProductID int64
		ComponentSpecG     int64
		ConsumeUnit        string
		QtyPerUnit         float64
		RatioPct           float64
	}
	err = tx.QueryRow(ctx, "SELECT id, product_id, material_id, COALESCE(NULLIF(component_type,''),'material'), COALESCE(component_product_id,0), COALESCE(component_spec_g,0), COALESCE(NULLIF(consume_unit,''),'ratio_pct'), COALESCE(qty_per_unit,0)::float8, COALESCE(ratio_pct,0)::float8 FROM "+r.schema+".product_bom_items WHERE id=$1 AND product_id=$2 FOR UPDATE", cmd.ID, cmd.ProductID).
		Scan(&row.ID, &row.ProductID, &row.MaterialID, &row.ComponentType, &row.ComponentProductID, &row.ComponentSpecG, &row.ConsumeUnit, &row.QtyPerUnit, &row.RatioPct)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("bom item not found")
		}
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM "+r.schema+".product_bom_items WHERE id=$1 AND product_id=$2", cmd.ID, cmd.ProductID); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product_bom_item", &cmd.ProductID, "delete", postgresinfra.StrPtr("item_id"), postgresinfra.StrPtr(fmt.Sprintf("%d", row.ID)), nil, postgresinfra.AuditMeta{"product_id": row.ProductID, "material_id": row.MaterialID, "component_type": row.ComponentType, "component_product_id": row.ComponentProductID, "component_spec_g": row.ComponentSpecG, "consume_unit": row.ConsumeUnit, "qty_per_unit": row.QtyPerUnit, "ratio_pct": row.RatioPct}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) SaveBagSpecMapping(ctx context.Context, cmd bomapp.SaveBagSpecMappingCommand) error {
	return saveBagSpecMapping(ctx, r.pool, r.schema, cmd)
}

func (r Repository) DeleteBagSpecMapping(ctx context.Context, cmd bomapp.DeleteBagSpecMappingCommand) error {
	return deleteBagSpecMapping(ctx, r.pool, r.schema, cmd)
}

func (r Repository) ListVersions(ctx context.Context, productID int64) ([]bomapp.Version, error) {
	source, err := resolveEffectiveBomSource(ctx, r.pool, r.schema, productID)
	if err != nil {
		return nil, err
	}
	versionProductID := source.EffectiveProductID
	if versionProductID <= 0 {
		versionProductID = productID
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT v.id,v.product_id,v.version_no,v.status,COALESCE(v.yield_rate,0.8),
		       COALESCE((SELECT COUNT(*) FROM %s.bom_version_items i WHERE i.version_id=v.id),0),
		       COALESCE(v.note,''),to_char(v.created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.bom_versions v
		WHERE v.product_id=$1
		ORDER BY v.created_at DESC, v.id DESC
	`, r.schema, r.schema), versionProductID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.Version, 0)
	for rows.Next() {
		var v bomapp.Version
		if err := rows.Scan(&v.ID, &v.ProductID, &v.VersionNo, &v.Status, &v.YieldRate, &v.ItemCount, &v.Note, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r Repository) CreateVersion(ctx context.Context, cmd bomapp.CreateVersionCommand) (bomapp.Version, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.Version{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureBomEditable(ctx, tx, r.schema, cmd.ProductID); err != nil {
		return bomapp.Version{}, err
	}
	yieldRate := 1.0
	var next int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(COUNT(*),0)+1 FROM %s.bom_versions WHERE product_id=$1`, r.schema), cmd.ProductID).Scan(&next); err != nil {
		return bomapp.Version{}, err
	}
	versionNo := fmt.Sprintf("V%03d", next)
	var versionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.bom_versions(product_id,version_no,status,yield_rate,note,created_at)
		VALUES($1,$2,'draft',$3,$4,now())
		RETURNING id
	`, r.schema), cmd.ProductID, versionNo, yieldRate, strings.TrimSpace(cmd.Note)).Scan(&versionID); err != nil {
		return bomapp.Version{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.bom_version_items(version_id,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot)
		SELECT $1,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot
		FROM %s.product_bom_items
		WHERE product_id=$2
		ORDER BY id
	`, r.schema, r.schema), versionID, cmd.ProductID); err != nil {
		return bomapp.Version{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "bom_version", &versionID, "create", postgresinfra.StrPtr("version_no"), nil, postgresinfra.StrPtr(versionNo), postgresinfra.AuditMeta{"product_id": cmd.ProductID, "note": strings.TrimSpace(cmd.Note)}); err != nil {
		return bomapp.Version{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.Version{}, err
	}
	versions, err := r.ListVersions(ctx, cmd.ProductID)
	if err != nil {
		return bomapp.Version{}, err
	}
	for _, v := range versions {
		if v.ID == versionID {
			return v, nil
		}
	}
	return bomapp.Version{ID: versionID, ProductID: cmd.ProductID, VersionNo: versionNo, Status: "draft", YieldRate: yieldRate}, nil
}

func (r Repository) ActivateVersion(ctx context.Context, cmd bomapp.ActivateVersionCommand) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var productID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT product_id FROM %s.bom_versions WHERE id=$1 FOR UPDATE`, r.schema), cmd.VersionID).Scan(&productID); err != nil {
		return fmt.Errorf("bom version not found")
	}
	if err := ensureBomEditable(ctx, tx, r.schema, productID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.bom_versions SET status='disabled' WHERE product_id=$1 AND id<>$2`, r.schema), productID, cmd.VersionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.bom_versions SET status='active',activated_at=now() WHERE id=$1`, r.schema), cmd.VersionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_bom(product_id,yield_rate,status,updated_at)
		VALUES($1,$2,'active',now())
		ON CONFLICT (product_id) DO UPDATE SET yield_rate=excluded.yield_rate, status='active', updated_at=now()
	`, r.schema), productID, 1.0); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.product_bom_items WHERE product_id=$1`, r.schema), productID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_bom_items(product_id,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot,updated_at)
		SELECT $1,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot,now()
		FROM %s.bom_version_items
		WHERE version_id=$2
		ORDER BY id
	`, r.schema, r.schema), productID, cmd.VersionID); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product_bom", &productID, "activate_version", postgresinfra.StrPtr("version_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.VersionID)), postgresinfra.AuditMeta{"product_id": productID, "version_id": cmd.VersionID}); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "bom_version", &cmd.VersionID, "activate", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("active"), postgresinfra.AuditMeta{"product_id": productID, "version_id": cmd.VersionID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) DeriveOwned(ctx context.Context, cmd bomapp.DeriveOwnedCommand) (bomapp.Detail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.Detail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := deriveOwnedBomTx(ctx, tx, r.schema, cmd); err != nil {
		return bomapp.Detail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.Detail{}, err
	}
	return r.Detail(ctx, cmd.ProductID)
}

type bomItemRow struct {
	ID                   int64
	MaterialID           int64
	MaterialName         string
	ComponentType        string
	ComponentProductID   int64
	ComponentProductName string
	ComponentSpecG       int64
	ConsumeUnit          string
	QtyPerUnit           float64
	RatioPct             float64
	MaterialLossRate     float64
	UnitCostSnapshot     float64
}

type bomQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type bomSourceInfo struct {
	ProductID              int64
	ProductName            string
	RoastLevel             string
	BaseProductID          int64
	BomSourceType          string
	EffectiveProductID     int64
	EffectiveBomVersionID  int64
	SourceProductID        int64
	SourceProductCode      string
	SourceProductName      string
	SourceBomProductID     int64
	SourceBomVersionID     int64
	SourceBomVersionNo     string
	DerivedFromLabel       string
	CanEditBOM             bool
	ProductionBomID        int64
	ProductionBomCode      string
	ProductionBomName      string
	ProductionBomVersionID int64
	ProductionBomVersionNo string
	LatestBomVersionID     int64
	LatestBomVersionNo     string
	IsLatestBomVersion     bool
	ProductionBomGroupID   int64
	ProductionBomGroupName string
}

type bomSourceRow struct {
	SourceType                 string
	SourceProductID            int64
	SourceProductCodeSnapshot  string
	SourceProductNameSnapshot  string
	SourceBomProductID         int64
	SourceBomVersionID         int64
	SourceBomVersionNoSnapshot string
	DerivedFromProductID       int64
	DerivedFromBomVersionID    int64
}

type bomSummary struct {
	YieldRate float64
	Status    string
	ItemCount int
	UpdatedAt string
}

func resolveEffectiveBomSource(ctx context.Context, q bomQueryer, schema string, productID int64) (bomSourceInfo, error) {
	var info bomSourceInfo
	info.ProductID = productID
	info.EffectiveProductID = productID
	info.CanEditBOM = true
	if err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(name,''), COALESCE(roast_level,''), COALESCE(base_product_id,0)
		FROM %s.products
		WHERE id=$1 AND active=true
	`, schema), productID).Scan(&info.ProductName, &info.RoastLevel, &info.BaseProductID); err != nil {
		return bomSourceInfo{}, err
	}
	if binding, ok, err := productionBomBindingForProduct(ctx, q, schema, productID); err != nil {
		return bomSourceInfo{}, err
	} else if ok {
		info.BomSourceType = "owned"
		info.CanEditBOM = true
		info.EffectiveProductID = productID
		info.EffectiveBomVersionID = binding.BomVersionID
		info.ProductionBomID = binding.BomID
		info.ProductionBomCode = binding.BomCode
		info.ProductionBomName = binding.BomName
		info.ProductionBomVersionID = binding.BomVersionID
		info.ProductionBomVersionNo = binding.BomVersionNo
		info.LatestBomVersionID = binding.LatestBomVersionID
		info.LatestBomVersionNo = binding.LatestBomVersionNo
		info.IsLatestBomVersion = binding.IsLatestBomVersion
		info.ProductionBomGroupID = binding.ProductionBomGroupID
		info.ProductionBomGroupName = binding.ProductionBomGroup
		info.DerivedFromLabel = "默认生产 BOM"
		return info, nil
	}

	var source bomSourceRow
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(source_type,''),'owned'),
		       COALESCE(source_product_id,0),
		       COALESCE(source_product_code_snapshot,''),
		       COALESCE(source_product_name_snapshot,''),
		       COALESCE(source_bom_product_id,0),
		       COALESCE(source_bom_version_id,0),
		       COALESCE(source_bom_version_no_snapshot,''),
		       COALESCE(derived_from_product_id,0),
		       COALESCE(derived_from_bom_version_id,0)
		FROM %s.product_bom_sources
		WHERE product_id=$1
	`, schema), productID).Scan(&source.SourceType, &source.SourceProductID, &source.SourceProductCodeSnapshot, &source.SourceProductNameSnapshot, &source.SourceBomProductID, &source.SourceBomVersionID, &source.SourceBomVersionNoSnapshot, &source.DerivedFromProductID, &source.DerivedFromBomVersionID)
	if err != nil && err != pgx.ErrNoRows {
		return bomSourceInfo{}, err
	}
	hasExplicitSource := err != pgx.ErrNoRows
	hasOwn, err := hasOwnBomDefinition(ctx, q, schema, productID)
	if err != nil {
		return bomSourceInfo{}, err
	}

	sourceType := strings.TrimSpace(source.SourceType)
	if sourceType == "" {
		if info.BaseProductID > 0 && !hasOwn {
			sourceType = "inherit_current"
			source.SourceProductID = info.BaseProductID
		} else if hasOwn {
			sourceType = "owned"
		} else {
			sourceType = "missing"
		}
	} else if !hasExplicitSource && info.BaseProductID > 0 && !hasOwn {
		sourceType = "inherit_current"
		source.SourceProductID = info.BaseProductID
	}
	info.BomSourceType = sourceType

	switch sourceType {
	case "inherit_current", "inherit_version":
		info.CanEditBOM = false
		if source.SourceProductID <= 0 {
			source.SourceProductID = source.SourceBomProductID
		}
		if source.SourceProductID <= 0 {
			source.SourceProductID = info.BaseProductID
		}
		info.SourceProductID = source.SourceProductID
		info.SourceBomProductID = source.SourceProductID
		info.EffectiveProductID = source.SourceProductID
		info.SourceBomVersionID = source.SourceBomVersionID
		info.SourceBomVersionNo = source.SourceBomVersionNoSnapshot
		if sourceType == "inherit_current" || info.SourceBomVersionNo == "" {
			activeID, activeNo, err := activeBomVersionSnapshot(ctx, q, schema, info.EffectiveProductID)
			if err != nil {
				return bomSourceInfo{}, err
			}
			if sourceType == "inherit_current" {
				info.SourceBomVersionID = activeID
				info.SourceBomVersionNo = activeNo
			} else if info.SourceBomVersionNo == "" {
				info.SourceBomVersionNo = activeNo
			}
		}
		info.EffectiveBomVersionID = info.SourceBomVersionID
	case "derived_owned":
		info.CanEditBOM = true
		info.EffectiveProductID = productID
		info.SourceProductID = source.DerivedFromProductID
		if info.SourceProductID <= 0 {
			info.SourceProductID = source.SourceProductID
		}
		info.SourceBomProductID = source.SourceBomProductID
		if info.SourceBomProductID <= 0 {
			info.SourceBomProductID = info.SourceProductID
		}
		info.SourceBomVersionID = source.DerivedFromBomVersionID
		if info.SourceBomVersionID <= 0 {
			info.SourceBomVersionID = source.SourceBomVersionID
		}
		info.SourceBomVersionNo = source.SourceBomVersionNoSnapshot
		activeID, _, err := activeBomVersionSnapshot(ctx, q, schema, productID)
		if err != nil {
			return bomSourceInfo{}, err
		}
		info.EffectiveBomVersionID = activeID
	case "owned":
		info.CanEditBOM = true
		info.EffectiveProductID = productID
		activeID, _, err := activeBomVersionSnapshot(ctx, q, schema, productID)
		if err != nil {
			return bomSourceInfo{}, err
		}
		info.EffectiveBomVersionID = activeID
	default:
		info.BomSourceType = "missing"
		info.CanEditBOM = true
		info.EffectiveProductID = productID
	}

	if info.SourceProductID > 0 {
		info.SourceProductCode = strings.TrimSpace(source.SourceProductCodeSnapshot)
		if info.SourceProductCode == "" {
			info.SourceProductCode = skuCodeSnapshot(info.SourceProductID)
		}
		info.SourceProductName = strings.TrimSpace(source.SourceProductNameSnapshot)
		if info.SourceProductName == "" {
			_ = q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.products WHERE id=$1`, schema), info.SourceProductID).Scan(&info.SourceProductName)
		}
		if info.SourceBomVersionNo == "" {
			_, versionNo, err := activeBomVersionSnapshot(ctx, q, schema, info.SourceProductID)
			if err != nil {
				return bomSourceInfo{}, err
			}
			info.SourceBomVersionNo = versionNo
		}
	}
	if info.SourceBomVersionNo == "" {
		info.SourceBomVersionNo = "当前BOM"
	}
	info.DerivedFromLabel = buildBomSourceLabel(info)
	return info, nil
}

func hasOwnBomDefinition(ctx context.Context, q bomQueryer, schema string, productID int64) (bool, error) {
	var has bool
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(SELECT 1 FROM %s.product_bom WHERE product_id=$1)
		    OR EXISTS(SELECT 1 FROM %s.product_bom_items WHERE product_id=$1)
	`, schema, schema), productID).Scan(&has)
	return has, err
}

func activeBomVersionSnapshot(ctx context.Context, q bomQueryer, schema string, productID int64) (int64, string, error) {
	var id int64
	var versionNo string
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT id, COALESCE(version_no,'')
		FROM %s.bom_versions
		WHERE product_id=$1 AND status='active'
		ORDER BY activated_at DESC NULLS LAST, id DESC
		LIMIT 1
	`, schema), productID).Scan(&id, &versionNo)
	if err == pgx.ErrNoRows {
		return 0, "当前BOM", nil
	}
	if err != nil {
		return 0, "", err
	}
	if versionNo == "" {
		versionNo = "当前BOM"
	}
	return id, versionNo, nil
}

func loadBomSummaryForSource(ctx context.Context, q bomQueryer, schema string, source bomSourceInfo) (bomSummary, error) {
	if source.ProductionBomVersionID > 0 {
		var summary bomSummary
		err := q.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(v.yield_rate,0.8)::float8,
			       CASE WHEN pb.status='inactive' THEN 'inactive' ELSE 'active' END,
			       COALESCE((SELECT COUNT(*) FROM %s.production_bom_version_items i WHERE i.version_id=v.id),0),
			       COALESCE(to_char(COALESCE(v.published_at, v.created_at),'YYYY-MM-DD HH24:MI'),'-')
			FROM %s.production_bom_versions v
			JOIN %s.production_boms pb ON pb.id=v.bom_id
			WHERE v.id=$1
		`, schema, schema, schema), source.ProductionBomVersionID).Scan(&summary.YieldRate, &summary.Status, &summary.ItemCount, &summary.UpdatedAt)
		if err == nil {
			return summary, nil
		}
		if err != pgx.ErrNoRows {
			return bomSummary{}, err
		}
	}
	if source.BomSourceType == "inherit_version" && source.EffectiveBomVersionID > 0 {
		var summary bomSummary
		err := q.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(v.yield_rate,0.8)::float8,
			       COALESCE(NULLIF(v.status,''),'active'),
			       COALESCE((SELECT COUNT(*) FROM %s.bom_version_items i WHERE i.version_id=v.id),0),
			       COALESCE(to_char(v.created_at,'YYYY-MM-DD HH24:MI'),'-')
			FROM %s.bom_versions v
			WHERE v.id=$1
		`, schema, schema), source.EffectiveBomVersionID).Scan(&summary.YieldRate, &summary.Status, &summary.ItemCount, &summary.UpdatedAt)
		if err == nil {
			return summary, nil
		}
		if err != pgx.ErrNoRows {
			return bomSummary{}, err
		}
	}
	productID := source.EffectiveProductID
	if productID <= 0 {
		productID = source.ProductID
	}
	var summary bomSummary
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(b.yield_rate,0),0)::float8,
		       COALESCE(NULLIF(b.status,''), CASE WHEN b.product_id IS NULL THEN 'missing' ELSE 'active' END),
		       COALESCE((SELECT COUNT(*) FROM %[1]s.product_bom_items bi WHERE bi.product_id=$1),0),
		       COALESCE(to_char(b.updated_at,'YYYY-MM-DD HH24:MI'),'-')
		FROM (SELECT $1::bigint AS product_id) p
		LEFT JOIN %[1]s.product_bom b ON b.product_id=p.product_id
	`, schema), productID).Scan(&summary.YieldRate, &summary.Status, &summary.ItemCount, &summary.UpdatedAt)
	return summary, err
}

func applyBomSourceToListItem(item *bomapp.ListItem, source bomSourceInfo) {
	item.BomSourceType = source.BomSourceType
	item.EffectiveProductID = source.EffectiveProductID
	item.EffectiveBomVersionID = source.EffectiveBomVersionID
	item.SourceProductID = source.SourceProductID
	item.SourceProductCode = source.SourceProductCode
	item.SourceProductName = source.SourceProductName
	item.SourceBomVersionID = source.SourceBomVersionID
	item.SourceBomVersionNo = source.SourceBomVersionNo
	item.DerivedFromLabel = source.DerivedFromLabel
	item.CanEditBOM = source.CanEditBOM
	item.ProductionBomID = source.ProductionBomID
	item.ProductionBomCode = source.ProductionBomCode
	item.ProductionBomName = source.ProductionBomName
	item.ProductionBomVersionID = source.ProductionBomVersionID
	item.ProductionBomVersionNo = source.ProductionBomVersionNo
	item.LatestBomVersionID = source.LatestBomVersionID
	item.LatestBomVersionNo = source.LatestBomVersionNo
	item.IsLatestBomVersion = source.IsLatestBomVersion
	item.ProductionBomGroupID = source.ProductionBomGroupID
	item.ProductionBomGroupName = source.ProductionBomGroupName
}

func applyBomSourceToDetail(detail *bomapp.Detail, source bomSourceInfo) {
	detail.BomSourceType = source.BomSourceType
	detail.EffectiveProductID = source.EffectiveProductID
	detail.EffectiveBomVersionID = source.EffectiveBomVersionID
	detail.SourceProductID = source.SourceProductID
	detail.SourceProductCode = source.SourceProductCode
	detail.SourceProductName = source.SourceProductName
	detail.SourceBomVersionID = source.SourceBomVersionID
	detail.SourceBomVersionNo = source.SourceBomVersionNo
	detail.DerivedFromLabel = source.DerivedFromLabel
	detail.CanEditBOM = source.CanEditBOM
	detail.ProductionBomID = source.ProductionBomID
	detail.ProductionBomCode = source.ProductionBomCode
	detail.ProductionBomName = source.ProductionBomName
	detail.ProductionBomVersionID = source.ProductionBomVersionID
	detail.ProductionBomVersionNo = source.ProductionBomVersionNo
	detail.LatestBomVersionID = source.LatestBomVersionID
	detail.LatestBomVersionNo = source.LatestBomVersionNo
	detail.IsLatestBomVersion = source.IsLatestBomVersion
	detail.ProductionBomGroupID = source.ProductionBomGroupID
	detail.ProductionBomGroupName = source.ProductionBomGroupName
}

func buildBomSourceLabel(source bomSourceInfo) string {
	target := strings.TrimSpace(strings.TrimSpace(source.SourceProductCode) + " " + strings.TrimSpace(source.SourceProductName))
	version := strings.TrimSpace(source.SourceBomVersionNo)
	if version == "" {
		version = "当前BOM"
	}
	switch source.BomSourceType {
	case "inherit_current":
		return fmt.Sprintf("继承：%s / BOM %s", target, version)
	case "inherit_version":
		return fmt.Sprintf("锁定：%s / BOM %s", target, version)
	case "derived_owned":
		return fmt.Sprintf("自有 BOM，派生自：%s / BOM %s", target, version)
	case "owned":
		return "自有 BOM"
	default:
		return "缺 BOM"
	}
}

func skuCodeSnapshot(productID int64) string {
	if productID <= 0 {
		return ""
	}
	return fmt.Sprintf("SKU-%d", productID)
}

func ensureBomEditable(ctx context.Context, q bomQueryer, schema string, productID int64) error {
	source, err := resolveEffectiveBomSource(ctx, q, schema, productID)
	if err != nil {
		return err
	}
	if !source.CanEditBOM {
		return fmt.Errorf("inherited BOM is read-only; derive owned BOM first")
	}
	return nil
}

func listBomItems(ctx context.Context, db bomQueryer, schema string, productID int64) ([]bomItemRow, float64, error) {
	query := fmt.Sprintf(`
		SELECT bi.id,
		       bi.material_id,
		       COALESCE(m.name,''),
		       COALESCE(NULLIF(bi.component_type,''),'material'),
		       COALESCE(bi.component_product_id,0),
		       COALESCE(cp.name,''),
		       COALESCE(bi.component_spec_g,0),
		       COALESCE(NULLIF(bi.consume_unit,''),'ratio_pct'),
		       COALESCE(bi.qty_per_unit,0)::float8,
		       bi.ratio_pct,
		       0::float8 AS material_loss_rate,
		       COALESCE(bi.unit_cost_snapshot,0)::float8
		FROM %s.product_bom_items bi
		LEFT JOIN %s.materials m ON m.id=bi.material_id
		LEFT JOIN %s.products cp ON cp.id=bi.component_product_id
		WHERE bi.product_id=$1
		ORDER BY COALESCE(m.name, cp.name, ''), bi.id
	`, schema, schema, schema)
	rows, err := db.Query(ctx, query, productID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]bomItemRow, 0)
	total := 0.0
	for rows.Next() {
		var row bomItemRow
		if err := rows.Scan(&row.ID, &row.MaterialID, &row.MaterialName, &row.ComponentType, &row.ComponentProductID, &row.ComponentProductName, &row.ComponentSpecG, &row.ConsumeUnit, &row.QtyPerUnit, &row.RatioPct, &row.MaterialLossRate, &row.UnitCostSnapshot); err != nil {
			return nil, 0, err
		}
		if row.ComponentType == "material" && row.ConsumeUnit == "ratio_pct" {
			total += row.RatioPct
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func listBomVersionItems(ctx context.Context, q bomQueryer, schema string, versionID int64) ([]bomItemRow, float64, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT bi.id,
		       bi.material_id,
		       COALESCE(m.name,''),
		       COALESCE(NULLIF(bi.component_type,''),'material'),
		       COALESCE(bi.component_product_id,0),
		       COALESCE(cp.name,''),
		       COALESCE(bi.component_spec_g,0),
		       COALESCE(NULLIF(bi.consume_unit,''),'ratio_pct'),
		       COALESCE(bi.qty_per_unit,0)::float8,
		       bi.ratio_pct,
		       0::float8 AS material_loss_rate,
		       COALESCE(bi.unit_cost_snapshot,0)::float8
		FROM %s.bom_version_items bi
		LEFT JOIN %s.materials m ON m.id=bi.material_id
		LEFT JOIN %s.products cp ON cp.id=bi.component_product_id
		WHERE bi.version_id=$1
		ORDER BY COALESCE(m.name, cp.name, ''), bi.id
	`, schema, schema, schema), versionID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]bomItemRow, 0)
	total := 0.0
	for rows.Next() {
		var row bomItemRow
		if err := rows.Scan(&row.ID, &row.MaterialID, &row.MaterialName, &row.ComponentType, &row.ComponentProductID, &row.ComponentProductName, &row.ComponentSpecG, &row.ConsumeUnit, &row.QtyPerUnit, &row.RatioPct, &row.MaterialLossRate, &row.UnitCostSnapshot); err != nil {
			return nil, 0, err
		}
		if row.ComponentType == "material" && row.ConsumeUnit == "ratio_pct" {
			total += row.RatioPct
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func listProductionBomVersionItems(ctx context.Context, q bomQueryer, schema string, versionID int64) ([]bomItemRow, float64, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT bi.id,
		       bi.material_id,
		       COALESCE(m.name,''),
		       COALESCE(NULLIF(bi.component_type,''),'material'),
		       COALESCE(bi.component_product_id,0),
		       COALESCE(cp.name,''),
		       COALESCE(bi.component_spec_g,0),
		       COALESCE(NULLIF(bi.consume_unit,''),'ratio_pct'),
		       COALESCE(bi.qty_per_unit,0)::float8,
		       bi.ratio_pct,
		       COALESCE(bi.material_loss_rate,0)::float8,
		       COALESCE(bi.unit_cost_snapshot,0)::float8
		FROM %s.production_bom_version_items bi
		LEFT JOIN %s.materials m ON m.id=bi.material_id
		LEFT JOIN %s.products cp ON cp.id=bi.component_product_id
		WHERE bi.version_id=$1
		ORDER BY COALESCE(m.name, cp.name, ''), bi.id
	`, schema, schema, schema), versionID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]bomItemRow, 0)
	total := 0.0
	for rows.Next() {
		var row bomItemRow
		if err := rows.Scan(&row.ID, &row.MaterialID, &row.MaterialName, &row.ComponentType, &row.ComponentProductID, &row.ComponentProductName, &row.ComponentSpecG, &row.ConsumeUnit, &row.QtyPerUnit, &row.RatioPct, &row.MaterialLossRate, &row.UnitCostSnapshot); err != nil {
			return nil, 0, err
		}
		if row.ComponentType == "material" && row.ConsumeUnit == "ratio_pct" {
			total += row.RatioPct
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func listBomItemsForSource(ctx context.Context, q bomQueryer, schema string, source bomSourceInfo) ([]bomItemRow, float64, error) {
	if source.ProductionBomVersionID > 0 {
		return listProductionBomVersionItems(ctx, q, schema, source.ProductionBomVersionID)
	}
	if source.BomSourceType == "inherit_version" && source.EffectiveBomVersionID > 0 {
		return listBomVersionItems(ctx, q, schema, source.EffectiveBomVersionID)
	}
	productID := source.EffectiveProductID
	if productID <= 0 {
		productID = source.ProductID
	}
	return listBomItems(ctx, q, schema, productID)
}

func deriveOwnedBomTx(ctx context.Context, tx pgx.Tx, schema string, cmd bomapp.DeriveOwnedCommand) error {
	source, err := resolveEffectiveBomSource(ctx, tx, schema, cmd.ProductID)
	if err != nil {
		return err
	}
	if source.CanEditBOM && source.BomSourceType != "missing" {
		return nil
	}
	summary, err := loadBomSummaryForSource(ctx, tx, schema, source)
	if err != nil {
		return err
	}
	if summary.Status == "missing" && summary.ItemCount == 0 {
		return fmt.Errorf("source BOM not configured")
	}
	items, _, err := listBomItemsForSource(ctx, tx, schema, source)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.product_bom_items WHERE product_id=$1`, schema), cmd.ProductID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.product_bom WHERE product_id=$1`, schema), cmd.ProductID); err != nil {
		return err
	}
	status := strings.TrimSpace(summary.Status)
	if status == "" || status == "missing" {
		status = "active"
	}
	yieldRate := 1.0
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_bom(product_id,yield_rate,status,updated_at)
		VALUES($1,$2,$3,now())
		ON CONFLICT (product_id) DO UPDATE SET yield_rate=excluded.yield_rate, status=excluded.status, updated_at=now()
	`, schema), cmd.ProductID, yieldRate, status); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.product_bom_items(product_id,material_id,component_type,component_product_id,component_spec_g,consume_unit,qty_per_unit,ratio_pct,unit_cost_snapshot,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		`, schema), cmd.ProductID, item.MaterialID, item.ComponentType, item.ComponentProductID, item.ComponentSpecG, item.ConsumeUnit, item.QtyPerUnit, item.RatioPct, item.UnitCostSnapshot); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_bom_sources(
			product_id, source_type, source_product_id, source_product_code_snapshot, source_product_name_snapshot,
			source_bom_product_id, source_bom_version_id, source_bom_version_no_snapshot,
			derived_from_product_id, derived_from_bom_version_id, derived_at, derived_by, updated_at
		)
		VALUES($1,'derived_owned',$2,$3,$4,$5,$6,$7,$2,$6,now(),$8,now())
		ON CONFLICT (product_id) DO UPDATE SET
			source_type='derived_owned',
			source_product_id=excluded.source_product_id,
			source_product_code_snapshot=excluded.source_product_code_snapshot,
			source_product_name_snapshot=excluded.source_product_name_snapshot,
			source_bom_product_id=excluded.source_bom_product_id,
			source_bom_version_id=excluded.source_bom_version_id,
			source_bom_version_no_snapshot=excluded.source_bom_version_no_snapshot,
			derived_from_product_id=excluded.derived_from_product_id,
			derived_from_bom_version_id=excluded.derived_from_bom_version_id,
			derived_at=excluded.derived_at,
			derived_by=excluded.derived_by,
			updated_at=now()
	`, schema), cmd.ProductID, source.SourceProductID, source.SourceProductCode, source.SourceProductName, source.EffectiveProductID, source.SourceBomVersionID, source.SourceBomVersionNo, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, cmd.Actor, "product_bom", &cmd.ProductID, "derive_owned", postgresinfra.StrPtr("source_bom_version_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", source.SourceBomVersionID)), postgresinfra.AuditMeta{
		"source_product_id":     source.SourceProductID,
		"source_product_code":   source.SourceProductCode,
		"source_product_name":   source.SourceProductName,
		"source_bom_product_id": source.EffectiveProductID,
		"source_bom_version_id": source.SourceBomVersionID,
		"source_bom_version_no": source.SourceBomVersionNo,
		"target_product_id":     cmd.ProductID,
		"target_product_code":   skuCodeSnapshot(cmd.ProductID),
		"target_product_name":   source.ProductName,
		"copied_item_count":     len(items),
		"can_edit_bom":          true,
	})
}

func saveBagSpecMapping(ctx context.Context, pool *pgxpool.Pool, schema string, cmd bomapp.SaveBagSpecMappingCommand) error {
	if cmd.SpecG <= 0 {
		return fmt.Errorf("spec_g required")
	}
	if cmd.MaterialID <= 0 {
		return fmt.Errorf("material_id required")
	}

	q := fmt.Sprintf(`INSERT INTO %s.packaging_spec_material_map(spec_g, material_id, updated_at)
		VALUES($1,$2,now())
		ON CONFLICT (spec_g) DO UPDATE SET material_id=excluded.material_id, updated_at=now()`, schema)
	_, err := pool.Exec(ctx, q, cmd.SpecG, cmd.MaterialID)
	if err == nil {
		postgresinfra.AuditInsert(ctx, pool, schema, cmd.Actor, "packaging_spec_material_map", &cmd.SpecG, "save", postgresinfra.StrPtr("material_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.MaterialID)), postgresinfra.AuditMeta{"spec_g": cmd.SpecG, "material_id": cmd.MaterialID})
	}
	return err
}

func deleteBagSpecMapping(ctx context.Context, pool *pgxpool.Pool, schema string, cmd bomapp.DeleteBagSpecMappingCommand) error {
	if cmd.SpecG <= 0 {
		return fmt.Errorf("spec_g required")
	}
	_, err := pool.Exec(ctx, "DELETE FROM "+schema+".packaging_spec_material_map WHERE spec_g=$1", cmd.SpecG)
	if err == nil {
		postgresinfra.AuditInsert(ctx, pool, schema, cmd.Actor, "packaging_spec_material_map", &cmd.SpecG, "delete", postgresinfra.StrPtr("spec_g"), postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.SpecG)), nil, postgresinfra.AuditMeta{"spec_g": cmd.SpecG})
	}
	return err
}

func auditBomItemSave(ctx context.Context, pool *pgxpool.Pool, schema string, cmd bomapp.SaveItemCommand) {
	componentID := cmd.MaterialID
	if cmd.ComponentType == "finished_product" {
		componentID = cmd.ComponentProductID
	}
	newValue := fmt.Sprintf("%s:%d:%s", cmd.ComponentType, componentID, cmd.ConsumeUnit)
	postgresinfra.AuditInsert(ctx, pool, schema, cmd.Actor, "product_bom_item", &cmd.ProductID, "save", postgresinfra.StrPtr("component"), nil, postgresinfra.StrPtr(newValue), postgresinfra.AuditMeta{
		"product_id":           cmd.ProductID,
		"material_id":          cmd.MaterialID,
		"component_type":       cmd.ComponentType,
		"component_product_id": cmd.ComponentProductID,
		"component_spec_g":     cmd.ComponentSpecG,
		"consume_unit":         cmd.ConsumeUnit,
		"qty_per_unit":         cmd.QtyPerUnit,
		"ratio_pct":            cmd.RatioPct,
	})
}

func bomItemsToApp(rows []bomItemRow) []bomapp.Item {
	out := make([]bomapp.Item, 0, len(rows))
	for _, row := range rows {
		out = append(out, bomapp.Item{
			ID:                   row.ID,
			MaterialID:           row.MaterialID,
			MaterialName:         row.MaterialName,
			ComponentType:        row.ComponentType,
			ComponentProductID:   row.ComponentProductID,
			ComponentProductName: row.ComponentProductName,
			ComponentSpecG:       row.ComponentSpecG,
			ConsumeUnit:          row.ConsumeUnit,
			QtyPerUnit:           row.QtyPerUnit,
			RatioPct:             row.RatioPct,
			MaterialLossRate:     row.MaterialLossRate,
		})
	}
	return out
}

func bagSpecMappingsToApp(rows []bomdomain.BagSpecMapping) []bomapp.BagSpecMapping {
	out := make([]bomapp.BagSpecMapping, 0, len(rows))
	for _, row := range rows {
		out = append(out, bomapp.BagSpecMapping{SpecG: row.SpecG, MaterialID: row.MaterialID, MaterialName: row.MaterialName})
	}
	return out
}

func bomOptionsToApp(opts []postgresinfra.Option) []bomapp.Option {
	out := make([]bomapp.Option, 0, len(opts))
	for _, opt := range opts {
		out = append(out, bomapp.Option{ID: opt.ID, Name: opt.Name})
	}
	return out
}

func resolveBomYieldRate(_ string, _ float64) float64 {
	return 1
}

func (r Repository) SetBomSource(ctx context.Context, cmd bomapp.SetBomSourceCommand) (bomapp.Detail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.Detail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Validate the version exists and capture snapshots for inherit_version
	var bomSourceProductID int64
	var sourceProductName string
	var sourceVersionID int64
	var sourceVersionNo string
	var sourceProductCode string
	if cmd.SourceType == "owned" {
		// Unlock: remove the source restriction, go back to owned
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			DELETE FROM %s.product_bom_sources
			WHERE product_id=$1
		`, r.schema), cmd.ProductID); err != nil {
			return bomapp.Detail{}, fmt.Errorf("remove bom source: %w", err)
		}
		if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product_bom", &cmd.ProductID,
			"unlock_bom_source", postgresinfra.StrPtr("source_type"), nil,
			postgresinfra.StrPtr("owned"), postgresinfra.AuditMeta{
				"target_product_id": cmd.ProductID,
			}); err != nil {
			return bomapp.Detail{}, fmt.Errorf("audit unlock_bom_source: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return bomapp.Detail{}, err
		}
		return r.Detail(ctx, cmd.ProductID)
	}
	if cmd.SourceType == "inherit_version" {
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT bv.product_id, COALESCE(p.name,''), bv.id, COALESCE(bv.version_no,''), COALESCE(p.code,'')
			FROM %s.bom_versions bv
			JOIN %s.products p ON p.id=bv.product_id
			WHERE bv.id=$1 AND bv.status='active'
		`, r.schema, r.schema), cmd.SourceBomVersionID).Scan(&bomSourceProductID, &sourceProductName, &sourceVersionID, &sourceVersionNo, &sourceProductCode)
		if err != nil {
			return bomapp.Detail{}, fmt.Errorf("bom version not found: %w", err)
		}
	}

	// Read current effective source to capture source product info
	currentSource, err := resolveEffectiveBomSource(ctx, tx, r.schema, cmd.ProductID)
	if err != nil {
		return bomapp.Detail{}, err
	}
	srcProductID := currentSource.SourceProductID
	if srcProductID <= 0 {
		srcProductID = currentSource.EffectiveProductID
	}
	srcProductName := currentSource.SourceProductName
	srcProductCode := currentSource.SourceProductCode
	srcBomProductID := currentSource.EffectiveProductID
	if srcBomProductID <= 0 {
		srcBomProductID = currentSource.SourceBomProductID
	}

	// For inherit_current, set version to 0 (follow current active version)
	versionID := cmd.SourceBomVersionID
	versionNo := sourceVersionNo
	if cmd.SourceType == "inherit_current" {
		versionID = 0
		versionNo = ""
	}

	// Upsert into product_bom_sources
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_bom_sources(
			product_id, source_type, source_product_id, source_product_code_snapshot, source_product_name_snapshot,
			source_bom_product_id, source_bom_version_id, source_bom_version_no_snapshot,
			derived_from_product_id, derived_from_bom_version_id,
			updated_at
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,0,0,now())
		ON CONFLICT (product_id) DO UPDATE SET
			source_type=excluded.source_type,
			source_product_id=excluded.source_product_id,
			source_product_code_snapshot=excluded.source_product_code_snapshot,
			source_product_name_snapshot=excluded.source_product_name_snapshot,
			source_bom_product_id=excluded.source_bom_product_id,
			source_bom_version_id=excluded.source_bom_version_id,
			source_bom_version_no_snapshot=excluded.source_bom_version_no_snapshot,
			updated_at=now()
	`, r.schema), cmd.ProductID, cmd.SourceType, srcProductID, srcProductCode, srcProductName, srcBomProductID, versionID, versionNo); err != nil {
		return bomapp.Detail{}, fmt.Errorf("write bom source: %w", err)
	}

	// Audit log
	auditMeta := postgresinfra.AuditMeta{
		"bom_source_product_id":     srcProductID,
		"bom_source_product_code":   srcProductCode,
		"bom_source_product_name":   srcProductName,
		"bom_source_bom_product_id": srcBomProductID,
		"bom_source_bom_version_id": versionID,
		"bom_source_bom_version_no": versionNo,
		"target_product_id":         cmd.ProductID,
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product_bom", &cmd.ProductID,
		"set_bom_source", postgresinfra.StrPtr("source_type"), nil,
		postgresinfra.StrPtr(cmd.SourceType), auditMeta); err != nil {
		return bomapp.Detail{}, fmt.Errorf("audit set_bom_source: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return bomapp.Detail{}, err
	}
	return r.Detail(ctx, cmd.ProductID)
}

func productionBomBindingForProduct(ctx context.Context, q bomQueryer, schema string, productID int64) (bomapp.ProductProductionBomBinding, bool, error) {
	var row bomapp.ProductProductionBomBinding
	err := q.QueryRow(ctx, fmt.Sprintf(`
		WITH bindings AS (
			SELECT output_id AS product_id,bom_id,bom_version_id,0 AS source_priority
			FROM %[1]s.production_bom_output_bindings
			WHERE output_type='product' AND output_id=$1 AND is_default=true
			UNION ALL
			SELECT product_id,bom_id,bom_version_id,1 AS source_priority
			FROM %[1]s.product_production_bom_bindings legacy_binding
			WHERE product_id=$1
			  AND NOT EXISTS (
				SELECT 1 FROM %[1]s.production_bom_output_bindings default_binding
				WHERE default_binding.output_type='product'
				  AND default_binding.output_id=$1
				  AND default_binding.is_default=true
			  )
		)
		SELECT b.product_id,
		       pb.id,
		       COALESCE(pb.code,''),
		       COALESCE(pb.name,''),
		       v.id,
		       COALESCE(v.version_no,''),
		       COALESCE(latest.id,0),
		       COALESCE(latest.version_no,''),
		       v.id=COALESCE(latest.id,0),
		       COALESCE(g.id,0),
		       COALESCE(g.name,'')
		FROM bindings b
		JOIN %[1]s.production_boms pb ON pb.id=b.bom_id
		JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id
		LEFT JOIN %[1]s.production_bom_groups g ON g.id=pb.group_id
		LEFT JOIN LATERAL (
			SELECT id, version_no
			FROM %[1]s.production_bom_versions lv
			WHERE lv.bom_id=pb.id AND lv.status='published'
			ORDER BY lv.published_at DESC NULLS LAST, lv.id DESC
			LIMIT 1
		) latest ON true
		WHERE b.product_id=$1
		ORDER BY b.source_priority
		LIMIT 1
	`, schema), productID).Scan(
		&row.ProductID,
		&row.BomID,
		&row.BomCode,
		&row.BomName,
		&row.BomVersionID,
		&row.BomVersionNo,
		&row.LatestBomVersionID,
		&row.LatestBomVersionNo,
		&row.IsLatestBomVersion,
		&row.ProductionBomGroupID,
		&row.ProductionBomGroup,
	)
	if err == pgx.ErrNoRows {
		return bomapp.ProductProductionBomBinding{}, false, nil
	}
	if err != nil {
		return bomapp.ProductProductionBomBinding{}, false, err
	}
	return row, true, nil
}

func (r Repository) ListProductionBomGroups(ctx context.Context, _ bool) ([]bomapp.ProductionBomGroup, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, name, sort_order, active
		FROM %s.production_bom_groups
		WHERE active=true
		  AND name NOT IN ('默认分组','默认配方组')
		ORDER BY sort_order, name, id
	`, r.schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.ProductionBomGroup, 0)
	for rows.Next() {
		var row bomapp.ProductionBomGroup
		if err := rows.Scan(&row.ID, &row.Name, &row.SortOrder, &row.Active); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	categoryRows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, group_id, name, sort_order
		FROM %s.production_bom_group_categories
		ORDER BY group_id, sort_order, name, id
	`, r.schema))
	if err != nil {
		return nil, err
	}
	defer categoryRows.Close()
	byGroup := map[int64][]bomapp.ProductionBomGroupCategory{}
	for categoryRows.Next() {
		var row bomapp.ProductionBomGroupCategory
		if err := categoryRows.Scan(&row.ID, &row.GroupID, &row.Name, &row.SortOrder); err != nil {
			return nil, err
		}
		byGroup[row.GroupID] = append(byGroup[row.GroupID], row)
	}
	if err := categoryRows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Categories = byGroup[out[i].ID]
	}
	return out, nil
}

func (r Repository) CreateProductionBomGroup(ctx context.Context, cmd bomapp.CreateProductionBomGroupCommand) (bomapp.ProductionBomGroup, error) {
	return bomapp.ProductionBomGroup{}, ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_groups(name, sort_order, active, created_by, updated_by)
		VALUES($1,$2,true,$3,$3)
		RETURNING id
	`, r.schema), strings.TrimSpace(cmd.Name), cmd.SortOrder, strings.TrimSpace(cmd.Actor)).Scan(&id); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group", &id, "create", postgresinfra.StrPtr("name"), nil, postgresinfra.StrPtr(strings.TrimSpace(cmd.Name)), postgresinfra.AuditMeta{"name": strings.TrimSpace(cmd.Name), "sort_order": cmd.SortOrder}); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	return bomapp.ProductionBomGroup{ID: id, Name: strings.TrimSpace(cmd.Name), SortOrder: cmd.SortOrder, Active: true}, nil
}

func (r Repository) UpdateProductionBomGroup(ctx context.Context, cmd bomapp.UpdateProductionBomGroupCommand) (bomapp.ProductionBomGroup, error) {
	return bomapp.ProductionBomGroup{}, ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_groups
		SET name=$2, sort_order=$3, updated_at=now(), updated_by=$4
		WHERE id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.Name), cmd.SortOrder, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group", &cmd.ID, "update", postgresinfra.StrPtr("name"), nil, postgresinfra.StrPtr(strings.TrimSpace(cmd.Name)), postgresinfra.AuditMeta{"group_id": cmd.ID, "name": strings.TrimSpace(cmd.Name), "sort_order": cmd.SortOrder}); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	var row bomapp.ProductionBomGroup
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT id, name, sort_order, active FROM %s.production_bom_groups WHERE id=$1`, r.schema), cmd.ID).Scan(&row.ID, &row.Name, &row.SortOrder, &row.Active); err != nil {
		return bomapp.ProductionBomGroup{}, err
	}
	return row, nil
}

func (r Repository) DeleteProductionBomGroup(ctx context.Context, cmd bomapp.DeleteProductionBomGroupCommand) error {
	return ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var existingID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.production_bom_groups WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&existingID); err != nil {
		return err
	}
	if existingID <= 0 {
		return pgx.ErrNoRows
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_boms
		SET group_id=0,
		    group_category_id=0,
		    updated_at=now(), updated_by=$2
		WHERE group_id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_bom_group_categories WHERE group_id=$1`, r.schema), cmd.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_bom_groups WHERE id=$1`, r.schema), cmd.ID); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group", &cmd.ID, "delete_production_bom_group", postgresinfra.StrPtr("group_id"), postgresinfra.StrPtr(fmt.Sprint(cmd.ID)), nil, postgresinfra.AuditMeta{"group_id": cmd.ID, "moved_to": "unclassified"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) MoveProductionBomGroup(ctx context.Context, cmd bomapp.MoveProductionBomGroupCommand) error {
	return ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_groups
		SET sort_order=$2, updated_at=now(), updated_by=$3
		WHERE id=$1
	`, r.schema), cmd.ID, cmd.SortOrder, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group", &cmd.ID, "move_production_bom_group", postgresinfra.StrPtr("sort_order"), nil, postgresinfra.StrPtr(fmt.Sprint(cmd.SortOrder)), postgresinfra.AuditMeta{"group_id": cmd.ID, "sort_order": cmd.SortOrder}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) CreateProductionBomGroupCategory(ctx context.Context, cmd bomapp.CreateProductionBomGroupCategoryCommand) (bomapp.ProductionBomGroupCategory, error) {
	return bomapp.ProductionBomGroupCategory{}, ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	groupID, err := ensureProductionBomGroupTx(ctx, tx, r.schema, cmd.GroupID)
	if err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	if groupID <= 0 {
		return bomapp.ProductionBomGroupCategory{}, fmt.Errorf("group_id required")
	}
	var id int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_group_categories(group_id, name, sort_order, created_by, updated_by)
		VALUES($1,$2,$3,$4,$4)
		RETURNING id
	`, r.schema), groupID, strings.TrimSpace(cmd.Name), cmd.SortOrder, strings.TrimSpace(cmd.Actor)).Scan(&id); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group_category", &id, "create_production_bom_group_category", postgresinfra.StrPtr("name"), nil, postgresinfra.StrPtr(strings.TrimSpace(cmd.Name)), postgresinfra.AuditMeta{"group_id": groupID, "category_id": id, "sort_order": cmd.SortOrder}); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	return bomapp.ProductionBomGroupCategory{ID: id, GroupID: groupID, Name: strings.TrimSpace(cmd.Name), SortOrder: cmd.SortOrder}, nil
}

func (r Repository) UpdateProductionBomGroupCategory(ctx context.Context, cmd bomapp.UpdateProductionBomGroupCategoryCommand) (bomapp.ProductionBomGroupCategory, error) {
	return bomapp.ProductionBomGroupCategory{}, ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_group_categories
		SET name=$2, sort_order=$3, updated_at=now(), updated_by=$4
		WHERE id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.Name), cmd.SortOrder, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group_category", &cmd.ID, "update_production_bom_group_category", postgresinfra.StrPtr("name"), nil, postgresinfra.StrPtr(strings.TrimSpace(cmd.Name)), postgresinfra.AuditMeta{"category_id": cmd.ID, "sort_order": cmd.SortOrder}); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	var row bomapp.ProductionBomGroupCategory
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT id, group_id, name, sort_order FROM %s.production_bom_group_categories WHERE id=$1`, r.schema), cmd.ID).Scan(&row.ID, &row.GroupID, &row.Name, &row.SortOrder); err != nil {
		return bomapp.ProductionBomGroupCategory{}, err
	}
	return row, nil
}

func (r Repository) DeleteProductionBomGroupCategory(ctx context.Context, cmd bomapp.DeleteProductionBomGroupCategoryCommand) error {
	return ErrLegacyProductionBomGroupsReadonly
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var groupID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT group_id FROM %s.production_bom_group_categories WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_boms
		SET group_category_id=0, updated_at=now(), updated_by=$2
		WHERE group_category_id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_bom_group_categories WHERE id=$1`, r.schema), cmd.ID); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_group_category", &cmd.ID, "delete_production_bom_group_category", postgresinfra.StrPtr("category_id"), postgresinfra.StrPtr(fmt.Sprint(cmd.ID)), nil, postgresinfra.AuditMeta{"group_id": groupID, "category_id": cmd.ID, "moved_to": "group_unclassified"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) ListProductionBoms(ctx context.Context) ([]bomapp.ProductionBomSummary, error) {
	return r.ListProductionBomsFiltered(ctx, bomapp.ProductionBomFilter{})
}

// ListProductionBomPublishedSpecs returns the usable specification identities
// from each active product BOM's latest published version. The creator uses
// these identities when a product is selected as a recipe component.
func (r Repository) ListProductionBomPublishedSpecs(ctx context.Context, productID int64) ([]bomapp.ProductionBomPublishedSpec, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT pb.id, pb.name, version.id, variant.bom_spec_id, variant.id,
		       spec.spec_key, COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name,''),
		       variant.inventory_unit, variant.is_default,variant.logistics_weight_g::float8
		FROM %[1]s.production_boms pb
		JOIN %[1]s.products product ON product.id=pb.output_product_id AND COALESCE(product.active,true)=true
		JOIN LATERAL (
			SELECT id
			FROM %[1]s.production_bom_versions
			WHERE bom_id=pb.id AND status='published'
			ORDER BY published_at DESC NULLS LAST, created_at DESC, id DESC
			LIMIT 1
		) version ON true
		JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=version.id
		JOIN %[1]s.production_bom_specs spec ON spec.id=variant.bom_spec_id AND spec.bom_id=pb.id
		WHERE pb.output_type='product'
		  AND pb.output_product_id=$1
		  AND COALESCE(NULLIF(pb.status,''),'active')='active'
		ORDER BY pb.id, variant.sort_order, variant.id
	`, r.schema), productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.ProductionBomPublishedSpec, 0)
	for rows.Next() {
		var row bomapp.ProductionBomPublishedSpec
		if err := rows.Scan(&row.BomID, &row.BomName, &row.VersionID, &row.BomSpecID, &row.BomVariantID, &row.SpecKey, &row.Name, &row.InventoryUnit, &row.IsDefault, &row.LogisticsWeightG); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) ListProductionBomsFiltered(ctx context.Context, filter bomapp.ProductionBomFilter) ([]bomapp.ProductionBomSummary, error) {
	if err := repairLegacyProductionBomBindings(ctx, r.pool, r.schema); err != nil {
		return nil, err
	}
	where := []string{"1=1"}
	args := []any{}
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if filter.OwnerCustomerID != nil {
		where = append(where, "ownership.customer_id="+addArg(*filter.OwnerCustomerID))
	}
	outputType := strings.ToLower(strings.TrimSpace(filter.OutputType))
	if outputType != "" {
		where = append(where, "pb.output_type="+addArg(outputType))
	}
	if filter.OutputID > 0 {
		where = append(where, "CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END="+addArg(filter.OutputID))
	}
	componentType := strings.ToLower(strings.TrimSpace(filter.ComponentType))
	if componentType == "finished_product" {
		componentType = "product"
	}
	if componentType != "" || filter.ComponentID > 0 {
		componentWhere := []string{"i.version_id IN (SELECT id FROM " + r.schema + ".production_bom_versions WHERE bom_id=pb.id AND status IN ('draft','published'))"}
		if componentType != "" {
			componentWhere = append(componentWhere, "CASE WHEN i.component_type IN ('product','finished_product') THEN 'product' ELSE 'material' END="+addArg(componentType))
		}
		if filter.ComponentID > 0 {
			componentWhere = append(componentWhere, "CASE WHEN i.component_type IN ('product','finished_product') THEN i.component_product_id ELSE i.material_id END="+addArg(filter.ComponentID))
		}
		where = append(where, "EXISTS(SELECT 1 FROM "+r.schema+".production_bom_version_items i WHERE "+strings.Join(componentWhere, " AND ")+")")
	}
	rows, err := r.pool.Query(ctx, productionBomSummarySQL(r.schema, strings.Join(where, " AND "))+" ORDER BY COALESCE(bga.sort_order,100), pb.name, pb.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProductionBomSummaries(rows)
}

func (r Repository) GetProductionBomDetail(ctx context.Context, id int64, versionID int64) (bomapp.ProductionBomDetail, error) {
	rows, err := r.pool.Query(ctx, productionBomSummarySQL(r.schema, "pb.id=$1"), id)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	summaries, err := scanProductionBomSummaries(rows)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if len(summaries) == 0 {
		return bomapp.ProductionBomDetail{}, pgx.ErrNoRows
	}
	versions, err := r.listProductionBomVersions(ctx, id)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	detailVersionID := int64(0)
	if versionID > 0 {
		for _, version := range versions {
			if version.ID == versionID {
				detailVersionID = version.ID
				break
			}
		}
	}
	if detailVersionID <= 0 {
		detailVersionID = summaries[0].LatestVersionID
		for _, version := range versions {
			if version.Status == "draft" {
				detailVersionID = version.ID
				break
			}
		}
	}
	items := []bomapp.Item{}
	variants := []bomapp.ProductionBomVersionVariant{}
	selectedVersion := bomapp.ProductionBomVersion{}
	if detailVersionID > 0 {
		for _, version := range versions {
			if version.ID == detailVersionID {
				selectedVersion = version
				break
			}
		}
		itemRows, _, err := listProductionBomVersionItems(ctx, r.pool, r.schema, detailVersionID)
		if err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		items = bomItemsToApp(itemRows)
		variants, err = r.listProductionBomVersionVariants(ctx, detailVersionID)
		if err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		if len(variants) > 0 {
			items = []bomapp.Item{}
		}
	}
	summary := summaries[0]
	if selectedVersion.ID > 0 {
		summary.LatestVersionID = selectedVersion.ID
		summary.LatestVersionNo = selectedVersion.VersionNo
		summary.LatestVersionStatus = selectedVersion.Status
		summary.ProcessRouteID = selectedVersion.ProcessRouteID
		summary.ProcessRouteName = selectedVersion.ProcessRouteName
		summary.IsLatestUsable = selectedVersion.IsLatestUsable
		summary.ExpectedYieldRate = selectedVersion.ExpectedYieldRate
		summary.ExpectedLossRate = selectedVersion.ExpectedLossRate
	}
	referencedProducts, err := r.listProductionBomReferencedProducts(ctx, id)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	usedByBoms, err := r.listProductionBomComponentUsedByBoms(ctx, summary.OutputProductID)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	return bomapp.ProductionBomDetail{ProductionBomSummary: summary, Versions: versions, Items: items, Variants: variants, ReferencedProducts: referencedProducts, UsedByBoms: usedByBoms}, nil
}

func (r Repository) ListProductionBomUsageByProduct(ctx context.Context, productID int64) ([]bomapp.ProductionBomUsedByBom, error) {
	return r.listProductionBomUsageByProduct(ctx, productID)
}

func (r Repository) CreateProductionBom(ctx context.Context, cmd bomapp.CreateProductionBomCommand) (bomapp.ProductionBomSummary, error) {
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if strings.EqualFold(strings.TrimSpace(cmd.OutputType), "material") {
		var isSemi bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(is_semi_finished,false) FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL`, r.schema), cmd.OutputMaterialID).Scan(&isSemi); err != nil {
			if err == pgx.ErrNoRows {
				return bomapp.ProductionBomSummary{}, fmt.Errorf("产出物料不存在或已失效")
			}
			return bomapp.ProductionBomSummary{}, err
		}
		if !isSemi {
			return bomapp.ProductionBomSummary{}, fmt.Errorf("外购物料不能创建物料产出 BOM；请先将取得方式改为自制")
		}
	}
	if cmd.OutputType == "product" && cmd.SpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup && cmd.SpecTemplateVersionID > 0 {
		mainInput, normalizeErr := bomapp.NormalizeProductionBomMainInputComponent(cmd.MainInputComponent, cmd.MainInputMaterialID)
		if normalizeErr != nil {
			return bomapp.ProductionBomSummary{}, normalizeErr
		}
		cmd.MainInputComponent = mainInput
		cmd.MainInputMaterialID = mainInput.MaterialID
		if err := validateSpecTemplateProductOwnerTx(ctx, tx, r.schema, cmd.SpecTemplateVersionID, cmd.OutputProductID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		if err := requireProductBOMSpecTemplateWithComponentTx(ctx, tx, r.schema, cmd.SpecTemplateVersionID, mainInput); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	} else if cmd.OutputType != "product" && (cmd.SpecTemplateVersionID > 0 || cmd.MainInputMaterialID > 0) {
		return bomapp.ProductionBomSummary{}, fmt.Errorf("specification template requires product output")
	}
	if cmd.ProcessRouteOverrideID > 0 {
		var routeStatus string
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.process_routes WHERE id=$1 FOR SHARE`, r.schema), cmd.ProcessRouteOverrideID).Scan(&routeStatus); err != nil || routeStatus != "active" {
			return bomapp.ProductionBomSummary{}, fmt.Errorf("请选择有效工艺路线")
		}
	}
	groupID := cmd.GroupID
	groupCategoryID := cmd.GroupCategoryID
	tempCode := fmt.Sprintf("PENDING-%d", time.Now().UnixNano())
	var bomID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_boms(code, name, output_type, specification_mode, output_product_id, output_material_id, status, created_by, updated_by)
		VALUES($1,$2,$3,$4,$5,$6,'active',$7,$7)
		RETURNING id
	`, r.schema), tempCode, strings.TrimSpace(cmd.Name), cmd.OutputType, cmd.SpecificationMode, cmd.OutputProductID, cmd.OutputMaterialID, strings.TrimSpace(cmd.Actor)).Scan(&bomID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	code := fmt.Sprintf("BOM-%06d", bomID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_boms SET code=$1 WHERE id=$2`, r.schema), code, bomID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	yieldRate := 1.0
	var versionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_versions(bom_id, version_no, status, yield_rate, output_qty, output_unit, note, source_spec_template_version_id, main_input_material_id, main_input_component_type, main_input_product_id, main_input_bom_spec_id, created_at, created_by)
		VALUES($1,'V001','draft',$2,$3,$4,'初始版本',$5,$6,$7,$8,$9,now(),$10)
		RETURNING id
	`, r.schema), bomID, yieldRate, cmd.OutputQty, strings.TrimSpace(cmd.OutputUnit), cmd.SpecTemplateVersionID, cmd.MainInputMaterialID, cmd.MainInputComponent.ComponentType, cmd.MainInputComponent.ComponentProductID, cmd.MainInputComponent.ComponentBomSpecID, strings.TrimSpace(cmd.Actor)).Scan(&versionID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if cmd.SpecTemplateVersionID > 0 {
		if err := copySelectedSpecTemplateToProductionBomTx(ctx, tx, r.schema, bomID, versionID, cmd.SpecTemplateVersionID, cmd.MainInputComponent, cmd.ProcessRouteOverrideID, cmd.Actor, cmd.SelectedSpecKeys, cmd.DefaultSpecKey); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		if cmd.SelectedSpecKeys != nil {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET template_spec_selection_explicit=true WHERE id=$1`, r.schema), versionID); err != nil {
				return bomapp.ProductionBomSummary{}, err
			}
		}
	} else if cmd.OutputType == "product" {
		if err := validateProductionBomDraftVariantUnitsTx(ctx, tx, r.schema, cmd.Variants); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		if err := saveProductionBomDraftVariantsTx(ctx, tx, r.schema, bomID, versionID, cmd.Variants, cmd.Actor); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	}
	if cmd.OutputType == "product" {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.production_bom_versions version
			SET output_unit=variant.inventory_unit,
			    material_loss_rate=variant.material_loss_rate,
			    process_route_id=variant.process_route_id
			FROM %s.production_bom_version_variants variant
			WHERE version.id=$1 AND variant.version_id=version.id AND variant.is_default=true
		`, r.schema, r.schema), versionID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom", &bomID, "create", postgresinfra.StrPtr("code"), nil, postgresinfra.StrPtr(code), postgresinfra.AuditMeta{"bom_id": bomID, "bom_version_id": versionID, "name": strings.TrimSpace(cmd.Name), "output_type": cmd.OutputType, "specification_mode": cmd.SpecificationMode, "output_id": cmd.OutputID, "output_product_id": cmd.OutputProductID, "output_material_id": cmd.OutputMaterialID, "output_qty": cmd.OutputQty, "output_unit": strings.TrimSpace(cmd.OutputUnit), "group_id": groupID, "group_category_id": groupCategoryID, "spec_template_version_id": cmd.SpecTemplateVersionID, "selected_spec_keys": cmd.SelectedSpecKeys, "default_spec_key": cmd.DefaultSpecKey, "main_input_material_id": cmd.MainInputMaterialID, "process_route_override_id": cmd.ProcessRouteOverrideID, "process_route_source": cmd.ProcessRouteSource, "process_route_node_id": cmd.ProcessRouteNodeID, "variant_count": len(cmd.Variants)}); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if err := saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, r.schema, strings.TrimSpace(cmd.Actor), bomID, groupID, groupCategoryID, cmd.OwnerCustomerID, cmd.CustomerCatalogNodeID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if inheritedTx {
		return bomapp.ProductionBomSummary{ID: bomID, Code: code, Name: strings.TrimSpace(cmd.Name), OutputType: cmd.OutputType, SpecificationMode: cmd.SpecificationMode, OutputID: cmd.OutputID, OutputProductID: cmd.OutputProductID, OutputMaterialID: cmd.OutputMaterialID, LatestVersionID: versionID, LatestVersionNo: "V001", LatestVersionStatus: "draft", Status: "active"}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	return r.productionBomSummaryByID(ctx, bomID)
}

func (r Repository) UpdateProductionBom(ctx context.Context, cmd bomapp.UpdateProductionBomCommand) (bomapp.ProductionBomSummary, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.updateProductionBomTx(ctx, tx, cmd); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	return r.productionBomSummaryByID(ctx, cmd.ID)
}

func (r Repository) updateProductionBomTx(ctx context.Context, tx pgx.Tx, cmd bomapp.UpdateProductionBomCommand) (bomapp.ProductionBomSummary, error) {
	groupID := cmd.GroupID
	groupCategoryID := cmd.GroupCategoryID
	status := strings.TrimSpace(cmd.Status)
	if status == "" {
		status = "active"
	}
	clearDraftSpecGroup := false
	if cmd.UpdateOutputBinding {
		var currentOutputType string
		var currentSpecificationMode string
		var currentOutputProductID int64
		var currentOutputMaterialID int64
		var hasPublished bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(NULLIF(output_type,''),'product'),
			       COALESCE(NULLIF(specification_mode,''),'single'),
			       COALESCE(output_product_id,0),
			       COALESCE(output_material_id,0),
			       EXISTS(SELECT 1 FROM %s.production_bom_versions v WHERE v.bom_id=production_boms.id AND v.status='published')
			FROM %s.production_boms
			WHERE id=$1
			FOR UPDATE
		`, r.schema, r.schema), cmd.ID).Scan(&currentOutputType, &currentSpecificationMode, &currentOutputProductID, &currentOutputMaterialID, &hasPublished); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		targetSpecificationMode := strings.TrimSpace(cmd.SpecificationMode)
		if targetSpecificationMode == "" {
			targetSpecificationMode = currentSpecificationMode
		}
		if cmd.OutputType == "material" {
			targetSpecificationMode = bomapp.ProductionBomSpecificationModeSingle
		}
		cmd.SpecificationMode = targetSpecificationMode
		identityChanged := currentOutputType != cmd.OutputType || currentOutputProductID != cmd.OutputProductID || currentOutputMaterialID != cmd.OutputMaterialID
		modeChanged := currentSpecificationMode != targetSpecificationMode
		if (identityChanged || modeChanged) && hasPublished {
			return bomapp.ProductionBomSummary{}, bomapp.ErrPublishedOutputIdentityImmutable
		}
		if strings.EqualFold(strings.TrimSpace(cmd.OutputType), "material") {
			var isSemi bool
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(is_semi_finished,false) FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL`, r.schema), cmd.OutputMaterialID).Scan(&isSemi); err != nil {
				if err == pgx.ErrNoRows {
					return bomapp.ProductionBomSummary{}, fmt.Errorf("产出物料不存在或已失效")
				}
				return bomapp.ProductionBomSummary{}, err
			}
			if !isSemi {
				return bomapp.ProductionBomSummary{}, fmt.Errorf("外购物料不能作为物料产出 BOM；请先将取得方式改为自制")
			}
		}
		if cmd.OutputType == "product" && targetSpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup && (identityChanged || modeChanged) {
			if cmd.SpecTemplateVersionID > 0 || cmd.MainInputMaterialID > 0 {
				if err := requireProductBOMSpecTemplateTx(ctx, tx, r.schema, cmd.SpecTemplateVersionID, cmd.MainInputMaterialID); err != nil {
					return bomapp.ProductionBomSummary{}, err
				}
			} else if err := validateProductBOMDraftSpecTemplateProvenanceTx(ctx, tx, r.schema, cmd.ID, cmd.OutputProductID); err != nil {
				return bomapp.ProductionBomSummary{}, err
			}
		}
		if targetSpecificationMode == bomapp.ProductionBomSpecificationModeSingle && (cmd.SpecTemplateVersionID > 0 || cmd.MainInputMaterialID > 0) {
			return bomapp.ProductionBomSummary{}, fmt.Errorf("single specification_mode cannot use specification template")
		}
		clearDraftSpecGroup = (identityChanged || modeChanged) && targetSpecificationMode == bomapp.ProductionBomSpecificationModeSingle
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_boms
		SET name=COALESCE(NULLIF($2,''), name),
		    output_type=CASE WHEN $3 THEN $4 ELSE output_type END,
		    specification_mode=CASE WHEN $3 THEN $5 ELSE specification_mode END,
		    output_product_id=CASE WHEN $3 THEN $6 ELSE output_product_id END,
		    output_material_id=CASE WHEN $3 THEN $7 ELSE output_material_id END,
		    status=$8, updated_at=now(), updated_by=$9
		WHERE id=$1
	`, r.schema), cmd.ID, strings.TrimSpace(cmd.Name), cmd.UpdateOutputBinding, cmd.OutputType, cmd.SpecificationMode, cmd.OutputProductID, cmd.OutputMaterialID, status, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if clearDraftSpecGroup {
		draftRows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id FROM %s.production_bom_versions WHERE bom_id=$1 AND status='draft'`, r.schema), cmd.ID)
		if err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		draftVersionIDs := make([]int64, 0)
		for draftRows.Next() {
			var versionID int64
			if err := draftRows.Scan(&versionID); err != nil {
				draftRows.Close()
				return bomapp.ProductionBomSummary{}, err
			}
			draftVersionIDs = append(draftVersionIDs, versionID)
		}
		if err := draftRows.Err(); err != nil {
			draftRows.Close()
			return bomapp.ProductionBomSummary{}, err
		}
		draftRows.Close()
		for _, versionID := range draftVersionIDs {
			if err := saveProductionBomDraftVariantsTx(ctx, tx, r.schema, cmd.ID, versionID, nil, strings.TrimSpace(cmd.Actor)); err != nil {
				return bomapp.ProductionBomSummary{}, fmt.Errorf("clear draft specification group: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.production_bom_versions
			SET source_spec_template_version_id=0,main_input_material_id=0
			WHERE bom_id=$1 AND status='draft'
		`, r.schema), cmd.ID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	}
	outputUnit := strings.TrimSpace(cmd.OutputUnit)
	if outputUnit != "" {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.production_bom_versions
			SET output_unit=$2
			WHERE bom_id=$1 AND status='draft'
		`, r.schema), cmd.ID, outputUnit); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	}
	auditMeta := postgresinfra.AuditMeta{"bom_id": cmd.ID, "name": strings.TrimSpace(cmd.Name), "status": status, "output_type": cmd.OutputType, "specification_mode": cmd.SpecificationMode, "output_id": cmd.OutputID, "output_product_id": cmd.OutputProductID, "output_material_id": cmd.OutputMaterialID, "output_unit": outputUnit}
	if cmd.UpdateGroupAssignment {
		auditMeta["group_id"] = groupID
		auditMeta["group_category_id"] = groupCategoryID
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom", &cmd.ID, "update", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr(status), auditMeta); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if cmd.UpdateGroupAssignment {
		if err := saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, r.schema, strings.TrimSpace(cmd.Actor), cmd.ID, groupID, groupCategoryID, cmd.OwnerCustomerID, cmd.CustomerCatalogNodeID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	}
	return bomapp.ProductionBomSummary{}, nil
}

func (r Repository) CopyProductionBom(ctx context.Context, cmd bomapp.CopyProductionBomCommand) (bomapp.ProductionBomSummary, error) {
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	groupID := cmd.GroupID
	groupCategoryID := cmd.GroupCategoryID
	var sourceName string
	var sourceOutputType string
	var sourceSpecificationMode string
	var sourceOutputProductID int64
	var sourceOutputMaterialID int64
	var sourceVersionID int64
	var sourceOutputQty float64
	var sourceOutputUnit string
	var sourceMaterialLossRate float64
	var sourceSpecialAttrsSchemaJSON string
	var sourceSpecialAttrsJSON string
	var sourceProcessRouteID int64
	var sourceSpecTemplateVersionID int64
	var sourceMainInputMaterialID int64
	var sourceMainInputComponentType string
	var sourceMainInputProductID int64
	var sourceMainInputBomSpecID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT pb.name, COALESCE(NULLIF(pb.output_type,''),'product'), COALESCE(NULLIF(pb.specification_mode,''),'single'), COALESCE(pb.output_product_id,0), COALESCE(pb.output_material_id,0), v.id, COALESCE(v.output_qty,1)::float8, COALESCE(NULLIF(v.output_unit,''),'unit'), COALESCE(v.material_loss_rate,0)::float8, COALESCE(v.special_attrs_schema_json::text,'[]'), COALESCE(v.special_attrs_json::text,'{}'), COALESCE(v.process_route_id,0), COALESCE(v.source_spec_template_version_id,0), COALESCE(v.main_input_material_id,0), COALESCE(NULLIF(v.main_input_component_type,''),'material'), COALESCE(v.main_input_product_id,0), COALESCE(v.main_input_bom_spec_id,0)
		FROM %s.production_boms pb
		JOIN LATERAL (
			SELECT id, output_qty, output_unit, material_loss_rate, special_attrs_schema_json, special_attrs_json, process_route_id, source_spec_template_version_id, main_input_material_id, main_input_component_type, main_input_product_id, main_input_bom_spec_id
			FROM %s.production_bom_versions
			WHERE bom_id=pb.id AND status IN ('draft','published')
			ORDER BY CASE WHEN status='draft' THEN 0 ELSE 1 END, published_at DESC NULLS LAST, created_at DESC, id DESC
			LIMIT 1
		) v ON true
		WHERE pb.id=$1
	`, r.schema, r.schema), cmd.ID).Scan(&sourceName, &sourceOutputType, &sourceSpecificationMode, &sourceOutputProductID, &sourceOutputMaterialID, &sourceVersionID, &sourceOutputQty, &sourceOutputUnit, &sourceMaterialLossRate, &sourceSpecialAttrsSchemaJSON, &sourceSpecialAttrsJSON, &sourceProcessRouteID, &sourceSpecTemplateVersionID, &sourceMainInputMaterialID, &sourceMainInputComponentType, &sourceMainInputProductID, &sourceMainInputBomSpecID); err != nil {
		return bomapp.ProductionBomSummary{}, fmt.Errorf("source production BOM not found")
	}
	if cmd.OwnerCustomerID != nil || (cmd.OutputType != "" && (cmd.OutputType != sourceOutputType || cmd.OutputProductID != sourceOutputProductID || cmd.OutputMaterialID != sourceOutputMaterialID)) {
		owner, err := postgresinfra.ProductionBomOwner(ctx, tx, r.schema, cmd.ID)
		if err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
		if cmd.OwnerCustomerID != nil && owner != *cmd.OwnerCustomerID {
			return bomapp.ProductionBomSummary{}, fmt.Errorf("来源 BOM 不属于所选客户")
		}
		cmd.OwnerCustomerID = &owner
	}
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		name = bomapp.NormalizeProductionBomName(sourceName)
		if name == "" {
			name = "未命名 BOM"
		}
		name += " 副本"
	}
	tempCode := fmt.Sprintf("PENDING-%d", time.Now().UnixNano())
	var newBomID int64
	outputType := sourceOutputType
	outputProductID := sourceOutputProductID
	outputMaterialID := sourceOutputMaterialID
	if cmd.OutputType != "" {
		outputType = cmd.OutputType
		outputProductID = cmd.OutputProductID
		outputMaterialID = cmd.OutputMaterialID
	}
	specificationMode := strings.TrimSpace(cmd.SpecificationMode)
	if specificationMode == "" {
		specificationMode = sourceSpecificationMode
	}
	if outputType == "material" {
		specificationMode = bomapp.ProductionBomSpecificationModeSingle
	}
	templateVersionID := cmd.SpecTemplateVersionID
	mainInputMaterialID := cmd.MainInputMaterialID
	mainInputComponent := cmd.MainInputComponent
	if outputType == "product" && specificationMode == bomapp.ProductionBomSpecificationModeSpecGroup {
		if templateVersionID > 0 || mainInputMaterialID > 0 || mainInputComponent.ComponentProductID > 0 || mainInputComponent.ComponentBomSpecID > 0 {
			normalized, normalizeErr := bomapp.NormalizeProductionBomMainInputComponent(mainInputComponent, mainInputMaterialID)
			if normalizeErr != nil {
				return bomapp.ProductionBomSummary{}, normalizeErr
			}
			mainInputComponent = normalized
			mainInputMaterialID = normalized.MaterialID
			if err := requireProductBOMSpecTemplateWithComponentTx(ctx, tx, r.schema, templateVersionID, mainInputComponent); err != nil {
				return bomapp.ProductionBomSummary{}, err
			}
		} else if sourceSpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup {
			templateVersionID = sourceSpecTemplateVersionID
			mainInputMaterialID = sourceMainInputMaterialID
			mainInputComponent = bomapp.ProductionBomMainInputComponent{ComponentType: sourceMainInputComponentType, MaterialID: sourceMainInputMaterialID, ComponentProductID: sourceMainInputProductID, ComponentBomSpecID: sourceMainInputBomSpecID}
		} else {
			return bomapp.ProductionBomSummary{}, fmt.Errorf("product BOM requires a published specification template version and main_input_material_id")
		}
		if err := validateSpecTemplateProductOwnerTx(ctx, tx, r.schema, templateVersionID, outputProductID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	} else if cmd.SpecTemplateVersionID > 0 || cmd.MainInputMaterialID > 0 || cmd.MainInputComponent.ComponentProductID > 0 || cmd.MainInputComponent.ComponentBomSpecID > 0 {
		return bomapp.ProductionBomSummary{}, fmt.Errorf("specification template requires product output")
	}
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_boms(code, name, output_type, specification_mode, output_product_id, output_material_id, status, source_bom_id, source_bom_version_id, created_by, updated_by)
		VALUES($1,$2,$3,$4,$5,$6,'active',$7,$8,$9,$9)
		RETURNING id
	`, r.schema), tempCode, name, outputType, specificationMode, outputProductID, outputMaterialID, cmd.ID, sourceVersionID, strings.TrimSpace(cmd.Actor)).Scan(&newBomID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	code := fmt.Sprintf("BOM-%06d", newBomID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_boms SET code=$1 WHERE id=$2`, r.schema), code, newBomID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	var newVersionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_versions(bom_id, version_no, status, yield_rate, output_qty, output_unit, material_loss_rate, note, special_attrs_schema_json, special_attrs_json, process_route_id, source_spec_template_version_id, main_input_material_id, main_input_component_type, main_input_product_id, main_input_bom_spec_id, created_at, created_by)
		VALUES($1,'V001','draft',$2,$3,$4,$5,'复制来源 BOM',$6::jsonb,$7::jsonb,$8,$9,$10,$11,$12,$13,now(),$14)
		RETURNING id
	`, r.schema), newBomID, 1.0, sourceOutputQty, sourceOutputUnit, sourceMaterialLossRate, sourceSpecialAttrsSchemaJSON, sourceSpecialAttrsJSON, sourceProcessRouteID, templateVersionID, mainInputMaterialID, mainInputComponent.ComponentType, mainInputComponent.ComponentProductID, mainInputComponent.ComponentBomSpecID, strings.TrimSpace(cmd.Actor)).Scan(&newVersionID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if cmd.SpecTemplateVersionID > 0 {
		if err := copySpecTemplateToProductionBomWithComponentTx(ctx, tx, r.schema, newBomID, newVersionID, templateVersionID, mainInputComponent, cmd.Actor); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	} else if specificationMode == bomapp.ProductionBomSpecificationModeSingle {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.production_bom_version_items(version_id, material_id, component_type, component_product_id, component_bom_spec_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot)
			SELECT $1, material_id, component_type, component_product_id, component_bom_spec_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot
			FROM %s.production_bom_version_items
			WHERE version_id=$2 AND COALESCE(variant_id,0)=0
			ORDER BY id
		`, r.schema, r.schema), newVersionID, sourceVersionID); err != nil {
			return bomapp.ProductionBomSummary{}, err
		}
	} else if err := copyProductionBomVariantsToNewBomTx(ctx, tx, r.schema, sourceVersionID, newBomID, newVersionID, cmd.Actor); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom", &newBomID, "copy_production_bom", postgresinfra.StrPtr("source_bom_id"), postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.ID)), postgresinfra.StrPtr(fmt.Sprintf("%d", newBomID)), postgresinfra.AuditMeta{"source_bom_id": cmd.ID, "source_bom_version_id": sourceVersionID, "target_bom_id": newBomID, "target_bom_version_id": newVersionID, "output_type": outputType, "specification_mode": specificationMode, "output_product_id": outputProductID, "output_material_id": outputMaterialID, "group_id": groupID, "group_category_id": groupCategoryID, "spec_template_version_id": templateVersionID, "main_input_material_id": mainInputMaterialID}); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if err := saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, r.schema, strings.TrimSpace(cmd.Actor), newBomID, groupID, groupCategoryID, cmd.OwnerCustomerID, cmd.CustomerCatalogNodeID); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if inheritedTx {
		return bomapp.ProductionBomSummary{ID: newBomID, Code: code, Name: name, OutputType: outputType, SpecificationMode: specificationMode, OutputID: outputProductID, OutputProductID: outputProductID, OutputMaterialID: outputMaterialID, LatestVersionID: newVersionID, LatestVersionNo: "V001", LatestVersionStatus: "draft", Status: "active"}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	return r.productionBomSummaryByID(ctx, newBomID)
}

func saveBusinessGroupAssignmentForProductionBomTx(ctx context.Context, tx pgx.Tx, schema string, actor string, bomID int64, groupID int64, groupItemID int64, expectedOwner *int64, nodeID int64) error {
	if bomID <= 0 {
		return nil
	}
	var owner int64
	if expectedOwner != nil || groupID != 0 || groupItemID != 0 || nodeID != 0 {
		var err error
		owner, err = postgresinfra.ProductionBomOwner(ctx, tx, schema, bomID)
		if err != nil {
			return err
		}
		if expectedOwner != nil && owner != *expectedOwner {
			return fmt.Errorf("产出档案不属于当前 BOM 归属范围")
		}
		if groupID < 0 || groupItemID < 0 || nodeID < 0 || (groupID == 0 && (groupItemID != 0 || nodeID != 0)) || (owner == 0 && nodeID != 0) {
			return fmt.Errorf("BOM 分类与产出归属不匹配")
		}
	}
	if groupID == 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			DELETE FROM %s.business_group_assignments
			WHERE lower(usage_key)='production_bom' AND lower(object_key)='production_bom' AND object_id=$1 AND object_ref=''
		`, schema), bomID); err != nil {
			return err
		}
		return nil
	}
	if owner > 0 {
		if _, _, err := postgresinfra.CustomerClassification(ctx, tx, schema, owner, groupID, groupItemID, nodeID); err != nil {
			return err
		}
	} else {
		var ok bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1
			FROM %s.business_groups bg
			JOIN %s.business_group_usages bgu ON bgu.group_id=bg.id
			LEFT JOIN %s.business_group_items item ON item.group_id=bg.id AND item.id=$2 AND item.active
			WHERE bg.id=$1
			  AND ($2=0 OR item.id IS NOT NULL)
			  AND bg.active=true
			  AND bgu.active=true
			  AND lower(bgu.usage_key)='production_bom'
		)
	`, schema, schema, schema), groupID, groupItemID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("business group item mismatch")
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		DELETE FROM %s.business_group_assignments
		WHERE lower(usage_key)='production_bom' AND lower(object_key)='production_bom' AND object_id=$1 AND object_ref=''
	`, schema), bomID); err != nil {
		return err
	}
	var assignmentID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.business_group_assignments(group_id, group_item_id, usage_key, object_key, object_id, object_ref, sort_order, created_by, updated_by)
		VALUES($1,$2,'production_bom','production_bom',$3,'',100,$4,$4)
		RETURNING id
	`, schema), groupID, groupItemID, bomID, actor).Scan(&assignmentID); err != nil {
		return err
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "business_group_assignment", &assignmentID, "save_business_group_assignment", postgresinfra.StrPtr("production_bom"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", groupItemID)), postgresinfra.AuditMeta{"bom_id": bomID, "group_id": groupID, "group_item_id": groupItemID, "usage_key": "production_bom", "object_key": "production_bom"})
}

func (r Repository) CreateProductionBomVersion(ctx context.Context, cmd bomapp.CreateProductionBomVersionCommand) (bomapp.ProductionBomVersion, error) {
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
		defer tx.Rollback(ctx)
	}
	var sourceVersionID int64
	yieldRate := 1.0
	var outputQty float64
	var outputUnit string
	var materialLossRate float64
	var specialAttrsSchemaJSON string
	var specialAttrsJSON string
	var sourceProcessRouteID int64
	var sourceSpecTemplateVersionID int64
	var sourceMainInputMaterialID int64
	var sourceMainInputComponentType string
	var sourceMainInputProductID, sourceMainInputBomSpecID int64
	// Serialize version numbering for the same BOM.
	var lockedBomID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.production_boms WHERE id=$1 FOR UPDATE", r.schema), cmd.BomID).Scan(&lockedBomID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if cmd.SourceVersionID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id, COALESCE(output_qty,1)::float8, COALESCE(NULLIF(output_unit,''),'unit'), COALESCE(material_loss_rate,0)::float8, COALESCE(special_attrs_schema_json::text,'[]'), COALESCE(special_attrs_json::text,'{}'), COALESCE(process_route_id,0), COALESCE(source_spec_template_version_id,0), COALESCE(main_input_material_id,0), COALESCE(NULLIF(main_input_component_type,''),'material'), COALESCE(main_input_product_id,0), COALESCE(main_input_bom_spec_id,0)
			FROM %s.production_bom_versions
			WHERE bom_id=$1 AND id=$2 AND status IN ('published','draft')
		`, r.schema), cmd.BomID, cmd.SourceVersionID).Scan(&sourceVersionID, &outputQty, &outputUnit, &materialLossRate, &specialAttrsSchemaJSON, &specialAttrsJSON, &sourceProcessRouteID, &sourceSpecTemplateVersionID, &sourceMainInputMaterialID, &sourceMainInputComponentType, &sourceMainInputProductID, &sourceMainInputBomSpecID); err != nil {
			return bomapp.ProductionBomVersion{}, fmt.Errorf("source production BOM version not found")
		}
	} else if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id, COALESCE(output_qty,1)::float8, COALESCE(NULLIF(output_unit,''),'unit'), COALESCE(material_loss_rate,0)::float8, COALESCE(special_attrs_schema_json::text,'[]'), COALESCE(special_attrs_json::text,'{}'), COALESCE(process_route_id,0), COALESCE(source_spec_template_version_id,0), COALESCE(main_input_material_id,0), COALESCE(NULLIF(main_input_component_type,''),'material'), COALESCE(main_input_product_id,0), COALESCE(main_input_bom_spec_id,0)
			FROM %s.production_bom_versions
			WHERE bom_id=$1 AND status='published'
			ORDER BY published_at DESC NULLS LAST, id DESC
			LIMIT 1
		`, r.schema), cmd.BomID).Scan(&sourceVersionID, &outputQty, &outputUnit, &materialLossRate, &specialAttrsSchemaJSON, &specialAttrsJSON, &sourceProcessRouteID, &sourceSpecTemplateVersionID, &sourceMainInputMaterialID, &sourceMainInputComponentType, &sourceMainInputProductID, &sourceMainInputBomSpecID); err != nil {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("published production BOM version not found")
	}
	var next int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(COUNT(*),0)+1 FROM %s.production_bom_versions WHERE bom_id=$1`, r.schema), cmd.BomID).Scan(&next); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	versionNo := fmt.Sprintf("V%03d", next)
	var versionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_versions(bom_id, version_no, status, yield_rate, output_qty, output_unit, material_loss_rate, note, special_attrs_schema_json, special_attrs_json, process_route_id, source_spec_template_version_id, main_input_material_id, main_input_component_type, main_input_product_id, main_input_bom_spec_id, created_at, created_by)
		VALUES($1,$2,'draft',$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11,$12,$13,$14,$15,now(),$16)
		RETURNING id
	`, r.schema), cmd.BomID, versionNo, yieldRate, outputQty, outputUnit, materialLossRate, strings.TrimSpace(cmd.Note), specialAttrsSchemaJSON, specialAttrsJSON, sourceProcessRouteID, sourceSpecTemplateVersionID, sourceMainInputMaterialID, sourceMainInputComponentType, sourceMainInputProductID, sourceMainInputBomSpecID, strings.TrimSpace(cmd.Actor)).Scan(&versionID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.production_bom_versions SET template_spec_selection_explicit=(SELECT template_spec_selection_explicit FROM %[1]s.production_bom_versions WHERE id=$2) WHERE id=$1`, r.schema), versionID, sourceVersionID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_version_items(version_id, material_id, component_type, component_product_id, component_bom_spec_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot)
		SELECT $1, material_id, component_type, component_product_id, component_bom_spec_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot
		FROM %s.production_bom_version_items
		WHERE version_id=$2 AND COALESCE(variant_id,0)=0
		ORDER BY id
	`, r.schema, r.schema), versionID, sourceVersionID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if err := copyProductionBomVersionVariantsTx(ctx, tx, r.schema, sourceVersionID, versionID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_version", &versionID, "create", postgresinfra.StrPtr("version_no"), nil, postgresinfra.StrPtr(versionNo), postgresinfra.AuditMeta{"bom_id": cmd.BomID, "source_version_id": sourceVersionID, "source_spec_template_version_id": sourceSpecTemplateVersionID, "main_input_material_id": sourceMainInputMaterialID, "main_input_component_type": sourceMainInputComponentType, "main_input_product_id": sourceMainInputProductID, "main_input_bom_spec_id": sourceMainInputBomSpecID}); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	row, err := r.productionBomVersionByIDWith(ctx, tx, versionID)
	if err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if !inheritedTx {
		if err := tx.Commit(ctx); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
	}
	return row, nil
}

func (r Repository) UpdateProductionBomVersionDraft(ctx context.Context, cmd bomapp.UpdateProductionBomVersionDraftCommand) (bomapp.ProductionBomVersion, error) {
	// Compatibility marker: material loss snapshots apply only when
	// componentType == "material" && item.ConsumeUnit == "ratio_pct"; fixed
	// packaging remains valid in the same draft.
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if _, err := r.updateProductionBomVersionDraftTx(ctx, tx, 0, cmd); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	row, err := r.productionBomVersionByIDWith(ctx, tx, cmd.VersionID)
	if err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if inheritedTx {
		return row, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	return row, nil
}

func (r Repository) updateProductionBomVersionDraftTx(ctx context.Context, tx pgx.Tx, expectedBomID int64, cmd bomapp.UpdateProductionBomVersionDraftCommand) (bomapp.ProductionBomVersion, error) {
	var prelockOutputType string
	var prelockOutputProductID int64
	var prelockSpecificationMode string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(bom.output_type,''),'product'),COALESCE(bom.output_product_id,0),COALESCE(NULLIF(bom.specification_mode,''),'single')
		FROM %s.production_bom_versions version
		JOIN %s.production_boms bom ON bom.id=version.bom_id
		WHERE version.id=$1
	`, r.schema, r.schema), cmd.VersionID).Scan(&prelockOutputType, &prelockOutputProductID, &prelockSpecificationMode); err != nil {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("production BOM version not found")
	}
	requiresSpecGroup := prelockOutputType == "product" && prelockSpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup
	var status string
	var bomID int64
	var outputType string
	var specificationMode string
	var outputProductID int64
	yieldRate := 1.0
	var outputQty float64
	var outputUnit string
	var materialLossRate float64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT version.bom_id,version.status,COALESCE(NULLIF(bom.output_type,''),'product'),COALESCE(bom.output_product_id,0),COALESCE(NULLIF(bom.specification_mode,''),'single'),
		       COALESCE(version.output_qty,1)::float8,COALESCE(NULLIF(version.output_unit,''),'unit'),COALESCE(version.material_loss_rate,0)::float8
		FROM %s.production_bom_versions version
		JOIN %s.production_boms bom ON bom.id=version.bom_id
		WHERE version.id=$1
		FOR UPDATE OF version,bom
	`, r.schema, r.schema), cmd.VersionID).Scan(&bomID, &status, &outputType, &outputProductID, &specificationMode, &outputQty, &outputUnit, &materialLossRate); err != nil {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("production BOM version not found")
	}
	if expectedBomID > 0 && bomID != expectedBomID {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("草稿版本不属于当前 BOM")
	}
	cmd.Items, cmd.Variants = bomapp.NormalizeProductionBomDraftWorkspaceRecipePayload(outputType, specificationMode, cmd.Items, cmd.Variants)
	if status != "draft" {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("published production BOM version is read-only")
	}
	if outputType != prelockOutputType || outputProductID != prelockOutputProductID || specificationMode != prelockSpecificationMode {
		return bomapp.ProductionBomVersion{}, fmt.Errorf("production BOM output changed concurrently; retry draft update")
	}
	if requiresSpecGroup {
		if cmd.Items != nil && cmd.Variants == nil {
			return bomapp.ProductionBomVersion{}, fmt.Errorf("product BOM draft must use variants instead of a legacy single recipe")
		}
		if cmd.Variants != nil && len(cmd.Variants) == 0 {
			return bomapp.ProductionBomVersion{}, fmt.Errorf("product BOM draft requires at least one specification")
		}
		if cmd.Variants != nil {
			defaultCount := 0
			for _, variant := range cmd.Variants {
				if variant.IsDefault {
					defaultCount++
				}
			}
			if defaultCount != 1 {
				return bomapp.ProductionBomVersion{}, fmt.Errorf("product BOM draft requires exactly one default specification")
			}
		}
	}
	if cmd.MaterialLossRate != nil {
		materialLossRate = *cmd.MaterialLossRate
		if materialLossRate < 0 || materialLossRate >= 1 {
			return bomapp.ProductionBomVersion{}, fmt.Errorf("material_loss_rate must be >= 0 and < 1")
		}
	}
	if cmd.OutputQty > 0 {
		outputQty = cmd.OutputQty
	}
	if strings.TrimSpace(cmd.OutputUnit) != "" {
		outputUnit = strings.TrimSpace(cmd.OutputUnit)
	}
	if cmd.Items != nil && cmd.Variants == nil {
		if err := bomapp.ValidateProductionBomRecipeMode(materialLossRate, cmd.Items); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
	}
	for _, variant := range cmd.Variants {
		if err := bomapp.ValidateProductionBomRecipeMode(variant.MaterialLossRate, variant.Items); err != nil {
			return bomapp.ProductionBomVersion{}, fmt.Errorf("variant %s: %w", variant.SpecKey, err)
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_versions
		SET yield_rate=$2,
		    output_qty=$3,
		    output_unit=$4,
		    material_loss_rate=$5,
		    process_route_id=$6,
		    special_attrs_schema_json=CASE WHEN $7<>'' THEN $7::jsonb ELSE special_attrs_schema_json END,
		    special_attrs_json=CASE WHEN $8<>'' THEN $8::jsonb ELSE special_attrs_json END
		WHERE id=$1
	`, r.schema), cmd.VersionID, yieldRate, outputQty, outputUnit, materialLossRate, cmd.ProcessRouteID, cmd.SpecialAttrsSchemaJSON, cmd.SpecialAttrsJSON); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if cmd.Items != nil && cmd.Variants == nil {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_bom_version_items WHERE version_id=$1`, r.schema), cmd.VersionID); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
		for _, item := range cmd.Items {
			componentType := strings.TrimSpace(item.ComponentType)
			if componentType == "" {
				componentType = "material"
			}
			itemMaterialLossRate := 0.0
			if materialLossRate > 0 && componentType == "material" && item.ConsumeUnit == "ratio_pct" {
				itemMaterialLossRate = materialLossRate
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.production_bom_version_items(version_id, material_id, component_type, component_product_id, component_bom_spec_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,COALESCE((SELECT purchase_price FROM %s.materials WHERE id=$2),0))
			`, r.schema, r.schema), cmd.VersionID, item.MaterialID, componentType, item.ComponentProductID, item.ComponentBomSpecID, item.ComponentSpecG, item.ConsumeUnit, item.QtyPerUnit, item.RatioPct, itemMaterialLossRate); err != nil {
				return bomapp.ProductionBomVersion{}, err
			}
		}
	}
	if cmd.Variants != nil {
		if err := validateProductionBomDraftVariantUnitsTx(ctx, tx, r.schema, cmd.Variants); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
		if err := saveProductionBomDraftVariantsTx(ctx, tx, r.schema, bomID, cmd.VersionID, cmd.Variants, cmd.Actor); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.production_bom_versions v
			SET output_unit=d.inventory_unit,material_loss_rate=d.material_loss_rate,process_route_id=d.process_route_id
			FROM %s.production_bom_version_variants d
			WHERE v.id=$1 AND d.version_id=v.id AND d.is_default=true
		`, r.schema, r.schema), cmd.VersionID); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
	}
	if err := r.validateProductionBomVersionItemInventoryUnits(ctx, tx, cmd.VersionID); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_version", &cmd.VersionID, "update_draft", postgresinfra.StrPtr("version_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.VersionID)), postgresinfra.AuditMeta{"version_id": cmd.VersionID, "item_count": len(cmd.Items), "variant_count": len(cmd.Variants), "material_loss_rate": materialLossRate, "process_route_id": cmd.ProcessRouteID, "process_route_source": cmd.ProcessRouteSource, "process_route_node_id": cmd.ProcessRouteNodeID}); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	if cmd.SpecialAttrsSchemaJSON != "" || cmd.SpecialAttrsJSON != "" {
		if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_version", &cmd.VersionID, "update_special_attrs", postgresinfra.StrPtr("special_attrs_json"), nil, postgresinfra.StrPtr(cmd.SpecialAttrsJSON), postgresinfra.AuditMeta{"version_id": cmd.VersionID, "special_attrs_schema_json": cmd.SpecialAttrsSchemaJSON}); err != nil {
			return bomapp.ProductionBomVersion{}, err
		}
	}
	return bomapp.ProductionBomVersion{}, nil
}

// UpdateProductionBomDraftWorkspace is the unified editor save. Master and
// version changes share one transaction, so a validation failure in either
// part rolls the complete draft back.
func (r Repository) UpdateProductionBomDraftWorkspace(ctx context.Context, cmd bomapp.ProductionBomDraftWorkspaceCommand) (bomapp.ProductionBomDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cmd.Bom.SpecTemplateVersionID = cmd.SpecTemplateID
	cmd.Bom.MainInputMaterialID = cmd.MainInputMaterialID
	cmd.Bom.MainInputComponent = cmd.MainInputComponent
	if cmd.SpecTemplateID > 0 {
		if err := validateSpecTemplateProductOwnerTx(ctx, tx, r.schema, cmd.SpecTemplateID, cmd.Bom.OutputProductID); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		normalized, normalizeErr := bomapp.NormalizeProductionBomMainInputComponent(cmd.MainInputComponent, cmd.MainInputMaterialID)
		if normalizeErr != nil {
			return bomapp.ProductionBomDetail{}, normalizeErr
		}
		cmd.MainInputComponent = normalized
		cmd.MainInputMaterialID = normalized.MaterialID
		cmd.Bom.MainInputComponent = normalized
		cmd.Bom.MainInputMaterialID = normalized.MaterialID
	}
	if _, err := r.updateProductionBomTx(ctx, tx, cmd.Bom); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if strings.EqualFold(strings.TrimSpace(cmd.Bom.OutputType), "product") && cmd.Bom.SpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup && cmd.SpecTemplateID > 0 && (cmd.MainInputMaterialID > 0 || cmd.MainInputComponent.ComponentProductID > 0) && len(cmd.Version.Variants) == 0 {
		// A type conversion may submit the selected published template without
		// client-generated variants. Keep version metadata in this transaction,
		// then copy the template snapshot into the draft recipe.
		metadataOnly := cmd.Version
		metadataOnly.Items = nil
		metadataOnly.Variants = nil
		if _, err := r.updateProductionBomVersionDraftTx(ctx, tx, cmd.Bom.ID, metadataOnly); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		if err := copySelectedSpecTemplateToProductionBomTx(ctx, tx, r.schema, cmd.Bom.ID, cmd.Version.VersionID, cmd.SpecTemplateID, cmd.MainInputComponent, 0, cmd.Version.Actor, cmd.SelectedSpecKeys, cmd.DefaultSpecKey); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		if cmd.SelectedSpecKeys != nil {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET template_spec_selection_explicit=true WHERE id=$1`, r.schema), cmd.Version.VersionID); err != nil {
				return bomapp.ProductionBomDetail{}, err
			}
		}
	} else if _, err := r.updateProductionBomVersionDraftTx(ctx, tx, cmd.Bom.ID, cmd.Version); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	return r.GetProductionBomDetail(ctx, cmd.Bom.ID, cmd.Version.VersionID)
}

// CreateProductionBomReplacementDraft writes a new BOM master and V001 draft
// without mutating the source master or any historical source version.
func (r Repository) CreateProductionBomReplacementDraft(ctx context.Context, cmd bomapp.CreateProductionBomReplacementDraftCommand) (bomapp.ProductionBomDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, cmd.SourceBomID); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	var sourceStatus string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT version.status
		FROM %s.production_bom_versions version
		JOIN %s.production_boms bom ON bom.id=version.bom_id
		WHERE bom.id=$1 AND version.id=$2
		  AND (version.status='published' OR (version.status='draft' AND EXISTS(
		      SELECT 1 FROM %s.production_bom_versions history
		      WHERE history.bom_id=bom.id AND history.status IN ('published','archived')
		  )))
		FOR UPDATE OF bom,version
	`, r.schema, r.schema, r.schema), cmd.SourceBomID, cmd.SourceVersionID).Scan(&sourceStatus); err != nil {
		return bomapp.ProductionBomDetail{}, fmt.Errorf("published source production BOM version not found")
	}
	workspace := cmd.Workspace
	actor := strings.TrimSpace(workspace.Bom.Actor)
	if workspace.SpecTemplateID > 0 {
		if err := validateSpecTemplateProductOwnerTx(ctx, tx, r.schema, workspace.SpecTemplateID, workspace.Bom.OutputProductID); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		normalized, normalizeErr := bomapp.NormalizeProductionBomMainInputComponent(workspace.MainInputComponent, workspace.MainInputMaterialID)
		if normalizeErr != nil {
			return bomapp.ProductionBomDetail{}, normalizeErr
		}
		workspace.MainInputComponent = normalized
		workspace.MainInputMaterialID = normalized.MaterialID
		workspace.Bom.MainInputComponent = normalized
		workspace.Bom.MainInputMaterialID = normalized.MaterialID
	}
	if workspace.Bom.OutputType == "material" {
		var selfMade bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(is_semi_finished,false)
			FROM %s.materials
			WHERE id=$1 AND deprecated_at IS NULL
			FOR UPDATE
		`, r.schema), workspace.Bom.OutputMaterialID).Scan(&selfMade); err != nil {
			return bomapp.ProductionBomDetail{}, fmt.Errorf("output material not found")
		}
		if !selfMade {
			return bomapp.ProductionBomDetail{}, fmt.Errorf("外购物料不能作为物料产出 BOM；请先将取得方式改为自制")
		}
	}
	tempCode := fmt.Sprintf("PENDING-%d", time.Now().UnixNano())
	var newBomID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_boms(code,name,output_type,specification_mode,output_product_id,output_material_id,status,source_bom_id,source_bom_version_id,created_by,updated_by)
		VALUES($1,$2,$3,$4,$5,$6,'active',$7,$8,$9,$9)
		RETURNING id
	`, r.schema), tempCode, workspace.Bom.Name, workspace.Bom.OutputType, workspace.Bom.SpecificationMode, workspace.Bom.OutputProductID, workspace.Bom.OutputMaterialID, cmd.SourceBomID, cmd.SourceVersionID, actor).Scan(&newBomID); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_boms SET code=$1 WHERE id=$2`, r.schema), fmt.Sprintf("BOM-%06d", newBomID), newBomID); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	attrsSchema := strings.TrimSpace(workspace.Version.SpecialAttrsSchemaJSON)
	if attrsSchema == "" {
		attrsSchema = "[]"
	}
	attrs := strings.TrimSpace(workspace.Version.SpecialAttrsJSON)
	if attrs == "" {
		attrs = "{}"
	}
	lossRate := 0.0
	if workspace.Version.MaterialLossRate != nil {
		lossRate = *workspace.Version.MaterialLossRate
	}
	var newVersionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_versions(bom_id,version_no,status,yield_rate,output_qty,output_unit,material_loss_rate,note,special_attrs_schema_json,special_attrs_json,process_route_id,source_spec_template_version_id,main_input_material_id,main_input_component_type,main_input_product_id,main_input_bom_spec_id,created_at,created_by)
		VALUES($1,'V001','draft',1,$2,$3,$4,'替代来源 BOM',$5::jsonb,$6::jsonb,$7,$8,$9,$10,$11,$12,now(),$13)
		RETURNING id
	`, r.schema), newBomID, workspace.Version.OutputQty, workspace.Version.OutputUnit, lossRate, attrsSchema, attrs, workspace.Version.ProcessRouteID, workspace.SpecTemplateID, workspace.MainInputMaterialID, workspace.MainInputComponent.ComponentType, workspace.MainInputComponent.ComponentProductID, workspace.MainInputComponent.ComponentBomSpecID, actor).Scan(&newVersionID); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	workspace.Bom.ID = newBomID
	workspace.Version.VersionID = newVersionID
	if strings.EqualFold(strings.TrimSpace(workspace.Bom.OutputType), "product") && workspace.Bom.SpecificationMode == bomapp.ProductionBomSpecificationModeSpecGroup && workspace.SpecTemplateID > 0 && (workspace.MainInputMaterialID > 0 || workspace.MainInputComponent.ComponentProductID > 0) && len(workspace.Version.Variants) == 0 {
		metadataOnly := workspace.Version
		metadataOnly.Items = nil
		metadataOnly.Variants = nil
		if _, err := r.updateProductionBomVersionDraftTx(ctx, tx, newBomID, metadataOnly); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		if err := copySelectedSpecTemplateToProductionBomTx(ctx, tx, r.schema, newBomID, newVersionID, workspace.SpecTemplateID, workspace.MainInputComponent, 0, workspace.Version.Actor, workspace.SelectedSpecKeys, workspace.DefaultSpecKey); err != nil {
			return bomapp.ProductionBomDetail{}, err
		}
		if workspace.SelectedSpecKeys != nil {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET template_spec_selection_explicit=true WHERE id=$1`, r.schema), newVersionID); err != nil {
				return bomapp.ProductionBomDetail{}, err
			}
		}
	} else if _, err := r.updateProductionBomVersionDraftTx(ctx, tx, newBomID, workspace.Version); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	groupID := workspace.Bom.GroupID
	groupItemID := workspace.Bom.GroupCategoryID
	if !workspace.Bom.UpdateGroupAssignment {
		_ = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(group_id,0),COALESCE(group_item_id,0)
			FROM %s.business_group_assignments
			WHERE lower(usage_key)='production_bom' AND lower(object_key)='production_bom' AND object_id=$1 AND object_ref=''
			ORDER BY id DESC LIMIT 1
		`, r.schema), cmd.SourceBomID).Scan(&groupID, &groupItemID)
	}
	if err := saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, r.schema, actor, newBomID, groupID, groupItemID, workspace.Bom.OwnerCustomerID, workspace.Bom.CustomerCatalogNodeID); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "production_bom", &newBomID, "create_replacement_draft", postgresinfra.StrPtr("source_bom_id"), postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.SourceBomID)), postgresinfra.StrPtr(fmt.Sprintf("%d", newBomID)), postgresinfra.AuditMeta{
		"source_bom_id": cmd.SourceBomID, "source_bom_version_id": cmd.SourceVersionID, "source_version_status": sourceStatus,
		"target_bom_id": newBomID, "target_bom_version_id": newVersionID, "output_type": workspace.Bom.OutputType, "specification_mode": workspace.Bom.SpecificationMode,
		"output_product_id": workspace.Bom.OutputProductID, "output_material_id": workspace.Bom.OutputMaterialID,
		"group_id": groupID, "group_category_id": groupItemID,
	}); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomDetail{}, err
	}
	return r.GetProductionBomDetail(ctx, newBomID, newVersionID)
}

func (r Repository) validateProductionBomVersionItemInventoryUnits(ctx context.Context, q bomQueryer, versionID int64) error {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(component_type,''),'material'),
		       COALESCE(material_id,0),
		       COALESCE(component_product_id,0),
		       COALESCE(component_bom_spec_id,0),
		       COALESCE(consume_unit,'')
		FROM %s.production_bom_version_items
		WHERE version_id=$1
	`, r.schema), versionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]bomapp.ProductionBomDraftItem, 0)
	for rows.Next() {
		var item bomapp.ProductionBomDraftItem
		if err := rows.Scan(&item.ComponentType, &item.MaterialID, &item.ComponentProductID, &item.ComponentBomSpecID, &item.ConsumeUnit); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	needMaterials := false
	needProducts := false
	materialIDs := make([]int64, 0)
	productIDs := make([]int64, 0)
	for index, item := range items {
		if (item.ComponentType == "product" || item.ComponentType == "finished_product") && item.ComponentBomSpecID > 0 {
			if err := validateProductComponentBomSpecConsumeUnit(ctx, q, r.schema, item.ComponentProductID, item.ComponentBomSpecID, item.ConsumeUnit); err != nil {
				return fmt.Errorf("item %d: %w", index+1, err)
			}
			continue
		}
		if !bomapp.ProductionBomConsumeUnitRequiresInventoryMatch(item.ConsumeUnit) {
			continue
		}
		if item.ComponentType == "product" || item.ComponentType == "finished_product" {
			needProducts = true
			productIDs = append(productIDs, item.ComponentProductID)
		} else {
			needMaterials = true
			materialIDs = append(materialIDs, item.MaterialID)
		}
	}
	if !needMaterials && !needProducts {
		return nil
	}
	var materials []bomapp.Option
	var products []bomapp.Option
	if needMaterials {
		materials, err = listProductionBomMaterialOptions(ctx, q, r.schema, materialIDs)
		if err != nil {
			return err
		}
	}
	if needProducts {
		products, err = listProductionBomProductOptions(ctx, q, r.schema, productIDs)
		if err != nil {
			return err
		}
	}
	return bomapp.ValidateProductionBomDraftItemInventoryUnits(items, materials, products)
}

func (r Repository) ValidateProductionBomVersionForPublish(ctx context.Context, cmd bomapp.PublishProductionBomVersionCommand) error {
	return r.validateProductionBomVersionForPublish(ctx, r.pool, cmd)
}

func (r Repository) validateProductionBomVersionForPublish(ctx context.Context, q bomQueryer, cmd bomapp.PublishProductionBomVersionCommand) error {
	var bomID int64
	var outputType string
	var specificationMode string
	var outputProductID int64
	var outputMaterialID int64
	var outputUnit string
	var itemCount int64
	if err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.bom_id,
		       COALESCE(NULLIF(pb.output_type,''),'product'),
		       COALESCE(NULLIF(pb.specification_mode,''),'single'),
		       COALESCE(pb.output_product_id,0),
		       COALESCE(pb.output_material_id,0),
		       COALESCE(NULLIF(v.output_unit,''),'unit'),
		       COALESCE((SELECT COUNT(*) FROM %s.production_bom_version_items i WHERE i.version_id=v.id),0)
		FROM %s.production_bom_versions v
		JOIN %s.production_boms pb ON pb.id=v.bom_id
		WHERE v.id=$1 AND v.status='draft'
	`, r.schema, r.schema, r.schema), cmd.VersionID).Scan(&bomID, &outputType, &specificationMode, &outputProductID, &outputMaterialID, &outputUnit, &itemCount); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("production BOM version not found")
		}
		return err
	}
	outputID := outputProductID
	if outputType == "material" {
		outputID = outputMaterialID
	}
	if outputType == "product" && outputProductID <= 0 {
		return fmt.Errorf("output_product_id required")
	}
	if outputType == "material" && outputMaterialID <= 0 {
		return fmt.Errorf("output_material_id required")
	}
	if (outputType != "product" && outputType != "material") || outputID <= 0 || (outputType == "product" && outputMaterialID > 0) || (outputType == "material" && outputProductID > 0) {
		return fmt.Errorf("invalid production BOM output binding")
	}
	if itemCount <= 0 {
		return fmt.Errorf("components required")
	}
	hasVariants, err := validateProductionBomVersionVariantsForPublish(ctx, q, r.schema, cmd.VersionID, bomID)
	if err != nil {
		return err
	}
	if outputType == "product" && !hasVariants {
		return fmt.Errorf("商品 BOM 发布前请配置默认规格及物流重量（logistics_weight_g）")
	}
	if hasVariants && outputType != "product" {
		return fmt.Errorf("specification group requires product output")
	}
	if specificationMode == bomapp.ProductionBomSpecificationModeSpecGroup && !hasVariants {
		return fmt.Errorf("product BOM version requires at least one specification")
	}
	if specificationMode == bomapp.ProductionBomSpecificationModeSingle && hasVariants {
		return fmt.Errorf("single specification_mode cannot use specification variants")
	}
	if err := validateProductionBomComponentsForPublish(ctx, q, r.schema, cmd.VersionID); err != nil {
		return err
	}
	if err := validateProductionBomMaterialOwnershipForPublish(ctx, q, r.schema, cmd.VersionID, outputType, outputProductID, outputMaterialID); err != nil {
		return err
	}
	if err := validateProductionBomComponentSpecsForPublish(ctx, q, r.schema, cmd.VersionID); err != nil {
		return err
	}
	if err := r.validateProductionBomVersionItemInventoryUnits(ctx, q, cmd.VersionID); err != nil {
		return err
	}
	selfReferenceArgs := []any{cmd.VersionID, outputType, outputID}
	if hasVariants {
		products, err := listProductionBomProductOptions(ctx, q, r.schema, []int64{outputID})
		if err != nil {
			return err
		}
		if len(products) != 1 || products[0].ID != outputID {
			return fmt.Errorf("output product not found or inactive")
		}
	} else {
		if err := r.validateProductionBomOutputTarget(ctx, q, outputType, outputID, outputUnit); err != nil {
			return err
		}
	}
	var hasSelfReference bool
	selfReferenceQuery := fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1
			FROM %s.production_bom_version_items i
			WHERE i.version_id=$1
			  AND CASE WHEN i.component_type IN ('product','finished_product') THEN 'product' ELSE 'material' END=$2
			  AND CASE WHEN i.component_type IN ('product','finished_product') THEN i.component_product_id ELSE i.material_id END=$3
		)
	`, r.schema)
	if hasVariants {
		// A product specification may consume another specification of the same
		// parent product. It is a self-reference only when the component points
		// back to the exact output specification of that variant.
		selfReferenceQuery = fmt.Sprintf(`
			SELECT EXISTS(
				SELECT 1
				FROM %[1]s.production_bom_version_items i
				JOIN %[1]s.production_bom_version_variants output_variant
				  ON output_variant.id=i.variant_id AND output_variant.version_id=i.version_id
				WHERE i.version_id=$1
				  AND i.component_type IN ('product','finished_product')
				  AND i.component_product_id=$2
				  AND i.component_bom_spec_id=output_variant.bom_spec_id
			)
		`, r.schema)
		selfReferenceArgs = []any{cmd.VersionID, outputID}
	}
	if err := q.QueryRow(ctx, selfReferenceQuery, selfReferenceArgs...).Scan(&hasSelfReference); err != nil {
		return err
	}
	if hasSelfReference {
		return fmt.Errorf("typed self-reference detected")
	}
	if err := validateProductionBomDefaultGraphCandidate(ctx, q, r.schema, cmd.VersionID); err != nil {
		return err
	}
	if err := validateProductionBomRouteStandardCostCapacity(ctx, q, r.schema, cmd.VersionID); err != nil {
		return err
	}
	_ = bomID
	return nil
}

func validateProductionBomMaterialOwnershipForPublish(ctx context.Context, q bomQueryer, schema string, versionID int64, outputType string, outputProductID, outputMaterialID int64) error {
	var bomOwnerCustomerID int64
	if outputType == "material" {
		if err := q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(owner_customer_id,0) FROM %s.materials WHERE id=$1`, schema), outputMaterialID).Scan(&bomOwnerCustomerID); err != nil {
			return err
		}
	} else {
		if err := q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.products WHERE id=$1`, schema), outputProductID).Scan(&bomOwnerCustomerID); err != nil {
			return err
		}
	}
	var materialID, materialOwnerCustomerID int64
	err := q.QueryRow(ctx, fmt.Sprintf(`
		WITH candidate AS (
			SELECT i.material_id
			FROM %[1]s.production_bom_version_items i
			WHERE i.version_id=$1 AND COALESCE(NULLIF(i.component_type,''),'material')='material'
			UNION
			SELECT v.main_input_material_id
			FROM %[1]s.production_bom_versions v
			WHERE v.id=$1 AND COALESCE(v.main_input_material_id,0)>0
		)
		SELECT m.id,COALESCE(m.owner_customer_id,0)
		FROM candidate x JOIN %[1]s.materials m ON m.id=x.material_id
		WHERE ($2::bigint=0 AND COALESCE(m.owner_customer_id,0)<>0)
		   OR ($2::bigint>0 AND COALESCE(m.owner_customer_id,0) NOT IN (0,$2))
		ORDER BY m.id LIMIT 1
	`, schema), versionID, bomOwnerCustomerID).Scan(&materialID, &materialOwnerCustomerID)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if bomOwnerCustomerID == 0 {
		return fmt.Errorf("本公司 BOM 不能引用客户物料 %d（归属客户 %d）", materialID, materialOwnerCustomerID)
	}
	return fmt.Errorf("客户 BOM 只能引用本公司物料或同一客户物料；物料 %d 归属客户 %d", materialID, materialOwnerCustomerID)
}

func validateProductionBomDefaultGraphCandidate(ctx context.Context, q bomQueryer, schema string, candidateVersionID int64) error {
	return postgresbomgraph.ValidateCandidate(ctx, q, schema, candidateVersionID)
}

func validateProductionBomComponentsForPublish(ctx context.Context, q bomQueryer, schema string, versionID int64) error {
	var componentType string
	var componentID int64
	var exists bool
	var active bool
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT invalid.component_type, invalid.component_id, invalid.target_exists, invalid.target_active
		FROM (
			SELECT i.id,
			       CASE WHEN i.component_type IN ('product','finished_product') THEN 'product' ELSE 'material' END AS component_type,
			       CASE WHEN i.component_type IN ('product','finished_product') THEN COALESCE(i.component_product_id,0) ELSE COALESCE(i.material_id,0) END AS component_id,
			       CASE WHEN i.component_type IN ('product','finished_product') THEN p.id IS NOT NULL ELSE m.id IS NOT NULL END AS target_exists,
			       CASE WHEN i.component_type IN ('product','finished_product') THEN COALESCE(p.active,false) ELSE m.id IS NOT NULL AND m.deprecated_at IS NULL END AS target_active
			FROM %[1]s.production_bom_version_items i
			LEFT JOIN %[1]s.materials m ON i.component_type NOT IN ('product','finished_product') AND m.id=i.material_id
			LEFT JOIN %[1]s.products p ON i.component_type IN ('product','finished_product') AND p.id=i.component_product_id
			WHERE i.version_id=$1
		) invalid
		WHERE NOT invalid.target_exists OR NOT invalid.target_active
		ORDER BY invalid.id
		LIMIT 1
	`, schema), versionID).Scan(&componentType, &componentID, &exists, &active)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("component %s not found: %d", componentType, componentID)
	}
	if !active {
		return fmt.Errorf("component %s is inactive: %d", componentType, componentID)
	}
	return nil
}

func validateProductionBomComponentSpecsForPublish(ctx context.Context, q bomQueryer, schema string, versionID int64) error {
	var missingSpecItemID int64
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT i.id
		FROM %[1]s.production_bom_version_items i
		WHERE i.version_id=$1
		  AND i.component_type IN ('product','finished_product')
		  AND i.component_bom_spec_id<=0
		ORDER BY i.id LIMIT 1
	`, schema), versionID).Scan(&missingSpecItemID)
	if err == nil {
		return fmt.Errorf("product component requires component_bom_spec_id")
	}
	if err != pgx.ErrNoRows {
		return err
	}
	var itemID, componentSpecID, componentProductID int64
	var componentType string
	var specExists, ownerMatches, versionAvailable bool
	err = q.QueryRow(ctx, fmt.Sprintf(`
		SELECT i.id,i.component_type,i.component_product_id,i.component_bom_spec_id,
		       s.id IS NOT NULL,
		       s.id IS NOT NULL AND pb.output_type='product' AND pb.output_product_id=i.component_product_id,
		       s.id IS NOT NULL AND EXISTS(
		           SELECT 1
		           FROM %[1]s.production_bom_version_variants target_variant
		           JOIN %[1]s.production_bom_versions target_version ON target_version.id=target_variant.version_id
		           WHERE target_variant.bom_spec_id=s.id
		             AND (target_version.status='published' OR target_version.id=$1)
		       )
		FROM %[1]s.production_bom_version_items i
		LEFT JOIN %[1]s.production_bom_specs s ON s.id=i.component_bom_spec_id
		LEFT JOIN %[1]s.production_boms pb ON pb.id=s.bom_id
		WHERE i.version_id=$1
		  AND i.component_bom_spec_id>0
		  AND (
		      i.component_type NOT IN ('product','finished_product')
		      OR s.id IS NULL
		      OR pb.output_type<>'product'
		      OR pb.output_product_id<>i.component_product_id
		      OR NOT EXISTS(
		          SELECT 1
		          FROM %[1]s.production_bom_version_variants target_variant
		          JOIN %[1]s.production_bom_versions target_version ON target_version.id=target_variant.version_id
		          WHERE target_variant.bom_spec_id=s.id
		            AND (target_version.status='published' OR target_version.id=$1)
		      )
		  )
		ORDER BY i.id LIMIT 1
	`, schema), versionID).Scan(&itemID, &componentType, &componentProductID, &componentSpecID, &specExists, &ownerMatches, &versionAvailable)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if componentType != "product" && componentType != "finished_product" {
		return fmt.Errorf("component_bom_spec_id requires product component")
	}
	if !specExists {
		return fmt.Errorf("component BOM specification not found: %d", componentSpecID)
	}
	if !ownerMatches {
		return fmt.Errorf("component_bom_spec_id does not belong to component product %d", componentProductID)
	}
	if !versionAvailable {
		return fmt.Errorf("component BOM specification has no published version: %d", componentSpecID)
	}
	_ = itemID
	return nil
}

func (r Repository) validateProductionBomOutputTarget(ctx context.Context, q bomQueryer, outputType string, outputID int64, outputUnit string) error {
	outputUnit = strings.TrimSpace(outputUnit)
	if outputType == "material" {
		var inventoryUnit string
		var active bool
		if err := q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(NULLIF(unit,''),'unit'), deprecated_at IS NULL FROM %s.materials WHERE id=$1`, r.schema), outputID).Scan(&inventoryUnit, &active); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("output material not found")
			}
			return err
		}
		if !active {
			return fmt.Errorf("output material is inactive")
		}
		if strings.TrimSpace(inventoryUnit) != outputUnit {
			return fmt.Errorf("output_unit must match output material inventory unit")
		}
		return nil
	}
	products, err := listProductionBomProductOptions(ctx, q, r.schema, []int64{outputID})
	if err != nil {
		return err
	}
	for _, product := range products {
		if product.ID != outputID {
			continue
		}
		if strings.TrimSpace(product.InventoryUnit) != outputUnit {
			return fmt.Errorf("output_unit must match output product inventory unit")
		}
		return nil
	}
	return fmt.Errorf("output product not found or inactive")
}

func validateProductionBomRouteStandardCostCapacity(ctx context.Context, q bomQueryer, schema string, versionID int64) error {
	var processRouteID int64
	if err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(process_route_id,0)
		FROM %s.production_bom_versions
		WHERE id=$1
	`, schema), versionID).Scan(&processRouteID); err != nil {
		return err
	}
	if processRouteID <= 0 {
		return nil
	}
	issue, err := postgresinfra.FindStandardCostCapacityIssue(ctx, q, schema, processRouteID)
	if err != nil {
		return err
	}
	if issue != nil {
		return issue
	}
	return nil
}

func (r Repository) PublishProductionBomVersion(ctx context.Context, cmd bomapp.PublishProductionBomVersionCommand) error {
	return r.ValidateAndPublishProductionBomVersion(ctx, cmd)
}

func (r Repository) ValidateAndPublishProductionBomVersion(ctx context.Context, cmd bomapp.PublishProductionBomVersionCommand) error {
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if err := lockProductionBomDefaultGraphTx(ctx, tx, r.schema); err != nil {
		return err
	}
	var prelockOutputType string
	var prelockOutputID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(pb.output_type,''),'product'),
		       CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END
		FROM %s.production_bom_versions v
		JOIN %s.production_boms pb ON pb.id=v.bom_id
		WHERE v.id=$1 AND v.status='draft'
	`, r.schema, r.schema), cmd.VersionID).Scan(&prelockOutputType, &prelockOutputID); err != nil {
		return fmt.Errorf("production BOM version not found")
	}
	if prelockOutputType == "product" {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, prelockOutputID); err != nil {
			return err
		}
	}
	var lockedVersionID int64
	var lockedOutputType string
	var lockedOutputID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.id,
		       COALESCE(NULLIF(pb.output_type,''),'product'),
		       CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END
		FROM %s.production_bom_versions v
		JOIN %s.production_boms pb ON pb.id=v.bom_id
		WHERE v.id=$1 AND v.status='draft'
		FOR UPDATE OF v, pb
	`, r.schema, r.schema), cmd.VersionID).Scan(&lockedVersionID, &lockedOutputType, &lockedOutputID); err != nil {
		return fmt.Errorf("production BOM version not found")
	}
	if lockedOutputType != prelockOutputType || lockedOutputID != prelockOutputID {
		return fmt.Errorf("production BOM output changed concurrently; retry publish")
	}
	if lockedOutputType == "material" {
		var isSemi bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(is_semi_finished,false) FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL`, r.schema), lockedOutputID).Scan(&isSemi); err != nil {
			return err
		}
		if !isSemi {
			return fmt.Errorf("外购物料不能发布物料产出 BOM；请先将取得方式改为自制")
		}
	}
	if err := lockProductionBomPublishTargetsTx(ctx, tx, r.schema, lockedVersionID); err != nil {
		return err
	}
	if err := r.validateProductionBomVersionForPublish(ctx, tx, cmd); err != nil {
		return err
	}
	if err := r.publishProductionBomVersionTx(ctx, tx, cmd); err != nil {
		return err
	}
	if inheritedTx {
		return nil
	}
	return tx.Commit(ctx)
}

func lockProductionBomDefaultGraphTx(ctx context.Context, tx pgx.Tx, schema string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, schema+":production-bom-default-graph")
	return err
}

func lockProductionBomPublishTargetsTx(ctx context.Context, tx pgx.Tx, schema string, versionID int64) error {
	lockRows := func(query string) error {
		rows, err := tx.Query(ctx, query, versionID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	if err := lockRows(fmt.Sprintf(`
		WITH target_ids AS (
			SELECT pb.output_material_id AS id
			FROM %[1]s.production_bom_versions v
			JOIN %[1]s.production_boms pb ON pb.id=v.bom_id
			WHERE v.id=$1 AND pb.output_type='material' AND pb.output_material_id>0
			UNION
			SELECT i.material_id
			FROM %[1]s.production_bom_version_items i
			WHERE i.version_id=$1
			  AND i.component_type NOT IN ('product','finished_product')
			  AND i.material_id>0
		)
		SELECT m.id
		FROM %[1]s.materials m
		JOIN target_ids target ON target.id=m.id
		ORDER BY m.id
		FOR UPDATE OF m
	`, schema)); err != nil {
		return err
	}
	return lockRows(fmt.Sprintf(`
		WITH target_ids AS (
			SELECT pb.output_product_id AS id
			FROM %[1]s.production_bom_versions v
			JOIN %[1]s.production_boms pb ON pb.id=v.bom_id
			WHERE v.id=$1 AND COALESCE(NULLIF(pb.output_type,''),'product')='product' AND pb.output_product_id>0
			UNION
			SELECT i.component_product_id
			FROM %[1]s.production_bom_version_items i
			WHERE i.version_id=$1
			  AND i.component_type IN ('product','finished_product')
			  AND i.component_product_id>0
		)
		SELECT p.id
		FROM %[1]s.products p
		JOIN target_ids target ON target.id=p.id
		ORDER BY p.id
		FOR UPDATE OF p
	`, schema))
}

func (r Repository) publishProductionBomVersionTx(ctx context.Context, tx pgx.Tx, cmd bomapp.PublishProductionBomVersionCommand) error {
	var bomID int64
	var outputType string
	var specificationMode string
	var outputID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.bom_id,
		       COALESCE(NULLIF(pb.output_type,''),'product'),
		       COALESCE(NULLIF(pb.specification_mode,''),'single'),
		       CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END
		FROM %s.production_bom_versions v
		JOIN %s.production_boms pb ON pb.id=v.bom_id
		WHERE v.id=$1 AND v.status='draft'
	`, r.schema, r.schema), cmd.VersionID).Scan(&bomID, &outputType, &specificationMode, &outputID); err != nil {
		return fmt.Errorf("production BOM version not found")
	}
	if outputType == "product" && specificationMode == bomapp.ProductionBomSpecificationModeSpecGroup {
		if err := validateProductBOMVersionSpecGroupTx(ctx, tx, r.schema, outputID, cmd.VersionID); err != nil {
			return err
		}
	}
	var lockedBomID, lockedOutputID int64
	var lockedOutputType string
	var lockedSpecificationMode string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.bom_id,
		       COALESCE(NULLIF(pb.output_type,''),'product'),
		       COALESCE(NULLIF(pb.specification_mode,''),'single'),
		       CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END
		FROM %s.production_bom_versions v
		JOIN %s.production_boms pb ON pb.id=v.bom_id
		WHERE v.id=$1 AND v.status='draft'
		FOR UPDATE OF v, pb
	`, r.schema, r.schema), cmd.VersionID).Scan(&lockedBomID, &lockedOutputType, &lockedSpecificationMode, &lockedOutputID); err != nil {
		return fmt.Errorf("production BOM version not found")
	}
	if lockedBomID != bomID || lockedOutputType != outputType || lockedSpecificationMode != specificationMode || lockedOutputID != outputID {
		return fmt.Errorf("production BOM output changed concurrently; retry publish")
	}
	if outputType == "product" {
		var isCurrentDefaultBOM bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT EXISTS(
				SELECT 1
				FROM %s.production_bom_output_bindings
				WHERE output_type='product' AND output_id=$1 AND is_default=true AND bom_id=$2
			)
		`, r.schema), outputID, bomID).Scan(&isCurrentDefaultBOM); err != nil {
			return err
		}
		if isCurrentDefaultBOM {
			if err := postgresproductspecmigration.GuardDefaultProductBOMSwitchTx(ctx, tx, r.schema, outputID, bomID, cmd.VersionID); err != nil {
				return err
			}
		}
	}
	snapshotCount, err := refreshProductionBomVersionOperationCostSnapshotsTx(ctx, tx, r.schema, cmd.VersionID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET status='archived' WHERE bom_id=$1 AND status='published' AND id<>$2`, r.schema), bomID, cmd.VersionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET status='published', published_at=now(), published_by=$2 WHERE id=$1`, r.schema), cmd.VersionID, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.product_production_bom_bindings
		SET bom_version_id=$1, bound_at=now(), bound_by=$3
		WHERE bom_id=$2
	`, r.schema), cmd.VersionID, bomID, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_output_bindings
		SET bom_version_id=$1, updated_at=now(), updated_by=$3
		WHERE bom_id=$2
	`, r.schema), cmd.VersionID, bomID, strings.TrimSpace(cmd.Actor)); err != nil {
		return err
	}
	if outputType == "material" && postgresinfra.AutomaticMaterialBomDefaultAllowed(ctx) {
		var inserted bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.production_bom_output_bindings(output_type, output_id, bom_id, bom_version_id, is_default, updated_at, updated_by)
			VALUES('material',$1,$2,$3,true,now(),$4)
			ON CONFLICT(output_type, output_id) DO NOTHING
			RETURNING true
		`, r.schema), outputID, bomID, cmd.VersionID, strings.TrimSpace(cmd.Actor)).Scan(&inserted)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if inserted {
			if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "material", &outputID, "set_default_production_bom", postgresinfra.StrPtr("default_production_bom_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", bomID)), postgresinfra.AuditMeta{"output_type": outputType, "output_id": outputID, "production_bom_id": bomID, "production_bom_version_id": cmd.VersionID, "automatic": true, "reason": "first_published_material_bom"}); err != nil {
				return err
			}
		}
	}
	if outputType == "product" {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.product_production_configs
			SET production_bom_version_id=0, updated_at=now(), updated_by=$2
			WHERE production_bom_id=$1
		`, r.schema), bomID, strings.TrimSpace(cmd.Actor)); err != nil {
			return err
		}
		if r.refreshPrivateProcessing != nil {
			if err := r.refreshPrivateProcessing(ctx, tx, outputID, cmd.VersionID, cmd.Actor); err != nil {
				return err
			}
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "production_bom_version", &cmd.VersionID, "publish_production_bom_version", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("published"), postgresinfra.AuditMeta{"bom_id": bomID, "version_id": cmd.VersionID, "output_type": outputType, "specification_mode": specificationMode, "output_id": outputID, "operation_cost_snapshot_count": snapshotCount}); err != nil {
		return err
	}
	return nil
}

func refreshProductionBomVersionOperationCostSnapshotsTx(ctx context.Context, tx pgx.Tx, schema string, versionID int64) (int, error) {
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_bom_version_operation_costs WHERE version_id=$1`, schema), versionID); err != nil {
		return 0, err
	}
	var routeID int64
	var unit, routeName string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(v.process_route_id,0),COALESCE(NULLIF(v.output_unit,''),'unit'),COALESCE(pr.name,'') FROM %[1]s.production_bom_versions v LEFT JOIN %[1]s.process_routes pr ON pr.id=v.process_route_id WHERE v.id=$1`, schema), versionID).Scan(&routeID, &unit, &routeName); err != nil {
		return 0, err
	}
	count, err := snapshotBomOperationRouteTx(ctx, tx, schema, versionID, 0, routeID, unit, routeName)
	if err != nil {
		return 0, err
	}
	var hasVariants bool
	if err = tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".production_bom_version_variants").Scan(&hasVariants); err != nil {
		return 0, err
	}
	if !hasVariants {
		return count, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT v.id,COALESCE(v.process_route_id,0),COALESCE(NULLIF(v.inventory_unit,''),'unit'),COALESCE(pr.name,'') FROM %[1]s.production_bom_version_variants v LEFT JOIN %[1]s.process_routes pr ON pr.id=v.process_route_id WHERE v.version_id=$1 ORDER BY v.id`, schema), versionID)
	if err != nil {
		return 0, err
	}
	type route struct {
		id, routeID int64
		unit, name  string
	}
	var routes []route
	for rows.Next() {
		var x route
		if err = rows.Scan(&x.id, &x.routeID, &x.unit, &x.name); err != nil {
			rows.Close()
			return 0, err
		}
		routes = append(routes, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, x := range routes {
		n, e := snapshotBomOperationRouteTx(ctx, tx, schema, versionID, x.id, x.routeID, x.unit, x.name)
		if e != nil {
			return 0, e
		}
		if n == 0 {
			// No configured route means no operation cost; a selected route with
			// no steps is retained but marked unresolved for price calculation.
			if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_version_operation_costs(version_id,variant_id,operation_name,cost_method,operation_cost_unit,cost_unavailable) VALUES($1,$2,'无工序','time',$3,$4)`, schema), versionID, x.id, x.unit, x.routeID > 0); err != nil {
				return 0, err
			}
			n = 1
		}
		count += n
	}
	return count, nil
}

// ValidateOperationCostForOutput checks all route capacities and cost units using
// the same calculation that will be frozen when the actual BOM is published.
func ValidateOperationCostForOutput(ctx context.Context, tx pgx.Tx, schema string, routeID int64, outputUnit string) error {
	_, err := snapshotBomOperationRouteTx(ctx, tx, schema, 0, 0, routeID, outputUnit, "")
	return err
}

func snapshotBomOperationRouteTx(ctx context.Context, tx pgx.Tx, schema string, versionID, variantID, processRouteID int64, outputUnit, processRouteName string) (int, error) {
	if processRouteID <= 0 {
		return 0, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT pro.seq,
		       pro.operation_id,
		       COALESCE(NULLIF(pro.operation,''), NULLIF(o.name,''), '工序') AS operation_name,
		       COALESCE(c.workstation_id,0) AS workstation_id,
		       COALESCE(w.name,'') AS workstation_name,
		       COALESCE(c.id,0) AS workstation_capacity_id,
		       COALESCE(c.name,'') AS capacity_name,
		       COALESCE(c.status,'') AS capacity_status,
		       COALESCE(w.status,'') AS workstation_status,
		       COALESCE(NULLIF(w.hourly_rate,0), c.hourly_rate, 0)::float8 AS hourly_rate,
		       COALESCE(c.standard_minutes,0)::float8 AS standard_minutes,
		       COALESCE(c.batch_size_qty,0)::float8 AS batch_size_qty,
		       COALESCE(c.batch_size_unit,'') AS batch_size_unit,
		       COALESCE(NULLIF(c.cost_method,''),'time') AS cost_method,
		       COALESCE(c.piece_rate,0)::float8 AS piece_rate,
		       COALESCE(wo.operation_id,0) AS applicable_operation_id,
		       COALESCE(pro.standard_cost_capacity_id,0) AS standard_cost_capacity_id,
               COALESCE(NULLIF(to_jsonb(c)->>'scheduling_mode',''),'batch'),
               COALESCE(NULLIF(to_jsonb(c)->>'throughput_per_hour',''),'0')::float8
		FROM %[1]s.process_route_operations pro
		LEFT JOIN %[1]s.manufacturing_operations o ON o.id=pro.operation_id
		LEFT JOIN %[1]s.manufacturing_workstation_capacities c ON c.id=pro.standard_cost_capacity_id
		LEFT JOIN %[1]s.manufacturing_workstations w ON w.id=c.workstation_id
		LEFT JOIN %[1]s.manufacturing_workstation_operations wo ON wo.workstation_id=w.id AND wo.operation_id=pro.operation_id
		WHERE pro.route_id=$1
		ORDER BY pro.seq, pro.id
	`, schema), processRouteID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type operationCostSnapshot struct {
		seq               int
		operationID       int64
		operationName     string
		workstationID     int64
		workstationName   string
		capacityID        int64
		capacityName      string
		hourlyRate        float64
		standardMinutes   float64
		batchSizeQty      float64
		batchSizeUnit     string
		costMethod        string
		pieceRate         float64
		rateUnit          string
		schedulingMode    string
		throughput        float64
		costUnavailable   bool
		unitCost          float64
		operationCostUnit string
	}
	var snapshots []operationCostSnapshot
	for rows.Next() {
		var seq int
		var operationID int64
		var operationName string
		var workstationID int64
		var workstationName string
		var capacityID int64
		var capacityName string
		var capacityStatus string
		var workstationStatus string
		var hourlyRate float64
		var standardMinutes float64
		var batchSizeQty float64
		var batchSizeUnit string
		var costMethod string
		var pieceRate float64
		var applicableOperationID int64
		var standardCostCapacityID int64
		var schedulingMode string
		var throughput float64
		if err := rows.Scan(&seq, &operationID, &operationName, &workstationID, &workstationName, &capacityID, &capacityName, &capacityStatus, &workstationStatus, &hourlyRate, &standardMinutes, &batchSizeQty, &batchSizeUnit, &costMethod, &pieceRate, &applicableOperationID, &standardCostCapacityID, &schedulingMode, &throughput); err != nil {
			return 0, err
		}
		if standardCostCapacityID <= 0 || capacityID <= 0 || capacityStatus != "active" || workstationID <= 0 || workstationStatus != "active" || applicableOperationID <= 0 {
			return 0, postgresinfra.StandardCostCapacityIssue{
				RouteID:               processRouteID,
				RouteName:             processRouteName,
				Sequence:              seq,
				OperationID:           operationID,
				OperationName:         operationName,
				CapacityID:            standardCostCapacityID,
				CapacityName:          capacityName,
				CapacityStatus:        capacityStatus,
				WorkstationID:         workstationID,
				WorkstationName:       workstationName,
				WorkstationStatus:     workstationStatus,
				WorkstationApplicable: applicableOperationID > 0,
			}
		}
		unitCost, operationCostUnit, costUnavailable, ok := calculateConfiguredBomOperationSnapshotCost(schedulingMode, throughput, costMethod, pieceRate, hourlyRate, standardMinutes, batchSizeQty, batchSizeUnit, outputUnit)
		if !ok {
			if normalizeBomOperationCostMethod(costMethod) == "piece" {
				return 0, fmt.Errorf("计件成本必须大于 0")
			}
			return 0, fmt.Errorf("工序成本批量单位 %s 不能换算为 BOM 产出库存单位 %s", strings.TrimSpace(batchSizeUnit), strings.TrimSpace(outputUnit))
		}
		snapshots = append(snapshots, operationCostSnapshot{
			seq:               seq,
			operationID:       operationID,
			operationName:     operationName,
			workstationID:     workstationID,
			workstationName:   workstationName,
			capacityID:        capacityID,
			capacityName:      capacityName,
			hourlyRate:        hourlyRate,
			standardMinutes:   standardMinutes,
			batchSizeQty:      batchSizeQty,
			batchSizeUnit:     batchSizeUnit,
			costMethod:        normalizeBomOperationCostMethod(costMethod),
			pieceRate:         pieceRate,
			rateUnit:          bomOperationCostRateUnit(costMethod),
			schedulingMode:    schedulingMode,
			throughput:        throughput,
			costUnavailable:   costUnavailable,
			unitCost:          unitCost,
			operationCostUnit: operationCostUnit,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if versionID == 0 {
		return len(snapshots), nil
	}
	for _, snapshot := range snapshots {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.production_bom_version_operation_costs(
				version_id,operation_id,operation_name,workstation_id,workstation_name,
				workstation_capacity_id,capacity_name,hourly_rate_snapshot,standard_minutes_snapshot,
				batch_size_qty_snapshot,batch_size_unit_snapshot,cost_method,piece_rate_snapshot,rate_unit_snapshot,
				operation_unit_cost,operation_cost_unit,sort_order,created_at,cost_unavailable,scheduling_mode_snapshot,throughput_per_hour_snapshot,variant_id
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now(),$18,$19,$20,$21)
		`, schema), versionID, snapshot.operationID, snapshot.operationName, snapshot.workstationID, snapshot.workstationName, snapshot.capacityID, snapshot.capacityName, snapshot.hourlyRate, snapshot.standardMinutes, snapshot.batchSizeQty, snapshot.batchSizeUnit, snapshot.costMethod, snapshot.pieceRate, snapshot.rateUnit, snapshot.unitCost, snapshot.operationCostUnit, snapshot.seq, snapshot.costUnavailable, snapshot.schedulingMode, snapshot.throughput, variantID); err != nil {
			return 0, err
		}
	}
	return len(snapshots), nil
}

func calculateConfiguredBomOperationSnapshotCost(mode string, throughput float64, costMethod string, pieceRate, hourlyRate, standardMinutes, batchQty float64, batchUnit, outputUnit string) (float64, string, bool, bool) {
	if mode != "quantity" || normalizeBomOperationCostMethod(costMethod) == "piece" {
		cost, unit, ok := calculateBomOperationSnapshotCost(costMethod, pieceRate, hourlyRate, standardMinutes, batchQty, batchUnit, outputUnit)
		return cost, unit, false, ok
	}
	qty, ok := convertBomOperationBatchQty(1, batchUnit, outputUnit)
	if !ok || qty <= 0 {
		return 0, "", false, false
	}
	if throughput <= 0 {
		return 0, outputUnit, true, true
	}
	return math.Round(hourlyRate/throughput/qty*10000) / 10000, outputUnit, false, true
}

func calculateBomOperationSnapshotCost(costMethod string, pieceRate float64, hourlyRate float64, standardMinutes float64, batchSizeQty float64, batchSizeUnit string, outputUnit string) (float64, string, bool) {
	if normalizeBomOperationCostMethod(costMethod) == "piece" {
		if pieceRate <= 0 {
			return 0, "", false
		}
		return pieceRate, "sales_spec_count", true
	}
	outputBatchQty, ok := convertBomOperationBatchQty(batchSizeQty, batchSizeUnit, outputUnit)
	if !ok || outputBatchQty <= 0 {
		return 0, "", false
	}
	unitCost := 0.0
	if hourlyRate > 0 && standardMinutes > 0 {
		unitCost = hourlyRate * standardMinutes / 60 / outputBatchQty
	}
	return unitCost, strings.TrimSpace(outputUnit), true
}

func normalizeBomOperationCostMethod(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "piece") {
		return "piece"
	}
	return "time"
}

func bomOperationCostRateUnit(costMethod string) string {
	if normalizeBomOperationCostMethod(costMethod) == "piece" {
		return "sales_spec_count"
	}
	return "hour"
}

func convertBomOperationBatchQty(qty float64, sourceUnit string, targetUnit string) (float64, bool) {
	sourceUnit = normalizeBomOperationUnit(sourceUnit)
	targetUnit = normalizeBomOperationUnit(targetUnit)
	if qty <= 0 || sourceUnit == "" || targetUnit == "" {
		return 0, false
	}
	if sourceUnit == targetUnit {
		return qty, true
	}
	sourceFactor := bomOperationWeightKgFactor(sourceUnit)
	targetFactor := bomOperationWeightKgFactor(targetUnit)
	if sourceFactor <= 0 || targetFactor <= 0 {
		return 0, false
	}
	return qty * sourceFactor / targetFactor, true
}

func normalizeBomOperationUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "公斤", "千克", "kg":
		return "kg"
	case "克", "g":
		return "g"
	case "磅", "lb", "lbs":
		return "lb"
	default:
		return strings.TrimSpace(unit)
	}
}

func bomOperationWeightKgFactor(unit string) float64 {
	switch normalizeBomOperationUnit(unit) {
	case "kg":
		return 1
	case "g":
		return 0.001
	case "lb":
		return 0.453592
	default:
		return 0
	}
}

func (r Repository) BindProductProductionBom(ctx context.Context, cmd bomapp.BindProductProductionBomCommand) (bomapp.ProductProductionBomBinding, error) {
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductProductionBomBinding{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if err := lockProductionBomDefaultGraphTx(ctx, tx, r.schema); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	var latestVersionID int64
	var versionNo, specificationMode string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.id, COALESCE(v.version_no,''), COALESCE(NULLIF(pb.specification_mode,''),'single')
		FROM %s.production_boms pb
		JOIN LATERAL (
			SELECT id, version_no, published_at, created_at
			FROM %s.production_bom_versions
			WHERE bom_id=pb.id AND status='published'
			ORDER BY published_at DESC NULLS LAST, created_at DESC, id DESC
			LIMIT 1
		) v ON true
		WHERE pb.id=$1
		  AND COALESCE(NULLIF(pb.output_type,''),'product')='product'
		  AND pb.output_product_id=$2
		  AND (pb.status='active' OR COALESCE(NULLIF(pb.status,''),'active')='active')
	`, r.schema, r.schema), cmd.BomID, cmd.ProductID).Scan(&latestVersionID, &versionNo, &specificationMode); err != nil {
		return bomapp.ProductProductionBomBinding{}, fmt.Errorf("published production BOM version not found")
	}
	if cmd.BomVersionID > 0 && cmd.BomVersionID != latestVersionID {
		return bomapp.ProductProductionBomBinding{}, fmt.Errorf("default production BOM always uses latest published version")
	}
	if specificationMode == bomapp.ProductionBomSpecificationModeSpecGroup {
		if err := validateProductBOMVersionSpecGroupTx(ctx, tx, r.schema, cmd.ProductID, latestVersionID); err != nil {
			return bomapp.ProductProductionBomBinding{}, err
		}
	}
	if err := validateProductionBomDefaultGraphCandidate(ctx, tx, r.schema, latestVersionID); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if err := postgresproductspecmigration.GuardDefaultProductBOMSwitchTx(ctx, tx, r.schema, cmd.ProductID, cmd.BomID, latestVersionID); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	identityMode, err := postgresproductspecmigration.SetProductIdentityModeForDefaultBOMTx(ctx, tx, r.schema, cmd.ProductID, cmd.BomID)
	if err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_production_configs(
			product_id,
			production_bom_id,
			production_bom_version_id,
			process_route_id,
			industry_field_template_id,
			expected_loss_rate,
			note,
			created_by,
			updated_by
		)
		VALUES($1,$2,$3,0,0,0,'',$4,$4)
		ON CONFLICT (product_id) DO UPDATE SET
			production_bom_id=excluded.production_bom_id,
			production_bom_version_id=excluded.production_bom_version_id,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema), cmd.ProductID, cmd.BomID, int64(0), strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_production_bom_bindings(product_id, bom_id, bom_version_id, bound_at, bound_by)
		VALUES($1,$2,$3,now(),$4)
		ON CONFLICT (product_id) DO UPDATE SET bom_id=excluded.bom_id, bom_version_id=excluded.bom_version_id, bound_at=now(), bound_by=excluded.bound_by
	`, r.schema), cmd.ProductID, cmd.BomID, latestVersionID, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_output_bindings(output_type, output_id, bom_id, bom_version_id, is_default, updated_at, updated_by)
		VALUES('product',$1,$2,$3,true,now(),$4)
		ON CONFLICT(output_type, output_id) DO UPDATE SET
			bom_id=excluded.bom_id,
			bom_version_id=excluded.bom_version_id,
			is_default=true,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema), cmd.ProductID, cmd.BomID, latestVersionID, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "product", &cmd.ProductID, "set_default_production_bom", postgresinfra.StrPtr("default_production_bom_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.BomID)), postgresinfra.AuditMeta{"product_id": cmd.ProductID, "production_bom_id": cmd.BomID, "production_bom_version_id": latestVersionID, "production_bom_version_no": versionNo, "specification_mode": specificationMode, "spec_identity_mode": identityMode}); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if r.refreshPrivateProcessing != nil {
		if err := r.refreshPrivateProcessing(ctx, tx, cmd.ProductID, latestVersionID, cmd.Actor); err != nil {
			return bomapp.ProductProductionBomBinding{}, err
		}
	}
	if inheritedTx {
		return bomapp.ProductProductionBomBinding{ProductID: cmd.ProductID, BomID: cmd.BomID, BomVersionID: latestVersionID, LatestBomVersionID: latestVersionID, LatestBomVersionNo: versionNo, IsLatestBomVersion: true}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	binding, ok, err := productionBomBindingForProduct(ctx, r.pool, r.schema, cmd.ProductID)
	if err != nil {
		return bomapp.ProductProductionBomBinding{}, err
	}
	if !ok {
		return bomapp.ProductProductionBomBinding{}, fmt.Errorf("production BOM binding not found")
	}
	return binding, nil
}

func (r Repository) ResolveDefaultPublishedOutputBom(ctx context.Context, outputType string, outputID int64) (bomapp.ProductionBomOutputBinding, error) {
	outputType = strings.ToLower(strings.TrimSpace(outputType))
	if (outputType != "product" && outputType != "material") || outputID <= 0 {
		return bomapp.ProductionBomOutputBinding{}, fmt.Errorf("invalid output binding")
	}
	var row bomapp.ProductionBomOutputBinding
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT ob.output_type, ob.output_id, ob.bom_id, ob.bom_version_id, ob.is_default
		FROM %[1]s.production_bom_output_bindings ob
		JOIN %[1]s.production_boms pb ON pb.id=ob.bom_id
		JOIN %[1]s.production_bom_versions v ON v.id=ob.bom_version_id AND v.bom_id=pb.id
		LEFT JOIN %[1]s.materials om ON ob.output_type='material' AND om.id=ob.output_id
		LEFT JOIN %[1]s.products op ON ob.output_type='product' AND op.id=ob.output_id
		WHERE ob.output_type=$1
		  AND ob.output_id=$2
		  AND ob.is_default=true
		  AND pb.output_type=ob.output_type
		  AND CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END=ob.output_id
		  AND COALESCE(NULLIF(pb.status,''),'active')='active'
		  AND v.status='published'
		  AND ((ob.output_type='material' AND om.id IS NOT NULL AND om.deprecated_at IS NULL)
		       OR (ob.output_type='product' AND op.id IS NOT NULL AND COALESCE(op.active,true)=true))
	`, r.schema), outputType, outputID).Scan(&row.OutputType, &row.OutputID, &row.BomID, &row.BomVersionID, &row.IsDefault); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	return row, nil
}

func (r Repository) BindProductionBomOutput(ctx context.Context, cmd bomapp.BindProductionBomOutputCommand) (bomapp.ProductionBomOutputBinding, error) {
	outputType := strings.ToLower(strings.TrimSpace(cmd.OutputType))
	if (outputType != "product" && outputType != "material") || cmd.OutputID <= 0 || cmd.BomID <= 0 {
		return bomapp.ProductionBomOutputBinding{}, fmt.Errorf("invalid output binding")
	}
	tx, inheritedTx := postgresinfra.TransactionFromContext(ctx)
	var err error
	if !inheritedTx {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if outputType == "material" {
		var isSemi bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(is_semi_finished,false) FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL`, r.schema), cmd.OutputID).Scan(&isSemi); err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
		if !isSemi {
			return bomapp.ProductionBomOutputBinding{}, fmt.Errorf("外购物料不能绑定物料产出 BOM；请先将取得方式改为自制")
		}
	}
	if err := lockProductionBomDefaultGraphTx(ctx, tx, r.schema); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	var latestVersionID int64
	var specificationMode string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.id, COALESCE(NULLIF(pb.specification_mode,''),'single')
		FROM %[1]s.production_boms pb
		JOIN LATERAL (
			SELECT id
			FROM %[1]s.production_bom_versions
			WHERE bom_id=pb.id AND status='published'
			ORDER BY published_at DESC NULLS LAST, created_at DESC, id DESC
			LIMIT 1
		) v ON true
		WHERE pb.id=$1
		  AND pb.output_type=$2
		  AND CASE WHEN pb.output_type='material' THEN pb.output_material_id ELSE pb.output_product_id END=$3
		  AND COALESCE(NULLIF(pb.status,''),'active')='active'
		FOR UPDATE OF pb
	`, r.schema), cmd.BomID, outputType, cmd.OutputID).Scan(&latestVersionID, &specificationMode); err != nil {
		return bomapp.ProductionBomOutputBinding{}, fmt.Errorf("published production BOM version not found")
	}
	if cmd.BomVersionID > 0 && cmd.BomVersionID != latestVersionID {
		return bomapp.ProductionBomOutputBinding{}, fmt.Errorf("default production BOM always uses latest published version")
	}
	if outputType == "product" && specificationMode == bomapp.ProductionBomSpecificationModeSpecGroup {
		if err := validateProductBOMVersionSpecGroupTx(ctx, tx, r.schema, cmd.OutputID, latestVersionID); err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
	}
	if err := validateProductionBomDefaultGraphCandidate(ctx, tx, r.schema, latestVersionID); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	if outputType == "product" {
		if err := postgresproductspecmigration.GuardDefaultProductBOMSwitchTx(ctx, tx, r.schema, cmd.OutputID, cmd.BomID, latestVersionID); err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
	}
	identityMode := ""
	if outputType == "product" {
		identityMode, err = postgresproductspecmigration.SetProductIdentityModeForDefaultBOMTx(ctx, tx, r.schema, cmd.OutputID, cmd.BomID)
		if err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_bom_output_bindings(output_type, output_id, bom_id, bom_version_id, is_default, updated_at, updated_by)
		VALUES($1,$2,$3,$4,true,now(),$5)
		ON CONFLICT(output_type, output_id) DO UPDATE SET
			bom_id=excluded.bom_id,
			bom_version_id=excluded.bom_version_id,
			is_default=true,
			updated_at=now(),
			updated_by=excluded.updated_by
	`, r.schema), outputType, cmd.OutputID, cmd.BomID, latestVersionID, strings.TrimSpace(cmd.Actor)); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	if outputType == "product" {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.product_production_bom_bindings(product_id, bom_id, bom_version_id, bound_at, bound_by)
			VALUES($1,$2,$3,now(),$4)
			ON CONFLICT(product_id) DO UPDATE SET bom_id=excluded.bom_id, bom_version_id=excluded.bom_version_id, bound_at=now(), bound_by=excluded.bound_by
		`, r.schema), cmd.OutputID, cmd.BomID, latestVersionID, strings.TrimSpace(cmd.Actor)); err != nil {
			return bomapp.ProductionBomOutputBinding{}, err
		}
		if r.refreshPrivateProcessing != nil {
			if err := r.refreshPrivateProcessing(ctx, tx, cmd.OutputID, latestVersionID, cmd.Actor); err != nil {
				return bomapp.ProductionBomOutputBinding{}, err
			}
		}
	}
	entityType := outputType
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, entityType, &cmd.OutputID, "set_default_production_bom", postgresinfra.StrPtr("default_production_bom_id"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", cmd.BomID)), postgresinfra.AuditMeta{"output_type": outputType, "output_id": cmd.OutputID, "production_bom_id": cmd.BomID, "production_bom_version_id": latestVersionID, "specification_mode": specificationMode, "spec_identity_mode": identityMode}); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	if inheritedTx {
		return bomapp.ProductionBomOutputBinding{OutputType: outputType, OutputID: cmd.OutputID, BomID: cmd.BomID, BomVersionID: latestVersionID, IsDefault: true}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return bomapp.ProductionBomOutputBinding{}, err
	}
	return bomapp.ProductionBomOutputBinding{OutputType: outputType, OutputID: cmd.OutputID, BomID: cmd.BomID, BomVersionID: latestVersionID, IsDefault: true}, nil
}

func productionBomSummarySQL(schema, where string) string {
	return fmt.Sprintf(`
		SELECT pb.id,
		       COALESCE(pb.code,''),
		       COALESCE(pb.name,''),
		       COALESCE(NULLIF(pb.output_type,''),'product'),
		       COALESCE(NULLIF(pb.specification_mode,''),'single'),
		       CASE WHEN pb.output_type='material' THEN COALESCE(pb.output_material_id,0) ELSE COALESCE(pb.output_product_id,0) END,
		       CASE WHEN pb.output_type='material' THEN COALESCE(om.name,'') ELSE COALESCE(op.name,'') END,
		       CASE WHEN pb.output_type='material' THEN COALESCE(om.code,'') ELSE CASE WHEN COALESCE(pb.output_product_id,0)>0 THEN 'SKU-' || lpad(pb.output_product_id::text,6,'0') ELSE '' END END,
		       COALESCE(NULLIF(latest.output_unit,''),'unit'),
		       COALESCE(pb.output_product_id,0),
		       COALESCE(op.name,''),
		       CASE WHEN COALESCE(pb.output_product_id,0)>0 THEN 'SKU-' || lpad(pb.output_product_id::text,6,'0') ELSE '' END,
		       COALESCE(pb.output_material_id,0),
		       COALESCE(om.name,''),
		       COALESCE(om.code,''),
		       COALESCE(bga.group_id,0),
		       CASE WHEN ownership.customer_id=0 THEN COALESCE(bg.name,'') ELSE COALESCE(cat.root_name,'') END,
		       COALESCE(bga.group_item_id,0),
		       CASE WHEN ownership.customer_id=0 THEN COALESCE(item.name,'') WHEN bga.group_item_id>0 THEN COALESCE(cat.leaf_name,'') ELSE '' END,
		       ownership.customer_id, CASE WHEN ownership.customer_id=0 THEN '本公司' WHEN ownership.customer_id IS NULL THEN '归属待确认' ELSE COALESCE(c.name,'客户 #'||ownership.customer_id::text) END,
		       CASE WHEN ownership.customer_id=0 THEN concat_ws(' / ',bg.name,factory.path) ELSE COALESCE(cat.path,'') END, COALESCE(cat.node_id,0),
		       COALESCE(NULLIF(pb.status,''),'active'),
		       COALESCE(latest.id,0),
		       COALESCE(latest.version_no,''),
			       COALESCE(latest.status,'') AS latest_version_status,
			       COALESCE(usable.process_route_id,0) AS process_route_id,
			       COALESCE(route.name,'') AS process_route_name,
			       COALESCE(usable.id,0)>0 AS is_latest_usable,
			       COALESCE(latest.yield_rate,0)::float8,
		       COALESCE((
		           SELECT COUNT(*)
		           FROM %[1]s.production_bom_output_bindings b
		           WHERE b.bom_id=pb.id
		       ),0),
		       COALESCE(to_char(pb.updated_at,'YYYY-MM-DD HH24:MI'),'-')
		FROM %[1]s.production_boms pb
		LEFT JOIN %[1]s.products op ON op.id=pb.output_product_id
		LEFT JOIN %[1]s.materials om ON om.id=pb.output_material_id
		LEFT JOIN LATERAL (SELECT %[3]s AS customer_id) ownership ON true
		LEFT JOIN %[1]s.customers c ON c.id=ownership.customer_id
		LEFT JOIN %[1]s.business_group_assignments bga ON bga.object_id=pb.id AND lower(bga.usage_key)='production_bom' AND lower(bga.object_key)='production_bom'
		LEFT JOIN %[1]s.business_groups bg ON bg.id=bga.group_id
		LEFT JOIN %[1]s.business_group_items item ON item.id=bga.group_item_id
			LEFT JOIN LATERAL (
			WITH RECURSIVE nodes AS (
				SELECT n.*,ARRAY[n.id] seen FROM %[1]s.customer_product_catalog_nodes n
				WHERE n.customer_id=ownership.customer_id AND n.source_group_id=bga.group_id AND n.source_item_id=bga.group_item_id
				UNION ALL
				SELECT p.*,n.seen||p.id FROM nodes n JOIN %[1]s.customer_product_catalog_nodes p
				ON p.customer_id=n.customer_id AND p.source_group_id=n.source_group_id AND p.source_item_id=n.parent_source_item_id
				WHERE n.source_item_id<>0 AND NOT p.id=ANY(n.seen)
			) SELECT string_agg(name,' / ' ORDER BY cardinality(seen) DESC) path,
				max(name) FILTER(WHERE source_item_id=0) root_name, max(name) FILTER(WHERE cardinality(seen)=1) leaf_name,
				max(id) FILTER(WHERE cardinality(seen)=1) node_id FROM nodes
		) cat ON ownership.customer_id>0
		LEFT JOIN LATERAL (
			WITH RECURSIVE parents AS (
				SELECT item.id,item.parent_id,item.name,ARRAY[item.id] seen WHERE item.id IS NOT NULL AND ownership.customer_id=0
				UNION ALL SELECT p.id,p.parent_id,p.name,parents.seen||p.id FROM parents JOIN %[1]s.business_group_items p
				ON p.id=parents.parent_id AND p.group_id=bga.group_id WHERE NOT p.id=ANY(parents.seen)
			) SELECT string_agg(name,' / ' ORDER BY cardinality(seen) DESC) path FROM parents
		) factory ON ownership.customer_id=0
		LEFT JOIN LATERAL (
				SELECT id, version_no, status, yield_rate, output_unit
			FROM %[1]s.production_bom_versions v
			WHERE v.bom_id=pb.id AND v.status IN ('draft','published')
			ORDER BY CASE WHEN v.status='draft' THEN 0 ELSE 1 END,
			         v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
				LIMIT 1
			) latest ON true
			LEFT JOIN LATERAL (
				SELECT id, version_no, status, yield_rate, process_route_id
				FROM %[1]s.production_bom_versions v
				WHERE v.bom_id=pb.id AND v.status='published'
				ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
				LIMIT 1
			) usable ON true
			LEFT JOIN %[1]s.process_routes route ON route.id=usable.process_route_id
			WHERE %[2]s
	`, schema, where, postgresinfra.ProductionBomOwnerSQL)
}

func scanProductionBomSummaries(rows pgx.Rows) ([]bomapp.ProductionBomSummary, error) {
	defer rows.Close()
	out := make([]bomapp.ProductionBomSummary, 0)
	for rows.Next() {
		var row bomapp.ProductionBomSummary
		if err := rows.Scan(
			&row.ID,
			&row.Code,
			&row.Name,
			&row.OutputType,
			&row.SpecificationMode,
			&row.OutputID,
			&row.OutputName,
			&row.OutputCode,
			&row.OutputUnit,
			&row.OutputProductID,
			&row.OutputProductName,
			&row.OutputProductCode,
			&row.OutputMaterialID,
			&row.OutputMaterialName,
			&row.OutputMaterialCode,
			&row.BusinessGroupID,
			&row.BusinessGroupName,
			&row.GroupItemID,
			&row.GroupItemName,
			&row.OwnerCustomerID, &row.OwnerName, &row.ClassificationPath, &row.CustomerCatalogNodeID,
			&row.Status,
			&row.LatestVersionID,
			&row.LatestVersionNo,
			&row.LatestVersionStatus,
			&row.ProcessRouteID,
			&row.ProcessRouteName,
			&row.IsLatestUsable,
			&row.ExpectedYieldRate,
			&row.ReferenceProductCount,
			&row.UpdatedAt,
		); err != nil {
			return nil, err
		}
		row.GroupID = row.BusinessGroupID
		row.GroupName = row.BusinessGroupName
		row.GroupCategoryID = row.GroupItemID
		row.GroupCategoryName = row.GroupItemName
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) productionBomSummaryByID(ctx context.Context, id int64) (bomapp.ProductionBomSummary, error) {
	rows, err := r.pool.Query(ctx, productionBomSummarySQL(r.schema, "pb.id=$1"), id)
	if err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	rowsOut, err := scanProductionBomSummaries(rows)
	if err != nil {
		return bomapp.ProductionBomSummary{}, err
	}
	if len(rowsOut) == 0 {
		return bomapp.ProductionBomSummary{}, pgx.ErrNoRows
	}
	return rowsOut[0], nil
}

func (r Repository) listProductionBomVersions(ctx context.Context, bomID int64) ([]bomapp.ProductionBomVersion, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH latest AS (
			SELECT id
			FROM %[1]s.production_bom_versions
			WHERE bom_id=$1 AND status='published'
			ORDER BY published_at DESC NULLS LAST, id DESC
			LIMIT 1
		)
		SELECT v.id, v.bom_id, COALESCE(v.version_no,''), COALESCE(v.status,'draft'), COALESCE(v.yield_rate,0.8)::float8,
		       COALESCE(v.output_qty,1)::float8,
		       COALESCE(NULLIF(v.output_unit,''),'unit'),
		       COALESCE(v.material_loss_rate,0)::float8,
		       COALESCE((SELECT COUNT(*) FROM %[1]s.production_bom_version_items i WHERE i.version_id=v.id),0),
		       COALESCE(v.note,''),
		       COALESCE(v.special_attrs_schema_json::text,'[]'),
		       COALESCE(v.special_attrs_json::text,'{}'),
		       COALESCE(v.process_route_id,0),
		       COALESCE(route.name,''),
		       COALESCE(to_char(v.created_at,'YYYY-MM-DD HH24:MI'),'-'),
		       COALESCE(to_char(v.published_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(NULLIF(v.main_input_component_type,''),'material'),
		       COALESCE(v.main_input_material_id,0),
		       COALESCE(v.main_input_product_id,0),
		       COALESCE(v.main_input_bom_spec_id,0),
		       COALESCE(source_template.template_id,0), COALESCE(v.source_spec_template_version_id,0), COALESCE(source_template.version_no,''),
		       COALESCE(latest_template.id,0), COALESCE(latest_template.version_no,''),
		       v.id=COALESCE((SELECT id FROM latest),0),
		       v.status='published' AND v.id=COALESCE((SELECT id FROM latest),0)
		FROM %[1]s.production_bom_versions v
		LEFT JOIN %[1]s.process_routes route ON route.id=v.process_route_id
		LEFT JOIN %[1]s.production_bom_spec_template_versions source_template ON source_template.id=v.source_spec_template_version_id
		LEFT JOIN LATERAL (SELECT id,version_no FROM %[1]s.production_bom_spec_template_versions WHERE template_id=source_template.template_id AND status='published' ORDER BY id DESC LIMIT 1) latest_template ON true
		WHERE v.bom_id=$1
		ORDER BY v.created_at DESC, v.id DESC
	`, r.schema), bomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.ProductionBomVersion, 0)
	for rows.Next() {
		var row bomapp.ProductionBomVersion
		if err := scanProductionBomVersion(rows, &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) listProductionBomReferencedProducts(ctx context.Context, bomID int64) ([]bomapp.ProductionBomReferencedProduct, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT b.product_id,
		       COALESCE(p.name,''),
		       ('SKU-' || lpad(b.product_id::text,6,'0')),
		       COALESCE(p.active,true),
		       b.bom_version_id,
		       COALESCE(v.version_no,'')
		FROM %[1]s.product_production_bom_bindings b
		JOIN %[1]s.products p ON p.id=b.product_id
		LEFT JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id
		WHERE b.bom_id=$1
		ORDER BY COALESCE(p.active,true) DESC, p.name, b.product_id
	`, r.schema), bomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.ProductionBomReferencedProduct, 0)
	for rows.Next() {
		var row bomapp.ProductionBomReferencedProduct
		if err := rows.Scan(&row.ProductID, &row.ProductName, &row.ProductCode, &row.Active, &row.BomVersionID, &row.BomVersionNo); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) listProductionBomUsageByProduct(ctx context.Context, productID int64) ([]bomapp.ProductionBomUsedByBom, error) {
	if productID <= 0 {
		return []bomapp.ProductionBomUsedByBom{}, nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH output_usage AS (
			SELECT pb.id AS bom_id,
			       COALESCE(pb.code,'') AS bom_code,
			       COALESCE(pb.name,'') AS bom_name,
			       COALESCE(v.id,0) AS bom_version_id,
			       COALESCE(v.version_no,'') AS bom_version_no,
			       COALESCE(pb.output_product_id,0) AS output_product_id,
			       COALESCE(op.name,'') AS output_product_name,
			       COALESCE(NULLIF(pb.status,''),'active') AS bom_status,
		       COALESCE(default_binding.bom_id,NULLIF(ppc.production_bom_id,0),pbb.bom_id,0)=pb.id AS is_default,
			       COALESCE(NULLIF(pb.status,''),'active')='active' AND COALESCE(published_v.id,0)>0 AS can_set_default,
			       COALESCE(published_v.id,0) AS current_published_version_id,
			       COALESCE(published_v.version_no,'') AS current_published_version_no,
			       'output' AS relation_type,
			       '' AS consume_unit,
			       0::float8 AS qty_per_unit,
			       0 AS relation_sort,
			       0 AS sort_item_id
			FROM %[1]s.production_boms pb
			JOIN %[1]s.products op ON op.id=pb.output_product_id AND op.active=true
			LEFT JOIN %[1]s.product_production_configs ppc ON ppc.product_id=$1
			LEFT JOIN %[1]s.product_production_bom_bindings pbb ON pbb.product_id=$1
			LEFT JOIN %[1]s.production_bom_output_bindings default_binding
			  ON default_binding.output_type='product'
			 AND default_binding.output_id=$1
			 AND default_binding.is_default=true
			LEFT JOIN LATERAL (
				SELECT id, version_no
				FROM %[1]s.production_bom_versions v
				WHERE v.bom_id=pb.id AND v.status IN ('draft','published')
				ORDER BY CASE WHEN v.status='draft' THEN 0 ELSE 1 END,
				         v.published_at DESC NULLS LAST,
				         v.created_at DESC,
				         v.id DESC
				LIMIT 1
			) v ON true
			LEFT JOIN LATERAL (
				SELECT id, version_no
				FROM %[1]s.production_bom_versions v
				WHERE v.bom_id=pb.id AND v.status='published'
				ORDER BY v.published_at DESC NULLS LAST,
				         v.created_at DESC,
				         v.id DESC
				LIMIT 1
			) published_v ON true
			WHERE pb.output_product_id=$1
		),
		current_usage_versions AS (
			SELECT pb.id AS bom_id,
			       v.id AS bom_version_id,
			       COALESCE(v.version_no,'') AS bom_version_no
			FROM %[1]s.production_boms pb
			JOIN LATERAL (
				SELECT id, version_no, status, published_at, created_at
				FROM %[1]s.production_bom_versions v
				WHERE v.bom_id=pb.id AND v.status IN ('draft','published')
				ORDER BY CASE WHEN v.status='draft' THEN 0 ELSE 1 END,
				         v.published_at DESC NULLS LAST,
				         v.created_at DESC,
				         v.id DESC
				LIMIT 1
			) v ON true
		),
		component_usage AS (
			SELECT DISTINCT ON (pb.id)
			       pb.id AS bom_id,
			       COALESCE(pb.code,'') AS bom_code,
			       COALESCE(pb.name,'') AS bom_name,
			       cv.bom_version_id AS bom_version_id,
			       cv.bom_version_no AS bom_version_no,
			       COALESCE(pb.output_product_id,0) AS output_product_id,
			       COALESCE(op.name,'') AS output_product_name,
			       COALESCE(NULLIF(pb.status,''),'active') AS bom_status,
			       EXISTS(
			           SELECT 1 FROM %[1]s.product_production_bom_bindings b
			           WHERE b.product_id=COALESCE(pb.output_product_id,0) AND b.bom_id=pb.id
			       ) AS is_default,
			       false AS can_set_default,
			       0::bigint AS current_published_version_id,
			       '' AS current_published_version_no,
			       'component' AS relation_type,
			       COALESCE(i.consume_unit,'') AS consume_unit,
			       COALESCE(i.qty_per_unit,0)::float8 AS qty_per_unit,
			       1 AS relation_sort,
			       i.id AS sort_item_id
			FROM %[1]s.production_boms pb
			JOIN current_usage_versions cv ON cv.bom_id=pb.id
			JOIN %[1]s.production_bom_version_items i ON i.version_id=cv.bom_version_id
			JOIN %[1]s.products cp ON cp.id=i.component_product_id AND cp.active=true
			LEFT JOIN %[1]s.products op ON op.id=pb.output_product_id
			WHERE i.component_type IN ('product','finished_product')
			  AND i.component_product_id=$1
			ORDER BY pb.id,
			         i.id
		),
		usage AS (
			SELECT * FROM output_usage
			UNION ALL
			SELECT * FROM component_usage
		)
		SELECT bom_id,
		       bom_code,
		       bom_name,
		       bom_version_id,
		       bom_version_no,
		       output_product_id,
		       output_product_name,
		       bom_status,
		       is_default,
		       can_set_default,
		       current_published_version_id,
		       current_published_version_no,
		       relation_type,
		       consume_unit,
		       qty_per_unit
		FROM usage
		ORDER BY bom_name, relation_sort, bom_version_id DESC, sort_item_id
	`, r.schema), productID)
	if err != nil {
		return nil, err
	}
	return scanProductionBomUsedByBomRows(rows)
}

func (r Repository) listProductionBomComponentUsedByBoms(ctx context.Context, componentProductID int64) ([]bomapp.ProductionBomUsedByBom, error) {
	if componentProductID <= 0 {
		return []bomapp.ProductionBomUsedByBom{}, nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH current_component_versions AS (
			SELECT pb.id AS bom_id,
			       v.id AS bom_version_id,
			       COALESCE(v.version_no,'') AS bom_version_no
			FROM %[1]s.production_boms pb
			JOIN LATERAL (
				SELECT id, version_no, status, published_at, created_at
				FROM %[1]s.production_bom_versions v
				WHERE v.bom_id=pb.id AND v.status IN ('draft','published')
				ORDER BY CASE WHEN v.status='draft' THEN 0 ELSE 1 END,
				         v.published_at DESC NULLS LAST,
				         v.created_at DESC,
				         v.id DESC
				LIMIT 1
			) v ON true
		),
		usage AS (
			SELECT DISTINCT ON (pb.id)
			       pb.id AS bom_id,
			       COALESCE(pb.code,'') AS bom_code,
			       COALESCE(pb.name,'') AS bom_name,
			       cv.bom_version_id AS bom_version_id,
			       cv.bom_version_no AS bom_version_no,
			       COALESCE(pb.output_product_id,0) AS output_product_id,
			       COALESCE(op.name,'') AS output_product_name,
			       COALESCE(NULLIF(pb.status,''),'active') AS bom_status,
			       EXISTS(
			           SELECT 1 FROM %[1]s.product_production_bom_bindings b
			           WHERE b.product_id=COALESCE(pb.output_product_id,0) AND b.bom_id=pb.id
			       ) AS is_default,
			       false AS can_set_default,
			       0::bigint AS current_published_version_id,
			       '' AS current_published_version_no,
			       'component' AS relation_type,
			       COALESCE(i.consume_unit,'') AS consume_unit,
			       COALESCE(i.qty_per_unit,0)::float8 AS qty_per_unit,
			       i.id AS sort_item_id
			FROM %[1]s.production_boms pb
			JOIN current_component_versions cv ON cv.bom_id=pb.id
			JOIN %[1]s.production_bom_version_items i ON i.version_id=cv.bom_version_id
			JOIN %[1]s.products cp ON cp.id=i.component_product_id AND cp.active=true
			LEFT JOIN %[1]s.products op ON op.id=pb.output_product_id
			WHERE i.component_type IN ('product','finished_product')
			  AND i.component_product_id=$1
			  AND COALESCE(pb.output_product_id,0)<>$1
			ORDER BY pb.id,
			         i.id
		)
		SELECT bom_id,
		       bom_code,
		       bom_name,
		       bom_version_id,
		       bom_version_no,
		       output_product_id,
		       output_product_name,
		       bom_status,
		       is_default,
		       can_set_default,
		       current_published_version_id,
		       current_published_version_no,
		       relation_type,
		       consume_unit,
		       qty_per_unit
		FROM usage
		ORDER BY bom_name, bom_version_id DESC, sort_item_id
	`, r.schema), componentProductID)
	if err != nil {
		return nil, err
	}
	return scanProductionBomUsedByBomRows(rows)
}

func scanProductionBomUsedByBomRows(rows pgx.Rows) ([]bomapp.ProductionBomUsedByBom, error) {
	defer rows.Close()
	out := make([]bomapp.ProductionBomUsedByBom, 0)
	for rows.Next() {
		var row bomapp.ProductionBomUsedByBom
		if err := rows.Scan(&row.BomID, &row.BomCode, &row.BomName, &row.BomVersionID, &row.BomVersionNo, &row.OutputProductID, &row.OutputProductName, &row.BomStatus, &row.IsDefault, &row.CanSetDefault, &row.CurrentPublishedVersionID, &row.CurrentPublishedVersionNo, &row.RelationType, &row.ConsumeUnit, &row.QtyPerUnit); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) productionBomVersionByID(ctx context.Context, id int64) (bomapp.ProductionBomVersion, error) {
	return r.productionBomVersionByIDWith(ctx, r.pool, id)
}

func (r Repository) productionBomVersionByIDWith(ctx context.Context, q bomQueryer, id int64) (bomapp.ProductionBomVersion, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT v.id, v.bom_id, COALESCE(v.version_no,''), COALESCE(v.status,'draft'), COALESCE(v.yield_rate,0.8)::float8,
		       COALESCE(v.output_qty,1)::float8,
		       COALESCE(NULLIF(v.output_unit,''),'unit'),
		       COALESCE(v.material_loss_rate,0)::float8,
		       COALESCE((SELECT COUNT(*) FROM %[1]s.production_bom_version_items i WHERE i.version_id=v.id),0),
		       COALESCE(v.note,''),
		       COALESCE(v.special_attrs_schema_json::text,'[]'),
		       COALESCE(v.special_attrs_json::text,'{}'),
		       COALESCE(v.process_route_id,0),
		       COALESCE(route.name,''),
		       COALESCE(to_char(v.created_at,'YYYY-MM-DD HH24:MI'),'-'),
		       COALESCE(to_char(v.published_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(NULLIF(v.main_input_component_type,''),'material'),
		       COALESCE(v.main_input_material_id,0),
		       COALESCE(v.main_input_product_id,0),
		       COALESCE(v.main_input_bom_spec_id,0),
		       COALESCE(source_template.template_id,0), COALESCE(v.source_spec_template_version_id,0), COALESCE(source_template.version_no,''),
		       COALESCE(latest_template.id,0), COALESCE(latest_template.version_no,''),
		       v.id=COALESCE((
		           SELECT latest.id
		           FROM %[1]s.production_bom_versions latest
		           WHERE latest.bom_id=v.bom_id AND latest.status='published'
		           ORDER BY latest.published_at DESC NULLS LAST, latest.id DESC
		           LIMIT 1
		       ),0),
		       v.status='published' AND v.id=COALESCE((
		           SELECT latest.id
		           FROM %[1]s.production_bom_versions latest
		           WHERE latest.bom_id=v.bom_id AND latest.status='published'
		           ORDER BY latest.published_at DESC NULLS LAST, latest.id DESC
		           LIMIT 1
		       ),0)
		FROM %[1]s.production_bom_versions v
		LEFT JOIN %[1]s.process_routes route ON route.id=v.process_route_id
		LEFT JOIN %[1]s.production_bom_spec_template_versions source_template ON source_template.id=v.source_spec_template_version_id
		LEFT JOIN LATERAL (SELECT id,version_no FROM %[1]s.production_bom_spec_template_versions WHERE template_id=source_template.template_id AND status='published' ORDER BY id DESC LIMIT 1) latest_template ON true
		WHERE v.id=$1
	`, r.schema), id)
	if err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return bomapp.ProductionBomVersion{}, pgx.ErrNoRows
	}
	var row bomapp.ProductionBomVersion
	if err := scanProductionBomVersion(rows, &row); err != nil {
		return bomapp.ProductionBomVersion{}, err
	}
	return row, rows.Err()
}

func ensureProductionBomGroupTx(ctx context.Context, tx pgx.Tx, schema string, groupID int64) (int64, error) {
	if groupID > 0 {
		return groupID, nil
	}
	return 0, nil
}

func validateProductionBomGroupCategoryTx(ctx context.Context, tx pgx.Tx, schema string, groupID int64, categoryID int64) (int64, error) {
	if groupID <= 0 || categoryID <= 0 {
		return 0, nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s.production_bom_group_categories
			WHERE id=$1 AND group_id=$2
		)
	`, schema), categoryID, groupID).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, fmt.Errorf("group_category_id does not belong to group_id")
	}
	return categoryID, nil
}

func repairLegacyProductionBomBindings(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	// PR-403: repair legacy product BOM rows that still have items but no production BOM binding.
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockProductionBomDefaultGraphTx(ctx, tx, schema); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, schema+":pr403-legacy-bom-binding-repair"); err != nil {
		return err
	}
	q := fmt.Sprintf(`
WITH missing_legacy_bindings AS (
	SELECT p.id AS product_id,
	       COALESCE(NULLIF(p.name,''), '商品 ' || p.id::text) AS product_name,
	       COALESCE(NULLIF(pb.status,''), 'active') AS status,
	       COALESCE(NULLIF(pb.yield_rate,0), 0.8) AS yield_rate,
	       COALESCE(pb.updated_at, now()) AS updated_at
	FROM %[1]s.products p
	LEFT JOIN %[1]s.product_bom pb ON pb.product_id=p.id
	LEFT JOIN %[1]s.product_production_bom_bindings existing_binding ON existing_binding.product_id=p.id
	WHERE COALESCE(p.active,true)=true
	  AND existing_binding.product_id IS NULL
	  AND NOT EXISTS (
	    SELECT 1
	    FROM %[1]s.production_boms explicit_bom
	    WHERE explicit_bom.output_type='product'
	      AND explicit_bom.output_product_id=p.id
	      AND COALESCE(NULLIF(explicit_bom.status,''),'active')='active'
	      AND COALESCE(explicit_bom.legacy_product_id,0)=0
	  )
	  AND (
	    EXISTS (SELECT 1 FROM %[1]s.product_bom_items bi WHERE bi.product_id=p.id)
	    OR EXISTS (
	      SELECT 1
	      FROM %[1]s.production_boms source_bom
	      JOIN %[1]s.production_bom_versions source_version ON source_version.bom_id=source_bom.id AND source_version.status='published'
	      JOIN %[1]s.production_bom_version_items source_item ON source_item.version_id=source_version.id
	      WHERE source_bom.legacy_product_id=p.id
	    )
	  )
),
inserted_boms AS (
	INSERT INTO %[1]s.production_boms(code, name, output_product_id, group_id, status, legacy_product_id, created_by, updated_by)
	SELECT 'BOM-' || LPAD(product_id::text, 6, '0'),
	       product_name || ' 生产 BOM',
	       product_id,
	       0,
	       CASE WHEN status='inactive' THEN 'inactive' ELSE 'active' END,
	       product_id,
	       'system-pr403-legacy-binding-repair',
	       'system-pr403-legacy-binding-repair'
	FROM missing_legacy_bindings
	WHERE status<>'inactive'
	ON CONFLICT DO NOTHING
	RETURNING id, legacy_product_id
),
target_boms AS (
	SELECT pbom.id AS bom_id,
	       mlb.product_id,
	       mlb.yield_rate,
	       mlb.updated_at
	FROM missing_legacy_bindings mlb
	JOIN %[1]s.production_boms pbom ON pbom.legacy_product_id=mlb.product_id
	  AND COALESCE(NULLIF(pbom.status,''),'active')='active'
	UNION ALL
	SELECT inserted.id AS bom_id,
	       mlb.product_id,
	       mlb.yield_rate,
	       mlb.updated_at
	FROM missing_legacy_bindings mlb
	JOIN inserted_boms inserted ON inserted.legacy_product_id=mlb.product_id
),
version_source AS (
	SELECT target.bom_id,
	       target.product_id,
	       target.yield_rate,
	       target.updated_at
	FROM target_boms target
	WHERE EXISTS (
		SELECT 1 FROM %[1]s.product_bom_items source_item WHERE source_item.product_id=target.product_id
	)
	  AND NOT EXISTS (
		SELECT 1 FROM %[1]s.production_bom_versions existing_version WHERE existing_version.bom_id=target.bom_id
	)
),
inserted_versions AS (
	INSERT INTO %[1]s.production_bom_versions(bom_id, version_no, status, yield_rate, output_qty, output_unit, note, legacy_product_id, legacy_bom_version_id, created_at, published_at, created_by, published_by)
	SELECT bom_id, 'V001', 'published', yield_rate, 1, 'kg', '旧 BOM 绑定修复', product_id, 0, updated_at, updated_at, 'system-pr403-legacy-binding-repair', 'system-pr403-legacy-binding-repair'
	FROM version_source
	ON CONFLICT DO NOTHING
	RETURNING id, bom_id, legacy_product_id, published_at
),
target_versions AS (
	SELECT existing.id AS version_id,
	       existing.bom_id,
	       existing.legacy_product_id AS product_id,
	       existing.published_at
	FROM target_boms target
	JOIN %[1]s.production_bom_versions existing ON existing.bom_id=target.bom_id AND existing.status='published'
	UNION ALL
	SELECT inserted.id AS version_id,
	       inserted.bom_id,
	       inserted.legacy_product_id AS product_id,
	       inserted.published_at
	FROM inserted_versions inserted
),
item_source AS (
	SELECT target.version_id,
	       i.material_id,
	       COALESCE(NULLIF(i.component_type,''),'material') AS component_type,
	       COALESCE(i.component_product_id,0) AS component_product_id,
	       COALESCE(i.component_spec_g,0) AS component_spec_g,
	       COALESCE(NULLIF(i.consume_unit,''),'ratio_pct') AS consume_unit,
	       COALESCE(i.qty_per_unit,0) AS qty_per_unit,
	       COALESCE(i.ratio_pct,0) AS ratio_pct,
	       0 AS material_loss_rate,
	       COALESCE(i.unit_cost_snapshot,0) AS unit_cost_snapshot
	FROM target_versions target
	JOIN %[1]s.product_bom_items i ON i.product_id=target.product_id
	WHERE NOT EXISTS (
		SELECT 1 FROM %[1]s.production_bom_version_items existing_item WHERE existing_item.version_id=target.version_id
	)
),
inserted_items AS (
	INSERT INTO %[1]s.production_bom_version_items(version_id, material_id, component_type, component_product_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot)
	SELECT version_id, material_id, component_type, component_product_id, component_spec_g, consume_unit, qty_per_unit, ratio_pct, material_loss_rate, unit_cost_snapshot
	FROM item_source
	RETURNING version_id
),
binding_version_candidates AS (
	SELECT existing.id AS version_id,
	       existing.bom_id,
	       existing.published_at
	FROM %[1]s.production_bom_versions existing
	WHERE existing.status='published'
	  AND EXISTS (
	    SELECT 1 FROM %[1]s.production_bom_version_items existing_item WHERE existing_item.version_id=existing.id
	  )
	UNION ALL
	SELECT target.version_id,
	       target.bom_id,
	       target.published_at
	FROM target_versions target
	WHERE EXISTS (
		SELECT 1 FROM inserted_items inserted_item WHERE inserted_item.version_id=target.version_id
	)
),
binding_rows AS (
	SELECT target.product_id, target.bom_id, selected.version_id AS bom_version_id
	FROM target_boms target
	JOIN LATERAL (
		SELECT candidate.version_id
		FROM binding_version_candidates candidate
		WHERE candidate.bom_id=target.bom_id
		ORDER BY candidate.published_at DESC NULLS LAST, candidate.version_id DESC
		LIMIT 1
	) selected ON true
)
INSERT INTO %[1]s.product_production_bom_bindings(product_id, bom_id, bom_version_id, bound_by)
SELECT product_id, bom_id, bom_version_id, 'system-pr403-legacy-binding-repair'
FROM binding_rows
WHERE bom_version_id > 0
ON CONFLICT DO NOTHING;
`, schema)
	if _, err := tx.Exec(ctx, q); err != nil {
		return err
	}
	var hasTypedOutputBindings bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+`.production_bom_output_bindings`).Scan(&hasTypedOutputBindings); err != nil {
		return err
	}
	if hasTypedOutputBindings {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %[1]s.production_bom_output_bindings(output_type, output_id, bom_id, bom_version_id, is_default, updated_at, updated_by)
			SELECT 'product', b.product_id, b.bom_id, b.bom_version_id, true, now(), 'system-pr403-legacy-binding-repair'
			FROM %[1]s.product_production_bom_bindings b
			JOIN %[1]s.production_boms pb ON pb.id=b.bom_id
			  AND COALESCE(NULLIF(pb.output_type,''),'product')='product'
			  AND pb.output_product_id=b.product_id
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id AND v.status='published'
			WHERE b.product_id>0
			ON CONFLICT(output_type, output_id) DO NOTHING
		`, schema)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func scanProductionBomVersion(source pgx.Row, row *bomapp.ProductionBomVersion) error {
	return source.Scan(&row.ID, &row.BomID, &row.VersionNo, &row.Status, &row.YieldRate, &row.OutputQty, &row.OutputUnit, &row.MaterialLossRate, &row.ItemCount, &row.Note, &row.SpecialAttrsSchemaJSON, &row.SpecialAttrsJSON, &row.ProcessRouteID, &row.ProcessRouteName, &row.CreatedAt, &row.PublishedAt, &row.MainInputComponent.ComponentType, &row.MainInputComponent.MaterialID, &row.MainInputComponent.ComponentProductID, &row.MainInputComponent.ComponentBomSpecID, &row.SourceSpecTemplateID, &row.SourceSpecTemplateVersionID, &row.SourceSpecTemplateVersionNo, &row.LatestSpecTemplateVersionID, &row.LatestSpecTemplateVersionNo, &row.IsLatest, &row.IsLatestUsable)
}
