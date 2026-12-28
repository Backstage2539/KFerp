package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	creator "orderapp/internal/application/productcreator"
	pg "orderapp/internal/infrastructure/postgres"
	dbprod "orderapp/internal/infrastructure/postgres/production"
)

func (r Repository) configurePrivateProcessingProduct(ctx context.Context, tx pgx.Tx, p *app.ProcessingWorkOrderType, actor string) error {
	if p.AllCustomers || len(p.CustomerIDs) != 1 || p.CustomerIDs[0] <= 0 || p.ProductID <= 0 || p.BomSpecID <= 0 || p.BomVariantID <= 0 || p.CreatorTemplateID <= 0 || p.CreatorVersionID <= 0 {
		return fmt.Errorf("请选择一个客户、已发布的商品创建器模板及客户商品规格")
	}
	customerID := p.CustomerIDs[0]
	var templateName string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.name FROM %[1]s.business_templates t JOIN %[1]s.business_template_versions v ON v.template_id=t.id WHERE t.id=$1 AND v.id=$2 AND t.status='published' AND t.published_version=v.version FOR SHARE OF t`, r.schema), p.CreatorTemplateID, p.CreatorVersionID).Scan(&templateName)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("商品创建器模板已换版或停用，请重新选择")
	}
	if err != nil {
		return err
	}
	if err := r.enablePrivateProcessingFlagTx(ctx, tx, customerID, p.ProductID, actor); err != nil {
		return err
	}
	identity, err := r.privateProcessingOutputTx(ctx, tx, customerID, *p)
	if err != nil {
		return err
	}
	var linked bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %[1]s.product_creator_runs run
			JOIN %[1]s.business_template_versions v ON v.template_id=run.template_id AND v.version=run.template_version
			JOIN %[1]s.product_creator_run_steps step ON step.run_id=run.id AND step.status='succeeded'
			WHERE run.template_id=$1 AND COALESCE(step.output_json->'publication',step.output_json)
				@> jsonb_build_object('bom_id',$2::bigint,'default',true)
		)`, r.schema), p.CreatorTemplateID, identity.BomID).Scan(&linked)
	if err != nil {
		return err
	}
	if !linked {
		return fmt.Errorf("请先用此商品创建器模板发布该商品的默认 BOM")
	}
	return r.configurePrivateProcessingSpecTx(ctx, tx, p, identity, templateName)
}

func (r Repository) configurePrivateProcessingSpecTx(ctx context.Context, tx pgx.Tx, p *app.ProcessingWorkOrderType, identity portalProcessingOutputIdentity, name string) error {
	resolved, err := r.resolveProcessingBOMSpecTargetTx(ctx, tx, identity, 1)
	if err != nil {
		return err
	}
	_, components, err := r.privateProcessingComponentsTx(ctx, tx, p.CustomerIDs[0], &resolved)
	if err != nil {
		return err
	}
	operations, err := dbprod.OrderOperationOptionsTx(ctx, tx, r.schema, p.ProductID, p.BomSpecID, p.BomVariantID)
	if err != nil {
		return err
	}
	if len(operations) == 0 {
		return fmt.Errorf("商品 BOM 没有发布可执行的工艺")
	}
	p.Name = name
	p.ProductName, p.SpecName, p.OutputUnit = identity.ProductName, identity.SpecName, identity.InventoryUnit
	p.OutputKind, p.InputKind = "private_product", "bom"
	p.OutputGrams = int64(math.Round(identity.OutputGrams))
	p.BOMComponents = components
	p.Sources = nil
	p.CanvasError = ""
	return nil
}

func (r Repository) privateProcessingOutputTx(ctx context.Context, tx pgx.Tx, customerID int64, p app.ProcessingWorkOrderType) (portalProcessingOutputIdentity, error) {
	if err := r.lockPrivateProcessingProductTx(ctx, tx, customerID, p.ProductID); err != nil {
		return portalProcessingOutputIdentity{}, err
	}
	return r.resolveProcessingOutputIdentityTx(ctx, tx, customerID, app.ProcessingRequestItemCommand{
		ProductID: p.ProductID, BomSpecID: p.BomSpecID, BomVariantID: p.BomVariantID,
	})
}

