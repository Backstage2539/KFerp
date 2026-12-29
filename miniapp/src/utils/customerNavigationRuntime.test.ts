import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as Vue from 'vue'
import { createRenderer, h, nextTick, ssrContextKey } from 'vue'
import { createPinia } from 'pinia'
import { readFileSync } from 'node:fs'
import { compileScript, compileTemplate, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import MainTabBar from '../components/MainTabBar.vue'
import EnvironmentBadge from '../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../components/PullUpBrandFooter.vue'
import Service from '../pages/service/service.vue'
import ProcessingHistoryPanel from '../components/ProcessingHistoryPanel.vue'
import CustomerProcessingCharges from '../components/CustomerProcessingCharges.vue'
import InventoryDetail from '../pages/customer-inventory-detail/customer-inventory-detail.vue'
import CustomerProcessingPanel from '../components/CustomerProcessingPanel.vue'
import CustomerRoastOrder from '../components/CustomerRoastOrder.vue'
import CustomerProcessingPlan from '../components/CustomerProcessingPlan.vue'
import CustomerWorkOrderForm from '../components/CustomerWorkOrderForm.vue'
import CustomerWorkOrderReceipt from '../components/CustomerWorkOrderReceipt.vue'
import CustomerProcessingQuote from '../components/CustomerProcessingQuote.vue'
import ProcessingProducts from '../pages/customer-processing-products/customer-processing-products.vue'
import ProcessingCreate from '../pages/processing-request-create/processing-request-create.vue'
import ProcessingDetail from '../pages/processing-request-detail/processing-request-detail.vue'
import { useSessionStore } from '../stores/session'
import { useInventoryShipPrefillStore } from '../stores/inventoryShipPrefill'
import { useProcessingProductStartStore } from '../stores/processingProductStart'

const hooks = vi.hoisted(() => ({ load: [] as Array<(query: Record<string, string>) => void>, show: [] as Array<() => void> }))
const api = vi.hoisted(() => ({ me: vi.fn(), services: vi.fn(), inventory: vi.fn(), assets: vi.fn(), shipCatalog: vi.fn(), batches: vi.fn(), processing: vi.fn(), processingDetail: vi.fn(), processingCatalog: vi.fn(), types:vi.fn(), quote:vi.fn(), create:vi.fn() }))
vi.mock('@dcloudio/uni-app', () => ({
  onLoad: (callback: (query: Record<string, string>) => void) => hooks.load.push(callback),
  onShow: (callback: () => void) => hooks.show.push(callback),
  onHide: vi.fn(), onPageScroll: vi.fn(), onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))
vi.mock('../utils/registrationSession', () => ({ restoreRegistrationSession: vi.fn(async () => {}) }))
vi.mock('../components/CustomerPricePreview.vue', async () => {
  const { h } = await import('vue')
  return { default: { props: ['usageCode'], setup: (props: { usageCode: string }) => () => h('view', { 'data-price-preview': props.usageCode }, `价表：${props.usageCode}`) } }
})
vi.mock('../api/customerPortal', async importOriginal => ({
  ...await importOriginal<typeof import('../api/customerPortal')>(),
  fetchMe: api.me, fetchServicePage: api.services, fetchCustomerInventory: api.inventory, fetchCustomerAssetInventory: api.assets, fetchDirectShipCatalog: api.shipCatalog,
  fetchCustomerInventoryBatches: api.batches, fetchProcessingRequests: api.processing,
  fetchProcessingCatalog: api.processingCatalog, fetchProcessingRequestDetail: api.processingDetail, fetchWorkOrderTypes:api.types, previewProcessingRequest:api.quote, createProcessingRequest:api.create,
}))
vi.mock('../components/CustomerDirectShipPanel.vue', async () => {
  const { h } = await import('vue')
  return { default: { props: ['showCreate'], setup: (props: { showCreate?: boolean }) => () => h('view', { 'data-shipment-panel': true }, `创建表单:${props.showCreate}`) } }
})
vi.mock('../components/CustomerBillsPanel.vue', async () => {
  const { h } = await import('vue')
  return { default: { props: ['token'], setup: (props: { token: string }) => () => h('view', { 'data-bills-token': props.token }, '费用账单') } }
})

type Node = { type: string; children: Node[]; parent?: Node; props: Record<string, any>; text?: string; [key: string]: any }
const renderer = createRenderer<Node, Node>({
  createElement: type => ({ type, children: [], props: {}, ownerDocument: { activeElement: null }, tagName: type.toUpperCase(), addEventListener() {}, removeEventListener() {}, getRootNode() { return { activeElement: null } } }),
  createText: text => ({ type: '#text', text, children: [], props: {} }), createComment: text => ({ type: '#comment', text, children: [], props: {} }),
  setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text; node.children = [] }, patchProp: (node, key, _old, value) => { node.props[key] = value },
  insert: (node, parent, anchor) => { if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node); node.parent = parent; const index = anchor ? parent.children.indexOf(anchor) : -1; if (index < 0) parent.children.push(node); else parent.children.splice(index, 0, node) },
  remove: node => { if (node?.parent) node.parent.children = node.parent.children.filter(child => child !== node) }, parentNode: node => node?.parent || null,
  nextSibling: node => node?.parent?.children[node.parent.children.indexOf(node) + 1] || null,
})
function clientRender(component: any, path: string) {
  const { descriptor } = parse(readFileSync(new URL(path, import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: path })
  const template = compileTemplate({ id: path, filename: path, source: descriptor.template!.content, compilerOptions: { hoistStatic: false, bindingMetadata: script.bindings, isCustomElement: tag => ['view', 'text', 'scroll-view', 'picker', 'switch', 'checkbox'].includes(tag) } })
  const code = ts.transpileModule(template.code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
    .replace(/import \{([^}]+)\} from ["']vue["'];?/g, (_all, bindings: string) => `const {${bindings.replace(/ as /g, ':')}}=Vue`).replace('export function render', 'function render')
  component.render = new Function('Vue', code + ';return render')(Vue)
}
clientRender(CustomerWorkOrderReceipt, '../components/CustomerWorkOrderReceipt.vue')
clientRender(MainTabBar, '../components/MainTabBar.vue')
clientRender(EnvironmentBadge, '../components/EnvironmentBadge.vue')
clientRender(PullUpBrandFooter, '../components/PullUpBrandFooter.vue')
clientRender(Service, '../pages/service/service.vue')
clientRender(ProcessingHistoryPanel, '../components/ProcessingHistoryPanel.vue')
clientRender(CustomerProcessingCharges, '../components/CustomerProcessingCharges.vue')
clientRender(InventoryDetail, '../pages/customer-inventory-detail/customer-inventory-detail.vue')
clientRender(CustomerProcessingPanel, '../components/CustomerProcessingPanel.vue')
clientRender(CustomerRoastOrder, '../components/CustomerRoastOrder.vue')
clientRender(CustomerProcessingPlan, '../components/CustomerProcessingPlan.vue')
clientRender(CustomerWorkOrderForm, '../components/CustomerWorkOrderForm.vue')
clientRender(CustomerProcessingQuote, '../components/CustomerProcessingQuote.vue')
clientRender(ProcessingProducts, '../pages/customer-processing-products/customer-processing-products.vue')
clientRender(ProcessingCreate, '../pages/processing-request-create/processing-request-create.vue')
clientRender(ProcessingDetail, '../pages/processing-request-detail/processing-request-detail.vue')

function text(node: Node): string { return (node.type === '#comment' ? '' : node.text || '') + node.children.map(text).join('') }
function find(node: Node, predicate: (node: Node) => boolean): Node[] { return [...(predicate(node) ? [node] : []), ...node.children.flatMap(child => find(child, predicate))] }
function mount(component: any, props: Record<string, unknown> = {}, capabilities = ['processing', 'settlement'], accountType = 'customer') {
  const root: Node = { type: 'root', children: [], props: {} }
  const app = renderer.createApp({ setup: () => () => h(component, props) })
  const pinia = createPinia()
  app.use(pinia)
  const session = useSessionStore(pinia)
  session.$patch({ token: 'isolated', currentCustomerID: 901, accountType, capabilities: capabilities.map(code => ({ code, enabled: true })) })
  app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  return { app, root, pinia, session }
}
async function settle() { for (let i = 0; i < 12; i++) await Promise.resolve(); await nextTick() }
async function openPage(query: Record<string, string>) {
  hooks.load.forEach(callback => callback(query))
  await nextTick()
  hooks.show.forEach(callback => callback())
  await settle()
}
function click(node: Node) { node.props.onTap({ stopPropagation() {} }) }

beforeEach(() => {
  vi.clearAllMocks(); hooks.load.length = 0; hooks.show.length = 0
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'production')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://erp.qacoohee.com/app')
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
  vi.stubGlobal('uni', { getStorageSync: vi.fn(), setStorageSync: vi.fn(), removeStorageSync: vi.fn(), reLaunch: vi.fn(), navigateTo: vi.fn(), navigateBack: vi.fn(), redirectTo:vi.fn(), setNavigationBarTitle: vi.fn(), pageScrollTo: vi.fn(), showToast: vi.fn(), $on: vi.fn(), $off: vi.fn() })
  api.me.mockResolvedValue({ mini_user_id: 10, current_customer_id: 901, account_type: 'customer', capabilities: [{ code: 'processing', enabled: true }, { code: 'settlement', enabled: true }] })
  api.services.mockResolvedValue({ key: 'orders', title: '旧订单标题', orders: [], has_more: false })
  api.inventory.mockResolvedValue({ rows: [{ product_id: 7, spec_g: 454, warehouses: ['CUSTOMER-901'] }] })
  api.shipCatalog.mockResolvedValue({ product_families: [] })
  api.assets.mockResolvedValue({ rows: [] })
  api.batches.mockResolvedValue({ rows: [{ product_id: 7, spec_g: 454, batch_id: 1, warehouse: 'CUSTOMER-901', related_orders: [{ order_id: 19, order_no: 'SO & 19', reserved_qty: 1 }] }] })
  api.processing.mockResolvedValue({ rows: [] })
  api.processingDetail.mockResolvedValue({ request: { id: 6, request_no: 'PR-6', status: 'pending', items: [{ id: 1, product_id: 7, spec_g: 454, related_orders: [{ order_id: 19, order_no: 'SO & 19', reserved_qty: 1 }] }] } })
})

describe('real customer navigation interactions', () => {
  it.each([
    { route: 'settlement', capabilities: ['processing'], bills: false, charges: false, history: '', denied: true },
    { route: 'settlement', capabilities: ['settlement'], bills: true, charges: false, history: '', denied: false },
    { route: 'settlement', capabilities: ['processing', 'settlement'], bills: true, charges: true, history: '加工账单与历史报表', denied: false },
    { route: 'processing', capabilities: ['processing'], bills: false, charges: false, history: '代加工历史与报表', denied: false },
  ])('gates the saved $route service entry with $capabilities', async ({route, capabilities, bills, charges, history, denied}) => {
    const { app, root } = mount(Service, {}, capabilities)
    try {
      await openPage({ key: route })
      const content = text(root)
      expect(content.includes('费用账单')).toBe(bills)
      expect(content.includes('累计费用')).toBe(charges)
      expect(content.includes('当前客户未开通费用查看')).toBe(denied)
      const reports = find(root, n => n.type === 'button' && /历史与?报表/.test(text(n)))
      expect(reports.map(text)).toEqual(history ? [history + ' · 查看'] : [])
    } finally { app.unmount() }
  })

  it('does not let an older order error clear the latest loading state', async () => {
    let rejectOld!: (error: Error) => void
    let resolveNew!: (value: unknown) => void
    api.services.mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectOld = reject }))
      .mockImplementationOnce(() => new Promise(resolve => { resolveNew = resolve }))
    const { app, root } = mount(Service)
    try {
      await openPage({ key: 'orders' })
      hooks.show.forEach(callback => callback()); await settle()
      expect(api.services).toHaveBeenCalledTimes(2)
      rejectOld(new Error('过期的错误')); await settle()
      expect(text(root)).toContain('加载中')
      expect(text(root)).not.toContain('过期的错误')
      resolveNew({ key: 'orders', title: '我的订单', orders: [], has_more: false }); await settle()
      expect(text(root)).not.toContain('加载中')
    } finally { app.unmount() }
  })

  it('does not overwrite another customer order list with a stale response', async () => {
    let resolveOld!: (value: unknown) => void
    let resolveNew!: (value: unknown) => void
    api.services.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve }))
      .mockImplementationOnce(() => new Promise(resolve => { resolveNew = resolve }))
    const { app, root, session } = mount(Service)
    try {
      await openPage({ key: 'orders' })
      session.currentCustomerID = 902
      await nextTick()
      hooks.show.forEach(callback => callback()); await settle()
      expect(api.services).toHaveBeenCalledTimes(2)
      resolveNew({ key: 'orders', title: '我的订单', orders: [{ id: 2, order_no: 'NEW-CUSTOMER', receiver_address: '地址 B' }], has_more: false }); await settle()
      expect(text(root)).toContain('NEW-CUSTOMER')
      resolveOld({ key: 'orders', title: '我的订单', orders: [{ id: 1, order_no: 'OLD-CUSTOMER', receiver_address: '地址 A' }], has_more: false }); await settle()
      expect(text(root)).toContain('NEW-CUSTOMER')
      expect(text(root)).not.toContain('OLD-CUSTOMER')
    } finally { app.unmount() }
  })
  it('retains customer price usages after opening orders with a partial context', async () => {
    const binding = { customer_id: 901, customer_name: '测试客户', role: 'owner', status: 'approved' }
    const context = { mini_user_id: 10, current_customer_id: 901, account_type: 'customer', bindings: [binding], capabilities: [{ code: 'direct_ship', enabled: true }], fulfillment_modes: ['stock', 'on_demand'] }
    api.me.mockResolvedValue(context)
    api.services.mockResolvedValue({ key: 'orders', title: '我的订单', orders: [], has_more: false, theme_key: 'clean_ops', current_customer_id: 901 })
    const orderPage = mount(Service, {}, ['direct_ship'])
    orderPage.session.applyContext(context as Parameters<typeof orderPage.session.applyContext>[0])
    try {
      await openPage({ key: 'orders', source: 'official' })
      expect(orderPage.session.fulfillmentModes).toEqual(['stock', 'on_demand'])
      orderPage.app.unmount()
      hooks.load.length = 0; hooks.show.length = 0
      const BeanCenter = (await import('../pages/bean-list-center/bean-list-center.vue')).default
      clientRender(BeanCenter, '../pages/bean-list-center/bean-list-center.vue')
      const root: Node = { type: 'root', children: [], props: {} }
      const app = renderer.createApp({ setup: () => () => h(BeanCenter) })
      app.use(orderPage.pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
      try {
        hooks.show.forEach(callback => callback()); await settle()
        expect(text(root)).toContain('下单价格表')
        expect(text(root)).toContain('一件代发价格表')
        expect(find(root, node => node.props['data-price-preview'] === 'product_order')).toHaveLength(1)
      } finally { app.unmount() }
    } finally { orderPage.app.unmount() }
  })
  it('lets a page marked home return to the actual home root', () => {
    const { app, root } = mount(MainTabBar, { current: 'home' })
    try { click(find(root, node => String(node.props.class || '').includes('tab-item') && text(node) === '首页')[0]); expect(uni.reLaunch).toHaveBeenCalledWith({ url: '/pages/index/index' }) }
    finally { app.unmount() }
  })

  it('lets processing shipment pages open official orders even when both highlight orders', () => {
    const { app, root } = mount(MainTabBar, { current: 'orders' })
    try { click(find(root, node => String(node.props.class || '').includes('tab-item') && text(node) === '我的订单')[0]); expect(uni.reLaunch).toHaveBeenCalledWith({ url: '/pages/service/service?key=orders&source=official' }) }
    finally { app.unmount() }
  })

  it('hides fees without settlement and hides the entire customer tab bar for employees', () => {
    let page = mount(MainTabBar, { current: 'home' }, ['processing'])
    try { expect(text(page.root)).not.toContain('费用'); expect(text(page.root)).toContain('我的订单') }
    finally { page.app.unmount() }
    page = mount(MainTabBar, { current: 'home' }, ['settlement'], 'employee')
    try { expect(text(page.root)).toBe(''); expect(find(page.root, node => String(node.props.class || '').includes('tab-item'))).toHaveLength(0) }
    finally { page.app.unmount() }
  })

  it('uses one searchable order page for processing customers from either existing entry', async () => {
    const { app, root } = mount(Service)
    try {
      for (const query of [{ key: 'orders', source: 'official' }, { key: 'orders' }] as Array<Record<string, string>>) {
        await openPage(query)
        expect(find(root, node => node.type === 'text' && node.props.class === 'title').map(text)).toEqual(['我的订单'])
        expect(find(root, node => node.props['data-shipment-panel'])).toHaveLength(0)
        expect(find(root, node => node.type === 'button' && text(node) === '代加工发货')).toHaveLength(0)
        expect(find(root, node => node.type === 'button' && text(node) === '订货')).toHaveLength(1)
        const dropship = find(root, node => node.type === 'button' && text(node) === '代发')[0]
        expect(dropship).toBeDefined()
        click(dropship)
        await settle()
        expect(api.services).toHaveBeenLastCalledWith('isolated', 'orders', expect.objectContaining({ order_kind: 'dropship', page: 1 }))
      }
    } finally { app.unmount() }
  })

  it('keeps the processing-only shipment shortcut out of ordinary customers orders', async () => {
    api.me.mockResolvedValue({ current_customer_id: 901, account_type: 'customer', capabilities: [{ code: 'product_order', enabled: true }] })
    const { app, root } = mount(Service, {}, ['product_order'])
    try {
      await openPage({ key: 'orders', source: 'official' })
      expect(find(root, node => node.type === 'text' && node.props.class === 'title').map(text)).toEqual(['我的订单'])
      expect(find(root, node => node.type === 'button' && text(node) === '代加工发货')).toHaveLength(0)
    }
    finally { app.unmount() }
  })

  it('keeps inventory deep links read-only for production even when the source still has a packing action', async () => {
    const stock = { product_id: 7, item_id: 7, inventory_type: 'finished_product', bom_spec_id: 17, bom_variant_id: 18, item_name: '熟豆 A', unit: 'kg' }
    api.inventory.mockResolvedValue({ rows: [{ ...stock, warehouses: ['客户仓'] }] })
    api.assets.mockResolvedValue({ rows: [{ ...stock, display_category: 'semi_finished', stock_actions: ['pack'], processing_routes: [{ action: 'pack', product_id: 9, bom_spec_id: 19 }] }] })
    const { app, root } = mount(InventoryDetail)
    try {
      await openPage({ product_id: '7', bom_spec_id: '17', bom_variant_id: '18' })
      expect(find(root, n => n.type === 'button' && /代发|寄给收件人/.test(text(n)))).toHaveLength(0)
      expect(find(root, n => n.type === 'button' && text(n) === '分装成袋')).toHaveLength(0)
      expect(text(root)).toContain('库存批次')
      expect(uni.navigateTo).not.toHaveBeenCalled()
    } finally { app.unmount() }
  })

  it('opens an inventory related order in official orders and preserves the encoded keyword', async () => {
    const { app, root } = mount(InventoryDetail)
    try {
      await openPage({ product_id: '7', spec_g: '454' })
      const order = find(root, node => node.props.class === 'related-order')[0]
      expect(order).toBeDefined(); click(order)
      expect(uni.navigateTo).toHaveBeenCalledWith({ url: '/pages/service/service?key=orders&source=official&q=SO%20%26%2019' })
    } finally { app.unmount() }
  })

  it('links only an available deliverable line from a mixed processing request', async () => {
    api.processingDetail.mockResolvedValue({ request: { id: 6, request_no:'PR-6', items: [
      {id:1,product_id:11,bom_spec_id:21,qty:3,product_name:'散装熟豆',inventory_unit:'kg'},
      {id:2,product_id:12,bom_spec_id:22,bom_variant_id:32,qty:6,product_name:'袋装豆',inventory_unit:'袋'},
    ] } })
    api.shipCatalog.mockResolvedValue({ current_customer_id:901,fulfillment_mode:'stock',product_families:[{specs:[{product_id:12,bom_spec_id:22,bom_variant_id:32,available_qty:5}]}] })
    const {app,root,session}=mount(ProcessingDetail,{},['processing','direct_ship'])
    session.fulfillmentModes=['stock']
    try {
      await openPage({ id:'6' })
      const buttons = find(root, n => n.type === 'button' && text(n).includes('使用现货'))
      expect(buttons).toHaveLength(1)
      click(buttons[0])
      expect(uni.navigateTo).toHaveBeenCalledWith({url:'/pages/service/service?key=directShip&fulfillment_mode=stock'})
    } finally { app.unmount() }
  })

  it('opens a processing related order in official orders and preserves the encoded keyword', async () => {
    const { app, root } = mount(ProcessingDetail)
    try {
      await openPage({ id: '6' })
      const order = find(root, node => node.props.class === 'order')[0]
      expect(order).toBeDefined(); click(order)
      expect(uni.navigateTo).toHaveBeenCalledWith({ url: '/pages/service/service?key=orders&source=official&q=SO%20%26%2019' })
    } finally { app.unmount() }
  })
})

