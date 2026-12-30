package sales

import (
	"context"
	"fmt"
	"strings"
)

// Amounts are explicit cents. An omitted amount cannot accidentally waive a fee.
type ProcessingRepriceLine struct {
	RuleID      int64  `json:"rule_id"`
	AmountCents *int64 `json:"amount_cents"`
}

type RepriceProcessingCommand struct {
	TemplateID  int64                   `json:"template_id,omitempty"`
	CustomerID  int64                   `json:"customer_id"`
	WorkOrderID int64                   `json:"work_order_id"`
	Mode        string                  `json:"mode"`
	Lines       []ProcessingRepriceLine `json:"lines"`
	Reason      string                  `json:"reason"`
	PreviewHash string                  `json:"preview_hash"`
	Actor       string                  `json:"-"`
}

func (c RepriceProcessingCommand) Validate(save bool) error {
	if c.CustomerID <= 0 || c.WorkOrderID <= 0 {
		return fmt.Errorf("请选择客户和加工工单")
	}
	if save && (strings.TrimSpace(c.PreviewHash) == "" || strings.TrimSpace(c.Reason) == "") {
		return fmt.Errorf("请先预览并填写费用调整原因")
	}
	switch c.Mode {
	case "latest":
		if len(c.Lines) > 0 {
			return fmt.Errorf("按最新模板更新时不能同时修改金额")
		}
	case "manual":
		if save && len(c.Lines) == 0 {
			return fmt.Errorf("请选择要修改的加工费")
		}
	default:
		return fmt.Errorf("请选择费用更新方式")
	}
	seen := map[int64]bool{}
	for _, line := range c.Lines {
		if line.RuleID <= 0 || seen[line.RuleID] || line.AmountCents == nil || *line.AmountCents < 0 || *line.AmountCents >= 100_000_000_000_000 {
			return fmt.Errorf("费用项目重复或金额无效")
		}
		seen[line.RuleID] = true
	}
	return nil
}

type processingRepriceRepository interface {
	RepriceProcessing(context.Context, RepriceProcessingCommand, bool) (ProcessingBillingPreview, error)
}

func (s *Service) RepriceProcessing(ctx context.Context, c RepriceProcessingCommand, save bool) (ProcessingBillingPreview, error) {
	c.Mode = strings.TrimSpace(c.Mode)
	c.Reason = strings.TrimSpace(c.Reason)
	c.Actor = normalizedProcessingBillingActor(c.Actor)
	if err := c.Validate(save); err != nil {
		return ProcessingBillingPreview{}, err
	}
	repo, ok := s.repo.(processingRepriceRepository)
	if !ok {
		return ProcessingBillingPreview{}, fmt.Errorf("当前环境不支持修改加工费用")
	}
	return repo.RepriceProcessing(ctx, c, save)
}

// Reuse the same distinction between fee types and billing bases as template
// validation. Work order identity already determines the product and spec.
func billedOperation(line ProcessingBillingLine) dynamicSlot {
	return dynamicKey(ProcessingRulePricing{OperationID: line.OperationID, MaterialID: line.MaterialID}, line.FeeType, line.Basis)
}

// ApplyUpdatedProcessingTiers binds the new single-product price to the
// quantity estimated for the same operation. Rule IDs change on publication.
// A new service with no matching estimate keeps its measured-quantity price.
func ApplyUpdatedProcessingTiers(actual, estimate []ProcessingBillingLine, rules []OutsourceTemplateRule) float64 {
	var total float64
	for i := range actual {
		line := &actual[i]
		for _, rule := range rules {
			if rule.ID != line.RuleID || len(rule.Tiers) == 0 {
				continue
			}
			for _, quoted := range estimate {
				if quoted.BillingUnit != line.BillingUnit || billedOperation(quoted) != billedOperation(*line) {
					continue
				}
				tier := rule.priceFor(quoted.BaseQuantity)
				line.TierMinQuantity, line.UnitPrice = tier.MinQuantity, tier.UnitPrice
				line.Amount = roundProcessingMoney(line.BaseQuantity * line.UnitPrice)
				break
			}
			break
		}
		total = roundProcessingMoney(total + line.Amount)
	}
	return total
}

// Compare actual services, not version-specific rule IDs. A combined operation
// may become separate lines (or vice versa), but both steps must be covered.
func ValidateProcessingCoverage(previous OutsourceTemplate, before []ProcessingBillingLine, next OutsourceTemplate, after []ProcessingBillingLine) error {
	keys := func(template OutsourceTemplate, line ProcessingBillingLine) []dynamicSlot {
		key := billedOperation(line)
		out := []dynamicSlot{key}
		for _, rule := range template.Rules {
			if rule.ID == line.RuleID && rule.CombinedOperationID > 0 {
				key.op = rule.CombinedOperationID
				out = append(out, key)
				break
			}
		}
		return out
	}
	covered := map[dynamicSlot]bool{}
	for _, line := range after {
		for _, key := range keys(next, line) {
			covered[key] = true
		}
	}
	for _, line := range before {
		if line.Amount == 0 && line.CalculatedAmount == 0 {
			continue
		}
		for _, key := range keys(previous, line) {
			if !covered[key] {
				return fmt.Errorf("最新模板缺少与「%s」对应的收费项目，请核对模板后再更新", line.FeeName)
			}
		}
	}
	return nil
}
