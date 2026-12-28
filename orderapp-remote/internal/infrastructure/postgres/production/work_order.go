package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	productiondomain "orderapp/internal/domain/production"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	"strings"

	productionapp "orderapp/internal/application/production"

	"github.com/jackc/pgx/v5"
)

func workOrderNo(runningItemID int64) string {
	return fmt.Sprintf("WO-%010d", runningItemID)
}

type processSnapshotOperation struct {
	StepID                  int64   `json:"step_id,omitempty"`
	ExecutionJSON           string  `json:"execution_json,omitempty"`
	Seq                     int     `json:"seq"`
	OperationID             int64   `json:"operation_id"`
	WorkstationID           int64   `json:"workstation_id"`
	WorkstationCapacityID   int64   `json:"workstation_capacity_id"`
	Operation               string  `json:"operation"`
	Workstation             string  `json:"workstation"`
	WorkstationCapacityName string  `json:"workstation_capacity_name"`
	DefaultEquipment        string  `json:"default_equipment"`
	DefaultMinutes          int     `json:"default_minutes"`
	BatchSizeQty            float64 `json:"batch_size_qty"`
	BatchSizeUnit           string  `json:"batch_size_unit"`
	StandardMinutes         int     `json:"standard_minutes"`
	HourlyRate              float64 `json:"hourly_rate"`
	CostMethod              string  `json:"cost_method"`
	PieceRate               float64 `json:"piece_rate"`
	PlannedBatchCount       int     `json:"planned_batch_count"`
	PlannedMinutes          int     `json:"planned_minutes"`
	PlannedOperationCost    float64 `json:"planned_operation_cost"`
	RecordsLoss             bool    `json:"records_loss"`
	ProcessRequirement      string  `json:"process_requirement,omitempty"`
	ParameterSchemaJSON     string  `json:"parameter_schema_json"`
	QualityChecklistJSON    string  `json:"quality_checklist_json"`
}

type plannedOperationMetrics struct {
	PlannedBatchCount    int
	PlannedMinutes       int
	PlannedOperationCost float64
}

type legacyWorkOrderQuantitySnapshot struct {
	BomVersionID             int64
	BomSpecID                int64
	BomVariantID             int64
	FrozenRoute              string
	ParentProductID          int64
	PlannedOutputG           int64
	SalesSpecCount           float64
	InventoryQtyPerSalesUnit float64
	InventoryUnit            string
	PlannedInventoryQty      float64
	SalesSpecSnapshotJSON    string
	OrderNos                 string
}

func legacyWorkOrderQuantitySnapshotFromGroup(group startRunGroup) legacyWorkOrderQuantitySnapshot {
	return legacyWorkOrderQuantitySnapshot{
		BomSpecID:                group.BomSpecID,
		BomVariantID:             group.BomVariantID,
		ParentProductID:          group.ParentProductID,
		PlannedOutputG:           group.NeedG,
		SalesSpecCount:           group.SalesSpecCount,
		InventoryQtyPerSalesUnit: group.InventoryQtyPerSalesUnit,
		InventoryUnit:            strings.TrimSpace(group.InventoryUnit),
		PlannedInventoryQty:      group.PlannedInventoryQty,
		SalesSpecSnapshotJSON:    defaultJSONObject(group.SalesSpecSnapshotJSON),
		OrderNos:                 strings.TrimSpace(group.OrderNos),
	}
}

func validateLegacyPieceCostQuantity(snapshot *processTemplateSnapshot, salesSpecCount float64) error {
	if snapshot == nil {
		return nil
	}
	for _, op := range snapshot.Operations {
		if normalizeProductionCostMethod(op.CostMethod) != "piece" {
			continue
		}
		if salesSpecCount <= 0 || math.IsNaN(salesSpecCount) || math.IsInf(salesSpecCount, 0) {
			return fmt.Errorf("旧生产入口缺少有效销售规格件数，无法按计件工艺路线生成工单")
		}
	}
	return nil
}

func plannedJobCardMetrics(op processSnapshotOperation, plannedG int64, salesSpecCount ...float64) plannedOperationMetrics {
	plannedPieceQty := 0.0
	if len(salesSpecCount) > 0 {
		plannedPieceQty = salesSpecCount[0]
	}
	standardMinutes := op.StandardMinutes
	if standardMinutes <= 0 {
		standardMinutes = op.DefaultMinutes
	}
	batchCount := op.PlannedBatchCount
	if batchCount <= 0 {
		batchCount = ceilPlannedBatchCountForQty(plannedG, plannedPieceQty, op.BatchSizeQty, op.BatchSizeUnit)
	}
	plannedMinutes := op.PlannedMinutes
	if plannedMinutes <= 0 && batchCount > 0 && standardMinutes > 0 {
		plannedMinutes = batchCount * standardMinutes
	}
	plannedOperationCost := op.PlannedOperationCost
	if normalizeProductionCostMethod(op.CostMethod) == "piece" {
		// A process-template snapshot carries the unit piece rate in
		// PlannedOperationCost. A concrete job card must always freeze the
		// total for this work order instead of reusing that unit amount.
		plannedOperationCost = 0
		if plannedPieceQty > 0 && op.PieceRate > 0 {
			plannedOperationCost = roundProductionPlanMoney(plannedPieceQty * op.PieceRate)
		}
	} else if plannedOperationCost <= 0 {
		plannedOperationCost = plannedJobCardOperationCost(plannedMinutes, op.HourlyRate)
	}
	return plannedOperationMetrics{PlannedBatchCount: batchCount, PlannedMinutes: plannedMinutes, PlannedOperationCost: plannedOperationCost}
}

func ceilPlannedBatchCount(plannedG int64, batchSizeQty float64, batchSizeUnit string) int {
	return ceilPlannedBatchCountForQty(plannedG, 0, batchSizeQty, batchSizeUnit)
}

func ceilPlannedBatchCountForQty(plannedG int64, plannedPieceQty float64, batchSizeQty float64, batchSizeUnit string) int {
	if plannedG <= 0 || batchSizeQty <= 0 {
		if plannedPieceQty <= 0 || batchSizeQty <= 0 {
			return 0
		}
	}
	plannedQty := float64(plannedG)
	if factor := productionWeightUnitGrams(batchSizeUnit); factor > 0 {
		plannedQty /= factor
	} else {
		switch strings.ToLower(strings.TrimSpace(batchSizeUnit)) {
		case "件", "个", "袋", "盒", "包", "条", "unit", "units", "pc", "pcs", "piece", "pieces":
			if plannedPieceQty <= 0 {
				return 0
			}
			plannedQty = plannedPieceQty
		default:
			plannedQty = plannedQty / 1000
		}
	}
	return int(math.Ceil(plannedQty / batchSizeQty))
}

func plannedJobCardOperationCost(plannedMinutes int, hourlyRate float64) float64 {
	if plannedMinutes <= 0 || hourlyRate <= 0 {
		return 0
	}
	return math.Round((float64(plannedMinutes)/60*hourlyRate)*100) / 100
}

func actualPieceQuantity(metricsJSON string, actualOutputQty float64, inventoryQtyPerSalesUnit float64) float64 {
	var metrics struct {
		FinishedUnits float64 `json:"finished_units"`
	}
	if err := json.Unmarshal([]byte(defaultJSONObject(metricsJSON)), &metrics); err == nil &&
		metrics.FinishedUnits > 0 && !math.IsNaN(metrics.FinishedUnits) && !math.IsInf(metrics.FinishedUnits, 0) {
		return metrics.FinishedUnits
	}
	if actualOutputQty <= 0 || inventoryQtyPerSalesUnit <= 0 ||
		math.IsNaN(actualOutputQty) || math.IsInf(actualOutputQty, 0) ||
		math.IsNaN(inventoryQtyPerSalesUnit) || math.IsInf(inventoryQtyPerSalesUnit, 0) {
		return 0
	}
	return actualOutputQty / inventoryQtyPerSalesUnit
}

type processTemplateSnapshot struct {
	Source               string                     `json:"source"`
	ID                   int64                      `json:"id"`
	RouteID              int64                      `json:"route_id"`
	RouteName            string                     `json:"route_name"`
	Name                 string                     `json:"name"`
	ProductID            int64                      `json:"product_id"`
	ProductName          string                     `json:"product_name"`
	BomVersionID         int64                      `json:"bom_version_id"`
	BomVersionNo         string                     `json:"bom_version_no"`
	YieldRate            float64                    `json:"yield_rate"`
	IndustryTemplateID   int64                      `json:"industry_template_id"`
	IndustryTemplateName string                     `json:"industry_template_name"`
	DefaultEquipment     string                     `json:"default_equipment"`
	DefaultMinutes       int                        `json:"default_minutes"`
	KeyParamsJSON        string                     `json:"key_params_json"`
	Operations           []processSnapshotOperation `json:"operations"`
}

type operationTemplateStepRow struct {
	ID          int64
	Position    int
	Operation   string
	Workstation string
	CostType    string
	CostRate    float64
}

func loadOperationTemplateStepsTx(ctx context.Context, tx pgx.Tx, schema string, operationTemplateID int64) ([]operationTemplateStepRow, error) {
	if operationTemplateID <= 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id, COALESCE(position,1), COALESCE(NULLIF(operation,''),'production'), COALESCE(workstation,''), COALESCE(cost_type,''), COALESCE(cost_rate,0)::float8
		FROM %s.operation_template_steps
		WHERE template_id=$1 AND active=true
		ORDER BY position,id
	`, schema), operationTemplateID)
	if err != nil {
		if strings.Contains(err.Error(), "operation_template_steps") {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	out := make([]operationTemplateStepRow, 0)
	for rows.Next() {
		var row operationTemplateStepRow
		if err := rows.Scan(&row.ID, &row.Position, &row.Operation, &row.Workstation, &row.CostType, &row.CostRate); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func defaultOperationTemplateSteps() []operationTemplateStepRow {
	return []operationTemplateStepRow{{Position: 1, Operation: "production", Workstation: "workstation"}}
}

type latestUsableBomRoute struct {
	ProductID           int64
	ParentProductID     int64
	BomSpecID           int64
	BomVariantID        int64
	BomSourceProductID  int64
	BomInherited        bool
	ProductName         string
	BomID               int64
	BomCode             string
	BomName             string
	BomVersionID        int64
	BomVersionNo        string
	ProcessRouteID      int64
	ProcessRouteName    string
	YieldRate           float64
	BomMaterialLossRate float64
	BomOutputQty        float64
	BomOutputUnit       string
}

func resolveProductionBomForDemandProductSpecTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	productID int64,
	frozenParentProductID int64,
	productName string,
	bomSpecID int64,
	bomVariantID int64,
	requireProcessRoute bool,
) (latestUsableBomRoute, error) {
	if bomSpecID <= 0 {
		return resolveProductionBomForDemandProductWithRouteRequirementTx(
			ctx, tx, schema, productID, frozenParentProductID, productName, requireProcessRoute,
		)
	}
	if bomVariantID <= 0 {
		return latestUsableBomRoute{}, productionBomConfigurationErrorf("BOM specification has no frozen version variant: %s", productName)
	}
	var currentParentProductID int64
	var catalogName string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT CASE WHEN COALESCE(parent_product_id,0)>0 THEN parent_product_id ELSE id END,
		       COALESCE(name,'')
		FROM %s.products
		WHERE id=$1 AND COALESCE(active,true)=true
	`, schema), productID).Scan(&currentParentProductID, &catalogName)
	if err == pgx.ErrNoRows {
		return latestUsableBomRoute{}, productionBomConfigurationErrorf("production demand product not found or inactive: %d", productID)
	}
	if err != nil {
		return latestUsableBomRoute{}, err
	}
	parentProductID := frozenParentProductID
	if parentProductID <= 0 {
		parentProductID = currentParentProductID
	}
	if parentProductID != productID {
		var parentActive bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(active,true) FROM %s.products WHERE id=$1`, schema), parentProductID).Scan(&parentActive)
		if err == pgx.ErrNoRows || (err == nil && !parentActive) {
			return latestUsableBomRoute{}, productionBomConfigurationErrorf(
				"frozen parent product not found or inactive: product %s / parent #%d",
				firstNonEmpty(productName, catalogName, fmt.Sprintf("product#%d", productID)), parentProductID,
			)
		}
		if err != nil {
			return latestUsableBomRoute{}, err
		}
	}
	resolved := latestUsableBomRoute{
		ProductID:       productID,
		ParentProductID: parentProductID,
		ProductName:     firstNonEmpty(productName, catalogName, fmt.Sprintf("product#%d", productID)),
	}
	var itemCount int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT bom.id,COALESCE(bom.code,''),COALESCE(bom.name,''),bom.output_product_id,
		       version.id,COALESCE(version.version_no,''),
		       COALESCE(variant.process_route_id,0),COALESCE(route.name,''),
		       COALESCE(variant.material_loss_rate,0)::float8,
		       1::float8,COALESCE(NULLIF(variant.inventory_unit,''),NULLIF(spec.inventory_unit,''),'unit'),
		       COALESCE((SELECT COUNT(*) FROM %s.production_bom_version_items item
		                 WHERE item.version_id=variant.version_id AND item.variant_id=variant.id),0)
		FROM %s.production_bom_specs spec
		JOIN %s.production_bom_version_variants variant
		  ON variant.bom_spec_id=spec.id AND variant.id=$2
		JOIN %s.production_bom_versions version
		  ON version.id=variant.version_id AND version.bom_id=spec.bom_id
		JOIN %s.production_boms bom
		  ON bom.id=spec.bom_id AND bom.output_type='product' AND bom.output_product_id=$3
		LEFT JOIN %s.process_routes route
		  ON route.id=variant.process_route_id AND route.status='active'
		WHERE spec.id=$1
		  AND COALESCE(NULLIF(bom.status,''),'active')='active'
		  AND version.status IN ('published','archived')
	`, schema, schema, schema, schema, schema, schema), bomSpecID, bomVariantID, parentProductID).Scan(
		&resolved.BomID, &resolved.BomCode, &resolved.BomName, &resolved.BomSourceProductID,
		&resolved.BomVersionID, &resolved.BomVersionNo,
		&resolved.ProcessRouteID, &resolved.ProcessRouteName,
		&resolved.BomMaterialLossRate, &resolved.BomOutputQty, &resolved.BomOutputUnit,
		&itemCount,
	)
	if err == pgx.ErrNoRows {
		return latestUsableBomRoute{}, productionBomConfigurationErrorf(
			"BOM specification does not belong to an active BOM of the frozen parent product or its frozen version is unavailable: %s", resolved.ProductName,
		)
	}
	if err != nil {
		return latestUsableBomRoute{}, err
	}
	if itemCount <= 0 {
		return latestUsableBomRoute{}, productionBomConfigurationErrorf(
			"BOM specification version has no material lines: %s/%s", firstNonEmpty(resolved.BomName, resolved.BomCode), resolved.BomVersionNo,
		)
	}
	resolved.BomInherited = resolved.BomSourceProductID != productID
	resolved.YieldRate = 1
	resolved.BomSpecID = bomSpecID
	resolved.BomVariantID = bomVariantID
	if requireProcessRoute && (resolved.ProcessRouteID <= 0 || strings.TrimSpace(resolved.ProcessRouteName) == "") {
		return latestUsableBomRoute{}, productionBomMissingRouteConfigurationError(resolved, productName)
	}
	return resolved, nil
}

