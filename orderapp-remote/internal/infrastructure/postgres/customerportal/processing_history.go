package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	progress "orderapp/internal/infrastructure/postgres/orderprogress"
	"slices"
	"strings"
)

type historySheet struct {
	title   string
	columns []string
	sql     string
}

var historySheets = map[string]historySheet{
	"inventory":  {"库存收发存", []string{"商品或物料", "规格", "仓库", "单位", "期初", "期间收入", "期间发出", "期末", "依据"}, balanceHistorySQL},
	"movements":  {"库存流水", []string{"业务日期", "商品或物料", "规格", "仓库", "批次", "来源", "来源单号或编号", "单位", "变动量"}, movementHistorySQL},
	"production": {"工单", []string{"申请日期", "申请单号", "工单号", "来源", "商品", "规格", "计划数量", "单位", "实际入库", "状态"}, productionHistorySQL},
	"operations": {"工序", []string{"业务日期", "申请单号", "工单号", "商品", "顺序", "工序", "状态", "计划投入", "计划投入单位", "实际投入", "投入单位", "实际产出", "产出单位", "实际损耗", "损耗单位"}, operationHistorySQL},
	"expected":   {"预计占用", []string{"申请日期", "来源申请", "使用申请", "物料或商品", "单位", "预计占用", "已转实物", "缺口", "状态"}, expectedHistorySQL},
	"shipping":   {"发货包裹", []string{"业务日期", "代发申请单号", "订单号", "商品", "规格", "单位", "订单实发", "包裹实发", "发货仓库", "发货状态", "运单号", "发货时间", "快递公司", "订单数量", "加工申请单号"}, shippingHistorySQL + " AS cells FROM records"},
	"fees":       {"费用明细", []string{"业务日期", "账单号", "工单号或来源单号", "商品", "服务项目", "单位", "数量", "阶梯起点", "单价", "金额（元）", "状态"}, feeHistorySQL},
	"bills":      {"加工账单", []string{"出账日期", "账单号", "工单号", "商品", "状态", "账单金额（元）", "加工申请单号"}, billHistorySQL},
}

// Only read movements with demonstrable customer ownership. Legacy unowned
// balances must not be promoted to customer property by a report.
const historyStock = `
WITH ledger AS (
 SELECT l.*, (l.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
 COALESCE(NULLIF(p.name,''),NULLIF(l.item_name,''),m.name,'未记录') AS product,
 COALESCE(NULLIF(s.name,''),CASE WHEN l.spec_g>0 THEN l.spec_g::text||'g' END,'未记录') AS spec,
 w.name AS warehouse_name, COALESCE(NULLIF(e.entry_no,''),cp.tracking_no,NULLIF(l.source_batch_id,''),NULLIF(l.source_doc_id,0)::text,'未记录') AS document,
 CASE WHEN m.id IS NOT NULL THEN lower(COALESCE(NULLIF(m.unit,''),'kg')) ELSE lower(COALESCE(s.inventory_unit,CASE WHEN l.spec_g>0 THEN '件' WHEN l.qty_change_units<>0 THEN '件' ELSE 'kg' END)) END AS unit
 FROM @.stock_ledger_entries l
 JOIN @.warehouses w ON w.code=l.warehouse AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual))
 LEFT JOIN @.materials m ON l.item_type='material' AND m.id=l.item_id
 LEFT JOIN @.products p ON l.item_type='finished_product' AND p.id=l.item_id
 LEFT JOIN @.production_bom_specs s ON s.id=l.bom_spec_id
 LEFT JOIN @.customer_processing_parcels cp ON l.source_doc_type='customer_processing_parcel' AND cp.id=l.source_doc_id AND cp.customer_id=$1
 LEFT JOIN @.stock_entries e ON l.source_doc_id=e.id AND (l.source_doc_type='stock_entry' OR l.source_doc_type='stock_entry_cancel' OR l.source_doc_type=e.entry_type)
 WHERE l.owner_customer_id=$1 AND l.item_type IN ('material','finished_product')
 AND (NULLIF($3,'') IS NULL OR l.created_at < ((NULLIF($3,'')::date + 1)::timestamp AT TIME ZONE 'Asia/Shanghai'))
), amounts AS (
 SELECT ledger.*,CASE WHEN unit IN ('kg','千克','公斤') THEN qty_change_g/1000.0 WHEN unit IN ('g','克') THEN qty_change_g ELSE qty_change_units END AS delta,
 CASE WHEN unit IN ('kg','千克','公斤') THEN qty_before_g/1000.0 WHEN unit IN ('g','克') THEN qty_before_g ELSE qty_before_units END AS before_qty
 FROM ledger
)`
const movementHistorySQL = historyStock + `
 SELECT day,id::text AS key,product,document,source_doc_type AS status,0::bigint AS bill_id,
 jsonb_build_array(day,product,spec,warehouse_name,NULLIF(source_batch_code,''),source_doc_type,document,unit,delta) AS cells FROM amounts`
