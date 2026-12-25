package customerfulfillment

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/materials"
)

func TestCustomerMaterialLedgerFollowsOnlyProvenOwnershipMigrations(t *testing.T) {
	pool, schema, repo := inventoryScopeFixture(t)
	ctx := context.Background()
	if err := materials.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
		INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual) VALUES
			('A-RAW','客户甲原料仓','raw',501,false),('B-RAW','客户乙原料仓','raw',502,true),('PUBLIC','公共仓','raw',0,false);
		INSERT INTO %[1]s.materials(id,code,name,kind,owner_customer_id) VALUES
			(8,'OLD','同名生豆','bean',0),(66,'OTHER-OLD','同名生豆','bean',0),
			(77,'NEW','同名生豆','bean',501),(78,'OTHER-NEW','同名生豆','bean',501),(79,'B-NEW','同名生豆','bean',502);
		INSERT INTO %[1]s.material_batches(id,batch_code,material_id,owner_customer_id,qty_g,remaining_g) VALUES
			(45,'MB-045',77,501,10000,3500),(59,'MB-059',77,501,1000,1000),(46,'MB-046',78,501,1000,1000),
			(47,'MB-B',79,502,1000,1000),(48,'RETAINED',8,501,1000,1000),(49,'NO-MANIFEST',77,501,1000,1000);
		INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)
			SELECT id,batch_code,material_id,CASE WHEN owner_customer_id=501 THEN 'A-RAW' ELSE 'B-RAW' END,remaining_g FROM %[1]s.material_batches WHERE id IN (45,59,46,47,48,49);
		INSERT INTO %[1]s.material_owner_migrations(id,source_material_id,target_material_id,owner_customer_id,status)
			VALUES(1,8,77,501,'applied'),(2,66,78,501,'applied'),(3,8,79,502,'applied');
		INSERT INTO %[1]s.material_owner_migration_batches(migration_id,material_batch_id,batch_code,source_material_id,target_material_id,owner_customer_id)
			VALUES(1,45,'MB-045',8,77,501),(1,59,'MB-059',8,77,501),(2,46,'MB-046',66,78,501),(3,47,'MB-B',8,79,502);
		INSERT INTO %[1]s.stock_ledger_entries(id,item_type,item_id,warehouse,owner_customer_id,source_doc_type,source_doc_id,source_batch_code,qty_change_g,qty_after_g) VALUES
			(101,'material',8,'A-RAW',501,'stock_entry',701,'MB-045',10000,90000),
			(102,'material',8,'A-RAW',501,'stock_entry',702,'MB-045',-6500,83500),
			(103,'material',8,'A-RAW',501,'stock_entry',703,'MB-059',1000,84500),
			(104,'material',66,'A-RAW',501,'stock_entry',704,'MB-046',1000,1000),
			(105,'material',8,'A-RAW',501,'stock_entry',705,'RETAINED',1000,1000),
			(106,'material',77,'A-RAW',501,'stock_entry',706,'MB-059',500,2000),
			(107,'material',8,'B-RAW',502,'stock_entry',707,'MB-B',1000,1000),
			(108,'material',8,'PUBLIC',501,'stock_entry',708,'MB-045',900,900),
			(109,'material',8,'A-RAW',0,'stock_entry',709,'MB-045',900,900),
			(110,'material',66,'A-RAW',501,'stock_entry',710,'MB-045',800,800),
			(111,'material',8,'A-RAW',501,'stock_entry',711,'NO-MANIFEST',700,700),
			(112,'material',8,'A-RAW',501,'stock_entry',712,'',600,600),
			(113,'material',8,'A-RAW',502,'stock_entry',713,'MB-045',500,500);
		UPDATE %[1]s.warehouses SET is_virtual=true WHERE code='A-RAW';
	`)
	checkIDs := func(owner, item int64, want ...int64) {
		t.Helper()
		rows, err := repo.ListCustomerAssetInventoryLedger(ctx, app.CustomerAssetInventoryLedgerQuery{CustomerID: owner, InventoryType: "green_bean", ItemID: item, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, row := range rows {
			got = append(got, row.ID)
			switch row.ID {
			case 102:
				if row.QuantityDelta != -6.5 || row.Unit != "kg" || row.SourceID != 702 || row.BatchNo != "MB-045" || row.WarehouseCode != "A-RAW" || row.BalanceAfter != nil {
					t.Errorf("migrated source movement = %+v", row)
				}
			case 106:
				if row.BalanceAfter == nil || *row.BalanceAfter != 2 {
					t.Errorf("native movement lost its posted balance: %+v", row)
				}
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("owner %d material %d ledger IDs = %v, want %v", owner, item, got, want)
		}
	}
	checkIDs(501, 77, 106, 103, 102, 101)
	checkIDs(501, 78, 104)
	checkIDs(501, 8, 105)
	checkIDs(501, 66)
	checkIDs(502, 79, 107)
	checkIDs(502, 77)
	checkIDs(501, 79)

	// A stale or contradictory migration manifest cannot establish a batch's identity.
	exec(`UPDATE %[1]s.material_owner_migrations SET status='rolled_back' WHERE id=1`)
	checkIDs(501, 77, 106)
	exec(`UPDATE %[1]s.material_owner_migrations SET status='applied' WHERE id=1;
		UPDATE %[1]s.material_owner_migration_batches SET batch_code='MB-045' WHERE material_batch_id=59`)
	checkIDs(501, 77, 106)
	exec(`UPDATE %[1]s.material_owner_migration_batches SET batch_code='MB-059' WHERE material_batch_id=59;
		UPDATE %[1]s.material_batches SET owner_customer_id=502 WHERE id=45`)
	checkIDs(501, 77, 106, 103)
	exec(`UPDATE %[1]s.material_owner_migration_batches SET target_material_id=78 WHERE material_batch_id=59`)
	checkIDs(501, 77, 106)

	// Older installations without a migration manifest still return directly posted movements.
	exec(`DROP TABLE %[1]s.material_owner_migration_batches`)
	checkIDs(501, 77, 106)
	exec(`DROP TABLE %[1]s.material_owner_migrations`)
	checkIDs(501, 77, 106)
}
