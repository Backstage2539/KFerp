package customerfulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	freightdomain "orderapp/internal/domain/freight"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	progresspg "orderapp/internal/infrastructure/postgres/orderprogress"
	"orderapp/internal/infrastructure/postgres/orderweight"
	"sort"
	"strconv"
	"strings"
	"time"

	app "orderapp/internal/application/customerfulfillment"
	catalogdomain "orderapp/internal/domain/catalog"
	inventorydomain "orderapp/internal/domain/inventory"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	customerstock "orderapp/internal/infrastructure/postgres/customerstock"

	"github.com/jackc/pgx/v5"
)

var errLooseRoastedDispatch = errors.New("散装熟豆须先分装或做成挂耳，成品入库后可代发")

type miniDirectShipQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type miniFinishedInventoryRow struct {
	ProductID       int64
	BomSpecID       int64
	BomVariantID    int64
	BomSpecKey      string
	BomSpecName     string
	InventoryUnit   string
	IsDefaultSpec   bool
	ProductName     string
	ParentProductID int64
	SKUCode         string
	SpecG           int64
	Warehouse       string
	WarehouseName   string
	TotalQty        int64
	LegacyQty       int64
	ReservedQty     int64
	TotalG          int64
	ReservedG       int64
	UpdatedAt       time.Time
}

type miniFinishedBatchRow struct {
	BatchID       int64
	BatchCode     string
	ProductID     int64
	BomSpecID     int64
	BomVariantID  int64
	BomSpecKey    string
	BomSpecName   string
	InventoryUnit string
	ProductName   string
	SKUCode       string
	SpecG         int64
	Warehouse     string
	WarehouseName string
	OriginalQty   int64
	PhysicalQty   int64
	ReservedQty   int64
	PhysicalG     int64
	ReservedG     int64
	QualityStatus string
	SourceDocType string
	SourceDocID   int64
	CreatedAt     time.Time
	InboundAt     *time.Time
}

type miniStockCandidate struct {
	AvailableG   int64
	BulkGrams    int64
	ProductID    int64
	BomSpecID    int64
	BomVariantID int64
	SpecG        int64
	Warehouse    string
	BatchID      int64
	BatchCode    string
	AvailableQty int64
	CreatedAt    time.Time
	Legacy       bool
}

type miniStockSnapshot struct {
	Inventory  []miniFinishedInventoryRow
	Batches    []miniFinishedBatchRow
	Candidates []miniStockCandidate
}

type miniPlannedAllocation struct {
	BulkAllocatedG int64
	BulkGrams      int64
	ProductID      int64
	BomSpecID      int64
	BomVariantID   int64
	SpecG          int64
	Warehouse      string
	BatchID        int64
	BatchCode      string
	Qty            int64
}

func (a miniPlannedAllocation) physicalAmounts() (int64, int64) {
	if a.BomSpecID > 0 && a.BulkGrams > 0 {
		return a.BulkAllocatedG, 0
	}
	if a.BomSpecID > 0 || a.SpecG == 0 {
		return 0, a.Qty
	}
	return a.Qty * a.SpecG, 0
}

type miniProcessingOutputCandidate struct {
	ProductName, SpecName, SpecKey, Unit string
	EntitlementID                        int64
	Warehouse                            string
	ProcessingRequestID                  int64
	ProcessingRequestItemID              int64
	ProductID                            int64
	BomSpecID                            int64
	BomVariantID                         int64
	SpecG                                int64
	AvailableQty                         int64
}

type miniPlannedProcessingAllocation struct {
	EntitlementID           int64
	ProcessingRequestID     int64
	ProcessingRequestItemID int64
	ProductID               int64
	BomSpecID               int64
	BomVariantID            int64
	SpecG                   int64
	Qty                     int64
}

