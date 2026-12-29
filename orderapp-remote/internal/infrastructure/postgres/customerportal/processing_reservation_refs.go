package customerportal

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
)

// Keep the material identity and the exact open holds read by the availability
// resolver. A source is either a warehouse request item or a bound work order.
type processingReservationRefs struct {
	components   []string
	items, works []int64
}

func (refs *processingReservationRefs) add(component string, item, work int64) {
	refs.components = append(refs.components, component)
	refs.items = append(refs.items, item)
	refs.works = append(refs.works, work)
}

// Resolve all customer material holds in one query. A child grinding order
// identifies its consumer through the frozen processing item. Missing or
// ambiguous links never authorize exposing a request, even for the same SKU.
func (r Repository) reservedProcessingRequestsTx(ctx context.Context, tx pgx.Tx, customerID int64, refs processingReservationRefs) (map[string][]app.ProcessingReservationRef, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH claims AS (
			SELECT DISTINCT component,item,work
			FROM unnest($2::text[], $3::bigint[], $4::bigint[]) AS c(component,item,work)
		)
		SELECT DISTINCT c.component, min(r.id) AS request_id, min(r.request_no)
		FROM claims c
		LEFT JOIN %[1]s.work_orders w ON c.work>0 AND w.id=c.work AND w.customer_id=$1
			AND w.status NOT IN ('cancelled','stopped','completed','closed')
		JOIN %[1]s.processing_job_request_items i ON (c.item>0 AND i.id=c.item)
			OR (i.linked_work_order_id>0 AND i.linked_work_order_id=w.id)
			OR (w.output_type='material' AND i.id::text=w.sales_spec_snapshot_json->>'processing_consumer_request_item_id')
		JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
		WHERE r.status NOT IN ('closed','cancelled','completed','rejected','stopped')
			AND i.status NOT IN ('closed','cancelled','completed','rejected','stopped')
			AND r.request_no<>''
		GROUP BY c.component,c.item,c.work HAVING count(DISTINCT r.id)=1
		ORDER BY c.component,request_id DESC`, r.schema), customerID, refs.components, refs.items, refs.works)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]app.ProcessingReservationRef)
	for rows.Next() {
		var component string
		var ref app.ProcessingReservationRef
		if err := rows.Scan(&component, &ref.ID, &ref.RequestNo); err != nil {
			return nil, err
		}
		out[component] = append(out[component], ref)
	}
	return out, rows.Err()
}
