package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
)

type processingStockBinding struct {
	Source   app.ProcessingStockSource
	Grounded bool
	Factor   float64
}

func stockRouteAction(source app.ProcessingStockSource, productKind, targetUnit string) string {
	if source.InventoryType == "green_bean" && portalProcessingWeightUnitGrams(targetUnit) > 0 && (productKind == "roasted_bean" || productKind == "roasted") {
		return "roast"
	}
	if source.InventoryType == "green_bean" || (targetUnit != "袋" && targetUnit != "bag" && targetUnit != "bags") {
		return ""
	}
	switch productKind {
	case "drip_bag":
		return "drip"
	case "roasted", "roasted_bean":
		return "pack"
	default:
		return ""
	}
}

func stockProcessingWarehouseKind(kind, sourceType string) bool {
	if sourceType == "finished_product" {
		return isCustomerProcessingFinishedWarehouseKind(kind) || kind == "shared_finished"
	}
	return kind == "raw" || kind == "raw_materials"
}

func (r Repository) processingStockSourceVisibleTx(ctx context.Context, tx pgx.Tx, customer int64, source app.ProcessingStockSource) (bool, error) {
	if source.ItemID <= 0 {
		return false, nil
	}
	var found bool
	switch source.InventoryType {
	case "expected_roasted":
		rows, err := r.expectedRoastedTypeSourcesTx(ctx, tx, customer, source.ItemID)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			if row.ProcessingStockSource == source {
				return true, nil
			}
		}
		return false, nil
	case "green_bean", "semi_finished":
		if source.ProductID != 0 || source.BomSpecID != 0 || source.BomVariantID != 0 || source.SpecG != 0 {
			return false, nil
		}
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT EXISTS (SELECT 1 FROM %[1]s.materials m
			JOIN %[1]s.material_batches b ON b.material_id=m.id AND b.owner_customer_id=$1 AND b.status='active'
			JOIN %[1]s.material_batch_locations l ON l.material_batch_id=b.id
			JOIN %[1]s.warehouses w ON w.code=l.warehouse AND w.active AND w.is_virtual AND w.customer_id=$1 AND w.kind IN ('raw','raw_materials')
			WHERE m.id=$2 AND m.deprecated_at IS NULL AND (
				($3='green_bean' AND NOT m.is_semi_finished AND lower(trim(m.kind)) IN ('bean','raw_bean','raw-bean','green_bean','green-bean')) OR
				($3='semi_finished' AND m.is_semi_finished)))
		`, r.schema), customer, source.ItemID, source.InventoryType).Scan(&found)
		return found, err
	case "finished_product":
		if source.ItemID != source.ProductID || source.BomSpecID <= 0 || source.BomVariantID <= 0 || source.SpecG != 0 {
			return false, nil
		}
		var unit string
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(NULLIF(v.inventory_unit,''),sp.inventory_unit) FROM %[1]s.production_bom_specs sp
			JOIN %[1]s.production_bom_version_variants v ON v.bom_spec_id=sp.id
			JOIN %[1]s.production_bom_versions ver ON ver.id=v.version_id AND ver.bom_id=sp.bom_id
			JOIN %[1]s.production_boms bom ON bom.id=sp.bom_id AND bom.output_type='product' AND bom.output_product_id=$2
			JOIN %[1]s.products p ON p.id=$2 AND p.active AND p.product_kind IN ('roasted_bean','roasted')
			WHERE sp.id=$3 AND v.id=$4 AND EXISTS (
				SELECT 1 FROM %[1]s.stock_batches b
				JOIN LATERAL (
					SELECT l.warehouse FROM %[1]s.stock_ledger_entries l WHERE l.item_type=b.item_type
					AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id AND l.owner_customer_id=b.owner_customer_id
					AND (l.source_batch_code=b.batch_code OR l.source_batch_id=b.batch_code)
					ORDER BY l.id DESC LIMIT 1
				) location ON true
				JOIN %[1]s.warehouses w ON w.code=location.warehouse AND w.active AND w.is_virtual AND w.customer_id=$1
				AND w.kind IN ('finished','customer_finished','customer_processing','customer','shared_finished')
				WHERE b.owner_customer_id=$1 AND b.item_type='finished_product' AND b.item_id=p.id AND b.bom_spec_id=sp.id AND b.bom_variant_id=v.id AND b.spec_g=0)
		`, r.schema), customer, source.ProductID, source.BomSpecID, source.BomVariantID).Scan(&unit)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return portalProcessingWeightUnitGrams(unit) > 0, err
	default:
		return false, nil
	}
}

