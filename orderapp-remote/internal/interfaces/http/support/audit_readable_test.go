package support

import (
	"strings"
	"testing"
)

func int64Ptr(v int64) *int64 {
	return &v
}

func strPtr(v string) *string {
	return &v
}

func TestDecorateAuditLogRowMakesMaterialUpdateReadable(t *testing.T) {
	field := "sale_price"
	oldValue := "0.00"
	newValue := "12.50"
	label := "ALO 688"
	row := AuditLogRow{
		Actor:       "order",
		EntityType:  "material",
		EntityID:    int64Ptr(22),
		EntityLabel: &label,
		Action:      "update",
		Field:       &field,
		OldValue:    &oldValue,
		NewValue:    &newValue,
	}

	decorateAuditLogRow(&row, nil, nil)

	if row.Menu != "库存管理 / 物料档案" {
		t.Fatalf("Menu = %q", row.Menu)
	}
	if row.Feature != "编辑物料档案" {
		t.Fatalf("Feature = %q", row.Feature)
	}
	if row.Summary != "order 在物料档案修改了物料 ALO 688 的销售价：0.00 -> 12.50" {
		t.Fatalf("Summary = %q", row.Summary)
	}
	if row.EntityType != "物料" {
		t.Fatalf("EntityType = %q", row.EntityType)
	}
	if row.Action != "修改" {
		t.Fatalf("Action = %q", row.Action)
	}
}

func TestDecorateAuditLogRowMakesMiniappShareSettingReadable(t *testing.T) {
	field := "miniapp.share_image.need_show_entrance"
	oldValue := "true"
	newValue := "false"
	row := AuditLogRow{
		Actor:      "mini-employee:17:管理员甲",
		EntityType: "ui_setting",
		Action:     "update",
		Field:      &field,
		OldValue:   &oldValue,
		NewValue:   &newValue,
	}

	decorateAuditLogRow(&row, nil, nil)

	if row.Menu != "系统 / 小程序设置" || row.Feature != "设置分享图片小程序入口" {
		t.Fatalf("menu/feature = %q/%q", row.Menu, row.Feature)
	}
	if row.EntityType != "系统设置" || row.Action != "修改" {
		t.Fatalf("entity/action = %q/%q", row.EntityType, row.Action)
	}
	if row.Field == nil || *row.Field != "分享图片携带小程序入口" {
		t.Fatalf("field = %v", row.Field)
	}
	if row.Actor != "管理员甲（小程序员工）" {
		t.Fatalf("actor = %q", row.Actor)
	}
	if row.OldValue == nil || *row.OldValue != "开启" || row.NewValue == nil || *row.NewValue != "关闭" {
		t.Fatalf("old/new = %v/%v", row.OldValue, row.NewValue)
	}
	if !strings.Contains(row.Summary, "管理员甲（小程序员工）") || !strings.Contains(row.Summary, "开启 -> 关闭") {
		t.Fatalf("summary = %q", row.Summary)
	}
}

func TestDecorateAuditLogRowMakesMiniappShareScopeReadable(t *testing.T) {
	field := "miniapp.share.scope"
	oldValue := "employee"
	newValue := "all"
	row := AuditLogRow{
		Actor:      "mini-employee:17:管理员甲",
		EntityType: "ui_setting",
		Action:     "update",
		Field:      &field,
		OldValue:   &oldValue,
		NewValue:   &newValue,
	}

	decorateAuditLogRow(&row, nil, nil)

	if row.Menu != "系统 / 小程序设置" || row.Feature != "设置小程序分享范围" {
		t.Fatalf("menu/feature = %q/%q", row.Menu, row.Feature)
	}
	if row.Field == nil || *row.Field != "小程序分享范围" {
		t.Fatalf("field = %v", row.Field)
	}
	if row.OldValue == nil || *row.OldValue != "员工可以分享" || row.NewValue == nil || *row.NewValue != "所有人可以分享" {
		t.Fatalf("old/new = %v/%v", row.OldValue, row.NewValue)
	}
}

