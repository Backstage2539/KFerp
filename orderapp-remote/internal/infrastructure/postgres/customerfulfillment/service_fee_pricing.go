package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
	domain "orderapp/internal/domain/freight"
)

// Keep the logistics context and its integrity check independent of pricing.
// A pending service charge has one mutable amount on the customer ledger.
// Only the settlement line holds the issued basis.
func fulfillmentOrderContext(q app.FulfillmentFeeQuote) ([]byte, error) {
	// Only imported legacy contexts can carry the retired per-piece tariff or no quantity.
	if q.PackageQty <= 0 || q.PerPackageFeeCents != 0 || (q.FulfillmentMode != "stock" && q.FulfillmentMode != "on_demand") {
		return json.Marshal(q)
	}
	q.SettingsRevision, q.DefaultsRevision = 0, 0
	q.FixedFeeCents, q.PerPackageFeeCents, q.CalculatedServiceFeeCents, q.ServiceFeeCents = 0, 0, 0, 0
	q.FeeQuoteToken = app.FulfillmentFeeQuoteToken(q)
	raw, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for _, key := range []string{"settings_revision", "fixed_fee_cents", "per_package_fee_cents", "service_fee_cents", "calculated_service_fee_cents"} {
		delete(fields, key)
	}
	fields["service_pricing"] = json.RawMessage(`"current"`)
	if strings.TrimSpace(q.AdjustmentReason) != "" {
		fields["service_pricing"] = json.RawMessage(`"manual"`)
	}
	return json.Marshal(fields)
}

// Match the original customer and mode. Inheriting a shipping field must
// never switch a customer's service rate to the shared rate.
func (r *Repository) serviceRateJoin() string {
	return fmt.Sprintf(`
 LEFT JOIN %[1]s.customer_fulfillment_settings cfg ON cfg.customer_id=s.customer_id
 LEFT JOIN %[1]s.fulfillment_defaults d ON d.singleton
 LEFT JOIN LATERAL (
  SELECT CASE WHEN m->'inherited_fields' ? 'fixed_fee_cents' THEN
   (SELECT v FROM jsonb_array_elements(d.modes_json) v WHERE v->>'mode'=s.mode LIMIT 1)
   ELSE m END rule, COALESCE(m->'inherited_fields' ? 'fixed_fee_cents',false) inherited
  FROM jsonb_array_elements(cfg.modes_json) m WHERE m->>'mode'=s.mode LIMIT 1
 ) rate ON true`, r.schema)
}

const automaticServiceFee = `(
 COALESCE(s.quote_json#>>'{freight,protocol}','')<>'` + domain.OrderProtocol + `'
 AND COALESCE(s.quote_json->>'adjustment_reason','')=''
 AND (s.quote_json->>'service_pricing'='current' OR
  (s.quote_json ?& ARRAY['settings_revision','package_qty','fixed_fee_cents','per_package_fee_cents','calculated_service_fee_cents','service_fee_cents']
   AND s.quote_json->>'service_fee_cents'=s.quote_json->>'calculated_service_fee_cents'))
)`

const pendingServiceFee = `(
 (f.status='unsettled' AND COALESCE(f.settlement_batch_id,0)=0)
 OR (f.status='settled' AND b.status='draft' AND COALESCE(b.processing_billing_run_id,0)=0)
)`

