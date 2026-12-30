package customerfulfillment

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	"orderapp/internal/interfaces/http/support"
)

type billMergeService interface {
	PreviewBillMerge(context.Context, int64, []int64) (app.BillingBill, error)
	MergeIssuedBills(context.Context, app.MergeIssuedBillsCommand) (app.BillingBill, error)
}

func (a api) mergeBills(c echo.Context) error {
	actor, ok, err := support.CurrentActor(c, a.authz)
	if err != nil || !ok || actor.AccountType == support.AccountTypeChannelCustomer || !actor.Can("stock.write") {
		return customerFulfillmentError(c, http.StatusForbidden, fmt.Errorf("无权合并履约账单"))
	}
	id, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	svc, ok := a.svc.(billMergeService)
	if !ok {
		return customerFulfillmentError(c, http.StatusServiceUnavailable, fmt.Errorf("账单合并不可用"))
	}
	ctx := c.Request().Context()
	var bill app.BillingBill
	if c.Request().Method == http.MethodGet {
		order, e := app.ParseBillOrderSort(c.QueryParam("order_date_sort"))
		if e != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, e)
		}
		var ids []int64
		for _, part := range strings.Split(c.QueryParam("bill_ids"), ",") {
			n, e := strconv.ParseInt(part, 10, 64)
			if e != nil || n <= 0 {
				return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("账单编号无效"))
			}
			ids = append(ids, n)
		}
		bill, err = svc.PreviewBillMerge(ctx, id, ids)
		bill = bill.OrderedLines(order)
	} else {
		var cmd app.MergeIssuedBillsCommand
		if err = c.Bind(&cmd); err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("合并请求无效"))
		}
		cmd.Actor, cmd.CustomerID = currentCustomerFulfillmentActor(c), id
		bill, err = svc.MergeIssuedBills(ctx, cmd)
	}
	if err != nil {
		return customerFulfillmentError(c, http.StatusConflict, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, bill)
}
