package materials

import (
	"context"
	"strings"
	"testing"
)

type fakeRepo struct {
	Repository
	list      ListCommand
	create    CreateCommand
	update    UpdateCommand
	deprecate DeprecateCommand
	assign    AssignClassificationCommand
	owner     ChangeOwnerCommand
}

func (r *fakeRepo) List(ctx context.Context, cmd ListCommand) ([]Material, error) {
	r.list = cmd
	return []Material{{ID: 3, Code: "BAG-227", Name: "227g豆袋", IsSemiFinished: true, CanManufacture: true}}, nil
}

func (r *fakeRepo) Update(ctx context.Context, cmd UpdateCommand) (Material, error) {
	r.update = cmd
	return Material{ID: cmd.ID, Code: cmd.Input.Code, Name: cmd.Input.Name}, nil
}

func (r *fakeRepo) Create(ctx context.Context, cmd CreateCommand) (Material, error) {
	r.create = cmd
	return Material{ID: 4, Code: cmd.Input.Code, Name: cmd.Input.Name}, nil
}

func (r *fakeRepo) Deprecate(ctx context.Context, cmd DeprecateCommand) (Material, error) {
	r.deprecate = cmd
	return Material{ID: cmd.ID, DeprecatedAt: "2026-04-27 13:30"}, nil
}

func (r *fakeRepo) ListClassificationGroups(ctx context.Context) ([]MaterialClassificationGroup, error) {
	return []MaterialClassificationGroup{{ID: 9, Name: "包材"}}, nil
}

func (r *fakeRepo) SaveClassificationGroup(ctx context.Context, cmd SaveClassificationGroupCommand) (MaterialClassificationGroup, error) {
	return MaterialClassificationGroup{ID: 9, Name: cmd.Name, SortOrder: cmd.SortOrder}, nil
}

func (r *fakeRepo) DeleteClassificationGroup(ctx context.Context, cmd DeleteClassificationGroupCommand) error {
	return nil
}

func (r *fakeRepo) SaveClassificationCategory(ctx context.Context, cmd SaveClassificationCategoryCommand) (MaterialClassificationCategory, error) {
	return MaterialClassificationCategory{ID: 11, GroupID: cmd.GroupID, Name: cmd.Name, SortOrder: cmd.SortOrder}, nil
}

func (r *fakeRepo) DeleteClassificationCategory(ctx context.Context, cmd DeleteClassificationCategoryCommand) error {
	return nil
}

func (r *fakeRepo) AssignClassification(ctx context.Context, cmd AssignClassificationCommand) error {
	r.assign = cmd
	return nil
}

func (r *fakeRepo) ChangeOwner(ctx context.Context, cmd ChangeOwnerCommand) (Material, error) {
	r.owner = cmd
	return Material{ID: cmd.ID, OwnerType: cmd.OwnerType, OwnerCustomerID: cmd.OwnerCustomerID}, nil
}

func (r *fakeRepo) ResolveBoundCustomerID(ctx context.Context, employeeID int64) (int64, error) {
	return 0, nil
}

func TestServiceOwnsMaterialUseCases(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()

	rows, err := svc.List(ctx, ListCommand{Query: "豆袋", Limit: 50, Offset: 25})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Code != "BAG-227" || !rows[0].IsSemiFinished || !rows[0].CanManufacture || repo.list.Limit != 50 || repo.list.Offset != 25 {
		t.Fatalf("List() rows=%+v repo=%+v", rows, repo.list)
	}

	row, err := svc.Update(ctx, UpdateCommand{Actor: "测试员", ID: 3, Input: MaterialInput{Code: "BAG-227", Name: "227g豆袋"}})
	if err != nil {
		t.Fatal(err)
	}
	if row.ID != 3 || repo.update.Actor != "测试员" || repo.update.Input.Name != "227g豆袋" {
		t.Fatalf("Update() row=%+v repo=%+v", row, repo.update)
	}

	created, err := svc.Create(ctx, CreateCommand{Actor: "测试员", OwnerType: OwnerTypeFactory, Input: MaterialInput{Code: "BAG-228", Name: "228g豆袋"}})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 4 || repo.create.Input.Code != "BAG-228" {
		t.Fatalf("Create() row=%+v repo=%+v", created, repo.create)
	}

	deprecated, err := svc.Deprecate(ctx, DeprecateCommand{Actor: "测试员", ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if deprecated.DeprecatedAt == "" || repo.deprecate.ID != 3 {
		t.Fatalf("Deprecate() row=%+v repo=%+v", deprecated, repo.deprecate)
	}
}

func TestServicePreservesSemiFinishedWrites(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreateCommand{Actor: "测试员", OwnerType: OwnerTypeFactory, Input: MaterialInput{Code: "WIP-001", Name: "湿豆", IsSemiFinished: true}}); err != nil {
		t.Fatal(err)
	}
	if !repo.create.Input.IsSemiFinished {
		t.Fatalf("Create() lost is_semi_finished: %+v", repo.create)
	}
	if _, err := svc.Update(ctx, UpdateCommand{Actor: "测试员", ID: 4, Input: MaterialInput{Code: "WIP-001", Name: "湿豆", IsSemiFinished: false}}); err != nil {
		t.Fatal(err)
	}
	if repo.update.Input.IsSemiFinished {
		t.Fatalf("Update() lost explicit false is_semi_finished: %+v", repo.update)
	}
}

func TestServiceRequiresOneExplicitMaterialOwner(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	if _, err := svc.Create(ctx, CreateCommand{Actor: "测试员", Input: MaterialInput{Code: "MAT-X", Name: "缺少归属"}}); err == nil || !strings.Contains(err.Error(), "物料归属") {
		t.Fatalf("missing owner err=%v", err)
	}
	if _, err := svc.Create(ctx, CreateCommand{Actor: "测试员", OwnerType: OwnerTypeFactory, OwnerCustomerID: 74, Input: MaterialInput{Code: "MAT-X", Name: "冲突归属"}}); err == nil {
		t.Fatal("factory owner must reject customer id")
	}
	if _, err := svc.Create(ctx, CreateCommand{Actor: "测试员", OwnerType: OwnerTypeCustomer, Input: MaterialInput{Code: "MAT-X", Name: "缺客户"}}); err == nil {
		t.Fatal("customer owner must require one customer")
	}
	if _, err := svc.Create(ctx, CreateCommand{Actor: "测试员", OwnerType: OwnerTypeCustomer, OwnerCustomerID: 74, Input: MaterialInput{Code: "MAT-A", Name: "客户物料"}}); err != nil {
		t.Fatal(err)
	}
	if repo.create.OwnerType != OwnerTypeCustomer || repo.create.OwnerCustomerID != 74 {
		t.Fatalf("create owner=%+v", repo.create)
	}
	row, err := svc.ChangeOwner(ctx, ChangeOwnerCommand{Actor: "测试员", ID: 4, OwnerType: OwnerTypeFactory})
	if err != nil || row.OwnerCustomerID != 0 || repo.owner.ID != 4 {
		t.Fatalf("ChangeOwner()=%+v repo=%+v err=%v", row, repo.owner, err)
	}
}
