package customerportal

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	prod "orderapp/internal/infrastructure/postgres/production"
)

func isWorkOrderProductSource(s app.ProcessingStockSource) bool {
	return s.InventoryType == "finished_product" || s.InventoryType == "expected_roasted"
}

// A supplier application line fixes customer, product, specification, variant and warehouse
// before its first receipt. Its remaining expected quantity is distinct from received stock.
func (r Repository) expectedRoastedTypeSourcesTx(ctx context.Context, tx pgx.Tx, customer, itemID int64) ([]app.ProcessingWorkOrderSource, error) {
	sql := fmt.Sprintf(`SELECT i.product_id,i.bom_spec_id,i.bom_variant_id,i.id,i.product_name,r.request_no,i.inventory_unit,`+processingFutureBalance+`::float8
 FROM %[1]s.processing_job_request_items i
 JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1 AND r.material_reservation_validated
 JOIN %[1]s.products p ON p.id=i.product_id AND p.active AND p.customer_id=$1 AND p.product_kind IN ('roasted','roasted_bean')
 JOIN %[1]s.production_bom_version_variants v ON v.id=i.bom_variant_id AND v.bom_spec_id=i.bom_spec_id AND v.version_id=i.bom_version_id
 JOIN %[1]s.warehouses wh ON wh.code=i.target_warehouse AND wh.customer_id=r.customer_id AND wh.active
 LEFT JOIN %[1]s.work_orders w ON w.id=i.linked_work_order_id
 `+processingFutureBalanceJoins+`
 WHERE i.bom_spec_id>0 AND i.status NOT IN('completed','cancelled') AND r.status NOT IN('completed','cancelled')
 AND coalesce(w.status,'') NOT IN('completed','cancelled','stopped') AND ($2::bigint=0 OR i.product_id=$2)
 AND lower(trim(i.inventory_unit)) IN ('kg','g','克','千克','公斤')
 ORDER BY r.created_at,i.id`, r.schema)
	rows, err := tx.Query(ctx, sql, customer, itemID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.ProcessingWorkOrderSource, error) {
		var s app.ProcessingWorkOrderSource
		var unit string
		var qty float64
		e := row.Scan(&s.ProductID, &s.BomSpecID, &s.BomVariantID, &s.SupplierRequestItemID, &s.Name, &s.SourceRequestNo, &unit, &qty)
		s.ItemID, s.InventoryType, s.Kind = s.ProductID, "expected_roasted", "roasted"
		s.AvailableQtyG = int64(math.Floor(qty*portalProcessingWeightUnitGrams(unit) + 1e-8))
		return s, e
	})
}

func (r Repository) expectedTypeSupplyTx(ctx context.Context, tx pgx.Tx, customer int64, need prod.CustomerProcessingNeed, b processingStockBinding, lock bool) ([]processingAvailabilitySource, app.ProcessingMaterialPreview, error) {
	src := b.Source
	if lock {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", fmt.Sprintf("mini-direct-ship:%d", customer)); err != nil {
			return nil, app.ProcessingMaterialPreview{}, err
		}
	}
	ratio := 1.0
	if b.Grounded {
		recipe, err := r.processingIntermediateRecipeTx(ctx, tx, customer, need.MaterialID)
		if err != nil {
			return nil, app.ProcessingMaterialPreview{}, err
		}
		if !recipe.matches(src) {
			return nil, app.ProcessingMaterialPreview{}, app.ErrProcessingStockRouteUnavailable
		}
		ratio = recipe.factor
	}
	// Existing future reservations and shipping share the supplier's native unit factor.
	// Never substitute another job or any available physical stock for the chosen supplier.
	opts, err := r.processingVirtualSourcesTx(ctx, tx, customer, src.ProductID, "finished_product", src.BomSpecID)
	if err != nil {
		return nil, app.ProcessingMaterialPreview{}, err
	}
	for _, s := range opts {
		if s.SupplierItemID != src.SupplierRequestItemID {
			continue
		}
		s.SupplierVariantID = src.BomVariantID
		s.StockInputType = src.InventoryType
		s.SupplierUnitFactor *= ratio
		s.RawAvailableG = s.AvailableG
		s.AvailableG = int64(math.Floor(float64(s.AvailableG)*ratio + 1e-8))
		matched := []processingAvailabilitySource{s}
		return matched, summarizeStockProcessingSupply(matched), nil
	}
	return nil, app.ProcessingMaterialPreview{}, nil
}