func (r *Repository) MiniDirectShipCatalog(ctx context.Context, query app.MiniDirectShipCatalogQuery) (app.MiniDirectShipCatalog, error) {
	warehouse := ""
	if query.FulfillmentMode == "stock" {
		var e error
		warehouse, e = r.modeWarehouse(ctx, r.pool, query.CustomerID, "stock", false)
		if e != nil {
			return app.MiniDirectShipCatalog{}, e
		}
	}
	summaries, err := r.listCustomerCentralInventory(ctx, query.CustomerID, warehouse)
	if err != nil {
		return app.MiniDirectShipCatalog{}, err
	}
	historyKeys := map[string]bool{}
	if query.FulfillmentMode == "stock" {
		totals, e := customerstock.ListPurchaseTotals(ctx, r.pool, r.schema, query.CustomerID, warehouse)
		if e != nil {
			return app.MiniDirectShipCatalog{}, e
		}
		indices := make(map[string]int, len(summaries))
		for i, row := range summaries {
			indices[miniStockKey(row.ProductID, row.BomSpecID, row.SpecG)] = i
		}
		for _, total := range totals {
			key := miniStockKey(total.ProductID, total.BomSpecID, total.SpecG)
			historyKeys[key] = true
			i, ok := indices[key]
			if !ok {
				summaries = append(summaries, app.CustomerInventorySummary{ProductID: total.ProductID, BomSpecID: total.BomSpecID, BomVariantID: total.BomVariantID, SpecG: total.SpecG, ProductName: total.ProductName, BomSpecName: total.BomSpecName, BomSpecKey: total.BomSpecKey, InventoryUnit: total.InventoryUnit, SKUCode: total.SKUCode})
				i = len(summaries) - 1
				indices[key] = i
			}
			if !total.HistoryComplete {
				continue
			}
			purchased, received, returned := total.PurchasedQty, total.ReceivedQty, total.ReturnedQty
			if summaries[i].PurchasedQty != nil {
				purchased += *summaries[i].PurchasedQty
				received += *summaries[i].ReceivedQty
				if summaries[i].ReturnedQty != nil {
					returned += *summaries[i].ReturnedQty
				}
			}
			summaries[i].PurchasedQty, summaries[i].ReceivedQty, summaries[i].ReturnedQty = &purchased, &received, &returned
		}
	}
	productIDs := make([]int64, 0, len(summaries))
	for _, row := range summaries {
		if row.AvailableQty > 0 || historyKeys[miniStockKey(row.ProductID, row.BomSpecID, row.SpecG)] {
			productIDs = append(productIDs, row.ProductID)
		}
	}
	if len(productIDs) == 0 {
		return app.MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, ProductFamilies: []map[string]any{}}, nil
	}

	type catalogRow struct {
		ProductID       int64
		ParentProductID int64
		ParentName      string
		ProductName     string
		SKUName         string
		SKUCode         string
		SpecLabel       string
		NetContentQty   float64
		NetContentUnit  string
		DefaultSKU      bool
		ProductKind     string
		CategoryKey     string
		CategoryName    string
		AliasName       string
		CustomerCode    string
	}
	categorySelect := "COALESCE(pc.id::text,''), COALESCE(pc.name,'')"
	categoryJoin := ""
	if query.FulfillmentMode == "stock" {
		categorySelect = "COALESCE('customer:'||cn.id::text,pc.id::text,''), COALESCE(NULLIF(cn.name,''),pc.name,'')"
		categoryJoin = fmt.Sprintf(`LEFT JOIN %[1]s.product_customer_references cr ON cr.product_id=COALESCE(parent.id,p.id) AND cr.customer_id=$2 AND cr.active
			LEFT JOIN %[1]s.customer_product_catalog_nodes cn ON cn.id=cr.customer_catalog_node_id AND cn.customer_id=cr.customer_id`, r.schema)
	}
	aliasSelect := "'' AS alias_name, '' AS customer_code"
	aliasJoin := ""
	if relationExists(ctx, r.pool, fmt.Sprintf("%s.customer_product_aliases", r.schema)) {
		aliasSelect = "COALESCE(a.display_name,'') AS alias_name, COALESCE(a.customer_item_code,'') AS customer_code"
		aliasJoin = fmt.Sprintf(`LEFT JOIN LATERAL (
			SELECT display_name, customer_item_code
			FROM %s.customer_product_aliases
			WHERE customer_id=$2 AND product_id=p.id AND active=true
			ORDER BY sort_order, id
			LIMIT 1
		) a ON true`, r.schema)
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT p.id,
		       COALESCE(NULLIF(p.parent_product_id,0), NULLIF(p.base_product_id,0), p.id),
		       COALESCE(NULLIF(parent.name,''), NULLIF(p.name,''), ''),
		       COALESCE(NULLIF(p.name,''),''),
		       COALESCE(NULLIF(p.sku_name,''), NULLIF(p.name,''), ''),
		       COALESCE(p.sku_code,''), COALESCE(p.spec_label,''),
		       COALESCE(p.net_content_qty,0)::float8, COALESCE(p.net_content_unit,''),
		       COALESCE(p.is_default_sku,false), COALESCE(p.product_kind,''),
		       %s, %s
		FROM %s.products p
		LEFT JOIN %s.products parent ON parent.id=COALESCE(NULLIF(p.parent_product_id,0), NULLIF(p.base_product_id,0))
		LEFT JOIN %s.product_categories pc ON pc.id=p.product_category_id
		%s
		%s
		WHERE p.id=ANY($1::bigint[]) AND p.active=true
		ORDER BY COALESCE(parent.name,p.name), p.net_content_qty, p.id
	`, categorySelect, aliasSelect, r.schema, r.schema, r.schema, categoryJoin, aliasJoin), productIDs, query.CustomerID)
	if err != nil {
		return app.MiniDirectShipCatalog{}, err
	}
	defer rows.Close()
	meta := make(map[int64]catalogRow, len(productIDs))
	for rows.Next() {
		var row catalogRow
		if err := rows.Scan(&row.ProductID, &row.ParentProductID, &row.ParentName, &row.ProductName, &row.SKUName, &row.SKUCode, &row.SpecLabel, &row.NetContentQty, &row.NetContentUnit, &row.DefaultSKU, &row.ProductKind, &row.CategoryKey, &row.CategoryName, &row.AliasName, &row.CustomerCode); err != nil {
			return app.MiniDirectShipCatalog{}, err
		}
		meta[row.ProductID] = row
	}
	if err := rows.Err(); err != nil {
		return app.MiniDirectShipCatalog{}, err
	}

	type familyState struct {
		row   map[string]any
		specs []map[string]any
	}
	families := make([]*familyState, 0)
	byParent := map[int64]*familyState{}
	categories := make([]app.MiniDirectShipCategory, 0)
	seenCategories := map[string]bool{}
	q := strings.ToLower(strings.TrimSpace(query.Q))
	categoryFilter := strings.TrimSpace(query.Category)
	for _, inventory := range summaries {
		if inventory.AvailableQty <= 0 && !historyKeys[miniStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG)] {
			continue
		}
		row, ok := meta[inventory.ProductID]
		if !ok || query.UsageCode != "product_order" && inventorydomain.IsLooseRoastedStock(row.ProductKind, inventory.InventoryUnit) {
			continue
		}
		categoryKey := row.CategoryKey
		if categoryKey != "" && !seenCategories[categoryKey] {
			seenCategories[categoryKey] = true
			categories = append(categories, app.MiniDirectShipCategory{Key: categoryKey, Label: row.CategoryName})
		}
		if categoryFilter != "" && categoryFilter != categoryKey && !strings.EqualFold(categoryFilter, row.CategoryName) {
			continue
		}
		displayName := strings.TrimSpace(row.ParentName)
		if strings.TrimSpace(row.AliasName) != "" {
			displayName = strings.TrimSpace(row.AliasName)
		}
		searchText := strings.ToLower(strings.Join([]string{
			displayName, row.ParentName, row.ProductName, row.SKUName, row.SKUCode, row.CustomerCode,
			inventory.BomSpecName, inventory.BomSpecKey, inventory.SKUCode,
			catalogdomain.SearchPinyin(displayName + " " + row.SKUName),
			catalogdomain.SearchInitials(displayName + " " + row.SKUName),
		}, " "))
		if q != "" && !strings.Contains(searchText, q) {
			continue
		}
		state := byParent[row.ParentProductID]
		if state == nil {
			state = &familyState{row: map[string]any{
				"parent_product_id":             row.ParentProductID,
				"parent_product_name":           row.ParentName,
				"name":                          displayName,
				"alias_name":                    row.AliasName,
				"customer_product_display_name": row.AliasName,
				"customer_item_code":            row.CustomerCode,
				"code":                          row.CustomerCode,
				"product_code":                  row.SKUCode,
				"product_type_name":             row.CategoryName,
				"product_kind":                  row.ProductKind,
				"py":                            catalogdomain.SearchPinyin(displayName),
				"pyi":                           catalogdomain.SearchInitials(displayName),
			}}
			byParent[row.ParentProductID] = state
			families = append(families, state)
		}
		netQty := row.NetContentQty
		netUnit := strings.TrimSpace(row.NetContentUnit)
		if inventory.BomSpecID > 0 {
			netQty = 1
			netUnit = inventory.InventoryUnit
		} else if netQty <= 0 {
			netQty = float64(inventory.SpecG)
			netUnit = "g"
		}
		specLabel := strings.TrimSpace(row.SpecLabel)
		if inventory.BomSpecID > 0 {
			specLabel = inventory.BomSpecName
		} else if specLabel == "" {
			specLabel = fmt.Sprintf("%dg", inventory.SpecG)
		}
		skuCode := row.SKUCode
		skuName := row.SKUName
		if inventory.BomSpecID > 0 {
			skuCode = inventory.SKUCode
			skuName = strings.TrimSpace(row.ParentName + " " + inventory.BomSpecName)
		}
		state.specs = append(state.specs, map[string]any{
			"product_id":       inventory.ProductID,
			"sku_id":           inventory.ProductID,
			"bom_spec_id":      inventory.BomSpecID,
			"bom_variant_id":   inventory.BomVariantID,
			"bom_spec_key":     inventory.BomSpecKey,
			"inventory_unit":   inventory.InventoryUnit,
			"sku_code":         skuCode,
			"sku_name":         skuName,
			"py":               catalogdomain.SearchPinyin(skuName + " " + specLabel),
			"pyi":              catalogdomain.SearchInitials(skuName + " " + specLabel),
			"spec_label":       specLabel,
			"net_content_qty":  netQty,
			"net_content_unit": netUnit,
			"is_default_sku":   row.DefaultSKU || inventory.IsDefaultSpec,
			"product_kind":     row.ProductKind,
			"sales_unit": func() string {
				if inventory.BomSpecID > 0 {
					return inventory.InventoryUnit
				}
				return "bag"
			}(),
			"available_qty":          inventory.AvailableQty,
			"physical_available_qty": inventory.PhysicalAvailableQty, "pending_inbound_qty": inventory.PendingInboundQty, "pending_reserved_qty": inventory.PendingReservedQty, "purchased_qty": inventory.PurchasedQty, "received_qty": inventory.ReceivedQty, "returned_qty": inventory.ReturnedQty, "spec_g": inventory.SpecG,
		})
	}
	outFamilies := make([]map[string]any, 0, len(families))
	for _, family := range families {
		if len(family.specs) == 0 {
			continue
		}
		family.row["specs"] = family.specs
		outFamilies = append(outFamilies, family.row)
	}
	sort.SliceStable(categories, func(i, j int) bool { return categories[i].Label < categories[j].Label })
	return app.MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, Categories: categories, ProductFamilies: outFamilies}, nil
}

func (r *Repository) PreviewMiniDirectShip(ctx context.Context, cmd app.MiniDirectShipCommand) (app.MiniDirectShipPreview, error) {
	if e := r.requireExplicitConfiguredMode(ctx, r.pool, cmd); e != nil {
		return app.MiniDirectShipPreview{}, e
	}
	items, err := r.resolveMiniDirectShipItems(ctx, r.pool, cmd.Items, cmd.FulfillmentMode, cmd.UsageCode)
	if err != nil {
		return app.MiniDirectShipPreview{}, err
	}
	cmd.Items = items
	if cmd.FulfillmentMode == "on_demand" {
		if _, e := r.modeWarehouse(ctx, r.pool, cmd.CustomerID, cmd.FulfillmentMode, false); e != nil {
			return app.MiniDirectShipPreview{}, e
		}
		return app.MiniDirectShipPreview{CanSubmit: true, StockReady: false, Items: items, Warehouses: []app.MiniDirectShipPreviewWarehouse{}}, nil
	}
	if cmd.PhysicalStockOnly {
		allocations, available, shortages, err := r.planInventoryDispatch(ctx, r.pool, cmd, false)
		if err != nil {
			return app.MiniDirectShipPreview{}, err
		}
		preview := miniDirectShipFulfillmentPreview(allocations, nil, shortages)
		preview.Items = items
		preview.PhysicalAvailableQty = &available
		return preview, nil
	}
	if cmd.FulfillmentMode == "stock" {
		a, b, c, e := r.stockModePlan(ctx, r.pool, cmd, false)
		if e != nil {
			return app.MiniDirectShipPreview{}, e
		}
		preview := miniDirectShipFulfillmentPreview(a, b, c)
		preview.Items = items
		for _, gap := range c {
			preview.NeedsTopup = true
			preview.PurchaseGapQty += gap.Qty - gap.AvailableQty
		}
		return preview, nil
	}
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, r.pool, cmd.CustomerID, false)
	if err != nil {
		return app.MiniDirectShipPreview{}, err
	}
	products, err := r.loadMiniDirectShipProductSnapshots(ctx, r.pool, cmd.Items)
	if err != nil {
		return app.MiniDirectShipPreview{}, err
	}
	for index := range cmd.Items {
		// 在制产出只参与“一件代发”。普通商品下单沿用原有缺口生产逻辑，
		// 即使同一商品同时具备代加工配置，也不能把商品下单整单拦截。
		cmd.Items[index].IsProcessingProduct = cmd.UsageCode != "product_order" && products[miniStockKey(cmd.Items[index].ProductID, cmd.Items[index].BomSpecID, cmd.Items[index].SpecG)].IsProcessingProduct
	}
	outputCandidates, err := r.loadMiniProcessingOutputCandidates(ctx, r.pool, cmd.CustomerID, false)
	if err != nil {
		return app.MiniDirectShipPreview{}, err
	}
	allocations, outputAllocations, shortages := planMiniDirectShipFulfillment(cmd.Items, snapshot.Candidates, outputCandidates)
	preview := miniDirectShipFulfillmentPreview(allocations, outputAllocations, shortages)
	for warehouseIndex := range preview.Warehouses {
		for itemIndex := range preview.Warehouses[warehouseIndex].Items {
			item := &preview.Warehouses[warehouseIndex].Items[itemIndex]
			product := products[miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)]
			item.ProductName, item.SKUCode, item.SpecLabel = product.ProductName, product.SKUCode, product.SpecLabel
			item.BomSpecKey, item.InventoryUnit = product.BomSpecKey, product.InventoryUnit
		}
	}
	return preview, nil
}

func (r *Repository) EnrichMiniDirectShipCatalog(ctx context.Context, query app.MiniDirectShipCatalogQuery, catalog app.MiniDirectShipCatalog) (app.MiniDirectShipCatalog, error) {
	stock, err := r.loadMiniCustomerFinishedStock(ctx, r.pool, query.CustomerID, false)
	if err != nil {
		return app.MiniDirectShipCatalog{}, err
	}
	outputs, err := r.loadMiniProcessingOutputCandidates(ctx, r.pool, query.CustomerID, false)
	if err != nil {
		return app.MiniDirectShipCatalog{}, err
	}
	items := make([]app.MiniDirectShipItemCommand, 0)
	for _, family := range catalog.ProductFamilies {
		specs, _ := family["specs"].([]map[string]any)
		for _, spec := range specs {
			items = append(items, app.MiniDirectShipItemCommand{
				ProductID: catalogMapInt64(spec["product_id"]), BomSpecID: catalogMapInt64(spec["bom_spec_id"]),
				BomVariantID: catalogMapInt64(spec["bom_variant_id"]), SpecG: catalogMapInt64(spec["spec_g"]), Qty: 1,
			})
		}
	}
	products, err := r.loadMiniDirectShipProductSnapshots(ctx, r.pool, items)
	if err != nil {
		return app.MiniDirectShipCatalog{}, err
	}
	for _, family := range catalog.ProductFamilies {
		specs, _ := family["specs"].([]map[string]any)
		familyProcessing := false
		for _, spec := range specs {
			productID, bomSpecID, specG := catalogMapInt64(spec["product_id"]), catalogMapInt64(spec["bom_spec_id"]), catalogMapInt64(spec["spec_g"])
			key := miniStockKey(productID, bomSpecID, specG)
			stockQty, outputQty := int64(0), int64(0)
			for _, candidate := range stock.Candidates {
				if miniStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG) == key {
					stockQty += candidate.AvailableQty
				}
			}
			if query.UsageCode != "product_order" {
				for _, candidate := range outputs {
					if miniStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG) == key {
						outputQty += candidate.AvailableQty
					}
				}
			}
			isProcessing := products[key].IsProcessingProduct
			spec["is_processing_product"] = isProcessing
			spec["stock_available_qty"] = stockQty
			spec["production_available_qty"] = outputQty
			spec["available_qty"] = stockQty + outputQty
			familyProcessing = familyProcessing || isProcessing
		}
		family["is_processing_product"] = familyProcessing
	}
	return catalog, nil
}

func catalogMapInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		out, _ := typed.Int64()
		return out
	case string:
		out, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return out
	default:
		return 0
	}
}

func (r *Repository) loadMiniProcessingOutputCandidates(ctx context.Context, q miniDirectShipQuerier, customerID int64, lock bool) ([]miniProcessingOutputCandidate, error) {
	if customerID <= 0 || !relationExists(ctx, q, fmt.Sprintf("%s.customer_processing_output_reservations", r.schema)) || !relationExists(ctx, q, fmt.Sprintf("%s.processing_job_request_items", r.schema)) {
		return []miniProcessingOutputCandidate{}, nil
	}
	lockClause := ""
	if lock {
		lockClause = " FOR UPDATE OF i"
	}
	processingClaims := "0"
	hasVirtualInput := ""
	activeWO := ""
	if relationExists(ctx, q, fmt.Sprintf("%s.customer_processing_supply_reservations", r.schema)) {
		hasVirtualInput = fmt.Sprintf(` OR EXISTS(SELECT 1 FROM %s.customer_processing_supply_reservations v WHERE v.consumer_request_item_id=i.id AND v.customer_id=$1 AND v.status NOT IN ('released','shortfall'))`, r.schema)
		activeWO = fmt.Sprintf(`AND NOT EXISTS(SELECT 1 FROM %s.work_orders wo WHERE wo.id=i.linked_work_order_id AND wo.status IN ('completed','cancelled','stopped'))`, r.schema)
		processingClaims = fmt.Sprintf(`(SELECT COALESCE(SUM(GREATEST(0,`+customerstock.ProcessingSourceQuantitySQL("v", "required", "to_jsonb(i)->>'inventory_unit'")+`-source_received_qty)),0) FROM %s.customer_processing_supply_reservations v WHERE v.supplier_request_item_id=i.id AND v.status IN ('reserved','partially_converted'))`, r.schema)
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		WITH receipts AS (
			SELECT i.id AS request_item_id,
			       COALESCE(SUM(CASE WHEN si.qty_units>0 THEN si.qty_units
			                         WHEN lower(to_jsonb(i)->>'inventory_unit') IN ('kg','千克','公斤') THEN si.qty_g/1000.0
                                   WHEN lower(to_jsonb(i)->>'inventory_unit') IN ('g','克') THEN si.qty_g
                                   WHEN si.spec_g>0 THEN si.qty_g::numeric/si.spec_g ELSE 0 END),0) AS received_qty
			FROM %s.processing_job_request_items i
			LEFT JOIN %s.stock_entries se ON se.work_order_id=i.linked_work_order_id
			  AND se.status='submitted'
			  AND (se.purpose='manufacture' OR (se.entry_type='finished_receipt' AND (se.source_type='work_order_complete' OR se.source_type IN ('operation_completion','operation_correction'))))
			  AND COALESCE(se.is_return,false)=false
			LEFT JOIN %s.stock_entry_items si ON si.stock_entry_id=se.id AND si.item_type='finished_product' AND coalesce((to_jsonb(si)->>'product_id')::bigint,i.product_id)=i.product_id
                         AND coalesce((to_jsonb(si)->>'bom_spec_id')::bigint,i.bom_spec_id)=i.bom_spec_id
                         AND coalesce((to_jsonb(si)->>'owner_customer_id')::bigint,$1)=$1
			GROUP BY i.id
		), promised AS (
			SELECT processing_request_item_id,
			       COALESCE(SUM(GREATEST(0,reserved_qty-GREATEST(converted_qty,COALESCE((to_jsonb(s)->>'converted_native_qty')::numeric,0))-released_qty)),0) AS promised_qty
			FROM %s.customer_processing_output_reservations s
			WHERE status IN ('reserved','partially_converted')
			GROUP BY processing_request_item_id
		)
		SELECT r.id,i.id,i.product_id,COALESCE(i.bom_spec_id,0),COALESCE(i.bom_variant_id,0),i.spec_g,COALESCE(to_jsonb(i)->>'target_warehouse',''),COALESCE(to_jsonb(i)->>'product_name',''),COALESCE(to_jsonb(i)->>'spec_name',''),COALESCE(to_jsonb(i)->>'spec_key',''),COALESCE(to_jsonb(i)->>'inventory_unit',''),
		       FLOOR(GREATEST(0,i.target_qty-COALESCE(receipts.received_qty,0)-COALESCE(promised.promised_qty,0)-%s))::bigint
		FROM %s.processing_job_request_items i
		JOIN %s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
		LEFT JOIN receipts ON receipts.request_item_id=i.id
		LEFT JOIN promised ON promised.processing_request_item_id=i.id
		WHERE r.status NOT IN ('cancelled','completed') AND i.status NOT IN ('cancelled','completed')
		  %s AND COALESCE(r.material_reservation_validated,false)=true
		  AND i.target_qty>COALESCE(receipts.received_qty,0)+COALESCE(promised.promised_qty,0)
		  AND (
			jsonb_array_length(CASE WHEN jsonb_typeof(i.material_snapshot_json)='array' THEN i.material_snapshot_json ELSE '[]'::jsonb END)=0
			%s OR EXISTS (
				SELECT 1 FROM %s.customer_processing_material_reservations mr
				WHERE mr.request_item_id=i.id AND mr.customer_id=$1
				  AND mr.status IN ('reserved','consumed','partially_consumed','completed')
			)
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM %s.customer_processing_material_reservations mr
			WHERE mr.request_item_id=i.id AND (mr.reserved_g<mr.required_g OR mr.reserved_units<mr.required_units)
		  )
		ORDER BY r.created_at,r.id,i.line_no,i.id%s
	`, r.schema, r.schema, r.schema, r.schema, processingClaims, r.schema, r.schema, activeWO, hasVirtualInput, r.schema, r.schema, lockClause), customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]miniProcessingOutputCandidate, 0)
	for rows.Next() {
		var row miniProcessingOutputCandidate
		if err := rows.Scan(&row.ProcessingRequestID, &row.ProcessingRequestItemID, &row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.SpecG, &row.Warehouse, &row.ProductName, &row.SpecName, &row.SpecKey, &row.Unit, &row.AvailableQty); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func miniDirectShipPreview(allocations []miniPlannedAllocation, shortages []app.MiniDirectShipShortage) app.MiniDirectShipPreview {
	type warehouseState struct {
		row   app.MiniDirectShipPreviewWarehouse
		byKey map[string]int
	}
	states := make([]*warehouseState, 0)
	byWarehouse := map[string]*warehouseState{}
	for _, allocation := range allocations {
		state := byWarehouse[allocation.Warehouse]
		if state == nil {
			state = &warehouseState{row: app.MiniDirectShipPreviewWarehouse{Warehouse: allocation.Warehouse, Items: []app.MiniDirectShipItemCommand{}}, byKey: map[string]int{}}
			byWarehouse[allocation.Warehouse] = state
			states = append(states, state)
		}
		key := miniStockKey(allocation.ProductID, allocation.BomSpecID, allocation.SpecG)
		if idx, ok := state.byKey[key]; ok {
			state.row.Items[idx].Qty += allocation.Qty
		} else {
			state.byKey[key] = len(state.row.Items)
			state.row.Items = append(state.row.Items, app.MiniDirectShipItemCommand{ProductID: allocation.ProductID, BomSpecID: allocation.BomSpecID, BomVariantID: allocation.BomVariantID, SpecG: allocation.SpecG, Qty: allocation.Qty})
		}
	}
	warehouses := make([]app.MiniDirectShipPreviewWarehouse, 0, len(states))
	for _, state := range states {
		warehouses = append(warehouses, state.row)
	}
	return app.MiniDirectShipPreview{CanSubmit: len(shortages) == 0, Warehouses: warehouses, Shortages: shortages}
}

// allocatePhysicalItem spends whole sales units but records the actual grams in
// every contributing batch. Separate warehouse orders cannot share one unit.
func allocatePhysicalItem(item app.MiniDirectShipItemCommand, candidates []miniStockCandidate) (out []miniPlannedAllocation, remaining, available int64) {
	remaining = item.Qty
	byWarehouse := map[string][]int{}
	var warehouses []string
	for idx, c := range candidates {
		if c.ProductID != item.ProductID || c.BomSpecID != item.BomSpecID || c.SpecG != item.SpecG {
			continue
		}
		if c.BulkGrams > 0 && c.BomSpecID > 0 {
			if _, ok := byWarehouse[c.Warehouse]; !ok {
				warehouses = append(warehouses, c.Warehouse)
			}
			byWarehouse[c.Warehouse] = append(byWarehouse[c.Warehouse], idx)
			continue
		}
		available += c.AvailableQty
		take := min(remaining, c.AvailableQty)
		if take <= 0 {
			continue
		}
		out = append(out, miniPlannedAllocation{ProductID: c.ProductID, BomSpecID: c.BomSpecID, BomVariantID: c.BomVariantID, SpecG: c.SpecG, Warehouse: c.Warehouse, BatchID: c.BatchID, BatchCode: c.BatchCode, Qty: take})
		remaining -= take
		candidates[idx].AvailableQty -= take
	}
	for _, wh := range warehouses {
		indices := byWarehouse[wh]
		factor := candidates[indices[0]].BulkGrams
		var grams int64
		for _, idx := range indices {
			grams += candidates[idx].AvailableG
		}
		whole := grams / factor
		available += whole
		wanted := min(remaining, whole)
		remaining -= wanted
		var used int64
		for _, idx := range indices {
			c := &candidates[idx]
			take := min(wanted*factor-used, c.AvailableG)
			if take <= 0 {
				continue
			}
			credited := (used+take)/factor - used/factor
			out = append(out, miniPlannedAllocation{ProductID: c.ProductID, BomSpecID: c.BomSpecID, BomVariantID: c.BomVariantID, SpecG: c.SpecG, Warehouse: wh, BatchID: c.BatchID, BatchCode: c.BatchCode, Qty: credited, BulkGrams: factor, BulkAllocatedG: take})
			used += take
			c.AvailableG -= take
		}
	}
	return
}
func planMiniDirectShipAllocations(items []app.MiniDirectShipItemCommand, candidates []miniStockCandidate) ([]miniPlannedAllocation, []app.MiniDirectShipShortage) {
	stock := append([]miniStockCandidate(nil), candidates...)
	var out []miniPlannedAllocation
	var shortages []app.MiniDirectShipShortage
	for _, item := range items {
		alloc, remaining, available := allocatePhysicalItem(item, stock)
		for j := range alloc {
			alloc[j].BomVariantID = item.BomVariantID
		}
		out = append(out, alloc...)
		if remaining > 0 {
			shortages = append(shortages, app.MiniDirectShipShortage{ProductID: item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, SpecG: item.SpecG, Qty: item.Qty, AvailableQty: available})
		}
	}
	return out, shortages
}

func planMiniDirectShipFulfillment(items []app.MiniDirectShipItemCommand, stockCandidates []miniStockCandidate, outputCandidates []miniProcessingOutputCandidate) ([]miniPlannedAllocation, []miniPlannedProcessingAllocation, []app.MiniDirectShipShortage) {
	stock := append([]miniStockCandidate(nil), stockCandidates...)
	outputs := append([]miniProcessingOutputCandidate(nil), outputCandidates...)
	stockAllocations := make([]miniPlannedAllocation, 0)
	outputAllocations := make([]miniPlannedProcessingAllocation, 0)
	shortages := make([]app.MiniDirectShipShortage, 0)
	for _, item := range items {
		alloc, remaining, stockAvailable := allocatePhysicalItem(item, stock)
		stockAllocations = append(stockAllocations, alloc...)
		productionAvailable := int64(0)
		if item.IsProcessingProduct {
			for index := range outputs {
				candidate := &outputs[index]
				if candidate.ProductID != item.ProductID || candidate.BomSpecID != item.BomSpecID || candidate.SpecG != item.SpecG || candidate.AvailableQty <= 0 {
					continue
				}
				productionAvailable += candidate.AvailableQty
				if remaining <= 0 {
					continue
				}
				take := candidate.AvailableQty
				if take > remaining {
					take = remaining
				}
				outputAllocations = append(outputAllocations, miniPlannedProcessingAllocation{
					ProcessingRequestID: candidate.ProcessingRequestID, ProcessingRequestItemID: candidate.ProcessingRequestItemID, EntitlementID: candidate.EntitlementID,
					ProductID: item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: candidate.BomVariantID, SpecG: item.SpecG, Qty: take,
				})
				candidate.AvailableQty -= take
				remaining -= take
			}
		}
		if remaining > 0 {
			shortage := app.MiniDirectShipShortage{
				ProductID: item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, SpecG: item.SpecG,
				Qty: item.Qty, StockAvailableQty: stockAvailable, ProductionAvailableQty: productionAvailable,
				AvailableQty: stockAvailable + productionAvailable, Blocking: item.IsProcessingProduct,
			}
			if item.IsProcessingProduct {
				shortage.BlockingReason = "代加工成品库存与已预订物料支持的在制产出合计不足"
			}
			shortages = append(shortages, shortage)
		}
	}
	return stockAllocations, outputAllocations, shortages
}

func miniDirectShipFulfillmentPreview(stockAllocations []miniPlannedAllocation, outputAllocations []miniPlannedProcessingAllocation, shortages []app.MiniDirectShipShortage) app.MiniDirectShipPreview {
	preview := miniDirectShipPreview(stockAllocations, shortages)
	preview.StockReady = len(shortages) == 0 && len(outputAllocations) == 0
	preview.CanSubmit = true
	for _, shortage := range shortages {
		if shortage.Blocking {
			preview.CanSubmit = false
			break
		}
	}
	preview.ProductionAllocations = make([]app.MiniDirectShipProductionAllocation, 0, len(outputAllocations))
	for _, allocation := range outputAllocations {
		preview.ProductionAllocations = append(preview.ProductionAllocations, app.MiniDirectShipProductionAllocation{
			ProcessingRequestID: allocation.ProcessingRequestID, ProcessingRequestItemID: allocation.ProcessingRequestItemID,
			ProductID: allocation.ProductID, BomSpecID: allocation.BomSpecID, BomVariantID: allocation.BomVariantID,
			SpecG: allocation.SpecG, Qty: allocation.Qty,
		})
	}
	return preview
}

func (r *Repository) loadMiniCustomerFinishedStock(ctx context.Context, q miniDirectShipQuerier, customerID int64, lock bool, warehouseScope ...map[string]bool) (miniStockSnapshot, error) {
	return r.loadMiniCustomerFinishedStockForOrder(ctx, q, customerID, lock, 0, warehouseScope...)
}

func (r *Repository) loadMiniCustomerFinishedStockForOrder(ctx context.Context, q miniDirectShipQuerier, customerID int64, lock bool, excludeOrder int64, warehouseScope ...map[string]bool) (miniStockSnapshot, error) {
	return r.loadCustomerFinishedStock(ctx, q, customerID, lock, excludeOrder, false, warehouseScope...)
}

// Inventory follows the customer's actual warehouse. Dispatch candidates must
// stay within the warehouses eligible for shipping.
func (r *Repository) loadCustomerFinishedStock(ctx context.Context, q miniDirectShipQuerier, customerID int64, lock bool, excludeOrder int64, allCustomerWarehouses bool, warehouseScope ...map[string]bool) (miniStockSnapshot, error) {
	var allowed map[string]bool
	if len(warehouseScope) > 0 {
		allowed = warehouseScope[0]
	}
	if !relationExists(ctx, q, fmt.Sprintf("%s.warehouses", r.schema)) || !relationExists(ctx, q, fmt.Sprintf("%s.finished_inventory", r.schema)) {
		return miniStockSnapshot{Inventory: []miniFinishedInventoryRow{}, Batches: []miniFinishedBatchRow{}, Candidates: []miniStockCandidate{}}, nil
	}
	lockClause := ""
	if lock {
		lockClause = " FOR UPDATE OF fi"
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT fi.product_id,COALESCE(fi.bom_spec_id,0),COALESCE(fi.bom_variant_id,0),
		       CASE WHEN COALESCE(fi.bom_spec_id,0)>0
		         THEN btrim(COALESCE(NULLIF(p.name,''),'') || ' ' || COALESCE(NULLIF(variant.spec_name_snapshot,''),NULLIF(spec.name,''),''))
		         ELSE COALESCE(NULLIF(p.sku_name,''), NULLIF(p.name,''), '') END,
		       COALESCE(NULLIF(p.parent_product_id,0), NULLIF(p.base_product_id,0), p.id, 0),
		       CASE WHEN COALESCE(fi.bom_spec_id,0)>0 THEN COALESCE(spec.code,'') ELSE COALESCE(p.sku_code,'') END,
		       COALESCE(spec.spec_key,''),COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name,''),
		       COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit,''),COALESCE(variant.is_default,false),
		       fi.spec_g, fi.warehouse, COALESCE(w.name,fi.warehouse),
		       GREATEST(COALESCE(fi.onhand_units,0),0), GREATEST(COALESCE(fi.onhand_loose_g,0),0), fi.updated_at
		FROM %s.finished_inventory fi
		JOIN %s.warehouses w ON w.code=fi.warehouse AND w.active=true
		  AND (w.kind IN ('finished','customer_processing','customer_finished','customer','shared_finished') OR ($2 AND w.customer_id=$1 AND w.is_virtual AND fi.owner_customer_id=$1))
		  AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual AND fi.owner_customer_id=$1))
		LEFT JOIN %s.products p ON p.id=fi.product_id
		LEFT JOIN %s.production_bom_specs spec ON spec.id=fi.bom_spec_id
		LEFT JOIN %s.production_bom_version_variants variant ON variant.id=fi.bom_variant_id AND variant.bom_spec_id=fi.bom_spec_id
		WHERE (COALESCE(fi.onhand_units,0)>0 OR COALESCE(fi.onhand_loose_g,0)>0)
		  AND fi.owner_customer_id IN (0,$1)
		ORDER BY fi.product_id, fi.spec_g, w.sort_order, fi.warehouse%s
	`, r.schema, r.schema, r.schema, r.schema, r.schema, lockClause), customerID, allCustomerWarehouses)
	if err != nil {
		return miniStockSnapshot{}, err
	}
	inventory := make([]miniFinishedInventoryRow, 0)
	for rows.Next() {
		var row miniFinishedInventoryRow
		var units, looseG int64
		if err := rows.Scan(&row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.ProductName, &row.ParentProductID, &row.SKUCode, &row.BomSpecKey, &row.BomSpecName, &row.InventoryUnit, &row.IsDefaultSpec, &row.SpecG, &row.Warehouse, &row.WarehouseName, &units, &looseG, &row.UpdatedAt); err != nil {
			rows.Close()
			return miniStockSnapshot{}, err
		}
		if allowed != nil && !allowed[row.Warehouse] {
			continue
		}
		row.TotalQty = units
		if row.BomSpecID > 0 && inventorydomain.BulkWeightUnitGrams(row.InventoryUnit) > 0 {
			row.TotalQty = looseG
		}
		if row.BomSpecID <= 0 && row.SpecG > 0 {
			row.TotalQty += looseG / row.SpecG
		}
		inventory = append(inventory, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return miniStockSnapshot{}, err
	}
	rows.Close()
	for idx := range inventory {
		if inventory[idx].BomSpecID <= 0 {
			continue
		}
		identity, identityErr := resolveCustomerFulfillmentBOMSpecIdentityTx(
			ctx, q, r.schema, inventory[idx].ProductID, inventory[idx].BomSpecID, 0,
		)
		if identityErr != nil {
			return miniStockSnapshot{}, identityErr
		}
		if identity.BomSpecID <= 0 {
			continue
		}
		inventory[idx].ProductID = identity.ProductID
		inventory[idx].ParentProductID = identity.ProductID
		inventory[idx].BomVariantID = identity.BomVariantID
		inventory[idx].ProductName = strings.TrimSpace(identity.ProductName + " " + identity.BomSpecName)
		inventory[idx].SKUCode = identity.SpecCode
		inventory[idx].BomSpecKey = identity.BomSpecKey
		inventory[idx].BomSpecName = identity.BomSpecName
		inventory[idx].InventoryUnit = identity.InventoryUnit
	}
	if len(inventory) == 0 {
		return miniStockSnapshot{Inventory: []miniFinishedInventoryRow{}, Batches: []miniFinishedBatchRow{}, Candidates: []miniStockCandidate{}}, nil
	}

	allReservations, legacyReservations, batchReservations, err := r.loadMiniStockReservations(ctx, q, customerID, excludeOrder)
	if err != nil {
		return miniStockSnapshot{}, err
	}
	for idx := range inventory {
		inventory[idx].ReservedQty = allReservations[miniWarehouseStockKey(inventory[idx].ProductID, inventory[idx].BomSpecID, inventory[idx].SpecG, inventory[idx].Warehouse)]
	}

	batches, err := r.loadMiniFinishedBatches(ctx, q, customerID, batchReservations, lock, allCustomerWarehouses)
	if err != nil {
		return miniStockSnapshot{}, err
	}
	if allowed != nil {
		kept := batches[:0]
		for _, batch := range batches {
			if allowed[batch.Warehouse] {
				kept = append(kept, batch)
			}
		}
		batches = kept
	}
	remainingByWarehouse := map[string]int64{}
	for _, batch := range batches {
		key := miniWarehouseStockKey(batch.ProductID, batch.BomSpecID, batch.SpecG, batch.Warehouse)
		remainingByWarehouse[key] += batch.PhysicalQty
	}
	historicalUnsyncedG, err := r.loadMiniHistoricalUnsyncedTraceableDeductions(ctx, q, customerID)
	if err != nil {
		return miniStockSnapshot{}, err
	}
	// finished_inventory is the current aggregate for new shipments, while old
	// traceable shipments only reduced stock_batches. Subtract only those
	// identifiable historical batch-only deductions; the remainder beyond the
	// current traceable batches is genuine legacy inventory.
	effectiveInventory := inventory[:0]
	for idx := range inventory {
		key := miniWarehouseStockKey(inventory[idx].ProductID, inventory[idx].BomSpecID, inventory[idx].SpecG, inventory[idx].Warehouse)
		historicalUnsyncedQty := int64(0)
		if inventory[idx].BomSpecID <= 0 && inventory[idx].SpecG > 0 {
			historicalUnsyncedQty = historicalUnsyncedG[key] / inventory[idx].SpecG
		}
		legacyPhysical := inventory[idx].TotalQty - remainingByWarehouse[key] - historicalUnsyncedQty
		if legacyPhysical < 0 {
			legacyPhysical = 0
		}
		inventory[idx].LegacyQty = legacyPhysical
		inventory[idx].TotalQty = remainingByWarehouse[key] + legacyPhysical
		if inventory[idx].ReservedQty > inventory[idx].TotalQty {
			inventory[idx].ReservedQty = inventory[idx].TotalQty
		}
		if inventory[idx].TotalQty > 0 {
			effectiveInventory = append(effectiveInventory, inventory[idx])
		}
	}
	inventory = effectiveInventory
	candidates := make([]miniStockCandidate, 0, len(batches)+len(inventory))
	for _, batch := range batches {
		if !miniDirectShipQualityAvailable(batch.QualityStatus) {
			continue
		}
		available := batch.PhysicalQty - batch.ReservedQty
		if available <= 0 {
			continue
		}
		candidates = append(candidates, miniStockCandidate{
			BulkGrams: inventorydomain.BulkWeightUnitGrams(batch.InventoryUnit), ProductID: batch.ProductID, BomSpecID: batch.BomSpecID, BomVariantID: batch.BomVariantID, SpecG: batch.SpecG, Warehouse: batch.Warehouse,
			BatchID: batch.BatchID, BatchCode: batch.BatchCode, AvailableQty: available, CreatedAt: batch.CreatedAt,
		})
	}
	for _, row := range inventory {
		key := miniWarehouseStockKey(row.ProductID, row.BomSpecID, row.SpecG, row.Warehouse)
		legacyAvailable := row.LegacyQty - legacyReservations[key]
		if legacyAvailable <= 0 {
			continue
		}
		candidates = append(candidates, miniStockCandidate{
			BulkGrams: inventorydomain.BulkWeightUnitGrams(row.InventoryUnit), ProductID: row.ProductID, BomSpecID: row.BomSpecID, BomVariantID: row.BomVariantID, SpecG: row.SpecG, Warehouse: row.Warehouse,
			BatchCode: miniLegacyBatchCode(row.Warehouse, row.ProductID, row.BomSpecID, row.SpecG), AvailableQty: legacyAvailable,
			CreatedAt: row.UpdatedAt, Legacy: true,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Legacy != candidates[j].Legacy {
			return !candidates[i].Legacy
		}
		if !candidates[i].CreatedAt.Equal(candidates[j].CreatedAt) {
			return candidates[i].CreatedAt.Before(candidates[j].CreatedAt)
		}
		if candidates[i].Warehouse != candidates[j].Warehouse {
			return candidates[i].Warehouse < candidates[j].Warehouse
		}
		return candidates[i].BatchID < candidates[j].BatchID
	})
	capacity := make(map[string]int64, len(inventory))
	for _, row := range inventory {
		key := miniWarehouseStockKey(row.ProductID, row.BomSpecID, row.SpecG, row.Warehouse)
		capacity[key] = row.TotalQty - row.ReservedQty
		if capacity[key] < 0 {
			capacity[key] = 0
		}
	}
	capped := candidates[:0]
	bulkTotals := map[string]int64{}
	for _, candidate := range candidates {
		key := miniWarehouseStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG, candidate.Warehouse)
		if capacity[key] <= 0 {
			continue
		}
		if candidate.AvailableQty > capacity[key] {
			candidate.AvailableQty = capacity[key]
		}
		capacity[key] -= candidate.AvailableQty
		if candidate.BomSpecID > 0 && candidate.BulkGrams > 0 {
			candidate.AvailableG = candidate.AvailableQty
			prior := bulkTotals[key]
			bulkTotals[key] += candidate.AvailableG
			candidate.AvailableQty = bulkTotals[key]/candidate.BulkGrams - prior/candidate.BulkGrams
		}
		if candidate.AvailableQty > 0 || candidate.AvailableG > 0 {
			capped = append(capped, candidate)
		}
	}
	// All competing reservations above use stored grams. Convert only the display
	// and dispatch quantities once the physical availability has been calculated.
	for i := range inventory {
		v := &inventory[i]
		if f := inventorydomain.BulkWeightUnitGrams(v.InventoryUnit); v.BomSpecID > 0 && f > 0 {
			v.TotalG = v.TotalQty
			v.ReservedG = v.ReservedQty
			v.TotalQty /= f
			v.LegacyQty /= f
			v.ReservedQty = (v.ReservedQty + f - 1) / f
		}
	}
	for i := range batches {
		v := &batches[i]
		if f := inventorydomain.BulkWeightUnitGrams(v.InventoryUnit); v.BomSpecID > 0 && f > 0 {
			v.PhysicalG = v.PhysicalQty
			v.ReservedG = v.ReservedQty
			v.OriginalQty /= f
			v.PhysicalQty /= f
			v.ReservedQty = (v.ReservedQty + f - 1) / f
		}
	}
	candidates = capped
	return miniStockSnapshot{Inventory: inventory, Batches: batches, Candidates: candidates}, nil
}

func (r *Repository) loadMiniHistoricalUnsyncedTraceableDeductions(ctx context.Context, q miniDirectShipQuerier, customerID int64) (map[string]int64, error) {
	out := map[string]int64{}
	if customerID <= 0 || !relationExists(ctx, q, fmt.Sprintf("%s.orders", r.schema)) {
		return out, nil
	}
	hasDeductions := relationExists(ctx, q, fmt.Sprintf("%s.order_stock_deductions", r.schema))
	if hasDeductions {
		rows, err := q.Query(ctx, fmt.Sprintf(`
			SELECT d.product_id,COALESCE(d.bom_spec_id,0),d.spec_g,
			       COALESCE(NULLIF(o.source_warehouse,''),'finished_goods') AS warehouse,
			       SUM(d.deducted_g)::bigint
			FROM %s.order_stock_deductions d
			JOIN %s.orders o ON o.id=d.order_id AND o.customer_id=$1
			JOIN %s.warehouses w ON w.code=COALESCE(NULLIF(o.source_warehouse,''),'finished_goods')
			  AND w.active=true AND w.kind IN ('finished','customer_processing','customer_finished','customer','shared_finished')
			  AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual AND o.customer_id=$1))
			WHERE d.batch_id>0 AND d.deducted_g>0
			  AND COALESCE(d.source_doc_type,'')<>$2
			GROUP BY d.product_id,COALESCE(d.bom_spec_id,0),d.spec_g,COALESCE(NULLIF(o.source_warehouse,''),'finished_goods')
		`, r.schema, r.schema, r.schema), customerID, inventorydomain.TraceableShipmentAggregateSyncSource)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var productID, bomSpecID, specG, deductedG int64
			var warehouse string
			if err := rows.Scan(&productID, &bomSpecID, &specG, &warehouse, &deductedG); err != nil {
				rows.Close()
				return nil, err
			}
			out[miniWarehouseStockKey(productID, bomSpecID, specG, warehouse)] += deductedG
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	if !relationExists(ctx, q, fmt.Sprintf("%s.stock_ledger_entries", r.schema)) || !relationExists(ctx, q, fmt.Sprintf("%s.stock_batches", r.schema)) {
		return out, nil
	}
	deductionExclusion := ""
	if hasDeductions {
		deductionExclusion = fmt.Sprintf(`
			AND NOT EXISTS (
				SELECT 1 FROM %s.order_stock_deductions d
				WHERE d.order_id=l.source_doc_id
				  AND d.product_id=l.item_id AND d.bom_spec_id=l.bom_spec_id AND d.spec_g=l.spec_g
				  AND d.batch_id=b.id AND d.batch_code=l.source_batch_code
			)`, r.schema)
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT l.item_id,COALESCE(l.bom_spec_id,0),l.spec_g,l.warehouse,SUM(-l.qty_change_g)::bigint
		FROM %s.stock_ledger_entries l
		JOIN %s.stock_batches b ON b.id>0 AND b.item_type='finished_product'
		  AND b.id=(SELECT b2.id FROM %s.stock_batches b2
		            WHERE b2.batch_code=l.source_batch_code AND b2.item_type=l.item_type
		              AND b2.item_id=l.item_id AND b2.bom_spec_id=l.bom_spec_id AND b2.spec_g=l.spec_g
		            ORDER BY b2.id LIMIT 1)
		JOIN %s.orders o ON o.id=l.source_doc_id AND o.customer_id=$1
		JOIN %s.warehouses w ON w.code=l.warehouse AND w.active=true
		  AND w.kind IN ('finished','customer_processing','customer_finished','customer','shared_finished')
		  AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual AND o.customer_id=$1))
		WHERE l.source_doc_type=$2 AND l.item_type='finished_product' AND l.qty_change_g<0
		%s
		GROUP BY l.item_id,COALESCE(l.bom_spec_id,0),l.spec_g,l.warehouse
	`, r.schema, r.schema, r.schema, r.schema, r.schema, deductionExclusion), customerID, inventorydomain.ShipmentStockDeductionSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var productID, bomSpecID, specG, deductedG int64
		var warehouse string
		if err := rows.Scan(&productID, &bomSpecID, &specG, &warehouse, &deductedG); err != nil {
			return nil, err
		}
		out[miniWarehouseStockKey(productID, bomSpecID, specG, warehouse)] += deductedG
	}
	return out, rows.Err()
}

