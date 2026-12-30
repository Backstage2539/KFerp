import test from 'node:test'
import assert from 'node:assert/strict'
import {
  fetchCustomerBillingSummary,
  fetchCustomerUnbilledCharges,
  fetchCustomerIssuedBills,
  previewCustomerBill,
  issueCustomerBill,
  fetchCustomerBill,
  fetchCustomerBillPDFSettings,
  saveCustomerBillPDFSettings,
  updateCustomerBillPayment,
} from './customer-billing.js'

test('customer billing API keeps filters, paging, selected sources and idempotency in the expected routes', async () => {
  const oldWindow = globalThis.window
  const oldFetch = globalThis.fetch
  const requests = []
  globalThis.window = { location: { origin: 'https://erp.qacoohee.com' }, localStorage: { getItem: () => '' } }
  globalThis.fetch = async (url, init = {}) => {
    requests.push({ url: new URL(url), init })
    return new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }
  try {
    await fetchCustomerBillingSummary(488)
    await fetchCustomerUnbilledCharges(488, { fee_type: 'shipping', date_from: '2026-10-01', date_to: '2026-10-31', page: 2, limit: 25 })
    await fetchCustomerIssuedBills(488, { status: 'unpaid', page: 1, limit: 20 })
    const payload = { sources: [{ charge_type: 'shipping', source_type: 'customer_fee_item', source_id: 7 }], preview_version: 'v1' }
    await previewCustomerBill(488, payload)
    await issueCustomerBill(488, { ...payload, idempotency_key: 'issue-1' })
    await fetchCustomerBill(488, 91)
    await fetchCustomerBillPDFSettings(488, 91)
    await saveCustomerBillPDFSettings(488, 91, { seal_asset_id: 5, placements: [] })
    await updateCustomerBillPayment(488, 91, 'pay', 1200, 'pay-key', 0, '微信支付')
    await updateCustomerBillPayment(488, 91, 'reverse', 0, 'reverse-key', 1)
    assert.deepEqual(requests.map(({ url, init }) => [url.pathname, init.method || 'GET']), [
      ['/api/customer-fulfillment/488/billing/summary', 'GET'],
      ['/api/customer-fulfillment/488/billing/unbilled', 'GET'],
      ['/api/customer-fulfillment/488/billing/bills', 'GET'],
      ['/api/customer-fulfillment/488/settlements/preview', 'POST'],
      ['/api/customer-fulfillment/488/settlements/issue', 'POST'],
      ['/api/customer-fulfillment/488/billing/bills/91', 'GET'],
      ['/api/customer-fulfillment/488/billing/bills/91/pdf-settings', 'GET'],
      ['/api/customer-fulfillment/488/billing/bills/91/pdf-settings', 'PUT'],
      ['/api/customer-fulfillment/488/billing/bills/91/payment', 'POST'],
      ['/api/customer-fulfillment/488/billing/bills/91/payment', 'POST'],
    ])
    assert.equal(requests[1].url.searchParams.get('fee_type'), 'shipping')
    assert.equal(requests[1].url.searchParams.get('page'), '2')
    assert.equal(requests[4].init.body, JSON.stringify({ ...payload, idempotency_key: 'issue-1' }))
    assert.equal(requests[8].init.body, JSON.stringify({ action: 'pay', expected_due_amount_cents: 1200, idempotency_key: 'pay-key', expected_payment_revision: 0, payment_method: '微信支付' }))
    assert.equal(requests[9].init.body, JSON.stringify({ action: 'reverse', expected_due_amount_cents: 0, idempotency_key: 'reverse-key', expected_payment_revision: 1 }))
  } finally {
    globalThis.window = oldWindow
    globalThis.fetch = oldFetch
  }
})

test('客户门户的已出账明细与导出沿用绑定账号路径及订单日期排序', async t => {
  const { downloadCustomerBill } = await import('./customer-billing.js')
  const oldWindow = globalThis.window
  globalThis.window = { location: { origin: 'https://erp.qacoohee.com' }, localStorage: { getItem: () => '' } }
  t.after(() => { globalThis.window = oldWindow })
  const requests = []
  t.mock.method(globalThis, 'fetch', async url => {
    requests.push(new URL(url))
    return new Response('{}', { headers: { 'Content-Type': 'application/json' } })
  })
  await fetchCustomerBill(488, 91, true, 'desc')
  for (const ext of ['png', 'xlsx', 'pdf']) await downloadCustomerBill(488, 91, ext, true, 'desc')
  assert.deepEqual(requests.map(url => url.pathname + url.search), ['', '.png', '.xlsx', '.pdf'].map(ext =>
    '/api/customer-processing/portal/fulfillment/billing/bills/91' + ext + '?order_date_sort=desc'))
})

test('合并账单预览只读，确认带账单 ID、版本和幂等键，原单单独筛选', async t => {
  const { fetchMergedCustomerBill, mergeCustomerBills } = await import('./customer-billing.js')
  const oldWindow = globalThis.window
  globalThis.window = { location: { origin: 'https://erp.qacoohee.com' }, localStorage: { getItem: () => '' } }
  t.after(() => { globalThis.window = oldWindow })
  const requests = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    requests.push({ url: new URL(url), method: init.method || 'GET', body: init.body })
    return new Response('{}', { headers: { 'Content-Type': 'application/json' } })
  })
  await fetchMergedCustomerBill(488, [91, 37], 'asc')
  const payload = { bill_ids: [91, 37], merge_version: 'v1', idempotency_key: 'id-1' }
  await mergeCustomerBills(488, payload)
  await fetchCustomerIssuedBills(488, { status: 'merged' })
  const [preview, confirm, merged] = requests
  assert.equal(preview.method, 'GET')
  assert.equal(preview.url.pathname, '/api/customer-fulfillment/488/billing/bills/merged')
  assert.equal(preview.url.searchParams.get('bill_ids'), '91,37')
  assert.equal(preview.url.searchParams.get('order_date_sort'), 'asc')
  assert.equal(confirm.method, 'POST')
  assert.equal(confirm.url.pathname, '/api/customer-fulfillment/488/billing/bills/merge')
  assert.deepEqual(JSON.parse(confirm.body), payload)
  assert.equal(merged.url.searchParams.get('status'), 'merged')
})
