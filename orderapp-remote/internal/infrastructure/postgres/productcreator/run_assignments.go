package productcreator

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	bomapp "orderapp/internal/application/bom"
	app "orderapp/internal/application/productcreator"
)

type creatorAssignmentReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (e BusinessExecutor) assignmentReader(ctx context.Context) creatorAssignmentReader {
	if tx := queryWithTransaction(ctx); tx != nil {
		return tx
	}
	return e.pool
}

func (e BusinessExecutor) inspectRunAssignments(ctx context.Context, run app.Run, details map[string]map[string]any) []app.ValidationIssue {
	// Runs saved before the scoped creator continue to validate and persist
	// their existing factory classification assignments through assignBusinessGroup.
	settings, scoped := run.Inputs["__run_settings"]
	if !scoped {
		return nil
	}
	defaultCustomerID := positiveNumber(settings["default_customer_id"])
	var issues []app.ValidationIssue
	owners := make(map[string]map[string]int64)
	for _, node := range run.Workflow.Nodes {
		values := run.Inputs[node.ID]
		if values == nil {
			continue
		}
		switch node.Kind {
		case app.ModuleMaterial, app.ModuleProduct, app.ModuleBOM:
		default:
			continue
		}
		if details[node.ID] == nil {
			details[node.ID] = map[string]any{}
		}
		var summaries []map[string]any
		inspect := func(entry map[string]any, usage, ownerField, field string) {
			id := positiveNumber(entry[ownerField])
			rowID := stringValue(entry["row_id"])
			reused := stringValue(entry["action"]) == "reuse" || app.IsReusedOutput(run.Workflow, node, run.Inputs)
			if node.Kind == app.ModuleProduct && stringValue(node.Config["data_role"]) == "input" {
				reused = true
			}
			if reused {
				if owner, err := e.reusedAssignmentOwner(ctx, node, entry); err != nil {
					issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field + ownerField, Code: "reference_owner_unavailable", Message: "引用的档案已停用或归属改变，请重新选择"})
					return
				} else if node.Kind != app.ModuleBOM && owner != id {
					issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field + ownerField, Code: "reference_owner_changed", Message: "引用的档案归属已改变，请重新选择"})
					return
				}
				if id > 0 && id != defaultCustomerID {
					issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field + ownerField, Code: "reference_owner_outside_scope", Message: "引用的档案属于其他客户，请选择本客户或本公司的档案"})
					return
				}
			}
			if owners[node.ID] == nil {
				owners[node.ID] = map[string]int64{}
			}
			if rowID == "" {
				owners[node.ID]["output"] = id
				owners[node.ID]["material"] = id
				owners[node.ID]["product"] = id
				if specID := positiveNumber(entry["bom_spec_id"]); specID > 0 {
					owners[node.ID][fmt.Sprint(specID)] = id
				}
			} else {
				owners[node.ID][rowID] = id
			}
			summary := map[string]any{"name": defaultString(stringValue(entry["name"]), node.Name), "owner_customer_id": id, "owner_name": "本公司", "classification_name": "未分类"}
			if rowID != "" {
				summary["row_id"] = rowID
			}
			if id > 0 {
				var name string
				err := e.assignmentReader(ctx).QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s.customers WHERE id=$1 AND active", e.schema), id).Scan(&name)
				if err != nil {
					issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field + ownerField, Code: "owner_unavailable", Message: "归属客户不存在或已停用，请重新选择"})
					return
				}
				summary["owner_name"] = name
			}
			if !reused {
				name, customerNodeID, err := e.runClassification(ctx, id, usage, entry)
				if err != nil {
					issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field + "classification_group_id", Code: "classification_unavailable", Message: err.Error()})
					return
				}
				if name != "" {
					summary["classification_name"] = name
					if customerNodeID > 0 {
						entry["classification_customer_node_id"] = customerNodeID
					}
				}
			} else if name := e.referencedClassification(ctx, node, id, usage, entry); name != "" {
				summary["classification_name"] = name
			}
			summaries = append(summaries, summary)
		}
		switch node.Kind {
		case app.ModuleBOM:
			inspect(values, "production_bom", "owner_customer_id", "")
		case app.ModuleProduct:
			inspect(values, "product_catalog", "customer_id", "")
		case app.ModuleMaterial:
			if stringValue(node.Config["data_role"]) == "output" {
				inspect(values, "material_catalog", "owner_customer_id", "")
			} else {
				for _, row := range mapRows(values["rows"]) {
					inspect(row, "material_catalog", "owner_customer_id", "rows."+stringValue(row["row_id"])+".")
				}
			}
		}
		if len(summaries) > 0 {
			details[node.ID]["assignments"] = summaries
		}
	}
	return append(issues, inspectCreatorBOMOwners(run, owners)...)
}

