package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	customerfulfillmentapp "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"

	"github.com/labstack/echo/v4"
)

type miniCustomerFulfillmentFake struct {
	pendingInbound    []customerfulfillmentapp.CustomerPendingInbound
	assetRows         []customerfulfillmentapp.CustomerAssetInventory
	scopeCustomerID   int64
	calls             int
	catalogQuery      customerfulfillmentapp.MiniDirectShipCatalogQuery
	previewCmd        customerfulfillmentapp.MiniDirectShipCommand
	submitCmd         customerfulfillmentapp.MiniDirectShipCommand
	submitErr         error
	listQuery         customerfulfillmentapp.MiniDirectShipListQuery
	listResult        customerfulfillmentapp.MiniDirectShipListResult
	listErr           error
	detailCustomerID  int64
	detailRequestID   int64
	cancelCustomerID  int64
	cancelRequestID   int64
	cancelActor       string
	inventoryQuery    customerfulfillmentapp.CustomerInventoryListQuery
	inventoryResult   customerfulfillmentapp.CustomerInventoryListResult
	batchCustomerID   int64
	batchProductID    int64
	batchBomSpecID    int64
	batchBomVariantID int64
	batchSpecG        int64
	batchVirtualOnly  bool
	accountQuery      customerfulfillmentapp.AccountQuery
	confirmCmd        customerfulfillmentapp.ConfirmCustomerStatementCommand
	disputeCmd        customerfulfillmentapp.CreateCustomerStatementDisputeCommand
	replyCmd          customerfulfillmentapp.ReplyCustomerStatementDisputeCommand
	pricePreviewQuery customerfulfillmentapp.MiniOrderPriceTablePreviewQuery
	shippingTemplates []customerfulfillmentapp.ShippingFeeTemplate
	templateCalls     int
}

func (f *miniCustomerFulfillmentFake) ListShippingFeeTemplates(context.Context) ([]customerfulfillmentapp.ShippingFeeTemplate, error) {
	f.templateCalls++
	return f.shippingTemplates, nil
}

func (f *miniCustomerFulfillmentFake) MiniOrderPriceTablePreview(_ context.Context, query customerfulfillmentapp.MiniOrderPriceTablePreviewQuery) (customerfulfillmentapp.MiniOrderPriceTablePreview, error) {
	f.calls++
	f.pricePreviewQuery = query
	return customerfulfillmentapp.MiniOrderPriceTablePreview{
		CurrentCustomerID: query.CustomerID,
		UsageCode:         query.UsageCode,
		PriceTables:       []customerfulfillmentapp.MiniDirectShipPriceTable{{ID: 31, TableName: "客户价格表", VersionNo: "V3"}},
		Rows:              []customerfulfillmentapp.MiniOrderPriceTablePreviewRow{{PublicationID: 31, ProductName: "小菠萝", SpecName: "227g 袋装", MinQty: 2, UnitPrice: 31}},
	}, nil
}

func (f *miniCustomerFulfillmentFake) MiniProductOrderCatalog(_ context.Context, query customerfulfillmentapp.MiniDirectShipCatalogQuery) (customerfulfillmentapp.MiniDirectShipCatalog, error) {
	f.calls++
	f.catalogQuery = query
	return customerfulfillmentapp.MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, ProductFamilies: []map[string]any{}}, nil
}

func (f *miniCustomerFulfillmentFake) PreviewMiniProductOrder(_ context.Context, cmd customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipPreview, error) {
	f.calls++
	f.previewCmd = cmd
	return customerfulfillmentapp.MiniDirectShipPreview{CanSubmit: true, PriceQuoteToken: "product-quote"}, nil
}

func (f *miniCustomerFulfillmentFake) SubmitMiniProductOrder(_ context.Context, cmd customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipRequest, error) {
	f.calls++
	f.submitCmd = cmd
	return customerfulfillmentapp.MiniDirectShipRequest{ID: 72, RequestNo: "PO-72", Status: "submitted", Items: cmd.Items}, f.submitErr
}

func (f *miniCustomerFulfillmentFake) MiniDirectShipCatalog(_ context.Context, query customerfulfillmentapp.MiniDirectShipCatalogQuery) (customerfulfillmentapp.MiniDirectShipCatalog, error) {
	f.calls++
	f.catalogQuery = query
	return customerfulfillmentapp.MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, ProductFamilies: []map[string]any{}}, nil
}