const balanceHistorySQL = historyStock + `, balances AS (
 SELECT item_type,item_id,bom_spec_id,bom_variant_id,spec_g,warehouse,unit,
 (array_agg(product ORDER BY created_at DESC,id DESC))[1] AS product, MAX(spec) AS spec,MAX(warehouse_name) AS warehouse_name,
 (array_agg(before_qty ORDER BY created_at,id))[1]+COALESCE(sum(delta) FILTER (WHERE day<NULLIF($2,'')::date),0) AS opening,
 COALESCE(sum(GREATEST(delta,0)) FILTER (WHERE NULLIF($2,'') IS NULL OR day>=NULLIF($2,'')::date),0) AS income,
 COALESCE(sum(GREATEST(-delta,0)) FILTER (WHERE NULLIF($2,'') IS NULL OR day>=NULLIF($2,'')::date),0) AS outgoing,
 bool_or((NULLIF($2,'') IS NULL OR day>=NULLIF($2,'')::date) AND strpos(lower(document),lower($5))>0 AND strpos(lower(source_doc_type),lower($6))>0) AS matches_movement
 FROM amounts GROUP BY item_type,item_id,bom_spec_id,bom_variant_id,spec_g,warehouse,unit),
 physical AS (
 SELECT 'material'::text AS item_type,m.id AS item_id,0::bigint AS bom_spec_id,0::bigint AS bom_variant_id,0::bigint AS spec_g,w.code AS warehouse,w.name AS warehouse_name,m.name AS product,'未记录' AS spec,COALESCE(NULLIF(m.unit,''),'kg') AS unit,
 SUM(CASE WHEN lower(COALESCE(NULLIF(m.unit,''),'kg')) IN ('kg','公斤','千克') THEN loc.qty_g/1000.0 WHEN lower(m.unit) IN ('g','克') THEN loc.qty_g ELSE loc.qty_units END) AS actual
 FROM @.material_batch_locations loc JOIN @.material_batches b ON b.id=loc.material_batch_id JOIN @.materials m ON m.id=b.material_id
 JOIN @.warehouses w ON w.code=loc.warehouse AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual)) AND w.active
 WHERE COALESCE(NULLIF(b.owner_customer_id,0),m.owner_customer_id)=$1 AND (loc.qty_g<>0 OR loc.qty_units<>0)
 GROUP BY m.id,w.code,w.name,m.name,m.unit
 UNION ALL SELECT 'finished_product',f.product_id,f.bom_spec_id,f.bom_variant_id,f.spec_g,w.code,w.name,p.name,
 COALESCE(NULLIF(sp.name,''),CASE WHEN f.spec_g>0 THEN f.spec_g::text||'g' END,'未记录'),COALESCE(sp.inventory_unit,CASE WHEN f.spec_g>0 OR f.onhand_units>0 THEN '件' ELSE 'kg' END),
 CASE WHEN lower(sp.inventory_unit) IN ('g','克') THEN (f.onhand_units*f.spec_g+f.onhand_loose_g)::numeric
 WHEN lower(sp.inventory_unit) IN('kg','公斤','千克') OR (sp.id IS NULL AND f.spec_g=0 AND f.onhand_units=0) THEN (f.onhand_units*f.spec_g+f.onhand_loose_g)/1000.0 ELSE f.onhand_units END
 FROM @.finished_inventory f JOIN @.warehouses w ON w.code=f.warehouse AND (w.customer_id=$1 OR (w.customer_id=0 AND NOT w.is_virtual)) AND w.active JOIN @.products p ON p.id=f.product_id
 LEFT JOIN @.production_bom_specs sp ON sp.id=f.bom_spec_id WHERE f.owner_customer_id=$1 AND (f.onhand_units<>0 OR f.onhand_loose_g<>0))
 SELECT COALESCE(NULLIF($3,'')::date,NULLIF($2,'')::date,(now() AT TIME ZONE 'Asia/Shanghai')::date) AS day,
 concat_ws('/',item_type,item_id,bom_spec_id,bom_variant_id,spec_g,warehouse,unit) AS key,product,$5::text AS document,$6::text AS status,0::bigint AS bill_id,
 jsonb_build_array(product,spec,warehouse_name,unit,opening,income,outgoing,opening+income-outgoing,'库存流水') AS cells FROM balances
 WHERE ($5='' AND $6='') OR matches_movement
 UNION ALL SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date,concat_ws('/','legacy',p.item_type,p.item_id,p.bom_spec_id,p.bom_variant_id,p.spec_g,p.warehouse),p.product,'','',0::bigint,
 jsonb_build_array(p.product,p.spec,p.warehouse_name,p.unit,NULL,NULL,NULL,p.actual,'当前实存，历史流水未记录') FROM physical p
 WHERE (NULLIF($3,'') IS NULL OR NULLIF($3,'')::date>=(now() AT TIME ZONE 'Asia/Shanghai')::date) AND $5='' AND $6=''
 AND NOT EXISTS(SELECT 1 FROM balances b WHERE (b.item_type,b.item_id,b.bom_spec_id,b.bom_variant_id,b.spec_g,b.warehouse)=(p.item_type,p.item_id,p.bom_spec_id,p.bom_variant_id,p.spec_g,p.warehouse))`

const productionHistorySQL = `
WITH requests AS (
 SELECT (r.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,r.id AS rid,i.id AS iid,r.request_no,wo.work_order_no,
 COALESCE(NULLIF(i.product_name,''),p.name,'未记录') AS product, i.spec_name,COALESCE(i.target_qty,r.target_qty) AS qty,i.inventory_unit,
 CASE WHEN wo.id IS NOT NULL THEN COALESCE(receipt.actual,0) END AS actual,CASE WHEN wo.status IN ('running','paused') AND NOT EXISTS(SELECT 1 FROM @.job_cards jc WHERE jc.work_order_id=wo.id AND jc.started_at IS NOT NULL) THEN 'released'
 WHEN wo.id IS NOT NULL THEN wo.status WHEN i.status='cancelled' OR r.status='cancelled' THEN 'cancelled' WHEN i.production_plan_item_id>0 THEN 'planned' ELSE COALESCE(NULLIF(i.status,'submitted'),'awaiting_schedule') END AS status
 FROM @.processing_job_requests r LEFT JOIN @.processing_job_request_items i ON i.request_id=r.id
 LEFT JOIN @.products p ON p.id=r.target_product_id LEFT JOIN @.work_orders wo ON wo.id=COALESCE(NULLIF(i.linked_work_order_id,0),r.linked_work_order_id) AND wo.customer_id=$1
 LEFT JOIN LATERAL (
 SELECT sum(CASE WHEN lower(i.inventory_unit) IN ('kg','公斤','千克') THEN si.qty_g/1000.0 WHEN lower(i.inventory_unit) IN ('g','克') THEN si.qty_g::numeric WHEN si.qty_units<>0 THEN si.qty_units::numeric WHEN si.spec_g>0 THEN si.qty_g::numeric/si.spec_g ELSE 0 END) AS actual
 FROM @.stock_entries se JOIN @.stock_entry_items si ON si.stock_entry_id=se.id
 WHERE se.work_order_id=wo.id AND se.status='submitted' AND NOT COALESCE(se.is_return,false)
 AND (se.purpose='manufacture' OR (se.entry_type='finished_receipt' AND se.source_type IN ('work_order_complete','operation_completion','operation_correction')))
 AND si.owner_customer_id=$1 AND si.item_type='finished_product' AND si.product_id=i.product_id
 AND (i.target_warehouse='' OR si.to_warehouse=i.target_warehouse) AND ((i.bom_spec_id>0 AND si.bom_spec_id=i.bom_spec_id) OR (i.bom_spec_id=0 AND si.spec_g=i.spec_g))
 AND EXISTS(SELECT 1 FROM @.stock_batches sb WHERE sb.owner_customer_id=$1 AND sb.item_type='finished_product' AND sb.item_id=si.product_id AND sb.batch_code=si.batch_code AND sb.quality_status NOT IN('hold','reject'))
 ) receipt ON true WHERE r.customer_id=$1)
 SELECT day,concat('r/',rid,'/',iid) AS key,product,concat_ws(' ',request_no,work_order_no) AS document,status,0::bigint AS bill_id,
 jsonb_build_array(day,request_no,work_order_no,'生产申请',product,spec_name,qty,inventory_unit,actual,status) AS cells FROM requests
 UNION ALL SELECT (w.created_at AT TIME ZONE 'Asia/Shanghai')::date,'intermediate/'||w.id,COALESCE(NULLIF(w.output_name,''),m.name,'未记录'),concat_ws(' ',r.request_no,w.work_order_no),w.status,0::bigint,
 jsonb_build_array((w.created_at AT TIME ZONE 'Asia/Shanghai')::date,r.request_no,w.work_order_no,'中间加工工单',COALESCE(NULLIF(w.output_name,''),m.name),NULL,w.output_qty,w.output_unit,
 COALESCE((SELECT SUM(CASE WHEN lower(w.output_unit) IN('kg','公斤','千克') THEN rec.finished_g/1000.0 WHEN lower(w.output_unit) IN('g','克') THEN rec.finished_g::numeric ELSE rec.finished_units::numeric END) FROM @.production_material_receipts rec JOIN @.stock_entries e ON e.id=rec.stock_entry_id AND e.status='submitted' WHERE rec.work_order_id=w.id),0),w.status)
 FROM @.work_orders w JOIN @.processing_job_request_items i ON i.id::text=w.sales_spec_snapshot_json->>'processing_consumer_request_item_id'
 JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1 LEFT JOIN @.materials m ON m.id=w.output_material_id
 WHERE w.customer_id=$1 AND w.id<>COALESCE(i.linked_work_order_id,0) AND w.output_type='material'
 UNION ALL SELECT COALESCE(c.order_date,(c.created_at AT TIME ZONE 'Asia/Shanghai')::date),'h/'||c.id,c.product_name,c.work_order_no,c.status,0::bigint,
 jsonb_build_array(COALESCE(c.order_date,(c.created_at AT TIME ZONE 'Asia/Shanghai')::date),NULL,c.work_order_no,'托管工单',c.product_name,NULL,c.planned_output_units,NULL,NULL,c.status)
 FROM @.customer_processing_work_orders c WHERE c.customer_id=$1
 AND NOT EXISTS(SELECT 1 FROM requests r WHERE NULLIF(r.work_order_no,'')=c.work_order_no)`

