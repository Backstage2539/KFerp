package stock

import "testing"

func TestCustomerMaterialReceiptDoesNotCarryUnitCost(t *testing.T) {
	cases := []struct {
		name    string
		purpose string
		item    StockDocumentItemCommand
		want    float64
	}{
		{"customer material", PurposeCustomerReceipt, StockDocumentItemCommand{MaterialID: 1, QtyG: 10000, UnitCost: 9}, 0},
		{"customer finished goods", PurposeCustomerReceipt, StockDocumentItemCommand{ProductID: 2, SpecG: 500, QtyUnits: 5, UnitCost: 9}, 9},
		{"factory material", PurposeMaterialReceipt, StockDocumentItemCommand{MaterialID: 1, QtyG: 10000, UnitCost: 9}, 9},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := normalizeStockDocumentCommand(StockDocumentCommand{Purpose: tt.purpose, CustomerID: 7, Items: []StockDocumentItemCommand{tt.item}})
			if err != nil {
				t.Fatal(err)
			}
			if got := cmd.Items[0].UnitCost; got != tt.want {
				t.Fatalf("unit cost = %v, want %v", got, tt.want)
			}
		})
	}
}
