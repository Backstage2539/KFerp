import test from 'node:test'
import assert from 'node:assert/strict'
import { paymentReview, reviewRequest, reviewDifference, voucherPath } from './order-finance-review.js'

const pending = {
  order_id: 12, edit_revision: 'v1', order_no: 'SO-12', receivable_cents: 10600, pay_status: '已付款',
  receipt_count: 1, receipt_cents: 10600, voucher_url: '/assets/paid.jpg', finance_review: { status: 'pending' },
}

test('付款登记、已上传凭证和收款单记录不能替代财务核实的实收', () => {
  for (const row of [pending, {...pending, finance_review:null}, {...pending, finance_review:{status:'closed',actual_cents:null}}]) {
    assert.equal(paymentReview(row).actual, null)
    assert.equal(paymentReview(row).balance, '')
  }
  const confirmed = { ...pending, finance_review: { status:'confirmed', actual_cents:10000 } }
  assert.equal(paymentReview(confirmed).balance, '待收 ¥6.00')
  assert.equal(paymentReview({ ...confirmed, receivable_cents:10000 }).balance, '已结清')
  assert.equal(paymentReview({ ...confirmed, receivable_cents:9300 }).balance, '多收 ¥7.00')
  assert.equal(paymentReview({ grand_total:'106.00', finance_review:{ status:'confirmed', actual_cents:0 }}).balance,'待收 ¥106.00')
  assert.equal(reviewDifference('99.99', 10000), '待收 ¥0.01')
})

test('逐笔和批量只提交手工确认的分，明确 0 和未填写有区别，保留版本', () => {
  const items = [pending,{...pending, order_id:14, edit_revision:'v3'}]
  const drafts = { 12:{amount:'100.05',note:' 微信 '}, 14:{amount:'0'} }
  assert.deepEqual(reviewRequest('confirm',items,drafts), {action:'confirm',items:[
    { order_id:12, edit_revision:'v1', actual_cents:10005, note:'微信' },
    { order_id:14, edit_revision:'v3', actual_cents:0, note:'' }
  ]})
  for (const amount of [undefined, '', ' ', '0.001', '-1', '1e2']) assert.throws(()=>reviewRequest('confirm',[pending],{12:{amount}}))
  assert.throws(()=>reviewRequest('confirm',[pending, pending],drafts))
  assert.throws(()=>reviewRequest('confirm',[{...pending,edit_revision:''}],drafts))
})

test('确认更正需要重新核对，结账后只能调整或退回，原版金额不用于回填', () => {
  const row={...pending, finance_review:{status:'confirmed',actual_cents:10600,correction_id:22}, correction:{id:22,proposed_cents:9500}}
  const closed={...row,finance_review:{...row.finance_review,status:'closed'}}
  const drafts={12:{amount:'95',note:'核对流水单'}}
  assert.deepEqual(reviewRequest('approve',[row],drafts).items[0],{order_id:12,edit_revision:'v1',correction_id:22,actual_cents:9500,note:'核对流水单'})
  assert.throws(()=>reviewRequest('approve',[row],{}))
  assert.throws(()=>reviewRequest('confirm',[row],drafts))
  assert.throws(()=>reviewRequest('approve',[closed],drafts))
  assert.throws(()=>reviewRequest('adjust',[row],drafts))
  assert.throws(()=>reviewRequest('adjust',[closed],{}))
  assert.throws(()=>reviewRequest('reject',[closed],{}))
  assert.deepEqual(reviewRequest('adjust',[closed],drafts).items[0],{order_id:12,edit_revision:'v1',correction_id:22,note:'核对流水单'})
  assert.equal(reviewRequest('reject',[row],drafts).items[0].actual_cents, undefined)
})

test('付款凭证只经同源资源访问', () => {
  assert.equal(voucherPath('/assets/sales_order_assets/v1.jpg'),'/assets/sales_order_assets/v1.jpg')
  for(const path of ['https://example.com/v.jpg','//example.com/v','javascript:void(0)','/assets/../api/auth/me','/assets/%2e%2e/api/auth/me']) assert.equal(voucherPath(path),'')
})

test('历史凭证的文件名按路径分段编码，保留已有前缀及编码，拒绝跨路径访问', () => {
  const prefix = '/assets/sales_order_assets/payment_voucher/'
  const encoded = prefix + encodeURIComponent('收款 2#?100%.png')
  assert.equal(voucherPath(prefix + '收款 2#?100%.png'), encoded)
  assert.equal(voucherPath('/app' + encoded), '/app' + encoded)
  for (const name of ['../a', '%2e%2e/x', '%2Fapi', 'x%5Cz', '%00.jpg']) assert.equal(voucherPath(prefix + name), '')
})