type productionBomConfigurationError struct {
	message string
	reason  string
}

func (e *productionBomConfigurationError) Error() string {
	return e.message
}

const productionBomErrorReasonNotConfigured = "not_configured"

func productionBomConfigurationErrorf(format string, args ...any) error {
	return &productionBomConfigurationError{message: fmt.Sprintf(format, args...)}
}

func productionBomNotConfiguredError(productName string) error {
	return &productionBomConfigurationError{
		message: fmt.Sprintf("product BOM not configured: %s", productName),
		reason:  productionBomErrorReasonNotConfigured,
	}
}

func isProductionBomConfigurationError(err error) bool {
	var target *productionBomConfigurationError
	return errors.As(err, &target)
}

func isProductionBomNotConfiguredError(err error) bool {
	var target *productionBomConfigurationError
	return errors.As(err, &target) && target.reason == productionBomErrorReasonNotConfigured
}

func resolveProductionBomForDemandProductTx(ctx context.Context, tx pgx.Tx, schema string, productID int64, frozenParentProductID int64, productName string) (latestUsableBomRoute, error) {
	return resolveProductionBomForDemandProductWithRouteRequirementTx(
		ctx, tx, schema, productID, frozenParentProductID, productName, true,
	)
}

func resolveProductionBomForDemandProductPreviewTx(ctx context.Context, tx pgx.Tx, schema string, productID int64, frozenParentProductID int64, productName string) (latestUsableBomRoute, error) {
	return resolveProductionBomForDemandProductWithRouteRequirementTx(
		ctx, tx, schema, productID, frozenParentProductID, productName, false,
	)
}

func resolveProductionBomForDemandProductWithRouteRequirementTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	productID int64,
	frozenParentProductID int64,
	productName string,
	requireProcessRoute bool,
) (latestUsableBomRoute, error) {
	var currentParentProductID int64
	var catalogName string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT CASE WHEN COALESCE(parent_product_id,0)>0 THEN parent_product_id ELSE id END,
		       COALESCE(name,'')
		FROM %s.products
		WHERE id=$1 AND COALESCE(active,true)=true
	`, schema), productID).Scan(&currentParentProductID, &catalogName)
	if err == pgx.ErrNoRows {
		return latestUsableBomRoute{}, productionBomConfigurationErrorf("production demand product not found or inactive: %d", productID)
	}
	if err != nil {
		return latestUsableBomRoute{}, err
	}
	parentProductID := frozenParentProductID
	if parentProductID <= 0 {
		parentProductID = currentParentProductID
	}
	if parentProductID != productID {
		var frozenParentActive bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(active,true)
			FROM %s.products
			WHERE id=$1
		`, schema), parentProductID).Scan(&frozenParentActive)
		if err == pgx.ErrNoRows || (err == nil && !frozenParentActive) {
			return latestUsableBomRoute{}, productionBomConfigurationErrorf(
				"frozen parent product not found or inactive: product %s / parent #%d",
				firstNonEmpty(productName, catalogName, fmt.Sprintf("product#%d", productID)),
				parentProductID,
			)
		}
		if err != nil {
			return latestUsableBomRoute{}, err
		}
	}
	productName = firstNonEmpty(productName, catalogName, fmt.Sprintf("product#%d", productID))
	resolved, configured, err := resolveProductionBomForSourceProductWithRouteRequirementTx(
		ctx, tx, schema, productID, productName, requireProcessRoute,
	)
	if err != nil {
		return latestUsableBomRoute{}, err
	}
	if !configured && parentProductID != productID {
		resolved, configured, err = resolveProductionBomForSourceProductWithRouteRequirementTx(
			ctx, tx, schema, parentProductID, productName, requireProcessRoute,
		)
		if err != nil {
			return latestUsableBomRoute{}, err
		}
		if configured {
			resolved.BomInherited = true
		}
	}
	if !configured {
		return latestUsableBomRoute{}, productionBomNotConfiguredError(productName)
	}
	resolved.ProductID = productID
	resolved.ParentProductID = parentProductID
	resolved.ProductName = productName
	return resolved, nil
}

func resolveProductionBomForSourceProductTx(ctx context.Context, tx pgx.Tx, schema string, sourceProductID int64, demandProductName string) (latestUsableBomRoute, bool, error) {
	return resolveProductionBomForSourceProductWithRouteRequirementTx(
		ctx, tx, schema, sourceProductID, demandProductName, true,
	)
}

func resolveProductionBomForSourceProductWithRouteRequirementTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	sourceProductID int64,
	demandProductName string,
	requireProcessRoute bool,
) (latestUsableBomRoute, bool, error) {
	out := latestUsableBomRoute{BomSourceProductID: sourceProductID, ProductName: demandProductName}
	var (
		configBomID, configVersionID, bindingBomID, bindingVersionID int64
	)
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COALESCE(ppc.production_bom_id,0),
			COALESCE(ppc.production_bom_version_id,0),
			COALESCE(pbb.bom_id,0),
			COALESCE(pbb.bom_version_id,0)
		FROM %s.products p
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=p.id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=p.id
		WHERE p.id=$1 AND COALESCE(p.active,true)=true
	`, schema, schema, schema), sourceProductID).Scan(
		&configBomID, &configVersionID, &bindingBomID, &bindingVersionID,
	)
	if err == pgx.ErrNoRows {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	if configBomID > 0 && bindingBomID > 0 && configBomID != bindingBomID {
		return out, true, productionBomConfigurationErrorf("conflicting default production BOM configuration: %s", demandProductName)
	}
	if configVersionID > 0 && bindingVersionID > 0 && configVersionID != bindingVersionID {
		return out, true, productionBomConfigurationErrorf("conflicting default production BOM version configuration: %s", demandProductName)
	}
	explicitBomID := configBomID
	if explicitBomID <= 0 {
		explicitBomID = bindingBomID
	}
	explicitVersionID := configVersionID
	if explicitVersionID <= 0 {
		explicitVersionID = bindingVersionID
	}
	if explicitBomID <= 0 && explicitVersionID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT bom_id FROM %s.production_bom_versions WHERE id=$1`, schema), explicitVersionID).Scan(&explicitBomID); err != nil {
			if err == pgx.ErrNoRows {
				return out, true, productionBomConfigurationErrorf("configured production BOM version no longer exists: %s", demandProductName)
			}
			return out, true, err
		}
	}
	if explicitVersionID > 0 {
		var configuredVersionBomID int64
		var configuredVersionStatus string
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT bom_id,COALESCE(status,'')
			FROM %s.production_bom_versions
			WHERE id=$1
		`, schema), explicitVersionID).Scan(&configuredVersionBomID, &configuredVersionStatus)
		if err == pgx.ErrNoRows {
			return out, true, productionBomConfigurationErrorf("configured production BOM version no longer exists: %s", demandProductName)
		}
		if err != nil {
			return out, true, err
		}
		if explicitBomID > 0 && configuredVersionBomID != explicitBomID {
			return out, true, productionBomConfigurationErrorf("configured production BOM version belongs to another BOM: %s", demandProductName)
		}
		if configuredVersionStatus != "published" {
			return out, true, productionBomConfigurationErrorf("configured production BOM version is not published: %s", demandProductName)
		}
	}

	if explicitBomID > 0 {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT pb.id,COALESCE(pb.code,''),COALESCE(pb.name,'')
			FROM %s.production_boms pb
			WHERE pb.id=$1
			  AND pb.output_product_id=$2
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			`, schema), explicitBomID, sourceProductID).Scan(&out.BomID, &out.BomCode, &out.BomName)
		if err == pgx.ErrNoRows {
			return out, true, productionBomConfigurationErrorf("default production BOM is no longer an active output BOM: %s", demandProductName)
		}
		if err != nil {
			return out, true, err
		}
	} else {
		rows, err := tx.Query(ctx, fmt.Sprintf(`
			SELECT id,COALESCE(code,''),COALESCE(name,''),COALESCE(NULLIF(status,''),'active')
			FROM %s.production_boms
			WHERE output_product_id=$1
			ORDER BY updated_at DESC,id DESC
		`, schema), sourceProductID)
		if err != nil {
			return out, false, err
		}
		defer rows.Close()
		foundAny := false
		activeCount := 0
		for rows.Next() {
			var id int64
			var code, name, status string
			if err := rows.Scan(&id, &code, &name, &status); err != nil {
				return out, false, err
			}
			foundAny = true
			if status == "active" {
				activeCount++
				out.BomID, out.BomCode, out.BomName = id, code, name
			}
		}
		if err := rows.Err(); err != nil {
			return out, false, err
		}
		if !foundAny {
			return out, false, nil
		}
		if activeCount == 0 {
			return out, true, productionBomConfigurationErrorf("production BOM is inactive: %s", demandProductName)
		}
		if activeCount > 1 {
			return out, true, productionBomConfigurationErrorf("multiple active production BOMs found: %s, please set default production BOM", demandProductName)
		}
	}

	var itemCount int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.id,
		       COALESCE(v.version_no,''),
		       COALESCE(v.process_route_id,0),
		       COALESCE(pr.name,''),
		       1::float8,
		       COALESCE(v.material_loss_rate,0)::float8,
		       COALESCE(NULLIF(v.output_qty,0),1)::float8,
		       COALESCE(NULLIF(v.output_unit,''),'unit'),
		       COALESCE((SELECT COUNT(*) FROM %s.production_bom_version_items item WHERE item.version_id=v.id),0)
		FROM %s.production_bom_versions v
		LEFT JOIN %s.process_routes pr ON pr.id=v.process_route_id AND pr.status='active'
		WHERE v.bom_id=$1
		  AND v.status='published'
		  AND ($2::bigint=0 OR v.id=$2)
		ORDER BY v.published_at DESC NULLS LAST,v.created_at DESC,v.id DESC
		LIMIT 1
	`, schema, schema, schema), out.BomID, explicitVersionID).Scan(
		&out.BomVersionID, &out.BomVersionNo, &out.ProcessRouteID, &out.ProcessRouteName,
		&out.YieldRate, &out.BomMaterialLossRate, &out.BomOutputQty, &out.BomOutputUnit,
		&itemCount,
	)
	if err == pgx.ErrNoRows {
		if explicitVersionID > 0 {
			return out, true, productionBomConfigurationErrorf("configured production BOM version is not a usable published version: %s/%s", firstNonEmpty(out.BomName, out.BomCode), demandProductName)
		}
		return out, true, productionBomConfigurationErrorf("latest usable production BOM version not found: %s/%s", firstNonEmpty(out.BomName, out.BomCode), demandProductName)
	}
	if err != nil {
		return out, true, err
	}
	if itemCount <= 0 {
		return out, true, productionBomConfigurationErrorf("production BOM version has no material lines: %s/%s", firstNonEmpty(out.BomName, out.BomCode), out.BomVersionNo)
	}
	if requireProcessRoute && (out.ProcessRouteID <= 0 || strings.TrimSpace(out.ProcessRouteName) == "") {
		return out, true, productionBomMissingRouteConfigurationError(out, demandProductName)
	}
	return out, true, nil
}

func productionBomMissingRouteConfigurationError(resolved latestUsableBomRoute, demandProductName string) error {
	return productionBomConfigurationErrorf(
		"最新可用 BOM 版本未配置工艺路线: %s/%s/%s",
		firstNonEmpty(resolved.BomName, resolved.BomCode),
		resolved.BomVersionNo,
		demandProductName,
	)
}

func resolveLatestUsableBomRouteForProductTx(ctx context.Context, tx pgx.Tx, schema string, productID int64, productName string) (latestUsableBomRoute, error) {
	out := latestUsableBomRoute{ProductID: productID, ProductName: strings.TrimSpace(productName)}
	if out.ProductName == "" {
		out.ProductName = fmt.Sprintf("product#%d", productID)
	}
	var defaultBomID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(ppc.production_bom_id,0), pbb.bom_id, 0)
		FROM %s.products p
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=p.id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=p.id
		WHERE p.id=$1
	`, schema, schema, schema), productID).Scan(&defaultBomID)
	if err != nil && err != pgx.ErrNoRows {
		return out, err
	}
	if defaultBomID > 0 {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT pb.id, COALESCE(pb.code,''), COALESCE(pb.name,''), COALESCE(p.name,'')
			FROM %s.production_boms pb
			LEFT JOIN %s.products p ON p.id=pb.output_product_id
			WHERE pb.id=$1
			  AND pb.output_product_id=$2
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			LIMIT 1
		`, schema, schema), defaultBomID, productID).Scan(&out.BomID, &out.BomCode, &out.BomName, &out.ProductName)
		if err == pgx.ErrNoRows {
			return out, fmt.Errorf("default production BOM is no longer an output BOM: %s", out.ProductName)
		}
		if err != nil {
			return out, err
		}
	} else {
		rows, err := tx.Query(ctx, fmt.Sprintf(`
			SELECT pb.id, COALESCE(pb.code,''), COALESCE(pb.name,''), COALESCE(p.name,'')
			FROM %s.production_boms pb
			LEFT JOIN %s.products p ON p.id=pb.output_product_id
			WHERE pb.output_product_id=$1
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			ORDER BY pb.updated_at DESC, pb.id DESC
		`, schema, schema), productID)
		if err != nil {
			return out, err
		}
		defer rows.Close()
		for rows.Next() {
			var candidate latestUsableBomRoute
			if err := rows.Scan(&candidate.BomID, &candidate.BomCode, &candidate.BomName, &candidate.ProductName); err != nil {
				return out, err
			}
			if out.BomID == 0 {
				out.BomID = candidate.BomID
				out.BomCode = candidate.BomCode
				out.BomName = candidate.BomName
				out.ProductName = candidate.ProductName
			} else {
				return out, fmt.Errorf("multiple active production BOMs found: %s, please set default production BOM", out.ProductName)
			}
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
		if out.BomID <= 0 {
			return out, fmt.Errorf("latest usable production BOM version not found: %s", out.ProductName)
		}
	}
	if strings.TrimSpace(out.ProductName) == "" {
		out.ProductName = fmt.Sprintf("product#%d", productID)
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT v.id,
		       COALESCE(v.version_no,''),
		       COALESCE(v.process_route_id,0),
		       COALESCE(pr.name,''),
		       1::float8
		FROM %s.production_bom_versions v
		LEFT JOIN %s.process_routes pr ON pr.id=v.process_route_id AND pr.status='active'
		WHERE v.bom_id=$1 AND v.status='published'
		ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
		LIMIT 1
	`, schema, schema), out.BomID).Scan(&out.BomVersionID, &out.BomVersionNo, &out.ProcessRouteID, &out.ProcessRouteName, &out.YieldRate)
	if err == pgx.ErrNoRows {
		return out, fmt.Errorf("latest usable production BOM version not found: %s/%s", firstNonEmpty(out.BomName, out.BomCode), out.ProductName)
	}
	if err != nil {
		return out, err
	}
	if out.ProcessRouteID <= 0 || strings.TrimSpace(out.ProcessRouteName) == "" {
		return out, fmt.Errorf("最新可用 BOM 版本未配置工艺路线: %s/%s/%s", firstNonEmpty(out.BomName, out.BomCode), out.BomVersionNo, out.ProductName)
	}
	return out, nil
}

func loadBoundBomVersionIDForProductTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) (int64, error) {
	var versionID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(output_bom.bom_version_id, 0)
		FROM %s.products p
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=p.id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=p.id
		LEFT JOIN LATERAL (
			SELECT latest.id AS bom_version_id
			FROM %s.production_boms pb
			JOIN LATERAL (
				SELECT v.id, v.published_at, v.created_at
				FROM %s.production_bom_versions v
				WHERE v.bom_id=pb.id
				  AND v.status='published'
				  AND EXISTS (SELECT 1 FROM %s.production_bom_version_items item WHERE item.version_id=v.id)
				ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
				LIMIT 1
			) latest ON true
			WHERE pb.output_product_id=p.id
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			ORDER BY CASE WHEN pb.id=COALESCE(NULLIF(ppc.production_bom_id,0), pbb.bom_id, 0) THEN 0 ELSE 1 END,
			         latest.published_at DESC NULLS LAST, latest.created_at DESC, latest.id DESC, pb.id DESC
			LIMIT 1
		) output_bom ON true
		WHERE p.id=$1
	`, schema, schema, schema, schema, schema, schema), productID).Scan(&versionID)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return versionID, err
}

func loadProductProductionConfigSnapshotForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) ([]byte, error) {
	var raw string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		WITH config AS (
			SELECT ppc.product_id,
				       COALESCE(ppc.production_bom_id,0) AS production_bom_id,
				       COALESCE(ppc.production_bom_version_id,0) AS production_bom_version_id,
				       COALESCE(ppc.process_route_id,0) AS process_route_id,
				       COALESCE(ppc.industry_field_template_id,0) AS industry_field_template_id,
			       0::float8 AS expected_loss_rate,
			       COALESCE(ppc.note,'') AS note
			FROM %[1]s.product_production_configs ppc
			WHERE ppc.product_id=$1
		),
		templates AS (
			SELECT selected.product_id,
			       jsonb_agg(selected.template_id ORDER BY selected.sort_order, selected.template_id) AS template_ids_json
			FROM %[1]s.product_production_config_industry_templates selected
			WHERE selected.product_id=$1
			GROUP BY selected.product_id
		),
		fields AS (
			SELECT ppcf.product_id,
			       jsonb_agg(jsonb_build_object(
			         'field_key', ppcf.field_key,
			         'label', ppcf.label,
			         'field_type', ppcf.field_type,
			         'unit', ppcf.unit,
			         'value_text', ppcf.value_text,
				         'value_number', ppcf.value_number,
				         'value_bool', ppcf.value_bool,
				         'template_field_key', COALESCE(ppcf.template_field_key,''),
				         'required', COALESCE(ppcf.required,false),
				         'options_json', COALESCE(ppcf.options_json, '[]'::jsonb),
				         'show_in_price_list', ppcf.show_in_price_list,
			         'sort_order', ppcf.sort_order
			       ) ORDER BY ppcf.sort_order, ppcf.id) AS fields_json
			FROM %[1]s.product_production_config_fields ppcf
			WHERE ppcf.product_id=$1
			GROUP BY ppcf.product_id
		)
		SELECT COALESCE(jsonb_build_object(
			'product_id', c.product_id,
			'production_bom_id', c.production_bom_id,
				'production_bom_version_id', c.production_bom_version_id,
				'process_route_id', c.process_route_id,
				'industry_field_template_id', c.industry_field_template_id,
				'industry_field_template_ids', COALESCE(t.template_ids_json, CASE WHEN c.industry_field_template_id > 0 THEN jsonb_build_array(c.industry_field_template_id) ELSE '[]'::jsonb END),
				'expected_loss_rate', c.expected_loss_rate,
			'note', c.note,
			'fields', COALESCE(f.fields_json, '[]'::jsonb)
		), '{}'::jsonb)::text
		FROM config c
		LEFT JOIN templates t ON t.product_id=c.product_id
		LEFT JOIN fields f ON f.product_id=c.product_id
	`, schema), productID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return []byte("{}"), nil
	}
	if err != nil {
		if strings.Contains(err.Error(), "product_production_configs") {
			return []byte("{}"), nil
		}
		return nil, err
	}
	return []byte(raw), nil
}

func loadProcessRouteSnapshotByIDTx(ctx context.Context, tx pgx.Tx, schema string, routeID int64, productID int64) (*processTemplateSnapshot, []byte, error) {
	if routeID <= 0 {
		return nil, nil, nil
	}
	var snapshot processTemplateSnapshot
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT pr.id, pr.name, pr.default_equipment, pr.default_minutes
		FROM %[1]s.process_routes pr
		WHERE pr.id=$1 AND pr.status='active'
		LIMIT 1
	`, schema), routeID).Scan(&snapshot.ID, &snapshot.Name, &snapshot.DefaultEquipment, &snapshot.DefaultMinutes)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	snapshot.Source = "process_route"
	snapshot.RouteID = snapshot.ID
	snapshot.RouteName = snapshot.Name
	snapshot.ProductID = productID
	snapshot.DefaultEquipment = ""
	snapshot.DefaultMinutes = 0
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT pro.id,pro.seq,pro.operation_id,0::bigint,0::bigint,
		       COALESCE(NULLIF(mo.name,''), pro.operation),''::text,''::text,
		       ''::text,0,
		       0::float8,
		       ''::text,
		       0,
		       0::float8,
		       0,
		       0,
		       0::float8,
		       pro.records_loss,
		       COALESCE(mo.note,''),
		       COALESCE(pro.quality_checklist_json,'[]'::jsonb)::text,COALESCE(pro.execution_json,'{}'::jsonb)::text
		FROM %[1]s.process_route_operations pro
		LEFT JOIN %[1]s.manufacturing_operations mo ON mo.id=pro.operation_id
		WHERE pro.route_id=$1
		ORDER BY pro.seq, pro.id
	`, schema), snapshot.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var op processSnapshotOperation
		if err := rows.Scan(
			&op.StepID, &op.Seq, &op.OperationID, &op.WorkstationID, &op.WorkstationCapacityID,
			&op.Operation, &op.Workstation, &op.WorkstationCapacityName, &op.DefaultEquipment, &op.DefaultMinutes,
			&op.BatchSizeQty, &op.BatchSizeUnit, &op.StandardMinutes, &op.HourlyRate, &op.PlannedBatchCount, &op.PlannedMinutes, &op.PlannedOperationCost,
			&op.RecordsLoss, &op.ProcessRequirement, &op.QualityChecklistJSON, &op.ExecutionJSON,
		); err != nil {
			return nil, nil, err
		}
		op = routeSequenceOnlyOperation(op)
		op.ParameterSchemaJSON = "{}"
		snapshot.Operations = append(snapshot.Operations, op)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	snapshot.YieldRate = 1
	b, err := json.Marshal(snapshot)
	if err != nil {
		return nil, nil, err
	}
	return &snapshot, b, nil
}

func routeSequenceOnlyOperation(op processSnapshotOperation) processSnapshotOperation {
	op.WorkstationID = 0
	op.WorkstationCapacityID = 0
	op.Workstation = ""
	op.WorkstationCapacityName = ""
	op.DefaultEquipment = ""
	op.DefaultMinutes = 0
	op.BatchSizeQty = 0
	op.BatchSizeUnit = ""
	op.StandardMinutes = 0
	op.HourlyRate = 0
	op.CostMethod = "time"
	op.PieceRate = 0
	op.PlannedBatchCount = 0
	op.PlannedMinutes = 0
	op.PlannedOperationCost = 0
	return op
}

func createWorkOrderForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, batchID string, productID int64, productName string, specG int64, plannedG int64, materialSnapshot []byte, operationTemplateID int64, quantity legacyWorkOrderQuantitySnapshot) (int64, error) {
	var processSnapshot *processTemplateSnapshot
	var processSnapshotJSON []byte
	var err error
	if strings.TrimSpace(quantity.FrozenRoute) != "" {
		processSnapshotJSON = []byte(quantity.FrozenRoute)
		var frozen processTemplateSnapshot
		if err = json.Unmarshal(processSnapshotJSON, &frozen); err != nil {
			return 0, fmt.Errorf("冻结工艺路线无效：%w", err)
		}
		processSnapshot = &frozen
	} else {
		processSnapshot, processSnapshotJSON, err = loadProcessRouteSnapshotForWorkOrderTx(ctx, tx, schema, productID)
		if err != nil {
			return 0, err
		}
		if processSnapshot == nil {
			processSnapshot, processSnapshotJSON, err = loadActiveProcessTemplateSnapshotTx(ctx, tx, schema, productID)
			if err != nil {
				return 0, err
			}
		}
	}
	processTemplateID := int64(0)
	processTemplateName := ""
	if processSnapshot != nil {
		processTemplateID = processSnapshot.ID
		processTemplateName = processSnapshot.Name
	}
	if err := validateLegacyPieceCostQuantity(processSnapshot, quantity.SalesSpecCount); err != nil {
		return 0, err
	}
	salesSpecSnapshotJSON, err := freezeProductionPlanSalesSpecSnapshot(
		quantity.SalesSpecSnapshotJSON,
		quantity.SalesSpecCount,
		quantity.PlannedInventoryQty,
	)
	if err != nil {
		return 0, err
	}
	if len(processSnapshotJSON) == 0 {
		processSnapshotJSON = []byte(`{"yield_rate":1}`)
	}
	customerProductSnapshot, err := loadCustomerProductSnapshotForWorkOrderTx(ctx, tx, schema, runningItemID, productID, specG)
	if err != nil {
		return 0, err
	}
	if len(customerProductSnapshot) == 0 {
		customerProductSnapshot = []byte("[]")
	}
	productionConfigSnapshot, err := loadProductProductionConfigSnapshotForWorkOrderTx(ctx, tx, schema, productID)
	if err != nil {
		return 0, err
	}
	if len(productionConfigSnapshot) == 0 {
		productionConfigSnapshot = []byte("{}")
	}
	bomVersionID := quantity.BomVersionID
	if bomVersionID <= 0 {
		bomVersionID, err = loadBoundBomVersionIDForProductTx(ctx, tx, schema, productID)
		if err != nil {
			return 0, err
		}
	}

	var workOrderID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE running_item_id=$1 FOR UPDATE`, schema), runningItemID).Scan(&workOrderID)
	if err == nil {
		var policy string
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT material_consumption_policy FROM %s.work_orders WHERE id=$1`, schema), workOrderID).Scan(&policy); err != nil {
			return 0, err
		}
		if policy == "bom_start_v1" {
			return 0, fmt.Errorf("已冻结的新策略工单不能通过旧流程重置配方或路线")
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.work_orders
			SET status='running',
			    batch_id=$2,
			    product_id=$3,
			    product_name=$4,
			    spec_g=$5,
			    planned_g=$6,
			    material_snapshot=$7,
			    bom_version_id=$8,
			    operation_template_id=$9,
			    process_template_id=$10,
			    process_template_name=$11,
			    process_snapshot_json=$12,
			    production_config_snapshot_json=$13,
			    customer_product_snapshot_json=$14,
			    parent_product_id=$15,
			    sales_spec_count=$16,
			    inventory_qty_per_sales_unit=$17,
			    inventory_unit=$18,
			    planned_inventory_qty=$19,
			    sales_spec_snapshot_json=$20::jsonb,
			    planned_output_g=$21,
			    order_nos=$22
			WHERE id=$1
		`, schema), workOrderID, batchID, productID, productName, specG, plannedG, materialSnapshot, bomVersionID, operationTemplateID, processTemplateID, processTemplateName, processSnapshotJSON, productionConfigSnapshot, customerProductSnapshot,
			quantity.ParentProductID, quantity.SalesSpecCount, quantity.InventoryQtyPerSalesUnit, quantity.InventoryUnit,
			quantity.PlannedInventoryQty, salesSpecSnapshotJSON, quantity.PlannedOutputG, quantity.OrderNos); err != nil {
			return 0, err
		}
	} else if err == pgx.ErrNoRows {
		if err = requireBOMStartEnabled(); err != nil {
			return 0, err
		}
		if issues := newWorkOrderBOMIssues(bomVersionID, string(materialSnapshot)); len(issues) > 0 {
			return 0, fmt.Errorf("%s", issues[0].Message)
		}
		if strings.TrimSpace(quantity.InventoryUnit) == "" {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(NULLIF(variant.inventory_unit,''),NULLIF(version.output_unit,''),'') FROM %[1]s.production_bom_versions version LEFT JOIN %[1]s.production_bom_version_variants variant ON variant.id=$2 AND variant.version_id=version.id WHERE version.id=$1`, schema), bomVersionID, quantity.BomVariantID).Scan(&quantity.InventoryUnit); err != nil {
				return 0, err
			}
		}
		frozenRoute, routeErr := freezeBOMStartRoute(string(processSnapshotJSON), quantity.InventoryUnit, "finished_goods")
		if routeErr != nil {
			return 0, routeErr
		}
		processSnapshotJSON = []byte(frozenRoute)
		if err = json.Unmarshal(processSnapshotJSON, &processSnapshot); err != nil {
			return 0, err
		}

		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.work_orders(
				work_order_no,running_item_id,batch_id,product_id,product_name,spec_g,planned_g,status,bom_spec_id,bom_variant_id,
				material_snapshot,bom_version_id,operation_template_id,process_template_id,process_template_name,process_snapshot_json,
				production_config_snapshot_json,customer_product_snapshot_json,
				parent_product_id,sales_spec_count,inventory_qty_per_sales_unit,inventory_unit,planned_inventory_qty,
				sales_spec_snapshot_json,planned_output_g,order_nos,material_consumption_policy,created_at
			)
			VALUES($1,$2,$3,$4,$5,$6,$7,'running',$24,$25,$8,$9,$10,$11,$12,$13,$14,$15,
			       $16,$17,$18,$19,$20,$21::jsonb,$22,$23,'bom_start_v1',now())
			RETURNING id
		`, schema), workOrderNo(runningItemID), runningItemID, batchID, productID, productName, specG, plannedG,
			materialSnapshot, bomVersionID, operationTemplateID, processTemplateID, processTemplateName,
			processSnapshotJSON, productionConfigSnapshot, customerProductSnapshot,
			quantity.ParentProductID, quantity.SalesSpecCount, quantity.InventoryQtyPerSalesUnit, quantity.InventoryUnit,
			quantity.PlannedInventoryQty, salesSpecSnapshotJSON, quantity.PlannedOutputG, quantity.OrderNos, quantity.BomSpecID, quantity.BomVariantID,
		).Scan(&workOrderID); err != nil {
			return 0, err
		}
	} else {
		return 0, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.job_cards WHERE work_order_id=$1`, schema), workOrderID); err != nil {
		return 0, err
	}

	if processSnapshot != nil && len(processSnapshot.Operations) > 0 {
		for _, op := range processSnapshot.Operations {
			metrics := plannedJobCardMetrics(op, plannedG, quantity.SalesSpecCount)
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.job_cards(
					work_order_id,sequence_no,operation_id,workstation_id,operation,workstation,
					workstation_capacity_id,workstation_capacity_name,batch_size_qty,batch_size_unit,
					planned_batch_count,planned_minutes,hourly_rate,cost_method,piece_rate,planned_operation_cost,
					status,planned_input_qty,records_loss,parameter_schema_json
				)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'pending',$17,$18,$19::jsonb)
			`, schema), workOrderID, op.Seq, op.OperationID, op.WorkstationID, op.Operation, op.Workstation, op.WorkstationCapacityID, op.WorkstationCapacityName, op.BatchSizeQty, op.BatchSizeUnit, metrics.PlannedBatchCount, metrics.PlannedMinutes, op.HourlyRate, normalizeProductionCostMethod(op.CostMethod), op.PieceRate, metrics.PlannedOperationCost, plannedG, op.RecordsLoss, defaultJSONObject(op.ParameterSchemaJSON)); err != nil {
				return 0, err
			}
		}
	} else {
		steps, err := loadOperationTemplateStepsTx(ctx, tx, schema, operationTemplateID)
		if err != nil {
			return 0, err
		}
		if len(steps) == 0 {
			steps = defaultOperationTemplateSteps()
		}
		for _, step := range steps {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.job_cards(
					work_order_id,sequence_no,operation,workstation,status,
					planned_input_qty,records_loss,operation_template_step_id,cost_type,cost_rate
				)
				VALUES($1,$2,$3,$4,'pending',$5,$6,$7,$8,$9)
			`, schema), workOrderID, step.Position, step.Operation, step.Workstation, plannedG, true, step.ID, step.CostType, step.CostRate); err != nil {
				return 0, err
			}
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.work_orders w SET operation_material_bindings=COALESCE((SELECT bindings FROM %[1]s.production_bom_operation_bindings WHERE bom_version_id=w.bom_version_id AND bom_variant_id=w.bom_variant_id),'{}'::jsonb) WHERE w.id=$1`, schema), workOrderID); err != nil {
		return 0, err
	}
	if err := bindPurchaseProcessingJobTx(ctx, tx, schema, workOrderID, productID, bomVersionID, quantity.BomVariantID, quantity.PlannedInventoryQty, salesSpecSnapshotJSON); err != nil {
		return 0, err
	}
	if _, err := assignDefaultLeadsToPendingJobCardsTx(ctx, tx, schema, workOrderID); err != nil {
		return 0, err
	}
	return workOrderID, nil
}

func loadCustomerProductSnapshotForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, productID int64, specG int64) ([]byte, error) {
	var raw string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		WITH running AS (
			SELECT string_to_array(replace(COALESCE(order_nos,''),' ',''), ',') AS order_nos
			FROM %[1]s.produce_running_items
			WHERE id=$1
		),
		lines AS (
			SELECT DISTINCT
			       o.order_no,
			       COALESCE(o.customer_id,0) AS customer_id,
			       COALESCE(oi.customer_product_alias_id,0) AS customer_product_alias_id,
			       COALESCE(oi.customer_product_display_name_snapshot,'') AS customer_product_display_name_snapshot,
			       COALESCE(oi.customer_item_code_snapshot,'') AS customer_item_code_snapshot,
			       COALESCE(oi.product_code_snapshot,'') AS product_code_snapshot,
			       COALESCE(oi.product_name_snapshot,'') AS product_name_snapshot
			FROM %[1]s.order_items oi
			JOIN %[1]s.orders o ON o.id=oi.order_id
			JOIN running r ON o.order_no = ANY(r.order_nos)
			CROSS JOIN LATERAL (
				SELECT COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint AS spec_g
			) spec
			WHERE COALESCE(oi.product_id,0)=$2
			  AND spec.spec_g=$3
			  AND (
			    COALESCE(oi.customer_product_alias_id,0)>0
			    OR COALESCE(oi.customer_product_display_name_snapshot,'')<>''
			    OR COALESCE(oi.product_name_snapshot,'')<>''
			  )
		)
		SELECT COALESCE(jsonb_agg(jsonb_build_object(
			'order_no', order_no,
			'customer_id', customer_id,
			'customer_product_alias_id', customer_product_alias_id,
			'customer_product_display_name_snapshot', customer_product_display_name_snapshot,
			'customer_item_code_snapshot', customer_item_code_snapshot,
			'product_code_snapshot', product_code_snapshot,
			'product_name_snapshot', product_name_snapshot
		)), '[]'::jsonb)::text
		FROM lines
	`, schema), runningItemID, productID, specG).Scan(&raw)
	if err != nil {
		if strings.Contains(err.Error(), "customer_product_alias_id") || strings.Contains(err.Error(), "customer_product_display_name_snapshot") {
			return []byte("[]"), nil
		}
		return nil, err
	}
	return []byte(raw), nil
}

func completeWorkOrderForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, actualCost float64, actualInputQty int64, actualOutputQty int64, operator string) error {
	var workOrderID int64
	var productionPlanID int64
	var outputType string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET status='completed', actual_cost=$2, completed_at=now()
		WHERE running_item_id=$1
		RETURNING id,production_plan_id,COALESCE(output_type,'product')
	`, schema), runningItemID, actualCost).Scan(&workOrderID, &productionPlanID, &outputType); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	if err := reconcilePurchaseProcessingJobTx(ctx, tx, schema, workOrderID, operator); err != nil {
		return err
	}
	// Material cards report actual quantities in the material unit, while receipts use grams.
	// Preserve the operation records instead of replacing them with canonical receipt totals.
	if outputType != "material" {
		actualLossQty := 0.0
		actualLossRate := 0.0
		if actualInputQty > 0 {
			lossQty, lossRate, err := productiondomain.ActualLossMetrics(float64(actualInputQty), float64(actualOutputQty))
			if err != nil {
				return err
			}
			actualLossQty = lossQty
			actualLossRate = lossRate
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.job_cards
		SET actual_input_qty=$2,
		    actual_output_qty=$3,
		    actual_loss_qty=$4,
		    actual_loss_rate=$5,
		    operator=COALESCE(NULLIF(operator,''),$6)
		WHERE status <> 'completed' AND id = COALESCE(
			(SELECT id FROM %s.job_cards WHERE work_order_id=$1 AND records_loss=true ORDER BY sequence_no DESC, id DESC LIMIT 1),
			(SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY sequence_no DESC, id DESC LIMIT 1)
		)
	`, schema, schema, schema), workOrderID, actualInputQty, actualOutputQty, actualLossQty, actualLossRate, operator); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.job_cards
		SET status='completed',
		    completed_at=now(),
		    operator=COALESCE(NULLIF(operator,''),$2)
		WHERE work_order_id=$1 AND status <> 'completed'
	`, schema), workOrderID, operator); err != nil {
		return err
	}
	summary, err := operationSummaryJSONForWorkOrderTx(ctx, tx, schema, workOrderID)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET operation_summary_json=$2::jsonb WHERE id=$1`, schema), workOrderID, summary); err != nil {
		return err
	}
	if productionPlanID > 0 {
		return completeProductionPlanIfAllWorkOrdersDoneTx(ctx, tx, schema, productionPlanID, operator)
	}
	return nil
}