func TestAuditSearchTermsIncludeReadableMiniappSettingAliases(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want string
	}{
		{q: "系统设置", want: "ui_setting"},
		{q: "小程序设置", want: keyMiniappShareImageNeedShowEntrance},
		{q: "分享图片携带小程序入口", want: keyMiniappShareImageNeedShowEntrance},
		{q: "小程序分享范围", want: keyMiniappShareScope},
	} {
		t.Run(tc.q, func(t *testing.T) {
			terms := auditSearchTerms(tc.q)
			if !containsAuditSearchTerm(terms, tc.want) {
				t.Fatalf("terms=%v, want alias %q", terms, tc.want)
			}
		})
	}
}

func containsAuditSearchTerm(terms []string, want string) bool {
	for _, term := range terms {
		if term == want {
			return true
		}
	}
	return false
}

func TestDecorateAuditLogRowMakesProductionPlanDraftCancelReadable(t *testing.T) {
	field := "status"
	oldValue := "draft"
	newValue := "cancelled"
	meta := `{"plan_no":"PP-0000000041","item_count":1,"note":"订单调整"}`
	row := AuditLogRow{
		Actor:      "计划员",
		EntityType: "production_plan",
		EntityID:   int64Ptr(41),
		Action:     "cancel",
		Field:      &field,
		OldValue:   &oldValue,
		NewValue:   &newValue,
		Meta:       &meta,
	}

	decorateAuditLogRow(&row, nil, nil)

	if row.Menu != "生产管理 / 生产流程 / 生产计划" {
		t.Fatalf("Menu = %q", row.Menu)
	}
	if row.Feature != "撤销生产计划草稿" {
		t.Fatalf("Feature = %q", row.Feature)
	}
	if row.EntityType != "生产计划" || row.Action != "取消" {
		t.Fatalf("EntityType/Action = %q/%q", row.EntityType, row.Action)
	}
	if !strings.Contains(row.Summary, "PP-0000000041") {
		t.Fatalf("Summary = %q, want readable production plan number", row.Summary)
	}
}

func TestDecorateAuditLogRowIdentifiesOperationMenuAndFeature(t *testing.T) {
	field := "POST /app/api/materials/22"
	status := "200"
	meta := `{"route":"/api/materials/:id","method":"POST","path":"/app/api/materials/22"}`
	row := AuditLogRow{
		Actor:      "order",
		EntityType: "operation",
		Action:     "request",
		Field:      &field,
		NewValue:   &status,
		Meta:       &meta,
	}

	decorateAuditLogRow(&row, nil, nil)

	if row.Menu != "库存管理 / 物料档案" {
		t.Fatalf("Menu = %q", row.Menu)
	}
	if row.Feature != "保存物料行内编辑" {
		t.Fatalf("Feature = %q", row.Feature)
	}
	if row.Summary != "order 在物料档案保存物料行内编辑，请求成功" {
		t.Fatalf("Summary = %q", row.Summary)
	}
}

