import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'https://kferp.local/app/' })
for (const name of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[name] = dom.window[name]
const { createApp, nextTick } = await import('vue')
const BomView = (await import(componentURL('../views/BomView.vue', {
  '../components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
}))).default
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const warehouses = [
  { code: 'A-02', name: '挂耳仓', customer_id: 42, is_virtual: true, material_ids: [1, 3, 4] },
  { code: 'A-01', name: '挂耳仓', customer_id: 0, material_ids: [1, 2, 4] },
  { code: 'B', name: '空仓', customer_id: 0, material_ids: [] },
  { code: 'STORE', name: '甲店成品仓', customer_id: 42, material_ids: [3], product_specs: [
    { product_id: 3, bom_spec_id: 701, bom_spec_name: '挂耳单袋', inventory_unit: '袋' },
    { product_id: 3, bom_spec_id: 703, bom_spec_name: '挂耳单袋', inventory_unit: '盒' },
    { product_id: 3, bom_spec_id: 703, bom_spec_name: '挂耳单袋', inventory_unit: '盒' },
    { product_id: 3, bom_spec_id: 0, bom_spec_name: '无有效规格', inventory_unit: '盒' },
    { product_id: 4, bom_spec_id: 703, bom_spec_name: '挂耳单袋', inventory_unit: '袋' },
    { product_id: 5, bom_spec_id: 705, bom_spec_name: '他人规格', inventory_unit: '袋' },
  ] },
  { code: 'OTHER', name: '他人仓', customer_id: 43, material_ids: [4] },
]
const materials = ['通用滤袋', '通用外袋', '甲店挂耳袋', '他人物料', '未入库纸盒'].map((name, i) => ({
  id: i + 1, name, unit: '个', code: 'WL-' + (i + 1), customer_id: [0, 0, 42, 43, 0][i],
}))

const products = [42, 0, 43].map((customer_id, i) => ({
  id: i + 3, customer_id, name: '山茶', product_code: 'SKU-' + (i + 3), bom_spec_authoritative: true,
}))
const specs = [{ bom_spec_id: 701, name: '单袋', inventory_unit: '袋' }, { bom_spec_id: 703, name: '单盒', inventory_unit: '盒' }]
async function mount(t, { owner = 42, respond = () => Response.json(warehouses), published = false, ratio = false, existing = false, getSpecs = () => Response.json(specs) } = {}) {
  const reads = [], writes = []
  const templates = [0, 42].map((customer, index) => ({
    id: index + 1, name: '模板 ' + index, owner_customer_id: customer,
    versions: [{ id: index + 10, status: published ? 'published' : 'draft' }],
    variants: [{ spec_key: 'spec-1', name: '挂耳', inventory_unit: '袋', is_default: true, items: [
      { component_type: 'material', is_main_input: true, qty_per_unit: 0.01, consume_unit: 'main_input_unit' },
      ...[1, 2].map(material_id => ({ component_type: 'material', material_id, qty_per_unit: 1, consume_unit: '个' })),
    ] }],
  }))
  const items = templates[1].variants[0].items
  if (ratio) items.forEach(item => Object.assign(item, { consume_unit: 'ratio_pct', ratio_pct: 100 / 3, qty_per_unit: 0 }))
  if (existing) items[1] = { component_type: 'product', component_product_id: 3, component_bom_spec_id: 706, component_spec_name: '旧规格', consume_unit: '袋', qty_per_unit: 1 }
  const previous = globalThis.fetch
  globalThis.fetch = async (raw, options) => {
    const { pathname, searchParams } = new URL(raw)
    if (options.method === 'PUT') writes.push(JSON.parse(options.body))
    if (pathname.endsWith('/bom/material-warehouses')) {
      reads.push(searchParams.get('owner_customer_id'))
      return respond(reads.length)
    }
    if (pathname.endsWith('/customers')) return Response.json({ rows: [{ id: 42, name: '甲店' }] })
    if (pathname.endsWith('/bom/products')) return Response.json(products)
    if (pathname.endsWith('/bom-spec-options')) return getSpecs()
    if (pathname.endsWith('/bom/materials')) return Response.json(materials)
    if (pathname.endsWith('/production-bom-spec-templates')) return Response.json(templates)
    if (pathname.includes('/production-bom-spec-templates/')) return Response.json(templates[Number(pathname.split('/').pop()) - 1])
    return Response.json([])
  }
  const app = createApp(BomView, { specTemplatePage: true, viewParams: { ownerCustomerId: owner } })
  t.after(() => { app.unmount(); globalThis.fetch = previous })
  app.mount('#app')
  await flush()
  return { reads, writes }
}

const row = n => document.querySelectorAll('.spec-component-row')[n]
const warehouse = n => row(n).querySelector('.spec-material-warehouse')
const material = n => row(n).querySelector('.spec-material-picker')
const input = field => field.querySelector('input[role=combobox]')
const options = field => [...field.querySelectorAll('[role=option]')]
async function open(field, search = '') {
  assert.ok(field, '草稿物料行应有仓库筛选和物料选择')
  const box = input(field)
  box.click()
  if (search) {
    box.value = search
    box.dispatchEvent(new Event('input'))
  }
  await flush()
  return options(field).map(option => option.textContent).join(' ')
}
async function choose(field, search) {
  await open(field, search)
  assert.equal(options(field).length, 1, search)
  options(field)[0].dispatchEvent(new MouseEvent('mousedown'))
  await flush()
}
async function save() {
  const button = [...document.querySelectorAll('button')].find(el => el.textContent.trim() === '保存整组草稿')
  button.click()
  await flush()
}

test('可独立搜索同名客户仓、工厂仓及其中物料，两行只发一次仓库请求且保存不带仓库', async t => {
  const { reads, writes } = await mount(t)
  assert.deepEqual(reads, [])
  const all = await open(warehouse(0))
  assert.match(all, /甲店/)
  assert.match(all, /工厂/)
  assert.doesNotMatch(all, /他人仓/)
  await choose(warehouse(0), 'A-02')
  const first = await open(material(0))
  assert.match(first, /甲店挂耳袋/)
  assert.doesNotMatch(first, /通用滤袋|通用外袋|他人物料|未入库/)
  await choose(material(0), 'WL-3')
  await choose(warehouse(1), 'A-01')
  assert.doesNotMatch(await open(material(1)), /甲店挂耳袋|他人物料|未入库/)
  assert.match(input(material(0)).value, /甲店挂耳袋/)
  assert.match(input(warehouse(0)).value, /A-02/)
  assert.match(input(warehouse(1)).value, /A-01/)
  assert.deepEqual(reads, ['42'])
  await save()
  assert.deepEqual(writes[0].variants[0].items.map(item => item.material_id), [0, 3, 2])
  assert.doesNotMatch(JSON.stringify(writes), /warehouse|A-0/i)
})

test('空仓、搜索未命中都保留原物料，提示保存结果，清除仓库筛选可选未入库物料', async t => {
  const { writes } = await mount(t)
  await choose(warehouse(0), '空仓')
  assert.equal(await open(material(0)), '')
  assert.match(row(0).textContent, /暂无.*对象/)
  assert.match(row(0).textContent, /通用滤袋/)
  assert.match(row(0).textContent, /保存仍会使用原对象/)
  warehouse(0).querySelector('.select-clear').click()
  await flush()
  assert.match(input(material(0)).value, /通用滤袋/)
  assert.match(await open(material(0)), /未入库纸盒/)
  await open(material(0), '找不到')
  await choose(warehouse(1), '空仓')
  await save()
  assert.deepEqual(writes[0].variants[0].items.map(item => item.material_id), [0, 1, 2])
})

test('工厂模板过滤客户仓、标明客户包材操作，切换归属后丢弃迟到仓库列表', async t => {
  let finish
  const { reads } = await mount(t, { respond: index => index === 1
    ? new Promise(resolve => { finish = resolve }) : Response.json(warehouses) })
  await open(warehouse(0))
  assert.match(warehouse(0).textContent, /加载/)
  await choose(document.querySelector('.spec-template-owner'), '工厂')
  assert.match(document.body.textContent, /客户包材.*复制.*新建/)
  assert.doesNotMatch(await open(warehouse(0)), /甲店|他人仓|A-02/)
  finish(Response.json([{ code: 'old', name: '旧仓', customer_id: 0, material_ids: [1] }]))
  await flush()
  assert.deepEqual(reads, ['42', '0'])
  assert.match(warehouse(0).textContent, /A-01/)
  assert.doesNotMatch(warehouse(0).textContent, /旧仓/)
})

test('缺少库存权限、网络出错时仍能按归属选档案，重新打开可重试', async t => {
  await mount(t, { respond: index => index === 1 ? Response.json({}, { status: 403 })
    : index === 2 ? Promise.reject(new Error('network')) : Response.json(warehouses) })
  await open(warehouse(0))
  assert.match(warehouse(0).textContent, /库存查看权限/)
  assert.match(await open(material(0)), /未入库纸盒/)
  await open(warehouse(1))
  assert.match(warehouse(1).textContent, /加载失败.*重试/)
  warehouse(1).querySelector('.select-toggle').click()
  await flush()
  assert.match(await open(warehouse(1)), /A-01/)
})

test('已发布版本只展示绑定物料，不加载仓库筛选', async t => {
  const { reads } = await mount(t, { published: true })
  assert.equal(warehouse(0), null)
  assert.match(row(0).textContent, /通用滤袋/)
  assert.deepEqual(reads, [])
})


test('没有可见仓库时仍可从同一输入框选物料或商品档案', async t => {
  await mount(t, { respond: () => Response.json([]) })
  await open(warehouse(0))
  assert.match(warehouse(0).textContent, /暂无可用仓库/)
  assert.match(await open(material(0)), /未入库纸盒/)
  assert.match(await open(material(0)), /SKU-3/)
  assert.doesNotMatch(await open(material(0)), /SKU-5/)
})

test('去掉对象类型，同一行可按仓直接选商品确切规格，区分同编号物料、同名商品和同名规格', async t => {
  let count = 0
  const { writes } = await mount(t, { getSpecs: () => { count++; return Response.json(specs) } })
  assert.equal(row(0).querySelector('option[value=product]'), null)
  assert.equal(input(material(0)).placeholder, '选择对象')
  await choose(warehouse(0), 'STORE')
  const labels = await open(material(0))
  assert.match(labels, /甲店挂耳袋/)
  assert.match(labels, /SKU-3.*挂耳单袋/)
  assert.match(labels, /SKU-4.*工厂/)
  assert.doesNotMatch(labels, /无有效规格|SKU-5|他人规格/)
  await choose(material(0), 'SKU-3 703')
  assert.match(input(material(0)).value, /挂耳单袋.*703/)
  assert.equal(row(0).querySelectorAll('select').length, 1)
  assert.equal(row(0).querySelector('select').value, '盒')
  assert.equal(count, 0)
  await choose(warehouse(1), 'STORE')
  await choose(material(1), 'SKU-4 703')
  await choose(material(1), 'WL-3')
  assert.equal(row(1).querySelector('select').value, '个')
  await save()
  const [, product, materialItem] = writes[0].variants[0].items
  assert.deepEqual([product.component_type, product.material_id, product.component_product_id, product.component_bom_spec_id, product.consume_unit], ['product', 0, 3, 703, '盒'])
  assert.deepEqual([materialItem.component_type, materialItem.material_id, materialItem.component_product_id, materialItem.component_bom_spec_id], ['material', 3, 0, 0])
  assert.doesNotMatch(JSON.stringify(writes), /warehouse|STORE/i)
})

test('无仓库筛选时选商品后必须指定确切规格，不能用第一条替代；换仓筛选不换绑定', async t => {
  const { writes } = await mount(t)
  await choose(material(0), 'SKU-3')
  const spec = row(0).querySelector('.spec-archive-spec')
  assert.equal(spec.value, '0')
  await save()
  assert.equal(writes.length, 0)
  spec.value = '703'
  spec.dispatchEvent(new Event('change'))
  await flush()
  await choose(warehouse(0), '空仓')
  assert.match(row(0).textContent, /单盒/)
  assert.match(row(0).textContent, /保存仍会使用原对象/)
  await save()
  assert.equal(writes[0].variants[0].items[1].component_bom_spec_id, 703)
})

test('比例模式只选物料，不允许从仓库或档案选择商品', async t => {
  const { writes } = await mount(t, { ratio: true })
  assert.doesNotMatch(await open(material(0)), /SKU-/)
  await choose(warehouse(0), 'STORE')
  assert.doesNotMatch(await open(material(0)), /SKU-/)
  await choose(material(0), 'WL-3')
  await save()
  assert.equal(writes[0].variants[0].items[1].consume_unit, 'ratio_pct')
})

test('已发布商品保留历史规格和编号，不提供仓库选择', async t => {
  await mount(t, { existing: true, published: true })
  assert.equal(warehouse(0), null)
  assert.match(row(0).textContent, /山茶.*旧规格.*706/)
})

test('档案请求迟到不能覆盖同商品已从仓库选择的规格，清除筛选后仍保留确切规格', async t => {
  let finish
  let calls = 0
  const { writes } = await mount(t, { getSpecs: () => ++calls === 1 ? new Promise(resolve => { finish = resolve }) : Response.json(specs) })
  await choose(material(0), 'SKU-3')
  await choose(warehouse(0), 'STORE')
  await choose(material(0), 'SKU-3 703')
  finish(Response.json([specs[0]]))
  await flush()
  assert.match(input(material(0)).value, /703/)
  warehouse(0).querySelector('.select-clear').click()
  await flush()
  assert.equal(row(0).querySelector('.spec-archive-spec').value, '703')
  await save()
  assert.equal(writes[0].variants[0].items[1].component_bom_spec_id, 703)
})