it('opens real customer order, price and billing routes with a customer-scoped preview and no customer user or binding', async () => {
  const preview = { mini_user_id: 0, current_customer_id: 74, current_customer_name: '客户甲', account_type: 'preview', bindings: [], capabilities: [{code:'direct_ship',enabled:true},{code:'settlement',enabled:true}], fulfillment_modes: ['stock'] as Array<'stock' | 'on_demand'> }
  api.me.mockResolvedValue(preview)
  api.services.mockResolvedValue({ key: 'orders', title: '我的订单', orders: [{ id: 1, order_no: 'SO-PREVIEW', receiver_address: '客户甲地址' }], has_more: false, theme_key: 'clean_ops', current_customer_id: 74 })
  const orderPage = mount(Service, {}, ['direct_ship', 'settlement'])
  orderPage.session.setToken('employee-token')
  orderPage.session.applyContext({ mini_user_id: 9, current_customer_id: 0, bindings: [], capabilities: [], account_type: 'employee', roles: ['admin'] })
  orderPage.session.beginCustomerPreview('preview-token', preview)
  try {
    await openPage({ key: 'orders', source: 'official' })
    expect(api.services).toHaveBeenCalledWith('preview-token', 'orders', expect.anything())
    expect(text(orderPage.root)).toContain('SO-PREVIEW')
    expect(orderPage.session.accountType).toBe('preview')
    expect(orderPage.session.miniUserID).toBe(0)
    expect(orderPage.session.bindings).toEqual([])
    orderPage.app.unmount(); hooks.load.length = 0; hooks.show.length = 0
    const BeanCenter = (await import('../pages/bean-list-center/bean-list-center.vue')).default
    clientRender(BeanCenter, '../pages/bean-list-center/bean-list-center.vue')
    const priceRoot: Node = { type:'root', children:[], props:{} }, priceApp = renderer.createApp({ setup: () => () => h(BeanCenter) })
    priceApp.use(orderPage.pinia); priceApp.provide(ssrContextKey, { modules:new Set() }); priceApp.mount(priceRoot)
    try {
      hooks.show.forEach(callback => callback()); await settle()
      expect(find(priceRoot, node => node.props['data-price-preview'] === 'product_order')).toHaveLength(1)
      expect(text(priceRoot)).not.toContain('查看受限价格表请先登录客户账号')
    } finally { priceApp.unmount() }
    hooks.load.length = 0; hooks.show.length = 0
    const billRoot: Node = { type:'root', children:[], props:{} }, billApp = renderer.createApp({ setup: () => () => h(Service) })
    billApp.use(orderPage.pinia); billApp.provide(ssrContextKey, { modules:new Set() }); billApp.mount(billRoot)
    try {
      await openPage({ key: 'settlement' })
      expect(find(billRoot, node => node.props['data-bills-token'] === 'preview-token')).toHaveLength(1)
    } finally { billApp.unmount() }
  } finally { orderPage.app.unmount() }
})

