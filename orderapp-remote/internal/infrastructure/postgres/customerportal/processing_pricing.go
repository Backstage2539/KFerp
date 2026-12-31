package customerportal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	sales "orderapp/internal/application/sales"
	infra "orderapp/internal/infrastructure/postgres"
)

func (r Repository) processingPriceTemplateOptions(ctx context.Context) ([]app.ProcessingPriceTemplateOption, error) {
	if !portalRelationExists(ctx, r.pool, r.schema+".outsource_template_versions") {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT t.id,t.name,v.version_no FROM %[1]s.outsource_templates t JOIN LATERAL (SELECT id,version_no FROM %[1]s.outsource_template_versions WHERE template_id=t.id AND status='published' ORDER BY version_no DESC LIMIT 1) v ON true WHERE t.active AND EXISTS(SELECT 1 FROM %[1]s.outsource_template_rules a WHERE a.version_id=v.id) ORDER BY t.name`, r.schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []app.ProcessingPriceTemplateOption
	for rows.Next() {
		var item app.ProcessingPriceTemplateOption
		if err := rows.Scan(&item.ID, &item.Name, &item.Version); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (r Repository) bindProcessingPriceTemplateTx(ctx context.Context, tx pgx.Tx, customerID, id int64, actor string) error {
	var old int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT processing_price_template_id FROM %s.customer_portal_profiles WHERE customer_id=$1 FOR UPDATE", r.schema), customerID).Scan(&old); err != nil {
		return err
	}
	if old == id {
		return nil
	}
	if id < 0 {
		return app.ErrProcessingPriceTemplateInvalid
	}
	if id > 0 {
		var version int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT v.id FROM %[1]s.outsource_templates t JOIN LATERAL (SELECT id FROM %[1]s.outsource_template_versions WHERE template_id=t.id AND status='published' ORDER BY version_no DESC LIMIT 1) v ON true WHERE t.id=$1 AND t.active AND EXISTS(SELECT 1 FROM %[1]s.outsource_template_rules x WHERE x.version_id=v.id) FOR SHARE OF t`, r.schema), id).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
			return app.ErrProcessingPriceTemplateInvalid
		} else if err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_portal_profiles SET processing_price_template_id=$2 WHERE customer_id=$1", r.schema), customerID, id); err != nil {
		return err
	}
	return infra.AuditInsertTx(ctx, tx, r.schema, actor, "customer_portal_profile", &customerID, "update", infra.StrPtr("processing_price_template_id"), infra.StrPtr(fmt.Sprint(old)), infra.StrPtr(fmt.Sprint(id)), infra.AuditMeta{"customer_id": customerID})
}

