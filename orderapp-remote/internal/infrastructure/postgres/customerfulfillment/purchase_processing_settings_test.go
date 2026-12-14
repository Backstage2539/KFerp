package customerfulfillment

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerfulfillment"
	"testing"
)

func TestPurchaseProcessingSettingsPreserveOlderEditor(t *testing.T) {
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	repo := NewRepository(pool, schema)
	var id int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customers(name) VALUES('购豆加工测试') RETURNING id", schema)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	initial, err := repo.LoadFulfillmentSettings(ctx, id)
	if err != nil || initial.PurchaseProcessing.Enabled || initial.PurchaseProcessing.DefaultGrams != 10 {
		t.Fatalf("initial=%+v err=%v", initial, err)
	}
	initial.PurchaseProcessing.Label = "金丝虎"
	saved, err := repo.SaveFulfillmentSettings(ctx, app.SaveFulfillmentSettingsCommand{Settings: initial, Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	saved.PurchaseProcessing = nil
	if _, err = repo.SaveFulfillmentSettings(ctx, app.SaveFulfillmentSettingsCommand{Settings: saved, ExpectedRevision: saved.Revision, Actor: "legacy"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.LoadFulfillmentSettings(ctx, id)
	if err != nil || loaded.PurchaseProcessing.Label != "金丝虎" || loaded.PurchaseProcessing.Enabled {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
}