func TestDecorateAuditLogRowScannedEntitiesUseReadableLabels(t *testing.T) {
	tests := []struct {
		name        string
		entityType  string
		action      string
		field       string
		meta        string
		wantMenu    string
		wantFeature string
		wantEntity  string
		wantAction  string
		wantField   string
		wantTarget  string
	}{
		{
			name:        "company profile",
			entityType:  "company_profile",
			action:      "update",
			field:       "company_name",
			meta:        `{"company_name":"昆山月麓咖啡有限公司"}`,
			wantMenu:    "设置 / 公司设置",
			wantFeature: "保存公司设置",
			wantEntity:  "公司信息",
			wantAction:  "修改",
			wantField:   "公司名称",
			wantTarget:  "公司信息 昆山月麓咖啡有限公司",
		},
		{
			name:        "material receipt",
			entityType:  "material_receipt",
			action:      "submit",
			field:       "qty_g",
			meta:        `{"batch_code":"MR20260502001","material_id":22}`,
			wantMenu:    "库存管理 / 采购入库",
			wantFeature: "提交原料入库",
			wantEntity:  "原料入库单",
			wantAction:  "提交",
			wantField:   "数量(g)",
			wantTarget:  "原料入库单 MR20260502001",
		},
		{
			name:        "cost parameter",
			entityType:  "cost_parameter",
			action:      "update",
			field:       "roast_yield_rate",
			meta:        `{"label":"烘焙得率"}`,
			wantMenu:    "商品 / 商品价格管理 / 成本参数设置",
			wantFeature: "保存成本参数",
			wantEntity:  "成本参数",
			wantAction:  "修改",
			wantField:   "烘焙得率",
			wantTarget:  "成本参数 烘焙得率",
		},
		{
			name:        "bean list publication",
			entityType:  "bean_list_publication",
			action:      "save_draft",
			field:       "status",
			meta:        `{"list_type":"espresso","version_no":3}`,
			wantMenu:    "商品与配方 / 产品设置",
			wantFeature: "保存豆单草稿",
			wantEntity:  "豆单发布",
			wantAction:  "保存草稿",
			wantField:   "状态",
			wantTarget:  "豆单发布 espresso v3",
		},
		{
			name:        "sales order document",
			entityType:  "sales_order_document",
			action:      "create",
			field:       "version_no",
			meta:        `{"order_no":"SO-001","version_no":2}`,
			wantMenu:    "订单销售 / 销售单",
			wantFeature: "生成销售单PDF",
			wantEntity:  "销售单文件",
			wantAction:  "新增",
			wantField:   "版本号",
			wantTarget:  "销售单文件 SO-001 v2",
		},
		{
			name:        "combined sales order document",
			entityType:  "combined_sales_order_document",
			action:      "create",
			field:       "version_no",
			meta:        `{"order_nos":"SO-001, SO-002","version_no":1}`,
			wantMenu:    "订单销售 / 销售单",
			wantFeature: "生成组合销售单PDF",
			wantEntity:  "组合销售单文件",
			wantAction:  "新增",
			wantField:   "版本号",
			wantTarget:  "组合销售单文件 SO-001, SO-002 v1",
		},
		{
			name:        "combined delivery note document",
			entityType:  "combined_delivery_note_document",
			action:      "create",
			field:       "version_no",
			meta:        `{"order_nos":"SO-001, SO-002","version_no":1}`,
			wantMenu:    "订单销售 / 出库单",
			wantFeature: "生成组合出库单PDF",
			wantEntity:  "组合出库单文件",
			wantAction:  "新增",
			wantField:   "版本号",
			wantTarget:  "组合出库单文件 SO-001, SO-002 v1",
		},
		{
			name:        "product category",
			entityType:  "product_category",
			action:      "move",
			field:       "parent_position",
			meta:        `{"parent_id":5,"position":2}`,
			wantMenu:    "商品与配方 / 产品设置",
			wantFeature: "调整产品分类",
			wantEntity:  "产品分类",
			wantAction:  "移动",
			wantField:   "分类位置",
			wantTarget:  "产品分类 8",
		},
		{
			name:        "process template",
			entityType:  "process_template",
			action:      "create",
			field:       "template",
			meta:        `{"status":"draft","product_id":433,"operation_count":1}`,
			wantMenu:    "生产管理 / 工艺模板",
			wantFeature: "维护工艺模板",
			wantEntity:  "工艺模板",
			wantAction:  "新增",
			wantField:   "模板",
			wantTarget:  "工艺模板 new",
		},
		{
			name:        "industry field template",
			entityType:  "industry_field_template",
			action:      "create",
			field:       "template",
			meta:        `{"status":"active","industry_key":"apparel","field_count":1}`,
			wantMenu:    "设置 / 行业设置",
			wantFeature: "维护行业字段模板",
			wantEntity:  "行业字段模板",
			wantAction:  "新增",
			wantField:   "模板",
			wantTarget:  "行业字段模板 new",
		},
		{
			name:        "product industry field templates",
			entityType:  "product_production_config",
			action:      "save_product_production_config",
			field:       "industry_field_template_ids",
			meta:        `{"product_id":91,"industry_field_template_ids":[3002,3001]}`,
			wantMenu:    "商品与配方 / 产品设置",
			wantFeature: "维护商品行业字段",
			wantEntity:  "商品行业字段配置",
			wantAction:  "保存",
			wantField:   "行业字段模板",
			wantTarget:  "商品行业字段配置 91",
		},
		{
			name:        "business group usages",
			entityType:  "business_group",
			action:      "save_business_group",
			field:       "usages",
			meta:        `{"usage_keys":["product_catalog","material_catalog"]}`,
			wantMenu:    "设置 / 分组模板",
			wantFeature: "维护分组模板",
			wantEntity:  "分组模板",
			wantAction:  "保存",
			wantField:   "功能引用",
			wantTarget:  "分组模板 8",
		},
		{
			name:        "product business group assignment",
			entityType:  "business_group_assignment",
			action:      "save_business_group_assignment",
			field:       "group_item_id",
			meta:        `{"usage_key":"product_catalog","object_key":"product","object_id":91}`,
			wantMenu:    "商品与配方 / 产品设置",
			wantFeature: "维护商品分类",
			wantEntity:  "业务分类",
			wantAction:  "保存",
			wantField:   "分类",
			wantTarget:  "业务分类 91",
		},
		{
			name:       "customer material group source",
			entityType: "customer_material_classification", action: "save_material_classification_mode", field: "material_classification_mode",
			meta:     `{"customer_id":42,"customer_name":"甲","mode":"default"}`,
			wantMenu: "库存管理 / 物料档案", wantFeature: "维护客户分组", wantEntity: "客户物料分组",
			wantAction: "保存分组来源", wantField: "分组来源", wantTarget: "客户物料分组 甲",
		},
		{
			name:        "product catalog group template selection",
			entityType:  "business_group_feature_selection",
			action:      "save_business_group_feature_selection",
			field:       "group_template_ids",
			meta:        `{"feature_key":"product_catalog","group_template_ids":[72,71]}`,
			wantMenu:    "商品与配方 / 商品档案",
			wantFeature: "保存分组模板选择",
			wantEntity:  "功能分组模板选择",
			wantAction:  "保存分组模板选择",
			wantField:   "分组模板",
			wantTarget:  "功能分组模板选择 商品档案",
		},
		{
			name:        "wip reservation",
			entityType:  "wip_reservation",
			action:      "release",
			field:       "work_order_no",
			meta:        `{"work_order_no":"WO-20260502","released_g":1200}`,
			wantMenu:    "生产管理 / 生产中",
			wantFeature: "释放WIP占用",
			wantEntity:  "WIP占用",
			wantAction:  "释放",
			wantField:   "生产工单号",
			wantTarget:  "WIP占用 WO-20260502",
		},
		{
			name:        "stock adjustment material cost",
			entityType:  "stock_adjustment",
			action:      "submit",
			field:       "unit_cost",
			meta:        `{"adjustment_type":"material_cost","batch_code":"MB-0000000007","material_batch_id":7,"value_change":615}`,
			wantMenu:    "库存管理 / 库存作业",
			wantFeature: "提交库存调整",
			wantEntity:  "库存调整单",
			wantAction:  "提交",
			wantField:   "批次成本/kg",
			wantTarget:  "库存调整单 MB-0000000007",
		},
		{
			name:        "stock entry submit",
			entityType:  "stock_entry",
			action:      "submit",
			field:       "status",
			meta:        `{"entry_no":"SE-0000000031","purpose":"material_transfer_for_manufacture","work_order_id":88}`,
			wantMenu:    "库存管理 / 库存作业 / 库存单据",
			wantFeature: "提交库存单据",
			wantEntity:  "库存单据",
			wantAction:  "提交",
			wantField:   "状态",
			wantTarget:  "库存单据 SE-0000000031",
		},
		{
			name:        "auth account",
			entityType:  "auth_account",
			action:      "reset_password",
			field:       "",
			meta:        `{"employee_id":17}`,
			wantMenu:    "系统 / 员工维护",
			wantFeature: "重置员工密码",
			wantEntity:  "员工账号",
			wantAction:  "重置密码",
			wantTarget:  "员工账号 17",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			row := AuditLogRow{
				Actor:      "order",
				EntityType: tc.entityType,
				EntityID:   int64Ptr(8),
				Action:     tc.action,
				Meta:       strPtr(tc.meta),
				OldValue:   strPtr("old"),
				NewValue:   strPtr("new"),
			}
			if strings.TrimSpace(tc.field) != "" {
				row.Field = strPtr(tc.field)
			}

			decorateAuditLogRow(&row, nil, nil)

			if row.Menu != tc.wantMenu {
				t.Fatalf("Menu = %q, want %q", row.Menu, tc.wantMenu)
			}
			if row.Feature != tc.wantFeature {
				t.Fatalf("Feature = %q, want %q", row.Feature, tc.wantFeature)
			}
			if row.EntityType != tc.wantEntity {
				t.Fatalf("EntityType = %q, want %q", row.EntityType, tc.wantEntity)
			}
			if row.Action != tc.wantAction {
				t.Fatalf("Action = %q, want %q", row.Action, tc.wantAction)
			}
			if row.Field != nil && *row.Field != tc.wantField {
				t.Fatalf("Field = %q, want %q", *row.Field, tc.wantField)
			}
			if !strings.Contains(row.Summary, tc.wantTarget) {
				t.Fatalf("Summary = %q, want target %q", row.Summary, tc.wantTarget)
			}
			if row.EntityLabel == nil || *row.EntityLabel != tc.wantTarget {
				t.Fatalf("EntityLabel = %v, want %q", row.EntityLabel, tc.wantTarget)
			}
		})
	}
}