func (r Repository) processingTemplateIDTx(ctx context.Context, tx pgx.Tx, customerID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE((to_jsonb(p)->>'processing_price_template_id')::bigint,0) FROM %s.customer_portal_profiles p WHERE customer_id=$1 FOR SHARE", r.schema), customerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
func (r Repository) customerHasProcessingTemplateTx(ctx context.Context, tx pgx.Tx, customerID int64) (bool, error) {
	id, err := r.processingTemplateIDTx(ctx, tx, customerID)
	return id > 0, err
}
func (r Repository) pricePreparedProcessingRequestTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand, prepared preparedProcessingRequest) (preparedProcessingRequest, error) {
	var quote sales.ProcessingQuote
	var original *sales.ProcessingQuote
	if cmd.PricingRequestID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT pricing_quote FROM %s.processing_job_requests WHERE customer_id=$1 AND id=$2", r.schema), cmd.CustomerID, cmd.PricingRequestID).Scan(&original); err != nil {
			return prepared, err
		}
		if original == nil {
			return prepared, nil
		}
		quote.TemplateID = original.TemplateID
		quote.TemplateVersionID = original.TemplateVersionID
	} else {
		id, err := r.processingTemplateIDTx(ctx, tx, cmd.CustomerID)
		if err != nil {
			return prepared, err
		}
		if id == 0 {
			if prepared.PrivateProduct {
				return prepared, app.ProcessingPricingConfigurationError{Reason: "客户尚未配置代加工费用模板，请联系工厂"}
			}
			return prepared, nil
		}
		quote.TemplateID = id
	}
	rules, err := r.loadProcessingRulesTx(ctx, tx, &quote, prepared.PrivateProduct)
	if err != nil {
		return prepared, err
	}
	if len(rules) == 0 {
		if prepared.PrivateProduct {
			return prepared, app.ProcessingPricingConfigurationError{Reason: "客户代加工费用模板缺少计价规则，请联系工厂"}
		}
		return prepared, fmt.Errorf("代加工模板缺少计价规则")
	}
	if prepared.PrivateProduct {
		if err := r.validatePrivateProductMaterialPricesTx(ctx, tx, prepared.Preview.Materials, rules); err != nil {
			return prepared, err
		}
	}
	quote.Lines = []sales.ProcessingBillingLine{}
	sharedRoastPriced := false
	for i, item := range prepared.Preview.Items {
		resolved := prepared.Resolved[i]
		outputGrams := float64(item.NeedG)
		if outputGrams == 0 {
			outputGrams = float64(item.Qty) * prepared.Identities[item.LineNo].OutputGrams
		}
		if factor := portalProcessingWeightUnitGrams(item.InventoryUnit); factor > 0 {
			outputGrams = float64(item.Qty) * factor
		}
		inputGrams := resolved.InputG
		if inputGrams == 0 {
			for _, n := range resolved.Materials {
				inputGrams += n.RequiredG
			}
		}
		m := sales.ProcessingBillingMetrics{ActualInputKG: float64(inputGrams) / 1000, ActualOutputKG: outputGrams / 1000, ActualUnits: float64(item.Qty), InventoryUnit: item.InventoryUnit, GramsPerUnit: outputGrams / float64(item.Qty), Operations: map[int64]sales.ProcessingOperationMeasure{}}
		rootInputKG := m.ActualInputKG
		if prepared.TypeMeasure != nil {
			rootInputKG, m.ActualInputKG, m.ActualOutputKG = prepared.TypeMeasure.quantities(item.Qty)
			m.GramsPerUnit = prepared.TypeMeasure.NetGrams
		}
		var saved bool
		if original != nil {
			for _, entry := range original.Items {
				if entry.LineNo == item.LineNo {
					m.BagsPerBox = entry.BagsPerBox
					m.GramsPerUnit = entry.GramsPerUnit
					if entry.GramsPerUnit > 0 {
						m.ActualOutputKG = float64(item.Qty) * entry.GramsPerUnit / 1000
					}
					saved = true
					break
				}
			}
		}
		if !saved && item.ProductID > 0 {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN p.product_kind='drip_bag' THEN COALESCE((to_jsonb(p)->>'drip_box_bag_count')::numeric,0)::float8 ELSE 0 END FROM %s.products p WHERE id=$1`, r.schema), item.ProductID).Scan(&m.BagsPerBox); err != nil {
				return prepared, err
			}
		}
		frozenItem := sales.ProcessingQuoteItem{LineNo: item.LineNo, BagsPerBox: m.BagsPerBox, InventoryUnit: item.InventoryUnit, GramsPerUnit: m.GramsPerUnit}
		m.FactoryMaterialNet = forecastFactoryMaterials(item.Materials)
		for _, op := range item.Operations {
			if slices.Contains(item.OperationStepIDs, op.StepID) {
				frozenItem.OperationIDs = append(frozenItem.OperationIDs, op.OperationID)
				measure := sales.ProcessingOperationMeasure{InputKG: rootInputKG, OutputKG: m.ActualOutputKG, OutputQty: m.ActualUnits, OutputUnit: m.InventoryUnit}
				if prepared.TypeMeasure != nil && prepared.TypeMeasure.GrindYield > 0 && op.OutputType == "material" {
					measure = sales.ProcessingOperationMeasure{InputKG: m.ActualInputKG, OutputKG: rootInputKG, OutputQty: rootInputKG, OutputUnit: "kg"}
				}
				if op.OutputType == "material" {
					for _, material := range item.Materials {
						if up := material.Upstream; up != nil && material.MaterialID == op.OutputID {
							// Charge only the additional intermediate produced in this order.
							measure = sales.ProcessingOperationMeasure{InputKG: float64(up.RequiredG) / 1000, OutputKG: float64(up.OutputG) / 1000, OutputQty: float64(up.OutputG) / 1000, OutputUnit: "kg"}
							break
						}
					}
				}
				m.Operations[op.OperationID] = measure
			}
		}
		if prepared.Roast != nil {
			prepared.Roast.pricing(i, &m, item)
			frozenItem.GramsPerUnit = m.GramsPerUnit
			frozenItem.BagsPerBox = m.BagsPerBox
		}
		// The batch planner splits bags and cartons into separate items. A
		// matching bundle needs the recursive plan to settle both together.
		if original == nil && prepared.Roast != nil && i > 0 && prepared.Roast.Ordered[i].Edge.Kind == "carton" {
			for _, rule := range rules {
				if rule.CombinedOperationID > 0 && slices.Contains(frozenItem.OperationIDs, rule.OperationID) &&
					slices.Contains(quote.Items[i-1].OperationIDs, rule.CombinedOperationID) &&
					(rule.ProductID == 0 || rule.ProductID == item.ProductID && rule.BomSpecID == item.BomSpecID) {
					return prepared, app.ProcessingPricingConfigurationError{Reason: "该装盒规格使用制袋装盒组合价，请选择盒装商品按成品目标下单"}
				}
			}
		}
		quote.Items = append(quote.Items, frozenItem)
		// Only the first item carries the shared roast. Additional bean sizes
		// still need to match any separately configured packaging rules.
		processingMatched := prepared.Roast != nil && sharedRoastPriced && prepared.Roast.Ordered[i].Edge.Kind == "bean"
		applicable := processingMatched
		itemRules, err := sales.SingleProductProcessingRules(item.ProductID, item.BomSpecID, m, rules)
		if err != nil {
			return prepared, app.ProcessingPricingConfigurationError{Reason: err.Error()}
		}
		for _, rule := range itemRules {
			if prepared.Roast != nil && rule.OperationID == 0 {
				if i != 0 && (rule.Basis == sales.BillingBasisFixedPerWorkOrder || rule.Basis == sales.BillingBasisActualInputKG) || m.ActualUnits == 0 && (rule.Basis == sales.BillingBasisActualOutputKG || rule.Basis == sales.BillingBasisActualUnits) {
					processingMatched = true
					applicable = true
					continue
				}
			}
			if _, ok := m.Operations[rule.OperationID]; rule.OperationID > 0 && !ok {
				continue
			}
			if rule.Basis == sales.BillingBasisFactoryMaterialConsumed {
				if _, ok := m.FactoryMaterialNet[rule.MaterialID]; !ok {
					continue
				}
			} else if prepared.PrivateProduct && rule.Basis == sales.BillingBasisFactoryMaterialActualCost && len(m.FactoryMaterialNet) == 0 {
				continue
			} else if rule.FeeType != "material" {
				processingMatched = true
			}
			applicable = true
			if rule.Basis == sales.BillingBasisFactoryMaterialActualCost || rule.Basis == sales.BillingBasisActualMinutes || rule.Basis == sales.BillingBasisActualOutputKG && m.ActualOutputKG == 0 || rule.Basis == sales.BillingBasisActualInputKG && m.ActualInputKG == 0 {
				quote.Pending = append(quote.Pending, fmt.Sprintf("%s · %s待实际确认", item.ProductName, rule.Name))
				continue
			}
			lines, subtotal, err := sales.CalculateProcessingBillingLines(m, []sales.OutsourceTemplateRule{rule})
			if err != nil {
				return prepared, err
			}
			if prepared.Roast != nil && i == 0 && rule.DynamicProcessing && rule.ProductID == 0 &&
				rule.OperationID == prepared.Roast.Raw.OperationID && rule.Basis == sales.BillingBasisActualInputKG && len(lines) > 0 {
				sharedRoastPriced = true
			}
			for _, line := range lines {
				line.LineNo = item.LineNo
				quote.Lines = append(quote.Lines, line)
			}
			quote.TotalAmount = math.Round((quote.TotalAmount+subtotal)*100) / 100
		}
		if prepared.PrivateProduct && !processingMatched {
			return prepared, app.ProcessingPricingConfigurationError{Reason: fmt.Sprintf("%s 缺少与所选工序匹配的加工费，请联系工厂", item.ProductName)}
		}
		if !applicable {
			return prepared, fmt.Errorf("%s 未匹配到所选工序的加工价目，请核对客户模板", item.ProductName)
		}
	}
	prepared.Preview.PricingQuote = &quote
	return prepared, nil
}
func (r Repository) refreshProcessingRequestQuoteTx(ctx context.Context, tx pgx.Tx, customerID, requestID int64, prepared preparedProcessingRequest) error {
	if prepared.Preview.PricingQuote == nil {
		return nil
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests SET pricing_quote=$3 WHERE id=$1 AND customer_id=$2 AND (pricing_quote IS NULL OR (pricing_quote->>'template_version_id')::bigint=$4)`, r.schema), requestID, customerID, prepared.Preview.PricingQuote, prepared.Preview.PricingQuote.TemplateVersionID)
	if err == nil && tag.RowsAffected() != 1 {
		return fmt.Errorf("申请价格版本已变化")
	}
	return err
}

