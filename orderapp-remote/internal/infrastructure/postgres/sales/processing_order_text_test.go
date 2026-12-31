package sales

import (
	"encoding/json"
	"strings"
	"testing"

	portal "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
)

func TestProcessingOrderTextSnapshot(t *testing.T) {
	var data processingOrderSnapshot
	if err := json.Unmarshal([]byte(`{
		"status":"awaiting_materials","plan":{"target_qty":20,"unit":"袋","pending_qty":12,"snapshot_qty":12,
		"batches":[{"request_no":"PJ-0000000002","qty":8}],
		"nodes":[{"name":"浅烘熟豆","required":2.76,"unit":"kg","used":0.76,"produce":2,"operation":"烘焙"},
		{"depth":1,"name":"日晒生豆","required":2.5,"used":2.5,"unit":"kg","owner_type":"customer"},
		{"name":"白色咖啡袋","required":12,"used":9,"unit":"pic","shortage":3,"owner_type":"factory"}]},
		"items":[{"product_name":"达雅日晒","spec_name":"227g袋装","inventory_unit":"袋","target_qty":20,
		"operation_selection":[{"operation_name":"烘焙"},{"operation_name":"分装"}],
		"material_snapshot_json":[{"material_name":"勿重复根配方","unit":"kg","qty_per_unit":0.23}]}]
	}`), &data); err != nil {
		t.Fatal(err)
	}
	row := salesapp.OrderRow{OrderNo: "PJ-0000000001", Customer: "达雅咖啡", DocumentDate: "2026-12-31", Notes: "贴中文标", GrandTotal: "3999.50", PaymentMethod: "微信支付"}
	data.apply(&row, true)
	if row.ProcessingProductSummary != "达雅日晒 · 227g袋装 × 20袋" || row.ProcessingStatus != "待补料" {
		t.Fatalf("bad summary %q %q", row.ProcessingProductSummary, row.ProcessingStatus)
	}
	for _, want := range []string{row.OrderNo, row.Customer, row.DocumentDate, row.Notes, row.ProcessingProductSummary, row.ProcessingStatus, "烘焙 → 分装", "PJ-0000000002", "8袋", "待安排 12袋", "上次核料", "2.76kg", "库存抵扣 0.76kg", "需生产 2kg", "日晒生豆", "2.5kg", "白色咖啡袋", "12个", "缺 3个", "厂供", "客供"} {
		if !strings.Contains(row.ProductionText, want) {
			t.Errorf("missing %q in %s", want, row.ProductionText)
		}
	}
	for _, unwanted := range []string{"勿重复根配方", row.GrandTotal, row.PaymentMethod, "付款", "单价"} {
		if strings.Contains(row.ProductionText, unwanted) {
			t.Errorf("unexpected %q in %s", unwanted, row.ProductionText)
		}
	}
	data.apply(&row, false)
	if row.ProductionText != "" || row.ProcessingProductSummary == "" {
		t.Fatal("list without text leaked production details or lost the summary")
	}
}

func TestProcessingOrderTextRoastAndFixed(t *testing.T) {
	var data processingOrderSnapshot
	if err := json.Unmarshal([]byte(`{
		"status":"awaiting_schedule","roast_batch":{"input_g":6000,"output_g":4800,"remaining_g":90},
		"items":[{"product_name":"单品豆","spec_name":"227g","inventory_unit":"袋","target_qty":20,
		 "operation_selection":[{"operation_name":"咖啡烘焙"},{"operation_name":"分装"}],
		 "material_snapshot_json":[{"material_name":"庄园生豆","batch_input_g":6000,"qty_per_unit":1.25,"unit":"kg"},
		 {"material_name":"牛皮纸袋","unit":"pic","qty_per_unit":1}]},
		{"product_name":"挂耳","spec_name":"10g","inventory_unit":"袋","target_qty":11,
		 "operation_selection":[{"operation_name":"咖啡烘焙"},{"operation_name":"研磨"},{"operation_name":"制袋"}],
		 "material_snapshot_json":[{"material_name":"滤袋","qty_per_unit":1,"unit":"个"}]}]
	}`), &data); err != nil {
		t.Fatal(err)
	}
	row := salesapp.OrderRow{OrderNo: "PJ-0000000003", Customer: "达雅咖啡"}
	data.apply(&row, true)
	for _, want := range []string{"同批烘焙", "生豆投入 6kg", "预计熟豆 4.8kg", "单品豆 · 227g × 20袋", "挂耳 · 10g × 11袋", "庄园生豆 6kg", "牛皮纸袋 20个", "滤袋 11个", "分装", "研磨", "制袋"} {
		if !strings.Contains(row.ProductionText, want) {
			t.Errorf("missing %q in %s", want, row.ProductionText)
		}
	}
	if strings.Count(row.ProductionText, "咖啡烘焙") != 1 || strings.Contains(row.ProductionText, "25kg") {
		t.Fatal(row.ProductionText)
	}
	data.Roast = nil
	data.Items = data.Items[:1]
	data.Plan = &portal.ProcessingPlan{FixedBatch: true, TargetQty: 20, Unit: "袋", Nodes: []portal.ProcessingPlanNode{{Name: "客供熟豆", Required: 4.6, Unit: "kg"}}}
	data.apply(&row, true)
	if !strings.Contains(row.ProductionText, "客供熟豆 4.6kg") || strings.Contains(row.ProductionText, "庄园生豆") {
		t.Fatal(row.ProductionText)
	}
}

