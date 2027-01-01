import test from 'node:test'
import assert from 'node:assert/strict'
import {
  customerBillingTotals,
  customerBillingRowClass,
  customerOrderPayment,
  isCustomerOrderFullyPaid,
  pageSelectionState,
  togglePageSelection,
  visibleChargeSelection,
  billPaymentAction,
} from './customer-billing.js'

test('bill payment actions respect outstanding amount and recorded reversal eligibility', () => {
  assert.equal(billPaymentAction({ status: 'confirmed', current_due_amount_cents: 500 }), 'pay')
  assert.equal(billPaymentAction({ status: 'paid', current_due_amount_cents: 0, payment_reversible: true }), 'reverse')
  assert.equal(billPaymentAction({ status: 'paid', current_due_amount_cents: 500, payment_reversible: true }), 'reverse')
  assert.equal(billPaymentAction({ status: 'paid', current_due_amount_cents: 0 }), '')
  assert.equal(billPaymentAction({ status: 'settled', current_due_amount_cents: 500 }), '')
  assert.equal(billPaymentAction({ status: 'confirmed', current_due_amount_cents: 0 }), '')
})

test('billing totals count only unpaid amounts across unbilled fees and issued bills', () => {
  assert.deepEqual(customerBillingTotals({
    unbilled: [{ due_cents: 1200 }, { due_cents: 300 }],
    bills: [{ due_amount_cents: 800 }, { due_amount_cents: 0 }],
  }), { total_unpaid_cents: 2300, unbilled_cents: 1500, issued_cents: 800 })
})

test('page selection is tri-state and only toggles rows on the current page', () => {
  const rows = [{ id: 1 }, { id: 2 }, { id: 3 }]
  assert.deepEqual(pageSelectionState(rows, new Set(['1'])), { checked: false, indeterminate: true })
  assert.deepEqual(togglePageSelection(rows, new Set(['1']), true), new Set(['1', '2', '3']))
  assert.deepEqual(togglePageSelection(rows, new Set(['1', '2', '3', '9']), false), new Set(['9']))
})

test('selection follows only visible eligible charge rows after filtering', () => {
  assert.deepEqual(visibleChargeSelection(
    [{ id: 1, confirmation_status: 'confirmed' }, { id: 2, confirmation_status: 'pending_billing' }],
    new Set(['1', '2']),
  ), new Set(['1']))
})

test('unpaid shipped orders remain red; only fully paid shipped orders are green', () => {
  assert.equal(isCustomerOrderFullyPaid('未付款'), false)
  assert.equal(isCustomerOrderFullyPaid('部分付款'), false)
  assert.equal(isCustomerOrderFullyPaid('已付款'), true)
  assert.equal(customerBillingRowClass({ pay_status: '未付款' }, true), 'order-row-unpaid')
  assert.equal(customerBillingRowClass({ pay_status: '已支付' }, true), 'order-row-complete')
  assert.equal(customerBillingRowClass({ pay_status: '已收款' }, true), 'order-row-complete')
  assert.equal(customerBillingRowClass({ pay_status: '已付款' }, false), '')
  assert.equal(customerBillingRowClass({ pay_status: '已付款' }, true), 'order-row-complete')
})

test('approved resolution allows collecting reopened receivable while preserving old payment', () => {
 assert.equal(billPaymentAction({status:'paid',current_due_amount_cents:6000,payment_reversible:true,payment_additional_allowed:true}),'pay')
})

test('部分账单收款只采用人工指定的明细金额', async () => {
 const {billingPartialAllocation}=await import('./customer-billing.js')
 const lines=[{id:11,due_cents:6000},{id:12,due_cents:300}]
 assert.deepEqual(billingPartialAllocation(lines,{11:'40.00',12:'3.00'}),{actual_cents:4300,allocations:[{line_id:11,amount_cents:4000},{line_id:12,amount_cents:300}]})
 assert.throws(()=>billingPartialAllocation(lines,{11:'60.01'}))
 assert.throws(()=>billingPartialAllocation(lines,{}))
})

