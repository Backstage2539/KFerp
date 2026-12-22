package production

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	domain "orderapp/internal/domain/production"
)

// The same BOM expansion and whole-gram rounding drive both the booking and
// the production plan. Stock promises are excluded from this calculation.
func ExpandCustomerRecipeNeedsTx(ctx context.Context, tx pgx.Tx, schema string, item CustomerProcessingResolvedItem, availability func(int64, int64) (int64, int64, error)) ([]CustomerProcessingNeed, error) {
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", schema+".customer_recipe_outputs").Scan(&exists); err != nil || !exists {
		return item.Materials, err
	}
	ids := []int64{}
	for _, n := range item.Materials {
		if n.ComponentType == "material" {
			ids = append(ids, n.MaterialID)
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT material_id FROM %s.customer_recipe_outputs WHERE material_id=ANY($1)", schema), ids)
	if err != nil {
		return nil, err
	}
	roots, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(roots) == 0 {
		return item.Materials, err
	}
	selected := map[int64]bool{}
	var components []materialConsumptionNeed
	for _, id := range roots {
		selected[id] = true
		components = append(components, materialConsumptionNeed{MaterialID: id})
	}
	_, recipes, _, err := loadDefaultManufacturingOutputBOMsForPlanningTx(ctx, tx, schema, components)
	if err != nil {
		return nil, err
	}
	root := domain.ManufacturingBOM{Output: domain.ManufacturingItemRef{Type: "product", ID: item.ProductID, Name: item.ProductName, Unit: "unit"}, VersionID: item.BomVersionID, OutputQty: 1}
	var out []CustomerProcessingNeed
	refs := map[string]domain.ManufacturingItemRef{}
	stages := map[string]bool{}
	for _, b := range recipes {
		refs[b.Output.Key()] = b.Output
		stages[b.Output.Key()] = true
		for _, c := range b.Components {
			refs[c.Item.Key()] = c.Item
		}
	}
	for _, n := range item.Materials {
		if n.ComponentType != "material" || !selected[n.MaterialID] {
			out = append(out, n)
			continue
		}
		ref, ok := refs[manufacturingMaterialKey(n.MaterialID)]
		if !ok {
			return nil, fmt.Errorf("客户半成品 %s 的制造版本已失效", n.MaterialName)
		}
		root.Components = append(root.Components, domain.ManufacturingBOMComponent{Item: ref, Qty: manufacturingQtyFromCanonical(n.RequiredG, n.RequiredUnits, ref.Unit)})
	}
	recipes = append(recipes, root)
	values := map[string]float64{}
	owners := map[string]int64{}
	keys := make([]string, 0, len(refs))
	for k := range refs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ref := refs[k]
		var owner int64
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT owner_customer_id FROM %s.materials WHERE id=$1 AND deprecated_at IS NULL FOR SHARE", schema), ref.ID).Scan(&owner); err != nil {
			return nil, err
		}
		g, n, e := availability(ref.ID, owner)
		if e != nil {
			return nil, e
		}
		values[k] = manufacturingQtyFromCanonical(g, n, ref.Unit)
		owners[k] = owner
	}
	plan, err := domain.BuildMultilevelManufacturingPlan([]domain.ManufacturingDemand{{Item: root.Output, Qty: 1}}, recipes, values)
	if err != nil {
		return nil, err
	}
	for _, edge := range plan.Edges {
		qty := edge.RequiredQty
		if stages[edge.SupplierKey] {
			qty = edge.StockCoveredQty
		}
		if qty <= 0 {
			continue
		}
		ref := refs[edge.SupplierKey]
		g, n := canonicalFromManufacturingQty(qty, ref.Unit)
		out = append(out, CustomerProcessingNeed{MaterialID: ref.ID, MaterialName: ref.Name, Unit: ref.Unit, RequiredG: g, RequiredUnits: n, GramsPerOutput: float64(g) / item.Qty, UnitsPerOutput: float64(n) / item.Qty, ComponentType: "material", RecipeStageMaterialID: refs[edge.ConsumerKey].ID, RecipeSupply: true, RecipeOwner: owners[edge.SupplierKey]})
	}
	return out, nil
}

type RecipeIngredientEstimate struct {
	MaterialID int64  `json:"material_id"`
	Name       string `json:"name"`
	Unit       string `json:"unit"`
	Grams      int64  `json:"grams"`
	Units      int64  `json:"units"`
}

