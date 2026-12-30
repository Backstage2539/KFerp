package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"
	"time"

	app "orderapp/internal/application/customerfulfillment"
	inventorydomain "orderapp/internal/domain/inventory"
	customerstock "orderapp/internal/infrastructure/postgres/customerstock"
	"orderapp/internal/infrastructure/postgres/materials"
)

type customerAssetState struct {
	row        app.CustomerAssetInventory
	warehouses map[string]int
}

func (r *Repository) ListCustomerAssetInventory(ctx context.Context, query app.CustomerAssetInventoryQuery) ([]app.CustomerAssetInventory, error) {
	scope, err := r.CustomerAssetInventoryScope(ctx, query.CustomerID)
	if err != nil {
		return nil, err
	}
	if len(scope.Warehouses) == 0 || query.InventoryType != "" && !customerInventoryScopeAllowsType(scope, query.InventoryType) {
		return []app.CustomerAssetInventory{}, nil
	}
	codes := customerInventoryWarehouseCodes(scope)
	states := make([]*customerAssetState, 0)
	if query.InventoryType == "" || query.InventoryType == "finished_product" {
		finished, err := r.customerFinishedAssetInventory(ctx, query.CustomerID, codes, query.PhysicalOnly)
		if err != nil {
			return nil, err
		}
		states = append(states, finished...)
	}
	if query.InventoryType == "" || query.InventoryType == "raw_material" || query.InventoryType == "green_bean" || query.InventoryType == "packaging" || query.InventoryType == "semi_finished" {
		materials, err := r.customerMaterialAssetInventory(ctx, query.CustomerID, query.InventoryType, scope)
		if err != nil {
			return nil, err
		}
		states = append(states, materials...)

	}
	needle := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(query.Q)), ""))
	out := make([]app.CustomerAssetInventory, 0, len(states))
	for _, state := range states {
		if !customerInventoryScopeAllowsType(scope, state.row.InventoryType) {
			continue
		}
		if needle != "" {
			search := strings.ToLower(strings.Join(strings.Fields(state.row.ItemName+state.row.ItemCode+state.row.Spec), ""))
			if !strings.Contains(search, needle) {
				continue
			}
		}
		sort.SliceStable(state.row.Warehouses, func(i, j int) bool {
			return state.row.Warehouses[i].WarehouseName < state.row.Warehouses[j].WarehouseName
		})
		sort.SliceStable(state.row.Batches, func(i, j int) bool {
			if state.row.Batches[i].InboundAt != state.row.Batches[j].InboundAt {
				return state.row.Batches[i].InboundAt > state.row.Batches[j].InboundAt
			}
			return state.row.Batches[i].BatchID > state.row.Batches[j].BatchID
		})
		out = append(out, state.row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].InventoryType != out[j].InventoryType {
			return customerAssetTypeOrder(out[i].InventoryType) < customerAssetTypeOrder(out[j].InventoryType)
		}
		return out[i].ItemName < out[j].ItemName
	})
	return out, nil
}

