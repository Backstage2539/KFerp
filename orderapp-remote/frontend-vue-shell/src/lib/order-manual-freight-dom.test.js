import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, h, nextTick, ref } = await import('vue')
const { default: Orders } = await import(componentURL('../views/OrdersView.vue', {
  '../components/OrderManualFreight.vue': componentURL('../components/OrderManualFreight.vue'),
  '../components/FulfillmentOrderFees.vue': componentURL('../components/FulfillmentOrderFees.vue'),
}))
const flush = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const button = label => [...document.querySelectorAll('button')].find(el => el.textContent.trim() === label)
const panel = () => document.querySelector('.shipping-details')
const amount = () => panel().querySelector('input[aria-label="实际运费（元）"]')
async function click(label) {
  const target = button(label)
  assert.ok(target && !target.disabled, '应能点击 ' + label)
  target.click()
  await flush()
}
async function type(value, el = amount()) {
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}
const staff = { employee_id: 7, permissions: ['orders.write', 'settings.write'] }
const order = {
  id: 11, order_no: 'SO-11', customer_id: 42, customer: '测试客户', ship_status: '已发货',
  ship_method: 'express', ship_tracking_no: 'SF00001', freight: { estimated_total_cents: 5000, actual_cost_cents: null },
}
const dispatch = { ...order, fulfillment_mode: 'stock', portal_service_code: 'direct_ship', confirmation_status: 'accepted' }
const base = '/api/settings/logistics/manual-freight/'
const result = body => ({
  ...body, order_no: 'SO-11', customer_name: '测试客户', carrier_name: '顺丰', surcharge_cents: 100,
  final_receivable_cents: body.actual_cents + 100, delta_cents: body.actual_cents + 100,
  confirmation_reason: '将按实际成本及附加费确认运费', preview_token: 'review-' + body.actual_cents,
})
async function mount(t, { rows = [order], manual } = {}) {
  window.history.replaceState({}, '', '/app/?view=orders')
  const reads = [], writes = [], props = ref({ actor: staff, customerContextId: 42 })
  const stored = structuredClone(rows)
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const path = new URL(url).pathname.replace(/^\/app/, '')
    const row = stored.find(r => path.startsWith('/api/orders/' + r.id + '/'))
    if (options.method === 'POST') {
      const body = JSON.parse(options.body)
      writes.push({ path, body })
      if (path.endsWith('/shipping-tracking')) {
        Object.assign(row, { ship_status: '已发货', ship_tracking_no: body.tracking_no })
        return Response.json({ updated: 1 })
      }
      if (manual) return manual(path, body)
      if (path === base + 'confirm') {
        const info = { ...result(body), entry_id: 51, confirmation_reason: '已按实际成本及附加费确认运费' }
        stored[0].freight = { actual_cost_cents: info.actual_cents, final_receivable_cents: info.final_receivable_cents }
        return Response.json(info)
      }
      return Response.json(result(body))
    }
    reads.push(path)
    if (path === '/api/orders') return Response.json({ rows: stored })
    if (path.endsWith('/detail')) return Response.json({ edit_data: row })
    if (path.endsWith('/fulfillment')) return Response.json({ freight: row.freight, fees: {} })
    return Response.json({ rows: [], profiles: [] })
  })
  const app = createApp({ render: () => h(Orders, props.value) })
  t.after(() => app.unmount())
  app.mount('#app')
  await flush()
  await click(rows[0].order_no)
  return { reads, writes, props }
}

test('代发回填后单独录入实际成本，改金额须重新预览，确认后刷新订单和代发费用', async t => {
  const { reads, writes } = await mount(t, { rows: [{ ...dispatch, ship_status: '待发货', ship_tracking_no: '' }] })
  assert.equal(button('填写实际运费'), undefined)
  await type('SF00001', panel().querySelector('textarea'))
  await click('回填')
  await click('填写实际运费')
  assert.equal(amount().value, '')
  assert.match(panel().textContent, /不含附加费/)
  assert.ok(button('预览费用').disabled)
  for (const invalid of ['-1', '1e2', '10.555', '10000000000']) {
    await type(invalid)
    assert.ok(button('预览费用').disabled)
  }
  await type('12.34')
  await click('预览费用')
  const request = { order_id: 11, customer_id: 42, tracking_no: 'SF00001', actual_cents: 1234 }
  assert.deepEqual(writes.slice(1), [{ path: base + 'preview', body: request }])
  assert.match(panel().textContent, /顺丰.*SF00001/)
  assert.match(panel().textContent, /附加费\s*¥1.00.*最终运费应收\s*¥13.34.*本次新增应收\s*¥13.34/)
  assert.match(panel().textContent, /待确认入账.*将按实际成本及附加费确认运费/)
  assert.doesNotMatch(panel().textContent, /已按实际成本/)
  await type('0')
  assert.equal(button('确认入账'), undefined)
  assert.match(panel().textContent, /0.*附加费/)
  await click('预览费用')
  assert.match(panel().textContent, /本次新增应收\s*¥1.00/)
  reads.length = 0
  await click('确认入账')
  assert.deepEqual(writes.slice(2), [
    { path: base + 'preview', body: { ...request, actual_cents: 0 } },
    { path: base + 'confirm', body: { ...request, actual_cents: 0, preview_token: 'review-0' } },
  ])
  assert.match(panel().textContent, /实际运费已录入.*¥0.00.*本次新增应收.*¥1.00/)
  assert.match(panel().textContent, /已按实际成本及附加费确认运费/)
  assert.equal(button('填写实际运费'), undefined)
  for (const path of ['/api/orders', '/api/orders/11/detail', '/api/orders/11/fulfillment']) assert.ok(reads.includes(path), path)
  assert.match(document.querySelector('.fulfillment-fees').textContent, /最终运费¥1.00.*实际运费¥0.00/)
})

