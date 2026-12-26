package sales

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOrderCopyDetailsTextSavedFields(t *testing.T) {
	source := OrderCopySnapshot{CustomerName: "棵凡咖啡", PayStatus: "预付款（付款未完成）", PaymentMethod: "银行转账", Order: OrderEditData{
		ID: 42, OrderNo: "SO-42", OrderDate: "2026-10-18", DocumentDate: "2026-10-19", ReceiverName: "张先生", ReceiverPhone: "13800000000", ReceiverAddress: "上海市测试路1号", Notes: "不要复制备注", TotalAmount: "990.00", ShippingAmount: "20.00", GrandTotal: "999.99", PrepaymentAmount: "200.00",
		Items: []OrderEditItem{
			{Product: "已改名商品", ProductNameSnapshot: "下单品名", CustomerProductDisplayNameSnapshot: "客户拼配", Spec: "454", Qty: "10.500", Unit: "袋", UnitPrice: "99.99"},
			{ProductNameSnapshot: "挂耳", ProductKind: "drip_bag", Spec: "10袋/盒", SalesUnit: "box", UnitBagCount: 10, Qty: "5", Unit: "盒"},
			{Product: "曲奇", BomSpecName: "2Kg袋装", Spec: "2000", Qty: "1", Unit: "袋"},
			{Product: "历史换算", BomSpecName: "旧来源", Spec: "454", PriceSourceJSON: `{"spec_conversion":{"target_spec_name":"250g 袋装","target_unit":"袋"}}`, Qty: "2", Unit: "袋"},
		}}}
	got := BuildOrderDetailsText(source)
	want := "订单号：SO-42\n客户名称：棵凡咖啡\n订单日期：2026-10-18\n付款状态：预付款（付款未完成）\n付款方式：银行转账\n货款：990.00元\n运费：20.00元\n合计付款：200.00元\n\n订单详情：\n1. 客户拼配｜454g｜10.5 袋\n2. 挂耳｜10袋/盒｜5 盒\n3. 曲奇｜2Kg袋装｜1 袋\n4. 历史换算｜250g 袋装｜2 袋\n\n收件人：张先生\n电话：13800000000\n收件地址：上海市测试路1号"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, bad := range []string{"99.99元/", "不要复制备注", "已改名商品", "2026-10-19"} {
		if strings.Contains(got, bad) {
			t.Fatalf("leak %s", bad)
		}
	}
}
func TestOrderCopyDetailsTextMissingAndVoid(t *testing.T) {
	source := OrderCopySnapshot{PayStatus: "无需收款", Order: OrderEditData{IsVoid: true, Items: []OrderEditItem{{Product: "挂耳", ProductKind: "drip_bag", SalesUnit: "bag", UnitBeanG: "10", Qty: "0", Unit: "袋"}, {Product: "杯", Spec: "大杯", Qty: "1.125", Unit: "个"}}}}
	got := BuildOrderDetailsText(source)
	for _, s := range []string{"【已作废订单】\n", "客户名称：未填写", "付款状态：无需收款", "付款方式：未填写", "收件人：未填写", "电话：未填写", "收件地址：未填写", "10g/袋｜0 袋", "大杯｜1.125 个"} {
		if !strings.Contains(got, s) {
			t.Fatalf("missing %s in %s", s, got)
		}
	}
}

func TestOrderCopyDetailsTextRecipientSources(t *testing.T) {
	for _, tc := range []struct {
		name, service, recipient, phone, address string
		wantName, wantPhone, wantAddress         string
	}{
		{"legacy", "", "", "", "", "客户联系人", "13800000000", "客户默认地址"},
		{"saved", "", "指定收件人", "13900000000", "指定地址", "指定收件人", "13900000000", "指定地址"},
		{"partial legacy", "", "指定收件人", "", "", "指定收件人", "13800000000", "客户默认地址"},
		{"direct ship missing", "direct_ship", "", "", "", "未填写", "未填写", "未填写"},
		{"product order missing", "product_order", "", "", "", "未填写", "未填写", "未填写"},
		{"processing ship missing", "processing_ship", "", "", "", "未填写", "未填写", "未填写"},
		{"direct ship saved", "direct_ship", "指定收件人", "13900000000", "指定地址", "指定收件人", "13900000000", "指定地址"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := OrderCopySnapshot{
				Order:            OrderEditData{PortalServiceCode: tc.service, ReceiverName: tc.recipient, ReceiverPhone: tc.phone, ReceiverAddress: tc.address},
				DefaultRecipient: OrderCopyRecipient{Name: "客户联系人", Phone: "13800000000", Address: "客户默认地址"},
			}
			got := BuildOrderDetailsText(snapshot)
			want := "\n收件人：" + tc.wantName + "\n电话：" + tc.wantPhone + "\n收件地址：" + tc.wantAddress
			if !strings.HasSuffix(got, want) {
				t.Fatalf("got %s, want suffix %s", got, want)
			}
		})
	}
}

