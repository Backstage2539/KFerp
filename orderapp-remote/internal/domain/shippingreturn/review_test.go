package shippingreturn

import (
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestReviewFullPhoneMustAgree(t *testing.T) {
	if RecipientMatches("王*", "13800001234", "王明", "+86 138-4444-1234") {
		t.Fatal("two distinct unmasked numbers sharing prefix and suffix matched")
	}
	if !RecipientMatches("王*", "138****1234", "王明", "+86 138-4444-1234") {
		t.Fatal("masked waybill should still match")
	}
}

func TestReviewCancelledWaybillCannotBeSelected(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	tmpl := DefaultTemplate()
	f.SetSheetName("Sheet1", tmpl.Sheet)
	for _, c := range tmpl.Columns {
		f.SetCellValue(tmpl.Sheet, c.Column+"1", c.Header)
	}
	for k, v := range map[string]string{"AA1": "订单状态", "C2": "SF031", "S2": "0", "J2": "王*", "K2": "138****1234", "AF2": "2026-11-30 22:00", "AA2": "已取消"} {
		f.SetCellValue(tmpl.Sheet, k, v)
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(buf, tmpl)
	if err != nil || len(rows) != 1 || rows[0].Status != "skipped" {
		t.Fatalf("cancelled waybill eligible %+v %v", rows, err)
	}
}

func TestReviewOrderDatePolicy(t *testing.T) {
	for _, tt := range []struct {
		date, placed, pickup string
		match, bulk          bool
	}{
		{"2026-12-18", "2026-11-08 17:21:53", "2026-11-08 18:49:15", false, false},
		{"2026-11-09", "2026-11-08", "", false, false},
		{"2026-11-29", "2026-11-30 16:23:56", "2026-12-01 11:20:03", true, true},
		{"2026-12-01", "2026-11-30 16:23:56", "2026-12-01 11:20:03", false, false},
		{"2026-11-01", "2026-10-31T23:59:00Z", "", true, true},
		{"2026-11-08", "2026/11/8 12:30", "", true, true},
		{"2026-10-30", "2026-11-01", "", true, false},
		{"2026-11-08", "2026-11-08 12:35", "2026-11-08 11:10", true, false},
		{"2026-11-08", "", "", true, false},
		{"2026-11-08", "garbage", "", true, false},
		{"", "2026-11-08 12:35", "", true, false},
	} {
		ok, reason := (Row{Time: tt.placed, PickupTime: tt.pickup}).OrderDatePolicy(tt.date)
		if ok != tt.match || (ok && reason == "") != tt.bulk {
			t.Errorf("%+v got %v %q", tt, ok, reason)
		}
	}
}