func (e BusinessExecutor) reusedAssignmentOwner(ctx context.Context, node app.Node, entry map[string]any) (int64, error) {
	var query string
	var id int64
	switch node.Kind {
	case app.ModuleMaterial:
		query = fmt.Sprintf("SELECT COALESCE(owner_customer_id,0) FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL", e.schema)
		id = positiveNumber(entry["material_id"])
	case app.ModuleProduct:
		query = fmt.Sprintf("SELECT COALESCE(customer_id,0) FROM %s.products WHERE id=$1 AND active", e.schema)
		id = positiveNumber(entry["product_id"])
	default:
		return 0, nil
	}
	var owner int64
	err := e.assignmentReader(ctx).QueryRow(ctx, query, id).Scan(&owner)
	return owner, err
}

func (e BusinessExecutor) referencedClassification(ctx context.Context, node app.Node, ownerID int64, usage string, entry map[string]any) string {
	objectKey := string(node.Kind)
	if node.Kind == app.ModuleBOM {
		objectKey = "production_bom"
	}
	id := positiveNumber(entry[string(node.Kind)+"_id"])
	if id == 0 {
		return ""
	}
	var groupID, itemID int64
	err := e.assignmentReader(ctx).QueryRow(ctx, fmt.Sprintf(`SELECT group_id,group_item_id FROM %s.business_group_assignments
		WHERE usage_key=$1 AND object_key=$2 AND object_id=$3 AND object_ref='' ORDER BY id DESC LIMIT 1`, e.schema), usage, objectKey, id).Scan(&groupID, &itemID)
	if err != nil {
		return ""
	}
	classification := map[string]any{"classification_group_id": groupID, "classification_item_id": itemID}
	name, _, err := e.runClassification(ctx, ownerID, usage, classification)
	if err != nil && ownerID > 0 {
		// Historic customer objects may still have a factory category. Show its
		// archived name while continuing to require customer nodes for new writes.
		name, _, _ = e.runClassification(ctx, 0, usage, classification)
	}
	return name
}

func inspectCreatorBOMOwners(run app.Run, owners map[string]map[string]int64) []app.ValidationIssue {
	var issues []app.ValidationIssue
	for _, node := range run.Workflow.Nodes {
		if node.Kind != app.ModuleBOM {
			continue
		}
		values := run.Inputs[node.ID]
		bomOwnerID := positiveNumber(values["owner_customer_id"])
		check := func(nodeID, rowID, field string) {
			source := owners[nodeID]
			ownerID, exists := source[rowID]
			if !exists {
				ownerID, exists = source["output"]
			}
			if exists && ownerID > 0 && ownerID != bomOwnerID {
				message := "客户 BOM 只能使用该客户自己的物料或工厂物料"
				if bomOwnerID == 0 {
					message = "本公司 BOM 不能引用客户物料，请调整产出归属或更换物料"
				}
				issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: field, Code: "material_owner_mismatch", Message: message})
			}
		}
		if run.Workflow.Version >= 4 && stringValue(node.Config["output_type"]) == "product" {
			check(stringValue(values["main_input_source_node_id"]), stringValue(values["main_input_source_row_id"]), "main_input_source_node_id")
		} else {
			for _, component := range mapRows(values["components"]) {
				check(stringValue(component["source_node_id"]), stringValue(component["source_row_id"]), "components."+stringValue(component["row_id"])+".source_node_id")
			}
		}
	}
	return issues
}

