package sales

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	portal "orderapp/internal/application/customerportal"
	"orderapp/internal/application/production"
	salesapp "orderapp/internal/application/sales"
)

type processingOrderSnapshot struct {
	Legacy   processingOrderItem    `json:"-"`
	Status   string                 `json:"status"`
	Replaced int64                  `json:"replaced_by_request_id"`
	Plan     *portal.ProcessingPlan `json:"plan"`
	Roast    *portal.RoastPreview   `json:"roast_batch"`
	Items    []processingOrderItem  `json:"items"`
}

type processingOrderItem struct {
	Product    string                          `json:"product_name"`
	Spec       string                          `json:"spec_name"`
	SpecG      int64                           `json:"spec_g"`
	Unit       string                          `json:"inventory_unit"`
	Qty        float64                         `json:"target_qty"`
	Status     string                          `json:"status"`
	Operations []salesapp.OrderOperationOption `json:"operation_selection"`
	Materials  []processingOrderMaterial       `json:"material_snapshot_json"`
}

type processingOrderMaterial struct {
	Name        string  `json:"material_name"`
	Owner       string  `json:"owner_type"`
	Unit        string  `json:"unit"`
	BatchInputG int64   `json:"batch_input_g"`
	QtyPerUnit  float64 `json:"qty_per_unit"`
	ConsumeUnit string  `json:"consume_unit"`
	Ratio       float64 `json:"ratio_pct"`
	Loss        float64 `json:"material_loss_rate"`
	OutputUnit  string  `json:"output_unit"`
	OutputGrams float64 `json:"output_grams"`
}

// Only hydrate the authorized page, keeping each request paired with its
// customer. Only old requests without item snapshots use a catalog name.
// Never substitute current recipes or read prices and payment details.
func (r Repository) attachProcessingOrderText(ctx context.Context, rows []salesapp.OrderRow, includeText bool) error {
	var ids, customers []int64
	var positions []int
	for i, row := range rows {
		if row.ProcessingRequestID > 0 {
			ids = append(ids, row.ProcessingRequestID)
			customers = append(customers, row.CustomerID)
			positions = append(positions, i)
			rows[i].ProductionText = ""
		}
	}
	if len(ids) == 0 {
		return nil
	}
	result, err := r.pool.Query(ctx, fmt.Sprintf(`
 SELECT page.pos,p.status,p.replaced_by_request_id,
        CASE WHEN $3 THEN p.dynamic_plan->'plan' END,
        CASE WHEN $3 THEN p.roast_batch END,
        detail.items,coalesce(product.name,''),p.target_spec_g,p.target_qty
 FROM unnest($1::bigint[],$2::bigint[]) WITH ORDINALITY AS page(request_id,customer_id,pos)
 JOIN %[1]s.processing_job_requests p ON p.id=page.request_id AND p.customer_id=page.customer_id AND p.dynamic_parent_id=0
 LEFT JOIN LATERAL (
        SELECT jsonb_agg(jsonb_build_object(
          'product_name',i.product_name,'spec_name',i.spec_name,'spec_g',i.spec_g,
          'inventory_unit',i.inventory_unit,'target_qty',i.target_qty,
          'status',CASE WHEN i.status='cancelled' THEN i.status ELSE coalesce(w.status,i.status) END,
          'operation_selection',CASE WHEN $3 AND jsonb_typeof(i.operation_selection)='array' THEN i.operation_selection END,
          'material_snapshot_json',CASE WHEN $3 AND jsonb_typeof(i.material_snapshot_json)='array' THEN i.material_snapshot_json END
          ) ORDER BY i.line_no) AS items
         FROM %[1]s.processing_job_request_items i
         LEFT JOIN %[1]s.work_orders w ON w.id=i.linked_work_order_id AND w.customer_id=p.customer_id
         WHERE i.request_id=p.id
 ) detail ON true
 LEFT JOIN %[1]s.products product ON detail.items IS NULL AND product.id=p.target_product_id`, r.schema), ids, customers, includeText)
	if err != nil {
		return err
	}
	defer result.Close()
	for result.Next() {
		var pos int
		var data processingOrderSnapshot
		if err := result.Scan(&pos, &data.Status, &data.Replaced, &data.Plan, &data.Roast, &data.Items, &data.Legacy.Product, &data.Legacy.SpecG, &data.Legacy.Qty); err != nil {
			return err
		}
		data.apply(&rows[positions[pos-1]], includeText)
	}
	return result.Err()
}