func (f *miniCustomerFulfillmentFake) PreviewMiniDirectShip(_ context.Context, cmd customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipPreview, error) {
	f.calls++
	f.previewCmd = cmd
	return customerfulfillmentapp.MiniDirectShipPreview{CanSubmit: true, Warehouses: []customerfulfillmentapp.MiniDirectShipPreviewWarehouse{}}, nil
}

func (f *miniCustomerFulfillmentFake) SubmitMiniDirectShip(_ context.Context, cmd customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipRequest, error) {
	f.calls++
	f.submitCmd = cmd
	if f.submitErr != nil {
		return customerfulfillmentapp.MiniDirectShipRequest{}, f.submitErr
	}
	return customerfulfillmentapp.MiniDirectShipRequest{ID: 71, RequestNo: "DSR-71", Status: "reserved", Items: cmd.Items}, nil
}

func (f *miniCustomerFulfillmentFake) ListMiniDirectShipRequests(_ context.Context, query customerfulfillmentapp.MiniDirectShipListQuery) (customerfulfillmentapp.MiniDirectShipListResult, error) {
	f.calls++
	f.listQuery = query
	if f.listErr != nil {
		return customerfulfillmentapp.MiniDirectShipListResult{}, f.listErr
	}
	if f.listResult.Rows != nil {
		return f.listResult, nil
	}
	return customerfulfillmentapp.MiniDirectShipListResult{
		Rows:  []customerfulfillmentapp.MiniDirectShipRequest{{ID: 71, RequestNo: "DSR-71", Status: "reserved"}},
		Total: 1, Page: query.Page, Limit: query.Limit, TotalPages: 1,
	}, nil
}

func (f *miniCustomerFulfillmentFake) GetMiniDirectShipRequest(_ context.Context, customerID, requestID int64) (customerfulfillmentapp.MiniDirectShipRequest, error) {
	f.calls++
	f.detailCustomerID, f.detailRequestID = customerID, requestID
	return customerfulfillmentapp.MiniDirectShipRequest{ID: requestID, RequestNo: "DSR-71"}, nil
}

func (f *miniCustomerFulfillmentFake) CancelMiniDirectShipRequest(_ context.Context, customerID, requestID int64, actor string) (customerfulfillmentapp.MiniDirectShipRequest, error) {
	f.calls++
	f.cancelCustomerID, f.cancelRequestID, f.cancelActor = customerID, requestID, actor
	return customerfulfillmentapp.MiniDirectShipRequest{ID: requestID, Status: "cancelled"}, nil
}

func (f *miniCustomerFulfillmentFake) ListCustomerCentralInventory(_ context.Context, query customerfulfillmentapp.CustomerInventoryListQuery) (customerfulfillmentapp.CustomerInventoryListResult, error) {
	f.calls++
	f.inventoryQuery = query
	if f.inventoryResult.Rows != nil {
		return f.inventoryResult, nil
	}
	return customerfulfillmentapp.CustomerInventoryListResult{
		Rows:       []customerfulfillmentapp.CustomerInventorySummary{{ProductID: 911, SpecG: 1000, AvailableQty: 3}},
		Total:      1,
		Page:       1,
		Limit:      1,
		TotalPages: 1,
	}, nil
}

func (f *miniCustomerFulfillmentFake) ListCustomerCentralInventoryBatches(_ context.Context, query customerfulfillmentapp.CustomerInventoryBatchQuery) ([]customerfulfillmentapp.CustomerInventoryBatch, error) {
	f.calls++
	f.batchCustomerID, f.batchProductID = query.CustomerID, query.ProductID
	f.batchBomSpecID, f.batchBomVariantID, f.batchSpecG = query.BomSpecID, query.BomVariantID, query.SpecG
	f.batchVirtualOnly = query.BoundVirtualOnly
	return []customerfulfillmentapp.CustomerInventoryBatch{{BatchID: 9, ProductID: query.ProductID, BomSpecID: query.BomSpecID, BomVariantID: query.BomVariantID, SpecG: query.SpecG}}, nil
}

func (f *miniCustomerFulfillmentFake) CustomerAssetInventoryScope(_ context.Context, id int64) (customerfulfillmentapp.CustomerInventoryScope, error) {
	f.scopeCustomerID = id
	return customerfulfillmentapp.CustomerInventoryScope{InventoryTypes: []string{"finished_product"}, Warehouses: []customerfulfillmentapp.CustomerInventoryWarehouse{{WarehouseCode: "bound_9", WarehouseName: "客户成品仓", Kind: "finished"}}}, nil
}
func (f *miniCustomerFulfillmentFake) ListCustomerPendingInbound(ctx context.Context, id int64) ([]customerfulfillmentapp.CustomerPendingInbound, error) {
	return f.pendingInbound, nil
}