func completeProductionPlanIfAllWorkOrdersDoneTx(ctx context.Context, tx pgx.Tx, schema string, productionPlanID int64, operator string) error {
	var status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.production_plans WHERE id=$1 FOR UPDATE`, schema), productionPlanID).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	if status == "completed" || status == "cancelled" {
		return nil
	}
	var remaining int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(1)
		FROM %s.work_orders
		WHERE production_plan_id=$1 AND status <> 'completed'
	`, schema), productionPlanID).Scan(&remaining); err != nil {
		return err
	}
	if remaining > 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_plans
		SET status='completed', completed_at=now()
		WHERE id=$1 AND status <> 'completed'
	`, schema), productionPlanID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "production_plan", &productionPlanID, "complete", postgresinfra.StrPtr("status"), postgresinfra.StrPtr(status), postgresinfra.StrPtr("completed"), postgresinfra.AuditMeta{"all_work_orders_completed": true})
}

func cancelWorkOrderForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, operator string) error {
	var workOrderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET status='cancelled', completed_at=now()
		WHERE running_item_id=$1
		RETURNING id
	`, schema), runningItemID).Scan(&workOrderID); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.job_cards
		SET status='cancelled', completed_at=now(), operator=COALESCE(NULLIF(operator,''),$2)
		WHERE work_order_id=$1 AND status <> 'completed'
	`, schema), workOrderID, operator)
	if err != nil {
		return err
	}
	return releaseMaterialReservationsForRunningItemTx(ctx, tx, schema, runningItemID)
}

func loadProcessRouteSnapshotForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) (*processTemplateSnapshot, []byte, error) {
	var snapshot processTemplateSnapshot
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT pr.id, pr.name, pr.default_equipment, pr.default_minutes
		FROM %[1]s.product_production_configs ppc
		JOIN %[1]s.process_routes pr ON pr.id=ppc.process_route_id
		WHERE ppc.product_id=$1
		  AND COALESCE(ppc.process_route_id,0)>0
		  AND pr.status='active'
		LIMIT 1
	`, schema), productID).Scan(&snapshot.ID, &snapshot.Name, &snapshot.DefaultEquipment, &snapshot.DefaultMinutes)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil, nil
		}
		if strings.Contains(err.Error(), "process_routes") || strings.Contains(err.Error(), "product_production_configs") {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	snapshot.Source = "process_route"
	snapshot.RouteID = snapshot.ID
	snapshot.RouteName = snapshot.Name
	snapshot.ProductID = productID
	snapshot.DefaultEquipment = ""
	snapshot.DefaultMinutes = 0
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT pro.seq,pro.operation_id,0::bigint,0::bigint,
		       COALESCE(NULLIF(mo.name,''), pro.operation),''::text,''::text,
		       ''::text,0,
		       0::float8,
		       ''::text,
		       0,
		       0::float8,
		       0,
		       0,
		       0::float8,
		       pro.records_loss,
		       COALESCE(mo.note,''),
		       COALESCE(pro.quality_checklist_json,'[]'::jsonb)::text,COALESCE(pro.execution_json,'{}'::jsonb)::text
		FROM %[1]s.process_route_operations pro
		LEFT JOIN %[1]s.manufacturing_operations mo ON mo.id=pro.operation_id
		WHERE pro.route_id=$1
		ORDER BY pro.seq, pro.id
	`, schema), snapshot.ID)
	if err != nil {
		if strings.Contains(err.Error(), "process_route_operations") {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var op processSnapshotOperation
		if err := rows.Scan(
			&op.Seq, &op.OperationID, &op.WorkstationID, &op.WorkstationCapacityID,
			&op.Operation, &op.Workstation, &op.WorkstationCapacityName, &op.DefaultEquipment, &op.DefaultMinutes,
			&op.BatchSizeQty, &op.BatchSizeUnit, &op.StandardMinutes, &op.HourlyRate, &op.PlannedBatchCount, &op.PlannedMinutes, &op.PlannedOperationCost,
			&op.RecordsLoss, &op.ProcessRequirement, &op.QualityChecklistJSON, &op.ExecutionJSON,
		); err != nil {
			return nil, nil, err
		}
		op = routeSequenceOnlyOperation(op)
		op.ParameterSchemaJSON = "{}"
		snapshot.Operations = append(snapshot.Operations, op)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	snapshot.YieldRate = 1
	b, err := json.Marshal(snapshot)
	if err != nil {
		return nil, nil, err
	}
	return &snapshot, b, nil
}

func loadActiveProcessTemplateSnapshotTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) (*processTemplateSnapshot, []byte, error) {
	var snapshot processTemplateSnapshot
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT pt.id,pt.name,pt.product_id,COALESCE(p.name,''),
		       pt.bom_version_id,COALESCE(bv.version_no,''),
		       pt.industry_template_id,COALESCE(ift.name,''),
		       pt.default_equipment,pt.default_minutes,
		       COALESCE(pt.key_params_json,'{}'::jsonb)::text
		FROM %[1]s.process_templates pt
		LEFT JOIN %[1]s.products p ON p.id=pt.product_id
		LEFT JOIN %[1]s.bom_versions bv ON bv.id=pt.bom_version_id
		LEFT JOIN %[1]s.industry_field_templates ift ON ift.id=pt.industry_template_id
		WHERE pt.product_id=$1 AND pt.status='active'
		ORDER BY pt.updated_at DESC, pt.id DESC
		LIMIT 1
	`, schema), productID).Scan(
		&snapshot.ID,
		&snapshot.Name,
		&snapshot.ProductID,
		&snapshot.ProductName,
		&snapshot.BomVersionID,
		&snapshot.BomVersionNo,
		&snapshot.IndustryTemplateID,
		&snapshot.IndustryTemplateName,
		&snapshot.DefaultEquipment,
		&snapshot.DefaultMinutes,
		&snapshot.KeyParamsJSON,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil, nil
		}
		if strings.Contains(err.Error(), "process_templates") {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	snapshot.Source = "process_template"
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT pto.seq,pto.operation_id,pto.workstation_id,COALESCE(pto.workstation_capacity_id,0),
		       pto.operation,pto.workstation,COALESCE(pto.workstation_capacity_name,''),
		       pto.default_equipment,pto.default_minutes,
		       COALESCE(pto.batch_size_qty,0)::float8,
		       COALESCE(pto.batch_size_unit,''),
		       COALESCE(pto.standard_minutes,0),
		       COALESCE(pto.hourly_rate,0)::float8,
		       COALESCE(NULLIF(pto.cost_method,''),'time'),
		       COALESCE(pto.piece_rate,0)::float8,
		       COALESCE(pto.planned_batch_count,0),
		       COALESCE(pto.planned_minutes,0),
		       COALESCE(pto.planned_operation_cost,0)::float8,
		       pto.records_loss,
		       COALESCE(pto.parameter_schema_json,'{}'::jsonb)::text,
		       COALESCE(pto.quality_checklist_json,'[]'::jsonb)::text,
		       COALESCE(mo.note,'')
		FROM %s.process_template_operations pto
		LEFT JOIN %s.manufacturing_operations mo ON mo.id=pto.operation_id
		WHERE pto.template_id=$1
		ORDER BY pto.seq, pto.id
	`, schema, schema), snapshot.ID)
	if err != nil {
		if strings.Contains(err.Error(), "process_template_operations") {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var op processSnapshotOperation
		if err := rows.Scan(
			&op.Seq, &op.OperationID, &op.WorkstationID, &op.WorkstationCapacityID,
			&op.Operation, &op.Workstation, &op.WorkstationCapacityName, &op.DefaultEquipment, &op.DefaultMinutes,
			&op.BatchSizeQty, &op.BatchSizeUnit, &op.StandardMinutes, &op.HourlyRate, &op.CostMethod, &op.PieceRate, &op.PlannedBatchCount, &op.PlannedMinutes, &op.PlannedOperationCost,
			&op.RecordsLoss, &op.ParameterSchemaJSON, &op.QualityChecklistJSON, &op.ProcessRequirement,
		); err != nil {
			return nil, nil, err
		}
		snapshot.Operations = append(snapshot.Operations, op)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	snapshot.YieldRate = 1
	b, err := json.Marshal(snapshot)
	if err != nil {
		return nil, nil, err
	}
	return &snapshot, b, nil
}

func defaultJSONObject(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || obj == nil {
		return "{}"
	}
	return raw
}

func operationSummaryJSONForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64) (string, error) {
	var raw string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(jsonb_agg(jsonb_build_object(
			'id', id,
			'sequence_no', sequence_no,
			'operation_id', operation_id,
			'workstation_id', workstation_id,
			'operation', operation,
			'workstation', workstation,
			'workstation_capacity_id', workstation_capacity_id,
			'workstation_capacity_name', workstation_capacity_name,
			'batch_size_qty', batch_size_qty,
			'custom_batch_size_qty', custom_batch_size_qty,
			'scheduling_mode', scheduling_mode, 'throughput_per_hour', throughput_per_hour, 'planned_seconds', planned_seconds,
			'standard_minutes', CASE WHEN planned_batch_count>0 THEN planned_minutes/planned_batch_count ELSE 0 END,
			'batch_size_unit', batch_size_unit,
			'planned_batch_count', planned_batch_count,
			'planned_minutes', planned_minutes,
			'hourly_rate', hourly_rate,
			'cost_method', COALESCE(NULLIF(cost_method,''),'time'),
			'piece_rate', piece_rate,
			'planned_operation_cost', planned_operation_cost,
			'actual_minutes', actual_minutes,
			'actual_operation_cost', actual_operation_cost,
			'status', status,
			'records_loss', records_loss,
			'planned_input_qty', planned_input_qty,
			'actual_input_qty', actual_input_qty,
			'actual_output_qty', actual_output_qty,
			'actual_loss_qty', actual_loss_qty,
			'actual_loss_rate', actual_loss_rate,
			'loss_reason', loss_reason,
			'exception_reason', exception_reason
		) ORDER BY sequence_no, id), '[]'::jsonb)::text
		FROM %s.job_cards
		WHERE work_order_id=$1
	`, schema), workOrderID).Scan(&raw)
	if err != nil {
		return "", err
	}
	return raw, nil
}

func recordBatchCostForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, finishedTotalG int64) (float64, error) {
	if err := lockProductionFinancePeriodTx(ctx, tx, schema); err != nil {
		return 0, err
	}
	var materialCost float64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(
			CASE
				WHEN l.deduct_g > 0 THEN (l.deduct_g::numeric / 1000.0) * COALESCE(NULLIF(mb.unit_cost,0), NULLIF(m.purchase_price,0), 0)
				WHEN l.deduct_units > 0 THEN l.deduct_units::numeric * COALESCE(NULLIF(m.purchase_price,0), 0)
				ELSE 0
			END
		),0)
		FROM %s.material_consumption_logs l
		LEFT JOIN %s.material_batches mb ON mb.id=l.material_batch_id
		LEFT JOIN %s.materials m ON m.id=l.material_id
		WHERE l.running_item_id=$1
	`, schema, schema, schema), r.ID).Scan(&materialCost)
	if err != nil && strings.Contains(err.Error(), "material_batches") {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(
				CASE
					WHEN l.deduct_g > 0 THEN (l.deduct_g::numeric / 1000.0) * COALESCE(NULLIF(m.purchase_price,0), 0)
					WHEN l.deduct_units > 0 THEN l.deduct_units::numeric * COALESCE(NULLIF(m.purchase_price,0), 0)
					ELSE 0
				END
			),0)
			FROM %s.material_consumption_logs l
			LEFT JOIN %s.materials m ON m.id=l.material_id
			WHERE l.running_item_id=$1
		`, schema, schema), r.ID).Scan(&materialCost)
	}
	if err != nil {
		return 0, err
	}
	var operationCost float64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(CASE
			WHEN COALESCE(jc.actual_operation_cost,0) > 0
				THEN COALESCE(jc.actual_operation_cost,0)
			WHEN COALESCE(jc.planned_operation_cost,0) > 0
				THEN COALESCE(jc.planned_operation_cost,0)
			WHEN COALESCE(NULLIF(jc.cost_type,''),'fixed') IN ('per_kg_input','per_input_kg')
				THEN COALESCE(jc.cost_rate,0) * COALESCE(NULLIF(ri.input_g,0), $2)::numeric / 1000.0
			WHEN COALESCE(NULLIF(jc.cost_type,''),'fixed') IN ('per_kg_output','per_finished_kg','per_kg')
				THEN COALESCE(jc.cost_rate,0) * $2::numeric / 1000.0
			WHEN COALESCE(NULLIF(jc.cost_type,''),'fixed') IN ('fixed','per_unit','per_quote_unit')
				THEN COALESCE(jc.cost_rate,0)
			ELSE 0
		END),0)::float8
		FROM %s.work_orders wo
		JOIN %s.job_cards jc ON jc.work_order_id=wo.id
		LEFT JOIN %s.produce_running_items ri ON ri.id=wo.running_item_id
		WHERE wo.running_item_id=$1
	`, schema, schema, schema), r.ID, finishedTotalG).Scan(&operationCost); err != nil {
		return 0, err
	}
	totalCost := materialCost + operationCost
	unitCost := 0.0
	if finishedTotalG > 0 {
		unitCost = totalCost / (float64(finishedTotalG) / 1000.0)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_batch_costs(running_item_id,batch_id,product_name,material_cost,operation_cost,total_cost,finished_g,unit_cost_per_kg,created_at,cost_updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,now(),now())
		ON CONFLICT (running_item_id) DO UPDATE SET
			material_cost=excluded.material_cost,
			operation_cost=excluded.operation_cost,
			total_cost=excluded.total_cost,
			finished_g=excluded.finished_g,
			unit_cost_per_kg=excluded.unit_cost_per_kg,
			cost_updated_at=now()
	`, schema), r.ID, r.BatchID, r.Product, materialCost, operationCost, totalCost, finishedTotalG, unitCost)
	if err != nil {
		return 0, err
	}
	unavailable, err := legacyRunCostUnavailableTx(ctx, tx, schema, r.ID)
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_batch_costs SET cost_unavailable=$2 WHERE running_item_id=$1`, schema), r.ID, unavailable); err != nil {
		return 0, err
	}
	if unavailable {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_batches SET cost_unavailable=true WHERE source_doc_type='production_run' AND source_doc_id=$1`, schema), r.ID); err != nil {
			return 0, err
		}
	}
	return totalCost, nil
}

