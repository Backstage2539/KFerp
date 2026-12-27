package pageentry

import (
	portal "orderapp/internal/application/customerportal"
	"testing"
)

func TestDelegatedPageEntryCurrentCustomer(t *testing.T) {
	for _, tc := range []struct {
		current portal.CurrentContext
		allowed bool
	}{
		{portal.CurrentContext{AccountType: "preview", CurrentCustomerID: 9, CanActForCustomer: true, ActingEmployeeID: 10}, true},
		{portal.CurrentContext{AccountType: "preview", CurrentCustomerID: 9}, false},
		{portal.CurrentContext{AccountType: "preview", CurrentCustomerID: 9, CanActForCustomer: true}, false},
		{portal.CurrentContext{AccountType: "preview", CanActForCustomer: true, ActingEmployeeID: 10}, false},
		{portal.CurrentContext{CurrentCustomerID: 9, Bindings: []portal.CustomerBinding{{CustomerID: 8, Status: "approved"}}}, false},
		{portal.CurrentContext{CurrentCustomerID: 9, Bindings: []portal.CustomerBinding{{CustomerID: 9, Status: "approved"}}}, true},
	} {
		if hasCurrentCustomerAccess(tc.current) != tc.allowed {
			t.Errorf("unexpected page access: %+v", tc.current)
		}
	}
}