func (r Repository) processingStockBindingTx(ctx context.Context, tx pgx.Tx, customer int64, source app.ProcessingStockSource, action string, target portalProcessingOutputIdentity, row *prod.CustomerProcessingResolvedItem, typed ...bool) (processingStockBinding, error) {
	var productKind string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT product_kind FROM %s.products WHERE id=$1`, r.schema), target.ProductID).Scan(&productKind); err != nil {
		return processingStockBinding{}, err
	}
	unit := target.InventoryUnit
	// The published type already pins its packaging specification. A box or
	// pack is a countable run of that specification just like a bag.
	if len(typed) > 0 && typed[0] && unit != "" && portalProcessingWeightUnitGrams(unit) == 0 {
		unit = "袋"
	}
	if action == "" || action != stockRouteAction(source, productKind, unit) || source.ProductID == target.ProductID && source.BomSpecID == target.BomSpecID {
		return processingStockBinding{}, app.ErrProcessingStockRouteUnavailable
	}
	var path processingStockBinding
	selected := -1
	for i, need := range row.Materials {
		direct := !isWorkOrderProductSource(source) && need.ComponentType == "material" && need.MaterialID == source.ItemID
		direct = direct || isWorkOrderProductSource(source) && need.ComponentType == "finished_product" && need.ComponentProductID == source.ProductID &&
			need.ComponentBOMSpecID == source.BomSpecID && need.ComponentSpecG == source.SpecG
		grounded := false
		factor := float64(1)
		if !direct && action == "drip" && need.ComponentType == "material" && need.RequiredG > 0 {
			recipe, err := r.processingIntermediateRecipeTx(ctx, tx, customer, need.MaterialID)
			if err != nil {
				return processingStockBinding{}, err
			}
			grounded = recipe.matches(source)
			if grounded {
				factor = recipe.factor
			}
		}
		if isWorkOrderProductSource(source) && action == "drip" {
			direct = false
		}
		if direct || grounded {
			if selected >= 0 || need.RequiredG <= 0 || need.RequiredUnits > 0 {
				return processingStockBinding{}, app.ErrProcessingStockRouteUnavailable
			}
			selected = i
			path = processingStockBinding{Source: source, Grounded: grounded, Factor: factor}
		}
	}
	if selected < 0 {
		return processingStockBinding{}, app.ErrProcessingStockRouteUnavailable
	}
	// Other BOM components may be packaging. A second coffee ingredient would
	// mean the order is not exclusively using the chosen beans.
	for i, need := range row.Materials {
		if i == selected {
			continue
		}
		if need.ComponentType == "finished_product" {
			return processingStockBinding{}, app.ErrProcessingStockRouteUnavailable
		}
		var isPackaging bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.materials WHERE id=$1 AND lower(trim(kind)) IN ('pack','packaging','packaging_material','package','packing','包材','包装材料'))`, r.schema), need.MaterialID).Scan(&isPackaging); err != nil {
			return processingStockBinding{}, err
		}
		if !isPackaging {
			return processingStockBinding{}, app.ErrProcessingStockRouteUnavailable
		}
	}
	if isWorkOrderProductSource(source) && !path.Grounded {
		row.Materials[selected].ComponentBOMVariantID = source.BomVariantID
	}
	if err := setProcessingStockSnapshot(row, row.Materials[selected], path); err != nil {
		return processingStockBinding{}, err
	}
	return path, nil
}