func legacyRunCostUnavailableTx(ctx context.Context, tx pgx.Tx, schema string, runID int64) (bool, error) {
	var unavailable bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(
 SELECT 1 FROM %[1]s.material_consumption_logs l
 LEFT JOIN %[1]s.material_batches mb ON mb.id=l.material_batch_id
 LEFT JOIN %[1]s.stock_batches sb ON l.material_batch_id=0 AND sb.batch_code=l.material_batch_code
 WHERE l.running_item_id=$1 AND (l.deduct_g>0 OR l.deduct_units>0)
 AND (COALESCE((to_jsonb(mb)->>'cost_unavailable')::boolean,false) OR COALESCE((to_jsonb(sb)->>'cost_unavailable')::boolean,false))
 UNION ALL SELECT 1 FROM %[1]s.production_operation_events e JOIN %[1]s.work_orders wo ON wo.id=e.work_order_id
 WHERE wo.running_item_id=$1 AND e.status='posted' AND COALESCE((e.payload->>'cost_unavailable')::boolean,false)
 )`, schema), runID).Scan(&unavailable)
	return unavailable, err
}

func (r Repository) ListWorkOrders(ctx context.Context, query productionapp.WorkOrderQuery) ([]productionapp.WorkOrderRow, error) {
	args := []any{}
	where := "1=1"
	if query.CustomerID > 0 {
		args = append(args, query.CustomerID)
		where += fmt.Sprintf(" AND wo.customer_id=$%d", len(args))
	}
	if query.ProductionPlanID > 0 {
		args = append(args, query.ProductionPlanID)
		where += fmt.Sprintf(" AND wo.production_plan_id=$%d", len(args))
	}
	if query.ID > 0 {
		args = append(args, query.ID)
		where += fmt.Sprintf(" AND wo.id=$%d", len(args))
	}
	if query.Status != "" {
		args = append(args, query.Status)
		where += fmt.Sprintf(" AND wo.status=$%d", len(args))
	}
	args = append(args, query.Limit)
	limitArg := len(args)
	machines, err := r.ListMachines(ctx, true)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT wo.id,wo.work_order_no,wo.running_item_id,wo.production_plan_id,wo.production_plan_item_id,
		       COALESCE(NULLIF(wo.output_type,''),'product'),wo.output_product_id,wo.output_material_id,
		       COALESCE(NULLIF(wo.output_name,''),wo.product_name),wo.output_qty::float8,wo.output_unit,
		       wo.batch_id,wo.product_id,wo.parent_product_id,wo.bom_spec_id,wo.bom_variant_id,wo.bom_source_product_id,wo.product_name,wo.spec_g,
		       wo.sales_spec_count::float8,wo.inventory_qty_per_sales_unit::float8,wo.inventory_unit,
		       wo.planned_inventory_qty::float8,COALESCE(wo.sales_spec_snapshot_json,'{}'::jsonb)::text,wo.bom_inherited,
		       wo.planned_g,COALESCE(NULLIF(wo.planned_output_g,0),wo.planned_g),wo.status,
		       COALESCE(wo.actual_cost,0),to_char(wo.created_at,'YYYY-MM-DD HH24:MI'),COALESCE(to_char(wo.completed_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(NULLIF(wo.production_config_snapshot_json->'fields'->0->>'value_text',''), NULLIF(bound_bv.special_attrs_json->>'roast_level',''), COALESCE(p.roast_level,'')),
		       COALESCE(
		         NULLIF(ri.bom_yield_rate,0),
		         NULLIF(CASE
		           WHEN COALESCE(wo.process_snapshot_json->>'yield_rate','') ~ '^[0-9]+([.][0-9]+)?$'
		           THEN (wo.process_snapshot_json->>'yield_rate')::numeric
		           ELSE 0
		         END,0),
		         NULLIF(bound_bv.yield_rate,0),
		         pb.yield_rate,
		         0
		       ),
		       COALESCE(NULLIF(ri.input_g,0), wo.planned_g, 0),
		       COALESCE(ri.planned_units,0),
		       COALESCE(ri.planned_loose_g,0),
		       COALESCE(NULLIF(ri.order_nos,''), wo.order_nos, ''),
		       COALESCE(wo.material_snapshot,'[]'::jsonb)::text,
		       COALESCE((
		           SELECT SUM(r.reserved_g)::bigint
		           FROM %s.work_order_material_reservations r
		           WHERE r.running_item_id=wo.running_item_id
		       ),0),
		       COALESCE((
		           SELECT SUM(r.consumed_g)::bigint
		           FROM %s.work_order_material_reservations r
		           WHERE r.running_item_id=wo.running_item_id
		       ),0),
		       COALESCE((
		           SELECT SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g))::bigint
		           FROM %s.work_order_material_reservations r
		           WHERE r.running_item_id=wo.running_item_id AND r.status='reserved'
		       ),0),
		       COALESCE(NULLIF(wo.bom_version_id,0), NULLIF(ppc.production_bom_version_id,0), pbb.bom_version_id,0),
		       COALESCE(wo.process_template_id,0),
		       COALESCE(wo.process_template_name,''),
		       COALESCE(wo.process_snapshot_json,'{}'::jsonb)::text,
		       COALESCE(NULLIF(wo.operation_summary_json,'[]'::jsonb), (
		           SELECT jsonb_agg(jsonb_build_object(
		               'id', jc.id,
		               'sequence_no', jc.sequence_no,
		               'operation_id', jc.operation_id,
		               'workstation_id', jc.workstation_id,
		               'operation', jc.operation,
		               'workstation', jc.workstation,
		               'workstation_capacity_id', jc.workstation_capacity_id,
		               'workstation_capacity_name', jc.workstation_capacity_name,
		               'batch_size_qty', jc.batch_size_qty,
			               'custom_batch_size_qty', jc.custom_batch_size_qty,
			'scheduling_mode', jc.scheduling_mode, 'throughput_per_hour', jc.throughput_per_hour, 'planned_seconds', jc.planned_seconds,
			'standard_minutes', CASE WHEN jc.planned_batch_count>0 THEN jc.planned_minutes/jc.planned_batch_count ELSE 0 END,
		               'batch_size_unit', jc.batch_size_unit,
		               'planned_batch_count', jc.planned_batch_count,
		               'planned_minutes', jc.planned_minutes,
		               'hourly_rate', jc.hourly_rate,
		               'cost_method', COALESCE(NULLIF(jc.cost_method,''),'time'),
		               'piece_rate', jc.piece_rate,
		               'planned_operation_cost', jc.planned_operation_cost,
		               'actual_minutes', jc.actual_minutes,
		               'actual_operation_cost', jc.actual_operation_cost,
		               'status', jc.status,
		               'records_loss', jc.records_loss,
		               'planned_input_qty', jc.planned_input_qty,
		               'actual_input_qty', jc.actual_input_qty,
		               'actual_output_qty', jc.actual_output_qty,
		               'actual_loss_qty', jc.actual_loss_qty,
		               'actual_loss_rate', jc.actual_loss_rate,
		               'loss_reason', jc.loss_reason,
		               'exception_reason', jc.exception_reason
		           ) ORDER BY jc.sequence_no, jc.id)
		           FROM %s.job_cards jc
		           WHERE jc.work_order_id=wo.id
		       ), '[]'::jsonb)::text,
		       COALESCE(to_char(wo.planned_start_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(wo.planned_end_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(wo.shift_code,''),
		       COALESCE(wo.assigned_to,''),
		       COALESCE(wo.priority,0),
		       COALESCE(wo.scheduling_note,''),
		       COALESCE(wo.work_center,''),
		       COALESCE((
		           SELECT string_agg(COALESCE(m.name,'') || ' ' || COALESCE(NULLIF(trim(trailing '.' from trim(trailing '0' from COALESCE(bi.ratio_pct,0)::text)), ''), '0') || '%%', '、' ORDER BY bi.id)
		           FROM (
		               SELECT pbi.id,pbi.material_id,pbi.ratio_pct
		               FROM %s.production_bom_version_items pbi
		               WHERE COALESCE(NULLIF(wo.bom_version_id,0), NULLIF(ppc.production_bom_version_id,0), pbb.bom_version_id,0) > 0
		                 AND pbi.version_id=COALESCE(NULLIF(wo.bom_version_id,0), NULLIF(ppc.production_bom_version_id,0), pbb.bom_version_id)
		               UNION ALL
		               SELECT lbi.id,lbi.material_id,lbi.ratio_pct
		               FROM %s.product_bom_items lbi
		               WHERE COALESCE(NULLIF(wo.bom_version_id,0), NULLIF(ppc.production_bom_version_id,0), pbb.bom_version_id,0)=0 AND lbi.product_id=wo.product_id
		           ) bi
		           LEFT JOIN %s.materials m ON m.id=bi.material_id
		       ), ''),
		       COALESCE(wo.customer_id,0),COALESCE(wo.target_warehouse,''),COALESCE(wo.processing_request_item_id,0),COALESCE(to_jsonb(wo)->>'related_orders_snapshot_json',''),COALESCE(wo.bom_version_id,0)
		FROM %s.work_orders wo
		LEFT JOIN %s.produce_running_items ri ON ri.id=wo.running_item_id
		LEFT JOIN %s.products p ON p.id=wo.product_id
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=wo.product_id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=wo.product_id
		LEFT JOIN %s.production_bom_versions bound_bv ON bound_bv.id=COALESCE(NULLIF(wo.bom_version_id,0), NULLIF(ppc.production_bom_version_id,0), pbb.bom_version_id)
		LEFT JOIN %s.product_bom pb ON pb.product_id=wo.product_id
		WHERE %s
		ORDER BY wo.created_at DESC, wo.id DESC
		LIMIT $%d
	`, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, where, limitArg), args...)
	if err != nil {
		return nil, err
	}
	out := make([]productionapp.WorkOrderRow, 0)
	for rows.Next() {
		var row productionapp.WorkOrderRow
		var snapshotText, fallbackMaterialSummary string
		if err := rows.Scan(
			&row.ID, &row.WorkOrderNo, &row.RunningItemID, &row.ProductionPlanID, &row.ProductionPlanItemID,
			&row.OutputType, &row.OutputProductID, &row.OutputMaterialID, &row.OutputName, &row.OutputQty, &row.OutputUnit,
			&row.BatchID, &row.ProductID, &row.ParentProductID, &row.BomSpecID, &row.BomVariantID, &row.BomSourceProductID, &row.ProductName, &row.SpecG,
			&row.SalesSpecCount, &row.InventoryQtyPerSalesUnit, &row.InventoryUnit, &row.PlannedInventoryQty,
			&row.SalesSpecSnapshotJSON, &row.BomInherited,
			&row.PlannedG, &row.PlannedOutputG, &row.Status, &row.ActualCost, &row.CreatedAt, &row.CompletedAt,
			&row.RoastLevel, &row.YieldRate, &row.SuggestedInputG, &row.PlannedUnits, &row.PlannedLooseG, &row.OrderNos, &snapshotText, &row.WIPReservedG, &row.WIPConsumedG, &row.WIPRemainingReservedG, &row.BomVersionID, &row.ProcessTemplateID, &row.ProcessTemplateName, &row.ProcessSnapshotJSON, &row.OperationSummaryJSON,
			&row.PlannedStartAt, &row.PlannedEndAt, &row.ShiftCode, &row.AssignedTo, &row.Priority, &row.SchedulingNote, &row.WorkCenter, &fallbackMaterialSummary,
			&row.CustomerID, &row.TargetWarehouse, &row.ProcessingRequestItemID, &row.RelatedOrdersSnapshotJSON, &row.FrozenBomVersionID,
		); err != nil {
			return nil, err
		}
		if row.BomInherited {
			row.BomSource = "parent"
		} else {
			row.BomSource = "sku"
		}
		row.MaterialSnapshot = snapshotText
		row.MaterialSummary = formatMaterialSnapshotSummary(snapshotText)
		if row.MaterialSummary == "" {
			row.MaterialSummary = fallbackMaterialSummary
		}
		row.ExpectedYieldRate = productiondomain.NormalizeYieldRate(row.YieldRate)
		row.ExpectedLossRate = productiondomain.ExpectedLossRate(row.ExpectedYieldRate)
		row.YieldRate = row.ExpectedYieldRate
		if row.SuggestedInputG <= 0 {
			row.SuggestedInputG = row.PlannedG
		}
		machine, batches := pickMachineAndBatches(row.SuggestedInputG, machines)
		row.SuggestedMachine = machine.Name
		row.SuggestedBatchCount = int64(len(batches))
		if row.SuggestedBatchCount == 0 && row.SuggestedInputG > 0 {
			row.SuggestedBatchCount = 1
		}
		if len(batches) > 0 {
			row.SuggestedBatchG = batches[0]
		} else {
			row.SuggestedBatchG = row.SuggestedInputG
		}
		row.SuggestedBatchPlan = formatWorkOrderBatchPlan(batches, row.SuggestedInputG)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for index := range out {
		if snapshot := strings.TrimSpace(out[index].RelatedOrdersSnapshotJSON); snapshot != "" && snapshot != "null" {
			if err := json.Unmarshal([]byte(snapshot), &out[index].RelatedOrders); err != nil {
				return nil, err
			}
			if out[index].ProductionPlanItemID > 0 {
				later, err := r.workstationRelatedOrders(ctx, out[index].ID)
				if err != nil {
					return nil, err
				}
				out[index].RelatedOrders = mergeLateSupplyOrders(out[index].RelatedOrders, later)
			}
		} else if out[index].ProductionPlanItemID > 0 {
			orders, err := r.workstationRelatedOrders(ctx, out[index].ID)
			if err != nil {
				return nil, err
			}
			out[index].RelatedOrders = orders
		}
		plannedUnknown, actualUnknown, err := r.workOrderCostUnavailable(ctx, out[index].ID)
		if err != nil {
			return nil, err
		}
		out[index].PlannedCostUnavailable = plannedUnknown
		out[index].ActualCostUnavailable = actualUnknown
		dependencies, err := loadWorkOrderDependencies(ctx, r.pool, r.schema, out[index].ID)
		if err != nil {
			return nil, err
		}
		decorateWorkOrderDependencies(&out[index], dependencies)
	}
	return out, nil
}

// workstationRelatedOrders uses structured plan demand references, never the
// display-only, comma-separated order numbers on legacy work orders.
func (r Repository) workstationRelatedOrders(ctx context.Context, id int64) ([]productionapp.ProductionDemandOrder, error) {
	return loadWorkstationRelatedOrders(ctx, r.pool, r.schema, id, false)
}

// New downstream orders may reuse an already submitted supplier. Show their
// identity without changing the immutable snapshot or inventing instructions.
func mergeLateSupplyOrders(frozen, current []productionapp.ProductionDemandOrder) []productionapp.ProductionDemandOrder {
	out := append([]productionapp.ProductionDemandOrder{}, frozen...)
	seen := make(map[int64]bool, len(out))
	for _, order := range out {
		seen[order.OrderItemID] = true
	}
	for _, order := range current {
		if order.OrderItemID <= 0 || seen[order.OrderItemID] {
			continue
		}
		seen[order.OrderItemID] = true
		order.LateAssociation = true
		order.OperationNotes = nil
		order.OriginalOrderNote, order.OriginalItemNote = "", ""
		out = append(out, order)
	}
	return out
}

