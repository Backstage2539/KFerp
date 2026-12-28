package bom

import (
	"fmt"
	bomapp "orderapp/internal/application/bom"
	"slices"
	"strings"
	"testing"
)

func TestSpecTemplateOwnerScopePostgres(t *testing.T) {
	ctx, pool, schema := newPR600SpecTemplatePublishTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_spec_templates(code,name,owner_customer_id)
	    VALUES ('f','A',0),('b','B',41),('c','C',42)`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	for _, tc := range []struct{ filter, want []int64 }{
		{nil, []int64{0, 41, 42}}, {[]int64{0}, []int64{0}},
		{[]int64{42}, []int64{42}}, {[]int64{42, 0}, []int64{0, 42}},
		{[]int64{43}, []int64{}},
	} {
		rows, err := repo.ListProductionBomSpecTemplatesForOwners(ctx, tc.filter)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, row := range rows {
			got = append(got, row.OwnerCustomerID)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("owners %v got %v, want %v", tc.filter, got, tc.want)
		}
	}
}

func TestSpecTemplateOwnerRolloutPostgres(t *testing.T) {
	f, version := newRolloutFixture(t)
	factory, err := f.repo.RolloutBomIDsForOwner(f.ctx, 0)
	if err != nil || !factory[f.first.ID] {
		t.Fatalf("missing factory BOM: %v %v", factory, err)
	}
	other := int64(42)
	customer, err := f.repo.RolloutBomIDsForOwner(f.ctx, other)
	if err != nil || customer[f.first.ID] {
		t.Fatalf("unexpected customer BOM: %v %v", customer, err)
	}
	cmd := bomapp.TemplateRolloutCommand{OwnerCustomerID: &other, VersionID: version, Targets: []bomapp.TemplateRolloutTarget{{BomID: f.first.ID, ExpectedVersionID: f.first.LatestVersionID}}, Actor: "test"}
	res, err := f.repo.ApplySpecTemplateRollout(f.ctx, cmd)
	if err != nil || len(res.Rows) != 1 || res.Rows[0].Status != "failed" || !strings.Contains(res.Rows[0].Reason, "归属") {
		t.Fatalf("scope guard: %+v %v", res, err)
	}
}
