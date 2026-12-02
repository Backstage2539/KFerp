package customerfulfillment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
)

type parcelTestService struct {
	SalesSaver
	command app.ProcessingParcelCommand
}

func (f *parcelTestService) ProcessingParcelOptions(context.Context, int64, int64) ([]app.ProcessingParcelOption, error) {
	return []app.ProcessingParcelOption{}, nil
}
func (f *parcelTestService) ShipProcessingParcel(_ context.Context, c app.ProcessingParcelCommand) (app.ProcessingParcelResult, error) {
	f.command = c
	return app.ProcessingParcelResult{TrackingNo: c.TrackingNo}, nil
}
func TestParcelAPIUsesOnlyRoutedCustomerOrderAndAuthenticatedActor(t *testing.T) {
	svc := &parcelTestService{}
	e := echo.New()
	api{sales: svc}.registerProcessingParcels(e)
	req := httptest.NewRequest(http.MethodPost, "/api/customer-fulfillment/310/orders/900/parcel-shipments", strings.NewReader(`{"customer_id":88,"order_id":22,"actor":"arbitrary","carrier_id":53,"tracking_no":"test","items":[{"order_item_id":12,"qty":300}]}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != 200 || svc.command.CustomerID != 310 || svc.command.OrderID != 900 || svc.command.CarrierID != 53 || svc.command.Actor == "arbitrary" || svc.command.Items[0].Qty != 300 {
		t.Fatalf("status=%d command=%+v", rec.Code, svc.command)
	}
}
