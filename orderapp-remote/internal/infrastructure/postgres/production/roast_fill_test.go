package production

import (
	"context"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestRoastFillReviewProtectsFixedAndFollowsOriginalOrder(t *testing.T) {
	batch := app.RoastPreview{Options: []app.RoastOption{
		{TypeID: 1, Kind: "bean", ConsumptionG: 500, MinimumQty: 1},
		{TypeID: 2, Kind: "bean", ConsumptionG: 227, MinimumQty: 1},
		{TypeID: 3, Kind: "filter", ConsumptionG: 10, MinimumQty: 100},
		{TypeID: 4, Kind: "carton", BagsPerBox: 10, MinimumQty: 1, ParentTypeID: 3},
	}, Lines: []app.RoastLine{
		{RoastChoice: app.RoastChoice{TypeID: 1, Qty: 2}, UsedG: 1000},
		{RoastChoice: app.RoastChoice{TypeID: 3, Fill: true, Qty: 120, BoxTypeID: 4}, UsedG: 1200},
		{RoastChoice: app.RoastChoice{TypeID: 2, Qty: 1}, UsedG: 227},
	}}
	rows := roastFillReviews(batch, 2980)
	if len(rows) != 1 || rows[1].Qty != 175 || rows[1].RemainingG != 3 || rows[1].BoxQty != 17 || rows[1].LooseQty != 5 || !strings.Contains(rows[1].Message, "包材") {
		t.Fatalf("surplus %+v", rows)
	}
	low := roastFillReviews(batch, 2207)[1]
	if low.Qty != 0 || low.MaxQty != 98 || low.RemainingG != 980 || !strings.Contains(low.Message, "100") {
		t.Fatalf("minimum %+v", low)
	}
	batch.Options[3].MinimumQty = 15
	if box := roastFillReviews(batch, 2500)[1]; box.Qty != 0 || !strings.Contains(box.Message, "15 盒") {
		t.Fatalf("box minimum %+v", box)
	}
	batch.Lines[0].Fill = true
	batch.Options[3].MinimumQty = 1
	batch.Options[2].MinimumQty = 1
	rows = roastFillReviews(batch, 3491)
	if rows[0].Qty != 6 || rows[1].Qty != 26 || rows[1].RemainingG != 4 {
		t.Fatalf("order %+v", rows)
	}
	if batch.Lines[0].Qty != 2 || batch.Lines[1].Qty != 120 || batch.Lines[2].Qty != 1 {
		t.Fatal("changed original quantities")
	}
}

func TestRoastFillReviewStoredSeparately(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.processing_job_requests(id bigint PRIMARY KEY,roast_batch jsonb);
 INSERT INTO %[1]s.processing_job_requests VALUES(2,'{"actual_output_g":3525,"revision":"rev","lines":[{"work_order_type_id":1,"qty":6,"fill":true,"used_g":3000,"extra":"keep"}],"options":[{"work_order_type_id":1,"consumption_g":500,"minimum_qty":1,"kind":"bean"}]}'),(3,'{}')`, schema))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{2, 2, 3} {
		if err := refreshRoastFillTx(ctx, tx, schema, id, 3525); err != nil {
			t.Fatal(err)
		}
	}
	var ok bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT (roast_batch#>>'{lines,0,fill_review,qty}')='7' AND (roast_batch#>>'{lines,0,fill_review,remaining_g}')='25' AND (roast_batch#>>'{lines,0,qty}')='6' AND roast_batch#>>'{lines,0,extra}'='keep' AND roast_batch->>'revision'='rev' AND (SELECT roast_batch='{}' FROM %[1]s.processing_job_requests WHERE id=3) FROM %[1]s.processing_job_requests WHERE id=2`, schema)).Scan(&ok); err != nil || !ok {
		t.Fatal(err, ok)
	}
}