func TestProcessingOrderTextInactive(t *testing.T) {
	for _, tc := range []struct {
		status   string
		replaced int64
		void     bool
		want     string
	}{
		{"cancelled", 0, false, "已取消"}, {"cancelled", 7, true, "已替换"}, {"planned", 0, true, "已取消"},
		{"closed", 0, false, "已结束"}, {"stopped", 0, false, "已终止"},
	} {
		row := salesapp.OrderRow{IsVoid: tc.void}
		data := processingOrderSnapshot{Status: tc.status, Replaced: tc.replaced, Items: []processingOrderItem{{Product: "熟豆", SpecG: 227, Qty: 20, Unit: "袋"}}}
		data.apply(&row, true)
		if row.ProcessingStatus != tc.want || !row.ProductionCopyBlocked || row.ProductionText != "" || !strings.Contains(row.ProcessingProductSummary, "227g") {
			t.Fatalf("inactive row %q %q %q", row.ProcessingStatus, row.ProcessingProductSummary, row.ProductionText)
		}
	}
}

func TestProcessingOrderTextRoastPacking(t *testing.T) {
	var data processingOrderSnapshot
	if err := json.Unmarshal([]byte(`{
	"status":"awaiting_schedule",
	"roast_batch":{"input_g":4000,"lines":[{"qty":0},{"qty":23,"box_type_id":3,"box_qty":2,"loose_qty":3}]},
	"items":[{"product_name":"挂耳","spec_name":"10g","inventory_unit":"袋","target_qty":23,"operation_selection":[{"operation_name":"烘焙"},{"operation_name":"封袋"}]},
	{"product_name":"礼盒","spec_name":"10袋装","inventory_unit":"盒","target_qty":2,"operation_selection":[{"operation_name":"装盒"}]}]
	}`), &data); err != nil {
		t.Fatal(err)
	}
	row := salesapp.OrderRow{OrderNo: "PJ-3", Customer: "测试", ExpectedCompletionDate: "2027-01-06"}
	data.apply(&row, true)
	for _, want := range []string{"期望完成 2027-01-06", "制袋 挂耳 · 10g × 23袋", "其中装盒 礼盒 · 10袋装 × 2盒", "散袋 3袋"} {
		if !strings.Contains(row.ProductionText, want) {
			t.Errorf("missing %q in %s", want, row.ProductionText)
		}
	}
}

func TestProcessingOrderTextRecipe(t *testing.T) {
	for _, tc := range []struct {
		m    processingOrderMaterial
		want string
	}{
		{processingOrderMaterial{Unit: "kg", ConsumeUnit: "g_per_bag", QtyPerUnit: 230}, "4.6kg"},
		{processingOrderMaterial{Unit: "kg", ConsumeUnit: "ratio_pct", Ratio: 100, Loss: .2, OutputGrams: 230}, "5.75kg"},
		{processingOrderMaterial{Unit: "kg", ConsumeUnit: "ratio_pct", Ratio: 100, Loss: 1, OutputGrams: 230}, "用量待核对"},
		{processingOrderMaterial{Unit: "pic", QtyPerUnit: .333}, "7个"},
	} {
		if got := tc.m.amount(20); got != tc.want {
			t.Errorf("amount=%s want %s", got, tc.want)
		}
	}
}

func TestProcessingOrderTextLegacy(t *testing.T) {
	row := salesapp.OrderRow{OrderNo: "PJ-4", Customer: "测试"}
	data := processingOrderSnapshot{Status: "submitted", Legacy: processingOrderItem{Product: "老款", SpecG: 227, Qty: 20}}
	data.apply(&row, true)
	for _, wanted := range []string{"老款（档案名称）", "227g", "20（单位未记录）", "核对"} {
		if !strings.Contains(row.ProductionText, wanted) {
			t.Errorf("missing %q in %s", wanted, row.ProductionText)
		}
	}
	data.Items = []processingOrderItem{{Product: "原商品", Spec: "半磅袋装", Qty: 9, Unit: "袋"}}
	data.apply(&row, true)
	if strings.Contains(row.ProductionText, "老款") || !strings.Contains(row.ProductionText, "原商品 · 半磅袋装 × 9袋") {
		t.Fatal(row.ProductionText)
	}
	data.Items = nil
	data.Status = "closed"
	data.apply(&row, true)
	if row.ProductionText != "" || row.ProcessingStatus != "已结束" || !strings.Contains(row.ProcessingProductSummary, "老款") {
		t.Fatalf("closed request %q %s", row.ProcessingStatus, row.ProductionText)
	}
}

func TestProcessingOrderTextPlanSteps(t *testing.T) {
	row := salesapp.OrderRow{OrderNo: "PJ-5", Customer: "测试"}
	data := processingOrderSnapshot{Status: "awaiting_schedule", Items: []processingOrderItem{{Product: "浅烘", Spec: "227g", Qty: 20, Unit: "袋"}},
		Plan: &portal.ProcessingPlan{TargetQty: 20, Unit: "袋", OutputOperation: "分装", Nodes: []portal.ProcessingPlanNode{
			{Name: "浅烘熟豆", Operation: "烘焙", Produce: 2.6, Used: 2, Required: 4.6, Unit: "kg"},
			{Name: "备货", Operation: "仅用库存无需填充的工序", Used: 1, Required: 1, Unit: "个"},
		}}}
	data.apply(&row, true)
	if !strings.Contains(row.ProductionText, "工序 烘焙、分装") || strings.Contains(row.ProductionText, "无需填充") {
		t.Fatal(row.ProductionText)
	}
	data.Items[0].Operations = []salesapp.OrderOperationOption{{OperationName: "分装"}}
	data.apply(&row, true)
	if strings.Count(row.ProductionText, "烘焙") != 1 || strings.Count(row.ProductionText, "分装") != 1 {
		t.Fatal(row.ProductionText)
	}
}
