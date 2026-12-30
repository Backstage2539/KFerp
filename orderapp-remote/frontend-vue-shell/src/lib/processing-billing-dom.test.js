import assert from 'node:assert/strict'
import test from 'node:test'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/vue-shell/' })
for (const name of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'CustomEvent']) globalThis[name] = dom.window[name]
const { createApp, h, nextTick, reactive } = await import('vue')
const pagination = componentURL('../components/PaginationControls.vue')
const settle = async () => { await new Promise(r => setImmediate(r)); await nextTick() }
const button = name => [...document.querySelectorAll('button')].find(b => b.textContent.trim() === name)
async function click(name) {
  assert.ok(button(name), '找不到 ' + name)
  button(name).click()
  await settle()
}
async function mount(t, view, props, read) {
  const { default: component } = await import(componentURL(view, {
    '../components/PaginationControls.vue': pagination, './PaginationControls.vue': pagination,
  }))
  const state = reactive(props)
  const calls = []
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const { pathname, searchParams } = new URL(url)
    calls.push({ path: pathname, params: searchParams, body: options.body && JSON.parse(options.body) })
    const result = await read(pathname, searchParams)
    return result instanceof Response ? result : Response.json(result)
  })
  const app = createApp({ render: () => h(component, state) })
  app.mount('#app')
  t.after(() => app.unmount())
  await settle()
  return { calls, state }
}
const admin = { basic_auth_admin: true }
const summary = { customer_id: 7, customer_name: '测试工厂', pending_count: 3, review_count: 1, pending_cents: 120055, unpaid_count: 2, unpaid_cents: 315, paid_count: 1, paid_cents: -350 }
const globalView = '../views/ProcessingBillingView.vue'
test('全局加工账单只读，按客户查找、分页，跳转客户费用后可还原搜索页', async t => {
  const { calls } = await mount(t, globalView, { customerContextId: 4, viewContext: { type: 'factory' }, actor: admin },
    () => ({ rows: [summary], total: 21 }))
  assert.equal(calls.length, 1)
  assert.equal(calls[0].path, '/app/api/finance/customer-processing-billing/overview')
  assert.ok(!calls[0].params.has('customer_id'))
  assert.match(document.body.textContent, /测试工厂.*1200\.55.*3 张工单.*另有 1 张待核价.*3\.15.*2 笔.*-3\.50.*1 笔/)
  const input = document.querySelector('input[type="search"]')
  input.value = '测试&加工'
  input.dispatchEvent(new window.Event('input'))
  await click('查询')
  await click('下一页')
  assert.equal(calls.at(-1).params.get('page'), '2')
  assert.equal(calls.at(-1).params.get('keyword'), '测试&加工')
  let target
  window.addEventListener('kferp:navigate-view', e => { target = e.detail }, { once: true })
  await click('客户费用')
  assert.equal(target.key, 'customerFulfillment')
  assert.equal(target.params.customer_id, 7)
  assert.equal(target.params.tab, 'fees')
  assert.equal(target.viewContext.customerID, 7)
  assert.equal(target.returnNavigation.key, 'processingBilling')
  assert.equal(target.returnNavigation.viewContext.type, 'factory')
  assert.equal(target.returnNavigation.params.keyword, '测试&加工')
  assert.equal(target.returnNavigation.params.page, 2)
  assert.ok(calls.every(c => !c.body))
})
test('代加工账单财务查看权限被拒绝时隐藏可操作入口', async t => {
  await mount(t, globalView, { actor: admin }, () => Response.json({}, { status: 403 }))
  assert.match(document.body.textContent, /当前账号没有代加工账单查看权限/)
  assert.equal(button('客户费用'), undefined)
})