func (r *Repository) loadMiniStockReservations(ctx context.Context, q miniDirectShipQuerier, customerID int64, excludeOrder ...int64) (map[string]int64, map[string]int64, map[int64]int64, error) {
	all := map[string]int64{}
	legacy := map[string]int64{}
	byBatch := map[int64]int64{}
	if !relationExists(ctx, q, fmt.Sprintf("%s.order_stock_batch_allocations", r.schema)) {
		return all, legacy, byBatch, nil
	}
	hasDeductions := relationExists(ctx, q, fmt.Sprintf("%s.order_stock_deductions", r.schema))
	excluded := int64(0)
	if len(excludeOrder) > 0 {
		excluded = excludeOrder[0]
	}
	deductionPredicate := "WHERE COALESCE(o.is_void,false)=false AND o.id<>$2"
	if hasDeductions {
		deductionPredicate += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM %s.order_stock_deductions d WHERE d.order_id=a.order_id)", r.schema)
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT a.product_id,COALESCE(a.bom_spec_id,0),a.spec_g,
		       COALESCE(NULLIF(a.warehouse,''), NULLIF(o.source_warehouse,''), 'finished_goods') AS warehouse,
		       a.batch_id,
		       SUM(CASE WHEN lower(COALESCE(NULLIF(bvar.inventory_unit,''),bspec.inventory_unit)) IN('kg','公斤','千克','g','克') AND a.allocated_g>0 THEN a.allocated_g
                        WHEN lower(COALESCE(NULLIF(bvar.inventory_unit,''),bspec.inventory_unit)) IN('kg','公斤','千克') THEN a.allocated_units*1000
                        WHEN COALESCE(a.bom_spec_id,0)>0 THEN COALESCE(a.allocated_units,0)
		                WHEN a.spec_g>0 THEN a.allocated_g/a.spec_g ELSE 0 END)::bigint AS qty
		FROM %s.order_stock_batch_allocations a
		JOIN %s.orders o ON o.id=a.order_id AND o.customer_id=$1
		JOIN %s.warehouses w ON w.code=COALESCE(NULLIF(a.warehouse,''), NULLIF(o.source_warehouse,''), 'finished_goods')
		  AND w.active=true AND (w.kind IN ('finished','customer_processing','customer_finished','customer','shared_finished') OR (w.customer_id=$1 AND w.is_virtual))
		  AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual AND o.customer_id=$1))
 LEFT JOIN %s.production_bom_specs bspec ON bspec.id=a.bom_spec_id
 LEFT JOIN %s.production_bom_version_variants bvar ON bvar.id=a.bom_variant_id AND bvar.bom_spec_id=a.bom_spec_id
		%s
		GROUP BY a.product_id,COALESCE(a.bom_spec_id,0),a.spec_g,
		         COALESCE(NULLIF(a.warehouse,''), NULLIF(o.source_warehouse,''), 'finished_goods'),
		         a.batch_id
	`, r.schema, r.schema, r.schema, r.schema, r.schema, deductionPredicate), customerID, excluded)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var productID, bomSpecID, specG, batchID, qty int64
		var warehouse string
		if err := rows.Scan(&productID, &bomSpecID, &specG, &warehouse, &batchID, &qty); err != nil {
			return nil, nil, nil, err
		}
		key := miniWarehouseStockKey(productID, bomSpecID, specG, warehouse)
		all[key] += qty
		if batchID > 0 {
			byBatch[batchID] += qty
		} else {
			legacy[key] += qty
		}
	}
	if err = rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	if relationExists(ctx, q, r.schema+".customer_processing_supply_batch_holds") {
		held, err := q.Query(ctx, fmt.Sprintf(`SELECT h.product,h.spec,h.spec_g,h.warehouse,h.batch,
 CASE WHEN lower(COALESCE(NULLIF(bv.inventory_unit,''),sp.inventory_unit)) IN('kg','千克','公斤','g','克') AND h.g>0 THEN h.g
 WHEN lower(COALESCE(NULLIF(bv.inventory_unit,''),sp.inventory_unit)) IN('kg','千克','公斤') THEN h.units*1000 ELSE h.units END
 FROM (SELECT product_id AS product,bom_spec_id AS spec,0::bigint AS spec_g,warehouse,stock_batch_id AS batch,held_g AS g, held_units AS units FROM (%[2]s) remaining
 UNION ALL SELECT component_product_id,component_bom_spec_id,component_spec_g,source_warehouse_code,finished_stock_batch_id,GREATEST(0,reserved_g-consumed_g-returned_g),GREATEST(0,reserved_units-consumed_units-returned_units) FROM %[1]s.customer_processing_material_reservations WHERE source_customer_id=$1 AND component_type='finished_product' AND status='reserved'
 UNION ALL SELECT component_id,component_bom_spec_id,component_spec_g,warehouse,stock_batch_id,GREATEST(0,reserved_g-consumed_g-returned_g),GREATEST(0,reserved_units-consumed_units-returned_units) FROM %[1]s.work_order_material_reservation_batches WHERE owner_customer_id=$1 AND component_type='product' AND status='reserved') h
 LEFT JOIN %[1]s.production_bom_specs sp ON sp.id=h.spec LEFT JOIN %[1]s.stock_batches sb ON sb.id=h.batch LEFT JOIN %[1]s.production_bom_version_variants bv ON bv.id=sb.bom_variant_id AND bv.bom_spec_id=h.spec WHERE h.g>0 OR h.units>0`, r.schema, customerstock.OpenProcessingBatchHoldsSQL(r.schema)), customerID)
		if err != nil {
			return nil, nil, nil, err
		}
		defer held.Close()
		for held.Next() {
			var id, spec, g, batch, qty int64
			var warehouse string
			if err = held.Scan(&id, &spec, &g, &warehouse, &batch, &qty); err != nil {
				return nil, nil, nil, err
			}
			key := miniWarehouseStockKey(id, spec, g, warehouse)
			all[key] += qty
			if batch > 0 {
				byBatch[batch] += qty
			}
		}
		if err = held.Err(); err != nil {
			return nil, nil, nil, err
		}
	}
	return all, legacy, byBatch, nil
}

func (r *Repository) loadMiniFinishedBatches(ctx context.Context, q miniDirectShipQuerier, customerID int64, reservations map[int64]int64, lock, allCustomerWarehouses bool) ([]miniFinishedBatchRow, error) {
	if !relationExists(ctx, q, fmt.Sprintf("%s.stock_batches", r.schema)) || !relationExists(ctx, q, fmt.Sprintf("%s.stock_ledger_entries", r.schema)) {
		return []miniFinishedBatchRow{}, nil
	}
	lockClause := ""
	if lock {
		lockClause = " FOR UPDATE OF b"
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT b.id,b.batch_code,b.item_id,COALESCE(b.bom_spec_id,0),COALESCE(b.bom_variant_id,0),
		       CASE WHEN COALESCE(b.bom_spec_id,0)>0
		         THEN btrim(COALESCE(NULLIF(p.name,''),'') || ' ' || COALESCE(NULLIF(variant.spec_name_snapshot,''),NULLIF(spec.name,''),''))
		         ELSE COALESCE(NULLIF(p.sku_name,''),NULLIF(b.item_name,''),NULLIF(p.name,''),'') END,
		       CASE WHEN COALESCE(b.bom_spec_id,0)>0 THEN COALESCE(spec.code,'') ELSE COALESCE(p.sku_code,'') END,
		       COALESCE(spec.spec_key,''),COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name,''),
		       COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit,''),b.spec_g,
		       latest.warehouse, COALESCE(w.name,latest.warehouse),
		       CASE WHEN lower(COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit,'')) IN ('kg','公斤','千克','g','克') THEN GREATEST(b.qty_g,b.remaining_g) ELSE GREATEST(COALESCE(b.qty_units,0), CASE WHEN b.spec_g>0 THEN COALESCE(b.qty_g,0)/b.spec_g ELSE 0 END,
		                COALESCE(b.remaining_units,0), CASE WHEN b.spec_g>0 THEN COALESCE(b.remaining_g,0)/b.spec_g ELSE 0 END) END,
		       CASE WHEN lower(COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit,'')) IN ('kg','公斤','千克','g','克') THEN b.remaining_g ELSE GREATEST(COALESCE(b.remaining_units,0), CASE WHEN b.spec_g>0 THEN COALESCE(b.remaining_g,0)/b.spec_g ELSE 0 END) END,
		       COALESCE(NULLIF(b.quality_status,''),'unchecked'), b.source_doc_type, b.source_doc_id, b.created_at,
		       inbound.inbound_at
		FROM %s.stock_batches b
		JOIN LATERAL (
			SELECT l.warehouse
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
			ORDER BY l.id DESC LIMIT 1
		) latest ON true
		JOIN %s.warehouses w ON w.code=latest.warehouse AND w.active=true
		  AND (w.kind IN ('finished','customer_processing','customer_finished','customer','shared_finished') OR ($2 AND w.customer_id=$1 AND w.is_virtual AND b.owner_customer_id=$1))
		  AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual AND b.owner_customer_id=$1))
		LEFT JOIN %s.products p ON p.id=b.item_id
		LEFT JOIN %s.production_bom_specs spec ON spec.id=b.bom_spec_id
		LEFT JOIN %s.production_bom_version_variants variant ON variant.id=b.bom_variant_id AND variant.bom_spec_id=b.bom_spec_id
		LEFT JOIN LATERAL (
			SELECT MIN(l.created_at) AS inbound_at
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code AND l.warehouse=latest.warehouse
			  AND (l.qty_change_units>0 OR l.qty_change_g>0)
		) inbound ON true
		WHERE b.item_type='finished_product' AND b.owner_customer_id IN (0,$1)
		  AND (COALESCE(b.qty_units,0)>0 OR COALESCE(b.qty_g,0)>0 OR COALESCE(b.remaining_units,0)>0 OR COALESCE(b.remaining_g,0)>0)
		ORDER BY b.created_at, b.id%s
	`, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, lockClause), customerID, allCustomerWarehouses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]miniFinishedBatchRow, 0)
	for rows.Next() {
		var row miniFinishedBatchRow
		if err := rows.Scan(
			&row.BatchID, &row.BatchCode, &row.ProductID, &row.BomSpecID, &row.BomVariantID,
			&row.ProductName, &row.SKUCode, &row.BomSpecKey, &row.BomSpecName, &row.InventoryUnit,
			&row.SpecG, &row.Warehouse, &row.WarehouseName, &row.OriginalQty, &row.PhysicalQty,
			&row.QualityStatus, &row.SourceDocType, &row.SourceDocID, &row.CreatedAt, &row.InboundAt,
		); err != nil {
			return nil, err
		}
		row.ReservedQty = reservations[row.BatchID]
		out = append(out, row)
	}
	return out, rows.Err()
}

