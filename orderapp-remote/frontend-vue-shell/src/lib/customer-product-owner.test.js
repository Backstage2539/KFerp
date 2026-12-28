import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const workspace = { workspaceMode: 'customer', customerContextId: 42, customerContextLabel: '乙店' }
const products = [
  { id: 101, name: '公共商品', customer_id: 0 },
  { id: 102, name: '甲店专属', customer_id: 41 },
  { id: 103, name: '乙店专属', customer_id: 42 },
]
const templates = products.map(row => ({ id: row.id, name: row.name + '模板', owner_customer_id: row.customer_id }))
const groups = products.map(row => ({ id: row.id, name: row.name + '计价组', spec_template_id: row.id }))
const references = [
  { id: 1, customer_id: 41, product_id: 101, customer_display_name: '甲店对外名' },
  { id: 2, customer_id: 42, product_id: 101, customer_display_name: '乙店对外名' },
]
const groupStub = 'data:text/javascript,export default {inheritAttrs:false,props:["groups"],render(){return [this.$slots.filters(),...this.groups.flatMap(group=>this.$slots.group({group}))]}}'
async function mount(t, path, props, writes = []) {
  const previous = globalThis.fetch
  const requests = []
  globalThis.fetch = async (url, init) => {
    const path = String(url)
    requests.push(path)
    if (init?.body) writes.push({ path, body: JSON.parse(init.body) })
    let data = {}
    if (path.includes('/api/customers?')) data = { rows: [
      { id: 41, name: '甲店' }, { id: 42, name: '乙店' },
      { id: 43, name: '同名店', company_name: '春山', phone: '18800000043' },
      { id: 44, name: '同名店', company_name: '夏禾', phone: '18800000044' },
      { id: 45, name: '已停用', active: false },
    ] }
    if (path.endsWith('/api/product-settings')) data = {
      products, product_customer_references: references,
      business_groups: [{ id: 16, name: '咖啡分类' }, { id: 17, name: '茶叶分类' }],
    }
    if (path.includes('/api/materials?')) data = { rows: templates }
    if (path.endsWith('/spec-pricing-groups/options')) data = { templates }
    if (path.endsWith('/spec-pricing-groups')) data = { groups }
    if (path.includes('/production-bom')) data = []
    if (path.includes('/production-bom-product-usage/101')) data = [
      { bom_id: 911, relation_type: 'component', bom_name: '甲店配方' },
      { bom_id: 912, relation_type: 'component', bom_name: '乙店配方' },
    ]
    if (path.includes('/production-boms?owner_customer_id=42')) data = [{ id: 912, owner_customer_id: 42 }]
    if (path.includes('/customer-product-aliases?')) data = { rows: [
      { customer_id: 41, product_id: 101, price_summary: { final_price: 77 } },
      { customer_id: 42, product_id: 101, price_summary: { final_price: 88 } },
    ] }
    return { ok: true, status: 200, json: async () => data }
  }
  const component = (await import(componentURL(path, {
    '../components/BusinessGroupInlineWorkspace.vue': groupStub,
    '../components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
    '../components/SpecPricingGroupManager.vue': componentURL('../components/SpecPricingGroupManager.vue'),
  }))).default
  const app = createApp(component, props)
  t.after(() => { app.unmount(); globalThis.fetch = previous; window.localStorage.clear() })
  app.mount(document.querySelector('#app'))
  await flush()
  return requests
}
const click = async text => {
  const button = [...document.querySelectorAll('button')].find(row => row.textContent.trim() === text)
  assert.ok(button, text)
  button.click()
  await flush()
}

test('客户商品行和详情按客户引用过滤，拒绝其他客户的商品档案链接', async t => {
  const requests = await mount(t, '../views/ProductSettingsView.vue', {
    ...workspace, sectionMode: 'productMaster', viewParams: { open_product_config_id: 102 },
  })
  const table = document.querySelector('.sku-master-workspace').textContent
  assert.match(table, /乙店对外名/)
  assert.match(table, /乙店专属/)
  assert.doesNotMatch(table, /甲店|仅工厂|77.00/)
  assert.match(table, /88.00/)
  assert.ok(!requests.some(path => path.includes('production-bom-product-usage/102')))
})

