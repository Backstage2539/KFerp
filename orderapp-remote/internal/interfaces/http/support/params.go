package support

import (
	"strconv"

	"github.com/labstack/echo/v4"
)

func IntParam(c echo.Context, name string, def int) int {
	v := c.QueryParam(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// OptionalCustomerID keeps an invalid scope from silently becoming an unfiltered list.
func OptionalCustomerID(c echo.Context) (int64, bool) {
	values, present := c.QueryParams()["customer_id"]
	if !present {
		return 0, true
	}
	if len(values) != 1 {
		return 0, false
	}
	id, err := strconv.ParseInt(values[0], 10, 64)
	return id, err == nil && id > 0
}
