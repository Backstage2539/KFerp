package production

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
)

// Read the customer's confirmed output identity, never the current default.
// The downstream component and the producing node must refer to one variant.
func recursiveProcessingBasisTx(ctx context.Context, tx pgx.Tx, schema string, n RoastBatchNode, customer int64) (manufacturingOutputBOMPlanBasis, error) {
	b := manufacturingOutputBOMPlanBasis{OutputType: n.OutputType, OutputID: n.OutputID, VersionID: n.BomVersionID, BomSpecID: n.BomSpecID, BomVariantID: n.BomVariantID}
	var row pgx.Row
	switch n.OutputType {
	case "product":
		row = tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.id,v.version_no,btrim(p.name||' '||coalesce(nullif(a.spec_name_snapshot,''),s.name)),coalesce(nullif(a.inventory_unit,''),s.inventory_unit),pr.id,pr.name
 FROM %[1]s.production_bom_versions v JOIN %[1]s.production_boms b ON b.id=v.bom_id AND b.output_type='product'
 JOIN %[1]s.products p ON p.id=b.output_product_id AND p.customer_id=$5
 JOIN %[1]s.production_bom_specs s ON s.id=$3 AND s.bom_id=b.id
 JOIN %[1]s.production_bom_version_variants a ON a.id=$4 AND a.bom_spec_id=s.id AND a.version_id=v.id
 JOIN %[1]s.process_routes pr ON pr.id=coalesce(nullif(a.process_route_id,0),v.process_route_id) AND pr.status='active'
 WHERE v.id=$1 AND p.id=$2 AND v.status IN ('published','archived')`, schema), n.BomVersionID, n.OutputID, n.BomSpecID, n.BomVariantID, customer)
	case "material":
		row = tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.id,v.version_no,m.name,m.unit,pr.id,pr.name
 FROM %[1]s.production_bom_versions v JOIN %[1]s.production_boms b ON b.id=v.bom_id AND b.output_type='material'
 JOIN %[1]s.materials m ON m.id=b.output_material_id AND m.owner_customer_id=$3
 JOIN %[1]s.process_routes pr ON pr.id=v.process_route_id AND pr.status='active'
 WHERE v.id=$1 AND m.id=$2 AND v.status IN ('published','archived')`, schema), n.BomVersionID, n.OutputID, customer)
	default:
		return b, fmt.Errorf("客户加工单产出类型无效")
	}
	if err := row.Scan(&b.BOMID, &b.VersionNo, &b.OutputName, &b.InventoryUnit, &b.ProcessRouteID, &b.ProcessRouteName); err != nil {
		return b, fmt.Errorf("读取客户加工前道冻结规格和路线失败: %w", err)
	}
	if n.Unit != b.InventoryUnit {
		return b, fmt.Errorf("%s 与冻结的单位不一致", b.OutputName)
	}
	if len(n.MaterialSnapshot) > 0 && string(n.MaterialSnapshot) != "null" {
		b.Snapshot = string(n.MaterialSnapshot)
	} else {
		snap, err := buildMaterialSnapshotForBomVersionVariantTx(ctx, tx, schema, ProduceRunRow{Product: b.OutputName, ProductID: b.OutputID}, b.VersionID, b.BomVariantID, false)
		if err != nil {
			return b, err
		}
		b.Snapshot = string(snap)
	}
	return b, nil
}

// Recursive requests have exactly one customer-facing output per line. Each
// sibling line has its own physical holds, recipe graph and receiving batches.
func (e *manufacturingExpansion) addRecursiveProcessingTx(ctx context.Context, tx pgx.Tx, schema string, p RoastBatchPlan, byItem map[int64]app.ProductionPlanItem) error {
	groups := map[int64][]RoastBatchNode{}
	var order []int64
	for _, node := range p.Nodes {
		if _, ok := groups[node.RequestItemID]; !ok {
			order = append(order, node.RequestItemID)
		}
		groups[node.RequestItemID] = append(groups[node.RequestItemID], node)
	}
	for _, id := range order {
		root := byItem[id]
		if root.CustomerID != p.CustomerID || root.ProcessingRequestItemID != id {
			return fmt.Errorf("加工申请与货主不一致")
		}
		var valid bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.processing_job_request_items WHERE id=$1 AND request_id=$2)", schema), id, p.RequestID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("加工申请明细不属于当前订单")
		}
		if err := e.addRecursiveLineTx(ctx, tx, schema, p.RequestID, root, groups[id]); err != nil {
			return err
		}
	}
	return nil
}