test('价格管理锁定当前客户试算，物料和规格计价组只使用该客户数据', async t => {
  const requests = await mount(t, '../views/ProductSettingsView.vue', { ...workspace, sectionMode: 'productPriceManagement' })
  await click('价格试算')
  const drawer = document.querySelector('.pricing-rule-trial-drawer')
  assert.match(drawer.textContent, /乙店/)
  assert.doesNotMatch(drawer.textContent, /甲店/)
  assert.ok(requests.some(path => path.includes('/materials?') && path.includes('owner_customer_id=42')))
  drawer.querySelector('.drawer-head button').click()
  await flush()
  await click('规格计价组')
  const table = document.querySelector('.spec-group-table')
  assert.match(table.textContent, /乙店专属计价组/)
  assert.doesNotMatch(table.textContent, /公共商品|甲店/)
})

test('客户物料详情反查产出和引用 BOM 时也传递当前归属', async t => {
  const requests = await mount(t, '../views/MaterialsView.vue', { ...workspace, viewParams: { open_material_id: 103 } })
  const bomRequests = requests.filter(path => path.includes('/production-boms?'))
  assert.equal(bomRequests.length, 2)
  assert.ok(bomRequests.every(path => path.includes('owner_customer_id=42')))
})

test('公共商品的 BOM 反查只列出当前客户使用该商品的配方', async t => {
  await mount(t, '../views/ProductSettingsView.vue', {
    ...workspace, sectionMode: 'productMaster', viewParams: { open_product_config_id: 101 },
  })
  const drawer = document.querySelector('.product-production-config-drawer')
  assert.match(drawer.textContent, /乙店配方/)
  assert.doesNotMatch(drawer.textContent, /甲店配方|甲店对外名/)
})

async function input(field, value) {
  assert.ok(field, '应显示可搜索的输入框')
  field.value = value
  field.dispatchEvent(new Event('input'))
  await flush()
}
async function search(picker, value) {
  await input(picker, value)
  return [...picker.closest('.searchable-select').querySelectorAll('[role=option]')]
}
async function choose(option) {
  assert.ok(option, '应能选择搜索结果')
  option.dispatchEvent(new MouseEvent('mousedown'))
  await flush()
}
async function submit(form) {
  form.dispatchEvent(new Event('submit', { cancelable: true }))
  await flush()
}

test('新建商品一步搜索客户归属，同名按实际选择的 ID 保存，重输时清空旧归属和货号', async t => {
  const writes = []
  await mount(t, '../views/ProductSettingsView.vue', { sectionMode: 'productMaster' }, writes)
  await click('创建新商品档案')
  const form = document.querySelector('.product-create-form')
  const picker = form.querySelector('[role=combobox]')
  assert.ok(picker && !form.querySelector('select'), '档案归属直接选择工厂或具体客户')
  assert.equal(picker.value, '')
  await input(form.querySelector('[placeholder^="如 盒装"]'), '手冲咖啡')
  const options = await search(picker, '')
  assert.equal(options[0].textContent, '仅工厂')
  assert.doesNotMatch(form.textContent, /全部|已停用/)
  const names = await search(picker, '同名店')
  assert.equal(names.length, 2)
  assert.notEqual(names[0].textContent, names[1].textContent)
  await choose((await search(picker, '春山'))[0])
  await input(form.querySelector('[placeholder="可选"]'), '旧货号')
  await search(picker, '无此客户')
  await submit(form)
  assert.equal(writes.length, 0)
  await choose((await search(picker, '18800000044'))[0])
  assert.equal(form.querySelector('[placeholder="可选"]').value, '')
  await input(form.querySelector('[placeholder="可选"]'), '新货号')
  await submit(form)
  assert.equal(writes.length, 1)
  assert.match(writes[0].path, /product-settings\/products$/)
  assert.equal(writes[0].body.ownership_type, 'customer')
  assert.equal(writes[0].body.customer_id, 44)
  assert.equal(writes[0].body.customer_item_code, '新货号')
})

