import { beforeEach, expect, it, vi } from 'vitest'
import * as Vue from 'vue'
import { createRenderer, h, nextTick, ssrContextKey } from 'vue'
import { createPinia } from 'pinia'
import { readFileSync } from 'node:fs'
import { parse, compileScript, compileTemplate } from '@vue/compiler-sfc'
import ts from 'typescript'
import Inventory from '../components/CustomerInventoryPanel.vue'
import DirectShip from '../components/CustomerDirectShipPanel.vue'
import ReadOnlyShip from '../components/CustomerDirectShipReadOnly.vue'
import ProductPicker from '../components/ProductFamilyPickerSheet.vue'
import { useCustomerOrderDraftStore } from '../stores/customerOrderDraft'
import { createDirectShipDraftLine, selectDirectShipDraftProduct } from './directShipDraft'

const api = vi.hoisted(() => ({ requests: vi.fn(), assets: vi.fn(), stock: vi.fn(), availability: vi.fn(), directCatalog: vi.fn(), productCatalog: vi.fn(), recipients: vi.fn(), previewProductOrder: vi.fn(), createProductOrder: vi.fn(), previewDirectShip: vi.fn(), createDirectShip: vi.fn() }))
vi.mock('../api/customerPortal', () => ({
  fetchCustomerAssetInventory: api.assets, fetchCustomerInventory: api.stock,
  fetchDirectShipCatalog: api.directCatalog, fetchProductOrderCatalog: api.productCatalog,
  fetchInventoryDispatchAvailability: api.availability,
  fetchRecipientAddresses: api.recipients, fetchDirectShipRequests: api.requests,
  cancelDirectShipRequest: vi.fn(), createDirectShipRequest: api.createDirectShip, createProductOrder: api.createProductOrder,
  previewDirectShipRequest: api.previewDirectShip, previewProductOrder: api.previewProductOrder,
}))
vi.mock('../components/RecipientConsent.vue', () => ({
  default: { render: () => null },
}))
vi.mock('@dcloudio/uni-app', () => ({ onShow: vi.fn(), onHide: vi.fn() }))

