import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/?view_context=customer&customer_id=42' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const customer = { id: 42, name: '同名客户', company_name: '乙公司', portal_enabled: true }
const other = { ...customer, id: 41, company_name: '甲公司' }

async function mount(t, view, imports = {}, overrides = {}) {
  const requests = []
  const original = globalThis.fetch
  globalThis.fetch = async url => {
    const { pathname, search } = new URL(url)
    requests.push(pathname + search)
    let data = {}
    if (pathname.endsWith('/customers')) data = { rows: [other, customer] }
    if (pathname.endsWith('/customers/41')) data = { customer: other }
    if (pathname.endsWith('/customers/42')) data = { customer }
    if (pathname.endsWith('/options')) data = { options: { customers: [other, customer] } }
    if (pathname.endsWith('/customer-processing-billing/overview')) data = {
      rows: [other, customer].map(row => ({ customer_id: row.id, customer_name: row.name })), total: 2,
    }
    if (pathname.endsWith('/dashboard')) data = { daily: { available: true, days: [] } }
    if (pathname.endsWith('/sample-requests/123')) data = { customer_id: 41, id: 123, number: 'SP-OTHER' }
    return new Response(JSON.stringify(data), { status: 200 })
  }
  const component = await import(componentURL('../views/' + view + 'View.vue', imports))
  const app = createApp(component.default, { customerContextId: 42, customerContextLabel: customer.name, workspaceMode: 'customer', viewParams: { request_id: 123 }, ...overrides })
  t.after(() => { app.unmount(); globalThis.fetch = original })
  app.mount('#app')
  await new Promise(resolve => setImmediate(resolve))
  await nextTick()
  return requests
}

for (const page of ['Customers', 'CustomerPortalSettings']) {
  test(page + ' loads one exact customer even with duplicate names', async t => {
    const requests = await mount(t, page)
    assert.match(document.body.textContent, /乙公司/)
    assert.doesNotMatch(document.body.textContent, /甲公司/)
    assert.equal(requests.some(path => path.endsWith('/customers/42')), true)
    assert.equal(requests.some(path => /customers(\?|\/41)/.test(path)), false)
  })
}

test('客户视角打开代加工账单仍仅加载全局汇总，不加载工单与单客流水', async t => {
  const requests = await mount(t, 'ProcessingBilling')
  assert.equal(requests.length, 1)
  assert.match(requests[0], /customer-processing-billing\/overview\?/)
  assert.doesNotMatch(requests[0], /customer_id/)
  assert.match(document.body.textContent, /客户 #41.*客户 #42/)
})

test('customer finance dashboard and daily ledger have the same customer, without global actions', async t => {
  const requests = await mount(t, 'FinanceDashboard', { './FinanceDailyPanel.vue': componentURL('../views/FinanceDailyPanel.vue') })
  for (const endpoint of ['dashboard', 'daily-ledger']) {
    assert.ok(requests.some(path => path.includes('/' + endpoint + '?') && path.includes('customer_id=42')), endpoint)
  }
  assert.doesNotMatch(document.body.textContent, /订单对账|财务设置/)
})

test('sample list passes the customer ID and ignores stale links to other customers', async t => {
  const requests = await mount(t, 'SampleRequests')
  assert.ok(requests.some(path => path.includes('/sample-requests?') && path.includes('customer_id=42')))
  assert.doesNotMatch(document.body.textContent, /SP-OTHER/)
})

test('customer orders never load a factory-wide return batch from stale parameters', async t => {
  window.history.replaceState({}, '', '/app/?view=orders&customer_id=41&shipping_return_batch_id=4')
  const requests = await mount(t, 'Orders')
  const list = requests.find(path => path.startsWith('/app/api/orders?'))
  assert.equal(new URL(list, window.location.origin).searchParams.get('customer_id'), '42')
  assert.doesNotMatch(list, /shipping_return_batch_id/)
  assert.equal(requests.some(path => path.includes('shipping-return-')), false)
})

test('order entry in a customer workspace has one locked customer', async t => {
  window.history.replaceState({}, '', '/app/?view=order&customer_id=42')
  const requests = await mount(t, 'OrderEntry')
  assert.ok(requests.includes('/app/api/order/form?customer_id=42'))
  assert.equal(document.querySelector('input[placeholder="输入客户名/拼音"]'), null)
  assert.doesNotMatch(document.body.textContent, /新增客户/)
})

test('factory billing customer search keeps the exact selected ID', async t => {
  const requests = await mount(t, 'ProcessingBilling', {}, { customerContextId: 0, workspaceMode: 'factory', actor: { basic_auth_admin: true } })
  const input = document.querySelector('input[type=search]')
  input.value = '同名客户'
  input.dispatchEvent(new Event('input'))
  document.querySelector('button[type=submit]').click()
  await new Promise(resolve => setImmediate(resolve))
  assert.equal(new URL(requests.at(-1), window.location.origin).searchParams.get('keyword'), '同名客户')
  let target
  window.addEventListener('kferp:navigate-view', event => { target = event.detail }, { once: true })
  document.querySelectorAll('.ledger tbody tr')[1].querySelector('button').click()
  assert.equal(target.viewContext.customerID, 42)
  assert.equal(target.params.customer_id, 42)
  assert.equal(target.params.tab, 'fees')
})
