package sales

import "testing"

func TestShippingCorrectionRequiresOriginalTicketAndRecipient(t *testing.T) {
	c := ShippingCorrectionCommand{Version: "v", Reason: "信息有误", RemoveTracking: true,
		ShippingRecipient: ShippingRecipient{ReceiverName: "张三", ReceiverAddress: "测试路", ReceiverPhone: "13900000000"}}
	if c.Validate() == nil {
		t.Fatal("cannot detach without identifying the original ticket")
	}
	c.TrackingNo = "SF01"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.RemoveTracking = false
	c.TrackingNo = ""
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.ReceiverAddress = "  "
	if c.Validate() == nil {
		t.Fatal("blank address accepted")
	}
}
