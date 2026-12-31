package customerportal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	customerportalapp "orderapp/internal/application/customerportal"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	postgresproduction "orderapp/internal/infrastructure/postgres/production"

	"github.com/jackc/pgx/v5"
)

type processingAvailabilitySource struct {
	WarehouseCode      string
	WarehouseKind      string
	OwnerType          string
	SourceCustomerID   int64
	Grounded           bool
	SupplierItemID     int64
	SupplierProductID  int64
	SupplierMaterialID int64
	SupplierSpecID     int64
	SupplierVariantID  int64
	BoundWarehouse     bool
	StockInputType     string
	SupplierUnitFactor float64
	SourceGramsPerUnit float64
	RawAvailableG      int64
	AvailableG         int64
	AvailableUnits     int64
}

type preparedProcessingRequest struct {
	Roast          *roastWork
	PrivateProduct bool
	TypeName       string
	TypeMeasure    *typeRecipeMeasure
	Preview        customerportalapp.ProcessingRequestPreview
	Resolved       []postgresproduction.CustomerProcessingResolvedItem
	Identities     map[int]portalProcessingOutputIdentity
	Warehouse      string
	SourcesByKey   map[string][]processingAvailabilitySource
}

func processingRequestHash(cmd customerportalapp.CreateProcessingRequestCommand) (string, error) {
	type itemHash struct {
		ProductID        int64                                    `json:"product_id"`
		BomSpecID        int64                                    `json:"bom_spec_id,omitempty"`
		SpecG            int64                                    `json:"spec_g,omitempty"`
		Qty              float64                                  `json:"qty"`
		OperationStepIDs []int64                                  `json:"operation_step_ids,omitempty"`
		StockSource      *customerportalapp.ProcessingStockSource `json:"stock_source,omitempty"`
		StockAction      string                                   `json:"stock_action,omitempty"`
	}
	items := make([]itemHash, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		items = append(items, itemHash{ProductID: item.ProductID, BomSpecID: item.BomSpecID, SpecG: item.SpecG, Qty: item.Qty, OperationStepIDs: item.OperationStepIDs, StockSource: item.StockSource, StockAction: item.StockAction})
	}
	var typed *customerportalapp.ProcessingWorkOrderInput
	if cmd.WorkOrderTypeID > 0 || cmd.PendingRequestID > 0 {
		typed = &cmd.ProcessingWorkOrderInput
	}
	raw, err := json.Marshal(struct {
		WorkOrderType          *customerportalapp.ProcessingWorkOrderInput `json:"work_order_type,omitempty"`
		Items                  []itemHash                                  `json:"items"`
		Note                   string                                      `json:"note"`
		ExpectedCompletionDate string                                      `json:"expected_completion_date"`
	}{WorkOrderType: typed, Items: items, Note: strings.TrimSpace(cmd.Note), ExpectedCompletionDate: strings.TrimSpace(cmd.ExpectedCompletionDate)})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

var processingTargetWeightPattern = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*(kg|g|lb|克|千克|公斤|磅)`)

func authoritativeProcessingTargetSpecG(netContentQty float64, netContentUnit, label string) int64 {
	toGrams := func(qty float64, unit string) int64 {
		factor := 0.0
		switch strings.ToLower(strings.TrimSpace(unit)) {
		case "g", "克":
			factor = 1
		case "kg", "千克", "公斤":
			factor = 1000
		case "lb", "磅":
			factor = 453.59237
		}
		if qty <= 0 || factor <= 0 {
			return 0
		}
		return int64(math.Round(qty * factor))
	}
	if grams := toGrams(netContentQty, netContentUnit); grams > 0 {
		return grams
	}
	match := processingTargetWeightPattern.FindStringSubmatch(strings.TrimSpace(label))
	if len(match) != 3 {
		return 0
	}
	qty, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0
	}
	return toGrams(qty, match[2])
}

func validateProcessingTargetSpecG(productID, requestedSpecG, authoritativeSpecG int64) error {
	if authoritativeSpecG <= 0 {
		return fmt.Errorf("target product has no authoritative specification")
	}
	if requestedSpecG != authoritativeSpecG {
		return fmt.Errorf("target specification mismatch: SKU %d is %dg, got %dg", productID, authoritativeSpecG, requestedSpecG)
	}
	return nil
}

func isCustomerProcessingFinishedWarehouseKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "finished", "customer_processing", "customer_finished", "customer":
		return true
	default:
		return false
	}
}

func processingNeedKey(componentType string, materialID, componentSpecG int64) string {
	return fmt.Sprintf("%s:%d:%d", firstNonEmpty(strings.TrimSpace(componentType), "material"), materialID, componentSpecG)
}

func processingComponentKey(kind string, id, legacyG, specID int64) string {
	key := processingNeedKey(kind, id, legacyG)
	if specID > 0 {
		return fmt.Sprintf("%s:%d", key, specID)
	}
	return key
}

func (r Repository) PreviewProcessingRequest(ctx context.Context, cmd customerportalapp.CreateProcessingRequestCommand) (customerportalapp.ProcessingRequestPreview, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return customerportalapp.ProcessingRequestPreview{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if cmd.DynamicProcessing || cmd.PendingRequestID > 0 {
		// A pending recheck temporarily releases this request's own holds only
		// inside the transaction. A preview always rolls it back.
		d, e := r.dynamicPreviewTx(ctx, tx, cmd, false)
		if e != nil {
			return customerportalapp.ProcessingRequestPreview{}, e
		}
		return d.preview, nil
	}
	prepared, err := r.prepareProcessingRequestTx(ctx, tx, cmd, false)
	if err != nil {
		return customerportalapp.ProcessingRequestPreview{}, err
	}
	if cmd.ReplacesRequestID == 0 {
		if err := tx.Commit(ctx); err != nil {
			return customerportalapp.ProcessingRequestPreview{}, err
		}
	}
	return prepared.Preview, nil
}

func (r Repository) FilterProcessingCatalogProductIDs(ctx context.Context, customerID int64, productIDs []int64) ([]int64, error) {
	if customerID <= 0 || len(productIDs) == 0 {
		return []int64{}, nil
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	allowed := make([]int64, 0, len(productIDs))
	for _, productID := range productIDs {
		if err := r.ensureProcessingTargetProductTx(ctx, tx, customerID, productID); err != nil {
			if strings.Contains(err.Error(), "target product unavailable") {
				continue
			}
			return nil, err
		}
		configured, err := postgresproduction.HasUsableCustomerProcessingBomTx(ctx, tx, r.schema, productID)
		if err != nil {
			return nil, err
		}
		if configured {
			allowed = append(allowed, productID)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return allowed, nil
}

func (r Repository) createProcessingRequestV2(ctx context.Context, cmd customerportalapp.CreateProcessingRequestCommand) (customerportalapp.ProcessingRequest, error) {
	if cmd.CustomerID <= 0 {
		return customerportalapp.ProcessingRequest{}, fmt.Errorf("customer required")
	}
	if len(cmd.Items) == 0 && cmd.WorkOrderTypeID == 0 && cmd.PendingRequestID == 0 {
		return customerportalapp.ProcessingRequest{}, fmt.Errorf("items required")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	requestHash := ""
	if cmd.IdempotencyKey != "" {
		requestHash, err = processingRequestHash(cmd)
		if err != nil {
			return customerportalapp.ProcessingRequest{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-processing:%d:%s", cmd.CustomerID, cmd.IdempotencyKey)); err != nil {
			return customerportalapp.ProcessingRequest{}, err
		}
		var existingID int64
		var existingHash string
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id,request_hash FROM %s.processing_job_requests
			WHERE customer_id=$1 AND idempotency_key=$2
		`, r.schema), cmd.CustomerID, cmd.IdempotencyKey).Scan(&existingID, &existingHash)
		if err == nil {
			if existingHash != requestHash {
				return customerportalapp.ProcessingRequest{}, customerportalapp.ErrProcessingRequestIdempotency
			}
			if err := tx.Commit(ctx); err != nil {
				return customerportalapp.ProcessingRequest{}, err
			}
			return r.GetProcessingRequest(ctx, cmd.CustomerID, existingID)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return customerportalapp.ProcessingRequest{}, err
		}
	}

	if cmd.DynamicProcessing || cmd.PendingRequestID > 0 {
		id, e := r.createDynamicTx(ctx, tx, cmd, requestHash)
		if e != nil {
			return customerportalapp.ProcessingRequest{}, e
		}
		if e = tx.Commit(ctx); e != nil {
			return customerportalapp.ProcessingRequest{}, e
		}
		return r.GetProcessingRequest(ctx, cmd.CustomerID, id)
	}
	prepared, err := r.prepareProcessingRequestTx(ctx, tx, cmd, true)
	if err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	if cmd.FulfillmentOrder {
		state, e := newFixedOrder(cmd, prepared)
		if e != nil {
			return customerportalapp.ProcessingRequest{}, e
		}
		id, e := r.saveProcessingOrderTx(ctx, tx, cmd, requestHash, prepared, state)
		if e != nil {
			return customerportalapp.ProcessingRequest{}, e
		}
		if e = tx.Commit(ctx); e != nil {
			return customerportalapp.ProcessingRequest{}, e
		}
		return r.GetProcessingRequest(ctx, cmd.CustomerID, id)
	}
	if !prepared.Preview.MaterialsReady || !prepared.Preview.CanSubmit {
		return customerportalapp.ProcessingRequest{}, &customerportalapp.ProcessingMaterialsUnavailableError{Preview: prepared.Preview}
	}

	requestID, _, err := r.persistProcessingTx(ctx, tx, cmd, requestHash, prepared, false)
	if err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	return r.GetProcessingRequest(ctx, cmd.CustomerID, requestID)
}

