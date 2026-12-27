import { customerOrderPayment } from './customer-billing.js'

// Only override the employee payment marker when the fulfillment ledger or
// the absence of a current receivable determines the status.
export function listBillingPayment(row) {
  if (!row || row.is_void || ['cancelled', 'canceled'].includes(row.resolution_status)) return null
  if (row.fulfillment_mode !== 'stock' && row.fulfillment_bill_status !== 'settled' && row.resolution_status !== 'closed') return null
  const payment = customerOrderPayment(row, isShipped(row))
  if (payment.amount === '0.00' && (row.fulfillment_mode === 'stock' || row.resolution_status === 'closed')) return payment
  if (payment.amount && row.fulfillment_bill_status === 'settled' && row.resolution_status !== 'closed') return payment
  return null
}

export function isShipped(row) {
  return String(row?.ship_status || '').includes('已发货')
}

export function isUnpaid(row, billing = listBillingPayment(row)) {
  if (billing) return billing.rowClass === 'order-row-unpaid'
  const status = String(row?.pay_status || '').trim()
  return status === '' || status.includes('未')
}

function isPaid(row) {
  return /已付款|已收款|已支付/.test(String(row?.pay_status || '').trim())
}

function isUnproduced(row) {
  const status = String(row?.process_status || '').trim()
  if (!status) return true
  return !(status.includes('生产完成') || status === '无需生产' || status === '库存待发货')
}

export function orderRowClass(row, highlighted = false) {
  const billing = listBillingPayment(row)
  const unpaid = isUnpaid(row, billing)
  const shipped = isShipped(row)
  const shippedPaid = billing ? billing.rowClass === 'order-row-complete' : !row?.is_void && !unpaid && shipped && isPaid(row)
  return {
    voided: row?.is_void,
    'highlight-new': highlighted,
    'state-unpaid': unpaid,
    'state-shipped-paid': shippedPaid,
    'state-unshipped': !highlighted && !unpaid && !shipped,
    'state-unproduced': !billing && !highlighted && !unpaid && shipped && !shippedPaid && isUnproduced(row),
  }
}