func miniDirectShipQualityAvailable(status string) bool { return inventorydomain.DispatchQualityAvailable(status) }

func miniStockKey(productID, bomSpecID, specG int64) string {
	if bomSpecID > 0 {
		specG = 0
	}
	return fmt.Sprintf("%d:%d:%d", productID, bomSpecID, specG)
}

func miniWarehouseStockKey(productID, bomSpecID, specG int64, warehouse string) string {
	if bomSpecID > 0 {
		specG = 0
	}
	return fmt.Sprintf("%d:%d:%d:%s", productID, bomSpecID, specG, strings.TrimSpace(warehouse))
}

func miniLegacyBatchCode(warehouse string, productID, bomSpecID, specG int64) string {
	return fmt.Sprintf("LEGACY:%s:%d:%d:%d", strings.TrimSpace(warehouse), productID, bomSpecID, specG)
}

func miniDirectShipRequestHash(cmd app.MiniDirectShipCommand) (string, error) {
	type itemHash struct {
		ProductID int64  `json:"product_id"`
		BomSpecID int64  `json:"bom_spec_id,omitempty"`
		SpecG     int64  `json:"spec_g"`
		Qty       int64  `json:"qty"`
		SalesUnit string `json:"sales_unit,omitempty"`
	}
	items := make([]itemHash, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		items = append(items, itemHash{ProductID: item.ProductID, BomSpecID: item.BomSpecID, SpecG: item.SpecG, Qty: item.Qty, SalesUnit: item.SalesUnit})
	}
	payload := struct {
		FreightOverride       *freightdomain.Override `json:"freight_override,omitempty"`
		FulfillmentMode       string                  `json:"fulfillment_mode"`
		DeliveryMode          string                  `json:"delivery_mode"`
		DeliveryWarehouseCode string                  `json:"delivery_warehouse_code"`
		UsageCode             string                  `json:"usage_code"`
		OrderDate             string                  `json:"order_date"`
		RecipientName         string                  `json:"recipient_name"`
		RecipientPhone        string                  `json:"recipient_phone"`
		Province              string                  `json:"province"`
		City                  string                  `json:"city"`
		District              string                  `json:"district"`
		DetailAddress         string                  `json:"detail_address"`
		RecipientCompany      string                  `json:"recipient_company"`
		Items                 []itemHash              `json:"items"`
		Note                  string                  `json:"note"`
		SourceEntitlementID   int64                   `json:"source_entitlement_id,omitempty"`
		PhysicalStockOnly     bool                    `json:"physical_stock_only,omitempty"`
	}{cmd.FreightOverride, cmd.FulfillmentMode, cmd.DeliveryMode, cmd.DeliveryWarehouseCode, cmd.UsageCode, cmd.OrderDate, cmd.RecipientName, cmd.RecipientPhone, cmd.Province, cmd.City, cmd.District, cmd.DetailAddress, cmd.RecipientCompany, items, cmd.Note, cmd.SourceEntitlementID, cmd.PhysicalStockOnly}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

type miniDirectShipProductSnapshot struct {
	ProductID           int64
	BomSpecID           int64
	BomVariantID        int64
	BomSpecKey          string
	ProductName         string
	SKUCode             string
	SpecLabel           string
	InventoryUnit       string
	ProductKind         string
	IsProcessingProduct bool
}

func (r *Repository) resolveMiniDirectShipItems(ctx context.Context, q miniDirectShipQuerier, items []app.MiniDirectShipItemCommand, mode, usage string) ([]app.MiniDirectShipItemCommand, error) {
	out := append([]app.MiniDirectShipItemCommand(nil), items...)
	for idx := range out {
		item := &out[idx]
		item.MaterialUnitWeightG = nil
		item.MaterialItemWeightG = nil
		item.LogisticsUnitWeightG = nil
		item.LogisticsItemWeightG = nil
		item.WeightSnapshotJSON = ""
		variant := item.BomVariantID
		// Owned inventory and pending rights keep stable spec identity across publication versions.
		// Source entitlements and physical allocations separately retain their actual frozen variant.
		if mode == "stock" {
			variant = 0
		}
		identity, err := resolveCustomerFulfillmentBOMSpecIdentityTx(ctx, q, r.schema, item.ProductID, item.BomSpecID, variant)
		if err != nil {
			return nil, err
		}
		if identity.ProductID <= 0 {
			continue
		}
		if usage != "product_order" && inventorydomain.IsLooseRoastedStock(identity.ProductKind, identity.InventoryUnit) {
			return nil, errLooseRoastedDispatch
		}
		item.ProductID = identity.ProductID
		item.BomSpecID = identity.BomSpecID
		item.BomVariantID = identity.BomVariantID
		item.BomSpecKey = identity.BomSpecKey
		item.ProductName = strings.TrimSpace(identity.ProductName + " " + identity.BomSpecName)
		item.SKUCode = identity.SpecCode
		item.SpecLabel = identity.BomSpecName
		item.InventoryUnit = identity.InventoryUnit
		item.SpecG = 0
	}
	return out, nil
}

func (r *Repository) CustomerOrderPriceTables(ctx context.Context, customerID int64, usageCode string) ([]app.MiniDirectShipPriceTable, error) {
	out, err := r.BoundCustomerOrderPriceTables(ctx, customerID, usageCode)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		var hasBinding bool
		if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.customer_order_price_table_bindings WHERE customer_id=$1 AND usage_code=$2)`, r.schema), customerID, strings.TrimSpace(usageCode)).Scan(&hasBinding); err != nil {
			return nil, err
		}
		if hasBinding {
			return nil, fmt.Errorf("已指定的价格表未发布、已失效或无权查看，请联系管理员")
		}
		if strings.TrimSpace(usageCode) == "direct_ship" {
			return nil, fmt.Errorf("一件代发尚未在商品价格表中指定价格表")
		}
		return nil, fmt.Errorf("商品下单尚未在商品价格表中指定价格表")
	}
	return out, nil
}

func (r *Repository) BoundCustomerOrderPriceTables(ctx context.Context, customerID int64, usageCode string) ([]app.MiniDirectShipPriceTable, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	usageCode = strings.TrimSpace(usageCode)
	if usageCode != "direct_ship" && usageCode != "product_order" {
		return nil, fmt.Errorf("invalid customer order price-table usage")
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT b.id,
		       COALESCE(NULLIF(b.publication_table_key,''),b.config_json->'publication_batch'->>'table_key','') AS table_key,
		       COALESCE(NULLIF(b.publication_table_name,''),NULLIF(b.config_json->'publication_batch'->>'table_name',''),b.version_no) AS table_name,
		       b.version_no,b.list_type
		FROM %s.customer_order_price_table_bindings x
		JOIN %s.bean_list_publications b ON b.id=x.publication_id
		WHERE x.customer_id=$1 AND x.usage_code=$2
		  AND (b.owner_type='official' OR (b.owner_type='customer' AND b.owner_key=($1::bigint)::text))
		  AND b.publication_purpose='factory_supply'
		  AND b.status='published' AND b.deleted_at IS NULL
		ORDER BY x.product_type_key,b.id
	`, r.schema, r.schema), customerID, usageCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.MiniDirectShipPriceTable, 0)
	for rows.Next() {
		var row app.MiniDirectShipPriceTable
		if err := rows.Scan(&row.ID, &row.TableKey, &row.TableName, &row.VersionNo, &row.ListType); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Repository) DirectShipPriceTables(ctx context.Context, customerID int64) ([]app.MiniDirectShipPriceTable, error) {
	return r.CustomerOrderPriceTables(ctx, customerID, "direct_ship")
}

