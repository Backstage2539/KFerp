package customerfulfillment

import (
	"context"
	"errors"
)

type OrderPackageReader interface {
	CustomerOrderPackages(context.Context, int64, int64) ([]MiniDirectShipPackage, error)
}

func (s *Service) CustomerOrderPackages(ctx context.Context, customerID, orderID int64) ([]MiniDirectShipPackage, error) {
	if customerID <= 0 || orderID <= 0 {
		return nil, ErrMiniDirectShipRequestNotFound
	}
	repo, ok := s.repo.(OrderPackageReader)
	if !ok {
		return nil, errors.New("发货包裹读取服务不可用")
	}
	return repo.CustomerOrderPackages(ctx, customerID, orderID)
}