func TestOrderCopyDetailsDeferredFreight(t *testing.T) {
	snapshot := OrderCopySnapshot{PayStatus: "已付款", FreightDeferred: true, Order: OrderEditData{TotalAmount: "100.00", ShippingAmount: "0.00", GrandTotal: "100.00"}}
	got := BuildOrderDetailsText(snapshot)
	for _, want := range []string{"运费：0.00元（实际运费另行结算）", "合计付款：100.00元（不含另行结算运费）"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestOrderCopyDetailsPaidAmount(t *testing.T) {
	for _, tc := range []struct{ status, prepayment, want string }{
		{"未付款", "0", "0.00"}, {"未收款", "5.00", "0.00"},
		{"挂账", "0", "0.00"}, {"预付款（付款未完成）", "30.50", "30.50"},
		{"已付款", "0", "107.00"}, {"已收款", "30.50", "107.00"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			got := BuildOrderDetailsText(OrderCopySnapshot{PayStatus: tc.status, Order: OrderEditData{TotalAmount: "100.00", ShippingAmount: "12.00", GrandTotal: "107.00", PrepaymentAmount: tc.prepayment}})
			if !strings.Contains(got, "合计付款："+tc.want+"元") {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestOrderCopyDetailsOtherFee(t *testing.T) {
	snapshot := OrderCopySnapshot{PayStatus: "未付款", Order: OrderEditData{TotalAmount: "100.00", GrandTotal: "112.35"}}
	if err := json.Unmarshal([]byte(`{"OtherFee":"12.35","OtherFeeNote":"定制礼盒"}`), &snapshot.Order); err != nil {
		t.Fatal(err)
	}
	got := BuildOrderDetailsText(snapshot)
	for _, want := range []string{"其他费用：12.35元（定制礼盒）", "合计付款：0.00元"} {
		if !strings.Contains(got, want) {
			t.Errorf("copy missing %q: %s", want, got)
		}
	}
}

func TestOrderCopyDetailsEmployeeNotes(t *testing.T) {
	const text = "收件地址：测试路"
	for _, tc := range []struct{ raw, want string }{
		{"", text},
		{" \t \n ", text},
		{"  分两箱\n周五发货  ", text + "\n订单备注：分两箱\n周五发货"},
	} {
		original := OrderDetailsText{OrderID: 42, Text: text, orderNotes: tc.raw}
		got := original.WithEmployeeNotes()
		if got.Text != tc.want || got.OrderID != 42 || original.Text != text {
			t.Fatalf("employee copy %q, shared copy %q, want %q", got.Text, original.Text, tc.want)
		}
	}
}

func TestOrderCopyDetailsUsesReviewInsteadOfPaidLabel(t *testing.T) {
	o := OrderCopySnapshot{PayStatus: "已付款", Order: OrderEditData{GrandTotal: "106.00", FinanceReview: &OrderFinanceState{Status: "pending"}}}
	if got := BuildOrderDetailsText(o); !strings.Contains(got, "订单应收：106.00元") || !strings.Contains(got, "实收：待财务核对") || strings.Contains(got, "合计付款") {
		t.Fatal(got)
	}
	actual := int64(0)
	o.Order.FinanceReview = &OrderFinanceState{Status: "confirmed", ActualCents: &actual}
	if got := BuildOrderDetailsText(o); !strings.Contains(got, "实收：0.00元") {
		t.Fatal(got)
	}
	actual = 10001
	if got := BuildOrderDetailsText(o); !strings.Contains(got, "实收：100.01元") {
		t.Fatal(got)
	}
}
