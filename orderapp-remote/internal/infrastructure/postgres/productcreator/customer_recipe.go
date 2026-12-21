package productcreator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	bom "orderapp/internal/application/bom"
	pg "orderapp/internal/infrastructure/postgres"
	pgbom "orderapp/internal/infrastructure/postgres/bom"
)

// Customer recipe outputs are pinned by material identity: every published ingredient
// points to the derivative for its specific source version and upstream ingredients.
// A selective upgrade can therefore use the ordinary production and allocation paths.
type recipeMaterial struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Kind  string `json:"kind"`
	Owner int64  `json:"owner_customer_id"`
	Semi  bool   `json:"is_semi_finished"`
}
type recipeNode struct {
	recipeMaterial
	Version     int64                        `json:"version_id,omitempty"`
	BOM         int64                        `json:"bom_id,omitempty"`
	Route       int64                        `json:"process_route_id,omitempty"`
	Qty         float64                      `json:"output_qty,omitempty"`
	OutputUnit  string                       `json:"output_unit,omitempty"`
	Loss        float64                      `json:"material_loss_rate,omitempty"`
	Fields      string                       `json:"special_attrs_schema_json,omitempty"`
	Values      string                       `json:"special_attrs_json,omitempty"`
	Items       []bom.ProductionBomDraftItem `json:"items,omitempty"`
	Children    []*recipeNode                `json:"inputs,omitempty"`
	Replacement *recipeMaterial              `json:"customer_material,omitempty"`
}
type recipeInputs map[int64]int64

func decodeRecipeInputs(v any) (recipeInputs, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var mapping recipeInputs
	if err = json.Unmarshal(raw, &mapping); err != nil {
		return nil, fmt.Errorf("客户原料对应关系无效")
	}
	return mapping, nil
}

func recipeArchive(ctx context.Context, q referenceReader, schema string, id int64) (recipeMaterial, error) {
	var m recipeMaterial
	err := q.QueryRow(ctx, fmt.Sprintf("SELECT id,name,unit,kind,owner_customer_id,is_semi_finished FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL FOR SHARE", schema), id).Scan(&m.ID, &m.Name, &m.Unit, &m.Kind, &m.Owner, &m.Semi)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, fmt.Errorf("物料 #%d 不存在或已停用", id)
	}
	return m, err
}

func recipePackaging(kind string) bool {
	switch kind {
	case "pack", "packaging", "packaging_material", "package", "packing", "包材", "包装材料":
		return true
	}
	return false
}

func matchingRecipeInputKind(source, target string) bool {
	if recipePackaging(source) {
		return recipePackaging(target)
	}
	return !recipePackaging(target) && (source == target || source == "other" || target == "other" || (source == "bean" && target == "green_bean") || (source == "green_bean" && target == "bean"))
}