func (r Repository) loadProcessingRulesTx(ctx context.Context, tx pgx.Tx, quote *sales.ProcessingQuote, private bool) ([]sales.OutsourceTemplateRule, error) {
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT t.name,v.id,v.version_no FROM %[1]s.outsource_templates t JOIN %[1]s.outsource_template_versions v ON v.template_id=t.id WHERE t.id=$1 AND (($2::bigint>0 AND v.id=$2) OR ($2=0 AND t.active AND v.status='published')) ORDER BY v.version_no DESC LIMIT 1`, r.schema), quote.TemplateID, quote.TemplateVersionID).Scan(&quote.TemplateName, &quote.TemplateVersionID, &quote.VersionNo); err != nil {
		if private && errors.Is(err, pgx.ErrNoRows) {
			return nil, app.ProcessingPricingConfigurationError{Reason: "客户代加工费用模板没有可用版本，请联系工厂"}
		}
		return nil, fmt.Errorf("无有效加工价目版本: %w", err)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,fee_type,name,basis,unit_price,pricing_json FROM %s.outsource_template_rules WHERE version_id=$1 ORDER BY sort_order,id`, r.schema), quote.TemplateVersionID)
	if err != nil {
		return nil, err
	}
	rules, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sales.OutsourceTemplateRule, error) {
		var rule sales.OutsourceTemplateRule
		err := row.Scan(&rule.ID, &rule.FeeType, &rule.Name, &rule.Basis, &rule.UnitPrice, &rule.ProcessingRulePricing)
		return rule, err
	})
	if err != nil {
		return nil, err
	}
	return rules, nil
}