type Node = { type: string; children: Node[]; parent?: Node; props: Record<string, any>; text?: string; [key: string]: any }
const renderer = createRenderer<Node, Node>({ createElement: type => ({ type, children: [], props: {}, ownerDocument: { activeElement: null }, tagName: type.toUpperCase(), addEventListener() {}, removeEventListener() {}, getRootNode() { return { activeElement: null } } }), createText: text => ({ type: '#text', text, children: [], props: {} }), createComment: text => ({ type: '#comment', text, children: [], props: {} }), setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text }, patchProp: (node, key, _old, value) => { node.props[key] = value }, insert: (node, parent, anchor) => { node.parent = parent; const index = anchor ? parent.children.indexOf(anchor) : -1; if (index < 0) parent.children.push(node); else parent.children.splice(index, 0, node) }, remove: node => { if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node) }, parentNode: node => node.parent || null, nextSibling: node => node.parent?.children[node.parent.children.indexOf(node) + 1] || null })
function clientRender(component: any, filename: string) {
  const { descriptor } = parse(readFileSync(new URL(`../components/${filename}.vue`, import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: filename })
  const template = compileTemplate({ id: filename, filename: `${filename}.vue`, source: descriptor.template!.content, compilerOptions: { bindingMetadata: script.bindings, isCustomElement: tag => ['view', 'text', 'scroll-view', 'checkbox', 'picker', 'switch'].includes(tag) } })
  const javascript = ts.transpileModule(template.code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
  const code = javascript.replace(/import \{([^}]+)\} from ["']vue["'];?/g, (_all, bindings: string) => `const {${bindings.replace(/ as /g, ':')}}=Vue`).replace('export function render', 'function render')
  component.render = new Function('Vue', code + ';return render')(Vue)
}
clientRender(Inventory, 'CustomerInventoryPanel')
clientRender(DirectShip, 'CustomerDirectShipPanel')
clientRender(ReadOnlyShip, 'CustomerDirectShipReadOnly')
clientRender(ProductPicker, 'ProductFamilyPickerSheet')
function mount(component: any, props: Record<string, unknown>, prepare?: (pinia: ReturnType<typeof createPinia>) => void) {
  const root: Node = { type: 'root', children: [], props: {} }
  const app = renderer.createApp({ setup: () => () => h(component, { token: 'isolated', customerId: 901, ...(component === DirectShip ? { recipientAccess: true } : {}), ...props }) })
  const pinia = createPinia()
  app.use(pinia); prepare?.(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  return { app, root }
}
function text(node: Node): string { return (node.type === '#comment' ? '' : node.text || '') + node.children.map(text).join('') }
function find(node: Node, predicate: (node: Node) => boolean): Node[] { return [...(predicate(node) ? [node] : []), ...node.children.flatMap(child => find(child, predicate))] }
async function settle() { for (let i = 0; i < 8; i++) await Promise.resolve(); await nextTick() }

beforeEach(() => {
  vi.clearAllMocks()
  api.requests.mockResolvedValue({rows:[],total:0,total_pages:1})
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
  vi.stubGlobal('uni', { $on: vi.fn(), $off: vi.fn(), navigateTo: vi.fn(), navigateBack: vi.fn(), showToast: vi.fn() })
  api.assets.mockResolvedValue({ rows: [], inventory_types: ['finished_product'], warehouses: [{ warehouse_code: 'CUSTOMER-901-FINISHED', warehouse_name: '当前客户成品仓', kind: 'finished' }] })
  api.stock.mockResolvedValue({ rows: [], total_pages: 1 })
  api.recipients.mockResolvedValue({ rows: [] })
  api.availability.mockResolvedValue({ available_qty: 24 })
})

it('real inventory page shows only the authorized finished category and own warehouse when stock is empty', async () => {
  const { app, root } = mount(Inventory, {})
  try {
    await settle()
    expect(find(root, node => node.type === 'button' && String(node.props.class || '').includes('type-tab')).map(text)).toEqual(['全部', '成品'])
    expect(text(root)).toContain('当前客户成品仓')
    expect(text(root)).not.toContain('生豆、包材和半成品')
  } finally { app.unmount() }
})

it('real inventory page does not treat a failed scope request as missing warehouse authorization', async () => {
  api.assets.mockRejectedValue(new Error('登录状态已失效'))
  const { app, root } = mount(Inventory, {})
  try {
    await settle()
    expect(text(root)).toContain('登录状态已失效')
    expect(text(root)).not.toContain('尚无获权仓库')
    expect(find(root, node => node.type === 'button' && String(node.props.class || '').includes('type-tab')).map(text)).toEqual(['全部'])
  } finally { app.unmount() }
})

it('real product-order entry reports capability denial without claiming the bound price table is missing', async () => {
  api.productCatalog.mockRejectedValue(new Error('capability not enabled'))
  const { app, root } = mount(DirectShip, { orderMode: 'product_order' })
  try {
    await settle()
    expect(text(root)).toContain('尚未开通商品下单')
    expect(text(root)).not.toContain('ERP 尚未绑定可用价格表')
  } finally { app.unmount() }
})

it('real product-order entry distinguishes pending catalog loading from an unbound policy', async () => {
  let resolve!: (value: unknown) => void
  api.productCatalog.mockImplementation(() => new Promise(done => { resolve = done }))
  const { app, root } = mount(DirectShip, { orderMode: 'product_order' })
  try {
    await settle()
    expect(text(root)).toContain('价格表加载中')
    expect(text(root)).not.toContain('ERP 尚未绑定可用价格表')
    resolve({ current_customer_id: 901, product_families: [], price_tables: [{ id: 71, table_name: '客户已绑定表', version_no: 'V1.0', list_type: 'retail' }] })
    await settle()
    expect(text(root)).toContain('客户已绑定表')
    expect(text(root)).not.toContain('价格表加载中')
  } finally { app.unmount() }
})

it('real inventory dropship entry displays authoritative bound table without charging purchased goods twice', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: { customer_id: 901, revision: 1, modes: [{ mode: 'stock', enabled: true, warehouse_code: 'CUSTOMER-901-FINISHED' }] }, product_families: [], price_tables: [{ id: 71, table_name: '客户已绑定表', version_no: 'V1.0', list_type: 'retail' }] })
  const { app, root } = mount(DirectShip, { entryMode: 'stock' })
  try {
    await settle()
    expect(text(root)).toContain('客户已绑定表')
    expect(text(root)).toContain('库存代发不重复收取商品货款')
    expect(text(root)).not.toContain('ERP 尚未绑定可用价格表')
  } finally { app.unmount() }
})

const purchaseFamily = {
  parent_product_id: 7, name: '测试成品', default_bom_spec_id: 20,
  specs: [{ product_id: 7, sku_id: 7, bom_spec_id: 20, bom_variant_id: 559, spec_name: '454g袋', spec_label: '454g袋', inventory_unit: '袋', sales_unit: '袋', migration_state: 'cutover', is_default: true }],
}
const purchaseSettings = { customer_id: 901, revision: 1, modes: [{ mode: 'stock', enabled: true, warehouse_code: 'CUSTOMER-901-FINISHED' }] }

function purchaseDraft(pinia: ReturnType<typeof createPinia>, mode: 'stock_purchase' | 'product_order' | 'direct_ship', delivery: 'customer_stock' | 'ship') {
  useCustomerOrderDraftStore(pinia).saveDraft(901, mode, {
    order_date: '2026-10-22', recipient: null, note: '测试购货留厂',
    lines: [selectDirectShipDraftProduct(createDirectShipDraftLine('purchase-line'), purchaseFamily)!],
    idempotency_key: 'runtime-retained-purchase', delivery_mode: delivery,
    delivery_warehouse_code: delivery === 'customer_stock' ? 'CUSTOMER-901-FINISHED' : '',
    return_to_direct_ship: mode === 'stock_purchase',
  })
}

it('real stock-purchase entry previews and submits retained goods without a recipient address', async () => {
  api.productCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [purchaseFamily], price_tables: [{ id: 71, table_name: '测试价格表' }], fulfillment_settings: purchaseSettings })
  api.previewProductOrder.mockResolvedValue({ can_submit: true, total_amount: 20, price_quote_token: 'retained-price-token', items: [] })
  api.createProductOrder.mockResolvedValue({ id: 90101 })
  const { app, root } = mount(DirectShip, { orderMode: 'product_order', stockPurchase: true, recipientAccess: false })
  try {
    await settle()
    expect(text(root)).toContain('提交购货订单')
    expect(text(root)).not.toContain('搜索并选择收件客户')
    const productSelector = find(root, node => node.type === 'view' && String(node.props.class || '').includes('selector-field') && text(node).includes('搜索并选择商品'))[0]
    await productSelector.props.onTap()
    await settle()
    const product = find(root, node => node.type === 'view' && String(node.props.class || '').includes('product-row'))[0]
    await product.props.onTap()
    await settle()
    expect(text(root)).toContain('454g袋')
    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    expect(submit.props.disabled).toBe(false)
    await submit.props.onTap()
    await settle()
    expect(api.recipients).not.toHaveBeenCalled()
    expect(api.createProductOrder).toHaveBeenCalledTimes(1)
    expect(api.previewProductOrder).toHaveBeenCalled()
    const command = api.createProductOrder.mock.calls[0][1]
    expect(command).toMatchObject({ delivery_mode: 'customer_stock', delivery_warehouse_code: 'CUSTOMER-901-FINISHED', recipient_name: '', recipient_phone: '', detail_address: '', price_quote_token: 'retained-price-token', items: [{ product_id: 7, bom_spec_id: 20, bom_variant_id: 559, spec_g: 0, qty: 1 }] })
    expect(command.fulfillment_mode).toBeUndefined()
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(uni.navigateBack).toHaveBeenCalledOnce()
  } finally { app.unmount() }
})