// Batch plans and actual events carry their own units. Under BOM-start, the
// workstation partitions a piece target among parallel cards using cumulative
// ceiling boundaries. The raw scheduling weights are not the resulting pieces.
var operationHistorySQL = processingOperationsSQL(false)

func processingOperationsSQL(exactRequest bool) string {
	scope := ""
	if exactRequest {
		scope = " AND r.id=$2"
	}
	return `
WITH cards AS (
 SELECT (COALESCE(j.started_at,w.created_at) AT TIME ZONE 'Asia/Shanghai')::date AS day,j.id,
 i.id AS request_item_id,w.id AS work_order_id,w.id=i.linked_work_order_id AS final_order,r.request_no,w.work_order_no,i.product_name AS product,j.sequence_no,j.operation,j.status,
 j.planned_input_qty,j.actual_input_qty,j.actual_output_qty,j.actual_loss_qty,j.started_at,j.completed_at,
 w.material_consumption_policy,COALESCE(NULLIF(w.output_qty,0),w.planned_inventory_qty) AS work_target,
 shares.prior_weight,shares.total_weight,NULLIF(j.batch_size_unit,'') AS capacity_unit,j.scheduling_mode,ev.start_qty,ev.completed,rem.qty AS remaining, b.plan_qty,b.plan_unit,
 COALESCE(ev.input_unit,NULLIF(j.metrics_json->>'input_unit',''),b.plan_unit,route.prior_unit,route.output_unit,CASE WHEN w.material_consumption_policy='bom_start_v1' THEN COALESCE(NULLIF(w.output_unit,''),NULLIF(w.inventory_unit,'')) END,NULLIF(j.batch_size_unit,''),NULLIF(w.output_unit,''),NULLIF(w.inventory_unit,'')) AS input_unit,
 COALESCE(ev.output_unit,NULLIF(j.metrics_json->>'inventory_unit',''),b.output_unit,route.output_unit,CASE WHEN w.material_consumption_policy='bom_start_v1' THEN COALESCE(NULLIF(w.output_unit,''),NULLIF(w.inventory_unit,'')) END,NULLIF(j.batch_size_unit,''),NULLIF(w.output_unit,''),NULLIF(w.inventory_unit,'')) AS output_unit,
 (w.running_item_id>0 AND w.output_type<>'material' AND ev.input_unit IS NULL AND NULLIF(j.metrics_json->>'quantity_basis','') IS NULL) AS legacy_grams
 FROM @.processing_job_request_items i JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1` + scope + `
 JOIN @.work_orders w ON (w.id=i.linked_work_order_id OR w.sales_spec_snapshot_json->>'processing_consumer_request_item_id'=i.id::text) AND w.customer_id=$1 JOIN @.job_cards j ON j.work_order_id=w.id
 LEFT JOIN LATERAL (
  SELECT max(e.id) FILTER (WHERE e.kind='complete') AS completed,
   (array_agg(NULLIF(e.input_unit,'') ORDER BY e.id DESC) FILTER(WHERE e.kind IN ('complete','start')))[1] AS input_unit,
   (array_agg(NULLIF(e.output_unit,'') ORDER BY e.id DESC) FILTER(WHERE e.kind IN ('complete','start')))[1] AS output_unit,
   (array_agg(CASE WHEN e.kind='start' THEN e.input_qty END ORDER BY e.id DESC) FILTER(WHERE e.kind IN ('start','start_reversal')))[1] AS start_qty
  FROM @.production_operation_events e WHERE e.job_card_id=j.id AND e.status='posted'
 ) ev ON true
 LEFT JOIN LATERAL (
  SELECT sum(qty) qty FROM (
   SELECT remaining_qty AS qty FROM @.production_started_inputs WHERE job_card_id=j.id AND status='posted'
   UNION ALL SELECT remaining_qty FROM @.production_started_handoffs WHERE job_card_id=j.id AND status='posted'
  ) t
 ) rem ON true
 LEFT JOIN LATERAL (
  SELECT sum(planned_input_qty) plan_qty,min(NULLIF(input_unit,'')) plan_unit,min(NULLIF(output_unit,'')) output_unit
  FROM @.production_execution_batches WHERE job_card_id=j.id AND status<>'cancelled'
  HAVING count(DISTINCT input_unit)=1 AND min(input_unit)<>''
 ) b ON true
 LEFT JOIN LATERAL (
  SELECT max(output_unit) FILTER(WHERE seq=j.sequence_no) output_unit,
   (array_agg(output_unit ORDER BY seq DESC) FILTER(WHERE seq<j.sequence_no))[1] prior_unit
  FROM (SELECT (op->>'seq')::int seq, substring(op->>'execution_json' FROM '"output_unit"[[:space:]]*:[[:space:]]*"([^"]+)"') AS output_unit
   FROM jsonb_array_elements(CASE WHEN jsonb_typeof(w.process_snapshot_json->'operations')='array' THEN w.process_snapshot_json->'operations' ELSE '[]'::jsonb END) op) ops
 ) route ON true
 LEFT JOIN LATERAL (
  SELECT COALESCE(sum(peer.planned_input_qty) FILTER(WHERE peer.id<j.id),0) AS prior_weight,
         sum(peer.planned_input_qty) AS total_weight
  FROM @.job_cards peer WHERE peer.work_order_id=w.id AND peer.sequence_no=j.sequence_no AND peer.status<>'cancelled'
 ) shares ON w.material_consumption_policy='bom_start_v1'
), quantities AS (
 SELECT c.*, ` + operationHistoryWeightFactor("input_unit") + ` AS input_factor, ` + operationHistoryWeightFactor("capacity_unit") + ` AS capacity_factor, ` + operationHistoryWeightFactor("output_unit") + ` AS output_factor,
 (completed IS NOT NULL OR completed_at IS NOT NULL OR actual_output_qty<>0) AS has_output
 FROM cards c
), plans AS (
 SELECT q.*,CASE WHEN material_consumption_policy='bom_start_v1' AND status<>'cancelled'
  AND input_factor IS NULL AND input_unit=output_unit AND work_target>0 THEN
   CASE WHEN total_weight>0 THEN ceil(round(work_target)*(prior_weight+planned_input_qty)/total_weight)
                           -ceil(round(work_target)*prior_weight/total_weight)
        ELSE round(work_target) END END AS planned_pieces
 FROM quantities q
)
SELECT request_item_id,work_order_id,work_order_no,final_order,sequence_no,operation,id,day,id::text AS key,product,concat_ws(' ',request_no,work_order_no) AS document,status,0::bigint AS bill_id,
 jsonb_build_array(day,request_no,work_order_no,product,sequence_no,operation,status,
 CASE WHEN plan_unit IS NOT NULL THEN plan_qty WHEN planned_pieces IS NOT NULL THEN planned_pieces WHEN scheduling_mode='quantity' AND capacity_unit IS NOT NULL AND capacity_factor IS NULL THEN planned_input_qty
      WHEN input_factor IS NOT NULL THEN planned_input_qty/input_factor ELSE planned_input_qty END,
 CASE WHEN plan_unit IS NOT NULL THEN plan_unit WHEN planned_pieces IS NOT NULL THEN input_unit WHEN scheduling_mode='quantity' AND capacity_unit IS NOT NULL AND capacity_factor IS NULL THEN capacity_unit
      WHEN input_factor IS NOT NULL THEN input_unit WHEN legacy_grams OR capacity_factor IS NOT NULL THEN 'g' END,
 CASE WHEN completed_at IS NOT NULL OR status='completed' THEN CASE WHEN legacy_grams THEN actual_input_qty/COALESCE(input_factor,1) ELSE actual_input_qty END
      WHEN remaining IS NOT NULL THEN actual_input_qty+remaining WHEN start_qty IS NOT NULL THEN start_qty
      WHEN started_at IS NOT NULL AND actual_input_qty<>0 THEN CASE WHEN legacy_grams THEN actual_input_qty/COALESCE(input_factor,1) ELSE actual_input_qty END END,CASE WHEN legacy_grams AND input_factor IS NULL THEN 'g' ELSE input_unit END,
 CASE WHEN has_output AND legacy_grams THEN actual_output_qty/COALESCE(output_factor,1) WHEN has_output THEN actual_output_qty END,CASE WHEN legacy_grams AND output_factor IS NULL THEN 'g' ELSE output_unit END,
 CASE WHEN has_output AND (actual_loss_qty<>0 OR input_unit=output_unit) THEN CASE WHEN legacy_grams THEN actual_loss_qty/COALESCE(input_factor,1) ELSE actual_loss_qty END END,CASE WHEN legacy_grams AND input_factor IS NULL THEN 'g' ELSE input_unit END) AS cells FROM plans`
}