func (s processingOrderSnapshot) status(void bool) string {
	if s.Replaced > 0 {
		return "已替换"
	}
	if void || s.Status == "cancelled" {
		return "已取消"
	}
	if s.Status == "closed" {
		return "已结束"
	}
	if s.Status == "stopped" {
		return "已终止"
	}
	// An unarranged parent retains the request status. Once planned, item
	// work orders can have moved further than the original request.
	state := s.Status
	finished, cancelled := 0, 0
	for _, item := range s.Items {
		switch item.Status {
		case "cancelled", "stopped":
			cancelled++
		case "completed":
			finished++
		case "running", "in_progress", "paused", "partially_completed":
			state = item.Status
		case "planned", "released", "ready":
			if state == "awaiting_schedule" || state == "submitted" {
				state = item.Status
			}
		}
	}
	if len(s.Items) > 0 && cancelled == len(s.Items) {
		return "已取消"
	}
	if finished > 0 {
		if finished == len(s.Items) {
			return "已完工"
		}
		return "部分入库"
	}
	switch state {
	case "submitted":
		return "已提交"
	case "awaiting_materials":
		return "待补料"
	case "awaiting_schedule", "pending":
		return "待排产"
	case "planned":
		return "已排产"
	case "ready", "released":
		return "待开工"
	case "running", "in_progress":
		return "生产中"
	case "paused":
		return "已暂停"
	case "partially_completed":
		return "部分入库"
	case "completed":
		return "已完工"
	default:
		return "待核对"
	}
}

func processingOrderAmount(qty float64, unit string) string {
	unit = strings.TrimSpace(unit)
	switch strings.ToLower(unit) {
	case "pic", "pc", "pcs":
		unit = "个"
	case "bag", "bags":
		unit = "袋"
	case "":
		unit = "（单位未记录）"
	}
	return strconv.FormatFloat(qty, 'f', -1, 64) + unit
}

func (i processingOrderItem) summary() string {
	name, spec := strings.TrimSpace(i.Product), strings.TrimSpace(i.Spec)
	if name == "" {
		name = "未记录商品"
	}
	if spec == "" && i.SpecG > 0 {
		spec = strconv.FormatInt(i.SpecG, 10) + "g"
	}
	if spec != "" && spec != name {
		name += " · " + spec
	}
	if i.Qty > 0 {
		name += " × " + processingOrderAmount(i.Qty, i.Unit)
	}
	return name
}

// A roast saves a positive bag output followed immediately by its carton
// output, if any. These are stages of the same allocation, not two targets.
func (s processingOrderSnapshot) markRoastPacking(products []string) {
	pos := 0
	for _, line := range s.Roast.Lines {
		if line.Qty <= 0 {
			continue
		}
		if pos >= len(products) || s.Items[pos].Qty != float64(line.Qty) {
			return
		}
		pos++
		if line.BoxQty <= 0 {
			continue
		}
		if pos >= len(products) || s.Items[pos].Qty != float64(line.BoxQty) || s.Items[pos].Unit != "盒" || s.Items[pos-1].Unit != "袋" {
			return
		}
		products[pos-1] = "制袋 " + products[pos-1]
		products[pos] = "其中装盒 " + products[pos]
		if line.LooseQty > 0 {
			products[pos] += "，散袋 " + processingOrderAmount(float64(line.LooseQty), "袋")
		}
		pos++
	}
}

func (s processingOrderSnapshot) apply(row *salesapp.OrderRow, includeText bool) {
	row.ProductionText = ""
	row.ProcessingStatus = s.status(row.IsVoid)
	legacy := len(s.Items) == 0
	if legacy {
		if s.Legacy.Product != "" {
			s.Legacy.Product += "（档案名称）"
		}
		s.Items = []processingOrderItem{s.Legacy}
	}
	var products []string
	for _, item := range s.Items {
		products = append(products, item.summary())
	}
	row.ProcessingProductSummary = strings.Join(products, "、")
	row.ProductionCopyBlocked = legacy && s.Legacy.Qty <= 0
	switch row.ProcessingStatus {
	case "已替换", "已取消", "已终止", "已结束":
		row.ProductionCopyBlocked = true
	}
	if !includeText || row.ProductionCopyBlocked {
		return
	}
	lines := []string{"【代加工】" + row.OrderNo + " · " + row.ProcessingStatus, "客户 " + row.Customer}
	if row.DocumentDate != "" {
		lines = append(lines, "下单日期 "+row.DocumentDate)
	}
	if row.ExpectedCompletionDate != "" {
		lines = append(lines, "期望完成 "+row.ExpectedCompletionDate)
	}
	if b := s.Roast; b != nil && b.InputG > 0 {
		roast := "同批烘焙 · 生豆投入 " + processingOrderAmount(float64(b.InputG)/1000, "kg")
		if b.OutputG > 0 {
			roast += " · 预计熟豆 " + processingOrderAmount(float64(b.OutputG)/1000, "kg")
		}
		if b.RemainingG > 0 {
			roast += " · 预计余料 " + processingOrderAmount(float64(b.RemainingG), "g")
		}
		lines = append(lines, roast)
		s.markRoastPacking(products)
	}
	if legacy {
		lines = append(lines, "历史申请缺少成品明细，请先核对原单。")
	}
	var steps []string
	seen := map[string]bool{}
	for i, item := range s.Items {
		label := "成品目标 "
		if len(products) > 1 {
			label = fmt.Sprintf("%d. ", i+1)
		}
		if item.Status == "cancelled" || item.Status == "stopped" {
			lines = append(lines, label+products[i]+"（已取消）")
			continue
		}
		lines = append(lines, label+products[i])
		for _, op := range item.Operations {
			name := strings.TrimSpace(op.OperationName)
			if name != "" && !seen[name] {
				seen[name] = true
				steps = append(steps, name)
			}
		}
	}
	// A saved plan can have upstream steps absent from the item's selected route.
	partial := false
	if s.Plan != nil {
		add := func(names string) {
			for _, step := range strings.Split(names, "、") {
				name := strings.TrimSpace(step)
				if name != "" && !seen[name] {
					steps = append(steps, name)
					seen[name] = true
					partial = true
				}
			}
		}
		for _, node := range s.Plan.Nodes {
			if node.Produce > 0 {
				add(node.Operation)
			}
		}
		add(s.Plan.OutputOperation)
	}
	if len(steps) > 0 {
		joiner := " → "
		if len(products) > 1 || partial {
			joiner = "、"
		}
		lines = append(lines, "工序 "+strings.Join(steps, joiner))
	}
	if s.Plan != nil {
		lines = append(lines, processingPlanText(s.Plan)...)
	}
	if s.Plan == nil || len(s.Plan.Nodes) == 0 {
		for _, item := range s.Items {
			if item.Status == "cancelled" || item.Status == "stopped" {
				continue
			}
			for _, m := range item.Materials {
				if m.Name != "" {
					lines = append(lines, "用料 "+m.Name+" "+m.amount(item.Qty)+processingOwner(m.Owner))
				}
			}
		}
	}
	if note := strings.TrimSpace(row.Notes); note != "" {
		lines = append(lines, "备注 "+note)
	}
	row.ProductionText = strings.Join(lines, "\n")
}