it('opens shipping drafts and fetches the address book only after consent, and drops a late response on withdrawal', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [purchaseFamily], price_tables: [] })
  let resolveAddresses!: (value: unknown) => void
  api.recipients.mockImplementation(() => new Promise(resolve => { resolveAddresses = resolve }))
  const allowed = Vue.ref(false)
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  purchaseDraft(pinia, 'direct_ship', 'ship')
  const restore = vi.spyOn(useCustomerOrderDraftStore(pinia), 'restoreDraft')
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { token: 'isolated', customerId: 901, entryMode: 'stock', recipientAccess: allowed.value }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    expect(api.directCatalog).toHaveBeenCalled()
    expect(restore).not.toHaveBeenCalled()
    expect(api.recipients).not.toHaveBeenCalled()
    expect(find(root, node => node.type === 'button' && node.props.class === 'primary submit')).toHaveLength(0)
    allowed.value = true
    await settle()
    expect(restore).toHaveBeenCalled()
    expect(api.recipients).toHaveBeenCalledTimes(1)
    allowed.value = false
    await settle()
    resolveAddresses({ rows: [{ customer_id: 901, recipient_name: '旧收件人', phone: '123', detail_address: '旧地址', is_default: true }] })
    await settle()
    expect(text(root)).not.toContain('旧收件人')
    expect(find(root, node => node.type === 'button' && node.props.class === 'primary submit')).toHaveLength(0)
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(api.createDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('clears recipient and invalidates in-flight quotes on inventory dispatch consent withdrawal while keeping quantity', async () => {
  const allowed = Vue.ref(true)
  const selection = { product_id: 7, bom_spec_id: 20, bom_variant_id: 559, product_name: '测试成品', spec_label: '454g袋', inventory_unit: '袋', available_qty: 24 }
  api.recipients.mockResolvedValueOnce({ rows: [{ customer_id: 901, recipient_name: '旧收件人', phone: '123', detail_address: '旧地址', is_default: true }] })
    .mockResolvedValueOnce({ rows: [{ customer_id: 901, recipient_name: '新收件人', phone: '456', detail_address: '新地址', is_default: true }] })
  let resolveOldQuote!: (value: unknown) => void
  api.previewDirectShip.mockImplementationOnce(() => new Promise(resolve => { resolveOldQuote = resolve }))
    .mockResolvedValue({ can_submit: true, price_quote_token: 'fresh-quote', fees: { service_fee_cents: 100 } })
  vi.useFakeTimers()
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { token: 'isolated', customerId: 901, entryMode: 'stock', inventorySelection: selection, recipientAccess: allowed.value }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    expect(text(root)).toContain('旧收件人')
    const quantity = find(root, node => node.type === 'input' && node.props.type === 'number')[0]
    await quantity.props.onInput({ detail: { value: '12' } })
    await vi.advanceTimersByTimeAsync(350)
    await settle()
    expect(api.previewDirectShip).toHaveBeenCalledTimes(1)
    allowed.value = false
    await settle()
    expect(text(root)).not.toContain('旧收件人')
    expect(api.createDirectShip).not.toHaveBeenCalled()
    allowed.value = true
    await settle()
    expect(text(root)).toContain('新收件人')
    expect(text(root)).not.toContain('旧收件人')
    expect(find(root, node => node.type === 'input' && node.props.type === 'number')[0].props.value).toBe(12)
    expect(api.previewDirectShip).toHaveBeenCalledTimes(2)
    expect(text(root)).toContain('1.00')
    resolveOldQuote({ can_submit: true, price_quote_token: 'stale-quote', fees: { service_fee_cents: 99900 } })
    await settle()
    expect(text(root)).toContain('1.00')
    expect(text(root)).not.toContain('999.00')
  } finally {
    app.unmount()
    vi.useRealTimers()
  }
})