it('returns a customer preview to the selected customer home from the home tab', async () => {
  const Index = (await import('../pages/index/index.vue')).default
  const GuestHome = (await import('../components/GuestHome.vue')).default
  clientRender(GuestHome, '../components/GuestHome.vue')
  clientRender(Index, '../pages/index/index.vue')
  const { app, session } = mount(Index)
  session.$patch({token:'admin-preview.scoped',previewEmployeeToken:'employee-token',accountType:'preview',currentCustomerID:901,bindings:[]})
  try {
    hooks.show.forEach(callback => callback())
    await settle()
    expect(uni.reLaunch).toHaveBeenCalledWith({url:'/pages/home/home'})
  } finally { app.unmount() }
})

it('shows existing production history without a creation entry', async () => {
  api.processing.mockResolvedValue({ rows: [{ id: 441, request_no: 'PJ-0000000441', status: 'awaiting_schedule' }] })
  const view = mount(CustomerProcessingPanel, { token: 'isolated', customerId: 901 })
  try {
    await settle()
    expect(text(view.root)).toContain('PJ-0000000441')
    expect(text(view.root)).not.toContain('新建工单')
    click(find(view.root, node => node.props.class === 'request' && text(node).includes('PJ-0000000441'))[0])
    expect(uni.navigateTo).toHaveBeenCalledWith(expect.objectContaining({ url: '/pages/processing-request-detail/processing-request-detail?id=441' }))
  } finally { view.app.unmount() }
})