func operationHistoryWeightFactor(unit string) string {
	return "CASE WHEN lower(" + unit + ") IN('g','gram','grams','克') THEN 1 WHEN lower(" + unit + ") IN('kg','kilogram','kilograms','千克','公斤') THEN 1000 WHEN lower(" + unit + ") IN('lb','lbs','pound','pounds','磅') THEN 453.59237 WHEN lower(" + unit + ") IN('oz','ounce','ounces','盎司') THEN 28.349523125 END"
}

const expectedHistorySQL = `
 SELECT (r.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,concat(v.id,'/',n.unit) AS key,COALESCE(m.name,p.name,si.product_name) AS product,concat_ws(' ',sr.request_no,r.request_no) AS document,v.status,0::bigint AS bill_id,
 jsonb_build_array((r.created_at AT TIME ZONE 'Asia/Shanghai')::date,COALESCE(NULLIF(sr.request_no,''),NULLIF(NULLIF(wh.name,v.source_warehouse),''),'仓库名称未记录'),r.request_no,COALESCE(m.name,p.name,si.product_name),n.unit,n.required,n.converted,n.shortfall,v.status) AS cells
 FROM @.customer_processing_supply_reservations v
 LEFT JOIN @.warehouses wh ON wh.code=v.source_warehouse AND wh.customer_id=$1 AND wh.active
 LEFT JOIN @.processing_job_request_items si ON si.id=v.supplier_request_item_id LEFT JOIN @.processing_job_requests sr ON sr.id=si.request_id AND sr.customer_id=$1
 JOIN @.processing_job_request_items i ON i.id=v.consumer_request_item_id JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
 LEFT JOIN @.materials m ON m.id=v.component_id AND v.component_type='material' LEFT JOIN @.products p ON p.id=v.component_id AND v.component_type<>'material'
 LEFT JOIN @.production_bom_specs s ON s.id=v.component_bom_spec_id
 CROSS JOIN LATERAL (VALUES('kg',v.required_g/1000.0,v.converted_g/1000.0,v.shortfall_g/1000.0),(COALESCE(s.inventory_unit,m.unit,'件'),v.required_units::numeric,v.converted_units::numeric,v.shortfall_units::numeric)) n(unit,required,converted,shortfall)
 WHERE v.customer_id=$1 AND n.required>0 AND (v.supplier_request_item_id IS NULL OR sr.id IS NOT NULL)`

