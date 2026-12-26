package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestRoastSelectedQuantities(t *testing.T) {
	pool, schema, c := seedRoastExample(t)
	ctx := context.Background()
	r := NewRepository(pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.manufacturing_workstation_capacities(workstation_id,code,name,status,batch_size_qty,batch_size_unit,standard_minutes,cost_method,production_capacity,scheduling_mode) SELECT id,'small','3 kg','active',3000,'g',18,'time',1,'batch' FROM %[1]s.manufacturing_workstations WHERE name='咖啡烘焙'`, schema)); err != nil {
		t.Fatal(err)
	}
	set := func(data string) {
		t.Helper()
		c.RoastBatch = &app.RoastInput{}
		if err := json.Unmarshal([]byte(data), c.RoastBatch); err != nil {
			t.Fatal(err)
		}
		c.RoastBatch.Lines = []app.RoastChoice{{TypeID: c.WorkOrderTypeID, Fill: true}}
	}
	for _, invalid := range []string{
		`{"input_g":3000,"custom_g":3000}`, `{"input_g":2999,"custom_g":2999}`, `{"input_g":4000,"custom_g":0}`,
		`{"input_g":4000,"preset_g":[3000],"custom_g":1000}`, `{"input_g":4000,"preset_g":[4000],"custom_g":-1}`,
	} {
		set(invalid)
		if _, e := r.PreviewProcessingRequest(ctx, c); e == nil || !strings.Contains(e.Error(), "大于") || !strings.Contains(e.Error(), "3 kg") {
			t.Fatalf("expected strict minimum for %s, got %v", invalid, e)
		}
		if _, e := r.CreateProcessingRequest(ctx, c); e == nil {
			t.Fatal("accepted", invalid)
		}
	}
	for _, bad := range []string{
		`{"input_g":3500}`, `{"input_g":4000,"preset_g":[3000]}`, `{"input_g":4000,"preset_g":[2000,2000]}`,
		`{"input_g":6000,"preset_g":[3000,3000]}`, `{"input_g":4000,"custom_g":3500}`, `{"input_g":0,"custom_g":4000}`,
		`{"input_g":9223372036854775807,"custom_g":9223372036854775807}`,
	} {
		set(bad)
		if _, e := r.PreviewProcessingRequest(ctx, c); e == nil {
			t.Fatal("accepted bad quantity", bad)
		}
	}
	for _, tc := range []struct {
		data string
		want int64
	}{
		{`{"input_g":3000}`, 2400},
		{`{"input_g":3001,"custom_g":3001}`, 2400},
		{`{"input_g":7000,"preset_g":[3000,4000]}`, 5600},
		{`{"input_g":10500,"preset_g":[3000,4000],"custom_g":3500}`, 8400},
	} {
		set(tc.data)
		v, err := r.PreviewProcessingRequest(ctx, c)
		if err != nil || v.RoastBatch == nil || v.RoastBatch.OutputG != tc.want || v.RoastBatch.Lines[0].Qty != tc.want/500 {
			t.Fatalf("%s: preview %+v %v", tc.data, v.RoastBatch, err)
		}
	}
	set(`{"input_g":4000}`)
	orig, e := r.PreviewProcessingRequest(ctx, c)
	if e != nil {
		t.Fatal(e)
	}
	set(`{"input_g":4000,"custom_g":4000}`)
	c.RoastBatch.Revision = orig.RoastBatch.Revision
	if _, e = r.CreateProcessingRequest(ctx, c); e == nil {
		t.Fatal("custom must not reuse a preset preview")
	}
	set(`{"input_g":3500,"custom_g":3500}`)
	v, e := r.PreviewProcessingRequest(ctx, c)
	if e != nil || !v.CanSubmit || v.PricingQuote.TotalAmount != 40 || v.RoastBatch.RemainingG != 300 {
		t.Fatal("custom", v.RoastBatch, e)
	}
	c.RoastBatch.Revision = v.RoastBatch.Revision
	job, e := r.CreateProcessingRequest(ctx, c)
	if e != nil {
		t.Fatal(e)
	}
	var input, custom, plan int64
	if e = pool.QueryRow(ctx, fmt.Sprintf(`SELECT sum(m.reserved_g), (r.roast_batch->>'custom_g')::bigint,(r.roast_plan->>'custom_g')::bigint FROM %[1]s.processing_job_requests r JOIN %[1]s.customer_processing_material_reservations m ON m.request_id=r.id WHERE r.id=$1 GROUP BY r.id`, schema), job.ID).Scan(&input, &custom, &plan); e != nil || input != 3500 || custom != 3500 || plan != 3500 {
		t.Fatal(input, custom, plan, e)
	}
}