const staleProductionLinks: Record<string, string>[] = [
  {},
  { material_id: '7', source: 'stock' },
  { work_order_type_id: '42', product_id: '27', bom_spec_id: '193' },
  { work_order_type_id: '42', type_version_id: '12', product_id: '27', bom_spec_id: '193' },
]
it.each(staleProductionLinks)('redirects stale production links to the product catalogue (%j)', async query => {
  api.types.mockResolvedValue({ rows: [privateCatalogProduct] })
  const view = mount(ProcessingCreate)
  try {
    await openPage(query)
    expect(uni.redirectTo).toHaveBeenCalledWith(expect.objectContaining({ url: '/pages/customer-processing-products/customer-processing-products' }))
    expect(find(view.root, node => node.type === 'input' || node.type === 'picker')).toHaveLength(0)
    expect(api.quote).not.toHaveBeenCalled()
    expect(api.create).not.toHaveBeenCalled()
  } finally { view.app.unmount() }
})

const privateCatalogProduct = {
  id: 42, version_id: 12, name: '袋装拼配', output_kind: 'bagged', output_unit: '件', output_grams: 500,
  product_id: 27, product_name: 'A 产品', bom_spec_id: 193, bom_variant_id: 643, spec_name: '500 g',
  bom_components: [
    { material_id: 1, name: '客户原料一', owner_type: 'customer', unit: 'kg', quantity_per_unit: .25, ratio_pct: 50 },
    { material_id: 2, name: '客户原料二', owner_type: 'customer', unit: 'kg', quantity_per_unit: .15, ratio_pct: 30 },
    { material_id: 3, name: '厂供原料', owner_type: 'factory', unit: 'kg', quantity_per_unit: .1, ratio_pct: 20 },
  ],
}

it('uses the same stable SKU from the product list for production and dispatch', async () => {
  api.types.mockResolvedValue({ rows: [privateCatalogProduct, { id: 12, name: '单料焙炒' }] })
  api.assets.mockResolvedValue({ rows: [{ product_id: 27, bom_spec_id: 193, bom_variant_id: 643, stock_actions: ['dispatch'], dispatch_available_qty: 50 }] })
  const view = mount(ProcessingProducts, {}, ['processing', 'direct_ship'])
  view.session.$patch({ fulfillmentModes: ['stock'] })
  try {
    await openPage({})
    expect(text(view.root)).toContain('A 产品')
    expect(text(view.root)).toContain('可发货 50 件')
    expect(text(view.root)).not.toContain('单料焙炒')
    click(find(view.root, node => node.type === 'button' && text(node) === '生产')[0])
    const production = vi.mocked(uni.navigateTo).mock.calls[0][0]
    expect(production.url).toContain('work_order_type_id=42&type_version_id=12&product_id=27&bom_spec_id=193')
    production.complete?.({ errMsg: 'ok' })
    await settle()
    click(find(view.root, node => node.type === 'button' && text(node) === '发货')[0])
    expect(uni.navigateTo).toHaveBeenLastCalledWith(expect.objectContaining({ url: '/pages/service/service?key=directShip&fulfillment_mode=stock&inventory_dispatch=1' }))
    expect(useInventoryShipPrefillStore(view.pinia).consume(901)).toMatchObject({ product_id: 27, bom_spec_id: 193, available_qty: 50 })
  } finally { view.app.unmount() }
})

it('opens product A already selected, quotes all three owners and submits 50 without a source picker', async () => {
  const materials = privateCatalogProduct.bom_components.map((component, index) => ({
    material_id: component.material_id, material_name: component.name, owner_type: component.owner_type, ratio_pct: component.ratio_pct,
    unit: 'kg', component_type: 'material', required_g: [12500, 7500, 5000][index],
  }))
  api.types.mockResolvedValue({rows: [privateCatalogProduct, { ...privateCatalogProduct, product_id: 28, product_name: 'B 产品' }]})
  api.quote.mockResolvedValue({can_submit:true, materials, pricing_quote: {
    template_name: '测试计费', version_no: 1, total_amount: 180,
    lines: [{ fee_type: 'processing', fee_name: '加工', base_quantity: 50, billing_unit: '件', unit_price: 3, amount: 150 },
      { fee_type: 'material', fee_name: '厂供原料', base_quantity: 5, billing_unit: 'kg', unit_price: 6, amount: 30 }],
  }})
  api.create.mockResolvedValue({id:555, request_no:'PJ-0000000555', status:'awaiting_schedule'})
  const view = mount(ProcessingCreate)
  useProcessingProductStartStore(view.pinia).stage(901, { typeID: 42, versionID: 12, productID: 27, specID: 193 })
  try {
    await openPage({ work_order_type_id: '42', type_version_id: '12', product_id: '27', bom_spec_id: '193' })
    expect(text(view.root)).toContain('A 产品')
    expect(text(view.root)).not.toContain('B 产品')
    expect(find(view.root, el => el.type === 'picker')).toHaveLength(0)
    find(view.root, el => el.type === 'input')[0].props['onUpdate:modelValue']('50')
    await vi.waitFor(() => expect(text(view.root)).toContain('12.5 kg'))
    expect(text(view.root)).toContain('客户原料二 · 客户提供 · 30%')
    expect(text(view.root)).toContain('厂供原料 · 工厂提供 · 20%')
    expect(text(view.root)).toContain('预计加工费 ¥150.00')
    expect(text(view.root)).toContain('预计厂供材料费 ¥30.00')
    const submit = find(view.root, el => el.type === 'button' && text(el) === '确认提交')[0]
    click(submit); click(submit)
    await settle()
    expect(api.create).toHaveBeenCalledTimes(1)
    expect(api.create).toHaveBeenCalledWith('isolated', {
      work_order_type_id:42, type_version_id:12, product_id:27, bom_spec_id:193, qty:50, idempotency_key:expect.any(String),
    })
    expect(api.create.mock.calls[0][1]).toEqual(api.quote.mock.calls[0][1])
    expect(text(view.root)).toContain('PJ-0000000555')
  } finally { view.app.unmount() }
})

