package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
)

// Load a customer/variant-specific bill once. All quantity probes for splitting
// the order run against this same inventory snapshot, without a query per probe.
type dynamicRecipe struct {
	identity portalProcessingOutputIdentity
	kind     string
	id       int64
	ops      []sales.OrderOperationOption
	lines    []dynamicLine
	raw      json.RawMessage
}
type dynamicLine struct {
	spec  portalProcessingMaterialSnapshotRow
	key   string
	child *dynamicRecipe
}
type dynamicBook struct {
	root       *dynamicRecipe
	sources    map[string][]processingAvailabilitySource
	recipes    map[string]*dynamicRecipe
	operations []sales.OrderOperationOption
	warehouse  string
	customer   int64
	meta       sales.ProcessingQuote
	rules      []sales.OutsourceTemplateRule
}

func (r Repository) loadDynamicBook(ctx context.Context, tx pgx.Tx, customer int64, root portalProcessingOutputIdentity, lock bool) (*dynamicBook, error) {
	b := &dynamicBook{customer: customer, sources: map[string][]processingAvailabilitySource{}, recipes: map[string]*dynamicRecipe{}}
	var err error
	b.warehouse, err = r.processingWarehouseForCustomerTx(ctx, tx, customer)
	if err != nil {
		return nil, err
	}
	b.operations, err = prod.OrderOperationOptionsTx(ctx, tx, r.schema, root.ProductID, root.BomSpecID, root.BomVariantID)
	if err != nil {
		return nil, err
	}
	b.root, err = r.dynamicRecipeTx(ctx, tx, b, "product", root.ProductID, root, lock, 0)
	if err != nil {
		return nil, err
	}
	if len(b.root.ops) == 0 {
		return nil, app.ProcessingQuantityError("成品缺少已发布的生产工序")
	}
	return b, nil
}

func (r Repository) dynamicRecipeTx(ctx context.Context, tx pgx.Tx, b *dynamicBook, kind string, id int64, ident portalProcessingOutputIdentity, lock bool, depth int) (*dynamicRecipe, error) {
	if depth > 32 || len(b.recipes) > 500 {
		return nil, app.ProcessingQuantityError("配方依赖过深，请核对 BOM")
	}
	key := fmt.Sprintf("%s:%d:%d:%d", kind, id, ident.BomSpecID, ident.BomVariantID)
	if p, ok := b.recipes[key]; ok {
		if p == nil {
			return nil, app.ProcessingQuantityError("配方存在循环依赖")
		}
		return p, nil
	}
	b.recipes[key] = nil
	p := &dynamicRecipe{identity: ident, id: id, kind: kind}
	for _, op := range b.operations {
		if op.OutputType == kind && op.OutputID == id && op.BomSpecID == ident.BomSpecID && op.BomVariantID == ident.BomVariantID {
			p.ops = append(p.ops, op)
		}
	}
	if len(p.ops) == 0 && depth > 0 {
		return nil, app.ProcessingQuantityError(fmt.Sprintf("请核对 %s 的生产工艺", ident.ProductName))
	}
	var frozen int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.id FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id WHERE b.is_default AND b.output_type=$1 AND b.output_id=$2 AND v.id=$3 AND v.status='published' FOR SHARE OF b,v`, r.schema), kind, id, ident.BomVersionID).Scan(&frozen); err != nil {
		return nil, app.ErrWorkOrderTypeUnavailable
	}
	resolved, err := r.resolveProcessingBOMSpecTargetTx(ctx, tx, ident, 1)
	if err != nil {
		return nil, err
	}
	if _, _, err = r.privateProcessingComponentsTx(ctx, tx, b.customer, &resolved); err != nil {
		return nil, err
	}
	var lines []portalProcessingMaterialSnapshotRow
	if err = json.Unmarshal([]byte(resolved.MaterialSnapshot), &lines); err != nil {
		return nil, err
	}
	for i := range lines {
		a := &lines[i]
		k := processingComponentKey(a.ComponentType, a.MaterialID, a.ComponentSpecG, a.ComponentBomSpecID)
		if _, ok := b.sources[k]; !ok {
			sources, _, e := r.processingOwnerSupplyWithRefsTx(ctx, tx, b.customer, a.MaterialID, a.ComponentType, a.ComponentBomSpecID, a.ComponentSpecG, lock, a.OwnerType, nil, a.ComponentBomVariantID)
			if e != nil {
				return nil, e
			}
			b.sources[k] = sources
		}
		line := dynamicLine{spec: *a, key: k}
		if a.OwnerType == "customer" && (a.ComponentType == "finished_product" || a.IsSemiFinished) {
			childKind := "material"
			var out portalProcessingOutputIdentity
			if a.ComponentType == "finished_product" {
				childKind = "product"
				out, err = r.processingComponentIdentityTx(ctx, tx, b.customer, app.ProcessingRequestItemCommand{ProductID: a.MaterialID, BomSpecID: a.ComponentBomSpecID, BomVariantID: a.ComponentBomVariantID})
			} else {
				out = portalProcessingOutputIdentity{Canonical: true, ProductName: a.MaterialName, InventoryUnit: a.Unit}
				err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.id,v.version_no,coalesce(nullif(v.output_unit,''),$2),coalesce(v.material_loss_rate,0)::float8
     FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.production_boms h ON h.id=b.bom_id AND h.output_type='material' AND h.output_material_id=b.output_id AND h.status='active'
     JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id AND v.status='published'
     WHERE b.output_type='material' AND b.output_id=$1 AND b.is_default`, r.schema), a.MaterialID, a.Unit).Scan(&out.BomVersionID, &out.BomVersionNo, &out.InventoryUnit, &out.BOMLoss)
				if errors.Is(err, pgx.ErrNoRows) {
					err = nil
					out.BomVersionID = 0
				}
			}
			if err != nil {
				return nil, err
			}
			if out.BomVersionID > 0 {
				line.child, err = r.dynamicRecipeTx(ctx, tx, b, childKind, a.MaterialID, out, lock, depth+1)
				if err != nil {
					return nil, err
				}
			}
		}
		p.lines = append(p.lines, line)
	}
	p.raw = json.RawMessage(resolved.MaterialSnapshot)
	b.recipes[key] = p
	return p, nil
}

