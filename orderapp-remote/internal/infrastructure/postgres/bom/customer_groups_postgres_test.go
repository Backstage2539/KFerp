package bom

import (
	"fmt"
	"testing"

	app "orderapp/internal/application/bom"
)

func TestProductionBOMCustomerDirectoryAndDirectOutputOwner(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	repo := NewRepository(pool, schema)
	owner := int64(451)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customers VALUES(451,'孟也'),(452,'另一客户');
 INSERT INTO %[1]s.products(id,name,customer_id) VALUES(101,'成品',451),(102,'另一成品',452),(103,'厂品',0);
 INSERT INTO %[1]s.customer_product_catalog_nodes VALUES(10,451,9,0,0,'客户分组'),(11,451,9,5,0,'咖啡熟豆'),(12,452,9,0,0,'客户分组'),(13,452,9,5,0,'咖啡熟豆');
 INSERT INTO %[1]s.production_boms(code,name,output_type,output_product_id,specification_mode) VALUES('B1','已知','product',101,'spec_group'),('B2','同名分类','product',102,'spec_group'),('B3','厂品','product',103,'spec_group'),('B4','待核实','product',999,'spec_group');
 `, schema))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListProductionBomsFiltered(ctx, app.ProductionBomFilter{OwnerCustomerID: &owner})
	if err != nil || len(rows) != 1 || rows[0].OwnerName != "孟也" {
		t.Fatalf("scoped list: %+v %v", rows, err)
	}
	id := rows[0].ID
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, schema, "测试", id, 9, 5, &owner, 13); err == nil {
		t.Fatal("accepted another customer's sibling node")
	}
	if err = saveBusinessGroupAssignmentForProductionBomTx(ctx, tx, schema, "测试", id, 9, 5, &owner, 11); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, "UPDATE "+schema+".customer_product_catalog_nodes SET name='自定义熟豆' WHERE id=11")
	if err != nil {
		t.Fatal(err)
	}
	rows, err = repo.ListProductionBomsFiltered(ctx, app.ProductionBomFilter{OwnerCustomerID: &owner})
	if err != nil || len(rows) != 1 || rows[0].CustomerCatalogNodeID != 11 || rows[0].ClassificationPath != "客户分组 / 自定义熟豆" {
		t.Fatalf("renamed path: %+v %v", rows, err)
	}
	factory := int64(0)
	rows, err = repo.ListProductionBomsFiltered(ctx, app.ProductionBomFilter{OwnerCustomerID: &factory})
	if err != nil || len(rows) != 1 || rows[0].Code != "B3" {
		t.Fatalf("factory includes unknown output: %+v %v", rows, err)
	}
	rows, err = repo.ListProductionBoms(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Code == "B4" && r.OwnerName == "归属待确认" && r.OwnerCustomerID == nil {
			return
		}
	}
	t.Fatal("unknown legacy BOM not marked for review")
}