it('rejects a handed-off SKU when the published BOM version changes after the selection', async () => {
  api.types.mockResolvedValue({ rows: [{ ...privateCatalogProduct, version_id:13 }] })
  const view = mount(ProcessingCreate)
  useProcessingProductStartStore(view.pinia).stage(901, { typeID: 42, versionID: 12, productID: 27, specID: 193 })
  try {
    await openPage({ work_order_type_id: '42', type_version_id: '12', product_id: '27', bom_spec_id: '193' })
    expect(api.types).toHaveBeenCalledWith('isolated')
    expect(uni.redirectTo).toHaveBeenCalledWith(expect.objectContaining({ url: '/pages/customer-processing-products/customer-processing-products' }))
    expect(find(view.root, node => node.type === 'input')).toHaveLength(0)
  } finally { view.app.unmount() }
})

it('shows the frozen mix and actual inbound quantity in processing detail', async () => {
  api.processingDetail.mockResolvedValue({ request: {
    id: 555, request_no: 'PJ-0000000555', work_order_type_name: '袋装拼配', status: 'in_progress',
    items: [{ id: 1, product_id: 27, product_name: 'A 产品', bom_spec_id: 193, qty: 50, actual_inbound_qty: 30, inventory_unit: '件',
      materials: [{ material_id: 3, material_name: '厂供原料', owner_type: 'factory', ratio_pct: 20, unit: 'kg', required_g: 5000 }] }],
  } })
  const view = mount(ProcessingDetail, {}, ['processing'])
  try {
    await openPage({ id: '555' })
    expect(text(view.root)).toContain('入库 30')
    expect(text(view.root)).toContain('当时的 BOM 组成')
    expect(text(view.root)).toContain('厂供原料 · 工厂提供')
    expect(text(view.root)).toContain('20% · 5 kg')
    expect(text(view.root)).not.toContain('预计加工费')
  } finally { view.app.unmount() }
})

it('selects a batch, shares beans with compatible filters, confirms one PJ without a separate output form', async () => {
  api.types.mockResolvedValue({rows:[{...privateCatalogProduct,roast_required:true}]})
  api.quote.mockImplementation(async (_token, { roast_batch: { input_g, lines } }) => {
    const filter = lines?.length > 1
    return {can_submit:!!input_g,roast_batch:{input_g,revision:'r5',capacity_g:[4000],output_g:3200,remaining_g:filter?0:2200,
      options:[{work_order_type_id:42,kind:'bean',spec_name:'500 g'},{work_order_type_id:80,kind:'filter',product_name:'挂耳',spec_name:'10 g',maximum_qty:filter?0:220},{work_order_type_id:81,kind:'carton',spec_name:'10 袋/盒',parent_type_id:80,bags_per_box:10}],
      lines:lines?.map((line:{box_type_id?:number},i:number)=>({...line,qty:i?220:2,maximum_qty:i?220:6,box_qty:line.box_type_id?22:0,loose_qty:0}))}}
  })
  api.create.mockResolvedValue({id:444,request_no:'PJ-444',status:'awaiting_schedule'})
  const view=mount(ProcessingCreate)
  const button=(label:string)=>find(view.root,el=>el.type==='button' && text(el).includes(label))[0]
  useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
  try {
    await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
    expect(text(view.root)).not.toMatch(/目标数量|留厂|带走|散袋去向/)
    click(button('4 kg'));await settle()
    expect(text(view.root)).toContain('最多 220 袋')
    expect(text(view.root)).not.toContain('最低')
    click(button('挂耳'));await settle()
    click(button('10 袋/盒'));await settle()
    expect(text(view.root)).toContain('22 盒')
    const submit=button('确认提交')
    click(submit);click(submit);await settle()
    expect(api.create).toHaveBeenCalledTimes(1)
    expect(api.create.mock.calls[0][1]).toMatchObject({work_order_type_id:42,roast_batch:{input_g:4000,revision:'r5',lines:[{work_order_type_id:42,fill:true},{work_order_type_id:80,fill:true,box_type_id:81}]}})
    expect(text(view.root)).toContain('PJ-444')
  } finally {view.app.unmount()}
})

it('keeps batch-only products out of standalone production and blocks obsolete handoffs', async () => {
  api.types.mockResolvedValue({rows:[{...privateCatalogProduct,roast_downstream:true}]})
  const list = mount(ProcessingProducts)
  try {
    await openPage({})
    expect(find(list.root,n=>n.type==='button' && text(n)==='生产')).toHaveLength(0)
  } finally { list.app.unmount() }
  hooks.load.length=0
  hooks.show.length=0
  const view = mount(ProcessingCreate)
  useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
  try {
    await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
    expect(uni.redirectTo).toHaveBeenCalledWith({url:'/pages/customer-processing-products/customer-processing-products'})
    expect(text(view.root)).not.toContain('目标数量')
  } finally { view.app.unmount() }
})

it('shows a frozen roast line and actual quantities without a per-line increase shortcut',async()=>{
  api.processingDetail.mockResolvedValue({request:{id:6, request_no:'PJ-6',status:'completed',
    roast_batch:{input_g:4000,output_g:3200,remaining_g:16,actual_output_g:3180,actual_remaining_g:6,
      options:[{work_order_type_id:54,kind:'filter',product_name:'挂耳',spec_name:'10 g'},{work_order_type_id:55,kind:'carton',bags_per_box:10}],
      lines:[{work_order_type_id:54,qty:173,box_type_id:55,box_qty:17,loose_qty:3,actual_qty:172,actual_box_qty:17}]},
    items:[{id:1,qty:17,inventory_unit:'盒',can_increase:true}]}})
  const view=mount(ProcessingDetail)
  try {
    await openPage({id:'6'})
    const content=text(view.root)
    expect(content).toMatch(/预计熟豆.*3200 g/)
    expect(content).toMatch(/实际熟豆.*3180 g/)
    expect(content).toMatch(/17 盒.*散袋 3 袋/)
    expect(content).not.toMatch(/保存加量|申请数量/)
  } finally {view.app.unmount()}
})

it('shows the exact packaging gap and disables submission without requiring dates or pricing choices',async()=>{
  api.types.mockResolvedValue({rows:[{...privateCatalogProduct,roast_required:true}]})
  api.quote.mockImplementation(async (_token, { roast_batch: { input_g, lines } }) => ({
    can_submit:false,materials:[{material_name:'咖啡豆铝膜袋',unit:'个',owner_type:'customer',required_units:6,shortage_units:2}],
    roast_batch:{input_g,revision:'rv',capacity_g:[4000],output_g:3200,remaining_g:200,options:[{work_order_type_id:42,kind:'bean',spec_name:'500 g'}],
      lines:lines?.map((line:{fill:boolean})=>({...line,qty:6,maximum_qty:6}))}
  }))
  const view=mount(ProcessingCreate,{},['processing'])
  useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
  try {
    await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
    click(find(view.root,n=>n.type==='button' && text(n)==='4 kg')[0])
    await settle()
    expect(text(view.root)).toMatch(/咖啡豆铝膜袋.*缺 2 个/)
    expect(text(view.root)).not.toMatch(/期望日期|预计加工费/)
    expect(find(view.root,n=>n.type==='button' && text(n)==='确认提交')[0].props.disabled).toBe(true)
  } finally {view.app.unmount()}
})

