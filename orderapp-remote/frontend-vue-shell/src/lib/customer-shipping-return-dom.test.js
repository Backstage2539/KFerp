import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url:'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, h, nextTick, ref } = await import('vue')
const { default:Orders } = await import(componentURL('../views/OrdersView.vue', {
  '../components/ShippingReturnPicker.vue': componentURL('../components/ShippingReturnPicker.vue'),
  '../components/ShippingReturnReview.vue': componentURL('../components/ShippingReturnReview.vue'),
}))
const flush = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const ticket = id => ({
  id, batch_id:8, status:'pending', row_no:id + 1, tracking_no:'SF-' + id, actual_cents:1200, receiver:'林*', phone:'130****4567',
  bulk_eligible:id === 1, bulk_reason:id === 1 ? '' : '有多个匹配订单',
  candidates:[{ order_id:100 + id, order_no:'SO-' + id, order_receiver:'林小', order_phone:'13000004567', can_select:true, version:'v1' }],
})
const batch = { batch_id:8, current_batch_id:8, rows:[ticket(1),ticket(2)], pending:2 }
const staff = { permissions:['orders.write'] }
async function mount(t, { actor = staff, upload, viewContext = { type:'customer' }, url = 'customer_id=41&shipping_return_batch_id=7' } = {}) {
  window.history.replaceState({}, '', '/app/?view=orders&view_context=customer&' + url)
  const requests = []
  const customer = ref(42)
  t.mock.method(globalThis, 'fetch', async (endpoint, options) => {
    const { pathname, searchParams } = new URL(endpoint)
    const path = pathname.replace('/app/api/orders', '')
    const body = options.body instanceof FormData ? options.body : JSON.parse(options.body || '{}')
    requests.push({path, searchParams, body})
    if (path === '/shipping-return-templates') return Response.json({templates:[{id:'sf-recipient',name:'顺丰寄件列表',active:true}]})
    if (path === '/shipping-return-candidates') return Response.json({current_batch_id:8,rows:[]})
    if (path === '/shipping-tracking-excel') return Response.json(upload ? await upload() : batch)
    if (path === '/shipping-return-batches/8/confirm') return Response.json({results:body.items.map(item=>({...item,success:true}))})
    if (path === '/shipping-return-batches/8' || path === '/shipping-return-rematch') return Response.json(batch)
    return Response.json({rows:[],summary:{}})
  })
  const app = createApp({ render:() => h(Orders, { key:customer.value, customerContextId:customer.value,
    customerContextLabel:'客户' + customer.value, workspaceMode:'customer', actor, viewContext }) })
  t.after(() => app.unmount())
  app.mount('#app')
  await flush()
  return { requests, customer }
}
async function click(label) {
  const button = [...document.querySelectorAll('button')].find(node=>node.textContent.trim().startsWith(label))
  assert.ok(button && !button.disabled, label)
  button.click()
  await flush()
}
async function uploadFile(legacy = false) {
  const input = document.querySelector('.tracking-upload input[type=file]')
  assert.ok(input, '客户视图未提供回传文件选择')
  if (legacy) {
    const template = document.querySelector('[aria-label=回传模板]')
    template.value = ''
    template.dispatchEvent(new Event('change'))
  }
  Object.defineProperty(input, 'files', { value:[new Blob(['mock'])] })
  input.dispatchEvent(new Event('change'))
  await nextTick()
  if (legacy) assert.doesNotMatch(document.querySelector('.shipping-bar').textContent, /全厂共用/)
  await click(legacy ? '上传并发货' : '上传核对')
}
function assertScoped(requests) {
  for (const {path, searchParams} of requests) {
    if (!path || (path.startsWith('/shipping-') && path !== '/shipping-return-templates') || path.endsWith('/shipping-return-selection')) {
      assert.deepEqual(searchParams.getAll('customer_id'), ['42'], path)
    }
  }
}

