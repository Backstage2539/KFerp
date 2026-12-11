package materials

import (
	"context"
	catalogapp "orderapp/internal/application/catalog"
	catalogpg "orderapp/internal/infrastructure/postgres/catalog"
)

func (r Repository) CustomerCatalogNodes(ctx context.Context, customerID int64) ([]catalogapp.CustomerCatalogNode, error) {
	return catalogpg.NewRepository(r.pool, r.schema).CustomerCatalogNodes(ctx, customerID)
}
