package customerportal

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
)

func (r Repository) requireProcessingTypeAccessTx(ctx context.Context, tx pgx.Tx, c int64) error {
	var active bool
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %[1]s.customer_portal_profiles p JOIN %[1]s.customers c ON c.id=p.customer_id AND c.active WHERE p.customer_id=$1 AND p.enabled AND p.status='active')", r.schema), c).Scan(&active); err != nil {
		return err
	}
	if !active {
		return app.ErrCapabilityNotEnabled
	}
	caps, err := r.capabilitiesForCustomerTx(ctx, tx, c)
	if err != nil {
		return err
	}
	if !(app.CurrentContext{Capabilities: caps}).HasCapability(app.CapabilityProcessing) {
		return app.ErrCapabilityNotEnabled
	}
	return nil
}
func (r Repository) processingWorkOrderTypeTx(ctx context.Context, tx pgx.Tx, customerID, typeID, versionID int64) (app.ProcessingWorkOrderType, error) {
	var p app.ProcessingWorkOrderType
	if err := r.requireProcessingTypeAccessTx(ctx, tx, customerID); err != nil {
		return p, err
	}
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.config FROM %[1]s.processing_work_order_types t JOIN %[1]s.processing_work_order_type_versions v ON t.published_version_id=v.id AND v.type_id=t.id WHERE t.active AND t.id=$1 AND v.id=$2 AND (v.config->>'all_customers'='true' OR v.config->'customer_ids' @> to_jsonb(ARRAY[$3::bigint])) FOR SHARE OF t`, r.schema), typeID, versionID, customerID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, app.ErrWorkOrderTypeUnavailable
	}
	return p, err
}
func acceptsWorkOrderSource(input, kind string) bool {
	return input == kind || input == "roasted_or_powder" && (kind == "roasted" || kind == "powder")
}
func (r Repository) workOrderTypeSourceTx(ctx context.Context, tx pgx.Tx, customerID int64, kind string, source app.ProcessingStockSource, allowDepleted bool) (string, error) {
	if source.ItemID <= 0 {
		return "", app.ErrProcessingStockRouteUnavailable
	}
	rows, err := r.workOrderSourceCandidates(ctx, tx, customerID, source.ItemID, allowDepleted)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if row.ProcessingStockSource == source && acceptsWorkOrderSource(kind, row.Kind) {
			return row.Kind, nil
		}
	}
	return "", app.ErrProcessingStockRouteUnavailable
}
func (r Repository) workOrderSourceCandidates(ctx context.Context, tx pgx.Tx, customerID, itemID int64, allowDepleted bool) ([]app.ProcessingWorkOrderSource, error) {
	// A material recorded as generic semi-finished is classified only when its active manufacturing BOM's route matches a configured roasting or grinding route.
	q := fmt.Sprintf(`WITH configured AS (
 SELECT v.config c FROM %[1]s.processing_work_order_type_versions v JOIN %[1]s.processing_work_order_types t ON t.published_version_id=v.id WHERE t.active AND (v.config->>'all_customers'='true' OR v.config->'customer_ids' @> to_jsonb(ARRAY[$1::bigint]))
 ), mat AS (
 SELECT DISTINCT m.id,m.name,CASE WHEN NOT m.is_semi_finished AND lower(trim(m.kind)) IN ('bean','raw_bean','raw-bean','green_bean','green-bean') THEN 'green'
 WHEN m.is_semi_finished AND lower(trim(m.kind)) IN ('roasted','roasted_bean','roasted-bean') THEN 'roasted'
 WHEN m.is_semi_finished AND lower(trim(m.kind)) IN ('powder','coffee_powder','ground_coffee') THEN 'powder'
 WHEN m.is_semi_finished AND ver.process_route_id>0 AND EXISTS(SELECT 1 FROM configured WHERE c->>'output_kind'='bulk_roasted' AND (c->>'route_id')::bigint=ver.process_route_id) THEN 'roasted'
 WHEN m.is_semi_finished AND ver.process_route_id>0 AND EXISTS(SELECT 1 FROM configured WHERE (c->>'grind_route_id')::bigint=ver.process_route_id) THEN 'powder' END kind
 FROM %[1]s.materials m JOIN %[1]s.material_batches b ON b.material_id=m.id AND b.owner_customer_id=$1 AND b.status='active'
 JOIN %[1]s.material_batch_locations l ON l.material_batch_id=b.id JOIN %[1]s.warehouses w ON w.code=l.warehouse AND w.customer_id=$1 AND w.is_virtual AND w.active AND w.kind IN ('raw','raw_materials')
 LEFT JOIN %[1]s.production_bom_output_bindings binding ON binding.output_type='material' AND binding.output_id=m.id AND binding.is_default
 LEFT JOIN %[1]s.production_bom_versions ver ON ver.id=binding.bom_version_id AND ver.status='published'
 WHERE m.deprecated_at IS NULL AND lower(trim(m.unit)) IN ('g','kg','克','千克','公斤') AND ($2::bigint=0 OR m.id=$2) AND COALESCE(b.quality_status,'unchecked') NOT IN ('reject','hold')
 )SELECT id,name,kind,CASE WHEN kind='green' THEN 'green_bean' ELSE 'semi_finished' END,0::bigint,0::bigint,0::bigint FROM mat WHERE kind IS NOT NULL
 UNION ALL
 SELECT DISTINCT p.id,p.name,'roasted','finished_product',p.id,b.bom_spec_id,b.bom_variant_id FROM %[1]s.stock_batches b JOIN %[1]s.products p ON p.id=b.item_id AND p.active AND p.product_kind IN ('roasted','roasted_bean')
 JOIN %[1]s.production_bom_version_variants v ON v.id=b.bom_variant_id AND v.bom_spec_id=b.bom_spec_id
 JOIN %[1]s.production_bom_specs sp ON sp.id=v.bom_spec_id
 WHERE b.owner_customer_id=$1 AND b.item_type='finished_product' AND b.spec_g=0 AND ($2::bigint=0 OR b.item_id=$2) AND lower(trim(COALESCE(NULLIF(v.inventory_unit,''),sp.inventory_unit))) IN ('g','kg','克','千克','公斤')
 AND COALESCE(b.quality_status,'unchecked') NOT IN ('reject','hold')
 -- Retain an exhausted source for ERP ordering only if that same eligible
 -- batch belongs to the customer and was held in their finished warehouse.
 AND (b.remaining_g>0 OR b.remaining_units>0 OR (
   $3::boolean AND b.remaining_g=0 AND b.remaining_units=0 AND EXISTS (
     SELECT 1 FROM %[1]s.warehouses w
     WHERE w.active AND w.is_virtual AND w.customer_id=$1
       AND w.kind IN ('finished','customer_finished','customer_processing','customer','shared_finished')
       AND w.code=(
         SELECT l.warehouse FROM %[1]s.stock_ledger_entries l
         WHERE l.item_type=b.item_type AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id
           AND l.owner_customer_id=b.owner_customer_id AND (l.source_batch_code=b.batch_code OR l.source_batch_id=b.batch_code)
         ORDER BY l.id DESC LIMIT 1
       )
   )
 ))
 ORDER BY 2,1,6,7`, r.schema)
	rows, err := tx.Query(ctx, q, customerID, itemID, allowDepleted)
	if err != nil {
		return nil, err
	}
	var out []app.ProcessingWorkOrderSource
	for rows.Next() {
		var p app.ProcessingWorkOrderSource
		if err := rows.Scan(&p.ItemID, &p.Name, &p.Kind, &p.InventoryType, &p.ProductID, &p.BomSpecID, &p.BomVariantID); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	visible := out[:0]
	for _, row := range out {
		if row.InventoryType == "finished_product" {
			ok, e := r.processingStockSourceVisibleTx(ctx, tx, customerID, row.ProcessingStockSource)
			if e != nil {
				return nil, e
			}
			if !ok {
				continue
			}
		}
		kind := "material"
		if row.ProductID != 0 {
			kind = "finished_product"
		}
		supplies, _, e := r.processingScopedSupplyTx(ctx, tx, customerID, row.ItemID, kind, row.BomSpecID, row.SpecG, false, row.BomVariantID)
		if e != nil {
			return nil, e
		}
		for _, s := range supplies {
			if s.OwnerType == "customer" && s.BoundWarehouse && stockProcessingWarehouseKind(s.WarehouseKind, row.InventoryType) {
				row.AvailableQtyG += s.AvailableG
			}
		}
		visible = append(visible, row)
	}
	expected, err := r.expectedRoastedTypeSourcesTx(ctx, tx, customerID, itemID)
	if err != nil {
		return nil, err
	}
	return append(visible, expected...), nil
}
func (r Repository) ListProcessingWorkOrderTypesForCustomer(ctx context.Context, customerID int64) ([]app.ProcessingWorkOrderType, error) {
	return r.listProcessingWorkOrderTypes(ctx, customerID, false)
}

func (r Repository) ListFulfillmentWorkOrderTypesForCustomer(ctx context.Context, customerID int64) ([]app.ProcessingWorkOrderType, error) {
	return r.listProcessingWorkOrderTypes(ctx, customerID, true)
}

func (r Repository) listProcessingWorkOrderTypes(ctx context.Context, customerID int64, allowDepleted bool) ([]app.ProcessingWorkOrderType, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = r.requireProcessingTypeAccessTx(ctx, tx, customerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT v.config FROM %[1]s.processing_work_order_types t
		JOIN %[1]s.processing_work_order_type_versions v ON t.published_version_id=v.id
		WHERE t.active AND (v.config->>'all_customers'='true' OR v.config->'customer_ids' @> to_jsonb(ARRAY[$1::bigint]))
		  AND (COALESCE((v.config->>'product_id')::bigint,0)=0 OR EXISTS (
			SELECT 1 FROM %[1]s.products p
			JOIN %[1]s.production_bom_output_bindings b ON b.output_type='product' AND b.output_id=p.id AND b.is_default
			JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active'
			JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.status='published'
			JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=ver.id
			WHERE p.id=(v.config->>'product_id')::bigint AND p.active AND p.customer_id=$1 AND p.is_processing_product
			  AND variant.id=(v.config->>'bom_variant_id')::bigint AND variant.bom_spec_id=(v.config->>'bom_spec_id')::bigint
		  )) ORDER BY t.id`, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	types := []app.ProcessingWorkOrderType{}
	for rows.Next() {
		var p app.ProcessingWorkOrderType
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return nil, err
		}
		p.CustomerIDs = nil
		p.AllCustomers = false
		p.CreatorVersionID = 0
		p.CreatorTemplateID = 0
		p.CreatorRevision = 0
		types = append(types, p)
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if len(types) > 0 {
		// Existing published catalogues predate the distinction between material
		// ownership and manufacture. Enrich the response without republishing them.
		if err := r.markPrivateIntermediatesTx(ctx, tx, customerID, types); err != nil {
			return nil, err
		}
		edges, e := r.roastCatalogTx(ctx, tx, customerID)
		if e != nil {
			return nil, e
		}
		dynamic, err := r.dynamicEnabledTx(ctx, tx, customerID)
		if err != nil {
			return nil, err
		}
		for i, p := range types {
			types[i].DynamicProcessing = dynamic && p.ProductID > 0
			if edge, found := edges[p.ID]; found {
				types[i].RoastRequired = edge.Kind == "bean"
				types[i].RoastDownstream = !types[i].RoastRequired
			}
		}
		sources, e := r.workOrderSourceCandidates(ctx, tx, customerID, 0, allowDepleted)
		if e != nil {
			return nil, e
		}
		for i := range types {
			for _, s := range sources {
				if acceptsWorkOrderSource(types[i].InputKind, s.Kind) {
					types[i].Sources = append(types[i].Sources, s)
				}
			}
		}
	}
	return types, tx.Commit(ctx)
}