const expectedShippingHistorySQL = `
 UNION ALL
 SELECT (v.created_at AT TIME ZONE 'Asia/Shanghai')::date,concat('shipment/',v.id),n.product,
 concat_ws(' ',pj.request_no,dr.request_no,o.order_no),n.status,0::bigint,
 jsonb_build_array((v.created_at AT TIME ZONE 'Asia/Shanghai')::date,pj.request_no,concat_ws(' / ',dr.request_no,o.order_no),
 n.product,n.unit,v.reserved_qty,n.converted,least(v.shortfall_qty,greatest(0,v.reserved_qty-v.released_qty-n.converted)),n.status)
 FROM @.customer_processing_output_reservations v
 JOIN @.processing_job_requests pj ON pj.id=v.processing_request_id AND pj.customer_id=$1
 JOIN @.processing_job_request_items si ON si.id=v.processing_request_item_id AND si.request_id=pj.id
 JOIN @.customer_direct_ship_requests dr ON dr.id=v.request_id AND dr.customer_id=$1
 JOIN @.customer_direct_ship_request_items di ON di.id=v.request_item_id AND di.request_id=dr.id
 JOIN @.orders o ON o.id=v.order_id AND o.customer_id=$1
 LEFT JOIN @.products p ON p.id=v.product_id
 CROSS JOIN LATERAL (SELECT COALESCE(NULLIF(p.name,''),NULLIF(si.product_name,''),di.product_name) AS product,
 COALESCE(NULLIF(di.inventory_unit,''),NULLIF(si.inventory_unit,'')) AS unit,
 greatest(v.converted_qty,COALESCE((to_jsonb(v)->>'converted_native_qty')::numeric,0)) AS converted,
 CASE WHEN v.status='released' THEN '已释放' ELSE v.status END AS status)n
 WHERE v.customer_id=$1 AND NOT EXISTS(SELECT 1 FROM @.app_config h
 WHERE h.key='customer_portal.hidden_order.'||o.customer_id::text||'.'||o.id::text AND h.value='hidden')`

const processingOrderSourcesCTE = `source_requests AS (
 SELECT DISTINCT v.order_id,v.order_item_id,r.id AS request_id,r.request_no
 FROM orders o JOIN @.customer_processing_output_reservations v ON v.order_id=o.id AND v.customer_id=$1
 JOIN @.processing_job_request_items i ON i.id=v.processing_request_item_id AND i.request_id=v.processing_request_id
 JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
 WHERE v.status<>'released' OR v.converted_qty>0 OR v.converted_native_qty>0
), parcel_sources AS (
 SELECT DISTINCT o.id AS order_id,p.id AS parcel_id,pi.id AS parcel_item_id,r.id AS request_id,r.request_no FROM orders o
 JOIN @.customer_processing_parcels p ON p.order_id=o.id AND p.customer_id=$1
 JOIN @.customer_processing_parcel_items pi ON pi.parcel_id=p.id
 JOIN @.stock_entry_items si ON si.item_type='finished_product' AND si.product_id=pi.product_id
    AND si.owner_customer_id=$1 AND si.batch_code=pi.batch_code AND si.batch_code<>'' AND si.bom_spec_id=pi.bom_spec_id
 JOIN @.stock_entries se ON se.id=si.stock_entry_id AND se.status='submitted' AND NOT se.is_return AND se.work_order_id>0
    AND (se.purpose='manufacture' OR se.entry_type='finished_receipt')
 JOIN @.processing_job_request_items i ON i.linked_work_order_id=se.work_order_id AND i.product_id=si.product_id
 JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
)`

