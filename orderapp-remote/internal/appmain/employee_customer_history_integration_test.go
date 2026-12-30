package appmain

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Keep the same miniapp sessions open across the handoff. The customer has no
// portal and its previous sales rep remains the order owner.
func TestEmployeeCustomerHistoryHandoffPostgresHTTP(t *testing.T) {
	f := newSampleFixture(t)
	customer := f.id("INSERT INTO %s.customers(name, active, responsible_employee_id) VALUES('交接测试客户',true,$1) RETURNING id", f.sales.EmployeeID)
	id := f.id(`INSERT INTO %s.orders(order_no,customer_id,order_date,document_date,responsible_party_type,responsible_party_id,responsible_party_name,is_void,grand_total)
        VALUES ('SO-handoff',$1,CURRENT_DATE,CURRENT_DATE,'employee',$2,'销售甲',false,56) RETURNING id`, customer, f.sales.EmployeeID)
	const list = "/api/mini/employee/orders"
	detail := fmt.Sprintf("%s/%d", list, id)
	f.call("GET", detail, nil, f.otherToken, 404)
	f.exec("UPDATE %s.customers SET responsible_employee_id=$1 WHERE id=$2", f.other.EmployeeID, customer)
	type entry struct {
		ID       int64  `json:"id"`
		ReadOnly bool   `json:"customer_history_only"`
		Owner    string `json:"responsible_name"`
	}
	for _, mode := range []string{"0", "1"} {
		body := f.call("GET", list+"?q=SO-handoff&lightweight="+mode, nil, f.otherToken, 200)
		var rows []entry
		if err := json.Unmarshal(body["rows"], &rows); err != nil || len(rows) != 1 || rows[0] != (entry{id, true, "销售甲"}) {
			t.Fatalf("list %s: %s %v", mode, body["rows"], err)
		}
	}
	for _, tc := range []struct {
		token    string
		readOnly bool
	}{{f.otherToken, true}, {f.salesToken, false}, {f.adminToken, false}} {
		body := f.call("GET", detail+"?include_documents=false", nil, tc.token, 200)
		var row entry
		if err := json.Unmarshal(body["order"], &row); err != nil || row != (entry{id, tc.readOnly, "销售甲"}) {
			t.Fatalf("detail: %+v %v", row, err)
		}
		if tc.readOnly {
			for _, key := range []string{"can_cancel", "can_edit", "can_update_status", "can_update_ship_status"} {
				if string(body[key]) != "false" {
					t.Fatalf("unexpected %s=%s", key, body[key])
				}
			}
		}
	}
	f.call("PUT", detail, nil, f.otherToken, 404)
	f.call("PUT", detail+"/status", nil, f.otherToken, 404)
	f.call("POST", detail+"/cancel", nil, f.otherToken, 404)
	f.call("GET", detail+"/copy-details", nil, f.otherToken, 404)
	f.exec("UPDATE %s.customers SET responsible_employee_id=$1 WHERE id=$2", f.admin.EmployeeID, customer)
	f.call("GET", detail, nil, f.otherToken, 404)
	if n := f.id("SELECT count(*) FROM %s.orders WHERE id=$1 AND responsible_party_type='employee' AND responsible_party_id=$2 AND responsible_party_name='销售甲' AND NOT is_void AND grand_total=56", id, f.sales.EmployeeID); n != 1 {
		t.Fatal("order changed during reassignment")
	}
}
