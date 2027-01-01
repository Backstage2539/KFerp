import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const dom = new JSDOM('<!doctype html><html><body><div id="app"></div></body></html>', { url: 'http://localhost/vue-shell?view=orders', pretendToBeVisual: true })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const components = new Map()
async function loadComponent(relative) {
  const file = new URL(relative, import.meta.url)
  if (components.has(file.href)) return components.get(file.href)
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
  let code = compileScript(descriptor, { id: file.pathname, inlineTemplate: true }).content
  const imports = [...code.matchAll(/import (\w+) from ['"]([^'"]+\.vue)['"]/g)]
  for (const [statement, name, path] of imports) {
    if (['OrderDetailsCopyButton', 'OrderShippingCorrection', 'ShippingReturnPicker', 'OrderPaymentSummary', 'OrderInlineDetail', 'OrderVoucherButton', 'OrderEntryView', 'OrderPurchaseProcessing', 'PurchaseProcessingLine', 'PurchaseProcessingTotals', 'FulfillmentRecipientEditor', 'FulfillmentOrderFees', 'OrderItemWeights'].includes(name)) {
      const dependency = await loadComponent(new URL(path, file).href)
      code = code.replace(statement, `import ${name} from ${JSON.stringify(dependency.url)}`)
    } else code = code.replace(statement, `const ${name}={name:${JSON.stringify(name)},render(){return null}}`)
  }
  code = code.replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => `from ${JSON.stringify(path.startsWith('.') ? new URL(/\.[a-z]+$/.test(path) ? path : `${path}.js`, file).href : path.startsWith('data:') ? path : import.meta.resolve(path))}`)
  const url = `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
  const entry = { url, component: (await import(url)).default }
  components.set(file.href, entry)
  return entry
}

const order = {
  id: 117, order_no: 'SO-TEST-117', customer_id: 8, customer: '测试客户',
  portal_service_code: 'direct_ship', fulfillment_mode: 'stock', confirmation_required: false,
  total_amount: '0.00', shipping_amount: '0.00', grand_total: '0.00',
}
const items = [{ item_id: 21, product_id: 7, parent_product_id: 7, bom_spec_id: 19, bom_variant_id: 1185,
  product_name: '已购商品', bom_spec_name: '227g袋装', spec: '227g袋装', qty: '4', unit: '袋', unit_price: '0.00',
  bean_list_publication_id: 0, price_source_json: '{"source":"prepaid_customer_stock"}' }]
const editData = { ...order, edit_id: 117, edit_revision: 'revision-1', can_edit: true,
  order_date: '2026-10-22', receiver_name: '张测试', receiver_phone: '13800000000', receiver_address: '原地址', notes: '原备注', items }
const formData = { edit_mode: true, edit_id: 117, edit_data: editData, customers: [{ id: 8, name: '测试客户' }],
  products: [], product_families: [], product_bom_spec_options: [], bean_list_version_options: [] }
const fees = { service_fee_cents: 1400, calculated_service_fee_cents: 1400, shipping_fee_cents: 0,
  calculated_shipping_fee_cents: 810, packaging_weight_g: 500, chargeable_weight_g: 1580, shipping_template_revision: 2,
  freight: { estimate_known: true, estimate: { base_cents: 810 }, estimated_total_cents: 810, current_receivable_cents: 0, status: 'pending_actual' } }
const context = { ...editData, order_id: 117, catalog: { current_customer_id: 8, fulfillment_mode: 'stock', source_warehouse: 'customer-warehouse', product_families: [{
  parent_product_id: 7, name: '已购商品', specs: [{ product_id: 7, bom_spec_id: 19, bom_variant_id: 1185,
    spec_label: '227g袋装', inventory_unit: '袋', physical_available_qty: 4, pending_inbound_qty: 2, available_qty: 6, own_reserved_qty: 4 },
    { product_id: 7, bom_spec_id: 20, bom_variant_id: 1186, spec_label: '454g袋装', inventory_unit: '袋', physical_available_qty: 0, pending_inbound_qty: 3, available_qty: 3 }],
  }], price_tables: [] }, fees }
const response = (data, status = 200) => ({ ok: status < 400, status, json: async () => data })
async function flush() { for (let i = 0; i < 5; i++) { await nextTick(); await new Promise(resolve => setImmediate(resolve)) } }
function button(text, root = document) { return [...root.querySelectorAll('button')].find(node => node.textContent.trim() === text) }

const writer = { actor: { permissions: ['orders.write'] } }
const processing = {
  id: 0, processing_request_id: 117, order_type: '代加工', order_no: 'PJ-117', customer_id: 8, customer: '测试客户',
  document_date: '2026-12-31', expected_completion_date: '2027-01-02', responsible_name: '负责人甲',
  processing_status: '待安排', processing_product_summary: '日晒浅烘 · 227g袋装 × 20 袋', is_void: false,
}

const productionReader = { actor: { account_type: 'internal_employee', permissions: ['orders.read', 'stock.read'] } }
async function processingList(t, getOrders, props = productionReader, search = '') {
  const { component } = await loadComponent('../views/OrdersView.vue')
  const url = window.location.href
  window.history.replaceState({}, '', '/vue-shell?view=orders' + search)
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    const u = new URL(path, window.location.origin)
    if (u.pathname === '/api/orders') return response(await getOrders(u.searchParams, options))
    if (u.pathname === '/api/orders/117/detail') return response(formData)
    return response({})
  })
  const app = createApp(component, props)
  t.after(() => { app.unmount(); window.history.replaceState({}, '', url) })
  app.mount('#app')
  await flush()
}

test('PR878 同一订单页面切换链接时同步类型，避免销售单详情沿用代加工筛选', async t => {
  const { reactive } = await import('vue')
  const viewParams = reactive({ order_kind: 'processing' })
  const calls = []
  await processingList(t, params => {
    calls.push(params.get('order_kind'))
    return { rows: params.get('order_kind') === 'processing' ? [processing] : [order] }
  }, { ...productionReader, viewParams })
  viewParams.order_kind = 'sales'
  await flush()
  delete viewParams.order_kind
  viewParams.order_id = 117
  await flush()
  assert.deepEqual(calls, ['processing', 'sales', 'all'])
  assert.ok(button('复制订单详情'))
})

test('PR878 已结束的加工单保留摘要，隐藏展开和复制入口', async t => {
  const closed = { ...processing, processing_status: '已结束', production_copy_blocked: true }
  await processingList(t, () => ({ rows: [closed] }), productionReader)
  const row = document.querySelector('tbody tr')
  assert.match(row.textContent, /已结束/)
  assert.equal(row.querySelector('button'), null)
  row.click(); await flush()
  assert.equal(document.querySelector('.inline-detail-row'), null)
})

test('PR878 订单类型筛选保留范围和查询条件，代加工与同号销售单互不影响', async t => {
  const requests = []
  const sale = { ...order, process_status: '生产完成' }
  const cancelled = { ...processing, processing_request_id: 118, order_no: 'PJ-118', processing_status: '已被替换', is_void: true }
  await processingList(t, params => {
    requests.push(Object.fromEntries(params))
    return { rows: params.get('order_kind') === 'processing' ? [processing, cancelled] : [processing, sale, cancelled] }
  }, productionReader, '&scope=mine&q=测试&void=all&page=3')
  assert.equal(requests[0].order_kind, 'all')
  const table = document.querySelector('.table-wrap')
  const [pj, so, old] = table.querySelectorAll('tbody tr')
  assert.equal(table.querySelectorAll('tbody tr').length, 3)
  for (const value of ['PJ-117', '2027-01-02', '负责人甲', '代加工', '227g袋装 × 20 袋', '待安排']) {
    assert.ok(pj.textContent.includes(value), '代加工列表行缺少 ' + value)
  }
  assert.doesNotMatch(pj.textContent, /销售单|出库单|发票|审计|员工登记|复制订单详情|发货|0\.00/)
  assert.equal(pj.querySelector('input,a'), null)
  assert.ok(button('复制生产信息', pj))
  assert.ok(button('复制生产信息', pj.cells[1]))
  assert.ok(button('复制订单详情', so))
  assert.match(old.textContent, /已被替换/)
  assert.ok(!button('复制生产信息', old) || button('复制生产信息', old).disabled)
  const selectAll = table.querySelector('thead input')
  selectAll.click(); await flush()
  assert.equal(so.querySelector('input').checked, true)
  assert.ok(button('批量修改状态（1）'))
  assert.equal(button('组合销售单').disabled, true)
  selectAll.click(); await flush()
  button('勾选本页可发货').click(); await flush()
  assert.ok(button('生成顺丰发货 Excel(1)'))
  const select = [...document.querySelectorAll('.filters label')].find(label => label.textContent.includes('订单类型')).querySelector('select')
  assert.deepEqual([...select.options].map(o => o.textContent), ['全部', '销售订单', '代加工'])
  for (const kind of ['processing', 'sales']) {
    select.value = kind
    select.dispatchEvent(new Event('change', { bubbles: true }))
    button('查询').click(); await flush()
    const params = requests.at(-1)
    assert.deepEqual([params.order_kind, params.scope, params.q, params.page, params.void], [kind, 'mine', '测试', '1', 'all'])
    assert.equal(new URL(window.location.href).searchParams.get('order_kind'), kind)
    if (kind === 'processing') {
      assert.equal(document.querySelector('.shipping-bar').style.display, 'none')
      assert.equal(document.querySelector('.bulk-order-bar').style.display, 'none')
      assert.equal(selectAll.disabled, true)
      assert.equal(button('批量修改状态（0）').disabled, true)
      assert.equal(button('勾选本页可发货').disabled, true)
    }
  }
})

test('PR878 代加工筛选遇到销售状态条件时可单独清除，保留范围和客户条件', async t => {
  const requests = []
  await processingList(t, params => {
    requests.push(Object.fromEntries(params))
    return { rows: params.has('ship_ready') ? [] : [processing] }
  }, { actor: { roles: [{code: 'admin'}] } }, '&order_kind=processing&scope=mine&customer_id=8&q=227g&ship_ready=1&ship_status_id=2&process_status_id=4&pay_status_id=5')
  assert.equal(requests[0].order_kind, 'processing')
  assert.equal(requests[0].ship_ready, '1')
  assert.ok(button('清除销售状态筛选'))
  button('清除销售状态筛选').click(); await flush()
  assert.equal(button('清除销售状态筛选'), undefined)
  assert.ok(button('PJ-117'))
  const params = requests.at(-1)
  assert.deepEqual([params.order_kind, params.scope, params.customer_id, params.q], ['processing', 'mine', '8', '227g'])
  for (const key of ['ship_ready', 'ship_status_id', 'process_status_id', 'pay_status_id']) assert.equal(params[key], undefined)
})

test('PR878 查看和复制每次按当前客户和范围重读生产信息，拒绝旧单和错单，支持手动复制', async t => {
  const reads = [], writes = []
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  const clipboard = { writeText: async text => writes.push(text) }
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard } })
  t.after(() => { if (previous) Object.defineProperty(globalThis, 'navigator', previous); else delete globalThis.navigator })
  let latest = { ...processing, production_text: '首次展开' }
  let release
  const other = { ...processing, processing_request_id: 119, order_no: 'PJ-119' }
  await processingList(t, async (params, options) => {
    if (!params.has('processing_request_id')) return { rows: [processing, other, order] }
    reads.push([Object.fromEntries(params), options.cache])
    if (params.get('processing_request_id') === '119') return new Promise(resolve => {
      release = () => resolve({ rows: [{ ...other, production_text: '迟到的内容' }] })
    })
    return { rows: [latest] }
  }, { actor: { basic_auth_admin: true } }, '&scope=fulfillment')
  button('PJ-119').click(); await flush()
  assert.equal(reads.length, 1, '点击加工单应按申请 ID 读取生产信息')
  button('PJ-117').click(); await flush()
  release(); await flush()
  assert.match(document.querySelector('.inline-detail-row').textContent, /首次展开/)
  assert.equal(document.querySelector('.order-detail-drawer'), null)
  latest = { ...processing, production_text: '最新内容\n20 袋' }
  const copy = button('复制生产信息')
  copy.click(); await flush()
  assert.deepEqual(writes, [latest.production_text])
  assert.equal(reads.length, 3)
  assert.deepEqual(reads.at(-1), [{ order_kind: 'processing', processing_request_id: '117', customer_id: '8', scope: 'fulfillment', void: 'all' }, 'no-store'])
  for (const change of [{ customer_id: 9 }, { processing_request_id: 999 }, { is_void: true }, { order_no: 'PJ-OTHER' }, { production_text: '' }]) {
    latest = { ...processing, production_text: '不能复制', ...change }
    copy.click(); await flush()
    assert.equal(writes.length, 1)
    assert.ok(document.querySelector('.order-copy-toast[role="alert"]'))
  }
  clipboard.writeText = async () => { throw Error('denied') }
  latest = { ...processing, production_text: '手动复制新内容' }
  copy.click(); await flush()
  assert.equal(document.querySelector('[aria-label="手动复制生产信息"] textarea').value, latest.production_text)
  button('关闭', document.querySelector('.order-copy-dialog')).click()
  document.querySelector('tbody tr:last-child .inline-toggle').click(); await flush()
  assert.doesNotMatch(document.body.textContent, /首次展开|迟到的内容/)
})

for (const [role, props] of [
  ['客户视角', { ...productionReader, customerAccountActor: true }],
  ['仅订单权限', { actor: { permissions: ['orders.read'] } }],
  ['仅库存权限', { actor: { permissions: ['stock.read'] } }],
  ['无双读权限', { actor: { permissions: ['*'] } }],
  ['门户账号', { actor: { ...productionReader.actor, account_type: 'channel_customer' } }],
  ['门户员工', { actor: { ...productionReader.actor, allowed_views: ['customerProcessingPortal'] } }],
]) test('PR878 不使用员工订单类型和生产信息 ' + role, async t => {
  const requests = []
  await processingList(t, params => {
    requests.push(Object.fromEntries(params))
    return { rows: [processing, order] }
  }, props, '&order_kind=processing')
  assert.equal(requests[0].order_kind, undefined)
  assert.doesNotMatch(document.querySelector('.filters').textContent, /订单类型/)
  assert.doesNotMatch(document.querySelector('tbody').textContent, /PJ-117|复制生产信息/)
  assert.ok(button('SO-TEST-117'))
})

async function enterOrderEditor() {
  assert.equal(document.querySelector('.order-edit-panel'), null, '查看时不加载整单表单')
  button('修改订单', document.querySelector('.drawer-actions')).click()
  await flush()
}

test('留厂编辑隐藏寄递字段，切换交付方式与重新打开时稳定同步父子区域', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const oldFetch=globalThis.fetch, errors=[]
  const retained={...order,id:115,order_no:'SO-RETAINED',portal_service_code:'product_order',fulfillment_mode:'',delivery_mode:'customer_stock',delivery_status:'pending_receipt',process_status:'待生产',ship_status:'待发货'}
  const data={...formData,edit_id:115,edit_data:{...editData,...retained,edit_id:115,delivery_warehouse_code:'customer-warehouse',items:[]},pay_statuses:[{id:1,name:'未付款'}]}
  globalThis.fetch=async url=>{const path=new URL(String(url),window.location.origin).pathname;if(path==='/api/orders')return response({rows:[retained],summary:{orders:1}});if(path.endsWith('/detail')||path==='/api/order/form')return response(data);return response({rows:[],profiles:[],groups:[],assignments:[],warehouses:[]})}
  const app=createApp(Orders,writer);app.config.errorHandler=e=>errors.push(String(e));app.config.warnHandler=()=>{}
  const section=title=>[...document.querySelectorAll('.order-detail-drawer .drawer-section')].find(el=>el.querySelector('h4')?.textContent===title)
  const visible=el=>!!el&&!el.closest('[style*="display: none"]')
  try{app.mount(document.querySelector('#app'));await flush();document.querySelector('.order-link').click();await flush(); await enterOrderEditor()
    const mode=()=>document.querySelector('.delivery-choice select')
    assert.equal(mode().value,'customer_stock')
    assert.equal(visible(section('收件信息')),false);assert.equal(visible(section('快递信息')),false)
    assert.equal(document.querySelector('.fulfillment-recipient-section'),null)
    assert.doesNotMatch(document.querySelector('.order-detail-drawer').textContent,/快递费备注/)
    assert.equal(button('出库单',document.querySelector('.drawer-actions')),undefined)
    assert.ok(section('付款信息'));assert.ok(document.querySelector('[data-prepayment-editor] input'))
    assert.doesNotMatch(document.querySelector('#order-workflow-115').textContent,/配送方式|交付状态|快递单号/)
    assert.ok(document.querySelector('#order-recipient-115'),'Teleport target stays mounted')
    mode().value='ship';mode().dispatchEvent(new Event('change',{bubbles:true}));await flush()
    assert.equal(visible(section('快递信息')),true);assert.equal(section('收件信息'),undefined)
    assert.match(document.querySelector('#order-workflow-115').textContent,/配送方式/)
    assert.equal(document.querySelector('.fulfillment-recipient-section input').value,'张测试','hidden history stays intact')
    button('关闭',document.querySelector('.drawer-head')).click();await flush()
    document.querySelector('.order-link').click();await flush(); await enterOrderEditor()
    assert.equal(mode().value,'customer_stock');assert.equal(visible(section('收件信息')),false)
    assert.deepEqual(errors,[])
  }finally{app.unmount();globalThis.fetch=oldFetch;document.body.innerHTML='<div id="app"></div>'}
})

test('drawer sender always displays the batch default and preserves an explicit choice across refresh and reopen', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  let resolveProfiles
  globalThis.fetch = async (url) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/settings/sender') return new Promise(resolve => { resolveProfiles = () => resolve(response({ profiles: [{ sender_id: 5, sender_label: '营业部', is_default: true }, { sender_id: 9, sender_label: '发货人' }] })) })
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response(formData)
    if (path === '/api/orders/117/fulfillment') return response(context)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders)
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    const sender = () => document.querySelector('[aria-label="选择寄件人"]')
    assert.equal(sender().value, '0', 'unset per-order choice displays follow-default even while profiles load')
    assert.match(sender().selectedOptions[0].textContent, /默认寄件人/)
    resolveProfiles()
    await flush()
    button('刷新').click()
    await flush()
    assert.equal(sender().value, '0', 'list refresh cannot clear the visible sender selection')
    assert.match(sender().selectedOptions[0].textContent, /营业部/)
    sender().value = '9'
    sender().dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    button('刷新').click()
    await flush()
    assert.equal(sender().value, '9', 'list refresh preserves the open order sender choice')
    button('关闭', document.querySelector('.drawer-head')).click()
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    assert.equal(sender().value, '9', 'reopening preserves an explicit sender')
    sender().value = '0'
    sender().dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    assert.match(sender().selectedOptions[0].textContent, /营业部/)
  } finally {
    app.unmount()
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('area A alone shows recalculated draft fees and restores saved fees when the editor is reopened', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const previewFees = { ...fees, service_fee_cents: 1600, calculated_service_fee_cents: 1600 }
  globalThis.fetch = async (url) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response(formData)
    if (path === '/api/orders/117/fulfillment') return response(context)
    if (path === '/api/orders/117/fulfillment/preview') return response({ items, goods_total_cents: 0, fees: previewFees, preview_token: 'fees-preview', edit_revision: 'revision-1' })
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, writer)
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    assert.match(document.querySelector('.order-summary .fulfillment-fees').textContent, /代发服务费¥14.00/)
    button('重新核算代发费用').click()
    await flush()
    assert.match(document.querySelector('.order-summary .fulfillment-fees').textContent, /代发服务费¥16.00/, 'recalculation updates the retained summary, not a hidden duplicate')
    assert.equal(document.querySelectorAll('.order-detail-drawer .fulfillment-fees').length, 1)
    button('关闭', document.querySelector('.drawer-head')).click()
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    assert.match(document.querySelector('.order-summary .fulfillment-fees').textContent, /代发服务费¥14.00/, 'unsaved preview cannot leak into a reopened order')
  } finally {
    app.unmount()
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('real OrdersView and OrderEntry templates load a fulfillment edit without null Teleport targets and expose full editing', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = []
  const requests = []
  let resolveForm
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    requests.push({ path, options })
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail') return response(formData)
    if (path === '/api/order/form') return new Promise(resolve => { resolveForm = () => resolve(response(formData)) })
    if (path === '/api/orders/117/fulfillment') return response(context)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    assert.ok(resolveForm, 'the actual child starts loading the selected order')
    const pendingShowsBlankEntry = [...document.querySelectorAll('h2')].some(node => node.textContent.trim() === '录单')
    resolveForm()
    await flush()
    assert.deepEqual(errors, [], 'real template updates must not patch v-model or events onto null Teleport nodes')
    assert.equal(pendingShowsBlankEntry, false, 'an existing order never renders an empty new-order form while loading')
    const delivery = [...document.querySelectorAll('.delivery-choice label')].find(label => label.textContent.includes('交付方式')).querySelector('select')
    assert.equal(delivery.disabled, true, 'a fulfillment edit cannot promise a delivery-mode change that is not submitted')
    const recipient = [...document.querySelectorAll('.fulfillment-recipient-section label')].find(label => label.querySelector('span')?.textContent === '收件人').querySelector('input')
    assert.equal(recipient.value, '张测试', 'the exact stored recipient is hydrated into the shared input')
    assert.equal(document.querySelector('.drawer-section > .quote-source-summary'), null, '库存代发不再重复展示来源')
    assert.match(document.querySelector('.order-edit-panel .quote-source-summary').textContent, /原购货库存\/权益/)
    assert.equal(document.querySelector('.line-item .price-control input').readOnly, true, '库存代发不重复计价')
    assert.ok(button('新增明细'), 'the same product editor supports adding items')
    assert.ok(button('保存订单'), 'full-order save is available')
    assert.equal([...document.querySelectorAll('.order-detail-drawer button')].filter(node => node.textContent.trim() === '保存订单').length, 1, 'the drawer has one save action at the bottom')
    assert.equal(document.querySelector('#order-workflow-117'), null, '库存代发不再展示付款与交付说明')
    assert.equal(document.querySelectorAll('.order-detail-drawer .fulfillment-fees').length, 1, 'fees appear only in summary area A')
    assert.match(document.body.textContent, /已购商品/)
    assert.match(document.querySelector('.fulfillment-supply').textContent, /本单原占用 4/)
    assert.match(document.querySelector('.fulfillment-supply').textContent, /可用量已计入本单原占用/)
    assert.match(document.body.textContent, /代发服务费/)
    assert.match(document.body.textContent, /预估运费/)
    assert.equal(requests.some(request => request.path === '/api/order/catalog'), false, 'stock editing never consults ordinary sales price tables')
    const spec = document.querySelector('.line-item .spec-control select')
    spec.value = ''
    spec.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    assert.equal(button('保存订单', document.querySelector('.footer-panel')).disabled, true, 'clearing the selected spec must block rather than silently submit the old specification')
    assert.match(document.body.textContent, /请重新选择商品规格/)
    assert.equal(document.querySelector('.line-item input[type="number"][step="1"]').value, '4', 'invalid selection keeps the entered quantity')
    spec.value = '19'
    spec.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    assert.equal(button('保存订单', document.querySelector('.footer-panel')).disabled, false, 'selecting an authorized spec again restores a valid edit')

    button('关闭', document.querySelector('.drawer-head')).click()
    await flush()
    assert.equal(document.querySelector('.order-detail-drawer'), null)
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('on-demand full editor shows its authorized pricing and submits quantity through the fulfillment save path', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = [], writes = []
  const demand = structuredClone(context)
  demand.fulfillment_mode = 'on_demand'
  demand.catalog.fulfillment_mode = 'on_demand'
  demand.catalog.product_families[0].specs[0].unit_price = 35
  demand.catalog.product_families[0].specs[0].price_tiers = [{ publication_id: 91, unit_price: 35 }]
  demand.items[0].unit_price = 32
  demand.items[0].publication_id = 80
  demand.freight = { actual_cost_cents: 900, billed_cents: 900, service_fee_cents: 1400, service_due_cents: 0 }
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [{ ...order, fulfillment_mode: 'on_demand' }], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response({ ...formData, edit_data: { ...editData, ...demand } })
    if (path === '/api/orders/117/fulfillment/preview') return response({ items: demand.items, goods_total_cents: 9600, fees, preview_token: 'demand-preview', edit_revision: demand.edit_revision })
    if (path === '/api/orders/117/fulfillment' && options.method === 'PATCH') { const command = JSON.parse(options.body); writes.push(command); demand.items[0].qty = command.items[0].qty; return response({ ok: true, order_id: 117 }) }
    if (path === '/api/orders/117/fulfillment') return response(demand)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    const price = document.querySelector('.line-item .price-control input')
    assert.equal(price.value, '32')
    const spec = document.querySelector('.line-item .spec-control select')
    spec.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    assert.equal(price.value, '32', 'reselecting the original spec does not reprice an existing order')
    assert.equal(price.readOnly, false, '无库存代发原行可以纠正单价')
    assert.match(document.body.textContent, /原单价/)
    assert.match(document.body.textContent, /服务费已结清/)
    assert.match(document.body.textContent, /已出账 ¥9.00/)
    const quantity = document.querySelector('.line-item input[type="number"][step="1"]')
    quantity.value = '3'
    quantity.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 1)
    assert.equal(writes[0].items[0].publication_id, 80)
    assert.equal(writes[0].items[0].qty, 3)
    assert.equal('unit_price' in writes[0].items[0], false)
    assert.deepEqual(errors, [])
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('PR880 可改单价的无库存代发单在详情直接回填，失败保留输入，成功重新读取发货状态和明细', async t => {
  const { component } = await loadComponent('../views/OrdersView.vue')
  const saved = { ...editData, fulfillment_mode: 'on_demand', confirmation_status: 'accepted', process_status: '待生产',
    ship_status: '待发货', ship_tracking_no: '', shipping_return_managed: true, resolution_status: 'open' }
  const writes = []
  let complete
  t.mock.method(globalThis, 'fetch', async (url, options = {}) => {
    const path = new URL(url).pathname
    if (options.method === 'POST') {
      writes.push({ path, body: JSON.parse(options.body) })
      if (writes.length === 1) return response({ error: '备货未完成' }, 400)
      if (writes.length === 2) return response({ updated: 0 })
      await new Promise(resolve => { complete = resolve })
      Object.assign(saved, { ship_tracking_no: 'SF-ONE\nSF-TWO', ship_status: '已发货', receiver_company: '发货后详情' })
      return response({ updated: 1 })
    }
    if (path === '/api/orders') return response({ rows: [{ ...saved, receiver_company: undefined, items: undefined }] })
    if (path.endsWith('/detail')) return response({ edit_data: { ...saved } })
    if (path.endsWith('/fulfillment')) return response({ ...context, fulfillment_mode: 'on_demand', price_only: true })
    return response({ rows: [], profiles: [] })
  })
  const app = createApp(component, writer)
  app.config.warnHandler = () => {}
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  app.mount('#app')
  await flush()
  button(saved.order_no).click()
  await flush()
  const drawer = document.querySelector('.order-detail-drawer')
  const input = drawer.querySelector('.tracking-fill textarea')
  assert.ok(input, '整单可编辑时仍应提供独立快递单号输入框')
  assert.match(drawer.querySelector('.tracking-fill').textContent, /发货.*扣/)
  const submit = button('回填', drawer)
  assert.ok(submit.disabled)
  input.value = 'SF-ONE，SF-TWO，SF-ONE'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  submit.click()
  await flush()
  assert.match(drawer.textContent, /备货未完成/)
  assert.equal(input.value, 'SF-ONE，SF-TWO，SF-ONE')
  submit.click()
  await flush()
  assert.match(drawer.textContent, /未回填|未更新/)
  assert.doesNotMatch(drawer.textContent, /已发货/)
  submit.click()
  submit.click()
  await flush()
  assert.ok(input.disabled && submit.disabled)
  assert.deepEqual(writes, Array(3).fill({ path: '/api/orders/117/shipping-tracking', body: { tracking_no: 'SF-ONE\nSF-TWO' } }))
  complete()
  await flush()
  assert.equal(drawer.querySelector('.tracking-fill'), null)
  assert.match(drawer.querySelector('.tracking-preview').textContent, /SF-ONE\s+SF-TWO/)
  assert.match(drawer.textContent, /发货后详情/)
  assert.match(drawer.querySelector('.order-summary').textContent, /已发货/)
  assert.match(document.querySelector('.status-stack').textContent, /已发货/)
})

test('PR880 库存代发详情只为内部可写、正常履约的已接单快递单提供手动回填', async t => {
  const { component } = await loadComponent('../views/OrdersView.vue')
  const saved = { ...editData, confirmation_status: 'accepted', ship_status: '待发货', resolution_status: 'open' }
  const rows = [{}, { confirmation_required: true }, { ship_status: '未发货' }, { fulfillment_paused: true },
    { resolution_status: 'closed' }, { confirmation_status: 'pending' }, { ship_status: '部分发货', can_edit: false },
    { confirmation_required: true, confirmation_status: 'pending' }, { is_void: true }, { ship_method: 'local_delivery' }, { ship_method: 'pickup' },
    { ship_method: 'self_pickup' }, { delivery_mode: 'customer_stock' }, { fulfillment_mode: '', portal_service_code: 'product_order' }]
    .map((patch, i) => ({ ...saved, ...patch, id: i + 1, order_no: 'SO-TEST-' + i }))
  t.mock.method(globalThis, 'fetch', async url => {
    const path = new URL(url).pathname
    if (path === '/api/orders') return response({ rows })
    if (path.endsWith('/detail')) return response({ edit_data: rows[Number(path.split('/')[3]) - 1] })
    if (path.endsWith('/fulfillment')) return response(context)
    return response({ rows: [], profiles: [] })
  })
  for (const props of [writer, { actor: { permissions: ['orders.read'] } }, { ...writer, customerAccountActor: true }]) {
    const app = createApp(component, props)
    app.config.warnHandler = () => {}
    try {
      app.mount('#app')
      await flush()
      for (const row of props === writer ? rows : rows.slice(0, 1)) {
        button(row.order_no).click()
        await flush()
        assert.equal(Boolean(button('回填')), props === writer && row.id <= 3, row.order_no)
        button('关闭', document.querySelector('.drawer-head')).click()
        await flush()
      }
    } finally {
      app.unmount()
    }
  }
})

test('无库存代发生产完成待发货时只改原行单价，核算与保存使用相同商品和数量', async t => {
  const { component } = await loadComponent('../views/OrdersView.vue')
  const original = globalThis.fetch, writes = [], errors = []
  const saved = { ...editData, fulfillment_mode: 'on_demand', can_edit: false, edit_block_reason: '订单已进入生产流程，不能再编辑',
    process_status: '生产完成', ship_status: '待发货', finance_review: { status: 'pending', fulfillment_started: true } }
  const demand = { ...context, fulfillment_mode: 'on_demand', price_only: true, can_edit: true, goods_total_cents: 500,
    items: [{ ...items[0], qty: 1, unit_price: 5, line_amount: 5, publication_id: 80, spec_name: '200g',
      processing_options: { options: [{ target_variant_id: 123, grams: 10 }] } }], catalog: { product_families: [] } }
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [saved], summary: {} })
    if (path.endsWith('/detail') || path === '/api/order/form') return response({ ...formData, edit_data: saved })
    if (path.endsWith('/fulfillment/preview')) {
      writes.push(JSON.parse(options.body))
      return response({ goods_total_cents: 5160, fees, preview_token: 'price-preview' })
    }
    if (path.endsWith('/fulfillment') && options.method === 'PATCH') {
      writes.push(JSON.parse(options.body))
      demand.items[0].unit_price = 51.6
      demand.items[0].line_amount = 51.6
      demand.goods_total_cents = 5160
      return response({ ok: true, order_id: 117 })
    }
    if (path.endsWith('/fulfillment')) return response(demand)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(component, writer)
  app.config.warnHandler = () => {}
  app.config.errorHandler = e => errors.push(String(e))
  t.after(() => { app.unmount(); globalThis.fetch = original; document.body.innerHTML = '<div id="app"></div>' })
  app.mount('#app')
  await flush()
  document.querySelector('.order-link').click()
  await flush()
  assert.ok(button('修改订单'), '应按代发专用接口允许更正单价')
  assert.ok(button('回填'), '改价入口保留原先独立的快递回填操作')
  await enterOrderEditor()
  assert.equal(button('回填'), undefined)
  const panel = document.querySelector('.order-edit-panel')
  assert.match(panel.textContent, /仅可修改单价/)
  assert.doesNotMatch(panel.textContent, /修改商品、客户或数量|不能再编辑|历史规格，当前价格表不可用/)
  assert.equal(document.querySelector('.fulfillment-recipient-section, .order-fields, .fulfillment-adjustment, .fulfillment-regions, .purchase-processing input'), null)
  assert.equal(button('新增明细', panel), undefined)
  assert.equal(button('删除', panel), undefined)
  assert.ok(panel.querySelector('.product-cell input').disabled)
  assert.ok(panel.querySelector('.spec-control select').disabled)
  assert.equal(panel.querySelector('.spec-control select').selectedOptions[0].textContent.trim(), '200g')
  assert.ok(panel.querySelector('.line-item input[step="1"]').disabled)
  const price = panel.querySelector('.price-control input')
  assert.equal(price.readOnly, false)
  assert.equal(price.value, '5')
  const enter = async value => { price.value = value; price.dispatchEvent(new Event('input', { bubbles: true })); await flush() }
  const save = button('保存订单', panel)
  assert.ok(save.disabled, '不可重复提交未修改的单价')
  await enter('10.001')
  assert.ok(save.disabled)
  await enter('51.60')
  assert.equal(panel.querySelector('.line-total strong').textContent, '51.60')
  assert.match(document.querySelector('.order-summary .fulfillment-fees').textContent, /商品货款¥51.60.*本单费用合计¥65.60/)
  assert.equal(save.disabled, false)
  save.click()
  await flush()
  assert.equal(writes.length, 2)
  assert.deepEqual(writes[1], { ...writes[0], preview_token: 'price-preview' })
  assert.equal(writes[1].items[0].unit_price, 51.6)
  assert.equal(writes[1].items[0].qty, 1)
  assert.equal(writes[1].items[0].item_id, 21)
  assert.deepEqual(errors, [])
})

test('real full-edit controls add a customer entitlement spec, preserve failed edits, save once, reload and close', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = [], writes = [], previews = []
  let stored = structuredClone(context), failSave = true
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response({ ...formData, edit_data: { ...editData, ...stored } })
    if (path === '/api/order/shipping-destination/resolve') return response({ status: 'resolved', destination: { province: '云南省', city: '昆明市', district: '盘龙区' } })
    if (path === '/api/orders/117/fulfillment/preview') {
      const command = JSON.parse(options.body)
      previews.push(command)
      return response({ items: command.items, goods_total_cents: 0, fees, preview_token: 'preview-1', edit_revision: stored.edit_revision })
    }
    if (path === '/api/orders/117/fulfillment' && options.method === 'PATCH') {
      const command = JSON.parse(options.body)
      writes.push(command)
      if (failSave) return response({ error: '订单已变化，请重新核对后保存' }, 409)
      stored = { ...stored, ...command, edit_revision: 'revision-2', items: command.items.map((item, index) => ({ ...item, item_id: item.item_id || 22, product_name: '已购商品', spec_name: item.bom_spec_id === 19 ? '227g袋装' : '454g袋装', inventory_unit: '袋', unit_price: 0 })) }
      return response({ ok: true, order_id: 117, order_no: order.order_no, items: stored.items, fees, edit_revision: stored.edit_revision })
    }
    if (path === '/api/orders/117/fulfillment') return response(stored)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    const address = [...document.querySelectorAll('.fulfillment-recipient-section label')].find(label => label.textContent.trim() === '地址').querySelector('input')
    address.value = '云南省昆明市盘龙区新地址'
    address.dispatchEvent(new Event('input', { bubbles: true }))
    let quantity = document.querySelector('.line-item input[type="number"][step="1"]')
    quantity.value = '3'
    quantity.dispatchEvent(new Event('input', { bubbles: true }))
    button('新增明细').click()
    await flush()
    const newLine = document.querySelectorAll('.line-item')[1]
    newLine.querySelector('input[type="search"]').dispatchEvent(new Event('focus', { bubbles: true }))
    await flush()
    newLine.querySelector('.combo-option').dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    await flush()
    const spec = document.querySelectorAll('.line-item')[1].querySelector('.spec-control select')
    spec.value = '20'
    spec.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    button('保存订单', document.querySelector('.footer-panel')).click()
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 1, 'double clicking never issues two updates')
    assert.equal(writes[0].items[0].qty, 3)
    assert.deepEqual(writes[0].items.map(item => [item.item_id, item.bom_spec_id]), [[21, 19], [0, 20]])
    assert.equal(writes[0].receiver_address, address.value)
    assert.equal(writes[0].province, '云南省')
    assert.equal(writes[0].preview_token, 'preview-1')
    assert.equal('service_fee_cents' in writes[0], false, 'a visible original fee is not a manual override')
    assert.equal('unit_price' in writes[0].items[0], false, 'stock merchandise must never be repriced by the client')
    assert.match(document.body.textContent, /订单已变化/)
    assert.equal(document.querySelectorAll('.line-item')[1].querySelector('.spec-control select').value, '20')
    assert.equal(button('保存订单', document.querySelector('.footer-panel')).disabled, false)
    failSave = false
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 2)
    assert.equal(previews.length, 2)
    assert.match(document.body.textContent, /代发订单已保存/)
    assert.equal(document.querySelectorAll('.line-item').length, 2)
    assert.equal(document.querySelector('.line-item input[type="number"][step="1"]').value, '3')
    assert.deepEqual(errors, [])
    button('关闭', document.querySelector('.hero-actions')).click()
    await flush()
    assert.equal(document.querySelector('.order-detail-drawer'), null, 'the embedded editor close event reaches its parent')
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('failed asynchronous edit loading remains closable and retries without rendering a blank order', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = []
  let failed = true
  globalThis.fetch = async url => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response(formData)
    if (path === '/api/orders/117/fulfillment') return failed ? response({ error: '暂时无法读取代发订单' }, 503) : response(context)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    assert.match(document.body.textContent, /暂时无法读取代发订单/)
    assert.equal(document.querySelector('.line-item'), null)
    assert.ok(button('关闭', document.querySelector('[aria-label="加载订单编辑"]')))
    failed = false
    button('重新加载').click()
    await flush()
    assert.equal(document.querySelectorAll('.line-item').length, 1)
    assert.ok(button('保存订单'))
    assert.deepEqual(errors, [])
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})


test('restoring the original address after another destination preview restores its original billing region before save', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = [], previews = [], writes = []
  const originalDestination = { province: '云南省', city: '昆明市', district: '五华区' }
  const changedDestination = { province: '北京市', city: '北京市', district: '朝阳区' }
  const stored = { ...structuredClone(context), ...originalDestination, receiver_address: '云南省昆明市五华区原地址1号' }
  stored.fees.freight.destination = originalDestination
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response({ ...formData, edit_data: { ...editData, ...stored } })
    if (path === '/api/order/shipping-destination/resolve') return response({ status: 'resolved', destination: changedDestination })
    if (path === '/api/orders/117/fulfillment/preview') {
      previews.push(JSON.parse(options.body))
      return response({ items: stored.items, goods_total_cents: 0, fees: stored.fees, preview_token: 'restored-preview', edit_revision: stored.edit_revision })
    }
    if (path === '/api/orders/117/fulfillment' && options.method === 'PATCH') { writes.push(JSON.parse(options.body)); return response({ ok: true, order_id: 117 }) }
    if (path === '/api/orders/117/fulfillment') return response(stored)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    const address = [...document.querySelectorAll('.fulfillment-recipient-section label')].find(label => label.querySelector('span')?.textContent === '地址').querySelector('input')
    address.value = '北京市朝阳区新地址2号'
    address.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    button('重新核算代发费用').click()
    await flush()
    assert.equal(previews[0].province, '北京市')
    address.value = stored.receiver_address
    address.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 1)
    assert.equal(writes[0].receiver_address, stored.receiver_address)
    assert.deepEqual({ province: writes[0].province, city: writes[0].city, district: writes[0].district }, originalDestination, 'an address restored to Yunnan cannot be saved with the Beijing preview region')
    assert.equal(writes[0].preview_token, 'restored-preview')
    assert.deepEqual(errors, [])
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})


test('historical discounted amounts, net order totals and rich item snapshots survive the real fulfillment detail integration', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const errors = [], writes = []
  const discountedOrder = { ...order, fulfillment_mode: 'on_demand', total_amount: 120, discount_amount: 15, rounding_amount: 0.2, grand_total: 104.8 }
  const richItem = { ...items[0], unit_price: 30, line_total: 115, line_total_before_discount: 120, discount_amount: 5, discount_type: 'amount', discount_value: 5,
    logistics_unit_weight_g: 270, logistics_item_weight_g: 1080, weight_snapshot_json: '{"qty":4}', price_source_json: '{"source":"published_bean_list","publication_id":80}' }
  const stored = { ...structuredClone(context), fulfillment_mode: 'on_demand', goods_total_cents: 10480,
    items: [{ item_id: 21, product_id: 7, bom_spec_id: 19, bom_variant_id: 1185, product_name: '已购商品 227g袋装', spec_name: '227g袋装', spec_label: '227g袋装', inventory_unit: '袋', sales_unit: '袋', qty: 4,
      unit_price: 30, line_amount: 115, base_line_amount: 120, discount_amount: 5, discount_type: 'amount', discount_value: 5, publication_id: 80 }] }
  stored.catalog.fulfillment_mode = 'on_demand'
  stored.catalog.product_families[0].specs[0].unit_price = 35
  stored.catalog.product_families[0].specs[0].price_tiers = [{ publication_id: 91, unit_price: 35 }]
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [discountedOrder], summary: {}, page: 1, limit: 20 })
    if (path === '/api/orders/117/detail' || path === '/api/order/form') return response({ ...formData, edit_data: { ...editData, ...discountedOrder, items: [richItem] } })
    if (path === '/api/orders/117/fulfillment/preview') {
      const command = JSON.parse(options.body)
      return command.items[0].qty === 4
        ? response({ items: stored.items, goods_total_cents: 10480, fees: stored.fees, preview_token: 'discount-preview', edit_revision: stored.edit_revision })
        : response({ error: '该商品包含历史行折扣，修改数量前请先通过财务流程核对折扣' }, 400)
    }
    if (path === '/api/orders/117/fulfillment' && options.method === 'PATCH') { writes.push(JSON.parse(options.body)); return response({ ok: true, order_id: 117 }) }
    if (path === '/api/orders/117/fulfillment') return response(stored)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { ...writer, viewParams: {}, workspaceMode: '', customerContextId: 0, customerContextLabel: '' })
  app.config.errorHandler = error => errors.push(String(error.message || error))
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    assert.match(document.body.textContent, /商品货款.*104.80/)
    document.querySelector('.order-link').click()
    await flush()
    await enterOrderEditor()
    const detail = document.querySelector('.detail-item')
    assert.match(detail.textContent, /227g袋装 × 4袋/)
    assert.match(detail.textContent, /物流重量：单件 270g · 本项 1080g/)
    assert.match(document.querySelector('.order-summary-row .fulfillment-fees').textContent, /商品货款¥104.80/)
    assert.equal(document.querySelector('.line-total strong').textContent, '115.00')
    assert.equal(document.querySelector('.footer-panel .fulfillment-fees'), null, 'the editor does not repeat area A')
    assert.equal(document.querySelector('.total-pill strong').textContent, '118.80', 'historical global discount and rounding remain in the net goods total')
    assert.equal(document.querySelector('.line-item .discount-control'), null, 'historical discount is read-only')
    const spec = document.querySelector('.line-item .spec-control select')
    spec.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    assert.equal(document.querySelector('.line-total strong').textContent, '115.00', 'reselecting the original spec preserves its discounted net subtotal')
    const quantity = document.querySelector('.line-item input[type="number"][step="1"]')
    quantity.value = '5'
    quantity.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    assert.match(document.querySelector('.line-item').textContent, /历史行折扣.*财务流程核对折扣/)
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 0)
    assert.equal(quantity.value, '5', 'a finance review rejection preserves the changed quantity')
    assert.match(document.body.textContent, /该商品包含历史行折扣/)
    quantity.value = '4'
    quantity.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    button('保存订单', document.querySelector('.footer-panel')).click()
    await flush()
    assert.equal(writes.length, 1)
    for (const field of ['unit_price', 'discount_type', 'discount_value', 'discount_amount']) assert.equal(field in writes[0].items[0], false)
    assert.equal(document.querySelector('.line-total strong').textContent, '115.00')
    assert.deepEqual(errors, [])
  } finally {
    try { app.unmount() } catch {}
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})


test('physical replenishment is opt-in and saves only the reviewed batch preview', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const oldFetch = globalThis.fetch, writes = [], previews = []
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(String(url), window.location.origin).pathname
    if (path === '/api/orders') return response({ rows: [order], summary: {}, page: 1, limit: 20 })
    if (path.endsWith('/detail') || path === '/api/order/form') return response(formData)
    if (path.endsWith('/fulfillment/preview')) {
      previews.push(JSON.parse(options.body))
      return response({ items: context.items, goods_total_cents: 0, fees, stock_ready: true,
        stock_sources: [{ product_id: 7, bom_spec_id: 19, customer_id: 8, warehouse: 'customer-warehouse', batch_code: 'REVIEWED-BATCH', qty: 4 }], preview_token: 'reviewed-plan' })
    }
    if (path.endsWith('/fulfillment') && options.method === 'PATCH') { writes.push(JSON.parse(options.body)); return response({ ok: true, order_id: 117 }) }
    if (path.endsWith('/fulfillment')) return response(context)
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, writer); app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app')); await flush()
    document.querySelector('.order-link').click(); await flush(); await enterOrderEditor()
    const toggle = () => [...document.querySelectorAll('label')].find(el => el.textContent.includes('使用客户现货补足待入库预订')).querySelector('input')
    assert.equal(toggle().checked, false)
    toggle().click(); await flush()
    button('保存订单', document.querySelector('.footer-panel')).click(); await flush()
    assert.equal(writes.length, 0); assert.equal(previews.length, 0)
    assert.match(document.body.textContent, /请先重新核算并核对补足后的库存来源/)
    button('重新核算代发费用').click(); await flush()
    assert.equal(previews[0].replace_pending_with_stock, true)
    assert.match(document.querySelector('[aria-label="补足后的库存来源"]').textContent, /REVIEWED-BATCH/)
    button('保存订单', document.querySelector('.footer-panel')).click(); await flush()
    assert.equal(previews.length, 1, 'saving cannot silently substitute a new stock plan')
    assert.equal(writes.length, 1); assert.equal(writes[0].preview_token, 'reviewed-plan')
    assert.equal(toggle().checked, false, 'reopening cannot retain a business choice')
  } finally { app.unmount(); globalThis.fetch = oldFetch; document.body.innerHTML = '<div id="app"></div>' }
})

test('原单重开时展示两个加工行的真实豆款与合计，取消加工即时更新预估', async () => {
  const {component} = await loadComponent('../views/OrdersView.vue')
  const original = globalThis.fetch
  const fixture = [[55,8],[56,2],[52,2],[59,2],[57,2]].map(([price,qty],i) => {
    const processed = i >= 3
    const quote = {route:{source_grams:454,drip_grams:10,bom_variant_id:800+i},whole_units:0,input_grams:908,bags:90,fee:108,token:'saved'}
    return {...items[0], item_id:21+i,product_id:7+i,parent_product_id:7+i,bom_spec_id:19+i,bom_variant_id:1185+i,
      product_name:['金色山脉','曜石','红岩','酒心巧克力','松饼'][i],spec_name:'454g袋装',qty,unit_price:price,line_amount:qty*price,line_total:qty*price,
      ...(processed ? {processing_quote:quote,processing_options:{options:[{target_variant_id:800+i,grams:10}]},purchase_processing_status:{
        purchased:qty,processed:qty,whole:0,unit_price:price,goods:qty*price,grams:10,expected:90,qualified:0,estimate:108,billed:0,paid:0}} : {})}
  })
  const demand={...context, fulfillment_mode:'on_demand',goods_total_cents:88800,total_amount:'888',items:fixture,catalog:{...context.catalog,fulfillment_mode:'on_demand',product_families:[]}}
  globalThis.fetch=async url=>{
    const path=new URL(String(url),window.location.origin).pathname
    if(path==='/api/orders')return response({rows:[{...order,fulfillment_mode:'on_demand'}],summary:{}})
    if(path.endsWith('/detail') || path==='/api/order/form')return response({...formData,edit_data:{...editData,...demand}})
    if(path.endsWith('/fulfillment'))return response(demand)
    return response({rows:[],profiles:[],groups:[],regions:[]})
  }
  const app=createApp(component,writer)
  app.config.warnHandler=()=>{}
  try {
    app.mount(document.querySelector('#app')); await flush()
    document.querySelector('.order-link').click(); await flush(); await enterOrderEditor()
    const detail=document.querySelector('.detail-items'), editor=document.querySelector('.order-detail-drawer .order-entry') || document
    for (const amount of ['118.00','114.00','226.00','222.00']) assert.ok(detail.textContent.includes(amount),amount)
    const checks=editor.querySelectorAll('.purchase-processing input[type=checkbox]:checked')
    assert.equal(checks.length,2)
    assert.match(document.querySelector('.order-summary').textContent,/预计合计 ¥1104.00/)
    checks[0].click();await flush()
    assert.match(document.querySelector('.order-summary').textContent,/预计合计 ¥996.00/)
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('普通订单行内明细展示订单收件快照，留厂订单隐藏寄送信息', async () => {
  const { component } = await loadComponent('../views/OrdersView.vue')
  const oldFetch = globalThis.fetch
  const rows = [
    { id: 81, order_no: 'SO-81', receiver_name: '档案姓名', receiver_address: '档案地址' },
    { id: 82, order_no: 'SO-82', delivery_mode: 'customer_stock' },
  ]
  globalThis.fetch = async url => {
    const path = new URL(url).pathname
    if (path === '/api/orders') return response({ rows, summary: { orders: 2 } })
    if (path.endsWith('/detail')) return response({ edit_data: { ...editData, id: Number(path.split('/')[3]) } })
    return response({ rows: [], profiles: [] })
  }
  const app = createApp(component, { actor: { permissions: ['orders.read'] } })
  app.config.warnHandler = () => {}
  try {
    app.mount('#app')
    await flush()
    const arrows = document.querySelectorAll('.inline-toggle')
    arrows[0].click()
    await flush()
    const inline = () => document.querySelector('.inline-detail').textContent
    assert.match(inline(), /张测试.*13800000000.*原地址/)
    assert.doesNotMatch(inline(), /档案姓名|档案地址/)
    assert.match(inline(), /已购商品.*227g袋装.*4 袋.*原备注/)
    arrows[1].click()
    await flush()
    assert.match(inline(), /留厂库存.*无需发货/)
    assert.doesNotMatch(inline(), /张测试|13800000000|原地址|收件人|收件地址/)
  } finally {
    app.unmount()
    globalThis.fetch = oldFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('列表支持按收件信息和付款金额搜索，按需查看付款凭证，不展开或编辑订单', async t => {
  const {component} = await loadComponent('../views/OrdersView.vue')
  const oldFetch = globalThis.fetch
  window.history.replaceState({}, '', '/app/vue-shell?view=orders')
  window.localStorage.setItem('auth_token', 'test-token')
  window.HTMLDialogElement.prototype.showModal = function(){this.open=true}
  window.HTMLDialogElement.prototype.close = function(){this.open=false;this.dispatchEvent(new Event('close'))}
  const row = {id:55, order_no:'SO-55', has_payment_voucher:true}
  const paths = [], requests = []
  const key = 'sales_order_assets/payment_voucher/付款 #?100%.png'
  globalThis.fetch=async(url,options)=>{
    const path = new URL(url)
    paths.push(path)
    if(path.pathname==='/app/api/orders') return response({rows:[row,{id:56,order_no:'SO-56'}],summary:{orders:2}})
    if(path.pathname==='/app/api/orders/55/detail') return response({edit_data:{payment_voucher:{id:99,object_key:key}}})
    if(path.pathname.startsWith('/app/assets/')) {
      requests.push({path,options})
      return new Response('png',{headers:{'Content-Type':'image/png'}})
    }
    return response({})
  }
  const app = createApp(component,{actor:{permissions:['orders.read']}})
  t.after(()=>{app.unmount();globalThis.fetch=oldFetch;window.localStorage.clear();window.history.replaceState({},'','/vue-shell?view=orders')})
  app.mount('#app');await flush()
  const input = document.querySelector('.filters input')
  for(const term of ['收件人','收件地址','付款金额']) assert.ok(input.placeholder.includes(term),term)
  input.value=' 云南路 '
  input.dispatchEvent(new Event('input',{bubbles:true}))
  input.dispatchEvent(new window.KeyboardEvent('keyup', {key:'Enter'}))
  await flush()
  assert.equal(paths.filter(path=>path.pathname==='/app/api/orders').at(-1).searchParams.get('q'),'云南路')
  assert.equal(paths.some(path=>path.pathname.endsWith('/detail')),false)
  assert.equal(requests.length,0)
  assert.equal([...document.querySelectorAll('.expandable-order button')].filter(el=>el.textContent==='查看付款凭证').length,1)
  button('查看付款凭证').click();await flush()
  assert.equal(document.querySelector('.order-detail-drawer,.inline-detail'),null)
  assert.equal(requests.length,1)
  assert.equal(requests[0].path.pathname,'/app/assets/'+key.split('/').map(encodeURIComponent).join('/'))
  assert.equal(requests[0].options.headers.Authorization,'Bearer test-token')
  assert.equal(requests[0].options.redirect,'error')
  const blobURL=document.querySelector('dialog[open] img').getAttribute('src')
  assert.match(blobURL,/^blob:/)
  document.querySelector('dialog[open]').close();await flush()
  await assert.rejects(oldFetch(blobURL))
  document.querySelector('.inline-toggle').click();await flush()
  assert.ok(button('查看付款凭证',document.querySelector('.inline-detail')))
  document.querySelector('.order-link').click();await flush()
  assert.ok(button('查看付款凭证',document.querySelector('.order-summary')))
})

test('paid stock shipment is green with separate finance review, drawer shows saved recipient before editor options', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const previous = globalThis.fetch
  const settled = { ...order, pay_status:'', ship_status:'已发货', fulfillment_bill_status:'settled', finance_review:{status:'pending'} }
  let release
  const editor = new Promise(resolve => { release = () => resolve(response(formData)) })
  globalThis.fetch = async url => {
    const request = new URL(String(url), window.location.origin)
    if (request.pathname === '/api/orders') return response({ rows:[settled], summary:{}, page:1, limit:20 })
    if (request.pathname === '/api/order/form') return editor
    if (request.pathname === '/api/orders/117/detail' && request.searchParams.get('lightweight') === '1') return response(formData)
    if (request.pathname === '/api/orders/117/fulfillment') return response(context)
    return response({ rows:[], profiles:[], groups:[], assignments:[], regions:[] })
  }
  const app = createApp(Orders)
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    const row = document.querySelector('tr.expandable-order')
    assert.ok(row.classList.contains('state-shipped-paid'))
    assert.doesNotMatch(row.textContent, /实收待核对|待快递账单/)
    assert.match(row.querySelector('.payment-summary').textContent, /已结账.*财务待对账/)
    row.querySelector('.order-link').click()
    await flush()
    const drawer = document.querySelector('.order-detail-drawer')
    assert.match(drawer.querySelector('.recipient-preview').textContent, /张测试.*13800000000.*原地址/)
    assert.match(drawer.querySelector('.detail-items').textContent, /已购商品/)
    assert.equal(drawer.querySelector('.fulfillment-recipient-section'), null)
    release()
    await flush()
    assert.equal(drawer.querySelector('.fulfillment-recipient-section'), null, '已发货代发不再展开不可保存的表单')
  } finally {
    release()
    app.unmount()
    globalThis.fetch = previous
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('已发货代发只更正本单收件信息，显式移除单票后可手工重选一票，保留已发货', async () => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const originalFetch = globalThis.fetch
  const saved = { ...editData, ship_status: '已发货', ship_tracking_no: 'SF-A', shipping_return_managed: true, can_edit: false, receiver_company: '示例公司' }
  const writes = [], errors = []
  let conflict = true, version = 1, finishSave
  globalThis.fetch = async (url, options = {}) => {
    const path = new URL(url).pathname
    if (options.method === 'POST') {
      const body = JSON.parse(options.body)
      writes.push({ path, body })
      if (path.endsWith('/shipping-correction')) {
        if (conflict) return response({ error: '运单已变化，请重新核对' }, 409)
        await new Promise(resolve => { finishSave = resolve })
        saved.receiver_address = body.receiver_address
        if (body.remove_tracking) saved.ship_tracking_no = ''
      } else if (path.endsWith('/shipping-return-selection')) saved.ship_tracking_no = 'SF-B'
      version++
      return response({ ok: true })
    }
    if (path.endsWith('/shipping-correction')) return response({
      order_id: 117, version: 'v' + version, tracking_no: saved.ship_tracking_no,
      receiver_name: saved.receiver_name, receiver_phone: saved.receiver_phone, receiver_company: saved.receiver_company,
      receiver_address: saved.receiver_address, actual_cents: 1380, billed_cents: 1500,
    })
    if (path.endsWith('/shipping-return-candidates')) return response({
      current_batch_id: 9,
      rows: saved.ship_tracking_no ? [] : [41, 42].map(id => ({ order_id: 117, id, batch_id: 9, version: 'v3', tracking_no: id === 41 ? 'SF-C' : 'SF-B',
        can_select: true, correction: true, bulk_eligible: false, actual_cents: 1280, order_receiver: '张测试', order_phone: '13800000000' })),
    })
    if (path === '/api/orders') return response({ rows: [{ ...saved }], summary: { orders: 1 } })
    if (path.endsWith('/detail') || path === '/api/order/form') return response({ ...formData, edit_data: { ...saved } })
    if (path.endsWith('/fulfillment')) return response({ ...context, ...saved })
    return response({ rows: [], profiles: [], groups: [], assignments: [], regions: [] })
  }
  const app = createApp(Orders, { actor: { permissions: ['orders.write'] } })
  app.config.errorHandler = error => errors.push(String(error))
  const field = name => document.querySelector('[aria-label="' + name + '"]')
  const type = (name, value) => {
    const node = field(name)
    node.value = value
    node.dispatchEvent(new Event('input', { bubbles: true }))
  }
  try {
    app.mount('#app')
    await flush()
    document.querySelector('.order-link').click()
    await flush()
    assert.ok(button('更正快递与收件信息'), '已发货代发订单应提供独立纠错入口')
    assert.equal(button('回填'), undefined)
    button('更正快递与收件信息').click()
    await flush()
    assert.equal(field('移除错误运单').checked, false)
    assert.equal(document.querySelector('.shipping-layout')?.style.display, 'none', '更正时由表单取代收件信息和寄件人预览')
    assert.equal(button('修改订单日期'), undefined, '同时只能进行一项更正')
    assert.equal(field('本单收件地址').value, '原地址')
    assert.match(document.body.textContent, /不.*拦截/)
    type('本单收件地址', '新地址')
    await flush()
    assert.equal(button('保存更正').disabled, true)
    type('更正原因', '原地址错误')
    await flush()
    button('保存更正').click()
    await flush()
    assert.deepEqual(writes[0], { path: '/api/orders/117/shipping-correction', body: {
      version: 'v1', tracking_no: 'SF-A', remove_tracking: false, reason: '原地址错误',
      receiver_name: '张测试', receiver_phone: '13800000000', receiver_address: '新地址', receiver_company: '示例公司',
    } })
    assert.match(document.body.textContent, /运单已变化/)
    assert.equal(field('本单收件地址').value, '新地址')
    conflict = false
    button('取消更正').click()
    await flush()
    button('更正快递与收件信息').click()
    await flush()
    type('本单收件地址', '新地址')
    type('更正原因', '原地址错误')
    await flush()
    button('保存更正').click()
    button('保存更正').click()
    await flush()
    assert.equal(writes.length, 2)
    assert.equal(button('关闭', document.querySelector('.drawer-head')).disabled, true)
    finishSave()
    await flush()
    assert.match(document.querySelector('.recipient-preview').textContent, /新地址/)
    assert.equal(saved.ship_tracking_no, 'SF-A')
    button('更正快递与收件信息').click()
    await flush()
    field('移除错误运单').click()
    type('更正原因', '误选顺丰单')
    await flush()
    assert.match(document.body.textContent, /冲回.*13\.80/)
    assert.match(document.body.textContent, /同一快递公司/)
    button('保存更正').click()
    await flush()
    finishSave()
    await flush()
    assert.deepEqual(writes[2].body, { ...writes[0].body, version: 'v2', reason: '误选顺丰单', remove_tracking: true })
    assert.equal(button('回填'), undefined)
    assert.match(document.querySelector('.shipping-summary').textContent, /重新选择快递单/)
    button('重新选择快递单', document.querySelector('.order-detail-drawer')).click()
    await flush()
    assert.doesNotMatch(document.querySelector('[role=dialog]').textContent, /确认发货/)
    field('选择运单 SF-C').click()
    field('选择运单 SF-B').click()
    await flush()
    assert.equal(field('选择运单 SF-C').checked, false)
    button('确认更正运单').click()
    await flush()
    assert.deepEqual(writes.slice(3), [{ path:'/api/orders/117/shipping-return-selection', body:{ candidate_id:42, version:'v3' } }])
    assert.match(document.querySelector('.order-detail-drawer').textContent, /SF-B/)
    assert.match(document.querySelector('.order-detail-drawer').textContent, /已发货/)
    assert.equal(document.querySelector('.shipping-summary .pick-return'), null)
    assert.deepEqual(errors, [])
  } finally {
    app.unmount()
    globalThis.fetch = originalFetch
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('查看已发货代发单只加载详情，单据操作置顶，寄收件、运单和更正共用一个快递区', async t => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const saved = { ...editData, document_date: '2026-10-28', ship_status: '已发货', shipping_return_managed: true,
    ship_tracking_no: 'SF-TEST', receiver_company: '测试单位', confirmation_status: 'accepted', can_edit: true }
  const requests = [], original = globalThis.fetch
  globalThis.fetch = async url => {
    const path = new URL(url).pathname
    requests.push(path)
    if (path === '/api/orders') return response({ rows: [saved] })
    if (path.endsWith('/detail')) return response({ edit_data: saved })
    if (path.endsWith('/fulfillment')) return response(context)
    return response({ rows: [], profiles: [] })
  }
  const app = createApp(Orders, { actor: {permissions:['orders.write']} })
  app.config.warnHandler = () => {}
  t.after(() => { app.unmount(); globalThis.fetch = original; document.body.innerHTML = '<div id="app"></div>' })
  app.mount('#app'); await flush()
  document.querySelector('.order-link').click(); await flush()
  const drawer = document.querySelector('.order-detail-drawer')
  assert.ok(!requests.includes('/api/order/form'), '查看订单不读取整单编辑器')
  assert.doesNotMatch(drawer.textContent, /付款与交付|库存一件代发|库存来源|生产来源|订单信息|编辑订单|订单补录/)
  assert.equal(drawer.querySelector('.order-edit-panel'), null)
  assert.equal(button('修改订单', drawer), undefined)
  const actions = drawer.querySelector('.drawer-actions')
  const shipping = drawer.querySelector('.shipping-details')
  assert.ok(actions.compareDocumentPosition(shipping) & Node.DOCUMENT_POSITION_FOLLOWING)
  for (const label of ['销售单','出库单','发票','复制订单']) assert.ok(button(label, actions), label)
  for (const label of ['张测试','13800000000','原地址','测试单位','SF-TEST','快递单号']) assert.ok(shipping.textContent.includes(label), label)
  assert.equal(drawer.textContent.split('SF-TEST').length, 2)
  assert.ok(shipping.querySelector('select[aria-label="选择寄件人"]'))
  assert.ok(button('更正快递与收件信息', shipping))
  assert.ok(drawer.querySelector('.detail-items'))
  assert.ok(drawer.querySelector('.order-summary'))
})

test('列表可直接改已发货订单日期，保存只带日期及原版本，失败保留输入，成功同步详情与列表', async t => {
  const { component: Orders } = await loadComponent('../views/OrdersView.vue')
  const saved = { ...editData, order_date: '2026-10-22', document_date: '2026-10-28', can_edit: false, shipping_return_managed: true,
    confirmation_status:'accepted', ship_status: '已发货', ship_tracking_no: 'SF-A', finance_review:{status:'pending'} }
  const original = globalThis.fetch, writes = []
  let finish
  globalThis.fetch = async (url, opts={}) => {
    const path = new URL(url).pathname
    if (opts.method === 'POST') {
      const body=JSON.parse(opts.body)
      writes.push({path,body})
      if (writes.length===1) return response({error:'目标月份已结账，不能修改到该月'},409)
      await new Promise(resolve => {finish = resolve})
      saved.order_date=body.order_date
      saved.edit_revision='revision-2'
      return response({ok:true,order_date:saved.order_date,edit_revision:saved.edit_revision})
    }
    if (path === '/api/orders') return response({ rows:[{...saved,edit_revision:undefined}] })
    if (path.endsWith('/detail')) return response({edit_data:{...saved}})
    if (path.endsWith('/fulfillment')) return response(context)
    return response({rows:[], profiles:[]})
  }
  const app=createApp(Orders,{actor:{permissions:['orders.write']}})
  app.config.warnHandler=()=>{}
  t.after(()=>{ app.unmount();globalThis.fetch=original; document.body.innerHTML='<div id="app"></div>' })
  app.mount('#app'); await flush()
  const rowDate=()=>document.querySelector('.date-stack button')
  const input=()=>document.querySelector('.drawer-head [aria-label="订单日期"]')
  const enter=async value=>{input().value=value;input().dispatchEvent(new Event('input',{bubbles:true}));await flush()}
  assert.ok(rowDate(),'点击订单日期进入日期编辑')
  rowDate().click(); await flush()
  assert.equal(input().value,'2026-10-22')
  assert.equal(button('保存日期').disabled,true)
  assert.equal(document.querySelector('.inline-detail'),null)
  await enter('2026-09-30');button('保存日期').click();await flush()
  assert.match(document.querySelector('.drawer-head').textContent,/目标月份已结账/)
  assert.equal(input().value,'2026-09-30')
  await enter('2026-10-20');button('保存日期').click();await flush()
  assert.equal(button('关闭',document.querySelector('.drawer-head')).disabled,true)
  assert.deepEqual(writes[1],{path:'/api/orders/117/order-date',body:{edit_revision:'revision-1',order_date:'2026-10-20'}})
  finish(); await flush()
  assert.match(rowDate().textContent,/2026-10-20/)
  assert.match(document.querySelector('.drawer-head').textContent,/2026-10-28.*2026-10-20/)
  assert.match(document.querySelector('.shipping-details').textContent,/SF-A/)
  button('修改订单日期').click();await flush()
  assert.equal(input().value,'2026-10-20')
  await enter('2026-10-15');button('取消',document.querySelector('.drawer-head')).click();await flush()
  assert.equal(input(),null)
  assert.equal(writes.length,2)
})
