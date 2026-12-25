import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const dom = new JSDOM('<!doctype html><html><body><div id="app"></div></body></html>', { url: 'http://localhost/', pretendToBeVisual: true })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, h, nextTick, ref } = await import('vue')
const file = new URL('../components/FulfillmentInventory.vue', import.meta.url)
const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
let code = compileScript(descriptor, { id: file.pathname, inlineTemplate: true }).content
code = code.replace(/import (\w+) from ['"]([^'"]+\.vue)['"]/g, (_, name) => `const ${name}={render(){return null}}`)
code = code.replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => `from ${JSON.stringify(path.startsWith('.') ? new URL(/\.[a-z]+$/.test(path) ? path : `${path}.js`, file).href : import.meta.resolve(path))}`)
const component = (await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)).default

const stock = (sources = []) => ({ inventory_type:'finished_product', item_id:10, bom_spec_id:12, spec_g:0, item_name:'咖啡', unit:'袋', warehouses:[], batches:[], order_sources:sources })
test('库存表将现货占用显示为待发订单占用，数量仍不包含待入库预订', async () => {
  const row = {...stock(), total_qty:20, occupied_qty:5, physical_available_qty:7, pending_inbound_qty:10, pending_reserved_qty:2}
  const rows = [row, ...['green_bean', 'packaging', 'semi_finished'].map((type, i) => ({...row, item_id:20+i, inventory_type:type}))]
  const app = createApp({render:()=>h(component,{rows})})
  try {
    app.mount('#app'); await nextTick()
    const headers = [...document.querySelector('.inventory-table-wrap').querySelectorAll('thead th')].map(th=>th.textContent.trim())
    assert.deepEqual(headers, ['商品 / 规格', '所在仓库', '实物库存', '待发订单占用', '实物可用', '操作'])
    const cells = [...document.querySelector('.inventory-table-wrap').querySelectorAll('tbody tr:first-child td')]
    assert.equal(cells[3].textContent.trim(), '5')
    assert.equal(cells[4].textContent.trim(), '7')
    assert.equal(cells[2].textContent.trim(), '20 袋')
    for (const button of [...document.querySelectorAll('.inventory-tabs button')].slice(1)) {
      button.click(); await nextTick()
      assert.equal(document.querySelector('.inventory-table-wrap').querySelectorAll('thead th')[3].textContent.trim(), '现货占用')
      assert.equal(document.querySelector('.inventory-table-wrap').querySelectorAll('tbody tr:first-child td')[3].textContent.trim(), '5')
    }
  } finally { app.unmount() }
})
test('实物抽屉只展示实际仓库和批次，刷新后同步实际余额', async () => {
  const raw = {...stock([{order_no:'SO-HIDDEN', pending_inbound_qty:60}]), total_qty:60, physical_available_qty:60, warehouses:[{warehouse_code:'raw',warehouse_name:'客户原料仓',total_qty:60,available_qty:60,occupied_qty:0}]}
  const rows=ref([raw])
  const app=createApp({render:()=>h(component,{rows:rows.value})})
  try {
    app.mount('#app'); await nextTick()
    document.querySelector('.text-button').click(); await nextTick()
    const drawer=document.querySelector('.inventory-drawer')
    assert.match(drawer.textContent,/客户原料仓 · 实物 60/)
    assert.doesNotMatch(drawer.textContent,/SO-HIDDEN|关联留厂订单/)
    rows.value=[{...raw,total_qty:40,physical_available_qty:40,warehouses:[{...raw.warehouses[0],total_qty:40,available_qty:40}]}]
    await nextTick(); await nextTick()
    assert.match(drawer.textContent,/客户原料仓 · 实物 40/)
  } finally {app.unmount()}
})

test('纯待入库展示原单、预订余量和可新下量，可以指定该销售权益预订', async () => {
  const source = {entitlement_id:37,item_name:'生豆',order_no:'SO-5',unit:'kg',warehouse_name:'客户仓',pending_inbound_qty:60,pending_reserved_qty:12,available_to_reserve_qty:48,orderable_qty:48,can_reserve_dispatch:true}
  let chosen
  const app = createApp({render:()=>h(component,{rows:[],pendingInbound:[source],canReserve:true,onReserve:row=>{chosen=row}})})
  try {
    app.mount('#app'); await nextTick()
    assert.match(document.querySelector('.inventory-table-wrap').textContent,/暂无这类库存/)
    const pending = document.querySelector('.pending-inbound')
    assert.match(pending.textContent,/SO-5.*客户仓.*60.*12.*48/s)
    pending.querySelector('button').click()
    assert.equal(chosen.entitlement_id,37)
  } finally {app.unmount()}
})