func (r Repository) prepareProcessingRequestTx(ctx context.Context, tx pgx.Tx, cmd customerportalapp.CreateProcessingRequestCommand, lock bool) (preparedProcessingRequest, error) {
	if cmd.CustomerID <= 0 {
		return preparedProcessingRequest{}, fmt.Errorf("customer required")
	}
	if len(cmd.Items) == 0 && cmd.WorkOrderTypeID == 0 {
		return preparedProcessingRequest{}, fmt.Errorf("items required")
	}
	if cmd.WorkOrderTypeID == 0 {
		var managed bool
		targetIDs := make([]int64, 0, len(cmd.Items))
		for _, item := range cmd.Items {
			targetIDs = append(targetIDs, item.ProductID)
		}
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %[1]s.customer_processing_type_recipes WHERE customer_id=$1 AND product_id=ANY($2::bigint[]) UNION ALL SELECT 1 FROM %[1]s.processing_work_order_types WHERE draft->'customer_ids' @> to_jsonb(ARRAY[$1::bigint]) AND (draft->>'product_id')::bigint=ANY($2::bigint[]))", r.schema), cmd.CustomerID, targetIDs).Scan(&managed); err != nil {
			return preparedProcessingRequest{}, err
		}
		if managed {
			return preparedProcessingRequest{}, customerportalapp.ErrWorkOrderTypeUnavailable
		}
	}
	var roast *roastWork
	if err := r.releaseRoastTx(ctx, tx, cmd); err != nil {
		return preparedProcessingRequest{}, err
	}
	var typeRecipe *workOrderRecipe
	var privateConfig customerportalapp.ProcessingWorkOrderType
	var privateComponents map[string]portalProcessingMaterialSnapshotRow
	if cmd.ProductID != 0 || cmd.BomSpecID != 0 {
		if len(cmd.Items) > 0 || cmd.StockSource != nil {
			return preparedProcessingRequest{}, customerportalapp.ErrWorkOrderTypeUnavailable
		}
		if err := r.lockPrivateProcessingProductTx(ctx, tx, cmd.CustomerID, cmd.ProductID); err != nil {
			return preparedProcessingRequest{}, err
		}
		p, err := r.processingWorkOrderTypeTx(ctx, tx, cmd.CustomerID, cmd.WorkOrderTypeID, cmd.TypeVersionID)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		if p.ProductID != cmd.ProductID || p.BomSpecID != cmd.BomSpecID || p.BomVariantID <= 0 {
			return preparedProcessingRequest{}, customerportalapp.ErrWorkOrderTypeUnavailable
		}
		dynamic, err := r.dynamicEnabledTx(ctx, tx, cmd.CustomerID)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		// Roast orders use their own batch revision, including the quote.
		// Only reject stale single-target requests that omitted the dynamic plan.
		if dynamic && cmd.RoastBatch == nil && cmd.PricingRequestID == 0 {
			return preparedProcessingRequest{}, customerportalapp.ProcessingQuantityError("计费模板已更新，请刷新商品后重新试算")
		}
		privateConfig = p
		edges, err := r.roastCatalogTx(ctx, tx, cmd.CustomerID)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		if _, found := edges[p.ID]; found || cmd.RoastBatch != nil {
			roast, err = r.roastOptionsTx(ctx, tx, cmd, edges)
			if err != nil {
				return preparedProcessingRequest{}, err
			}
			if roast.Batch.InputG == 0 || roast.Batch.Error != "" {
				if lock {
					return preparedProcessingRequest{}, customerportalapp.ProcessingQuantityError(firstNonEmpty(roast.Batch.Error, "请选择烘焙数量"))
				}
				return preparedProcessingRequest{Preview: customerportalapp.ProcessingRequestPreview{RoastBatch: roast.Batch, ConfigurationValid: len(roast.Batch.CapacityG) > 0}}, nil
			}
			cmd.Items = roast.build()
			if len(cmd.Items) == 0 {
				return preparedProcessingRequest{}, customerportalapp.ProcessingQuantityError("请分配至少一项产出")
			}
			privateComponents = map[string]portalProcessingMaterialSnapshotRow{}
		} else {
			cmd.Items = []customerportalapp.ProcessingRequestItemCommand{{ProductID: p.ProductID, BomSpecID: p.BomSpecID, BomVariantID: p.BomVariantID, Qty: cmd.Qty}}
		}
	} else if cmd.WorkOrderTypeID > 0 {
		if len(cmd.Items) > 0 {
			return preparedProcessingRequest{}, customerportalapp.ErrProcessingStockRouteUnavailable
		}
		recipe, err := r.loadTypeRecipeTx(ctx, tx, cmd)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		line, found, err := r.resolveWorkOrderRecipeTx(ctx, tx, cmd, recipe, lock)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		if !found {
			return r.previewNewTypeRecipeTx(ctx, tx, cmd, recipe)
		}
		typeRecipe = &recipe
		cmd.Items = []customerportalapp.ProcessingRequestItemCommand{line}
	}
	resolved := make([]postgresproduction.CustomerProcessingResolvedItem, 0, len(cmd.Items))
	identities := make(map[int]portalProcessingOutputIdentity, len(cmd.Items))
	bindings := map[string]processingStockBinding{}
	intermediate := int64(0)
	for index, item := range cmd.Items {
		var identity portalProcessingOutputIdentity
		var err error
		if roast != nil {
			identity = roast.Ordered[index].Identity
		} else if privateConfig.ProductID > 0 {
			identity, err = r.privateProcessingOutputTx(ctx, tx, cmd.CustomerID, privateConfig)
		} else {
			identity, err = r.resolveProcessingOutputIdentityTx(ctx, tx, cmd.CustomerID, item)
		}
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		var row postgresproduction.CustomerProcessingResolvedItem
		if typeRecipe != nil {
			identity.OutputGrams = float64(typeRecipe.config.OutputGrams)
		}
		if identity.Canonical {
			row, err = r.resolveProcessingBOMSpecTargetTx(ctx, tx, identity, item.Qty)
			if err != nil {
				return preparedProcessingRequest{}, err
			}
		} else {
			var netContentQty float64
			var netContentUnit, specLabel, skuName, derivedSpecName string
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(net_content_qty,0)::float8,COALESCE(net_content_unit,''),
				       COALESCE(spec_label,''),COALESCE(sku_name,''),COALESCE(derived_spec_name,'')
				FROM %s.products WHERE id=$1 AND active=true
			`, r.schema), item.ProductID).Scan(&netContentQty, &netContentUnit, &specLabel, &skuName, &derivedSpecName); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return preparedProcessingRequest{}, fmt.Errorf("target product unavailable")
				}
				return preparedProcessingRequest{}, err
			}
			authoritativeSpecG := authoritativeProcessingTargetSpecG(netContentQty, netContentUnit, firstNonEmpty(specLabel, skuName, derivedSpecName))
			if err := validateProcessingTargetSpecG(item.ProductID, item.SpecG, authoritativeSpecG); err != nil {
				return preparedProcessingRequest{}, err
			}
			if err := validateProcessingQuantity(item.Qty, "件"); err != nil {
				return preparedProcessingRequest{}, err
			}
			legacy, err := postgresproduction.ResolveCustomerProcessingTargetsTx(ctx, tx, r.schema, []postgresproduction.CustomerProcessingTarget{{ProductID: item.ProductID, SpecG: item.SpecG, Qty: int64(item.Qty)}})
			if err != nil {
				return preparedProcessingRequest{}, err
			}
			if len(legacy) != 1 {
				return preparedProcessingRequest{}, fmt.Errorf("target product unavailable")
			}
			row = legacy[0]
		}
		if privateConfig.ProductID > 0 {
			if roast != nil {
				if err = roast.externalNeeds(index, &row); err != nil {
					return preparedProcessingRequest{}, err
				}
				var components map[string]portalProcessingMaterialSnapshotRow
				components, _, err = r.privateProcessingComponentsTx(ctx, tx, cmd.CustomerID, &row)
				for k, v := range components {
					privateComponents[k] = v
				}
			} else {
				privateComponents, _, err = r.privateProcessingComponentsTx(ctx, tx, cmd.CustomerID, &row)
			}
			if err != nil {
				return preparedProcessingRequest{}, err
			}
		}
		if item.StockSource != nil || item.StockAction != "" {
			if len(cmd.Items) != 1 || item.StockSource == nil || !identity.Canonical {
				return preparedProcessingRequest{}, customerportalapp.ErrProcessingStockRouteUnavailable
			}
			if typeRecipe == nil {
				valid, err := r.processingStockSourceVisibleTx(ctx, tx, cmd.CustomerID, *item.StockSource)
				if err != nil {
					return preparedProcessingRequest{}, err
				}
				if !valid {
					return preparedProcessingRequest{}, customerportalapp.ErrProcessingStockRouteUnavailable
				}
			}
			binding, err := r.processingStockBindingTx(ctx, tx, cmd.CustomerID, *item.StockSource, item.StockAction, identity, &row, cmd.WorkOrderTypeID > 0)
			if err != nil {
				return preparedProcessingRequest{}, err
			}
			if typeRecipe != nil {
				if err := freezeTypeMeasures(&row, typeRecipe.measure()); err != nil {
					return preparedProcessingRequest{}, err
				}
			}
			need := stockBoundComponent(row)
			bindings[processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBomSpecID)] = binding
			if binding.Grounded {
				intermediate = need.MaterialID
			}
		}
		row.LineNo = index + 1
		resolved = append(resolved, row)
		identities[row.LineNo] = identity
	}
	warehouse, err := r.processingWarehouseForCustomerTx(ctx, tx, cmd.CustomerID)
	if err != nil {
		return preparedProcessingRequest{}, err
	}

	type aggregateNeed struct {
		ComponentBOMSpecID int64
		Name               string
		Unit               string
		ComponentType      string
		ComponentProductID int64
		ComponentSpecG     int64
		RequiredG          int64
		RequiredUnits      int64
	}
	aggregated := map[string]aggregateNeed{}
	keys := make([]string, 0)
	for _, item := range resolved {
		for _, need := range item.Materials {
			key := processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBOMSpecID)
			current, exists := aggregated[key]
			if !exists {
				current = aggregateNeed{ComponentBOMSpecID: need.ComponentBOMSpecID, Name: need.MaterialName, Unit: need.Unit, ComponentType: need.ComponentType, ComponentProductID: need.ComponentProductID, ComponentSpecG: need.ComponentSpecG}
				keys = append(keys, key)
			}
			current.RequiredG += need.RequiredG
			current.RequiredUnits += need.RequiredUnits
			aggregated[key] = current
		}
	}
	sort.Strings(keys)
	stockedIntermediates := map[int64]bool{}
	previewByKey := map[string]customerportalapp.ProcessingMaterialPreview{}
	sourcesByKey := map[string][]processingAvailabilitySource{}
	materialsReady := true
	var stockInput *customerportalapp.ProcessingStockInputPreview
	materials := make([]customerportalapp.ProcessingMaterialPreview, 0, len(keys))

	requiresSelection, err := r.customerHasProcessingTemplateTx(ctx, tx, cmd.CustomerID)
	if err != nil {
		return preparedProcessingRequest{}, err
	}

	basketSupply := processingPreviewBudget{}
	var refs processingReservationRefs
	for _, key := range keys {
		need := aggregated[key]
		parts := strings.Split(key, ":")
		materialID := int64(0)
		_, _ = fmt.Sscan(parts[1], &materialID)
		var sources []processingAvailabilitySource
		var preview customerportalapp.ProcessingMaterialPreview
		var recipe processingIntermediateRecipe
		var reservedRawG int64
		var err error
		if binding, bound := bindings[key]; bound {
			sources, preview, err = r.processingStockSupplyTx(ctx, tx, cmd.CustomerID, postgresproduction.CustomerProcessingNeed{
				MaterialID: materialID, ComponentType: need.ComponentType, ComponentBOMSpecID: need.ComponentBOMSpecID, ComponentSpecG: need.ComponentSpecG,
			}, binding, lock)
		} else if component, ok := privateComponents[key]; ok {
			var physicalOnly []int64
			if roast != nil {
				physicalOnly = []int64{0}
			}
			sources, preview, err = r.processingOwnerSupplyWithRefsTx(ctx, tx, cmd.CustomerID, materialID, need.ComponentType, need.ComponentBOMSpecID, need.ComponentSpecG, lock, component.OwnerType, &refs, physicalOnly...)
			preview.OwnerType, preview.RatioPct = component.OwnerType, processingDisplayRatio(component)
			preview.IsSemiFinished = component.IsSemiFinished
			if err == nil && roast == nil && component.IsSemiFinished && component.OwnerType == "customer" && need.RequiredG > 0 {
				recipe, err = r.intermediateRecipeTx(ctx, tx, cmd.CustomerID, materialID, true)
				if err == nil && recipe.material > 0 && recipe.factor > 0 {
					var upstream []processingAvailabilitySource
					upstream, reservedRawG, err = r.processingCustomerInputSourcesTx(ctx, tx, cmd.CustomerID, recipe, lock, &refs)
					for _, s := range upstream {
						preview.VirtualAvailableG += s.AvailableG
						preview.AvailableG += s.AvailableG
					}
					sources = append(sources, upstream...)
				}
			}
		} else if requiresSelection || len(bindings) > 0 || need.ComponentBOMSpecID > 0 {
			sources, preview, err = r.processingScopedSupplyTx(ctx, tx, cmd.CustomerID, materialID, need.ComponentType, need.ComponentBOMSpecID, need.ComponentSpecG, lock)
		} else {
			sources, preview, err = r.processingAvailabilityTx(ctx, tx, cmd.CustomerID, materialID, need.ComponentType, need.ComponentSpecG, lock)
		}
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		lg, ln, vg, vn := basketSupply.available(sources, materialID, need.ComponentBOMSpecID, need.ComponentType, need.RequiredG, need.RequiredUnits)
		preview.AvailableG -= lg
		preview.AvailableUnits -= ln
		preview.VirtualAvailableG -= vg
		preview.VirtualAvailableUnits -= vn
		preview.CustomerInventoryG -= lg - vg
		preview.CustomerInventoryUnits -= ln - vn
		preview.MaterialID = materialID
		preview.MaterialName = need.Name
		preview.Unit = need.Unit
		preview.ComponentType = firstNonEmpty(need.ComponentType, "material")
		preview.ComponentProductID = need.ComponentProductID
		preview.ComponentSpecG = need.ComponentSpecG
		preview.RequiredG = need.RequiredG
		preview.RequiredUnits = need.RequiredUnits
		if binding, ok := bindings[key]; ok {
			rawAvailableG := preview.AvailableG
			if binding.Grounded {
				rawAvailableG = 0
				for _, source := range sources {
					rawAvailableG += source.RawAvailableG
				}
			}
			stockInput = &customerportalapp.ProcessingStockInputPreview{
				RequiredG:  int64(math.Ceil(float64(need.RequiredG)/binding.Factor - 1e-8)),
				AvailableG: rawAvailableG,
			}
		}
		preview.Upstream = processingUpstreamPreview(recipe, sources, need.RequiredG, reservedRawG)
		if recipe.material > 0 && preview.Upstream == nil {
			stockedIntermediates[materialID] = true
		}
		preview.ShortageG = nonnegativeInt64(need.RequiredG - preview.AvailableG)
		preview.ShortageUnits = nonnegativeInt64(need.RequiredUnits - preview.AvailableUnits)
		if preview.ShortageG > 0 || preview.ShortageUnits > 0 {
			materialsReady = false
		}
		previewByKey[key] = preview
		sourcesByKey[key] = sources
		materials = append(materials, preview)
	}

	// Only return links for a preview or a conflict. Never persist them in an order snapshot.
	if len(refs.components) > 0 && (!lock || !materialsReady) {
		links, err := r.reservedProcessingRequestsTx(ctx, tx, cmd.CustomerID, refs)
		if err != nil {
			return preparedProcessingRequest{}, err
		}
		for idx, key := range keys {
			m := &materials[idx]
			if m.OwnerType != "customer" {
				continue
			}
			m.ReservedBy = links[key]
			if u := m.Upstream; u != nil {
				u.ReservedBy = links[processingComponentKey("material", u.MaterialID, 0, 0)]
			}
			previewByKey[key] = *m
		}
	}
	physicalByKey := map[string]int64{}
	for key, m := range previewByKey {
		physicalByKey[key] = m.AvailableG - m.VirtualAvailableG
	}
	items := make([]customerportalapp.ProcessingRequestItem, 0, len(resolved))
	for _, item := range resolved {
		identity := identities[item.LineNo]
		row := customerportalapp.ProcessingRequestItem{
			LineNo: item.LineNo, ProductID: item.ProductID, ParentProductID: item.ParentProductID,
			BomSpecID: identity.BomSpecID, BomVariantID: identity.BomVariantID,
			ProductName: item.ProductName, SpecName: identity.SpecName, InventoryUnit: identity.InventoryUnit,
			SpecG: item.SpecG, Qty: item.Qty, NeedG: item.NeedG,
			TargetWarehouse: warehouse, BomVersionID: item.BomVersionID, BomVersionNo: item.BomVersionNo,
			BomSourceProductID: item.BomSourceProductID, BomInherited: item.BomInherited,
			MaterialSnapshot: item.MaterialSnapshot, Status: "awaiting_schedule", MaxProducibleQty: math.MaxInt64,
		}
		selection := cmd.Items[item.LineNo-1].OperationStepIDs
		if privateConfig.ProductID > 0 || requiresSelection || len(selection) > 0 || len(bindings) > 0 {
			options, e := postgresproduction.OrderOperationOptionsTx(ctx, tx, r.schema, item.ProductID, identity.BomSpecID, identity.BomVariantID)
			if e != nil {
				return preparedProcessingRequest{}, e
			}
			if roast != nil {
				options = roast.operations(item.LineNo-1, options)
			}
			if privateConfig.ProductID > 0 {
				for _, op := range options {
					if op.OutputType == "material" && stockedIntermediates[op.OutputID] {
						continue
					}
					selection = append(selection, op.StepID)
				}
			}
			requiredIntermediates := map[int64]bool{}
			if len(bindings) > 0 && cmd.WorkOrderTypeID == 0 {
				var ready bool
				selection, ready = processingStockOperationIDs(options, item.ProductID, identity.BomSpecID, intermediate)
				if !ready {
					return preparedProcessingRequest{}, customerportalapp.ErrProcessingStockRouteUnavailable
				}
			}
			for _, need := range item.Materials {
				key := processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBOMSpecID)
				if need.ComponentType == "material" && need.RequiredG > physicalByKey[key] && (previewByKey[key].VirtualAvailableG > 0 || previewByKey[key].Upstream != nil) {
					requiredIntermediates[need.MaterialID] = true
				}
				physicalByKey[key] = nonnegativeInt64(physicalByKey[key] - need.RequiredG)
			}
			row.Operations, e = selectProcessingOperationsWithIntermediates(options, selection, requiresSelection || privateConfig.ProductID > 0, requiredIntermediates)
			if e != nil {
				return preparedProcessingRequest{}, e
			}
			if requiresSelection {
				rootSelected := false
				for _, op := range row.Operations {
					if op.OutputType == "product" && op.OutputID == item.ProductID && op.BomSpecID == identity.BomSpecID {
						rootSelected = true
						break
					}
				}
				if !rootSelected {
					return preparedProcessingRequest{}, fmt.Errorf("请选择目标商品本身的加工工序")
				}
			}
			for _, op := range row.Operations {
				row.OperationStepIDs = append(row.OperationStepIDs, op.StepID)
			}
		}
		for _, need := range item.Materials {
			key := processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBOMSpecID)
			material := previewByKey[key]
			material.RequiredG = need.RequiredG
			material.RequiredUnits = need.RequiredUnits
			material.ShortageG = nonnegativeInt64(need.RequiredG - material.AvailableG)
			material.ShortageUnits = nonnegativeInt64(need.RequiredUnits - material.AvailableUnits)
			row.Materials = append(row.Materials, material)
			if need.RequiredG > 0 {
				row.MaxProducibleQty = math.Min(row.MaxProducibleQty, maxProcessingQuantity(material.AvailableG, item.Qty, need.RequiredG, row.InventoryUnit, need.GramsPerOutput))
			}
			if need.RequiredUnits > 0 {
				row.MaxProducibleQty = math.Min(row.MaxProducibleQty, maxProcessingQuantity(material.AvailableUnits, item.Qty, need.RequiredUnits, row.InventoryUnit, need.UnitsPerOutput))
			}
		}
		if row.MaxProducibleQty == math.MaxInt64 {
			row.MaxProducibleQty = item.Qty
		}
		items = append(items, row)
	}
	prepared := preparedProcessingRequest{
		Preview:  customerportalapp.ProcessingRequestPreview{ConfigurationValid: true, MaterialsReady: materialsReady, CanSubmit: materialsReady || cmd.FulfillmentOrder, Items: items, Materials: materials, StockInput: stockInput},
		Resolved: resolved, Identities: identities, Warehouse: warehouse, SourcesByKey: sourcesByKey,
	}
	if privateConfig.ProductID > 0 {
		prepared.PrivateProduct = true
		prepared.TypeName = privateConfig.Name
	}
	if typeRecipe != nil {
		prepared.TypeName = typeRecipe.config.Name
		prepared.TypeMeasure = typeRecipe.measure()
	}
	if roast != nil {
		prepared.Roast = roast
		prepared.Preview.RoastBatch = roast.Batch
		prepared.TypeName = "咖啡烘焙"
	}
	prepared, err = r.pricePreparedProcessingRequestTx(ctx, tx, cmd, prepared)
	if err == nil && roast != nil {
		if cmd.FulfillmentOrder {
			// Changing availability must not invalidate a structurally unchanged order.
			roast.Batch.Revision, err = dynamicDigest(roast.Batch, roast.Plan, roast.Raw, prepared.Identities, prepared.Warehouse, prepared.Preview.PricingQuote)
		} else {
			roast.Batch.Revision, err = roast.revision(prepared)
		}
		if err == nil && lock && !cmd.ProductionPlanning && (cmd.RoastBatch.Revision == "" || cmd.RoastBatch.Revision != roast.Batch.Revision) {
			err = customerportalapp.ProcessingQuantityError("配方、可用库存、工位或费用已变化，请重新预览后确认")
		}
	}
	return prepared, err
}

func (r Repository) processingAvailabilityTx(ctx context.Context, tx pgx.Tx, customerID, materialID int64, componentType string, componentSpecG int64, lock bool) ([]processingAvailabilitySource, customerportalapp.ProcessingMaterialPreview, error) {
	componentType = firstNonEmpty(strings.TrimSpace(componentType), "material")
	if lock {
		lockKey := fmt.Sprintf("customer-processing:%s:%d:%d", componentType, materialID, componentSpecG)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lockKey); err != nil {
			return nil, customerportalapp.ProcessingMaterialPreview{}, err
		}
		if err := r.lockProcessingStockRowsTx(ctx, tx, customerID, materialID, componentType, componentSpecG); err != nil {
			return nil, customerportalapp.ProcessingMaterialPreview{}, err
		}
	}
	var rows pgx.Rows
	var err error
	if componentType == "finished_product" {
		rows, err = tx.Query(ctx, fmt.Sprintf(`
			WITH batches AS (
				SELECT COALESCE(last_ledger.warehouse,'finished_goods') AS warehouse,
				       SUM(b.remaining_g)::bigint AS qty_g,SUM(b.remaining_units)::bigint AS qty_units
				FROM %s.stock_batches b
				LEFT JOIN LATERAL (
					SELECT l.warehouse FROM %s.stock_ledger_entries l
					WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type
					  AND l.item_id=b.item_id AND l.spec_g=b.spec_g
					ORDER BY l.id DESC LIMIT 1
				) last_ledger ON true
				WHERE b.item_type='finished_product' AND b.item_id=$1
				  AND ($2::bigint=0 OR b.spec_g=$2)
				  AND (b.remaining_g>0 OR b.remaining_units>0)
				  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
				GROUP BY COALESCE(last_ledger.warehouse,'finished_goods')
			)
			SELECT batches.warehouse,COALESCE(w.kind,''),COALESCE(w.customer_id,0),batches.qty_g,batches.qty_units
			FROM batches JOIN %s.warehouses w ON w.code=batches.warehouse AND w.active=true
			WHERE w.customer_id=$3 OR (w.customer_id=0 AND NOT w.is_virtual AND w.kind IN ('raw','wip','packaging','finished','customer'))
		`, r.schema, r.schema, r.schema), materialID, componentSpecG, customerID)
	} else {
		rows, err = tx.Query(ctx, fmt.Sprintf(`
			SELECT l.warehouse,COALESCE(w.kind,''),COALESCE(w.customer_id,0),
			       SUM(l.qty_g)::bigint,SUM(l.qty_units)::bigint
			FROM %s.material_batch_locations l
			JOIN %s.material_batches b ON b.id=l.material_batch_id
			JOIN %s.warehouses w ON w.code=l.warehouse AND w.active=true
			WHERE l.material_id=$1
			  AND (l.qty_g>0 OR l.qty_units>0)
			  AND b.status='active' AND (b.remaining_g>0 OR b.remaining_units>0)
			  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
			  AND (w.customer_id=$2 OR (w.customer_id=0 AND NOT w.is_virtual AND w.kind IN ('raw','wip','packaging','customer')))
			GROUP BY l.warehouse,w.kind,w.customer_id
		`, r.schema, r.schema, r.schema), materialID, customerID)
	}
	if err != nil {
		return nil, customerportalapp.ProcessingMaterialPreview{}, err
	}
	defer rows.Close()
	sources := make([]processingAvailabilitySource, 0)
	for rows.Next() {
		var source processingAvailabilitySource
		if err := rows.Scan(&source.WarehouseCode, &source.WarehouseKind, &source.SourceCustomerID, &source.AvailableG, &source.AvailableUnits); err != nil {
			return nil, customerportalapp.ProcessingMaterialPreview{}, err
		}
		if source.SourceCustomerID == customerID {
			source.OwnerType = "customer"
		} else {
			source.OwnerType = "factory"
			source.SourceCustomerID = 0
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, customerportalapp.ProcessingMaterialPreview{}, err
	}

	reservedByWarehouse := map[string][2]int64{}
	reservationRows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT CASE
		         WHEN component_type='finished_product' AND finished_stock_batch_id>0 THEN 'wip'
		         WHEN component_type<>'finished_product' AND material_batch_id>0 THEN 'wip'
		         ELSE source_warehouse_code
		       END AS effective_warehouse,
		       SUM(GREATEST(0,reserved_g-consumed_g-returned_g))::bigint,
		       SUM(GREATEST(0,reserved_units-consumed_units-returned_units))::bigint
		FROM %s.customer_processing_material_reservations
		WHERE material_id=$1 AND component_type=$2 AND component_spec_g=$3 AND status='reserved'
		GROUP BY effective_warehouse
	`, r.schema), materialID, firstNonEmpty(componentType, "material"), componentSpecG)
	if err != nil {
		return nil, customerportalapp.ProcessingMaterialPreview{}, err
	}
	for reservationRows.Next() {
		var warehouse string
		var g, units int64
		if err := reservationRows.Scan(&warehouse, &g, &units); err != nil {
			reservationRows.Close()
			return nil, customerportalapp.ProcessingMaterialPreview{}, err
		}
		reservedByWarehouse[warehouse] = [2]int64{g, units}
	}
	reservationRows.Close()

	var workOrderReservedG, workOrderReservedUnits int64
	if componentType != "finished_product" {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,
			       COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint
			FROM %s.work_order_material_reservations wr
			WHERE wr.material_id=$1 AND wr.status='reserved'
			  AND NOT EXISTS (
				SELECT 1 FROM %s.customer_processing_material_reservations cpr
				WHERE cpr.work_order_id=wr.work_order_id AND cpr.material_id=wr.material_id AND cpr.status='reserved'
			  )
		`, r.schema, r.schema), materialID).Scan(&workOrderReservedG, &workOrderReservedUnits); err != nil {
			return nil, customerportalapp.ProcessingMaterialPreview{}, err
		}
	}

	sort.SliceStable(sources, func(i, j int) bool {
		return processingSourcePriority(sources[i]) < processingSourcePriority(sources[j]) ||
			(processingSourcePriority(sources[i]) == processingSourcePriority(sources[j]) && sources[i].WarehouseCode < sources[j].WarehouseCode)
	})
	preview := customerportalapp.ProcessingMaterialPreview{}
	for index := range sources {
		source := &sources[index]
		reserved := reservedByWarehouse[source.WarehouseCode]
		source.AvailableG = nonnegativeInt64(source.AvailableG - reserved[0])
		source.AvailableUnits = nonnegativeInt64(source.AvailableUnits - reserved[1])
		preview.ReservedG += reserved[0]
		preview.ReservedUnits += reserved[1]
		if source.OwnerType == "factory" && source.WarehouseKind == "wip" {
			deductG := minInt64(source.AvailableG, workOrderReservedG)
			deductUnits := minInt64(source.AvailableUnits, workOrderReservedUnits)
			source.AvailableG -= deductG
			source.AvailableUnits -= deductUnits
			workOrderReservedG -= deductG
			workOrderReservedUnits -= deductUnits
			preview.ReservedG += deductG
			preview.ReservedUnits += deductUnits
		}
		preview.AvailableG += source.AvailableG
		preview.AvailableUnits += source.AvailableUnits
		switch {
		case source.OwnerType == "customer" && source.WarehouseKind == "wip":
			preview.CustomerWIPG += source.AvailableG
			preview.CustomerWIPUnits += source.AvailableUnits
		case source.OwnerType == "customer":
			preview.CustomerInventoryG += source.AvailableG
			preview.CustomerInventoryUnits += source.AvailableUnits
		case source.WarehouseKind == "wip":
			preview.FactoryWIPG += source.AvailableG
			preview.FactoryWIPUnits += source.AvailableUnits
		default:
			preview.FactoryInventoryG += source.AvailableG
			preview.FactoryInventoryUnits += source.AvailableUnits
		}
	}
	return sources, preview, nil
}

func (r Repository) lockProcessingStockRowsTx(ctx context.Context, tx pgx.Tx, customerID, materialID int64, componentType string, componentSpecG int64) error {
	var rows pgx.Rows
	var err error
	if componentType == "finished_product" {
		rows, err = tx.Query(ctx, fmt.Sprintf(`
			SELECT b.id
			FROM %s.stock_batches b
			WHERE b.item_type='finished_product' AND b.item_id=$1
			  AND ($2::bigint=0 OR b.spec_g=$2)
			  AND (b.remaining_g>0 OR b.remaining_units>0)
			  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
			ORDER BY b.id
			FOR UPDATE OF b
		`, r.schema), materialID, componentSpecG)
	} else {
		rows, err = tx.Query(ctx, fmt.Sprintf(`
			SELECT b.id,l.warehouse
			FROM %s.material_batch_locations l
			JOIN %s.material_batches b ON b.id=l.material_batch_id
			JOIN %s.warehouses w ON w.code=l.warehouse AND w.active=true
			WHERE l.material_id=$1 AND (l.qty_g>0 OR l.qty_units>0)
			  AND b.status='active' AND (b.remaining_g>0 OR b.remaining_units>0)
			  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
			  AND (w.customer_id=$2 OR (w.customer_id=0 AND NOT w.is_virtual AND w.kind IN ('raw','wip','packaging','customer')))
			ORDER BY b.id,l.warehouse
			FOR UPDATE OF b,l
		`, r.schema, r.schema, r.schema), materialID, customerID)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
	}
	return rows.Err()
}

func processingSourcePriority(source processingAvailabilitySource) int {
	switch {
	case source.OwnerType == "customer" && source.WarehouseKind == "wip":
		return 0
	case source.OwnerType == "customer":
		return 1
	case source.WarehouseKind == "wip":
		return 2
	default:
		return 3
	}
}

func allocateProcessingSources(sources []processingAvailabilitySource, requiredG, requiredUnits int64) ([]processingAvailabilitySource, []processingAvailabilitySource, bool) {
	remaining := append([]processingAvailabilitySource(nil), sources...)
	allocations := make([]processingAvailabilitySource, 0)
	needG, needUnits := requiredG, requiredUnits
	for index := range remaining {
		if needG <= 0 && needUnits <= 0 {
			break
		}
		allocatedG := minInt64(remaining[index].AvailableG, needG)
		allocatedUnits := minInt64(remaining[index].AvailableUnits, needUnits)
		if allocatedG <= 0 && allocatedUnits <= 0 {
			continue
		}
		allocation := remaining[index]
		allocation.AvailableG = allocatedG
		allocation.AvailableUnits = allocatedUnits
		allocations = append(allocations, allocation)
		remaining[index].AvailableG -= allocatedG
		remaining[index].AvailableUnits -= allocatedUnits
		needG -= allocatedG
		needUnits -= allocatedUnits
	}
	return allocations, remaining, needG <= 0 && needUnits <= 0
}

func minInt64(left, right int64) int64 {
	if left < right {
		return left
	}
	return right
}

func nonnegativeInt64(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func (r Repository) ListProcessingRequests(ctx context.Context, customerID int64, limit int) ([]customerportalapp.ProcessingRequest, error) {
	if limit <= 0 {
		limit = 50
	}
	return r.ListProcessingRequestPage(ctx, customerID, limit, 0)
}

func (r Repository) ListProcessingRequestPage(ctx context.Context, customerID int64, limit, offset int) ([]customerportalapp.ProcessingRequest, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.id,r.request_no,r.customer_id,COALESCE(c.name,''),r.input_material_id,COALESCE(m.name,''),r.input_qty_g,
		       r.target_product_id,COALESCE(p.name,''),r.target_spec_g,r.target_qty,
		       r.status,r.note,COALESCE(to_char(r.expected_completion_date,'YYYY-MM-DD'),''),to_char(r.created_at,'YYYY-MM-DD HH24:MI'),
		       COALESCE(to_char(r.accepted_at,'YYYY-MM-DD HH24:MI'),''),r.linked_work_order_id,to_jsonb(r)->'pricing_quote',to_jsonb(r)->'dynamic_plan'->'plan',COALESCE((to_jsonb(r)->>'work_order_type_id')::bigint,0),COALESCE((to_jsonb(r)->>'type_version_id')::bigint,0),COALESCE(to_jsonb(r)->>'work_order_type_name',''),to_jsonb(r)->'roast_batch',COALESCE((to_jsonb(r)->>'replaces_request_id')::bigint,0),COALESCE((to_jsonb(r)->>'replaced_by_request_id')::bigint,0)
		FROM %s.processing_job_requests r
		LEFT JOIN %s.materials m ON m.id=r.input_material_id
		LEFT JOIN %s.products p ON p.id=r.target_product_id
		LEFT JOIN %s.customers c ON c.id=r.customer_id
		WHERE r.customer_id=$1 AND COALESCE((to_jsonb(r)->>'dynamic_parent_id')::bigint,0)=0
		ORDER BY r.created_at DESC,r.id DESC
		LIMIT $2 OFFSET $3
	`, r.schema, r.schema, r.schema, r.schema), customerID, limit, offset)
	if err != nil {
		return nil, err
	}
	out := make([]customerportalapp.ProcessingRequest, 0)
	requestIDs := make([]int64, 0)
	for rows.Next() {
		var row customerportalapp.ProcessingRequest
		if err := rows.Scan(&row.ID, &row.RequestNo, &row.CustomerID, &row.CustomerName, &row.InputMaterialID, &row.InputMaterialName, &row.InputQtyG,
			&row.TargetProductID, &row.TargetProductName, &row.TargetSpecG, &row.TargetQty,
			&row.Status, &row.Note, &row.ExpectedCompletionDate, &row.CreatedAt, &row.AcceptedAt, &row.LinkedWorkOrderID, &row.PricingQuote, &row.ProcessingPlan, &row.WorkOrderTypeID, &row.TypeVersionID, &row.WorkOrderTypeName, &row.RoastBatch, &row.ReplacesRequestID, &row.ReplacedByRequestID); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, row)
		requestIDs = append(requestIDs, row.ID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	itemsByRequestID, err := r.listProcessingRequestItemsForRequests(ctx, customerID, requestIDs)
	if err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Items = itemsByRequestID[out[index].ID]
		applyProcessingRequestDerivedFields(&out[index])
	}
	if err := r.hydrateDynamicBatches(ctx, customerID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r Repository) GetProcessingRequest(ctx context.Context, customerID, requestID int64) (customerportalapp.ProcessingRequest, error) {
	var row customerportalapp.ProcessingRequest
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT r.id,r.request_no,r.customer_id,COALESCE(c.name,''),r.input_material_id,COALESCE(m.name,''),r.input_qty_g,
		       r.target_product_id,COALESCE(p.name,''),r.target_spec_g,r.target_qty,
		       r.status,r.note,COALESCE(to_char(r.expected_completion_date,'YYYY-MM-DD'),''),to_char(r.created_at,'YYYY-MM-DD HH24:MI'),
		       COALESCE(to_char(r.accepted_at,'YYYY-MM-DD HH24:MI'),''),r.linked_work_order_id,to_jsonb(r)->'pricing_quote',to_jsonb(r)->'dynamic_plan'->'plan',COALESCE((to_jsonb(r)->>'work_order_type_id')::bigint,0),COALESCE((to_jsonb(r)->>'type_version_id')::bigint,0),COALESCE(to_jsonb(r)->>'work_order_type_name',''),to_jsonb(r)->'roast_batch',COALESCE((to_jsonb(r)->>'replaces_request_id')::bigint,0),COALESCE((to_jsonb(r)->>'replaced_by_request_id')::bigint,0)
		FROM %s.processing_job_requests r
		LEFT JOIN %s.materials m ON m.id=r.input_material_id
		LEFT JOIN %s.products p ON p.id=r.target_product_id
		LEFT JOIN %s.customers c ON c.id=r.customer_id
		WHERE r.customer_id=$1 AND r.id=$2
	`, r.schema, r.schema, r.schema, r.schema), customerID, requestID).Scan(
		&row.ID, &row.RequestNo, &row.CustomerID, &row.CustomerName, &row.InputMaterialID, &row.InputMaterialName, &row.InputQtyG,
		&row.TargetProductID, &row.TargetProductName, &row.TargetSpecG, &row.TargetQty,
		&row.Status, &row.Note, &row.ExpectedCompletionDate, &row.CreatedAt, &row.AcceptedAt, &row.LinkedWorkOrderID, &row.PricingQuote, &row.ProcessingPlan, &row.WorkOrderTypeID, &row.TypeVersionID, &row.WorkOrderTypeName, &row.RoastBatch, &row.ReplacesRequestID, &row.ReplacedByRequestID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return customerportalapp.ProcessingRequest{}, fmt.Errorf("processing request not found")
	}
	if err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	row.Items, err = r.listProcessingRequestItems(ctx, customerID, requestID)
	if err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	applyProcessingRequestDerivedFields(&row)
	rows := []customerportalapp.ProcessingRequest{row}
	if err := r.hydrateDynamicBatches(ctx, customerID, rows); err != nil {
		return customerportalapp.ProcessingRequest{}, err
	}
	return rows[0], nil
}

func (r Repository) listProcessingRequestItems(ctx context.Context, customerID, requestID int64) ([]customerportalapp.ProcessingRequestItem, error) {
	itemsByRequestID, err := r.listProcessingRequestItemsForRequests(ctx, customerID, []int64{requestID})
	if err != nil {
		return nil, err
	}
	return itemsByRequestID[requestID], nil
}

func (r Repository) listProcessingRequestItemsForRequests(ctx context.Context, customerID int64, requestIDs []int64) (map[int64][]customerportalapp.ProcessingRequestItem, error) {
	out, err := r.processingRequestItemRows(ctx, r.pool, customerID, requestIDs)
	if err != nil || len(requestIDs) == 0 {
		return out, err
	}
	return out, r.attachProcessingSupplyLinks(ctx, customerID, requestIDs, out)
}

func (r Repository) processingRequestItemRows(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, customerID int64, requestIDs []int64) (map[int64][]customerportalapp.ProcessingRequestItem, error) {
	out := make(map[int64][]customerportalapp.ProcessingRequestItem, len(requestIDs))
	if len(requestIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT i.request_id,i.id,i.line_no,i.product_id,i.parent_product_id,i.bom_spec_id,i.bom_variant_id,
		       i.product_name,i.spec_name,i.inventory_unit,i.spec_g,i.target_qty,i.need_g,
		       i.target_warehouse,COALESCE(NULLIF(tw.name,i.target_warehouse),''),i.bom_version_id,i.bom_version_no,i.bom_source_product_id,i.bom_inherited,
		       COALESCE(i.material_snapshot_json,'[]'::jsonb)::text,COALESCE(i.operation_selection,'[]'::jsonb)::text,
		       i.production_plan_id,i.production_plan_item_id,i.linked_work_order_id,COALESCE(wo.work_order_no,''),
		       COALESCE(receipt.actual_inbound_qty,0)::float8,
		       COALESCE(to_char(wo.created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(progress.started_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(receipt.completed_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),''),
		       COALESCE(progress.current_operation,''),
		       COALESCE(materials.reserved_g,0),COALESCE(materials.reserved_units,0),COALESCE(materials.by_unit,'{}'::jsonb),
		       COALESCE(output.reserved_qty,0),COALESCE(output.converted_qty,0),COALESCE(output.released_qty,0),COALESCE(output.shortfall_qty,0),
		       COALESCE(output.related_orders,'[]'::jsonb)::text, COALESCE(pp.source_type='customer_processing',false) OR to_jsonb(r)->>'dynamic_plan' IS NOT NULL,
		       CASE
		         WHEN COALESCE(wo.status,'')='completed' THEN 'completed'
		         WHEN COALESCE(wo.status,'')='partially_completed' THEN 'partially_completed'
		         WHEN COALESCE(wo.status,'')='paused' AND progress.started_at IS NOT NULL THEN 'paused'
		         WHEN COALESCE(wo.status,'')='running' AND progress.started_at IS NOT NULL THEN 'running'
		         WHEN COALESCE(wo.status,'') IN ('running','paused') THEN 'released'
		         WHEN COALESCE(wo.status,'')='released' THEN 'released'
		         WHEN COALESCE(wo.status,'') IN ('cancelled','stopped') THEN 'cancelled'
		         WHEN COALESCE(pp.status,'')='cancelled' OR i.status='cancelled' THEN 'cancelled'
		         WHEN i.production_plan_item_id>0 THEN 'planned'
		         ELSE 'awaiting_schedule'
		       END
		FROM %s.processing_job_request_items i
		JOIN %s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
		LEFT JOIN %s.production_plans pp ON pp.id=i.production_plan_id
		LEFT JOIN %s.work_orders wo ON wo.id=i.linked_work_order_id
		LEFT JOIN LATERAL (
			SELECT MIN(jc.started_at) AS started_at,
			       (array_agg(NULLIF(jc.operation,'') ORDER BY CASE jc.status WHEN 'running' THEN 0 WHEN 'paused' THEN 1 WHEN 'ready' THEN 2 ELSE 3 END,jc.sequence_no,jc.id)
			          FILTER (WHERE jc.status NOT IN ('completed','cancelled')))[1] AS current_operation
			FROM %s.job_cards jc
			WHERE jc.work_order_id=i.linked_work_order_id
		) progress ON true
		%s
		LEFT JOIN LATERAL (
			SELECT SUM(reserved_g)::bigint AS reserved_g, SUM(reserved_units)::bigint AS reserved_units,
			       jsonb_object_agg(unit,reserved_units) FILTER (WHERE reserved_units>0) AS by_unit
			FROM (
				SELECT COALESCE(NULLIF(m.unit,''),NULLIF(spec.inventory_unit,''),'件') AS unit,
				       SUM(GREATEST(mr.reserved_g-mr.consumed_g-mr.returned_g,0))::bigint AS reserved_g,
				       SUM(GREATEST(mr.reserved_units-mr.consumed_units-mr.returned_units,0))::bigint AS reserved_units
				FROM %s.customer_processing_material_reservations mr
				LEFT JOIN %s.materials m ON mr.component_type='material' AND m.id=mr.material_id
				LEFT JOIN %s.production_bom_specs spec ON mr.component_type='finished_product' AND spec.id=mr.component_bom_spec_id
				WHERE mr.request_item_id=i.id AND mr.status NOT IN ('cancelled','released')
				GROUP BY 1
			) grouped
		) materials ON true
		LEFT JOIN LATERAL (
			SELECT SUM(orow.reserved_qty)::bigint AS reserved_qty,
			       SUM(orow.converted_qty)::bigint AS converted_qty,
			       SUM(orow.released_qty)::bigint AS released_qty,
			       SUM(orow.shortfall_qty)::bigint AS shortfall_qty,
			       jsonb_agg(jsonb_build_object(
			         'order_id',orow.order_id,'order_no',orow.order_no,'status',orow.status,
			         'reserved_qty',orow.reserved_qty,'converted_qty',orow.converted_qty,
			         'released_qty',orow.released_qty,'shortfall_qty',orow.shortfall_qty
			       ) ORDER BY orow.created_at,orow.order_id) AS related_orders
			FROM (
				SELECT reservation.order_id,COALESCE(o.order_no,'') AS order_no,reservation.status,
				       reservation.reserved_qty,reservation.converted_qty,reservation.released_qty,reservation.shortfall_qty,
				       reservation.created_at
				FROM %s.customer_processing_output_reservations reservation
				JOIN %s.orders o ON o.id=reservation.order_id
				WHERE reservation.processing_request_item_id=i.id
			) orow
		) output ON true
		LEFT JOIN %s.warehouses tw ON tw.code=i.target_warehouse AND tw.customer_id=$1 AND tw.active
		WHERE i.request_id=ANY($2::bigint[])
		ORDER BY i.request_id,i.line_no,i.id
	`, r.schema, r.schema, r.schema, r.schema, r.schema, postgresproduction.ProcessingReceiptJoinSQL(r.schema), r.schema, r.schema, r.schema, r.schema, r.schema, r.schema), customerID, requestIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var requestID int64
		var row customerportalapp.ProcessingRequestItem
		var pairedProduction bool
		var relatedOrdersJSON, operationJSON string
		if err := rows.Scan(&requestID, &row.ID, &row.LineNo, &row.ProductID, &row.ParentProductID, &row.BomSpecID, &row.BomVariantID,
			&row.ProductName, &row.SpecName, &row.InventoryUnit, &row.SpecG, &row.Qty, &row.NeedG,
			&row.TargetWarehouse, &row.TargetWarehouseName, &row.BomVersionID, &row.BomVersionNo,
			&row.BomSourceProductID, &row.BomInherited, &row.MaterialSnapshot, &operationJSON,
			&row.ProductionPlanID, &row.ProductionPlanItemID, &row.LinkedWorkOrderID, &row.WorkOrderNo, &row.ActualInboundQty,
			&row.AcceptedAt, &row.StartedAt, &row.CompletedAt, &row.CurrentOperation, &row.MaterialReservedG, &row.MaterialReservedUnits, &row.MaterialReservedByUnit,
			&row.OutputReservedQty, &row.OutputConvertedQty, &row.OutputReleasedQty, &row.OutputShortfallQty,
			&relatedOrdersJSON, &pairedProduction, &row.Status); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(relatedOrdersJSON), &row.RelatedOrders); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(operationJSON), &row.Operations); err != nil {
			return nil, err
		}
		sortProcessingOperations(row.Operations)
		for _, op := range row.Operations {
			row.OperationStepIDs = append(row.OperationStepIDs, op.StepID)
		}
		row.Materials, err = privateMaterialDetails(row.MaterialSnapshot, row.Qty)
		if err != nil {
			return nil, err
		}
		row.CanIncrease = !pairedProduction && row.StartedAt == "" && row.Status != "cancelled" && row.Status != "completed" && row.ActualInboundQty == 0
		row.WorkOrderID = row.LinkedWorkOrderID
		out[requestID] = append(out[requestID], row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, nil
}

