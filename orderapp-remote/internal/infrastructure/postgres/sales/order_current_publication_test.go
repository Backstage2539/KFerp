package sales

import (
	"context"
	"fmt"
	"testing"
)

func TestIsCurrentDefaultOrderPublicationTxMatchesCustomerAndOfficialFallbackRules(t *testing.T) {
	pool, schema := newSalesPostgresTestDB(t)
	defer pool.Close()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s.bean_list_publications (
			id BIGINT PRIMARY KEY,
			owner_type TEXT NOT NULL,
			owner_key TEXT NOT NULL DEFAULT '',
			list_type TEXT NOT NULL,
			status TEXT NOT NULL,
			publication_purpose TEXT NOT NULL,
			classification_template_id BIGINT NOT NULL DEFAULT 0,
			product_type_category_id BIGINT NOT NULL DEFAULT 0,
			config_json JSONB NOT NULL DEFAULT '{}',
 published_at TIMESTAMPTZ
		)
	`, schema)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.bean_list_publications
			(id,owner_type,owner_key,list_type,status,publication_purpose,classification_template_id,published_at)
		VALUES
			(101,'customer','8','commercial','published','factory_supply',0,'2026-08-01 08:00:00+00'),
			(102,'customer','8','commercial','published','factory_supply',0,'2026-08-02 08:00:00+00'),
			(103,'customer','8','commercial','published','factory_supply',0,NULL),
			(201,'official','','green','published','factory_supply',9,'2026-08-02 08:00:00+00'),
			(202,'official','','green','published','factory_supply',9,NULL),
			(301,'official','','retail','published','factory_supply',11,'2026-08-02 08:00:00+00'),
			(302,'customer','8','retail','published','factory_supply',11,'2026-08-02 09:00:00+00')
	`, schema)); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	checks := []struct {
		publicationID int64
		listType      string
		want          bool
	}{
		{publicationID: 101, listType: "commercial", want: false},
		{publicationID: 102, listType: "commercial", want: true},
		{publicationID: 103, listType: "commercial", want: false},
		{publicationID: 201, listType: "green", want: true},
		{publicationID: 202, listType: "green", want: false},
		{publicationID: 301, listType: "retail", want: false},
		{publicationID: 302, listType: "retail", want: true},
	}
	for _, check := range checks {
		got, err := isCurrentDefaultOrderPublicationTx(ctx, tx, schema, 8, check.publicationID, check.listType)
		if err != nil {
			t.Fatalf("publication %d: %v", check.publicationID, err)
		}
		if got != check.want {
			t.Fatalf("publication %d current=%v want=%v", check.publicationID, got, check.want)
		}
	}

	if allowed, e := isCurrentDefaultOrderPublicationTx(ctx, tx, schema, 8, 301, "retail", true); e != nil || !allowed {
		t.Fatalf("explicit public table rejected with customer table: %v %v", allowed, e)
	}
	if allowed, e := isCurrentDefaultOrderPublicationTx(ctx, tx, schema, 8, 101, "commercial", true); e != nil || allowed {
		t.Fatalf("explicit choice allowed outdated customer table: %v %v", allowed, e)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSingleTablePublicationExplicitChoiceAndHeader(t *testing.T) {
	pool, schema := newSalesPostgresTestDB(t)
	ctx := context.Background()
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	_, err := pool.Exec(ctx, fmt.Sprintf(`
    CREATE TABLE %[1]s.bean_list_publications (
      id bigint PRIMARY KEY,owner_type text, owner_key text, list_type text DEFAULT 'commercial', status text DEFAULT 'published',
      publication_purpose text DEFAULT 'factory_supply', classification_template_id bigint DEFAULT 55, product_type_category_id bigint DEFAULT 0,
      config_json jsonb, published_at timestamptz DEFAULT now(), version_no text DEFAULT 'V1'
    );
    INSERT INTO %[1]s.bean_list_publications(id,owner_type,owner_key,config_json) VALUES
      (1,'customer','42','{"publication_batch":{"release_id":"old","table_key":"deleted","is_default_table":true}}'),
      (2,'customer','42','{"publication_batch":{"release_id":"full","table_key":"a","is_default_table":true}}'),
      (3,'customer','42','{"publication_batch":{"release_id":"full","table_key":"b","is_default_table":false}}'),
      (4,'customer','42','{"publication_batch":{"release_id":"one","table_key":"b","single_table":true,"default_table_key":"a"}}'),
      (5,'official','','{"publication_batch":{"release_id":"pub","table_key":"a","is_default_table":true}}')
    `, schema))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, tc := range []struct {
		id             int64
		explicit, want bool
	}{
		{1, true, false}, {2, true, true}, {2, false, true}, {3, true, false}, {4, true, true}, {4, false, true}, {5, true, true}, {5, false, false},
	} {
		got, err := isCurrentDefaultOrderPublicationTx(ctx, tx, schema, 42, tc.id, "commercial", tc.explicit)
		if err != nil || got != tc.want {
			t.Errorf("id=%d explicit=%v got=%v err=%v", tc.id, tc.explicit, got, err)
		}
	}
	repo := NewRepository(pool, schema)
	for requested, want := range map[int64]int64{0: 2, 3: 3, 4: 4} {
		got, _, err := repo.resolveOrderBeanListPublicationTx(ctx, tx, 42, requested, "commercial")
		if err != nil || got != want {
			t.Errorf("header %d got=%d want=%d err=%v", requested, got, want, err)
		}
	}
}
