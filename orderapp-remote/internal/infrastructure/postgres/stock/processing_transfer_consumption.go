package stock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/stock"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Transfer concessions originate only from an existing, validated plan/document
// link. No owner, request ID, or warehouse supplied by the API can grant one.
func processingPlanTransferItemTx(ctx context.Context, tx pgx.Tx, schema string, d app.StockDocumentDetail, i app.StockDocumentItemRow) (int64, error) {
	if d.SourceType != planMaterialTransferSource || d.Purpose != app.PurposeMaterialTransfer || d.IsReturn {
		return 0, nil
	}
	var request int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN $5=0 OR COALESCE((to_jsonb(p)->>'customer_id')::bigint,0)=$5 THEN COALESCE(NULLIF((to_jsonb(p)->>'processing_request_item_id')::bigint,0),(to_jsonb(p)->'sales_spec_snapshot_json'->>'processing_consumer_request_item_id')::bigint,0) ELSE 0 END
 FROM %[1]s.production_plan_material_transfer_links l JOIN %[1]s.production_plan_items p ON p.id=l.production_plan_item_id AND p.production_plan_id=l.production_plan_id
 JOIN %[1]s.stock_entry_items i ON i.id=l.stock_entry_item_id AND i.stock_entry_id=l.stock_entry_id
 WHERE l.production_plan_id=$1 AND l.stock_entry_id=$2 AND i.id=$3 AND i.item_type=$4 AND i.owner_customer_id=$5 AND i.from_warehouse=$6 AND i.to_warehouse=$7 AND (($4='material' AND i.material_id=$8) OR ($4='finished_product' AND i.product_id=$9))`, schema), d.SourceID, d.ID, i.ID, i.ItemType, i.OwnerCustomerID, i.FromWarehouse, i.ToWarehouse, i.MaterialID, i.ProductID).Scan(&request)
	if err == pgx.ErrNoRows {
		return 0, fmt.Errorf("计划调拨的物料、仓库或货主已变化")
	}
	if err != nil {
		return 0, err
	}
	component := i.MaterialID
	if i.ItemType == "finished_product" {
		component = i.ProductID
	}
	conflict, err := customerstock.ProcessingReservationConflictTx(ctx, tx, schema, d.SourceID, request, i.ItemType, component, i.BomSpecID)
	if err != nil {
		return 0, err
	}
	if conflict {
		return 0, customerstock.ErrProcessingPlanReservationConflict
	}
	return request, nil
}

type issuedProcessingSource struct {
	warehouse     string
	batchID, g, n int64
}

// Trace the actual batch from its plan receipt, through the work order's
// picking document, to this station. A generic free batch or another order's
// transfer is never evidence for this customer reservation.
func issuedProcessingSourcesTx(ctx context.Context, tx pgx.Tx, schema string, work, batch, component, owner int64, warehouse string, product bool) ([]issuedProcessingSource, error) {
	has, err := stockSchemaColumnExistsTx(ctx, tx, schema, "production_plan_material_transfer_links", "stock_entry_item_id")
	if err != nil || !has {
		return nil, err
	}
	componentCol := "i.material_id"
	kind := "material"
	moves := fmt.Sprintf(`SELECT i.id,i.stock_entry_id,i.from_warehouse,i.to_warehouse,a.qty_g g,a.qty_units n,a.material_batch_id source_batch,a.material_batch_id target_batch FROM %[1]s.stock_entry_items i JOIN %[1]s.stock_entry_batch_allocations a ON a.stock_entry_item_id=i.id WHERE a.material_batch_id=$2`, schema)
	if product {
		componentCol = "i.product_id"
		kind = "finished_product"
		moves = fmt.Sprintf(`SELECT i.id,i.stock_entry_id,i.from_warehouse,i.to_warehouse,m.qty_g g,m.qty_units n,m.source_batch_id source_batch,m.target_batch_id target_batch FROM %[1]s.stock_entry_items i JOIN %[1]s.stock_entry_finished_batch_moves m ON m.stock_entry_item_id=i.id WHERE true`, schema)
	}
	sql := fmt.Sprintf(`WITH moves AS(%[2]s AND %[3]s=$3 AND i.owner_customer_id=$4 AND i.item_type=$6),
 plan_moves AS(SELECT m.id,m.from_warehouse,m.to_warehouse,m.source_batch,m.target_batch,m.g,m.n FROM moves m JOIN %[1]s.stock_entries e ON e.id=m.stock_entry_id AND e.status='submitted' AND NOT e.is_return AND e.source_type='production_plan_material_transfer' JOIN %[1]s.production_plan_material_transfer_links l ON l.stock_entry_item_id=m.id AND l.stock_entry_id=e.id AND l.production_plan_id=e.source_id JOIN %[1]s.work_orders w ON w.id=$1 AND w.production_plan_item_id=l.production_plan_item_id),
 station AS(SELECT m.source_batch,m.target_batch,m.from_warehouse,m.to_warehouse,sum(m.g)::bigint g,sum(m.n)::bigint n FROM moves m JOIN %[1]s.stock_entries e ON e.id=m.stock_entry_id AND e.work_order_id=$1 AND e.status='submitted' AND e.purpose='material_transfer_for_manufacture' AND NOT e.is_return WHERE m.target_batch=$2 AND m.to_warehouse=$5 GROUP BY 1,2,3,4),
 prior_receipts AS(SELECT p.*,sum(g) OVER source_order-g prior_g,sum(n) OVER source_order-n prior_n
  FROM plan_moves p WINDOW source_order AS(PARTITION BY to_warehouse,target_batch ORDER BY id,source_batch ROWS UNBOUNDED PRECEDING)),
 proven AS(
  SELECT from_warehouse,source_batch,g,n FROM plan_moves WHERE to_warehouse=$5 AND target_batch=$2
  UNION ALL
  SELECT p.from_warehouse,p.source_batch,least(p.g,greatest(0,st.g-p.prior_g)),least(p.n,greatest(0,st.n-p.prior_n))
  FROM prior_receipts p JOIN station st ON st.source_batch=p.target_batch AND st.from_warehouse=p.to_warehouse
  UNION ALL
  SELECT st.from_warehouse,st.source_batch,greatest(0,st.g-coalesce(sum(p.g),0)),greatest(0,st.n-coalesce(sum(p.n),0))
  FROM station st LEFT JOIN plan_moves p ON st.source_batch=p.target_batch AND st.from_warehouse=p.to_warehouse
  GROUP BY st.from_warehouse,st.source_batch,st.g,st.n)
 SELECT from_warehouse,source_batch,sum(g)::bigint,sum(n)::bigint FROM proven GROUP BY 1,2 HAVING sum(g)>0 OR sum(n)>0 ORDER BY 1,2`, schema, moves, componentCol)
	rows, err := tx.Query(ctx, sql, work, batch, component, owner, warehouse, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (issuedProcessingSource, error) {
		var i issuedProcessingSource
		err := row.Scan(&i.warehouse, &i.batchID, &i.g, &i.n)
		return i, err
	})
}

func consumeIssuedProcessingReservationTx(ctx context.Context, tx pgx.Tx, schema string, work, batch, component, owner int64, warehouse string, g, n int64, product bool) error {
	// The common non-processing operation needs no customer trace at all.
	column, componentCol := "material_batch_id", "material_id"
	kind := "material"
	if product {
		column, componentCol = "finished_stock_batch_id", "component_product_id"
		kind = "finished_product"
	}
	var open bool
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND %s=$2 AND source_customer_id=$3 AND status='reserved')", schema, componentCol), work, component, owner).Scan(&open); err != nil || !open {
		return err
	}
	sources, err := issuedProcessingSourcesTx(ctx, tx, schema, work, batch, component, owner, warehouse, product)
	if err != nil {
		return err
	}
	for _, source := range sources {
		if g == 0 && n == 0 {
			break
		}
		var usedG, usedN int64
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(consumed_g),0)::bigint,COALESCE(SUM(consumed_units),0)::bigint FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND %s=$2 AND %s=$3 AND source_customer_id=$4 AND source_warehouse_code=$5 AND consumption_warehouse_code=$6`, schema, componentCol, column), work, component, batch, owner, source.warehouse, warehouse).Scan(&usedG, &usedN); err != nil {
			return err
		}
		allowedG, allowedN := min(g, max(int64(0), source.g-usedG)), min(n, max(int64(0), source.n-usedN))
		if allowedG <= 0 && allowedN <= 0 {
			continue
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,reserved_g-consumed_g-returned_g,reserved_units-consumed_units-returned_units,%s,consumed_g+consumed_units+returned_g+returned_units,consumption_warehouse_code FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND %s=$2 AND component_type=$3 AND source_customer_id=$4 AND source_warehouse_code=$5 AND %s IN (0,$6,$7) AND (consumption_warehouse_code='' OR consumption_warehouse_code=$8) AND status='reserved' ORDER BY id FOR UPDATE`, column, schema, componentCol, column), work, component, kind, owner, source.warehouse, batch, source.batchID, warehouse)
		if err != nil {
			return err
		}
		type hold struct {
			id, g, n, bound, posted int64
			station                 string
		}
		holds, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hold, error) {
			var h hold
			err := r.Scan(&h.id, &h.g, &h.n, &h.bound, &h.posted, &h.station)
			return h, err
		})
		if err != nil {
			return err
		}
		for _, h := range holds {
			cg, cn := min(allowedG, h.g), min(allowedN, h.n)
			if cg <= 0 && cn <= 0 {
				continue
			}
			if (h.bound == batch && h.station == warehouse) || (cg == h.g && cn == h.n && h.posted == 0) {
				_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET %s=$2,consumption_warehouse_code=$5,consumed_g=consumed_g+$3,consumed_units=consumed_units+$4,status=CASE WHEN consumed_g+$3+returned_g>=reserved_g AND consumed_units+$4+returned_units>=reserved_units THEN 'consumed' ELSE status END,updated_at=now() WHERE id=$1`, schema, column), h.id, batch, cg, cn, warehouse)
			} else {
				var mat, finished int64
				if product {
					finished = batch
				} else {
					mat = batch
				}
				_, err = tx.Exec(ctx, fmt.Sprintf(`WITH original AS(UPDATE %[1]s.customer_processing_material_reservations SET required_g=required_g-$2,required_units=required_units-$3,reserved_g=reserved_g-$2,reserved_units=reserved_units-$3,updated_at=now() WHERE id=$1 RETURNING *)
    INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,component_type,component_product_id,component_spec_g,component_bom_spec_id,bom_spec_id,bom_variant_id,required_g,required_units,reserved_g,reserved_units,consumed_g,consumed_units,source_owner_type,source_customer_id,source_warehouse_code,consumption_warehouse_code,material_batch_id,finished_stock_batch_id,production_plan_id,production_plan_item_id,work_order_id,status)
    SELECT request_id,request_item_id,customer_id,material_id,component_type,component_product_id,component_spec_g,component_bom_spec_id,bom_spec_id,bom_variant_id,$2,$3,$2,$3,$2,$3,source_owner_type,source_customer_id,source_warehouse_code,$6,$4,$5,production_plan_id,production_plan_item_id,work_order_id,'consumed' FROM original`, schema), h.id, cg, cn, mat, finished, warehouse)
			}
			if err != nil {
				return err
			}
			allowedG -= cg
			allowedN -= cn
			g -= cg
			n -= cn
		}
	}
	return nil
}