func (f *miniCustomerFulfillmentFake) ListCustomerAssetInventory(_ context.Context, query customerfulfillmentapp.CustomerAssetInventoryQuery) ([]customerfulfillmentapp.CustomerAssetInventory, error) {
	f.calls++
	if f.assetRows != nil {
		return f.assetRows, nil
	}
	return []customerfulfillmentapp.CustomerAssetInventory{{InventoryType: "green_bean", ItemID: 31, ItemName: "客户生豆", Unit: "kg", AvailableQty: 12.5}}, nil
}

func (f *miniCustomerFulfillmentFake) ListCustomerAssetInventoryLedger(_ context.Context, query customerfulfillmentapp.CustomerAssetInventoryLedgerQuery) ([]customerfulfillmentapp.CustomerAssetInventoryLedgerEntry, error) {
	f.calls++
	return []customerfulfillmentapp.CustomerAssetInventoryLedgerEntry{{ID: 41, QuantityDelta: 2.5, Unit: "kg"}}, nil
}

func (f *miniCustomerFulfillmentFake) CustomerAccount(_ context.Context, query customerfulfillmentapp.AccountQuery) (customerfulfillmentapp.AccountData, error) {
	f.calls++
	f.accountQuery = query
	return customerfulfillmentapp.AccountData{CustomerName: "测试客户", DateFrom: query.DateFrom, DateTo: query.DateTo}, nil
}

func (f *miniCustomerFulfillmentFake) ConfirmCustomerStatement(_ context.Context, cmd customerfulfillmentapp.ConfirmCustomerStatementCommand) (customerfulfillmentapp.AccountSettlement, error) {
	f.calls++
	f.confirmCmd = cmd
	return customerfulfillmentapp.AccountSettlement{ID: cmd.SettlementID, StatementRevision: cmd.StatementRevision, ReconciliationStatus: "confirmed"}, nil
}

func (f *miniCustomerFulfillmentFake) CreateCustomerStatementDispute(_ context.Context, cmd customerfulfillmentapp.CreateCustomerStatementDisputeCommand) (customerfulfillmentapp.AccountStatementDispute, error) {
	f.calls++
	f.disputeCmd = cmd
	return customerfulfillmentapp.AccountStatementDispute{ID: 81, SettlementID: cmd.SettlementID, FeeItemID: cmd.FeeItemID, StatementRevision: cmd.StatementRevision, Reason: cmd.Reason, Status: "open"}, nil
}

func (f *miniCustomerFulfillmentFake) ReplyCustomerStatementDispute(_ context.Context, cmd customerfulfillmentapp.ReplyCustomerStatementDisputeCommand) (customerfulfillmentapp.AccountStatementDispute, error) {
	f.calls++
	f.replyCmd = cmd
	return customerfulfillmentapp.AccountStatementDispute{ID: cmd.DisputeID, Reply: cmd.Reply, Status: cmd.Status}, nil
}

