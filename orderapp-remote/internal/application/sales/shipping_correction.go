package sales

import (
	"context"
	"fmt"
	"strings"
)

type ShippingRecipient struct {
	ReceiverName    string `json:"receiver_name"`
	ReceiverPhone   string `json:"receiver_phone"`
	ReceiverAddress string `json:"receiver_address"`
	ReceiverCompany string `json:"receiver_company"`
}
type ShippingCorrection struct {
	ShippingRecipient
	OrderID     int64  `json:"order_id"`
	Version     string `json:"version"`
	TrackingNo  string `json:"tracking_no"`
	ActualCents int64  `json:"actual_cents"`
	BilledCents int64  `json:"billed_cents"`
}
type ShippingCorrectionCommand struct {
	ShippingRecipient
	Version        string `json:"version"`
	TrackingNo     string `json:"tracking_no"`
	RemoveTracking bool   `json:"remove_tracking"`
	Reason         string `json:"reason"`
}

func (c *ShippingCorrectionCommand) Validate() error {
	c.Reason = strings.TrimSpace(c.Reason)
	c.ReceiverName = strings.TrimSpace(c.ReceiverName)
	c.ReceiverPhone = strings.TrimSpace(c.ReceiverPhone)
	c.ReceiverAddress = strings.TrimSpace(c.ReceiverAddress)
	c.ReceiverCompany = strings.TrimSpace(c.ReceiverCompany)
	if strings.TrimSpace(c.Version) == "" || c.RemoveTracking && strings.TrimSpace(c.TrackingNo) == "" {
		return fmt.Errorf("请重新打开订单核对原运单")
	}
	if !CompleteOrderRecipient(c.ReceiverName, c.ReceiverPhone, c.ReceiverAddress) {
		return fmt.Errorf("请填写完整收件信息")
	}
	if c.Reason == "" {
		return fmt.Errorf("请填写更正原因")
	}
	return nil
}

type ShippingCorrectionRepository interface {
	ShippingCorrection(ctx context.Context, orderID int64) (ShippingCorrection, error)
	CorrectShipping(ctx context.Context, actor string, orderID int64, cmd ShippingCorrectionCommand) error
}

func (s *Service) ShippingCorrections() (ShippingCorrectionRepository, error) {
	r, ok := s.repo.(ShippingCorrectionRepository)
	if !ok {
		return nil, fmt.Errorf("寄件更正服务不可用")
	}
	return r, nil
}