test('客户视图新建商品仍需主动选择归属，清除后不默认客户或工厂', async t => {
  const writes = []
  await mount(t, '../views/ProductSettingsView.vue', { ...workspace, sectionMode: 'productMaster' }, writes)
  await click('创建新商品档案')
  const form = document.querySelector('.product-create-form')
  const picker = form.querySelector('[role=combobox]')
  assert.ok(picker)
  assert.equal(picker.value, '')
  await input(form.querySelector('[placeholder^="如 盒装"]'), '公共商品')
  await choose((await search(picker, '乙店'))[0])
  form.querySelector('[aria-label="清除选择"]').click()
  await flush()
  await submit(form)
  assert.equal(writes.length, 0)
  await choose((await search(picker, '仅工厂'))[0])
  await submit(form)
  assert.equal(writes.length, 1)
  assert.equal(writes[0].body.ownership_type, 'factory')
  assert.ok(!('customer_id' in writes[0].body))
})

test('复制商品、编辑客户别名均可按公司搜索，清空关联客户后不会沿用列表的客户', async t => {
  const writes = []
  await mount(t, '../views/ProductSettingsView.vue', { sectionMode: 'productMaster' }, writes)
  await click('复制全部商品到客户')
  const copy = document.querySelector('[aria-label="复制商品到客户"]')
  await choose((await search(copy.querySelector('[role=combobox]'), '夏禾'))[0])
  await submit(copy.querySelector('form'))
  assert.equal(writes[0].body.customer_id, 44)
  await click('新建客户商品')
  const form = document.querySelector('.customer-alias-form')
  const [customer, product] = form.querySelectorAll('[role=combobox]')
  assert.ok(product, '客户和商品都可搜索')
  await choose((await search(product, '公共商品'))[0])
  await input(form.querySelector('[placeholder="客户对外展示名称"]'), '新别名')
  await search(customer, '')
  await submit(form)
  assert.equal(writes.length, 1)
  await choose((await search(customer, '春山'))[0])
  await submit(form)
  assert.equal(writes[1].body.customer_id, 43)
  assert.equal(writes[1].body.product_id, 101)
})

test('客户商品的关联客户遵循视图锁定，分类模板能按名称搜索和复制', async t => {
  const writes = []
  await mount(t, '../views/ProductSettingsView.vue', {
    ...workspace, sectionMode: 'productMaster', viewParams: { open_customer_categories: true, customer_id: 42 },
  }, writes)
  const form = document.querySelector('[aria-label="客户分类名称"] form')
  await choose((await search(form.querySelector('[role=combobox]'), '茶叶'))[0])
  await submit(form)
  assert.equal(writes[0].body.group_id, 17)
  assert.equal(writes[0].body.customer_id, 42)
  await click('新建客户商品')
  const picker = document.querySelector('.customer-alias-form [role=combobox]')
  assert.ok(picker.disabled)
  assert.equal(picker.value, '乙店')
})

test('工厂价格试算可搜索客户，并可切回公共商品档案', async t => {
  await mount(t, '../views/ProductSettingsView.vue', { sectionMode: 'productPriceManagement' })
  await click('价格试算')
  const field = [...document.querySelectorAll('.pricing-rule-trial-drawer label')].find(label => label.textContent.includes('客户范围'))
  const picker = field.querySelector('[role=combobox]')
  await choose((await search(picker, '乙店'))[0])
  assert.equal(picker.value, '乙店')
  await choose((await search(picker, '公共商品档案'))[0])
  assert.equal(picker.value, '公共商品档案')
})
