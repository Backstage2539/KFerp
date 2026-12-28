import assert from 'node:assert/strict'
import test from 'node:test'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'https://kferp.local/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const picker = componentURL('../components/SearchableSelect.vue')
const customers = [
  { id: 41, name: '同名店', company_name: '甲公司', phone: '13300001111' },
  { id: 42, name: '同名店', company_name: '乙公司', contact: '小乙', phone: '13300002222' },
  { id: 43, name: '已停用', active: false }, { id: 44, name: '工厂自营' },
]
const defaults = { units: [{ code: 'kg' }], templates: [], factoryGroups: [], customers }
const row = { id: 3, code: 'M3', name: '生豆', unit: 'kg', owner_type: 'factory', supply_mode: 'purchase' }
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const button = name => [...document.querySelectorAll('button')].find(node => node.textContent.trim() === name)
const input = async (el, value) => { el.value = value; el.dispatchEvent(new Event('input')); await flush() }

async function mount(t, file, props = {}) {
  const requests = []
  const previous = globalThis.fetch
  globalThis.fetch = async (raw, options) => {
    const url = new URL(raw, window.location.origin)
    requests.push({ url, body: options.body && JSON.parse(options.body) })
    let rows = []
    if (url.pathname.endsWith('/customers')) rows = customers
    if (url.pathname.endsWith('/materials')) rows = [row]
    if (url.pathname.endsWith('/stock/warehouses')) rows = [{ code: 'ext', kind: 'external', name: '外部仓', active: true }]
    return Response.json({ rows })
  }
  const source = componentURL('../' + file + '.vue', { './SearchableSelect.vue': picker, '../components/SearchableSelect.vue': picker })
  const app = createApp((await import(source)).default, props)
  t.after(() => { app.unmount(); globalThis.fetch = previous })
  app.mount('#app')
  await flush()
  return requests
}

async function searchAndSelect(container, search, expected) {
  const box = document.querySelector(container + ' input[role=combobox]')
  assert.ok(box, container + ' should search directly')
  box.focus()
  await input(box, search)
  const options = [...document.querySelectorAll(container + ' [role=option]')]
  assert.equal(options.length, 1)
  assert.match(options[0].textContent, expected)
  options[0].dispatchEvent(new MouseEvent('mousedown'))
  await flush()
}

test('batch material owner directly searches contact, saves exact customer and keeps required ownership', async t => {
  const requests = await mount(t, 'components/MaterialBatchDrawer', defaults)
  await input(document.querySelector('[aria-label="第 1 行物料名称"]'), '测试物料')
  button('保存 1 种物料').click()
  await flush()
  assert.match(document.body.textContent, /请选择物料归属/)
  await searchAndSelect('.common', '小乙 2222', /同名店/)
  assert.ok(requests.some(req => req.url.searchParams.get('customer_id') === '42'))
  button('保存 1 种物料').click()
  await flush()
  const body = requests.at(-1).body
  assert.equal(body.owner_customer_id, 42)
  assert.equal(body.owner_type, 'customer')
  assert.equal(body.rows[0].supply_mode, 'customer_supplied')
})

test('fixed batch material customer cannot be changed', async t => {
  await mount(t, 'components/MaterialBatchDrawer', { ...defaults, lockedCustomerId: 42, initialOwnerType: 'customer', initialCustomerId: 42, customerName: '乙公司' })
  assert.match(document.querySelector('.common').textContent, /乙公司/)
  assert.equal(document.querySelector('.common input[role=combobox]'), null)
})

for (const action of ['复制', '调整归属']) {
  test(action + ' selects a single owner without first choosing a customer type', async t => {
    const requests = await mount(t, 'views/MaterialsView', { viewParams: { open_material_id: 3 } })
    button(action).click()
    await flush()
    await searchAndSelect('.material-owner-section', '乙公司 2222', /同名店/)
    button(action === '复制' ? '保存新物料' : '保存归属').click()
    await flush()
    const body = requests.find(req => req.body)?.body
    assert.equal(body?.owner_customer_id, 42)
    assert.equal(body?.owner_type, 'customer')
  })
}

test('virtual warehouse customer search distinguishes all, unbound and exact customer', async t => {
  const requests = await mount(t, 'components/VirtualWarehouseDrawer', { customerId: 41 })
  const scope = () => requests.filter(req => req.url.pathname.endsWith('/virtual-warehouses')).at(-1).url.searchParams.get('customer_id')
  assert.equal(scope(), '41')
  await searchAndSelect('.warehouse-list', '小乙', /同名店/)
  assert.equal(scope(), '42')
  await searchAndSelect('.warehouse-list', '未绑定', /未绑定/)
  assert.equal(scope(), '0')
  await searchAndSelect('.warehouse-list', '全部', /全部/)
  assert.equal(scope(), null)
  assert.equal(requests.some(req => req.body), false)
})

test('external warehouse binding uses the same searchable customer data without saving on selection', async t => {
  const requests = await mount(t, 'views/WarehouseInventoryView', { viewParams: { warehouse: 'ext' } })
  assert.equal(requests.some(req => req.url.pathname.endsWith('/customers')), false)
  button('仓库设置').click()
  await flush()
  await searchAndSelect('.warehouse-settings-drawer', '乙公司 2222', /同名店/)
  assert.equal(requests.some(req => req.body), false)
  button('保存仓库设置').click()
  await flush()
  assert.deepEqual(requests.find(req => req.body)?.body, { customer_id: 42 })
})

test('batch owner switching back to the factory resets customer supply and rejects unfinished searches', async t => {
  const requests = await mount(t, 'components/MaterialBatchDrawer', { ...defaults, initialOwnerType: 'customer', initialCustomerId: 42 })
  await input(document.querySelector('[aria-label="第 1 行物料名称"]'), '测试物料')
  await input(document.querySelector('.common input[role=combobox]'), '未选择的客户')
  button('保存 1 种物料').click()
  await flush()
  assert.equal(requests.some(req => req.body), false)
  await searchAndSelect('.common', '工厂', /本公司/)
  button('保存 1 种物料').click()
  await flush()
  const body = requests.at(-1).body
  assert.equal(body.owner_customer_id, 0)
  assert.equal(body.owner_type, 'factory')
  assert.equal(body.rows[0].supply_mode, 'purchase')
})
