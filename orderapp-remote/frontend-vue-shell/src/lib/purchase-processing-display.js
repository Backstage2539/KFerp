import { fulfillmentSavedGoodsCents } from './fulfillment-order-edit.js'

export function draftProcessingLine(row, goods, quote) {
  if (!row.purchase_processing || !quote) return null
  return {
    purchased: Number(row.qty), processed: Number(row.purchase_processing.processed_units),
    unit_price: Number(row.unit_price), goods: Number(goods), whole: quote.whole_units,
    grams: quote.route.drip_grams, expected: quote.bags, estimate: quote.fee,
  }
}

export function orderProcessingTotals(goods, lines) {
  if (!lines.length || lines.some(line => !line)) return null
  const goodsCents = Math.round(Number(goods) * 100)
  const feeCents = lines.reduce((sum, line) => sum + Math.round(Number(line.estimate) * 100), 0)
  return { goods: goodsCents / 100, estimate: feeCents / 100, total: (goodsCents + feeCents) / 100 }
}

export function savedProcessingTotals(order) {
  const goods = order?.fulfillment_mode
    ? fulfillmentSavedGoodsCents(order) / 100
    : Math.max(0, Number(order?.total_amount || 0) - Number(order?.discount_amount || 0))
  return orderProcessingTotals(goods, (order?.items || []).map(item => item.purchase_processing_status).filter(Boolean))
}