func inspectProcessingOutputPreview(run app.Run, details map[string]map[string]any) []app.ValidationIssue {
	var issues []app.ValidationIssue
	bomByOutput := make(map[string]string)
	for _, edge := range run.Workflow.Edges {
		if edge.Kind == app.EdgeData && edge.SourceHandle == "assembly" && edge.TargetHandle == "from_bom" {
			bomByOutput[edge.Target] = edge.Source
		}
	}
	for _, node := range run.Workflow.Nodes {
		values := run.Inputs[node.ID]
		if node.Kind != app.ModuleProduct || !boolValue(values["enable_processing"]) {
			continue
		}
		if positiveNumber(values["customer_id"]) == 0 || app.IsReusedOutput(run.Workflow, node, run.Inputs) {
			issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: "enable_processing", Code: "processing_output_not_customer_new", Message: "请选择新建的客户专属商品，已有商品可在客户商品配置中启用代加工"})
			continue
		}
		configuration, _ := details[bomByOutput[node.ID]]["specification_template"].(map[string]any)
		variants, _ := configuration["variants"].([]bomapp.ProductionBomSpecTemplateVariant)
		if len(variants) == 0 {
			issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: "enable_processing", Code: "processing_specs_unavailable", Message: "启用代加工需要有效的默认 BOM 和商品规格"})
			continue
		}
		names := make([]string, 0, len(variants))
		for _, variant := range variants {
			if variant.ProcessRouteID <= 0 {
				issues = append(issues, app.ValidationIssue{NodeID: node.ID, Field: "enable_processing", Code: "processing_route_required", Message: fmt.Sprintf("规格「%s」缺少可执行工艺，补齐后可启用代加工", variant.Name)})
				continue
			}
			names = append(names, variant.Name)
		}
		if details[node.ID] == nil {
			details[node.ID] = map[string]any{}
		}
		details[node.ID]["processing"] = map[string]any{"enabled": true, "spec_names": names, "spec_count": len(names)}
	}
	return issues
}

func (e BusinessExecutor) runClassification(ctx context.Context, ownerID int64, usage string, values map[string]any) (string, int64, error) {
	groupID, itemID := positiveNumber(values["classification_group_id"]), positiveNumber(values["classification_item_id"])
	nodeID := positiveNumber(values["classification_customer_node_id"])
	if groupID == 0 && itemID == 0 && nodeID == 0 {
		return "", 0, nil
	}
	if groupID <= 0 || (ownerID == 0 && nodeID != 0) {
		return "", 0, fmt.Errorf("分类与归属不匹配，请重新选择")
	}
	reader := e.assignmentReader(ctx)
	var groupName, itemName string
	query := fmt.Sprintf(`SELECT g.name,COALESCE(i.name,'') FROM %[1]s.business_groups g
		JOIN %[1]s.business_group_usages u ON u.group_id=g.id AND u.active AND lower(u.usage_key)=lower($3)
		LEFT JOIN %[1]s.business_group_items i ON i.group_id=g.id AND i.id=$2 AND i.active
		WHERE g.id=$1 AND g.active AND ($2=0 OR i.id IS NOT NULL)`, e.schema)
	if err := reader.QueryRow(ctx, query, groupID, itemID, usage).Scan(&groupName, &itemName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, fmt.Errorf("所选分类在当前档案中未启用，请重新选择")
		}
		return "", 0, err
	}
	if ownerID == 0 {
		if itemName != "" {
			return groupName + " / " + itemName, 0, nil
		}
		return groupName, 0, nil
	}
	var name string
	query = fmt.Sprintf(`WITH RECURSIVE category_path AS (
		SELECT id,source_group_id,source_item_id,parent_source_item_id,name,ARRAY[id] visited,0 depth
		FROM %[1]s.customer_product_catalog_nodes WHERE customer_id=$1 AND source_group_id=$2 AND source_item_id=$3 AND ($4=0 OR id=$4)
		UNION ALL
		SELECT c.id,c.source_group_id,c.source_item_id,c.parent_source_item_id,c.name,p.visited||c.id,p.depth+1
		FROM %[1]s.customer_product_catalog_nodes c JOIN category_path p ON c.customer_id=$1 AND c.source_group_id=p.source_group_id
			AND c.source_item_id=p.parent_source_item_id AND p.source_item_id<>0 AND NOT c.id=ANY(p.visited)
	) SELECT min(id) FILTER (WHERE depth=0),string_agg(name,' / ' ORDER BY depth DESC) FROM category_path HAVING count(*)>0`, e.schema)
	if err := reader.QueryRow(ctx, query, ownerID, groupID, itemID, nodeID).Scan(&nodeID, &name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, fmt.Errorf("分类不属于当前客户，请选择该客户的目录")
		}
		return "", 0, err
	}
	return name, nodeID, nil
}
