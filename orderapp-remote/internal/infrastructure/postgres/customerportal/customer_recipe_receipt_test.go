package customerportal

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sales "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/customerstock"
	pc "orderapp/internal/infrastructure/postgres/productcreator"
	salespg "orderapp/internal/infrastructure/postgres/sales"
)

// The factory sale uses the ordinary retained order and receipt allocation.
// Inventory below represents the production receipt immediately before reclassification.
func receiveRecipeTestSale(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, owner, product, material, employee int64) string {
	t.Helper()
	if err := customerstock.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE %s.products SET product_kind='green_bean',visibility='public',unit_rule_override_json='{\"default_sales_unit\":\"kg\",\"inventory_unit\":\"kg\",\"unit_conversion_json\":{\"kg\":{\"kg\":1}}}' WHERE id=$1", product)
	exec("INSERT INTO %s.sources(name) VALUES('留厂购豆')")
	exec("INSERT INTO %s.order_types(name) VALUES('留厂购豆')")
	exec("UPDATE %[1]s.customers SET responsible_employee_id=$2,default_source_id=(SELECT id FROM %[1]s.sources WHERE name='留厂购豆'),default_order_type_id=(SELECT id FROM %[1]s.order_types WHERE name='留厂购豆') WHERE id=$1", owner, employee)
	var spec, variant int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT v.bom_spec_id,v.id FROM %[1]s.production_bom_version_variants v JOIN %[1]s.production_bom_output_bindings b ON b.bom_version_id=v.version_id AND b.output_type='product' AND b.is_default WHERE b.output_id=$1", schema), product).Scan(&spec, &variant); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE %s.production_bom_specs SET inventory_unit='kg' WHERE id=$1", spec)
	exec("UPDATE %s.production_bom_version_variants SET inventory_unit='kg',logistics_weight_g=0 WHERE id=$1", variant)
	if err := pc.NewRepository(pool, schema).BindGreenReceiptMaterial(ctx, owner, product, material, "仓库"); err != nil {
		t.Fatal(err)
	}
	exec("CREATE TABLE IF NOT EXISTS %s.order_audit_logs(id bigserial,order_id bigint,actor text,field text,old_value text,new_value text,changed_at timestamptz default now())")
	price := 30.0
	sale, err := salespg.NewRepository(pool, schema).SaveOrder(ctx, sales.SaveOrderCommand{CustomerID: owner, PayStatusID: 1, ShipStatusID: 1, OrderDate: time.Now(), DocumentDate: time.Now(), DeliveryMode: "customer_stock", DeliveryWarehouseCode: "C-RAW", Actor: fmt.Sprint("employee:", employee), Items: []sales.OrderItemCommand{{ProductID: &product, Name: "生豆", Units: 20, BomSpecID: spec, BomVariantID: variant, SalesUnit: "kg", ManualPrice: &price}}})
	if err != nil {
		t.Fatal("留厂销售", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_loose_g) VALUES($1,$2,$3,0,'C-RAW',$4,20000)", schema), product, spec, variant, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.stock_batches(batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,qty_g,remaining_g,quality_status) VALUES('SOLD-20','finished_product',$1,'生豆',$2,$3,0,$4,20000,20000,'passed')", schema), product, spec, variant, owner); err != nil {
		t.Fatal(err)
	}
	if err = customerstock.ReceiveProductionTx(ctx, tx, schema, 807, product, spec, variant, 0, 0, "sale-20", "SOLD-20", "C-RAW", sale.OrderNo, "仓库", 20000); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var batch string
	err = pool.QueryRow(ctx, fmt.Sprintf("SELECT batch_code FROM %s.material_batches WHERE owner_customer_id=$1 AND material_id=$2 AND strpos(note,$3)>0", schema), owner, material, sale.OrderNo).Scan(&batch)
	if err != nil {
		t.Fatal("购豆批次追溯至销售单", err)
	}
	return batch
}
