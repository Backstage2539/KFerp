package customerfulfillment

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
)

type ownedPackagesStub struct {
	Service
	customer, order int64
}

func (s *ownedPackagesStub) CustomerOrderPackages(_ context.Context, customer, order int64) ([]app.MiniDirectShipPackage, error) {
	s.customer, s.order = customer, order
	return []app.MiniDirectShipPackage{{TrackingNo: "parcel-one", ShippedItems: []app.ParcelActual{{Name: "挂耳", Qty: 300, Unit: "袋"}}}, {TrackingNo: "parcel-two", ShippedItems: []app.ParcelActual{{Name: "挂耳", Qty: 200, Unit: "袋"}}}}, nil
}
func TestFulfillmentOrderPackagesPreservesParcelQuantitiesAndRequestScope(t *testing.T) {
	s := &ownedPackagesStub{}
	e := echo.New()
	api{svc: s}.registerProcessingParcels(e)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-fulfillment/310/orders/1642/packages?customer_id=311", nil))
	var data struct{ Packages []app.MiniDirectShipPackage }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil || s.customer != 310 || s.order != 1642 || len(data.Packages) != 2 || data.Packages[0].ShippedItems[0].Qty != 300 || data.Packages[1].ShippedItems[0].Qty != 200 {
		t.Fatalf("scope=%d,%d status=%d packages=%+v", s.customer, s.order, rec.Code, data.Packages)
	}
}