func TestDecorateAuditLogRowScannedOperationRoutesUseCurrentMenuIA(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		route       string
		path        string
		wantMenu    string
		wantFeature string
	}{
		{"cost settings", "POST", "/api/costing/settings/:key", "/api/costing/settings/roast_yield_rate", "商品 / 商品价格管理 / 成本参数设置", "保存成本参数"},
		{"stock material transfer", "POST", "/api/stock/material-transfers", "/api/stock/material-transfers", "库存管理 / 库存作业", "提交原料转仓"},
		{"finished inventory", "POST", "/api/products/inventory/adjust", "/api/products/inventory/adjust", "库存管理 / 仓库库存", "调整成品库存"},
		{"production quality", "POST", "/api/produce/quality-inspections", "/api/produce/quality-inspections", "生产管理 / 生产流程 / 生产质检", "保存质检记录"},
		{"production quality list", "GET", "/api/produce/quality-inspections", "/api/produce/quality-inspections", "生产管理 / 生产流程 / 生产质检", "查看质检记录"},
		{"company profile", "POST", "/api/company/profile", "/api/company/profile", "设置 / 公司设置", "保存公司设置"},
		{"company profile view", "GET", "/api/company/profile", "/api/company/profile", "设置 / 公司设置", "查看公司设置"},
		{"stock material transfer list", "GET", "/api/stock/material-transfers", "/api/stock/material-transfers", "库存管理 / 库存作业", "查看原料转仓"},
		{"reset employee password", "POST", "/api/auth/password/reset", "/api/auth/password/reset", "系统 / 员工维护", "重置员工密码"},
		{"sales order settings", "POST", "/api/settings/sales-order/seal-position", "/api/settings/sales-order/seal-position", "设置 / 销售单设置", "保存公章位置"},
		{"sales order payment layout", "POST", "/api/settings/sales-order/payment-layout", "/api/settings/sales-order/payment-layout", "设置 / 销售单设置", "保存收款版式"},
		{"sales order shared seal select", "POST", "/api/settings/sales-order/seal/select", "/api/settings/sales-order/seal/select", "设置 / 公司设置 / 公章设置", "选择共享公章"},
		{"sales order settings view", "GET", "/api/settings/sales-order", "/api/settings/sales-order", "设置 / 销售单设置", "查看销售单设置"},
		{"product category move", "POST", "/api/product-settings/products/:id/category", "/api/product-settings/products/15/category", "商品与配方 / 产品设置", "调整产品分类"},
		{"process template save", "POST", "/api/process-templates", "/api/process-templates", "生产管理 / 工艺模板", "保存工艺模板"},
		{"process template publish", "POST", "/api/process-templates/:id/publish", "/api/process-templates/1/publish", "生产管理 / 工艺模板", "发布工艺模板"},
		{"industry field template save", "POST", "/api/industry-field-templates", "/api/industry-field-templates", "设置 / 行业设置", "保存行业字段模板"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			field := tc.method + " " + tc.path
			meta := `{"route":"` + tc.route + `","method":"` + tc.method + `","path":"` + tc.path + `"}`
			row := AuditLogRow{
				Actor:      "order",
				EntityType: "operation",
				Action:     "request",
				Field:      &field,
				NewValue:   strPtr("200"),
				Meta:       &meta,
			}

			decorateAuditLogRow(&row, nil, nil)

			if row.Menu != tc.wantMenu {
				t.Fatalf("Menu = %q, want %q", row.Menu, tc.wantMenu)
			}
			if row.Feature != tc.wantFeature {
				t.Fatalf("Feature = %q, want %q", row.Feature, tc.wantFeature)
			}
			if strings.Contains(row.Summary, "未分类") || strings.Contains(row.Summary, "访问系统页面") {
				t.Fatalf("Summary should not use fallback wording: %q", row.Summary)
			}
		})
	}
}

