package costing

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	appcosting "orderapp/internal/application/costing"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func namedBatchPostgres(t *testing.T) (Repository, context.Context) {
	t.Helper()
	if os.Getenv("KF_RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("disposable PostgreSQL integration")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("pr635_%d", time.Now().UnixNano())
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); pool.Close() })
	data, err := os.ReadFile("schema.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	start := strings.Index(src, "CREATE TABLE IF NOT EXISTS %[1]s.bean_list_publications (")
	end := start + strings.Index(src[start:], "\n);") + 4
	ddl := strings.ReplaceAll(src[start:end], "%[1]s", schema)
	ddl += `; CREATE TABLE ` + schema + `.audit_logs(id BIGSERIAL PRIMARY KEY,actor TEXT,entity_type TEXT,entity_id BIGINT,action TEXT,field TEXT,old_value TEXT,new_value TEXT,meta JSONB);`
	ddl += `CREATE TABLE ` + schema + `.customer_order_price_table_bindings(publication_id BIGINT,usage_code TEXT);`
	ddl += `ALTER TABLE ` + schema + `.bean_list_publications ADD CONSTRAINT test_reject CHECK (content_json->>'reject' IS DISTINCT FROM 'yes');`
	if _, err = pool.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	return NewRepository(pool, schema), ctx
}

func postgresBatchCommands() []appcosting.PublishBeanListCommand {
	rows := []appcosting.PublishBeanListCommand{}
	for i := 1; i <= 3; i++ {
		cfg := map[string]any{}
		appcosting.SetBeanListBatchMetadata(cfg, appcosting.PublicationTableMetadata{TableKey: fmt.Sprint(i), TableName: fmt.Sprintf("规格%d", i), IsDefaultTable: i == 1})
		rows = append(rows, appcosting.PublishBeanListCommand{ListType: "commercial", PublicationPurpose: "factory_supply", OwnerType: "official", Version: "V3.0.6", Config: cfg, Content: map[string]any{}, Actor: "pr635-test"})
	}
	return rows
}

func TestNamedPriceTableBatchPostgresAtomicDefaultAndLifecycle(t *testing.T) {
	r, ctx := namedBatchPostgres(t)
	bad := postgresBatchCommands()
	bad[2].Content["reject"] = "yes"
	if _, err := r.SaveBeanListBatch(ctx, bad, true); err == nil {
		t.Fatal("expected failing third insert")
	}
	for _, table := range []string{"bean_list_publications", "audit_logs"} {
		var n int
		if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+"."+table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("rollback %s=%d err=%v", table, n, err)
		}
	}
	rows, err := r.SaveBeanListBatch(ctx, postgresBatchCommands(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Version != "V3.0.6" || row.ReleaseID != rows[0].ReleaseID || row.ReleaseID == "" {
			t.Fatalf("batch=%+v", rows)
		}
	}
	query := appcosting.BeanListPublicationQuery{PublicationPurpose: "factory_supply", OwnerType: "official", ListType: "commercial"}
	current, err := r.PublishedBeanList(ctx, query)
	if err != nil || current.ID != rows[0].ID {
		t.Fatalf("default=%+v err=%v", current, err)
	}
	if err := r.WithdrawBeanList(ctx, appcosting.WithdrawBeanListCommand{ID: rows[1].ID, PublicationPurpose: "factory_supply", OwnerType: "official", Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".bean_list_publications WHERE status='withdrawn'").Scan(&n); err != nil || n != 3 {
		t.Fatalf("withdraw=%d err=%v", n, err)
	}
	archive := appcosting.ArchiveBeanListPublicationsCommand{IDs: []int64{rows[0].ID}, PublicationPurpose: "factory_supply", OwnerType: "official", Actor: "test"}
	if err := r.ArchiveBeanListPublications(ctx, archive); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".bean_list_publications WHERE status='archived'").Scan(&n); err != nil || n != 3 {
		t.Fatalf("archive=%d err=%v", n, err)
	}
	if err := r.UnarchiveBeanListPublications(ctx, archive); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".bean_list_publications WHERE status='withdrawn'").Scan(&n); err != nil || n != 3 {
		t.Fatalf("restore=%d err=%v", n, err)
	}
}

func TestNamedPriceTableBatchPostgresConcurrentVersionAllocation(t *testing.T) {
	r, ctx := namedBatchPostgres(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	versions := map[string]bool{}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, err := r.SaveBeanListBatch(ctx, postgresBatchCommands(), true)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if versions[rows[0].Version] {
				t.Errorf("duplicate version %s", rows[0].Version)
			}
			versions[rows[0].Version] = true
			for _, row := range rows {
				if row.Version != rows[0].Version {
					t.Error("split version")
				}
			}
		}()
	}
	wg.Wait()
	if len(versions) != 4 {
		t.Fatalf("versions=%v", versions)
	}
}