type dynamicRun struct {
	plan      app.ProcessingPlan
	item      sales.DynamicProcessingItem
	nodes     []prod.RoastBatchNode
	ops       []sales.OrderOperationOption
	materials []app.ProcessingMaterialPreview
	needs     []prod.CustomerProcessingNeed
	balance   map[string]sales.ProcessingMaterialMeasure
	positions map[*dynamicRecipe]int
	steps     int
	short     bool
}

func (b *dynamicBook) compute(qty float64) (*dynamicRun, error) {
	o := b.root.identity
	x := &dynamicRun{balance: map[string]sales.ProcessingMaterialMeasure{}, positions: map[*dynamicRecipe]int{}, plan: app.ProcessingPlan{Unit: o.InventoryUnit, TargetQty: qty, SnapshotQty: qty, Batches: []app.ProcessingPlanBatch{}},
		item: sales.DynamicProcessingItem{LineNo: 1, ProductID: o.ProductID, BomSpecID: o.BomSpecID, BomVariantID: o.BomVariantID, Qty: qty, GramsPerUnit: o.OutputGrams, InventoryUnit: o.InventoryUnit, Operations: map[int64]sales.ProcessingOperationMeasure{}}}
	for _, op := range b.root.ops {
		if x.plan.OutputOperation != "" {
			x.plan.OutputOperation += "、"
		}
		x.plan.OutputOperation += op.OperationName
	}
	for key, sources := range b.sources {
		var a sales.ProcessingMaterialMeasure
		for _, s := range sources {
			a.Grams += s.AvailableG
			a.Units += s.AvailableUnits
		}
		x.balance[key] = a
	}
	if err := x.expand(b.root, qty, 0); err != nil {
		return nil, err
	}
	x.item.FactoryMaterialNet = forecastFactoryMaterials(x.materials)
	sortProcessingOperations(x.ops)
	return x, nil
}
func outputAmount(g, n int64, unit string) float64 {
	if factor := portalProcessingWeightUnitGrams(unit); factor > 0 {
		return float64(g) / factor
	}
	return float64(n)
}
func (x *dynamicRun) expand(recipe *dynamicRecipe, qty float64, depth int) error {
	o := recipe.identity
	node := prod.RoastBatchNode{OutputType: recipe.kind, OutputID: recipe.id, BomVersionID: o.BomVersionID, BomSpecID: o.BomSpecID, BomVariantID: o.BomVariantID, Qty: qty, Unit: o.InventoryUnit, MaterialSnapshot: recipe.raw}
	pos, existing := x.positions[recipe]
	if existing {
		x.nodes[pos].Qty += qty
	} else {
		x.positions[recipe] = len(x.nodes)
		x.nodes = append(x.nodes, node)
		x.ops = append(x.ops, recipe.ops...)
	}
	var inputG int64
	for _, line := range recipe.lines {
		x.steps++
		if x.steps > 1500 {
			return app.ProcessingQuantityError("配方展开超过限制，请核对 BOM")
		}
		a := line.spec
		g, n, err := portalProcessingFixedMaterialNeed(a, qty)
		if err != nil {
			return err
		}
		if g <= 0 && n <= 0 {
			return app.ProcessingQuantityError("请核对配方用量")
		}
		inputG += g
		available := x.balance[line.key]
		takeG, takeN := min(g, available.Grams), min(n, available.Units)
		x.balance[line.key] = sales.ProcessingMaterialMeasure{Grams: available.Grams - takeG, Units: available.Units - takeN}
		need := prod.CustomerProcessingNeed{ComponentType: a.ComponentType, MaterialID: a.MaterialID, MaterialName: a.MaterialName, ComponentProductID: a.ComponentProductID, ComponentBOMSpecID: a.ComponentBomSpecID, ComponentBOMVariantID: a.ComponentBomVariantID, ComponentSpecG: a.ComponentSpecG, Unit: a.Unit, RequiredG: takeG, RequiredUnits: takeN}
		if takeG > 0 || takeN > 0 {
			x.needs = append(x.needs, need)
		}
		record := app.ProcessingPlanNode{Depth: depth, Name: a.MaterialName, Unit: a.Unit, OwnerType: a.OwnerType, Available: outputAmount(available.Grams, available.Units, a.Unit), Required: outputAmount(g, n, a.Unit), Used: outputAmount(takeG, takeN, a.Unit)}
		missing := outputAmount(g-takeG, n-takeN, a.Unit)
		if line.child != nil {
			for _, op := range line.child.ops {
				if record.Operation != "" {
					record.Operation += "、"
				}
				record.Operation += op.OperationName
			}
			record.Produce = missing
			if depth == 0 && o.InventoryUnit == "盒" && a.ComponentType == "finished_product" && a.Unit == "袋" {
				if x.item.BagOperationID > 0 {
					return app.ProcessingQuantityError("组合装含多个袋装规格，请核对制袋和装盒规则")
				}
				x.item.StockBags = float64(takeN)
				x.item.BagProductID, x.item.BagBomSpecID = a.ComponentProductID, a.ComponentBomSpecID
				x.item.BagsPerBox = a.QtyPerUnit
				x.item.BagOperationID = line.child.ops[len(line.child.ops)-1].OperationID
				x.item.BoxOperationID = recipe.ops[len(recipe.ops)-1].OperationID
				if x.item.GramsPerUnit <= 0 {
					x.item.GramsPerUnit = x.item.BagsPerBox * line.child.identity.OutputGrams
				}
			}
		} else {
			record.Shortage = missing
			if missing > 0 {
				x.short = true
			}
		}
		x.plan.Nodes = append(x.plan.Nodes, record)
		m := app.ProcessingMaterialPreview{MaterialID: a.MaterialID, MaterialName: a.MaterialName, OwnerType: a.OwnerType, ComponentType: a.ComponentType, ComponentProductID: a.ComponentProductID, ComponentSpecG: a.ComponentSpecG, Unit: a.Unit, RequiredG: g, RequiredUnits: n, AvailableG: available.Grams, AvailableUnits: available.Units, IsSemiFinished: a.IsSemiFinished}
		if line.child == nil {
			m.ShortageG = g - takeG
			m.ShortageUnits = n - takeN
		}
		x.materials = append(x.materials, m)
		if line.child != nil && missing > 0 {
			amount := outputAmount(g-takeG, n-takeN, line.child.identity.InventoryUnit)
			if amount <= 0 {
				return app.ProcessingQuantityError("组件与工艺产出单位不一致")
			}
			if err = x.expand(line.child, amount, depth+1); err != nil {
				return err
			}
		}
	}
	weight := portalProcessingWeightUnitGrams(o.InventoryUnit)
	if weight == 0 {
		weight = o.OutputGrams
	}
	for _, op := range recipe.ops {
		m, found := x.item.Operations[op.OperationID]
		if found && (!existing || m.ProductID != o.ProductID || m.BomSpecID != o.BomSpecID) {
			return app.ProcessingQuantityError(fmt.Sprintf("工序 %s 对应多个不同产出，请区分计费工序", op.OperationName))
		}
		m.ProductID, m.BomSpecID = o.ProductID, o.BomSpecID
		m.OutputUnit = o.InventoryUnit
		m.OutputQty += qty
		m.InputKG += float64(inputG) / 1000
		m.OutputKG += qty * weight / 1000
		x.item.Operations[op.OperationID] = m
	}
	return nil
}

func (b *dynamicBook) assess(q float64) (*dynamicRun, error) {
	if err := validateProcessingQuantity(q, b.root.identity.InventoryUnit); err != nil {
		return nil, err
	}
	x, err := b.compute(q)
	if err != nil {
		return nil, err
	}
	ready := q
	if x.short {
		scale := processingQuantityScale(x.plan.Unit)
		left, right := int64(0), int64(math.Round(q*scale))
		for left < right {
			mid := (left + right + 1) / 2
			probe, e := b.compute(float64(mid) / scale)
			if e != nil {
				return nil, e
			}
			if probe.short {
				right = mid - 1
			} else {
				left = mid
			}
		}
		ready = float64(left) / scale
	}
	x.plan.ReadyQty = ready
	x.plan.PendingQty = math.Round((q-ready)*processingQuantityScale(x.plan.Unit)) / processingQuantityScale(x.plan.Unit)
	return x, nil
}
