package sales

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// Populate only the variants present in this customer's scoped sales catalog.
func (r Repository) PopulatePurchaseProcessingOptions(ctx context.Context, customer int64, specs []app.ProductBOMSpecOption) error {
	if len(specs) == 0 || customer <= 0 {
		return nil
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	return r.PopulatePurchaseProcessingOptionsTx(ctx, tx, customer, specs)
}

func (r Repository) PopulatePurchaseProcessingOptionsTx(ctx context.Context, tx pgx.Tx, customer int64, specs []app.ProductBOMSpecOption) error {
	if !relationExistsTx(ctx, tx, r.schema+".customer_fulfillment_settings") {
		return nil
	}
	var grams int64
	var label string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT (purchase_processing->>'default_grams')::bigint,purchase_processing->>'label'
 FROM %s.customer_fulfillment_settings WHERE customer_id=$1 AND purchase_processing->>'enabled'='true'`, r.schema), customer).Scan(&grams, &label)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Retiring a template removes the optional service from the catalog.
	var templateID, versionID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT t.id,v.id FROM %[1]s.customer_portal_profiles p
 JOIN %[1]s.outsource_templates t ON t.id=p.processing_price_template_id AND t.active
 JOIN LATERAL (SELECT id FROM %[1]s.outsource_template_versions WHERE template_id=t.id AND status='published' ORDER BY version_no DESC,id DESC LIMIT 1)v ON true
 WHERE p.customer_id=$1 AND EXISTS(SELECT 1 FROM %[1]s.outsource_template_rules WHERE version_id=v.id)`, r.schema), customer).Scan(&templateID, &versionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, rules, err := r.loadProcessingBillingTemplateTx(ctx, tx, templateID, versionID, false)
	if err != nil {
		return err
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, s := range specs {
		if s.ParentProductID > 0 && !seen[s.ParentProductID] {
			seen[s.ParentProductID] = true
			ids = append(ids, s.ParentProductID)
		}
	}
	routes, err := r.factoryProcessingRoutes(ctx, tx, ids, 0, 0)
	if err != nil {
		return err
	}
	eligible := map[int64][]app.PurchaseProcessingOption{}
	for _, route := range routes {
		if route.Ambiguous {
			continue
		}
		if _, _, err := route.ProcessingCharges(1, rules, nil); err != nil {
			continue
		}
		eligible[route.SourceVariantID] = append(eligible[route.SourceVariantID], app.PurchaseProcessingOption{TargetVariantID: route.VariantID, Grams: route.DripGrams})
	}
	for i, s := range specs {
		if options := eligible[s.BomVariantID]; len(options) > 0 {
			specs[i].PurchaseProcessing = &app.PurchaseProcessingOptions{DefaultGrams: grams, Label: label, Options: options}
		}
	}
	return nil
}