func TestMiniDirectShipSubmitBindsCurrentCustomerAndIdempotencyHeader(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, EmployeeID: 19, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityDirectShip, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/mini/direct-ship/requests", strings.NewReader(`{
			"recipient_name":"张三","recipient_phone":"13800138000","detail_address":"咖啡路 8 号",
			"order_date":"2026-09-15",
			"price_quote_token":"quote-1",
		"items":[{"product_id":911,"spec_g":1000,"qty":2}]
	}`))
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	req.Header.Set("Idempotency-Key", "mini-ds-unique")
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fulfillment.submitCmd.CustomerID != 9 || fulfillment.submitCmd.EmployeeID != 19 || fulfillment.submitCmd.MiniUserID != 17 {
		t.Fatalf("principal = %#v", fulfillment.submitCmd)
	}
	if fulfillment.submitCmd.IdempotencyKey != "mini-ds-unique" || fulfillment.submitCmd.Actor != "mini_employee:19" {
		t.Fatalf("idempotency/actor = %q/%q", fulfillment.submitCmd.IdempotencyKey, fulfillment.submitCmd.Actor)
	}
	if fulfillment.submitCmd.PriceQuoteToken != "quote-1" {
		t.Fatalf("price quote token = %q", fulfillment.submitCmd.PriceQuoteToken)
	}
	if fulfillment.submitCmd.OrderDate != "2026-09-15" {
		t.Fatalf("order date = %q", fulfillment.submitCmd.OrderDate)
	}
	var body customerfulfillmentapp.MiniDirectShipRequest
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.ID != 71 {
		t.Fatalf("body=%s err=%v", rec.Body.String(), err)
	}
}

func TestMiniProductOrderRoutesRequireProductOrderAndBindCurrentCustomer(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 21, CurrentCustomerID: 88,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProductOrder, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})

	for _, tc := range []struct {
		method string
		path   string
		body   string
		status int
	}{
		{method: http.MethodGet, path: "/api/mini/product-orders/catalog?customer_id=999", status: http.StatusOK},
		{method: http.MethodPost, path: "/api/mini/product-orders/preview", body: `{"recipient_name":"张三","recipient_phone":"13800138000","detail_address":"咖啡路","items":[{"product_id":7,"spec_g":227,"qty":1}]}`, status: http.StatusOK},
		{method: http.MethodPost, path: "/api/mini/product-orders", body: `{"recipient_name":"张三","recipient_phone":"13800138000","detail_address":"咖啡路","price_quote_token":"product-quote","items":[{"product_id":7,"spec_g":227,"qty":1}]}`, status: http.StatusCreated},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s %s status=%d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if fulfillment.catalogQuery.CustomerID != 88 || fulfillment.previewCmd.CustomerID != 88 || fulfillment.submitCmd.CustomerID != 88 {
		t.Fatalf("product-order customer scope catalog/preview/submit=%d/%d/%d", fulfillment.catalogQuery.CustomerID, fulfillment.previewCmd.CustomerID, fulfillment.submitCmd.CustomerID)
	}
	if fulfillment.submitCmd.MiniUserID != 21 {
		t.Fatalf("product-order principal=%+v", fulfillment.submitCmd)
	}
}

func TestMiniOrderPriceTablePreviewUsesLoginCustomerAndRequestedUsageCapability(t *testing.T) {
	for _, tc := range []struct {
		usage      string
		capability string
	}{
		{usage: "direct_ship", capability: customerportalapp.CapabilityDirectShip},
		{usage: "product_order", capability: customerportalapp.CapabilityProductOrder},
	} {
		fulfillment := &miniCustomerFulfillmentFake{}
		e := echo.New()
		RegisterRoutes(e, Dependencies{
			CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
				MiniUserID: 17, CurrentCustomerID: 9,
				Capabilities: []customerportalapp.Capability{{Code: tc.capability, Enabled: true}},
			}},
			CustomerFulfillment: fulfillment,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/mini/order-price-tables/preview?usage_code="+tc.usage+"&customer_id=999&publication_id=888", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("usage=%s status=%d body=%s", tc.usage, rec.Code, rec.Body.String())
		}
		if fulfillment.pricePreviewQuery.CustomerID != 9 || fulfillment.pricePreviewQuery.UsageCode != tc.usage {
			t.Fatalf("usage=%s query=%#v", tc.usage, fulfillment.pricePreviewQuery)
		}
	}
}

func TestMiniDirectShipSubmitMapsChangedPriceQuoteToConflict(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{submitErr: customerfulfillmentapp.ErrMiniDirectShipPriceChanged}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, EmployeeID: 19, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityDirectShip, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/mini/direct-ship/requests", strings.NewReader(`{
		"recipient_name":"张三","recipient_phone":"13800138000","detail_address":"咖啡路 8 号",
		"price_quote_token":"stale-quote",
		"items":[{"product_id":911,"spec_g":1000,"qty":2}]
	}`))
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	req.Header.Set("Idempotency-Key", "mini-ds-price-changed")
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), customerfulfillmentapp.ErrMiniDirectShipPriceChanged.Error()) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestMiniDirectShipSubmitForwardsCanonicalBOMSpecIdentity(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, EmployeeID: 19, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityDirectShip, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/mini/direct-ship/requests", strings.NewReader(`{
		"recipient_name":"张三","recipient_phone":"13800138000","detail_address":"咖啡路 8 号",
		"items":[{"product_id":911,"bom_spec_id":801,"bom_variant_id":901,"inventory_unit":"袋","qty":2}]
	}`))
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	req.Header.Set("Idempotency-Key", "mini-ds-bom-spec")
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(fulfillment.submitCmd.Items) != 1 {
		t.Fatalf("items=%#v", fulfillment.submitCmd.Items)
	}
	got := fulfillment.submitCmd.Items[0]
	if got.ProductID != 911 || got.BomSpecID != 801 || got.BomVariantID != 901 || got.SpecG != 0 || got.InventoryUnit != "袋" {
		t.Fatalf("canonical item=%#v", got)
	}
}

func TestMiniDirectShipListBindsFiltersPaginationAndCurrentCustomer(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{listResult: customerfulfillmentapp.MiniDirectShipListResult{
		Rows:  []customerfulfillmentapp.MiniDirectShipRequest{{ID: 71, RequestNo: "DSR-71", Status: "shipped"}},
		Total: 37, Page: 3, Limit: 10, TotalPages: 4, HasNext: true,
	}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityDirectShip, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/direct-ship/requests?customer_id=999&q=%E7%94%B2%E5%BA%97&shipped_from=2026-08-01&shipped_to=2026-08-07&page=3&limit=10", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fulfillment.listQuery.CustomerID != 9 {
		t.Fatalf("list customer=%d, want token-bound customer 9", fulfillment.listQuery.CustomerID)
	}
	if fulfillment.listQuery.Q != "甲店" || fulfillment.listQuery.ShippedFrom != "2026-08-01" || fulfillment.listQuery.ShippedTo != "2026-08-07" {
		t.Fatalf("list filters = %#v", fulfillment.listQuery)
	}
	if fulfillment.listQuery.Page != 3 || fulfillment.listQuery.Limit != 10 {
		t.Fatalf("list pagination = %#v", fulfillment.listQuery)
	}
	var body customerfulfillmentapp.MiniDirectShipListResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body=%s err=%v", rec.Body.String(), err)
	}
	if body.Total != 37 || body.TotalPages != 4 || body.Page != 3 || body.Limit != 10 || !body.HasNext || len(body.Rows) != 1 {
		t.Fatalf("list body = %#v", body)
	}
}

func TestMiniDirectShipListReturnsSpecificShipmentDateValidationMessages(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "invalid from", err: errors.New("shipped_from invalid"), want: "发货开始日期格式不正确，请使用 YYYY-MM-DD"},
		{name: "invalid to", err: errors.New("shipped_to invalid"), want: "发货结束日期格式不正确，请使用 YYYY-MM-DD"},
		{name: "reversed", err: errors.New("shipment date range invalid"), want: "发货开始日期不能晚于结束日期"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fulfillment := &miniCustomerFulfillmentFake{listErr: tc.err}
			e := echo.New()
			RegisterRoutes(e, Dependencies{
				CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
					MiniUserID: 17, CurrentCustomerID: 9,
					Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProcessing, Enabled: true}},
				}},
				CustomerFulfillment: fulfillment,
			})
			req := httptest.NewRequest(http.MethodGet, "/api/mini/direct-ship/requests", nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer token")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] != tc.want {
				t.Fatalf("body=%s err=%v want=%q", rec.Body.String(), err, tc.want)
			}
		})
	}
}

func TestMiniCustomerInventoryBindsTokenCustomerFiltersPaginationAndLegacyMode(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{inventoryResult: customerfulfillmentapp.CustomerInventoryListResult{
		Rows:       []customerfulfillmentapp.CustomerInventorySummary{{ProductID: 552, ProductName: "乌拉嘎 454g", SpecG: 454}},
		Total:      2,
		Page:       2,
		Limit:      1,
		TotalPages: 2,
	}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProcessing, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-inventory?customer_id=999&q=%E4%B9%8C%E6%8B%89%E5%98%8E&page=2&limit=1", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fulfillment.inventoryQuery.CustomerID != 9 || fulfillment.inventoryQuery.Q != "乌拉嘎" || fulfillment.inventoryQuery.Page != 2 || fulfillment.inventoryQuery.Limit != 1 || fulfillment.inventoryQuery.LegacyAll {
		t.Fatalf("inventory query = %#v", fulfillment.inventoryQuery)
	}
	if !fulfillment.inventoryQuery.BoundVirtualOnly {
		t.Fatal("mini inventory summary omitted authoritative virtual warehouse scope")
	}
	var body customerfulfillmentapp.CustomerInventoryListResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Total != 2 || body.TotalPages != 2 || body.Page != 2 || body.Limit != 1 || len(body.Rows) != 1 {
		t.Fatalf("body=%s err=%v", rec.Body.String(), err)
	}

	legacy := &miniCustomerFulfillmentFake{}
	e = echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProcessing, Enabled: true}},
		}},
		CustomerFulfillment: legacy,
	})
	req = httptest.NewRequest(http.MethodGet, "/api/mini/customer-inventory?customer_id=999", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || legacy.inventoryQuery.CustomerID != 9 || !legacy.inventoryQuery.LegacyAll {
		t.Fatalf("legacy status=%d query=%#v body=%s", rec.Code, legacy.inventoryQuery, rec.Body.String())
	}
}

func TestMiniCustomerInventoryBatchesPassesCanonicalBOMSpecIdentity(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProcessing, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-inventory/550/batches?bom_spec_id=91&bom_variant_id=191", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fulfillment.batchCustomerID != 9 || fulfillment.batchProductID != 550 || fulfillment.batchBomSpecID != 91 || fulfillment.batchBomVariantID != 191 || fulfillment.batchSpecG != 0 {
		t.Fatalf("canonical batch identity customer/product/spec/variant/spec_g = %d/%d/%d/%d/%d", fulfillment.batchCustomerID, fulfillment.batchProductID, fulfillment.batchBomSpecID, fulfillment.batchBomVariantID, fulfillment.batchSpecG)
	}
	if !fulfillment.batchVirtualOnly {
		t.Fatal("mini inventory detail omitted authoritative virtual warehouse scope")
	}
}

func TestMiniCustomerFulfillmentRoutesWithoutTokenStopBeforeFulfillment(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "catalog", method: http.MethodGet, path: "/api/mini/direct-ship/catalog"},
		{name: "price table preview", method: http.MethodGet, path: "/api/mini/order-price-tables/preview?usage_code=direct_ship"},
		{name: "preview", method: http.MethodPost, path: "/api/mini/direct-ship/preview", body: `{}`},
		{name: "submit", method: http.MethodPost, path: "/api/mini/direct-ship/requests", body: `{}`},
		{name: "list requests", method: http.MethodGet, path: "/api/mini/direct-ship/requests"},
		{name: "request detail", method: http.MethodGet, path: "/api/mini/direct-ship/requests/71"},
		{name: "cancel request", method: http.MethodPost, path: "/api/mini/direct-ship/requests/71/cancel", body: `{}`},
		{name: "inventory", method: http.MethodGet, path: "/api/mini/customer-inventory"},
		{name: "inventory batches", method: http.MethodGet, path: "/api/mini/customer-inventory/911/batches?spec_g=1000"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fulfillment := &miniCustomerFulfillmentFake{}
			e := echo.New()
			RegisterRoutes(e, Dependencies{
				CustomerPortal:      fakeService{},
				CustomerFulfillment: fulfillment,
			})
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("response must be one valid JSON document: body=%q err=%v", rec.Body.String(), err)
			}
			if body["error"] != "mini token required" {
				t.Fatalf("body=%v", body)
			}
			if fulfillment.calls != 0 {
				t.Fatalf("unauthenticated request reached fulfillment %d time(s)", fulfillment.calls)
			}
		})
	}
}

func TestMiniEmployeeFreightTemplateOptionsRequireWriteAndFilterInactive(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{shippingTemplates: []customerfulfillmentapp.ShippingFeeTemplate{
		{ID: 1, Name: "启用模板", Active: true},
		{ID: 2, Name: "停用模板", Active: false},
	}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: employeePortalService(), CustomerFulfillment: fulfillment})
	request := httptest.NewRequest(http.MethodGet, "/api/mini/employee/freight-templates", nil)
	request.Header.Set(echo.HeaderAuthorization, "Bearer token")
	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"id":1`) || strings.Contains(recorder.Body.String(), `"id":2`) || fulfillment.templateCalls != 1 {
		t.Fatalf("status=%d calls=%d body=%s", recorder.Code, fulfillment.templateCalls, recorder.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/mini/employee/freight-templates", nil)
	request.Header.Set(echo.HeaderAuthorization, "Bearer no-write")
	portal := fakeService{me: customerportalapp.CurrentContext{AccountType: "employee", EmployeeID: 7, Permissions: []string{"orders.read"}}}
	e = echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: portal, CustomerFulfillment: fulfillment})
	recorder = httptest.NewRecorder()
	e.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || fulfillment.templateCalls != 1 {
		t.Fatalf("read-only employee should be denied: status=%d calls=%d body=%s", recorder.Code, fulfillment.templateCalls, recorder.Body.String())
	}
}

