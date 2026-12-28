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
const warehouses = [
  { code: 'finished_goods', name: '成品仓', kind: 'finished' },
  { code: 'customer_wh', name: '喜沁仓库', kind: 'finished', customer_id: 10 },
  { code: 'empty', name: '空仓', kind: 'finished' },
  { code: 'raw_materials', name: '原料仓', kind: 'raw' },
  { code: 'wip', name: '在制仓', kind: 'wip' },
]
function warehouseRows() {
  const coffee = { item_id: 7, item_type: 'finished_product', item_name: '红岩', item_code: 'HY',
    bom_spec_id: 92, bom_spec_name: '454g', unit_code: '袋' }
  return [
    { ...coffee, warehouse: 'customer_wh', book_qty: 7, owner_customer_id: 10 },
    { ...coffee, warehouse: 'finished_goods', book_qty: 50 },
    { ...coffee, warehouse: 'finished_goods', bom_spec_id: 91, bom_spec_name: '227g', is_default: true, book_qty: 13 },
    { ...coffee, warehouse: 'finished_goods', item_id: 8, item_name: '另一商品', bom_spec_id: 93, unit_code: '盒', book_qty: 0 },
    { item_type: 'material', item_id: 7, item_name: '原豆', unit_code: 'kg', warehouse: 'raw_materials', book_qty: 10.25, available_qty: 8.25, frozen_qty: 2 },
    { item_type: 'material', item_id: 9, item_name: '包装盒', unit_code: '盒', warehouse: 'wip', book_qty: 3, available_qty: 3, frozen_qty: 0 },
  ]
}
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

async function mount(t, { rows = warehouseRows(), load } = {}) {
  const posts = []
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const { pathname, searchParams } = new URL(url)
    switch (pathname) {
      case '/app/api/stock/warehouses': return Response.json({ rows: warehouses })
      case '/app/api/stock/adjustment-options': {
        const wh = searchParams.get('warehouse')
        const type = searchParams.get('item_type')
        assert.ok(wh && type)
        if (load) return load(wh, type)
        return Response.json({ rows: rows.filter(row => row.warehouse === wh && row.item_type === type) })
      }
      case '/app/api/materials': return Response.json({ rows: [{ id: 9, name: '包装盒', unit: '盒' }] })
      case '/app/api/stock/material-batches': return Response.json({ rows: [{ id: 33, batch_code: 'BT33', remaining_units: 3, unit_cost: 1 }] })
      case '/app/api/stock/adjustments': {
        const body = JSON.parse(options.body)
        posts.push(body)
        const row = rows.find(r => r.warehouse === body.warehouse && r.item_id === body.item_id && r.bom_spec_id === body.bom_spec_id)
        if (row) row.book_qty = body.target_units ?? body.target_qty
        return Response.json({ adjustment_id: 123 })
      }
      default: throw new Error('意外请求 ' + url)
    }
  })
  const app = createApp(StockAdjustments)
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  return posts
}
const balance = () => document.querySelector('.balance-card')?.textContent || ''
const submitButton = () => document.querySelector('button.primary')
async function submit() {
  submitButton().click()
  await flush()
}
async function selectWarehouse(code, type = 'finished_product') {
  await fill('类型', type)
  await fill('仓库', code)
  await flush()
}

test('类型 → 仓库 → 对象，喜沁只显示本仓规格、库存和单位，提交后刷新', async t => {
  const posts = await mount(t)
  const labels = [...document.querySelectorAll('.operation-grid > label > span')].map(el => el.textContent)
  assert.deepEqual(labels.slice(0, 4), ['调整类型', '类型', '仓库', '对象'])
  assert.equal(field('仓库').value, '')
  assert.ok(field('对象').disabled)
  await fill('类型', 'finished_product')
  assert.equal(field('仓库').value, '')
  assert.ok(field('对象').disabled)
  await selectWarehouse('customer_wh')
  await fill('对象', '另一商品')
  assert.equal(document.querySelectorAll('[role="option"]').length, 0)
  await choose('红岩')
  assert.equal(field('BOM 规格').value, '92')
  assert.equal(field('BOM 规格').options.length, 1)
  assert.match(balance(), /7 袋/)
  assert.doesNotMatch(balance(), /50 袋/)
  assert.equal(field('目标数量（袋）').value, '')
  await fill('目标数量（袋）', 6)
  await fill('原因', '实物复核')
  await submit()
  assert.deepEqual(posts, [{ adjustment_type: 'quantity', item_type: 'finished_product', item_id: 7,
    bom_spec_id: 92, unit_code: '袋', warehouse: 'customer_wh', target_units: 6, reason: '实物复核' }])
  assert.match(balance(), /6 袋/)
  assert.equal(field('目标数量（袋）').value, '')
})

test('切规格、换仓、清除对象均不沿用目标数，空数量不能提交成清零', async t => {
  const posts = await mount(t)
  await selectWarehouse('finished_goods')
  await submit()
  assert.equal(posts.length, 0)
  await choose('红岩')
  assert.equal(field('BOM 规格').value, '91')
  assert.match(balance(), /13 袋/)
  await fill('目标数量（袋）', 5)
  await fill('BOM 规格', 92)
  assert.match(balance(), /50 袋/)
  assert.equal(field('目标数量（袋）').value, '')
  await fill('目标数量（袋）', 7)
  await choose('另一商品')
  assert.match(balance(), /0 盒/)
  assert.equal(field('目标数量（盒）').value, '')
  await fill('目标数量（盒）', 8)
  document.querySelector('.select-clear').click()
  await nextTick()
  assert.equal(balance(), '')
  await choose('红岩')
  await fill('目标数量（袋）', 6)
  await selectWarehouse('customer_wh')
  assert.equal(field('对象').value, '')
  assert.equal(balance(), '')
  assert.ok(submitButton().disabled)
  await choose('红岩')
  await fill('原因', '清点')
  await fill('目标数量（袋）', '')
  await submit()
  assert.equal(posts.length, 0)
  await fill('目标数量（袋）', 0)
  await submit()
  assert.equal(posts.length, 1)
  assert.equal(posts[0].target_units, 0)
  assert.match(balance(), /0 袋/)
})

