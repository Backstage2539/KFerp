package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/production"
	sales "orderapp/internal/application/sales"
	domain "orderapp/internal/domain/production"
	infra "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/orderweight"
	"slices"
)

func bindPurchaseProcessingJobTx(ctx context.Context, tx pgx.Tx, schema string, workID, product, version, variant int64, units float64, raw []byte) error {
	var identity productionQuantitySnapshot
	if err := json.Unmarshal(raw, &identity); err != nil {
		return err
	}
	if identity.PurchaseSourceItemID == 0 {
		return nil
	}
	var q sales.PurchaseProcessingQuote
	var expected int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT quote,expected_units FROM %s.order_purchase_processing WHERE source_item_id=$1 FOR UPDATE`, schema), identity.PurchaseSourceItemID).Scan(&q, &expected)
	if err != nil {
		return err
	}
	if product != q.Route.ProductID {
		return nil
	} // Intermediate manufacturing jobs produce materials.
	if version != q.Route.VersionID || variant != q.Route.VariantID || units <= 0 || math.Trunc(units) != units {
		return fmt.Errorf("挂耳工单与销售订单锁定的生产规格不符")
	}
	var existing int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(j.planned_units),0)::bigint FROM %[1]s.order_purchase_processing_jobs j JOIN %[1]s.work_orders w ON w.id=j.work_order_id WHERE j.source_item_id=$1 AND j.work_order_id<>$2 AND w.status<>'cancelled'`, schema), identity.PurchaseSourceItemID, workID).Scan(&existing)
	if err != nil {
		return err
	}
	if existing+int64(units) > expected {
		return fmt.Errorf("挂耳排产已超过本销售行的加工投入，请重新确认")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_purchase_processing_jobs(source_item_id,work_order_id,planned_units)VALUES($1,$2,$3)ON CONFLICT(work_order_id)DO UPDATE SET planned_units=EXCLUDED.planned_units WHERE order_purchase_processing_jobs.source_item_id=EXCLUDED.source_item_id`, schema), identity.PurchaseSourceItemID, workID, int64(units))
	return err
}

// Factory stock outside the ordinary plan's selected stock budget may cover this
// purchase directly. Route the remainder through the shared bean node, which
// nets selected stock and in-flight supply before manufacturing a single batch.
func purchasedBeanComponents(bean domain.ManufacturingItemRef, required float64, physical, available map[string]float64) []domain.ManufacturingBOMComponent {
	key := bean.Key()
	extra := min(required, max(0, physical[key]-available[key]))
	components := []domain.ManufacturingBOMComponent{}
	if extra > 0 {
		physical[key] -= extra
		stock := bean
		stock.Scope = "purchase:factory-roasted"
		available[stock.Key()] += extra
		components = append(components, domain.ManufacturingBOMComponent{Item: stock, Qty: extra})
	}
	if remainder := required - extra; remainder > 0.000000001 {
		components = append(components, domain.ManufacturingBOMComponent{Item: bean, Qty: remainder})
	}
	return components
}

// Grinding and packing retain the sale's frozen identity and recipe.
func scopePurchasedGrindingTx(ctx context.Context, tx pgx.Tx, schema string, exp *manufacturingExpansion, boms []domain.ManufacturingBOM, available, physicalAvailable map[string]float64) ([]domain.ManufacturingBOM, error) {
	for i := range boms {
		root, ok := exp.Roots[boms[i].Output.Key()]
		if !ok {
			continue
		}
		var identity productionQuantitySnapshot
		if err := json.Unmarshal([]byte(defaultJSONObject(root.SalesSpecSnapshotJSON)), &identity); err != nil {
			return nil, err
		}
		if identity.PurchaseSourceItemID == 0 {
			continue
		}
		var q sales.PurchaseProcessingQuote
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT quote FROM %s.order_purchase_processing WHERE source_item_id=$1`, schema), identity.PurchaseSourceItemID).Scan(&q)
		if err != nil {
			return nil, err
		}
		if root.BomVersionID != q.Route.VersionID || root.BomVariantID != q.Route.VariantID {
			return nil, fmt.Errorf("挂耳规格与已确认的加工订单不符")
		}
		scope := fmt.Sprintf("purchase:%d", identity.PurchaseSourceItemID)
		found := false
		for k, component := range boms[i].Components {
			if component.Item.Type != "material" || component.Item.ID != q.Route.PowderMaterialID {
				continue
			}
			powder := component.Item
			key := powder.Key()
			powder.Scope = scope
			basis, bean, err := purchaseGrindingBasisTx(ctx, tx, schema, q.Route, exp.Bases[key], boms, key)
			if err != nil {
				return nil, err
			}
			exp.Bases[powder.Key()] = basis
			factor := productionWeightUnitGrams(powder.Unit)
			beanFactor := productionWeightUnitGrams(bean.Unit)
			target := math.Floor(float64(q.InputGrams)*q.Route.GroundPerBean + 1e-9)
			if factor <= 0 || beanFactor <= 0 || target < 1 || q.Bags != int64(root.PlannedInventoryQty) {
				return nil, fmt.Errorf("研磨投入量与本单挂耳需求不一致")
			}
			components := purchasedBeanComponents(bean, float64(q.InputGrams)/beanFactor, physicalAvailable, available)
			scoped := domain.ManufacturingBOM{Output: powder, VersionID: basis.VersionID, OutputQty: target / factor, Components: components}
			existing := slices.IndexFunc(boms, func(b domain.ManufacturingBOM) bool { return b.Output.Key() == powder.Key() })
			if existing >= 0 {
				boms[existing] = scoped
			} else {
				boms = append(boms, scoped)
			}
			boms[i].Components[k].Item = powder
			boms[i].Components[k].Qty = scoped.OutputQty
			found = true

		}
		if !found {
			return nil, fmt.Errorf("工厂挂耳配方缺少本单的研磨主料")
		}
	}
	return boms, nil
}