it('switches between a roast preset and a custom weight strictly above the smallest enabled preset',async()=>{
  api.types.mockResolvedValue({rows:[{...privateCatalogProduct,roast_required:true}]})
  api.quote.mockImplementation(async (_token,{roast_batch:b})=>({
    can_submit:!!b.input_g,
    roast_batch:{...b,revision:'current',capacity_g:[4000,3000],output_g:2800,remaining_g:300,options:[],
      lines:b.lines?.map((line:{fill:boolean})=>({...line,qty:5,maximum_qty:5}))}
  }))
  api.create.mockResolvedValue({id:820,request_no:'PJ-820',status:'awaiting_schedule'})
  const view=mount(ProcessingCreate)
  const button=(label:string)=>find(view.root,el=>el.type==='button' && text(el).includes(label))[0]
  useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
  try{
    await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
    const custom=find(view.root,n=>n.type==='input' && n.props.type==='digit')[0]
    expect(custom).toBeTruthy()
    click(button('4 kg'));await settle()
    click(button('3 kg'));await settle()
    expect(api.quote.mock.calls.at(-1)?.[1].roast_batch.input_g).toBe(3000)
    click(button('4 kg'));await settle()
    custom.props.onInput({detail:{value:'3'}});await settle()
    expect(text(view.root)).toMatch(/必须大于.*3 kg/)
    expect(button('确认提交')?.props.disabled ?? true).toBeTruthy()
    custom.props.onInput({detail:{value:'3.5'}});await new Promise(r=>setTimeout(r,300));await settle()
    expect(api.quote.mock.calls.at(-1)?.[1].roast_batch.input_g).toBe(3500)
    expect(text(view.root)).toContain('2800 g')
    click(button('确认提交'));await settle()
    expect(api.create).toHaveBeenCalledTimes(1)
    expect(api.create.mock.calls[0][1].roast_batch).toMatchObject({input_g:3500,custom:true,revision:'current'})
  }finally{view.app.unmount()}
})

it.each([true, false])('passes server-confirmed write access and separate consent to delegated direct ship (acting=%s)', async acting => {
  const { acceptRecipientConsent } = await import('./recipientConsent')
  const { session, app, root } = mount(Service, {}, ['direct_ship'])
  const preview = { mini_user_id: 0, current_customer_id: 74, account_type: 'preview', bindings: [], capabilities: [{code:'direct_ship',enabled:true}], can_act_for_customer: acting, acting_employee_id: acting ? 92 : 0 }
  session.applyContext({ mini_user_id: 9, current_customer_id: 0, bindings: [], capabilities: [], account_type: 'employee', employee_id: 92, roles: ['admin'] })
  try {
    session.beginCustomerPreview('acting-token', preview, acting)
    await openPage({ key: 'directShip', fulfillment_mode: 'on_demand' })
    const panel = () => find(root, node => node.props['data-shipment-panel'])[0].props
    expect(panel()['read-only']).toBe(!acting)
    expect(panel()['recipient-access']).toBe(!acting)
    if (acting) {
      acceptRecipientConsent(session)
      await settle()
      expect(panel()['recipient-access']).toBe(true)
      expect(panel().token).toBe('acting-token')
    }
  } finally { app.unmount() }
})

it('keeps the customer name and exit available during delegated compact inventory dispatch', async () => {
  const { session, app, root, pinia } = mount(Service, {}, ['direct_ship'])
  session.applyContext({ mini_user_id: 9, current_customer_id: 0, bindings: [], capabilities: [], account_type: 'employee', employee_id: 92, roles: ['sales'] })
  try {
    session.beginCustomerPreview('acting-token', { mini_user_id: 0, current_customer_id: 74, current_customer_name: '客户甲', account_type: 'preview', bindings: [], capabilities: [{code:'direct_ship',enabled:true}], can_act_for_customer: true, acting_employee_id: 92 }, true)
    useInventoryShipPrefillStore(pinia).stage(74, { product_id: 7, product_name: '测试品', spec_label: '454g', inventory_unit: '袋', available_qty: 1 })
    await openPage({ key: 'directShip', fulfillment_mode: 'stock', inventory_dispatch: '1' })
    expect(text(root)).toContain('代客操作 · 客户甲')
    expect(text(root)).toContain('返回员工工作台')
    expect(find(root, node => node.props.class === 'main-tabbar')).toHaveLength(0)
  } finally { app.unmount() }
})

it('does not create a draft from a production deep link in read-only preview', async () => {
  api.processingDetail.mockResolvedValue({ request: { id: 6, request_no: 'PR-6', items: [{ id: 2, product_id: 12, bom_spec_id: 22, qty: 6, product_name: '测试商品', inventory_unit: '袋' }] } })
  api.shipCatalog.mockResolvedValue({ product_families: [{ specs: [{ product_id: 12, bom_spec_id: 22, available_qty: 5 }] }] })
  const { app, root, session } = mount(ProcessingDetail, {}, ['processing', 'direct_ship'])
  session.$patch({ accountType: 'preview', previewEmployeeToken: 'employee-token', fulfillmentModes: ['stock'] })
  try {
    await openPage({ id: '6' })
    expect(text(root)).not.toContain('使用现货或在制产出继续下单')
  } finally { app.unmount() }
})