var shippingHistorySQL = `
WITH orders AS (
 SELECT o.id,o.order_no,o.customer_id,o.order_date,o.ship_tracking_no,r.request_no,
 CASE WHEN r.status='cancelled' THEN '已取消'
 WHEN COALESCE(ss.name,'') IN ('部分发货','已发货','已出库','已签收','已收货','已完成') THEN ss.name
 WHEN o.fulfillment_mode='stock' AND r.id IS NOT NULL THEN CASE WHEN COALESCE(o.confirmation_status,'') NOT IN('','accepted') THEN '待确认'
 WHEN (` + progress.StockReadySQL("@") + `) AND NOT EXISTS(SELECT 1 FROM @.customer_processing_output_reservations pr WHERE pr.order_id=o.id AND pr.status<>'released' AND pr.reserved_qty>pr.converted_qty)
 AND NOT EXISTS(SELECT 1 FROM @.customer_stock_supply_reservations sr WHERE sr.order_id=o.id AND sr.reserved_qty>sr.converted_qty+sr.released_qty) THEN '待发货' ELSE '待备货' END
 ELSE COALESCE(NULLIF(ss.name,''),r.status,'未记录') END AS status,COALESCE(NULLIF(ro.warehouse_code,''),NULLIF(o.source_warehouse,''),o.delivery_warehouse_code,'') AS warehouse
 FROM @.orders o LEFT JOIN @.customer_direct_ship_request_orders ro ON ro.order_id=o.id
 LEFT JOIN @.customer_direct_ship_requests r ON r.id=ro.request_id AND r.customer_id=$1 LEFT JOIN @.ship_statuses ss ON ss.id=o.ship_status_id
 WHERE o.customer_id=$1 AND NOT COALESCE(o.is_void,false) AND (r.id IS NOT NULL OR o.portal_service_code IN('direct_ship','processing_ship') OR o.fulfillment_mode IN('stock','on_demand') OR EXISTS(SELECT 1 FROM @.customer_direct_ship_import_orders h WHERE h.order_id=o.id AND h.customer_id=$1))
 AND NOT EXISTS(SELECT 1 FROM @.app_config h WHERE h.key='customer_portal.hidden_order.'||o.customer_id::text||'.'||o.id::text AND h.value='hidden')
), ` + processingOrderSourcesCTE + `, order_lines AS (
 SELECT i.id,i.order_id,i.product_id,i.bom_spec_id,i.qty,
 sum(i.qty) OVER(PARTITION BY i.order_id,i.product_id,i.bom_spec_id,
 CASE WHEN COALESCE(i.bom_spec_id,0)=0 THEN COALESCE((to_jsonb(i)->>'spec_g')::bigint,0) ELSE 0 END) AS spec_ordered,
 COALESCE(NULLIF(pr.name,''),NULLIF(i.item_name,''),'未记录') AS product,
 COALESCE(NULLIF(v.spec_name_snapshot,''),NULLIF(bs.name,''),NULLIF(i.spec,''),CASE WHEN COALESCE((to_jsonb(i)->>'spec_g')::bigint,0)>0 THEN (to_jsonb(i)->>'spec_g')||'g' END) AS spec,
 COALESCE(NULLIF(i.unit,''),NULLIF(v.inventory_unit,''),NULLIF(bs.inventory_unit,'')) AS unit
 FROM orders o JOIN @.order_items i ON i.order_id=o.id LEFT JOIN @.products pr ON pr.id=i.product_id
 LEFT JOIN @.production_bom_specs bs ON bs.id=i.bom_spec_id LEFT JOIN @.production_bom_version_variants v ON v.id=i.bom_variant_id AND v.bom_spec_id=i.bom_spec_id
), recorded AS (
 SELECT o.id,p.id AS parcel_id,p.tracking_no,p.created_at,o.request_no,o.order_no,
 CASE WHEN p.complete THEN '已发货' ELSE '部分发货' END AS status,
 i.product_id,i.bom_spec_id,CASE WHEN i.bom_spec_id=0 THEN i.spec_g ELSE 0 END AS weight_spec,
 COALESCE(max(l.product),max(i.product_name)) AS product_name,COALESCE(max(l.spec),NULLIF(max(i.spec),'')) AS spec,
 COALESCE(NULLIF(i.unit,''),l.unit) AS unit,i.warehouse,sum(i.shipped_qty) AS quantity,max(l.spec_ordered) AS ordered,
 string_agg(DISTINCT COALESCE(batch.documents,links.documents),'、') AS processing_requests
 FROM orders o JOIN @.customer_processing_parcels p ON p.order_id=o.id AND p.customer_id=$1
 JOIN @.customer_processing_parcel_items i ON i.parcel_id=p.id LEFT JOIN order_lines l ON l.id=i.order_item_id AND l.order_id=o.id
 LEFT JOIN LATERAL (SELECT string_agg(request_no,'、' ORDER BY request_no) AS documents FROM parcel_sources WHERE parcel_item_id=i.id AND parcel_id=p.id) batch ON true
 LEFT JOIN LATERAL (SELECT CASE WHEN count(*)=1 THEN min(request_no) END AS documents FROM source_requests WHERE order_item_id=i.order_item_id AND order_id=o.id) links ON batch.documents IS NULL
 GROUP BY o.id,p.id,p.tracking_no,p.created_at,o.request_no,o.order_no,i.product_id,i.bom_spec_id,
 CASE WHEN i.bom_spec_id=0 THEN i.spec_g ELSE 0 END,COALESCE(NULLIF(i.unit,''),l.unit),i.warehouse
), old_orders AS (SELECT * FROM orders o WHERE NOT EXISTS(SELECT 1 FROM recorded r WHERE r.id=o.id)),
 tracking AS (
 SELECT id,tracking,max(at) AS at FROM (
 SELECT o.id,btrim(n) AS tracking,so.shipped_at AS at FROM old_orders o JOIN @.order_shipment_orders so ON so.order_id=o.id CROSS JOIN LATERAL regexp_split_to_table(so.tracking_no,'[[:space:],;，；、]+') n
 UNION ALL SELECT o.id,t.tracking_no,NULL::timestamptz FROM old_orders o JOIN @.order_shipping_trackings t ON t.order_id=o.id
 UNION ALL SELECT o.id,n,NULL::timestamptz FROM old_orders o CROSS JOIN LATERAL regexp_split_to_table(COALESCE(o.ship_tracking_no,''),'[[:space:],;，；、]+') n
 ) t WHERE tracking<>'' GROUP BY id,tracking
), deducted AS (
 SELECT d.order_id,d.product_id,d.bom_spec_id,d.spec_g,max(oi.ordered) AS ordered,COALESCE(NULLIF(max(pr.name),''),max(oi.name),'未记录') AS product,
 COALESCE(NULLIF(max(oi.spec),''),max(bs.name),CASE WHEN d.spec_g>0 THEN d.spec_g::text||'g' END) AS spec,
 CASE WHEN sum(d.deducted_units)>0 THEN COALESCE(NULLIF(max(bs.inventory_unit),''),NULLIF(max(oi.unit),''),'件') WHEN d.spec_g>0 THEN COALESCE(NULLIF(max(oi.unit),''),'件') WHEN lower(COALESCE(NULLIF(max(bs.inventory_unit),''),max(oi.unit))) IN('克','g') THEN 'g' ELSE 'kg' END AS unit,
 CASE WHEN sum(d.deducted_units)>0 THEN sum(d.deducted_units)::numeric WHEN d.spec_g>0 THEN sum(d.deducted_g)::numeric/d.spec_g WHEN lower(COALESCE(NULLIF(max(bs.inventory_unit),''),max(oi.unit))) IN('克','g') THEN sum(d.deducted_g)::numeric ELSE sum(d.deducted_g)/1000.0 END AS qty,min(d.created_at) AS at
 FROM @.order_stock_deductions d JOIN old_orders o ON o.id=d.order_id LEFT JOIN @.products pr ON pr.id=d.product_id LEFT JOIN @.production_bom_specs bs ON bs.id=d.bom_spec_id
 LEFT JOIN LATERAL(SELECT min(i.item_name) AS name,min(i.spec) AS spec,min(i.unit) AS unit,sum(i.qty) AS ordered FROM @.order_items i WHERE i.order_id=d.order_id AND i.product_id=d.product_id AND i.bom_spec_id=d.bom_spec_id) oi ON true
 WHERE d.deducted_units>0 OR d.deducted_g>0 GROUP BY d.order_id,d.product_id,d.bom_spec_id,d.spec_g
), records AS(
 SELECT (r.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,concat('p/',r.id,'/',r.tracking_no,'/',r.product_name,'/',r.spec) AS key,r.request_no,r.order_no,r.product_name AS product,r.spec,r.unit,
 sum(r.quantity) OVER(PARTITION BY r.id,r.product_id,r.bom_spec_id,r.weight_spec,r.unit ORDER BY r.created_at,r.parcel_id RANGE BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS order_qty,r.quantity AS parcel_qty,r.warehouse,r.status,r.tracking_no AS tracking,to_char(r.created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI') AS shipped,r.ordered,r.processing_requests FROM recorded r
 UNION ALL SELECT (d.at AT TIME ZONE 'Asia/Shanghai')::date,concat('d/',o.id,'/',d.product_id,'/',d.bom_spec_id,'/',d.spec_g),o.request_no,o.order_no,d.product,d.spec,d.unit,d.qty,NULL,o.warehouse,o.status,NULL,to_char(d.at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),d.ordered,
 (SELECT string_agg(DISTINCT s.request_no,'、') FROM source_requests s JOIN order_lines i ON i.id=s.order_item_id AND i.product_id=d.product_id AND i.bom_spec_id=d.bom_spec_id WHERE s.order_id=o.id)
 FROM old_orders o JOIN deducted d ON d.order_id=o.id
 UNION ALL SELECT COALESCE((t.at AT TIME ZONE 'Asia/Shanghai')::date,o.order_date),concat('t/',o.id,'/',t.tracking,'/',d.product_id,'/',d.bom_spec_id,'/',d.spec_g,'/',l.id),o.request_no,o.order_no,COALESCE(d.product,l.product,'未记录'),COALESCE(d.spec,l.spec),COALESCE(d.unit,l.unit),NULL,
 CASE WHEN t.tracking IS NOT NULL AND (t.at IS NOT NULL OR o.status IN('已发货','已签收','已出库','已完成','已收货')) AND (SELECT count(*) FROM tracking t2 WHERE t2.id=o.id)=1 THEN d.qty END,
 o.warehouse,o.status,t.tracking,to_char(t.at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),COALESCE(d.ordered,l.qty),
 (SELECT string_agg(DISTINCT s.request_no,'、') FROM source_requests s JOIN order_lines i ON i.id=s.order_item_id WHERE s.order_id=o.id AND (i.id=l.id OR (i.product_id=d.product_id AND i.bom_spec_id=d.bom_spec_id)))
 FROM old_orders o LEFT JOIN tracking t ON t.id=o.id LEFT JOIN deducted d ON d.order_id=o.id
 LEFT JOIN order_lines l ON l.order_id=o.id AND d.order_id IS NULL
 WHERE t.tracking IS NOT NULL OR d.order_id IS NULL
 UNION ALL SELECT COALESCE(h.order_date,(h.created_at AT TIME ZONE 'Asia/Shanghai')::date),'import/'||h.id,NULL,h.external_order_no,items.product,NULL,NULL,NULL,NULL,NULL,h.status,NULL,NULL,NULL,NULL
 FROM @.customer_direct_ship_import_orders h LEFT JOIN LATERAL(SELECT string_agg(DISTINCT i.product_title,'、') AS product FROM @.customer_direct_ship_import_order_items i WHERE i.import_order_id=h.id AND i.customer_id=$1) items ON true WHERE h.customer_id=$1 AND h.order_id=0)
 SELECT day,key,product,concat_ws(' ',request_no,processing_requests,order_no,tracking) AS document,status,0::bigint AS bill_id,
 jsonb_build_array(day,request_no,order_no,product,spec,unit,order_qty,parcel_qty,COALESCE((SELECT NULLIF(w.name,'') FROM @.warehouses w WHERE w.code=records.warehouse),NULLIF(warehouse,'')),status,tracking,shipped,(SELECT NULLIF(to_jsonb(p)->>'carrier_name','') FROM @.customer_processing_parcels p JOIN orders o ON o.id=p.order_id AND o.order_no=records.order_no WHERE p.customer_id=$1 AND p.tracking_no=records.tracking),ordered,processing_requests)`

