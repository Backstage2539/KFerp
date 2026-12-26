package customerportal

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	salesapp "orderapp/internal/application/sales"
)

// Only the finance team can attest to a receipt. Never expose employee
// identities or derive an actual amount from a voucher or the order total.
func miniEmployeeFinanceReview(review *salesapp.OrderFinanceState) *salesapp.OrderFinanceState {
	if review == nil {
		return nil
	}
	view := *review
	view.ConfirmedBy = ""
	if view.Status == "pending" {
		view.ActualCents = nil
	}
	return &view
}

const (
	employeeFinanceCorrectionRequired = "财务已完成对账，请提交财务更正"
	employeeFinanceCorrectionPending  = "财务更正已提交，等待财务处理"
	employeeFinanceAdjusted           = "本单已调整，请查看财务处理记录"
)

func miniEmployeeFinanceBlock(review *salesapp.OrderFinanceState) string {
	if review == nil {
		return ""
	}
	if review.Adjusted {
		return employeeFinanceAdjusted
	}
	if review.CorrectionID > 0 {
		return employeeFinanceCorrectionPending
	}
	if review.Status == "confirmed" || review.Status == "closed" {
		return employeeFinanceCorrectionRequired
	}
	return ""
}

func miniEmployeeEditConflict(c echo.Context, message string) error {
	data := map[string]string{"error": message}
	switch {
	case strings.Contains(message, "请提交财务更正"):
		data["code"] = "finance_correction_required"
	case message == employeeFinanceAdjusted:
		data["code"] = "finance_already_adjusted"
	case strings.Contains(message, "更正") && (strings.Contains(message, "已提交") || strings.Contains(message, "待处理")):
		data["code"] = "finance_correction_pending"
	}
	return c.JSON(http.StatusConflict, data)
}

// The order and line IDs remain the same. All customer-dependent references
// must be resolved using the target customer's current catalog.
func miniEmployeeResetCustomerSnapshots(cmd *salesapp.SaveOrderCommand) {
	cmd.ResponsibleType, cmd.ResponsibleID, cmd.ResponsibleName = "", 0, ""
	cmd.PreserveResponsibleSnapshot = false
	cmd.PreserveFulfillmentSnapshot = false
	cmd.BeanListPublicationID, cmd.CommercialBeanListPublicationID = 0, 0
	cmd.GreenBeanListPublicationID, cmd.DripBeanListPublicationID = 0, 0
	for i := range cmd.Items {
		item := &cmd.Items[i]
		item.CustomerProductDisplayNameSnapshot = ""
		item.CustomerItemCodeSnapshot = ""
		item.BrandNameSnapshot = ""
		item.ProductCodeSnapshot = ""
		item.ProductNameSnapshot = ""
		item.PreserveExistingSnapshot = false
	}
}
