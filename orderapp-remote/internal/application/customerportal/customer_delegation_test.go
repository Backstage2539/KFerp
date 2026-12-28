package customerportal

import (
	"context"
	"errors"
	"testing"
)

func TestAdminPreviewCannotWriteThroughCustomerServices(t *testing.T) {
	ctx := context.Background()
	repo := &previewRepo{admin: true}
	svc := NewService(repo, nil)
	preview, err := svc.StartAdminPreview(ctx, "employee-token", 74)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SaveRecipientAddress(ctx, preview.Token, SaveCustomerRecipientAddressCommand{RecipientName: "门店", Phone: "13800138000", DetailAddress: "门店收货地址"})
	if !errors.Is(err, ErrAdminPreviewDenied) || repo.recipientSaveCommand.CustomerID != 0 {
		t.Fatalf("read-only preview saved an address: %+v, %v", repo.recipientSaveCommand, err)
	}
}

func TestCustomerDelegationRequiresOwnerOrAdmin(t *testing.T) {
	ctx := context.Background()
	repo := &previewRepo{}
	svc := NewService(repo, nil)
	if _, err := svc.StartCustomerDelegation(ctx, "customer-token", 74); err == nil {
		t.Fatal("customer allowed as staff")
	}
	if _, err := svc.StartCustomerDelegation(ctx, "employee-token", 74); err == nil {
		t.Fatal("employee allowed for unassigned customer")
	}
	if _, err := svc.StartCustomerDelegation(ctx, "other-employee-token", 74); err == nil {
		t.Fatal("admin without a mini user identity allowed to delegate")
	}
}

func TestCustomerDelegationAdminScopeAndRoleRevocation(t *testing.T) {
	ctx := context.Background()
	for _, owner := range []int64{0, 18} {
		repo := &previewRepo{admin: true, responsibleEmployeeID: owner}
		svc := NewService(repo, nil)
		session, err := svc.StartCustomerDelegation(ctx, "employee-token", 74)
		if err != nil {
			t.Errorf("admin cannot enter customer with owner %d: %v", owner, err)
			continue
		}
		current, err := svc.Me(ctx, session.Token)
		if err != nil || !current.CanActForCustomer || current.CurrentCustomerID != 74 ||
			current.ResponsibleEmployeeID != owner || current.ActingEmployeeID != 15 ||
			current.EmployeeID != 0 || len(current.Roles)+len(current.Permissions) != 0 {
			t.Fatalf("delegated identity: %+v, %v", current, err)
		}
		if _, err = svc.CreateProcessingRequest(ctx, session.Token, validProcessingRequestCommand()); !errors.Is(err, ErrCapabilityNotEnabled) {
			t.Fatalf("admin bypassed customer capabilities: %v", err)
		}
		if _, err = svc.CreateFulfillmentOrder(ctx, session.Token, validFulfillmentOrderCommand(PortalServiceProductOrder)); err != nil ||
			repo.fulfillmentCommand.CustomerID != 74 || repo.fulfillmentCommand.Actor != "employee:15" {
			t.Fatalf("order scope: %+v, %v", repo.fulfillmentCommand, err)
		}
		repo.admin = false
		if err = svc.DeleteRecipientAddress(ctx, session.Token, 1, 1); err == nil || repo.recipientDeleteCommand.ID != 0 {
			t.Fatal("former admin can write using existing session")
		}
		if _, err = svc.StartCustomerDelegation(ctx, "employee-token", 74); err == nil {
			t.Fatal("former admin issued a new session")
		}
		repo.admin = true
		if _, err = svc.Me(ctx, session.Token); err == nil {
			t.Fatal("revoked session survived restoration of admin role")
		}
	}
}

