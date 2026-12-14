package sales

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

//go:embed purchase_processing_routes.sql
var purchaseProcessingRoutesSQL string

type processingRouteQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (r Repository) factoryProcessingRoutes(ctx context.Context, q processingRouteQuery, products []int64, spec, variant int64) ([]app.PurchaseProcessingRoute, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(purchaseProcessingRoutesSQL, pgx.Identifier{r.schema}.Sanitize()), products, spec, variant)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.PurchaseProcessingRoute, error) {
		var v app.PurchaseProcessingRoute
		err := row.Scan(&v.SourceProductID, &v.SourceSpecID, &v.SourceVariantID, &v.SourceVersionID, &v.SourceGrams, &v.BeanMaterialID, &v.GrindVersionID, &v.PowderMaterialID, &v.GroundPerBean, &v.ProductID, &v.ProductName, &v.VersionID, &v.SpecID, &v.VariantID, &v.DripGrams, &v.PowderPerBag, &v.DripRouteID, &v.DripOperationID, &v.DripStepID, &v.DripOperationName, &v.Ambiguous)
		return v, err
	})
}
func (r Repository) FactoryProcessingRoutes(ctx context.Context, product, spec, variant int64) ([]app.PurchaseProcessingRoute, error) {
	return r.factoryProcessingRoutes(ctx, r.pool, []int64{product}, spec, variant)
}
func (r Repository) QuotePurchaseProcessing(ctx context.Context, request app.PurchaseProcessingRequest) (app.PurchaseProcessingQuote, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return app.PurchaseProcessingQuote{}, err
	}
	defer tx.Rollback(ctx)
	return r.quotePurchaseProcessingTx(ctx, tx, request)
}

func (r Repository) QuotePurchaseProcessingTx(ctx context.Context, tx pgx.Tx, request app.PurchaseProcessingRequest) (app.PurchaseProcessingQuote, error) {
	return r.quotePurchaseProcessingTx(ctx,tx,request)
}

func (r Repository) quotePurchaseProcessingTx(ctx context.Context, tx pgx.Tx, request app.PurchaseProcessingRequest) (app.PurchaseProcessingQuote, error) {
	var out app.PurchaseProcessingQuote
	if request.CustomerID <= 0 || request.ProductID <= 0 || request.SpecID <= 0 || request.VariantID <= 0 || request.TargetVariantID <= 0 {
		return out, fmt.Errorf("请重新选择购买商品和挂耳规格")
	}
	var templateID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT s.purchase_processing->>'label',p.processing_price_template_id FROM %[1]s.customer_fulfillment_settings s
 JOIN %[1]s.customer_portal_profiles p ON p.customer_id=s.customer_id
 WHERE s.customer_id=$1 AND s.purchase_processing->>'enabled'='true' FOR SHARE OF s,p`, r.schema), request.CustomerID).Scan(&out.Label, &templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("该客户尚未开通购豆加工")
	}
	if err != nil {
		return out, err
	}
	if templateID <= 0 {
		return out, fmt.Errorf("请绑定已发布的代加工费用模板")
	}
	routes, err := r.factoryProcessingRoutes(ctx, tx, []int64{request.ProductID}, request.SpecID, request.VariantID)
	if err != nil {
		return out, err
	}
	for _, route := range routes {
		if route.VariantID != request.TargetVariantID {
			continue
		}
		out.Route = route
		out.PurchaseProcessingEstimate, err = route.Estimate(request.Purchased, request.Processed)
		if err != nil {
			return out, err
		}
		tpl, rules, err := r.loadProcessingBillingTemplateTx(ctx, tx, templateID, 0, false)
		if err != nil {
			return out, err
		}
		out.TemplateID, out.TemplateVersionID = tpl.ID, tpl.CurrentVersionID
		materials:=map[int64]app.ProcessingMaterialMeasure{}
  for _,rule:=range rules{
   if rule.Basis!=app.BillingBasisFactoryMaterialConsumed||rule.MaterialID==route.BeanMaterialID||rule.MaterialID==route.PowderMaterialID{continue}
   var m app.ProcessingMaterialMeasure
   err=tx.QueryRow(ctx,fmt.Sprintf(`SELECT coalesce(ceil(sum(CASE lower(i.consume_unit) WHEN 'kg' THEN i.qty_per_unit*1000 WHEN 'g' THEN i.qty_per_unit WHEN '千克' THEN i.qty_per_unit*1000 WHEN '公斤' THEN i.qty_per_unit*1000 WHEN '克' THEN i.qty_per_unit ELSE 0 END)*$4::bigint),0)::bigint,
 coalesce(ceil(sum(CASE WHEN lower(i.consume_unit) NOT IN('g','kg','千克','公斤','克') THEN i.qty_per_unit ELSE 0 END)*$4::bigint),0)::bigint FROM %s.production_bom_version_items i WHERE i.version_id=$1 AND i.variant_id=$2 AND i.material_id=$3`,r.schema),route.VersionID,route.VariantID,rule.MaterialID,out.Bags).Scan(&m.Grams,&m.Units)
   if err!=nil{return out,err};materials[rule.MaterialID]=m
  }
		out.FeeLines, out.Fee, err = route.ProcessingCharges(out.Bags, rules, materials)
		if err != nil {
			return out, err
		}
		payload, err := json.Marshal(struct {
			Request app.PurchaseProcessingRequest
			Quote   app.PurchaseProcessingQuote
		}{request, out})
		if err != nil {
			return out, err
		}
		out.Token = fmt.Sprintf("%x", sha256.Sum256(payload))
		return out, nil
	}
	return out, fmt.Errorf("此规格没有可用的同源挂耳配方，请重新选择")
}
