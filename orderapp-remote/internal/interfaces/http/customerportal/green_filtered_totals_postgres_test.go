package customerportal

import (
	"fmt"
	"net/url"
	"testing"

	app "orderapp/internal/application/greenbatch"
)

func testGreenFilteredTotals(t *testing.T, portal *fakeService, call func(string, string, any, int, any)) {
	t.Helper()
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	apply := func(ch app.Change) {
		t.Helper()
		ch.Version = cfg.Version
		call("PUT", "/config", ch, 200, &cfg)
	}
	apply(app.Change{Action: "add_group", Name: "发酵"})
	apply(app.Change{Action: "add", Name: "发酵日期", Kind: "date", Group: "发酵"})
	start := cfg.Fields[len(cfg.Fields)-1].ID
	apply(app.Change{Action: "add_group", Name: "质检"})
	apply(app.Change{Action: "add", Name: "质检扣分", Kind: "number", Group: "质检"})
	score := cfg.Fields[len(cfg.Fields)-1].ID
	create := func(key, note string, values greenObj) app.Batch {
		t.Helper()
		var b app.Batch
		call("POST", "/batches", greenObj{"request_id": "totals-" + key, "config_version": cfg.Version,
			"note": note, "values": values, "display": []string{}}, 200, &b)
		return b
	}
	// The first two values test exact decimals beyond the first page. Both
	// endpoints, a leap day, a zero and an omitted value must all match.
	const from, mid, to = "2028-02-28", "2028-02-29", "2028-03-01"
	const marker = "stage825"
	for i, quantity := range []any{0.1, 0.2, 0, nil, 1, 1, 1, 1, 1, 1, 1, 1} {
		v := greenObj{start: mid, "rack": "1"}
		if i == 0 {
			v[start], v["fruit_date"] = from, "2028-01-10"
		} else if i == 1 {
			v[start], v["fruit_date"] = to, "2028-01-12"
		}
		if quantity != nil {
			v["quantity"] = quantity
		}
		create(fmt.Sprint(i), marker, v)
	}
	create("early", marker, greenObj{start: "2028-02-27", "rack": "1", "quantity": 100})
	create("late", marker, greenObj{start: "2028-03-02", "rack": "1", "quantity": 100})
	create("other-rack", marker, greenObj{start: mid, "rack": "10", "quantity": 100})
	create("other-note", "elsewhere", greenObj{start: mid, "rack": "1", "quantity": 100})
	create("no-date", marker, greenObj{"rack": "1", "quantity": 100})
	deleted := create("deleted", marker, greenObj{start: mid, "rack": "1", "quantity": 100})
	call("DELETE", fmt.Sprintf("/batches/%s?version=%d", deleted.No, deleted.Version), nil, 200, nil)
	progressed := create("later-stage", marker, greenObj{start: mid, "rack": "1", "quantity": 100, score: 0})

	dates := func(id, begin, end string) string {
		return url.QueryEscape(fmt.Sprintf(`{"%s":{"from":"%s","to":"%s"}}`, id, begin, end))
	}
	condition := "q=" + marker + "&filters=" + url.QueryEscape(`{"rack":"1"}`) + "&date_ranges=" + dates(start, from, to)
	ferment := condition + "&stage=" + url.QueryEscape("发酵")
	quality := condition + "&stage=" + url.QueryEscape("质检")
	page := func(query string) app.BatchPage {
		t.Helper()
		var p app.BatchPage
		call("GET", "/list?"+query, nil, 200, &p)
		return p
	}
	sum := func(field, query, total string, matched, filled int64) {
		t.Helper()
		var got app.BatchSum
		call("GET", "/sum?field="+field+"&"+query, nil, 200, &got)
		if got.Total != total || got.Matched != matched || got.Filled != filled {
			t.Fatalf("sum %s: got %+v, want total %s from %d of %d batches", query, got, total, filled, matched)
		}
	}
	portal.me.Permissions = []string{app.Write}
	first := page(ferment)
	if len(first.Rows) != 10 || first.Next == "" {
		t.Fatalf("first page size %d, next %s", len(first.Rows), first.Next)
	}
	next := ferment + "&cursor=" + url.QueryEscape(first.Next)
	if len(page(next).Rows) != 2 {
		t.Fatal("second page should contain only two remaining fermentation batches")
	}
	sum("quantity", next, "8.3", 12, 11)
	sum(score, ferment, "0", 12, 0)
	sum("quantity", "q=pr825-no-match", "0", 0, 0)
	sum("quantity", "q="+marker+"&date_ranges="+dates(start, from, from), "0.1", 1, 1)
	twoRanges := fmt.Sprintf(`{"%s":{"from":"%s","to":"%s"},"fruit_date":{"from":"2028-01-11","to":"2028-01-12"}}`, start, from, to)
	sum("quantity", "date_ranges="+url.QueryEscape(twoRanges), "0.2", 1, 1)
	if rows := page(quality).Rows; len(rows) != 1 || rows[0].No != progressed.No {
		t.Fatal("zero in a later category should advance the batch to quality control", rows)
	}
	sum(score, quality, "0", 1, 1)
	// Reordering groups, moving a field or clearing its last value should
	// immediately change the existing batch's stage.
	portal.me.Permissions = []string{app.Write, app.Configure}
	apply(app.Change{Action: "move_group", ID: "质检", Delta: -1})
	sum("quantity", ferment, "108.3", 13, 12)
	sum("quantity", quality, "0", 0, 0)
	apply(app.Change{Action: "move_group", ID: "质检", Delta: 1})
	apply(app.Change{Action: "field", ID: score, Group: "鲜果信息"})
	sum("quantity", ferment, "108.3", 13, 12)
	apply(app.Change{Action: "field", ID: score, Group: "质检"})
	sum("quantity", quality, "100", 1, 1)
	call("PUT", "/batches/"+progressed.No, greenObj{"config_version": cfg.Version, "version": progressed.Version, "note": marker, "values": greenObj{start: mid, "rack": "1", "quantity": 100}}, 200, nil)
	sum("quantity", ferment, "108.3", 13, 12)
	sum("quantity", quality, "0", 0, 0)
	apply(app.Change{Action: "remove", ID: score})
	for _, field := range []string{"", score, "rack", start, "missing"} {
		call("GET", "/sum?field="+field, nil, 400, nil)
	}
	for _, bad := range []string{
		"stage=missing", "stage=" + url.QueryEscape("质检"),
		"filters=broken", "date_ranges=broken", "date_ranges=" + dates(start, to, from),
		"date_ranges=" + dates(start, "2027-02-29", mid), "date_ranges=" + dates("quantity", from, to),
		"date_ranges=" + dates(start, from, ""),
		"date_ranges=" + dates(start, from, to) + "&filters=" + url.QueryEscape(fmt.Sprintf(`{"%s":"%s"}`, start, mid)),
	} {
		call("GET", "/list?"+bad, nil, 400, nil)
		call("GET", "/sum?field=quantity&"+bad, nil, 400, nil)
	}
	portal.me.AccountType = "green_external"
	sum("quantity", "q="+marker, "0", 0, 0)
	call("GET", "/sum?field=quantity&"+ferment, nil, 400, nil)
	call("GET", "/config", nil, 200, &cfg)
	create("external", marker, greenObj{"quantity": 3.5})
	sum("quantity", "q="+marker+"&stage="+url.QueryEscape("鲜果信息"), "3.5", 1, 1)
	portal.me.AccountType = "employee"
	sum("quantity", "q="+marker+"&stage="+url.QueryEscape("鲜果信息"), "0", 0, 0)
}