func (r Repository) lockPrivateProcessingProductTx(ctx context.Context, tx pgx.Tx, customerID, productID int64) error {
	if customerID <= 0 || productID <= 0 {
		return app.ErrWorkOrderTypeUnavailable
	}
	var enabled bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT is_processing_product FROM %s.products WHERE id=$1 AND active AND customer_id=$2 FOR SHARE`, r.schema), productID, customerID).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrWorkOrderTypeUnavailable
	}
	if err != nil {
		return err
	}
	if !enabled {
		return app.ErrProcessingProductDisabled
	}
	return nil
}

func (r Repository) enablePrivateProcessingFlagTx(ctx context.Context, tx pgx.Tx, customerID, productID int64, actor string) error {
	var enabled bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT is_processing_product FROM %s.products WHERE id=$1 AND customer_id=$2 AND active FOR UPDATE`, r.schema), productID, customerID).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrWorkOrderTypeUnavailable
	}
	if err != nil || enabled {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.products SET is_processing_product=true WHERE id=$1`, r.schema), productID); err != nil {
		return err
	}
	return pg.AuditInsertTx(ctx, tx, r.schema, actor, "product", &productID, "enable_processing", pg.StrPtr("is_processing_product"), pg.StrPtr("false"), pg.StrPtr("true"), pg.AuditMeta{"customer_id": customerID})
}

func (r Repository) privateProcessingComponentsTx(ctx context.Context, tx pgx.Tx, customer int64, item *dbprod.CustomerProcessingResolvedItem) (map[string]portalProcessingMaterialSnapshotRow, []app.ProcessingWorkOrderComponent, error) {
	var lines []portalProcessingMaterialSnapshotRow
	if err := json.Unmarshal([]byte(item.MaterialSnapshot), &lines); err != nil {
		return nil, nil, err
	}
	byKey := make(map[string]portalProcessingMaterialSnapshotRow, len(lines))
	view := make([]app.ProcessingWorkOrderComponent, 0, len(lines))
	// Counted specifications store the blend as a weight per item. Calculate
	// the displayed proportions from those native BOM values.
	netWeights := make([]float64, len(lines))
	totalNet := 0.0
	for i := range lines {
		line := lines[i]
		if line.ComponentType != "material" {
			continue
		}
		line.MaterialLossRate = 0
		grams, _, err := processingMaterialRates(line)
		if err != nil {
			return nil, nil, err
		}
		netWeights[i] = grams
		totalNet += grams
	}
	for i := range lines {
		line := &lines[i]
		var owner int64
		ownerSQL := fmt.Sprintf(`SELECT coalesce(owner_customer_id,0),is_semi_finished FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL FOR SHARE`, r.schema)
		if line.ComponentType == "finished_product" {
			ownerSQL = fmt.Sprintf(`SELECT coalesce(customer_id,0),false FROM %s.products WHERE id=$1 AND active FOR SHARE`, r.schema)
		}
		if err := tx.QueryRow(ctx, ownerSQL, line.MaterialID).Scan(&owner, &line.IsSemiFinished); err != nil {
			return nil, nil, err
		}
		line.OwnerType = "customer"
		if owner == 0 && line.ComponentType == "material" {
			line.OwnerType = "factory"
		} else if owner != customer {
			return nil, nil, fmt.Errorf("BOM 物料 %s 的货权不属于此客户或工厂", line.MaterialName)
		}
		if line.RatioPct == 0 && netWeights[i] > 0 && totalNet > 0 {
			line.DisplayRatioPct = math.Round(netWeights[i]*10000/totalNet) / 100
		}
		key := processingComponentKey(line.ComponentType, line.MaterialID, line.ComponentSpecG, line.ComponentBomSpecID)
		if other, ok := byKey[key]; ok {
			other.RatioPct += line.RatioPct
			other.DisplayRatioPct += line.DisplayRatioPct
			byKey[key] = other
		} else {
			byKey[key] = *line
		}
		grams, units, err := processingMaterialRates(*line)
		if err != nil {
			return nil, nil, err
		}
		unit := line.Unit
		quantity := units
		if grams > 0 {
			if factor := portalProcessingWeightUnitGrams(unit); factor > 0 {
				quantity = grams / factor
			} else {
				unit, quantity = "g", grams
			}
		}
		view = append(view, app.ProcessingWorkOrderComponent{IsSemiFinished: line.IsSemiFinished, MaterialID: line.MaterialID, Name: line.MaterialName, OwnerType: line.OwnerType, Unit: unit, QuantityPerUnit: quantity, RatioPct: processingDisplayRatio(*line)})
	}
	raw, err := json.Marshal(lines)
	item.MaterialSnapshot = string(raw)
	return byKey, view, err
}

func (r Repository) savePrivateProcessingProduct(ctx context.Context, tx pgx.Tx, p app.ProcessingWorkOrderType, publish bool, actor string) (app.ProcessingWorkOrderType, error) {
	if !publish {
		return p, fmt.Errorf("客户专属商品请先在商品创建器保存草稿，再回此处发布")
	}
	row, err := r.publishPrivateProcessingProductTx(ctx, tx, p, actor)
	if err != nil {
		return row, err
	}
	return row, tx.Commit(ctx)
}

func (r Repository) publishPrivateProcessingProductTx(ctx context.Context, tx pgx.Tx, p app.ProcessingWorkOrderType, actor string) (app.ProcessingWorkOrderType, error) {
	if err := r.configurePrivateProcessingProduct(ctx, tx, &p, actor); err != nil {
		return p, err
	}
	return r.storePrivateProcessingSpecTx(ctx, tx, p, actor)
}

func (r Repository) storePrivateProcessingSpecTx(ctx context.Context, tx pgx.Tx, p app.ProcessingWorkOrderType, actor string) (app.ProcessingWorkOrderType, error) {
	var duplicate bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.processing_work_order_types WHERE id<>$1 AND draft @> jsonb_build_object('product_id',$2::bigint,'bom_spec_id',$3::bigint))`, r.schema), p.ID, p.ProductID, p.BomSpecID).Scan(&duplicate); err != nil {
		return p, err
	}
	if duplicate {
		return p, fmt.Errorf("此客户商品规格已配置，请编辑原工单类型")
	}
	if p.ID == 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.processing_work_order_types(draft,creator_template_id) VALUES('{}',$1) RETURNING id`, r.schema), p.CreatorTemplateID).Scan(&p.ID); err != nil {
			return p, err
		}
		p.Revision = 1
	} else {
		var current app.ProcessingWorkOrderType
		var revision int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT draft,revision FROM %s.processing_work_order_types WHERE id=$1 FOR UPDATE`, r.schema), p.ID).Scan(&current, &revision); err != nil {
			return p, err
		}
		if p.Revision != revision || current.ProductID != p.ProductID || current.BomSpecID != p.BomSpecID {
			return p, app.ErrWorkOrderTypeConflict
		}
		p.Revision++
	}
	p.Status = "published"
	if err := tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.processing_work_order_type_versions(type_id,config,published_by)VALUES($1,'{}',$2)RETURNING id`, r.schema), p.ID, actor).Scan(&p.VersionID); err != nil {
		return p, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_work_order_type_versions SET config=$2 WHERE id=$1`, r.schema), p.VersionID, p); err != nil {
		return p, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_work_order_types SET draft=$2,revision=$3,published_version_id=$4,creator_template_id=$5,active=true,updated_at=now() WHERE id=$1`, r.schema), p.ID, p, p.Revision, p.VersionID, p.CreatorTemplateID); err != nil {
		return p, err
	}
	if err := pg.AuditInsertTx(ctx, tx, r.schema, actor, "processing_work_order_type", &p.ID, "publish", nil, nil, pg.StrPtr(p.Name), pg.AuditMeta{"product_id": p.ProductID, "bom_spec_id": p.BomSpecID, "bom_variant_id": p.BomVariantID, "customer_id": p.CustomerIDs[0], "creator_version_id": p.CreatorVersionID, "version_id": p.VersionID}); err != nil {
		return p, err
	}
	return p, nil
}

// EnablePrivateProcessingProductTx enrolls the product's current default BOM without
// requiring a Product Creator run. The caller commits the configuration and enrolment together.
func (r Repository) EnablePrivateProcessingProductTx(ctx context.Context, tx pgx.Tx, productID, customerID int64, actor string) error {
	_, err := r.enablePrivateProcessingProductTx(ctx, tx, productID, customerID, actor)
	return err
}

func (r Repository) RefreshPrivateProcessingDefaultBOMTx(ctx context.Context, tx pgx.Tx, productID, bomVersionID int64, actor string) error {
	var customerID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT p.customer_id FROM %[1]s.products p
		JOIN %[1]s.production_bom_output_bindings binding ON binding.output_type='product' AND binding.output_id=p.id AND binding.is_default
		WHERE p.id=$1 AND p.customer_id>0 AND p.active AND p.is_processing_product AND binding.bom_version_id=$2
		  AND EXISTS (SELECT 1 FROM %[1]s.processing_work_order_types t WHERE (t.draft->>'product_id')::bigint=p.id)
		FOR UPDATE OF p`, r.schema), productID, bomVersionID).Scan(&customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return r.EnablePrivateProcessingProductTx(ctx, tx, productID, customerID, actor)
}