func (r *Repository) PrepareMiniDirectShipOrder(ctx context.Context, cmd app.MiniDirectShipCommand) (app.PreparedMiniDirectShipOrder, error) {
	requestHash, err := miniDirectShipRequestHash(cmd)
	if err != nil {
		return app.PreparedMiniDirectShipOrder{}, err
	}
	var existingID int64
	var existingHash string
	err = r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,request_hash FROM %s.customer_direct_ship_requests
		WHERE customer_id=$1 AND idempotency_key=$2
	`, r.schema), cmd.CustomerID, cmd.IdempotencyKey).Scan(&existingID, &existingHash)
	if err == nil {
		if existingHash != requestHash {
			return app.PreparedMiniDirectShipOrder{}, app.ErrMiniDirectShipIdempotency
		}
		existing, loadErr := r.GetMiniDirectShipRequest(ctx, cmd.CustomerID, existingID)
		if loadErr != nil {
			return app.PreparedMiniDirectShipOrder{}, loadErr
		}
		return app.PreparedMiniDirectShipOrder{Command: cmd, RequestHash: requestHash, Existing: &existing}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return app.PreparedMiniDirectShipOrder{}, err
	}
	// A retry returns its customer-scoped saved snapshot even when today's
	// warehouse/settings have changed; only new purchases need revalidation.
	if e := r.requireExplicitConfiguredMode(ctx, r.pool, cmd); e != nil {
		return app.PreparedMiniDirectShipOrder{}, e
	}
	items, err := r.resolveMiniDirectShipItems(ctx, r.pool, cmd.Items, cmd.FulfillmentMode, cmd.UsageCode)
	if err != nil {
		return app.PreparedMiniDirectShipOrder{}, err
	}
	products, err := r.loadMiniDirectShipProductSnapshots(ctx, r.pool, items)
	if err != nil {
		return app.PreparedMiniDirectShipOrder{}, err
	}
	for idx := range items {
		product := products[miniStockKey(items[idx].ProductID, items[idx].BomSpecID, items[idx].SpecG)]
		items[idx].ProductName = product.ProductName
		items[idx].SKUCode = product.SKUCode
		items[idx].SpecLabel = product.SpecLabel
		items[idx].BomSpecKey = product.BomSpecKey
		items[idx].InventoryUnit = product.InventoryUnit
		if cmd.PhysicalStockOnly || strings.TrimSpace(items[idx].SalesUnit) == "" {
			if product.InventoryUnit != "" {
				items[idx].SalesUnit = product.InventoryUnit
			} else {
				items[idx].SalesUnit = "bag"
			}
		}
	}
	cmd.Items = items
	usageCode := strings.TrimSpace(cmd.UsageCode)
	if usageCode == "" {
		usageCode = "direct_ship"
	}
	if cmd.FulfillmentMode == "stock" {
		return app.PreparedMiniDirectShipOrder{Command: cmd, RequestHash: requestHash}, nil
	}
	tables, err := r.CustomerOrderPriceTables(ctx, cmd.CustomerID, usageCode)
	if err != nil {
		return app.PreparedMiniDirectShipOrder{}, err
	}
	ids := make([]int64, 0, len(tables))
	for _, table := range tables {
		ids = append(ids, table.ID)
	}
	return app.PreparedMiniDirectShipOrder{
		Command: cmd, RequestHash: requestHash, SelectedPriceTableIDs: ids, PriceTables: tables,
	}, nil
}

func (r *Repository) SubmitPreparedMiniDirectShipOrder(ctx context.Context, prepared app.PreparedMiniDirectShipOrder, orderCommand app.SubmitCustomerDirectShipOrderCommand) (app.MiniDirectShipRequest, error) {
	cmd := prepared.Command
	if cmd.CustomerID <= 0 || orderCommand.CustomerID != cmd.CustomerID {
		return app.MiniDirectShipRequest{}, fmt.Errorf("customer scope mismatch")
	}
	usageCode := strings.TrimSpace(cmd.UsageCode)
	if usageCode == "" {
		usageCode = "direct_ship"
	}
	if err := r.requireCustomerCapability(ctx, cmd.CustomerID, usageCode); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", cmd.CustomerID)); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	var existingID int64
	var existingHash string
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,request_hash FROM %s.customer_direct_ship_requests
		WHERE customer_id=$1 AND idempotency_key=$2 FOR UPDATE
	`, r.schema), cmd.CustomerID, cmd.IdempotencyKey).Scan(&existingID, &existingHash)
	if err == nil {
		if existingHash != prepared.RequestHash {
			return app.MiniDirectShipRequest{}, app.ErrMiniDirectShipIdempotency
		}
		result, loadErr := r.loadMiniDirectShipRequest(ctx, tx, cmd.CustomerID, existingID)
		if loadErr != nil {
			return app.MiniDirectShipRequest{}, loadErr
		}
		if err := tx.Commit(ctx); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return app.MiniDirectShipRequest{}, err
	}
	var fees *app.FulfillmentFeeQuote
	if cmd.FulfillmentMode != "" || cmd.UsageCode == "product_order" && cmd.DeliveryMode != "customer_stock" {
		if cmd.FreightProtocol != "deferred_freight_v1" {
			return app.MiniDirectShipRequest{}, fmt.Errorf("请更新客户端后确认运费待出账")
		}
		q, e := r.QuoteFulfillmentFeesTx(ctx, tx, app.MiniFulfillmentFeeCommand(cmd))
		if e != nil {
			return app.MiniDirectShipRequest{}, e
		}
		if cmd.FeeQuoteToken == "" || cmd.FeeQuoteToken != q.FeeQuoteToken {
			return app.MiniDirectShipRequest{}, fmt.Errorf("代发费用已变化，请重新预览后提交")
		}
		fees = &q
		if q.Freight != nil {
			orderCommand.FreightQuoteToken = q.Freight.Token
			// The full receiver address remains the original text. Only copy a
			// destination that this legacy compatibility rule actually repaired.
			original := freightdomain.Destination{Province: cmd.Province, City: cmd.City, District: cmd.District}
			if normalized, ok := freightdomain.NormalizeLegacyFulfillmentDestination(original); ok && q.Freight.Destination.Province == normalized.Province && q.Freight.Destination.City == normalized.City && q.Freight.Destination.District == normalized.District {
				orderCommand.ShippingProvince = normalized.Province
				orderCommand.ShippingCity = normalized.City
				orderCommand.ShippingDistrict = normalized.District
			}
		}
	}
	var order app.DirectShipOrderSummary
	if cmd.FulfillmentMode != "" || cmd.DeliveryMode == "customer_stock" || cmd.UsageCode == "product_order" {
		order, err = r.submitExplicitDirectShipOrderTx(ctx, tx, orderCommand)
	} else {
		items := normalizeSubmittedDirectShipItems(orderCommand)
		order, err = r.submitCustomerDirectShipOrderTx(ctx, tx, orderCommand, cmd.CustomerID, items)
	}
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	result, err := r.recordMiniDirectShipOrderTx(ctx, tx, prepared, order, fees)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	return result, nil
}

func (r *Repository) RecordMiniDirectShipOrder(ctx context.Context, prepared app.PreparedMiniDirectShipOrder, order app.DirectShipOrderSummary) (app.MiniDirectShipRequest, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", prepared.Command.CustomerID)); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	result, err := r.recordMiniDirectShipOrderTx(ctx, tx, prepared, order, nil)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	return result, nil
}

func (r *Repository) recordMiniDirectShipOrderTx(ctx context.Context, tx pgx.Tx, prepared app.PreparedMiniDirectShipOrder, order app.DirectShipOrderSummary, fees *app.FulfillmentFeeQuote) (app.MiniDirectShipRequest, error) {
	cmd := prepared.Command
	var existingID int64
	var existingHash string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,request_hash FROM %s.customer_direct_ship_requests WHERE customer_id=$1 AND idempotency_key=$2 FOR UPDATE`, r.schema), cmd.CustomerID, cmd.IdempotencyKey).Scan(&existingID, &existingHash)
	if err == nil {
		if existingHash != prepared.RequestHash {
			return app.MiniDirectShipRequest{}, app.ErrMiniDirectShipIdempotency
		}
		return r.loadMiniDirectShipRequest(ctx, tx, cmd.CustomerID, existingID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return app.MiniDirectShipRequest{}, err
	}
	var orderCustomerID int64
	var orderNo string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT customer_id,order_no FROM %s.orders WHERE id=$1 AND COALESCE(is_void,false)=false FOR SHARE`, r.schema), order.OrderID).Scan(&orderCustomerID, &orderNo); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if orderCustomerID != cmd.CustomerID {
		return app.MiniDirectShipRequest{}, fmt.Errorf("order customer scope mismatch")
	}
	stockAllocations := []miniPlannedAllocation{}
	outputAllocations := []miniPlannedProcessingAllocation{}
	shortages := []app.MiniDirectShipShortage{}
	usageCode := strings.TrimSpace(cmd.UsageCode)
	if usageCode == "" {
		usageCode = "direct_ship"
	}
	if cmd.PhysicalStockOnly {
		var available int64
		var err error
		stockAllocations, available, shortages, err = r.planInventoryDispatch(ctx, tx, cmd, true)
		if err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		if len(shortages) > 0 {
			return app.MiniDirectShipRequest{}, fmt.Errorf("%w: 当前可发 %d %s，请调整数量", app.ErrPhysicalDispatchStockInsufficient, available, cmd.Items[0].InventoryUnit)
		}
	} else if usageCode == "direct_ship" && cmd.FulfillmentMode == "stock" {
		var e error
		stockAllocations, outputAllocations, shortages, e = r.stockModePlan(ctx, tx, cmd, true)
		if e != nil {
			return app.MiniDirectShipRequest{}, e
		}
		if len(shortages) > 0 {
			return app.MiniDirectShipRequest{}, &miniDirectShipStockError{Shortages: shortages}
		}
	} else if usageCode == "direct_ship" && cmd.FulfillmentMode != "on_demand" {
		products, loadErr := r.loadMiniDirectShipProductSnapshots(ctx, tx, cmd.Items)
		if loadErr != nil {
			return app.MiniDirectShipRequest{}, loadErr
		}
		for index := range cmd.Items {
			cmd.Items[index].IsProcessingProduct = products[miniStockKey(cmd.Items[index].ProductID, cmd.Items[index].BomSpecID, cmd.Items[index].SpecG)].IsProcessingProduct
		}
		stock, loadErr := r.loadMiniCustomerFinishedStock(ctx, tx, cmd.CustomerID, true)
		if loadErr != nil {
			return app.MiniDirectShipRequest{}, loadErr
		}
		outputs, loadErr := r.loadMiniProcessingOutputCandidates(ctx, tx, cmd.CustomerID, true)
		if loadErr != nil {
			return app.MiniDirectShipRequest{}, loadErr
		}
		stockAllocations, outputAllocations, shortages = planMiniDirectShipFulfillment(cmd.Items, stock.Candidates, outputs)
		for _, shortage := range shortages {
			if shortage.Blocking {
				return app.MiniDirectShipRequest{}, &miniDirectShipStockError{Shortages: shortages}
			}
		}
	}
	var requestID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_requests(
			customer_id,employee_id,mini_user_id,idempotency_key,request_hash,
			recipient_name,recipient_phone,province,city,district,detail_address,
			recipient_company,status,note,created_by
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'reserved',$13,$14)
		RETURNING id
	`, r.schema), cmd.CustomerID, cmd.EmployeeID, cmd.MiniUserID, cmd.IdempotencyKey, prepared.RequestHash,
		cmd.RecipientName, cmd.RecipientPhone, cmd.Province, cmd.City, cmd.District, cmd.DetailAddress,
		cmd.RecipientCompany, cmd.Note, cmd.Actor).Scan(&requestID); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_direct_ship_requests SET fulfillment_mode=$2 WHERE id=$1", r.schema), requestID, cmd.FulfillmentMode); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	requestNo := fmt.Sprintf("DSR-%s-%06d", time.Now().Format("20060102"), requestID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_direct_ship_requests SET request_no=$2 WHERE id=$1`, r.schema), requestID, requestNo); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	orderItems, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,COALESCE(product_id,0),COALESCE(bom_spec_id,0),COALESCE(bom_variant_id,0),
		       COALESCE(item_name,''),COALESCE(spec,''),COALESCE(unit,''),COALESCE((to_jsonb(order_items)->>'purchased_units')::bigint,qty,0)::bigint,
		       COALESCE(unit_price,0)::float8,COALESCE(line_total,0)::float8,
		       COALESCE(bean_list_publication_id,0),COALESCE(price_source_json,'{}'::jsonb)
		FROM %s.order_items WHERE order_id=$1 AND to_jsonb(order_items)->>'processing_source_item_id' IS NULL ORDER BY line_no,id
	`, r.schema), order.OrderID)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	type savedLine struct {
		ID, ProductID, BomSpecID, BomVariantID, Qty, PublicationID int64
		Name, Spec, Unit                                           string
		UnitPrice, LineTotal                                       float64
		PriceSource                                                []byte
	}
	saved := make([]savedLine, 0)
	for orderItems.Next() {
		var line savedLine
		if err := orderItems.Scan(&line.ID, &line.ProductID, &line.BomSpecID, &line.BomVariantID, &line.Name, &line.Spec, &line.Unit, &line.Qty, &line.UnitPrice, &line.LineTotal, &line.PublicationID, &line.PriceSource); err != nil {
			orderItems.Close()
			return app.MiniDirectShipRequest{}, err
		}
		saved = append(saved, line)
	}
	if err := orderItems.Err(); err != nil {
		orderItems.Close()
		return app.MiniDirectShipRequest{}, err
	}
	orderItems.Close()
	if len(saved) != len(cmd.Items) {
		return app.MiniDirectShipRequest{}, fmt.Errorf("saved order item count mismatch")
	}
	requestItemIDs := make([]int64, len(cmd.Items))
	for idx, item := range cmd.Items {
		line := saved[idx]
		priceSource := map[string]any{}
		_ = json.Unmarshal(line.PriceSource, &priceSource)
		snapshot := mustPayloadJSON(map[string]any{
			"product_id": line.ProductID, "bom_spec_id": line.BomSpecID, "bom_variant_id": line.BomVariantID,
			"bom_spec_key": item.BomSpecKey, "product_name": line.Name, "sku_code": item.SKUCode,
			"spec_label": line.Spec, "inventory_unit": item.InventoryUnit, "sales_unit": line.Unit,
			"spec_g": item.SpecG, "qty": line.Qty, "unit_price": line.UnitPrice,
			"line_amount": line.LineTotal, "price_table_publication_id": line.PublicationID,
			"price_source": priceSource,
		})
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_items(
				request_id,line_no,product_id,bom_spec_id,bom_variant_id,bom_spec_key,
				product_name,sku_code,spec_label,inventory_unit,spec_g,qty,snapshot
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb)
			RETURNING id
		`, r.schema), requestID, idx+1, line.ProductID, line.BomSpecID, line.BomVariantID, item.BomSpecKey,
			line.Name, item.SKUCode, line.Spec, item.InventoryUnit, item.SpecG, line.Qty, snapshot).Scan(&requestItemIDs[idx]); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}
	var requestOrderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_request_orders(request_id,order_id,warehouse_code,order_no,status)
		VALUES($1,$2,'',$3,'reserved') RETURNING id
	`, r.schema), requestID, order.OrderID, orderNo).Scan(&requestOrderID); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	orderItemFor := func(productID, bomSpecID, specG int64) (int64, int64) {
		for index, line := range saved {
			if line.ProductID == productID && line.BomSpecID == bomSpecID && cmd.Items[index].SpecG == specG {
				return line.ID, requestItemIDs[index]
			}
		}
		return 0, 0
	}
	for _, allocation := range stockAllocations {
		orderItemID, requestItemID := orderItemFor(allocation.ProductID, allocation.BomSpecID, allocation.SpecG)
		if orderItemID <= 0 || requestItemID <= 0 {
			return app.MiniDirectShipRequest{}, fmt.Errorf("stock allocation order item mismatch")
		}
		allocatedG, allocatedUnits := allocation.physicalAmounts()
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_allocations(
				request_id,request_item_id,request_order_id,order_id,order_item_id,
				product_id,bom_spec_id,bom_variant_id,spec_g,warehouse_code,batch_id,batch_code,
				allocated_qty,allocated_units,allocated_g,status
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'reserved')
		`, r.schema), requestID, requestItemID, requestOrderID, order.OrderID, orderItemID,
			allocation.ProductID, allocation.BomSpecID, allocation.BomVariantID, allocation.SpecG,
			allocation.Warehouse, allocation.BatchID, allocation.BatchCode, allocation.Qty, allocatedUnits, allocatedG); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.order_stock_batch_allocations(
				order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,need_units,
				batch_id,batch_code,allocated_g,allocated_units,warehouse,request_id,operator
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,$11,$12,$13,$14)
		`, r.schema), order.OrderID, orderItemID, allocation.ProductID, allocation.BomSpecID, allocation.BomVariantID,
			allocation.SpecG, allocatedG, allocatedUnits, allocation.BatchID, allocation.BatchCode,
			allocatedUnits, allocation.Warehouse, requestID, cmd.Actor); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}
	for _, allocation := range outputAllocations {
		orderItemID, requestItemID := orderItemFor(allocation.ProductID, allocation.BomSpecID, allocation.SpecG)
		if orderItemID <= 0 || requestItemID <= 0 {
			return app.MiniDirectShipRequest{}, fmt.Errorf("processing allocation order item mismatch")
		}
		if allocation.EntitlementID > 0 {
			if err := customerstock.ReserveTx(ctx, tx, r.schema, allocation.EntitlementID, cmd.CustomerID, requestID, requestItemID, order.OrderID, orderItemID, allocation.Qty); err != nil {
				return app.MiniDirectShipRequest{}, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_processing_output_reservations(
				customer_id,request_id,request_item_id,order_id,order_item_id,
				processing_request_id,processing_request_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,reserved_qty,status
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'reserved')
		`, r.schema), cmd.CustomerID, requestID, requestItemID, order.OrderID, orderItemID,
			allocation.ProcessingRequestID, allocation.ProcessingRequestItemID, allocation.ProductID,
			allocation.BomSpecID, allocation.BomVariantID, allocation.SpecG, allocation.Qty); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}
	// Retained purchases create future customer stock; recording the portal
	// request must keep the source sale eligible for production planning.
	needsProduction := (usageCode == "product_order" && cmd.DeliveryMode == "customer_stock") || cmd.FulfillmentMode == "on_demand" || len(outputAllocations) > 0 || len(shortages) > 0
	for _, i := range cmd.Items {
		if i.PurchaseProcessing != nil {
			needsProduction = true
			break
		}
	}
	processName := "库存待发货"
	if needsProduction {
		processName = "待生产"
	}
	processStatusID := customerFulfillmentStatusID(ctx, tx, r.schema, "order_process_statuses", processName)
	shipStatusID := customerFulfillmentStatusID(ctx, tx, r.schema, "ship_statuses", "待发货", "未发货")
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET process_status_id=$2,ship_status_id=$3 WHERE id=$1`, r.schema), order.OrderID, nullableCustomerFulfillmentID(processStatusID), nullableCustomerFulfillmentID(shipStatusID)); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_direct_ship_request", &requestID, "submit", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("reserved"), postgresinfra.AuditMeta{
		"customer_id": cmd.CustomerID, "request_no": requestNo, "order_id": order.OrderID,
		"order_no": orderNo, "item_count": len(cmd.Items), "idempotency_key": cmd.IdempotencyKey,
		"price_table_ids": prepared.SelectedPriceTableIDs, "stock_allocation_count": len(stockAllocations),
		"processing_output_allocation_count": len(outputAllocations), "production_required": needsProduction, "physical_stock_only": cmd.PhysicalStockOnly,
	}); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	// The fee snapshot can change the order total and freight. Load the complete
	// request only once, after all writes in this transaction have succeeded.
	if fees != nil && cmd.FulfillmentMode != "" {
		if err := r.SaveFulfillmentOrderFeesTx(ctx, tx, cmd.CustomerID, order.OrderID, requestID, cmd.FulfillmentMode, *fees, cmd.Actor); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}
	return r.loadMiniDirectShipRequest(ctx, tx, cmd.CustomerID, requestID)
}

func (r *Repository) SubmitMiniDirectShip(ctx context.Context, cmd app.MiniDirectShipCommand) (app.MiniDirectShipRequest, error) {
	if cmd.FulfillmentMode != "" {
		return app.MiniDirectShipRequest{}, fmt.Errorf("场景代发必须使用统一报价与提交入口")
	}
	if e := r.requireExplicitConfiguredMode(ctx, r.pool, cmd); e != nil {
		return app.MiniDirectShipRequest{}, e
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", cmd.CustomerID)); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	items, err := r.resolveMiniDirectShipItems(ctx, tx, cmd.Items, cmd.FulfillmentMode, cmd.UsageCode)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	cmd.Items = items
	requestHash, err := miniDirectShipRequestHash(cmd)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}

	var existingID int64
	var existingHash string
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id, request_hash
		FROM %s.customer_direct_ship_requests
		WHERE customer_id=$1 AND idempotency_key=$2
		FOR UPDATE
	`, r.schema), cmd.CustomerID, cmd.IdempotencyKey).Scan(&existingID, &existingHash)
	if err == nil {
		if existingHash != requestHash {
			return app.MiniDirectShipRequest{}, app.ErrMiniDirectShipIdempotency
		}
		return r.loadMiniDirectShipRequest(ctx, tx, cmd.CustomerID, existingID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return app.MiniDirectShipRequest{}, err
	}

	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, tx, cmd.CustomerID, true)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	allocations, shortages := planMiniDirectShipAllocations(cmd.Items, snapshot.Candidates)
	if len(shortages) > 0 {
		return app.MiniDirectShipRequest{}, &miniDirectShipStockError{Shortages: shortages}
	}
	products, err := r.loadMiniDirectShipProductSnapshots(ctx, tx, cmd.Items)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}

	var requestID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_requests(
			customer_id, employee_id, mini_user_id, idempotency_key, request_hash,
			recipient_name, recipient_phone, province, city, district, detail_address,
			recipient_company, status, note, created_by
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'reserved',$13,$14)
		RETURNING id
	`, r.schema), cmd.CustomerID, cmd.EmployeeID, cmd.MiniUserID, cmd.IdempotencyKey, requestHash,
		cmd.RecipientName, cmd.RecipientPhone, cmd.Province, cmd.City, cmd.District, cmd.DetailAddress,
		cmd.RecipientCompany, cmd.Note, cmd.Actor).Scan(&requestID); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	requestNo := fmt.Sprintf("DSR-%s-%06d", time.Now().Format("20060102"), requestID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_direct_ship_requests SET request_no=$2 WHERE id=$1`, r.schema), requestID, requestNo); err != nil {
		return app.MiniDirectShipRequest{}, err
	}

	requestItemIDs := make(map[string]int64, len(cmd.Items))
	for idx, item := range cmd.Items {
		key := miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)
		product := products[key]
		snapshotJSON := mustPayloadJSON(map[string]any{
			"product_id": item.ProductID, "bom_spec_id": item.BomSpecID, "bom_variant_id": item.BomVariantID,
			"bom_spec_key": product.BomSpecKey, "product_name": product.ProductName,
			"sku_code": product.SKUCode, "spec_label": product.SpecLabel, "inventory_unit": product.InventoryUnit,
			"spec_g": item.SpecG, "qty": item.Qty,
		})
		var requestItemID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_items(
				request_id,line_no,product_id,bom_spec_id,bom_variant_id,bom_spec_key,
				product_name,sku_code,spec_label,inventory_unit,spec_g,qty,snapshot
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb)
			RETURNING id
		`, r.schema), requestID, idx+1, item.ProductID, item.BomSpecID, item.BomVariantID, product.BomSpecKey,
			product.ProductName, product.SKUCode, product.SpecLabel, product.InventoryUnit, item.SpecG, item.Qty, snapshotJSON).Scan(&requestItemID); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		requestItemIDs[miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)] = requestItemID
	}

	warehouseItems := miniDirectShipWarehouseItems(allocations)
	warehouses := make([]string, 0, len(warehouseItems))
	for warehouse := range warehouseItems {
		warehouses = append(warehouses, warehouse)
	}
	sort.Strings(warehouses)
	payStatusID := customerFulfillmentStatusID(ctx, tx, r.schema, "pay_statuses", "未付款", "未收款")
	shipStatusID := customerFulfillmentStatusID(ctx, tx, r.schema, "ship_statuses", "待发货", "未发货")
	processStatusID := customerFulfillmentStatusID(ctx, tx, r.schema, "order_process_statuses", "待处理", "待生产")
	fullAddress := strings.TrimSpace(cmd.Province + cmd.City + cmd.District + cmd.DetailAddress)

	requestOrderIDs := make(map[string]int64, len(warehouses))
	orderIDs := make(map[string]int64, len(warehouses))
	orderItemIDs := make(map[string]int64)
	for index, warehouse := range warehouses {
		orderNo := fmt.Sprintf("%s-%02d", requestNo, index+1)
		var orderID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.orders(
				order_no, order_date, customer_id, pay_status_id, ship_status_id, process_status_id,
				portal_service_code, source_warehouse, receiver_name, receiver_phone,
				receiver_address, receiver_company, notes, created_at
			) VALUES($1,now()::date,$2,$3,$4,$5,'direct_ship',$6,$7,$8,$9,$10,$11,now())
			RETURNING id
		`, r.schema), orderNo, cmd.CustomerID, nullableCustomerFulfillmentID(payStatusID), nullableCustomerFulfillmentID(shipStatusID), nullableCustomerFulfillmentID(processStatusID),
			warehouse, cmd.RecipientName, cmd.RecipientPhone, fullAddress, cmd.RecipientCompany, cmd.Note).Scan(&orderID); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		var requestOrderID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_orders(request_id,order_id,warehouse_code,order_no,status)
			VALUES($1,$2,$3,$4,'reserved') RETURNING id
		`, r.schema), requestID, orderID, warehouse, orderNo).Scan(&requestOrderID); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		requestOrderIDs[warehouse] = requestOrderID
		orderIDs[warehouse] = orderID
		items := warehouseItems[warehouse]
		for lineNo, item := range items {
			key := miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)
			product := products[key]
			unit := "件"
			spec := fmt.Sprintf("%dg", item.SpecG)
			if item.BomSpecID > 0 {
				unit = product.InventoryUnit
				spec = product.SpecLabel
			}
			var orderItemID int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				INSERT INTO %s.order_items(
					order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,qty,unit,spec,unit_price,
					line_total_before_discount,discount_type,discount_value,discount_amount,line_total,product_kind
				) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,0,0,'',0,0,0,$10)
				RETURNING id
			`, r.schema), orderID, lineNo+1, item.ProductID, item.BomSpecID, item.BomVariantID,
				product.ProductName, item.Qty, unit, spec, product.ProductKind).Scan(&orderItemID); err != nil {
				return app.MiniDirectShipRequest{}, err
			}
			orderItemIDs[miniWarehouseStockKey(item.ProductID, item.BomSpecID, item.SpecG, warehouse)] = orderItemID
		}
	}

	for _, orderID := range orderIDs {
		if err := orderweight.FreezeOrder(ctx, tx, r.schema, orderID); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}

	for _, allocation := range allocations {
		requestItemID := requestItemIDs[miniStockKey(allocation.ProductID, allocation.BomSpecID, allocation.SpecG)]
		requestOrderID := requestOrderIDs[allocation.Warehouse]
		orderID := orderIDs[allocation.Warehouse]
		orderItemID := orderItemIDs[miniWarehouseStockKey(allocation.ProductID, allocation.BomSpecID, allocation.SpecG, allocation.Warehouse)]
		allocatedG, allocatedUnits := allocation.physicalAmounts()
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_allocations(
				request_id,request_item_id,request_order_id,order_id,order_item_id,
				product_id,bom_spec_id,bom_variant_id,spec_g,warehouse_code,batch_id,batch_code,
				allocated_qty,allocated_units,allocated_g,status
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'reserved')
		`, r.schema), requestID, requestItemID, requestOrderID, orderID, orderItemID,
			allocation.ProductID, allocation.BomSpecID, allocation.BomVariantID, allocation.SpecG, allocation.Warehouse,
			allocation.BatchID, allocation.BatchCode, allocation.Qty, allocatedUnits, allocatedG); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		needUnits := allocatedUnits
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.order_stock_batch_allocations(
				order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,need_units,
				batch_id,batch_code,allocated_g,allocated_units,warehouse,request_id,operator
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,$11,$12,$13,$14)
		`, r.schema), orderID, orderItemID, allocation.ProductID, allocation.BomSpecID, allocation.BomVariantID,
			allocation.SpecG, allocatedG, needUnits, allocation.BatchID, allocation.BatchCode,
			allocatedUnits, allocation.Warehouse, requestID, cmd.Actor); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}

	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_direct_ship_request", &requestID, "submit", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("reserved"), postgresinfra.AuditMeta{
		"customer_id": cmd.CustomerID, "request_no": requestNo, "item_count": len(cmd.Items),
		"package_count": len(warehouses), "warehouses": warehouses, "idempotency_key": cmd.IdempotencyKey,
	}); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	return r.GetMiniDirectShipRequest(ctx, cmd.CustomerID, requestID)
}