describe('processing customer delivery and supply', () => {
  it.each([
    ['received', '已入库'], ['partially_received', '部分入库'], ['pending_receipt', '待入库'],
  ])('keeps retained %s orders separate from shipments, including expanded rows', async (delivery_status, inbound) => {
    api.services.mockResolvedValue({key:'orders', title:'我的订单', orders:[{
      id:7, order_kind:'purchase', order_no:'R7', delivery_mode:'customer_stock', delivery_status,
      receiver_address:'不能展示的旧地址', receiver_name:'旧收件人', process_status:'待生产', ship_status:'未发货',
      fulfillment_progress:{label:'待生产 · '+inbound, inbound}, pay_status:'未付款',
    }]})
    const view=mount(Service)
    try {
      await openPage({key:'orders'})
      expect(text(view.root)).toContain('留厂库存 · '+inbound+' · 未付款')
      click(find(view.root,n=>n.type==='button' && text(n)==='展开详情')[0])
      await settle()
      expect(text(view.root)).not.toMatch(/待生产|未发货|无需发货|收件人|旧地址|物流待更新|运费：/)
    } finally { view.app.unmount() }
  })

  it('still shows shipping and tracking once for regular orders', async () => {
    api.services.mockResolvedValue({key:'orders', title:'我的订单', orders:[{
      id:8, delivery_mode:'ship', receiver_address:'地址 B', ship_status:'已发货', fulfillment_progress:{label:'已发货'},
      logistics_event:{status:'in_transit'},pay_status:'已付款',
    }]})
    const view=mount(Service)
    try {
      await openPage({key:'orders'})
      expect(text(view.root)).toContain('地址 B')
      expect(text(view.root)).toContain('已发货 · 运输中 · 已付款')
      expect(text(view.root).match(/已发货/g)).toHaveLength(1)
    } finally { view.app.unmount() }
  })

  it('distinguishes powder to grind, reserved inputs and packaging from true shortages', async () => {
    api.quote.mockResolvedValue({can_submit:false,items:[{operations:[{operation_name:'磨粉'},{operation_name:'挂耳生产'}]}],materials:[
      {material_id:8,material_name:'咖啡粉',unit:'kg',owner_type:'customer',is_semi_finished:true,required_g:6450,available_g:3450,virtual_available_g:2000,shortage_g:3000,
       upstream:{material_id:4,material_name:'熟豆',required_g:5000,available_g:2000,reserved_g:3000,shortage_g:3000,output_g:5000,reserved_by:[{id:201,request_no:'REQ-201'}]}},
      {material_id:9,material_name:'挂耳包',unit:'pic',owner_type:'customer',required_units:645,reserved_units:645,available_units:0,shortage_units:645,reserved_by:[{id:203,request_no:'REQ-203'}]},
    ]})
    const view=mount(CustomerWorkOrderForm,{token:'isolated',product:privateCatalogProduct,showFees:false})
    try {
      find(view.root,n=>n.type==='input')[0].props['onUpdate:modelValue']('645')
      await vi.waitFor(()=>expect(text(view.root)).toContain('挂耳包'))
      const content=text(view.root)
      expect(content).toMatch(/咖啡粉.*现有可用 1.45 kg.*需磨粉 5 kg/)
      expect(content).toMatch(/熟豆.*需 5 kg.*可用 2 kg.*已占用 3 kg.*需补 3 kg/)
      expect(content).toMatch(/挂耳包.*可用 0 个.*已占用 645 个.*需补 645 个/)
      expect(content).not.toMatch(/咖啡粉 · 客户提供|pic/)
      const links=find(view.root,n=>n.type==='button'&&text(n).includes('查看占用工单'))
      expect(links.map(text)).toEqual(['查看占用工单 REQ-201','查看占用工单 REQ-203'])
      click(links[1])
      expect(uni.navigateTo).toHaveBeenCalledWith(expect.objectContaining({url:'/pages/processing-request-detail/processing-request-detail?id=203'}))
      expect(find(view.root,n=>n.type==='button'&&text(n)==='确认提交')[0].props.disabled).toBeTruthy()
    } finally { view.app.unmount() }
  })

  it('shows only the net grinding demand when beans are sufficient and the order can proceed', async () => {
    api.quote.mockResolvedValue({can_submit:true,items:[{operations:[{operation_name:'磨粉'}]}],materials:[
      {material_id:8,material_name:'咖啡粉',unit:'kg',owner_type:'customer',required_g:6450,available_g:12000,virtual_available_g:10550,
       upstream:{material_id:4,material_name:'熟豆',required_g:5000,available_g:10550,shortage_g:0,output_g:5000}},
    ]})
    const view=mount(CustomerWorkOrderForm,{token:'isolated',product:privateCatalogProduct,showFees:false})
    try {
      find(view.root,n=>n.type==='input')[0].props['onUpdate:modelValue']('645')
      await vi.waitFor(()=>expect(text(view.root)).toContain('咖啡粉'))
      expect(text(view.root)).toContain('需磨粉 5 kg')
      expect(text(view.root)).not.toMatch(/需补|客户提供.*咖啡粉|咖啡粉 · 客户提供/)
      expect(find(view.root,n=>n.type==='button'&&text(n)==='确认提交')[0].props.disabled).toBeFalsy()
    } finally { view.app.unmount() }
  })

  it('gates dispatch on the exact variant and separates pending supply from physical stock', async () => {
    const second={...privateCatalogProduct,id:43,bom_spec_id:194,bom_variant_id:644,spec_name:'250 g'}
    api.types.mockResolvedValue({rows:[privateCatalogProduct, second]})
    api.assets.mockResolvedValue({rows:[
      {product_id:27,bom_spec_id:193,bom_variant_id:800,stock_actions:['dispatch'],dispatch_available_qty:99},
      {product_id:27,bom_spec_id:193,stock_actions:['dispatch'],dispatch_available_qty:88},
      {product_id:27,bom_spec_id:194,bom_variant_id:644,stock_actions:['dispatch'],dispatch_available_qty:3},
    ]})
    api.shipCatalog.mockResolvedValue({current_customer_id:901,fulfillment_mode:'stock',product_families:[{specs:[{
      product_id:27,bom_spec_id:193,bom_variant_id:643,physical_available_qty:0,pending_inbound_qty:12,pending_reserved_qty:2,available_qty:8,
    }]}]})
    const view=mount(ProcessingProducts,{},['processing','direct_ship'])
    view.session.$patch({fulfillmentModes:['stock']})
    try {
      await openPage({})
      expect(text(view.root)).toMatch(/500 g.*可发货 0 件.*可预订 8 件.*250 g.*可发货 3 件/)
      expect(text(view.root)).not.toContain('99 件')
      const actions=find(view.root,n=>n.type==='button'&&text(n)==='发货')
      expect(actions).toHaveLength(1)
      click(actions[0])
      expect(useInventoryShipPrefillStore(view.pinia).consume(901)).toMatchObject({bom_spec_id:194,bom_variant_id:644,available_qty:3})
    } finally {view.app.unmount()}
  })

  it('keeps physical dispatch usable while the pending list loads and ignores a stale customer response',async()=>{
    let finish!:(value:unknown)=>void
    api.shipCatalog.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve}))
    api.types.mockResolvedValue({rows:[privateCatalogProduct]})
    api.assets.mockResolvedValue({rows:[{product_id:27,bom_spec_id:193,bom_variant_id:643,stock_actions:['dispatch'],dispatch_available_qty:2}]})
    const view=mount(ProcessingProducts,{},['processing','direct_ship'])
    view.session.$patch({fulfillmentModes:['stock']})
    try {
      await openPage({})
      expect(text(view.root)).toContain('正在核对可预订数量')
      expect(text(view.root)).toContain('可发货 2 件')
      const ship=find(view.root,n=>n.type==='button'&&text(n)==='发货')[0]
      view.session.$patch({currentCustomerID:902})
      finish({current_customer_id:901,fulfillment_mode:'stock',product_families:[{specs:[{product_id:27,bom_spec_id:193,bom_variant_id:643,pending_inbound_qty:12}]}]})
      await settle()
      expect(text(view.root)).not.toMatch(/可发货 2 件|可预订 12 件/)
      click(ship)
      expect(uni.navigateTo).not.toHaveBeenCalled()
    } finally {view.app.unmount()}
  })

  it.each([false,true])('prevents an empty dispatch and gives a next step when inventory load fails=%s',async(failed)=>{
    api.types.mockResolvedValue({rows:[privateCatalogProduct]})
    if(failed)api.assets.mockRejectedValue(new Error('offline'))
    const view=mount(ProcessingProducts,{},['processing','direct_ship'])
    view.session.$patch({fulfillmentModes:['stock']})
    try {
      await openPage({})
      expect(find(view.root,n=>n.type==='button'&&text(n)==='发货')).toHaveLength(0)
      expect(text(view.root)).toContain(failed?'重新加载库存':'工单记录')
      expect(text(view.root)).toContain('生产')
      expect(uni.navigateTo).not.toHaveBeenCalled()
    } finally {view.app.unmount()}
  })
})

