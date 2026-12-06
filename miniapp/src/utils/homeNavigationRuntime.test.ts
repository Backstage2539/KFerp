import { beforeEach, expect, it, vi } from 'vitest'
import * as Vue from 'vue'
import { createRenderer, h, nextTick, ssrContextKey } from 'vue'
import { createPinia } from 'pinia'
import { readFileSync } from 'node:fs'
import { parse, compileScript, compileTemplate } from '@vue/compiler-sfc'
import ts from 'typescript'
import Home from '../pages/home/home.vue'
import Index from '../pages/index/index.vue'
import Profile from '../pages/profile/profile.vue'
import GuestHome from '../components/GuestHome.vue'
import MainTabBar from '../components/MainTabBar.vue'
import EnvironmentBadge from '../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../components/PullUpBrandFooter.vue'
import RegistrationProfile from '../components/RegistrationProfile.vue'
import RecipientConsent from '../components/RecipientConsent.vue'
import { acceptRecipientConsent, revokeRecipientConsent } from './recipientConsent'
import { MiniRequestError } from '../api/client'
import { useSessionStore } from '../stores/session'

const lifecycle = vi.hoisted(() => ({ show: [] as Array<() => unknown>, hide: [] as Array<() => unknown> }))
const api = vi.hoisted(() => ({
  me: vi.fn(), account: vi.fn(), assets: vi.fn(), service: vi.fn(), processing: vi.fn(),
  staff: vi.fn(), switchCustomer: vi.fn(), employeeShare: vi.fn(), bills: vi.fn(), previewExit: vi.fn(), employeeLogout: vi.fn(),
  base: vi.fn(), draft: vi.fn(), pass: vi.fn(), cancel: vi.fn(),
}))
vi.mock('@dcloudio/uni-app', () => ({
  onShow: (callback: () => unknown) => { lifecycle.show.push(callback) },
  onHide: (callback: () => unknown) => { lifecycle.hide.push(callback) }, onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))
vi.mock('../api/customerPortal', () => ({
  fetchMe: api.me, fetchCustomerAccount: api.account, fetchCustomerAssetInventory: api.assets,
  fetchServicePage: api.service, fetchProcessingRequests: api.processing,
  fetchCustomerIssuedBills: api.bills,
  switchCurrentCustomer: api.switchCustomer, fetchEmployeeShareSettings: api.employeeShare,
  logoutEmployee: api.employeeLogout,
  fetchEmployeeOrderDraft: api.draft,
  saveEmployeeShareSettings: vi.fn(), saveEmployeeShareScope: vi.fn(),
}))
vi.mock('../components/EmployeeOrderForm.vue', () => ({
  default: Vue.defineComponent({
    props: ['options', 'resumeVersion', 'embedded'],
    setup(props) { return () => h('view', { class: 'mounted-order-form', handoff: props.options.home_entry }) },
  }),
}))
vi.mock('../api/samples', () => ({ fetchStaffNotifications: api.staff }))
vi.mock('../api/employeeEntry', () => ({ fetchEntryBase: api.base }))
vi.mock('./homeOrderHandoff', () => ({ passHomeOrderEntry: api.pass, cancelHomeOrderEntry: api.cancel, clearHomeOrderEntry: vi.fn() }))
vi.mock('../api/customerPreview', () => ({ exitPreview: api.previewExit }))
vi.mock('../utils/registrationSession', () => ({ restoreRegistrationSession: vi.fn(async () => {}) }))
vi.mock('../utils/miniappShare', () => ({
  defaultMiniappShare: vi.fn(), defaultMiniappTimelineShare: vi.fn(), refreshMiniappShareMenu: vi.fn(async () => {}),
}))

type Node = { type: string; children: Node[]; parent?: Node; props: Record<string, any>; text?: string; [key: string]: any }
const renderer = createRenderer<Node, Node>({
  createElement: type => ({ type, children: [], props: {}, tagName: type.toUpperCase(), addEventListener() {}, removeEventListener() {}, getRootNode() { return { activeElement: null } } }),
  createText: text => ({ type: '#text', text, children: [], props: {} }),
  createComment: text => ({ type: '#comment', text, children: [], props: {} }),
  setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text },
  patchProp: (node, key, _old, value) => { node.props[key] = value },
  insert: (node, parent, anchor) => {
    if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node)
    node.parent = parent
    const index = anchor ? parent.children.indexOf(anchor) : -1
    if (index < 0) parent.children.push(node)
    else parent.children.splice(index, 0, node)
  },
  remove: node => { if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node) },
  parentNode: node => node.parent || null,
  nextSibling: node => node.parent?.children[node.parent.children.indexOf(node) + 1] || null,
})
function clientRender(component: any, relative: string) {
  const filename = new URL(relative, import.meta.url)
  const { descriptor } = parse(readFileSync(filename, 'utf8'))
  const script = compileScript(descriptor, { id: relative })
  const template = compileTemplate({ id: relative, filename: filename.pathname, source: descriptor.template!.content, compilerOptions: {
    bindingMetadata: script.bindings,
    hoistStatic: false,
    isCustomElement: tag => ['view', 'text', 'image', 'picker', 'radio-group', 'radio', 'switch', 'scroll-view', 'page-container'].includes(tag),
  } })
  expect(template.errors).toEqual([])
  const javascript = ts.transpileModule(template.code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
  const code = javascript.replace(/import \{([^}]+)\} from ["']vue["'];?/g, (_all, bindings: string) => `const {${bindings.replace(/ as /g, ':')}}=Vue`).replace('export function render', 'function render')
  component.render = new Function('Vue', code + ';return render')(Vue)
}
for (const [component, path] of [
  [Home, '../pages/home/home.vue'], [Index, '../pages/index/index.vue'], [Profile, '../pages/profile/profile.vue'],
  [GuestHome, '../components/GuestHome.vue'], [MainTabBar, '../components/MainTabBar.vue'],
  [EnvironmentBadge, '../components/EnvironmentBadge.vue'], [PullUpBrandFooter, '../components/PullUpBrandFooter.vue'],
  [RegistrationProfile, '../components/RegistrationProfile.vue'],
  [RecipientConsent, '../components/RecipientConsent.vue'],
] as Array<[any, string]>) clientRender(component, path)

function text(node: Node): string { return (node.type === '#comment' ? '' : node.text || '') + node.children.map(text).join('') }
function find(node: Node, predicate: (node: Node) => boolean): Node[] { return [...(predicate(node) ? [node] : []), ...node.children.flatMap(child => find(child, predicate))] }
function hasClass(node: Node, name: string) { return String(node.props.class || '').split(/\s+/).includes(name) }
function labels(root: Node, name: string) { return find(root, node => hasClass(node, name)).map(text) }
async function settle() { for (let index = 0; index < 30; index++) await Promise.resolve(); await nextTick() }
const allCapabilities = ['product_order', 'direct_ship', 'processing', 'inventory_custody', 'settlement'].map(code => ({ code, enabled: true }))
function context(extra: Record<string, unknown> = {}) {
  return { mini_user_id: 91, current_customer_id: 901, current_customer_name: '测试客户', account_type: 'customer', theme_key: 'coffee_factory',
    bindings: [{ customer_id: 901, customer_name: '测试客户', role: 'owner', status: 'approved' }], capabilities: allCapabilities, fulfillment_modes: ['stock', 'on_demand'] as Array<'stock' | 'on_demand'>, ...extra }
}
function mount(component: any, value = context(), signedIn = true) {
  const root: Node = { type: 'root', children: [], props: {} }
  const pinia = createPinia()
  const session = useSessionStore(pinia)
  if (signedIn) { session.setToken('isolated-session'); session.applyContext(value) }
  api.me.mockResolvedValue(value)
  const app = renderer.createApp({ setup: () => () => h(component) })
  app.use(pinia); app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  return { root, app, session, async show() { for (const callback of lifecycle.show) await callback(); await settle() } }
}
beforeEach(() => {
  vi.resetAllMocks()
  lifecycle.show = []
  lifecycle.hide = []
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'production')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://erp.qacoohee.com/app')
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
  const storage = new Map<string, unknown>()
  vi.stubGlobal('uni', {
    getStorageSync: vi.fn(key => storage.get(key)), setStorageSync: vi.fn((key, value) => storage.set(key, value)),
    canIUse: vi.fn(() => true), setNavigationBarTitle: vi.fn(),
    removeStorageSync: vi.fn(key => storage.delete(key)), reLaunch: vi.fn(), navigateTo: vi.fn(), showToast: vi.fn(),
  })
  api.account.mockResolvedValue({ settlements: [], summary: { due_cents: 0 } })
  api.assets.mockResolvedValue({ rows: [] })
  api.service.mockResolvedValue({ orders: [], progress_counts: { accepted: 2, in_production: 3, shipped: 4 } })
  api.bills.mockResolvedValue({ summary: { unpaid_count: 2, due_amount_cents: 236610 } })
  api.processing.mockResolvedValue({ rows: [] })
  api.staff.mockResolvedValue({ unread_count: 2 })
  api.previewExit.mockResolvedValue({})
  api.employeeLogout.mockResolvedValue({})
})

it.each(['coffee_factory', 'clean_ops', 'premium_partner'])('composed %s customer home shows customer progress and no price banner', async theme => {
  const view = mount(Home, context({ theme_key: theme }))
  try {
    await view.show()
    expect(labels(view.root, 'entry')).toEqual(['一件代发', '无库存代发', '代加工商品', '工单记录', '我的库存'])
    expect(labels(view.root, 'tab-label')).toEqual(['首页', '价格表', '我的订单', '费用', '我的'])
    expect(find(view.root, node => hasClass(node, `theme-${theme.replaceAll('_', '-')}`))).toHaveLength(1)
    for (const duplicate of ['待处理订单', '生产进度', '客户库存', '待对账', '业务摘要加载中', '价格表中心 · 查看咖啡价格表']) expect(text(view.root)).not.toContain(duplicate)
    expect(text(view.root)).toContain('已接单')
    expect(text(view.root)).toContain('生产中')
    expect(text(view.root)).toContain('已发货')
    expect(text(view.root)).toContain('待付款账单')
    expect(text(view.root)).toContain('2366.10')
    expect(find(view.root, node => hasClass(node, 'bean-entry'))).toHaveLength(0)
  } finally { view.app.unmount() }
})

it('customer home obtains full progress and unpaid bill summaries', async () => {
  const view = mount(Home)
  try {
    await view.show()
    expect(api.me).toHaveBeenCalledTimes(1)
    expect(api.service).toHaveBeenCalledWith('isolated-session', 'orders', { page: 1, page_size: 1 })
    expect(api.bills).toHaveBeenCalledWith('isolated-session', { status: 'unpaid', page: 1, limit: 1 })
    for (const request of [api.account, api.assets, api.processing]) expect(request).not.toHaveBeenCalled()
  } finally { view.app.unmount() }
})

it('ordinary customer home keeps authorized order entry while hiding ungranted inventory and dropship scenes', async () => {
  const view = mount(Home, context({ capabilities: [{ code: 'product_order', enabled: true }], fulfillment_modes: [] }))
  try {
    await view.show()
    expect(labels(view.root, 'entry')).toEqual(['商品下单'])
    const entry = find(view.root, node => hasClass(node, 'entry'))[0]
    await entry.props.onTap()
    expect(uni.navigateTo).toHaveBeenCalledWith({ url: '/pages/service/service?key=productOrder' })
    expect(text(view.root)).not.toContain('价格表中心 · 查看咖啡价格表')
  } finally { view.app.unmount() }
})

it.each([
  { role: 'sales', permissions: ['customers.read', 'customers.write'], entries: ['价格表中心', '样品工单', '员工通知 (2)', '录单', '查看订单', '客户维护', '个人中心'] },
  { role: 'warehouse', permissions: [], entries: ['录单', '查看订单', '个人中心'] },
])('composed $role employee home preserves staff entries without customer overview or tabs', async ({ role, permissions, entries }) => {
  const view = mount(Home, context({ account_type: 'employee', current_customer_id: 0, employee_id: 92, employee_name: '测试员工', roles: [role], permissions, capabilities: [] }))
  try {
    await view.show()
    expect(labels(view.root, 'entry')).toEqual(entries)
    expect(labels(view.root, 'tab-label')).toEqual([])
    expect(text(view.root)).not.toContain('待处理订单')
    expect(text(view.root)).not.toContain('价格表中心 · 查看咖啡价格表')
    for (const request of [api.account, api.assets, api.service, api.processing]) expect(request).not.toHaveBeenCalled()
  } finally { view.app.unmount() }
})

it('composed guest startup has one price-table tab and retains service guides, calculator and login', async () => {
  const view = mount(Index, context(), false)
  try {
    await view.show()
    expect(labels(view.root, 'tab-label')).toEqual(['首页', '价格表', '我的'])
    expect(find(view.root, node => hasClass(node, 'bean-entry'))).toHaveLength(0)
    expect(text(view.root)).not.toContain('价格表中心 · 查看咖啡价格表')
    expect(text(view.root)).toContain('了解我们的服务')
    expect(text(view.root)).toContain('包装数量换算')
    const login = find(view.root, node => node.type === 'button' && text(node) === '登录，查看我的业务')[0]
    await login.props.onTap()
    expect(uni.navigateTo).toHaveBeenCalledWith({ url: '/pages/login/login' })
  } finally { view.app.unmount() }
})

let employeeID = 91000
const customerBase = { revision: 'r1', customers: [
  { id: 41, name: '上海咖啡', py: 'shanghai', pyi: 'sh' }, { id: 42, name: '昆明咖啡', py: 'kunming', pyi: 'km' },
] }
function pending<T>() {
  let resolve!: (value: T) => void
  const result = new Promise<T>(done => { resolve = done })
  return { result, resolve }
}
async function staffOrderHome(granted = true, permissions = ['customers.read', 'customers.write']) {
  const view = mount(Home, context({ mini_user_id: ++employeeID, account_type: 'employee', current_customer_id: 0, employee_id: employeeID, roles: [], permissions }))
  await view.show()
  if (granted) acceptRecipientConsent(view.session)
  const elements = (cls: string) => find(view.root, n => hasClass(n, cls))
  const click = async (label: string) => {
    const target = find(view.root, n => ['text', 'view', 'button'].includes(n.type) && n.props.onTap && text(n) === label)[0]
    expect(target, label).toBeTruthy()
    target.props.onTap()
    await settle()
  }
  api.pass.mockReturnValue('handoff-1')
  return { ...view, elements, click }
}

it('opens an editable customer search on the first employee tap, gates selection on the fresh draft and mounts the order form in place once', async () => {
  const view = await staffOrderHome()
  const base = pending<typeof customerBase>(), draft = pending<{ draft: null }>()
  api.base.mockReturnValue(base.result); api.draft.mockReturnValue(draft.result)
  try {
    await view.click('录单')
    const input = view.elements('search-input')[0]
    expect(input).toBeTruthy()
    input.props['onUpdate:modelValue']('km')
    expect(api.base).toHaveBeenCalledWith('isolated-session')
    expect(api.draft).toHaveBeenCalledWith('isolated-session')
    expect(uni.navigateTo).not.toHaveBeenCalled()
    base.resolve(customerBase); await settle()
    expect(view.elements('option-row')).toHaveLength(0)
    draft.resolve({ draft: null }); await settle()
    expect(labels(view.root, 'option-row')).toEqual(['昆明咖啡'])
    const row = view.elements('option-row')[0]
    row.props.onTap(); row.props.onTap(); await settle()
    expect(api.pass).toHaveBeenCalledWith('isolated-session', expect.any(String), customerBase, { kind: 'customer', customerId: 42 })
    expect(api.pass).toHaveBeenCalledTimes(1)
    expect(uni.navigateTo).not.toHaveBeenCalled()
    expect(view.elements('search-input')).toHaveLength(0)
    const container = find(view.root, node => node.type === 'page-container' && node.props.show)[0]
    expect(container).toBeTruthy()
    expect(view.elements('mounted-order-form').map(node => node.props.handoff)).toEqual(['handoff-1'])
    for (const hide of lifecycle.hide) hide()
    await settle()
    expect(container.props.show).toBe(true)
    expect(api.cancel).not.toHaveBeenCalled()
    await view.click('返回工作台')
    expect(container.props.show).toBe(false)
    expect(api.cancel).toHaveBeenCalledWith('handoff-1')
    expect(uni.setNavigationBarTitle).toHaveBeenLastCalledWith({title:'录单'})
    await view.show()
    expect(uni.setNavigationBarTitle).toHaveBeenLastCalledWith({title:'客户中心'})
  } finally { view.app.unmount() }
})

it('gives an existing server draft priority and discards cancelled or revoked responses', async () => {
  const view = await staffOrderHome()
  const old = pending<{draft: unknown}>(), current = pending<{draft: unknown}>()
  const draft = { id: 7, payload: { customer_id: 41 } }
  api.base.mockResolvedValue(customerBase)
  api.draft.mockReturnValueOnce(old.result).mockReturnValueOnce(current.result).mockResolvedValue({ draft })
  try {
    await view.click('录单'); await view.click('关闭'); await view.click('录单')
    old.resolve({draft}); await settle()
    expect(uni.navigateTo).not.toHaveBeenCalled()
    revokeRecipientConsent(view.session)
    current.resolve({ draft }); await settle()
    expect(view.elements('search-input')).toHaveLength(0)
    expect(uni.navigateTo).not.toHaveBeenCalled()
    acceptRecipientConsent(view.session); await view.click('录单')
    expect(api.pass).toHaveBeenCalledTimes(1)
    expect(api.pass).toHaveBeenCalledWith('isolated-session', expect.any(String), customerBase, { kind: 'draft', draft })
  } finally { view.app.unmount() }
})

it('closes the inline form on native back, consent withdrawal and employee changes', async () => {
  const view = await staffOrderHome()
  api.base.mockResolvedValue(customerBase)
  api.draft.mockResolvedValue({draft: null})
  try {
    for (const reason of ['back', 'consent', 'account']) {
      await view.click('录单')
      await view.click('昆明咖啡')
      const container = find(view.root, node => node.type === 'page-container' && node.props.show)[0]
      expect(container).toBeTruthy()
      if (reason === 'back') container.props.onBeforeleave()
      if (reason === 'consent') revokeRecipientConsent(view.session)
      if (reason === 'account') view.session.setToken('another-employee')
      await settle()
      expect(container.props.show).toBe(false)
      if (reason === 'consent') acceptRecipientConsent(view.session)
    }
    expect(uni.navigateTo).not.toHaveBeenCalled()
  } finally { view.app.unmount() }
})

it('preserves the active form on transient foreground failures and closes it on revoked access', async () => {
  const view = await staffOrderHome()
  api.base.mockResolvedValue(customerBase)
  api.draft.mockResolvedValue({draft:null})
  try {
    await view.click('录单')
    await view.click('昆明咖啡')
    const original = view.elements('mounted-order-form')[0]
    for (const hide of lifecycle.hide) hide()
    api.me.mockRejectedValueOnce(new Error('network timeout'))
    await view.show()
    expect(view.session.token).toBe('isolated-session')
    expect(view.elements('mounted-order-form')[0]).toBe(original)
    for (const hide of lifecycle.hide) hide()
    api.me.mockRejectedValueOnce(new MiniRequestError('无权访问', 403))
    await view.show()
    expect(view.session.token).toBe('')
    expect(view.elements('mounted-order-form')).toHaveLength(0)
  } finally { view.app.unmount() }
})

it('asks for recipient consent in place, fetches only after acceptance and retries a failed navigation on clients without page-container', async () => {
  vi.mocked(uni.canIUse).mockReturnValue(false)
  const view = await staffOrderHome(false)
  api.base.mockResolvedValue(customerBase); api.draft.mockResolvedValue({draft:null})
  try {
    await view.click('录单')
    expect(text(view.root)).toContain('代客户维护档案或录单前')
    expect(api.base).not.toHaveBeenCalled(); expect(api.draft).not.toHaveBeenCalled()
    await view.click('暂不同意')
    expect(uni.navigateTo).not.toHaveBeenCalled()
    expect(view.elements('search-input')).toHaveLength(0)
    await view.click('录单'); await view.click('同意并继续')
    await view.click('新增客户')
    expect(api.pass).toHaveBeenCalledWith('isolated-session', expect.any(String), customerBase, { kind: 'create' })
    vi.mocked(uni.navigateTo).mock.calls[0][0]!.fail!({ errMsg:'navigateTo:fail' } as never); await settle()
    expect(api.cancel).toHaveBeenCalledWith('handoff-1')
    expect(view.elements('search-input')).toHaveLength(1)
    api.pass.mockReturnValue('handoff-2')
    await view.click('重试')
    expect(vi.mocked(uni.navigateTo).mock.calls[1][0]!.url).toContain('home_entry=handoff-2')
  } finally { view.app.unmount() }
})

it('invalidates pending reads on an employee change, and restricts customer creation to authorized staff', async () => {
  const view = await staffOrderHome(true, [])
  const old = pending<{draft:unknown}>()
  api.base.mockResolvedValue(customerBase); api.draft.mockReturnValueOnce(old.result).mockResolvedValue({draft:null})
  try {
    await view.click('录单'); view.session.setToken('new-login')
    old.resolve({draft:{id:1}}); await settle()
    expect(api.pass).not.toHaveBeenCalled()
    expect(view.elements('search-input')).toHaveLength(0)
    await view.click('录单')
    expect(labels(view.root, 'option-row')).toHaveLength(2)
    expect(text(view.root)).not.toContain('新增客户')
    for (const hide of lifecycle.hide) hide()
    await settle(); expect(view.elements('search-input')).toHaveLength(0)
  } finally { view.app.unmount() }
})

it.each(['customer', 'employee'])('composed %s profile exposes one logout action which clears the persisted session', async accountType => {
  const view = mount(Profile, context({ account_type: accountType, roles: [], permissions: [] }))
  try {
    await view.show()
    expect(find(view.root, node => node.type === 'button' && text(node) === '切换用户')).toHaveLength(0)
    const logout = find(view.root, node => node.type === 'button' && text(node) === '退出登录')
    expect(logout).toHaveLength(1)
    await logout[0].props.onTap()
    expect(view.session.token).toBe('')
    expect(view.session.autoRestoreBlocked).toBe(true)
    expect(uni.removeStorageSync).toHaveBeenCalledWith('kferp.mini.production.token')
    expect(uni.reLaunch).toHaveBeenCalledWith({ url: '/pages/login/login?return_to=%2Fpages%2Fprofile%2Fprofile' })
  } finally { view.app.unmount() }
})

it('composed customer profile preserves the real bound-customer switch without signing out', async () => {
  const bindings = [{ customer_id: 901, customer_name: '测试客户', role: 'owner', status: 'approved' }, { customer_id: 902, customer_name: '另一客户', role: 'member', status: 'approved' }]
  const view = mount(Profile, context({ bindings }))
  api.switchCustomer.mockResolvedValue(context({ current_customer_id: 902, current_customer_name: '另一客户', bindings }))
  try {
    await view.show()
    const picker = find(view.root, node => node.type === 'picker' && Array.isArray(node.props.range))[0]
    await picker.props.onChange({ detail: { value: 1 } })
    await settle()
    expect(api.switchCustomer).toHaveBeenCalledWith('isolated-session', 902)
    expect(view.session.currentCustomerID).toBe(902)
    expect(view.session.token).toBe('isolated-session')
    expect(view.session.autoRestoreBlocked).toBe(false)
    expect(uni.reLaunch).toHaveBeenCalledWith({ url: '/pages/home/home' })
  } finally { view.app.unmount() }
})

it('discards a late preview response after the employee leaves preview', async () => {
  const employee = context({ account_type: 'employee', current_customer_id: 0, employee_id: 92, roles: ['admin'], permissions: [] })
  const view = mount(Home, employee)
  let complete!: (value: ReturnType<typeof context>) => void
  const pending = new Promise<ReturnType<typeof context>>(resolve => { complete = resolve })
  view.session.beginCustomerPreview('preview-token', context({ mini_user_id: 0, bindings: [], account_type: 'preview', current_customer_id: 74 }))
  api.me.mockReturnValueOnce(pending)
  try {
    await view.show()
    view.session.endCustomerPreview()
    complete(context({ mini_user_id: 0, bindings: [], account_type: 'preview', current_customer_id: 74 }))
    await settle()
    expect(view.session.token).toBe('isolated-session')
    expect(view.session.currentCustomerID).toBe(0)
    expect(view.session.accountType).not.toBe('preview')
  } finally { view.app.unmount() }
})

it('offers only administrators a customer preview entry', async () => {
  const admin = context({ account_type: 'employee', current_customer_id: 0, employee_id: 92, roles: ['admin'], permissions: [] })
  const view = mount(Home, admin)
  try {
    await view.show()
    const item = find(view.root, node => hasClass(node, 'entry') && text(node).includes('客户只读预览'))[0]
    expect(item).toBeTruthy()
    await item.props.onTap()
    expect(uni.navigateTo).toHaveBeenCalledWith({url: '/pages/admin-customer-preview/admin-customer-preview'})
  } finally { view.app.unmount() }
})

it('shows configured direct ship entries in preview with a working return control', async () => {
  const employee = context({ account_type: 'employee', current_customer_id: 0, employee_id: 92, roles: ['admin'], permissions: [] })
  const preview = context({ mini_user_id: 0, bindings: [], account_type: 'preview', current_customer_id: 74, current_customer_name: '客户甲' })
  const view = mount(Home, employee)
  view.session.beginCustomerPreview('preview-token', preview)
  api.me.mockResolvedValue(preview)
  try {
    await view.show()
    expect(labels(view.root, 'entry')).toEqual(['一件代发', '无库存代发', '我的库存'])
    const ship = find(view.root, node => hasClass(node, 'entry') && text(node) === '一件代发')[0]
    await ship.props.onTap()
    expect(uni.navigateTo).toHaveBeenCalledWith({url: '/pages/service/service?key=directShip&fulfillment_mode=stock'})
    expect(text(view.root)).toContain('客户只读预览')
    const back = find(view.root, node => node.type === 'button' && text(node) === '返回员工工作台')[0]
    expect(back).toBeTruthy()
    await back.props.onTap()
    expect(api.previewExit).toHaveBeenCalledWith('preview-token')
    expect(view.session.token).toBe('isolated-session')
    expect(uni.reLaunch).toHaveBeenCalledWith({url: '/pages/home/home'})
  } finally { view.app.unmount() }
})

it('revokes the employee session on the server before clearing local credentials', async () => {
  let complete!: () => void
  api.employeeLogout.mockReturnValue(new Promise<void>(resolve => { complete = resolve }))
  const view = mount(Profile, context({ account_type: 'employee', current_customer_id: 0, roles: ['admin'], permissions: [] }))
  try {
    await view.show()
    const logout = find(view.root, node => node.type === 'button' && text(node) === '退出登录')[0]
    const pending = logout.props.onTap()
    expect(api.employeeLogout).toHaveBeenCalledWith('isolated-session')
    expect(view.session.token).toBe('isolated-session')
    complete(); await pending; await settle()
    expect(view.session.token).toBe('')
  } finally { view.app.unmount() }
})
it('clears a failed employee logout locally and warns that server logout was not confirmed', async () => {
  api.employeeLogout.mockRejectedValue(new Error('network unavailable'))
  const view = mount(Profile, context({ account_type: 'employee', current_customer_id: 0, roles: ['admin'], permissions: [] }))
  try {
    await view.show()
    await find(view.root, node => node.type === 'button' && text(node) === '退出登录')[0].props.onTap()
    expect(view.session.token).toBe('')
    expect(uni.showToast).toHaveBeenCalledWith(expect.objectContaining({ title: expect.stringContaining('无法确认服务端注销') }))
  } finally { view.app.unmount() }
})
it('does not send an employee logout request for a customer', async () => {
  const view = mount(Profile, context())
  try {
    await view.show()
    await find(view.root, node => node.type === 'button' && text(node) === '退出登录')[0].props.onTap()
    expect(api.employeeLogout).not.toHaveBeenCalled()
    expect(view.session.token).toBe('')
  } finally { view.app.unmount() }
})

it('does not clear a newer login when an older employee logout finishes late', async () => {
  let complete!: () => void
  api.employeeLogout.mockReturnValue(new Promise<void>(resolve => { complete = resolve }))
  const view = mount(Profile, context({ account_type: 'employee', current_customer_id: 0, roles: ['admin'], permissions: [] }))
  try {
    await view.show()
    const pending = find(view.root, node => node.type === 'button' && text(node) === '退出登录')[0].props.onTap()
    view.session.setToken('new-login')
    complete(); await pending; await settle()
    expect(view.session.token).toBe('new-login')
    expect(uni.reLaunch).not.toHaveBeenCalled()
  } finally { view.app.unmount() }
})