type miniDirectShipStockError struct {
	Shortages []app.MiniDirectShipShortage
}

func (e *miniDirectShipStockError) Error() string {
	return app.ErrMiniDirectShipStockInsufficient.Error()
}

func (e *miniDirectShipStockError) Unwrap() error {
	return app.ErrMiniDirectShipStockInsufficient
}

func miniDirectShipWarehouseItems(allocations []miniPlannedAllocation) map[string][]app.MiniDirectShipItemCommand {
	out := map[string][]app.MiniDirectShipItemCommand{}
	indexes := map[string]map[string]int{}
	for _, allocation := range allocations {
		if indexes[allocation.Warehouse] == nil {
			indexes[allocation.Warehouse] = map[string]int{}
		}
		key := miniStockKey(allocation.ProductID, allocation.BomSpecID, allocation.SpecG)
		if idx, ok := indexes[allocation.Warehouse][key]; ok {
			out[allocation.Warehouse][idx].Qty += allocation.Qty
			continue
		}
		indexes[allocation.Warehouse][key] = len(out[allocation.Warehouse])
		out[allocation.Warehouse] = append(out[allocation.Warehouse], app.MiniDirectShipItemCommand{
			ProductID: allocation.ProductID, BomSpecID: allocation.BomSpecID, BomVariantID: allocation.BomVariantID,
			SpecG: allocation.SpecG, Qty: allocation.Qty,
		})
	}
	return out
}