test('客户视图上传仅核对当前客户订单，隐藏其他客户候选后仍不批量确认冲突项', async t => {
  const { requests } = await mount(t)
  await uploadFile()
  assert.doesNotMatch(document.body.textContent, /批量回传寄件列表请切回工厂总览/)
  assert.match(document.querySelector('.shipping-bar').textContent, /全厂共用/)
  assert.match(document.querySelector('#sf-review-title').textContent, /客户42/)
  assert.equal(requests.find(r=>r.path === '/shipping-tracking-excel').body.get('template_id'), 'sf-recipient')
  assert.ok(requests.some(r=>r.path === '/shipping-return-candidates'))
  assert.ok(!requests.some(r=>r.path === '/shipping-return-batches/7' || r.searchParams.has('shipping_return_batch_id')))
  assert.ok(!requests.some(r=>r.path.endsWith('/confirm')))
  await click('一键回填并发货（1）')
  assert.deepEqual(requests.find(r=>r.path.endsWith('/confirm')).body.items.map(item=>item.order_id), [101])
  await click('关闭')
  document.querySelector('.return-batch-tools input').click()
  await flush()
  assert.ok(requests.some(r=>!r.path && r.searchParams.get('shipping_return_batch_id') === '8'))
  assertScoped(requests)
})

test('同客户匹配筛选可恢复，重新匹配和单独选票保留客户范围', async t => {
  const { requests } = await mount(t, {url:'customer_id=42&shipping_return_batch_id=8'})
  assert.ok(requests.some(r=>r.path === '/shipping-return-batches/8'))
  await click('重新匹配')
  assert.deepEqual(requests.find(r=>r.path === '/shipping-return-rematch').body, {batch_id:8})
  await click('需人工核对')
  await click('核对 SO-2')
  document.querySelector('[aria-label="选择运单 SF-2"]').click()
  await nextTick()
  await click('确认发货')
  assert.deepEqual(requests.find(r=>r.path === '/102/shipping-return-selection').body, {candidate_id:2,version:'v1'})
  assertScoped(requests)
})

test('旧格式按客户范围上传并如实提示跳过的订单数', async t => {
  const {requests} = await mount(t, {upload:()=>({total:3,updated:1})})
  await uploadFile(true)
  assert.equal(requests.find(r=>r.path === '/shipping-tracking-excel').body.has('template_id'), false)
  assert.match(document.querySelector('.notice').textContent, /已回填 1 条.*跳过 2 条/)
  assertScoped(requests)
})

test('切换客户后旧上传的延迟响应不会恢复旧批次或改写网址', async t => {
  let finish
  const pending = new Promise(resolve=>{ finish = resolve })
  const { requests, customer } = await mount(t, {upload:()=>pending})
  await uploadFile()
  customer.value = 43
  await flush()
  const count = requests.length
  finish(batch)
  await flush()
  assert.equal(requests.length, count)
  assert.equal(new URL(window.location.href).searchParams.get('customer_id'), '43')
  assert.equal(document.querySelector('.review-mask'), null)
  assert.ok(requests.some(r=>r.path === '/shipping-return-candidates' && r.searchParams.get('customer_id') === '43'))
})

for (const actor of [{ permissions:['orders.read'] }, { account_type:'channel_customer', permissions:['*'] }]) {
  test('客户视图不向只读员工或客户账号开放回传 ' + actor.permissions[0], async t => {
    const { requests } = await mount(t, {actor, url:'customer_id=42&shipping_return_batch_id=8'})
    assert.equal(document.querySelector('.tracking-upload'), null)
    assert.ok(!requests.some(r=>r.path.startsWith('/shipping-') || r.searchParams.has('shipping_return_batch_id')))
  })
}

test('本次列表没有该客户的候选或已回填时明确提示范围', async t => {
  await mount(t, {upload:()=>({...batch, rows:[], pending:0})})
  await uploadFile()
  assert.match(document.querySelector('.review-mask').textContent, /当前客户没有候选或已回填订单/)
})

test('锁定单张订单的视图不开放整个客户的批量回传', async t => {
  const { requests } = await mount(t, {viewContext:{type:'order',customerID:42,orderID:101}})
  assert.equal(document.querySelector('.tracking-upload'), null)
  assert.ok(!requests.some(r=>r.path.startsWith('/shipping-')))
})
