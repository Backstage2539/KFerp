package customerfulfillment

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerfulfillment"
	sales "orderapp/internal/application/sales"
	"strings"
)

func (r *Repository) parcelActuals(ctx context.Context, q miniDirectShipQuerier, customer int64, p app.MiniDirectShipPackage, only bool, hasParcels, hasDeductions bool) ([]app.ParcelActual, error) {
	var query string
	args := []any{customer, p.OrderID}
	if hasParcels {
		query = fmt.Sprintf(`SELECT i.product_name, i.spec, i.unit, sum(i.shipped_qty)::float8
        FROM %[1]s.customer_processing_parcels p JOIN %[1]s.customer_processing_parcel_items i ON i.parcel_id=p.id
        WHERE p.customer_id=$1 AND p.order_id=$2 AND p.tracking_no=$3 GROUP BY i.order_item_id,i.product_name,i.spec,i.unit ORDER BY i.order_item_id`, r.schema)
		res, err := readParcelQuantities(ctx, q, query, append(args, p.TrackingNo)...)
		if err != nil || len(res) > 0 {
			return res, err
		}
	}
	if !only || !hasDeductions || strings.TrimSpace(p.TrackingNo) == "" || len(sales.NormalizeTrackingNumbers(p.TrackingNo)) != 1 {
		return nil, nil
	}
	query = fmt.Sprintf(`SELECT COALESCE(NULLIF(max(oi.name),''),max(pr.name),'未记录'),COALESCE(max(oi.spec),''), CASE WHEN SUM(d.deducted_units)>0 OR d.spec_g>0 THEN COALESCE(NULLIF(max(oi.unit),''),'件') WHEN lower(max(oi.unit)) IN('g','克') THEN 'g' ELSE 'kg' END,
    CASE WHEN SUM(d.deducted_units)>0 THEN SUM(d.deducted_units)::float8 WHEN d.spec_g>0 THEN SUM(d.deducted_g)::float8/d.spec_g WHEN lower(max(oi.unit)) IN('g','克') THEN SUM(d.deducted_g)::float8 ELSE SUM(d.deducted_g)::float8/1000 END
    FROM %[1]s.order_stock_deductions d JOIN %[1]s.orders o ON o.id=d.order_id AND o.customer_id=$1 LEFT JOIN %[1]s.products pr ON pr.id=d.product_id
    LEFT JOIN LATERAL(SELECT min(i.item_name)name,min(i.spec)spec,min(i.unit)unit FROM %[1]s.order_items i WHERE i.order_id=d.order_id AND i.product_id=d.product_id AND i.bom_spec_id=d.bom_spec_id)oi ON true
    WHERE d.order_id=$2 AND (d.deducted_units>0 OR d.deducted_g>0)
      AND (SELECT count(DISTINCT btrim(n)) FROM (
        SELECT tracking_no t FROM %[1]s.order_shipping_trackings WHERE order_id=o.id
        UNION ALL SELECT ship_tracking_no FROM %[1]s.orders WHERE id=o.id
        UNION ALL SELECT tracking_no FROM %[1]s.order_shipment_orders WHERE order_id=o.id
      ) source CROSS JOIN LATERAL regexp_split_to_table(source.t,'[[:space:],;，；、]+') n WHERE n<>'')=1
    GROUP BY d.product_id,d.bom_spec_id,d.spec_g ORDER BY d.product_id,d.bom_spec_id,d.spec_g`, r.schema)
	return readParcelQuantities(ctx, q, query, args...)
}

func readParcelQuantities(ctx context.Context, q miniDirectShipQuerier, sql string, args ...any) ([]app.ParcelActual, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []app.ParcelActual
	for rows.Next() {
		var x app.ParcelActual
		if err := rows.Scan(&x.Name, &x.Spec, &x.Unit, &x.Qty); err != nil {
			return nil, err
		}
		result = append(result, x)
	}
	return result, rows.Err()
}
