package sales

import (
	"strings"
	"testing"
)

func TestOrderReviewExplicitCashAndVersion(t *testing.T) {
	n := int64(0)
	item := OrderFinanceDecision{OrderID: 341, EditRevision: "v1", ActualCents: &n}
	cmd := OrderFinanceCommand{Action: "confirm", Actor: "accountant", Items: []OrderFinanceDecision{item}}
	if err := cmd.Validate(); err != nil {
		t.Fatal(err)
	}
	cmd.Items = append(cmd.Items, item)
	if cmd.Validate() == nil {
		t.Fatal("duplicate order")
	}
	cmd.Items = cmd.Items[:1]
	cmd.Items[0].ActualCents = nil
	if cmd.Validate() == nil {
		t.Fatal("unknown amount must not be treated as zero or paid")
	}
	cmd.Action = "approve"
	cmd.Items[0].ActualCents = &n
	if cmd.Validate() == nil {
		t.Fatal("approval without correction id")
	}
	cmd.Items[0].CorrectionID = 1
	cmd.Items[0].EditRevision = " "
	if cmd.Validate() == nil {
		t.Fatal("no version")
	}
	cmd.Items[0].EditRevision = "v1"
	cmd.Action = "adjust"
	if cmd.Validate() == nil {
		t.Fatal("adjustment without reason")
	}
	cmd.Items[0].Note = strings.Repeat("字", 20)
	if err := cmd.Validate(); err != nil {
		t.Fatal(err)
	}
}