func TestMiniDirectShipReadAllowsProcessingButWriteRequiresDirectShip(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProcessing, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	for _, path := range []string{"/api/mini/direct-ship/requests", "/api/mini/direct-ship/requests/71", "/api/mini/customer-inventory", "/api/mini/customer-inventory/911/batches?spec_g=1000"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}
	if fulfillment.listQuery.CustomerID != 9 || fulfillment.detailCustomerID != 9 || fulfillment.inventoryQuery.CustomerID != 9 || fulfillment.batchCustomerID != 9 {
		t.Fatalf("customer scopes = list:%d detail:%d inventory:%d batch:%d", fulfillment.listQuery.CustomerID, fulfillment.detailCustomerID, fulfillment.inventoryQuery.CustomerID, fulfillment.batchCustomerID)
	}
	callsBeforeDeniedPreview := fulfillment.calls
	req := httptest.NewRequest(http.MethodPost, "/api/mini/direct-ship/preview", strings.NewReader(`{}`))
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("processing-only preview status=%d body=%s", rec.Code, rec.Body.String())
	}
	var deniedBody map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &deniedBody); err != nil {
		t.Fatalf("denied response must be one valid JSON document: body=%q err=%v", rec.Body.String(), err)
	}
	if fulfillment.calls != callsBeforeDeniedPreview {
		t.Fatalf("capability-denied request reached fulfillment")
	}
}