test('零应收库存代发和已关闭订单不标欠款，也不当作已收款', () => {
  for (const grand_total of ['.00', '0.00', '0', 0]) {
    const stock = { fulfillment_mode: 'stock', pay_status: '', grand_total }
    const closed = { resolution_status: 'closed', pay_status: '未付款', grand_total }
    assert.equal(customerBillingRowClass(stock, true), '')
    assert.equal(customerBillingRowClass(stock, false), '')
    assert.equal(customerBillingRowClass(closed, false), '')
  }
  assert.equal(customerBillingRowClass({ grand_total: '.00', pay_status: '无需收款' }, true), '')
})

test('缺失或无效的金额不能当成零，订单已关闭或使用库存也不能掩盖应收', () => {
  for (const grand_total of [undefined, null, '', ' ', '无', false, '0.01', '80.00']) {
    const row = { grand_total, unpaid_amount: '', finance_review: { actual_cents: null } }
    assert.equal(customerBillingRowClass({ ...row, fulfillment_mode: 'stock', pay_status: '' }, true), 'order-row-unpaid')
    assert.equal(customerBillingRowClass({ ...row, resolution_status: 'closed', pay_status: '未付款' }), 'order-row-unpaid')
  }
})

test('履约账单已结清时保留订单应收，已发货才标记完成', () => {
  const stock = { grand_total: '.00', fulfillment_mode: 'stock', pay_status: '', fulfillment_bill_status: 'settled' }
  assert.deepEqual(customerOrderPayment(stock, true), {
    amount: '0.00', label: '已结账', rowClass: 'order-row-complete',
  })
  assert.deepEqual(customerOrderPayment({ grand_total: '1128.00', pay_status: '已付款', fulfillment_bill_status: 'settled' }), {
    amount: '1128.00', label: '已结账', rowClass: '',
  })
  for (const fulfillment_bill_status of ['', 'paid', undefined]) {
    assert.equal(customerOrderPayment({ ...stock, fulfillment_bill_status }).label, '本单无应收')
  }
})

test('费用未出账与账单未结清仅替代零元库存代发的收款提示', () => {
  for (const [fulfillment_bill_status, label] of [['unbilled', '费用未出账'], ['outstanding', '已出账 · 未结清']]) {
    const stock = { fulfillment_bill_status, fulfillment_mode: 'stock', grand_total: 0 }
    assert.deepEqual(customerOrderPayment(stock, true), {
      amount: '0.00', label, rowClass: fulfillment_bill_status === 'outstanding' ? 'order-row-unpaid' : '',
    })
    assert.equal(customerOrderPayment({ ...stock, grand_total: '0.01', pay_status: '部分付款' }).label, '部分付款')
    assert.equal(customerOrderPayment({ ...stock, fulfillment_mode: 'on_demand', pay_status: '未付款' }).label, '未付款')
  }
})

test('金额无效、订单关闭或作废时不套用履约账单状态', () => {
  const stock = { fulfillment_mode: 'stock', grand_total: '.00' }
  for (const row of [
    ...[null, undefined, '', '无', '-1.00', false, '9'.repeat(400), [0]].map(grand_total => ({ ...stock, grand_total })),
    { ...stock, resolution_status: 'closed' },
    { ...stock, resolution_status: 'closed', grand_total: '20.00', pay_status: '未付款' },
    { ...stock, is_void: true },
    { ...stock, resolution_status: 'cancelled' },
  ]) {
    for (const fulfillment_bill_status of ['settled', 'unbilled', 'outstanding']) {
      assert.deepEqual(customerOrderPayment({ ...row, fulfillment_bill_status }, true), customerOrderPayment(row, true))
    }
  }
})