test('普通单按权限及快递状态显示，屏蔽客户、作废、未发货、留厂、多票和已有实际运费含零值', async t => {
  const blocked = [
    { ship_tracking_no: '' }, { ship_tracking_no: 'A，B' }, { is_void: true }, { delivery_mode: 'customer_stock' },
    { ship_method: 'self_pickup' }, { ship_method: 'pickup' }, { ship_method: 'local_delivery' }, { ship_status: '待发货' },
    { freight: { actual_cost_cents: 0 } }, { freight: { actual_cost_cents: 530 } },
    { confirmation_required: true }, { confirmation_status: 'superseded' }, { fulfillment_paused: true }, { confirmation_status: 'pending' }, { confirmation_status: 'rejected' }, { confirmation_status: 'cancelled' },
  ].map((patch, i) => ({ ...order, ...patch, id: i + 20, order_no: 'SO-' + (i + 20) }))
  const { props, writes } = await mount(t, { rows: [order, ...blocked] })
  for (const actor of [staff, { basic_auth_admin: true }, { roles: [{ code: 'admin' }] }, { permissions: ['*'] }]) {
    props.value = { actor }
    await flush()
    assert.ok(button('填写实际运费'))
  }
  for (const attributes of [{ actor: { permissions: ['orders.write'] } }, { actor: { account_type: 'channel_customer', permissions: ['*'] } },
    { actor: { roles: [{ code: 'customer_direct_ship_customer' }], permissions: ['*'] } },
    { actor: staff, customerAccountActor: true }, { actor: staff, customerContextId: 43 }, { actor: null }]) {
    props.value = attributes
    await flush()
    assert.equal(button('填写实际运费'), undefined)
  }
  props.value = { actor: staff }
  for (const row of blocked) {
    await click(row.order_no)
    assert.equal(button('填写实际运费'), undefined, row.order_no)
    if (row.ship_tracking_no === 'A，B') assert.match(panel().textContent, /多票/)
    if (row.freight.actual_cost_cents === 0) assert.match(panel().textContent, /实际运费已录入.*¥0.00/)
  }
  assert.deepEqual(writes, [])
})

test('切单、关闭后忽略迟到的预览，切客户后忽略旧确认结果，防重复提交', async t => {
  let finish
  const { props, reads, writes } = await mount(t, {
    rows: [order, { ...order, id: 12, order_no: 'SO-12', ship_tracking_no: 'SF00002' }],
    manual: (path, body) => new Promise(resolve => { finish = () => resolve(Response.json({ ...result(body), entry_id: 96 })) }),
  })
  for (const next of ['SO-12', '关闭']) {
    await click('填写实际运费')
    await type('1')
    await click('预览费用')
    await click(next)
    finish()
    await flush()
    assert.equal(button('确认入账'), undefined)
  }
  await click('SO-11')
  await click('填写实际运费')
  await type('3')
  await click('预览费用')
  finish()
  await flush()
  const save = button('确认入账')
  save.click()
  save.click()
  await flush()
  assert.ok(button('关闭').disabled)
  assert.ok(amount().disabled)
  assert.equal(writes.filter(w => w.path.endsWith('/confirm')).length, 1)
  props.value = { actor: staff, customerContextId: 43 }
  await flush()
  reads.length = 0
  finish()
  await flush()
  assert.doesNotMatch(document.body.textContent, /实际运费已录入/)
  assert.deepEqual(reads, [])
})

test('预览与运单不匹配时禁止确认，冲突提示保留输入且不能重复使用旧预览', async t => {
  let n = 0
  await mount(t, { manual: (path, body) => {
    if (path.endsWith('/confirm')) return Response.json({ error: '已录入实际运费 ¥3.50' }, { status: 409 })
    if (!n++) return Response.json({ ...result(body), tracking_no: 'OTHER' })
    return Response.json({ ...result(body), free_shipping: true, final_receivable_cents: 0, delta_cents: 0, confirmation_reason: '包邮，仅记录成本' })
  } })
  await click('填写实际运费')
  await type('3.50')
  await click('预览费用')
  assert.equal(button('确认入账'), undefined)
  assert.ok(panel().querySelector('[role=alert]'))
  await click('预览费用')
  assert.match(panel().textContent, /待确认入账.*本次新增应收\s*¥0.00.*包邮，仅记录成本/)
  await click('确认入账')
  assert.match(panel().textContent, /已录入实际运费 ¥3.50/)
  assert.equal(amount().value, '3.50')
  assert.equal(button('确认入账'), undefined)
  await click('取消')
  assert.equal(amount(), null)
})

test('普通快递单按已保存运单核对负差额，改动单号失效，确认结果不明不报成功', async t => {
  const { writes } = await mount(t, { rows: [{ ...order, can_edit: false, confirmation_required: true, confirmation_status: 'accepted' }], manual: (path, body) => (
    Response.json({ ...result(body), delta_cents: -155, confirmation_reason: '按实际成本调整运费' })
  ) })
  await click('填写实际运费')
  await type('6.15')
  await click('预览费用')
  assert.match(panel().textContent, /本次减少应收\s*¥1.55/)
  await type('SF00002', panel().querySelector('textarea'))
  assert.equal(button('确认入账'), undefined)
  assert.equal(button('填写实际运费'), undefined)
  await type('SF00001', panel().querySelector('textarea'))
  await click('填写实际运费')
  assert.equal(amount().value, '')
  await type('6.15')
  await click('预览费用')
  await click('确认入账')
  assert.match(panel().textContent, /未能确认入账结果/)
  assert.doesNotMatch(panel().textContent, /实际运费已录入/)
  assert.ok(writes.every(w => w.body.tracking_no === 'SF00001'))
})