func (e *manufacturingExpansion) addRecursiveLineTx(ctx context.Context, tx pgx.Tx, schema string, request int64, root app.ProductionPlanItem, nodes []RoastBatchNode) error {
	refs := map[string]domain.ManufacturingItemRef{}
	needs := map[string][]materialConsumptionNeed{}
	var rootKey string
	for _, n := range nodes {
		ref := domain.ManufacturingItemRef{Type: n.OutputType, ID: n.OutputID, BomSpecID: n.BomSpecID, BomVariantID: n.BomVariantID, Unit: n.Unit}
		id := ref.Key()
		if _, ok := refs[id]; ok {
			return fmt.Errorf("客户加工申请重复了同一产出规格")
		}
		item := root
		if n.OutputType == "product" && n.OutputID == root.ProductID && n.BomSpecID == root.BomSpecID {
			if n.BomVersionID != root.BomVersionID || n.BomVariantID != root.BomVariantID || n.Unit != root.InventoryUnit || math.Abs(n.Qty-root.PlannedInventoryQty) > 1e-6 {
				return fmt.Errorf("加工申请的最终规格、数量或配方已变化")
			}
			ref.Name, ref.Scope = root.ProductName, fmt.Sprintf("root:%d", root.ID)
			rootKey = ref.Key()
			e.Roots[rootKey] = root
		} else {
			basis, err := recursiveProcessingBasisTx(ctx, tx, schema, n, root.CustomerID)
			if err != nil {
				return err
			}
			item, err = insertManufacturingOutputProductionPlanItemTx(ctx, tx, schema, 0, basis, n.Qty, []app.ProductionPlanItem{root})
			if err != nil {
				return err
			}
			ref.Name, ref.Scope = basis.OutputName, fmt.Sprintf("consumer:%d", root.ProcessingRequestItemID)
			basis.FrozenProcessRouteSnapshot = item.ProcessSnapshotJSON
			e.Bases[ref.Key()] = basis
			item.TargetWarehouse = "wip"
		}
		k := ref.Key()
		refs[id] = ref
		e.RoastItems[k] = roastPlanItem{RoastBatchNode: n, RequestID: request, Recursive: true, RootID: root.ID}
		e.Specs[k], e.Owners[k] = item.SpecG, root.CustomerID
		e.Plan.Nodes = append(e.Plan.Nodes, domain.ManufacturingPlanNode{Item: ref, RequiredQty: n.Qty, ShortageQty: n.Qty, Action: domain.ManufacturingSupplyManufacture, BOMVersionID: n.BomVersionID, TargetWarehouse: item.TargetWarehouse})
		input, err := productionPlanItemConsumptionNeeds(item)
		if err != nil {
			return err
		}
		if len(input) == 0 {
			return fmt.Errorf("客户加工单产出 %s 缺少冻结配方", ref.Name)
		}
		needs[k] = input
	}
	if rootKey == "" {
		return fmt.Errorf("加工申请缺少最终产出")
	}
	holds, err := processingPhysicalHoldsTx(ctx, tx, schema, root.ProcessingRequestItemID, root.CustomerID, 0)
	if err != nil {
		return err
	}
	return e.connectRecursiveLine(rootKey, refs, needs, holds)
}

