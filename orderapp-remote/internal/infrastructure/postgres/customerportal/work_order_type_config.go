package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	bomapp "orderapp/internal/application/bom"
	app "orderapp/internal/application/customerportal"
	creator "orderapp/internal/application/productcreator"
	pg "orderapp/internal/infrastructure/postgres"
	bompg "orderapp/internal/infrastructure/postgres/bom"
	"strings"
)

func ensureWorkOrderTypesSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s.processing_work_order_types (
 id bigserial PRIMARY KEY, draft jsonb NOT NULL, revision bigint NOT NULL DEFAULT 1, creator_template_id bigint NOT NULL, published_version_id bigint NOT NULL DEFAULT 0, active boolean NOT NULL DEFAULT true, updated_at timestamptz NOT NULL DEFAULT now());
 CREATE TABLE IF NOT EXISTS %[1]s.processing_work_order_type_versions (id bigserial PRIMARY KEY, type_id bigint NOT NULL REFERENCES %[1]s.processing_work_order_types(id), config jsonb NOT NULL, published_at timestamptz NOT NULL DEFAULT now(), published_by text NOT NULL);
 ALTER TABLE %[1]s.processing_work_order_types DROP CONSTRAINT IF EXISTS processing_work_order_types_creator_template_id_key`, schema))
	return err
}

func (r Repository) SaveWorkOrderType(ctx context.Context, p app.ProcessingWorkOrderType, publish bool, actor string) (app.ProcessingWorkOrderType, error) {
	p.Name = strings.TrimSpace(p.Name)
	if (p.Name == "" && p.ProductID <= 0) || !validTypeStatus(p.Status) {
		return p, fmt.Errorf("请填写有效的工单类型名称与状态")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return p, err
	}
	defer tx.Rollback(ctx)
	newType := p.ID == 0
	if p.Status == "disabled" && !publish {
		if newType {
			return p, fmt.Errorf("请选择已保存的工单类型")
		}
		return r.disableWorkOrderType(ctx, tx, p.ID, p.Revision, actor)
	}
	if p.ProductID != 0 || p.OutputKind == "private_product" {
		return r.savePrivateProcessingProduct(ctx, tx, p, publish, actor)
	}
	if p.OutputKind == "bulk_roasted" {
		p.OutputUnit = "kg"
		p.OutputGrams = 1000
		p.SpecTemplateVariantID = 0
		p.SpecTemplateVersionID = 0
		if p.RouteID > 0 && p.YieldRate > 0 && p.YieldRate <= 1 {
			if err = r.bindBulkRoastSpec(ctx, tx, &p, actor); err != nil {
				return p, err
			}
		}
	}
	if p.OutputKind != "drip" || p.InputKind == "powder" {
		p.GrindRouteID = 0
		p.GrindStepID = 0
		p.GrindYieldRate = 0
	}
	p.Sources = nil
	p.CanvasError = ""
	p.OutputNodeID = "output"
	if p.AllCustomers {
		p.CustomerIDs = nil
	}
	if publish {
		if !p.AllCustomers && len(p.CustomerIDs) == 0 {
			return p, fmt.Errorf("请选择可使用此类型的客户")
		}
		if len(p.CustomerIDs) > 0 {
			var count int
			if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.customers WHERE id=ANY($1)", r.schema), p.CustomerIDs).Scan(&count); err != nil {
				return p, err
			}
			if count != len(p.CustomerIDs) {
				return p, fmt.Errorf("客户选择已变化，请刷新")
			}
		}
		if err := r.validateTypeConfiguration(ctx, tx, &p); err != nil {
			return p, err
		}
	}
	previouslyActive := true
	var existingCfg app.ProcessingWorkOrderType
	if !newType {
		var revision, creatorID, currentVersion int64
		var cfg []byte
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT revision,creator_template_id,draft,published_version_id,active FROM %s.processing_work_order_types WHERE id=$1 FOR UPDATE", r.schema), p.ID).Scan(&revision, &creatorID, &cfg, &currentVersion, &previouslyActive)
		if err != nil {
			return p, err
		}
		if revision != p.Revision || creatorID != p.CreatorTemplateID {
			return p, app.ErrWorkOrderTypeConflict
		}
		if err = json.Unmarshal(cfg, &existingCfg); err != nil {
			return p, err
		}
		if existingCfg.ProductID > 0 {
			return p, app.ErrWorkOrderTypeConflict
		}
		p.VersionID = currentVersion
		p.CreatorVersionID = existingCfg.CreatorVersionID
	} else {
		p.Revision = 0
		p.CreatorTemplateID = 0
		p.VersionID = 0
		p.CreatorVersionID = 0
	}
	graph := p.CreatorWorkflow()
	var creatorRev int64
	if !newType {
		var existingGraph creator.Workflow
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT revision,draft_graph FROM %s.business_templates WHERE id=$1 AND status<>'disabled' FOR UPDATE", r.schema), p.CreatorTemplateID).Scan(&creatorRev, &existingGraph)
		if err != nil {
			return p, err
		}
		if creatorRev != p.CreatorRevision {
			return p, app.ErrWorkOrderTypeConflict
		}
		if creatorRev != existingCfg.CreatorRevision {
			if err := checkTypeCanvasEdits(existingCfg.CreatorWorkflow(), existingGraph, existingCfg.OutputKind == "bulk_roasted"); err != nil {
				return p, err
			}
		}
		// Preserve canvas positions, labels and variables when the type form is used to edit its workflow.
		for i, n := range graph.Nodes {
			for _, old := range existingGraph.Nodes {
				if old.ID == n.ID && old.Kind == n.Kind {
					graph.Nodes[i].X, graph.Nodes[i].Y = old.X, old.Y
					graph.Nodes[i].Name = old.Name
				}
			}
		}
		graph.Variables = existingGraph.Variables
	}
	if publish {
		if issues := creator.ValidateWorkflow(graph); len(issues) > 0 {
			return p, fmt.Errorf("BOM 模板配置无效：%s", issues[0].Message)
		}
	}
	graphJSON, err := json.Marshal(graph)
	if err != nil {
		return p, err
	}
	if newType {
		err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.business_templates(name,description,draft_graph,created_by,updated_by)VALUES($1,'客户工单类型',$2,$3,$3) RETURNING id,revision`, r.schema), p.Name, graphJSON, actor).Scan(&p.CreatorTemplateID, &p.CreatorRevision)
	} else {
		err = tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %s.business_templates SET name=$2,draft_graph=$3,updated_by=$4,updated_at=now(),revision=revision+1 WHERE id=$1 RETURNING revision`, r.schema), p.CreatorTemplateID, p.Name, graphJSON, actor).Scan(&p.CreatorRevision)
	}
	if err != nil {
		return p, err
	}
	action := "save"
	if publish {
		var v int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %[1]s.business_template_versions(template_id,version,name,description,workflow,published_by) SELECT $1,COALESCE(MAX(version),0)+1,$2,'客户工单类型',$3,$4 FROM %[1]s.business_template_versions WHERE template_id=$1 RETURNING id,version`, r.schema), p.CreatorTemplateID, p.Name, graphJSON, actor).Scan(&p.CreatorVersionID, &v)
		if err != nil {
			return p, err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.business_templates SET status='published',published_version=$2 WHERE id=$1`, r.schema), p.CreatorTemplateID, v)
		if err != nil {
			return p, err
		}
		action = "publish"
		p.Status = "published"
	} else {
		p.Status = "draft"
	}
	p.Revision++
	if newType {
		err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.processing_work_order_types(draft,creator_template_id) VALUES('{}',$1) RETURNING id", r.schema), p.CreatorTemplateID).Scan(&p.ID)
		if err != nil {
			return p, err
		}
	}
	if publish {
		err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.processing_work_order_type_versions(type_id,config,published_by)VALUES($1,'{}',$2)RETURNING id`, r.schema), p.ID, actor).Scan(&p.VersionID)
		if err != nil {
			return p, err
		}
	}
	cfg, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	if publish {
		_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_work_order_type_versions SET config=$2 WHERE id=$1", r.schema), p.VersionID, cfg)
		if err != nil {
			return p, err
		}
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_work_order_types SET draft=$2,revision=$3,published_version_id=$4,active=$5,updated_at=now() WHERE id=$1", r.schema), p.ID, cfg, p.Revision, p.VersionID, publish || previouslyActive)
	if err != nil {
		return p, err
	}
	if err := pg.AuditInsertTx(ctx, tx, r.schema, actor, "processing_work_order_type", &p.ID, action, nil, nil, pg.StrPtr(p.Name), pg.AuditMeta{"version_id": p.VersionID, "creator_template_id": p.CreatorTemplateID, "creator_version_id": p.CreatorVersionID, "customer_ids": p.CustomerIDs, "all_customers": p.AllCustomers}); err != nil {
		return p, err
	}
	return p, tx.Commit(ctx)
}

