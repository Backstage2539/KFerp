package productcreator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	bom "orderapp/internal/application/bom"
	app "orderapp/internal/application/productcreator"
	pg "orderapp/internal/infrastructure/postgres"
	pgbom "orderapp/internal/infrastructure/postgres/bom"
	prodpg "orderapp/internal/infrastructure/postgres/production"
)

type recipeTarget struct {
	Product   int64       `json:"product_id"`
	Unit      string      `json:"unit"`
	Name      string      `json:"product_name"`
	Owner     int64       `json:"customer_id"`
	OwnerName string      `json:"customer_name"`
	Material  int64       `json:"material_id"`
	Source    int64       `json:"source_id"`
	Version   int64       `json:"version_id"`
	Master    int64       `json:"bom_id"`
	Previous  *recipeNode `json:"previous,omitempty"`
	Conflict  bool        `json:"conflict"`
}

func (r Repository) recipeTargets(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, source, product, material int64) ([]recipeTarget, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`WITH RECURSIVE impacted(id) AS (
 SELECT $1::bigint WHERE $1::bigint>0
 UNION
 SELECT b.output_id FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.production_bom_version_items i ON i.version_id=b.bom_version_id AND i.component_type='material' JOIN impacted ancestor ON ancestor.id=i.material_id WHERE b.output_type='material' AND b.is_default
 ) SELECT DISTINCT p.id,p.name,m.unit,p.customer_id,c.name,i.material_id,COALESCE(x.source_material_id,m.id),link.bom_version_id,link.bom_id,x.source_snapshot,
 EXISTS(SELECT 1 FROM %[1]s.production_bom_versions d WHERE d.bom_id=link.bom_id AND d.status='draft') OR
 (x.material_id IS NOT NULL AND x.derived_version_id<>mb.bom_version_id)
 FROM %[1]s.production_bom_output_bindings link JOIN %[1]s.products p ON link.output_type='product' AND link.output_id=p.id AND link.is_default AND p.active AND p.customer_id>0
 JOIN %[1]s.customers c ON c.id=p.customer_id AND c.active
 JOIN %[1]s.production_bom_versions v ON v.id=link.bom_version_id AND v.status='published'
 JOIN %[1]s.production_bom_version_items i ON i.version_id=v.id AND i.component_type='material'
 JOIN %[1]s.materials m ON m.id=i.material_id AND m.deprecated_at IS NULL AND m.is_semi_finished
 JOIN %[1]s.production_bom_output_bindings mb ON mb.output_type='material' AND mb.output_id=m.id AND mb.is_default
 LEFT JOIN %[1]s.customer_recipe_outputs x ON x.material_id=m.id
 WHERE (m.owner_customer_id=0 OR (m.owner_customer_id=p.customer_id AND x.material_id IS NOT NULL))
 AND ($1::bigint=0 OR m.id IN (SELECT id FROM impacted) OR x.source_material_id=$1 OR jsonb_path_exists(x.source_snapshot,'$.** ? (@.id == $source && @.is_semi_finished == true)',jsonb_build_object('source',$1::bigint)))
 AND ($2::bigint>0 OR $1::bigint>0 OR EXISTS(
 SELECT 1 FROM jsonb_path_query(x.source_snapshot,'strict $.** ? (@.is_semi_finished == true)') stage
 LEFT JOIN %[1]s.production_bom_output_bindings live ON live.output_type='material' AND live.is_default AND live.output_id=(stage->>'id')::bigint
 WHERE live.bom_version_id IS DISTINCT FROM (stage->>'version_id')::bigint))
 AND ($2::bigint=0 OR p.id=$2) AND ($3::bigint=0 OR i.material_id=$3) ORDER BY p.name,p.id,i.material_id`, r.schema), source, product, material)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (recipeTarget, error) {
		var t recipeTarget
		err := row.Scan(&t.Product, &t.Name, &t.Unit, &t.Owner, &t.OwnerName, &t.Material, &t.Source, &t.Version, &t.Master, &t.Previous, &t.Conflict)
		return t, err
	})
}

