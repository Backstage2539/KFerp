package sales

import (
	"context"
	"fmt"
	"slices"
	"testing"

	app "orderapp/internal/application/sales"
)

func TestEmployeeCustomerOrderHistoryPostgres(t *testing.T) {
	r := seedOrderSearch(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, fmt.Sprintf(sql, r.schema)); err != nil {
			t.Fatal(err)
		}
	}
	// Orders 41-43 retain employee 7, 44 (void) and 45 belong to employee 9.
	// Pending edits 50 and 51 move in opposite directions across the scope.
	exec(`
		UPDATE %[1]s.customers SET responsible_employee_id=9 WHERE id=501;
		UPDATE %[1]s.orders SET responsible_party_name='原负责人' WHERE id=41;
		INSERT INTO %[1]s.customers(id,name,responsible_employee_id,active) VALUES
			(502,'另一客户',8,true),(503,'停用客户',9,false);
		INSERT INTO %[1]s.orders(id,order_no,document_date,customer_id,responsible_party_type,responsible_party_id,grand_total,is_void) VALUES
			(46,'SO-empty','2026-12-27',501,'',0,2.50,false),
			(47,'SO-other','2026-12-27',502,'employee',7,20,false),
			(48,'SO-inactive','2026-12-27',503,'employee',7,10,false),
			(49,'SO-void','2026-12-27',501,'employee',7,30,true),
			(50,'SO-in','2026-12-28',502,'employee',7,15,false),
			(51,'SO-out','2026-12-28',501,'employee',7,25,false);
		UPDATE %[1]s.orders SET confirmation_status='pending',
			confirmation_pending=jsonb_build_object('order',jsonb_build_object('customer_id',CASE id WHEN 50 THEN 501 ELSE 502 END),'items','[]'::jsonb)
			WHERE id IN (50,51);
	`)
	query := app.OrderListQuery{Scope: "mine", EmployeeID: 9, IncludeCustomerOrders: true, Limit: 20}
	want := []int64{50, 46, 45, 43, 42, 41}
	list, err := r.ListOrders(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, row := range list.Rows {
		ids = append(ids, row.ID)
		if row.CustomerID != 501 || row.CustomerHistoryOnly != (row.ID != 45) {
			t.Errorf("order %d customer=%d history=%t", row.ID, row.CustomerID, row.CustomerHistoryOnly)
		}
	}
	if !slices.Equal(ids, want) || list.Summary.Orders != len(want) || list.Summary.Customers != 1 || list.Summary.TotalAmount != "2514.84" {
		t.Errorf("visible IDs=%v want %v, summary=%+v (accepted amounts must not cross customer boundaries)", ids, want, list.Summary)
	}

	cards := app.EmployeeOrderCardsQuery{Scope: "mine", EmployeeID: 9, IncludeCustomerOrders: true, Limit: 3, Q: "客户甲"}
	ids = nil
	for {
		page, err := r.ListEmployeeOrderCards(ctx, cards)
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range page.Rows {
			ids = append(ids, card.ID)
			if card.CustomerHistoryOnly != (card.ID != 45) {
				t.Errorf("card %d history=%t", card.ID, card.CustomerHistoryOnly)
			}
			if card.ID == 41 && card.ResponsibleName != "原负责人" {
				t.Errorf("card has wrong original owner %q", card.ResponsibleName)
			}
		}
		if page.Next == nil || len(ids) >= len(want) {
			break
		}
		cards.After = page.Next
	}
	if !slices.Equal(ids, want) {
		t.Errorf("card IDs=%v want %v", ids, want)
	}

	// The ERP's personal list and the original employee write check do not
	// opt in. Administrators keep their full access with no read-only badges.
	for _, tc := range []struct {
		scope    string
		employee int64
		include  bool
		want     int
	}{
		{"mine", 9, false, 1},
		{"mine", 0, true, 0},
		{"", 0, false, 9},
	} {
		q := app.OrderListQuery{Scope: tc.scope, EmployeeID: tc.employee, IncludeCustomerOrders: tc.include, Limit: 20}
		result, err := r.ListOrders(ctx, q)
		if err != nil || len(result.Rows) != tc.want || result.Summary.Orders != tc.want {
			t.Errorf("scope %+v: rows=%d summary=%+v err=%v", tc, len(result.Rows), result.Summary, err)
		}
		page, err := r.ListEmployeeOrderCards(ctx, app.EmployeeOrderCardsQuery{Scope: q.Scope, EmployeeID: q.EmployeeID, IncludeCustomerOrders: q.IncludeCustomerOrders, Limit: q.Limit})
		if err != nil || len(page.Rows) != tc.want {
			t.Errorf("scope %+v: cards=%d err=%v", tc, len(page.Rows), err)
		}
		for _, card := range page.Rows {
			if card.CustomerHistoryOnly || card.ResponsibleName != "" {
				t.Errorf("unexpected history metadata for scope %+v: %+v", tc, card)
			}
		}
	}

	checkDetail := func(employee, id int64, include, visible, history bool) {
		t.Helper()
		q := app.OrderListQuery{Scope: "mine", EmployeeID: employee, IncludeCustomerOrders: include, OrderID: id, Void: "all", Limit: 1}
		row, err := r.EmployeeOrderRow(ctx, q)
		if err != nil || (row != nil) != visible || row != nil && (row.ID != id || row.CustomerHistoryOnly != history) {
			t.Errorf("employee=%d order=%d include=%t: row=%+v err=%v", employee, id, include, row, err)
		}
		if row != nil && id == 41 && (row.ResponsibleID != 7 || row.ResponsibleType != "employee") {
			t.Errorf("snapshot overwritten: %+v", row)
		}
	}
	checkDetail(9, 41, true, true, true)
	checkDetail(9, 41, false, false, false)
	checkDetail(7, 41, true, true, false)
	checkDetail(9, 44, true, true, false)
	checkDetail(9, 46, true, true, true)
	checkDetail(9, 50, true, true, true)
	for _, id := range []int64{47, 48, 49, 51} {
		checkDetail(9, id, true, false, false)
	}
	checkDetail(0, 46, true, false, false)
	exec(`UPDATE %[1]s.customers SET responsible_employee_id=10 WHERE id=501`)
	checkDetail(9, 41, true, false, false)
	checkDetail(9, 45, true, true, false)
	checkDetail(10, 41, true, true, true)
}