func (r *Repository) customerFinishedAssetInventory(ctx context.Context, customerID int64, codes []string, physicalOnly bool) ([]*customerAssetState, error) {
	snapshot, err := r.loadCustomerFinishedStock(ctx, r.pool, customerID, false, 0, physicalOnly, customerInventoryWarehouseSet(codes))
	if err != nil {
		return nil, err
	}
	inProduction := map[string]float64{}
	if !physicalOnly && relationExists(ctx, r.pool, fmt.Sprintf("%s.processing_job_request_items", r.schema)) {
		rows, err := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT i.product_id,COALESCE(i.bom_spec_id,0),i.spec_g,
			       SUM(GREATEST(i.target_qty-COALESCE(receipt.actual_inbound_qty,0),0))::float8
			FROM %s.processing_job_request_items i
			JOIN %s.processing_job_requests request ON request.id=i.request_id
			JOIN %s.work_orders wo ON wo.id=i.linked_work_order_id AND wo.status NOT IN ('completed','stopped','cancelled')
			LEFT JOIN LATERAL (
				SELECT SUM(CASE WHEN si.qty_units>0 THEN si.qty_units
				                    WHEN lower(i.inventory_unit) IN ('kg','千克','公斤') THEN si.qty_g/1000.0
				                    WHEN lower(i.inventory_unit) IN ('g','克') THEN si.qty_g
				                    WHEN si.spec_g>0 THEN si.qty_g/si.spec_g ELSE 0 END) AS actual_inbound_qty
				FROM %s.stock_entries se
				JOIN %s.stock_entry_items si ON si.stock_entry_id=se.id
				WHERE se.work_order_id=i.linked_work_order_id AND se.status='submitted'
				  AND (se.purpose='manufacture' OR (se.entry_type='finished_receipt' AND (se.source_type='work_order_complete' OR se.source_type IN ('operation_completion','operation_correction'))))
				  AND COALESCE(se.is_return,false)=false
				  AND si.item_type='finished_product' AND si.product_id=i.product_id AND si.owner_customer_id=$1
				  AND (COALESCE(i.bom_spec_id,0)=0 OR si.bom_spec_id=i.bom_spec_id)
			) receipt ON true
			WHERE request.customer_id=$1
			  AND request.status NOT IN ('completed','cancelled','rejected')
			  AND i.status NOT IN ('completed','cancelled')
			  AND i.linked_work_order_id>0 AND i.target_warehouse=ANY($2::text[])
			GROUP BY i.product_id,COALESCE(i.bom_spec_id,0),i.spec_g
		`, r.schema, r.schema, r.schema, r.schema, r.schema), customerID, codes)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var productID, bomSpecID, specG int64
			var qty float64
			if err := rows.Scan(&productID, &bomSpecID, &specG, &qty); err != nil {
				rows.Close()
				return nil, err
			}
			inProduction[miniStockKey(productID, bomSpecID, specG)] += qty
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	availableByWarehouse := map[string]float64{}
	looseVariants := make(map[string]int64)
	for _, candidate := range snapshot.Candidates {
		qty := float64(candidate.AvailableQty)
		if candidate.BomSpecID > 0 && candidate.BulkGrams > 0 {
			qty = float64(candidate.AvailableG) / float64(candidate.BulkGrams)
			key := miniStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG)
			prior, found := looseVariants[key]
			switch {
			case candidate.Legacy || candidate.BatchID <= 0 || candidate.BomVariantID <= 0:
				looseVariants[key] = 0
			case !found:
				looseVariants[key] = candidate.BomVariantID
			case prior != candidate.BomVariantID:
				looseVariants[key] = 0
			}
		}
		availableByWarehouse[miniWarehouseStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG, candidate.Warehouse)] += qty
	}
	byKey := map[string]*customerAssetState{}
	states := make([]*customerAssetState, 0)
	for _, inventory := range snapshot.Inventory {
		key := miniStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG)
		state := byKey[key]
		if state == nil {
			unit := strings.TrimSpace(inventory.InventoryUnit)
			if unit == "" {
				unit = "件"
			}
			spec := inventory.BomSpecName
			if spec == "" && inventory.SpecG > 0 {
				spec = fmt.Sprintf("%dg", inventory.SpecG)
			}
			state = &customerAssetState{row: app.CustomerAssetInventory{
				InventoryType: "finished_product", ItemID: inventory.ProductID, ProductID: inventory.ProductID,
				BomSpecID: inventory.BomSpecID, BomVariantID: inventory.BomVariantID, SpecG: inventory.SpecG,
				ItemCode: inventory.SKUCode, ItemName: inventory.ProductName, Spec: spec, Unit: unit,
				QualityStatus: "available", Warehouses: []app.CustomerAssetWarehouseBalance{}, Batches: []app.CustomerAssetInventoryBatch{},
			}, warehouses: map[string]int{}}
			state.row.InProductionQty = float64(inProduction[key])
			byKey[key] = state
			states = append(states, state)
		}
		available := availableByWarehouse[miniWarehouseStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG, inventory.Warehouse)]
		total, reserved := assetFinishedQuantity(inventory.BomSpecID, inventory.InventoryUnit, inventory.TotalQty, inventory.ReservedQty, inventory.TotalG, inventory.ReservedG)
		state.row.TotalQty += total
		state.row.AvailableQty += available
		state.row.OccupiedQty += reserved
		idx, ok := state.warehouses[inventory.Warehouse]
		if !ok {
			idx = len(state.row.Warehouses)
			state.warehouses[inventory.Warehouse] = idx
			state.row.Warehouses = append(state.row.Warehouses, app.CustomerAssetWarehouseBalance{WarehouseCode: inventory.Warehouse, WarehouseName: inventory.WarehouseName})
		}
		state.row.Warehouses[idx].TotalQty += total
		state.row.Warehouses[idx].AvailableQty += available
		state.row.Warehouses[idx].OccupiedQty += reserved
	}
	for key, state := range byKey {
		state.row.PhysicalAvailableQty = state.row.AvailableQty
		// Route the card from a traceable loose batch's frozen variant even if the catalog advanced.
		if variant := looseVariants[key]; variant > 0 {
			state.row.BomVariantID = variant
		}
	}
	if !physicalOnly {
		supplies, e := customerstock.ListSupply(ctx, r.pool, r.schema, customerID, "", false)
		if e != nil {
			return nil, e
		}
		allowed := customerInventoryWarehouseSet(codes)
		for _, s := range supplies {
			if !allowed[s.Warehouse] {
				continue
			}
			key := miniStockKey(s.ProductID, s.BomSpecID, s.SpecG)
			state := byKey[key]
			if state == nil {
				unit := s.InventoryUnit
				if unit == "" {
					unit = "件"
				}
				spec := s.BomSpecName
				if spec == "" && s.SpecG > 0 {
					spec = fmt.Sprintf("%dg", s.SpecG)
				}
				state = &customerAssetState{row: app.CustomerAssetInventory{InventoryType: "finished_product", ItemID: s.ProductID, ProductID: s.ProductID, BomSpecID: s.BomSpecID, BomVariantID: s.BomVariantID, SpecG: s.SpecG, ItemCode: s.SKUCode, ItemName: s.ProductName, Spec: spec, Unit: unit, QualityStatus: "pending_receipt", Warehouses: []app.CustomerAssetWarehouseBalance{}, Batches: []app.CustomerAssetInventoryBatch{}}, warehouses: map[string]int{}}
				byKey[key] = state
				states = append(states, state)
			}
			state.row.PendingInboundQty += float64(s.PendingQty)
			state.row.PendingReservedQty += float64(s.ReservedQty)
			state.row.TotalQty += float64(s.PendingQty)
			state.row.AvailableQty += float64(s.AvailableQty)
			state.row.OccupiedQty += float64(s.ReservedQty)
			idx, ok := state.warehouses[s.Warehouse]
			if !ok {
				idx = len(state.row.Warehouses)
				state.warehouses[s.Warehouse] = idx
				state.row.Warehouses = append(state.row.Warehouses, app.CustomerAssetWarehouseBalance{WarehouseCode: s.Warehouse, WarehouseName: s.Warehouse})
			}
			state.row.Warehouses[idx].AvailableQty += float64(s.AvailableQty)
			state.row.Warehouses[idx].OccupiedQty += float64(s.ReservedQty)
		}
	}
	for _, batch := range snapshot.Batches {
		key := miniStockKey(batch.ProductID, batch.BomSpecID, batch.SpecG)
		state := byKey[key]
		if state == nil {
			continue
		}
		total, reserved := assetFinishedQuantity(batch.BomSpecID, batch.InventoryUnit, batch.PhysicalQty, batch.ReservedQty, batch.PhysicalG, batch.ReservedG)
		available := total - reserved
		if available < 0 || !miniDirectShipQualityAvailable(batch.QualityStatus) {
			available = 0
		}
		inbound := ""
		if batch.InboundAt != nil {
			inbound = batch.InboundAt.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 15:04:05")
		}
		state.row.Batches = append(state.row.Batches, app.CustomerAssetInventoryBatch{
			BatchID: batch.BatchID, BatchNo: batch.BatchCode, WarehouseCode: batch.Warehouse,
			WarehouseName: batch.WarehouseName, TotalQty: total, AvailableQty: available,
			OccupiedQty: reserved, QualityStatus: batch.QualityStatus, InboundAt: inbound,
		})
		if !miniDirectShipQualityAvailable(batch.QualityStatus) {
			state.row.QualityStatus = batch.QualityStatus
		}
	}
	// A stock row may mix many orders and untraceable stock. Add only the
	// retained-order entitlements whose product, spec and warehouse are known.
	if !physicalOnly {
		orderSources, err := r.customerInventoryOrderSources(ctx, customerID, codes)
		if err != nil {
			return nil, err
		}
		for key, sources := range orderSources {
			if state := byKey[key]; state != nil {
				state.row.OrderSources = sources
			}
		}
	}
	productIDs := make([]int64, 0, len(states))
	for _, state := range states {
		productIDs = append(productIDs, state.row.ProductID)
	}
	if len(productIDs) > 0 {
		rows, err := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT id, name, COALESCE(product_kind,''),
			       active AND COALESCE(is_processing_product,false)=true AND COALESCE(customer_id,0)=$2
			FROM %s.products WHERE id=ANY($1::bigint[])
		`, r.schema), productIDs, customerID)
		if err != nil {
			return nil, err
		}
		type inventoryProduct struct {
			name, kind string
			processing bool
		}
		products := map[int64]inventoryProduct{}
		for rows.Next() {
			var id int64
			var product inventoryProduct
			if err := rows.Scan(&id, &product.name, &product.kind, &product.processing); err != nil {
				rows.Close()
				return nil, err
			}
			products[id] = product
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		for _, state := range states {
			product := products[state.row.ProductID]
			state.row.ProductKind = product.kind
			if inventorydomain.IsLooseRoastedStock(product.kind, state.row.Unit) {
				state.row.DisplayCategory = "semi_finished"
			}
			state.row.CanCreateProcessingRequest = product.processing
			if state.row.BomSpecID > 0 && strings.TrimSpace(product.name) != "" {
				state.row.ItemName = product.name
			}
			if state.row.BomSpecID == 0 && state.row.SpecG > 0 && state.row.Unit == "件" &&
				(product.kind == "roasted" || product.kind == "roasted_bean" || product.kind == "drip_bag") {
				state.row.Unit = "袋"
			}
		}
	}
	return states, nil
}

