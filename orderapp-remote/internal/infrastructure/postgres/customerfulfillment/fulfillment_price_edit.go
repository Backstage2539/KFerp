package customerfulfillment

import (
	"context"
	"fmt"
	"math"
	"strings"

	app "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/orderreview"
	postgressales "orderapp/internal/infrastructure/postgres/sales"

	"github.com/jackc/pgx/v5"
)

// Only production may be bypassed for an on-demand price correction. Reuse
// the normal guard for voids, shipments and physical stock movements.
func fulfillmentProductionPriceOnly(state salesapp.OrderEditState) bool {
	switch strings.TrimSpace(state.ProcessStatus) {
	case "生产中", "生产完成", "已生产完成":
		state.ProcessStatus = ""
	case "", "待处理", "待生产":
		if !state.HasWorkOrder && !state.HasProductionPlan && !state.HasProduceBatch {
			return false
		}
	default:
		return false
	}
	state.HasWorkOrder, state.HasProductionPlan, state.HasProduceBatch = false, false, false
	return salesapp.EvaluateOrderEditability(state).CanEdit
}

func (r *Repository) fulfillmentPriceBlock(ctx context.Context, tx pgx.Tx, v *app.FulfillmentOrderEditContext) (string, error) {
	scope, err := orderreview.StartupScope(ctx, tx, r.schema)
	if err != nil {
		return "", err
	}
	var open, mutable bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT
		COALESCE(to_jsonb(o)->>'resolution_status','open')='open' AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false),
		(%s), EXISTS(%s AND l.source_id=o.id)
		FROM %s.orders o WHERE o.id=$2`, scope.Order, r.issuedOrderGoodsSQL(), r.schema), v.CustomerID, v.OrderID).Scan(&open, &mutable, &v.GoodsBilled)
	switch {
	case err != nil:
		return "", err
	case !open:
		return "订单已关闭或暂停履约，不能编辑", nil
	case !mutable:
		return "订单已对账、已结账或有待处理更正，请先联系财务", nil
	case v.GoodsBilled && v.PriceOnly:
		return "订单货款已出账，请先联系财务处理", nil
	}
	return "", nil
}

func correctFulfillmentPrice(line *app.FulfillmentOrderEditItem, price float64) error {
	if math.IsNaN(price) || math.IsInf(price, 0) || price <= 0 || price > 100000000 || math.Round(price*100)/100 != price {
		return fmt.Errorf("单价须大于零，最多保留两位小数")
	}
	if line.DiscountAmount != 0 || line.DiscountValue != 0 {
		return fmt.Errorf("该商品包含历史行折扣，修改单价前请先通过财务流程核对折扣")
	}
	cents := int64(math.Round(price * 100))
	if line.Qty <= 0 || line.Qty > 1000000 || cents*line.Qty > 10000000000 {
		return fmt.Errorf("商品金额无效")
	}
	line.UnitPrice = price
	line.LineAmount = float64(cents*line.Qty) / 100
	line.BaseLineAmount = line.LineAmount
	line.PriceSelectionMode = "manual"
	line.PriceSourceJSON = postgressales.ManualPriceSnapshotJSON(line.PriceSourceJSON, line.SalesUnit, price)
	return nil
}

// The locked order is authoritative. Do not resolve today's catalog or replay
// purchase processing, weight freezing, allocations or fee calculations.
func productionPriceItems(v app.FulfillmentOrderEditContext, c app.FulfillmentOrderEditCommand) ([]app.FulfillmentOrderEditItem, error) {
	locked := salesapp.NewOrderEditConflictError("订单已进入生产，仅可修改原商品单价，不能修改商品、规格、数量或其他信息")
	if c.RecipientOnly || c.ReplacePendingWithStock || c.ServiceFeeCents != nil || c.AdjustmentReason != "" ||
		c.OrderDate != v.OrderDate || c.ReceiverName != v.ReceiverName || c.ReceiverPhone != v.ReceiverPhone ||
		c.ReceiverAddress != v.ReceiverAddress || (c.ReceiverCompany != nil && *c.ReceiverCompany != v.ReceiverCompany) ||
		c.Province != v.Province || c.City != v.City || c.District != v.District || c.Notes != v.Notes || len(c.Items) != len(v.Items) {
		return nil, locked
	}
	items := append([]app.FulfillmentOrderEditItem(nil), v.Items...)
	changed := false
	for idx, in := range c.Items {
		line := &items[idx]
		if in.ItemID != line.ItemID || in.ProductID != line.ProductID || in.BomSpecID != line.BomSpecID ||
			in.BomVariantID != line.BomVariantID || in.Qty != line.Qty || in.SpecG != line.SpecG ||
			in.SalesUnit != line.SalesUnit || in.PublicationID != line.PublicationID || in.PurchaseProcessing != nil ||
			in.SelectedPriceRowKey != "" || (in.PriceSelectionMode != "" && in.PriceSelectionMode != "auto") {
			return nil, locked
		}
		if in.UnitPrice != nil && *in.UnitPrice != line.UnitPrice {
			if err := correctFulfillmentPrice(line, *in.UnitPrice); err != nil {
				return nil, err
			}
			changed = true
		}
	}
	if !changed {
		return nil, fmt.Errorf("请先修改商品单价")
	}
	return items, nil
}

func (r *Repository) saveProductionPrices(ctx context.Context, tx pgx.Tx, v app.FulfillmentOrderEditContext, items []app.FulfillmentOrderEditItem) error {
	for idx, i := range items {
		if i.UnitPrice == v.Items[idx].UnitPrice {
			continue
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`WITH priced AS (
			UPDATE %[1]s.order_items SET unit_price=$3, price_overridden=true, line_total=$4,
				line_total_before_discount=$4, price_source_json=$5::jsonb
			WHERE order_id=$1 AND id=$2 RETURNING unit_price,line_total,price_source_json
		)
		UPDATE %[1]s.customer_direct_ship_request_items ri
		SET snapshot=ri.snapshot || jsonb_build_object('unit_price',p.unit_price,'line_amount',p.line_total,'price_source',p.price_source_json)
		FROM priced p WHERE ri.request_id=$6 AND ri.id=$7`, r.schema), v.OrderID, i.ItemID, i.UnitPrice, i.LineAmount, i.PriceSourceJSON, v.RequestID, i.RequestItemID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return salesapp.NewOrderEditConflictError("代发明细关联已变化，请重新打开订单")
		}
	}
	return nil
}
