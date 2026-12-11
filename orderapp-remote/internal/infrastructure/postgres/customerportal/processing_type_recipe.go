package customerportal

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	bom "orderapp/internal/application/bom"
	app "orderapp/internal/application/customerportal"
	pg "orderapp/internal/infrastructure/postgres"
	pgbom "orderapp/internal/infrastructure/postgres/bom"
)

func ensureTypeRecipeSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %[1]s.processing_job_requests
 ADD COLUMN IF NOT EXISTS work_order_type_id bigint NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS type_version_id bigint NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS work_order_type_name text NOT NULL DEFAULT '';
 CREATE TABLE IF NOT EXISTS %[1]s.customer_processing_type_recipes (
 customer_id bigint NOT NULL,type_version_id bigint NOT NULL,source_identity text NOT NULL,
 product_id bigint NOT NULL UNIQUE,bom_version_id bigint NOT NULL,bom_spec_id bigint NOT NULL,bom_variant_id bigint NOT NULL,
 PRIMARY KEY(customer_id,type_version_id,source_identity))`, schema))
	return err
}

func (r Repository) resolveWorkOrderRecipeTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand, p workOrderRecipe, create bool) (app.ProcessingRequestItemCommand, bool, error) {
	c := p.config
	source := p.source
	sourceTable := source.InventoryType
	if isWorkOrderProductSource(source) {
		sourceTable = "finished_product"
	}
	key := fmt.Sprintf("%s/%d/%d/%d/%d", sourceTable, source.ItemID, source.ProductID, source.BomSpecID, source.BomVariantID)
	line := app.ProcessingRequestItemCommand{StockSource: &source, Qty: cmd.Qty, OperationStepIDs: []int64{c.OperationStepID}}
	switch c.OutputKind {
	case "bulk_roasted":
		line.StockAction = "roast"
	case "bagged":
		line.StockAction = "pack"
	case "drip":
		line.StockAction = "drip"
	}
	if p.needsGrinding() {
		line.OperationStepIDs = []int64{c.GrindStepID, c.OperationStepID}
	}
	if create {
		_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("work-order-recipe/%d/%d/%s", cmd.CustomerID, c.VersionID, key))
		if err != nil {
			return line, false, err
		}
	}
	err := tx.QueryRow(ctx, fmt.Sprintf("SELECT product_id,bom_spec_id,bom_variant_id FROM %s.customer_processing_type_recipes WHERE customer_id=$1 AND type_version_id=$2 AND source_identity=$3", r.schema), cmd.CustomerID, c.VersionID, key).Scan(&line.ProductID, &line.BomSpecID, &line.BomVariantID)
	if err == nil {
		return line, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return line, false, err
	}
	if !create {
		return line, false, nil
	}
	ctx = pg.WithTransaction(ctx, tx)
	service := bom.NewService(pgbom.NewRepository(r.pool, r.schema))
	name := p.sourceName + " · " + c.Name
	actor := cmd.CreatedBy
	if actor == "" {
		actor = portalMiniActor(cmd.CreatedByMiniUserID)
	}
	// Reserve the product ID to derive a stable SKU code within this transaction.
	var seq int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT nextval(pg_get_serial_sequence('%s.products','id'))", r.schema)).Scan(&seq); err != nil {
		return line, false, err
	}
	code := fmt.Sprintf("CPO-%d", seq)
	productKind := "roasted_bean"
	if c.OutputKind == "drip" {
		productKind = "drip_bag"
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.products(id,name,sku_name,sku_code,product_kind,customer_id,visibility,is_processing_product,active,net_content_qty,net_content_unit)
 VALUES($1,$2,$2,$3,$4,$5,'customer_only',true,true,$6,'g') RETURNING id`, r.schema), seq, name, code, productKind, cmd.CustomerID, c.OutputGrams).Scan(&line.ProductID)
	if err != nil {
		return line, false, err
	}
	main := bom.ProductionBomDraftItem{ComponentType: "material", MaterialID: source.ItemID}
	if isWorkOrderProductSource(source) {
		main = bom.ProductionBomDraftItem{ComponentType: "product", ComponentProductID: source.ProductID, ComponentBomSpecID: source.BomSpecID}
	}
	if p.needsGrinding() {
		powder, powderCode, err := pg.NextMaterialIdentity(ctx, tx, r.schema, cmd.CustomerID)
		if err != nil {
			return line, false, err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished) VALUES($1,$2,$3,'powder','kg','kg',$4,true)`, r.schema), powder, powderCode, p.sourceName+" · 研磨粉", cmd.CustomerID)
		if err != nil {
			return line, false, err
		}
		main.ConsumeUnit, main.QtyPerUnit = p.sourceUnit, 1000/portalProcessingWeightUnitGrams(p.sourceUnit)
		cmd := bom.CreateProductionBomCommand{Name: name + " · 研磨", OutputType: "material", OutputID: powder, OutputMaterialID: powder, SpecificationMode: bom.ProductionBomSpecificationModeSingle, OutputQty: c.GrindYieldRate, OutputUnit: "kg", Actor: actor}
		draft := bom.UpdateProductionBomVersionDraftCommand{OutputQty: c.GrindYieldRate, OutputUnit: "kg", ProcessRouteID: c.GrindRouteID, Items: []bom.ProductionBomDraftItem{main}, Actor: actor}
		grind, e := service.CreateProductionBom(ctx, cmd)
		if e != nil {
			return line, false, e
		}
		draft.VersionID = grind.LatestVersionID
		if _, e = service.UpdateProductionBomVersionDraft(ctx, draft); e != nil {
			return line, false, e
		}
		if err = publishAndBindTypeBOM(ctx, service, cmd, grind); err != nil {
			return line, false, err
		}
		main = bom.ProductionBomDraftItem{ComponentType: "material", MaterialID: powder}
	}
	loss := float64(0)
	if c.OutputKind == "bulk_roasted" {
		main.ConsumeUnit, main.RatioPct = "ratio_pct", 100
		loss = 1 - c.YieldRate
	} else {
		main.ConsumeUnit, main.QtyPerUnit = "g", p.inputRate()
		if main.ComponentType == "product" {
			main.ConsumeUnit, main.QtyPerUnit = p.sourceUnit, p.inputRate()/portalProcessingWeightUnitGrams(p.sourceUnit)
		}
	}
	if p.logistics == nil && c.OutputKind == "bulk_roasted" {
		v := float64(c.OutputGrams)
		p.logistics = &v
	}
	variant := bom.ProductionBomDraftVariant{SpecKey: p.specKey, Name: p.specName, InventoryUnit: c.OutputUnit, IsDefault: true, LogisticsWeightG: p.logistics, ProcessRouteID: c.RouteID, MaterialLossRate: loss, Items: append([]bom.ProductionBomDraftItem{main}, p.packaging...)}
	output := bom.CreateProductionBomCommand{Name: name, OutputType: "product", OutputID: line.ProductID, OutputProductID: line.ProductID, SpecificationMode: bom.ProductionBomSpecificationModeSpecGroup, OutputQty: 1, OutputUnit: c.OutputUnit, Variants: []bom.ProductionBomDraftVariant{variant}, Actor: actor}
	result, err := service.CreateProductionBom(ctx, output)
	if err != nil {
		return line, false, err
	}
	outputVersion := result.LatestVersionID
	// An order instantiates precisely one published template variant with the selected main ingredient.
	// Keep that provenance in the native BOM editor before its publication checks run.
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET source_spec_template_version_id=$2,main_input_material_id=$3,main_input_component_type=$4,main_input_product_id=$5,main_input_bom_spec_id=$6 WHERE id=$1`, r.schema), outputVersion, c.SpecTemplateVersionID, main.MaterialID, main.ComponentType, main.ComponentProductID, main.ComponentBomSpecID)
	if err != nil {
		return line, false, err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.production_bom_specs s SET source_spec_template_id=t.template_id,source_spec_template_key=s.spec_key
 FROM %[1]s.production_bom_spec_template_versions t WHERE s.bom_id=$1 AND t.id=$2`, r.schema), result.ID, c.SpecTemplateVersionID)
	if err != nil {
		return line, false, err
	}
	err = publishAndBindTypeBOM(ctx, service, output, result)
	if err != nil {
		return line, false, err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT bom_spec_id,id FROM %s.production_bom_version_variants WHERE version_id=$1 AND is_default", r.schema), outputVersion).Scan(&line.BomSpecID, &line.BomVariantID)
	if err != nil {
		return line, false, err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_processing_type_recipes(customer_id,type_version_id,source_identity,product_id,bom_version_id,bom_spec_id,bom_variant_id) VALUES($1,$2,$3,$4,$5,$6,$7)", r.schema), cmd.CustomerID, c.VersionID, key, line.ProductID, outputVersion, line.BomSpecID, line.BomVariantID)
	return line, err == nil, err
}

func publishAndBindTypeBOM(ctx context.Context, svc *bom.Service, cmd bom.CreateProductionBomCommand, summary bom.ProductionBomSummary) error {
	if err := svc.PublishProductionBomVersion(ctx, bom.PublishProductionBomVersionCommand{VersionID: summary.LatestVersionID, Actor: cmd.Actor}); err != nil {
		return err
	}
	_, err := svc.BindProductionBomOutput(ctx, bom.BindProductionBomOutputCommand{OutputType: cmd.OutputType, OutputID: cmd.OutputID, BomID: summary.ID, BomVersionID: summary.LatestVersionID, Actor: cmd.Actor})
	return err
}