func TestSingleTablePublicationPostgres(t *testing.T) {
	r, ctx := namedBatchPostgres(t)
	save := func(commands []appcosting.PublishBeanListCommand) []appcosting.BeanListPublication {
		t.Helper()
		rows, err := r.SaveBeanListBatch(ctx, commands, true)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	save(postgresBatchCommands())
	full := save(postgresBatchCommands()[:2])
	publishSingle := func(index int, def string) appcosting.BeanListPublication {
		cmd := postgresBatchCommands()[index]
		meta := cmd.Config["publication_batch"].(map[string]any)
		meta["single_table"], meta["default_table_key"] = true, def
		meta["is_default_table"] = meta["table_key"] == def
		return save([]appcosting.PublishBeanListCommand{cmd})[0]
	}
	updated := publishSingle(1, "1")
	if updated.ReleaseID == full[0].ReleaseID {
		t.Fatal("independent release required")
	}
	var auditCount, publicationCount int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".bean_list_publications").Scan(&publicationCount); err != nil || publicationCount != 6 {
		t.Fatalf("new single publication count=%d err=%v", publicationCount, err)
	}
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".audit_logs WHERE action='publish' AND entity_id=$1 AND meta->>'single_table'='true' AND meta->>'default_table_key'='1' AND meta->>'table_key'='2'", updated.ID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Errorf("audit count=%d err=%v", auditCount, err)
	}
	query := appcosting.BeanListPublicationQuery{OwnerType: "official", PublicationPurpose: "factory_supply", ListType: "commercial"}
	check := func(def, other appcosting.BeanListPublication) {
		t.Helper()
		page, err := r.ListBeanListPublicationSummaries(ctx, appcosting.BeanListPublicationSummaryQuery{BeanListPublicationQuery: query, Page: 1, PageSize: 5, Search: "not-matching"})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(page)
		var data struct {
			CurrentTables []appcosting.BeanListPublicationSummary `json:"current_tables"`
		}
		if err = json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		if len(data.CurrentTables) != 2 || page.Current == nil || page.Current.ID != def.ID {
			t.Errorf("expected %d default, %d sibling, got %s", def.ID, other.ID, raw)
		}
		ids := map[int64]string{def.ID: def.ReleaseID, other.ID: other.ReleaseID}
		for _, row := range data.CurrentTables {
			if row.IsDefaultTable != (row.ID == def.ID) || row.ReleaseID != ids[row.ID] {
				t.Errorf("current table=%+v", row)
			}
			delete(ids, row.ID)
		}
		current, err := r.PublishedBeanList(ctx, query)
		if err != nil || current == nil || current.ID != def.ID {
			t.Errorf("current=%+v want=%d err=%v", current, def.ID, err)
		}
		sources, err := r.ListBeanListPriceSources(ctx, appcosting.BeanListPublicationQuery{OwnerType: "customer", OwnerKey: "123", PublicationPurpose: "factory_supply", ListType: "commercial"})
		if err != nil || len(sources) != 1 || sources[0].ID != def.ID {
			t.Errorf("sources=%+v want=%d err=%v", sources, def.ID, err)
		}
	}
	check(full[0], updated)
	if err := r.ArchiveBeanListPublications(ctx, appcosting.ArchiveBeanListPublicationsCommand{IDs: []int64{full[1].ID}, PublicationPurpose: "factory_supply", OwnerType: "official", Actor: "test"}); err == nil {
		t.Fatal("archiving old sibling would also archive a current table")
	}
	switched := publishSingle(0, "2")
	check(updated, switched)
	if err := r.WithdrawBeanList(ctx, appcosting.WithdrawBeanListCommand{ID: switched.ID, PublicationPurpose: "factory_supply", OwnerType: "official", Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	check(full[0], updated)
}

func TestSingleTableLegacyKeyAndScopePostgres(t *testing.T) {
	r, ctx := namedBatchPostgres(t)
	var id int64
	err := r.pool.QueryRow(ctx, "INSERT INTO "+r.schema+".bean_list_publications (list_type,version_no,status,owner_type,classification_template_id) VALUES ('commercial','V2.0.1','published','official',56) RETURNING id").Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	legacyKey := fmt.Sprintf("legacy:%d", id)
	cmd := postgresBatchCommands()[0]
	cmd.ClassificationTemplateID = 56
	config := cmd.Config["publication_batch"].(map[string]any)
	config["single_table"], config["default_table_key"], config["is_default_table"] = true, legacyKey, false
	save := func(cmd appcosting.PublishBeanListCommand) appcosting.BeanListPublication {
		t.Helper()
		rows, err := r.SaveBeanListBatch(ctx, []appcosting.PublishBeanListCommand{cmd}, true)
		if err != nil {
			t.Fatal(err)
		}
		return rows[0]
	}
	first := save(cmd)
	query := appcosting.BeanListPublicationSummaryQuery{BeanListPublicationQuery: appcosting.BeanListPublicationQuery{OwnerType: "official", PublicationPurpose: "factory_supply", ListType: "commercial", ClassificationTemplateID: 56}, Page: 1, PageSize: 5}
	check := func() {
		t.Helper()
		page, err := r.ListBeanListPublicationSummaries(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.CurrentTables) != 2 || page.Current == nil || page.Current.TableKey != legacyKey || page.Current.ID != id {
			t.Fatalf("current=%+v tables=%+v", page.Current, page.CurrentTables)
		}
	}
	check()
	other := cmd
	other.OwnerType, other.OwnerKey = "customer", "42"
	save(other)
	other = cmd
	other.ClassificationTemplateID = 57
	save(other)
	save(cmd)
	archive := appcosting.ArchiveBeanListPublicationsCommand{IDs: []int64{first.ID}, PublicationPurpose: "factory_supply", OwnerType: "official", Actor: "test"}
	if err := r.ArchiveBeanListPublications(ctx, archive); err != nil {
		t.Fatal(err)
	}
	if err := r.UnarchiveBeanListPublications(ctx, archive); err != nil {
		t.Fatal(err)
	}
	row, err := r.LoadBeanListPublication(ctx, query.BeanListPublicationQuery, first.ID)
	if err != nil || row == nil || row.IsDefaultTable || !row.SingleTable || row.DefaultTableKey != legacyKey {
		t.Fatalf("restored row=%+v err=%v", row, err)
	}
	check()
}
