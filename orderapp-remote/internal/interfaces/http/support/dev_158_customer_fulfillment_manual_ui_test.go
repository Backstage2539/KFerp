package support

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomerFulfillmentManualVisibleInVueShell(t *testing.T) {
	app := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "App.vue")))
	menu := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "lib", "menu-ia.js")))
	account := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "views", "CustomerFulfillmentView.vue")))
	orderEntry := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "views", "OrderEntryView.vue")))
	portalView := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "views", "CustomerProcessingPortalView.vue")))
	directShipForm := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "components", "CustomerDirectShipForm.vue")))
	fulfillmentAPI := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "api", "customer-fulfillment.js")))
	manual := string(readOrderAppFileForTest(t, filepath.Join("docs", "OP_MANUAL_CUSTOMER_FULFILLMENT.md")))

	if !strings.Contains(app, "import OperationManualView from './views/OperationManualView.vue'") &&
		!strings.Contains(app, "const OperationManualView = lazyView(() => import('./views/OperationManualView.vue'))") {
		t.Fatal("App.vue missing OperationManualView import")
	}
	if !strings.Contains(app, "customerFulfillmentManual: OperationManualView") {
		t.Fatal("App.vue missing customer fulfillment manual wiring")
	}
	for _, want := range []string{
		"customerFulfillmentManual",
		"客户履约手册",
	} {
		if !strings.Contains(menu, want) {
			t.Fatalf("menu-ia.js missing %q", want)
		}
	}
	for _, want := range []string{
		"openManual",
		"使用手册",
		"kferp:navigate-view",
		"customerFulfillmentManual",
		"activeTab === 'workOrders' && showWorkOrders",
		"dispatchOptions",
		"dispatchMode",
		"parseRecipientText",
		"ProcessingTypeOrderForm",
		"CustomerDirectShipForm",
		"activeTab === 'dispatch' && activeAction === 'directShip'",
		"历史收件信息",
		"解析收件信息",
		"canCreateProcessing",
		"submitCustomerFulfillmentDirectShipOrder",
	} {
		if !strings.Contains(account, want) && !strings.Contains(orderEntry, want) && !strings.Contains(portalView, want) && !strings.Contains(directShipForm, want) && !strings.Contains(fulfillmentAPI, want) {
			t.Fatalf("CustomerFulfillmentView.vue missing manual entry %q", want)
		}
	}
	stock := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "views", "StockEntriesView.vue")))
	for _, action := range []string{"客户来料入库", "调整库存"} {
		if strings.Contains(account, action) || !strings.Contains(stock, action) || !strings.Contains(manual, action) {
			t.Errorf("%s must be documented and available in factory stock entries only", action)
		}
	}
	form := string(readOrderAppFileForTest(t, filepath.Join("frontend-vue-shell", "src", "components", "ProcessingTypeOrderForm.vue")))
	for _, want := range []string{"新建加工订单", "选择加工类型", "确认下单", "我的原料", "work_order_type_id", "type_version_id", "stock_source", "/processing-requests/preview", "idempotency_key"} {
		if !strings.Contains(form, want) {
			t.Errorf("new processing order form missing %q", want)
		}
	}
	for _, want := range []string{
		"操作手册：客户履约全流程",
		"工作台模式手册、客户门户手册、客户履约手册",
		"合并后的阅读地图",
		"解析导入",
		"应用最新批次",
		"代发清单",
		"月结",
		"常见问题",
	} {
		if !strings.Contains(manual, want) {
			t.Fatalf("OP_MANUAL_CUSTOMER_FULFILLMENT.md missing %q", want)
		}
	}
}

func TestCustomerFulfillmentManualPermissionAndRequirementSeeds(t *testing.T) {
	authz := string(readOrderAppFileForTest(t, filepath.Join("internal", "infrastructure", "postgres", "authz", "schema.go")))
	if !strings.Contains(authz, `"customerFulfillmentManual"`) || !strings.Contains(authz, `"stock.read"`) {
		t.Fatal("customer fulfillment manual should be visible to stock readers")
	}
	req := string(readOrderAppFileForTest(t, filepath.Join("internal", "interfaces", "http", "support", "req_store.go")))
	for _, want := range []string{"PR-158", "DEV-158-01", "UT-158-01", "API-158-01", "REV-158-01", "客户履约手册"} {
		if !strings.Contains(req, want) {
			t.Fatalf("req_store.go missing %q", want)
		}
	}
}

func TestCustomerFulfillmentManualUsesConsolidatedOperationManual(t *testing.T) {
	path := filepath.Join("docs", "OP_MANUAL_CUSTOMER_FULFILLMENT.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	for _, want := range []string{"操作手册：客户履约全流程", "合并后的阅读地图", "角色权限图", "三类 Excel", "结果校验"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("%s missing %q", path, want)
		}
	}
}