describe('PR856 按规格匹配的生产需求', () => {
  const product = {...privateCatalogProduct,dynamic_processing:true,roast_downstream:true,output_unit:'盒',spec_name:'10袋装'}
  const plan = {revision:'snapshot-A',output_operation:'成品装盒',unit:'盒',target_qty:10,ready_qty:6,pending_qty:4,batches:[],nodes:[
    {name:'挂耳包',depth:0,unit:'袋',required:100,available:20,used:20,produce:80,shortage:0,operation:'制袋',owner_type:'customer'},
    {name:'外袋',depth:1,unit:'个',required:80,available:40,used:40,produce:0,shortage:40,operation:'',owner_type:'factory'},
  ]}
  const quote = {template_name:'隔离计费',version_no:12,total_amount:32,lines:[{fee_name:'制袋＋装盒',base_quantity:8,billing_unit:'盒',unit_price:4,amount:32}]}
  it('允许动态挂耳从商品页发起，提交完整目标并绑定核料版本，客户库存只读', async () => {
    api.types.mockResolvedValue({rows:[product]})
    api.quote.mockResolvedValue({can_submit:true,materials_ready:false,processing_plan:plan,pricing_quote:quote})
    api.create.mockResolvedValue({id:22,request_no:'PJ-22'})
    const menu=mount(ProcessingProducts,{},['processing'])
    try {
      await openPage({})
      expect(text(menu.root)).toContain('生产')
    } finally {menu.app.unmount();hooks.load.length=0;hooks.show.length=0}
    const view=mount(ProcessingCreate,{},['processing'])
    useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
    try {
      await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
      const inputs=find(view.root,n=>n.type==='input')
      expect(inputs.length).toBe(1)
      inputs[0].props['onUpdate:modelValue']('10')
      await vi.waitFor(()=>expect(text(view.root)).toContain('BOM 依赖与库存'))
      expect(text(view.root)).toMatch(/挂耳包.*20 袋.*80 袋.*外袋.*缺 40 个/s)
      expect(text(view.root)).toContain('当前可做 6 / 10 盒')
      expect(text(view.root)).toMatch(/本单工序.*制袋.*成品装盒.*10 盒/s)
      expect(text(view.root)).not.toMatch(/隔离计费|¥|补足缺料后再提交/)
      expect(api.quote.mock.calls[0][1]).toMatchObject({dynamic_processing:true,qty:10,bom_spec_id:193})
      expect(api.quote.mock.calls[0][1]).not.toHaveProperty('plan_revision')
      const submit=find(view.root,n=>n.type==='button' && text(n)==='确认提交')[0]
      click(submit);click(submit);await settle()
      expect(api.create).toHaveBeenCalledTimes(1)
      expect(api.create.mock.calls[0][1]).toEqual({...api.quote.mock.calls[0][1],plan_revision:'snapshot-A'})
    } finally {view.app.unmount()}
  })
  it('没有核料版本不能提交；费用权限允许按后端数量显示组合分摊', async () => {
    api.quote.mockResolvedValue({can_submit:true,processing_plan:{...plan,revision:''},pricing_quote:quote})
    const view=mount(CustomerWorkOrderForm,{token:'isolated',product:{...product,roast_downstream:false},showFees:true})
    try {
      find(view.root,n=>n.type==='input')[0].props['onUpdate:modelValue']('10')
      await vi.waitFor(()=>expect(text(view.root)).toContain('制袋＋装盒'))
      expect(text(view.root)).toContain('8 盒')
      expect(text(view.root)).toContain('分摊')
      const submit=find(view.root,n=>n.type==='button' && text(n)==='确认提交')[0]
      expect(submit.props.disabled).toBe(true)
      click(submit);await settle()
      expect(api.create).not.toHaveBeenCalled()
    } finally {view.app.unmount()}
  })
  it('客户详情只读分批进度，不向无费用权限账号显示已锁报价',async()=>{
    api.processingDetail.mockResolvedValue({request:{id:22,request_no:'PJ-22',status:'pending',pricing_quote:quote,
      processing_plan:{...plan,pending_qty:0,closed_qty:4,ready_qty:0,batches:[{id:23,qty:6,status:'completed',request_no:'PJ-23'}]}}})
    const view=mount(ProcessingDetail,{},['processing'])
    try {
      await openPage({id:'22'})
      expect(text(view.root)).toMatch(/已结束 4 盒.*PJ-23.*6 盒/s)
      click(find(view.root,n=>n.type==='button' && text(n).includes('PJ-23'))[0])
      expect(uni.navigateTo).toHaveBeenCalledWith({url:'/pages/processing-request-detail/processing-request-detail?id=23'})
      expect(text(view.root)).not.toMatch(/核料并安排|结束剩余需求|隔离计费|¥/)
    } finally {view.app.unmount()}
  })
  it('可切换到原烘焙模式，旧目标试算不可串入批次', async()=>{
    api.types.mockResolvedValue({rows:[{...product,roast_required:true,roast_downstream:false}]})
    api.quote.mockResolvedValue({can_submit:false,roast_batch:{capacity_g:[4000],options:[]}})
    const view=mount(ProcessingCreate)
    useProcessingProductStartStore(view.pinia).stage(901,{typeID:42,versionID:12,productID:27,specID:193})
    try {
      await openPage({work_order_type_id:'42',type_version_id:'12',product_id:'27',bom_spec_id:'193'})
      expect(text(view.root)).toContain('按成品目标')
      click(find(view.root,n=>n.type==='button' && text(n)==='按烘焙批次')[0])
      await settle()
      expect(text(view.root)).toContain('烘焙数量')
      expect(api.quote.mock.calls.at(-1)?.[1]).not.toHaveProperty('dynamic_processing')
    } finally {view.app.unmount()}
  })

  it('母单显示实际累计入库、待补及快照数量，不把各批计划数当入库数', async()=>{
    const order={id:22,request_no:'PJ-22',status:'awaiting_materials',actual_inbound_qty:3,
      processing_plan:{...plan,snapshot_qty:4,ready_qty:0,batches:[{id:23,qty:6,status:'planned',request_no:'PJ-23'}]}}
    api.processing.mockResolvedValue({rows:[order]})
    const list=mount(CustomerProcessingPanel,{token:'isolated',customerId:901})
    try {
      await settle()
      expect(text(list.root)).toMatch(/待补料.*待安排 4 盒.*累计入库 3 盒/s)
    } finally { list.app.unmount() }
    api.processingDetail.mockResolvedValue({request:order})
    const view=mount(ProcessingDetail,{},['processing'])
    try {
      await openPage({id:'22'})
      expect(text(view.root)).toContain('累计入库 3 盒')
      expect(text(view.root)).toMatch(/待补料.*待安排 4 盒.*PJ-23.*已排产.*本单工序.*成品装盒.*4 盒/s)
    } finally {view.app.unmount()}
  })
  it('齐料直排不会跳转自己，锁价子批次沿用提交报价',async()=>{
    api.processingDetail.mockResolvedValue({request:{id:22,request_no:'PJ-22',status:'planned',pricing_quote:quote,
      processing_plan:{...plan,pending_qty:0,batches:[{id:22,qty:10,status:'planned',request_no:'PJ-22'}]}}})
    const view=mount(ProcessingDetail)
    try {
      await openPage({id:'22'})
      expect(find(view.root,n=>n.type==='button' && text(n).includes('PJ-22'))).toHaveLength(0)
      expect(text(view.root)).toContain('已排产')
      api.processingDetail.mockResolvedValue({request:{id:23,request_no:'PJ-23',status:'planned',pricing_quote:{...quote,dynamic_processing:true}}})
      await openPage({id:'23'})
      expect(text(view.root)).toMatch(/已锁价.*制袋＋装盒.*分摊/s)
    } finally {view.app.unmount()}
  })

  it.each([
    {actual:9,pending:1,closed:0,extra:0},
    {actual:0,pending:10,closed:0,extra:0},
    {actual:9,pending:0,closed:1,extra:0},
    {actual:9,pending:0,closed:0,extra:1},
    {actual:8,pending:1,closed:0,extra:1},
  ])('已完工批次区分计划和实际入库，按全单余量提示 $actual / $pending / $closed / $extra',({actual,pending,closed,extra})=>{
    const batches=[{id:22,qty:10,actual_qty:actual,status:'completed',request_no:'PJ-22'}]
    if(extra)batches.push({id:23,qty:extra,actual_qty:extra,status:'completed',request_no:'PJ-23'})
    const view=mount(CustomerProcessingPlan,{plan:{...plan,pending_qty:pending,closed_qty:closed,batches},snapshot:true,requestId:22})
    try {
      const body=text(view.root)
      expect(body).toContain('计划 10 盒')
      expect(body).toContain('实际入库 '+actual+' 盒')
      if(pending)expect(body).toContain('全单合计待安排 '+pending+' 盒')
      else expect(body).not.toMatch(/少于计划|合计待安排/)
      if(closed)expect(body).toContain('已结束 1 盒')
      if(extra)expect(body).toContain('实际入库 1 盒')
    } finally {view.app.unmount()}
  })
})
