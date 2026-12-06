package customerportal

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"

	app "orderapp/internal/application/customerportal"
)

func (r Repository) ProcessingSourcesForOrder(ctx context.Context, customerID, orderID int64) ([]app.ProcessingOrderSource, error) {
	const query = `WITH orders AS (SELECT o.id FROM @.orders o WHERE o.id=$2 AND o.customer_id=$1 AND NOT EXISTS(SELECT 1 FROM @.app_config h WHERE h.key='customer_portal.hidden_order.'||o.customer_id::text||'.'||o.id::text AND h.value='hidden')), ` + processingOrderSourcesCTE + `
 SELECT request_id,request_no FROM source_requests UNION SELECT request_id,request_no FROM parcel_sources ORDER BY request_id`
	rows, err := r.pool.Query(ctx, strings.ReplaceAll(query, "@", r.schema), customerID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []app.ProcessingOrderSource{}
	for rows.Next() {
		var ref app.ProcessingOrderSource
		if err := rows.Scan(&ref.ID, &ref.RequestNo); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func (r Repository) ProcessingRequestWithNumber(ctx context.Context, customerID int64, number string) ([]app.ProcessingOrderSource, error) {
	var row app.ProcessingOrderSource
	err := r.pool.QueryRow(ctx, "SELECT id,request_no FROM "+r.schema+".processing_job_requests WHERE customer_id=$1 AND request_no=$2", customerID, number).Scan(&row.ID, &row.RequestNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return []app.ProcessingOrderSource{}, nil
	}
	if err != nil {
		return nil, err
	}
	return []app.ProcessingOrderSource{row}, nil
}