func TestSemiFinishedWIPTransferAuditReadable(t *testing.T) {
	row := AuditLogRow{Actor: "现场人员", EntityType: "production_plan", EntityID: int64Ptr(26), Action: "transfer_semi_finished_to_wip"}
	decorateAuditLogRow(&row, nil, nil)
	if row.Action != "转入 WIP 仓" || row.Feature != "半成品转入 WIP 仓" || !strings.Contains(row.Summary, "已选半成品转入 WIP 仓") {
		t.Fatalf("unexpected audit row: %+v", row)
	}
}

func TestCustomerDelegationAuditSearchAndSummary(t *testing.T) {
	for action, label := range map[string]string{"enter": "进入", "exit": "退出"} {
		r := AuditLogRow{Actor: "employee:15", EntityType: "customer_delegation", EntityID: int64Ptr(74), Action: action, Field: strPtr("customer_id"), Meta: strPtr(`{"employee_id":15,"customer_id":74,"employee_name":"销售甲","customer_name":"客户乙"}`)}
		decorateAuditLogRow(&r, nil, nil)
		if r.EntityType != "代客操作" || r.Action != label || *r.Field != "客户编号" || !strings.Contains(r.Summary, "销售甲") || !strings.Contains(r.Summary, "客户乙") || !strings.Contains(r.Summary, label) || !strings.Contains(r.Actor, "15") {
			t.Fatalf("delegation: %+v", r)
		}
	}
	if !strings.Contains(strings.Join(auditSearchTerms("代客操作"), " "), "customer_delegation") {
		t.Fatal("cannot find delegation by its Chinese label")
	}
}