// Estimate gross ingredients before stock allocation using the same expansion
// and rounding as work planning. A trial never reserves or consumes stock.
func EstimateRecipeInputsTx(ctx context.Context, tx pgx.Tx, schema string, material int64, outputQty float64, replacements map[int64]RecipeIngredientEstimate) ([]RecipeIngredientEstimate, error) {
	_, recipes, _, err := loadDefaultManufacturingOutputBOMsForPlanningTx(ctx, tx, schema, []materialConsumptionNeed{{MaterialID: material}})
	if err != nil {
		return nil, err
	}
	stages := map[string]bool{}
	var root domain.ManufacturingItemRef
	for _, recipe := range recipes {
		stages[recipe.Output.Key()] = true
		if recipe.Output.Type == "material" && recipe.Output.ID == material {
			root = recipe.Output
		}
	}
	if root.ID == 0 {
		return nil, fmt.Errorf("所选半成品缺少已发布的制造配方")
	}
	plan, err := domain.BuildMultilevelManufacturingPlan([]domain.ManufacturingDemand{{Item: root, Qty: outputQty}}, recipes, nil)
	if err != nil {
		return nil, err
	}
	totals := map[int64]RecipeIngredientEstimate{}
	var ids []int64
	for _, node := range plan.Nodes {
		ref := node.Item
		if stages[ref.Key()] || node.RequiredQty <= 0 {
			continue
		}
		item := RecipeIngredientEstimate{MaterialID: ref.ID, Name: ref.Name, Unit: ref.Unit}
		if replacement, ok := replacements[ref.ID]; ok {
			item = replacement
		}
		g, n := canonicalFromManufacturingQty(node.RequiredQty, ref.Unit)
		previous, seen := totals[item.MaterialID]
		if !seen {
			ids = append(ids, item.MaterialID)
		}
		item.Grams, item.Units = previous.Grams+g, previous.Units+n
		totals[item.MaterialID] = item
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	items := make([]RecipeIngredientEstimate, 0, len(ids))
	for _, id := range ids {
		items = append(items, totals[id])
	}
	return items, nil
}

// Keep each request's booked stock and manufacturing shortfalls together. A
// second order for the same material can have a different mix of stock and work.
func scopeCustomerRecipeBookings(ctx context.Context, tx pgx.Tx, schema string, e *manufacturingExpansion, boms []domain.ManufacturingBOM, available map[string]float64) ([]domain.ManufacturingBOM, error) {
	index := map[string]domain.ManufacturingBOM{}
	positions := map[string]int{}
	for i, b := range boms {
		positions[b.Output.Key()] = i
		index[b.Output.Key()] = b
	}
	result := append([]domain.ManufacturingBOM(nil), boms...)
	for i, rootBOM := range boms {
		root, ok := e.Roots[rootBOM.Output.Key()]
		if !ok || root.ProcessingRequestItemID <= 0 {
			continue
		}
		holds, err := processingPhysicalHoldsTx(ctx, tx, schema, root.ProcessingRequestItemID, root.CustomerID)
		if err != nil {
			return nil, err
		}
		nested := false
		amounts := map[int64][2]int64{}
		for _, h := range holds {
			if h.kind != "material" {
				continue
			}
			if h.stage > 0 {
				nested = true
			}
			q := amounts[h.component]
			amounts[h.component] = [2]int64{q[0] + h.g, q[1] + h.n}
		}
		if !nested {
			continue
		}
		scope := fmt.Sprintf("customer-recipe:%d", root.ProcessingRequestItemID)
		copied := map[string]bool{}
		var pin func(domain.ManufacturingItemRef) (domain.ManufacturingItemRef, error)
		pin = func(ref domain.ManufacturingItemRef) (domain.ManufacturingItemRef, error) {
			src := ref.Key()
			ref.Scope = scope
			k := ref.Key()
			if copied[k] {
				return ref, nil
			}
			copied[k] = true
			e.Owners[k] = e.Owners[src]
			e.Specs[k] = e.Specs[src]
			q := amounts[ref.ID]
			available[k] = manufacturingQtyFromCanonical(q[0], q[1], ref.Unit)
			base, ok := index[src]
			frozen, alreadyPresent := positions[k]
			if alreadyPresent {
				base = result[frozen]
				ok = true
			}
			if !ok {
				return ref, nil
			}
			if !alreadyPresent {
				e.Bases[k] = e.Bases[src]
			}
			base.Output = ref
			base.Components = append([]domain.ManufacturingBOMComponent(nil), base.Components...)
			for j, c := range base.Components {
				child, err := pin(c.Item)
				if err != nil {
					return ref, err
				}
				base.Components[j].Item = child
			}
			if alreadyPresent {
				result[frozen] = base
			} else {
				positions[k] = len(result)
				result = append(result, base)
			}
			return ref, nil
		}
		result[i].Components = append([]domain.ManufacturingBOMComponent(nil), rootBOM.Components...)
		for j, c := range rootBOM.Components {
			if c.Item.Type != "material" || c.Item.Scope != "" {
				continue
			}
			var derived bool
			if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_recipe_outputs WHERE material_id=$1)", schema), c.Item.ID).Scan(&derived); err != nil {
				return nil, err
			}
			if !derived {
				continue
			}
			ref, err := pin(c.Item)
			if err != nil {
				return nil, err
			}
			result[i].Components[j].Item = ref
		}
	}
	return result, nil
}