func (r Repository) enablePrivateProcessingProductTx(ctx context.Context, tx pgx.Tx, productID, customerID int64, actor string) ([]int64, error) {
	if err := r.enablePrivateProcessingFlagTx(ctx, tx, customerID, productID, actor); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT spec.id,variant.id
		FROM %[1]s.production_bom_output_bindings b
		JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active'
		JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id AND v.status='published'
		JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=v.id
		JOIN %[1]s.production_bom_specs spec ON spec.id=variant.bom_spec_id AND spec.bom_id=b.bom_id
		WHERE b.output_type='product' AND b.output_id=$1 AND b.is_default
		ORDER BY spec.id,variant.id`, r.schema), productID)
	if err != nil {
		return nil, err
	}
	type specification struct{ id, variantID int64 }
	specs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (specification, error) {
		var result specification
		err := row.Scan(&result.id, &result.variantID)
		return result, err
	})
	if err != nil {
		return nil, err
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("商品缺少已发布的默认 BOM 或有效规格")
	}
	ids := make([]int64, 0, len(specs))
	for _, spec := range specs {
		p := app.ProcessingWorkOrderType{ProductID: productID, BomSpecID: spec.id, BomVariantID: spec.variantID, CustomerIDs: []int64{customerID}}
		var existing app.ProcessingWorkOrderType
		var active bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT draft,active FROM %s.processing_work_order_types WHERE draft @> jsonb_build_object('product_id',$1::bigint,'bom_spec_id',$2::bigint) FOR UPDATE`, r.schema), productID, spec.id).Scan(&existing, &active)
		if err == nil {
			p.ID, p.Revision = existing.ID, existing.Revision
			p.CreatorTemplateID, p.CreatorVersionID = existing.CreatorTemplateID, existing.CreatorVersionID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		identity, err := r.privateProcessingOutputTx(ctx, tx, customerID, p)
		if err != nil {
			return nil, err
		}
		name := existing.Name
		if name == "" {
			name = identity.ProductName
		}
		if err := r.configurePrivateProcessingSpecTx(ctx, tx, &p, identity, name); err != nil {
			return nil, fmt.Errorf("商品「%s」规格「%s」：%w", identity.ProductName, identity.SpecName, err)
		}
		if active && existing.VersionID > 0 && existing.BomVariantID == p.BomVariantID && len(existing.CustomerIDs) == 1 && existing.CustomerIDs[0] == customerID {
			ids = append(ids, existing.ID)
			continue
		}
		published, err := r.storePrivateProcessingSpecTx(ctx, tx, p, actor)
		if err != nil {
			return nil, err
		}
		ids = append(ids, published.ID)
	}
	return ids, nil
}