// Quantities are reconciled as integer grams or pieces BEFORE adding an
// edge. Only the uncovered part becomes an upstream production dependency.
func (e *manufacturingExpansion) connectRecursiveLine(root string, refs map[string]domain.ManufacturingItemRef, needs map[string][]materialConsumptionNeed, holds []processingPhysicalHold) error {
	stock := map[string]supplyAmounts{}
	for _, h := range holds {
		key := manufacturingItemIdentityKey(h.kind, h.component, h.spec)
		v := stock[key]
		v.G += h.g
		v.Units += h.n
		stock[key] = v
	}
	used := map[string]supplyAmounts{}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var walk func(string) error
	walk = func(k string) error {
		if visiting[k] {
			return fmt.Errorf("加工单存在循环配方")
		}
		if visited[k] {
			return nil
		}
		visiting[k] = true
		for _, need := range needs[k] {
			kind, id, _ := manufacturingNeedIdentity(need)
			spec, variant := manufacturingNeedBOMSpecIdentity(need)
			key := manufacturingItemIdentityKey(kind, id, spec)
			g, n := manufacturingNeedCanonicalQuantities(need)
			avail := stock[key]
			sg, sn := min(g, avail.G), min(n, avail.Units)
			stock[key] = supplyAmounts{G: avail.G - sg, Units: avail.Units - sn}
			if sg > 0 || sn > 0 {
				node := e.RoastItems[k]
				node.Physical = append(node.Physical, processingPhysicalHold{kind: kind, component: id, spec: spec, g: sg, n: sn})
				e.RoastItems[k] = node
			}
			if sg == g && sn == n {
				continue
			}
			source, ok := refs[key]
			if !ok || variant > 0 && variant != source.BomVariantID {
				return fmt.Errorf("加工配方「%s」的实物预订或冻结前道规格不符", need.MaterialName)
			}
			child := source.Key()
			supplied := used[child]
			supplied.G += g - sg
			supplied.Units += n - sn
			used[child] = supplied
			e.Plan.Edges = append(e.Plan.Edges, domain.ManufacturingSupplyEdge{ConsumerKey: k, SupplierKey: child, RequiredQty: manufacturingQtyFromCanonical(g, n, source.Unit), StockCoveredQty: manufacturingQtyFromCanonical(sg, sn, source.Unit), ShortageQty: manufacturingQtyFromCanonical(g-sg, n-sn, source.Unit)})
			if err := walk(child); err != nil {
				return err
			}
		}
		visiting[k] = false
		visited[k] = true
		return nil
	}
	if err := walk(root); err != nil {
		return err
	}
	for _, ref := range refs {
		k := ref.Key()
		if k == root {
			continue
		}
		g, n := canonicalFromManufacturingQty(e.RoastItems[k].Qty, ref.Unit)
		if !visited[k] || used[k] != (supplyAmounts{G: g, Units: n}) {
			return fmt.Errorf("客户加工单「%s」需生产数量与冻结缺口不符", ref.Name)
		}
	}
	for _, remaining := range stock {
		if remaining.G != 0 || remaining.Units != 0 {
			return fmt.Errorf("客户加工单实物预订超出配方所需，请复核")
		}
	}
	return nil
}

// A single customer reservation may supply more than one operation (for
// example, identical packaging in a box and its individual bags). Split only
// the physical portion for each upstream work order; the root keeps the rest.
func linkRecursiveProcessingHoldsTx(ctx context.Context, tx pgx.Tx, schema string, item app.ProductionPlanItem, node roastPlanItem) error {
	for _, h := range node.Physical {
		kind := h.kind
		if kind == "product" {
			kind = "finished_product"
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,reserved_g,reserved_units FROM %s.customer_processing_material_reservations
 WHERE production_plan_id=$1 AND request_item_id=$2 AND component_type=$3 AND material_id=$4 AND component_bom_spec_id=$5 AND customer_id=$6
 AND production_plan_item_id IN ($7,$8) AND work_order_id=0 AND status='reserved' AND consumed_g+consumed_units+returned_g+returned_units=0
 ORDER BY (production_plan_item_id=$8) DESC,id FOR UPDATE`, schema), item.PlanID, node.RequestItemID, kind, h.component, h.spec, item.CustomerID, node.RootID, item.ID)
		if err != nil {
			return err
		}
		type reservation struct{ ID, G, N int64 }
		parts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reservation])
		if err != nil {
			return err
		}
		for _, part := range parts {
			g, n := min(h.g, part.G), min(h.n, part.N)
			if g == 0 && n == 0 {
				continue
			}
			if g == part.G && n == part.N {
				_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_processing_material_reservations SET production_plan_item_id=$1,updated_at=now() WHERE id=$2", schema), item.ID, part.ID)
			} else {
				_, err = tx.Exec(ctx, fmt.Sprintf(`WITH old AS (
 UPDATE %[1]s.customer_processing_material_reservations SET required_g=required_g-$2,required_units=required_units-$3,reserved_g=reserved_g-$2,reserved_units=reserved_units-$3,updated_at=now() WHERE id=$1 RETURNING *)
 INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,component_type,component_product_id,component_spec_g,component_bom_spec_id,bom_spec_id,bom_variant_id,required_g,required_units,reserved_g,reserved_units,source_owner_type,source_customer_id,source_warehouse_code,consumption_warehouse_code,material_batch_id,finished_stock_batch_id,production_plan_id,production_plan_item_id,status)
 SELECT request_id,request_item_id,customer_id,material_id,component_type,component_product_id,component_spec_g,component_bom_spec_id,bom_spec_id,bom_variant_id,$2,$3,$2,$3,source_owner_type,source_customer_id,source_warehouse_code,consumption_warehouse_code,material_batch_id,finished_stock_batch_id,production_plan_id,$4,status FROM old`, schema), part.ID, g, n, item.ID)
			}
			if err != nil {
				return err
			}
			h.g -= g
			h.n -= n
		}
		if h.g != 0 || h.n != 0 {
			return fmt.Errorf("加工单的前道预留数量已变化，请核对原料")
		}
	}
	return nil
}
