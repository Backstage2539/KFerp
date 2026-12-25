package customerportal

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
)

func testGreenQuickFilters(t *testing.T, pool *pgxpool.Pool, schema string, portal *fakeService, call func(string, string, any, int, any), draft app.Config) {
	t.Helper()
	ctx := context.Background()
	// Simulate a ledger created before the toolbar upgrade.
	if _, err := pool.Exec(ctx, "UPDATE "+schema+".green_batch_config SET config=config-'quick_filters'-'quick_filters_version'"); err != nil {
		t.Fatal(err)
	}
	check := func(path string, revision int, fields ...string) {
		t.Helper()
		var got struct {
			Version   int      `json:"version"`
			Defaults  []string `json:"defaults"`
			Shortcuts []string `json:"quick_filters"`
			Revision  int      `json:"quick_filters_version"`
		}
		call("GET", path, nil, 200, &got)
		if got.Version != draft.Version || !slices.Equal(got.Defaults, draft.Defaults) || got.Revision != revision || got.Shortcuts == nil || !slices.Equal(got.Shortcuts, fields) {
			t.Fatalf("unexpected list configuration %+v", got)
		}
	}
	check("/config", 1, "variety", "process", "rack")
	cmd := greenObj{"action": "quick_filters", "version": draft.Version, "quick_filters_version": 1, "fields": []string{"farmer", "rack"}}
	portal.me.Permissions = []string{app.Write}
	call("PUT", "/config", cmd, 403, nil)
	call("GET", "/settings", nil, 403, nil)
	portal.me.AccountType = "green_external"
	call("PUT", "/config", cmd, 403, nil)
	portal.me.AccountType = "employee"
	portal.me.Permissions = []string{app.Write, app.Configure}
	call("PUT", "/config", greenObj{"action": "quick_filters", "version": draft.Version, "quick_filters_version": 1}, 400, nil)
	call("PUT", "/config", greenObj{"action": "quick_filters", "version": draft.Version, "quick_filters_version": 1, "fields": []string{"rack", "rack"}}, 400, nil)
	call("PUT", "/config", greenObj{"action": "quick_filters", "version": draft.Version, "fields": []string{"rack"}}, 409, nil)
	call("PUT", "/config", cmd, 200, nil)
	call("PUT", "/config", cmd, 409, nil)
	check("/settings", 2, "farmer", "rack")
	portal.me.Permissions = []string{app.Write}
	check("/config", 2, "farmer", "rack")
	portal.me.Permissions = []string{app.Write, app.Configure}
	cmd["quick_filters_version"] = 2
	cmd["fields"] = []string{}
	call("PUT", "/config", cmd, 200, nil)
	check("/config", 3)
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+schema+`.audit_logs
		WHERE entity_type='green_batch_config' AND action='quick_filters' AND actor<>''
		AND field='首页快捷筛选' AND jsonb_typeof(meta->'change'->'fields')='array'
		AND ((old_value='品种、处理法、晒架号' AND new_value='农户、晒架号')
		  OR (old_value='农户、晒架号' AND new_value='仅保留筛选入口'))`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected two audited saves, got %d, %v", count, err)
	}
}