it('real ordinary shipping still refuses preview and submit when the recipient is missing', async () => {
  api.productCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [purchaseFamily], price_tables: [{ id: 71, table_name: '测试价格表' }], fulfillment_settings: { customer_id: 901, revision: 1, modes: [] } })
  const { app, root } = mount(DirectShip, { orderMode: 'product_order' }, pinia => purchaseDraft(pinia, 'product_order', 'ship'))
  try {
    await settle()
    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    await submit.props.onTap()
    await settle()
    expect(text(root)).toContain('请选择完整的收件客户信息')
    expect(api.previewProductOrder).not.toHaveBeenCalled()
    expect(api.createProductOrder).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('real three-line retained purchase keeps both BOM specs of the same product and submits the latest quote', async () => {
  const obsidian = {
    parent_product_id: 8001, name: '曜石2.0', migration_state: 'cutover', default_bom_spec_id: 120,
    specs: [
      { product_id: 8001, sku_id: 8001, bom_spec_id: 120, bom_variant_id: 1120, spec_g: 0, spec_name: '454g袋装', spec_label: '454g袋装', inventory_unit: '袋', sales_unit: '袋', migration_state: 'cutover' },
      { product_id: 8001, sku_id: 8001, bom_spec_id: 119, bom_variant_id: 1119, spec_g: 0, spec_name: '227g袋装', spec_label: '227g袋装', inventory_unit: '袋', sales_unit: '袋', migration_state: 'cutover' },
    ],
  }
  const dawn = {
    parent_product_id: 7, name: '初晓', migration_state: 'cutover', default_bom_spec_id: 19,
    specs: [{ product_id: 7, sku_id: 7, bom_spec_id: 19, bom_variant_id: 558, spec_g: 0, spec_name: '227g袋装', spec_label: '227g袋装', inventory_unit: '袋', sales_unit: '袋', migration_state: 'cutover' }],
  }
  const expectedItems = [
    { product_id: 8001, bom_spec_id: 120, bom_variant_id: 1120, spec_g: 0, inventory_unit: '袋', sales_unit: '袋', qty: 1 },
    { product_id: 7, bom_spec_id: 19, bom_variant_id: 558, spec_g: 0, inventory_unit: '袋', sales_unit: '袋', qty: 4 },
    { product_id: 8001, bom_spec_id: 119, bom_variant_id: 1119, spec_g: 0, inventory_unit: '袋', sales_unit: '袋', qty: 4 },
  ]
  api.productCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [obsidian, dawn], price_tables: [{ id: 71, table_name: '测试价格表' }], fulfillment_settings: purchaseSettings })
  let quoteNumber = 0
  api.previewProductOrder.mockImplementation(async (_token, command) => ({
    can_submit: true, total_amount: 90, price_quote_token: `three-line-quote-${++quoteNumber}`,
    items: command.items.map((item: Record<string, unknown>) => ({ ...item, unit_price: 10 })),
  }))
  api.createProductOrder.mockResolvedValue({ id: 90102 })
  vi.useFakeTimers()
  const { app, root } = mount(DirectShip, { orderMode: 'product_order', stockPurchase: true })
  const cards = () => find(root, node => node.type === 'view' && String(node.props.class || '').includes('line-card'))
  async function chooseLine(index: number, name: string, spec: string, quantity: number) {
    const selector = find(cards()[index], node => node.type === 'view' && String(node.props.class || '').includes('selector-field'))[0]
    await selector.props.onTap()
    await settle()
    const product = find(root, node => node.type === 'view' && String(node.props.class || '').includes('product-row') && find(node, child => child.type === 'text' && child.props.class === 'option-name').some(child => text(child) === name))[0]
    await product.props.onTap()
    await settle()
    const specification = find(cards()[index], node => node.type === 'button' && String(node.props.class || '').includes('spec-choice') && text(node).includes(spec))[0]
    await specification.props.onTap()
    await settle()
    const input = find(cards()[index], node => node.type === 'input' && node.props.type === 'number')[0]
    input.props['onUpdate:modelValue'](quantity)
    input.props.onInput()
    await settle()
  }
  async function addLine() {
    await find(root, node => node.type === 'button' && node.props.class === 'add-line')[0].props.onTap()
    await settle()
  }
  try {
    await settle()
    await chooseLine(0, '曜石2.0', '454g袋装', 1)
    await addLine()
    await chooseLine(1, '初晓', '227g袋装', 4)
    await addLine()
    await chooseLine(2, '曜石2.0', '227g袋装', 4)
    await vi.advanceTimersByTimeAsync(350)
    await settle()
    expect(cards()).toHaveLength(3)
    expect(api.previewProductOrder).toHaveBeenCalledTimes(1)
    expect(api.previewProductOrder.mock.calls[0][1].items).toEqual(expectedItems)

    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    expect(submit.props.disabled).toBe(false)
    await submit.props.onTap()
    await settle()
    expect(api.previewProductOrder).toHaveBeenCalledTimes(2)
    expect(api.createProductOrder).toHaveBeenCalledTimes(1)
    const latestPreview = api.previewProductOrder.mock.calls[1][1]
    const command = api.createProductOrder.mock.calls[0][1]
    expect(latestPreview.items).toEqual(expectedItems)
    expect(command.items).toEqual(latestPreview.items)
    expect(command).toMatchObject({ delivery_mode: 'customer_stock', delivery_warehouse_code: 'CUSTOMER-901-FINISHED', recipient_name: '', recipient_phone: '', detail_address: '', price_quote_token: 'three-line-quote-2', idempotency_key: latestPreview.idempotency_key })
    expect(command.price_quote_token).not.toBe('three-line-quote-1')
    expect(command.fulfillment_mode).toBeUndefined()
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(uni.navigateBack).toHaveBeenCalledOnce()
  } finally { app.unmount(); vi.useRealTimers() }
})

it('real customer shipment records render shared ready-to-ship package status',async()=>{
 api.directCatalog.mockResolvedValue({current_customer_id:901,product_families:[],price_tables:[],fulfillment_settings:purchaseSettings})
 api.requests.mockResolvedValue({rows:[{id:8,request_no:'DSR-TEST',order_no:'SO-TEST',status:'reserved',fulfillment_mode:'stock',items:[],packages:[{id:1,order_id:116,order_no:'SO-TEST',status:'reserved',process_status:'库存待发货',ship_status:'待发货',fulfillment_progress:{label:'库存充足 · 可以发货',can_ship:true}}]}],total:1,total_pages:1})
 const {app,root}=mount(DirectShip,{orderMode:'direct_ship',token:'test',showCreate:false})
 try {await settle();expect(text(root)).toContain('库存充足 · 可以发货');expect(text(root)).not.toContain('生产：库存待发货')} finally{app.unmount()}
})


