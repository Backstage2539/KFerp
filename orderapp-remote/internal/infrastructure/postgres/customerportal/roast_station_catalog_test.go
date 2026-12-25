package customerportal

import (
	"context"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	"testing"
)

func TestProcessingMinimumStationCatalog(t *testing.T) {
	pool, schema, _ := seedRoastExample(t)
	rows, err := manufacturing.NewRepository(pool, schema).ListProcessingSpecs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []manufacturing.ProcessingSpec{
		{Kind: "bean", WeightG: 500, Unit: "袋"},
		{Kind: "bean", WeightG: 227, Unit: "袋"},
		{Kind: "filter", WeightG: 10, Unit: "袋"},
		{Kind: "carton", WeightG: 10, BagsPerBox: 10, Unit: "盒"},
	} {
		found := false
		for _, row := range rows {
			if row.OperationID <= 0 || row.BomSpecID <= 0 {
				continue
			}
			row.BomSpecID = 0
			if row.ProcessingSpec == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %+v among %+v", want, rows)
		}
	}
}