func (r *Repository) loadMiniDirectShipProductSnapshots(ctx context.Context, q miniDirectShipQuerier, items []app.MiniDirectShipItemCommand) (map[string]miniDirectShipProductSnapshot, error) {
	ids := make([]int64, 0, len(items))
	seen := map[int64]bool{}
	for _, item := range items {
		if !seen[item.ProductID] {
			seen[item.ProductID] = true
			ids = append(ids, item.ProductID)
		}
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT id, COALESCE(NULLIF(sku_name,''),NULLIF(name,''),''), COALESCE(sku_code,''),
		       COALESCE(NULLIF(spec_label,''), CASE WHEN net_content_qty>0 THEN trim(to_char(net_content_qty,'FM999999990.###')) || net_content_unit ELSE '' END, ''),
		       COALESCE(product_kind,''),COALESCE(is_processing_product,false)
		FROM %s.products WHERE id=ANY($1::bigint[]) AND active=true
	`, r.schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	base := make(map[int64]miniDirectShipProductSnapshot, len(ids))
	for rows.Next() {
		var row miniDirectShipProductSnapshot
		if err := rows.Scan(&row.ProductID, &row.ProductName, &row.SKUCode, &row.SpecLabel, &row.ProductKind, &row.IsProcessingProduct); err != nil {
			return nil, err
		}
		base[row.ProductID] = row
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if base[id].ProductID <= 0 {
			return nil, fmt.Errorf("product %d unavailable", id)
		}
	}
	out := make(map[string]miniDirectShipProductSnapshot, len(items))
	for _, item := range items {
		row := base[item.ProductID]
		row.BomSpecID = item.BomSpecID
		row.BomVariantID = item.BomVariantID
		if item.BomSpecID > 0 {
			row.BomSpecKey = item.BomSpecKey
			row.ProductName = item.ProductName
			row.SKUCode = item.SKUCode
			row.SpecLabel = item.SpecLabel
			row.InventoryUnit = item.InventoryUnit
		}
		out[miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)] = row
	}
	return out, nil
}

func (r *Repository) ListMiniDirectShipRequests(ctx context.Context, query app.MiniDirectShipListQuery) (app.MiniDirectShipListResult, error) {
	page := query.Page
	if page <= 0 {
		page = 1
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	where := []string{"r.customer_id=$1"}
	args := []any{query.CustomerID}
	for _, keyword := range strings.Fields(strings.TrimSpace(query.Q)) {
		args = append(args, "%"+strings.ToLower(keyword)+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		where = append(where, fmt.Sprintf(`(
			LOWER(COALESCE(r.recipient_company,'')) LIKE %[1]s
			OR LOWER(COALESCE(r.recipient_name,'')) LIKE %[1]s
			OR LOWER(COALESCE(r.recipient_phone,'')) LIKE %[1]s
			OR LOWER(CONCAT_WS('',r.province,r.city,r.district,r.detail_address)) LIKE %[1]s
			OR LOWER(COALESCE(c.name,'')) LIKE %[1]s
		)`, placeholder))
	}
	shipmentWhere := make([]string, 0, 2)
	if value := strings.TrimSpace(query.ShippedFrom); value != "" {
		from, err := miniDirectShipShanghaiDate(value)
		if err != nil {
			return app.MiniDirectShipListResult{}, fmt.Errorf("shipped_from invalid")
		}
		args = append(args, from)
		shipmentWhere = append(shipmentWhere, fmt.Sprintf("effective.shipped_at >= $%d", len(args)))
	}
	if value := strings.TrimSpace(query.ShippedTo); value != "" {
		to, err := miniDirectShipShanghaiDate(value)
		if err != nil {
			return app.MiniDirectShipListResult{}, fmt.Errorf("shipped_to invalid")
		}
		args = append(args, to.AddDate(0, 0, 1))
		shipmentWhere = append(shipmentWhere, fmt.Sprintf("effective.shipped_at < $%d", len(args)))
	}
	if len(shipmentWhere) > 0 {
		effectiveShipmentTime := miniDirectShipEffectiveShipmentTimeSQL(
			r.schema,
			"ro.order_id",
			relationExists(ctx, r.pool, fmt.Sprintf("%s.order_shipment_orders", r.schema)),
			relationExists(ctx, r.pool, fmt.Sprintf("%s.order_shipping_trackings", r.schema)),
		)
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM %s.customer_direct_ship_request_orders ro
			CROSS JOIN LATERAL (SELECT %s AS shipped_at) effective
			WHERE ro.request_id=r.id AND effective.shipped_at IS NOT NULL AND %s
		)`, r.schema, effectiveShipmentTime, strings.Join(shipmentWhere, " AND ")))
	}
	fromClause := fmt.Sprintf(`
		FROM %s.customer_direct_ship_requests r
		LEFT JOIN %s.customers c ON c.id=r.customer_id
		WHERE %s
	`, r.schema, r.schema, strings.Join(where, " AND "))
	var total64 int64
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) "+fromClause, args...).Scan(&total64); err != nil {
		return app.MiniDirectShipListResult{}, err
	}
	total := int(total64)
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
		if page > totalPages {
			page = totalPages
		}
	} else {
		page = 1
	}
	offset := (page - 1) * limit
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.id %s
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $%d OFFSET $%d
	`, fromClause, len(args)+1, len(args)+2), listArgs...)
	if err != nil {
		return app.MiniDirectShipListResult{}, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return app.MiniDirectShipListResult{}, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return app.MiniDirectShipListResult{}, err
	}
	rows.Close()
	out := make([]app.MiniDirectShipRequest, 0, len(ids))
	for _, id := range ids {
		row, err := r.loadMiniDirectShipRequest(ctx, r.pool, query.CustomerID, id)
		if err != nil {
			return app.MiniDirectShipListResult{}, err
		}
		out = append(out, row)
	}
	return app.MiniDirectShipListResult{
		Rows: out, Total: total, Page: page, Limit: limit, TotalPages: totalPages, HasNext: page < totalPages,
	}, nil
}

func miniDirectShipShanghaiDate(value string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(value), time.FixedZone("Asia/Shanghai", 8*60*60))
}

func miniDirectShipEffectiveShipmentTimeSQL(schema, orderIDExpression string, hasShipmentOrders, hasTrackings bool) string {
	shipmentTime := "NULL::timestamptz"
	if hasShipmentOrders {
		shipmentTime = fmt.Sprintf(`(
			SELECT MAX(effective_so.shipped_at)
			FROM %s.order_shipment_orders effective_so
			WHERE effective_so.order_id=%s
		)`, schema, orderIDExpression)
	}
	trackingTime := "NULL::timestamptz"
	if hasTrackings {
		trackingTime = fmt.Sprintf(`(
			SELECT MIN(effective_tracking.created_at)
			FROM %s.order_shipping_trackings effective_tracking
			WHERE effective_tracking.order_id=%s
		)`, schema, orderIDExpression)
	}
	if hasShipmentOrders && hasTrackings {
		return fmt.Sprintf("COALESCE(%s,%s)", shipmentTime, trackingTime)
	}
	if hasShipmentOrders {
		return shipmentTime
	}
	return trackingTime
}

func (r *Repository) GetMiniDirectShipRequest(ctx context.Context, customerID, requestID int64) (app.MiniDirectShipRequest, error) {
	return r.loadMiniDirectShipRequest(ctx, r.pool, customerID, requestID)
}

func (r *Repository) loadMiniDirectShipRequest(ctx context.Context, q miniDirectShipQuerier, customerID, requestID int64) (app.MiniDirectShipRequest, error) {
	var out app.MiniDirectShipRequest
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT id, request_no, status, recipient_name, recipient_phone, province, city, district,
		       detail_address, recipient_company, to_char(created_at,'YYYY-MM-DD HH24:MI:SS'), note, fulfillment_mode
		FROM %s.customer_direct_ship_requests
		WHERE id=$1 AND customer_id=$2
	`, r.schema), requestID, customerID).Scan(&out.ID, &out.RequestNo, &out.Status, &out.RecipientName, &out.RecipientPhone,
		&out.Province, &out.City, &out.District, &out.DetailAddress, &out.RecipientCompany, &out.CreatedAt, &out.Note, &out.FulfillmentMode)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.MiniDirectShipRequest{}, app.ErrMiniDirectShipRequestNotFound
	}
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	retainedUnion := ""
	if relationExists(ctx, q, r.schema+".customer_stock_supply_reservations") {
		retainedUnion = fmt.Sprintf(" UNION ALL SELECT reserved_qty,converted_qty,0,request_item_id,status FROM %s.customer_stock_supply_reservations", r.schema)
	}
	itemRows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT i.product_id,i.bom_spec_id,i.bom_variant_id,i.bom_spec_key,i.product_name,i.sku_code,
		       i.spec_label,i.inventory_unit,i.spec_g,i.qty,
		       COALESCE(i.snapshot->>'sales_unit',''),
		       COALESCE((i.snapshot->>'unit_price')::numeric,0)::float8,
		       COALESCE((i.snapshot->>'line_amount')::numeric,0)::float8,
		       COALESCE(stock.qty,0)::bigint,COALESCE(output.reserved_qty,0)::bigint,
		       COALESCE(output.converted_qty,0)::bigint,COALESCE(output.shortfall_qty,0)::bigint
		FROM %s.customer_direct_ship_request_items i
		LEFT JOIN LATERAL (
			SELECT SUM(a.allocated_qty)::bigint AS qty
			FROM %s.customer_direct_ship_request_allocations a
			WHERE a.request_item_id=i.id AND a.status='reserved'
		) stock ON true
		LEFT JOIN LATERAL (
			SELECT SUM(r.reserved_qty)::bigint AS reserved_qty,SUM(r.converted_qty)::bigint AS converted_qty,
			       SUM(r.shortfall_qty)::bigint AS shortfall_qty
			FROM (SELECT reserved_qty,converted_qty,shortfall_qty,request_item_id,status FROM %s.customer_processing_output_reservations
 %s) r
 WHERE r.request_item_id=i.id AND r.status<>'released'
 ) output ON true
		WHERE i.request_id=$1 AND i.qty>0 ORDER BY i.line_no,i.id
	`, r.schema, r.schema, r.schema, retainedUnion), requestID)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	out.Items = make([]app.MiniDirectShipItemCommand, 0)
	for itemRows.Next() {
		var item app.MiniDirectShipItemCommand
		if err := itemRows.Scan(&item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.BomSpecKey,
			&item.ProductName, &item.SKUCode, &item.SpecLabel, &item.InventoryUnit, &item.SpecG, &item.Qty,
			&item.SalesUnit, &item.UnitPrice, &item.LineAmount, &item.StockReservedQty, &item.ProductionReservedQty,
			&item.ProductionConvertedQty, &item.ProductionShortfallQty); err != nil {
			itemRows.Close()
			return app.MiniDirectShipRequest{}, err
		}
		out.Items = append(out.Items, item)
	}
	if err := itemRows.Err(); err != nil {
		itemRows.Close()
		return app.MiniDirectShipRequest{}, err
	}
	itemRows.Close()
	for idx := range out.Items {
		if err := loadMiniRequestItemWeights(ctx, q, r.schema, requestID, &out.Items[idx]); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
	}

	out.Packages, err = r.loadOrderPackages(ctx, q, customerID, requestID, 0)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if len(out.Packages) > 0 {
		out.OrderID = out.Packages[0].OrderID
		out.OrderNo = out.Packages[0].OrderNo
		if err := q.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(o.grand_total),0)::float8
			FROM %s.orders o
			JOIN %s.customer_direct_ship_request_orders ro ON ro.order_id=o.id
			WHERE ro.request_id=$1
		`, r.schema, r.schema), requestID).Scan(&out.TotalAmount); err != nil {
			return app.MiniDirectShipRequest{}, err
		}
		tableRows, tableErr := q.Query(ctx, fmt.Sprintf(`
			SELECT DISTINCT p.id,
			       COALESCE(p.config_json->'publication_batch'->>'table_key',''),
			       COALESCE(NULLIF(p.config_json->'publication_batch'->>'table_name',''),p.version_no),
			       p.version_no,p.list_type
			FROM %s.customer_direct_ship_request_orders ro
			JOIN %s.order_items oi ON oi.order_id=ro.order_id
			JOIN %s.bean_list_publications p ON p.id=oi.bean_list_publication_id
			WHERE ro.request_id=$1
			ORDER BY p.id
		`, r.schema, r.schema, r.schema), requestID)
		if tableErr != nil {
			return app.MiniDirectShipRequest{}, tableErr
		}
		out.PriceTables = make([]app.MiniDirectShipPriceTable, 0)
		for tableRows.Next() {
			var table app.MiniDirectShipPriceTable
			if err := tableRows.Scan(&table.ID, &table.TableKey, &table.TableName, &table.VersionNo, &table.ListType); err != nil {
				tableRows.Close()
				return app.MiniDirectShipRequest{}, err
			}
			out.PriceTables = append(out.PriceTables, table)
		}
		if err := tableRows.Err(); err != nil {
			tableRows.Close()
			return app.MiniDirectShipRequest{}, err
		}
		tableRows.Close()
	}
	if out.Status != "cancelled" && out.Status != "partially_shipped" && len(out.Packages) > 0 {
		shipped := 0
		delivered := 0
		for _, pkg := range out.Packages {
			if pkg.Status == "delivered" {
				delivered++
				shipped++
			} else if pkg.Status == "shipped" {
				shipped++
			}
		}
		if delivered == len(out.Packages) {
			out.Status = "delivered"
		} else if shipped == len(out.Packages) {
			out.Status = "shipped"
		} else if shipped > 0 {
			out.Status = "partially_shipped"
		}
	}
	views, e := freightpg.NewRepository(r.pool, r.schema).OrderViews(ctx, q, []int64{out.OrderID})
	if e != nil {
		return out, e
	}
	out.Freight = views[out.OrderID]
	return out, nil
}

func (r *Repository) CustomerOrderPackages(ctx context.Context, customerID, orderID int64) ([]app.MiniDirectShipPackage, error) {
	var requestID int64
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(ro.request_id,0) FROM %[1]s.orders o
		LEFT JOIN %[1]s.customer_direct_ship_request_orders ro ON ro.order_id=o.id
		WHERE o.customer_id=$1 AND o.id=$2`, r.schema), customerID, orderID).Scan(&requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, app.ErrMiniDirectShipRequestNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.loadOrderPackages(ctx, r.pool, customerID, requestID, orderID)
}

func (r *Repository) loadOrderPackages(ctx context.Context, q miniDirectShipQuerier, customerID, requestID, orderID int64) ([]app.MiniDirectShipPackage, error) {
	effectiveShipmentTime := miniDirectShipEffectiveShipmentTimeSQL(
		r.schema,
		"o.id",
		relationExists(ctx, q, fmt.Sprintf("%s.order_shipment_orders", r.schema)),
		relationExists(ctx, q, fmt.Sprintf("%s.order_shipping_trackings", r.schema)),
	)
	shipmentJoin := fmt.Sprintf("LEFT JOIN LATERAL (SELECT %s AS shipped_at) shipment ON true", effectiveShipmentTime)
	hasParcels := relationExists(ctx, q, r.schema+".customer_processing_parcels")
	carrierExpr := "COALESCE(o.ship_method,'')"
	if hasParcels {
		carrierExpr = fmt.Sprintf(`COALESCE((SELECT NULLIF(to_jsonb(p)->>'carrier_name','') FROM %s.customer_processing_parcels p WHERE p.order_id=o.id AND p.customer_id=o.customer_id AND p.tracking_no=tracking.tracking_no),o.ship_method,'')`, r.schema)
	}
	packageRows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT CASE WHEN tracking.id IS NULL THEN COALESCE(ro.id,o.id) ELSE -tracking.id END,
		       o.id,COALESCE(ro.order_no,o.order_no,''),COALESCE(ro.warehouse_code,''),COALESCE(ro.status,''),
		       COALESCE(ops.name,''),COALESCE(ss.name,''),
		       %s,
		       COALESCE(NULLIF(tracking.tracking_no,''),NULLIF(o.ship_tracking_no,''),''),
		       COALESCE(to_char(COALESCE(tracking.created_at,shipment.shipped_at) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'')
		FROM %s.orders o
		LEFT JOIN %s.customer_direct_ship_request_orders ro ON o.id=ro.order_id
		LEFT JOIN %s.order_process_statuses ops ON ops.id=o.process_status_id
		LEFT JOIN %s.ship_statuses ss ON ss.id=o.ship_status_id
		LEFT JOIN %s.order_shipping_trackings tracking ON tracking.order_id=o.id
		%s
		WHERE o.customer_id=$2 AND ($1::bigint=0 OR ro.request_id=$1) AND ($3::bigint=0 OR o.id=$3)
		  AND (ro.id IS NOT NULL OR tracking.id IS NOT NULL OR NULLIF(o.ship_tracking_no,'') IS NOT NULL)
		ORDER BY ro.id,tracking.id
	`, carrierExpr, r.schema, r.schema, r.schema, r.schema, r.schema, shipmentJoin), requestID, customerID, orderID)
	if err != nil {
		return nil, err
	}
	packages := make([]app.MiniDirectShipPackage, 0)
	for packageRows.Next() {
		var pkg app.MiniDirectShipPackage
		if err := packageRows.Scan(&pkg.ID, &pkg.OrderID, &pkg.OrderNo, &pkg.Warehouse, &pkg.Status, &pkg.ProcessStatus, &pkg.ShipStatus, &pkg.CarrierName, &pkg.TrackingNo, &pkg.ShippedAt); err != nil {
			packageRows.Close()
			return nil, err
		}
		if pkg.Status != "cancelled" && (pkg.ShippedAt != "" || pkg.TrackingNo != "") {
			pkg.Status = "shipped"
		}
		packages = append(packages, pkg)
	}
	if err := packageRows.Err(); err != nil {
		packageRows.Close()
		return nil, err
	}
	packageRows.Close()
	progressIDs := []int64{}
	for _, pkg := range packages {
		progressIDs = append(progressIDs, pkg.OrderID)
	}
	progress, err := progresspg.Load(ctx, q, r.schema, progressIDs)
	if err != nil {
		return nil, err
	}
	for i := range packages {
		packages[i].FulfillmentProgress = progress[packages[i].OrderID]
	}
	orderCounts := map[int64]int{}
	for _, p := range packages {
		orderCounts[p.OrderID]++
	}

	hasDeductions := relationExists(ctx, q, r.schema+".order_stock_deductions") && relationExists(ctx, q, r.schema+".order_shipment_orders")
	for idx := range packages {
		p := &packages[idx]
		if p.Status == "shipped" || p.Status == "delivered" {
			p.ShippedItems, err = r.parcelActuals(ctx, q, customerID, *p, orderCounts[p.OrderID] == 1, hasParcels, hasDeductions)
		} else {
			p.Items, err = r.loadMiniDirectShipPackageItems(ctx, q, requestID, p.OrderID)
		}
		if err != nil {
			return nil, err
		}
		packages[idx].Events, err = r.loadMiniDirectShipTrackingEvents(ctx, q, packages[idx], orderCounts[p.OrderID] == 1)
		if err != nil {
			return nil, err
		}
		for _, event := range packages[idx].Events {
			status := strings.ToLower(strings.TrimSpace(event.Status))
			if strings.Contains(status, "delivered") || strings.Contains(status, "signed") || strings.Contains(event.Status, "签收") || strings.Contains(event.Status, "妥投") {
				packages[idx].DeliveredAt = event.Time
				packages[idx].Status = "delivered"
			}
		}
	}
	return packages, nil
}

