import { fulfillmentListFeeLines } from './fulfillment-order-edit.js'
import test from 'node:test'
import assert from 'node:assert/strict'
import { listBillingPayment, orderRowClass } from './order-row-state.js'

test('未付款始终红色，已发货且已付款才整行绿色', () => {
  assert.equal(orderRowClass({ pay_status: '未付款', ship_status: '已发货' })['state-unpaid'], true)
  assert.equal(orderRowClass({ pay_status: '未付款', ship_status: '已发货' })['state-shipped-paid'], false)
  assert.equal(orderRowClass({ pay_status: '已付款', ship_status: '已发货' })['state-shipped-paid'], true)
  assert.equal(orderRowClass({ pay_status: '已付款', ship_status: '待发货' })['state-shipped-paid'], false)
  assert.equal(orderRowClass({ pay_status: '部分付款', ship_status: '已发货' })['state-shipped-paid'], false)
  assert.equal(orderRowClass({ pay_status: '已付款', ship_status: '已发货', is_void: true })['state-shipped-paid'], false)
})

test('新订单高亮不能把未付款或其他订单涂成已完成绿色', () => {
  assert.equal(orderRowClass({ pay_status: '未付款', ship_status: '待发货' }, true)['state-unpaid'], true)
  assert.equal(orderRowClass({ pay_status: '已付款', ship_status: '待发货' }, true)['state-shipped-paid'], false)
  assert.equal(orderRowClass({ pay_status: '已付款', ship_status: '已发货' }, true)['state-shipped-paid'], true)
})

test('代发按有效账单识别已结账、待收与未出账，保留普通货款提示', () => {
  const row = { fulfillment_mode: 'stock', grand_total: '.00', ship_status: '已发货', pay_status: '', finance_review: { status: 'pending' } }
  for (const [status, label, unpaid, complete] of [
    ['settled', '已结账', false, true],
    ['outstanding', '已出账 · 未结清', true, false],
    ['unbilled', '费用未出账', false, false],
    ['', '本单无应收', false, false],
  ]) {
    const order = { ...row, fulfillment_bill_status: status }
    assert.equal(orderRowClass(order)['state-unpaid'], unpaid, status)
    assert.equal(orderRowClass(order)['state-shipped-paid'], complete)
    assert.equal(orderRowClass(order)['state-unproduced'], false)
    assert.equal(listBillingPayment(order).label, label)
  }
  const paid = { ...row, fulfillment_bill_status: 'settled' }
  assert.doesNotMatch(JSON.stringify(fulfillmentListFeeLines(paid)), /待快递账单|待读取/)
  assert.equal(orderRowClass({ ...paid, ship_status: '未发货' })['state-shipped-paid'], false)
  assert.equal(orderRowClass({ ...paid, is_void: true })['state-shipped-paid'], false)
  assert.equal(orderRowClass({ ...row, grand_total:'1059.10', fulfillment_mode:'' })['state-unpaid'], true)
  assert.equal(orderRowClass({ ...row, grand_total:'', fulfillment_bill_status:'settled' })['state-unpaid'], true)
  assert.equal(orderRowClass({ ...row, fulfillment_mode:'', resolution_status:'closed' })['state-unpaid'], false)
})