func setProcessingStockSnapshot(row *prod.CustomerProcessingResolvedItem, need prod.CustomerProcessingNeed, binding processingStockBinding) error {
	var snapshot []portalProcessingMaterialSnapshotRow
	if err := json.Unmarshal([]byte(row.MaterialSnapshot), &snapshot); err != nil {
		return err
	}
	for i := range snapshot {
		s := &snapshot[i]
		if s.MaterialID == need.MaterialID && s.ComponentType == need.ComponentType && s.ComponentBomSpecID == need.ComponentBOMSpecID {
			s.StockSource = &binding.Source
			s.StockGrounded = binding.Grounded
			s.ComponentBomVariantID = need.ComponentBOMVariantID
		}
	}
	bytes, err := json.Marshal(snapshot)
	row.MaterialSnapshot = string(bytes)
	return err
}

func processingStockOperationIDs(options []sales.OrderOperationOption, product, spec, intermediate int64) ([]int64, bool) {
	ids := []int64{}
	rootSeen, intermediateSeen := false, intermediate == 0
	for _, op := range options {
		if op.OutputType == "product" && op.OutputID == product && op.BomSpecID == spec {
			ids = append(ids, op.StepID)
			rootSeen = true
		}
		if intermediate > 0 && op.OutputType == "material" && op.OutputID == intermediate {
			ids = append(ids, op.StepID)
			intermediateSeen = true
		}
	}
	return ids, rootSeen && intermediateSeen
}