func (r Repository) CustomerRecipeSource(ctx context.Context, id int64) (any, error) {
	return r.RecipeSource(ctx, id)
}
func (r Repository) CustomerRecipeTargets(ctx context.Context, id int64) (any, error) {
	return r.recipeTargets(ctx, r.pool, id, 0, 0)
}

type frozenRecipe struct {
	Name    string      `json:"name"`
	Version int64       `json:"version_id"`
	Source  *recipeNode `json:"source"`
}

// Read only the versions referenced by the confirmed request, including for
// requests created before the current factory or finished-product revision.
func (r Repository) FrozenProcessingRecipes(ctx context.Context, request int64) (any, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT DISTINCT m.name,x.derived_version_id,x.source_snapshot
	FROM %[1]s.processing_job_request_items i
	JOIN %[1]s.processing_job_requests j ON j.id=i.request_id
	JOIN %[1]s.production_bom_version_items part ON part.version_id=i.bom_version_id
	  AND part.component_type='material' AND (COALESCE(part.variant_id,0)=0 OR part.variant_id=i.bom_variant_id)
	JOIN %[1]s.customer_recipe_outputs x ON x.material_id=part.material_id
	JOIN %[1]s.materials m ON m.id=x.material_id AND m.owner_customer_id=j.customer_id
	WHERE i.request_id=$1 ORDER BY m.name,x.derived_version_id`, r.schema), request)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (frozenRecipe, error) {
		var item frozenRecipe
		err := row.Scan(&item.Name, &item.Version, &item.Source)
		return item, err
	})
}

type recipeEstimate struct {
	Previous []prodpg.RecipeIngredientEstimate `json:"previous"`
	Current  []prodpg.RecipeIngredientEstimate `json:"current"`
}

type recipeSwitchPreview struct {
	Estimate    *recipeEstimate `json:"estimate,omitempty"`
	Target      recipeTarget    `json:"target"`
	Current     *recipeNode     `json:"current"`
	ReviewToken string          `json:"review_token"`
	Changed     bool            `json:"changed"`
}

func (r Repository) ReviewCustomerRecipe(ctx context.Context, cmd app.RecipeSwitch, apply bool, actor string) (any, error) {
	if cmd.ProductID <= 0 || cmd.MaterialID <= 0 {
		return nil, fmt.Errorf("请选择客户商品和配方")
	}
	if cmd.TrialOutputQty < 0 || cmd.TrialOutputQty > 1e9 {
		return nil, fmt.Errorf("试算产量应在 0 至 10 亿之间")
	}
	options := pgx.TxOptions{}
	if !apply {
		options.IsoLevel = pgx.RepeatableRead
	}
	tx, err := r.pool.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if apply {
		if cmd.ReviewToken == "" {
			return nil, fmt.Errorf("请先核对配方差异")
		}
		if err = pgbom.LockDefaultGraphTx(ctx, tx, r.schema); err != nil {
			return nil, err
		}
		var savedMaterial, savedVersion int64
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT material_id,version_id FROM %s.customer_recipe_publications WHERE product_id=$1 AND previous_material_id=$2 AND review_token=$3", r.schema), cmd.ProductID, cmd.MaterialID, cmd.ReviewToken).Scan(&savedMaterial, &savedVersion)
		if err == nil {
			return map[string]any{"product_id": cmd.ProductID, "material_id": savedMaterial, "version_id": savedVersion}, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
		var id int64
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT b.id FROM %[1]s.production_boms b JOIN %[1]s.production_bom_output_bindings l ON l.bom_id=b.id WHERE l.output_type='product' AND l.output_id=$1 AND l.is_default FOR UPDATE OF b,l", r.schema), cmd.ProductID).Scan(&id); err != nil {
			return nil, err
		}
	}
	rows, err := r.recipeTargets(ctx, tx, 0, cmd.ProductID, cmd.MaterialID)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("商品引用已改变，请刷新清单")
	}
	t := rows[0]
	if t.Conflict {
		return nil, fmt.Errorf("已有 BOM 草稿或客户配方单独改版，请核对后再发布")
	}
	mapping := recipeInputs{}
	if t.Previous != nil {
		recipeMapping(t.Previous, mapping)
	}
	for k, v := range cmd.Mappings {
		mapping[k] = v
	}
	tree, err := loadRecipe(ctx, tx, r.schema, t.Source, t.Owner, mapping, true)
	if err != nil {
		return nil, err
	}
	current, err := json.Marshal(tree)
	if err != nil {
		return nil, err
	}
	old, err := json.Marshal(t.Previous)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d/%d/%d/%d/%s", t.Owner, t.Product, t.Version, t.Material, current)))
	review := recipeSwitchPreview{Target: t, Current: tree, Changed: string(old) != string(current), ReviewToken: fmt.Sprintf("%x", digest)}
	if !apply {
		if cmd.TrialOutputQty > 0 {
			previous, err := prodpg.EstimateRecipeInputsTx(ctx, tx, r.schema, t.Material, cmd.TrialOutputQty, nil)
			if err != nil {
				return nil, err
			}
			names := map[int64]prodpg.RecipeIngredientEstimate{}
			collectRecipeReplacements(tree, names)
			candidate, err := prodpg.EstimateRecipeInputsTx(ctx, tx, r.schema, t.Source, cmd.TrialOutputQty, names)
			if err != nil {
				return nil, err
			}
			review.Estimate = &recipeEstimate{Previous: previous, Current: candidate}
		}
		return review, nil
	}
	if review.ReviewToken != cmd.ReviewToken {
		return nil, fmt.Errorf("预览后配方已变化，请刷新重试")
	}
	if !review.Changed {
		return review, nil
	}
	ctx = pg.WithTransaction(ctx, tx)
	ref, err := r.materializeRecipe(ctx, tx, tree, t.Owner, actor)
	if err != nil {
		return nil, err
	}
	if r.recipeBOM == nil {
		return nil, fmt.Errorf("商品发布服务不可用")
	}
	v, err := r.recipeBOM.CreateProductionBomVersion(ctx, bom.CreateProductionBomVersionCommand{BomID: t.Master, SourceVersionID: t.Version, Actor: actor, Note: "客户原料配方更新"})
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_version_items SET material_id=$1 WHERE version_id=$2 AND material_id=$3 AND component_type='material'", r.schema), ref.ID, v.ID, t.Material); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_versions SET main_input_material_id=$1 WHERE id=$2 AND main_input_material_id=$3", r.schema), ref.ID, v.ID, t.Material); err != nil {
		return nil, err
	}
	if err = r.recipeBOM.PublishProductionBomVersion(ctx, bom.PublishProductionBomVersionCommand{VersionID: v.ID, Actor: actor}); err != nil {
		return nil, err
	}
	err = pg.AuditInsertTx(ctx, tx, r.schema, actor, "product", &t.Product, "switch_customer_recipe", nil, nil, nil, pg.AuditMeta{"source_material_id": t.Source, "material_id": ref.ID, "old_version_id": t.Version, "new_version_id": v.ID})
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_recipe_publications(product_id,previous_material_id,review_token,material_id,version_id) VALUES($1,$2,$3,$4,$5)", r.schema), t.Product, t.Material, review.ReviewToken, ref.ID, v.ID); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"product_id": t.Product, "version_id": v.ID, "material_id": ref.ID}, nil
}

func collectRecipeReplacements(node *recipeNode, replacements map[int64]prodpg.RecipeIngredientEstimate) {
	if node.Replacement != nil {
		replacements[node.ID] = prodpg.RecipeIngredientEstimate{MaterialID: node.Replacement.ID, Name: node.Replacement.Name, Unit: node.Replacement.Unit}
	}
	for _, child := range node.Children {
		collectRecipeReplacements(child, replacements)
	}
}

func (r Repository) WithRecipeBOM(svc *bom.Service) Repository { r.recipeBOM = svc; return r }
