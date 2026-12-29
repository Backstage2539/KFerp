package support

import (
	"slices"
	"strings"
	"testing"
)

func TestProcessingOrderAuditSeparatesPlacementAndScheduling(t *testing.T) {
	for _, tc := range []struct {
		action, menu, feature, meta string
	}{
		{"fulfillment_order", "客户履约运营台", "提交加工订单", `{"request_no":"PJ-88"}`},
		{"release_batch", "生产计划", "安排生产批次", `{"request_no":"PJ-88","source":"production_planning","assigned_qty":80,"unit":"盒"}`},
		{"release_batch", "客户履约运营台", "安排生产批次", `{"request_no":"PJ-88"}`},
		{"close_pending", "客户履约运营台", "结束剩余需求", `{"request_no":"PJ-88"}`},
	} {
		row := AuditLogRow{Actor: "操作员", EntityType: "processing_job_request", Action: tc.action, Meta: &tc.meta}
		decorateAuditLogRow(&row, nil, nil)
		if !strings.HasSuffix(row.Menu, tc.menu) || row.Feature != tc.feature || row.Action == tc.action || row.EntityType != "加工订单" || !strings.Contains(row.Summary, "PJ-88") {
			t.Errorf("action=%s row=%+v", tc.action, row)
		}
		if !slices.Contains(auditSearchTerms(tc.feature), tc.action) {
			t.Errorf("no search key for %s", tc.feature)
		}
		if tc.menu == "生产计划" && !strings.Contains(row.Summary, "80 盒") {
			t.Errorf("missing scheduled quantity: %s", row.Summary)
		}
	}
}