it('read-only direct ship shows scoped catalog and addresses without any order editing or requests', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [{ parent_product_id: 7, name: '客户咖啡', specs: [{ product_id: 7, spec_label: '454g袋', spec_g: 454 }] }] })
  api.recipients.mockResolvedValue({ rows: [{ id: 1, customer_id: 901, recipient_name: '张三', phone: '13800138000', detail_address: '测试路' }] })
  const { app, root } = mount(ReadOnlyShip, { entryMode: 'stock' })
  try {
    await settle()
    expect(text(root)).toContain('客户咖啡')
    expect(text(root)).toContain('454g袋')
    expect(text(root)).toContain('张三')
    expect(text(root)).toContain('客户只读预览')
    expect(text(root)).not.toContain('提交代发订单')
    expect(find(root, node => ['input', 'textarea', 'picker'].includes(node.type))).toHaveLength(0)
    expect(api.directCatalog).toHaveBeenCalledWith('isolated', 'stock')
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(api.createDirectShip).not.toHaveBeenCalled()
    expect(api.createProductOrder).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('read-only direct ship discards late data after changing customer', async () => {
  let finishCatalog!: (value: unknown) => void
  let finishAddress!: (value: unknown) => void
  api.directCatalog.mockReturnValueOnce(new Promise(resolve => { finishCatalog = resolve })).mockResolvedValueOnce({ current_customer_id: 902, product_families: [{ parent_product_id: 8, name: '客户乙商品', specs: [] }] })
  api.recipients.mockReturnValueOnce(new Promise(resolve => { finishAddress = resolve })).mockResolvedValueOnce({ rows: [] })
  const root: Node = { type: 'root', children: [], props: {} }
  const customer = Vue.ref(901)
  const token = Vue.ref('first')
  const app = renderer.createApp({ setup: () => () => h(ReadOnlyShip, { token: token.value, customerId: customer.value, entryMode: 'stock' }) })
  app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    customer.value = 902; token.value = 'second'; await settle()
    expect(text(root)).toContain('客户乙商品')
    finishCatalog({ current_customer_id: 901, product_families: [{ parent_product_id: 7, name: '客户甲商品', specs: [] }] })
    finishAddress({ rows: [{ id: 1, customer_id: 901, recipient_name: '客户甲地址', detail_address: '测试路' }] })
    await settle()
    expect(text(root)).toContain('客户乙商品')
    expect(text(root)).not.toContain('客户甲商品')
    expect(text(root)).not.toContain('客户甲地址')
  } finally { app.unmount() }
})


it('read-only direct ship retries failed data loads and rejects mixed customer records', async () => {
  api.directCatalog.mockRejectedValueOnce(new Error('网络异常')).mockResolvedValueOnce({ current_customer_id: 901, product_families: [] }).mockResolvedValueOnce({ current_customer_id: 901, product_families: [] })
  api.recipients.mockResolvedValueOnce({ rows: [] }).mockResolvedValueOnce({ rows: [{ id: 2, customer_id: 999, recipient_name: '其他客户', detail_address: '其他地址' }] }).mockResolvedValueOnce({ rows: [] })
  const { app, root } = mount(ReadOnlyShip, { entryMode: 'on_demand' })
  try {
    await settle()
    expect(text(root)).toContain('网络异常')
    await find(root, node => node.type === 'button' && text(node) === '重新加载')[0].props.onTap(); await settle()
    expect(text(root)).toContain('客户数据不匹配')
    expect(text(root)).not.toContain('其他客户')
    await find(root, node => node.type === 'button' && text(node) === '重新加载')[0].props.onTap(); await settle()
    expect(text(root)).toContain('暂无可用商品')
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(api.createDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('preview shows customer stock and a disabled full order form without touching drafts or quote APIs', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{...purchaseFamily, specs: [{...purchaseFamily.specs[0], physical_available_qty: 3, pending_inbound_qty: 6, pending_reserved_qty: 2, purchased_qty: 14, received_qty: 8}]}], price_tables: [{ id: 71, table_name: '测试价格表' }] })
  let store!: ReturnType<typeof useCustomerOrderDraftStore>
  const { app, root } = mount(DirectShip, { entryMode: 'stock', readOnly: true }, pinia => { store = useCustomerOrderDraftStore(pinia); vi.spyOn(store, 'restoreDraft'); vi.spyOn(store, 'saveDraft'); vi.spyOn(store, 'consumeRecipient') })
  try {
    await settle()
    expect(text(root)).toContain('客户只读预览')
    expect(text(root)).toContain('现货可用 3')
    expect(text(root)).toContain('虚拟库存可下单 4')
    expect(text(root)).toContain('待入库已预订 2')
    expect(text(root)).not.toContain('累计已购买')
    expect(text(root)).not.toContain('累计已入库')
    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    expect(submit.props.disabled).toBe(true)
    await submit.props.onTap(); await settle()
    expect(store.restoreDraft).not.toHaveBeenCalled()
    expect(store.saveDraft).not.toHaveBeenCalled()
    expect(store.consumeRecipient).not.toHaveBeenCalled()
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(api.createDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it.each([false, true])('stock summary shows available virtual inventory for readOnly=%s', async (readOnly) => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{...purchaseFamily, specs: [{...purchaseFamily.specs[0], physical_available_qty: 0, pending_inbound_qty: 9, pending_reserved_qty: 3, purchased_qty: 18, received_qty: 12}]}], price_tables: [] })
  const { app, root } = mount(DirectShip, { entryMode: 'stock', readOnly }, pinia => { if (!readOnly) purchaseDraft(pinia, 'direct_ship', 'ship') })
  try {
    await settle()
    const display = text(root)
    expect(display).toContain('现货可用 0袋')
    expect(display).toContain('待入库已预订 3袋')
    expect(display).toContain('虚拟库存可下单 6袋')
    expect(display).not.toContain('累计已购买')
    expect(display).not.toContain('累计已入库')
    expect(display).not.toContain('累计数量')
    expect(find(root, node => node.type === 'button' && text(node) === '商品下单')).toHaveLength(1)
  } finally { app.unmount() }
})

it.each([false, true])('shows retained purchase stock before any reservation for readOnly=%s', async (readOnly) => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{...purchaseFamily, specs: [{...purchaseFamily.specs[0], physical_available_qty: 0, pending_inbound_qty: 24, pending_reserved_qty: 0}]}], price_tables: [] })
  const { app, root } = mount(DirectShip, { entryMode: 'stock', readOnly })
  try {
    await settle()
    const stockRow = find(root, node => node.type === 'view' && String(node.props.class || '').includes('stock-overview-row'))[0]
    expect(text(stockRow)).toContain('现货可用 0袋')
    expect(text(stockRow)).toContain('虚拟库存可下单 24袋')
    expect(text(stockRow)).toContain('待入库已预订 0袋')
  } finally { app.unmount() }
})