const issued = '../components/ProcessingIssuedBills.vue'
const run = { id: 91, settlement_batch_id: 370, customer_id: 7, settlement_no: 'CPB-7', status: 'confirmed', total_amount: 22.25, run_kind: 'standard', work_order_count: 1 }
const bill = { id: 370, settlement_no: 'CPB-7', total_amount: '22.25',
  work_orders: [{ work_order_id: 15, work_order_no: 'WO-15', product_name: '盒装挂耳' }],
  lines: [{ work_order_id: 15, fee_name: '研磨费', base_quantity: '1.5', billing_unit: 'kg', unit_price: '1.5', amount: '2.25' },
    { work_order_id: 15, fee_name: '装盒费', base_quantity: '200', billing_unit: '盒', unit_price: '0.10', amount: '20.00' }],
}
test('员工加工账单按结算批次读取工单与各工序，PDF 和 Excel 使用结算批次而非财务流水 ID', async t => {
  t.mock.method(window.HTMLAnchorElement.prototype, 'click', () => {})
  const { calls } = await mount(t, issued, { customerId: 7, actor: { permissions: ['finance.read'] } },
    path => path.endsWith('/runs') ? { rows: [run], total: 1 } : bill)
  assert.equal(calls[0].params.get('customer_id'), '7')
  assert.equal(button('登记付款'), undefined)
  assert.equal(button('冲销账单'), undefined)
  await click('明细')
  assert.match(document.body.textContent, /WO-15.*盒装挂耳.*22\.25.*研磨费.*2\.25.*装盒费.*20\.00/)
  assert.equal(document.querySelectorAll('.work-group').length, 1)
  await click('PDF')
  await click('Excel')
  assert.deepEqual(calls.slice(1).map(row => row.path), ['', '.pdf', '.xlsx'].map(ext => '/app/api/customer-fulfillment/7/processing-history/bill/370' + ext))
})
test('员工财务操作仅对指定流水发起，保留调整原因、工单、费用名称和有符号金额', async t => {
  t.mock.method(window, 'confirm', () => true)
  t.mock.method(window, 'prompt', () => '重复收费')
  let changes = 0
  const { calls } = await mount(t, issued, { actor: admin, customerId: 7, onChanged: () => changes++ },
    path => path.endsWith('/runs') ? { rows: [run], total: 1 } : bill)
  await click('登记付款')
  await click('冲销账单')
  await click('新增调整单')
  for (const [key, value] of Object.entries({ reason: '退包装费', fee_type: 'packaging', fee_name: '包装退费', amount: '-1.05', work_order_id: '15' })) {
    const field = document.querySelector('[name="' + key + '"]')
    assert.ok(field, key)
    field.value = value
    field.dispatchEvent(new window.Event(field.tagName === 'SELECT' ? 'change' : 'input'))
  }
  await nextTick()
  await click('确认新增调整单')
  const posts = calls.filter(row => row.body)
  assert.deepEqual(posts.map(c => c.path), ['pay', 'reverse', 'adjustments'].map(action => '/app/api/finance/customer-processing-billing/runs/91/' + action))
  assert.equal(posts[1].body.reason, '重复收费')
  assert.deepEqual(posts[2].body, { reason: '退包装费', lines: [{ fee_name: '包装退费', amount: -1.05, fee_type: 'packaging', work_order_id: 15 }] })
  assert.equal(changes, 3)
})
test('客户门户使用绑定客户的报表接口，无财务写入入口', async t => {
  const { calls } = await mount(t, issued, { actor: admin, customerPortal: true, customerId: 7 },
    path => path.endsWith('/bills') ? { total: 1, rows: [{ bill_id: 370, cells: ['2026-12-30', 'CPB-7', 'WO-15', '盒装挂耳', '已确认', 22.25] }] } : bill)
  assert.match(document.body.textContent, /CPB-7/)
  await click('明细')
  assert.match(document.body.textContent, /装盒费/)
  assert.doesNotMatch(document.body.textContent, /登记付款|冲销账单|新增调整单/)
  assert.ok(calls.every(c => c.path.startsWith('/app/api/customer-processing/portal/history/') && !c.params.has('customer_id')))
})
test('切换客户后迟到的上一个账单明细不可覆盖新客户', async t => {
  let resolve
  const wait = new Promise(done => { resolve = done })
  const { state } = await mount(t, issued, { actor: admin, customerId: 7 },
    (path, params) => path.endsWith('/runs') ? { total: 1, rows: params.get('customer_id') === '7' ? [run] : [{ ...run, customer_id: 8, settlement_no: 'CPB-8' }] } : wait)
  await click('明细')
  state.customerId = 8
  await settle()
  resolve(bill)
  await settle()
  assert.match(document.body.textContent, /CPB-8/)
  assert.doesNotMatch(document.body.textContent, /CPB-7|装盒费/)
})
test('只有财务权限时进入受限客户费用页面，携带明确的客户标识', async t => {
  await mount(t, globalView, { actor: { allowed_views: ['processingBilling'], permissions: ['finance.read'] } }, () => ({ rows: [summary], total: 1 }))
  let target
  window.addEventListener('kferp:navigate-view', e => { target = e.detail }, { once: true })
  await click('客户费用')
  assert.equal(target.key, 'processingBilling')
  assert.deepEqual(target.params, { finance_fees_only: true, customer_id: 7, customer_name: '测试工厂', tab: 'fees' })
  assert.equal(target.returnNavigation.key, 'processingBilling')
})
test('已出账加工账单按客户翻页，冲销与调整保留符号，历史行不显示内部计算代码', async t => {
  const reversals = { ...run, run_kind: 'reversal', total_amount: -22.25 }
  const { calls } = await mount(t, issued, { actor: admin, customerId: 7 }, (path, query) => {
    if (path.endsWith('/runs')) return { rows: query.get('page') === '2' ? [reversals] : [run], total: 21 }
    return { ...bill, total_amount: '-22.25', lines: [
      { work_order_id: 15, fee_name: '冲销包装费', basis: 'reversal', amount: '-21.25' },
      { work_order_id: 0, fee_name: '退工时费', basis: 'manual_adjustment', amount: '-1.00' },
    ] }
  })
  await click('下一页')
  assert.equal(calls.at(-1).params.get('page'), '2')
  assert.equal(calls.at(-1).params.get('limit'), '20')
  assert.equal(calls.at(-1).params.get('customer_id'), '7')
  await click('明细')
  assert.match(document.body.textContent, /冲销单.*-22\.25.*-21\.25.*-1\.00/)
  assert.doesNotMatch(document.body.textContent, /reversal|manual_adjustment|新增调整单|冲销账单|undefined/)
})
test('已出账手动改费按工序同时展示原试算及调整后金额，工单合计只使用调整后金额', async t => {
  const adjusted = { ...bill, lines: [{ ...bill.lines[0], operation_name: '磨粉', manual: true, calculated_amount: '5.25' }, bill.lines[1]] }
  await mount(t, issued, { actor: admin, customerId: 7 },
    path => path.endsWith('/runs') ? { rows: [run], total: 1 } : adjusted)
  await click('明细')
  const group = document.querySelector('.work-group')
  assert.match(group.textContent, /磨粉.*研磨费.*手动改费.*原试算 ¥5\.25.*调整后 ¥2\.25/)
  assert.match(group.querySelector('h4').textContent, /22\.25/)
  assert.doesNotMatch(group.textContent, /25\.25/)
})