type materialHoldKey struct {
	material  int64
	warehouse string
	batch     int64 // Zero is an unallocated hold at the source warehouse.
}

type materialHolds map[materialHoldKey][2]int64

// A lot-specific commitment cannot take stock from a later replenishment.
// Only the still unassigned balance can draw from any eligible lot.
func (held materialHolds) take(material int64, warehouse string, batch, grams, units int64) (int64, int64) {
	bound := held[materialHoldKey{material, warehouse, batch}]
	key := materialHoldKey{material, warehouse, 0}
	open := held[key]
	g, n := min(grams, bound[0]), min(units, bound[1])
	otherG, otherN := min(grams-g, open[0]), min(units-n, open[1])
	if otherG > 0 || otherN > 0 {
		held[key] = [2]int64{open[0] - otherG, open[1] - otherN}
	}
	return g + otherG, n + otherN
}

func (r *Repository) customerMaterialHoldsTx(ctx context.Context, tx pgx.Tx, customerID int64, codes []string) (materialHolds, error) {
	reserved := materialHolds{}
	var sources []string
	if relationExists(ctx, tx, r.schema+".customer_processing_material_reservations") {
		sources = append(sources, `SELECT material_id,source_warehouse_code,0::bigint,
			       SUM(GREATEST(reserved_g-consumed_g-returned_g,0))::bigint,
			       SUM(GREATEST(reserved_units-consumed_units-returned_units,0))::bigint,
			       bool_or(coalesce((to_jsonb(m)->>'work_order_id')::bigint,0)>0)
			FROM %[1]s.customer_processing_material_reservations m
			WHERE source_customer_id=$1 AND status='reserved' AND component_type='material' AND source_warehouse_code=ANY($2::text[])
			GROUP BY material_id,source_warehouse_code`)
	}
	if relationExists(ctx, tx, r.schema+".customer_processing_supply_batch_holds") {
		sources = append(sources, `SELECT DISTINCT (to_jsonb(s)->>'supplier_material_id')::bigint,h.warehouse,0::bigint,0::bigint,0::bigint,true
			FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=s.id
			WHERE s.customer_id=$1 AND (to_jsonb(s)->>'supplier_material_id')::bigint>0
			AND s.status IN ('reserved','partially_converted') AND h.warehouse=ANY($2::text[])`)
	}
	if relationExists(ctx, tx, r.schema+".work_order_material_reservation_batches") {
		sources = append(sources, `SELECT component_id,warehouse,material_batch_id,
			       SUM(GREATEST(reserved_g-consumed_g-returned_g,0))::bigint,
			       SUM(GREATEST(reserved_units-consumed_units-returned_units,0))::bigint,true
			FROM %[1]s.work_order_material_reservation_batches
			WHERE owner_customer_id=$1 AND warehouse=ANY($2::text[]) AND component_type='material'
			  AND component_bom_spec_id=0 AND material_batch_id>0 AND status='reserved'
			GROUP BY component_id,warehouse,material_batch_id`)
	}
	if len(sources) == 0 {
		return reserved, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(strings.Join(sources, " UNION ALL "), r.schema), customerID, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reconcile := map[materialHoldKey]bool{}
	for rows.Next() {
		var k materialHoldKey
		var qty [2]int64
		var linked bool
		if err := rows.Scan(&k.material, &k.warehouse, &k.batch, &qty[0], &qty[1], &linked); err != nil {
			return nil, err
		}
		if k.batch > 0 || !linked {
			reserved[k] = qty
		}
		if linked {
			k.batch = 0
			reconcile[k] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The request and the batch reserved for its work order describe the
	// same demand. The shared resolver returns only the unfulfilled part.
	for k := range reconcile {
		delete(reserved, k)
		holds, err := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, r.schema, "material", k.material, 0, customerID, k.warehouse, 0, 0)
		if err != nil {
			return nil, err
		}
		for _, h := range holds {
			key := materialHoldKey{k.material, k.warehouse, h.BatchID}
			qty := reserved[key]
			reserved[key] = [2]int64{qty[0] + h.G, qty[1] + h.Units}
		}
	}
	return reserved, nil
}

func (r *Repository) customerMaterialAssetInventory(ctx context.Context, customerID int64, inventoryType string, scope app.CustomerInventoryScope) ([]*customerAssetState, error) {
	codes := customerInventoryWarehouseCodes(scope)
	if !relationExists(ctx, r.pool, fmt.Sprintf("%s.material_batches", r.schema)) || !relationExists(ctx, r.pool, fmt.Sprintf("%s.material_batch_locations", r.schema)) {
		return []*customerAssetState{}, nil
	}
	catalogOwner, err := r.customerMaterialCatalogOwner(ctx, customerID, scope)
	if err != nil {
		return nil, err
	}
	// Stock and its commitments must be read from the same snapshot.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	reserved, err := r.customerMaterialHoldsTx(ctx, tx, customerID, codes)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT m.id,COALESCE(m.code,''),m.name,COALESCE(NULLIF(m.unit,''),'kg'),COALESCE(m.kind,''),COALESCE(m.is_semi_finished,false),
		       %s,
		       b.id,b.batch_code,COALESCE(NULLIF(b.quality_status,''),'unchecked'),
		       to_char(b.received_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),
		       l.warehouse,COALESCE(NULLIF(w.name,''),l.warehouse),w.kind,GREATEST(l.qty_g,0),GREATEST(l.qty_units,0)
		FROM %s.material_batches b
		JOIN %s.materials m ON m.id=b.material_id AND m.deprecated_at IS NULL
		%s
		JOIN %s.material_batch_locations l ON l.material_batch_id=b.id AND (l.qty_g>0 OR l.qty_units>0)
		JOIN %s.warehouses w ON w.code=l.warehouse AND w.customer_id=$1 AND w.is_virtual AND w.active AND w.code=ANY($2::text[])
		WHERE COALESCE(NULLIF(b.owner_customer_id,0),m.owner_customer_id)=$1
		  AND (m.kind<>'other' OR m.is_semi_finished OR w.kind IN ('raw','raw_materials','packaging'))
		ORDER BY m.name,b.received_at DESC,b.id DESC,l.warehouse
	`, customerMaterialClassificationSQL, r.schema, r.schema, fmt.Sprintf(customerMaterialGroupsSQL, r.schema), r.schema, r.schema), customerID, codes, catalogOwner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int64]*customerAssetState{}
	states := make([]*customerAssetState, 0)
	for rows.Next() {
		var materialID, batchID, qtyG, qtyUnits int64
		var code, name, unit, kind, classification, batchNo, quality, inbound, warehouse, warehouseName, warehouseKind string
		var semi bool
		if err := rows.Scan(&materialID, &code, &name, &unit, &kind, &semi, &classification, &batchID, &batchNo, &quality, &inbound, &warehouse, &warehouseName, &warehouseKind, &qtyG, &qtyUnits); err != nil {
			return nil, err
		}
		typeKey := customerMaterialGroup(scope, kind, semi, unit, name, classification)
		// Only legacy "other" items classified as packaging may follow a transfer into a packaging warehouse.
		if typeKey == "" || (warehouseKind == "packaging" && typeKey == "raw_material") {
			continue
		}
		if inventoryType != "" && inventoryType != typeKey && !(inventoryType == "green_bean" && typeKey == "raw_material") {
			continue
		}
		state := byID[materialID]
		if state == nil {
			state = &customerAssetState{row: app.CustomerAssetInventory{
				InventoryType: typeKey, ItemID: materialID, ItemCode: code, ItemName: name, Unit: customerAssetDisplayUnit(unit),
				QualityStatus: "available", Warehouses: []app.CustomerAssetWarehouseBalance{}, Batches: []app.CustomerAssetInventoryBatch{},
			}, warehouses: map[string]int{}}
			byID[materialID] = state
			states = append(states, state)
		}
		qty := customerAssetQuantity(unit, qtyG, qtyUnits)
		var inProduction, available, occupied float64
		if strings.EqualFold(strings.TrimSpace(warehouse), "wip") {
			inProduction = qty
		} else if miniDirectShipQualityAvailable(quality) {
			heldG, heldN := reserved.take(materialID, warehouse, batchID, qtyG, qtyUnits)
			available = customerAssetQuantity(unit, qtyG-heldG, qtyUnits-heldN)
			occupied = customerAssetQuantity(unit, heldG, heldN)
		}
		state.row.OccupiedQty += occupied
		state.row.TotalQty += qty
		state.row.AvailableQty += available
		state.row.InProductionQty += inProduction
		idx, ok := state.warehouses[warehouse]
		if !ok {
			idx = len(state.row.Warehouses)
			state.warehouses[warehouse] = idx
			state.row.Warehouses = append(state.row.Warehouses, app.CustomerAssetWarehouseBalance{WarehouseCode: warehouse, WarehouseName: warehouseName})
		}
		state.row.Warehouses[idx].TotalQty += qty
		state.row.Warehouses[idx].OccupiedQty += occupied
		state.row.Warehouses[idx].AvailableQty += available
		state.row.Warehouses[idx].InProductionQty += inProduction
		state.row.Batches = append(state.row.Batches, app.CustomerAssetInventoryBatch{
			BatchID: batchID, BatchNo: batchNo, WarehouseCode: warehouse, WarehouseName: warehouseName,
			TotalQty: qty, AvailableQty: available, OccupiedQty: occupied, InProductionQty: inProduction, QualityStatus: quality, InboundAt: inbound,
		})
		if !miniDirectShipQualityAvailable(quality) {
			state.row.QualityStatus = quality
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	for _, state := range byID {
		state.row.PhysicalAvailableQty = state.row.AvailableQty
	}
	return states, nil
}

func (r *Repository) customerLegacyCustodyAssetInventory(ctx context.Context, customerID int64, inventoryType string, existing []*customerAssetState) ([]*customerAssetState, error) {
	if !relationExists(ctx, r.pool, fmt.Sprintf("%s.customer_custody_balances", r.schema)) {
		return []*customerAssetState{}, nil
	}
	seen := map[string]bool{}
	for _, state := range existing {
		seen[state.row.InventoryType+":"+strings.ToLower(strings.TrimSpace(state.row.ItemName))] = true
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT b.item_id,b.item_type,b.item_name,b.spec,b.quantity_g,b.quantity_units,COALESCE(NULLIF(i.unit,''),'')
		FROM %s.customer_custody_balances b
		LEFT JOIN %s.customer_custody_items i ON i.customer_id=b.customer_id AND i.id=b.item_id
		WHERE b.customer_id=$1 AND (b.quantity_g<>0 OR b.quantity_units<>0)
		ORDER BY b.item_type,b.item_name,b.item_id
	`, r.schema, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*customerAssetState, 0)
	for rows.Next() {
		var itemID, qtyG, qtyUnits int64
		var itemType, name, spec, unit string
		if err := rows.Scan(&itemID, &itemType, &name, &spec, &qtyG, &qtyUnits, &unit); err != nil {
			return nil, err
		}
		typeKey := ""
		switch strings.ToLower(strings.TrimSpace(itemType)) {
		case "raw_bean", "green_bean", "bean":
			typeKey = "green_bean"
		case "pack", "packaging":
			typeKey = "packaging"
		case "semi_finished":
			typeKey = "semi_finished"
		}
		if typeKey == "" {
			continue
		}
		if inventoryType != "" && inventoryType != typeKey || seen[typeKey+":"+strings.ToLower(strings.TrimSpace(name))] {
			continue
		}
		if unit == "" {
			if qtyUnits != 0 {
				unit = "件"
			} else {
				unit = "g"
			}
		}
		qty := customerAssetQuantity(unit, qtyG, qtyUnits)
		out = append(out, &customerAssetState{row: app.CustomerAssetInventory{
			InventoryType: typeKey, ItemID: itemID, ItemName: name, Spec: spec, Unit: customerAssetDisplayUnit(unit),
			TotalQty: qty, AvailableQty: qty, QualityStatus: "historical", Legacy: true,
			Warehouses: []app.CustomerAssetWarehouseBalance{}, Batches: []app.CustomerAssetInventoryBatch{},
		}, warehouses: map[string]int{}})
	}
	return out, rows.Err()
}

func (r *Repository) ListCustomerAssetInventoryLedger(ctx context.Context, query app.CustomerAssetInventoryLedgerQuery) ([]app.CustomerAssetInventoryLedgerEntry, error) {
	scope, err := r.CustomerAssetInventoryScope(ctx, query.CustomerID)
	if err != nil {
		return nil, err
	}
	if !customerInventoryScopeAllowsType(scope, query.InventoryType) {
		return []app.CustomerAssetInventoryLedgerEntry{}, nil
	}
	codes := customerInventoryWarehouseCodes(scope)
	if query.InventoryType == "finished_product" {
		return r.customerFinishedAssetLedger(ctx, query, codes)
	}
	return r.customerMaterialAssetLedger(ctx, query, scope)
}

func (r *Repository) customerMaterialAssetLedger(ctx context.Context, query app.CustomerAssetInventoryLedgerQuery, scope app.CustomerInventoryScope) ([]app.CustomerAssetInventoryLedgerEntry, error) {
	codes := customerInventoryWarehouseCodes(scope)
	unit := "kg"
	catalogOwner, err := r.customerMaterialCatalogOwner(ctx, query.CustomerID, scope)
	if err != nil {
		return nil, err
	}
	var kind, name, classification string
	var semi bool
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(m.unit,''),'kg'),COALESCE(m.kind,''),COALESCE(m.is_semi_finished,false),m.name,%s
		FROM %s.materials m
		%s
		WHERE m.id=$1 AND (
		  m.owner_customer_id=$2 OR EXISTS(
		    SELECT 1 FROM %s.material_batches b WHERE b.material_id=m.id AND b.owner_customer_id=$2
		  )
		)
	`, customerMaterialClassificationSQL, r.schema, fmt.Sprintf(customerMaterialGroupsSQL, r.schema), r.schema), query.ItemID, query.CustomerID, catalogOwner).Scan(&unit, &kind, &semi, &name, &classification); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []app.CustomerAssetInventoryLedgerEntry{}, nil
		}
		return nil, err
	}
	if customerMaterialGroup(scope, kind, semi, unit, name, classification) != query.InventoryType {
		return []app.CustomerAssetInventoryLedgerEntry{}, nil
	}
	ledgerItems := "SELECT $1::bigint AS item_id, NULL::text AS batch_code, false AS migrated"
	if relationExists(ctx, r.pool, r.schema+".material_owner_migrations") && relationExists(ctx, r.pool, r.schema+".material_owner_migration_batches") {
		ledgerItems = fmt.Sprintf(migratedMaterialLedgerItemsSQL, r.schema)
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id,to_char(l.created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),
		       COALESCE(l.source_doc_type,''),COALESCE(l.source_doc_type,''),COALESCE(l.source_doc_id,0),
		       COALESCE(l.source_batch_code,''),COALESCE(l.warehouse,''),COALESCE(w.name,''),
		       COALESCE(l.qty_change_g,0),COALESCE(l.qty_change_units,0),COALESCE(to_jsonb(l)->>'note',''),
		       CASE WHEN NOT i.migrated THEN l.qty_after_g END,CASE WHEN NOT i.migrated THEN l.qty_after_units END,
		       COALESCE(NULLIF(e.entry_no,''),NULLIF(l.source_batch_id,''),'')
		FROM %[1]s.stock_ledger_entries l
		JOIN (%[2]s) i ON i.item_id=l.item_id AND (i.batch_code IS NULL OR i.batch_code=l.source_batch_code)
		JOIN %[1]s.warehouses w ON w.code=l.warehouse AND w.customer_id=$2 AND w.is_virtual AND w.active AND w.code=ANY($4::text[])
		LEFT JOIN %[1]s.stock_entries e ON e.id=l.source_doc_id AND (l.source_doc_type IN ('stock_entry','stock_entry_cancel') OR l.source_doc_type=e.entry_type)
		WHERE l.item_type='material' AND (l.owner_customer_id=$2 OR (NOT i.migrated AND l.owner_customer_id=0))
		ORDER BY l.created_at DESC,l.id DESC LIMIT $3
	`, r.schema, ledgerItems), query.ItemID, query.CustomerID, query.Limit, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.CustomerAssetInventoryLedgerEntry, 0)
	for rows.Next() {
		var row app.CustomerAssetInventoryLedgerEntry
		var qtyG, qtyUnits int64
		var afterG, afterUnits *int64
		if err := rows.Scan(&row.ID, &row.OccurredAt, &row.MovementType, &row.SourceType, &row.SourceID, &row.BatchNo,
			&row.WarehouseCode, &row.WarehouseName, &qtyG, &qtyUnits, &row.Note, &afterG, &afterUnits, &row.SourceNo); err != nil {
			return nil, err
		}
		row.Unit = customerAssetDisplayUnit(unit)
		row.QuantityDelta = customerAssetQuantity(unit, qtyG, qtyUnits)
		if afterG != nil && afterUnits != nil {
			balance := ledgerQuantity(row.Unit, 0, *afterG, *afterUnits)
			row.BalanceAfter = &balance
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Ownership migrations move batches to a new material without rewriting posted movements.
// A NULL batch_code preserves direct lookups on materials that were never split for this customer.
const migratedMaterialLedgerItemsSQL = `
	WITH applied AS (
		SELECT id,source_material_id,target_material_id FROM %[1]s.material_owner_migrations
		WHERE owner_customer_id=$2 AND status='applied' AND source_material_id<>target_material_id
		  AND (source_material_id=$1 OR target_material_id=$1)
	)
	SELECT $1::bigint AS item_id,NULL::text AS batch_code,false AS migrated
	WHERE NOT EXISTS (SELECT 1 FROM applied WHERE source_material_id=$1)
	UNION ALL
	SELECT b.material_id,b.batch_code,false
	FROM applied a
	JOIN %[1]s.material_batches b ON b.material_id=a.source_material_id AND b.owner_customer_id=$2
	WHERE a.source_material_id=$1 AND b.batch_code<>''
	  AND NOT EXISTS (SELECT 1 FROM %[1]s.material_owner_migration_batches mb WHERE mb.migration_id=a.id AND mb.batch_code=b.batch_code)
	UNION ALL
	SELECT a.source_material_id,b.batch_code,true
	FROM applied a
	JOIN %[1]s.materials m ON m.id=a.target_material_id AND m.owner_customer_id=$2
	JOIN %[1]s.material_owner_migration_batches mb ON mb.migration_id=a.id
	  AND mb.source_material_id=a.source_material_id AND mb.target_material_id=m.id AND mb.owner_customer_id=$2
	JOIN %[1]s.material_batches b ON b.id=mb.material_batch_id AND b.batch_code=mb.batch_code
	  AND b.material_id=m.id AND b.owner_customer_id=$2
	WHERE m.id=$1 AND b.batch_code<>''
	  AND NOT EXISTS (
		SELECT 1 FROM %[1]s.material_owner_migration_batches other
		WHERE other.migration_id=a.id AND other.batch_code=b.batch_code AND other.material_batch_id<>b.id
	  )`

func (r *Repository) customerLegacyCustodyLedger(ctx context.Context, query app.CustomerAssetInventoryLedgerQuery) ([]app.CustomerAssetInventoryLedgerEntry, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id,to_char(l.occurred_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),
		       COALESCE(l.movement_type,''),COALESCE(l.source_type,''),l.source_id,
		       l.qty_g_delta,l.qty_units_delta,COALESCE(l.note,''),COALESCE(NULLIF(i.unit,''),'')
		FROM %s.customer_custody_ledger_entries l
		LEFT JOIN %s.customer_custody_items i ON i.customer_id=l.customer_id AND i.id=l.item_id
		WHERE l.customer_id=$1 AND l.item_id=$2 ORDER BY l.occurred_at DESC,l.id DESC LIMIT $3
	`, r.schema, r.schema), query.CustomerID, query.ItemID, query.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.CustomerAssetInventoryLedgerEntry, 0)
	for rows.Next() {
		var row app.CustomerAssetInventoryLedgerEntry
		var qtyG, qtyUnits int64
		var unit string
		if err := rows.Scan(&row.ID, &row.OccurredAt, &row.MovementType, &row.SourceType, &row.SourceID, &qtyG, &qtyUnits, &row.Note, &unit); err != nil {
			return nil, err
		}
		if unit == "" {
			if qtyUnits != 0 {
				unit = "件"
			} else {
				unit = "g"
			}
		}
		row.Unit = customerAssetDisplayUnit(unit)
		row.QuantityDelta = customerAssetQuantity(unit, qtyG, qtyUnits)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) customerFinishedAssetLedger(ctx context.Context, query app.CustomerAssetInventoryLedgerQuery, codes []string) ([]app.CustomerAssetInventoryLedgerEntry, error) {
	parcelRef := "NULL::text"
	if relationExists(ctx, r.pool, r.schema+".customer_processing_parcels") {
		parcelRef = fmt.Sprintf(`(SELECT p.tracking_no FROM %s.customer_processing_parcels p WHERE l.source_doc_type='customer_processing_parcel' AND p.id=l.source_doc_id AND p.customer_id=$2)`, r.schema)
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id,to_char(l.created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),
		       COALESCE(l.source_doc_type,''),COALESCE(l.source_doc_type,''),COALESCE(l.source_doc_id,0),
		       COALESCE(l.source_batch_code,''),COALESCE(l.warehouse,''),COALESCE(w.name,''),
		       COALESCE(l.qty_change_g,0),COALESCE(l.qty_change_units,0),COALESCE(to_jsonb(l)->>'note',''),
               l.qty_after_g,l.qty_after_units,COALESCE(NULLIF(e.entry_no,''), (
                    SELECT receipt.entry_no FROM %[1]s.stock_entries receipt
                    JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=receipt.id
                    WHERE l.source_doc_type='production_operation_event' AND receipt.source_id=l.source_doc_id
                      AND receipt.source_type IN ('operation_completion','operation_correction') AND si.item_type='finished_product'
                      AND si.product_id=l.item_id AND si.bom_spec_id=l.bom_spec_id AND si.owner_customer_id=$2
                      AND si.batch_code=l.source_batch_code AND l.source_batch_code<>'' AND l.warehouse IN (si.to_warehouse,si.from_warehouse)
                    ORDER BY receipt.id LIMIT 1),%[2]s,NULLIF(l.source_batch_id,''),''),COALESCE(NULLIF(v.inventory_unit,''),NULLIF(s.inventory_unit,''),
                   CASE WHEN p.product_kind IN ('roasted','roasted_bean','drip_bag') AND l.spec_g>0 THEN '袋' ELSE '件' END),l.spec_g
		FROM %[1]s.stock_ledger_entries l
		JOIN %[1]s.warehouses w ON w.code=l.warehouse AND w.customer_id=$2 AND w.is_virtual AND w.active AND w.code=ANY($6::text[])
		LEFT JOIN %[1]s.stock_entries e ON e.id=l.source_doc_id AND (l.source_doc_type IN ('stock_entry','stock_entry_cancel') OR l.source_doc_type=e.entry_type)
        LEFT JOIN %[1]s.production_bom_specs s ON s.id=l.bom_spec_id
        LEFT JOIN %[1]s.production_bom_version_variants v ON v.id=l.bom_variant_id AND v.bom_spec_id=l.bom_spec_id
        LEFT JOIN %[1]s.products p ON p.id=l.item_id
        WHERE l.item_type='finished_product' AND l.item_id=$1 AND l.owner_customer_id IN (0,$2)
		  AND ($3::bigint=0 OR l.bom_spec_id=$3)
		  AND ($4::bigint=0 OR l.spec_g=$4)
		ORDER BY l.created_at DESC,l.id DESC LIMIT $5
	`, r.schema, parcelRef), query.ItemID, query.CustomerID, query.BomSpecID, query.SpecG, query.Limit, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.CustomerAssetInventoryLedgerEntry, 0)
	for rows.Next() {
		var row app.CustomerAssetInventoryLedgerEntry
		var qtyG, qtyUnits int64
		var afterG, afterUnits *int64
		var specG int64
		if err := rows.Scan(&row.ID, &row.OccurredAt, &row.MovementType, &row.SourceType, &row.SourceID, &row.BatchNo,
			&row.WarehouseCode, &row.WarehouseName, &qtyG, &qtyUnits, &row.Note, &afterG, &afterUnits, &row.SourceNo, &row.Unit, &specG); err != nil {
			return nil, err
		}
		row.Unit = customerAssetDisplayUnit(row.Unit)
		row.QuantityDelta = ledgerQuantity(row.Unit, specG, qtyG, qtyUnits)
		if afterG != nil && afterUnits != nil {
			balance := ledgerQuantity(row.Unit, specG, *afterG, *afterUnits)
			row.BalanceAfter = &balance
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func ledgerQuantity(unit string, specG, grams, units int64) float64 {
	if factor := inventorydomain.BulkWeightUnitGrams(unit); factor > 0 {
		return float64(grams) / float64(factor)
	}
	if units == 0 && specG > 0 {
		return float64(grams) / float64(specG)
	}
	return float64(units)
}

func (r *Repository) customerMaterialCatalogOwner(ctx context.Context, customerID int64, scope app.CustomerInventoryScope) (int64, error) {
	if !customerInventoryScopeAllowsType(scope, "packaging") {
		return 0, nil
	}
	mode, _, err := materials.NewRepository(r.pool, r.schema).CustomerClassificationMode(ctx, customerID)
	if err != nil || mode != "customer" {
		return 0, err
	}
	return customerID, nil
}

// The same scoped classification is needed for the list and the detail ledger.
// Assignment keys are unique so a join cannot multiply a batch or its balance.
const customerMaterialClassificationSQL = `COALESCE(NULLIF(mn.name,''),NULLIF(concat_ws(' ',bg.name,bi.name),''),concat_ws(' ',mg.name,mc.name))`
const customerMaterialGroupsSQL = `
	LEFT JOIN %[1]s.business_group_assignments ba ON ba.object_id=m.id AND lower(ba.usage_key)='material_catalog' AND lower(ba.object_key)='material' AND ba.object_ref=''
	LEFT JOIN %[1]s.business_groups bg ON bg.id=ba.group_id AND bg.active
	LEFT JOIN %[1]s.business_group_items bi ON bi.group_id=bg.id AND bi.id=ba.group_item_id AND bi.active
	LEFT JOIN %[1]s.customer_product_catalog_nodes mn ON mn.customer_id=$3 AND mn.customer_id=m.owner_customer_id
		AND mn.source_group_id=ba.group_id AND mn.source_item_id=ba.group_item_id
	LEFT JOIN %[1]s.material_classification_assignments ma ON ma.material_id=m.id
	LEFT JOIN %[1]s.material_classification_groups mg ON mg.id=ma.group_id
	LEFT JOIN %[1]s.material_classification_group_categories mc ON mc.id=ma.category_id AND mc.group_id=ma.group_id`

// Legacy "other" packaging keeps its classification even when only a packaging warehouse is bound.
// Keep warehouse authorization, balances and batch identity independent of the display grouping.
func customerMaterialGroup(scope app.CustomerInventoryScope, kind string, semi bool, unit, name, classification string) string {
	base := customerMaterialAssetType(kind, semi)
	if base != "raw_material" || !customerInventoryScopeAllowsType(scope, "packaging") {
		return base
	}
	if strings.Contains(classification, "包材") || strings.Contains(classification, "包装材料") {
		return "packaging"
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "pic", "pc", "pcs", "piece", "pieces", "unit", "units", "个", "件", "只", "袋", "张":
		// Only the unassigned/default buckets may use a legacy material name.
		label := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(classification), "物料档案默认分组"))
		switch label {
		case "", "默认", "默认分组", "通用物料", "其他", "其他物料", "未分类":
			label = name
		}
		for _, marker := range []string{"豆袋", "咖啡袋", "挂耳包", "挂耳袋", "滤袋", "包装袋", "包装盒"} {
			if strings.Contains(label, marker) {
				return "packaging"
			}
		}
	}
	return base
}

func customerMaterialAssetType(kind string, semi bool) string {
	if semi {
		return "semi_finished"
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "pack", "packaging", "package", "packing":
		return "packaging"
	case "other":
		return "raw_material"
	case "bean", "raw_bean", "raw-bean", "green_bean", "green-bean":
		return "green_bean"
	default:
		return ""
	}
}

func assetFinishedQuantity(spec int64, unit string, total, reserved, totalG, reservedG int64) (float64, float64) {
	factor := inventorydomain.BulkWeightUnitGrams(unit)
	if spec > 0 && factor > 0 {
		return float64(totalG) / float64(factor), float64(reservedG) / float64(factor)
	}
	return float64(total), float64(reserved)
}

func customerAssetDisplayUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg", "公斤":
		return "kg"
	case "g", "克":
		return "g"
	case "pic", "pc":
		return "个"
	case "unit", "units", "piece", "pcs":
		return "件"
	default:
		if strings.TrimSpace(unit) == "" {
			return "件"
		}
		return strings.TrimSpace(unit)
	}
}

func customerAssetQuantity(unit string, qtyG, qtyUnits int64) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg", "公斤":
		return float64(qtyG) / 1000
	case "g", "克":
		return float64(qtyG)
	default:
		if qtyUnits != 0 {
			return float64(qtyUnits)
		}
		return float64(qtyG)
	}
}

func customerAssetTypeOrder(value string) int {
	switch value {
	case "finished_product":
		return 1
	case "green_bean":
		return 2
	case "packaging":
		return 3
	case "semi_finished":
		return 4
	default:
		return 9
	}
}