func processingOwner(owner string) string {
	switch owner {
	case "factory":
		return "（厂供）"
	case "customer":
		return "（客供）"
	}
	return ""
}

func processingPlanText(p *portal.ProcessingPlan) []string {
	var lines []string
	for i, b := range p.Batches {
		lines = append(lines, fmt.Sprintf("第%d批 %s · 计划 %s", i+1, b.RequestNo, processingOrderAmount(b.Qty, p.Unit)))
	}
	if !p.FixedBatch && len(p.Batches) > 0 && p.PendingQty > 0 {
		lines = append(lines, "上次核料待安排 "+processingOrderAmount(p.PendingQty, p.Unit))
	}
	if p.ClosedQty > 0 {
		lines = append(lines, "已结束 "+processingOrderAmount(p.ClosedQty, p.Unit))
	}
	if len(p.Nodes) == 0 {
		return lines
	}
	label := "用料（上次核料"
	if p.SnapshotQty > 0 {
		label += " · " + processingOrderAmount(p.SnapshotQty, p.Unit)
	}
	lines = append(lines, label+"）")
	for _, n := range p.Nodes {
		line := "· " + n.Name + " " + processingOrderAmount(n.Required, n.Unit) + processingOwner(n.OwnerType)
		if n.Used > 0 {
			line += "，库存抵扣 " + processingOrderAmount(n.Used, n.Unit)
		}
		if n.Produce > 0 {
			line += "，需生产 " + processingOrderAmount(n.Produce, n.Unit)
		}
		if n.Shortage > 0 {
			line += "，缺 " + processingOrderAmount(n.Shortage, n.Unit)
		}
		lines = append(lines, line)
	}
	return lines
}

// Fixed orders lose their temporary plan on arrangement. Recover quantities
// from the original per-output snapshot, never from a newer recipe. The roast
// blend already records its allocated batch grams once on the first line.
func (m processingOrderMaterial) amount(qty float64) string {
	if m.BatchInputG > 0 {
		return processingOrderAmount(float64(m.BatchInputG)/1000, "kg")
	}
	rate := m.QtyPerUnit
	factor := production.OperationUnitFactor(m.Unit)
	if m.ConsumeUnit == "ratio_pct" {
		weight := production.OperationUnitFactor(m.OutputUnit)
		if weight == 0 {
			weight = m.OutputGrams
		}
		if weight <= 0 || m.Loss < 0 || m.Loss >= 1 || m.Ratio <= 0 || m.Ratio > 100 {
			return "用量待核对"
		}
		rate = weight * m.Ratio / 100 / (1 - m.Loss)
		factor = 1
	} else if factor > 0 {
		if m.ConsumeUnit == "g_per_bag" {
			factor = 1
		} else if from := production.OperationUnitFactor(m.ConsumeUnit); from > 0 {
			factor = from
		}
	}
	if rate <= 0 || qty <= 0 || m.Unit == "" {
		return "用量待核对"
	}
	if factor > 0 {
		return processingOrderAmount(math.Ceil(rate*factor*qty-1e-9)/1000, "kg")
	}
	return processingOrderAmount(math.Ceil(rate*qty-1e-9), m.Unit)
}