func TestCustomerDelegationScopedWriteRevocationAndAudit(t *testing.T) {
	ctx := context.Background()
	repo := &previewRepo{responsibleEmployeeID: 15}
	svc := NewService(repo, nil)
	session, err := svc.StartCustomerDelegation(ctx, "employee-token", 74)
	if err != nil || !IsAdminPreviewToken(session.Token) {
		t.Fatalf("employee cannot enter: %v", err)
	}
	current, err := svc.Me(ctx, session.Token)
	if err != nil || current.AccountType != "preview" || !current.CanActForCustomer || current.ActingEmployeeID != 15 || current.MiniUserID != 511 || current.CurrentCustomerID != 74 || current.EmployeeID != 0 || len(current.Roles)+len(current.Permissions)+len(current.Bindings) != 0 {
		t.Fatalf("incorrect scope: %+v, %v", current, err)
	}
	if _, err = svc.StartCustomerDelegation(ctx, session.Token, 74); err == nil {
		t.Fatal("nested delegation allowed")
	}
	if _, err = svc.SwitchCurrentCustomer(ctx, session.Token, 3); !errors.Is(err, ErrAdminPreviewDenied) {
		t.Fatalf("delegated identity switched: %v", err)
	}
	if _, err = svc.UpdateRegistration(ctx, session.Token, "nick"); !errors.Is(err, ErrAdminPreviewDenied) {
		t.Fatalf("delegated registration allowed: %v", err)
	}
	_, err = svc.SaveRecipientAddress(ctx, session.Token, SaveCustomerRecipientAddressCommand{CustomerID: 12, Actor: "fake", RecipientName: "门店", Phone: "13800138000", DetailAddress: "门店收货地址"})
	if err != nil || repo.recipientSaveCommand.CustomerID != 74 || repo.recipientSaveCommand.Actor != "employee:15" {
		t.Fatalf("address scope/actor: %+v %v", repo.recipientSaveCommand, err)
	}
	_, err = svc.CreateFulfillmentOrder(ctx, session.Token, validFulfillmentOrderCommand(PortalServiceProductOrder))
	if err != nil || repo.fulfillmentCommand.CustomerID != 74 || repo.fulfillmentCommand.Actor != "employee:15" || repo.fulfillmentCommand.CreatedByMiniUserID != 511 {
		t.Fatalf("order scope/actor: %+v %v", repo.fulfillmentCommand, err)
	}
	if _, err = svc.CreateProcessingRequest(ctx, session.Token, validProcessingRequestCommand()); !errors.Is(err, ErrCapabilityNotEnabled) {
		t.Fatalf("missing capability ignored: %v", err)
	}
	if err = svc.EndAdminPreview(ctx, session.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Me(ctx, session.Token); err == nil {
		t.Fatal("session survived exit")
	}
	if len(repo.events) != 2 || repo.events[0] != "delegate_enter" || repo.events[1] != "delegate_exit" {
		t.Fatalf("missing delegation audit: %v", repo.events)
	}
	session, err = svc.StartCustomerDelegation(ctx, "employee-token", 74)
	if err != nil {
		t.Fatal(err)
	}
	repo.responsibleEmployeeID = 18
	if err = svc.DeleteRecipientAddress(ctx, session.Token, 1, 1); err == nil || repo.recipientDeleteCommand.ID != 0 {
		t.Fatal("former owner allowed to write")
	}
	if _, err = svc.StartCustomerDelegation(ctx, "employee-token", 74); err == nil {
		t.Fatal("ordinary employee can act for someone else's customer")
	}
	repo.responsibleEmployeeID = 15
	if _, err = svc.Me(ctx, session.Token); err == nil {
		t.Fatal("old delegation came back after customer changed owner")
	}
	repo.auditErr = errors.New("audit test")
	if session, err = svc.StartCustomerDelegation(ctx, "employee-token", 74); err == nil || session.Token != "" {
		t.Fatal("delegation issued despite audit failure")
	}
}

type delegatedAssetRepo struct {
	previewRepo
	actor string
}

func (r *delegatedAssetRepo) AdminPreviewCustomer(ctx context.Context, id int64) (CurrentContext, error) {
	cur, err := r.previewRepo.AdminPreviewCustomer(ctx, id)
	cur.Capabilities = append(cur.Capabilities, Capability{Code: CapabilityBeanList, Enabled: true})
	return cur, err
}
func (r *delegatedAssetRepo) SaveBeanListPublicationAsset(_ context.Context, asset BeanListPublicationAsset, actor string) (BeanListPublicationAsset, error) {
	r.actor = actor
	return asset, nil
}
func TestDelegatedPriceTableAssetAudit(t *testing.T) {
	ctx := context.Background()
	repo := &delegatedAssetRepo{previewRepo: previewRepo{responsibleEmployeeID: 15}}
	repo.beanList.ID = 1
	repo.resalePublication.ID = 2
	svc := NewService(repo, nil)
	entry, err := svc.StartCustomerDelegation(ctx, "employee-token", 74)
	if err != nil {
		t.Fatal(err)
	}
	render := func(BeanListSummary) ([]byte, error) { return []byte("generated"), nil }
	if _, _, err = svc.GetBeanListPublicationPDF(ctx, entry.Token, 1, render); err != nil || repo.actor != "employee:15" {
		t.Errorf("publication actor=%s err=%v", repo.actor, err)
	}
	repo.actor = ""
	if _, _, err = svc.GetResaleBeanListPublicationPNG(ctx, entry.Token, 2, render); err != nil || repo.actor != "employee:15" {
		t.Errorf("resale actor=%s err=%v", repo.actor, err)
	}
}
