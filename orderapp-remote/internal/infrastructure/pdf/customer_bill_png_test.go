package pdf

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	app "orderapp/internal/application/customerfulfillment"
	"os/exec"
	"testing"
)

func TestRenderCustomerBillPNGUsesSavedSealAndAllPages(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm unavailable")
	}
	lines := make([]app.SettlementLineSummary, 40)
	for i := range lines {
		lines[i] = app.SettlementLineSummary{ChargeType: "shipping", Description: "实际运费", AmountCents: 1110, Detail: &app.BillingLineDetail{OrderNo: "SO-123", ChargeType: "shipping", InformationSource: "出账快照", Shipments: []app.AccountShipment{{TrackingNo: "SF123"}}}}
	}
	bill := app.BillingBill{SettlementResult: app.SettlementResult{SettlementNo: "CB-123", Lines: lines, TotalAmountCents: 44400}, CustomerName: "测试客户"}
	seal := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			seal.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, seal); err != nil {
		t.Fatal(err)
	}
	settings := app.BillingPDFSettings{SealAssetID: 1, Placements: []app.BillingPDFPlacement{{PageNumber: 2, X: 30, Y: 50, Width: 40, Height: 40}}}
	body, err := RenderCustomerBillPNG(context.Background(), bill, settings, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dy() < 2400 {
		t.Fatalf("image truncated: %v", got.Bounds())
	}
	r, g, bl, _ := got.At(80, 1684+120).RGBA()
	if r < 60000 || g > 1000 || bl > 1000 {
		t.Fatalf("stamp is not at page two position: %d,%d,%d", r, g, bl)
	}
}

func TestRenderCustomerBillPNGShowsInheritedDefaultSeal(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm unavailable")
	}
	seal := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			seal.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, seal); err != nil {
		t.Fatal(err)
	}
	legacy := app.BillingPDFSettings{SealAssetID: 9, Placements: []app.BillingPDFPlacement{{PageNumber: 3, X: 675, Y: 100, Width: 120}}}
	if _, err := RenderCustomerBillStamped(sampleCustomerBill(), legacy, data.Bytes()); err == nil {
		t.Fatal("invalid unsaved placement should be rejected")
	}
	if _, err := RenderCustomerBillStamped(sampleCustomerBill(), app.ApplyBillingSealDefault(legacy, true), data.Bytes()); err != nil {
		t.Errorf("saved legacy page should fit the new sheet: %v", err)
	}
	settings := app.ApplyBillingSealDefault(app.BillingPDFSettings{SealAssetID: 9}, false)
	body, err := RenderCustomerBillPNG(context.Background(), app.BillingBill{CustomerName: "测试客户"}, settings, data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(1012, 144).RGBA()
	if r < 60000 || g > 1000 || b > 1000 {
		t.Fatalf("default seal missing at preview position: %d,%d,%d", r, g, b)
	}
}

func TestCustomerBillPNGKeepsLongMobileBillsWithinImageLimits(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm unavailable")
	}
	// Include enough text for a full-size raster to exceed the portrait
	// image height limit. It must be downsampled, not cut short.
	lines := make([]app.SettlementLineSummary, 76)
	for i := range lines {
		lines[i] = app.SettlementLineSummary{ChargeType: "shipping", SourceNo: "SF123", Description: "一\n二\n三\n四\n五\n六\n七", Detail: &app.BillingLineDetail{OrderID: 1, OrderNo: "SO-1", ReceiverAddress: "示例路", Shipments: []app.AccountShipment{{TrackingNo: "SF123", ShippedAt: "2026-12-15"}}}}
	}
	bill := app.BillingBill{SettlementResult: app.SettlementResult{Lines: lines}}
	pages, err := CustomerBillPageCount(bill)
	if err != nil || pages*1684 <= 32767 {
		t.Fatalf("fixture must require downsampling, pages=%d err=%v", pages, err)
	}
	data, err := RenderCustomerBillPNG(context.Background(), bill, app.BillingPDFSettings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 780 || config.Height > 32767 || config.Height%pages != 0 || config.Height < pages*config.Width*140/100 {
		t.Fatalf("incomplete or oversized image %dx%d: %v", config.Width, config.Height, err)
	}
}