test('按订单真实标识汇总，不能按单号合并独立费用、加工或同名订单', async () => {
  const { groupBillingOrderLines, billingSelectionTotals } = await import('./customer-billing.js')
  const goods = { id: 'goods', source_type: 'order', source_id: 61, source_no: 'SO-61', charge_type: 'order_goods',
    receivable_cents: 5200, received_cents: 100, due_cents: 5100, amount_cents: 5100,
    detail: { order_id: 61, order_no: 'SO-61', items: [{ item_name: '山茶' }], shipments: [{ tracking_no: 'A' }] } }
  const fee = { id: 'service', source_type: 'customer_fee_item', source_id: 8, order_id: 61, charge_type: 'direct_ship_service',
    receivable_cents: 50, received_cents: 0, due_cents: 50, amount_cents: 50 }
  const shipping = { ...fee, id: 'ship', charge_type: 'shipping', order_id: 0, source_no: 'SF-55',
    detail: { order_id: 61, order_no: 'SO-61', shipments: [{ tracking_no: 'A' }, { tracking_no: 'B' }] } }
  const others = [
    { ...fee, id: 'diff', order_id: 55, source_no: 'SO-61' },
    { ...fee, id: 'alone', order_id: 0, source_no: 'SO-61' },
    { ...fee, id: 'alone2', order_id: 0, source_no: 'SO-61' },
    { ...fee, id: 'processing', charge_type: 'purchase_processing' },
    { ...fee, id: 'work', charge_type: 'processing_work' },
  ]
  const lines = [shipping, ...others, goods, fee]
  const [group, otherOrder, ...other] = groupBillingOrderLines(lines)
  assert.equal(group.order_id, 61)
  assert.equal(group.source_no, 'SO-61')
  assert.equal(group.orderItems.length, 3)
  assert.deepEqual(group.detail.shipments.map(s => s.tracking_no), ['A', 'B'])
  assert.equal(group.detail.items[0].item_name, '山茶')
  assert.deepEqual([group.receivable_cents, group.received_cents, group.due_cents, group.amount_cents], [5300, 100, 5200, 5200])
  assert.equal(otherOrder.orderItems.length, 1)
  assert.deepEqual(other, others.slice(1))
  assert.equal(goods.detail.shipments.length, 1)
  assert.deepEqual(billingSelectionTotals([goods, fee, others[1]]), { orders: 1, cents: 5200 })
  assert.equal(groupBillingOrderLines([{ ...goods, detail: null }])[0].order_id, 61)
})

test('合并账单仅允许未收清的有效履约账单，原单和预览不再显示收款入口', async () => {
  const { canMergeBill, isMergedSource } = await import('./customer-billing.js')
  const issued = { status: 'confirmed', batch_id: 53, current_due_amount_cents: 11, current_received_cents: 10, payment_reversible: true }
  assert.ok(canMergeBill(issued))
  assert.ok(canMergeBill({ ...issued, merged_bills: [{ batch_id: 51 }, { batch_id: 52 }] }))
  for (const props of [{ status: 'merged' }, { merged_into_id: 23 }, { status: 'merge_preview' }]) {
    const row = { ...issued, ...props }
    assert.equal(canMergeBill(row), false)
    assert.equal(billPaymentAction(row), '')
    assert.equal(isMergedSource(row), props.status !== 'merge_preview')
  }
  for (const props of [{ status: 'paid' }, { status: 'settled' }, { batch_id: 0 }, { current_due_amount_cents: 0 }]) {
    assert.equal(canMergeBill({ ...issued, ...props }), false)
  }
})

