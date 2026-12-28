import assert from 'node:assert/strict'
import test from 'node:test'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'
import { scopedStockURL } from './customer-stock-view.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/?view_context=customer&customer_id=12' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const settle = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const button = label => [...document.querySelectorAll('button')].find(row => row.textContent.trim() === label)
const customer = { workspaceMode: 'customer', customerContextId: 12, customerContextLabel: '甲客户' }

async function mount(t, view, props, children = []) {
  const requests = []
  const original = globalThis.fetch
  globalThis.fetch = async url => {
    const request = new URL(url)
    requests.push(request)
    return Response.json({ rows: [], total: 0 })
  }
  const imports = Object.fromEntries(children.map(name => ['./' + name + 'View.vue', componentURL('../views/' + name + 'View.vue')]))
  const component = await import(componentURL('../views/' + view + 'View.vue', imports))
  const app = createApp(component.default, props)
  t.after(() => { app.unmount(); globalThis.fetch = original })
  app.mount('#app')
  await settle()
  return requests
}

test('customer stock view locks owner for every search and detail without retaining stale factory scope', () => {
  const url = new URL('https://kferp.local/api/stock-documents?q=SE&customer_id=99')
  assert.equal(scopedStockURL(url, customer).search, '?q=SE&customer_id=12')
  assert.equal(scopedStockURL(url, { workspaceMode: 'factory', customerContextId: 12 }).search, '?q=SE')
  assert.throws(() => scopedStockURL(url, { workspaceMode: 'customer' }), /客户/)
})

test('warehouse inventory, both batch tabs and ledger use the current customer for every request', async t => {
  const requests = await mount(t, 'WarehouseInventory', customer, ['StockLedger', 'StockBatches', 'MaterialBatches'])
  for (const label of ['库存流水', '原料批次', '库存批次']) {
    button(label).click()
    await settle()
    button('查询').click()
    await settle()
  }
  for (const endpoint of ['warehouse-inventory', 'warehouses', 'ledger', 'material-batches', 'batches']) {
    assert.ok(requests.some(row => row.pathname.endsWith('/stock/' + endpoint)), endpoint)
  }
  for (const row of requests) assert.equal(row.searchParams.get('customer_id'), '12', row.toString())
})

test('customer inventory tabs honor view access', async t => {
  await mount(t, 'WarehouseInventory', { ...customer, actor: { allowed_views: ['warehouseInventory', 'stockLedger'] } })
  assert.ok(button('库存流水'))
  assert.equal(button('原料批次'), undefined)
  assert.equal(button('库存批次'), undefined)
})

test('customer stock entry is read-only even when the employee has factory write access', async t => {
  const requests = await mount(t, 'StockOperations', {
    ...customer, actor: { permissions: ['stock.write'] }, viewParams: { tab: 'adjustments', action: 'issue' },
  }, ['StockEntries'])
  assert.equal(button('盘点调整'), undefined)
  assert.equal(button('新建库存单据'), undefined)
  assert.equal(button('客户来料入库'), undefined)
  assert.equal(button('调整库存'), undefined)
  assert.ok(requests.some(row => row.pathname.endsWith('/stock-documents')))
  assert.ok(!requests.some(row => row.pathname.endsWith('/stock/warehouses')))
  for (const row of requests) assert.equal(row.searchParams.get('customer_id'), '12', row.toString())
})

test('outbound search does not mix same-name customers or retain a factory filter', async t => {
  const requests = await mount(t, 'StockOutboundLogs', customer)
  const search = document.querySelector('input')
  search.value = '同名'
  search.dispatchEvent(new Event('input'))
  button('查询').click()
  await settle()
  assert.equal(requests.at(-1).searchParams.get('q'), '同名')
  for (const row of requests) assert.equal(row.searchParams.get('customer_id'), '12', row.toString())
})

test('factory stock operations have the original adjustment and full-document actions', async t => {
  const requests = await mount(t, 'StockOperations', { workspaceMode: 'factory', customerContextId: 12, actor: { permissions: ['stock.write'] } }, ['StockEntries'])
  assert.ok(button('盘点调整'))
  assert.ok(button('新建库存单据'))
  assert.ok(button('调整库存'))
  button('客户来料入库').click()
  await settle()
  assert.ok(requests.some(row => row.pathname.endsWith('/stock/warehouses')))
  assert.ok(requests.length > 0)
  for (const row of requests) assert.equal(row.searchParams.has('customer_id'), false, row.toString())
})