it('stock summary shows virtual inventory during a shortage while order line retains top-up guidance', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{...purchaseFamily, specs: [{...purchaseFamily.specs[0], physical_available_qty: 0, pending_inbound_qty: 0, pending_reserved_qty: 0}]}], price_tables: [] })
  const { app, root } = mount(DirectShip, { entryMode: 'stock' }, pinia => purchaseDraft(pinia, 'direct_ship', 'ship'))
  try {
    await settle()
    const stockRow = find(root, node => node.type === 'view' && String(node.props.class || '').includes('stock-overview-row'))[0]
    expect(stockRow).toBeDefined()
    expect(text(stockRow)).toContain('现货可用 0袋')
    expect(text(stockRow)).toContain('待入库已预订 0袋')
    expect(text(stockRow)).toContain('虚拟库存可下单 0袋')
    expect(text(stockRow)).not.toContain('需补购')
    const line = find(root, node => node.type === 'view' && String(node.props.class || '').includes('stock-line-status'))[0]
    expect(text(line)).toContain('还需购货1袋')
    expect(find(root, node => node.type === 'button' && text(node) === '商品下单')).toHaveLength(1)
  } finally { app.unmount() }
})

it('preview topup navigates without saving a customer draft', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [purchaseFamily], price_tables: [] })
  let store!: ReturnType<typeof useCustomerOrderDraftStore>
  const { app, root } = mount(DirectShip, { entryMode: 'stock', readOnly: true }, pinia => { store = useCustomerOrderDraftStore(pinia); vi.spyOn(store, 'saveDraft') })
  try {
    await settle()
    const topup = find(root, node => node.type === 'button' && text(node) === '商品下单')[0]
    await topup.props.onTap(); await settle()
    expect(uni.navigateTo).toHaveBeenCalledWith(expect.objectContaining({url:'/pages/service/service?key=productOrder&stock_purchase=1'}))
    expect(store.saveDraft).not.toHaveBeenCalled()
    expect(api.previewDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('preview retained purchase uses its customer-scoped catalog without quotes or draft access', async () => {
  api.productCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [purchaseFamily], price_tables: [{ id: 71, table_name: '测试价格表' }], fulfillment_settings: purchaseSettings })
  let store!: ReturnType<typeof useCustomerOrderDraftStore>
  const { app, root } = mount(DirectShip, { orderMode: 'product_order', stockPurchase: true, readOnly: true }, pinia => { store = useCustomerOrderDraftStore(pinia); vi.spyOn(store, 'restoreDraft'); vi.spyOn(store, 'saveDraft') })
  try {
    await settle()
    expect(text(root)).toContain('客户只读预览')
    expect(text(root)).toContain('下单库存')
    expect(text(root)).toContain('测试价格表')
    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    expect(submit.props.disabled).toBe(true)
    await submit.props.onTap(); await settle()
    expect(store.restoreDraft).not.toHaveBeenCalled()
    expect(store.saveDraft).not.toHaveBeenCalled()
    expect(api.previewProductOrder).not.toHaveBeenCalled()
    expect(api.createProductOrder).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('preview rejects a catalog belonging to a different customer', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 902, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [purchaseFamily], price_tables: [] })
  const { app, root } = mount(DirectShip, { entryMode: 'stock', readOnly: true })
  try { await settle(); expect(text(root)).toContain('客户数据不匹配'); expect(text(root)).not.toContain('测试成品') }
  finally { app.unmount() }
})

it('preview discards an old catalog when the customer and token change', async () => {
  let completeOld!: (value: unknown) => void
  api.directCatalog.mockImplementation((token: string) => token === 'old-token'
    ? new Promise(resolve => { completeOld = resolve })
    : Promise.resolve({ current_customer_id: 902, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '新客户商品' }], price_tables: [] }))
  const identity = Vue.reactive({ token: 'old-token', customerId: 901 })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock', readOnly: true }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    identity.token = 'new-token'; identity.customerId = 902
    await settle()
    completeOld({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '旧客户商品' }], price_tables: [] })
    await settle()
    expect(text(root)).toContain('新客户商品')
    expect(text(root)).not.toContain('旧客户商品')
  } finally { app.unmount() }
})

it('changing a normal customer session to preview rejects the old in-flight catalog and quote', async () => {
  let completeOld!: (value: unknown) => void
  api.directCatalog.mockImplementation((token: string) => token === 'customer-token'
    ? new Promise(resolve => { completeOld = resolve })
    : Promise.resolve({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '只读商品' }], price_tables: [] }))
  const identity = Vue.reactive({ token: 'customer-token', customerId: 901, readOnly: false })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock' }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    identity.token = 'preview-token'; identity.readOnly = true
    await settle()
    completeOld({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '过期客户商品' }], price_tables: [] })
    await settle()
    expect(text(root)).toContain('只读商品')
    expect(text(root)).not.toContain('过期客户商品')
    expect(api.previewDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('leaving preview rejects an old preview catalog for the same customer', async () => {
  let completeOld!: (value: unknown) => void
  api.directCatalog.mockImplementation((token: string) => token === 'preview-token'
    ? new Promise(resolve => { completeOld = resolve })
    : Promise.resolve({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '客户新商品' }], price_tables: [] }))
  const identity = Vue.reactive({ token: 'preview-token', customerId: 901, readOnly: true })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock' }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    identity.token = 'customer-token'; identity.readOnly = false
    await settle()
    completeOld({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '旧预览商品' }], price_tables: [] })
    await settle()
    expect(text(root)).toContain('客户新商品')
    expect(text(root)).not.toContain('旧预览商品')
  } finally { app.unmount() }
})

