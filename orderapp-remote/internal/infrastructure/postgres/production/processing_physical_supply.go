package production

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
)

type processingPhysicalHold struct {
	kind                                string
	component, spec, owner, g, n, stage int64
	warehouse                           string
}

func processingPhysicalHoldsTx(ctx context.Context, tx pgx.Tx, schema string, request, customer int64) ([]processingPhysicalHold, error) {
	if request <= 0 || customer <= 0 {
		return nil, nil
	}
	exists, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_material_reservations", "source_customer_id")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT CASE WHEN component_type='finished_product' THEN 'product' ELSE 'material' END,material_id,COALESCE((to_jsonb(r)->>'component_bom_spec_id')::bigint,0),source_customer_id,CASE WHEN material_batch_id>0 OR finished_stock_batch_id>0 THEN 'wip' ELSE source_warehouse_code END,
 coalesce((to_jsonb(r)->>'recipe_stage_material_id')::bigint,0),SUM(greatest(0,reserved_g-consumed_g-returned_g))::bigint,SUM(greatest(0,reserved_units-consumed_units-returned_units))::bigint
 FROM %s.customer_processing_material_reservations r WHERE request_item_id=$1 AND customer_id=$2 AND source_customer_id IN(0,$2) AND status='reserved' GROUP BY 1,2,3,4,5,6 ORDER BY 1,2,3,4,5`, schema), request, customer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (processingPhysicalHold, error) {
		var h processingPhysicalHold
		err := row.Scan(&h.kind, &h.component, &h.spec, &h.owner, &h.warehouse, &h.stage, &h.g, &h.n)
		return h, err
	})
}

// An exclusive reservation remains available to its own production request.
// Looking up public unreserved stock here could allocate a different owner's
// coffee or make the same order's beans appear missing.
func assignProcessingPhysicalCoverage(ctx context.Context, tx pgx.Tx, schema string, e *manufacturingExpansion, boms []domain.ManufacturingBOM, available map[string]float64) error {
	for i, b := range boms {
		root, ok := e.Roots[b.Output.Key()]
		if !ok || root.ProcessingRequestItemID <= 0 {
			continue
		}
		holds, err := processingPhysicalHoldsTx(ctx, tx, schema, root.ProcessingRequestItemID, root.CustomerID)
		if err != nil {
			return err
		}
		for j, c := range b.Components {
			if c.Item.Scope != "" {
				continue
			}
			var g, n int64
			for _, h := range holds {
				if h.stage == 0 && h.kind == c.Item.Type && h.component == c.Item.ID && h.spec == c.Item.BomSpecID {
					g += h.g
					n += h.n
				}
			}
			if g == 0 && n == 0 {
				continue
			}
			original := c.Item.Key()
			c.Item.Scope = fmt.Sprintf("customer-stock:%d", root.ProcessingRequestItemID)
			e.Specs[c.Item.Key()] = e.Specs[original]
			e.Owners[c.Item.Key()] = root.CustomerID
			available[c.Item.Key()] = manufacturingQtyFromCanonical(g, n, c.Item.Unit)
			boms[i].Components[j] = c
		}
	}
	return nil
}

// For raw or packaging materials the same master can have factory lots and
// customer lots. The request's reservations determine which physical supplies
// are eligible, including inventory already transferred to that owner's WIP.
func processingPickedOptionsTx(ctx context.Context, tx pgx.Tx, schema string, s app.ProductionPlanComponentSource, request, customer int64) ([]app.ProductionPlanComponentSourceOption, bool, error) {
	holds, err := processingPhysicalHoldsTx(ctx, tx, schema, request, customer)
	if err != nil {
		return nil, false, err
	}
	selected := []processingPhysicalHold{}
	ownerTotals := map[int64][2]int64{}
	owners := []int64{}
	for _, h := range holds {
		if h.stage != s.RecipeStageMaterialID || h.kind != s.ComponentType || h.component != s.ComponentID || h.spec != s.ComponentBOMSpecID {
			continue
		}
		selected = append(selected, h)
		t, ok := ownerTotals[h.owner]
		if !ok {
			owners = append(owners, h.owner)
		}
		ownerTotals[h.owner] = [2]int64{t[0] + h.g, t[1] + h.n}
	}
	if len(selected) == 0 {
		return nil, false, nil
	}
	result := []app.ProductionPlanComponentSourceOption{}
	lookup := func(owner int64, wh string, g, n int64) (app.ProductionPlanComponentSourceOption, error) {
		o := app.ProductionPlanComponentSourceOption{Warehouse: wh, WarehouseName: wh, OwnerCustomerID: owner}
		actualG, actualN, err := componentSourceAvailabilityTx(ctx, tx, schema, s.ComponentType, s.ComponentID, s.ComponentBOMSpecID, s.ComponentBOMVariantID, s.ComponentSpecG, wh, owner, false)
		if err == nil {
			o.AvailableG = min(g, actualG)
			o.AvailableUnits = min(n, actualN)
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(w.name,w.code),w.sort_order,COALESCE(c.name,'工厂') FROM %[1]s.warehouses w LEFT JOIN %[1]s.customers c ON c.id=$2 WHERE w.code=$1 AND w.active AND COALESCE(w.customer_id,0) IN (0,$2)`, schema), wh, owner).Scan(&o.WarehouseName, &o.SortOrder, &o.OwnerName)
			if err == pgx.ErrNoRows {
				o.AvailableG = 0
				o.AvailableUnits = 0
				err = nil
			}
		}
		return o, err
	}
	// Credit only submitted transfers tied to this component source, never loose
	// WIP from another order belonging to the same owner.
	type origin struct {
		owner int64
		wh    string
	}
	moved := map[origin][2]int64{}
	if s.ID > 0 {
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.owner_customer_id,i.from_warehouse,sum(greatest(l.qty_g,l.equivalent_qty_g))::bigint,sum(l.qty_units)::bigint FROM %[1]s.production_plan_material_transfer_links l JOIN %[1]s.stock_entries e ON e.id=l.stock_entry_id AND e.status='submitted' AND NOT e.is_return JOIN %[1]s.stock_entry_items i ON i.id=l.stock_entry_item_id WHERE l.component_source_id=$1 AND i.to_warehouse='wip' GROUP BY i.owner_customer_id,i.from_warehouse`, schema), s.ID)
		if err != nil {
			return nil, false, err
		}
		for rows.Next() {
			var k origin
			var g, n int64
			if err = rows.Scan(&k.owner, &k.wh, &g, &n); err != nil {
				rows.Close()
				return nil, false, err
			}
			moved[k] = [2]int64{g, n}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, false, err
		}
	}
	for _, h := range selected {
		if h.warehouse == "wip" {
			continue
		}
		transferred := moved[origin{h.owner, h.warehouse}]
		g, n := max(int64(0), h.g-transferred[0]), max(int64(0), h.n-transferred[1])
		t := ownerTotals[h.owner]
		ownerTotals[h.owner] = [2]int64{t[0] - g, t[1] - n}
		o, err := lookup(h.owner, h.warehouse, g, n)
		if err != nil {
			return nil, false, err
		}
		if o.AvailableG > 0 || o.AvailableUnits > 0 {
			result = append(result, o)
		}
	}
	for _, owner := range owners {
		t := ownerTotals[owner]
		if t[0] == 0 && t[1] == 0 {
			continue
		}
		o, err := lookup(owner, "wip", t[0], t[1])
		if err != nil {
			return nil, false, err
		}
		if o.AvailableG > 0 || o.AvailableUnits > 0 {
			result = append(result, o)
		}
	}
	return result, true, nil
}