test('物料仅按本仓初始化库存及可用、冻结数，切换仓库重置成本和对象', async t => {
  const posts = await mount(t)
  await selectWarehouse('raw_materials', 'material')
  await choose('原豆')
  assert.match(balance(), /10.25 kg/)
  assert.match(balance(), /8.25 kg/)
  assert.match(balance(), /2 kg/)
  assert.equal(field('目标数量（kg）').value, '10.25')
  await fill('补录成本（元/kg）', 80)
  await selectWarehouse('wip', 'material')
  assert.equal(field('对象').value, '')
  await fill('对象', '原豆')
  assert.equal(document.querySelectorAll('[role="option"]').length, 0)
  await choose('包装盒')
  assert.match(balance(), /3 盒/)
  assert.equal(field('目标数量（盒）').value, '3')
  assert.ok(!Number(field('补录成本（元/盒）').value))
  await fill('目标数量（盒）', '')
  await fill('原因', '复核')
  await submit()
  assert.equal(posts.length, 0)
  await fill('目标数量（盒）', 1)
  await submit()
  assert.equal(posts[0].warehouse, 'wip')
  assert.equal(posts[0].unit_code, '盒')
  assert.equal(posts[0].target_qty, 1)
  assert.match(balance(), /1 盒/)
  await fill('类型', 'finished_product')
  assert.equal(field('仓库').value, '')
  assert.equal(balance(), '')
})

test('迟到的响应不能污染新仓库，空仓及查询失败不回退到全目录', async t => {
  let finish
  const slow = new Promise(resolve => { finish = resolve })
  await mount(t, { load: async wh => {
    if (wh === 'customer_wh') return slow
    if (wh === 'finished_goods') return Response.json({error:'库存查询失败'}, {status:500})
    return Response.json({rows:[]})
  } })
  await selectWarehouse('customer_wh')
  await selectWarehouse('empty')
  finish(Response.json({ rows: warehouseRows() }))
  await flush()
  assert.ok(field('对象').disabled)
  assert.match(document.body.textContent, /暂无.*库存|没有.*库存/)
  await selectWarehouse('finished_goods')
  assert.ok(field('对象').disabled)
  assert.match(document.body.textContent, /库存查询失败/)
  assert.ok(submitButton().disabled)
})

test('计重成品不能按件数覆盖，历史规格只允许选仓内克重，保留散装余额', async t => {
  const base = { item_type: 'finished_product', item_id: 12, warehouse: 'finished_goods', book_qty: 2 }
  const posts = await mount(t, { rows: [
    { ...base, item_name: '散装豆', bom_spec_id: 31, bom_spec_name: '散装', unit_code: 'kg', blocked_reason: '计重规格不能按件盘点' },
    { ...base, item_id: 21, item_name: '旧商品', unit_code: '件', spec_g: 250, loose_g: 30 },
  ] })
  await selectWarehouse('finished_goods')
  await choose('散装豆')
  assert.match(document.body.textContent, /计重/)
  assert.ok(submitButton().disabled)
  await choose('旧商品')
  assert.equal(field('规格(g)').tagName, 'SELECT')
  assert.equal(field('规格(g)').options.length, 1)
  assert.match(balance(), /30 g/)
  assert.equal(field('目标散装g').value, '30')
  await fill('成品目标件数', 5)
  await fill('原因','复核')
  await submit()
  assert.equal(posts[0].spec_g, 250)
  assert.equal(posts[0].target_g, 30)
})

test('批次成本仍直接选择物料和批次，返回数量盘点要求重新选仓', async t => {
  const posts = await mount(t)
  await fill('调整类型', 'material_cost')
  await flush()
  await choose('包装盒')
  await flush()
  await fill('原料批次', 'BT33')
  document.querySelector('[role="option"]').dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await nextTick()
  await fill('目标成本（元/盒）', 2)
  await fill('原因','更正')
  await submit()
  assert.equal(posts[0].material_batch_id, 33)
  assert.equal(posts[0].target_unit_cost, 2)
  await fill('调整类型', 'quantity')
  assert.equal(field('仓库').value, '')
  assert.ok(field('对象').disabled)
})

test('历史计重单位遵循仓库返回的计量方式，刷新库存移除已不在仓的对象', async t => {
  const rows = [{ item_type: 'material', item_id: 23, item_name: '旧物料', unit_code: 'oz', is_weight: true,
    warehouse: 'raw_materials', book_qty: 3.52, available_qty: 3.52, frozen_qty: 0 }]
  const posts = await mount(t, { rows })
  await selectWarehouse('raw_materials', 'material')
  await choose('旧物料')
  await fill('目标数量（oz）', 4.5)
  await fill('原因', '盘点')
  await submit()
  assert.equal(posts[0]?.target_qty, 4.5)
  rows.splice(0)
  document.querySelector('.secondary').click()
  await flush()
  assert.equal(balance(), '')
  assert.equal(field('对象').value, '')
  assert.ok(field('对象').disabled)
  assert.ok(submitButton().disabled)
})