func TestMiniClosedLoopRetiresLegacyMiniDirectShipWrites(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal:      fakeService{me: customerportalapp.CurrentContext{CurrentCustomerID: 9}},
		CustomerFulfillment: &miniCustomerFulfillmentFake{},
	})
	batchReq := httptest.NewRequest(http.MethodPost, "/api/mini/direct-ship/batches", strings.NewReader(`{"source_name":"old","total_rows":2}`))
	batchRec := httptest.NewRecorder()
	e.ServeHTTP(batchRec, batchReq)
	if batchRec.Code != http.StatusGone {
		t.Fatalf("legacy batch status=%d body=%s", batchRec.Code, batchRec.Body.String())
	}
	orderReq := httptest.NewRequest(http.MethodPost, "/api/mini/fulfillment-orders", strings.NewReader(`{"service_code":"direct_ship"}`))
	orderReq.Header.Set(echo.HeaderAuthorization, "Bearer token")
	orderReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	orderRec := httptest.NewRecorder()
	e.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusGone {
		t.Fatalf("legacy direct order status=%d body=%s", orderRec.Code, orderRec.Body.String())
	}
}

func TestMiniCustomerAccountBindsCurrentCustomerAndERPPeriod(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilitySettlement, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-account?customer_id=999&view=order_fees&charge_type=shipping&period=month&anchor=2026-09-14&page=2&limit=10", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fulfillment.accountQuery.CustomerID != 9 || fulfillment.accountQuery.DateFrom != "2026-09-01" || fulfillment.accountQuery.DateTo != "2026-09-30" || fulfillment.accountQuery.View != "order_fees" || fulfillment.accountQuery.ChargeType != "shipping" {
		t.Fatalf("account query=%#v", fulfillment.accountQuery)
	}
}