func (r *Repository) loadMiniDirectShipPackageItems(ctx context.Context, q miniDirectShipQuerier, requestID, orderID int64) ([]app.MiniDirectShipItemCommand, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT a.product_id,a.bom_spec_id,MAX(a.bom_variant_id),MAX(i.bom_spec_key),
		       MAX(i.product_name),MAX(i.sku_code),MAX(i.spec_label),MAX(i.inventory_unit),
		       a.spec_g,SUM(a.allocated_qty)::bigint
		FROM %s.customer_direct_ship_request_allocations a
		JOIN %s.customer_direct_ship_request_items i ON i.id=a.request_item_id
		WHERE a.request_id=$1 AND a.order_id=$2
		GROUP BY a.product_id,a.bom_spec_id,a.spec_g ORDER BY a.product_id,a.bom_spec_id,a.spec_g
	`, r.schema, r.schema), requestID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.MiniDirectShipItemCommand, 0)
	for rows.Next() {
		var item app.MiniDirectShipItemCommand
		if err := rows.Scan(&item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.BomSpecKey,
			&item.ProductName, &item.SKUCode, &item.SpecLabel, &item.InventoryUnit, &item.SpecG, &item.Qty); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	fallback, err := q.Query(ctx, fmt.Sprintf(`
		SELECT product_id,bom_spec_id,bom_variant_id,bom_spec_key,product_name,sku_code,
		       spec_label,inventory_unit,spec_g,qty,
		       COALESCE(snapshot->>'sales_unit',''),
		       COALESCE((snapshot->>'unit_price')::numeric,0)::float8,
		       COALESCE((snapshot->>'line_amount')::numeric,0)::float8
		FROM %s.customer_direct_ship_request_items
		WHERE request_id=$1 ORDER BY line_no,id
	`, r.schema), requestID)
	if err != nil {
		return nil, err
	}
	defer fallback.Close()
	for fallback.Next() {
		var item app.MiniDirectShipItemCommand
		if err := fallback.Scan(&item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.BomSpecKey,
			&item.ProductName, &item.SKUCode, &item.SpecLabel, &item.InventoryUnit, &item.SpecG, &item.Qty,
			&item.SalesUnit, &item.UnitPrice, &item.LineAmount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, fallback.Err()
}

func (r *Repository) loadMiniDirectShipTrackingEvents(ctx context.Context, q miniDirectShipQuerier, pkg app.MiniDirectShipPackage, onlyPackage bool) ([]app.MiniDirectShipTrackingEvent, error) {
	out := make([]app.MiniDirectShipTrackingEvent, 0)
	if relationExists(ctx, q, fmt.Sprintf("%s.order_shipping_tracking_events", r.schema)) {
		rows, err := q.Query(ctx, fmt.Sprintf(`
				SELECT to_char(event_time AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),status,description,location
			FROM %s.order_shipping_tracking_events
			WHERE order_id=$1 AND (tracking_no=$2 OR ($3 AND tracking_no='')) ORDER BY event_time,id
		`, r.schema), pkg.OrderID, pkg.TrackingNo, onlyPackage)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var event app.MiniDirectShipTrackingEvent
			if err := rows.Scan(&event.Time, &event.Status, &event.Description, &event.Location); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, event)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	if len(out) == 0 && pkg.ShippedAt != "" {
		out = append(out, app.MiniDirectShipTrackingEvent{
			Time: pkg.ShippedAt, Status: "shipped", Description: "包裹已从仓库发出", Location: pkg.Warehouse,
		})
	}
	return out, nil
}

// Legacy callers cannot choose the required production, fee and money
// dispositions. Keep completed cancellation replays readable, but route new
// cancellations through the explicitly previewed order-resolution workflow.
func (r *Repository) CancelMiniDirectShipRequest(ctx context.Context, customerID, requestID int64, actor string) (app.MiniDirectShipRequest, error) {
	request, err := r.GetMiniDirectShipRequest(ctx, customerID, requestID)
	if err != nil {
		return app.MiniDirectShipRequest{}, err
	}
	if request.Status == "cancelled" {
		return request, nil
	}
	if !miniDirectShipCancellationAllowed(request.Status) {
		return app.MiniDirectShipRequest{}, app.ErrMiniDirectShipCannotCancel
	}
	return app.MiniDirectShipRequest{}, fmt.Errorf("请由有权限的人员在 ERP 的“订单处理”中选择取消原因、包裹、费用和资金处置后提交；本次未取消")
}

func miniDirectShipCancellationAllowed(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending", "reserved", "submitted":
		return true
	default:
		return false
	}
}

func (r *Repository) ListCustomerCentralInventory(ctx context.Context, customerID int64) ([]app.CustomerInventorySummary, error) {
	return r.listCustomerCentralInventory(ctx, customerID, "")
}
func (r *Repository) listCustomerCentralInventory(ctx context.Context, customerID int64, warehouse string) ([]app.CustomerInventorySummary, error) {
	return r.listCustomerCentralInventoryScoped(ctx, customerID, warehouse, nil)
}
func (r *Repository) listCustomerCentralInventoryScoped(ctx context.Context, customerID int64, warehouse string, allowed map[string]bool) ([]app.CustomerInventorySummary, error) {
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, r.pool, customerID, false, allowed)
	if err != nil {
		return nil, err
	}
	availableByWarehouse := map[string]int64{}
	for _, candidate := range snapshot.Candidates {
		if warehouse != "" && candidate.Warehouse != warehouse {
			continue
		}
		availableByWarehouse[miniWarehouseStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG, candidate.Warehouse)] += candidate.AvailableQty
	}
	type state struct {
		row        app.CustomerInventorySummary
		warehouses map[string]bool
	}
	states := make([]*state, 0)
	byKey := map[string]*state{}
	for _, inventory := range snapshot.Inventory {
		if warehouse != "" && inventory.Warehouse != warehouse {
			continue
		}
		key := miniStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG)
		current := byKey[key]
		if current == nil {
			current = &state{row: app.CustomerInventorySummary{
				ProductID: inventory.ProductID, BomSpecID: inventory.BomSpecID, BomVariantID: inventory.BomVariantID,
				BomSpecKey: inventory.BomSpecKey, BomSpecName: inventory.BomSpecName,
				InventoryUnit: inventory.InventoryUnit, IsDefaultSpec: inventory.IsDefaultSpec,
				ProductName: inventory.ProductName, ParentProductID: inventory.ParentProductID,
				SKUCode: inventory.SKUCode, SpecG: inventory.SpecG,
				Warehouses: []string{},
			}, warehouses: map[string]bool{}}
			byKey[key] = current
			states = append(states, current)
		}
		current.row.TotalQty += inventory.TotalQty
		current.row.ReservedQty += inventory.ReservedQty
		current.row.AvailableQty += availableByWarehouse[miniWarehouseStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG, inventory.Warehouse)]
		if !current.warehouses[inventory.WarehouseName] {
			current.warehouses[inventory.WarehouseName] = true
			current.row.Warehouses = append(current.row.Warehouses, inventory.WarehouseName)
		}
	}
	for _, current := range states {
		current.row.PhysicalAvailableQty = current.row.AvailableQty
	}
	supplies, e := customerstock.ListSupply(ctx, r.pool, r.schema, customerID, warehouse, false)
	if e != nil {
		return nil, e
	}
	for _, supply := range supplies {
		if allowed != nil && !allowed[supply.Warehouse] {
			continue
		}
		key := miniStockKey(supply.ProductID, supply.BomSpecID, supply.SpecG)
		current := byKey[key]
		if current == nil {
			current = &state{row: app.CustomerInventorySummary{ProductID: supply.ProductID, BomSpecID: supply.BomSpecID, BomVariantID: supply.BomVariantID, SpecG: supply.SpecG, ProductName: supply.ProductName, BomSpecName: supply.BomSpecName, BomSpecKey: supply.BomSpecKey, InventoryUnit: supply.InventoryUnit, SKUCode: supply.SKUCode, Warehouses: []string{}}, warehouses: map[string]bool{}}
			byKey[key] = current
			states = append(states, current)
		}
		current.row.PendingInboundQty += supply.PendingQty
		current.row.PendingReservedQty += supply.ReservedQty
		current.row.TotalQty += supply.PendingQty
		current.row.ReservedQty += supply.ReservedQty
		current.row.AvailableQty += supply.AvailableQty
		if !current.warehouses[supply.Warehouse] {
			current.row.Warehouses = append(current.row.Warehouses, supply.Warehouse)
			current.warehouses[supply.Warehouse] = true
		}
	}
	processing, err := r.loadMiniProcessingOutputCandidates(ctx, r.pool, customerID, false)
	if err != nil {
		return nil, err
	}
	for _, candidate := range processing {
		if candidate.AvailableQty <= 0 || candidate.Warehouse == "" || (warehouse != "" && candidate.Warehouse != warehouse) || (allowed != nil && !allowed[candidate.Warehouse]) {
			continue
		}
		key := miniStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG)
		current := byKey[key]
		if current == nil {
			current = &state{row: app.CustomerInventorySummary{ProductID: candidate.ProductID, BomSpecID: candidate.BomSpecID, BomVariantID: candidate.BomVariantID, ProductName: candidate.ProductName, BomSpecName: candidate.SpecName, BomSpecKey: candidate.SpecKey, InventoryUnit: candidate.Unit, SpecG: candidate.SpecG, Warehouses: []string{}}, warehouses: map[string]bool{}}
			byKey[key] = current
			states = append(states, current)
		}
		current.row.AvailableQty += candidate.AvailableQty
		current.row.PendingInboundQty += candidate.AvailableQty
	}
	out := make([]app.CustomerInventorySummary, 0, len(states))
	for _, current := range states {
		sort.Strings(current.row.Warehouses)
		out = append(out, current.row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ProductName != out[j].ProductName {
			return out[i].ProductName < out[j].ProductName
		}
		if out[i].BomSpecID != out[j].BomSpecID {
			return out[i].BomSpecID < out[j].BomSpecID
		}
		return out[i].SpecG < out[j].SpecG
	})
	return out, nil
}

func (r *Repository) ListCustomerCentralInventoryBatches(ctx context.Context, query app.CustomerInventoryBatchQuery) ([]app.CustomerInventoryBatch, error) {
	var allowed map[string]bool
	if query.BoundVirtualOnly {
		scope, err := r.CustomerAssetInventoryScope(ctx, query.CustomerID)
		if err != nil {
			return nil, err
		}
		if !customerInventoryScopeAllowsType(scope, "finished_product") {
			return []app.CustomerInventoryBatch{}, nil
		}
		allowed = customerInventoryWarehouseSet(customerInventoryWarehouseCodes(scope))
	}
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, r.pool, query.CustomerID, false, allowed)
	if err != nil {
		return nil, err
	}
	availableByBatch := map[int64]int64{}
	availableLegacy := map[string]int64{}
	for _, candidate := range snapshot.Candidates {
		if !miniCustomerInventoryIdentityMatches(query, candidate.ProductID, candidate.BomSpecID, candidate.SpecG) {
			continue
		}
		if candidate.BatchID > 0 {
			if candidate.BulkGrams > 0 {
				availableByBatch[candidate.BatchID] += candidate.AvailableG / candidate.BulkGrams
			} else {
				availableByBatch[candidate.BatchID] += candidate.AvailableQty
			}
		} else {
			availableLegacy[miniWarehouseStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG, candidate.Warehouse)] += candidate.AvailableQty
		}
	}
	productionDates := map[int64]string{}
	type batchTrace struct {
		ProcessingRequestID int64
		ProcessingRequestNo string
		WorkOrderID         int64
		WorkOrderNo         string
		StockEntryID        int64
		StockEntryNo        string
	}
	stockEntryTrace := map[int64]batchTrace{}
	productionRunTrace := map[int64]batchTrace{}
	relatedOrdersByBatch := map[int64][]app.CustomerInventoryRelatedOrder{}
	stockEntryIDs := make([]int64, 0)
	productionRunIDs := make([]int64, 0)
	batchIDs := make([]int64, 0)
	for _, batch := range snapshot.Batches {
		if !miniCustomerInventoryIdentityMatches(query, batch.ProductID, batch.BomSpecID, batch.SpecG) {
			continue
		}
		if batch.BatchID > 0 {
			batchIDs = append(batchIDs, batch.BatchID)
		}
		switch batch.SourceDocType {
		case "stock_entry":
			stockEntryIDs = append(stockEntryIDs, batch.SourceDocID)
		case "production_run":
			productionRunIDs = append(productionRunIDs, batch.SourceDocID)
		}
	}
	if len(stockEntryIDs) > 0 {
		rows, queryErr := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT se.id,se.entry_no,COALESCE(wo.id,0),COALESCE(wo.work_order_no,''),COALESCE(pr.id,0),COALESCE(pr.request_no,'')
			FROM %s.stock_entries se
			LEFT JOIN %s.work_orders wo ON wo.id=se.work_order_id
			LEFT JOIN %s.processing_job_request_items pri ON pri.id=wo.processing_request_item_id
			LEFT JOIN %s.processing_job_requests pr ON pr.id=pri.request_id
			WHERE se.id=ANY($1::bigint[])
		`, r.schema, r.schema, r.schema, r.schema), stockEntryIDs)
		if queryErr != nil {
			return nil, queryErr
		}
		for rows.Next() {
			var sourceID int64
			var trace batchTrace
			if scanErr := rows.Scan(&sourceID, &trace.StockEntryNo, &trace.WorkOrderID, &trace.WorkOrderNo, &trace.ProcessingRequestID, &trace.ProcessingRequestNo); scanErr != nil {
				rows.Close()
				return nil, scanErr
			}
			trace.StockEntryID = sourceID
			stockEntryTrace[sourceID] = trace
		}
		if queryErr = rows.Err(); queryErr != nil {
			rows.Close()
			return nil, queryErr
		}
		rows.Close()
	}
	if len(productionRunIDs) > 0 {
		rows, queryErr := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT run.id,COALESCE(wo.id,0),COALESCE(wo.work_order_no,''),COALESCE(pr.id,0),COALESCE(pr.request_no,'')
			FROM %s.produce_running_items run
			LEFT JOIN %s.work_orders wo ON wo.running_item_id=run.id
			LEFT JOIN %s.processing_job_request_items pri ON pri.id=wo.processing_request_item_id
			LEFT JOIN %s.processing_job_requests pr ON pr.id=pri.request_id
			WHERE run.id=ANY($1::bigint[])
		`, r.schema, r.schema, r.schema, r.schema), productionRunIDs)
		if queryErr != nil {
			return nil, queryErr
		}
		for rows.Next() {
			var sourceID int64
			var trace batchTrace
			if scanErr := rows.Scan(&sourceID, &trace.WorkOrderID, &trace.WorkOrderNo, &trace.ProcessingRequestID, &trace.ProcessingRequestNo); scanErr != nil {
				rows.Close()
				return nil, scanErr
			}
			productionRunTrace[sourceID] = trace
		}
		if queryErr = rows.Err(); queryErr != nil {
			rows.Close()
			return nil, queryErr
		}
		rows.Close()
	}
	if len(batchIDs) > 0 && relationExists(ctx, r.pool, fmt.Sprintf("%s.order_stock_batch_allocations", r.schema)) {
		deductionPredicate := "COALESCE(o.is_void,false)=false"
		if relationExists(ctx, r.pool, fmt.Sprintf("%s.order_stock_deductions", r.schema)) {
			deductionPredicate += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM %s.order_stock_deductions d WHERE d.order_id=a.order_id)", r.schema)
		}
		rows, queryErr := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT a.batch_id,a.order_id,COALESCE(o.order_no,''),
			       SUM(CASE WHEN COALESCE(a.bom_spec_id,0)>0 THEN COALESCE(a.allocated_units,0)
			                WHEN a.spec_g>0 THEN COALESCE(a.allocated_g,0)/a.spec_g ELSE 0 END)::bigint,
			       COALESCE(NULLIF(ss.name,''),NULLIF(ops.name,''),'待发货')
			FROM %s.order_stock_batch_allocations a
			JOIN %s.orders o ON o.id=a.order_id AND o.customer_id=$2
			LEFT JOIN %s.ship_statuses ss ON ss.id=o.ship_status_id
			LEFT JOIN %s.order_process_statuses ops ON ops.id=o.process_status_id
			WHERE a.batch_id=ANY($1::bigint[]) AND %s
			GROUP BY a.batch_id,a.order_id,o.order_no,ss.name,ops.name
			HAVING SUM(CASE WHEN COALESCE(a.bom_spec_id,0)>0 THEN COALESCE(a.allocated_units,0)
			                WHEN a.spec_g>0 THEN COALESCE(a.allocated_g,0)/a.spec_g ELSE 0 END)>0
			ORDER BY MIN(a.created_at),a.order_id
		`, r.schema, r.schema, r.schema, r.schema, deductionPredicate), batchIDs, query.CustomerID)
		if queryErr != nil {
			return nil, queryErr
		}
		for rows.Next() {
			var batchID int64
			var order app.CustomerInventoryRelatedOrder
			if scanErr := rows.Scan(&batchID, &order.OrderID, &order.OrderNo, &order.ReservedQty, &order.Status); scanErr != nil {
				rows.Close()
				return nil, scanErr
			}
			relatedOrdersByBatch[batchID] = append(relatedOrdersByBatch[batchID], order)
		}
		if queryErr = rows.Err(); queryErr != nil {
			rows.Close()
			return nil, queryErr
		}
		rows.Close()
	}
	if relationExists(ctx, r.pool, fmt.Sprintf("%s.produce_running_items", r.schema)) {
		ids := make([]int64, 0)
		for _, batch := range snapshot.Batches {
			if miniCustomerInventoryIdentityMatches(query, batch.ProductID, batch.BomSpecID, batch.SpecG) && batch.SourceDocType == "production_run" && batch.SourceDocID > 0 {
				ids = append(ids, batch.SourceDocID)
			}
		}
		if len(ids) > 0 {
			rows, err := r.pool.Query(ctx, fmt.Sprintf(`
				SELECT id,COALESCE(to_char(finished_at,'YYYY-MM-DD'),'') FROM %s.produce_running_items WHERE id=ANY($1::bigint[])
			`, r.schema), ids)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var id int64
				var date string
				if err := rows.Scan(&id, &date); err != nil {
					rows.Close()
					return nil, err
				}
				productionDates[id] = date
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
	}
	out := make([]app.CustomerInventoryBatch, 0)
	for _, batch := range snapshot.Batches {
		if !miniCustomerInventoryIdentityMatches(query, batch.ProductID, batch.BomSpecID, batch.SpecG) || batch.PhysicalQty <= 0 {
			continue
		}
		inboundAt := ""
		if batch.InboundAt != nil {
			inboundAt = batch.InboundAt.Format("2006-01-02 15:04:05")
		}
		productionDate := ""
		if batch.SourceDocType == "production_run" {
			productionDate = productionDates[batch.SourceDocID]
		}
		trace := stockEntryTrace[batch.SourceDocID]
		if batch.SourceDocType == "production_run" {
			trace = productionRunTrace[batch.SourceDocID]
		}
		out = append(out, app.CustomerInventoryBatch{
			BatchID: batch.BatchID, BatchNo: batch.BatchCode, ProductID: batch.ProductID,
			BomSpecID: batch.BomSpecID, BomVariantID: batch.BomVariantID, BomSpecKey: batch.BomSpecKey,
			BomSpecName: batch.BomSpecName, InventoryUnit: batch.InventoryUnit,
			ProductName: batch.ProductName, SKUCode: batch.SKUCode, SpecG: batch.SpecG,
			Warehouse: batch.WarehouseName, ProductionDate: productionDate, InboundAt: inboundAt,
			AvailableQty: availableByBatch[batch.BatchID], ReservedQty: batch.ReservedQty,
			QualityStatus: batch.QualityStatus, HistoricalWithoutProductionDate: productionDate == "",
			SourceProcessingRequestID: trace.ProcessingRequestID, SourceProcessingRequestNo: trace.ProcessingRequestNo,
			SourceWorkOrderID: trace.WorkOrderID, SourceWorkOrderNo: trace.WorkOrderNo,
			SourceStockEntryID: trace.StockEntryID, SourceStockEntryNo: trace.StockEntryNo,
			RelatedOrders: relatedOrdersByBatch[batch.BatchID],
		})
	}
	for _, inventory := range snapshot.Inventory {
		if !miniCustomerInventoryIdentityMatches(query, inventory.ProductID, inventory.BomSpecID, inventory.SpecG) {
			continue
		}
		key := miniWarehouseStockKey(inventory.ProductID, inventory.BomSpecID, inventory.SpecG, inventory.Warehouse)
		legacyTotal := inventory.LegacyQty
		if legacyTotal <= 0 {
			continue
		}
		legacyReserved := legacyTotal - availableLegacy[key]
		if legacyReserved < 0 {
			legacyReserved = 0
		}
		out = append(out, app.CustomerInventoryBatch{
			BatchID: 0, BatchNo: miniLegacyBatchCode(inventory.Warehouse, inventory.ProductID, inventory.BomSpecID, inventory.SpecG),
			ProductID: inventory.ProductID, BomSpecID: inventory.BomSpecID, BomVariantID: inventory.BomVariantID,
			BomSpecKey: inventory.BomSpecKey, BomSpecName: inventory.BomSpecName, InventoryUnit: inventory.InventoryUnit,
			ProductName: inventory.ProductName, SKUCode: inventory.SKUCode,
			SpecG: inventory.SpecG, Warehouse: inventory.WarehouseName,
			InboundAt:    inventory.UpdatedAt.Format("2006-01-02 15:04:05"),
			AvailableQty: availableLegacy[key], ReservedQty: legacyReserved, QualityStatus: "historical",
			HistoricalWithoutProductionDate: true,
		})
	}
	return out, nil
}

func miniCustomerInventoryIdentityMatches(query app.CustomerInventoryBatchQuery, productID, bomSpecID, specG int64) bool {
	if productID != query.ProductID {
		return false
	}
	if query.BomSpecID > 0 {
		return bomSpecID == query.BomSpecID
	}
	return bomSpecID <= 0 && query.SpecG > 0 && specG == query.SpecG
}
