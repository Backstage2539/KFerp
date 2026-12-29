package production

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	infra "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

type draftMaterialHold struct {
	ID, RequestItem, Customer, Material, G, Units int64
	Warehouse                                     string
}

// Recheck only unpicked customer beans. Once a transfer, batch binding or
// consumption exists, its physical provenance is authoritative.
func correctDraftProcessingMaterialHoldsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, operator string) (bool, error) {
	var applicable bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT to_regclass($2) IS NOT NULL AND EXISTS(SELECT 1 FROM %s.production_plan_items p WHERE p.production_plan_id=$1 AND (to_jsonb(p)->>'processing_request_item_id')::bigint>0)`, schema), planID, schema+".customer_processing_material_reservations").Scan(&applicable)
	if err != nil || !applicable {
		return false, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.request_item_id,r.customer_id,r.material_id,r.reserved_g,r.reserved_units,r.source_warehouse_code
 FROM %[1]s.customer_processing_material_reservations r JOIN %[1]s.production_plan_items p ON p.processing_request_item_id=r.request_item_id AND p.customer_id=r.customer_id
 WHERE p.production_plan_id=$1 AND r.production_plan_id=p.production_plan_id
 AND r.source_customer_id=r.customer_id AND r.customer_id>0 AND r.component_type='material' AND r.status='reserved' AND r.work_order_id=0
 AND r.material_batch_id=0 AND r.finished_stock_batch_id=0 AND r.consumed_g=0 AND r.consumed_units=0 AND r.returned_g=0 AND r.returned_units=0
 AND NOT EXISTS(SELECT 1 FROM %[1]s.production_plan_material_transfer_links l JOIN %[1]s.stock_entries e ON e.id=l.stock_entry_id
 JOIN %[1]s.stock_entry_items i ON i.id=l.stock_entry_item_id AND i.stock_entry_id=e.id
 WHERE l.production_plan_id=$1 AND l.production_plan_item_id=p.id AND i.item_type='material' AND i.material_id=r.material_id AND e.status IN('draft','submitted'))
 ORDER BY r.customer_id,r.material_id,r.id FOR UPDATE OF r`, schema), planID)
	if err != nil {
		return false, err
	}
	holds, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (draftMaterialHold, error) {
		var h draftMaterialHold
		err := r.Scan(&h.ID, &h.RequestItem, &h.Customer, &h.Material, &h.G, &h.Units, &h.Warehouse)
		return h, err
	})
	if err != nil {
		return false, err
	}
	changed := false
	for _, h := range holds {
		options, err := componentSourceOptionsTx(ctx, tx, schema, app.ProductionPlanComponentSource{ComponentType: "material", ComponentID: h.Material}, h.Customer)
		if err != nil {
			return false, err
		}
		originSufficient := false
		replacement := ""
		for _, opt := range options {
			if opt.OwnerCustomerID != h.Customer {
				continue
			}
			reserved, err := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, schema, "material", h.Material, 0, h.Customer, opt.Warehouse, 0, 0)
			if err != nil {
				return false, err
			}
			g, n := opt.AvailableG, opt.AvailableUnits
			for _, line := range reserved {
				g -= line.G
				n -= line.Units
			}
			var boundG, boundUnits int64
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(greatest(0,reserved_g-consumed_g-returned_g)),0)::bigint,COALESCE(sum(greatest(0,reserved_units-consumed_units-returned_units)),0)::bigint
    FROM %s.customer_processing_material_reservations WHERE component_type='material' AND material_id=$1 AND source_customer_id=$2 AND source_warehouse_code=$3 AND material_batch_id>0 AND status='reserved'`, schema), h.Material, h.Customer, opt.Warehouse).Scan(&boundG, &boundUnits)
			if err != nil {
				return false, err
			}
			g -= boundG
			n -= boundUnits
			if opt.Warehouse == h.Warehouse {
				originSufficient = (h.G == 0 || g >= 0) && (h.Units == 0 || n >= 0)
				if originSufficient {
					break
				}
				continue
			}
			if replacement == "" && g >= h.G && n >= h.Units {
				replacement = opt.Warehouse
			}
		}
		if originSufficient || replacement == "" {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_processing_material_reservations SET source_warehouse_code=$2,updated_at=now() WHERE id=$1", schema), h.ID, replacement); err != nil {
			return false, err
		}
		if err := infra.AuditInsertTx(ctx, tx, schema, operator, "customer_processing_material_reservation", &h.ID, "relocate_processing_reservation", infra.StrPtr("source_warehouse_code"), &h.Warehouse, &replacement, infra.AuditMeta{"production_plan_id": planID, "request_item_id": h.RequestItem, "customer_id": h.Customer, "material_id": h.Material, "reserved_g": h.G, "reserved_units": h.Units}); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}