func TestMiniCustomerFeeExportUsesCurrentCustomerAndIgnoresPageAndCategory(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal:      fakeService{me: customerportalapp.CurrentContext{CurrentCustomerID: 9, Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilitySettlement, Enabled: true}}}},
		CustomerFulfillment: fulfillment,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-account/statements.xlsx?customer_id=999&view=order_fees&charge_type=shipping&page=9&limit=5&period=month&anchor=2026-10-27", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get(echo.HeaderContentType), "application/vnd.openxmlformats-officedocument") || !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Fatalf("export status=%d type=%q body=%d", rec.Code, rec.Header().Get(echo.HeaderContentType), rec.Body.Len())
	}
	if fulfillment.accountQuery.CustomerID != 9 || fulfillment.accountQuery.View != "order_fees" || fulfillment.accountQuery.ChargeType != "" || fulfillment.accountQuery.Page != 1 || fulfillment.accountQuery.Limit != 200 || fulfillment.accountQuery.DateFrom != "2026-10-01" || fulfillment.accountQuery.DateTo != "2026-10-31" {
		t.Fatalf("export query=%#v", fulfillment.accountQuery)
	}
}

func TestMiniCustomerUnpaidScopeSurvivesExportAndRejectsConflictingDates(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{me: customerportalapp.CurrentContext{CurrentCustomerID: 9, Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilitySettlement, Enabled: true}}}}, CustomerFulfillment: fulfillment})
	for _, path := range []string{"/api/mini/customer-account?view=order_fees&unpaid_only=1", "/api/mini/customer-account/statements.xlsx?view=order_fees&unpaid_only=1&charge_type=shipping&page=8"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !fulfillment.accountQuery.UnpaidOnly || fulfillment.accountQuery.CustomerID != 9 {
			t.Fatalf("%s status=%d query=%+v", path, rec.Code, fulfillment.accountQuery)
		}
	}
	if fulfillment.accountQuery.ChargeType != "" || fulfillment.accountQuery.Page != 1 {
		t.Fatalf("export filters=%+v", fulfillment.accountQuery)
	}
	for _, path := range []string{"/api/mini/customer-account?view=order_fees&unpaid_only=invalid", "/api/mini/customer-account?view=order_fees&unpaid_only=1&date_from=2026-01-01"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status=%d", path, rec.Code)
		}
	}
}

