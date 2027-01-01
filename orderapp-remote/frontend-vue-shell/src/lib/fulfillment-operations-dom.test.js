import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const dom = new JSDOM('<!doctype html><html><body><div id="app"></div></body></html>', { url: 'http://localhost/vue-shell?view=orders', pretendToBeVisual: true })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, h, nextTick, ref } = await import('vue')
const components = new Map()
async function loadComponent(relative) {
  const file = new URL(relative, import.meta.url)
  if (components.has(file.href)) return components.get(file.href)
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
  let code = compileScript(descriptor, { id: file.pathname, inlineTemplate: true }).content
  const imports = [...code.matchAll(/import (\w+) from ['"]([^'"]+\.vue)['"]/g)]
  for (const [statement, name, path] of imports) {
    if (['BillingDispatchGroup', 'BillingServiceFeeBasis', 'CustomerFulfillmentSettings', 'FulfillmentDefaultsEditor', 'CustomerDirectShipForm', 'CustomerRecipientPicker', 'ProcessingBillEditor','ProcessingStageList','ProcessingIssuedBills','BillingLineTable', 'CustomerCustodyAdjustment', 'CustomerMaterialReceipt', 'OrderInlineDetail', 'OrderItemWeights', 'PurchaseProcessingHistory', 'PurchaseProcessingLine', 'PurchaseProcessingTotals', 'DataPanel', 'FulfillmentInventory', 'FulfillmentOperationsOverview', 'ProcessingCharges', 'ProcessingHistory', 'SearchableSelect', 'ProcessingPlanSummary', 'ProcessingPendingActions', 'ProcessingQuote', 'ProcessingTypeOrderForm', 'RoastOrderForm', 'CustomerProcessingPortalView'].includes(name)) {
      const dependency = await loadComponent(new URL(path, file).href)
      code = code.replace(statement, `import ${name} from ${JSON.stringify(dependency.url)}`)
    } else if (name === 'PDFStampPreview') {
      code = code.replace(statement, `import { h as previewElement } from 'vue'
        const PDFStampPreview = {
          props: ['pdfUrl'],
          mounted() { this.$emit('loaded', [{pageNumber:1, pageWidth:595.28, pageHeight:841.89}]) },
          render() { return previewElement('div', {'data-preview-url':this.pdfUrl}) },
        }`)
    } else code = code.replace(statement, `const ${name}={name:${JSON.stringify(name)},render(){return null}}`)
  }
  for (const [statement, path] of code.matchAll(/import\(['"]([^'"]+\.vue)['"]\)/g)) {
    const dependency = await loadComponent(new URL(path, file).href)
    code = code.replace(statement, 'import(' + JSON.stringify(dependency.url) + ')')
  }
  code = code.replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => `from ${JSON.stringify(path.startsWith('.') ? new URL(/\.[a-z]+$/.test(path) ? path : `${path}.js`, file).href : path.startsWith('data:') ? path : import.meta.resolve(path))}`)
  const url = `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
  const entry = { url, component: (await import(url)).default }
  components.set(file.href, entry)
  return entry
}


const response = data => ({ok:true,status:200,json:async()=>data})
async function flush(){for(let i=0;i<5;i++){await nextTick();await new Promise(r=>setImmediate(r))}}
const button = text => [...document.querySelectorAll('button')].find(b=>b.textContent.trim()===text)
const inheritedRules = ['fixed_fee_cents', 'shipping_template_id', 'shipping_surcharge_cents', 'shipping_free']
const sampleModes = ['stock', 'on_demand'].map(mode => ({
  mode, enabled: true, warehouse_code: mode === 'stock' ? 'own' : '',
  fee_configured: true, fixed_fee_cents: 300, per_package_fee_cents: 85,
  inherited_fields: [...inheritedRules, 'per_package_fee_cents'],
  shipping_template_id: 7, shipping_free: true,
  shipping_policy: { template_id: 7, surcharge_cents: 150, free_shipping: true, revision: 9 }
}))
const templates = [7, 8].map(id => ({ id, name: '运费模板' + id, active: true, revision: 1 }))

test('两种代发直接编辑规则，只取消已改项的继承，整组恢复不影响仓库', async t => {
  const { component } = await loadComponent('../components/CustomerFulfillmentSettings.vue')
  const saved = []
  const defaults = { modes: sampleModes, revision: 2 }
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    if (url.includes('/stock/warehouses')) return response({ rows: [{ customer_id: 8, kind: 'finished', code: 'own' }] })
    if (options.method === 'PUT') saved.push(JSON.parse(options.body))
    return response({ customer_id: 8, revision: 5, defaults, defaults_revision: 2, modes: sampleModes, shipping_templates: templates })
  })
  const app = createApp(component, { customerId: 8, embedded: true })
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  assert.match(document.body.textContent, /未出账.*人工调整.*已出账/)
  const [stock, demand] = [...document.querySelectorAll('fieldset')].filter(row => row.textContent.includes('每单固定服务费'))
  const control = (row, text) => [...row.querySelectorAll('label')].find(label => label.textContent.includes(text)).querySelector('select,input')
  for (const row of [stock, demand]) {
    assert.equal(row.querySelectorAll('input[type=checkbox]').length, 2, '只保留启用和包邮')
    assert.doesNotMatch(row.textContent, /包装件|使用默认包邮|自定义 5 项/)
    for (const text of ['默认运费模板', '每票固定附加运费', '客户包邮', '每单固定服务费']) assert.equal(control(row, text).disabled, false)
  }
  const edit = (row, text, value) => {
    const el = control(row, text)
    el.value = value
    el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  }
  edit(stock, '每单固定服务费', '0')
  control(stock, '客户包邮').click()
  edit(demand, '默认运费模板', '8')
  edit(demand, '每票固定附加运费', '2.45')
  await flush()
  assert.match(stock.textContent, /自定义 2 项/)
  assert.match(demand.textContent, /自定义 2 项/)
  button('保存履约设置').click()
  await flush()
  const [a, b] = saved[0].modes
  assert.deepEqual(a.inherited_fields, ['shipping_template_id', 'shipping_surcharge_cents'])
  assert.equal(a.fixed_fee_cents, 0)
  assert.equal(a.shipping_policy.free_shipping, false)
  assert.deepEqual(b.inherited_fields, ['fixed_fee_cents', 'shipping_free'])
  assert.deepEqual(b.shipping_policy, { template_id: 8, surcharge_cents: 245, free_shipping: true, expected_revision: 9 })
  assert.doesNotMatch(JSON.stringify(saved), /per_package_fee/)
  edit(stock, '每单固定服务费', '5')
  button('全部恢复默认').click()
  await flush()
  assert.equal(control(stock, '每单固定服务费').value, '3.00')
  assert.equal(control(stock, '客户成品仓').value, 'own')
  button('保存履约设置').click()
  await flush()
  assert.deepEqual(saved[1].modes[0].inherited_fields, inheritedRules)
})

test('共享默认只需每单固定服务费，旧的包装件费不展示也不提交', async t => {
  const { component } = await loadComponent('../components/FulfillmentDefaultsEditor.vue')
  let saved
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    if (url.includes('/shipping-templates')) return response({ templates })
    if (options.method === 'PUT') saved = JSON.parse(options.body)
    return response({ modes: sampleModes, revision: 2 })
  })
  const app = createApp(component)
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  assert.doesNotMatch(document.body.textContent, /包装件/)
  assert.match(document.body.textContent, /继承.*未出账.*人工调整.*已出账/)
  assert.doesNotMatch(document.body.textContent, /历史订单保持原值|已存在订单继续使用/)
  button('保存共享默认配置').click()
  await flush()
  assert.deepEqual(saved.modes.map(m => m.fixed_fee_cents), [300, 300])
  assert.doesNotMatch(JSON.stringify(saved), /per_package_fee/)
})

test('库存代发显示客户绑定仓名称和类型，缺名时保留可辨认的仓库代号', async t => {
  const { component } = await loadComponent('../components/CustomerDirectShipForm.vue')
  const customerId = ref(8)
  const modes = {
    8: { warehouse_code: 'virtual_abc', warehouse_name: '喜沁仓库', warehouse_is_virtual: true },
    9: { warehouse_code: 'virtual_old', warehouse_name: '新成品仓', warehouse_is_virtual: false },
    10: { warehouse_code: 'virtual_legacy' },
    11: { warehouse_code: 'WH-11', warehouse_name: '  ' },
    12: {},
  }
  const calls = []
  t.mock.method(globalThis, 'fetch', async url => {
    const { pathname } = new URL(url, window.location.href)
    calls.push(pathname)
    if (pathname.endsWith('/13/settings')) throw new Error('客户配置加载失败')
    if (pathname.endsWith('/settings')) return response({ modes: [{ mode: 'stock', enabled: true, ...modes[customerId.value] }] })
    return response({ product_families: [] })
  })
  const app = createApp({ render: () => h(component, { customerId: customerId.value, customerPortal: customerId.value === 9 }) })
  try {
    app.mount(document.querySelector('#app'))
    for (const [id, expected] of [[8, '喜沁仓库（虚拟仓 · virtual_abc）'], [9, '新成品仓（实体仓 · virtual_old）'], [10, '客户仓库（虚拟仓 · virtual_legacy）'], [11, '客户仓库（WH-11）'], [12, '尚未绑定客户仓库']]) {
      customerId.value = id
      await flush()
      const field = [...document.querySelectorAll('.entry-grid label')].find(label => label.textContent.includes('客户仓库'))
      assert.equal(field?.querySelector('output, input')?.value, expected)
    }
    customerId.value = 8
    await flush()
    customerId.value = 13
    await flush()
    assert.match(document.body.textContent, /客户配置加载失败/)
    assert.equal(document.querySelector('.mode-choices button'), null, '切换客户后加载失败不能沿用旧客户的仓库配置')
    assert.ok(calls.includes('/api/customer-processing/portal/direct-ship/settings'))
    assert.ok(calls.every(path => path.endsWith('/settings') || path.endsWith('/direct-ship/catalog')))
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})
test('无库存代发提交后立即刷新当前队列，慢概览返回时不重复加载或覆盖新筛选', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  let saved = false, release
  const overviewGate = new Promise(resolve => { release = resolve })
  const calls = []
  const order = { id: 42, order_no: 'SO-42', fulfillment_mode: 'on_demand' }
  t.mock.method(globalThis, 'fetch', async raw => {
    const { pathname, searchParams } = new URL(raw)
    const endpoint = pathname.split('/').at(-1)
    if (saved) calls.push(endpoint === 'orders' ? searchParams.get('fulfillment_queue') : endpoint)
    if (endpoint === 'overview') {
      if (saved) await overviewGate
      return response({ customer_id: 8, customer_name: saved ? '刷新后客户' : '测试客户', capabilities: ['direct_ship'] })
    }
    if (endpoint === 'settings') return response({ modes: sampleModes })
    if (endpoint === 'orders') return response({ rows: saved && searchParams.get('fulfillment_queue') === 'dispatch' ? [order] : [] })
    if (endpoint === 'catalog') return response({ product_families: [{ parent_product_id: 10, name: '测试咖啡', specs: [{ product_id: 10, bom_spec_id: 12, bom_variant_id: 13, spec_name: '454g' }] }] })
    if (endpoint === 'recipient-addresses') return response({ rows: [{ id: 1, recipient_name: '测试收件人', phone: '13800000000', detail_address: '测试地址' }] })
    if (endpoint === 'shipping-regions') return response({ regions: [{ level: 1, code: '53' }] })
    if (endpoint === 'preview') return response({ can_submit: true, price_quote_token: 'price', fee_quote_token: 'fee' })
    if (endpoint === 'requests') { saved = true; return response(order) }
    throw new Error('unexpected ' + pathname)
  })
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.mount('#app')
  t.after(async () => { release(); await flush(); app.unmount() })
  await flush()
  button('代发').click()
  await flush()
  button('无库存代发').click()
  await flush()
  document.querySelector('.address-book-button').click()
  await flush()
  button('使用地址').click()
  document.querySelector('.entry-grid [role=combobox]').click()
  await flush()
  document.querySelector('.entry-grid [role=option]').dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await flush()
  button('提交代发订单').click()
  await flush()
  assert.match(document.querySelector('.notice').textContent, /SO-42/)
  assert.equal(document.querySelector('.ok.workspace-message'), null)
  assert.ok(button('SO-42'), '概览未返回时应已看到新订单')
  assert.deepEqual([...calls].sort(), ['dispatch', 'overview', 'settings'])
  button('待发货').click()
  await flush()
  release()
  await flush()
  assert.match(document.querySelector('.workspace-subtitle').textContent, /刷新后客户/)
  assert.equal(button('SO-42'), undefined)
  assert.deepEqual(calls.slice(3), ['pending_shipment'])
})

test('未出账同单合并一行，展开费用和共用订单信息，切页收起且不改变勾选', async () => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const goods = {
    id: 'order_goods:order:61', source_type: 'order', source_id: 61, source_no: 'SO-61', charge_type: 'order_goods',
    occurred_at: '2026-12-29', description: '现做现发货款', receivable_cents: 500, received_cents: 100, due_cents: 400,
    detail: { order_id: 61, order_no: 'SO-61', receiver_address: '测试地址', items: [{ item_name: '山茶', qty: '1', unit: '袋' }] },
  }
  const service = {
    ...goods, id: 'service:customer_fee_item:61', source_type: 'customer_fee_item', charge_type: 'direct_ship_service',
    description: '代发服务费', detail: { order_id: 61, order_no: 'SO-61', receiver_address: '测试地址' },
  }
  const lines = ref([goods, service, { id: 'other', charge_type: 'other', description: '临时包材费' }])
  const opened = []
  const app = createApp({ render: () => h(component, {
    mode: 'unbilled', lines: lines.value, onOpenOrder: row => opened.push(row.id),
    chargeTypeLabel: value => ({ order_goods: '订单款项', direct_ship_service: '代发服务费', other: '其他费用' })[value],
  }, { select: () => h('input', { type: 'checkbox', checked: true }) }) })
  try {
    app.mount(document.querySelector('#app'))
    const table = document.querySelector('.billing-table')
    const [first, second] = table.tBodies
    assert.equal(table.querySelectorAll('tbody tr').length, 2)
    assert.deepEqual([...table.tHead.querySelectorAll('th')].slice(1).map(th => th.textContent),
      ['订单日期', '订单号 / 费用项目', '应收', '已收', '未收', '确认状态', '明细'])
    assert.match(first.textContent, /SO-61.*2 项.*订单款项.*代发服务费.*10.00.*2.00.*8.00/)
    assert.doesNotMatch(table.textContent, /测试地址|山茶/)
    assert.equal(second.querySelector('button[aria-expanded]'), null)
    const toggle = first.querySelector('button[aria-expanded="false"]')
    toggle.click()
    await nextTick()
    assert.equal(toggle.getAttribute('aria-expanded'), 'true')
    assert.equal(document.getElementById(toggle.getAttribute('aria-controls')), first.rows[1])
    assert.match(first.rows[1].textContent, /订单款项.*现做现发货款.*5.00.*1.00.*4.00/)
    assert.equal(first.rows[2].textContent.split('代发服务费').length, 2, '费用类型和名称相同时只显示一次')
    assert.match(first.textContent, /测试地址.*山茶.*1袋/)
    assert.equal(first.textContent.split('测试地址').length, 2)
    assert.equal(second.rows.length, 1)
    assert.ok(first.querySelector('input').checked)
    assert.deepEqual(opened, [])
    first.rows[0].querySelector('.amount').click()
    await nextTick()
    assert.equal(first.rows.length, 1)
    first.querySelector('.source button').click()
    await nextTick()
    assert.deepEqual(opened, [61])
    assert.equal(first.rows.length, 1)
    button('全部展开').click()
    await nextTick()
    assert.equal(toggle.getAttribute('aria-expanded'), 'true')
    lines.value = [service]
    await nextTick()
    assert.doesNotMatch(table.textContent, /测试地址/)
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('未出账分开显示工序费和待核价工单，服务费明细核对商品计费份数与调整', async () => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const work = {
    id: 'work:1', charge_type: 'processing_work', source_type: 'processing_work_order', source_no: 'PJ-1',
    description: '研磨费', display_amount_cents: 3900, confirmation_status: 'pending_billing',
    processing: { work_order_no: 'WO-1', batch_no: 'PJ-1-B1', product_name: '拼配咖啡', operation_name: '研磨',
      version_no: 4, basis: 'actual_output_kg', base_quantity: 12.5, billing_unit: 'kg', unit_price: 3.12 },
  }
  const service = {
    id: 'fee:1', receivable_cents: 140, charge_type: 'direct_ship_service', source_type: 'customer_fee_item', source_no: 'SO-1',
    service_fee: { mode: 'on_demand', settings_revision: 3, package_qty: 3, fixed_fee_cents: 100,
      per_package_fee_cents: 50, calculated_service_fee_cents: 250, service_fee_cents: 200 },
  }
  const lines = [
    work,
    { ...work, id: 'work:2', confirmation_status: 'needs_review', processing: { work_order_no: 'WO-2' } },
    service,
    { ...service, id: 'fee:2', service_fee: undefined, detail: { order_id: 4, order_no: 'SO-4' } },
    { ...service, id: 'fee:3', service_fee: { ...service.service_fee, per_package_fee_cents: 0, calculated_service_fee_cents: 100, service_fee_cents: 100 } },
  ]
  const app = createApp(component, { mode: 'unbilled', lines, chargeTypeLabel: type => type === 'processing_work' ? '代加工' : '代发服务费' })
  try {
    app.mount(document.querySelector('#app'))
    const table = document.querySelector('.billing-table')
    const [first, review, fee, legacy, fixed] = table.tBodies
    assert.match(first.textContent, /研磨 · 研磨费.*PJ-1.*WO-1.*39\.00.*—.*—.*待出账/)
    assert.match(fee.textContent, /代发服务费.*现做现发 · 3 份/)
    assert.doesNotMatch(first.textContent, /预计|0.00/)
    assert.match(review.textContent, /—.*—.*—.*待核价/)
    assert.doesNotMatch(review.textContent, /39.00|0.00/)
    for (const row of table.tBodies) row.querySelector('button[aria-expanded]').click()
    await nextTick()
    assert.equal(first.rows[1].cells[0].colSpan, [...table.tHead.rows[0].cells].reduce((n, cell) => n + cell.colSpan, 0))
    for (const part of ['WO-1', 'PJ-1-B1', '拼配咖啡', '研磨', 'V4', '实际产出', '12.5 kg', '3.12']) {
      assert.ok(first.rows[1].textContent.includes(part), part)
    }
    assert.doesNotMatch(first.rows[1].textContent, /收货地址|发货时间/)
    assert.match(review.rows[1].textContent, /WO-2/)
    assert.doesNotMatch(review.rows[1].textContent, /0.00|39.00/)
    assert.match(fee.rows[1].textContent, /现做现发.*3.*固定.*1.00.*3 份.*0.50.*2.50.*调整.*2.00/)
    assert.doesNotMatch(fee.rows[1].textContent, /3 包裹|收货地址/)
    assert.match(fee.rows[1].textContent, /原单计价.*调整后.*2.00.*当前应收.*1.40/)
    assert.match(legacy.rows[1].textContent, /未记录计费依据/)
    assert.doesNotMatch(legacy.rows[1].textContent, /固定|0.50|现做现发/)
    assert.match(fixed.textContent, /每单固定费.*1.00/)
    assert.doesNotMatch(fixed.textContent, /3 份|商品数量/)
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

const quotedFee = {
  mode: 'on_demand', settings_revision: 4, defaults_revision: 9, pricing_source: 'current', package_qty: 3,
  fixed_fee_cents: 300, per_package_fee_cents: 0, calculated_service_fee_cents: 300, service_fee_cents: 300,
}
const serviceCharge = {
  id: 'fee:71', charge_type: 'direct_ship_service', source_type: 'customer_fee_item', source_id: 71,
  source_no: 'SO-71', confirmation_status: 'confirmed', receivable_cents: 300, due_cents: 300, service_fee: quotedFee,
}

test('未出账代发服务费区分现行设置、人工调整和缺少配置的原单计价', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const lines = [
    serviceCharge,
    { ...serviceCharge, id: 'fee:72', receivable_cents: 140, service_fee: {
      ...quotedFee, pricing_source: 'manual', defaults_revision: 0, service_fee_cents: 200,
    } },
    { ...serviceCharge, id: 'fee:73', service_fee: { ...quotedFee, pricing_source: 'historical', defaults_revision: 0 } },
    { ...serviceCharge, id: 'fee:74', service_fee: { ...quotedFee, pricing_source: 'historical', defaults_revision: 0, settings_revision: 0 } },
  ]
  const app = createApp(component, { mode: 'unbilled', lines, chargeTypeLabel: () => '代发服务费' })
  app.mount('#app')
  t.after(() => app.unmount())
  const [current, manual, historical, protectedFee] = document.querySelectorAll('.billing-table tbody')
  assert.match(current.textContent, /现做现发 · 每单固定费/)
  assert.match(manual.textContent, /现做现发 · 人工调整/)
  assert.match(historical.textContent, /待核对/)
  for (const row of [current, manual, historical, protectedFee]) row.querySelector('button[aria-expanded]').click()
  await nextTick()
  assert.match(current.rows[1].textContent, /现行履约设置 V4.*共享默认 V9.*每单固定费 ¥3.00.*确认出账/)
  assert.doesNotMatch(current.textContent, /原单计价|商品数量|人工调整/)
  assert.match(manual.rows[1].textContent, /人工调整.*调整后 ¥2.00.*当前应收 ¥1.40/)
  assert.doesNotMatch(manual.textContent, /现行履约设置|原履约设置|共享默认/)
  assert.match(historical.rows[1].textContent, /原单计价.*请核对/)
  assert.match(protectedFee.rows[1].textContent, /记录金额 ¥3.00.*请核对/)
  assert.doesNotMatch(protectedFee.textContent, /每单固定费|原单计价|共享默认/)
})

for (const mode of ['preview', 'issued']) test(mode + ' 代发服务费只看本次明细的费率，保留旧账单缺少计价明细的兼容', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const lines = [
    { ...serviceCharge, service_fee: { ...quotedFee, settings_revision: 8 }, detail: { service_fee: quotedFee }, amount_cents: 300 },
    { ...serviceCharge, id: 'fee:72', amount_cents: 300, detail: {} },
  ]
  const app = createApp(component, { mode, lines, chargeTypeLabel: () => '代发服务费' })
  app.mount('#app')
  t.after(() => app.unmount())
  const [current, old] = document.querySelectorAll('.billing-table tbody')
  if (mode === 'issued') {
    for (const row of [current, old]) row.querySelector('button[aria-expanded]').click()
    await nextTick()
  }
  assert.match(current.rows[1].textContent, mode === 'preview' ? /现行履约设置 V4.*每单固定费 ¥3.00/ : /出账时履约设置 V4.*每单固定费 ¥3.00/)
  assert.match(current.rows[1].textContent, /共享默认 V9/)
  assert.doesNotMatch(current.textContent, /V8/)
  assert.doesNotMatch(old.textContent, /履约设置|每单固定费/)
  if (mode === 'issued') assert.doesNotMatch(current.textContent, /现行履约设置|请核对|确认出账/)
})

for (const path of ['客户设置', '共享默认', '出账时设置已变更', '导出时预览已过期']) test('调为免费后清除已选服务费和过期预览并刷新未出账列表 ' + path, async t => {
  const shared = path === '共享默认'
  const modes = sampleModes.map(mode => ({ ...mode, inherited_fields: inheritedRules }))
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  let saved = false
  t.mock.method(globalThis, 'fetch', async (url, options = {}) => {
    if (url.includes('/overview')) return response({ customer_id: 8, customer_name: '客户', capabilities: ['settlement', 'direct_ship'] })
    if (url.includes('/billing/unbilled')) return response({ rows: saved ? [] : [serviceCharge], total: saved ? 0 : 1 })
    if (url.includes('/billing/summary')) return response({ unbilled_cents: saved ? 0 : 300 })
    if (url.endsWith('/settlements/preview')) return response({ preview_version: 'p1', lines: [serviceCharge], total_amount_cents: 300 })
    if (url.endsWith('/settlements/preview.xlsx')) {
      saved = true
      return { ...response({ error: 'billing preview changed; review again' }), status: 409, ok: false }
    }
    if (url.endsWith('/settlements/issue')) {
      saved = true
      return { ...response({ error: 'billing source changed or unavailable' }), status: 409, ok: false }
    }
    if (url.endsWith('/settings') || url.endsWith('/fulfillment-defaults')) {
      if (options.method === 'PUT') saved = JSON.parse(options.body).modes[1].fixed_fee_cents === 0
      return response({ revision: 2, modes, shipping_templates: templates })
    }
    if (url.includes('/shipping-templates')) return response({ templates })
    return response({ rows: [] })
  })
  const app = createApp(component, { viewParams: {}, customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  button('费用').click()
  await flush()
  document.querySelector('input[aria-label="选择SO-71"]').click()
  await flush()
  button('出账（1）').click()
  await flush()
  if (path === '出账时设置已变更') {
    button('确认出账').click()
  } else if (path === '导出时预览已过期') {
    button('导出预览 Excel').click()
  } else {
    assert.match(document.querySelector('.configuration-caption').textContent, /使用默认配置/)
    button('客户设置').click()
    await flush()
    if (shared) { button('共享默认配置').click(); await flush() }
    assert.ok(document.querySelector('.billing-preview'), '打开设置尚未改费，保留预览')
    const input = [...document.querySelectorAll('label')].filter(el => el.textContent.includes('每单固定服务费'))[1].querySelector('input')
    input.value = '0'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    button(shared ? '保存共享默认配置' : '保存履约设置').click()
  }
  await flush()
  assert.ok(saved)
  assert.equal(document.querySelector('.billing-preview'), null)
  assert.ok(button('出账').disabled)
  assert.match(document.querySelector('.unbilled-table').textContent, /没有符合条件的未出账费用/)
})

test('运费清单和历史账单显示运单号而非内部来源编号', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue');const original=globalThis.fetch
 const freight={id:15,charge_type:'shipping',source_type:'customer_fee_item',source_id:17,source_no:'SF1224903286779',description:'运费',occurred_at:'2026-10-10',receivable_cents:1810,amount_cents:1810,due_cents:1810,confirmation_status:'confirmed',detail:{order_id:190,order_no:'SO-20260922-000190',receiver_address:'云南省昆明市测试路1号',receiver_address_source:'出账时订单收货地址',shipments:[{tracking_no:'SF1224903286779',shipped_at:'2026-10-22 18:42',settlement_weight_kg:'1.25'}]}}
 const missing={...freight,id:16,source_id:18,source_no:'SF-NO-WEIGHT',detail:{order_id:191,order_no:'SO-191',information_source:'原单当前信息',shipments:[{tracking_no:'SF-NO-WEIGHT'}]}}
 const bill={batch_id:9,customer_id:8,settlement_no:'CB-9',customer_name:'测试客户',period_from:'2026-10-01',period_to:'2026-10-31',issued_at:'2026-11-01',status:'confirmed',total_amount_cents:1810,current_due_amount_cents:1810,lines:[{...freight,occurred_at:'2026-10-21'},missing]}
 globalThis.fetch=async url=>{const path=String(url);if(path.includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement'],operations:{},assets:[]});if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});if(path.split('?')[0].endsWith('/billing/bills/9'))return response(bill);if(path.includes('/billing/bills'))return response({rows:[bill],total:1});if(path.includes('/billing/unbilled'))return response({rows:[freight],total:1});return response({rows:[],summary:{orders:0},modes:[]})}
 const app=createApp(component,{customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush()
  const table=document.querySelector('.billing-workspace .billing-table');assert.match(table.textContent,/单号/);assert.doesNotMatch(table.textContent,/来源单号/);assert.match(table.textContent,/SF1224903286779/);assert.doesNotMatch(table.textContent,/云南省昆明市测试路1号/)
  table.querySelector('button[aria-expanded="false"]').click();await flush()
  assert.match(table.textContent,/云南省昆明市测试路1号/);assert.match(table.textContent,/寄件重量：1\.25 kg/)
  button('已出账').click();await flush();button('费用明细').click();await flush()
  const drawer=document.querySelector('.billing-bill-drawer')
  const orderNumbers = () => [...drawer.querySelectorAll('.line-summary .source')].map(cell => cell.textContent)
  assert.deepEqual(orderNumbers(), ['SF-NO-WEIGHT', 'SF1224903286779'])
  assert.equal(button('正序').getAttribute('aria-pressed'), 'true')
  button('倒序').click();await flush()
  assert.deepEqual(orderNumbers(), ['SF1224903286779', 'SF-NO-WEIGHT'])
  assert.equal(button('倒序').getAttribute('aria-pressed'), 'true')
  assert.doesNotMatch(drawer.textContent,/云南省昆明市测试路1号/)
  drawer.querySelectorAll('button[aria-expanded="false"]').forEach(el=>el.click());await flush()
  const first=drawer.querySelector('tbody tr');assert.match(drawer.textContent,/单号/);assert.match(first.textContent,/SF1224903286779/);assert.doesNotMatch(first.textContent,/SO-20260922-000190/);assert.match(drawer.textContent,/云南省昆明市测试路1号/);assert.doesNotMatch(drawer.textContent,/订单收货地址/);assert.match(drawer.textContent,/寄件重量：1\.25 kg/)
  assert.doesNotMatch(table.textContent,/订单收货地址/)
  const rows = drawer.querySelectorAll('tbody tr')
  assert.equal(rows.length, 4)
  assert.match(rows[1].textContent, /订单：SO-20260922-000190/)
  assert.match(rows[1].textContent, /收货地址：云南省昆明市测试路1号/)
  assert.match(rows[1].textContent, /发货时间：2026-10-22 18:42/)
  assert.match(rows[3].textContent, /发货时间：未记录/)
  assert.match(rows[3].textContent, /原单当前信息/)
  assert.doesNotMatch(rows[1].textContent, /原单当前信息/)
  assert.match(rows[3].textContent,/收货地址：未记录/);assert.match(drawer.textContent,/寄件重量：未记录/)
  assert.equal(drawer.querySelector('th').textContent, '订单日期')
  assert.equal(first.querySelector('td').textContent, '2026-10-21')
  assert.match(drawer.textContent, /历史账单.*出账时记录的日期/)
  assert.match(drawer.textContent, /费用发生日/)
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})
test('已出账每笔一行，展开保留代发货物、多票对应、留厂地址、商品金额、冲减与独立费用', async () => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const lines = [
    {
      id: 1, charge_type: 'direct_ship_service', source_type: 'customer_fee_item', source_no: 'SO-1',
      receivable_cents: 12000, amount_cents: 10000, issued_received_cents: 2000, received_cents: 3000, due_cents: 5000,
      adjustment_cents: 2000, cash_received_cents: 4000, settled_out_cents: 1000,
      detail: { order_no: 'SO-1', order_id: 1, receiver_address: '收件地址',
        cargo_source: '原单当前信息', cargo: [{ name: '曜石', spec: '454g', quantity: '2', unit: '袋', unit_price: '999.99' }],
        shipments: [
        { shipped_at: '2026-12-09 13:22', tracking_no: 'SF101', settlement_weight_kg: '1.25' },
        { shipped_at: '2026-12-11 18:10', tracking_no: 'SF202', settlement_weight_kg: '2.55' },
      ] },
    },
    {
      id: 2, charge_type: 'order_goods', source_type: 'order', source_no: 'SO-2',
      detail: { order_no: 'SO-2', order_id: 2, delivery_mode: 'customer_stock', receiver_address: '留厂库存',
        receiver_address_source: '出账时订单收货地址', discount_cents: 1200, other_fee_cents: 700, other_fee_note: '礼盒',
        items: [{ item_name: '山茶', spec: '227g', qty: '3', unit: '袋', unit_price: '50.00', line_total: '150.00' }] },
    },
    { id: 3, charge_type: 'other', source_type: 'customer_fee_item', source_no: 'OTHER-3' },
  ]
  const app = createApp(component, { lines, mode: 'issued', chargeTypeLabel: type => type })
  try {
    app.mount(document.querySelector('#app'))
    const table = document.querySelector('.issued-table')
    assert.deepEqual([...table.querySelectorAll('th')].map(th => th.textContent), ['订单日期','费用类型','单号','出账金额','出账后已收','当前未收','明细'])
    assert.equal(table.querySelectorAll('tbody tr').length, 3)
    assert.doesNotMatch(table.textContent, /SF101|山茶|曜石/)
    for (const toggle of table.querySelectorAll('button[aria-expanded="false"]')) toggle.click()
    await flush()
    const rows = [...table.querySelectorAll('tbody tr')]
    assert.equal(rows.length, 6)
    assert.match(rows[0].textContent, /100.00.*30.00.*50.00/)
    assert.match(rows[1].textContent, /应收 ¥120.00.*出账前已收 ¥20.00/)
    assert.match(rows[1].textContent, /订单货物.*原单当前信息.*曜石.*454g.*2袋/)
    assert.doesNotMatch(rows[1].textContent, /999.99|订单优惠|单价：|金额：/)
    assert.equal(rows[1].cells[0].colSpan, rows[0].cells.length)
    assert.match(rows[1].textContent, /费用冲减 ¥20.00.*原收款 ¥40.00.*资金已处置 ¥10.00/)
    assert.match(rows[1].textContent, /发货时间：2026-12-09 13:22.*SF101.*1.25 kg.*发货时间：2026-12-11 18:10.*SF202.*2.55 kg/)
    assert.match(rows[2].textContent, /购货留厂/)
    assert.match(rows[3].textContent, /收货地址：留厂库存/)
    assert.doesNotMatch(rows[3].textContent, /订单收货地址|收件地址|SF101/)
    assert.match(rows[3].textContent, /山茶.*227g.*3袋.*50.00.*150.00/)
    assert.match(rows[3].textContent, /订单优惠：¥12.00/)
    assert.match(rows[3].textContent, /其他费用.*¥7.00.*礼盒/)
    assert.match(rows[4].textContent, /OTHER-3/)
    assert.doesNotMatch(rows[5].textContent, /留厂库存|SO-2|SF101|曜石|发货时间|订单货物/)
    rows[0].querySelector('button[aria-expanded="true"]').click()
    await flush()
    assert.doesNotMatch(table.textContent, /曜石/)
    assert.match(table.textContent, /山茶/)
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('留厂订单主状态为生产进度，详情无收件与发货区域，库存代发仍可见', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch
 const retained={id:115,order_no:'SO-RETAINED-2',delivery_mode:'customer_stock',delivery_warehouse_code:'virtual_abc',delivery_status:'pending_receipt',process_status:'待生产',ship_status:'待发货',portal_service_code:'product_order',fulfillment_progress:{label:'生产完成 · 已入库',can_ship:false}}
 const dispatch={id:117,order_no:'SO-DISPATCH',delivery_mode:'ship',fulfillment_mode:'stock',ship_status:'待发货',receiver_name:'测试收件人',receiver_address:'测试地址'}
 globalThis.fetch=async url=>{const path=String(url);if(path.endsWith('/settings'))return response({modes:[{mode:'stock',enabled:true,warehouse_code:'virtual_abc',warehouse_name:'喜沁仓库',warehouse_is_virtual:true}]});if(path.includes('/overview'))return response({customer_id:8,capabilities:[],operations:{},assets:[]});if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});if(path.includes('/detail'))return response({edit_data:{...retained,items:[]}});return response({rows:[retained,dispatch],summary:{orders:2}})}
 const app=createApp(component,{customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('订单').click();await flush()
  const rows=document.querySelectorAll('.fulfillment-orders-table tbody tr')
  assert.match(rows[0].textContent,/生产完成 · 已入库/);assert.match(rows[0].textContent,/留厂库存.*无需发货/)
  assert.doesNotMatch(rows[0].textContent,/待发货|待补收件|出库单/)
  assert.match(rows[1].textContent,/待发货/);assert.match(rows[1].textContent,/测试收件人/)
  rows[0].querySelector('.actions-inline button').click();await flush()
  const drawer=document.querySelector('.order-detail-drawer')
  assert.doesNotMatch(drawer.textContent,/收件与快递|收件人：|发货：/)
  assert.match(drawer.textContent,/生产完成 · 已入库/)
  assert.match(drawer.textContent,/购货留厂 · 喜沁仓库（虚拟仓 · virtual_abc）/)
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})
test('operations opens on todos, keeps five historical modules and gates only new actions',async()=>{
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch;const calls=[]
 globalThis.fetch=async url=>{calls.push(String(url));if(String(url).includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:[],operations:{pending_shipment:131},assets:[]});if(String(url).includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});return response({rows:[],summary:{orders:131},modes:[]})}
 const app=createApp(component,{viewParams:{},customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();
  const tabs=[...document.querySelectorAll('[role="tab"]')];assert.deepEqual(tabs.map(t=>t.textContent.trim()),['概览','库存','订单','代发','费用'])
  assert.equal(tabs[0].getAttribute('aria-selected'),'true');assert.equal(document.querySelector('.fulfillment-orders-table'),null)
  assert.match(document.body.textContent,/131/);assert.equal(document.querySelector('input[type="file"]'),null)
  button('库存').click();await flush();assert.match(document.body.textContent,/实物可用/);assert.equal(button('调整库存'),undefined);assert.equal(button('客户来料入库'),undefined)
  button('订单').click();await flush();assert.ok(document.querySelector('.fulfillment-orders-table'))
  button('概览').click();await flush();document.querySelector('[data-todo="pending_shipment"]').click();await flush();assert.ok(calls.some(u=>u.includes('fulfillment_queue=pending_shipment')))
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('费用页默认打开未出账流水，提供日期快捷方式且不渲染代发表单', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch
 globalThis.fetch=async url=>{const path=String(url);if(path.includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement','direct_ship'],operations:{},assets:[]});if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});if(path.includes('/settings'))return response({modes:[]});if(path.includes('/options'))return response({});return response({imports:[],rows:[],summary:{orders:0}})}
 const app=createApp(component,{viewParams:{},customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush()
  assert.ok(document.querySelector('.billing-workspace'))
  assert.ok(button('未出账'))
  assert.ok(button('已出账'))
  assert.equal(document.querySelector('.direct-ship-panel'),null)
  for(const label of ['全部日期','上月','当月','自定义']) assert.ok(button(label),`missing date option ${label}`)
  assert.equal(document.querySelector('.settlement-row'),null)
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

for (const customerAccountActor of [false, true]) test(`${customerAccountActor ? '客户门户' : '履约运营台'}按订单日期筛选未出账费用，已出账列表保留出账日期`, async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const requests = []
  const root = customerAccountActor ? '/api/customer-processing/portal/fulfillment/billing' : '/api/customer-fulfillment/8/billing'
  t.mock.method(globalThis, 'fetch', async input => {
    const url = new URL(input, window.location.origin)
    requests.push(url)
    if (url.pathname.endsWith('/overview')) return response({ customer_id: 8, customer_name: '测试客户', capabilities: ['settlement'], operations: {}, assets: [] })
    if (url.pathname.endsWith('/customers')) return response({ customers: [{ id: 8, name: '测试客户' }] })
    if (url.pathname === root + '/unbilled') return response({ rows: [
      { id: 41, source_type: 'customer_fee_item', charge_type: 'shipping', occurred_at: '2026-11-04', detail: { order_id: 91, shipments: [{ shipped_at: '2026-12-30' }] } },
      { id: 42, source_type: 'customer_fee_item', charge_type: 'other', occurred_at: '2026-11-15' },
    ], total: 2 })
    if (url.pathname === root + '/bills') return response({ rows: [{ batch_id: 9, settlement_no: 'CB-9', issued_at: '2026-12-19' }], total: 1 })
    return response({ rows: [], modes: [] })
  })
  const actor = customerAccountActor ? { account_type: 'channel_customer', permissions: ['customer_processing.read'] } : { basic_auth_admin: true }
  const app = createApp(component, { customerContextId: 8, customerAccountActor, actor })
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('费用').click()
    await flush()
    const workspace = document.querySelector('.billing-workspace')
    assert.equal(workspace.querySelector('th:not(:has(input))').textContent, '订单日期')
    assert.ok(workspace.querySelector('[role="group"][aria-label="订单日期"]'))
    assert.match(workspace.textContent, /无关联订单.*费用发生日/)
    button('自定义').click()
    await flush()
    const [start, end] = workspace.querySelectorAll('input[type=date]')
    start.value = '2026-11-01'
    end.value = '2026-11-30'
    for (const field of [start, end]) field.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    const query = requests.findLast(url => url.pathname === root + '/unbilled').searchParams
    assert.equal(query.get('group_orders'), '1')
    if (customerAccountActor) {
      button('全部展开').click()
      await nextTick()
      assert.equal(workspace.querySelector('input[type=checkbox]'), null)
      assert.equal(button('预览所选账单'), undefined)
    }
    assert.equal(query.get('date_from'), '2026-11-01')
    assert.equal(query.get('date_to'), '2026-11-30')
    assert.deepEqual([...workspace.querySelectorAll('tbody .line-summary')].map(row => row.querySelector('td:not(:has(input))').textContent), ['2026-11-04', '2026-11-15'])
    button('已出账').click()
    await flush()
    if (customerAccountActor) {
      assert.equal(workspace.querySelector('.issued-list input[type=checkbox]'), null)
      assert.equal(workspace.querySelector('option[value=merged]'), null)
      assert.equal(button('合并账单'), undefined)
    }
    const issued = requests.findLast(url => url.pathname === root + '/bills').searchParams
    assert.ok(!issued.has('date_from') && !issued.has('date_to'))
    assert.equal(issued.get('order_date_sort'), 'desc')
    const listSort = workspace.querySelector('select[aria-label="最新订单日期排序"]')
    assert.equal(listSort.value, 'desc')
    listSort.value = 'asc'
    listSort.dispatchEvent(new Event('change', { bubbles:true }))
    await flush()
    const sorted = requests.findLast(url => url.pathname === root + '/bills').searchParams
    assert.equal(sorted.get('order_date_sort'), 'asc')
    assert.equal(sorted.get('page'), '1')
    assert.equal(workspace.querySelector('th:nth-child(2)').textContent, '出账日期')
    assert.equal(workspace.querySelector('td:nth-child(2)').textContent, '2026-12-19')
    const billCells = [...workspace.querySelectorAll('.issued-list tbody tr:first-child td')]
    assert.deepEqual(billCells.map(cell => cell.dataset.label), ['账单号', '出账日期', '费用期间', '出账金额', '已收', '未收', '状态', '操作'])
    assert.equal(billCells.at(-1).querySelector('button').textContent, '费用明细')
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('费用页按选择来源预览出账并生成已出账账单', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch;let previewRequest=null;let issueRequest=null
 const today=new Intl.DateTimeFormat('en-CA',{timeZone:'Asia/Shanghai',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())
 const orderCharge={id:'order_goods:order:61',charge_type:'order_goods',source_type:'order',source_id:61,source_no:'SO-FEE-61',occurred_at:today,description:'订单款项',receivable_cents:10000,received_cents:7500,due_cents:2500,confirmation_status:'confirmed',settlement_status:'unsettled',detail:{order_id:61,order_no:'SO-FEE-61',receiver_address:'订单当前地址',receiver_address_source:'订单当前收货地址'}}
 const issuedBill={batch_id:9,customer_id:8,settlement_no:'CB-9',customer_name:'测试客户',period_from:today,period_to:today,fee_items:1,total_amount_cents:2500,current_received_cents:0,current_due_amount_cents:2500,lines:[{...orderCharge,amount_cents:2500,issued_received_cents:7500}]}
 globalThis.fetch=async (url,options={})=>{const path=String(url);if(path.includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement','direct_ship'],operations:{},assets:[],fees:[]});if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});if(path.includes('/settings/sales-order/seals'))return response({rows:[]});if(path.includes('/settings'))return response({modes:[]});if(path.includes('/billing/summary'))return response({total_unpaid_cents:2500,unbilled_cents:2500,issued_cents:0});if(path.includes('/billing/unbilled'))return response({rows:[orderCharge],total:1,page:1,limit:25});if(path.endsWith('/settlements/preview')){previewRequest=JSON.parse(options.body);return response({preview_version:'version-1',customer_id:8,customer_name:'测试客户',period_from:today,period_to:today,fee_items:1,total_amount_cents:2500,lines:[{...orderCharge,amount_cents:2500,issued_received_cents:7500}]})}if(path.endsWith('/settlements/issue')){issueRequest=JSON.parse(options.body);return response(issuedBill)}if(path.split('?')[0].endsWith('/billing/bills/9/pdf-settings'))return response({customer_id:8,settlement_id:9,seal_asset_id:0,placements:[]});if(path.split('?')[0].endsWith('/billing/bills/9'))return response(issuedBill);if(path.includes('/billing/bills'))return response({rows:[issuedBill],total:1,page:1,limit:25});return response({imports:[],rows:[],summary:{orders:0}})}
 const app=createApp(component,{viewParams:{},customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush()
  const sourceCheckbox=document.querySelector('input[aria-label="选择SO-FEE-61"]');assert.ok(sourceCheckbox);sourceCheckbox.checked=true;sourceCheckbox.dispatchEvent(new Event('change',{bubbles:true}));await flush()
  button('出账（1）').click();await flush()
  assert.equal(document.querySelector('.billing-preview th').textContent, '订单日期')
  assert.equal(document.querySelector('.billing-preview tbody td').textContent, today)
  assert.match(document.querySelector('.billing-preview').textContent,/SO-FEE-61/)
  assert.match(document.querySelector('.billing-preview').textContent,/订单当前地址/)
  const previewRows = document.querySelectorAll('.billing-preview tbody tr')
  assert.match(previewRows[0].textContent, /SO-FEE-61.*1 项/)
  assert.match(previewRows[1].textContent, /订单款项.*100.00.*75.00.*25.00/)
  assert.match(previewRows[2].textContent, /收货地址：订单当前地址/)
  assert.doesNotMatch(document.querySelector('.billing-preview').textContent, /订单当前收货地址/)
  assert.match(document.querySelector('.billing-preview').textContent,/100\.00/)
  assert.match(document.querySelector('.billing-preview').textContent,/75\.00/)
  assert.match(document.querySelector('.billing-preview').textContent,/25\.00/)
  assert.deepEqual(previewRequest.sources,[{charge_type:'order_goods',source_type:'order',source_id:61}])
  button('确认出账').click();await flush()
  assert.equal(issueRequest.preview_version,'version-1')
  assert.ok(issueRequest.idempotency_key)
  assert.match(document.body.textContent,/已出账 CB-9，1 笔，合计 ¥25\.00/)
  assert.ok(document.querySelector('.billing-bill-drawer'))
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('customer uses the same five modules, bound identity and no internal management controls', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch, calls=[]
 globalThis.fetch=async (url, options={})=>{ const path=String(url);calls.push(path)
  if(path.includes('/fulfillment/overview'))return response({customer_id:149,customer_name:'客户甲',capabilities:['direct_ship','product_order','settlement'],operations:{},assets:[],fees:[]})
  if(path.includes('/direct-ship/settings'))return response({modes:[{mode:'stock',enabled:true,warehouse_code:'C149'}]})
  if(path.includes('/billing/summary'))return response({total_unpaid_cents:100,unbilled_cents:100,issued_cents:0})
  if(path.includes('/billing/unbilled'))return response({rows:[{id:'order-1',source_type:'order',source_id:1,source_no:'SO-1',due_cents:100}],total:1,page:1})
  return response({rows:[],summary:{orders:0}})
 }
 const app=createApp(component,{viewParams:{customer_id:999},customerContextId:999,customerAccountActor:true,actor:{account_type:'channel_customer',permissions:['customer_processing.read','customer_processing.submit']}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush()
  assert.match(document.body.textContent,/客户甲/)
  for(const label of ['概览','库存','订单','代发','费用']) assert.ok(button(label),label)
  assert.equal(button('客户设置'),undefined)
  button('库存').click();await flush();assert.equal(button('调整库存'),undefined);assert.equal(button('客户来料入库'),undefined)
  button('费用').click();await flush();assert.equal(button('出账'),undefined);assert.equal(document.querySelector('input[aria-label="选择SO-1"]'),null)
  button('代发').click();await flush();assert.ok(button('库存代发'));assert.ok(calls.some(x=>x.includes('customer_id=149')));assert.ok(!calls.some(x=>x.includes('/api/customer-fulfillment/')))
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('customer can select their orders and open a combined sales order in the shared workspace', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue');const original=globalThis.fetch
 const rows=[{id:1,order_no:'SO-ONE',order_date:'2026-10-28'},{id:2,order_no:'SO-TWO',order_date:'2026-10-28'}]
 globalThis.fetch=async url=>{const path=String(url);if(path.includes('/fulfillment/overview'))return response({customer_id:149,customer_name:'客户甲',capabilities:['product_order'],operations:{},assets:[]});if(path.includes('/api/orders?'))return response({rows,summary:{orders:2},page:1,limit:10});return response({rows:[],modes:[]})}
 const app=createApp(component,{viewParams:{},customerAccountActor:true,actor:{account_type:'channel_customer',permissions:['customer_processing.read','customer_processing.submit']}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('订单').click();await flush()
  for(const id of ['SO-ONE','SO-TWO']) {const checkbox=document.querySelector(`input[aria-label="选择订单 ${id}"]`);assert.ok(checkbox);checkbox.checked=true;checkbox.dispatchEvent(new Event('change',{bubbles:true}))};await flush()
  assert.ok(button('合并销售单（2）'));button('合并销售单（2）').click();await flush();assert.ok(document.querySelector('.sales-order-drawer'))
 }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('账单收款与撤销展示确认金额并刷新履约数据', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch, oldConfirm=window.confirm, calls=[];let failPayment=false
 let bill={batch_id:9,customer_id:8,settlement_no:'CB-9',customer_name:'测试客户',period_from:'2026-10-01',period_to:'2026-10-29',status:'confirmed',total_amount_cents:2500,current_received_cents:0,current_due_amount_cents:2500,payment_reversible:false,payment_revision:0,lines:[]}
 window.confirm=()=>true
 globalThis.fetch=async (url,options={})=>{const path=String(url);calls.push([path,options])
  if(path.endsWith('/billing/bills/9/payment')){if(failPayment)throw new Error('连接中断');const request=JSON.parse(options.body);bill=request.action==='pay'?{...bill,status:'paid',current_received_cents:2500,current_due_amount_cents:0,payment_reversible:true,payment_revision:1}:{...bill,status:'confirmed',current_received_cents:0,current_due_amount_cents:2500,payment_reversible:false,payment_revision:2};return response(bill)}
  if(path.includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement'],operations:{},assets:[]})
  if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]})
  if(path.includes('/settings'))return response({modes:[]})
  if(path.split('?')[0].endsWith('/billing/bills/9'))return response(bill)
  if(path.includes('/billing/bills'))return response({rows:[bill],total:1,page:1})
  if(path.includes('/billing/summary'))return response({total_unpaid_cents:bill.current_due_amount_cents,unbilled_cents:0,issued_cents:bill.current_due_amount_cents})
  return response({rows:[],summary:{orders:0}})
 }
 const app=createApp(component,{viewParams:{},customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try {app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush();button('已出账').click();await flush()
  assert.ok(button('标记已收清'));button('费用明细').click();await flush()
  const drawer=document.querySelector('.billing-bill-drawer');assert.ok(drawer)
  const before=calls.filter(([path])=>path.includes('/overview')).length
  ;[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='标记已收清').click();await flush()
  const select=document.querySelector('.bill-payment-dialog select');assert.ok(select);select.value='微信支付';select.dispatchEvent(new Event('change',{bubbles:true}));await flush()
  const date=document.querySelector('.bill-payment-dialog input[type="date"]');date.value='2026-11-10';date.dispatchEvent(new Event('input',{bubbles:true}));await flush()
  document.querySelector('.bill-payment-dialog').dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));await flush()
  const payRequest=JSON.parse(calls.find(([path])=>path.endsWith('/payment'))[1].body)
  assert.equal(payRequest.receipt_date,'2026-11-10')
  assert.equal(payRequest.action,'pay');assert.equal(payRequest.expected_due_amount_cents,2500);assert.equal(payRequest.expected_payment_revision,0);assert.equal(payRequest.payment_method,'微信支付');assert.ok(payRequest.idempotency_key)
  assert.match(drawer.textContent,/账单 CB-9 已标记收清/);assert.match(drawer.textContent,/未收 ¥0\.00/)
  assert.ok(calls.filter(([path])=>path.includes('/overview')).length>before)
  ;[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='撤销收款').click();await flush()
  const paymentCalls=calls.filter(([path])=>path.endsWith('/payment'))
  const reverseRequest=JSON.parse(paymentCalls[1][1].body)
  assert.equal(reverseRequest.action,'reverse');assert.equal(reverseRequest.expected_due_amount_cents,0);assert.equal(reverseRequest.expected_payment_revision,1);assert.ok(reverseRequest.idempotency_key);assert.notEqual(reverseRequest.idempotency_key,payRequest.idempotency_key)
  assert.match(drawer.textContent,/账单 CB-9 的收款已撤销/);assert.match(drawer.textContent,/未收 ¥25\.00/)
  failPayment=true
  ;[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='标记已收清').click();await flush()
  const selectAgain=document.querySelector('.bill-payment-dialog select');selectAgain.value='微信支付';selectAgain.dispatchEvent(new Event('change',{bubbles:true}));await flush()
  const dateAgain=document.querySelector('.bill-payment-dialog input[type="date"]');dateAgain.value='2026-11-10';dateAgain.dispatchEvent(new Event('input',{bubbles:true}));await flush()
  document.querySelector('.bill-payment-dialog').dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));await flush()
  assert.match(drawer.textContent,/未能确认收款操作/)
  assert.equal([...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='标记已收清').disabled,true)
  ;[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='关闭').click();await flush()
  failPayment=false;[...document.querySelectorAll('.workspace-header button')].find(b=>b.textContent.trim()==='刷新').click();await flush()
  assert.equal(button('标记已收清').disabled,false)
 }finally{app.unmount();window.confirm=oldConfirm;globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('逐笔收款未确认时保留原请求并按账号隔离', async () => {
 const {component}=await loadComponent('../components/OrderReceipts.vue')
 const oldFetch=globalThis.fetch, oldStorage=globalThis.localStorage
 globalThis.localStorage=window.localStorage;window.localStorage.clear()
 let failures=0
 globalThis.fetch=async (url,opts={})=>{
  const path=String(url)
  if(path.endsWith('/status-batch/preview'))return response({orders:[{order_id:44,edit_revision:'rev1',total_cents:5000,paid_cents:0,due_cents:5000}]})
  if(path.endsWith('/orders/44/receipts') && opts.method==='POST'){failures++;return failures===1 ? {ok:false,status:500,json:async()=>({error:'连接中断'})}:{ok:false,status:400,json:async()=>({error:'无效',not_committed:true})}}
  return response({receipts:[]})
 }
 const makeApp=identity=>{const app=createApp(component,{orderId:44,actorIdentity:identity,canWrite:true});app.config.warnHandler=()=>{};app.mount(document.querySelector('#app'));return app}
 let app=makeApp('employee-11')
 try {
  const details=document.querySelector('details');details.open=true;details.dispatchEvent(new Event('toggle'));await flush()
  const inputs=details.querySelectorAll('input');inputs[0].value='20.00';inputs[0].dispatchEvent(new Event('input',{bubbles:true}));inputs[1].value='2026-11-10';inputs[1].dispatchEvent(new Event('input',{bubbles:true}))
  const select=details.querySelector('select');select.value='微信支付';select.dispatchEvent(new Event('change',{bubbles:true}));await flush()
  button('登记收款').click();await flush();assert.ok(button('重试原次登记'));assert.ok(window.localStorage.getItem('kferp.order-receipt.pending.employee-11.order-44'))
  button('重试原次登记').click();await flush();assert.ok(button('重试原次登记'));assert.ok(window.localStorage.getItem('kferp.order-receipt.pending.employee-11.order-44'))
  app.unmount();document.body.innerHTML='<div id="app"></div>';app=makeApp('employee-12');const other=document.querySelector('details');other.open=true;other.dispatchEvent(new Event('toggle'));await flush();assert.equal(button('重试原次登记'),undefined)
 }finally{app.unmount();globalThis.fetch=oldFetch;globalThis.localStorage=oldStorage;window.localStorage.clear();document.body.innerHTML='<div id="app"></div>'}
})

test('账单部分收款明确分配明细并可撤销最近一笔', async () => {
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const original=globalThis.fetch, oldConfirm=window.confirm, calls=[]
 let bill={batch_id:9,customer_id:8,settlement_no:'CB-9',customer_name:'测试客户',period_from:'2026-10-01',period_to:'2026-10-29',status:'confirmed',total_amount_cents:2500,current_received_cents:0,current_due_amount_cents:2500,payment_reversible:false,payment_revision:0,lines:[{id:4,description:'代发费',due_cents:2500}]}
 window.confirm=()=>true
 globalThis.fetch=async (url,options={})=>{const path=String(url);calls.push([path,options])
  if(path.endsWith('/billing/bills/9/payment')){const request=JSON.parse(options.body);bill=request.action==='pay'?{...bill,status:'confirmed',current_received_cents:1000,current_due_amount_cents:1500,payment_reversible:true,payment_additional_allowed:true,payment_revision:1,lines:[{id:4,description:'代发费',due_cents:1500}]}:{...bill,status:'confirmed',current_received_cents:0,current_due_amount_cents:2500,payment_reversible:false,payment_revision:2,lines:[{id:4,description:'代发费',due_cents:2500}]};return response(bill)}
  if(path.includes('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement'],operations:{},assets:[]})
  if(path.includes('/customers'))return response({customers:[{id:8,name:'测试客户'}]});if(path.includes('/settings'))return response({modes:[]})
  if(path.split('?')[0].endsWith('/billing/bills/9'))return response(bill);if(path.includes('/billing/bills'))return response({rows:[bill],total:1,page:1});if(path.includes('/billing/summary'))return response({total_unpaid_cents:bill.current_due_amount_cents,unbilled_cents:0,issued_cents:bill.current_due_amount_cents});return response({rows:[],summary:{orders:0}})
 }
 const app=createApp(component,{viewParams:{},customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
 try{app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush();button('已出账').click();await flush();button('费用明细').click();await flush()
  const drawer=document.querySelector('.billing-bill-drawer');[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='标记已收清').click();await flush()
  const dialog=document.querySelector('.bill-payment-dialog'),radio=dialog.querySelector('input[value="partial"]');radio.checked=true;radio.dispatchEvent(new Event('change',{bubbles:true}));await flush()
  const amount=dialog.querySelector('input[type="number"]');assert.ok(amount);amount.value='10';amount.dispatchEvent(new Event('input',{bubbles:true}))
  const select=dialog.querySelector('select');select.value='微信支付';select.dispatchEvent(new Event('change',{bubbles:true}));const date=dialog.querySelector('input[type="date"]');date.value='2026-11-10';date.dispatchEvent(new Event('input',{bubbles:true}));await flush();dialog.dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));await flush()
  const pay=JSON.parse(calls.filter(([path])=>path.endsWith('/payment'))[0][1].body);assert.equal(pay.actual_cents,1000);assert.deepEqual(pay.allocations,[{line_id:4,amount_cents:1000}]);assert.match(drawer.textContent,/部分收款已登记/)
  const reverse=[...drawer.querySelectorAll('button')].find(b=>b.textContent.trim()==='撤销最近收款');assert.ok(reverse);reverse.click();await flush()
  const requests=calls.filter(([path])=>path.endsWith('/payment'));assert.equal(requests.length,2);assert.equal(JSON.parse(requests[1][1].body).action,'reverse');assert.match(drawer.textContent,/收款已撤销/)
 }finally{app.unmount();window.confirm=oldConfirm;globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('客户按申请查看正式加工金额、报价差额、工单和账单', async () => {
 const {component} = await loadComponent('../components/ProcessingCharges.vue')
 const requests=[]
 const previous = globalThis.fetch
 globalThis.fetch = async (url) => {
   requests.push(String(url))
   return response({net_cents:169920,received_cents:6720,direct_ship_cents:900,freight_cents:1800,
     bills:[{id:5,number:'CPB-0005',status:'已收款',amount_cents:6720,lines:[{work_order:'WO-76',service:'烘焙',quantity:9.6,unit:'kg',unit_price:7,amount_cents:6720}]},
       {id:6,number:'CPB-0006',status:'已确认',amount_cents:163200,lines:[{work_order:'WO-77',service:'制袋',quantity:960,unit:'袋',unit_price:1.7,tier_min_quantity:900,amount_cents:163200}]}]})
 }
 const app=createApp(component,{customerId:74,customerPortal:true,requestNo:'PJ-8',estimate:1734.60})
 try {
   app.mount(document.querySelector('#app'));await flush()
   assert.equal(new URL(requests[0]).pathname+new URL(requests[0]).search,'/api/customer-processing/portal/history/charges?request_no=PJ-8')
   const body=document.querySelector('#app').textContent
   for(const fragment of ['实际加工费','1699.20','比预估少','35.40','CPB-0005','CPB-0006','960 袋','900 袋起','WO-77','下载账单']) assert.ok(body.includes(fragment),fragment)
 } finally {app.unmount();globalThis.fetch=previous}
})
test('客户和员工从订单详情逐票核对实际数量和运单', async () => {
 const { component } = await loadComponent('../components/FulfillmentOrderPackages.vue')
 const packages = [300, 200].map((qty, i) => ({
   id: i + 1, carrier_name: '顺丰', tracking_no: 'SF-TEST-' + (i + 1),
   shipped_at: '2026-12-03 12:30', shipped_items: [{name:'挂耳 A', spec:'10 g', qty, unit:'袋'}],
   events: [{time:'2026-12-03 18:00', description: i ? '运输中' : '已签收'}],
 }))
 const original = globalThis.fetch
 try {
   for (const customerPortal of [true, false]) {
     const calls = []
     globalThis.fetch = async url => { calls.push(String(url)); return response({packages}) }
     const app = createApp(component, {customerId:310, orderId:1642, customerPortal})
     try {
       app.mount(document.querySelector('#app'))
       await flush()
       assert.equal(calls.length, 1)
       assert.ok(calls[0].includes(customerPortal ? '/api/customer-processing/portal/orders/1642/packages' : '/api/customer-fulfillment/310/orders/1642/packages'))
       const articles = document.querySelectorAll('article')
       assert.equal(articles.length, 2)
       assert.match(articles[0].textContent, /SF-TEST-1.*300 袋.*已签收/)
       assert.match(articles[1].textContent, /SF-TEST-2.*200 袋.*运输中/)
     } finally { app.unmount() }
   }
 } finally { globalThis.fetch = original; document.body.innerHTML = '<div id="app"></div>' }
})


test('概览按权限查看加工账单或生产报表，费用页直接显示费用列表', async () => {
  const {component} = await loadComponent('../views/CustomerFulfillmentView.vue')
  const originalFetch = globalThis.fetch
  const originalClick = window.HTMLAnchorElement.prototype.click
  const downloads = []
  window.HTMLAnchorElement.prototype.click = function () {downloads.push(this.download)}
  try {
    for (const settlement of [false, true]) {
      const requests = []
      globalThis.fetch = async url => {
        const path = new URL(url).pathname
        requests.push(path)
        if (path.endsWith('/overview')) return response({customer_id:311,customer_name:'对照客户',capabilities:settlement ? ['processing','settlement'] : ['processing']})
        if (path.endsWith('/history/report.xlsx')) return new Response(new Blob(['report']),{headers:{'Content-Disposition':'attachment; filename="pj.xlsx"'}})
        if (path.includes('/history/')) return response({sections:settlement ? ['production','bills'] : ['inventory','production'],rows:[],columns:['单号'],total:0})
        return response({rows:[],modes:[]})
      }
      const app=createApp(component,{customerAccountActor:true,customerContextId:311})
      app.config.warnHandler=()=>{}
      try {
        app.mount(document.querySelector('#app'));await flush()
        button('代加工历史与报表 查看').click();await flush()
        if (settlement) {
          assert.ok(document.querySelector('.processing-charges'))
          button('加工账单').click();await flush()
          assert.ok(requests.includes('/api/customer-processing/portal/history/bills'))
        } else {
          assert.equal(button('加工账单'), undefined)
          button('生产工单').click();await flush()
          assert.ok(requests.includes('/api/customer-processing/portal/history/production'))
          button('下载综合 Excel').click();await flush()
          assert.deepEqual(downloads,['pj.xlsx'])
        }
        const beforeFees = requests.length
        button('费用').click();await flush()
        assert.ok(document.querySelector('.billing-workspace .unbilled-table'))
        assert.equal(document.querySelector('.processing-charges'), null, '费用页显示了累计费用')
        assert.equal(document.querySelector('.history-panel'), null, '费用页显示了加工账单与历史报表')
        assert.ok(!requests.slice(beforeFees).some(path => path.includes('/history/')))
      } finally {app.unmount()}
    }
  } finally {globalThis.fetch=originalFetch;window.HTMLAnchorElement.prototype.click=originalClick}
})
test('类型工单按原料预览和提交，试算前不预留原料', async()=>{
  const {component}=await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const calls=[], saved=[]
  const original=globalThis.fetch
  globalThis.fetch=async(url,init)=>{
    const path=String(url),body=init?.body && JSON.parse(init.body)
    calls.push({path,body})
    if(path.endsWith('/work-order-types')) return response({rows:[{id:7,version_id:15,name:'咖啡代烘焙',output_unit:'kg',output_kind:'bulk_roasted',yield_rate:0.85,sources:[{inventory_type:'green_bean',item_id:18,name:'生豆 A',available_qty_g:15000}]}]})
    if(path.endsWith('/preview'))return response({can_submit:true,stock_input:{required_g:11765,available_g:15000},materials:[],items:[]})
    return response({request:{id:87,request_no:'PJ-87'}})
  }
  const app=createApp(component,{base:'/api/customer-processing/internal/41',onCreated:r=>saved.push(r)})
  try{
    app.mount(document.querySelector('#app'));await flush()
    const type=document.querySelector('input[type=radio]');type.click();await nextTick()
    button('下一步').click();await nextTick()
    const qty=document.querySelector('input[type=number]');qty.value='10';qty.dispatchEvent(new Event('input',{bubbles:true}));await flush()
    button('用料试算').click();await flush()
    assert.match(document.body.textContent,/11\.765 kg/);assert.match(document.body.textContent,/3\.235 kg/)
    assert.ok(!calls.some(x=>x.path.endsWith('processing-requests')))
    button('确认下单').click();await flush()
    const cmd=calls.find(x=>x.path.endsWith('/processing-requests')).body
    assert.equal(cmd.qty,10);assert.equal(cmd.work_order_type_id,7);assert.equal(cmd.type_version_id,15)
    assert.deepEqual(cmd.stock_source,{inventory_type:'green_bean',item_id:18})
    assert.ok(cmd.idempotency_key);assert.equal(saved[0].id,87)
  }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('客户工单停用后可通过旧单号打开本客户较早的详情，不提供新建操作', async () => {
  const {component} = await loadComponent('../views/CustomerProcessingPortalView.vue')
  const original = globalThis.fetch, calls = []
  globalThis.fetch = async url => {
    const path = String(url); calls.push(path)
    if (path.includes('request_no=PJ-OLD')) return response({rows:[{id:3,request_no:'PJ-OLD'}]})
    if (path.endsWith('/processing-requests/3')) return response({request:{id:3,request_no:'PJ-OLD',status:'completed',items:[]}})
    if (path.includes('page=2')) return response({rows:[{id:12,request_no:'PJ-PAGE2',items:[]}]})
    return response({rows:[{id:52,request_no:'PJ-RECENT',items:[]}],has_next:true})
  }
  const app = createApp(component, {portalPage:'customerProcessing',embedded:true,customerAccountActor:true,customerContextId:41,
    canManageRequests:false,viewParams:{tab:'orders',processing_request_no:'PJ-OLD'}})
  try {
    app.mount(document.querySelector('#app')); await flush()
    assert.match(document.querySelector('.processing-detail-drawer').textContent,/PJ-OLD/)
    assert.equal(button('新建工单'),undefined)
    assert.ok(calls.every(path=>path.includes('/customer-processing/portal/')))
    button('关闭').click(); await flush();button('下一页').click(); await flush()
    assert.match(document.body.textContent,/PJ-PAGE2/)
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

for(const customerAccountActor of [true,false]) test('PR861 前道加工订单可追溯已下达的生产工单，锁定后隐藏加量入口 '+(customerAccountActor ? '客户' : '员工'), async t => {
  const { component } = await loadComponent('../views/CustomerProcessingPortalView.vue')
  const item = {
    id:76, product_name:'手包挂耳', qty:645, inventory_unit:'袋', can_increase:false,
    materials:[
      {material_id:13, material_name:'咖啡粉', owner_type:'customer', is_semi_finished:true, unit:'kg', required_g:6450},
      {material_id:14, material_name:'挂耳包', owner_type:'customer', unit:'个', required_units:645},
    ],
    production_steps:[
      {work_order_id:8, work_order_no:'WO-8', operation:'磨粉', sequence:1},
      {work_order_id:9, work_order_no:'WO-9', operation:'挂耳装袋', sequence:1},
    ],
  }
  t.mock.method(globalThis, 'fetch', async url => String(url).endsWith('/processing-requests/3')
    ? response({request:{id:3,request_no:'PJ-846',items:[item]}})
    : response({rows:[{id:3,request_no:'PJ-846'}]}))
  const app = createApp(component,{portalPage:'customerProcessing', embedded:true, customerAccountActor,
    customerContextId:41, canManageRequests:true, viewParams:{tab:'orders', processing_request_id:3}})
  const events=[]
  const onNavigate=e=>events.push(e.detail)
  window.addEventListener('kferp:navigate-view',onNavigate)
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    const text = document.querySelector('.processing-detail-drawer').textContent
    assert.match(text,/咖啡粉 · 前道半成品 · 6\.45 kg/)
    assert.match(text,/挂耳包 · 客户提供 · 645 个/)
    assert.match(text,/WO-8.*WO-9/s)
    assert.doesNotMatch(text,/保存加量/)
    button('查看生产工单 WO-9').click();await flush()
    if (customerAccountActor) {
      assert.deepEqual(events,[])
      assert.ok(button('返回加工订单 PJ-846'))
    } else {
      assert.deepEqual(events,[{key:'workOrders',params:{work_order_id:9,customer_id:41},
        returnNavigation:{key:'customerFulfillment',label:'返回加工订单',params:{tab:'workOrders',customer_id:41,processing_request_id:3}}}])
    }
  } finally {
    window.removeEventListener('kferp:navigate-view',onNavigate)
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('停用代加工的有历史客户仍可在工单页查生产报表', async () => {
  const {component}=await loadComponent('../views/CustomerFulfillmentView.vue'), original=globalThis.fetch
  const calls=[]
  globalThis.fetch=async (url,init)=>{
    const path=String(url);calls.push(path)
    if(path.includes('/overview'))return response({customer_id:8,customer_name:'存档客户',has_processing_history:true,capabilities:[],operations:{},assets:[]})
    if(path.includes('/history/production'))return response({sections:['production','operations'],columns:['单号'],rows:[],total:0})
    return response({rows:[],customers:[{id:8,name:'存档客户'}],modes:[]})
  }
  const app=createApp(component,{customerContextId:8,customerAccountActor:true,actor:{permissions:['customer_processing.read']}})
  app.config.warnHandler=()=>{}
  try{
    app.mount(document.querySelector('#app'));await flush();button('加工订单').click();await flush()
    document.querySelector('.history-panel .toggle').click();await flush()
    assert.ok(calls.some(path=>path.includes('/history/production')))
    assert.ok(!calls.some(path=>path.includes('/history/inventory')||path.includes('/history/charges')))
  }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('客户专属商品直接提交 50 件生产，按 BOM 展示供料和缺口', async () => {
  const {component} = await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const original = globalThis.fetch, calls = [], saved = []
  const type = {id:8,version_id:16,product_id:91,bom_spec_id:92,bom_variant_id:93,name:'客户拼配模板',product_name:'马孝金 A',spec_name:'500 g',output_unit:'件',bom_components:[
    {material_id:1,name:'原料 1',owner_type:'customer',quantity_per_unit:.25,unit:'kg',ratio_pct:50},
    {material_id:2,name:'原料 2',owner_type:'customer',quantity_per_unit:.15,unit:'kg',ratio_pct:30},
    {material_id:3,name:'原料 3',owner_type:'factory',quantity_per_unit:.1,unit:'kg',ratio_pct:20},
  ]}
  globalThis.fetch = async (url, init) => {
    const path = String(url), body = init?.body && JSON.parse(init.body)
    calls.push({path,body})
    if (path.endsWith('/work-order-types')) return response({rows:[type]})
    if (path.endsWith('/preview')) return response({can_submit:true,items:[{materials:type.bom_components.map((row,i)=>({...row,material_name:row.name,required_g:[12500,7500,5000][i]}))}]})
    return response({request:{id:88,request_no:'PJ-88'}})
  }
  const app = createApp(component,{base:'/api/customer-processing/portal',prefill:{product:type},onCreated:r=>saved.push(r)})
  try {
    app.mount(document.querySelector('#app')); await flush()
    assert.match(document.body.textContent,/马孝金 A/)
    assert.match(document.body.textContent,/原料 1.*客户提供/s)
    assert.match(document.body.textContent,/原料 3.*工厂提供/s)
    assert.doesNotMatch(document.querySelector('#app').textContent,/选择我的原料|收件人/)
    const input = document.querySelector('input[type=number]')
    input.value='50'; input.dispatchEvent(new Event('input',{bubbles:true})); await flush()
    button('用料试算').click(); await flush()
    assert.match(document.body.textContent,/12\.5 kg/)
    button('确认下单').click(); await flush()
    const request = calls.find(x=>x.path.endsWith('/processing-requests')).body
    assert.deepEqual({ ...request, idempotency_key: null }, {work_order_type_id:8,type_version_id:16,product_id:91,bom_spec_id:92,qty:50,expected_completion_date:'',note:'',idempotency_key:null})
    assert.equal(saved[0].id,88)
  } finally { app.unmount(); globalThis.fetch=original; document.body.innerHTML='<div id="app"></div>' }
})

test('PR861 固定配方按实际库存提示原料缺口，缺熟豆仍可下单，履约不安排工位', async t => {
  const { component } = await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const powder = {material_id:13, name:'手包挂耳咖啡粉', owner_type:'customer', is_semi_finished:true, unit:'kg', quantity_per_unit:0.01}
  const bag = {material_id:14, name:'挂耳外袋', owner_type:'customer', unit:'个', quantity_per_unit:1}
  const type = {id:8, version_id:16, product_id:91, bom_spec_id:92, name:'手包挂耳', product_name:'手包挂耳', spec_name:'10g袋装', output_unit:'袋', bom_components:[powder,bag]}
  const upstream = {material_id:12, material_name:'客供烘焙豆', required_g:6450, available_g:6450, shortage_g:0, output_g:6450}
  const item = {
    operations:[{output_type:'material',output_id:13,operation_name:'磨粉'},{output_type:'product',output_id:91,operation_name:'挂耳装袋'}],
    materials:[{...powder, material_name:powder.name, required_g:6450, upstream}, {...bag, required_units:645}],
  }
  const submitted = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = String(url)
    if (path.endsWith('/work-order-types')) return response({rows:[type]})
    if (path.endsWith('/preview')) return response({can_submit:true, materials_ready:!upstream.shortage_g, items:[structuredClone(item)]})
    submitted.push(JSON.parse(init.body))
    return response({request:{id:88,request_no:'PJ-88'}})
  })
  const app = createApp(component,{base:'/api/customer-processing/internal/41',prefill:{product:type}})
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    const input = document.querySelector('input[type=number]')
    input.value='645'
    input.dispatchEvent(new Event('input',{bubbles:true}))
    await flush()
    const summary = document.querySelector('.bom-summary')
    assert.match(summary.querySelector('li').textContent,/手包挂耳咖啡粉 · 前道半成品 · 0\.01 kg\/袋/)
    assert.match(summary.textContent,/挂耳外袋 · 客户提供/)
    const trial = async () => {
      button('用料试算').click()
      await flush()
      return document.querySelector('.trial').textContent
    }
    const text = await trial()
    assert.match(text,/磨粉 6\.45 kg/)
    assert.match(text,/客供烘焙豆 · 客户提供.*需 6\.45 kg.*可用 6\.45 kg/s)
    assert.doesNotMatch(text,/自动生成前道工单|安排工位/)
    assert.match(text,/下单不占用库存.*生产计划核料并安排工单/s)
    assert.doesNotMatch(text,/手包挂耳咖啡粉 · 客户提供|缺 6\.45 kg/)
    assert.equal(button('确认下单').disabled,false)
    assert.equal(submitted.length,0)

    Object.assign(upstream,{required_g:5500, available_g:5000, shortage_g:500, output_g:5450})
    const shortage = await trial()
    assert.match(shortage,/已有供应 1 kg/)
    assert.match(shortage,/磨粉 5\.45 kg/)
    assert.match(shortage,/客供烘焙豆.*需 5\.5 kg.*可用 5 kg.*缺 0\.5 kg/s)
    assert.doesNotMatch(shortage,/自动生成前道工单|当前不能提交/)
    assert.match(shortage,/库存不足，仍可下单/)
    assert.equal(button('确认下单').disabled,false)
    button('确认下单').click();await flush()
    assert.equal(submitted[0].qty,645)

    delete item.materials[0].upstream
    upstream.shortage_g=0
    const stocked = await trial()
    assert.match(stocked,/手包挂耳咖啡粉 · 前道半成品 · 需 6\.45 kg/)
    assert.doesNotMatch(stocked,/磨粉|自动生成前道工单|客供烘焙豆/)
    assert.equal(button('确认下单').disabled,false)
    item.materials[0].upstream=upstream
    await trial()
    button('确认下单').click()
    await flush()
    assert.equal(submitted.length,2)
    assert.equal(submitted[0].qty,645)
    assert.equal(submitted[0].bom_spec_id,92)
    assert.ok(!('upstream' in submitted[0]))
  } finally {
    app.unmount()
    document.body.innerHTML = '<div id="app"></div>'
  }
})

for (const customerAccountActor of [false, true]) test(`${customerAccountActor ? '客户' : '员工'}从我的商品下单，跳转到加工订单查看进度`, async () => {
  const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
  const original=globalThis.fetch, paths=[]
  const customer={id:41,name:'马孝金开发验收'}
  globalThis.fetch=async (url,init)=>{
    const path=String(url);paths.push(path)
    if(path.endsWith('/overview')) return response({customer_id:customer.id,customer_name:customer.name,capabilities:['processing','direct_ship'],operations:{},assets:[]})
    if(path.endsWith('/settings')) return response({modes:[{mode:'stock',enabled:true}]})
    if(path.includes('/customers')) return response({customers:[customer]})
    if(path.endsWith('/work-order-types')) return response({rows:[
      {id:8,version_id:9,product_id:10,bom_spec_id:11,bom_variant_id:12,name:'已发布模板',product_name:'客户 A',spec_name:'500 g'},
      {id:18,version_id:19,product_id:10,bom_spec_id:21,bom_variant_id:22,name:'已发布模板',product_name:'客户 A',spec_name:'250 g',output_unit:'袋'},
      {id:1,version_id:2,name:'旧快捷加工类型',sources:[]},
    ]})
    if (path.endsWith('/preview')) return response({can_submit:true,items:[]})
    if (path.endsWith('/processing-requests') && init?.method === 'POST') return response({request:{id:88,request_no:'PJ-88'}})
    if (path.endsWith('/processing-requests/88')) return response({request:{id:88,request_no:'PJ-88',status:'awaiting_schedule',items:[],processing_plan:{...dynamicPlan,fixed_batch:true,pending_qty:1,target_qty:1,ready_qty:1,unit:'批'},pricing_quote:dynamicQuote}})
    return response({rows:[]})
  }
  const actor=customerAccountActor ? {account_type:'channel_customer',permissions:['customer_processing.read','customer_processing.submit']} : {basic_auth_admin:true}
  const app=createApp(component,{customerContextId:customer.id,customerAccountActor,actor})
  app.config.warnHandler=()=>{}
  try {
    app.mount(document.querySelector('#app'));await flush()
    button('加工订单').click();await flush()
    assert.equal(button('新建工单'), undefined)
    button('我的商品').click();await flush()
    const row=document.querySelector('.processing-product')
    assert.match(row.textContent,/客户 A.*共 2 个规格/s)
    assert.equal(document.querySelectorAll('.processing-product').length,1)
    assert.doesNotMatch(row.parentElement.textContent,/旧快捷加工类型/)
    const scopedPath=paths.find(path=>path.endsWith('/work-order-types'))
    assert.match(scopedPath,customerAccountActor ? /\/portal\/work-order-types$/ : /\/internal\/41\/work-order-types$/)
    button('下单').click();await flush()
    assert.equal(document.querySelector('[aria-selected=true]').textContent.trim(),'我的商品')
    assert.match(document.querySelector('.type-order').textContent,/500 g.*250 g/s)
    const spec = document.querySelector('.type-order select')
    spec.value = '18'; spec.dispatchEvent(new Event('change', {bubbles:true})); await flush()
    assert.match(document.querySelector('.type-order').textContent,/目标产量（袋）/)
    const qty=document.querySelector('.type-order input[type=number]')
    qty.value='50';qty.dispatchEvent(new Event('input',{bubbles:true}));await flush()
    button('用料试算').click();await flush()
    assert.equal(button('确认下单').disabled, false)
    spec.value = '8'; spec.dispatchEvent(new Event('change', {bubbles:true})); await flush()
    assert.equal(button('确认下单').disabled, true)
    spec.value = '18'; spec.dispatchEvent(new Event('change', {bubbles:true})); await flush()
    button('用料试算').click();await flush()
    button('确认下单').click();await flush()
    assert.equal(document.querySelector('[aria-selected=true]').textContent.trim(),'加工订单')
    const drawer = document.querySelector('.processing-detail-drawer')
    assert.match(drawer.textContent,/加工订单详情.*PJ-88.*待安排.*生产计划核料并安排工单/s)
    assert.doesNotMatch(drawer.textContent,/分摊|已锁价|累计入库 .* 批|重新核料并安排|确认安排/)
    assert.equal(paths.filter(path=>path.endsWith('/processing-requests')).length,1)
  } finally {app.unmount(); globalThis.fetch=original; document.body.innerHTML='<div id="app"></div>'}
})

test('商品创建器的客户选择可搜索首批列表以外的客户并保留其 ID', async () => {
  const {component} = await loadComponent('../components/ProductCreatorCustomerPicker.vue')
  const original=globalThis.fetch, paths=[], selected=[]
  globalThis.fetch=async url=>{
    paths.push(String(url))
    return response({rows:[{id:314,name:'马孝金',contact:'客户联系人',phone:'13800000000',active:true}]})
  }
  const app=createApp(component,{options:[{id:41,name:'已载入客户'}],'onUpdate:modelValue':id=>selected.push(id)})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const input=document.querySelector('[role=combobox]')
    input.value='孝金'
    input.dispatchEvent(new Event('input',{bubbles:true}))
    await new Promise(resolve=>setTimeout(resolve,240));await flush()
    const option=document.querySelector('[role=option]')
    assert.match(option.textContent,/马孝金/)
    option.dispatchEvent(new MouseEvent('mousedown',{bubbles:true}))
    assert.deepEqual(selected,[314])
    assert.equal(new URL(paths[0]).searchParams.get('q'),'孝金')
  }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('仅购豆加工的客户可以在工单、订单和费用核对同一销售行',async()=>{
  const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
  const original=globalThis.fetch
  const rows=[['酒心巧克力',59],['松饼',57]].map(([name,price],i)=>({
    source_item_id:31+i,order_id:117,order_no:'SO-TEST-TRACE',product_name:name,jobs:[],purchased:2,processed:2,
    input_grams:908,expected:90,whole:0,grams:10,qualified:0,estimate:108,goods:price*2,unit_price:price,billed:0,paid:0
  }))
  globalThis.fetch=async url=>{
    const path=new URL(String(url),window.location.origin).pathname
    if(path.endsWith('/overview')) return response({customer_id:8,capabilities:['product_order','settlement'],has_purchase_processing:true})
    if(path.endsWith('/customers'))return response({customers:[{id:8,name:'测试客户'}]})
    if(path.endsWith('/billing/unbilled'))return response({total:2,selectable_total:0,rows:rows.map(r=>({id:'p'+r.source_item_id,order_id:r.order_id,source_no:r.order_no,charge_type:'purchase_processing',description:r.product_name+'挂耳 10g × 90袋',display_amount_cents:10800,confirmation_status:'awaiting_completion',due_cents:0}))})
    if(path.endsWith('/purchase-processing'))return response({rows})
    if(path.endsWith('/detail'))return response({edit_data:{total_amount:'888',items:rows.map(r=>({product_name:r.product_name,purchase_processing_status:r}))}})
    return response({rows:[]})
  }
  const app=createApp(component,{customerContextId:8,actor:{basic_auth_admin:true}});app.config.warnHandler=()=>{}
  try{
    app.mount(document.querySelector('#app'));await flush()
    assert.equal(button('我的商品'),undefined)
    button('加工订单').click();await flush()
    assert.equal(document.querySelectorAll('.history article').length,2)
    assert.match(document.querySelector('.history').textContent,/待排产/)
    document.querySelector('.history button').click();await flush()
    assert.match(document.querySelector('.order-detail-drawer').textContent,/预计合计 ¥1104.00/)
    assert.match(document.querySelector('.order-detail-drawer').textContent,/本行预计合计 ¥222.00/)
    document.querySelector('.order-detail-drawer .drawer-head button').click();await flush()
    button('费用').click();await flush()
    assert.equal(document.querySelectorAll('.history article').length,0)
    assert.ok(document.querySelector('.billing-table thead input').disabled)
    const charges=[...document.querySelectorAll('.billing-table tbody tr')]
    assert.equal(charges.length,2)
    for(const charge of charges){
      assert.match(charge.textContent,/代加工.*SO-TEST-TRACE.*预计 ¥108.00.*—.*—.*待完工/)
      assert.ok(charge.querySelector('input').disabled)
    }
    assert.match(document.querySelector('.billing-filters').textContent,/共 2 笔费用，履约出账可勾选 0 笔/)
    charges[0].querySelector('button').click();await flush()
    assert.match(document.querySelector('.order-detail-drawer').textContent,/预计合计 ¥1104.00/)
  }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('PR861 客户烘焙选档后直接装满，缺料仍可下单，重算余量并防重复', async () => {
  const {component} = await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const original = globalThis.fetch
  const type = {id:7,version_id:12,product_id:24,bom_spec_id:9,product_name:'测试咖啡',spec_name:'500 g',output_unit:'袋',roast_required:true}
  const submissions = []
  globalThis.fetch = async (url,opts) => {
    if (String(url).endsWith('/work-order-types')) return response({rows:[type]})
    const body = JSON.parse(opts.body)
    if (String(url).endsWith('/preview')) {
      const {input_g,lines} = body.roast_batch
      const qty = lines?.[0].fill ? 6 : lines?.[0].qty
      return response({can_submit:!!input_g,materials_ready:false,materials:[{name:'生豆',required_g:4000,shortage_g:4000,unit:'kg'}],roast_batch:{input_g,revision:'r4',capacity_g:[4000,4000],output_g:3200,remaining_g:3200-qty*500,
        options:[{work_order_type_id:7,kind:'bean',spec_name:'500 g'},{work_order_type_id:9,kind:'filter',product_name:'挂耳',spec_name:'10 g',maximum_qty:qty===6?20:220}],
        lines:lines?.map(line=>({...line,qty,used_g:qty*500,maximum_qty:6}))}})
    }
    submissions.push(body)
    return response({request:{id:86}})
  }
  const app=createApp(component,{base:'/api/customer-processing/portal',prefill:{product:type}})
  try {
    app.mount(document.querySelector('#app')); await flush()
    assert.doesNotMatch(document.body.textContent,/目标产量|带走|留厂|散袋去向/)
    assert.equal([...document.querySelectorAll('button')].filter(el=>el.textContent.trim()==='4 kg').length,1)
    button('4 kg').click(); await flush()
    assert.match(document.body.textContent,/熟豆余料\s*200 g/)
    assert.match(document.body.textContent,/还可生产.*挂耳.*最多 20 袋/)
    assert.doesNotMatch(document.body.textContent,/最低|工序默认/)
    const qty=document.querySelector('input[type=number]')
    qty.value='2';qty.dispatchEvent(new Event('input'));await nextTick()
    assert.equal(button('确认下单').disabled,true)
    await new Promise(r=>setTimeout(r,320));await flush()
    assert.match(document.body.textContent,/还可生产.*挂耳.*220 袋/)
    assert.match(document.body.textContent,/生豆.*缺 4 kg.*库存不足，仍可下单.*生产计划核料并安排工单/s)
    assert.equal(document.querySelector('.roast details').open,true)
    button('确认下单').click();button('确认下单').click();await flush()
    assert.equal(submissions.length,1)
    assert.deepEqual(submissions[0].roast_batch,{input_g:4000,revision:'r4',lines:[{work_order_type_id:7,qty:2,fill:false}]})
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('14 kg 烘焙量按每袋耗豆 230 g 装满 49 袋，工位可用时不提示缺配置', async () => {
  const {component} = await loadComponent('../components/RoastOrderForm.vue')
  const original = globalThis.fetch
  const product = {id:7, version_id:12, product_id:24, bom_spec_id:9, product_name:'测试咖啡', spec_name:'227g袋装'}
  globalThis.fetch = async (_url,opts) => {
    const {input_g,custom,lines} = JSON.parse(opts.body).roast_batch
    return response({can_submit:input_g===14000,roast_batch:{
      input_g,custom,revision:'trial',capacity_g:[2000,12000,15000],output_g:11480,remaining_g:210,
      options:[{work_order_type_id:7,kind:'bean',spec_name:'227g袋装',consumption_g:230}],
      lines:lines?.map(line=>({...line,qty:49,maximum_qty:49,used_g:11270})),
    }})
  }
  const app=createApp(component,{base:'/api/customer-processing/portal',products:[product],canConfigureWorkstations:true})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const kg=document.querySelector('.custom-kg input')
    kg.value='14';kg.dispatchEvent(new Event('input'))
    await new Promise(resolve=>setTimeout(resolve,320));await flush()
    assert.match(document.body.textContent,/已分配\s*11270 g.*熟豆余料\s*210 g/)
    assert.match(document.body.textContent,/227g袋装 × 49 袋/)
    assert.doesNotMatch(document.body.textContent,/最低|请核对以下规格|打开工位/)
    assert.equal(button('确认下单').disabled,false)
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('同批混装只显示一次待计划，保留不同计划、工单和各规格进度', async () => {
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const original=globalThis.fetch
  const rows = [
    {id:81,request_no:'PJ-MIX',items:['500 g','227 g','10 g','10 袋/盒'].map((spec_name,i)=>({id:i+1,spec_name,qty:i+1,inventory_unit:i===3?'盒':'袋'}))},
    {id:82,request_no:'PJ-PLANS',items:[{production_plan_id:71},{production_plan_id:71},{production_plan_id:72},{work_order_no:'WO-77',production_plan_id:72},{},{}].map((item,i)=>({...item,id:i+10}))},
  ].map(row=>({...row,roast_batch:{input_g:4000,lines:[]}}))
  globalThis.fetch=async()=>response({rows})
  const app=createApp(component,{customerContextId:8,embedded:true,portalPage:'customerProcessing'})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const cells = no => button(no).closest('tr').cells
    assert.equal(cells('PJ-MIX')[5].textContent.trim(),'待计划')
    assert.equal(cells('PJ-MIX')[4].children.length,4)
    assert.match(cells('PJ-MIX')[4].textContent,/10 袋\/盒/)
    assert.equal(cells('PJ-PLANS')[5].textContent.trim(),'计划 #71、计划 #72、WO-77、2 项待计划')
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('PR861 烘焙订单调整后仍待生产安排，修改整单时原单编号参与试算和提交',async()=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const original=globalThis.fetch
  const type = {id:7,version_id:12,product_id:24,bom_spec_id:9,product_name:'测试咖啡',spec_name:'500 g',output_unit:'袋',roast_required:true}
  const batch = {input_g:4000,revision:'old',capacity_g:[4000],output_g:3200,remaining_g:200,
    options:[{work_order_type_id:7,product_id:24,bom_spec_id:9,kind:'bean',spec_name:'500 g'}],
    lines:[{work_order_type_id:7,qty:6,used_g:3000,fill:true,maximum_qty:6}]}
  const request={id:81,request_no:'PJ-81',status:'awaiting_schedule',roast_batch:batch,can_replace_roast:true,items:[{id:8,product_name:'测试咖啡',qty:6,inventory_unit:'袋',can_increase:true}]}
  const calls=[]
  globalThis.fetch=async (url,opts)=>{
    const path = String(url)
    if (path.endsWith('/work-order-types')) return response({rows:[type]})
    if (path.endsWith('/processing-requests/81')) return response({request})
    if (path.endsWith('/processing-requests/82')) return response({request:{...request,id:82,request_no:'PJ-82',can_replace_roast:false,replaces_request_id:81,processing_plan:{fixed_batch:true,unit:'批',target_qty:1,pending_qty:1,ready_qty:1}}})
    if (opts.method==='POST') {
      calls.push(JSON.parse(opts.body))
      if (path.endsWith('/preview')) return response({can_submit:true,roast_batch:{...batch,revision:'fresh'}})
      return response({request:{id:82,request_no:'PJ-82'}})
    }
    return response({rows:[request]})
  }
  const app=createApp(component,{customerContextId:8,canManageRequests:true,embedded:true,portalPage:'customerProcessing'})
  try {
    app.mount(document.querySelector('#app'));await flush()
    button('PJ-81').click();await flush()
    const drawer=()=>document.querySelector('.processing-detail-drawer').textContent
    assert.match(drawer(),/预计熟豆.*3200 g/)
    assert.doesNotMatch(drawer(),/保存加量/)
    button('调整整单').click();await flush()
    assert.match(drawer(),/确认后将用新加工订单替换 PJ-81.*新订单待安排.*不占用库存/s)
    assert.equal(calls[0].replaces_request_id,81)
    assert.equal(calls[0].roast_batch.lines[0].fill,true)
    button('确认调整').click();await flush()
    assert.equal(calls[1].replaces_request_id,81)
    assert.equal(calls[1].roast_batch.revision,'fresh')
    assert.match(drawer(),/PJ-82.*待安排.*生产计划核料并安排工单/s)
    assert.ok(button('查看原订单'))
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

for (const customerAccountActor of [true,false]) test('装满复核仅员工可见 / '+(customerAccountActor?'客户':'员工'),async()=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const original=globalThis.fetch
  const request={id:83,request_no:'PJ-83',status:'in_progress',items:[],
    roast_batch:{input_g:4000,output_g:3200,remaining_g:200,actual_output_g:3560,
      options:[{work_order_type_id:7,product_id:24,bom_spec_id:9,kind:'bean',spec_name:'500 g'}],
      lines:[{work_order_type_id:7,qty:6,used_g:3000,fill:true,maximum_qty:6,fill_review:{message:'按实际熟豆可装满 7 袋，原计划 6 袋'}}]}}
  globalThis.fetch=async url=>response(String(url).endsWith('/83')?{request}:{rows:[request]})
  const app=createApp(component,{customerContextId:8,customerAccountActor,embedded:true,portalPage:'customerProcessing'})
  try {
    app.mount(document.querySelector('#app'));await flush()
    button('PJ-83').click();await flush()
    const drawer=document.querySelector('.processing-detail-drawer').textContent
    assert.match(drawer,/实际熟豆 3560 g/)
    assert.equal(drawer.includes('按实际熟豆可装满 7 袋，原计划 6 袋'),!customerAccountActor)
  } finally {app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('只有具备工位配置权限的内部员工能从缺项跳到工位配置', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const type = { id: 7, version_id: 12, product_id: 24, bom_spec_id: 9, product_name: '测试咖啡', spec_name: '500 g', output_unit: '袋', roast_required: true }
  globalThis.fetch = async url => {
    const path = String(url)
    if (path.endsWith('/overview')) return response({ customer_id: 41, customer_name: '客户', capabilities: ['processing'], operations: {}, assets: [] })
    if (path.includes('/customers')) return response({ customers: [{ id: 41, name: '客户' }] })
    if (path.endsWith('/work-order-types')) return response({ rows: [type] })
    if (path.endsWith('/preview')) return response({ can_submit: false, roast_batch: { capacity_g: [], options: [], error: '暂无可用的烘焙档位，请联系工厂' } })
    return response({ rows: [] })
  }
  try {
    for (const [customerAccountActor, write, visible] of [[true, true, false], [false, false, false], [false, true, true]]) {
      const actor = { permissions: ['customer_processing.submit', 'stock.write', ...(write ? ['bom.write'] : [])] }
      const app = createApp(component, { customerContextId: 41, actor, customerAccountActor })
      app.config.warnHandler = () => {}
      try {
        app.mount(document.querySelector('#app'))
        await flush()
        button('我的商品').click()
        await flush()
        button('下单').click()
        await flush()
        assert.match(document.querySelector('.type-order').textContent, /暂无可用的烘焙档位/)
        assert.equal(!!document.querySelector('.type-order a[href*="manufacturingWorkstations"]'), visible)
      } finally {
        app.unmount()
        document.body.innerHTML = '<div id="app"></div>'
      }
    }
  } finally {
    globalThis.fetch = original
  }
})

test('烘焙数量选档或输入千克，最低档可以点选但不能自定义同重', async()=>{
  const {component}=await loadComponent('../components/RoastOrderForm.vue')
  const original=globalThis.fetch
  const p={id:7,version_id:12,product_id:24,bom_spec_id:9,product_name:'普咖一号',spec_name:'500 g'}
  const submissions=[]
  globalThis.fetch=async(url,opts)=>{
    const body=JSON.parse(opts.body), b=body.roast_batch
    if(!String(url).endsWith('/preview')){submissions.push(b);return response({request:{id:88}})}
    return response({can_submit:!!b.input_g,roast_batch:{...b,capacity_g:[4000,3000],revision:'rv',
      output_g:(b.input_g||0)*.8,remaining_g:0,options:[],lines:b.lines?.map(l=>({...l,qty:7}))}})
  }
  const app=createApp(component,{base:'/api/customer-processing/portal',products:[p]})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const custom=document.querySelector('input[aria-label="自定义烘焙数量（kg）"]')
    assert.ok(custom)
    const enter=qty=>{custom.value=qty;custom.dispatchEvent(new Event('input'))}
    button('3 kg').click();await flush()
    assert.equal(button('确认下单').disabled,false)
    enter('3');await flush()
    assert.match(document.body.textContent,/必须大于.*3 kg/)
    assert.equal(submissions.length,0)
    enter('4.5');await new Promise(r=>setTimeout(r,300));await flush()
    assert.equal(button('3 kg').getAttribute('aria-pressed'),'false')
    assert.match(document.body.textContent,/3600 g/)
    button('确认下单').click();await flush()
    assert.equal(submissions[0].custom,true)
    assert.equal(submissions[0].input_g,4500)
  }finally{app.unmount();globalThis.fetch=original;document.body.innerHTML='<div id="app"></div>'}
})

test('履约收款按当前订单应收展示，代发费用另结，冲减前的编辑金额不覆盖详情应收', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const orders = [
    { id: 21, order_no: 'SO-STOCK', grand_total: '.00', pay_status: '', fulfillment_mode: 'stock', portal_service_code: 'direct_ship', ship_status: '已发货' },
    { id: 22, order_no: 'SO-CLOSED', grand_total: '.00', pay_status: '未付款', delivery_mode: 'customer_stock', resolution_status: 'closed' },
    { id: 23, order_no: 'SO-DUE', grand_total: '45.00', pay_status: '未付款' },
    { id: 24, order_no: 'SO-PAID', grand_total: '25.00', pay_status: '已付款', ship_status: '已发货' },
    { id: 25, order_no: 'SO-UNKNOWN', grand_total: '', pay_status: '', fulfillment_mode: 'stock' },
  ]
  globalThis.fetch = async url => {
    const path = String(url)
    if (path.includes('/overview')) return response({ customer_id: 8, capabilities: [], operations: {}, assets: [] })
    if (path.includes('/customers')) return response({ customers: [{ id: 8, name: '测试客户' }] })
    if (path.includes('/detail')) return response({ edit_data: { grand_total: '520.00', items: [] } })
    return response({ rows: orders, summary: { orders: orders.length } })
  }
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('订单').click()
    await flush()
    const [stock, closed, due, paid, unknown] = document.querySelectorAll('.fulfillment-orders-table tbody tr')
    assert.match(stock.textContent, /本单无应收/)
    assert.match(stock.textContent, /运费和服务费另结/)
    assert.match(closed.textContent, /已关闭 · 无应收/)
    for (const row of [stock, closed]) {
      assert.equal(row.querySelector('.amount-column').textContent.trim(), '¥ 0.00')
      assert.doesNotMatch(row.textContent, /待核对|未付款|已付款/)
      assert.ok(!row.matches('.order-row-unpaid, .order-row-complete'))
      assert.equal(row.querySelector('.status-unpaid'), null)
    }
    assert.ok(due.matches('.order-row-unpaid'))
    assert.equal(due.querySelector('.status-unpaid').textContent, '未付款')
    assert.ok(paid.matches('.order-row-complete'))
    assert.match(paid.textContent, /已付款/)
    assert.equal(unknown.querySelector('.status-unpaid').textContent, '待核对')
    assert.doesNotMatch(unknown.textContent, /0\.00|本单无应收/)
    closed.querySelector('.actions-inline button').click()
    await flush()
    const drawer = document.querySelector('.order-detail-drawer')
    assert.match(drawer.textContent, /收款：已关闭 · 无应收/)
    assert.match(drawer.textContent, /应收：0\.00/)
    assert.doesNotMatch(drawer.textContent, /应收：520\.00/)
  } finally {
    app.unmount()
    globalThis.fetch = original
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('订单、代发和详情共用账单结清状态，撤销收款后刷新恢复未结清', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const stock = { id: 31, order_no: 'SO-SHIP', grand_total: '.00', pay_status: '', fulfillment_mode: 'stock', portal_service_code: 'direct_ship', ship_status: '已发货', fulfillment_bill_status: 'settled' }
  const goods = { id: 32, order_no: 'SO-GOODS', grand_total: '1128.00', pay_status: '已付款', delivery_mode: 'customer_stock', fulfillment_bill_status: 'settled' }
  globalThis.fetch = async url => {
    const path = String(url)
    if (path.includes('/overview')) return response({ customer_id: 8, capabilities: [], operations: {}, assets: [] })
    if (path.includes('/customers')) return response({ customers: [{ id: 8, name: '测试客户' }] })
    if (path.includes('/detail')) return response({ edit_data: { grand_total: '0.00', items: [] } })
    const rows = path.includes('fulfillment_queue=dispatch') ? [{ ...stock }] : [{ ...stock }, goods]
    return response({ rows, summary: { orders: rows.length } })
  }
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  const orderRows = () => document.querySelectorAll('.fulfillment-orders-table tbody tr')
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('订单').click()
    await flush()
    const [dispatch, purchase] = orderRows()
    assert.equal(purchase.querySelector('.amount-column').textContent.trim(), '¥ 1128.00')
    assert.equal(purchase.querySelector('.order-status-label').textContent, '已结账')
    assert.ok(dispatch.matches('.order-row-complete'))
    assert.doesNotMatch(dispatch.textContent, /本单无应收|另结|待核对/)
    button('代发').click()
    await flush()
    assert.equal(orderRows().length, 1)
    const row = orderRows()[0]
    assert.equal(row.querySelector('.order-status-label').textContent, '已结账')
    assert.equal(row.querySelector('.amount-column').textContent.trim(), '¥ 0.00')
    row.querySelector('.actions-inline button').click()
    await flush()
    const drawer = document.querySelector('.order-detail-drawer')
    assert.match(drawer.textContent, /收款：已结账/)
    assert.doesNotMatch(drawer.textContent, /本单无应收|另结|待核对/)
    drawer.querySelector('.drawer-head button').click()
    stock.fulfillment_bill_status = 'outstanding'
    document.querySelector('.fulfillment-orders-panel .panel-head button').click()
    await flush()
    assert.equal(orderRows()[0].querySelector('.status-unpaid').textContent, '已出账 · 未结清')
  } finally {
    app.unmount()
    globalThis.fetch = original
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('履约订单号、箭头和行空白按需展开同一详情，响应乱序和刷新不串单', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const rows = [
    { id: 81, order_no: 'SO-81', receiver_name: '旧姓名', receiver_address: '旧地址', portal_service_code: 'direct_ship' },
    { id: 82, order_no: 'SO-82', delivery_mode: 'customer_stock' },
  ]
  const detail = {
    customer_id: '8', receiver_name: '收件甲', receiver_phone: '13800000000', receiver_address: '测试市长街二号三楼',
    shipping_amount: '8', grand_total: '58', notes: '外箱贴标',
    items: [{ product_name_snapshot: '水洗豆', bom_spec_name: '227g袋装', qty: '2', unit: '袋',
      unit_price: '25', line_total: '50', logistics_unit_weight_g: 250, logistics_item_weight_g: 500, note: '磨粉' }],
  }
  const calls = []
  let releaseFirst
  globalThis.fetch = async url => {
    const path = new URL(url).pathname
    if (path.includes('/overview')) return response({ customer_id: 8, capabilities: [], operations: {}, assets: [] })
    if (path.includes('/customers')) return response({ customers: [{ id: 8, name: '测试客户' }] })
    if (path.endsWith('/detail')) {
      calls.push(new URL(url))
      if (calls.length === 1) return new Promise(resolve => { releaseFirst = () => resolve(response({ edit_id: 81, edit_data: detail })) })
      if (path.includes('/82/')) return response({ edit_id: 82, edit_data: { ...detail, notes: '留厂单备注' } })
      return response({ edit_id: 81, edit_data: { ...detail, notes: '刷新后备注' } })
    }
    return response({ rows, summary: { orders: 2 } })
  }
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('订单').click()
    await flush()
    assert.equal(calls.length, 0)
    const table = document.querySelector('.fulfillment-orders-table')
    const [first, second] = table.querySelectorAll('.order-link')
    const inline = () => table.querySelector('.inline-detail')
    first.click()
    await flush()
    assert.equal(document.querySelector('.order-detail-drawer'), null)
    assert.equal(calls[0].searchParams.get('lightweight'), '1')
    assert.ok(calls[0].searchParams.has('inline_generation'))
    assert.equal(first.getAttribute('aria-expanded'), 'true')
    assert.equal(inline().getAttribute('aria-busy'), 'true')
    second.closest('tr').querySelector('.inline-toggle').click()
    await flush()
    releaseFirst()
    await flush()
    assert.equal(table.querySelectorAll('.inline-detail').length, 1)
    assert.match(inline().textContent, /留厂库存.*无需发货.*留厂单备注/)
    assert.doesNotMatch(inline().textContent, /收件甲|长街二号|外箱贴标|13800000000/)
    first.closest('tr').querySelector('.amount-column').click()
    await flush()
    assert.equal(calls.length, 2)
    for (const value of ['收件甲', '13800000000', '测试市长街二号三楼', '水洗豆', '227g袋装', '2 袋', '¥25.00', '¥50.00', '本项 500g', '磨粉', '外箱贴标', '¥58.00']) {
      assert.ok(inline().textContent.includes(value), value)
    }
    assert.doesNotMatch(inline().textContent, /旧姓名|旧地址|留厂单备注/)
    first.click()
    await flush()
    assert.equal(inline(), null)
    first.click()
    await flush()
    assert.equal(calls.length, 2)
    document.querySelector('.fulfillment-orders-panel .panel-head button').click()
    await flush()
    assert.equal(inline(), null)
    table.querySelector('.inline-toggle').click()
    await flush()
    assert.equal(calls.length, 3)
    assert.notEqual(calls[0].searchParams.get('inline_generation'), calls[2].searchParams.get('inline_generation'))
    assert.match(inline().textContent, /刷新后备注/)
    button('代发').click()
    await flush()
    assert.equal(inline(), null)
    table.querySelector('.order-link').click()
    await flush()
    assert.equal(calls.length, 4)
    assert.match(inline().textContent, /收件甲/)
    table.querySelector('.actions-inline button').click()
    await flush()
    assert.ok(document.querySelector('.order-detail-drawer'))
    assert.equal(table.querySelectorAll('.inline-detail').length, 1)
  } finally {
    app.unmount()
    globalThis.fetch = original
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('履约客户展开明细不显示内部备注、成本和付款凭证，选择框只影响选择', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const row = { id: 73, order_no: 'SO-73', customer_id: 149, receiver_phone: '客户档案电话' }
  globalThis.fetch = async url => {
    const path = new URL(url).pathname
    if (path.includes('/overview')) return response({ customer_id: 149, capabilities: ['product_order'], operations: {}, assets: [] })
    if (path.endsWith('/detail')) return response({ edit_id: 73, edit_data: {
      customer_id: '149', receiver_name: '快递收件人', receiver_phone: '', receiver_address: '收件地址快照',
      notes: '员工内部备注', express_fee: '内部成本', outsource_total_fee: '1050.00',
      freight: { actual_cost_cents: 200, final_receivable_cents: 300 }, payment_voucher: { id: 77 },
      items: [{ product_name_snapshot: '公开商品', note: '员工行备注', qty: 1, unit_price: '50', line_total: '50' }],
    } })
    return response({ rows: [row], summary: { orders: 1 } })
  }
  const app = createApp(component, { customerAccountActor: true, actor: { account_type: 'channel_customer', permissions: ['customer_processing.read'] } })
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('订单').click()
    await flush()
    const table = document.querySelector('.fulfillment-orders-table')
    table.querySelector('input[type=checkbox]').click()
    await flush()
    assert.equal(table.querySelector('.inline-detail'), null)
    table.querySelector('.order-link').click()
    await flush()
    const inline = table.querySelector('.inline-detail')
    assert.ok(inline)
    assert.equal(inline.closest('td').colSpan, 7)
    assert.match(inline.textContent, /快递收件人.*收件地址快照.*公开商品/)
    assert.doesNotMatch(inline.textContent, /客户档案电话|员工|成本|委外费用|付款凭证/)
  } finally {
    app.unmount()
    globalThis.fetch = original
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('切换客户清空展开状态，前一客户的迟到响应和归属不符的详情都不展示', async () => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const original = globalThis.fetch
  const customer = ref(8)
  let finishOld
  let calls = 0
  globalThis.fetch = async url => {
    const path = new URL(url).pathname
    if (path.includes('/overview')) return response({ customer_id: customer.value, operations: {}, assets: [] })
    if (path.includes('/customers')) return response({ customers: [{ id: 8, name: '甲' }, { id: 9, name: '乙' }] })
    if (path.endsWith('/detail')) {
      calls++
      const old = { edit_data: { customer_id: '8', receiver_name: '旧客户姓名', items: [] } }
      if (calls === 1) return new Promise(resolve => { finishOld = () => resolve(response(old)) })
      if (calls === 2) return response(old)
      return response({ edit_data: { customer_id: '9', receiver_name: '新客户姓名', items: [] } })
    }
    return response({ rows: [{ id: customer.value, order_no: 'SO-' + customer.value }], summary: { orders: 1 } })
  }
  const actor = { basic_auth_admin: true }
  const app = createApp({ render: () => h(component, { customerContextId: customer.value, actor }) })
  app.config.warnHandler = () => {}
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('订单').click()
    await flush()
    button('SO-8').click()
    await flush()
    customer.value = 9
    await flush()
    assert.equal(document.querySelector('.inline-detail'), null)
    button('订单').click()
    await flush()
    button('SO-9').click()
    await flush()
    assert.match(document.querySelector('.inline-detail [role=alert]').textContent, /客户已变化/)
    button('重试').click()
    await flush()
    finishOld()
    await flush()
    const detail = document.querySelector('.inline-detail')
    assert.match(detail.textContent, /新客户姓名/)
    assert.doesNotMatch(detail.textContent, /旧客户姓名/)
    assert.equal(calls, 3)
  } finally {
    app.unmount()
    globalThis.fetch = original
    document.body.innerHTML = '<div id="app"></div>'
  }
})

test('创建器归属一次选择本公司、模板待定或客户，输入搜索词不修改原归属', async t => {
  const { component } = await loadComponent('../components/ProductCreatorCustomerPicker.vue')
  const owner = ref({ owner: 'factory', customer_id: 0 })
  const choices = []
  const options = [{ id: 22, name: '甲客户' }, { id: 19, name: '停用', active: false }, { id: 3, name: '工厂自营' }]
  t.mock.method(globalThis, 'fetch', async () => response({ rows: [{ id: 713, name: '偏远客户', contact: '赵经理' }] }))
  const app = createApp({ render: () => h(component, {
    owner: owner.value.owner, modelValue: owner.value.customer_id, options, allowDeferred: true,
    onOwnerChange: choice => { choices.push(choice); owner.value = choice },
  }) })
  const el = document.createElement('div')
  const choose = async text => {
    const option = [...el.querySelectorAll('[role=option]')].find(item => item.textContent.includes(text))
    assert.ok(option, '未找到 ' + text)
    option.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await flush()
  }
  try {
    app.mount(el)
    await flush()
    const input = el.querySelector('[role=combobox]')
    assert.equal(input.value, '本公司')
    input.dispatchEvent(new Event('focus'))
    await flush()
    assert.deepEqual([...el.querySelectorAll('[role=option] strong')].map(item => item.textContent), ['本公司', '客户（由使用者选择）', '甲客户'])
    await choose('由使用者选择')
    assert.deepEqual(owner.value, { owner: 'customer', customer_id: 0 })
    input.value = '赵经理'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await new Promise(resolve => setTimeout(resolve, 260))
    await flush()
    assert.equal(choices.length, 1)
    await choose('偏远客户')
    assert.deepEqual(owner.value, { owner: 'customer', customer_id: 713 })
    assert.equal(input.value, '偏远客户')
    input.value = '找不到的客户'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    assert.equal(el.querySelector('[role=option]'), null)
    input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' }))
    await flush()
    assert.equal(input.value, '偏远客户')
    el.querySelector('.select-clear').click()
    await flush()
    assert.equal(choices.length, 2)
    await choose('本公司')
    assert.deepEqual(owner.value, { owner: 'factory', customer_id: 0 })
  } finally {
    app.unmount()
  }
})

test('履约运营台即使开通库存托管且员工可写，也只在库存中查询和查看明细', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const paths = []
  t.mock.method(globalThis, 'fetch', async url => {
    const path = new URL(url, window.location.href).pathname
    paths.push(path)
    if (path.endsWith('/overview')) return response({ customer_id: 8, capabilities: ['inventory_custody'],
      assets: [{ item_id: 21, item_name: '寄存成品', inventory_type: 'finished_product', unit: '袋', total_qty: 6 }] })
    return response({ rows: [] })
  })
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    button('库存').click()
    await flush()
    assert.ok(document.querySelector('[aria-label="搜索客户库存"]'))
    assert.equal(button('调整库存'), undefined)
    assert.equal(button('客户来料入库'), undefined)
    assert.ok(!paths.some(path => path.endsWith('/8/options')))
    button('查看明细').click()
    await flush()
    assert.match(document.querySelector('[aria-label="客户库存明细"]').textContent, /寄存成品/)
    assert.ok(paths.some(path => path.endsWith('/8/inventory/ledger')))
  } finally { app.unmount() }
})

test('工厂库存单据调整托管账，隔离客户和类型，检查开通状态和实际提交内容', async t => {
  const { component } = await loadComponent('../views/StockEntriesView.vue')
  const writes = []
  let resolveOld
  const old = new Promise(resolve => { resolveOld = resolve })
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const path = new URL(url, window.location.href).pathname
    if (options.method === 'POST') {
      writes.push([path, JSON.parse(options.body)])
      return response({ item_name: '原料乙', quantity_g: 800, quantity_units: 0 })
    }
    if (path.endsWith('/customers')) return response({ customers: [{ id: 7, name: '甲' }, { id: 8, name: '乙' }, { id: 9, name: '丙' }] })
    if (path.endsWith('/7/overview')) return old
    if (path.endsWith('/9/overview')) return response({ customer_id: 9, capabilities: [] })
    if (path.endsWith('/8/overview')) return response({ customer_id: 8, capabilities: ['inventory_custody'] })
    if (path.endsWith('/options')) return response({ custody_items: [
      { item_type: 'raw_bean', item_id: 19, item_name: path.includes('/8/') ? '原料乙' : '原料甲', spec: 'A' },
      { item_type: 'packaging', item_id: 20, item_name: '包材乙' },
    ] })
    return response({ rows: [] })
  })
  const app = createApp(component, { workspaceMode: 'factory', actor: { permissions: ['stock.write', 'stock.read'] } })
  const drawer = () => document.querySelector('[role="dialog"]')
  async function choose(index, name) {
    const select = drawer().querySelectorAll('.searchable-select')[index]
    select.querySelector('.select-toggle').click()
    await flush()
    const option = [...select.querySelectorAll('[role="option"]')].find(row => row.querySelector('strong').textContent === name)
    assert.ok(option, name)
    option.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await flush()
  }
  async function input(el, value) {
    el.value = value
    el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
    await flush()
  }
  try {
    app.mount(document.querySelector('#app'))
    await flush()
    assert.ok(button('调整库存'))
    button('调整库存').click()
    await flush()
    await choose(0, '甲')
    await choose(0, '乙')
    resolveOld(response({ customer_id: 7, capabilities: ['inventory_custody'] }))
    await flush()
    await choose(1, '原料乙')
    await input(drawer().querySelector('input[type="number"]'), '-200')
    await input(drawer().querySelector('select'), 'packaging')
    assert.equal(button('保存调整').disabled, true)
    await choose(1, '包材乙')
    assert.equal(Number(drawer().querySelector('input[type="number"]').value), 0)
    await choose(0, '丙')
    assert.match(drawer().textContent, /未开通库存托管/)
    assert.equal(button('保存调整'), undefined)
    await choose(0, '乙')
    assert.equal(button('保存调整').disabled, true)
    await choose(1, '原料乙')
    await input(drawer().querySelector('input[type="number"]'), '-200')
    await input(drawer().querySelector('[placeholder="手工调整原因"]'), '清点差额')
    button('保存调整').click()
    button('保存调整').click()
    await flush()
    assert.deepEqual(writes, [['/api/customer-fulfillment/8/custody-adjustments', {
      item_type: 'raw_bean', item_name: '原料乙', spec: 'A', quantity_g_delta: -200, quantity_units_delta: 0, note: '清点差额',
    }]])
    assert.match(drawer().textContent, /已调整.*原料乙/)
    assert.equal(button('保存调整').disabled, true)
  } finally { app.unmount() }
})

const dynamicPlan = {revision:'r-plan',output_operation:'成品装盒',unit:'盒',target_qty:10,ready_qty:6,pending_qty:4,batches:[],nodes:[
  {name:'挂耳包',depth:0,unit:'袋',required:100,available:20,used:20,produce:80,shortage:0,operation:'制袋',owner_type:'customer'},
  {name:'外袋',depth:1,unit:'个',required:80,available:40,used:40,produce:0,shortage:40,operation:'',owner_type:'factory'},
]}
const dynamicQuote = {template_name:'测试协议',version_no:3,total_amount:32,lines:[{fee_name:'制袋＋装盒',unit_price:4,base_quantity:8,billing_unit:'盒',amount:32}]}
function enterQuantity(el,n) { el.value=String(n);el.dispatchEvent(new Event('input',{bubbles:true})) }
for (const grouped of [false, true]) test('PR877 成品目标按当前产品规格试算 ' + (grouped ? '多规格切换' : '单规格 227g'), async t => {
  const { component } = await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const bag = { id: 25, version_id: 42, product_id: 210, bom_spec_id: 32, product_name: '日晒浅烘', output_unit: '袋', spec_name: '227g袋装', output_grams: 230, dynamic_processing: true, roast_required: true }
  const large = { ...bag, id: 26, version_id: 43, bom_spec_id: 33, spec_name: '500g袋装' }
  const product = { product_id: bag.product_id, product_name: bag.product_name, bom_spec_id: grouped ? 0 : bag.bom_spec_id }
  const sent = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    if (String(url).endsWith('work-order-types')) return response({ rows: [bag, large] })
    const body = JSON.parse(init.body)
    if (!body.dynamic_processing) return response({ roast_batch: { capacity_g: [4000], options: [] } })
    sent.push(body)
    return response({ can_submit: true, processing_plan: { ...dynamicPlan, unit: '袋', target_qty: 20, nodes: [] } })
  })
  const app = createApp(component, { base: '/api/customer-processing/internal/41', prefill: { product } })
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  const fieldset = document.querySelector('.type-order fieldset')
  const select = fieldset.querySelector('select')
  for (const spec of grouped ? [bag, large] : [bag]) {
    if (grouped) {
      select.value = String(spec.id)
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await flush()
      assert.equal(select.options[select.selectedIndex].textContent, spec.spec_name + '（袋）')
      assert.equal(fieldset.textContent.split(spec.spec_name).length, 2, '选择器之外不重复展示规格')
    } else {
      assert.equal(select, null)
      assert.match(fieldset.textContent, /产品规格\s*227g袋装.*目标产量（袋）/s)
      button('按烘焙批次').click()
      await flush()
      assert.doesNotMatch(fieldset.textContent, /产品规格/)
      button('按成品目标').click()
      await flush()
      assert.match(fieldset.textContent, /产品规格\s*227g袋装/)
    }
    assert.equal(button('确认下单').disabled, true)
    enterQuantity(fieldset.querySelector('input[type=number]'), 20)
    await flush()
    button('用料试算').click()
    await flush()
    assert.equal(sent.at(-1).bom_spec_id, spec.bom_spec_id)
    assert.equal(sent.at(-1).qty, 20)
    assert.equal(button('确认下单').disabled, false)
  }
})

test('PR877 成品规格缺失时不把配方用量当成规格', async t => {
  const { component } = await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const product = { id: 25, product_id: 210, bom_spec_id: 32, product_name: '日晒浅烘', output_unit: '袋', output_grams: 230, dynamic_processing: true }
  t.mock.method(globalThis, 'fetch', async () => response({ rows: [product] }))
  const app = createApp(component, { base: '/api/customer-processing/internal/41', prefill: { product } })
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  assert.match(document.querySelector('.type-order fieldset').textContent, /产品规格\s*未记录规格/)
})

for (const ready of [0,6,10]) test('PR861 按目标下单，当前可做 '+ready+' 盒时均提交全部数量和试算版本',async t=>{
  const {component}=await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const product={id:25,version_id:42,product_id:210,bom_spec_id:32,bom_variant_id:43,product_name:'组合挂耳',output_unit:'盒',spec_name:'10袋装',dynamic_processing:true,roast_downstream:true}
  const sent=[]
  t.mock.method(globalThis,'fetch',async (url,init)=>{
    if(String(url).endsWith('work-order-types'))return response({rows:[product]})
    sent.push(JSON.parse(init.body))
    const plan={...dynamicPlan,ready_qty:ready,nodes:dynamicPlan.nodes.map(n=>({...n,shortage:ready===10?0:n.shortage}))}
    return String(url).endsWith('/preview') ? response({processing_plan:plan,can_submit:true,materials_ready:ready===10,pricing_quote:dynamicQuote}) : response({request:{id:31}})
  })
  const app=createApp(component,{base:'/api/customer-processing/internal/41',prefill:{product},canReadCharges:true})
  try {
    app.mount(document.querySelector('#app'));await flush()
    assert.ok(document.querySelector('input[type=number]'))
    enterQuantity(document.querySelector('input[type=number]'),10);await flush()
    button('用料试算').click();await flush()
    assert.match(document.body.textContent,/BOM 依赖与库存.*挂耳包.*20 袋.*80 袋.*外袋/s)
    if(ready<10) assert.match(document.body.textContent,/缺 40 个.*库存不足，仍可下单/s)
    else assert.doesNotMatch(document.body.textContent,/库存不足/)
    assert.ok(document.body.textContent.includes('当前可做 '+ready+' / 10 盒'))
    assert.doesNotMatch(document.body.textContent,/齐料部分先安排|自动生成前道工单/)
    assert.match(document.body.textContent,/下单不占用库存.*生产计划核料并安排工单/s)
    assert.match(document.body.textContent,/本单工序.*制袋.*成品装盒.*10 盒/s)
    assert.match(document.body.textContent,/制袋＋装盒.*8 盒.*分摊/s)
    assert.equal(sent[0].dynamic_processing,true)
    assert.equal(sent[0].qty,10)
    assert.equal(sent[0].plan_revision,undefined)
    button('确认下单').click();await flush()
    assert.deepEqual(sent[1],{...sent[0],plan_revision:'r-plan',idempotency_key:sent[1].idempotency_key})
    assert.ok(sent[1].idempotency_key)
  } finally { app.unmount();document.body.innerHTML='<div id="app"></div>' }
})

for (const scope of ['customer','readOnly','employee','close']) test('PR856 工单剩余需求操作与锁价权限 '+scope, async t=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const plan={...dynamicPlan,snapshot_qty:4,ready_qty:0,batches:[{qty:6,request_no:'PJ-B1',status:'planned'}]}
  const order={id:31,request_no:'PJ-PARENT',status:'awaiting_materials',actual_inbound_qty:3,pricing_quote:dynamicQuote,processing_plan:plan}
  const calls=[]
  t.mock.method(globalThis,'fetch',async (url,init)=>{
    const path=String(url)
    if(path.endsWith('/processing-requests/31'))return response({request:order})
    if(init.method!=='POST')return response({rows:[order]})
    const body=JSON.parse(init.body);calls.push({path,body})
    if(calls.length===1 && scope==='employee')throw Error('测试网络中断')
    return response({request:{...order,processing_plan:{...plan,pending_qty:0}}})
  })
  const app=createApp(component,{customerContextId:41,portalPage:'customerProcessing',embedded:true,
    customerAccountActor:scope==='customer',canManageRequests:scope!=='readOnly',canReadCharges:scope==='employee',viewParams:{processing_request_id:31}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const drawer=document.querySelector('.processing-detail-drawer')
    assert.match(document.querySelector('tr.clickable-row').textContent,/目标 10 盒/)
    assert.match(drawer.textContent,/待补料.*待安排 4 盒.*PJ-B1.*6 盒.*已排产.*本单工序.*成品装盒.*4 盒/s)
    assert.match(drawer.textContent,/累计入库 3 盒/)
    if (scope==='employee') assert.match(drawer.textContent,/已锁价.*制袋＋装盒/s)
    else assert.doesNotMatch(drawer.textContent,/测试协议|¥/)
    assert.equal(button('重新核料并安排'),undefined)
    assert.equal(button('确认安排'),undefined)
    assert.match(drawer.textContent,/生产计划核料并安排工单/)
    if(scope==='customer'||scope==='readOnly') {
      assert.equal(button('结束剩余需求'),undefined)
      return
    }
    if(scope==='close'){
      button('结束剩余需求').click();await flush()
      assert.equal(calls.length,0)
      assert.match(drawer.textContent,/释放/)
      button('确认结束').click();await flush()
      assert.ok(calls[0].path.endsWith('/internal/41/processing-requests'))
      assert.deepEqual(calls[0].body,{pending_request_id:31,plan_revision:'r-plan',close_pending:true,idempotency_key:calls[0].body.idempotency_key})
      assert.ok(calls[0].body.idempotency_key)
      return
    }
    button('结束剩余需求').click();await flush()
    button('确认结束').click();await flush()
    assert.match(drawer.textContent,/测试网络中断/)
    button('确认结束').click();await flush()
    assert.equal(calls.length,2)
    assert.deepEqual(calls[1],calls[0])
    assert.equal(calls[0].body.close_pending,true)
    assert.equal(button('结束剩余需求'),undefined)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('PR856 已结束余量且可在客户权限内按批次核对工单并返回原需求', async t=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const plan={...dynamicPlan,ready_qty:0,pending_qty:0,closed_qty:4,batches:[{id:32,qty:6,request_no:'PJ-B1',status:'completed'}]}
  const order={id:31,request_no:'PJ-PARENT',processing_plan:plan}
  t.mock.method(globalThis,'fetch',async url=>{
    const path=String(url)
    if(path.endsWith('/portal/processing-requests/31'))return response({request:order})
    if(path.endsWith('/portal/processing-requests/32'))return response({request:{id:32,request_no:'PJ-B1',work_order_type_name:'本批装盒'}})
    return response({rows:[order]})
  })
  const app=createApp(component,{customerContextId:41,portalPage:'customerProcessing',embedded:true,
    customerAccountActor:true,canManageRequests:true,viewParams:{processing_request_id:31}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const drawer=document.querySelector('.processing-detail-drawer')
    assert.match(drawer.textContent,/已结束 4 盒/)
    button('PJ-B1').click();await flush()
    assert.match(drawer.textContent,/本批装盒/)
    button('返回加工订单').click();await flush()
    assert.match(drawer.textContent,/已结束 4 盒/)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('PR856 两份客户手册覆盖按规格试算、库存抵扣与分批查单，工厂侧明确关闭权限',()=>{
  for (const page of ['CUSTOMER_PORTAL','CUSTOMER_FULFILLMENT']) {
    const source=fs.readFileSync(new URL('../../../docs/OP_MANUAL_'+page+'.md',import.meta.url),'utf8')
    for (const label of ['按成品目标','按烘焙批次','BOM 依赖与库存','库存抵扣','待安排','已锁价','分摊']) {
      assert.ok(source.includes(label),page+' 缺少 '+label)
    }
    for(const label of ['确认下单','生产计划','加工订单','不占用库存']) assert.ok(source.includes(label),page+' 缺少 '+label)
    if(page==='CUSTOMER_FULFILLMENT') {
      for(const label of ['结束剩余需求','确认结束','待安排客户订单','核对物料']) assert.ok(source.includes(label),page+' 缺少 '+label)
      assert.doesNotMatch(source,/重新核料并安排|系统先安排齐料的部分/)
    } else assert.doesNotMatch(source,/工单 → 新建工单/)
  }
})


test('PR856 目标试算缺版本禁用提交，切换烘焙后旧响应不能覆盖新模式', async t => {
  const {component}=await loadComponent('../components/ProcessingTypeOrderForm.vue')
  const product={id:25,version_id:42,product_id:210,bom_spec_id:32,product_name:'组合挂耳',output_unit:'盒',spec_name:'10袋装',dynamic_processing:true,roast_required:true}
  let stale,first=true
  const requests=[]
  t.mock.method(globalThis,'fetch',async (url,init)=>{
    if(String(url).endsWith('work-order-types'))return response({rows:[product]})
    const body=JSON.parse(init.body)
    requests.push(body)
    if(!body.dynamic_processing)return response({can_submit:false,roast_batch:{capacity_g:[4000],options:[]}})
    if(first){
      first=false
      return response({can_submit:true,processing_plan:{...dynamicPlan,revision:''}})
    }
    return new Promise(resolve=>{stale=()=>resolve(response({can_submit:true,processing_plan:dynamicPlan}))})
  })
  const app=createApp(component,{base:'/api/customer-processing/internal/41',prefill:{product}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    enterQuantity(document.querySelector('input[type=number]'),10);await flush()
    button('用料试算').click();await flush()
    assert.equal(button('确认下单').disabled,true)
    button('用料试算').click();await flush()
    button('按烘焙批次').click();await flush()
    assert.match(document.body.textContent,/烘焙数量/)
    assert.equal(requests.at(-1).dynamic_processing,undefined)
    stale();await flush()
    button('按成品目标').click();await flush()
    assert.doesNotMatch(document.body.textContent,/BOM 依赖与库存/)
    assert.equal(button('确认下单').disabled,true)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})


test('PR856 齐料直接安排显示已排产且不能跳转自身，独立子批次也可核对锁价',async t=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const plan={...dynamicPlan,pending_qty:0,batches:[{id:31,qty:10,request_no:'PJ-31',status:'planned'}]}
  const order={id:31,request_no:'PJ-31',status:'planned',work_order_type_name:'成品装盒',processing_plan:plan}
  const child={id:32,request_no:'PJ-32',status:'planned',work_order_type_name:'成品装盒',pricing_quote:{...dynamicQuote,dynamic_processing:true}}
  t.mock.method(globalThis,'fetch',async url=>{
    const path=String(url)
    if(path.endsWith('/processing-requests/31'))return response({request:order})
    if(path.endsWith('/processing-requests/32'))return response({request:child})
    return response({rows:[order,child]})
  })
  const app=createApp(component,{customerContextId:41,portalPage:'customerProcessing',embedded:true,
    customerAccountActor:true,canReadCharges:true,viewParams:{processing_request_id:31}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const drawer=document.querySelector('.processing-detail-drawer')
    assert.match(drawer.querySelector('.portal-head').textContent,/已排产/)
    assert.equal(drawer.querySelector('.batch button'),null)
    button('关闭').click();await flush()
    button('PJ-32').click();await flush()
    assert.match(document.querySelector('.processing-detail-drawer').textContent,/已锁价.*制袋＋装盒.*分摊/s)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('PR861 齐料首批完工少入库后可关闭待补，履约不再安排',async t=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const plan={...dynamicPlan,pending_qty:1,batches:[{id:31,qty:10,actual_qty:9,request_no:'PJ-31',status:'completed'}]}
  const order={id:31,request_no:'PJ-31',status:'awaiting_materials',actual_inbound_qty:9,processing_plan:plan}
  const writes=[]
  t.mock.method(globalThis,'fetch',async (url,init)=>{
    const path=String(url)
    if(path.endsWith('/processing-requests/31'))return response({request:order})
    if(init.method!=='POST')return response({rows:[order]})
    assert.ok(path.endsWith('/internal/41/processing-requests'))
    writes.push(JSON.parse(init.body))
    return response({...order,status:'completed',processing_plan:{...plan,pending_qty:0,closed_qty:1}})
  })
  const app=createApp(component,{customerContextId:41,portalPage:'customerProcessing',embedded:true,
    canManageRequests:true,viewParams:{processing_request_id:31}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const drawer=document.querySelector('.processing-detail-drawer')
    assert.match(drawer.querySelector('.batch').textContent,/计划 10 盒.*实际入库 9 盒.*已完工/s)
    assert.match(drawer.textContent,/全单合计待安排 1 盒/)
    assert.equal(button('重新核料并安排'),undefined)
    button('结束剩余需求').click();await flush()
    assert.equal(writes.length,0)
    button('确认结束').click();await flush()
    assert.deepEqual(writes[0],{pending_request_id:31,plan_revision:'r-plan',close_pending:true,idempotency_key:writes[0].idempotency_key})
    assert.ok(writes[0].idempotency_key)
    assert.match(drawer.textContent,/已结束 1 盒.*实际入库 9 盒/s)
    assert.doesNotMatch(drawer.textContent,/少于计划|合计待安排|结束剩余需求/)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('PR856 补做完成后不再提示缺口，零入库与未提供实际量区分',async()=>{
  const {component}=await loadComponent('../components/ProcessingPlanSummary.vue')
  const plan={...dynamicPlan,pending_qty:0,batches:[
    {qty:1,actual_qty:0,request_no:'PJ-31',status:'completed'},
    {qty:10,actual_qty:10,request_no:'PJ-32',status:'completed'},
    {qty:1,request_no:'PJ-33',status:'completed'},
  ]}
  const app=createApp(component,{snapshot:true,plan})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const rows=document.querySelectorAll('.batch')
    assert.match(rows[0].textContent,/计划 1 盒.*实际入库 0 盒/s)
    assert.match(rows[1].textContent,/计划 10 盒.*实际入库 10 盒/s)
    assert.doesNotMatch(rows[2].textContent,/实际入库 0 盒/)
    assert.doesNotMatch(document.body.textContent,/少于计划|合计待安排/)
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('PR861 固定整批订单显示各项数量和预估费用，避免把各项入库量加成批数或误作动态锁价',async t=>{
  const {component}=await loadComponent('../views/CustomerProcessingPortalView.vue')
  const plan={...dynamicPlan,fixed_batch:true,unit:'批',target_qty:1,pending_qty:1,ready_qty:0}
  const order={id:45,request_no:'PJ-45',status:'awaiting_materials',processing_plan:plan,pricing_quote:dynamicQuote,
    actual_inbound_qty:3,items:[
      {id:1,product_name:'包装豆',qty:8,inventory_unit:'袋',actual_inbound_qty:1},
      {id:2,product_name:'挂耳',qty:5,inventory_unit:'盒',actual_inbound_qty:2},
    ]}
  t.mock.method(globalThis,'fetch',async url=>String(url).endsWith('/processing-requests/45') ? response({request:order}) : response({rows:[order]}))
  const app=createApp(component,{customerContextId:41,portalPage:'customerProcessing',embedded:true,canReadCharges:true,canManageRequests:true,viewParams:{processing_request_id:45}})
  try {
    app.mount(document.querySelector('#app'));await flush()
    const drawer=document.querySelector('.processing-detail-drawer')
    assert.match(drawer.textContent,/待安排 1 批.*预计加工费.*测试协议/s)
    assert.doesNotMatch(drawer.textContent,/已锁价|分摊|累计入库 3 批/)
    assert.match(drawer.textContent,/申请 8 袋 · 已入库 1 袋.*申请 5 盒 · 已入库 2 盒/s)
    assert.equal(button('重新核料并安排'),undefined)
    assert.ok(button('结束剩余需求'))
  } finally {app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('未出账从完整账目取工序选项，按独立加工费筛选、清除勾选且留在客户费用',async t=>{
  const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
  const goods={id:'goods',charge_type:'order_goods',source_no:'SO-1',source_type:'order',source_id:7,due_cents:80}
  const job={id:'wo1',source_type:'processing_work_order',source_id:99,source_no:'PJ-3',charge_type:'processing_work',description:'装盒组合',confirmation_status:'pending_billing',display_amount_cents:1300,processing:{work_order_no:'WO-99'}}
  let finishFilter, finishPreview
  const filter='processing_work:4:装盒组合'
  const fee_options=[{value:'order_goods'},{value:'processing_work'},{value:filter,label:'包装 · 装盒组合'}]
  const calls=[]
  t.mock.method(globalThis,'fetch',async url=>{
    const {pathname,searchParams}=new URL(url,window.location.origin)
    if(pathname.endsWith('/settlements/preview')){
      await new Promise(resolve=>{finishPreview=resolve})
      return response({customer_name:'失效预览',lines:[],total_amount_cents:80})
    }
    if(pathname.endsWith('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement'],fees:[{fee_type:'unrelated',fee_name:'历史旧费'}]})
    if(pathname.endsWith('/billing/unbilled')){
      const type=searchParams.get('fee_type')
      calls.push(type)
      if(searchParams.has('date_from'))return response({fee_options:[{value:'order_goods'}],rows:type?[]:[goods],total:type?0:1,selectable_total:type?0:1})
      if(type)await new Promise(resolve=>{finishFilter=resolve})
      return response({fee_options,rows:type?[job]:[goods],total:type?1:2,selectable_total:type?0:1,processing_cents:1300,fulfillment_cents:type?0:80})
    }
    return response({rows:[],customers:[]})
  })
  const app=createApp(component,{customerContextId:8,actor:{basic_auth_admin:true}})
  app.config.warnHandler=()=>{}
  const events=[]
  const onNavigate=e=>events.push(e.detail)
  window.addEventListener('kferp:navigate-view',onNavigate)
  try{
    app.mount(document.querySelector('#app'));await flush();button('费用').click();await flush()
    const select=document.querySelector('.billing-filters select')
    assert.deepEqual([...select.options].map(o=>o.textContent),['全部费用类型','订单款项','代加工','包装 · 装盒组合'])
    assert.match(document.querySelector('.billing-workspace').textContent,/待出账合计.*13\.80/)
    document.querySelector('.billing-table tbody input').click();await flush()
    button('履约出账（1）').click();await flush()
    select.value=filter;select.dispatchEvent(new Event('change'));await flush()
    assert.equal(calls.at(-1),filter)
    assert.equal(document.querySelector('.billing-table tbody input'),null)
    assert.doesNotMatch(document.querySelector('.billing-workspace').textContent,/13\.80/)
    finishFilter();finishPreview();await flush()
    assert.equal(document.querySelector('.billing-preview'),null)
    assert.match(document.querySelector('.billing-table').textContent,/装盒组合/)
    assert.equal(select.options.length,4)
    assert.ok(document.querySelector('.billing-table thead input').disabled)
    assert.ok(button('履约出账').disabled)
    assert.match(document.querySelector('.billing-workspace').textContent,/加工费.*13\.00/)
    assert.equal(button('代加工账单'), undefined)
    assert.equal(events.length,0)
    button('当月').click();await flush()
    assert.equal(select.value,'')
    assert.equal(calls.at(-1),null)
    assert.equal(select.options.length,2)
  }finally{
    window.removeEventListener('kferp:navigate-view',onNavigate)
    app.unmount();document.body.innerHTML='<div id="app"></div>'
  }
})

test('已出账日期排序同步导出、PDF 预览和竖版印章，缺日期置底且同日保序', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const bill = {
    batch_id: 11, customer_id: 8, settlement_no: 'CB-11', customer_name: '测试客户',
    period_from: '2026-10-01', period_to: '2026-10-31', total_amount_cents: 106200, adjustment_cents: 103200, current_due_amount_cents: 3000,
    lines: ['', '2026-10-08', '2026-10-01', '2026-10-08'].map((occurred_at, id) => ({
      id: id + 1, charge_type: 'shipping', source_no: 'SF-' + id, occurred_at, amount_cents: 1000, due_cents: 1000,
      detail: { order_id: id + 10, cargo_source: '出账快照', cargo: [{ name: '货物' + id, spec: '100g', quantity: '3', unit: '包' }] },
    })),
  }
  bill.lines[0] = { id: 1, source_no: 'SO-0', charge_type: 'order_goods', source_type: 'order', source_id: 37,
    receivable_cents: 0, adjustment_cents: 103200, amount_cents: 103200, due_cents: 0 }
  const requests = []
  const settings = { seal_asset_id: 1, placements: [], layout_notice: '旧横版已换为 A4 竖版，请核对盖章位置' }
  t.mock.method(globalThis,'fetch', async (url, init = {}) => {
    const { pathname: path, searchParams } = new URL(url)
    requests.push({ path, searchParams, init })
    if (path.endsWith('/overview')) return response({ customer_id: 8, customer_name: '测试客户', capabilities: ['settlement'], operations:{}, assets:[] })
    if (path.endsWith('/customers')) return response({ customers:[{ id:8, name:'测试客户' }] })
    if (path.endsWith('/billing/bills')) return response({ rows:[bill], total:1 })
    if (path.endsWith('/billing/bills/11')) return response(bill)
    if (path.endsWith('/pdf-settings')) return response(init.method === 'PUT' ? JSON.parse(init.body) : settings)
    if (path.endsWith('/seals')) return response({ rows:[{id:1, url:'test.png'}] })
    if (/\.(png|pdf|xlsx)$/.test(path)) return new Response(new Blob(['test']))
    return response({ rows:[], modes:[] })
  })
  t.mock.method(window.HTMLAnchorElement.prototype, 'click', () => {})
  const app = createApp(component, { customerContextId:8, actor:{basic_auth_admin:true} })
  app.config.warnHandler=()=>{}
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  await flush()
  for (const label of ['费用', '已出账', '费用明细']) { button(label).click(); await flush() }
  assert.match(document.querySelector('.issued-list td[data-label="出账金额"]').textContent, /1062.00.*已冲减 ¥1032.00/)
  const drawer = document.querySelector('.billing-bill-drawer')
  const numbers = () => [...drawer.querySelectorAll('.line-summary .source')].map(cell=>cell.textContent)
  assert.deepEqual(numbers(), ['SF-2','SF-1','SF-3','SO-0'])
  assert.match(drawer.querySelector('.billing-bill-summary').textContent, /原出账 ¥1062.00.*已冲减 ¥1032.00.*已收 ¥0.00.*未收 ¥30.00/)
  assert.match(drawer.querySelectorAll('.line-summary')[3].textContent, /1032.00.*已冲减 ¥1032.00.*0.00.*0.00/)
  assert.equal(requests.find(req=>req.path.endsWith('/bills/11')).searchParams.get('order_date_sort'),'asc')
  assert.match(drawer.textContent, /旧横版已换为 A4 竖版/)
  drawer.querySelector('.disclosure button').click(); await flush()
  assert.match(drawer.textContent, /订单货物.*货物2.*100g.*3包/)
  assert.doesNotMatch(drawer.textContent, /原单当前信息/)
  button('倒序').click(); await flush()
  assert.deepEqual(numbers(), ['SF-1','SF-3','SF-2','SO-0'])
  assert.match(drawer.querySelectorAll('tbody')[2].textContent, /订单货物.*货物2/, '换序后展开状态跟随原行')
  const preview = new URL(drawer.querySelector('[data-preview-url]').dataset.previewUrl, 'https://example.test')
  assert.equal(preview.searchParams.get('order_date_sort'), 'desc')
  assert.equal(preview.searchParams.get('unstamped'), '1')
  assert.equal(requests.findLast(req=>req.path.endsWith('/pdf-settings')).searchParams.get('order_date_sort'),'desc')
  assert.equal(requests.filter(req => req.init.method === 'PUT').length, 0)
  drawer.querySelector('.billing-seal-pages input').click()
  await flush()
  t.mock.method(window, 'confirm', () => false)
  button('正序').click(); await flush()
  assert.equal(button('倒序').getAttribute('aria-pressed'), 'true', '用户取消后保留当前公章草稿与顺序')
  button('保存公章设置').click(); await flush()
  const saved = requests.find(req => req.init.method === 'PUT')
  assert.equal(saved.searchParams.get('order_date_sort'), 'desc')
  const {layout_version, placements} = JSON.parse(saved.init.body)
  assert.equal(layout_version, 2)
  const { page_number, x, y, width, height } = placements[0]
  assert.deepEqual([page_number, x, y, width, height], [1, 452, 18, 108, 108])
  for (const label of ['导出费用 Excel', '下载费用 PDF', '下载分享图片']) { button(label).click(); await flush() }
  const files = requests.filter(req => /\.(png|pdf|xlsx)$/.test(req.path))
  assert.equal(files.length,3)
  assert.ok(files.every(req => req.searchParams.get('order_date_sort') === 'desc' && !req.searchParams.has('unstamped')))
  button('正序').click(); await flush()
  assert.deepEqual(numbers(), ['SF-2','SF-1','SF-3','SO-0'])
})

for (const mode of ['unbilled', 'preview', 'issued']) test(mode + ' 库存代发明细只列地址和货物名称规格，费用仍单列', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const detail = {
    order_id: 5, order_no: 'SO-5', fulfillment_mode: 'stock', receiver_address: '测试地址',
    shipments: [{ tracking_no: 'SF-5', shipped_at: '2026-12-27', settlement_weight_kg: '11' }],
    discount_cents: 100, other_fee_cents: 500, other_fee_note: '礼盒',
    items: [{ item_name: '历史拼配', spec: '227g', qty: '24', unit: '袋', unit_price: '43.00', line_total: '1032.00' }],
  }
  const service = { mode: 'stock', fixed_fee_cents: 300, service_fee_cents: 300, pricing_source: 'current' }
  const lines = [
    { id: 1, charge_type: 'order_goods', source_type: 'order', source_no: 'SO-5', detail, adjustment_cents: 103200 },
    { id: 2, charge_type: 'direct_ship_service', source_type: 'customer_fee_item', source_no: 'SO-5',
      receivable_cents: 300, amount_cents: 300, due_cents: 300, service_fee: service,
      detail: { ...detail, service_fee: service, cargo: [
        { name: '春日（454g袋装）', spec: '454g袋装', quantity: '24', unit: '袋' },
        { name: '日晒', spec: '100g', quantity: '4', unit: '袋' },
      ] } },
    { id: 3, charge_type: 'shipping', source_type: 'customer_fee_item', source_no: 'SF-5', detail },
  ]
  const app = createApp(component, { mode, lines, chargeTypeLabel: type => type })
  app.mount('#app')
  t.after(() => app.unmount())
  if (mode !== 'preview') {
    for (const toggle of document.querySelectorAll('.billing-table button[aria-expanded]')) toggle.click()
    await nextTick()
  }
  const table = document.querySelector('.billing-table')
  const rows = [...table.querySelectorAll('.line-detail')]
  assert.equal(rows.length, mode === 'issued' ? 3 : 1)
  if (mode === 'issued') {
    assert.match(rows[0].textContent, /收货地址：测试地址.*订单货物.*历史拼配.*227g/)
    assert.match(table.querySelector('.line-summary').textContent, /已冲减 ¥1032.00/)
  }
  const cargo = rows[mode === 'issued' ? 1 : 0].textContent
  assert.match(cargo, /收货地址：测试地址.*订单货物.*春日（454g袋装）.*日晒.*100g/)
  assert.doesNotMatch(cargo, /历史拼配|454g.*454g/)
  for (const row of rows) {
    assert.doesNotMatch(row.textContent, /数量|24袋|4袋|单价|43.00|金额|1032.00|优惠|礼盒|发货时间|运单号|SF-5|寄件重量|固定费|¥/)
  }
  assert.match(table.textContent, /direct_ship_service.*3\.00/)
  for (const fee of table.querySelectorAll('.order-fee')) assert.doesNotMatch(fee.textContent, /运单号|SF-5|固定费/)
})

test('出账预览展示代发订单货物，商品名已含完整规格时不重复、不展示货物金额', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const lines = [{ id: 7, charge_type: 'shipping', source_no:'SF-7', detail: {
    order_id: 5, order_no:'SO-5', cargo: [
      { name: '咖啡豆（454g袋装）', spec: '454g袋装', quantity: '1', unit: '袋' },
      { name: '意式拼配', spec: '227g', quantity: '3', unit: '包' },
    ],
  } }]
  const app = createApp(component, { lines, mode:'preview', chargeTypeLabel: () => '运费' })
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  const detail = document.querySelector('.line-detail').textContent
  assert.match(detail, /订单货物.*咖啡豆（454g袋装）.*1袋.*意式拼配.*227g.*3包/)
  assert.equal(detail.split('454g').length, 2)
  assert.doesNotMatch(detail, /单价|金额|订单优惠/)
})

test('包装不单独收费仍可核对成品和实产，改费与预览仅处理原计费工单', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const roast = {
    id: 'roast', source_id: 192, description: '烘焙费', display_amount_cents: 15620,
    processing: { work_order_no: 'WO-272', template_version_id: 2, product_name: '咖啡豆半成品', product_quantity: 11.644,
      product_unit: 'kg', operation_name: '咖啡烘焙+除石', basis: 'actual_input_kg', base_quantity: 14.2, billing_unit: 'kg', unit_price: 11 }
  }
  const group = {
    ...roast, source_no: 'PJ-1', charge_type: 'processing_work', confirmation_status: 'pending_billing',
    processing_items: [roast], processing_total_cents: 15620,
    processing_outputs: [
      { work_order_id: 188, work_order_no: 'WO-267', product_name: '卡蒂姆中深烘', spec_name: '227g袋装',
        operation_name: '包装', quantity: 50, unit: '袋', uncharged: true },
      { work_order_id: 189, work_order_no: 'WO-268', product_name: '拼配', spec_name: '10袋装',
        operation_name: '装盒', quantity: 3, unit: '盒', batch_no: 'PJ-2', uncharged: true },
    ]
  }
  let preview, edit
  const app = createApp(component, { lines: [group], mode: 'unbilled', canBill: true, chargeTypeLabel: () => '代加工',
    onPreviewWork: works => { preview = works }, onEditWork: work => { edit = work } })
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  const summary = document.querySelector('.line-summary').textContent
  assert.match(summary, /卡蒂姆中深烘.*227g袋装.*50\s*袋.*拼配.*10袋装.*3\s*盒/)
  assert.match(summary, /咖啡烘焙\+除石.*包装.*装盒.*¥156\.20/)
  button('展开').click(); await flush()
  const detail = document.querySelector('.line-detail')
  assert.match(detail.textContent, /咖啡豆半成品.*11\.644 kg.*WO-272.*14\.2 kg × ¥11.*¥156\.20/)
  assert.match(detail.textContent, /包装.*卡蒂姆中深烘.*227g袋装.*50\s*袋.*WO-267.*不单独收费/)
  assert.match(detail.textContent, /装盒.*拼配.*10袋装.*3\s*盒.*WO-268.*PJ-2.*不单独收费/)
  assert.equal(detail.querySelectorAll('button').length, 1)
  button('修改费用').click()
  assert.equal(edit.id, 192)
  button('预览出账').click()
  assert.deepEqual(preview.map(work => [work.id, work.total]), [[192, 15620]])
})

test('包装收费时仅补工单规格，缺失实产和规格时不推算', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const item = { id: 'box', source_id: 17, description: '装盒费', display_amount_cents: 1200, outside_filter: true,
    processing: { work_order_no: 'WO-17', product_name: '挂耳咖啡', product_quantity: 3, product_unit: '盒', operation_name: '装盒' } }
  const group = {
    ...item, source_no: 'PJ-9', charge_type: 'processing_work', processing_items: [item], processing_total_cents: 1200,
    processing_outputs: [
      { work_order_id: 17, work_order_no: 'WO-17', product_name: '挂耳咖啡', spec_name: '10袋装', quantity: 3, unit: '盒' },
      { work_order_id: 18, work_order_no: 'WO-18', product_name: '咖啡豆', uncharged: true },
      { work_order_id: 19, work_order_no: 'WO-19', product_name: '拼配1250g', spec_name: '250g', quantity: 0, unit: '袋', uncharged: true },
    ]
  }
  const app = createApp(component, { lines: [group], mode: 'unbilled', chargeTypeLabel: () => '代加工' })
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  button('展开').click(); await flush()
  const detail = document.querySelector('.line-detail').textContent
  assert.match(detail, /整单 ¥12\.00.*挂耳咖啡.*10袋装.*3\s*盒.*WO-17.*装盒费/)
  assert.equal(detail.match(/挂耳咖啡/g).length, 1)
  assert.match(detail, /咖啡豆.*规格未记录.*数量未记录.*WO-18/)
  assert.match(detail, /拼配1250g · 250g × 0袋/)
  assert.equal(detail.match(/不单独收费/g).length, 2)
})

function legacyFlow() {
  const common = { flow_work_order_id: 267, template_version_id: 12, version_no: 2, batch_no: 'PJ-9' }
  const roast = { ...common, work_order_no: 'WO-272', product_name: '半成品', product_quantity: 11.644, product_unit: 'kg',
    operation_name: '咖啡烘焙+除石', basis: 'actual_input_kg', base_quantity: 14.2, billing_unit: 'kg', unit_price: 11, rule_id: 7 }
  const pack = { ...common, work_order_id: 267, work_order_no: 'WO-267', product_name: '卡蒂姆', spec_name: '227g袋装',
    operation_name: '包装', quantity: 50, unit: '袋', uncharged: true }
  return {
    id: 'flow', source_no: 'PJ-1', charge_type: 'processing_work', confirmation_status: 'pending_billing',
    processing_items: [{ id: 'roast', source_id: 272, description: '烘焙费', display_amount_cents: 15620, processing: roast }],
    processing_outputs: [pack], processing_total_cents: 15620, display_amount_cents: 15620,
  }
}

async function mountLegacyFlow(t, group, modifyPreview = () => {}) {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const calls = []
  t.mock.method(globalThis, 'fetch', async (url, init = {}) => {
    const { pathname } = new URL(url, window.location.origin)
    if (pathname.endsWith('/overview')) return response({ customer_id: 8, customer_name: '测试客户', capabilities: ['settlement'] })
    if (pathname.endsWith('/billing/unbilled')) return response({ fee_options: [{value:'processing_work'}], rows: [group], total: 1 })
    if (!init.body) return response({ rows: [] })
    const body = JSON.parse(init.body)
    calls.push({ pathname, body })
    if (pathname.endsWith('/confirm')) return response({ result: { settlement_no: 'CPB-1' } })
    const lines = [{ work_order_id: 272, rule_id: 7, fee_name: '烘焙费', operation_name: '咖啡烘焙+除石', amount: 156.20 }]
    if (body.mode === 'latest' || !group.processing_outputs[0].uncharged) {
      lines.push({ work_order_id: 267, rule_id: 7, fee_name: '包装费', operation_name: '包装', amount: 25 })
    }
    const preview = {
      customer_id: 8, template_version_id: 12, template_version_no: body.mode === 'latest' ? 3 : 2, template_name: '测试模板',
      preview_hash: body.mode || 'issue', total_amount: lines.length === 2 ? 181.20 : 156.20, lines,
      work_orders: (body.work_order_ids || [body.work_order_id]).map(work_order_id => ({ work_order_id })),
    }
    modifyPreview(preview)
    return response({ preview })
  })
  const app = createApp(component, { actor: {basic_auth_admin:true}, customerContextId: 8, viewParams: {tab:'fees'} })
  app.config.warnHandler = () => {}
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  app.mount('#app')
  await flush()
  button('展开').click(); await flush()
  return calls
}

test('关联旧工单以成品为标题串联实产和免费包装，统一按最新模板补费、改金额，普通出账仅包含已计费工单', async t => {
  const calls = await mountLegacyFlow(t, legacyFlow())
  const detail = document.querySelector('.line-detail')
  assert.equal(detail.querySelectorAll('.work-stage').length, 1)
  assert.match(detail.querySelector('header').textContent, /卡蒂姆.*227g袋装.*50袋.*PJ-9.*V2/)
  const stages = [...detail.querySelectorAll('ol .stage')]
  assert.equal(stages.length, 2)
  assert.match(stages[0].textContent, /1咖啡烘焙\+除石.*WO-272.*14\.2 kg.*156\.20/)
  assert.match(stages[1].textContent, /2包装.*WO-267.*不单独收费/)
  assert.equal(detail.querySelectorAll('button').length, 1)
  button('修改费用').click(); await flush()
  const dialog = document.querySelector('.processing-editor')
  const scope = { customer_id: 8, work_order_id: 267, work_order_ids: [267,272] }
  assert.deepEqual(calls[0].body, { ...scope, mode: 'manual' })
  assert.match(dialog.textContent, /WO-272.*烘焙费.*WO-267.*不单独收费.*按最新模板更新/)
  assert.equal(dialog.querySelectorAll('input').length, 1)
  button('按最新模板更新').click(); await flush()
  assert.deepEqual(calls[1].body, { ...scope, mode: 'latest' })
  assert.match(dialog.textContent, /V3.*181\.20.*WO-267.*包装费/)
  const pack = dialog.querySelector('[aria-label="包装费金额"]')
  enterQuantity(pack, '12.123')
  enterQuantity(dialog.querySelector('textarea'), '包装费协商')
  await flush()
  assert.ok(button('保存费用').disabled)
  enterQuantity(pack, '12.50'); await flush()
  assert.equal(dialog.querySelector('[aria-label="烘焙费金额"]').value, '156.20')
  assert.match(dialog.textContent, /168\.70.*差额 \+12\.50/)
  button('保存费用').click(); await flush()
  assert.deepEqual(calls[2].body, {
    ...scope, mode: 'latest', preview_hash: 'latest', reason: '包装费协商',
    lines: [{work_order_id: 267, rule_id: 7, amount_cents: 1250}],
  })
  // The mock intentionally keeps the old (free packaging) snapshot for ordinary issue.
  button('预览出账').click(); await flush()
  assert.deepEqual(calls[3].body.work_order_ids, [272])
  button('确认加工出账').click(); await flush()
  assert.deepEqual(calls[4].body.work_order_ids, [272])
})

function pricedLegacyFlow() {
  const group = legacyFlow()
  const pack = group.processing_outputs[0]
  pack.uncharged = false
  group.processing_items.unshift({ id: 'pack', source_id: 267, description: '包装费', display_amount_cents: 2500,
    processing: { ...pack, rule_id: 7, basis: 'actual_units', base_quantity: 50, billing_unit: '袋', unit_price: 0.5 } })
  group.processing_items[1].outside_filter = true
  group.processing_total_cents = 18120
  group.display_amount_cents = 2500
  return group
}

test('关联旧工单按上游在前展示收费工序，按工单和规则区分同一规则的手动改费', async t => {
  const calls = await mountLegacyFlow(t, pricedLegacyFlow())
  assert.equal(document.querySelector('.stage-trail').textContent, '咖啡烘焙+除石 → 包装')
  assert.match(document.querySelector('.line-detail').textContent, /筛中金额 ¥25\.00.*整单 ¥181\.20.*1咖啡.*2包装/)
  assert.equal(document.querySelectorAll('.line-detail .actions button').length, 1)
  button('修改费用').click(); await flush()
  const dialog = document.querySelector('.processing-editor')
  enterQuantity(dialog.querySelector('[aria-label="烘焙费金额"]'), '0')
  enterQuantity(dialog.querySelector('textarea'), '免烘焙费')
  await flush()
  assert.match(dialog.textContent, /25\.00.*差额 -156\.20/)
  button('保存费用').click(); await flush()
  assert.deepEqual(calls[1].body.lines, [{work_order_id: 272, rule_id: 7, amount_cents: 0}])
  button('预览出账').click(); await flush()
  assert.deepEqual(calls[2].body.work_order_ids, [267,272])
})

test('关联旧工单不同历史版本禁止合并出账，改费只用最新版本', async t => {
  const group = pricedLegacyFlow()
  Object.assign(group.processing_items[0].processing, { template_version_id: 11, version_no: 1 })
  const calls = await mountLegacyFlow(t, group)
  button('预览出账').click(); await flush()
  assert.match(document.querySelector('.processing-editor').textContent, /不同费用模板版本/)
  assert.equal(calls.length, 0)
  button('取消').click(); await flush()
  button('修改费用').click(); await flush()
  assert.equal(calls[0].body.mode, 'latest')
  assert.ok(!button('手动修改金额') || button('手动修改金额').disabled)
})

test('关联旧工单改费拒绝缺免费工单或串入其他工单的预览', async t => {
  await mountLegacyFlow(t, legacyFlow(), preview => {
    if (preview.preview_hash === 'manual') preview.work_orders = [{work_order_id: 272}]
    else preview.lines.push({work_order_id: 269, rule_id: 7, amount: 99})
  })
  button('修改费用').click(); await flush()
  for (const mode of ['手动修改金额','按最新模板更新']) {
    button(mode).click(); await flush()
    assert.match(document.querySelector('.processing-editor').textContent, /预览与所选工单不一致/)
    assert.ok(button('保存费用').disabled)
  }
})

test('关联旧工单按实际成品编号改费，最新模板仍缺少包装规则时保留免费节点，取消不保存', async t => {
  const group = legacyFlow()
  group.processing_items[0].source_id = 211
  group.processing_items[0].processing.work_order_no = 'WO-211'
  const calls = await mountLegacyFlow(t, group, preview => {
    preview.lines = [{ ...preview.lines[0], work_order_id: 211 }]
    preview.total_amount = 156.20
  })
  button('修改费用').click(); await flush()
  button('按最新模板更新').click(); await flush()
  assert.equal(calls[1].body.work_order_id, 267)
  assert.deepEqual(calls[1].body.work_order_ids, [211,267])
  assert.match(document.querySelector('.processing-editor').textContent, /156\.20.*WO-267.*不单独收费.*生产管理.*代加工费用模板/)
  button('取消').click(); await flush()
  assert.ok(calls.every(call => call.pathname.endsWith('/reprice/preview')))
})

test('关联旧工单只把标记一致的上游放入对应的成品卡片，免费上游不列为成品，读权限无改费入口', async t => {
  const group = pricedLegacyFlow()
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const roast = group.processing_items.pop()
  group.processing_outputs.push({ ...roast.processing, work_order_id: 272, uncharged: true, quantity: 11.644, unit: 'kg' })
  group.processing_items.push({ ...roast, id: 'other', source_id: 278, processing: {
    ...roast.processing, work_order_no: 'WO-278', flow_work_order_id: 0,
  } })
  const app = createApp(component, { lines: [group], mode: 'unbilled', canBill: false, chargeTypeLabel: () => '代加工' })
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  assert.doesNotMatch(document.querySelector('.line-summary').textContent, /半成品/)
  button('展开').click(); await flush()
  const cards = document.querySelectorAll('.work-stage')
  assert.equal(cards.length, 2)
  assert.match(cards[0].textContent, /1咖啡.*WO-272.*不单独收费.*2包装.*WO-267/)
  assert.doesNotMatch(cards[0].textContent, /WO-278/)
  assert.match(cards[1].textContent, /WO-278/)
  assert.equal(document.querySelectorAll('.line-detail button').length, 0)
})

test('费用页整单关联工序，调费前核对新旧金额，按完整工单确认后查看加工账单',async t=>{
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const calls=[]
 const p={work_order_no:'WO-273',product_name:'盒装挂耳咖啡',product_quantity:200,product_unit:'盒',template_version_id:12,version_no:10,batch_no:'PJ-4'}
 const items=['烘焙费','制袋装盒'].map((description,i)=>({id:String(i),source_id:273,source_no:'PJ-3',description,display_amount_cents:i?210000:26637,processing:{...p,rule_id:i+1,operation_name:i?'包装':'烘焙',base_quantity:i?200:24.215,billing_unit:i?'盒':'kg',unit_price:i?10.5:11}}))
 const group={...items[0],id:'p',charge_type:'processing_work',source_type:'processing_work_order',processing_items:items,processing_total_cents:236637,display_amount_cents:236637,confirmation_status:'pending_billing'}
 const preview={customer_id:8,customer_name:'测试客户',template_id:8,template_version_id:12,template_version_no:10,template_name:'目标加工',preview_hash:'h1',total_amount:2366.37,work_orders:[{work_order_id:273,work_order_no:'WO-273'}],
  lines:items.map(row=>({work_order_id:273,work_order_no:'WO-273',fee_name:row.description,amount:row.display_amount_cents/100,...row.processing}))}
 t.mock.method(globalThis,'fetch',async(url,init={})=>{
  const {pathname,searchParams}=new URL(url,window.location.origin)
  calls.push([pathname,init.body?JSON.parse(init.body):undefined,searchParams])
  if(pathname.endsWith('/overview'))return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement']})
  if(pathname.endsWith('/billing/unbilled'))return response({fee_options:[{value:'processing_work'}],rows:[group],total:1,processing_cents:236637})
  if(pathname.endsWith('/confirm'))return response({result:{settlement_no:'CPB-8-1'}})
  if(pathname.endsWith('/runs'))return response({rows:[{id:5,customer_id:8,settlement_batch_id:4,settlement_no:'CPB-8-1',status:'confirmed',total_amount:2366.37}]})
  if(pathname.endsWith('/reprice/preview')&&JSON.parse(init.body).mode==='latest')return response({preview:{...preview,total_amount:2400,template_version_no:11,preview_hash:'h2'}})
  return response({rows:[],preview})
 })
 const app=createApp(component,{actor:{basic_auth_admin:true},customerContextId:8,viewParams:{tab:'fees'}})
 app.config.warnHandler=()=>{}
 try{
  app.mount('#app');await flush()
  assert.equal(calls.find(([p])=>p.endsWith('/billing/unbilled'))[2].get('group_processing'),'1')
  assert.match(document.querySelector('.billing-table').textContent,/200\s*盒/)
  assert.match(document.querySelector('.billing-table').textContent,/烘焙.*包装/)
  assert.equal(document.querySelectorAll('.billing-table tbody').length,1)
  button('展开').click();await flush()
  assert.match(document.querySelector('.line-detail').textContent,/266\.37.*2100\.00/)
  button('修改费用').click();await flush()
  const dialog=()=>document.querySelector('[role=dialog].processing-editor')
  button('按最新模板更新').click();await flush()
  assert.match(dialog().textContent,/V11/)
  assert.match(dialog().textContent,/2400\.00/)
  assert.ok(button('保存费用').disabled)
  const enter=(el,v)=>{el.value=v;el.dispatchEvent(new Event('input',{bubbles:true}))}
  enter(dialog().querySelector('textarea'),'客户确认调整');await flush();button('保存费用').click();await flush()
  const save=calls.find(([p])=>p.endsWith('/reprice'))[1]
  assert.equal(save.preview_hash,'h2')
  assert.equal(save.mode,'latest')
  assert.equal(save.work_order_id,273)
  assert.equal(dialog(),null)
  button('展开').click();await flush()
  button('修改费用').click();await flush()
  enter(dialog().querySelector('input[type=number]'),'201.23')
  enter(dialog().querySelector('textarea'),'费用协商');await flush()
  button('保存费用').click();await flush()
  assert.deepEqual(calls.filter(([p])=>p.endsWith('/reprice')).at(-1)[1].lines,[{rule_id:1,amount_cents:20123}])
  button('预览出账').click();await flush()
  assert.ok(dialog())
  assert.deepEqual(calls.find(([p])=>p.endsWith('billing/preview'))[1].work_order_ids,[273])
  assert.match(dialog().textContent,/2366\.37/)
  button('确认加工出账').click();await flush()
  const confirm=calls.find(([p])=>p.endsWith('/confirm'))[1]
  assert.equal(confirm.preview_hash,'h1')
  assert.equal(confirm.template_version_id,12)
  assert.deepEqual(confirm.work_order_ids,[273])
  assert.match(document.querySelector('.processing-issued').textContent,/CPB-8-1/)
  assert.ok(!calls.some(([p])=>p.includes('/candidates')||p.includes('/settlements/')))
 }finally{app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('财务受限入口只查加工费，不请求库存和普通履约账目，读权限不显示改费',async t=>{
 const {component}=await loadComponent('../views/CustomerFulfillmentView.vue')
 const calls=[]
 t.mock.method(globalThis,'fetch',async url=>{
  calls.push(new URL(url,window.location.origin).pathname)
  return response({total:0,rows:[]})
 })
 const app=createApp(component,{actor:{permissions:['finance.read']},viewParams:{customer_id:8,customer_name:'财务客户',finance_fees_only:true,tab:'fees'}})
 app.config.warnHandler=()=>{}
 try{
  app.mount('#app');await flush()
  assert.deepEqual(calls,['/api/finance/customer-processing-billing/unbilled/8'])
  assert.equal(button('修改费用'),undefined)
  assert.equal(button('库存'),undefined)
  assert.match(document.body.textContent,/财务客户/)
 }finally{app.unmount();document.body.innerHTML='<div id="app"></div>'}
})

test('待核价的旧工单先选模板，用试算金额核对差额后允许手动改费', async t => {
  const {component} = await loadComponent('../views/CustomerFulfillmentView.vue')
  const group = {
    id:'legacy', source_no:'WO-8', charge_type:'processing_work', confirmation_status:'needs_review',
    processing_items:[{ id:'l1', source_id:8, processing:{work_order_no:'WO-8',product_name:'加工豆'} }],
  }
  const calls = []
  t.mock.method(globalThis,'fetch',async (url,init={}) => {
    const {pathname} = new URL(url,window.location.origin)
    if (pathname.endsWith('/overview')) return response({customer_id:8,customer_name:'测试客户',capabilities:['settlement']})
    if (pathname.endsWith('/billing/unbilled')) return response({fee_options:[{value:'processing_work'}],rows:[group],total:1})
    if (pathname.endsWith('/options')) return response({options:{templates:[{id:6,name:'加工模板',current_version_no:10}]}})
    if (init.body) calls.push(JSON.parse(init.body))
    return response({preview:{customer_id:8,template_version_no:10,template_version_id:11,template_name:'加工模板',
      preview_hash:'p1',total_amount:9,lines:[{work_order_id:8,rule_id:21,fee_name:'研磨',amount:9}]}})
  })
  const app = createApp(component,{actor:{basic_auth_admin:true},customerContextId:8,viewParams:{tab:'fees'}})
  app.config.warnHandler=()=>{}
  try {
    app.mount('#app'); await flush()
    button('展开').click(); await flush()
    button('选模板改费').click(); await flush()
    const dialog = document.querySelector('.processing-editor')
    assert.equal(calls.length,0)
    const select = dialog.querySelector('select')
    select.value='6'; select.dispatchEvent(new Event('change',{bubbles:true})); await flush()
    assert.deepEqual(calls[0],{customer_id:8,work_order_id:8,mode:'manual',template_id:6})
    for (const [selector,value] of [['input','5.25'],['textarea','协商后调整']]) {
      const input=dialog.querySelector(selector)
      input.value=value; input.dispatchEvent(new Event('input',{bubbles:true}))
    }
    await flush()
    assert.match(dialog.textContent,/试算.*9\.00.*差额 -3\.75/)
    button('保存费用').click(); await flush()
    assert.equal(calls[1].template_id,6)
    assert.deepEqual(calls[1].lines,[{rule_id:21,amount_cents:525}])
  } finally { app.unmount(); document.body.innerHTML='<div id="app"></div>' }
})

test('履约费用按订单分页和勾选，全选与展开独立，只提交所选来源并按单预览', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const rows = [5, 4, 5, 4].map((id, i) => ({
    id: 'source-' + i, source_type: i < 2 ? 'order' : 'customer_fee_item', source_id: i < 2 ? id : i + 30,
    charge_type: i < 2 ? 'order_goods' : 'direct_ship_service', occurred_at: '2026-12-29',
    receivable_cents: [5200, 25500, 50, 150][i], received_cents: 0, due_cents: [5200, 25500, 50, 150][i],
    confirmation_status: 'confirmed', source_no: 'SO-' + id, detail: { order_no: 'SO-' + id, order_id: id },
  }))
  let params, sources
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const { pathname, searchParams } = new URL(url)
    if (pathname.endsWith('/overview')) return response({ customer_id: 8, capabilities: ['settlement'], operations: {} })
    if (pathname.endsWith('/billing/unbilled')) {
      params = searchParams
      return response({ rows, order_total: 2, fee_total: 4, selectable_total: 4, total: 2, fulfillment_cents: 30900 })
    }
    if (pathname.endsWith('/settlements/preview')) {
      sources = JSON.parse(options.body).sources
      return response({ fee_items: 2, total_amount_cents: 5250, lines: [rows[0],rows[2]].map(r => ({ ...r, amount_cents:r.due_cents })) })
    }
    return response({ rows: [], modes: [] })
  })
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  await flush()
  button('费用').click()
  await flush()
  assert.equal(params.get('group_orders'), '1')
  assert.equal(params.get('group_processing'), '1')
  const workspace = document.querySelector('.billing-workspace')
  assert.match(workspace.textContent, /2 笔订单.*4 项费用/)
  const table = workspace.querySelector('.unbilled-table')
  const all = table.querySelector('thead input')
  const [first, second] = table.tBodies
  assert.equal(table.tBodies.length, 2)
  const order = first.querySelector('input')
  assert.match(first.textContent, /SO-5.*52.50/)
  assert.match(second.textContent, /SO-4.*256.50/)
  assert.ok(button('全部收起').disabled)
  order.click()
  await nextTick()
  assert.ok(all.indeterminate && order.checked)
  assert.equal(first.rows.length, 1)
  const expand = button('全部展开')
  expand.focus()
  assert.equal(document.activeElement, expand)
  expand.click()
  await nextTick()
  assert.ok(button('全部展开').disabled)
  assert.equal(table.querySelectorAll('button[aria-expanded="true"]').length, 2)
  assert.equal(table.querySelectorAll('tbody input:checked').length, 3)
  first.rows[1].querySelector('input').click()
  await nextTick()
  assert.ok(order.indeterminate && all.indeterminate)
  assert.match(first.rows[0].textContent, /已选 1\/2/)
  button('全部收起').click()
  await nextTick()
  assert.ok(order.indeterminate)
  assert.equal(table.querySelectorAll('tbody tr').length, 2)
  assert.match(workspace.textContent, /已选 1 笔订单.*1 项费用.*本次出账.*0.50/)
  all.click()
  await nextTick()
  assert.ok(all.checked && second.querySelector('input').checked)
  assert.match(workspace.textContent, /本次出账.*309.00/)
  second.querySelector('input').click()
  await nextTick()
  button('预览所选账单').click()
  await flush()
  assert.deepEqual(sources.sort((a,b) => a.source_id - b.source_id), [
    { charge_type: 'order_goods', source_type: 'order', source_id: 5 },
    { charge_type: 'direct_ship_service', source_type: 'customer_fee_item', source_id: 32 },
  ])
  const preview = workspace.querySelector('.billing-preview')
  assert.equal(document.activeElement, preview)
  assert.match(preview.querySelector('.panel-head').textContent, /1 笔订单 · 2 项费用/)
  assert.equal(preview.querySelectorAll('tbody').length, 1)
  assert.match(preview.querySelector('tbody').textContent, /SO-5.*52.50.*订单款项.*52.00.*代发服务费.*0.50/)
  assert.doesNotMatch(preview.textContent, /SO-4/)
  order.click()
  await nextTick()
  assert.equal(workspace.querySelector('.billing-preview'), null)
  assert.ok(!all.checked && !all.indeterminate)
})

test('订单全选只计可出账项，同号加工与独立费用另列，跨页保留勾选', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const goods = { id: 'g', order_id: 8, source_no: 'SO-8', source_id: 8, source_type: 'order', charge_type: 'order_goods',
    receivable_cents: 500, due_cents: 500, confirmation_status: 'confirmed' }
  const pending = { ...goods, id: 's', source_id: 10, source_type: 'customer_fee_item', charge_type: 'shipping',
    confirmation_status: 'pending_billing' }
  const standalone = { ...pending, id: 'a', order_id: 0, source_id: 77, charge_type: 'other', confirmation_status: 'confirmed' }
  const work = { ...goods, id: 'p', charge_type: 'purchase_processing', confirmation_status: 'awaiting_completion' }
  const pages = [[goods, pending, standalone, work], [{ ...goods, id: 'g2', order_id: 9, source_id: 9, source_no: 'SO-9' }]]
  t.mock.method(globalThis, 'fetch', async url => {
    const { pathname, searchParams } = new URL(url)
    if (pathname.endsWith('/overview')) return response({ customer_id: 8, capabilities: ['settlement'], operations: {} })
    if (pathname.endsWith('/billing/unbilled')) {
      const page = Number(searchParams.get('page'))
      return response({ rows: pages[page-1], total: 26, order_total: 24, fee_total: 26, selectable_total: 25, page })
    }
    return response({ rows: [], modes: [] })
  })
  const app = createApp(component, { customerContextId: 8, viewParams: {tab:'fees'}, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  await flush()
  const table = document.querySelector('.unbilled-table')
  const all = table.querySelector('thead input')
  assert.equal(table.tBodies.length, 3)
  const first = table.tBodies[0]
  assert.equal(first.querySelector('.balance').textContent, '5.00')
  first.querySelector('input').click()
  button('全部展开').click()
  await nextTick()
  assert.ok(first.rows[0].querySelector('input').checked && first.rows[1].querySelector('input').checked)
  assert.ok(first.rows[2].querySelector('input').disabled && !first.rows[2].querySelector('input').checked)
  assert.ok(table.tBodies[2].querySelector('input').disabled)
  assert.ok(all.indeterminate)
  assert.match(document.querySelector('.order-selection').textContent, /已选 1 笔订单.*1 项费用.*5.00/)
  button('下一页').click()
  await flush()
  assert.ok(!all.checked && !all.indeterminate)
  assert.doesNotMatch(table.textContent, /SO-8/)
  all.click()
  await nextTick()
  assert.match(document.querySelector('.order-selection').textContent, /已选 2 笔订单.*2 项费用.*10.00/)
  button('上一页').click()
  await flush()
  assert.ok(all.indeterminate)
  assert.ok(table.tBodies[0].querySelector('input').checked)
  assert.ok(button('全部收起').disabled)
})

for (const mode of ['unbilled', 'preview']) test(mode + ' 同订单不同服务费保留逐项计价来源和版本，不从汇总行重复展示', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const lines = ['current', 'manual'].map((source, i) => {
    const fee = { ...quotedFee, pricing_source: source }
    const unrelated = { ...quotedFee, settings_revision: 99 }
    return {
      ...serviceCharge, id: 'svc-' + i, source_id: 71 + i,
      service_fee: mode === 'preview' ? unrelated : fee,
      detail: { order_id: 71, order_no: 'SO-71', service_fee: mode === 'preview' ? fee : unrelated },
    }
  })
  const app = createApp(component, { mode, lines, chargeTypeLabel: () => '代发服务费' })
  app.mount('#app')
  t.after(() => app.unmount())
  if (mode === 'unbilled') {
    button('全部展开').click()
    await nextTick()
  }
  const groups = document.querySelectorAll('.billing-table tbody')
  assert.equal(groups.length, 1)
  assert.match(groups[0].rows[1].textContent, /现行履约设置 V4.*每单固定费 ¥3.00/)
  assert.match(groups[0].rows[2].textContent, /人工调整.*调整后 ¥3.00/)
  assert.equal(groups[0].querySelectorAll('.fee-basis').length, 2)
  assert.doesNotMatch(groups[0].textContent, /V99/)
})

test('合并账单跨页勾选、核对冲减和来源，预览过期时不提交，确认生成新单，原单只读', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const bills = [17610, 120410, 103200, 0].map((due, i) => ({
    batch_id: i + 1, settlement_no: 'CB-T' + (i + 1), customer_id: 8, status: due ? 'confirmed' : 'paid',
    total_amount_cents: [17610, 223610, 103200, 11010][i], current_received_cents: due ? 0 : 11010,
    adjustment_cents: i === 1 ? 103200 : 0, current_due_amount_cents: due,
  }))
  const requests = []
  let completeLate, mergedBill
  const archived = { ...bills[0], status: 'merged', merged_into_id: 11, merged_into_no: 'CB-NEW', payment_reversible: true }
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const { pathname: path, searchParams } = new URL(url)
    requests.push({ path, searchParams, method: init.method || 'GET', body: init.body })
    if (path.endsWith('/overview')) return response({ customer_id: 8, customer_name: '测试客户', capabilities: ['settlement'], operations: {}, assets: [] })
    if (path.endsWith('/customers')) return response({ customers: [{ id: 8, name: '测试客户' }] })
    if (path.endsWith('/billing/bills')) {
      const page = Number(searchParams.get('page'))
      if (searchParams.get('status') === 'merged') return response({ rows: [archived], total: 1, page })
      if (mergedBill) return response({ rows: [mergedBill], total: 1, page })
      return response({ rows: page === 1 ? bills.slice(0, 2) : bills.slice(2), total: 27, page })
    }
    if (path.endsWith('/bills/merged')) {
      const payload = response({
        batch_id: 0, status: 'merge_preview', customer_id: 8, customer_name: '测试客户', merged_bills: bills.slice(0, 3),
        total_amount_cents: 344420, adjustment_cents: 103200, current_received_cents: 0, current_due_amount_cents: 241220, merge_version: 'v1',
        lines: [1, 2].map(i => ({ id: i, source_no: 'SO-' + i, source_settlement_no: 'CB-T' + i, occurred_at: '2026-12-0' + i, charge_type: 'shipping', due_cents: 500 })),
      })
      if (requests.filter(r => r.path.endsWith('/bills/merged')).length === 1) return new Promise(resolve => { completeLate = () => resolve(payload) })
      return payload
    }
    if (path.endsWith('/bills/merge')) {
      mergedBill = { ...bills[0], batch_id: 11, settlement_no: 'CB-NEW', merged_bills: bills.slice(0, 3), current_due_amount_cents: 241220 }
      return response(mergedBill)
    }
    if (path.endsWith('/bills/1')) return response(archived)
    if (path.endsWith('/bills/11')) return response(mergedBill)
    return response({ rows: [], modes: [] })
  })
  t.mock.method(window.HTMLAnchorElement.prototype, 'click', () => {})
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  await flush()
  const click = async el => { el.click(); await flush() }
  for (const label of ['费用', '已出账']) await click(button(label))
  const all = () => document.querySelector('.issued-list thead input')
  const rows = () => document.querySelectorAll('.issued-list tbody input')
  assert.ok(all())
  assert.ok(button('合并账单').disabled)
  await click(rows()[0])
  assert.ok(all().indeterminate)
  assert.ok(button('合并账单').disabled)
  await click(all())
  assert.ok(all().checked)
  assert.equal(button('合并账单').disabled, false)
  await click(button('下一页'))
  assert.equal(all().checked, false)
  assert.ok(rows()[1].disabled)
  await click(all())
  assert.match(document.querySelector('.bill-merge-tools').textContent, /已选 3 张.*2412.20/)
  await click(button('合并账单'))
  const filter = document.querySelector('.billing-workspace .billing-filters select')
  const changeFilter = async value => {
    filter.value = value
    filter.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
  }
  await changeFilter('unpaid')
  completeLate()
  await flush()
  assert.equal(document.querySelector('.billing-bill-drawer'), null)
  assert.ok(button('合并账单').disabled)
  assert.ok([...rows()].every(r => !r.checked))
  await click(all())
  await click(button('下一页'))
  await click(all())
  await click(button('合并账单'))
  const drawer = document.querySelector('.billing-bill-drawer')
  assert.match(drawer.textContent, /合并账单/)
  assert.match(drawer.querySelector('.billing-bill-summary').textContent, /原出账 ¥3444.20.*已冲减 ¥1032.00.*未收 ¥2412.20/)
  assert.match(drawer.querySelector('.bill-merge-sources').textContent, /CB-T1.*CB-T2.*CB-T3/)
  assert.match(drawer.querySelector('.line-summary').textContent, /CB-T1/)
  assert.doesNotMatch([...drawer.querySelectorAll('button')].map(b => b.textContent).join(' '), /标记已收清|撤销收款|保存公章设置|下载费用 PDF/)
  await click(button('倒序'))
  assert.match(drawer.querySelector('.line-summary').textContent, /CB-T2/)
  assert.ok(requests.every(r => r.method === 'GET' && !r.path.includes('pdf-settings')))
  const confirm = button('确认合并')
  confirm.click()
  confirm.click()
  await flush()
  const posted = requests.filter(r => r.method === 'POST')
  assert.equal(posted.length, 1)
  const payload = JSON.parse(posted[0].body)
  assert.equal(payload.merge_version, 'v1')
  assert.deepEqual(payload.bill_ids, [1, 2, 3])
  assert.ok(payload.idempotency_key)
  const currentDrawer = () => document.querySelector('.billing-bill-drawer')
  const close = () => click([...currentDrawer().querySelectorAll('button')].find(b => b.textContent.trim() === '关闭'))
  assert.match(currentDrawer().textContent, /CB-NEW/)
  assert.match(currentDrawer().textContent, /标记已收清/)
  assert.match(currentDrawer().textContent, /下载费用 PDF/)
  await close()
  assert.equal(rows()[0].disabled, false, '未收清的新单可继续合并补单')
  assert.equal(rows()[0].checked, false)
  await changeFilter('merged')
  assert.equal(button('合并账单'), undefined)
  assert.doesNotMatch(document.querySelector('.issued-list').textContent, /标记已收清|撤销收款/)
  await click(button('费用明细'))
  assert.match(currentDrawer().textContent, /CB-NEW/)
  assert.match(currentDrawer().querySelector('.issued-table thead').textContent, /合并时已收.*合并时未收/)
  assert.doesNotMatch(currentDrawer().textContent, /标记已收清|撤销收款|保存公章设置|下载费用 PDF/)
  await click([...currentDrawer().querySelectorAll('button')].find(b => b.textContent.includes('CB-NEW')))
  assert.match(currentDrawer().textContent, /下载费用 PDF/)
})

test('合并账单预览及提交遇到冲突后清空勾选，网络重试沿用同一幂等键，权限变化关闭预览', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const bills = [1, 2].map(batch_id => ({ batch_id, customer_id: 8, settlement_no: 'CB-' + batch_id, status: 'confirmed', current_due_amount_cents: 500 }))
  const conflict = () => new Response(JSON.stringify({ error: '账单已变化' }), { status: 409 })
  const actor = ref({ permissions: ['stock.write'] })
  const submits = []
  let version = 0
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path.endsWith('/overview')) return response({ customer_id: 8, capabilities: ['settlement'] })
    if (path.endsWith('/billing/bills')) return response({ rows: bills, total: 2, page: 1 })
    if (path.endsWith('/bills/merged')) {
      if (++version === 1) return conflict()
      return response({ status: 'merge_preview', customer_id: 8, merged_bills: bills, merge_version: 'v' + version })
    }
    if (path.endsWith('/bills/merge')) {
      submits.push(JSON.parse(init.body))
      if (submits.length === 1) throw new Error('连接中断')
      return conflict()
    }
    return response({ rows: [], modes: [] })
  })
  const app = createApp({ render: () => h(component, { customerContextId: 8, actor: actor.value }) })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => { app.unmount(); document.body.innerHTML = '<div id="app"></div>' })
  const click = async el => { el.click(); await flush() }
  await flush()
  for (const name of ['费用', '已出账']) await click(button(name))
  const select = () => document.querySelector('.issued-list thead input')
  const preview = async () => { await click(select()); await click(button('合并账单')) }
  await preview()
  assert.equal(select().checked, false)
  assert.match(document.body.textContent, /账单已变化/)
  await preview()
  await click(button('确认合并'))
  assert.match(document.querySelector('.merge-confirm').textContent, /连接中断/)
  await click(button('确认合并'))
  assert.equal(submits.length, 2)
  assert.deepEqual(submits[0], submits[1])
  assert.equal(select().checked, false)
  assert.equal(button('确认合并'), undefined)
  await preview()
  actor.value = { permissions: ['stock.read'] }
  await flush()
  assert.equal(button('确认合并'), undefined)
  assert.equal(button('合并账单'), undefined)
  assert.equal(select(), null)
})

const dispatchFee = {
  id: 'freight', charge_type: 'shipping', source_type: 'customer_fee_item', source_id: 41, source_no: 'SF-1',
  order_id: 9, occurred_at: '2027-01-01', due_cents: 1250, confirmation_status: 'confirmed',
  detail: { order_id: 9, order_no: 'SO-9', fulfillment_mode: 'stock', receiver_address: '测试地址' },
  processing_sources: [
    { request_no: 'PJ-5', request_date: '2026-12-31', batch_no: 'PJ-6', batch_code: 'FP-502', product_name: '日晒', spec: '227g袋装', quantity: '20', unit: '袋' },
    { request_no: '', batch_code: 'FP-999', product_name: '日晒', quantity: '5', unit: '袋' },
  ],
}
const dispatchWork = {
  id: 'work', source_type: 'processing_work_order', charge_type: 'processing_work', source_no: 'PJ-5',
  occurred_at: '2026-12-31', confirmation_status: 'pending_billing', display_amount_cents: 7900,
  processing_items: [{ source_id: 2, display_amount_cents: 7900, processing: { product_name: '日晒', work_order_no: 'WO-2', batch_no: 'PJ-6', template_version_id: 1 } }],
  processing_outputs: [{ work_order_id: 2, product_name: '日晒', spec_name: '227g袋装', quantity: 30, unit: '袋' }],
}

test('未出账按代加工订单嵌套代发子表，主行与子单操作互不干扰', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const opened = [], previewed = [], edited = []
  const lines = ref([dispatchFee, dispatchWork])
  const app = createApp({ render: () => h(component, {
    mode: 'unbilled', lines: lines.value, canBill: true, selected: new Map(), chargeTypeLabel: () => '运费',
    onOpenOrder: order => opened.push(order.id), onPreviewWork: works => previewed.push(works[0].id),
    onEditWork: work => edited.push(work.id),
  }, { select: ({ line }) => h('input', { type: 'checkbox', 'aria-label': line.id }) }) })
  app.mount('#app')
  t.after(() => app.unmount())
  const table = document.querySelector('.billing-table')
  assert.equal(table.tBodies.length, 1)
  assert.equal(table.querySelector('.order-summary'), null)
  assert.match(table.textContent, /PJ-5.*2026-12-31.*日晒.*227g袋装.*30袋.*加工费.*¥79.00.*代发费用.*¥12.50/)
  const child = table.querySelector('[aria-label="PJ-5 的库存代发订单"]')
  assert.match(child.textContent, /库存代发订单.*发出数量.*代发服务费.*运费.*代发小计.*SO-9.*2027-01-01.*20 袋.*—.*¥12.50.*¥12.50/)
  assert.doesNotMatch(child.textContent, /FP-502|SF-1|FP-999/)
  button('SO-9').click()
  assert.deepEqual(opened, [9])
  button('明细').click()
  await nextTick()
  for (const label of ['PJ-6', 'FP-502', 'SF-1', '测试地址', '未追溯到代加工单', 'FP-999']) assert.ok(child.textContent.includes(label), label)
  button('加工明细').click()
  await nextTick()
  assert.match(table.textContent, /WO-2/)
  button('修改费用').click()
  button('预览出账').click()
  assert.deepEqual(edited, [2])
  assert.deepEqual(previewed, [2])
  button('代发 1 单').click()
  await nextTick()
  assert.doesNotMatch(table.textContent, /SO-9|SF-1/)
  assert.match(table.textContent, /WO-2/)
  button('代发 1 单').click()
  await nextTick()
  assert.match(table.textContent, /FP-502/)
  button('全部收起').click()
  await nextTick()
  assert.doesNotMatch(table.textContent, /FP-502|WO-2|SO-9/)
  assert.ok(button('全部收起').disabled)
  button('全部展开').click()
  await nextTick()
  assert.match(table.textContent, /FP-502/)
  assert.match(table.textContent, /WO-2/)
  lines.value = [dispatchFee]
  await nextTick()
  assert.match(table.textContent, /PJ-5.*2026-12-31.*仅列代发.*加工费.*—.*代发费用.*¥12.50/)
  assert.doesNotMatch(table.textContent, /预览出账|加工明细|× 20袋/)
  assert.equal(table.querySelectorAll('input').length, 1)
  lines.value = [{ ...dispatchFee, charge_type: 'stock_dispatch_reference', dispatch_parent_no: 'PJ-7', source_no: 'SO-9',
    processing_sources: [...dispatchFee.processing_sources, { request_no: 'PJ-7', quantity: '2', unit: '袋' }] }]
  await nextTick()
  assert.match(table.textContent, /PJ-7.*SO-9.*2 袋.*费用见 PJ-5/)
  assert.doesNotMatch(table.textContent, /¥12.50/)
  assert.equal(table.querySelector('input'), null)
})

test('代发子单的整单、逐项和本页勾选只提交履约费用，金额按项合计一次', async t => {
  const { component } = await loadComponent('../views/CustomerFulfillmentView.vue')
  const service = { ...dispatchFee, id: 'service', charge_type: 'direct_ship_service', source_id: 42, source_no: 'SO-9', due_cents: 100,
    service_fee: { mode: 'stock', pricing_source: 'current', settings_revision: 3, fixed_fee_cents: 100, calculated_service_fee_cents: 100, service_fee_cents: 100 } }
  const extra = { ...dispatchFee, id: 'other', charge_type: 'other', source_id: 44, source_no: 'SO-9', description: '贴标补费', due_cents: 230 }
  const other = { ...dispatchFee, id: 'shipping2', source_id: 43, order_id: 10, source_no: 'SF-2', due_cents: 500,
    detail: { ...dispatchFee.detail, order_id: 10, order_no: 'SO-10' } }
  const rows = [dispatchFee, service, other, extra, dispatchWork]
  let sources
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const path = new URL(url).pathname
    if (path.endsWith('/overview')) return response({ customer_id: 8, capabilities: ['settlement'], operations: {} })
    if (path.endsWith('/billing/unbilled')) return response({ rows, fee_options: [{ value: 'processing_work' }], order_total: 2, fee_total: 4, selectable_total: 4, total: 1, fulfillment_cents: 2080, processing_cents: 7900 })
    if (path.endsWith('/settlements/preview')) {
      sources = JSON.parse(options.body).sources
      return response({ fee_items: 4, total_amount_cents: 2080, lines: rows.slice(0, 4) })
    }
    return response({ rows: [], modes: [] })
  })
  const app = createApp(component, { customerContextId: 8, actor: { basic_auth_admin: true } })
  app.config.warnHandler = () => {}
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  button('费用').click()
  await flush()
  const table = document.querySelector('.unbilled-table')
  assert.equal(table.tBodies.length, 1)
  const children = table.querySelector('[aria-label="PJ-5 的库存代发订单"]')
  assert.match(children.tFoot.textContent, /2 笔代发合计.*40 袋.*¥1.00.*¥17.50.*¥18.50/)
  const all = table.querySelector('[aria-label="全选当前页"]')
  const order = table.querySelector('[aria-label="选择SO-9"]')
  const work = table.querySelector('[aria-label="合并加工出账 PJ-5"]')
  order.click()
  await nextTick()
  assert.ok(all.indeterminate && order.checked && !work.checked)
  button('明细').click()
  await nextTick()
  assert.match(children.textContent, /已确认.*现行履约设置 V3.*每单固定费 ¥1.00/)
  assert.match(children.textContent, /另有.*¥2.30/)
  assert.match(children.textContent, /贴标补费.*¥2.30/)
  assert.equal(children.querySelectorAll('input:checked').length, 4)
  children.querySelector('[aria-label="选择 SO-9 运费 SF-1"]').click()
  await nextTick()
  assert.ok(all.indeterminate && order.indeterminate)
  all.click()
  await nextTick()
  assert.ok(all.checked && order.checked && !work.checked)
  assert.match(document.querySelector('.order-selection').textContent, /2 笔订单.*4 项费用.*¥20.80/)
  button('履约出账（4）').click()
  await flush()
  assert.deepEqual(sources.map(row => row.source_id).sort(), [41, 42, 43, 44])
  assert.equal(document.querySelector('.billing-table:not(.unbilled-table)').tBodies.length, 2)
})

test('同页混发按主单分别列出数量，次要来源仅作引用，客户视图和出账不展示批次', async t => {
  const { component } = await loadComponent('../components/BillingLineTable.vue')
  const fee = { ...dispatchFee, processing_sources: [
    ...dispatchFee.processing_sources, { request_no: 'PJ-7', request_date: '2026-12-20', quantity: '4', unit: '袋', batch_code: 'FP-704' },
  ] }
  const reference = { id: 'ref', charge_type: 'stock_dispatch_reference', source_type: 'stock_dispatch_reference',
    dispatch_parent_no: 'PJ-7', order_id: 9, source_no: 'SO-9', processing_sources: fee.processing_sources }
  const options = ref({ mode: 'unbilled', lines: [reference, fee] })
  const app = createApp({ render: () => h(component, { ...options.value, selected: new Map(), chargeTypeLabel: () => '运费' }) })
  app.mount('#app')
  t.after(() => app.unmount())
  const table = document.querySelector('.billing-table')
  const [secondary, primary] = table.tBodies
  assert.equal(table.tBodies.length, 2)
  assert.match(secondary.textContent, /PJ-7.*4 袋.*费用见 PJ-5/)
  assert.doesNotMatch(secondary.textContent, /¥/)
  assert.match(primary.textContent, /PJ-5.*20 袋.*¥12.50/)
  assert.equal(table.querySelectorAll('input').length, 1)
  button('全部展开').click()
  await nextTick()
  assert.match(secondary.textContent, /FP-704/)
  assert.doesNotMatch(secondary.textContent, /FP-502/)
  assert.match(primary.textContent, /FP-502.*FP-704/)
  for (const context of [{ mode: 'unbilled', customerPortal: true }, { mode: 'preview' }, { mode: 'issued' }]) {
    options.value = { ...context, lines: [fee] }
    await nextTick()
    if (context.mode !== 'preview') {
      table.querySelector('button[aria-expanded]').click()
      await nextTick()
    }
    assert.doesNotMatch(table.textContent, /PJ-5|PJ-7|FP-502|FP-704|20袋|仅列代发/)
  }
})