it('switching to preview removes real customer in-memory draft content', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [{ ...purchaseFamily, name: '客户目录商品' }], price_tables: [] })
  const identity = Vue.reactive({ token: 'customer-token', customerId: 901, readOnly: false })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  purchaseDraft(pinia, 'direct_ship', 'ship')
  const store = useCustomerOrderDraftStore(pinia)
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock' }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    expect(text(root)).toContain('测试成品')
    const spy = vi.spyOn(store, 'restoreDraft')
    identity.token = 'preview-token'; identity.readOnly = true
    await settle()
    expect(text(root)).not.toContain('测试成品')
    expect(find(root, node => node.type === 'textarea')[0].props.modelValue || '').toBe('')
    expect(spy).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('preview to customer transition supports recipient handoff', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [purchaseFamily], price_tables: [] })
  const identity = Vue.reactive({ token: 'preview-token', customerId: 901, readOnly: true })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock' }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    identity.token = 'customer-token'; identity.readOnly = false
    await settle()
    const handler = vi.mocked(uni.$on).mock.calls.find(call => call[0] === 'customer-order-recipient-selected')?.[1] as (event: unknown) => void
    expect(handler).toBeTypeOf('function')
    useCustomerOrderDraftStore(pinia).stageRecipient(901, 'direct_ship', {recipient_name:'新地址',phone:'123',detail_address:'街道'}, 'stock')
    handler({ customerID: 901, orderMode: 'direct_ship', fulfillmentMode: 'stock' }); await settle()
    expect(text(root)).toContain('新地址')
  } finally { app.unmount() }
})

it('a successful old submission cannot clear or navigate the newly previewed session', async () => {
  let completeCreate!: (value: unknown) => void
  api.productCatalog.mockResolvedValue({ current_customer_id: 901, product_families: [purchaseFamily], price_tables: [{ id: 71, table_name: '测试价格表' }], fulfillment_settings: purchaseSettings })
  api.previewProductOrder.mockResolvedValue({ can_submit: true, total_amount: 20, price_quote_token: 'retained-price-token', items: [] })
  api.createProductOrder.mockImplementation(() => new Promise(resolve => { completeCreate = resolve }))
  const identity = Vue.reactive({ token: 'customer-token', customerId: 901, readOnly: false })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  purchaseDraft(pinia, 'stock_purchase', 'customer_stock')
  const store = useCustomerOrderDraftStore(pinia), clear = vi.spyOn(store, 'clearDraft')
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, orderMode: 'product_order', stockPurchase: true }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    const submit = find(root, node => node.type === 'button' && String(node.props.class || '').includes('submit'))[0]
    const pending = submit.props.onTap()
    await settle()
    expect(api.createProductOrder).toHaveBeenCalledTimes(1)
    identity.token = 'preview-token'; identity.readOnly = true
    await settle()
    completeCreate({ id: 90101 }); await pending; await settle()
    expect(clear).not.toHaveBeenCalled()
    expect(uni.navigateBack).not.toHaveBeenCalled()
    expect(uni.showToast).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('leaving preview restores the customer draft recipient', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'stock', fulfillment_settings: purchaseSettings, product_families: [purchaseFamily], price_tables: [] })
  const identity = Vue.reactive({ token: 'preview-token', customerId: 901, readOnly: true })
  const root: Node = { type: 'root', children: [], props: {} }, pinia = createPinia()
  useCustomerOrderDraftStore(pinia).saveDraft(901, 'direct_ship', { order_date: '2026-11-11', recipient: {recipient_name:'保留收件人',phone:'123',detail_address:'收件地址'}, note:'', lines: [selectDirectShipDraftProduct(createDirectShipDraftLine('saved'), purchaseFamily)!], idempotency_key:'restore-recipient', fulfillment_mode:'stock' }, 'stock')
  const app = renderer.createApp({ setup: () => () => h(DirectShip, { recipientAccess: true, ...identity, entryMode: 'stock' }) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle(); identity.token = 'customer-token'; identity.readOnly = false; await settle()
    expect(text(root)).toContain('保留收件人')
  } finally { app.unmount() }
})

it('纯待入库的代发预订沿用库存代发预览和提交，并指定原购货权益', async () => {
  vi.useFakeTimers()
  const source = {entitlement_id:37,order_no:'SO-5',product_id:105,bom_spec_id:303,bom_variant_id:1855,spec_g:0,item_name:'生豆',spec:'1kg',unit:'kg',pending_inbound_qty:60,pending_reserved_qty:12,available_to_reserve_qty:48,orderable_qty:48,can_reserve_dispatch:true}
  api.assets.mockResolvedValue({rows:[],pending_inbound:[source]})
  const inventory = mount(Inventory,{})
  try {
    await settle()
    expect(text(inventory.root)).toContain('可新下代发量 48 kg')
    const reserve = find(inventory.root, node => node.type === 'button' && text(node)==='预订代发')[0]
    await reserve.props.onTap()
    expect(uni.navigateTo).toHaveBeenCalledWith(expect.objectContaining({url:expect.stringContaining('reserve_inbound=1')}))
  } finally {inventory.app.unmount()}
  api.recipients.mockResolvedValue({rows:[{id:11,customer_id:901,recipient_name:'客户',phone:'13900000000',province:'云南省',city:'昆明市',district:'五华区',detail_address:'测试地址',is_default:true}]})
  api.previewDirectShip.mockResolvedValue({can_submit:true,stock_ready:false,price_quote_token:'p',fee_quote_token:'f',fees:{service_fee_cents:0}})
  api.createDirectShip.mockResolvedValue({id:55})
  const selection = {product_id:105,bom_spec_id:303,bom_variant_id:1855,spec_g:0,product_name:'生豆',spec_label:'1kg',inventory_unit:'kg',available_qty:48,source_entitlement_id:37,order_no:'SO-5'}
  const {app,root} = mount(DirectShip,{entryMode:'stock',inventorySelection:selection,recipientAccess:true})
  try {
    await settle()
    expect(api.availability).not.toHaveBeenCalled()
    expect(text(root)).toContain('可新下代发量 48 kg')
    const quantity = find(root,node=>node.type==='input' && node.props.type==='number')[0]
    await quantity.props.onInput({detail:{value:'12'}})
    await vi.advanceTimersByTimeAsync(350); await settle()
    const command = api.previewDirectShip.mock.calls.at(-1)?.[1]
    expect(command).toMatchObject({fulfillment_mode:'stock',source_entitlement_id:37,items:[{product_id:105,bom_spec_id:303,qty:12}]})
    expect(command.physical_stock_only).toBeUndefined()
    const submit = find(root,node=>node.type==='button' && text(node)==='提交代发申请')[0]
    expect(submit.props.disabled).toBe(false)
    await submit.props.onTap(); await settle()
    expect(api.createDirectShip.mock.calls.at(-1)?.[1]).toMatchObject({...command,price_quote_token:'p'})
  } finally {app.unmount(); vi.useRealTimers()}
})