func (r Repository) ProcessingStockRoutes(ctx context.Context, customer int64, sources []app.ProcessingStockSource) (map[app.ProcessingStockSource][]app.ProcessingStockRoute, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out := make(map[app.ProcessingStockSource][]app.ProcessingStockRoute, len(sources))
	visible := make([]app.ProcessingStockSource, 0, len(sources))
	for _, source := range sources {
		valid, err := r.processingStockSourceVisibleTx(ctx, tx, customer, source)
		if err != nil {
			return nil, err
		}
		if valid {
			visible = append(visible, source)
		}
	}
	if len(visible) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT p.id, spec.id, v.id, p.product_kind, p.name, COALESCE(NULLIF(v.spec_name_snapshot,''),spec.name),
		       COALESCE(NULLIF(v.inventory_unit,''),spec.inventory_unit),v.is_default,v.sort_order
		FROM %[1]s.products p
		JOIN %[1]s.production_bom_output_bindings b ON b.output_type='product' AND b.output_id=p.id AND b.is_default
		JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active'
		JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.bom_id=bom.id AND ver.status='published'
		JOIN %[1]s.production_bom_specs spec ON spec.bom_id=bom.id
		JOIN %[1]s.production_bom_version_variants v ON v.version_id=ver.id AND v.bom_spec_id=spec.id
		WHERE p.active AND p.customer_id=$1 AND p.is_processing_product
		ORDER BY p.name,p.id,v.is_default DESC,v.sort_order,spec.id
	`, r.schema), customer)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		app.ProcessingStockRoute
		kind string
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		e := row.Scan(&c.ProductID, &c.BomSpecID, &c.BomVariantID, &c.kind, &c.ProductName, &c.SpecName, &c.InventoryUnit, &c.IsDefault, &c.SortOrder)
		return c, e
	})
	if err != nil {
		return nil, err
	}
	for _, c := range candidates {
		identity, err := r.resolveProcessingOutputIdentityTx(ctx, tx, customer, app.ProcessingRequestItemCommand{ProductID: c.ProductID, BomSpecID: c.BomSpecID, BomVariantID: c.BomVariantID})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				return nil, err
			}
			continue
		}
		item, err := r.resolveProcessingBOMSpecTargetTx(ctx, tx, identity, 1)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				return nil, err
			}
			continue
		}
		options, err := prod.OrderOperationOptionsTx(ctx, tx, r.schema, c.ProductID, c.BomSpecID, c.BomVariantID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				return nil, err
			}
			continue
		}
		for _, source := range visible {
			action := stockRouteAction(source, c.kind, c.InventoryUnit)
			if action == "" {
				continue
			}
			copy := item
			copy.Materials = append([]prod.CustomerProcessingNeed(nil), item.Materials...)
			binding, err := r.processingStockBindingTx(ctx, tx, customer, source, action, identity, &copy)
			if errors.Is(err, app.ErrProcessingStockRouteUnavailable) {
				continue
			}
			if err != nil {
				return nil, err
			}
			intermediate := int64(0)
			if binding.Grounded {
				intermediate = stockBoundComponent(copy).MaterialID
			}
			_, ready := processingStockOperationIDs(options, c.ProductID, c.BomSpecID, intermediate)
			if !ready {
				continue
			}
			route := c.ProcessingStockRoute
			route.Action = action
			out[source] = append(out[source], route)
		}
	}
	return out, tx.Commit(ctx)
}

func stockBoundComponent(item prod.CustomerProcessingResolvedItem) portalProcessingMaterialSnapshotRow {
	var snapshot []portalProcessingMaterialSnapshotRow
	_ = json.Unmarshal([]byte(item.MaterialSnapshot), &snapshot)
	for _, row := range snapshot {
		if row.StockSource != nil {
			return row
		}
	}
	return portalProcessingMaterialSnapshotRow{}
}

func (r Repository) processingStockSupplyTx(ctx context.Context, tx pgx.Tx, customer int64, need prod.CustomerProcessingNeed, binding processingStockBinding, lock bool) ([]processingAvailabilitySource, app.ProcessingMaterialPreview, error) {
	source := binding.Source
	if source.InventoryType == "expected_roasted" {
		return r.expectedTypeSupplyTx(ctx, tx, customer, need, binding, lock)
	}
	if binding.Grounded {
		recipe, err := r.processingIntermediateRecipeTx(ctx, tx, customer, need.MaterialID)
		if err != nil {
			return nil, app.ProcessingMaterialPreview{}, err
		}
		if !recipe.matches(source) {
			return nil, app.ProcessingMaterialPreview{}, app.ErrProcessingStockRouteUnavailable
		}
		sourceKind := "material"
		if source.InventoryType == "finished_product" {
			sourceKind = "finished_product"
		}
		sources, _, err := r.processingScopedSupplyTx(ctx, tx, customer, source.ItemID, sourceKind, source.BomSpecID, source.SpecG, lock, source.BomVariantID)
		if err != nil {
			return nil, app.ProcessingMaterialPreview{}, err
		}
		var out []processingAvailabilitySource
		for _, s := range sources {
			if s.OwnerType != "customer" || !s.BoundWarehouse || !stockProcessingWarehouseKind(s.WarehouseKind, source.InventoryType) {
				continue
			}
			s.OwnerType, s.Grounded = "virtual", true
			s.SupplierProductID, s.SupplierSpecID = source.ProductID, source.BomSpecID
			s.SupplierUnitFactor = recipe.factor
			s.SupplierVariantID = source.BomVariantID
			s.StockInputType = source.InventoryType
			if sourceKind == "material" {
				s.SupplierMaterialID = source.ItemID
			}
			s.RawAvailableG = s.AvailableG
			s.AvailableG = int64(math.Floor(float64(s.AvailableG)*recipe.factor + 1e-8))
			s.AvailableUnits = 0
			out = append(out, s)
		}
		return out, summarizeStockProcessingSupply(out), nil
	}
	sources, _, err := r.processingScopedSupplyTx(ctx, tx, customer, need.MaterialID, need.ComponentType, need.ComponentBOMSpecID, need.ComponentSpecG, lock, source.BomVariantID)
	filtered := sources[:0]
	for _, s := range sources {
		if s.OwnerType == "customer" && s.BoundWarehouse && stockProcessingWarehouseKind(s.WarehouseKind, source.InventoryType) {
			filtered = append(filtered, s)
		}
	}
	return filtered, summarizeStockProcessingSupply(filtered), err
}

func summarizeStockProcessingSupply(sources []processingAvailabilitySource) app.ProcessingMaterialPreview {
	var p app.ProcessingMaterialPreview
	for _, source := range sources {
		p.AvailableG += source.AvailableG
		p.AvailableUnits += source.AvailableUnits
		if source.Grounded || source.SupplierItemID > 0 {
			p.VirtualAvailableG += source.AvailableG
			p.VirtualAvailableUnits += source.AvailableUnits
		} else {
			p.CustomerInventoryG += source.AvailableG
			p.CustomerInventoryUnits += source.AvailableUnits
		}
	}
	return p
}
