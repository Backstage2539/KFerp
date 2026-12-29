export function moneyFromCents(value) {
  return (Number(value || 0) / 100).toFixed(2)
}

export function customerBillingTotals({ unbilled = [], bills = [] } = {}) {
  const unbilledCents = unbilled.reduce((sum, row) => sum + Math.max(0, Number(row.due_cents || row.due_amount_cents || 0)), 0)
  const issuedCents = bills.reduce((sum, row) => sum + Math.max(0, Number(row.due_amount_cents || 0)), 0)
  return {
    total_unpaid_cents: unbilledCents + issuedCents,
    unbilled_cents: unbilledCents,
    issued_cents: issuedCents,
  }
}

export function isCustomerOrderFullyPaid(value) {
  const status = String(value || '').trim().toLowerCase()
  return ['已付款', '已收款', '已支付', '已收清', '全额付款', '付款完成', 'paid', 'fully_paid', 'fully-paid'].includes(status)
}

// The list carries the current receivable after credits. Missing amounts and
// unverified payments must never be inferred from an empty unpaid_amount.
export function customerOrderPayment(row, shipped = false) {
  const total = row?.grand_total
  const raw = typeof total === 'number' || typeof total === 'string' ? String(total).trim() : ''
  const value = /^(?:\d+|\d*\.\d{1,2})$/.test(raw) ? Number(raw) : NaN
  const amount = Number.isFinite(value) ? value.toFixed(2) : ''
  const status = String(row?.pay_status || '').trim()
  const bill = amount && !row.is_void && !['closed', 'cancelled', 'canceled'].includes(row.resolution_status)
    ? row.fulfillment_bill_status : ''
  if (bill === 'settled') return { amount, label: '已结账', rowClass: shipped ? 'order-row-complete' : '' }
  if (amount === '0.00') {
    if (row.resolution_status === 'closed') return { amount, label: '已关闭 · 无应收', rowClass: '' }
    if (row.fulfillment_mode === 'stock') {
      if (bill === 'unbilled') return { amount, label: '费用未出账', rowClass: '' }
      if (bill === 'outstanding') return { amount, label: '已出账 · 未结清', rowClass: 'order-row-unpaid' }
      return { amount, label: '本单无应收', note: '运费和服务费另结', rowClass: '' }
    }
    if (status === '无需收款') return { amount, label: status, rowClass: '' }
  }
  const paid = isCustomerOrderFullyPaid(status)
  return {
    amount,
    label: status || '待核对',
    rowClass: paid ? (shipped ? 'order-row-complete' : '') : 'order-row-unpaid',
  }
}

export function customerBillingRowClass(row, shipped = false) {
  return customerOrderPayment(row, shipped).rowClass
}

export function pageSelectionState(rows = [], selected = new Set()) {
  const ids = rows.filter(isSelectableBillingRow).map((row) => String(row.id))
  const count = ids.filter((id) => selected.has(id)).length
  return { checked: ids.length > 0 && count === ids.length, indeterminate: count > 0 && count < ids.length }
}

export function togglePageSelection(rows = [], selected = new Set(), checked = false) {
  const next = new Set(selected)
  for (const row of rows.filter(isSelectableBillingRow)) {
    const id = String(row.id)
    if (checked) next.add(id)
    else next.delete(id)
  }
  return next
}

export function visibleChargeSelection(rows = [], selected = new Set()) {
  return new Set(rows.filter(isSelectableBillingRow).map((row) => String(row.id)).filter((id) => selected.has(id)))
}

export function isSelectableBillingRow(row) {
  if (row?.charge_type === 'purchase_processing' || row?.charge_type === 'processing_work') return false
  const amount = row?.due_cents ?? row?.amount_cents
  return row?.confirmation_status !== 'pending_billing' && (amount === undefined || Number(amount) > 0)
}

// An approved resolution may reopen a receivable without reversing cash
// already received. Legacy paid bills still require separate reconciliation.
export function billPaymentAction(bill) {
  if (bill?.status === 'confirmed' && Number(bill?.current_due_amount_cents || 0) > 0) return 'pay'
  if (bill?.payment_additional_allowed && Number(bill?.current_due_amount_cents || 0) > 0 && bill?.status === 'paid' && bill?.payment_reversible) return 'pay'
  if (bill?.payment_reversible) return 'reverse'
  if (bill?.status === 'confirmed' && Number(bill?.current_due_amount_cents || 0) > 0) return 'pay'
  return ''
}
import { parseCombinedMoneyCents } from './combined-order-payment.js'

export function billingPartialAllocation(lines, values) {
  const allocations=[]; let total=0
  for (const line of lines || []) {
    const raw=String(values?.[line.id] ?? '').trim()
    if (!raw) continue
    const amount=parseCombinedMoneyCents(raw), id=Number(line.id), due=Number(line.due_cents)
    if (!Number.isSafeInteger(id) || id<=0 || !Number.isSafeInteger(due) || amount<=0 || amount>due || !Number.isSafeInteger(total+amount)) throw new Error('明细本次分配金额须大于零且不超过待收')
    total+=amount; allocations.push({line_id:id,amount_cents:amount})
  }
  if (!allocations.length) throw new Error('请填写至少一条账单明细的收款金额')
  return {actual_cents:total,allocations}
}