func TestMiniCustomerAccountConfirmationAndDisputeBindIdentityAndRevision(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{
		CustomerPortal: fakeService{me: customerportalapp.CurrentContext{
			MiniUserID: 17, EmployeeName: "客户操作员", CurrentCustomerID: 9,
			Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilitySettlement, Enabled: true}},
		}},
		CustomerFulfillment: fulfillment,
	})

	confirmReq := httptest.NewRequest(http.MethodPost, "/api/mini/customer-account/settlements/31/confirm", strings.NewReader(`{"statement_revision":"revision-1"}`))
	confirmReq.Header.Set(echo.HeaderAuthorization, "Bearer token")
	confirmReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	confirmRec := httptest.NewRecorder()
	e.ServeHTTP(confirmRec, confirmReq)
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirmRec.Code, confirmRec.Body.String())
	}
	if fulfillment.confirmCmd.CustomerID != 9 || fulfillment.confirmCmd.SettlementID != 31 || fulfillment.confirmCmd.StatementRevision != "revision-1" || fulfillment.confirmCmd.MiniUserID != 17 {
		t.Fatalf("confirm cmd=%#v", fulfillment.confirmCmd)
	}

	disputeReq := httptest.NewRequest(http.MethodPost, "/api/mini/customer-account/settlements/31/disputes", strings.NewReader(`{"statement_revision":"revision-1","fee_item_id":7,"reason":"运费不符"}`))
	disputeReq.Header.Set(echo.HeaderAuthorization, "Bearer token")
	disputeReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	disputeRec := httptest.NewRecorder()
	e.ServeHTTP(disputeRec, disputeReq)
	if disputeRec.Code != http.StatusCreated {
		t.Fatalf("dispute status=%d body=%s", disputeRec.Code, disputeRec.Body.String())
	}
	if fulfillment.disputeCmd.CustomerID != 9 || fulfillment.disputeCmd.SettlementID != 31 || fulfillment.disputeCmd.FeeItemID != 7 || fulfillment.disputeCmd.Reason != "运费不符" {
		t.Fatalf("dispute cmd=%#v", fulfillment.disputeCmd)
	}
}

func TestMiniRetainedPurchaseRejectsContradictoryReceiptFields(t *testing.T) {
	fulfillment := &miniCustomerFulfillmentFake{}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{me: customerportalapp.CurrentContext{MiniUserID: 21, CurrentCustomerID: 88, Capabilities: []customerportalapp.Capability{{Code: customerportalapp.CapabilityProductOrder, Enabled: true}}}}, CustomerFulfillment: fulfillment})
	for _, field := range []string{`"pay_status_id":2`, `"prepayment_amount":1`, `"payment_goods_amount":"1.00"`, `"payment_method":"现金"`, `"payment_voucher_asset_id":7`} {
		req := httptest.NewRequest("POST", "/api/mini/product-orders", strings.NewReader(`{"delivery_mode":"customer_stock",`+field+`}`))
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 400 {
			t.Fatalf("field %s: %d %s", field, rec.Code, rec.Body.String())
		}
	}
	if fulfillment.calls != 0 {
		t.Fatalf("invalid requests reached service: %d", fulfillment.calls)
	}
}
