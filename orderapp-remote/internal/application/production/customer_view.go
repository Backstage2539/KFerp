package production

import "strings"

// Mixed plans are edited as a whole. Only return the current customer's
// outputs, without the global supply graph, totals or draft edit token.
func (plan ProductionPlanDetail) ForCustomer(customerID int64) (ProductionPlanDetail, bool) {
	if customerID == 0 {
		return plan, true
	}
	scoped := ProductionPlanDetail{ID: plan.ID, PlanNo: plan.PlanNo, Status: plan.Status, CreatedAt: plan.CreatedAt, PartialView: true}
	for _, item := range plan.Items {
		if item.CustomerID == customerID {
			item.DemandSources, item.OrderNos = customerOrders(item.DemandSources, item.OrderNos, customerID)
			scoped.Items = append(scoped.Items, item)
		}
	}
	if len(scoped.Items) == 0 {
		return ProductionPlanDetail{}, false
	}
	if len(scoped.Items) == len(plan.Items) {
		plan.Items = scoped.Items
		return plan, true
	}
	return scoped, true
}

// An upstream order can supply other customers through a later allocation.
// Do not show their order numbers, notes or contact data in this workspace.
func customerOrders(orders []ProductionDemandOrder, numbers string, customerID int64) ([]ProductionDemandOrder, string) {
	if customerID <= 0 || len(orders) == 0 {
		return orders, numbers
	}
	matched := make([]ProductionDemandOrder, 0, len(orders))
	seen := make(map[string]bool)
	var ids []string
	for _, order := range orders {
		if order.CustomerID != customerID {
			continue
		}
		matched = append(matched, order)
		if order.OrderNo != "" && !seen[order.OrderNo] {
			ids = append(ids, order.OrderNo)
			seen[order.OrderNo] = true
		}
	}
	return matched, strings.Join(ids, ",")
}
