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
