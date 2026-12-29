package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"orderapp/internal/infrastructure/postgres/orderbeans"
	salesrepo "orderapp/internal/infrastructure/postgres/sales"
)

func TestSingleTablePublicationOrderCatalogAndUsage(t *testing.T) {
	pool, schema := newOrderAPITestDB(t)
	ctx := context.Background()
	seedOrderAPITestData(t, ctx, pool, schema)
	seedOrderAPIBOMSpecIdentity(t, ctx, pool, schema)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
  INSERT INTO %[1]s.bean_list_publications(id,list_type,version_no,classification_template_id,config_json,published_at,owner_type,owner_key,content_json)
  SELECT id, 'commercial', release, 56,
  jsonb_build_object('publication_batch',jsonb_build_object('release_id',release,'table_key',key,'table_name',key,'is_default_table',key='a','single_table',single,'default_table_key',CASE WHEN single THEN 'a' ELSE '' END)),
  '2030-01-01 00:00:00+00'::timestamptz + age*interval '1 second', owner, ownerkey,
  jsonb_build_object('price_rows',jsonb_build_array(jsonb_build_object('product_id',7,'bom_spec_id',9001,'bom_variant_id',9101,'min_qty',1,'final_unit_price',id,'price_unit','袋','inventory_unit','袋','quantity_basis','sales_spec_count')))
  FROM (VALUES
    (131,'prior','removed',false,1,'official',''),
    (132,'base','a',false,2,'official',''),
    (133,'base','b',false,2,'official',''),
    (134,'base','c',false,2,'official',''),
    (135,'next','b',true,3,'official',''),
    (136,'latest','c',true,4,'official',''),
    (137,'foreign','a',true,5,'customer','4')
  ) AS src(id,release,key,single,age,owner,ownerkey)`, schema))
	e := newOrderAPITestEcho(pool, schema)
	for _, tc := range []struct {
		query   string
		want    int64
		updated bool
	}{
		{"", 132, false}, {"&selected_price_table_ids=135", 135, false}, {"&selected_price_table_ids=133", 135, true},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/order/catalog?customer_id=3"+tc.query, nil))
		var result struct {
			Updated  bool    `json:"catalog_updated"`
			Selected []int64 `json:"selected_price_table_ids"`
			Tables   []struct {
				ID        int64
				IsDefault bool `json:"is_default"`
				Current   bool `json:"current_table"`
			} `json:"price_table_options"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != http.StatusOK {
			t.Errorf("catalog %q: %d %s", tc.query, rec.Code, rec.Body.String())
			continue
		}
		var ids, defaults []int64
		for _, row := range result.Tables {
			if !row.Current {
				t.Errorf("current member %d lacks current_table", row.ID)
			}
			ids = append(ids, row.ID)
			if row.IsDefault {
				defaults = append(defaults, row.ID)
			}
		}
		slices.Sort(ids)
		if !slices.Equal(ids, []int64{132, 135, 136}) || !slices.Equal(defaults, []int64{132}) || !slices.Equal(result.Selected, []int64{tc.want}) || result.Updated != tc.updated {
			t.Errorf("query %q: ids=%v defaults=%v selected=%v updated=%v", tc.query, ids, defaults, result.Selected, result.Updated)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, id := range []int64{131, 132, 133, 134, 135, 136, 137} {
		ok, err := salesrepo.IsCurrentOrderPriceTableTx(ctx, tx, schema, 3, id, "commercial")
		if err != nil || ok != (id == 132 || id == 135 || id == 136) {
			t.Errorf("current publication %d=%v err=%v", id, ok, err)
		}
	}
	for requested, want := range map[int64]int64{0: 132, 133: 133, 137: 0} {
		usage, err := orderbeans.ResolveUsageForPublication(ctx, tx, schema, 3, 7, "commercial", requested)
		if err != nil || usage.PublicationID != want {
			t.Errorf("usage for %d = %d want %d err=%v", requested, usage.PublicationID, want, err)
		}
	}
}
