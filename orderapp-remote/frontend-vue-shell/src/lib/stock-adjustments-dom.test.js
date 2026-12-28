import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { JSDOM } from 'jsdom'
import { compileScript, parse } from '@vue/compiler-sfc'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/vue-shell' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')

// Compile the view and its real SearchableSelect. Only the HTTP responses are fixtures.
function componentURL(file) {
  const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file.pathname })
  const source = compileScript(descriptor, { id: file.pathname, inlineTemplate: true }).content
    .replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => {
      const url = path.endsWith('.vue') ? componentURL(new URL(path, file))
        : path.startsWith('.') ? new URL(path.endsWith('.js') ? path : path + '.js', file).href : import.meta.resolve(path)
      return 'from ' + JSON.stringify(url)
    })
  return 'data:text/javascript;base64,' + Buffer.from(source).toString('base64')
}
const { default: StockAdjustments } = await import(componentURL(new URL('../views/StockAdjustmentsView.vue', import.meta.url)))
const products = [
  { id: 7, name: '红岩', bom_spec_authoritative: true, bom_specs: [
    { bom_spec_id: 91, bom_variant_id: 191, name: '227g', unit: '袋', is_default: true },
    { bom_spec_id: 92, bom_variant_id: 192, name: '454g', unit: '袋' },
  ] },
  { id: 8, name: '另一商品', bom_spec_authoritative: true, bom_specs: [
    { bom_spec_id: 93, bom_variant_id: 193, name: '60g', unit: '盒', is_default: true },
  ] },
]
const warehouses = [
  { code: 'finished_goods', name: '成品仓', kind: 'finished' },
  { code: 'customer_wh', name: '喜沁仓库', kind: 'finished', customer_id: 10 },
]
const flush = () => new Promise(resolve => setImmediate(resolve))

function field(name) {
  const label = [...document.querySelectorAll('label')].find(row => row.querySelector('span')?.textContent === name)
  assert.ok(label, '未找到字段 ' + name)
  return label.querySelector('input, select')
}

async function fill(name, value) {
  const el = field(name)
  el.value = String(value)
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await nextTick()
}

async function choose(name) {
  await fill('对象', name)
  const choices = document.querySelectorAll('[role="option"]')
  assert.equal(choices.length, 1, '搜索应匹配唯一商品 ' + name)
  assert.ok(choices[0].textContent.includes(name))
  choices[0].dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await nextTick()
  assert.ok(field('对象').value.includes(name))
}

async function mount(t, inventory) {
  const posts = []
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    switch (new URL(url).pathname) {
      case '/app/api/products/inventory': return Response.json(inventory)
      case '/app/api/materials': return Response.json({ rows: [] })
      case '/app/api/stock/warehouses': return Response.json({ rows: warehouses })
      case '/app/api/stock/adjustments':
        posts.push(JSON.parse(options.body))
        return Response.json({ adjustment_id: 123 })
      default: throw new Error('意外请求 ' + url)
    }
  })
  const app = createApp(StockAdjustments)
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  assert.equal(document.querySelector('.error'), null)
  await fill('类型', 'finished_product')
  await fill('仓库', 'customer_wh')
  await fill('原因', '实物复核')
  return posts
}

async function submit() {
  document.querySelector('button.primary').click()
  await flush()
}

for (const [scenario, rows] of [
  ['无库存行', []],
  ['同一商品多仓重复', warehouses.map(wh => ({ product_id: 7, product: '红岩', bom_spec_id: 91, warehouse: wh.code, units: 2 }))],
  ['库存当前页没有目标商品', [{ product_id: 8, product: '另一商品', warehouse: 'finished_goods' }]],
]) {
  test('成品盘点从商品目录搜索并提交指定仓库和稳定规格 · ' + scenario, async t => {
    const posts = await mount(t, { rows, products, has_next: true })
    await choose('红岩')
    assert.equal(field('BOM 规格').value, '91')
    await fill('BOM 规格', 92)
    await fill('目标数量（袋）', 6)
    await submit()
    assert.deepEqual(posts, [{
      adjustment_type: 'quantity', item_type: 'finished_product', item_id: 7,
      bom_spec_id: 92, unit_code: '袋', warehouse: 'customer_wh', target_units: 6, reason: '实物复核',
    }])
  })
}

test('成品盘点不得把空选择或空数量提交成清零，显式输入 0 才能清零', async t => {
  const posts = await mount(t, { rows: [], products })
  await fill('成品目标件数', 5)
  await submit()
  assert.equal(posts.length, 0, '空对象不得提交')
  await choose('红岩')
  assert.equal(field('目标数量（袋）').value, '')
  await fill('目标数量（袋）', 5)
  await fill('BOM 规格', 92)
  assert.equal(field('目标数量（袋）').value, '')
  await fill('目标数量（袋）', 6)
  await fill('仓库', 'finished_goods')
  assert.equal(field('目标数量（袋）').value, '')
  await fill('目标数量（袋）', 7)
  await choose('另一商品')
  assert.equal(field('目标数量（盒）').value, '')
  await fill('目标数量（盒）', 8)
  document.querySelector('.select-clear').click()
  await nextTick()
  assert.equal(field('成品目标件数').value, '')
  await choose('红岩')
  await fill('目标数量（袋）', 8)
  await fill('目标数量（袋）', '')
  await submit()
  assert.equal(posts.length, 0)
  await fill('目标数量（袋）', 0)
  await submit()
  assert.equal(posts.length, 1)
  assert.equal(posts[0].target_units, 0)
})

test('计重成品规格不能按件数覆盖库存', async t => {
  const posts = await mount(t, { rows: [], products: [
    { id: 12, name: '散装豆', bom_spec_authoritative: true, bom_specs: [
      { bom_spec_id: 31, name: '散装', unit: 'kg', is_default: true },
    ] },
  ] })
  await choose('散装豆')
  assert.match(document.body.textContent, /计重/)
  assert.equal(document.querySelector('button.primary').disabled, true)
  await submit()
  assert.equal(posts.length, 0)
})
