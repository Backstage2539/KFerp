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
  if (['purchase_processing', 'processing_work', 'stock_dispatch_reference'].includes(row?.charge_type)) return false
  const amount = row?.due_cents ?? row?.amount_cents
  return row?.confirmation_status !== 'pending_billing' && (amount === undefined || Number(amount) > 0)
}

export function isMergedSource(bill) {
  return bill?.status === 'merged' || Number(bill?.merged_into_id) > 0
}

export function canMergeBill(bill) {
  return !isMergedSource(bill) && bill?.status === 'confirmed' && Number(bill.current_due_amount_cents) > 0 && Number(bill.batch_id) > 0
}

// An approved resolution may reopen a receivable without reversing cash
// already received. Legacy paid bills still require separate reconciliation.
export function billPaymentAction(bill) {
  if (isMergedSource(bill) || bill?.status === 'merge_preview') return ''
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

// Order numbers and waybills are display values. A processing job can also
// reference its sales order, but it has its own selection and billing flow.
export function billingOrderID(row) {
  if (['purchase_processing', 'processing_work', 'stock_dispatch_reference'].includes(row.charge_type)) return 0
  if (Number(row.order_id) > 0) return Number(row.order_id)
  if (Number(row.detail?.order_id) > 0) return Number(row.detail.order_id)
  return row.source_type === 'order' && Number(row.source_id) > 0 ? Number(row.source_id) : 0
}

export function billingSelectionTotals(rows) {
  const orders = new Set()
  let cents = 0
  for (const row of rows) {
    const id = billingOrderID(row)
    if (id) orders.add(id)
    cents += Number(row.due_cents ?? row.amount_cents ?? 0)
  }
  return { orders: orders.size, cents }
}

function orderSummary(id, rows) {
  const goods = rows.find(row => ['order_goods', 'product'].includes(row.charge_type))
  const details = rows.map(row => row.detail).filter(Boolean)
  const primary = goods?.detail || details[0]
  const number = details.find(d => d.order_no)?.order_no || rows.find(r => r.charge_type !== 'shipping' && r.source_no)?.source_no || '订单 #' + id
  // Shipment evidence may occur on the goods, service and freight rows.
  // Keep each distinct record once without changing the fee's own waybill.
  const shipments = new Map()
  for (const detail of details) {
    for (const shipment of detail.shipments || []) {
      const key = JSON.stringify([shipment.tracking_no, shipment.shipped_at, shipment.settlement_weight_kg])
      shipments.set(key, shipment)
    }
  }
  // Stock dispatches describe cargo even when a historical goods line also carries prices.
  const cargo = (primary?.fulfillment_mode === 'stock' || !primary?.items?.length) && details.find(d => d.cargo?.length)
  const billable = rows.filter(row => !(row.charge_type === 'shipping' && row.confirmation_status === 'pending_billing'))
  const total = (field, fallback) => billable.reduce((sum, row) => sum + Number(row[field] ?? row[fallback] ?? 0), 0)
  const statuses = new Set(rows.map(row => row.confirmation_status))
  return {
    id: 'billing-order-' + id,
    order_id: id, orderItems: rows, source_no: number,
    // Each fee carries the same whole-order dispatch record, including split parcels.
    processing_sources: primary?.fulfillment_mode === 'stock'
      ? rows.find(row => row.processing_sources?.length)?.processing_sources : undefined,
    occurred_at: goods?.occurred_at || rows[0].occurred_at,
    charge_type: goods?.charge_type || rows[0].charge_type,
    confirmation_status: statuses.size > 1 ? 'mixed' : rows[0].confirmation_status,
    receivable_cents: total('receivable_cents'), received_cents: total('received_cents'),
    due_cents: total('due_cents'), amount_cents: total('amount_cents'),
    issued_received_cents: total('issued_received_cents', 'received_cents'),
    detail: primary && {
      ...primary, order_no: number, order_id: id, shipments: [...shipments.values()],
      cargo: cargo?.cargo, cargo_source: cargo?.cargo_source,
    },
  }
}

// Only the display is grouped. Keep original rows and their identifiers for
// filter, selection, preview, issue and export requests.
export function groupBillingOrderLines(rows) {
  const groups = new Map()
  const result = []
  for (const row of rows) {
    const id = billingOrderID(row)
    if (!id) {
      result.push(row)
      continue
    }
    if (!groups.has(id)) {
      groups.set(id, [])
      result.push(id)
    }
    groups.get(id).push(row)
  }
  return result.map(entry => typeof entry === 'number' ? orderSummary(entry, groups.get(entry)) : entry)
}

// A missing fee is distinct from a recorded zero. Only real fee sources
// contribute to subtotals, and a mixed shipment contributes its fees once.
function dispatchSummary(sources, fees) {
  const quantities = new Map()
  for (const row of sources) {
    if (!row.unit || !(Number(row.quantity) > 0)) continue
    quantities.set(row.unit, (quantities.get(row.unit) || 0) + Number(row.quantity))
  }
  const quantity = [...quantities].map(([unit, n]) => Number(n.toFixed(9)) + ' ' + unit).join(' / ') || '—'
  const sum = type => {
    const amounts = fees.filter(row => row.charge_type === type && row.confirmation_status !== 'pending_billing' && row.due_cents != null)
    return amounts.length ? amounts.reduce((total, row) => total + Number(row.due_cents), 0) : null
  }
  const service = sum('direct_ship_service'), freight = sum('shipping')
  return { quantity, service, freight, total: service == null && freight == null ? null : (service || 0) + (freight || 0) }
}

export function groupUnbilledDispatches(rows) {
  const lines = groupBillingOrderLines(rows)
  const parents = new Map()
  for (const line of lines) {
    if (line.charge_type !== 'processing_work' || !line.processing_items?.length || !line.source_no) continue
    if (!parents.has(line.source_no) || line.confirmation_status === 'pending_billing') parents.set(line.source_no, line)
  }
  // Keep the first position in the API's paged result. A PJ outside the
  // current range or already billed supplies context only, never a new charge.
  const related = new Map()
  const groups = new Map()
  for (const line of lines) {
    const reference = line.charge_type === 'stock_dispatch_reference'
    if (!line.orderItems && !reference) continue
    const owner = line.processing_sources?.find(source => source.request_no)?.request_no
    const number = reference ? line.dispatch_parent_no : owner
    if (!owner || !number) continue
    const sources = line.processing_sources.filter(source => source.request_no === number)
    if (!sources.length) continue
    if (!groups.has(number)) {
      const parent = parents.get(number) || {
        id: 'dispatch:' + number, source_no: number, occurred_at: sources[0].request_date,
      }
      const group = { ...parent, dispatch: { orders: [] } }
      groups.set(number, group)
      related.set(parent, group)
    }
    const group = groups.get(number)
    group.dispatch.orders.push({
      ...line, sources, feeParent: reference ? owner : '',
      ...dispatchSummary(sources, line.orderItems || []),
    })
    related.set(line, group)
  }
  for (const { dispatch } of groups.values()) {
    const sources = dispatch.orders.flatMap(order => order.sources)
    const fees = dispatch.orders.flatMap(order => order.orderItems || [])
    Object.assign(dispatch, dispatchSummary(sources, fees))
  }
  const visible = new Set()
  for (const line of lines) {
    if (related.has(line)) visible.add(related.get(line))
    else if (line.charge_type !== 'stock_dispatch_reference') visible.add(line)
  }
  return [...visible]
}