it.each([true, false])('opens a searchable, scrollable product catalog without changing the form (readOnly=%s)', async readOnly => {
  const families = Array.from({ length: 32 }, (_, index) => ({
    ...purchaseFamily, parent_product_id: index + 7, name: '测试商品' + index, customer_product_display_name: '可选商品' + index,
    specs: [{ ...purchaseFamily.specs[0], product_id: index + 7, sku_id: index + 7 }],
  }))
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'on_demand', product_families: families, price_tables: [{ id: 71, table_name: '客户已绑定表' }] })
  const { app, root } = mount(DirectShip, { entryMode: 'on_demand', readOnly })
  try {
    await settle()
    const button = find(root, node => node.type === 'button' && text(node).includes('可用商品'))[0]
    expect(button).toBeDefined()
    expect(text(root)).not.toContain('可选商品0')
    const before = text(root)
    await button.props.onTap(); await settle()
    const list = find(root, node => node.type === 'scroll-view' && String(node.props.class).includes('product-list'))[0]
    expect(list).toBeDefined()
    expect(text(list)).toContain('可选商品0')
    expect(text(list)).toContain('454g袋')
    expect(text(list)).not.toContain('可选商品31')
    await find(list, node => node.type === 'button' && text(node).includes('加载更多'))[0].props.onTap(); await settle()
    expect(text(list)).toContain('可选商品31')
    const search = find(root, node => node.type === 'input' && String(node.props.class).includes('search-input'))[0]
    search.props['onUpdate:modelValue']('可选商品31'); await settle()
    expect(text(list)).toContain('可选商品31')
    expect(text(list)).not.toContain('可选商品0')
    await find(list, node => String(node.props.class).includes('product-row'))[0].props.onTap(); await settle()
    await find(root, node => text(node) === '关闭' && node.props.onTap)[0].props.onTap(); await settle()
    expect(text(root)).toBe(before)
    expect(api.previewDirectShip).not.toHaveBeenCalled()
    expect(api.createDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it.each(['catalog', 'address'])('rejects the wrong %s customer before a writable delegated order', async source => {
  api.directCatalog.mockResolvedValue({ current_customer_id: source === 'catalog' ? 902 : 901, fulfillment_mode: 'on_demand', product_families: [purchaseFamily], price_tables: [] })
  api.recipients.mockResolvedValue({ rows: [{ customer_id: 902, recipient_name: '错误收件人', phone: '1', detail_address: '测试', is_default: true }] })
  const { app, root } = mount(DirectShip, { token: 'acting-token', entryMode: 'on_demand' })
  try {
    await settle()
    expect(text(root)).toContain('客户数据不匹配')
    expect(text(root)).not.toContain('错误收件人')
    expect(api.createDirectShip).not.toHaveBeenCalled()
  } finally { app.unmount() }
})

it('keeps the delegated token, recipient, quantity and precise specification from catalog through quote and submit', async () => {
  api.directCatalog.mockResolvedValue({ current_customer_id: 901, fulfillment_mode: 'on_demand', product_families: [purchaseFamily], price_tables: [{ id: 71, table_name: '客户价格表' }] })
  api.recipients.mockResolvedValue({ rows: [{ customer_id: 901, recipient_name: '隔离测试', phone: '123', detail_address: '测试地址', is_default: true }] })
  api.previewDirectShip.mockResolvedValue({ can_submit: true, price_quote_token: 'tier-quote', fee_quote_token: 'fees', total_amount: 100 })
  api.createDirectShip.mockResolvedValue({ id: 999 })
  const { app, root } = mount(DirectShip, { token: 'acting-token', entryMode: 'on_demand' })
  try {
    await settle()
    await find(root, node => node.type === 'view' && String(node.props.class).includes('selector-field') && text(node).includes('搜索并选择商品'))[0].props.onTap()
    await settle()
    await find(root, node => String(node.props.class).includes('product-row'))[0].props.onTap()
    await settle()
    const qty = find(root, node => node.type === 'input' && node.props.type === 'number')[0]
    qty.props['onUpdate:modelValue'](24); qty.props.onInput()
    await settle()
    await find(root, node => node.type === 'button' && text(node).includes('可用商品'))[0].props.onTap()
    await settle()
    await find(root, node => text(node) === '关闭' && node.props.onTap)[0].props.onTap()
    await settle()
    await find(root, node => node.type === 'button' && text(node) === '提交代发订单')[0].props.onTap()
    await settle()
    const command = { fulfillment_mode: 'on_demand', recipient_name: '隔离测试', items: [expect.objectContaining({ product_id: 7, bom_spec_id: 20, bom_variant_id: 559, qty: 24 })] }
    expect(api.previewDirectShip).toHaveBeenCalledWith('acting-token', expect.objectContaining(command))
    expect(api.createDirectShip).toHaveBeenCalledWith('acting-token', expect.objectContaining({ ...command, price_quote_token: 'tier-quote', fee_quote_token: 'fees' }))
    expect(api.createDirectShip).toHaveBeenCalledTimes(1)
  } finally { app.unmount() }
})