func applyProcessingRequestDerivedFields(row *customerportalapp.ProcessingRequest) {
	if row == nil || len(row.Items) == 0 {
		return
	}
	first := row.Items[0]
	row.TargetProductID = first.ProductID
	row.TargetProductName = first.ProductName
	row.TargetSpecG = first.SpecG
	row.TargetQty = first.Qty
	row.LinkedWorkOrderID = first.LinkedWorkOrderID
	priority := map[string]int{"cancelled": 0, "awaiting_schedule": 1, "planned": 2, "released": 3, "paused": 4, "running": 5, "partially_completed": 6, "completed": 7}
	bestStatus, bestPriority := "awaiting_schedule", -1
	completed := 0
	row.RequestedQty = 0
	row.ActualInboundQty = 0
	row.OutputReservedQty = 0
	row.OutputConvertedQty = 0
	row.OutputReleasedQty = 0
	row.OutputShortfallQty = 0
	acceptedAt := ""
	for index := range row.Items {
		item := &row.Items[index]
		row.RequestedQty += item.Qty
		row.ActualInboundQty += item.ActualInboundQty
		row.OutputReservedQty += item.OutputReservedQty
		row.OutputConvertedQty += item.OutputConvertedQty
		row.OutputReleasedQty += item.OutputReleasedQty
		row.OutputShortfallQty += item.OutputShortfallQty
		if acceptedAt == "" || (item.AcceptedAt != "" && item.AcceptedAt < acceptedAt) {
			acceptedAt = item.AcceptedAt
		}
		if row.StartedAt == "" || (item.StartedAt != "" && item.StartedAt < row.StartedAt) {
			row.StartedAt = item.StartedAt
		}
		if item.CompletedAt > row.CompletedAt {
			row.CompletedAt = item.CompletedAt
		}
		if item.Status != "cancelled" {
			satisfied := item.Qty > 0 && item.ActualInboundQty >= float64(item.Qty)
			switch {
			case item.Status == "completed" && (item.LinkedWorkOrderID > 0 || len(item.Operations) > 0):
				// A closed job may have a measured yield below its target.
			case satisfied:
				item.Status = "completed"
			case item.Status == "completed" && item.ActualInboundQty > 0:
				item.Status = "partially_completed"
			case item.Status == "completed":
				item.Status = "running"
			}
		}
		if item.Status == "completed" {
			completed++
		}
		if priority[item.Status] > bestPriority {
			bestPriority = priority[item.Status]
			bestStatus = item.Status
		}
	}
	if completed > 0 && completed < len(row.Items) {
		bestStatus = "partially_completed"
	}
	row.Status = bestStatus
	deriveRoast(row)
	if acceptedAt != "" {
		row.AcceptedAt = acceptedAt
	}
	if row.Status != "completed" {
		row.CompletedAt = ""
	}
	row.RemainingReservableQty = 0
	for _, item := range row.Items {
		if item.Status != "completed" && item.Status != "cancelled" {
			active := nonnegativeInt64(item.OutputReservedQty - item.OutputConvertedQty - item.OutputReleasedQty)
			row.RemainingReservableQty += math.Max(0, float64(item.Qty)-item.ActualInboundQty-float64(active)-item.SupplyReservedQty)
		}
	}
	if row.Status == "completed" || row.Status == "cancelled" {
		row.RemainingReservableQty = 0
	}
}