// Stopping new orders must remain possible even while the linked creator
// draft contains unfinished edits. Leave both its graph and publication intact.
func (r Repository) disableWorkOrderType(ctx context.Context, tx pgx.Tx, id, revision int64, actor string) (app.ProcessingWorkOrderType, error) {
	var p app.ProcessingWorkOrderType
	var current int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT draft,revision FROM %s.processing_work_order_types WHERE id=$1 FOR UPDATE", r.schema), id).Scan(&p, &current); err != nil {
		return p, err
	}
	if current != revision {
		return p, app.ErrWorkOrderTypeConflict
	}
	p.Status = "disabled"
	p.Revision = current + 1
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_work_order_types SET active=false,draft=$2,revision=$3,updated_at=now() WHERE id=$1", r.schema), id, p, p.Revision); err != nil {
		return p, err
	}
	if err := pg.AuditInsertTx(ctx, tx, r.schema, actor, "processing_work_order_type", &id, "disable", nil, nil, pg.StrPtr(p.Name), pg.AuditMeta{"version_id": p.VersionID}); err != nil {
		return p, err
	}
	return p, tx.Commit(ctx)
}

func validTypeStatus(s string) bool {
	return s == "" || s == "published" || s == "draft" || s == "disabled"
}
func (r Repository) validateTypeConfiguration(ctx context.Context, tx pgx.Tx, p *app.ProcessingWorkOrderType) error {
	if err := p.ValidatePublication(); err != nil {
		return err
	}
	for idx, pair := range [][2]int64{{p.RouteID, p.OperationStepID}, {p.GrindRouteID, p.GrindStepID}} {
		if pair[0] == 0 {
			continue
		}
		var ok bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %[1]s.process_route_operations s JOIN %[1]s.process_routes r ON r.id=s.route_id WHERE r.id=$1 AND r.status='active' AND s.id=$2 AND s.operation_id>0)`, r.schema), pair[0], pair[1]).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("选择的工序未绑定有效工艺路线")
		}
		unit := p.OutputUnit
		if idx == 1 {
			unit = "kg"
		}
		if err = bompg.ValidateOperationCostForOutput(ctx, tx, r.schema, pair[0], unit); err != nil {
			return err
		}
	}
	if p.OutputKind != "bulk_roasted" {
		var unit string
		var grams int64
		var logistics *float64
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.inventory_unit,v.logistics_weight_g::float8,`+specNetGramsSQL+` FROM %[1]s.production_bom_spec_template_variants v JOIN %[1]s.production_bom_spec_template_versions ver ON ver.id=v.version_id AND ver.status='published' AND ver.published_at IS NOT NULL JOIN %[1]s.production_bom_spec_templates t ON t.id=ver.template_id AND t.active WHERE ver.id=$1 AND v.id=$2`, r.schema), p.SpecTemplateVersionID, p.SpecTemplateVariantID).Scan(&unit, &logistics, &grams)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("选择的规格不属于已发布模板")
		}
		if err != nil {
			return err
		}
		if err = bomapp.ValidateLogisticsWeightG(logistics, true); err != nil {
			return fmt.Errorf("规格与包材模板：%w", err)
		}
		if grams <= 0 {
			return fmt.Errorf("请选择含一条可按克计量的固定主料用量的袋装规格")
		}
		if grams != p.OutputGrams {
			return fmt.Errorf("此规格每%s的主原料净重为 %d g，请核对单位净重", unit, grams)
		}
		if unit != p.OutputUnit || !isCountProcessingUnit(unit) {
			return fmt.Errorf("产出须使用与规格与包材模板一致的计数单位")
		}
		var invalid bool
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.production_bom_spec_template_variant_items i LEFT JOIN %[1]s.materials m ON m.id=i.material_id WHERE i.variant_id=$1 AND NOT i.is_main_input AND (i.component_type<>'material' OR m.id IS NULL OR m.deprecated_at IS NOT NULL OR lower(trim(m.kind)) NOT IN ('pack','packaging','packaging_material','package','packing','包材','包装材料') OR (m.owner_customer_id>0 AND ($2 OR cardinality($3::bigint[])<>1 OR m.owner_customer_id<>all($3::bigint[])))))`, r.schema), p.SpecTemplateVariantID, p.AllCustomers, p.CustomerIDs).Scan(&invalid)
		if err != nil {
			return err
		}
		if invalid {
			return fmt.Errorf("规格附加用料须为可供所选客户使用的有效包材")
		}
	}
	return nil
}

// The order type accepts weight-based coffee as the main input. For such
// materials the template placeholder's inventory unit is kg.
const specNetGramsSQL = `COALESCE((SELECT CASE WHEN count(*)=1 AND sum(g)=trunc(sum(g)) THEN sum(g)::bigint ELSE 0 END FROM (SELECT CASE WHEN i.consume_unit IN ('克','g') THEN i.qty_per_unit WHEN i.consume_unit IN ('main_input_unit','kg','千克','公斤','fixed_qty') THEN i.qty_per_unit*1000 ELSE 0 END g FROM %[1]s.production_bom_spec_template_variant_items i WHERE i.variant_id=v.id AND i.is_main_input) q),0)`

func isCountProcessingUnit(unit string) bool {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "", "kg", "g", "千克", "克", "公斤":
		return false
	default:
		return true
	}
}

func (r Repository) WorkOrderTypeSettings(ctx context.Context) (app.WorkOrderTypeSettings, error) {
	result := app.WorkOrderTypeSettings{Rows: []app.ProcessingWorkOrderType{}}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT t.draft,b.revision,b.draft_graph,b.name FROM %[1]s.processing_work_order_types t JOIN %[1]s.business_templates b ON b.id=t.creator_template_id ORDER BY t.id`, r.schema))
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var p app.ProcessingWorkOrderType
		var rev int64
		var g creator.Workflow
		var templateName string
		if err = rows.Scan(&p, &rev, &g, &templateName); err != nil {
			rows.Close()
			return result, err
		}
		if p.ProductID == 0 && rev != p.CreatorRevision {
			if e := checkTypeCanvasEdits(p.CreatorWorkflow(), g, p.OutputKind == "bulk_roasted"); e != nil {
				p.CanvasError = e.Error()
			}
			p.Name = templateName
			if p.Status == "published" {
				p.Status = "draft"
			}
			syncTypeFromGraph(&p, g)
		}
		p.CreatorRevision = rev
		result.Rows = append(result.Rows, p)
	}
	rows.Close()
	if rows.Err() != nil {
		return result, rows.Err()
	}
	opts := func(query string) ([]app.WorkOrderConfigOption, error) {
		rows, err := r.pool.Query(ctx, fmt.Sprintf(query, r.schema))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		result := []app.WorkOrderConfigOption{}
		for rows.Next() {
			var o app.WorkOrderConfigOption
			if err := rows.Scan(&o.ID, &o.Name, &o.ParentID, &o.Unit, &o.Grams); err != nil {
				return nil, err
			}
			result = append(result, o)
		}
		return result, rows.Err()
	}
	result.Steps, err = opts(`SELECT s.id,r.name||' · '||s.operation,r.id,'',0::bigint FROM %[1]s.process_route_operations s JOIN %[1]s.process_routes r ON r.id=s.route_id WHERE r.status='active' AND s.operation_id>0 ORDER BY r.name,s.seq,s.id`)
	if err != nil {
		return result, err
	}
	result.Specs, err = opts(`SELECT v.id,t.name||' · '||ver.version_no||' · '||v.name,ver.id,v.inventory_unit,` + specNetGramsSQL + ` FROM %[1]s.production_bom_spec_template_variants v JOIN %[1]s.production_bom_spec_template_versions ver ON ver.id=v.version_id AND ver.status='published' AND ver.published_at IS NOT NULL JOIN %[1]s.production_bom_spec_templates t ON t.id=ver.template_id WHERE t.active AND lower(trim(v.inventory_unit)) NOT IN ('kg','g','克','千克','公斤') ORDER BY t.name,ver.id DESC,v.sort_order`)
	if err != nil {
		return result, err
	}
	result.Customers, err = opts(`SELECT id,name,0::bigint,'',0::bigint FROM %s.customers ORDER BY name,id`)
	if err != nil {
		return result, err
	}
	result.CreatorTemplates, err = opts(`SELECT v.id,v.name,t.id,'',0::bigint FROM %[1]s.business_templates t JOIN %[1]s.business_template_versions v ON v.template_id=t.id AND v.version=t.published_version WHERE t.status='published' ORDER BY v.name,v.id`)
	if err == nil {
		result.Products, err = r.privateProcessingProductOptions(ctx)
	}
	return result, err
}
func syncTypeFromGraph(p *app.ProcessingWorkOrderType, g creator.Workflow) {
	number := func(v any) float64 { x, _ := v.(float64); return x }
	for _, n := range g.Nodes {
		switch n.ID {
		case "route":
			if id := int64(number(n.Config["route_id"])); id != p.RouteID {
				p.RouteID = id
				p.OperationStepID = 0
			}
		case "grind-route":
			if id := int64(number(n.Config["route_id"])); id != p.GrindRouteID {
				p.GrindRouteID = id
				p.GrindStepID = 0
			}
		case "bom":
			if id := int64(number(n.Config["spec_template_version_id"])); id != p.SpecTemplateVersionID {
				p.SpecTemplateVersionID = id
				p.SpecTemplateVariantID = 0
			}
		case "grinding":
			p.GrindYieldRate = 1 - number(n.Config["material_loss_rate"])
		}
	}
}
