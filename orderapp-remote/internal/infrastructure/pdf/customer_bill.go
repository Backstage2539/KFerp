package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"path/filepath"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

func RenderCustomerBill(bill app.BillingBill) ([]byte, error) {
	return renderCustomerBill(bill, app.BillingPDFSettings{}, nil)
}

func RenderCustomerBillStamped(bill app.BillingBill, settings app.BillingPDFSettings, seal []byte) ([]byte, error) {
	return renderCustomerBill(bill, settings, seal)
}

// CustomerBillPageCount uses the exact same font measurements and page
// breaks as preview and download, including for existing stamp placements.
func CustomerBillPageCount(bill app.BillingBill) (int, error) {
	p, err := customerBillDocument(bill)
	if err != nil {
		return 0, err
	}
	return p.PageCount(), nil
}

func customerBillDocument(bill app.BillingBill) (*gofpdf.Fpdf, error) {
	bill = bill.CustomerDocument()
	font, err := (SalesOrderRenderer{}).resolveFontPath()
	if err != nil {
		return nil, err
	}
	p := gofpdf.New("P", "mm", "A4", filepath.Dir(font))
	p.AddUTF8Font("bill", "", filepath.Base(font))
	drawBillTable(p, bill)
	return p, p.Error()
}

func renderCustomerBill(bill app.BillingBill, settings app.BillingPDFSettings, seal []byte) ([]byte, error) {
	p, err := customerBillDocument(bill)
	if err != nil {
		return nil, err
	}
	if settings.SealAssetID > 0 {
		settings = settings.ForBillPages(p.PageCount())
		stamp, _, err := image.Decode(bytes.NewReader(seal))
		if err != nil || stamp.Bounds().Dx() <= 0 || stamp.Bounds().Dy() <= 0 {
			return nil, fmt.Errorf("账单公章图片无效")
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, stamp); err != nil {
			return nil, err
		}
		options := gofpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
		p.RegisterImageOptionsReader("bill-seal", options, &encoded)
		for _, placement := range settings.Placements {
			if placement.PageNumber < 1 || placement.PageNumber > p.PageCount() {
				return nil, fmt.Errorf("账单公章页码无效")
			}
			p.SetPage(placement.PageNumber)
			pageW, pageH := p.GetPageSize()
			const pointMM = 25.4 / 72.0
			x, y, width := placement.X*pointMM, placement.Y*pointMM, placement.Width*pointMM
			height := width * float64(stamp.Bounds().Dy()) / float64(stamp.Bounds().Dx())
			if x < 0 || y < 0 || width <= 0 || x+width > pageW || y+height > pageH {
				return nil, fmt.Errorf("账单公章位置超出页面")
			}
			p.ImageOptions("bill-seal", x, y, width, height, false, options, 0, "")
		}
		// gofpdf writes through its current page number; return to the last
		// page before closing so stamping an earlier page cannot truncate it.
		p.SetPage(p.PageCount())
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func sumIssuedReceived(lines []app.SettlementLineSummary) int64 {
	var total int64
	for _, line := range lines {
		total += line.IssuedReceivedCents
	}
	return total
}