func (r Repository) reserveProcessingItemTx(ctx context.Context, tx pgx.Tx, customerID, requestID, requestItemID int64, item postgresproduction.CustomerProcessingResolvedItem, prepared preparedProcessingRequest) error {
	for _, need := range item.Materials {
		key := processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBOMSpecID)
		allocations, remaining, ok := allocateProcessingSources(prepared.SourcesByKey[key], need.RequiredG, need.RequiredUnits)
		if !ok {
			return &customerportalapp.ProcessingMaterialsUnavailableError{Preview: prepared.Preview}
		}
		prepared.SourcesByKey[key] = remaining
		for _, allocation := range allocations {
			if allocation.SupplierItemID > 0 || allocation.Grounded {
				if err := r.reserveProcessingVirtualSourceTx(ctx, tx, customerID, requestItemID, need, allocation); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
					INSERT INTO %s.customer_processing_material_reservations(
						request_id,request_item_id,customer_id,material_id,component_type,component_product_id,
						component_bom_spec_id,bom_spec_id,bom_variant_id,component_spec_g,required_g,required_units,reserved_g,reserved_units,
						source_owner_type,source_customer_id,source_warehouse_code,status,created_at,updated_at
					)
					VALUES($1,$2,$3,$4,$5,$6,$13,$13,$14,$7,$8,$9,$8,$9,$10,$11,$12,'reserved',now(),now())
				`, r.schema), requestID, requestItemID, customerID, need.MaterialID,
				firstNonEmpty(need.ComponentType, "material"), need.ComponentProductID, need.ComponentSpecG,
				allocation.AvailableG, allocation.AvailableUnits, allocation.OwnerType,
				allocation.SourceCustomerID, allocation.WarehouseCode, need.ComponentBOMSpecID, need.ComponentBOMVariantID); err != nil {
				return err
			}
		}
	}
	return nil
}

// persistProcessingTx keeps submitted quantities, quote, stock holds and audit
// in the caller's transaction. A waiting parent must never create a demand.
func (r Repository) persistProcessingTx(ctx context.Context, tx pgx.Tx, cmd customerportalapp.CreateProcessingRequestCommand, requestHash string, prepared preparedProcessingRequest, waiting bool) (int64, int64, error) {
	first := prepared.Resolved[0]
	var requestID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.processing_job_requests(
			customer_id,idempotency_key,request_hash,input_material_id,input_qty_g,target_product_id,target_spec_g,target_qty,
			status,note,expected_completion_date,created_by_mini_user_id,material_reservation_validated
		)
		VALUES($1,$2,$3,0,0,$4,$5,$6,'awaiting_schedule',$7,NULLIF($8,'')::date,$9,true)
		RETURNING id
	`, r.schema), cmd.CustomerID, cmd.IdempotencyKey, requestHash, first.ProductID, first.SpecG, first.Qty, strings.TrimSpace(cmd.Note), cmd.ExpectedCompletionDate, cmd.CreatedByMiniUserID).Scan(&requestID); err != nil {
		return 0, 0, err
	}
	if cmd.WorkOrderTypeID > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET work_order_type_id=$2,type_version_id=$3,work_order_type_name=$4 WHERE id=$1", r.schema), requestID, cmd.WorkOrderTypeID, cmd.TypeVersionID, prepared.TypeName); err != nil {
			return 0, 0, err
		}
	}
	requestNo := fmt.Sprintf("PJ-%010d", requestID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests SET request_no=$2 WHERE id=$1`, r.schema), requestID, requestNo); err != nil {
		return 0, 0, err
	}

	itemIDs := []int64{}
	for _, item := range prepared.Resolved {
		operationSnapshot, err := json.Marshal(prepared.Preview.Items[item.LineNo-1].Operations)
		if err != nil {
			return 0, 0, err
		}
		identity := prepared.Identities[item.LineNo]
		var requestItemID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.processing_job_request_items(
				request_id,line_no,product_id,parent_product_id,bom_spec_id,bom_variant_id,
				product_name,spec_name,inventory_unit,spec_g,target_qty,need_g,
				target_warehouse,bom_version_id,bom_version_no,bom_source_product_id,bom_inherited,
				material_snapshot_json,operation_selection,status,created_at,updated_at
			)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::jsonb,$19::jsonb,'awaiting_schedule',now(),now())
			RETURNING id
		`, r.schema), requestID, item.LineNo, item.ProductID, item.ParentProductID, identity.BomSpecID, identity.BomVariantID,
			item.ProductName, identity.SpecName, identity.InventoryUnit, item.SpecG, item.Qty, item.NeedG,
			prepared.Warehouse, item.BomVersionID, item.BomVersionNo,
			item.BomSourceProductID, item.BomInherited, item.MaterialSnapshot, operationSnapshot).Scan(&requestItemID); err != nil {
			return 0, 0, err
		}
		itemIDs = append(itemIDs, requestItemID)
	}
	if err := r.refreshProcessingRequestQuoteTx(ctx, tx, cmd.CustomerID, requestID, prepared); err != nil {
		return 0, 0, err
	}
	actor := strings.TrimSpace(cmd.CreatedBy)
	if actor == "" {
		actor = portalMiniActor(cmd.CreatedByMiniUserID)
	}
	if !waiting {
		if err := r.activateProcessingTx(ctx, tx, cmd, prepared, requestID, requestNo, itemIDs, actor); err != nil {
			return 0, 0, err
		}
	}
	if cmd.ReplacesRequestID > 0 {
		if err := r.linkRoastChangeTx(ctx, tx, cmd, requestID, actor); err != nil {
			return 0, 0, err
		}
	}
	audit := postgresinfra.AuditMeta{"customer_id": cmd.CustomerID, "request_no": requestNo, "item_count": len(prepared.Resolved), "idempotency_key": cmd.IdempotencyKey}
	if cmd.WorkOrderTypeID > 0 {
		if prepared.Roast != nil {
			audit["roast_batch"] = prepared.Roast.Batch
			audit["replaces_request_id"] = cmd.ReplacesRequestID
		}
		audit["work_order_type_id"], audit["type_version_id"], audit["work_order_type_name"] = cmd.WorkOrderTypeID, cmd.TypeVersionID, prepared.TypeName
		audit["stock_source"], audit["target_qty"], audit["bom_version_id"] = cmd.StockSource, cmd.Qty, first.BomVersionID
	}
	action := "mini_submit"
	status := "awaiting_schedule"
	if cmd.FulfillmentOrder {
		action = "fulfillment_order"
		if !prepared.Preview.MaterialsReady {
			status = "awaiting_materials"
		}
		audit["materials_ready"] = prepared.Preview.MaterialsReady
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "processing_job_request", &requestID, action, nil, nil, postgresinfra.StrPtr(status), audit); err != nil {
		return 0, 0, err
	}
	return requestID, itemIDs[0], nil
}