func loadRecipe(ctx context.Context, q referenceReader, schema string, source, customer int64, mapping recipeInputs, requireMapping bool) (*recipeNode, error) {
	active := map[int64]bool{}
	memo := map[int64]*recipeNode{}
	var visit func(int64) (*recipeNode, error)
	visit = func(id int64) (*recipeNode, error) {
		if active[id] {
			return nil, fmt.Errorf("来源配方循环引用物料 #%d", id)
		}
		if n := memo[id]; n != nil {
			return n, nil
		}
		m, err := recipeArchive(ctx, q, schema, id)
		if err != nil {
			return nil, err
		}
		if m.Owner != 0 {
			return nil, fmt.Errorf("来源配方中的 %s 必须为工厂物料", m.Name)
		}
		n := &recipeNode{recipeMaterial: m}
		if !m.Semi {
			if target := mapping[id]; target > 0 {
				replacement, e := recipeArchive(ctx, q, schema, target)
				if e != nil {
					return nil, e
				}
				if customer <= 0 || replacement.Owner != customer || replacement.Semi || replacement.Unit != m.Unit || !matchingRecipeInputKind(m.Kind, replacement.Kind) {
					return nil, fmt.Errorf("%s 的替代原料必须属于本客户且单位和用途一致", m.Name)
				}
				n.Replacement = &replacement
			} else if requireMapping && !recipePackaging(m.Kind) {
				return nil, fmt.Errorf("请选择 %s 对应的客户原料", m.Name)
			}
			memo[id] = n
			return n, nil
		}
		active[id] = true
		defer delete(active, id)
		err = q.QueryRow(ctx, fmt.Sprintf(`SELECT b.id,v.id,v.process_route_id,v.output_qty,v.output_unit,v.material_loss_rate,v.special_attrs_schema_json::text,v.special_attrs_json::text
FROM %[1]s.production_bom_output_bindings link JOIN %[1]s.production_boms b ON b.id=link.bom_id AND b.output_type='material' AND b.output_material_id=$1 AND b.status='active'
JOIN %[1]s.production_bom_versions v ON v.bom_id=b.id AND v.id=link.bom_version_id AND v.status='published'
WHERE link.output_type='material' AND link.output_id=$1 AND link.is_default FOR SHARE OF link,b,v`, schema), id).Scan(&n.BOM, &n.Version, &n.Route, &n.Qty, &n.OutputUnit, &n.Loss, &n.Fields, &n.Values)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s 缺少默认已发布的制造配方", m.Name)
		}
		if err != nil {
			return nil, err
		}
		err = q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(jsonb_agg(jsonb_build_object('material_id',material_id,'component_type',component_type,'consume_unit',consume_unit,'qty_per_unit',qty_per_unit,'ratio_pct',ratio_pct,'material_loss_rate',material_loss_rate) ORDER BY id),'[]') FROM %s.production_bom_version_items WHERE version_id=$1 AND COALESCE(variant_id,0)=0`, schema), n.Version).Scan(&n.Items)
		if err != nil {
			return nil, err
		}
		if len(n.Items) == 0 {
			return nil, fmt.Errorf("%s 配方缺少用料", m.Name)
		}
		for _, it := range n.Items {
			if it.ComponentType != "material" || it.MaterialID <= 0 {
				return nil, fmt.Errorf("%s 的来源含商品规格投入，请选择以生豆物料为来源的配方", m.Name)
			}
			child, e := visit(it.MaterialID)
			if e != nil {
				return nil, e
			}
			n.Children = append(n.Children, child)
		}
		memo[id] = n
		return n, nil
	}
	root, err := visit(source)
	if err != nil {
		return nil, err
	}
	if !root.Semi {
		return nil, fmt.Errorf("请选择工厂自制半成品")
	}
	return root, nil
}

func (r Repository) RecipeSource(ctx context.Context, id int64) (*recipeNode, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	return loadRecipe(ctx, tx, r.schema, id, 0, nil, false)
}

func (r Repository) materializeRecipe(ctx context.Context, tx pgx.Tx, n *recipeNode, owner int64, actor string) (createdReference, error) {
	if !n.Semi {
		m := n.recipeMaterial
		if n.Replacement != nil {
			m = *n.Replacement
		}
		return createdReference{ID: m.ID, Name: m.Name, Unit: m.Unit, OwnerID: m.Owner, Type: "material"}, nil
	}
	items := append([]bom.ProductionBomDraftItem(nil), n.Items...)
	ids := make([]int64, len(items))
	for i, child := range n.Children {
		ref, err := r.materializeRecipe(ctx, tx, child, owner, actor)
		if err != nil {
			return createdReference{}, err
		}
		items[i].MaterialID = ref.ID
		ids[i] = ref.ID
	}
	// Array order is the published component order, which is stable within a version.
	key := recipeKey(owner, n.Version, ids)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "customer-recipe/"+key); err != nil {
		return createdReference{}, err
	}
	ref := createdReference{Type: "material", OwnerID: owner, Unit: n.Unit, Name: n.Name, RowID: "output"}
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT m.id,m.code,m.name,b.bom_id,b.bom_version_id FROM %[1]s.customer_recipe_outputs x JOIN %[1]s.materials m ON m.id=x.material_id AND m.owner_customer_id=$2 AND m.deprecated_at IS NULL JOIN %[1]s.production_bom_output_bindings b ON b.output_type='material' AND b.output_id=m.id AND b.is_default AND b.bom_version_id=x.derived_version_id WHERE x.recipe_key=$1`, r.schema), key, owner).Scan(&ref.ID, &ref.Code, &ref.Name, &ref.BOMID, &ref.VersionID)
	if err == nil {
		return ref, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ref, err
	}
	ref.ID, ref.Code, err = pg.NextMaterialIdentity(ctx, tx, r.schema, owner)
	if err != nil {
		return ref, err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.materials(id,code,name,kind,unit,cost_unit,is_semi_finished,owner_customer_id) VALUES($1,$2,$3,$4,$5,$5,true,$6)", r.schema), ref.ID, ref.Code, n.Name, n.Kind, n.Unit, owner)
	if err != nil {
		return ref, err
	}
	svc := bom.NewService(pgbom.NewRepository(r.pool, r.schema))
	ctx = pg.WithTransaction(ctx, tx)
	master, err := svc.CreateProductionBom(ctx, bom.CreateProductionBomCommand{Name: n.Name, OutputType: "material", OutputMaterialID: ref.ID, OutputID: ref.ID, OutputQty: n.Qty, OutputUnit: n.OutputUnit, Actor: actor})
	if err != nil {
		return ref, err
	}
	ref.BOMID, ref.VersionID = master.ID, master.LatestVersionID
	_, err = svc.UpdateProductionBomVersionDraft(ctx, bom.UpdateProductionBomVersionDraftCommand{VersionID: ref.VersionID, OutputQty: n.Qty, OutputUnit: n.OutputUnit, ProcessRouteID: n.Route, MaterialLossRate: &n.Loss, SpecialAttrsSchemaJSON: n.Fields, SpecialAttrsJSON: n.Values, Items: items, Actor: actor})
	if err != nil {
		return ref, err
	}
	if err = svc.PublishProductionBomVersion(ctx, bom.PublishProductionBomVersionCommand{VersionID: ref.VersionID, Actor: actor}); err != nil {
		return ref, err
	}
	if _, err = svc.BindProductionBomOutput(ctx, bom.BindProductionBomOutputCommand{OutputType: "material", OutputID: ref.ID, BomID: ref.BOMID, BomVersionID: ref.VersionID, Actor: actor}); err != nil {
		return ref, err
	}
	snapshot, err := json.Marshal(n)
	if err != nil {
		return ref, err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_recipe_outputs(recipe_key,material_id,source_material_id,derived_version_id,source_snapshot) VALUES($1,$2,$3,$4,$5)", r.schema), key, ref.ID, n.ID, ref.VersionID, snapshot)
	if err != nil {
		return ref, err
	}
	ref.New = true
	err = pg.AuditInsertTx(ctx, tx, r.schema, actor, "material", &ref.ID, "derive_customer_recipe", nil, nil, nil, pg.AuditMeta{"owner_customer_id": owner, "source_material_id": n.ID, "bom_id": ref.BOMID, "source_version_id": n.Version})
	return ref, err
}

func recipeMapping(n *recipeNode, out recipeInputs) {
	if n.Replacement != nil {
		out[n.ID] = n.Replacement.ID
	}
	for _, c := range n.Children {
		recipeMapping(c, out)
	}
}

func recipeSnapshot(ctx context.Context, e BusinessExecutor, values map[string]any, owner int64) (*recipeNode, error) {
	if owner <= 0 || owner != positiveNumber(values["owner_customer_id"]) {
		return nil, fmt.Errorf("请选择当前运行的归属客户")
	}
	mapping, err := decodeRecipeInputs(values["recipe_materials"])
	if err != nil {
		return nil, err
	}
	if e.referenceReader(ctx) == nil {
		return nil, fmt.Errorf("暂时无法读取配方")
	}
	return loadRecipe(ctx, e.referenceReader(ctx), e.schema, positiveNumber(values["material_id"]), owner, mapping, true)
}

func recipeKey(owner, version int64, inputs []int64) string {
	return fmt.Sprintf("%d/%d/%v", owner, version, inputs)
}

type recipeStagePreview struct {
	Name     string `json:"name"`
	OutputID int64  `json:"output_id"`
	SourceID int64  `json:"source_id"`
	Owner    int64  `json:"owner_customer_id"`
	Version  int64  `json:"version_id"`
}

func recipePreviewStages(ctx context.Context, q referenceReader, schema string, owner int64, n *recipeNode) ([]recipeStagePreview, error) {
	stages := []recipeStagePreview{}
	seen := map[int64]int64{}
	var visit func(*recipeNode) (int64, error)
	visit = func(n *recipeNode) (int64, error) {
		if id, ok := seen[n.ID]; ok {
			return id, nil
		}
		row := recipeStagePreview{Name: n.Name, SourceID: n.ID, Version: n.Version, Owner: owner}
		if n.Semi {
			ids := make([]int64, len(n.Children))
			all := true
			for i, c := range n.Children {
				id, e := visit(c)
				if e != nil {
					return 0, e
				}
				ids[i] = id
				all = all && id > 0
			}
			if all {
				if err := q.QueryRow(ctx, fmt.Sprintf("SELECT coalesce((SELECT material_id FROM %s.customer_recipe_outputs WHERE recipe_key=$1),0)", schema), recipeKey(owner, n.Version, ids)).Scan(&row.OutputID); err != nil {
					return 0, err
				}
			}
		} else if n.Replacement != nil {
			row.Name = n.Replacement.Name
			row.OutputID = n.Replacement.ID
		} else {
			row.Owner = 0
			row.OutputID = n.ID
		}
		seen[n.ID] = row.OutputID
		stages = append(stages, row)
		return row.OutputID, nil
	}
	_, err := visit(n)
	return stages, err
}