func loadWorkstationRelatedOrders(ctx context.Context, queryer workOrderDependencyQuerier, schema string, id int64, includeNotes bool) ([]productionapp.ProductionDemandOrder, error) {
	rows, err := queryer.Query(ctx, fmt.Sprintf(`WITH RECURSIVE downstream(id) AS (
		SELECT $1::bigint
		UNION SELECT d.work_order_id FROM %[1]s.work_order_dependencies d JOIN downstream x ON x.id=d.depends_on_work_order_id
	), plan_ids(id) AS (
		SELECT wo.production_plan_item_id FROM %[1]s.work_orders wo JOIN downstream x ON x.id=wo.id WHERE wo.production_plan_item_id>0
		UNION SELECT a.production_plan_item_id FROM %[1]s.production_supply_allocations a JOIN downstream x ON x.id=a.supplier_work_order_id WHERE a.production_plan_item_id>0 AND COALESCE(to_jsonb(a)->>'status','')='reserved' AND COALESCE((to_jsonb(a)->>'work_order_id')::bigint,0)>0
	)
	SELECT COALESCE(pi.demand_sources_json,'[]'::jsonb)::text FROM %[1]s.production_plan_items pi JOIN plan_ids ON plan_ids.id=pi.id`, schema), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := []productionapp.ProductionDemandOrder{}
	seen := map[int64]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var found []productionapp.ProductionDemandOrder
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			return nil, err
		}
		for _, order := range found {
			if order.OrderItemID <= 0 || seen[order.OrderItemID] {
				continue
			}
			seen[order.OrderItemID] = true
			orders = append(orders, order)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(orders) == 0 {
		return orders, nil
	}
	ids := make([]int64, 0, len(orders))
	for _, order := range orders {
		ids = append(ids, order.OrderItemID)
	}
	noteRows, err := queryer.Query(ctx, fmt.Sprintf(`SELECT oi.id,oi.order_id,COALESCE(to_jsonb(o)->>'notes',''),COALESCE(to_jsonb(oi)->>'item_note',''),COALESCE(to_jsonb(oi)->>'operation_notes_json','[]') FROM %[1]s.order_items oi JOIN %[1]s.orders o ON o.id=oi.order_id WHERE oi.id=ANY($1::bigint[])`, schema), ids)
	if err != nil {
		return nil, err
	}
	defer noteRows.Close()
	byID := make(map[int64]int, len(orders))
	for i := range orders {
		byID[orders[i].OrderItemID] = i
	}
	for noteRows.Next() {
		var itemID, orderID int64
		var orderNote, itemNote, operationNotes string
		if err := noteRows.Scan(&itemID, &orderID, &orderNote, &itemNote, &operationNotes); err != nil {
			return nil, err
		}
		i, ok := byID[itemID]
		if ok && orders[i].OrderID == orderID {
			orders[i].OriginalOrderNote, orders[i].OriginalItemNote = orderNote, itemNote
			if includeNotes {
				if err := json.Unmarshal([]byte(operationNotes), &orders[i].OperationNotes); err != nil {
					return nil, err
				}
			}
		}
	}
	return orders, noteRows.Err()
}

func freezeWorkOrderRelatedOrdersTx(ctx context.Context, tx pgx.Tx, schema string, id int64, outputType string, outputID, bomSpecID, bomVariantID, routeID int64) ([]productionapp.ProductionDemandOrder, error) {
	orders, err := loadWorkstationRelatedOrders(ctx, tx, schema, id, true)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		all := orders[i].OperationNotes
		orders[i].OperationNotes = nil
		for _, note := range all {
			if note.OutputType != outputType || note.OutputID != outputID || note.BomSpecID != bomSpecID {
				continue
			}
			if note.BomVariantID != bomVariantID {
				return nil, fmt.Errorf("订单 %s 的工序备注对应制造版本已变化，请先核对", orders[i].OrderNo)
			}
			if note.RouteID != routeID {
				return nil, fmt.Errorf("订单 %s 的工序备注对应工艺已变化，请先核对", orders[i].OrderNo)
			}
			var seq int
			var opID int64
			var opName string
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT seq,operation_id,operation FROM %s.process_route_operations WHERE id=$1 AND route_id=$2`, schema), note.StepID, note.RouteID).Scan(&seq, &opID, &opName)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && opID != note.OperationID) {
				return nil, fmt.Errorf("订单 %s 的工序备注对应步骤已变化，请先核对", orders[i].OrderNo)
			}
			if err != nil {
				return nil, err
			}
			var frozenStepExists bool
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.job_cards WHERE work_order_id=$1 AND sequence_no=$2 AND operation_id=$3)`, schema), id, seq, opID).Scan(&frozenStepExists)
			if err != nil {
				return nil, err
			}
			if !frozenStepExists {
				return nil, fmt.Errorf("订单 %s 的工序备注与冻结工序不一致，请先核对", orders[i].OrderNo)
			}
			note.SequenceNo, note.OperationName = seq, opName
			orders[i].OperationNotes = append(orders[i].OperationNotes, note)
		}
	}
	raw, err := json.Marshal(orders)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET related_orders_snapshot_json=$2::jsonb WHERE id=$1`, schema), id, string(raw)); err != nil {
		return nil, err
	}
	return orders, nil
}

func (r Repository) workOrderCostUnavailable(ctx context.Context, id int64) (bool, bool, error) {
	var planned, actual bool
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT
 EXISTS(SELECT 1 FROM %[1]s.job_cards jc WHERE jc.work_order_id=$1 AND jc.scheduling_mode='quantity' AND jc.cost_method<>'piece' AND jc.throughput_per_hour<=0),
 EXISTS(SELECT 1 FROM %[1]s.job_cards jc WHERE jc.work_order_id=$1 AND ((jc.scheduling_mode='quantity' AND jc.cost_method<>'piece' AND jc.throughput_per_hour<=0 AND NOT EXISTS(SELECT 1 FROM %[1]s.production_operation_events prior WHERE prior.job_card_id=jc.id AND prior.kind='complete' AND prior.status='posted')) OR EXISTS(SELECT 1 FROM %[1]s.production_operation_events e WHERE e.job_card_id=jc.id AND e.status='posted' AND COALESCE((e.payload->>'cost_unavailable')::boolean,false))))`, r.schema), id).Scan(&planned, &actual)
	return planned, actual, err
}

type workOrderDependencyQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadWorkOrderDependencies(ctx context.Context, queryer workOrderDependencyQuerier, schema string, workOrderID int64) ([]productionapp.WorkOrderDependencyRow, error) {
	return loadWorkOrderDependenciesForIDs(ctx, queryer, schema, []int64{workOrderID})
}