// Activate only after the order has passed the authoritative production check.
// The initial ERP submission deliberately skips this entire step.
func (r Repository) activateProcessingTx(ctx context.Context, tx pgx.Tx, cmd customerportalapp.CreateProcessingRequestCommand, prepared preparedProcessingRequest, requestID int64, requestNo string, itemIDs []int64, actor string) error {
	for i, item := range prepared.Resolved {
		requestItemID := itemIDs[i]
		identity := prepared.Identities[item.LineNo]

		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_processing_production_demands(
				request_id,request_item_id,request_no,customer_id,product_id,bom_spec_id,bom_variant_id,
				product_name,spec_name,inventory_unit,spec_g,target_qty,
				need_g,target_warehouse,status,created_at,updated_at
			)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'planned',now(),now())
		`, r.schema), requestID, requestItemID, requestNo, cmd.CustomerID, item.ProductID,
			identity.BomSpecID, identity.BomVariantID, item.ProductName, identity.SpecName, identity.InventoryUnit,
			item.SpecG, item.Qty, item.NeedG, prepared.Warehouse); err != nil {
			return err
		}
		if err := r.reserveProcessingItemTx(ctx, tx, cmd.CustomerID, requestID, requestItemID, item, prepared); err != nil {
			return err
		}
	}
	if prepared.Roast != nil {
		if err := r.saveRoastTx(ctx, tx, prepared.Roast, requestID, itemIDs, prepared.Warehouse); err != nil {
			return err
		}
	}
	if prepared.PrivateProduct && prepared.Roast == nil && !cmd.DynamicProcessing {
		var upstreamIDs []int64
		for i, row := range prepared.Preview.Items {
			for _, m := range row.Materials {
				if m.Upstream != nil && m.Upstream.OutputG > 0 {
					upstreamIDs = append(upstreamIDs, itemIDs[i])
					break
				}
			}
		}
		if len(upstreamIDs) > 0 {
			if err := postgresproduction.AutoPlanProcessingUpstreamTx(ctx, tx, r.schema, cmd.CustomerID, upstreamIDs, actor); err != nil {
				return err
			}
		}
	}

	return nil
}