func (r *Repository) billingServiceFees(ctx context.Context, q billingReader, customerID int64, orderIDs []int64) (map[int64]*app.BillingServiceFee, error) {
	result := map[int64]*app.BillingServiceFee{}
	if len(orderIDs) == 0 || !relationExists(ctx, q, r.schema+".fulfillment_order_fee_snapshots") {
		return result, nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
 SELECT s.order_id,s.mode,s.quote_json,round(f.amount*100)::bigint,
  COALESCE(cfg.revision,0),CASE WHEN rate.inherited THEN COALESCE(d.revision,0) ELSE 0 END,
  CASE WHEN rate.rule->>'fee_configured'='true' THEN (rate.rule->>'fixed_fee_cents')::bigint END,
  COALESCE(%[3]s,false),COALESCE(%[4]s,false),
  COALESCE(s.quote_json->>'adjustment_reason','')<>'' OR COALESCE(s.quote_json->>'service_pricing','')='manual'
   OR COALESCE(s.quote_json->>'service_fee_cents'<>s.quote_json->>'calculated_service_fee_cents',false),l.detail_snapshot->'service_fee'
 FROM %[1]s.fulfillment_order_fee_snapshots s
 JOIN %[1]s.customer_fee_items f ON f.customer_id=s.customer_id AND f.source_type='order' AND f.source_id=s.order_id AND f.fee_type='direct_ship_service'
 LEFT JOIN %[1]s.customer_settlement_batches b ON b.customer_id=f.customer_id AND b.id=f.settlement_batch_id
 LEFT JOIN %[1]s.customer_settlement_lines l ON l.customer_id=f.customer_id AND l.settlement_batch_id=b.id AND l.source_type='customer_fee_item' AND l.charge_type=f.fee_type AND l.source_id=f.id AND l.reversed_at IS NULL AND b.status IN('confirmed','paid','settled')
 %[2]s
 WHERE s.customer_id=$1 AND s.order_id=ANY($2) AND s.mode IN('stock','on_demand')`, r.schema, r.serviceRateJoin(), pendingServiceFee, automaticServiceFee), customerID, orderIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, cents, rev, defaults int64
		var fixed *int64
		var mode string
		var raw, issued []byte
		var pending, automatic, manual bool
		if err = rows.Scan(&id, &mode, &raw, &cents, &rev, &defaults, &fixed, &pending, &automatic, &manual, &issued); err != nil {
			return nil, err
		}
		var fee app.BillingServiceFee
		if len(issued) > 0 {
			if err = json.Unmarshal(issued, &fee); err != nil {
				return nil, err
			}
			result[id] = &fee
			continue
		}
		if err = json.Unmarshal(raw, &fee); err != nil {
			return nil, err
		}
		if fee.PackageQty <= 0 {
			continue
		}
		fee.Mode = mode
		fee.PricingSource = "historical"
		if pending && fixed != nil && ((automatic && *fixed == cents) || manual) {
			fee.SettingsRevision, fee.DefaultsRevision = rev, defaults
			fee.FixedFeeCents, fee.PerPackageFeeCents = *fixed, 0
			fee.CalculatedServiceFeeCents = *fixed
			fee.PricingSource = "current"
			if !automatic {
				fee.PricingSource = "manual"
			}
		} else if fee.ServiceFeeCents != cents {
			// A protected ledger amount cannot be inferred from today's settings.
			fee.SettingsRevision, fee.DefaultsRevision = 0, 0
			fee.FixedFeeCents, fee.PerPackageFeeCents, fee.CalculatedServiceFeeCents = cents, 0, cents
		}
		fee.ServiceFeeCents = cents
		result[id] = &fee
	}
	return result, rows.Err()
}

func (r *Repository) hydrateServiceFee(ctx context.Context, db billingReader, customerID, orderID int64, q *app.FulfillmentFeeQuote) error {
	if (q.Freight != nil && q.Freight.Protocol == domain.OrderProtocol) || q.PackageQty <= 0 || (q.FulfillmentMode != "stock" && q.FulfillmentMode != "on_demand") {
		return nil
	}
	fees, err := r.billingServiceFees(ctx, db, customerID, []int64{orderID})
	if err != nil {
		return err
	}
	fee := fees[orderID]
	if fee == nil {
		return fmt.Errorf("原代发服务费记录不可用，请先核对账单")
	}
	q.SettingsRevision, q.DefaultsRevision = fee.SettingsRevision, fee.DefaultsRevision
	q.FixedFeeCents, q.PerPackageFeeCents = fee.FixedFeeCents, fee.PerPackageFeeCents
	q.CalculatedServiceFeeCents, q.ServiceFeeCents = fee.CalculatedServiceFeeCents, fee.ServiceFeeCents
	q.FeeQuoteToken = app.FulfillmentFeeQuoteToken(*q)
	return nil
}

// RefreshLegacyServiceFees brings automatic, still-open legacy charges onto
// the same rule as newly placed orders. No effective change means no write.
func (r *Repository) RefreshLegacyServiceFees(ctx context.Context) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = r.refreshPendingServiceFees(ctx, tx, 0, "system:pr871", true); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) refreshPendingServiceFees(ctx context.Context, tx pgx.Tx, customerID int64, actor string, legacyOnly bool) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, r.schema+":finance-period"); err != nil {
		return err
	}
	// Some installations predate period locks and order resolution.
	guards := ""
	if relationExists(ctx, tx, r.schema+".order_resolution_fee_events") {
		guards += fmt.Sprintf(" AND NOT EXISTS(SELECT 1 FROM %s.order_resolution_fee_events e WHERE e.source_id=f.id)", r.schema)
	}
	if relationExists(ctx, tx, r.schema+".finance_monthly_reports") && relationExists(ctx, tx, r.schema+".finance_settings") {
		guards += fmt.Sprintf(` AND NOT (COALESCE((SELECT closing_mode FROM %[1]s.finance_settings WHERE id=1),'strong_lock')='strong_lock' AND EXISTS(
  SELECT 1 FROM %[1]s.finance_monthly_reports p WHERE p.month=to_char(f.occurred_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM') AND p.status IN ('closed','adjusted')))`, r.schema)
	}
	if !legacyOnly && customerID == 0 {
		// Updating shared defaults cannot change a customer's custom service rate.
		guards += " AND rate.inherited"
	}
	if legacyOnly {
		guards += " AND NOT (s.quote_json ? 'service_pricing')"
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
 WITH changed AS (
 SELECT f.id,f.source_id,f.customer_id,f.amount old_amount,(rate.rule->>'fixed_fee_cents')::bigint new_cents, cfg.revision,
  CASE WHEN rate.inherited THEN COALESCE(d.revision,0) ELSE 0 END defaults_revision
 FROM %[1]s.customer_fee_items f
 JOIN %[1]s.fulfillment_order_fee_snapshots s ON s.customer_id=f.customer_id AND s.order_id=f.source_id
 JOIN %[1]s.orders o ON o.id=s.order_id AND o.customer_id=s.customer_id
 LEFT JOIN %[1]s.customer_settlement_batches b ON b.id=f.settlement_batch_id AND b.customer_id=f.customer_id
 %[2]s
 WHERE ($1::bigint=0 OR f.customer_id=$1) AND f.source_type='order' AND f.fee_type='direct_ship_service'
 AND s.mode IN ('stock','on_demand') AND NOT COALESCE(o.is_void,false)
 AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN ('closed','cancelled')
 AND COALESCE(s.quote_json->>'package_qty','0') ~ '^[1-9][0-9]*$' AND %[3]s AND %[4]s
 AND rate.rule->>'fee_configured'='true' AND (rate.rule->>'fixed_fee_cents')::bigint>=0
 AND round(f.amount*100)<>(rate.rule->>'fixed_fee_cents')::bigint
 AND COALESCE((to_jsonb(f)->>'processing_billing_run_id')::bigint,0)=0
 AND COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)=0
 AND COALESCE((to_jsonb(f)->>'resolution_settled_out_cents')::bigint,0)=0
 AND COALESCE((to_jsonb(f)->>'resolution_cash_received_cents')::bigint,0)=0
 AND NOT COALESCE((to_jsonb(f)->>'resolution_cash_tracked')::boolean,false)
 AND NOT EXISTS (SELECT 1 FROM %[1]s.customer_settlement_lines l JOIN %[1]s.customer_settlement_batches h ON h.id=l.settlement_batch_id AND h.customer_id=l.customer_id
  WHERE l.customer_id=f.customer_id AND l.source_type='customer_fee_item' AND l.source_id=f.id AND l.reversed_at IS NULL AND h.status IN('confirmed','paid','settled'))
 %[5]s
 ORDER BY f.id FOR UPDATE OF f
 ), updated AS (
  UPDATE %[1]s.customer_fee_items f SET amount=c.new_cents/100.0 FROM changed c WHERE f.id=c.id
  RETURNING c.*
 )
 INSERT INTO %[1]s.audit_logs(actor,entity_type,entity_id,action,field,old_value,new_value,meta)
 SELECT $2,'fulfillment_order_fees',source_id,'reprice','service_fee_cents',round(old_amount*100)::bigint::text,new_cents::text,
 jsonb_build_object('requirement','PR-871','customer_id',customer_id,'fee_id',id,'settings_revision',revision,'defaults_revision',defaults_revision)
 FROM updated`, r.schema, r.serviceRateJoin(), pendingServiceFee, automaticServiceFee, guards), customerID, actor)
	return err
}