test('库存代发同单多笔费用只保留一份出库来源，保留同一加工单的分包与批次', async () => {
  const { groupBillingOrderLines } = await import('./customer-billing.js')
  const processing_sources = [
    { request_no: 'PJ-1', batch_code: 'FP-1', tracking_no: 'SF-1', quantity: '2' },
    { request_no: 'PJ-1', batch_code: 'FP-1', tracking_no: 'SF-2', quantity: '3' },
    { request_no: 'PJ-2', batch_code: 'FP-2', tracking_no: 'SF-2', quantity: '1' },
  ]
  const fee = {
    id: 'shipping', source_no: 'SF-1', charge_type: 'shipping', due_cents: 1250, processing_sources,
    detail: { order_id: 3, order_no: 'SO-3', fulfillment_mode: 'stock' },
  }
  const [stock, other] = groupBillingOrderLines([
    { ...fee, id: 'service', charge_type: 'direct_ship_service', source_no: 'SO-3', due_cents: 50 },
    fee, { ...fee, id: 'other', detail: { order_id: 4, order_no: 'SO-4', fulfillment_mode: 'on_demand' } },
  ])
  assert.deepEqual(stock.processing_sources, processing_sources)
  assert.equal(stock.due_cents, 1300)
  assert.equal(other.processing_sources, undefined)
})

test('代发只嵌在一张加工主单下，同号已核价优先，混发引用不参与勾选与费用合计', async () => {
  const { groupUnbilledDispatches } = await import('./customer-billing.js')
  const processing_sources = [
    { request_no: '', quantity: '13', unit: '袋' },
    { request_no: 'PJ-5', request_date: '2026-12-31', quantity: '0.2', unit: 'kg' },
    { request_no: 'PJ-5', quantity: '0.1', unit: 'kg' },
    { request_no: 'PJ-5', quantity: '2', unit: '袋' },
    { request_no: 'PJ-7', request_date: '2026-12-30', quantity: '1', unit: '盒' },
  ]
  const order = { order_id: 9, source_no: 'SO-9', processing_sources, detail: { fulfillment_mode: 'stock', order_id: 9, order_no: 'SO-9' } }
  const shipping = { ...order, id: 'freight', source_no: 'SF-9', charge_type: 'shipping', due_cents: 1250 }
  const service = { ...order, id: 'fee', charge_type: 'direct_ship_service', due_cents: 0 }
  const reference = { ...order, id: 'ref', charge_type: 'stock_dispatch_reference', dispatch_parent_no: 'PJ-7' }
  const review = { id: 'review', source_no: 'PJ-5', charge_type: 'processing_work', processing_items: [{}], confirmation_status: 'needs_review' }
  const priced = { ...review, id: 'priced', confirmation_status: 'pending_billing' }
  const other = { ...shipping, id: 'extra', order_id: 12, detail: { order_id: 12 }, processing_sources: undefined }
  const rows = [shipping, review, priced, reference, service, other]
  assert.deepEqual([...togglePageSelection(rows, new Set(), true)], ['freight', 'extra'])
  const result = groupUnbilledDispatches(rows)
  assert.equal(result.length, 4)
  const group = result.find(r => r.id === 'priced').dispatch
  assert.equal(group.orders.length, 1)
  assert.deepEqual(group.orders[0].orderItems, [shipping, service])
  assert.equal(group.quantity, '0.3 kg / 2 袋')
  assert.equal(group.service, 0)
  assert.equal(group.freight, 1250)
  assert.equal(group.total, 1250)
  assert.equal(result.find(r => r.id === 'review').dispatch, undefined)
  assert.equal(result.find(r => r.order_id === 12).orderItems.length, 1)
  assert.equal(priced.dispatch, undefined)
  const [readOnly] = groupUnbilledDispatches([reference])
  assert.equal(readOnly.source_no, 'PJ-7')
  assert.equal(readOnly.occurred_at, '2026-12-30')
  assert.equal(readOnly.dispatch.orders[0].feeParent, 'PJ-5')
  assert.equal(readOnly.dispatch.quantity, '1 盒')
  assert.equal(readOnly.dispatch.total, null)
  assert.equal(readOnly.dispatch.orders[0].orderItems, undefined)
})