// Customer charge and carrier cost can differ under free shipping or surcharges.
// Emit one carrier cost per order/waybill, including zero only for a posted bill.
const parcelCarrierActualColumn = ` || jsonb_build_array(CASE WHEN tracking IS NOT NULL AND row_number() OVER(PARTITION BY order_no,tracking ORDER BY key)=1 THEN (
 SELECT SUM(f.actual_cents)/100.0 FROM @.freight_actual_shipments f JOIN orders o ON o.id=f.order_id AND o.order_no=records.order_no
 WHERE f.customer_id=$1 AND f.tracking_no=records.tracking AND f.revision>0 AND f.released_at IS NULL
 ) END) AS cells FROM records`

const feeHistorySQL = `
 SELECT (COALESCE(s.confirmed_at,s.created_at) AT TIME ZONE 'Asia/Shanghai')::date AS day,'p/'||l.id AS key,COALESCE(w.product_name,whole.products) AS product,concat_ws(' ',s.settlement_no,w.work_order_no,COALESCE(w.request_no,whole.request_no)) AS document,s.status, s.id AS bill_id,
 jsonb_build_array((COALESCE(s.confirmed_at,s.created_at) AT TIME ZONE 'Asia/Shanghai')::date,s.settlement_no,w.work_order_no,COALESCE(w.product_name,whole.products),concat_ws(' · ',NULLIF(l.calculation_json->>'operation_name',''),l.fee_name),l.calculation_json->>'billing_unit',
 l.base_quantity,l.calculation_json->'tier_min_quantity',l.unit_price,l.amount,s.status) AS cells
 FROM @.customer_settlement_batches s JOIN @.processing_billing_runs b ON b.id=s.processing_billing_run_id AND b.customer_id=$1
 JOIN @.processing_billing_line_snapshots l ON l.billing_run_id=b.id LEFT JOIN @.processing_billing_work_orders w ON w.billing_run_id=b.id AND w.work_order_id=l.work_order_id
 LEFT JOIN LATERAL (
   SELECT min(sw.request_no) AS request_no,string_agg(DISTINCT sw.product_name,'、') AS products
   FROM @.processing_billing_work_orders sw WHERE sw.billing_run_id=b.id AND l.work_order_id=0
   HAVING count(DISTINCT sw.request_no)=1 AND bool_and(sw.request_no<>'')
 ) whole ON true
 WHERE s.customer_id=$1 AND s.status IN('confirmed','paid','settled','reversed') AND b.status IN('confirmed','paid','reversed')
 UNION ALL SELECT (f.occurred_at AT TIME ZONE 'Asia/Shanghai')::date,'f/'||f.id,COALESCE(items.product,''),concat_ws(' ',s.settlement_no,o.order_no,fs.tracking_no),COALESCE(s.status,f.status),0::bigint,
 jsonb_build_array((f.occurred_at AT TIME ZONE 'Asia/Shanghai')::date,s.settlement_no,COALESCE(NULLIF(o.order_no,''),fs.tracking_no),items.product,
 CASE f.fee_type WHEN 'shipping' THEN '客户应收运费' WHEN 'direct_ship_service' THEN '代发服务费' ELSE COALESCE(NULLIF(f.note,''),'历史加工费用') END,
 NULL,NULL,NULL,NULL,COALESCE(line.amount_cents/100.0,f.amount-COALESCE((to_jsonb(f)->>'resolution_credit_cents')::numeric,0)/100.0),COALESCE(s.status,f.status))
 FROM @.customer_fee_items f LEFT JOIN @.customer_settlement_batches s ON s.id=f.settlement_batch_id AND s.customer_id=$1 AND s.status<>'draft'
 LEFT JOIN @.customer_settlement_lines line ON line.settlement_batch_id=s.id AND line.customer_id=$1 AND line.source_type='customer_fee_item' AND line.source_id=f.id AND line.reversed_at IS NULL
 LEFT JOIN @.freight_actual_entries fe ON f.source_type='freight_actual' AND fe.id=f.source_id LEFT JOIN @.freight_actual_shipments fs ON fs.id=fe.shipment_id AND fs.customer_id=$1
 LEFT JOIN @.orders o ON o.id=CASE WHEN f.source_type='order' THEN f.source_id ELSE fs.order_id END AND o.customer_id=$1
 LEFT JOIN LATERAL(SELECT string_agg(DISTINCT oi.item_name,'、') AS product FROM @.order_items oi WHERE oi.order_id=o.id) items ON true
 WHERE f.customer_id=$1 AND fs.released_at IS NULL AND COALESCE(f.processing_billing_run_id,0)=0 AND (f.fee_type IN('direct_ship_service','processing','roasting','labor','packaging','storage','adjustment') OR (f.fee_type='shipping' AND f.source_type='freight_actual'))`

