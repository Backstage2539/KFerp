package customerportal

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	production "orderapp/internal/application/production"
	stock "orderapp/internal/application/stock"
	dbproduction "orderapp/internal/infrastructure/postgres/production"
	dbstock "orderapp/internal/infrastructure/postgres/stock"
)

// Exercise the actual posting and execution paths in the isolated fixture.
// Neither release nor a reservation substitutes for a physical WIP transfer.
func assertProcessingUpstreamExecution(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, customer, beans, bag, powder, filter, stockedPowder int64) {
	t.Helper()
	toGrind := 6450 - stockedPowder
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	number := func(q string, a ...any) int64 {
		t.Helper()
		var n int64
		must(pool.QueryRow(ctx, fmt.Sprintf(q, schema), a...).Scan(&n))
		return n
	}
	// The minimal portal schema omits the order-resolution column used at receipt.
	_, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s.customer_stock_entitlements ADD COLUMN IF NOT EXISTS closed_qty BIGINT NOT NULL DEFAULT 0", schema))
	must(err)
	repo := dbproduction.NewRepository(pool, schema)
	shop := production.NewService(repo)
	inventory := stock.NewService(dbstock.NewRepository(pool, schema))
	grind := number("SELECT id FROM %s.work_orders WHERE output_material_id=$1", powder)
	pack := number("SELECT id FROM %s.work_orders WHERE output_type='product'")
	card := func(work int64) int64 { return number("SELECT id FROM %s.job_cards WHERE work_order_id=$1", work) }
	start := func(work int64, key string) error {
		t.Helper()
		p, err := shop.PreviewOperationStart(ctx, card(work))
		must(err)
		for _, material := range p.Materials {
			if material.OwnerCustomerID == customer && strings.HasPrefix(key, "early-") && material.AvailableQty != 0 {
				t.Fatalf("other lot available for %s: %+v", key, material)
			}
		}
		_, err = shop.StartJobCard(ctx, production.JobCardActionCommand{
			ID: p.JobCardID, RequestID: key, ExpectedVersion: p.Version, EmployeeID: 9, Operator: "test846",
			InputUnit: p.InputUnit, ActualInputQty: p.InputQty, Materials: p.Materials,
		})
		return err
	}
	expectBlocked := func(work int64, key string, shortage int64) {
		t.Helper()
		coverage, err := repo.GetWorkOrderWIPCoverage(ctx, work)
		must(err)
		if coverage.Status != "blocked" || coverage.ShortageG != shortage {
			t.Errorf("unreserved WIP counted for %s: %s shortage=%dg", key, coverage.Status, coverage.ShortageG)
		}
		if err := start(work, key); err == nil || !strings.Contains(err.Error(), "WIP") {
			t.Fatalf("expected WIP gate before %s, got %v", key, err)
		}
	}
	frozen := func(work int64) []production.StockEntryItemCommand {
		t.Helper()
		ok, items, err := repo.GetWorkOrderFrozenSourceIssueItems(ctx, work)
		must(err)
		if !ok {
			t.Fatal("missing frozen picking sources")
		}
		return items
	}
	// A same-owner WIP lot arriving after release cannot stand in for the
	// reserved beans or for the pending output of this particular grind.
	for _, material := range []int64{beans, powder, bag} {
		lot := fmt.Sprintf("unrelated-%d", material)
		g, n := int64(6450), int64(0)
		if material == bag {
			g, n = 0, 645
		}
		seedPortalProcessingMaterialStock(t, ctx, pool, schema, material, lot, g, n)
		_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE batch_code=$2", schema), customer, lot)
		must(err)
		_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batch_locations SET warehouse='wip' WHERE batch_code=$1", schema), lot)
		must(err)
	}
	expectBlocked(grind, "early-grind", toGrind)
	expectBlocked(pack, "early-pack", 6450)
	type transfer struct {
		owner, g, units int64
		from            string
	}
	transfers := map[int64]map[int64]transfer{
		grind: {beans: {customer, toGrind, 0, "raw_846"}},
		pack:  {bag: {customer, 0, 645, "raw_846"}, filter: {0, 0, 645, "raw_materials"}},
	}
	if stockedPowder > 0 {
		transfers[pack][powder] = transfer{customer, stockedPowder, 0, "raw_846"}
	}
	for work, want := range transfers {
		for _, i := range frozen(work) {
			if expected, ok := want[i.MaterialID]; !ok || i.BatchCode == "" || i.ToWarehouse != "wip" || expected != (transfer{i.OwnerCustomerID, i.QtyG, i.QtyUnits, i.FromWarehouse}) {
				t.Fatalf("wrong transfer %+v", i)
			}
			delete(want, i.MaterialID)
			_, err = inventory.CreateAndSubmitStockDocument(ctx, stock.StockDocumentCommand{
				Purpose: stock.PurposeMaterialTransferForManufacture, WorkOrderID: work, Operator: "test846",
				Items: []stock.StockDocumentItemCommand{{
					ItemType: i.ItemType, MaterialID: i.MaterialID, InventoryUnit: i.InventoryUnit, OwnerCustomerID: i.OwnerCustomerID,
					QtyG: i.QtyG, QtyUnits: i.QtyUnits, BatchCode: i.BatchCode, FromWarehouse: i.FromWarehouse, ToWarehouse: i.ToWarehouse,
				}},
			})
			must(err)
		}
		if len(want) != 0 || len(frozen(work)) != 0 {
			t.Fatal("missing or duplicate issue after transfer")
		}
	}
	expectBlocked(pack, "waiting-for-grind", toGrind)
	for _, work := range []int64{grind, pack} {
		must(start(work, fmt.Sprintf("start-%d", work)))
		p, err := shop.PreviewOperationCompletion(ctx, card(work))
		must(err)
		done := true
		cmd := production.JobCardActionCommand{
			ID: p.JobCardID, RequestID: fmt.Sprintf("done-%d", work), ExpectedVersion: p.Version, EmployeeID: 9, Operator: "test846",
			InputUnit: p.InputUnit, ActualInputQty: p.InputQty, OutputUnit: p.OutputUnit, ActualOutputQty: p.PlannedQty, ActualOutputPresent: true,
			FinishOperation: &done, ActualMinutes: 10, DifferenceReason: "按实际用料完工",
			ExecutionBatchID: number("SELECT COALESCE(max(id),0) FROM %s.production_execution_batches WHERE job_card_id=$1", p.JobCardID),
		}
		if p.ReportByMaterial {
			cmd.InputUnit = "kg"
			for _, in := range p.StartedInputs {
				for _, c := range in.Components {
					cmd.ComponentActuals = append(cmd.ComponentActuals, production.ComponentActual{ID: c.ID, Qty: c.RemainingQty})
				}
			}
		}
		_, err = shop.CompleteJobCard(ctx, cmd)
		must(err)
		if work == grind && number("SELECT COALESCE(sum(remaining_g),0) FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2 AND receipt_id=$3 AND supplier='production'", powder, customer, grind) != toGrind {
			t.Fatal("incorrect customer powder receipt")
		}
	}
	if number("SELECT count(*) FROM %s.material_batches WHERE batch_code LIKE 'unrelated-%%' AND (remaining_g=6450 OR remaining_units=645)") != 3 {
		t.Fatal("substituted unrelated customer stock")
	}
	if number("SELECT COALESCE(sum(remaining_units),0) FROM %s.stock_batches WHERE item_type='finished_product' AND owner_customer_id=$1", customer) != 645 {
		t.Fatal("incorrect customer finished receipt")
	}
}