func (r Repository) privateProcessingProductOptions(ctx context.Context) ([]app.WorkOrderProductOption, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT spec.id,p.id,p.customer_id,variant.id,v.id,p.name||' · '||COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name),
		       COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit)
		FROM %[1]s.business_templates t
		JOIN %[1]s.business_template_versions v ON v.template_id=t.id AND v.version=t.published_version
		JOIN %[1]s.product_creator_runs run ON run.template_id=t.id
		JOIN %[1]s.product_creator_run_steps step ON step.run_id=run.id AND step.status='succeeded'
		JOIN %[1]s.production_bom_output_bindings b ON b.output_type='product' AND b.is_default
		     AND COALESCE(step.output_json->'publication',step.output_json) @> jsonb_build_object('bom_id',b.bom_id,'default',true)
		JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.status='published'
		JOIN %[1]s.products p ON p.id=b.output_id AND p.active AND p.customer_id>0
		JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=ver.id
		JOIN %[1]s.production_bom_specs spec ON spec.id=variant.bom_spec_id
		WHERE t.status='published' ORDER BY 6,1,5`, r.schema))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.WorkOrderProductOption, error) {
		var option app.WorkOrderProductOption
		err := row.Scan(&option.ID, &option.ParentID, &option.CustomerID, &option.VariantID, &option.CreatorVersionID, &option.Name, &option.Unit)
		return option, err
	})
}

func privateMaterialDetails(snapshot string, qty float64) ([]app.ProcessingMaterialPreview, error) {
	var lines []portalProcessingMaterialSnapshotRow
	if err := json.Unmarshal([]byte(snapshot), &lines); err != nil {
		return nil, nil // old imported rows need not have a convertible snapshot
	}
	var materials []app.ProcessingMaterialPreview
	for _, line := range lines {
		if line.OwnerType == "" {
			continue
		}
		g, n, err := portalProcessingFixedMaterialNeed(line, qty)
		if line.BatchInputG > 0 {
			g = line.BatchInputG
		}
		if err != nil {
			return nil, err
		}
		materials = append(materials, app.ProcessingMaterialPreview{IsSemiFinished: line.IsSemiFinished, MaterialID: line.MaterialID, MaterialName: line.MaterialName, Unit: line.Unit, OwnerType: line.OwnerType, RatioPct: processingDisplayRatio(line), ComponentType: line.ComponentType, RequiredG: g, RequiredUnits: n})
	}
	return materials, nil
}

// Keep percentage labels on the customer-facing detail separate from the
// actual recipe mode used by the production start policy.
func processingDisplayRatio(line portalProcessingMaterialSnapshotRow) float64 {
	if line.DisplayRatioPct > 0 {
		return line.DisplayRatioPct
	}
	return line.RatioPct
}

// EnableProcessingForCreatorRunTx attaches only default BOM specifications
// published by this run. Product creation and customer availability commit together.
func (r Repository) EnableProcessingForCreatorRunTx(ctx context.Context, tx pgx.Tx, runID int64, actor string) ([]int64, error) {
	if nodes := creator.SelectedProcessingPublicationNodes(ctx); len(nodes) > 0 {
		rows, err := tx.Query(ctx, fmt.Sprintf(`
			SELECT p.id,p.customer_id FROM %[1]s.product_creator_run_steps step
			JOIN %[1]s.products p ON p.id=(step.output_json->'object'->>'id')::bigint AND p.active AND p.customer_id>0
			WHERE step.run_id=$1 AND step.node_id=ANY($2::text[]) AND step.status='succeeded'
			  AND step.output_json->'object'->>'type'='product'
			  AND step.output_json->'object'->>'new'='true'
			ORDER BY p.id`, r.schema), runID, nodes)
		if err != nil {
			return nil, err
		}
		type target struct{ productID, customerID int64 }
		targets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (target, error) {
			var result target
			err := row.Scan(&result.productID, &result.customerID)
			return result, err
		})
		if err != nil {
			return nil, err
		}
		if len(targets) != len(nodes) {
			return nil, fmt.Errorf("用于代加工的商品必须是本次新建的客户专属商品")
		}
		var ids []int64
		for _, target := range targets {
			productIDs, err := r.enablePrivateProcessingProductTx(ctx, tx, target.productID, target.customerID, actor)
			if err != nil {
				return nil, err
			}
			ids = append(ids, productIDs...)
		}
		return ids, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT p.customer_id,p.id,spec.id,variant.id,t.id,v.id
		FROM %[1]s.product_creator_runs run
		JOIN %[1]s.business_templates t ON t.id=run.template_id AND t.status='published'
		JOIN %[1]s.business_template_versions v ON v.template_id=t.id AND v.version=t.published_version
		JOIN %[1]s.product_creator_run_steps step ON step.run_id=run.id AND step.status='succeeded'
		JOIN %[1]s.production_bom_output_bindings b ON b.output_type='product' AND b.is_default
		 AND COALESCE(step.output_json->'publication',step.output_json)
		  @> jsonb_build_object('bom_id',b.bom_id,'default',true)
		JOIN %[1]s.products p ON p.id=b.output_id AND p.customer_id>0 AND p.active
		JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=b.bom_version_id
		JOIN %[1]s.production_bom_specs spec ON spec.id=variant.bom_spec_id
		WHERE run.id=$1 ORDER BY p.customer_id,p.id,spec.id,variant.id`, r.schema), runID)
	if err != nil {
		return nil, err
	}
	bindings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.ProcessingWorkOrderType, error) {
		p := app.ProcessingWorkOrderType{CustomerIDs: []int64{0}}
		err := row.Scan(&p.CustomerIDs[0], &p.ProductID, &p.BomSpecID, &p.BomVariantID, &p.CreatorTemplateID, &p.CreatorVersionID)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return nil, fmt.Errorf("本次运行没有已发布默认 BOM 的客户专属商品")
	}
	ids := make([]int64, 0, len(bindings))
	for _, p := range bindings {
		if p.CustomerIDs[0] != bindings[0].CustomerIDs[0] {
			return nil, fmt.Errorf("请每次为同一个客户发布代加工商品")
		}
		if err := r.enablePrivateProcessingFlagTx(ctx, tx, p.CustomerIDs[0], p.ProductID, actor); err != nil {
			return nil, err
		}
		var existing app.ProcessingWorkOrderType
		var active bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT draft,active FROM %s.processing_work_order_types WHERE draft @> jsonb_build_object('product_id',$1::bigint,'bom_spec_id',$2::bigint) FOR UPDATE`, r.schema), p.ProductID, p.BomSpecID).Scan(&existing, &active)
		if err == nil {
			if active && existing.BomVariantID == p.BomVariantID && existing.CreatorVersionID == p.CreatorVersionID {
				ids = append(ids, existing.ID)
				continue
			}
			p.ID, p.Revision = existing.ID, existing.Revision
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		published, err := r.publishPrivateProcessingProductTx(ctx, tx, p, actor)
		if err != nil {
			return nil, err
		}
		ids = append(ids, published.ID)
	}
	return ids, nil
}
