package productspecmigration

import (
	"fmt"
	"strings"
	"testing"
)

func TestProductionComponentIdentityTriggerUsesTypedFields(t *testing.T) {
	ctx, pool, schema := newLegacyChildGuardTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.products(id) VALUES(42);
 INSERT INTO %[1]s.production_boms(id,output_type,output_product_id,status) VALUES(10,'product',42,'active');
 INSERT INTO %[1]s.production_bom_versions(id,bom_id,status) VALUES(11,10,'archived'),(12,10,'published');
 INSERT INTO %[1]s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('product',42,10,12,true);
 INSERT INTO %[1]s.production_bom_specs(id,bom_id) VALUES(100,10);
 INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id) VALUES(110,11,100),(115,11,100),(120,12,100);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	componentTables := []string{"work_order_dependencies", "work_order_material_reservations", "work_order_material_reservation_batches"}
	for _, table := range componentTables {
		_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.%[2]s(id bigint primary key,component_type text,component_id bigint,component_bom_spec_id bigint default 0,component_bom_variant_id bigint default 0,bom_spec_id bigint default 0,bom_variant_id bigint default 0);
  INSERT INTO %[1]s.%[2]s VALUES(90,'product',42,100,110,0,0),(91,'product',42,0,0,100,110);`, schema, table))
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := EnsureAuthorityProjection(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	for _, table := range componentTables {
		t.Run(table, func(t *testing.T) {
			exec := func(q string) error { _, err := pool.Exec(ctx, fmt.Sprintf(q, schema+"."+table)); return err }
			for _, q := range []string{
				"INSERT INTO %s(id,component_type,component_id,component_bom_spec_id,component_bom_variant_id) VALUES(1,'product',42,100,120)",
				"INSERT INTO %s(id,component_type,component_id,bom_spec_id,bom_variant_id) VALUES(2,'product',42,100,120)",
				"INSERT INTO %s(id,component_type,component_id) VALUES(3,'material',42)",
				"UPDATE %s SET component_bom_spec_id=component_bom_spec_id WHERE id IN(90,91)",
			} {
				if err := exec(q); err != nil {
					t.Fatal(q, err)
				}
			}
			var synced int
			if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.%s WHERE component_bom_spec_id=bom_spec_id AND component_bom_variant_id=bom_variant_id AND component_bom_spec_id=100", schema, table)).Scan(&synced); err != nil || synced != 4 {
				t.Fatalf("typed/compatible rows=%d error=%v", synced, err)
			}
			for _, example := range []struct{ sql, want string }{
				{"INSERT INTO %s(id,component_type,component_id) VALUES(4,'product',42)", "bom_spec_id_required"},
				{"INSERT INTO %s VALUES(5,'product',42,100,999,100,120)", "conflicting_component_bom_identity"},
				{"UPDATE %s SET component_bom_variant_id=110 WHERE id=1", "bom_variant_not_current"},
				{"UPDATE %s SET bom_variant_id=115 WHERE id=2", "bom_variant_not_current"},
				{"INSERT INTO %s(id,component_type,component_id,component_bom_spec_id,component_bom_variant_id) VALUES(6,'product',42,101,120)", "bom_spec_not_published"},
			} {
				if err := exec(example.sql); err == nil || !strings.Contains(err.Error(), example.want) || !strings.Contains(err.Error(), "23514") {
					t.Fatalf("expected %s: %s: %v", example.want, example.sql, err)
				}
			}
		})
	}
}