const billHistorySQL = `
 SELECT (COALESCE(s.confirmed_at,s.created_at) AT TIME ZONE 'Asia/Shanghai')::date AS day,s.id::text AS key,
 COALESCE(w.product,'') AS product,concat_ws(' ',s.settlement_no,w.document,w.requests) AS document,s.status,s.id AS bill_id,
 jsonb_build_array((COALESCE(s.confirmed_at,s.created_at) AT TIME ZONE 'Asia/Shanghai')::date,s.settlement_no,w.document,w.product,s.status,s.total_amount,w.requests) AS cells
 FROM @.customer_settlement_batches s JOIN @.processing_billing_runs b ON b.id=s.processing_billing_run_id AND b.customer_id=s.customer_id
 LEFT JOIN LATERAL(SELECT string_agg(DISTINCT product_name,'、') AS product,string_agg(DISTINCT work_order_no,'、') AS document,string_agg(DISTINCT NULLIF(request_no,''),'、') AS requests FROM @.processing_billing_work_orders WHERE billing_run_id=b.id) w ON true
 WHERE s.customer_id=$1 AND s.status IN('confirmed','settled','paid','reversed') AND b.status IN('confirmed','paid','reversed')`

func (r Repository) ProcessingHistory(ctx context.Context, id int64, q app.ProcessingHistoryQuery) (app.ProcessingHistoryPage, error) {
	return r.readProcessingHistory(ctx, r.pool, id, q, false)
}
func (r Repository) ProcessingHistoryExport(ctx context.Context, id int64, q app.ProcessingHistoryQuery, sections []string) ([]app.ProcessingHistoryPage, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q.IncludeFreight = slices.Contains(sections, "fees")
	q.IncludeShipping = slices.Contains(sections, "shipping")
	sheets := make([]app.ProcessingHistoryPage, 0, len(sections))
	for _, key := range sections {
		q.Section = key
		sheet, err := r.readProcessingHistory(ctx, tx, id, q, true)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, sheet)
	}
	return sheets, tx.Commit(ctx)
}
func (r Repository) readProcessingHistory(ctx context.Context, db txQuerier, id int64, q app.ProcessingHistoryQuery, all bool) (app.ProcessingHistoryPage, error) {
	def, ok := historySheets[q.Section]
	if !ok {
		return app.ProcessingHistoryPage{}, fmt.Errorf("未知报表类别")
	}
	if q.Section == "expected" && q.IncludeShipping {
		def.sql += expectedShippingHistorySQL
	}
	if q.Section == "shipping" && q.IncludeFreight {
		def.columns = append(slices.Clone(def.columns), "承运商实际运费（元）")
		def.sql = shippingHistorySQL + parcelCarrierActualColumn
	}
	page := app.ProcessingHistoryPage{Key: q.Section, Title: def.title, Columns: def.columns, Rows: []app.ProcessingHistoryRow{}, Page: q.Page, Limit: q.Limit}
	sql := "WITH records AS (" + strings.ReplaceAll(def.sql, "@.", r.schema+".") + `), filtered AS(
 SELECT * FROM records WHERE (NULLIF($2,'') IS NULL OR day>=NULLIF($2,'')::date)
 AND (NULLIF($3,'') IS NULL OR day<=NULLIF($3,'')::date)
 AND ($4='' OR strpos(lower(product),lower($4))>0) AND ($5='' OR strpos(lower(document),lower($5))>0)
 AND ($6='' OR strpos(lower(status),lower($6))>0 OR status=ANY($7::text[]))) `
	args := []any{id, q.DateFrom, q.DateTo, q.Product, q.Document, q.Status, app.HistoryStatusCriteria(q.Status)}
	// The total is returned even for an out-of-range page.
	stmt := sql + `SELECT t.total,x.bill_id,x.cells FROM (SELECT count(*)::int AS total FROM filtered) t LEFT JOIN LATERAL (SELECT bill_id,cells FROM filtered ORDER BY day DESC NULLS LAST,key`
	if !all {
		stmt += " LIMIT $8 OFFSET $9"
		args = append(args, q.Limit, int64(q.Page-1)*int64(q.Limit))
	}
	rows, err := db.Query(ctx, stmt+") x ON true", args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var bill *int64
		var cells []byte
		if err = rows.Scan(&page.Total, &bill, &cells); err != nil {
			return page, err
		}
		if cells == nil {
			continue
		}
		var row app.ProcessingHistoryRow
		if err = json.Unmarshal(cells, &row.Cells); err != nil {
			return page, err
		}
		if bill != nil {
			row.BillID = *bill
		}
		for index, col := range def.columns {
			if col == "状态" || col == "发货状态" {
				if status, ok := row.Cells[index].(string); ok {
					row.Cells[index] = app.HistoryStatusLabel(status)
				}
			}
		}
		page.Rows = append(page.Rows, row)
	}
	return page, rows.Err()
}

func (r Repository) HasProcessingRequests(ctx context.Context, customerID int64) (bool, error) {
	var found bool
	err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.processing_job_requests WHERE customer_id=$1)", r.schema), customerID).Scan(&found)
	return found, err
}