func loadWorkOrderDependenciesForIDs(ctx context.Context, queryer workOrderDependencyQuerier, schema string, ids []int64) ([]productionapp.WorkOrderDependencyRow, error) {
	rows, err := queryer.Query(ctx, fmt.Sprintf(`
		SELECT dependency.work_order_id,dependency.depends_on_work_order_id,upstream.work_order_no,
		       COALESCE(NULLIF(upstream.output_type,''),'product'),upstream.output_product_id,upstream.output_material_id,
		       COALESCE(NULLIF(upstream.output_name,''),upstream.product_name),upstream.output_qty::float8,upstream.output_unit,
		       dependency.material_id,dependency.required_g,dependency.required_units,upstream.status,dependency.delivered_g,dependency.delivered_units,dependency.component_bom_spec_id,dependency.component_bom_variant_id,dependency.component_spec_g,
               EXISTS(SELECT 1 FROM %s.work_order_material_reservations r
                  WHERE r.work_order_id=dependency.work_order_id AND r.component_type=dependency.component_type AND r.component_id=dependency.component_id AND r.component_bom_spec_id=dependency.component_bom_spec_id AND r.component_bom_variant_id=dependency.component_bom_variant_id AND r.component_spec_g=dependency.component_spec_g
                    AND r.status IN ('reserved','consumed') AND r.reserved_g>=r.required_g AND r.reserved_units>=r.required_units)
		FROM %s.work_order_dependencies dependency
		JOIN %s.work_orders upstream ON upstream.id=dependency.depends_on_work_order_id
		WHERE dependency.work_order_id=ANY($1::bigint[])
		ORDER BY dependency.id
	`, schema, schema, schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.WorkOrderDependencyRow, 0)
	for rows.Next() {
		var row productionapp.WorkOrderDependencyRow
		var fullyReserved bool
		if err := rows.Scan(
			&row.WorkOrderID, &row.DependsOnWorkOrderID, &row.DependsOnWorkOrderNo,
			&row.OutputType, &row.OutputProductID, &row.OutputMaterialID,
			&row.OutputName, &row.OutputQty, &row.OutputUnit,
			&row.MaterialID, &row.RequiredG, &row.RequiredUnits, &row.Status, &row.DeliveredG, &row.DeliveredUnits, &row.ComponentBOMSpecID, &row.ComponentBOMVariantID, &row.ComponentSpecG, &fullyReserved,
		); err != nil {
			return nil, err
		}
		row.Completed = row.Status == "completed"
		row.SupplyReady = fullyReserved || (row.DeliveredG >= row.RequiredG && row.DeliveredUnits >= row.RequiredUnits)
		if row.OutputType != "material" && row.RequiredG == 0 && row.RequiredUnits == 0 {
			row.SupplyReady = row.Completed
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func decorateWorkOrderDependencies(row *productionapp.WorkOrderRow, dependencies []productionapp.WorkOrderDependencyRow) {
	row.UpstreamDependencies = dependencies
	row.UpstreamWorkOrderIDs = make([]int64, 0, len(dependencies))
	for _, dependency := range dependencies {
		row.UpstreamWorkOrderIDs = append(row.UpstreamWorkOrderIDs, dependency.DependsOnWorkOrderID)
		if !dependency.SupplyReady {
			row.UpstreamBlocked = true
		}
	}
	row.HasUnfinishedDependencies = row.UpstreamBlocked
	if row.UpstreamBlocked {
		row.DependencyBlockingReason = "上游分配的组件批次尚未备齐"
	}
}

func formatMaterialSnapshotSummary(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" || raw == "null" {
		return ""
	}
	var rows []materialSnapshotRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return ""
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.MaterialName)
		if name == "" {
			continue
		}
		if row.Source == "packaging" {
			parts = append(parts, name+" 包材")
			continue
		}
		ratio := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", row.RatioPct), "0"), ".")
		if ratio == "" || ratio == "0" {
			parts = append(parts, name)
		} else {
			parts = append(parts, name+" "+ratio+"%")
		}
	}
	return strings.Join(parts, "、")
}

func formatWorkOrderBatchPlan(batches []int64, fallbackG int64) string {
	if len(batches) == 0 {
		if fallbackG <= 0 {
			return "0"
		}
		return formatKg(fallbackG) + "kg"
	}
	parts := make([]string, 0, len(batches))
	used := make([]bool, len(batches))
	for i, batch := range batches {
		if used[i] {
			continue
		}
		count := 1
		for j := i + 1; j < len(batches); j++ {
			if batches[j] == batch {
				used[j] = true
				count++
			}
		}
		part := formatKg(batch) + "kg"
		if count > 1 {
			part += fmt.Sprintf(" x %d", count)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " + ")
}

func (r Repository) ListJobCards(ctx context.Context, query productionapp.JobCardQuery) ([]productionapp.JobCardRow, error) {
	args := []any{}
	where := "1=1"
	if query.CustomerID > 0 {
		args = append(args, query.CustomerID)
		where += fmt.Sprintf(" AND wo.customer_id=$%d", len(args))
	}
	if query.WorkOrderID > 0 {
		args = append(args, query.WorkOrderID)
		where += fmt.Sprintf(" AND jc.work_order_id=$%d", len(args))
	}
	if len(query.WorkOrderIDs) > 0 {
		args = append(args, query.WorkOrderIDs)
		where += fmt.Sprintf(" AND jc.work_order_id=ANY($%d::bigint[])", len(args))
	}
	if query.Status != "" {
		args = append(args, query.Status)
		where += fmt.Sprintf(" AND jc.status=$%d", len(args))
	}
	if query.ActiveOnly {
		where += " AND jc.status IN ('pending','ready','released','running','paused','partially_completed')"
	}
	args = append(args, query.Limit)
	limitArg := len(args)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT jc.id,jc.work_order_id,
		       COALESCE(wo.work_order_no,''),COALESCE(wo.product_id,0),COALESCE(wo.product_name,''),
		       COALESCE(wo.spec_g,0),COALESCE(wo.order_nos,''),COALESCE(wo.planned_g,0),
		       COALESCE(NULLIF(wo.planned_output_g,0),wo.planned_g,0),COALESCE(wo.bom_version_id,0),
		       COALESCE(wo.material_snapshot,'[]'::jsonb)::text,
		       COALESCE(wo.process_snapshot_json,'{}'::jsonb)::text,
		       COALESCE(wo.production_config_snapshot_json,'{}'::jsonb)::text,
		       COALESCE(wo.customer_product_snapshot_json,'{}'::jsonb)::text,
		       jc.sequence_no,
		       COALESCE(jc.operation_id,0),COALESCE(jc.workstation_id,0),
		       jc.operation,jc.workstation,
		       COALESCE(jc.workstation_capacity_id,0),COALESCE(jc.workstation_capacity_name,''),
		       COALESCE(jc.batch_size_qty,0)::float8,jc.custom_batch_size_qty::float8,COALESCE(jc.batch_size_unit,''),COALESCE(jc.scheduling_mode,'batch'),COALESCE(jc.throughput_per_hour,0)::float8,jc.planned_seconds::float8,CASE WHEN jc.planned_batch_count>0 THEN jc.planned_minutes/jc.planned_batch_count ELSE 0 END,
		       COALESCE(jc.planned_batch_count,0),COALESCE(jc.planned_minutes,0),
		       COALESCE(jc.hourly_rate,0)::float8,COALESCE(NULLIF(jc.cost_method,''),'time'),
		       COALESCE(jc.piece_rate,0)::float8,COALESCE(jc.planned_operation_cost,0)::float8,
		       COALESCE(jc.actual_minutes,0),COALESCE(jc.actual_operation_cost,0)::float8,
		       jc.status,
		       COALESCE(to_char(jc.started_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(jc.paused_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(jc.resumed_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(jc.completed_at,'YYYY-MM-DD HH24:MI'),''),jc.operator,
		       COALESCE(jc.planned_input_qty,0)::float8,
		       COALESCE(jc.actual_input_qty,0)::float8,
		       COALESCE(jc.actual_output_qty,0)::float8,
		       COALESCE(jc.actual_loss_qty,0)::float8,
		       COALESCE(jc.actual_loss_rate,0)::float8,
		       COALESCE(jc.records_loss,false),
		       COALESCE(jc.loss_reason,''),
		       COALESCE(jc.exception_reason,''),
		       COALESCE(jc.metrics_json,'{}'::jsonb)::text,
		       COALESCE(jc.parameter_schema_json,'{}'::jsonb)::text,
		       COALESCE(to_char(jc.planned_start_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(jc.planned_end_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(jc.shift_code,''),
		       COALESCE(jc.assigned_to,''),
		       COALESCE(jc.priority,0),
		       COALESCE(jc.scheduling_note,''),
		       COALESCE(jc.work_center,''),
		       (jc.scheduling_mode='quantity' AND jc.cost_method<>'piece' AND jc.throughput_per_hour<=0),
		       ((jc.scheduling_mode='quantity' AND jc.cost_method<>'piece' AND jc.throughput_per_hour<=0 AND NOT EXISTS(SELECT 1 FROM %s.production_operation_events prior WHERE prior.job_card_id=jc.id AND prior.kind='complete' AND prior.status='posted')) OR EXISTS(SELECT 1 FROM %s.production_operation_events e WHERE e.job_card_id=jc.id AND e.status='posted' AND COALESCE((e.payload->>'cost_unavailable')::boolean,false)))
		FROM %s.job_cards jc
		LEFT JOIN %s.work_orders wo ON wo.id=jc.work_order_id
		WHERE %s
		ORDER BY jc.started_at DESC, jc.work_order_id DESC, jc.sequence_no, jc.id
		LIMIT $%d
	`, r.schema, r.schema, r.schema, r.schema, where, limitArg), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.JobCardRow, 0)
	for rows.Next() {
		var row productionapp.JobCardRow
		if err := rows.Scan(
			&row.ID, &row.WorkOrderID, &row.WorkOrderNo, &row.ProductID, &row.ProductName,
			&row.SpecG, &row.OrderNos, &row.PlannedG, &row.PlannedOutputG, &row.BomVersionID,
			&row.MaterialSnapshot, &row.ProcessSnapshotJSON, &row.ProductionConfigSnapshotJSON, &row.CustomerProductSnapshotJSON,
			&row.SequenceNo, &row.OperationID, &row.WorkstationID,
			&row.Operation, &row.Workstation, &row.WorkstationCapacityID, &row.WorkstationCapacityName,
			&row.BatchSizeQty, &row.CustomBatchSizeQty, &row.BatchSizeUnit, &row.SchedulingMode, &row.ThroughputPerHour, &row.PlannedSeconds, &row.StandardMinutes, &row.PlannedBatchCount, &row.PlannedMinutes,
			&row.HourlyRate, &row.CostMethod, &row.PieceRate, &row.PlannedOperationCost, &row.ActualMinutes, &row.ActualOperationCost,
			&row.Status, &row.StartedAt, &row.PausedAt, &row.ResumedAt, &row.CompletedAt, &row.Operator,
			&row.PlannedInputQty, &row.ActualInputQty, &row.ActualOutputQty, &row.ActualLossQty, &row.ActualLossRate,
			&row.RecordsLoss, &row.LossReason, &row.ExceptionReason, &row.MetricsJSON, &row.ParameterSchemaJSON,
			&row.PlannedStartAt, &row.PlannedEndAt, &row.ShiftCode, &row.AssignedTo, &row.Priority, &row.SchedulingNote, &row.WorkCenter, &row.PlannedCostUnavailable, &row.ActualCostUnavailable,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := r.attachJobCardStaff(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r Repository) UpdateJobCardActuals(ctx context.Context, cmd productionapp.JobCardActualsCommand) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var guardWorkOrderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT work_order_id FROM %s.job_cards WHERE id=$1`, r.schema), cmd.ID).Scan(&guardWorkOrderID); err != nil {
		return err
	}
	if err := requireLegacyExecutionTx(ctx, tx, r.schema, guardWorkOrderID); err != nil {
		return err
	}
	if err := lockReceiptWorkOrderTx(ctx, tx, r.schema, guardWorkOrderID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE id=$1 FOR UPDATE`, r.schema), guardWorkOrderID); err != nil {
		return err
	}
	var guardStatus, guardMetrics string
	var guardOutput float64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status,actual_output_qty::float8,metrics_json::text FROM %s.job_cards WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&guardStatus, &guardOutput, &guardMetrics); err != nil {
		return err
	}
	if guardStatus == "completed" {
		var oldMetrics, newMetrics map[string]any
		_ = json.Unmarshal([]byte(guardMetrics), &oldMetrics)
		if oldMetrics["completion_event_id"] != nil {
			return fmt.Errorf("已过账工序请从生产记录统一更正数量、库存与成本")
		}
		_ = json.Unmarshal([]byte(cmd.MetricsJSON), &newMetrics)
		changed := guardOutput != cmd.ActualOutputQty
		for _, key := range []string{"finished_units", "inventory_unit", "quantity_basis"} {
			if fmt.Sprint(oldMetrics[key]) != fmt.Sprint(newMetrics[key]) {
				changed = true
			}
		}
		if changed {
			return fmt.Errorf("已完成工序的产出请从完工入库页更正，填写核实数量和原因")
		}
	}
	var workOrderID int64
	var inventoryQtyPerSalesUnit float64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT jc.work_order_id,COALESCE(wo.inventory_qty_per_sales_unit,0)::float8
		FROM %s.job_cards jc
		JOIN %s.work_orders wo ON wo.id=jc.work_order_id
		WHERE jc.id=$1
		FOR UPDATE OF jc
	`, r.schema, r.schema), cmd.ID).Scan(&workOrderID, &inventoryQtyPerSalesUnit)
	if err == pgx.ErrNoRows {
		return fmt.Errorf("job card not found")
	}
	if err != nil {
		return err
	}
	actualPieceQty := actualPieceQuantity(cmd.MetricsJSON, cmd.ActualOutputQty, inventoryQtyPerSalesUnit)
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.job_cards
		SET planned_input_qty=$2,
		    actual_input_qty=$3,
		    actual_output_qty=$4,
		    actual_loss_qty=$5,
		    actual_loss_rate=$6,
		    exception_reason=$7,
		    metrics_json=$8::jsonb,
		    operator=COALESCE(NULLIF($9,''), operator),
		    actual_minutes=$10,
		    actual_operation_cost=CASE
		        WHEN COALESCE(NULLIF(cost_method,''),'time')='piece'
		            THEN CASE WHEN $11 > 0
		                THEN ROUND($11::numeric * COALESCE(piece_rate,0), 4)
		                ELSE actual_operation_cost
		            END
		        WHEN $10 > 0 THEN ROUND(($10::numeric / 60.0) * COALESCE(hourly_rate,0), 4)
		        ELSE actual_operation_cost
		    END
		WHERE id=$1
	`, r.schema), cmd.ID, cmd.PlannedInputQty, cmd.ActualInputQty, cmd.ActualOutputQty, cmd.ActualLossQty, cmd.ActualLossRate, cmd.ExceptionReason, cmd.MetricsJSON, cmd.Actor, cmd.ActualMinutes, actualPieceQty)
	if err != nil {
		return err
	}
	summary, err := operationSummaryJSONForWorkOrderTx(ctx, tx, r.schema, workOrderID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET operation_summary_json=$2::jsonb WHERE id=$1`, r.schema), workOrderID, summary); err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "job_card", &cmd.ID, "update_metrics", postgresinfra.StrPtr("actual_loss"), nil, postgresinfra.StrPtr(fmt.Sprintf("%.4f", cmd.ActualLossQty)), postgresinfra.AuditMeta{"work_order_id": workOrderID, "planned_input_qty": cmd.PlannedInputQty, "actual_input_qty": cmd.ActualInputQty, "actual_output_qty": cmd.ActualOutputQty, "actual_piece_qty": actualPieceQty, "actual_loss_qty": cmd.ActualLossQty, "actual_loss_rate": cmd.ActualLossRate, "actual_minutes": cmd.ActualMinutes, "exception_reason": cmd.ExceptionReason}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) ListBatchCosts(ctx context.Context, query productionapp.BatchCostQuery) ([]productionapp.BatchCostRow, error) {
	args := []any{}
	where := "1=1"
	if query.CustomerID > 0 {
		args = append(args, query.CustomerID)
		where += fmt.Sprintf(" AND EXISTS (SELECT 1 FROM %s.work_orders wo WHERE wo.running_item_id>0 AND wo.running_item_id=production_batch_costs.running_item_id AND wo.customer_id=$%d)", r.schema, len(args))
	}
	if query.RunningItemID > 0 {
		args = append(args, query.RunningItemID)
		where += fmt.Sprintf(" AND running_item_id=$%d", len(args))
	}
	args = append(args, query.Limit)
	limitArg := len(args)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id,running_item_id,batch_id,product_name,COALESCE(material_cost,0),COALESCE(operation_cost,0),
		       COALESCE(total_cost,0),finished_g,COALESCE(unit_cost_per_kg,0),to_char(created_at,'YYYY-MM-DD HH24:MI'),COALESCE(cost_unavailable,false)
		FROM %s.production_batch_costs
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d
	`, r.schema, where, limitArg), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.BatchCostRow, 0)
	for rows.Next() {
		var row productionapp.BatchCostRow
		if err := rows.Scan(&row.ID, &row.RunningItemID, &row.BatchID, &row.ProductName, &row.MaterialCost, &row.OperationCost, &row.TotalCost, &row.FinishedG, &row.UnitCostPerKG, &row.CreatedAt, &row.ActualCostUnavailable); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].RunningItemID <= 0 {
			continue
		}
		var id int64
		err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE running_item_id=$1 ORDER BY id LIMIT 1`, r.schema), out[i].RunningItemID).Scan(&id)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		_, inheritedUnavailable, err := r.workOrderCostUnavailable(ctx, id)
		out[i].ActualCostUnavailable = out[i].ActualCostUnavailable || inheritedUnavailable
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r Repository) CancelWorkOrder(ctx context.Context, cmd productionapp.WorkOrderCancelCommand) (productionapp.WorkOrderRow, error) {
	var runningItemID, processingRequestItemID int64
	var status, runningItemStatus string
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT wo.running_item_id,wo.status,COALESCE(wo.processing_request_item_id,0),COALESCE(run.status,'')
		FROM %s.work_orders wo
		LEFT JOIN %s.produce_running_items run ON run.id=wo.running_item_id
		WHERE wo.id=$1
	`, r.schema, r.schema), cmd.ID).Scan(&runningItemID, &status, &processingRequestItemID, &runningItemStatus); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.WorkOrderRow{}, fmt.Errorf("work order not found")
		}
		return productionapp.WorkOrderRow{}, err
	}
	if status == "completed" {
		return productionapp.WorkOrderRow{}, fmt.Errorf("work order already completed")
	}
	if shouldDelegateFullWorkOrderCancel(status, runningItemID, runningItemStatus) {
		if err := r.Cancel(ctx, productionapp.CancelCommand{ID: runningItemID, Operator: cmd.Operator, Note: cmd.Note}); err != nil {
			return productionapp.WorkOrderRow{}, err
		}
		tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return productionapp.WorkOrderRow{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		row, err := loadWorkOrderExecutionRowTx(ctx, tx, r.schema, cmd.ID)
		if err != nil {
			return productionapp.WorkOrderRow{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return productionapp.WorkOrderRow{}, err
		}
		return row, nil
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockReceiptWorkOrderTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	if err := guardSupplierCancellationTx(ctx, tx, r.schema, cmd.ID, 0); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET status='cancelled', completed_at=now()
		WHERE id=$1 AND status <> 'cancelled'
	`, r.schema), cmd.ID)
	if err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	if tag.RowsAffected() == 0 && status != "cancelled" {
		return productionapp.WorkOrderRow{}, fmt.Errorf("work order not found")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.job_cards
		SET status='cancelled', completed_at=now(), operator=COALESCE(NULLIF(operator,''),$2)
		WHERE work_order_id=$1 AND status NOT IN ('completed','cancelled')
	`, r.schema), cmd.ID, cmd.Operator); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	var releasedProcessingReservations int64
	if processingRequestItemID > 0 {
		releasedProcessingReservations, err = cancelCustomerProcessingWorkOrderTx(ctx, tx, r.schema, cmd.ID, cmd.Operator)
		if err != nil {
			return productionapp.WorkOrderRow{}, err
		}
	}
	if runningItemID > 0 {
		if err := releaseMaterialReservationsForRunningItemTx(ctx, tx, r.schema, runningItemID); err != nil {
			return productionapp.WorkOrderRow{}, err
		}
	} else if err := releaseMaterialReservationsForWorkOrderTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	if err := refreshRoastActualsTx(ctx, tx, r.schema, cmd.ID, true); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "work_order", &cmd.ID, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr(status), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"note": cmd.Note, "running_item_id": runningItemID}); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	_ = releasedProcessingReservations // the settlement helper writes the reservation audit in this transaction
	row, err := loadWorkOrderExecutionRowTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.WorkOrderRow{}, err
	}
	return row, nil
}

func shouldDelegateFullWorkOrderCancel(workOrderStatus string, runningItemID int64, runningItemStatus string) bool {
	if runningItemID <= 0 || strings.EqualFold(strings.TrimSpace(workOrderStatus), "completed") || strings.EqualFold(strings.TrimSpace(workOrderStatus), "cancelled") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(runningItemStatus)) {
	case "running", "paused", "partially_completed":
		return true
	default:
		return false
	}
}

func cancelCustomerProcessingWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, operator string) (int64, error) {
	if workOrderID <= 0 {
		return 0, nil
	}
	if err := guardCustomerProcessingPromisedOutputTx(ctx, tx, schema, workOrderID); err != nil {
		return 0, err
	}
	if has, e := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "id"); e != nil {
		return 0, e
	} else if has {
		if _, e = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_supply_reservations s SET status='released' FROM %[1]s.processing_job_request_items i WHERE i.id=s.consumer_request_item_id AND i.linked_work_order_id=$1`, schema), workOrderID); e != nil {
			return 0, e
		}
	}
	released, err := settleCustomerProcessingReservationsForWorkOrderTx(ctx, tx, schema, workOrderID, true, operator)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET status='cancelled',updated_at=now()
		WHERE linked_work_order_id=$1 AND status='planned'
	`, schema), workOrderID); err != nil {
		return 0, err
	}
	hasRequestItems, err := schemaColumnExistsTx(ctx, tx, schema, "processing_job_request_items", "id")
	if err != nil {
		return 0, err
	}
	if hasRequestItems {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.processing_job_request_items
			SET status='cancelled',updated_at=now()
			WHERE linked_work_order_id=$1
		`, schema), workOrderID); err != nil {
			return 0, err
		}
	}
	return released, nil
}