// A purchase keeps the grinding version confirmed on the sale even after a new default is published.
func purchaseGrindingBasisTx(ctx context.Context, tx pgx.Tx, schema string, route sales.PurchaseProcessingRoute, basis manufacturingOutputBOMPlanBasis, boms []domain.ManufacturingBOM, key string) (manufacturingOutputBOMPlanBasis, domain.ManufacturingItemRef, error) {
	var bean domain.ManufacturingItemRef
	if basis.VersionID == route.GrindVersionID {
		for _, recipe := range boms {
			if recipe.Output.Key() == key && len(recipe.Components) == 1 && recipe.Components[0].Item.ID == route.BeanMaterialID {
				return basis, recipe.Components[0].Item, nil
			}
		}
	}
	basis = manufacturingOutputBOMPlanBasis{OutputID: route.PowderMaterialID, VersionID: route.GrindVersionID, OutputType: "material"}
	bean.Type, bean.ID = "material", route.BeanMaterialID
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.id,v.version_no,powder.name,powder.unit,v.output_qty,v.output_unit,r.id,r.name,m.name,m.unit
          FROM %[1]s.production_bom_versions v JOIN %[1]s.production_boms b ON b.id=v.bom_id AND b.output_type='material' AND b.output_material_id=$2
          JOIN %[1]s.materials powder ON powder.id=b.output_material_id AND COALESCE(powder.owner_customer_id,0)=0
          JOIN %[1]s.production_bom_version_items i ON i.version_id=v.id AND i.variant_id=0 AND i.material_id=$3
          JOIN %[1]s.materials m ON m.id=i.material_id AND COALESCE(m.owner_customer_id,0)=0
          JOIN %[1]s.process_routes r ON r.id=v.process_route_id AND r.status='active'
          WHERE v.id=$1 AND v.status IN ('published','archived') AND NOT EXISTS(SELECT 1 FROM %[1]s.production_bom_version_items extra WHERE extra.version_id=v.id AND extra.id<>i.id)`, schema), basis.VersionID, basis.OutputID, bean.ID).Scan(&basis.BOMID, &basis.VersionNo, &basis.OutputName, &basis.InventoryUnit, &basis.OutputQty, &basis.OutputUnit, &basis.ProcessRouteID, &basis.ProcessRouteName, &bean.Name, &bean.Unit)
	if err != nil {
		return basis, bean, fmt.Errorf("无法读取订单确认的研磨配方: %w", err)
	}
	snapshot, err := buildMaterialSnapshotForBomVersionVariantTx(ctx, tx, schema, ProduceRunRow{Product: basis.OutputName}, basis.VersionID, 0, false)
	basis.Snapshot = string(snapshot)
	return basis, bean, err
}

// The receipt posts inventory and reserves the exact physical batch in the same transaction.
func reservePurchasedDripReceiptTx(ctx context.Context, tx pgx.Tx, schema string, cmd app.StockEntryCommand) error {
	if cmd.WorkOrderID <= 0 || cmd.EntryType != "finished_receipt" {
		return nil
	}
	var source int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(w)->'sales_spec_snapshot_json'->>'purchase_source_item_id')::bigint,0) FROM %s.work_orders w WHERE w.id=$1`, schema), cmd.WorkOrderID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || source == 0 {
		return err
	}
	var order, line int64
	var q sales.PurchaseProcessingQuote
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT a.order_id,a.delivery_item_id,a.quote FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_purchase_processing_jobs j USING(source_item_id) WHERE a.source_item_id=$1 AND j.work_order_id=$2 FOR UPDATE OF a`, schema), source, cmd.WorkOrderID).Scan(&order, &line, &q)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, item := range cmd.Items {
		if item.ItemType != "finished_product" {
			continue
		}
		if item.OwnerCustomerID != 0 || item.ProductID != q.Route.ProductID || item.BomVariantID != q.Route.VariantID || item.BomSpecID != q.Route.SpecID || item.QtyUnits <= 0 {
			return fmt.Errorf("挂耳产出与订单约定的工厂商品和规格不符")
		}
		if cmd.IsReturn {
			return fmt.Errorf("已预留给销售订单的批次须先解除发货占用后更正")
		}
		var batch int64
		var quality string
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,quality_status FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND bom_spec_id=$2 AND bom_variant_id=$3 AND batch_code=$4 AND owner_customer_id=0 FOR UPDATE`, schema), item.ProductID, item.BomSpecID, item.BomVariantID, item.BatchCode).Scan(&batch, &quality)
		if err != nil {
			return fmt.Errorf("无法关联订单挂耳入库批次: %w", err)
		}
		if quality == "hold" || quality == "reject" {
			return fmt.Errorf("挂耳入库批次未通过放行")
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,need_units,batch_id,batch_code,allocated_units,warehouse,operator)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$6,$9,$10)`, schema), order, line, item.ProductID, item.BomSpecID, item.BomVariantID, item.QtyUnits, batch, item.BatchCode, item.ToWarehouse, cmd.Operator)
		if err != nil {
			return err
		}
	}
	return nil
}

// Actual delivery is derived from the exact work order's posted finished receipts.
// Reading the receipt totals makes a retry or a batch completion idempotent.
func reconcilePurchaseProcessingJobTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, actor string) error {
	var source int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(w)->'sales_spec_snapshot_json'->>'purchase_source_item_id')::bigint,0) FROM %s.work_orders w WHERE id=$1`, schema), workID).Scan(&source)
	if err != nil || source == 0 {
		return err
	}
	var order, delivery int64
	var q sales.PurchaseProcessingQuote
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT a.order_id,a.delivery_item_id,a.quote FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_purchase_processing_jobs j ON j.source_item_id=a.source_item_id WHERE a.source_item_id=$1 AND j.work_order_id=$2 FOR UPDATE OF a,j`, schema), source, workID).Scan(&order, &delivery, &q)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} // Upstream grinding has no finished-product delivery.
	if err != nil {
		return err
	}
	var qualified int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(i.qty_units),0)::bigint FROM %[1]s.stock_entries e JOIN %[1]s.stock_entry_items i ON i.stock_entry_id=e.id
 WHERE e.work_order_id=$1 AND e.entry_type='finished_receipt' AND e.status='submitted' AND NOT e.is_return
 AND i.item_type='finished_product' AND i.product_id=$2 AND i.bom_spec_id=$3 AND i.bom_variant_id=$4 AND COALESCE(i.owner_customer_id,0)=0`, schema), workID, q.Route.ProductID, q.Route.SpecID, q.Route.VariantID).Scan(&qualified)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_purchase_processing_jobs SET qualified_units=$2,completed=true WHERE work_order_id=$1`, schema), workID, qualified); err != nil {
		return err
	}
	var reported, produced int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(planned_units),0)::bigint,COALESCE(sum(qualified_units),0)::bigint FROM %s.order_purchase_processing_jobs WHERE source_item_id=$1 AND completed`, schema), source).Scan(&reported, &produced)
	if err != nil {
		return err
	}
	if produced*q.Route.DripGrams > q.InputGrams {
		return fmt.Errorf("实际合格产出超过本单购买豆量，请核对投入")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_items SET qty=$2,processing_planned_units=GREATEST(0,$3::bigint-$4::bigint) WHERE id=$1`, schema), delivery, produced, q.Bags, reported)
	if err != nil {
		return err
	}
	if err = orderweight.FreezeOrder(ctx, tx, schema, order); err != nil {
		return err
	}
	return infra.AuditInsertTx(ctx, tx, schema, actor, "order", &order, "purchase_processing_receipt", nil, nil, nil, infra.AuditMeta{"work_order_id": workID, "source_item_id": source, "qualified_units": qualified, "delivery_units": produced})
}
