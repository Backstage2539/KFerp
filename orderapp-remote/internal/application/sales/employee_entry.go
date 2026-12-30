package sales

import (
	"context"
	"fmt"
)

// EmployeeEntryReader provides independent version probes and data loads for the mini program.
type EmployeeEntryReader interface {
	EmployeeEntryRevision(context.Context, string, int64) (string, error)
	EmployeeEntryData(context.Context, string, int64) (OrderFormData, error)
}

func (s *Service) EmployeeEntryRevision(ctx context.Context, part string, customerID int64) (string, error) {
	repo, ok := s.repo.(EmployeeEntryReader)
	if !ok {
		return "", fmt.Errorf("employee entry reader unavailable")
	}
	return repo.EmployeeEntryRevision(ctx, part, customerID)
}
func (s *Service) EmployeeEntryData(ctx context.Context, part string, customerID int64) (OrderFormData, error) {
	repo, ok := s.repo.(EmployeeEntryReader)
	if !ok {
		return OrderFormData{}, fmt.Errorf("employee entry reader unavailable")
	}
	return repo.EmployeeEntryData(ctx, part, customerID)
}

// CustomerOrderCatalogQuery is scoped to the customer's bound publications.
// Only catalogs that offer a choice of processing routes need the full route search.
type CustomerOrderCatalogQuery struct {
	CustomerID                int64
	PublicationIDs            []int64
	IncludePurchaseProcessing bool
}

func (s *Service) CustomerOrderCatalog(ctx context.Context, query CustomerOrderCatalogQuery) (OrderFormData, error) {
	repo, ok := s.repo.(interface {
		CustomerOrderCatalog(context.Context, CustomerOrderCatalogQuery) (OrderFormData, error)
	})
	if !ok {
		return OrderFormData{}, fmt.Errorf("customer order catalog unavailable")
	}
	return repo.CustomerOrderCatalog(ctx, query)
}
