import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createSSRApp, effectScope, reactive, ssrContextKey, type Ref } from 'vue'
import { createPinia } from 'pinia'
import Form from '../components/EmployeeOrderForm.vue'
import OrderPage from '../pages/employee-order-entry/employee-order-entry.vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import { useSessionStore } from '../stores/session'
import { MiniRequestError } from '../api/client'
import { acceptRecipientConsent, revokeRecipientConsent, consentScope } from './recipientConsent'
import type { EmployeeOrderCustomer, EmployeeOrderDraftPayload, EmployeeOrderForm } from '../api/customerPortal'
import type { PriceTableGroup, PriceTableOption } from './priceTables'

const api = vi.hoisted(() => ({
  take: vi.fn(), base: vi.fn(), draft: vi.fn(), catalog: vi.fn(), warehouses: vi.fn(), priceTables: vi.fn(), peek: vi.fn(),
  detail: vi.fn(), update: vi.fn(), customers: vi.fn(), createOrder: vi.fn(), saveDraft: vi.fn(), deleteDraft: vi.fn(),
}))
vi.mock('./homeOrderHandoff', async original => ({
  ...await original<typeof import('./homeOrderHandoff')>(), takeHomeOrderEntry: api.take,
}))
vi.mock('../api/employeeEntry', () => ({
  fetchEntryBase: api.base, fetchEntryCatalog: api.catalog, fetchEntryWarehouses: api.warehouses,
  fetchEntryPriceTables: api.priceTables, peekEntryCatalog: api.peek,
}))
vi.mock('../api/customerPortal', async original => ({
  ...await original<typeof import('../api/customerPortal')>(),
  fetchEmployeeOrderDraft: api.draft, fetchEmployeeOrderDetail: api.detail, fetchEmployeeCustomers: api.customers,
  createEmployeeOrder: api.createOrder, updateEmployeeOrder: api.update,
  saveEmployeeOrderDraft: api.saveDraft, deleteEmployeeOrderDraft: api.deleteDraft,
}))
vi.mock('@dcloudio/uni-app', () => ({
  onLoad: vi.fn(), onShow: vi.fn(), onHide: vi.fn(), onUnload: vi.fn(), onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))
const base = { revision: 'base-1', customers: [{ id: 42, name: '测试客户', receiver_name: '测试收件人', default_source_id: 7, default_order_type_id: 8 }] }
const priceTables = [
  { id: 13, list_type: 'green', table_name: '标准批发', version_no: '1' },
  { id: 14, list_type: 'green', table_name: '合同批发', version_no: '2' },
]
const catalog = { revision: 'catalog-1', selected_price_table_ids: [13], price_table_options: priceTables, product_families: [] }
const metadata = { revision: 'metadata-1', selected_price_table_ids: [13], price_table_options: priceTables }
const warehouses = { revision: 'warehouse-1', delivery_warehouses: [{ code: 'C', name: '客户仓' }] }
let identity = 10
const scopes: ReturnType<typeof effectScope>[] = []
function setup(consented = true, permissions: string[] = [], initialProps: { options?: Record<string, string>; embedded?: boolean; resumeVersion?: number } = {}) {
  const app = createSSRApp({})
  const pinia = createPinia()
  app.use(pinia)
  app.provide(ssrContextKey, { modules: new Set() })
  const session = useSessionStore(pinia)
  session.$patch({ token: 'employee', employeeID: ++identity, accountType: 'employee', permissions })
  if (consented) acceptRecipientConsent(session)
  const scope = effectScope()
  scopes.push(scope)
  const component = Form as unknown as { setup: (props: object, ctx: object) => {
    form: Ref<EmployeeOrderDraftPayload>, formData: Ref<EmployeeOrderForm | undefined>,
    customerEditorOpen: Ref<boolean>, loadError: Ref<string>, productCatalogLoading: Ref<boolean>,
    priceTablePickerDisabled: Ref<boolean>, needsPaymentVoucher: Ref<boolean>,
    namedPriceTableGroups: Ref<PriceTableGroup[]>,
    selectedNamedPriceTable(group: PriceTableGroup): PriceTableOption | undefined,
    changeNamedPriceTable(group: PriceTableGroup, event: { detail: { value: number } }): Promise<void>,
    openCustomerSelector(): Promise<void>,
    finance: Ref<{ action: string; awaiting: boolean; locked: boolean }>,
    chooseCustomer(customer: EmployeeOrderCustomer): Promise<void>,
    refreshCurrentProductCatalog(): Promise<boolean>,
    submit(): Promise<void>,
    clearDraft(): void, saveDraft(): Promise<void>,
    freightEstimator: Ref<{ preview(): Promise<unknown>; payload(): Record<string, unknown> }>,
  } }
  const props = reactive({ options: initialProps.options, embedded: initialProps.embedded, resumeVersion: initialProps.resumeVersion ?? 0 })
  const emit = vi.fn()
  const page = app.runWithContext(() => scope.run(() => component.setup(props, { expose: vi.fn(), emit })))!
  function load(options: Record<string, string>) { props.options = options }
  return { page, session, props, emit, load, dispose: () => scope.stop() }
}
async function settle() {
  for (let step = 0; step < 12; step++) await Promise.resolve()
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<T>((accept, fail) => { resolve = accept; reject = fail })
  return { promise, resolve, reject }
}
beforeEach(() => {
  vi.resetAllMocks()
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'development')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://dev.qacoohee.com/app')
  vi.stubGlobal('uni', { getStorageSync: vi.fn(), setStorageSync: vi.fn(), removeStorageSync: vi.fn(), showToast: vi.fn(),
    setNavigationBarTitle: vi.fn(), showModal: vi.fn(), navigateTo: vi.fn(), navigateBack: vi.fn() })
  api.base.mockResolvedValue(base)
  api.catalog.mockResolvedValue(catalog)
  api.priceTables.mockResolvedValue({ revision: 'empty', selected_price_table_ids: [], price_table_options: [] })
  api.warehouses.mockResolvedValue(warehouses)
  api.draft.mockResolvedValue({ draft: null })
  api.customers.mockResolvedValue({ customers: [] })
})
afterEach(() => {
  scopes.splice(0).forEach(scope => scope.stop())
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

it('mounts the embedded order directly from the home handoff without a native order-page load', async () => {
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: Promise.resolve(warehouses) } })
  const { page, props, emit, session } = setup(true, [], { options: { home_entry: 'embedded' }, embedded: true, resumeVersion: 0 })
  await settle()
  expect(page.form.value.customer_id).toBe(42)
  expect(api.take).toHaveBeenCalledTimes(1)
  expect(api.base).not.toHaveBeenCalled()
  expect(api.draft).not.toHaveBeenCalled()
  page.form.value.notes = '未保存备注'
  props.options = { home_entry: 'embedded' }
  props.resumeVersion++
  await settle()
  expect(api.catalog).toHaveBeenCalledTimes(1)
  expect(api.take).toHaveBeenCalledTimes(1)
  expect(page.form.value.notes).toBe('未保存备注')
  revokeRecipientConsent(session)
  expect(emit).toHaveBeenCalledWith('exit')
  expect(page.formData.value).toBeUndefined()
})

it.each([['edit_id', '编辑销售订单'], ['copy_id', '复制销售订单']])('forwards the native %s route and resumes only after returning', (key, title) => {
  const route = OrderPage as unknown as { setup(props: object, context: object): {
    options: Ref<Record<string, string>>, resumeVersion: Ref<number>,
  } }
  const app = createSSRApp({})
  app.provide(ssrContextKey, { modules: new Set() })
  const page = app.runWithContext(() => route.setup({}, { expose: vi.fn() }))
  const load = vi.mocked(onLoad).mock.calls[0][0]
  const show = vi.mocked(onShow).mock.calls[0][0]
  load({ [key]: '19' })
  expect(page.options.value[key]).toBe('19')
  expect(uni.setNavigationBarTitle).toHaveBeenCalledWith({ title })
  show()
  expect(page.resumeVersion.value).toBe(0)
  show()
  expect(page.resumeVersion.value).toBe(1)
})

it('submits the selected retained warehouse from the current customer', async () => {
  const options = { ...warehouses, delivery_warehouses: [
    { code: 'RAW', name: '测试客户生豆仓' }, { code: 'ROASTED', name: '测试客户熟豆仓' },
  ] }
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: Promise.resolve(options) } })
  const { page } = setup(true, [], { options: { home_entry: 'embedded' }, embedded: true })
  await settle()
  Object.assign(page.form.value, { delivery_mode: 'customer_stock', delivery_warehouse_code: 'OTHER-CUSTOMER' })
  Object.assign(page.form.value.items[0], { product_id: 7, product_name: '测试豆', spec_label: '1kg', qty: 1, unit_price: 80 })
  await page.submit()
  expect(api.createOrder).not.toHaveBeenCalled()
  expect(uni.showToast).toHaveBeenCalledWith({ title: '请选择客户仓库', icon: 'none' })

  page.form.value.delivery_warehouse_code = 'RAW'
  api.createOrder.mockResolvedValueOnce({ order_no: 'TEST-RAW' })
  await page.submit()
  expect(api.createOrder).toHaveBeenCalledTimes(1)
  expect(api.createOrder.mock.lastCall?.[1]).toMatchObject({ delivery_mode: 'customer_stock', delivery_warehouse_code: 'RAW' })
})

it('returns the inline host to the dashboard only after a saved order opens the order list', async () => {
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: Promise.resolve(warehouses) } })
  const { page, emit } = setup(true, [], { options: { home_entry: 'embedded' }, embedded: true })
  await settle()
  Object.assign(page.form.value, { delivery_mode: 'customer_stock', delivery_warehouse_code: 'C' })
  Object.assign(page.form.value.items[0], { product_id: 7, product_name: '测试豆', spec_label: '1kg', qty: 1, unit_price: 80 })
  api.createOrder.mockResolvedValueOnce({ order_no: 'TEST-1' })
  await page.submit()
  expect(api.createOrder).toHaveBeenCalledTimes(1)
  expect(emit).not.toHaveBeenCalledWith('submitted')
  const modal = vi.mocked(uni.showModal).mock.calls[0][0]!
  modal.success!({ confirm: true, cancel: false, errMsg: 'showModal:ok' })
  const navigation = vi.mocked(uni.navigateTo).mock.calls[0][0]
  expect(navigation.url).toBe('/pages/employee-orders/employee-orders')
  expect(emit).not.toHaveBeenCalledWith('submitted')
  navigation.success!({ errMsg: 'navigateTo:ok', eventChannel: { on: vi.fn(), once: vi.fn(), emit: vi.fn(), off: vi.fn() } })
  expect(emit).toHaveBeenCalledWith('submitted')
})

it.each([
  ['clear', 'switch employee'], ['freight', 'switch employee'], ['freight', 'dispose'], ['save', 'dispose'],
])('discards the old form’s %s callback after %s', async (action, transition) => {
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: Promise.resolve(warehouses) } })
  const { page, session, dispose, emit } = setup(true, [], { options: { home_entry: 'embedded' }, embedded: true })
  await settle()
  const result = deferred<object>()
  const preview = vi.fn(() => result.promise)
  let operation: Promise<void> | undefined
  if (action === 'clear') page.clearDraft()
  else if (action === 'save') {
    api.saveDraft.mockReturnValueOnce(result.promise)
    operation = page.saveDraft()
    expect(api.saveDraft).toHaveBeenCalledTimes(1)
  } else {
    Object.assign(page.form.value.items[0], { product_id: 7, product_name: '测试豆', spec_label: '1kg', qty: 1, unit_price: 80 })
    page.freightEstimator.value = { preview, payload: () => ({}) }
    operation = page.submit()
    expect(preview).toHaveBeenCalledOnce()
  }
  if (transition === 'dispose') dispose()
  else session.$patch({ token: 'another-employee', employeeID: ++identity })
  if (action === 'clear') {
    const confirmation = vi.mocked(uni.showModal).mock.calls[0][0]!
    confirmation.success!({ confirm: true, cancel: false, errMsg: 'showModal:ok' })
  }
  result.resolve({ draft: { id: 11 } })
  await operation
  await settle()
  expect(api.deleteDraft).not.toHaveBeenCalled()
  expect(api.createOrder).not.toHaveBeenCalled()
  expect(emit).not.toHaveBeenCalledWith('submitted')
  expect(uni.showToast).not.toHaveBeenCalledWith(expect.objectContaining({ title: '草稿已保存' }))
})

it('applies the selected home customer, defaults and preloaded data without duplicate requests', async () => {
  const { page, session, load } = setup()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: Promise.resolve(warehouses) } })
  load({ home_entry: 'entry' })
  await settle()
  expect(api.take).toHaveBeenCalledWith('entry', 'employee', consentScope(session))
  expect(page.form.value).toMatchObject({ customer_id: 42, receiver_name: '测试收件人', source_id: 7, order_type_id: 8, selected_price_table_ids: [13] })
  expect(page.formData.value?.delivery_warehouses).toEqual(warehouses.delivery_warehouses)
  for (const read of [api.base, api.draft, api.catalog, api.warehouses]) expect(read).not.toHaveBeenCalled()
})

it('displays and switches verified price tables while the selected customer’s warehouse request is pending', async () => {
  const { page, load } = setup()
  const pendingWarehouse = deferred<typeof warehouses>()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: pendingWarehouse.promise } })
  load({ home_entry: 'entry' })
  await settle()
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
  expect(page.productCatalogLoading.value).toBe(false)

  api.catalog.mockResolvedValueOnce({ ...catalog, revision: 'catalog-2', selected_price_table_ids: [14] })
  const switching = page.changeNamedPriceTable(page.namedPriceTableGroups.value[0], { detail: { value: 1 } })
  await settle()
  expect(api.catalog).toHaveBeenCalledWith('employee', 42, [14])
  expect(api.warehouses).not.toHaveBeenCalled()
  expect(page.productCatalogLoading.value).toBe(false)
  pendingWarehouse.resolve(warehouses)
  await switching
  await settle()
  expect(page.form.value.selected_price_table_ids).toEqual([14])
  expect(page.formData.value?.delivery_warehouses).toEqual(warehouses.delivery_warehouses)
})

it('keeps verified prices available after an ordinary warehouse timeout', async () => {
  const { page, load } = setup()
  const pendingWarehouse = deferred<typeof warehouses>()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: pendingWarehouse.promise } })
  load({ home_entry: 'entry' })
  await settle()
  pendingWarehouse.reject(new Error('客户仓读取超时'))
  await settle()
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
  expect(page.productCatalogLoading.value).toBe(false)
})

it('shows a cold customer’s price tables before the catalog and keeps an explicit switch when the original catalog arrives late', async () => {
  const { page, load } = setup()
  const defaultCatalog = deferred<typeof catalog>()
  const initialPrices = deferred<typeof metadata>()
  const pendingWarehouse = deferred<typeof warehouses>()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: defaultCatalog.promise, warehouses: pendingWarehouse.promise, priceTables: initialPrices.promise } })
  load({ home_entry: 'entry' })
  await settle()
  expect(page.priceTablePickerDisabled.value).toBe(true)
  initialPrices.resolve(metadata)
  await settle()
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
  expect(page.priceTablePickerDisabled.value).toBe(false)
  expect(page.productCatalogLoading.value).toBe(true)

  const explicitGoods = [{ parent_product_id: 32, name: '合同豆', specs: [{ product_id: 32, unit_price: 85 }] }]
  api.catalog.mockResolvedValueOnce({ ...catalog, revision: 'explicit', selected_price_table_ids: [14], product_families: explicitGoods })
  await page.changeNamedPriceTable(page.namedPriceTableGroups.value[0], { detail: { value: 1 } })
  expect(api.catalog).toHaveBeenCalledWith('employee', 42, [14])
  expect(page.form.value.selected_price_table_ids).toEqual([14])
  defaultCatalog.resolve(catalog)
  pendingWarehouse.resolve(warehouses)
  await settle()
  expect(page.form.value.selected_price_table_ids).toEqual([14])
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.formData.value?.product_families).toEqual(explicitGoods)
  expect(api.priceTables).not.toHaveBeenCalled()
})

it.each([false, true])('requests lightweight price tables on a direct customer choice only on a default catalog cache miss (cache hit: %s)', async cached => {
  const { page, load } = setup()
  api.peek.mockImplementation((token: string, id: number, selected: number[] = []) =>
    cached && token === 'employee' && id === 42 && !selected.length ? catalog : undefined)
  load({})
  await settle()
  expect(api.priceTables).not.toHaveBeenCalled()
  await page.chooseCustomer(base.customers[0])
  expect(api.priceTables).toHaveBeenCalledTimes(cached ? 0 : 1)
  if (!cached) expect(api.priceTables).toHaveBeenCalledWith('employee', 42)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
})

it.each([
  ['form', 'verified'], ['home', 'verified'], ['form', 'timeout'],
] as const)('previews the cached default choice read-only until %s entry receives a %s catalog result', async (entry, outcome) => {
  const { page, load } = setup()
  const verifying = deferred<typeof catalog>()
  api.peek.mockImplementation((token: string, id: number, ids: number[] = []) =>
    token === 'employee' && id === 42 && !ids.length ? { ...catalog, selected_price_table_ids: [14] } : undefined)
  let selection: Promise<void> | undefined
  if (entry === 'home') {
    api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
      selection: { catalog: verifying.promise, warehouses: Promise.resolve(warehouses) } })
    load({ home_entry: 'entry' })
  } else {
    load({})
    await settle()
    api.catalog.mockReturnValueOnce(verifying.promise)
    selection = page.chooseCustomer(base.customers[0])
  }
  await settle()
  const group = page.namedPriceTableGroups.value[0]
  expect(group?.options).toEqual(priceTables)
  expect(page.selectedNamedPriceTable(group)).toEqual(priceTables[1])
  expect(page.form.value.selected_price_table_ids).toEqual([])
  expect(page.priceTablePickerDisabled.value).toBe(true)
  void page.changeNamedPriceTable(group, { detail: { value: 0 } })
  await settle()
  expect(api.priceTables).not.toHaveBeenCalled()
  expect(api.catalog).toHaveBeenCalledTimes(entry === 'form' ? 1 : 0)
  if (entry === 'form') expect(api.catalog).toHaveBeenCalledWith('employee', 42, [])
  expect(page.form.value.selected_price_table_ids).toEqual([])

  const updated = { ...priceTables[0], table_name: '更新后的默认价', version_no: '3' }
  if (outcome === 'timeout') verifying.reject(new Error('目录核验超时'))
  else verifying.resolve({ ...catalog, revision: 'verified', selected_price_table_ids: [13], price_table_options: [updated] })
  await selection
  await settle()
  if (outcome === 'timeout') {
    expect(page.namedPriceTableGroups.value).toEqual([])
    expect(page.form.value.selected_price_table_ids).toEqual([])
  } else {
    expect(page.form.value.selected_price_table_ids).toEqual([13])
    expect(page.selectedNamedPriceTable(page.namedPriceTableGroups.value[0])).toEqual(updated)
    expect(page.priceTablePickerDisabled.value).toBe(false)
  }
})

it.each(['resolve after', 'reject after', 'reject before'] as const)('keeps the complete catalog authoritative when lightweight prices %s the catalog', async outcome => {
  const { page, load } = setup()
  const pendingPrices = deferred<typeof metadata>()
  const complete = deferred<typeof catalog>()
  api.priceTables.mockReturnValueOnce(pendingPrices.promise)
  api.catalog.mockReturnValueOnce(complete.promise)
  load({})
  await settle()
  const selected = page.chooseCustomer(base.customers[0])
  await settle()
  expect(api.priceTables).toHaveBeenCalledWith('employee', 42)
  const timeout = new Error('价格表元数据请求超时')
  if (outcome === 'reject before') {
    pendingPrices.reject(timeout)
    await settle()
  }
  complete.resolve({ ...catalog, revision: 'newer', selected_price_table_ids: [14], price_table_options: [priceTables[1]] })
  await settle()
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual([priceTables[1]])
  expect(page.form.value.selected_price_table_ids).toEqual([14])
  if (outcome === 'resolve after') pendingPrices.resolve(metadata)
  if (outcome === 'reject after') pendingPrices.reject(timeout)
  await selected
  await settle()
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual([priceTables[1]])
  expect(page.form.value.selected_price_table_ids).toEqual([14])
})

it.each(['catalog', 'warehouses'] as const)('ignores late lightweight price tables after %s denies access to the newly chosen customer', async denied => {
  const { page, load } = setup()
  const pendingPrices = deferred<typeof metadata>()
  const pendingCatalog = deferred<typeof catalog>()
  const pendingWarehouse = deferred<typeof warehouses>()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: pendingCatalog.promise, warehouses: pendingWarehouse.promise, priceTables: pendingPrices.promise } })
  load({ home_entry: 'entry' })
  await settle()
  const forbidden = new MiniRequestError('客户访问权限已失效', 403)
  if (denied === 'catalog') pendingCatalog.reject(forbidden)
  else pendingWarehouse.reject(forbidden)
  await settle()
  pendingPrices.resolve(metadata)
  if (denied === 'catalog') pendingWarehouse.resolve(warehouses)
  else pendingCatalog.resolve(catalog)
  await settle()
  expect(page.namedPriceTableGroups.value).toEqual([])
  expect(page.form.value.selected_price_table_ids).toEqual([])
  expect(page.formData.value?.delivery_warehouses).toEqual([])
})

it.each([
  ['catalog', 403], ['warehouses', 403],
  ['catalog', 404], ['warehouses', 404],
] as const)('discards both reads if %s returns %i before the other response arrives', async (denied, status) => {
  const { page, session, load } = setup()
  load({})
  await settle()
  await page.chooseCustomer(base.customers[0])
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.formData.value?.delivery_warehouses).toEqual(warehouses.delivery_warehouses)

  const nextCatalog = deferred<typeof catalog>()
  const nextWarehouses = deferred<typeof warehouses>()
  api.catalog.mockReturnValueOnce(nextCatalog.promise)
  api.warehouses.mockReturnValueOnce(nextWarehouses.promise)
  const refreshing = page.refreshCurrentProductCatalog()
  const readError = new MiniRequestError(status === 403 ? '客户访问权限已失效' : '客户不存在', status)
  if (denied === 'catalog') nextCatalog.reject(readError)
  else nextWarehouses.reject(readError)
  await settle()
  expect(uni.showToast).toHaveBeenCalledWith({ title: readError.message, icon: 'none' })
  expect(page.namedPriceTableGroups.value).toEqual([])
  expect(page.formData.value?.delivery_warehouses).toEqual([])

  if (denied === 'catalog') nextWarehouses.resolve(warehouses)
  else nextCatalog.resolve({ ...catalog, revision: 'catalog-after-denial' })
  await refreshing
  await settle()
  expect(session.token).toBe('employee')
  expect(page.form.value.selected_price_table_ids).toEqual([])
  expect(page.namedPriceTableGroups.value).toEqual([])
  expect(page.formData.value?.delivery_warehouses).toEqual([])
})

it('clears the expired session when a pending warehouse read returns 401 after the same customer’s price table changed', async () => {
  const { page, session, load } = setup()
  const pendingWarehouse = deferred<typeof warehouses>()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.resolve(catalog), warehouses: pendingWarehouse.promise } })
  load({ home_entry: 'entry' })
  await settle()
  api.catalog.mockResolvedValueOnce({ ...catalog, revision: 'catalog-2', selected_price_table_ids: [14] })
  await page.changeNamedPriceTable(page.namedPriceTableGroups.value[0], { detail: { value: 1 } })
  expect(page.form.value.selected_price_table_ids).toEqual([14])

  pendingWarehouse.reject(new MiniRequestError('登录已失效', 401))
  await settle()
  expect(session.token).toBe('')
  expect(page.formData.value).toBeUndefined()
  expect(page.namedPriceTableGroups.value).toEqual([])
})

it('removes the previous customer’s prices immediately and ignores a late warehouse response after switching back', async () => {
  const { page, load } = setup()
  const otherCustomer = { id: 77, name: '另一客户' }
  const pendingCatalog = deferred<typeof catalog>()
  const otherWarehouse = deferred<typeof warehouses>()
  const otherPrices = deferred<typeof metadata>()
  api.base.mockResolvedValueOnce({ ...base, customers: [...base.customers, otherCustomer] })
  load({})
  await settle()
  await page.chooseCustomer(base.customers[0])
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)

  api.catalog.mockReturnValueOnce(pendingCatalog.promise)
  api.warehouses.mockReturnValueOnce(otherWarehouse.promise)
  api.priceTables.mockReturnValueOnce(otherPrices.promise)
  const selectingOther = page.chooseCustomer(otherCustomer)
  await settle()
  expect(page.form.value.customer_id).toBe(77)
  expect(page.namedPriceTableGroups.value).toEqual([])
  pendingCatalog.resolve({ ...catalog, revision: 'other-catalog', selected_price_table_ids: [25],
    price_table_options: [{ id: 25, list_type: 'green', table_name: '另一客户专价', version_no: '1' }] })
  await settle()
  expect(page.form.value.selected_price_table_ids).toEqual([25])

  await page.chooseCustomer(base.customers[0])
  otherPrices.resolve({ revision: 'other-prices', selected_price_table_ids: [25],
    price_table_options: [{ id: 25, list_type: 'green', table_name: '另一客户专价', version_no: '1' }] })
  otherWarehouse.resolve({ revision: 'other-warehouse', delivery_warehouses: [{ code: 'X', name: '另一客户仓' }] })
  await selectingOther
  await settle()
  expect(page.form.value.customer_id).toBe(42)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
  expect(page.namedPriceTableGroups.value[0]?.options).toEqual(priceTables)
  expect(page.formData.value?.delivery_warehouses).toEqual(warehouses.delivery_warehouses)
})

it('restores the selected draft and re-reads the server draft on a later direct visit', async () => {
  const { page, load } = setup()
  const draft = { id: 11, payload: { customer_id: 42, notes: '手工草稿', selected_price_table_ids: [3], items: [] } }
  api.take.mockReturnValueOnce({ base, intent: { kind: 'draft', draft } })
  load({ home_entry: 'entry' })
  await settle()
  expect(page.form.value.notes).toBe('手工草稿')
  expect(api.catalog).toHaveBeenCalledWith('employee', 42, [3])
  expect(api.base).not.toHaveBeenCalled()
  expect(api.draft).not.toHaveBeenCalled()
  expect(api.priceTables).not.toHaveBeenCalled()
  const later = setup()
  api.draft.mockResolvedValueOnce({ draft: { ...draft, payload: { ...draft.payload, notes: '已修改草稿' } } })
  later.load({ home_entry: 'used-entry' })
  await settle()
  expect(later.page.form.value.notes).toBe('已修改草稿')
  expect(api.draft).toHaveBeenCalledTimes(1)
})

it.each([[[], false], [['customers.read', 'customers.write'], true]] as const)('checks current permissions before opening the create-customer editor', async (p, allowed) => {
  const { page, load } = setup(true, [...p])
  api.take.mockReturnValueOnce({ base, intent: { kind: 'create' } })
  load({ home_entry: 'entry' })
  await settle()
  expect(page.customerEditorOpen.value).toBe(allowed)
  expect(api.customers).toHaveBeenCalledTimes(allowed ? 1 : 0)
  expect(api.base).not.toHaveBeenCalled()
  expect(api.draft).not.toHaveBeenCalled()
})

it('waits for the route before loading when permission is granted during startup, and discards revoked data', async () => {
  const { page, session, load } = setup(false)
  acceptRecipientConsent(session)
  let complete!: (rows: typeof catalog) => void
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: new Promise(resolve => { complete = resolve }), warehouses: Promise.resolve(warehouses) } })
  load({ home_entry: 'entry' })
  await settle()
  expect(api.base).not.toHaveBeenCalled()
  expect(page.form.value.customer_id).toBe(42)
  revokeRecipientConsent(session)
  complete(catalog)
  await settle()
  expect(page.formData.value).toBeUndefined()
  expect(page.form.value.customer_id).toBe(0)
})

it('falls back to a fresh base and draft when the chosen customer is missing', async () => {
  const { page, load } = setup()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 77 } })
  load({ home_entry: 'entry' })
  await settle()
  expect(api.base).toHaveBeenCalledTimes(1)
  expect(api.draft).toHaveBeenCalledTimes(1)
  expect(api.catalog).not.toHaveBeenCalled()
  expect(page.form.value.customer_id).toBe(0)
})

it('shows catalog preload failures and retries from the normal form without replaying the handoff', async () => {
  const { page, load } = setup()
  api.take.mockReturnValueOnce({ base, intent: { kind: 'customer', customerId: 42 },
    selection: { catalog: Promise.reject(new Error('网络超时')), warehouses: Promise.resolve(warehouses) } })
  load({ home_entry: 'entry' })
  await settle()
  expect(uni.showToast).toHaveBeenCalledWith({ title: '网络超时', icon: 'none' })
  expect(page.productCatalogLoading.value).toBe(false)
  expect(api.catalog).not.toHaveBeenCalled()
  expect(await page.refreshCurrentProductCatalog()).toBe(true)
  expect(api.catalog).toHaveBeenCalledTimes(1)
  expect(page.form.value.selected_price_table_ids).toEqual([13])
})

it.each(['edit_id', 'copy_id'])('ignores home_entry on an explicit %s route', async key => {
  const { page, load } = setup()
  api.detail.mockRejectedValueOnce(new Error('指定订单不存在'))
  load({ home_entry: 'entry', [key]: '25' })
  await settle()
  expect(api.take).not.toHaveBeenCalled()
  expect(api.detail).toHaveBeenCalledWith('employee', 25)
  expect(page.loadError.value).toBe('指定订单不存在')
})

const editableOrder = {
  can_edit: true,
  order: {
    id: 19, edit_revision: 'order-r1', customer_id: 42, customer: '测试客户', order_type_id: 8, source_id: 7,
    shipping_amount: '8.10', notes: '原单备注', freight: { edit_token: 'fee-r1', charge_mode: 'auto_current', current_receivable_cents: 810, policy: { free_shipping: false } },
    items: [{ item_id: 23, product_id: 11, product_name: '原单商品', spec: '227g', unit: '袋', qty: '1', unit_price: '53.00', price_override: false,
      bean_list_publication_id: 13, bean_list_version_no: '1', price_source_json: '{"version":"saved"}' }],
  },
}

it.each(['edit_id', 'copy_id'])('blocks direct %s links to customer history before hydrating the form', async key => {
  api.detail.mockResolvedValueOnce({ ...editableOrder, order: { ...editableOrder.order, customer_history_only: true } })
  const { page, load } = setup()
  load({ [key]: '19' })
  await settle()
  expect(page.loadError.value).toContain('仅可查看')
  expect(page.formData.value).toBeUndefined()
  expect(api.catalog).not.toHaveBeenCalled()
})

it('opens the customer catalog on the first edit, without repricing saved items on a freight-only update', async () => {
  const pending = deferred<Partial<EmployeeOrderForm>>()
  api.catalog.mockReturnValueOnce(pending.promise)
  api.detail.mockResolvedValueOnce(editableOrder)
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  expect(page.form.value.items[0].unit_price).toBe(53)
  expect(api.catalog).toHaveBeenCalledTimes(1)
  expect(api.catalog).toHaveBeenCalledWith('employee', 42, [], [13])
  expect(api.draft).not.toHaveBeenCalled()
  page.form.value.notes = '新备注'
  pending.resolve({ ...catalog, product_families: [
    { customer_id: 0, parent_product_id: 10, name: '当前商品', specs: [{ product_id: 11, spec_label: '227g', tiers: [{ unit_price: 62, publication_id: 13 }] }] },
  ] })
  await settle()
  expect(page.namedPriceTableGroups.value.length).toBe(1)
  expect(page.form.value.items[0]).toMatchObject({ product_family_key: '0:10:0', unit_price: 53, price_override: false, item_id: 23 })
  expect(page.form.value.notes).toBe('新备注')
  expect(page.form.value.freight_state?.preserveExisting).toBe(true)
  page.form.value.freight_state!.free = true
  page.form.value.freight_state!.preserveExisting = false
  page.freightEstimator.value = { preview: async () => ({ token: 'fee-r2' }), payload: () => ({
    freight_override: { free_shipping: true }, shipping_amount: 0, expected_freight_token: 'fee-r1', freight_quote_token: 'fee-r2',
  }) }
  await page.submit()
  expect(api.update).toHaveBeenCalledWith('employee', 19, expect.objectContaining({
    edit_revision: 'order-r1', shipping_amount: 0, freight_override: { free_shipping: true }, expected_freight_token: 'fee-r1',
    freight_quote_token: 'fee-r2', notes: '新备注',
    items: [expect.objectContaining({ item_id: 23, unit_price: 53, price_source_json: '{"version":"saved"}', bean_list_publication_id: 13 })],
  }))
})

it('allows retry of automatic edit catalog loading without discarding the order or user changes', async () => {
  api.detail.mockResolvedValueOnce(editableOrder)
  api.catalog.mockRejectedValueOnce(new Error('目录网络中断'))
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  expect(api.catalog).toHaveBeenCalledTimes(1)
  expect(page.productCatalogLoading.value).toBe(false)
  expect(page.form.value.items[0].unit_price).toBe(53)
  page.form.value.notes = '保留输入'
  expect(await page.refreshCurrentProductCatalog()).toBe(true)
  expect(api.catalog).toHaveBeenCalledTimes(2)
  expect(page.form.value.notes).toBe('保留输入')
  expect(api.detail).toHaveBeenCalledTimes(1)
})

it('evaluates voucher eligibility outside the item validation loop and still blocks a missing voucher', async () => {
  api.detail.mockResolvedValueOnce({
    ...editableOrder, status_options: { pay_statuses: [{id: 1, name: '未收款'}, {id: 2, name: '已付款'}] },
    order: {...editableOrder.order, pay_status_id: 1},
  })
  const {page, load} = setup()
  load({edit_id: '19'})
  await settle()
  expect(page.needsPaymentVoucher.value).toBe(false)
  page.form.value.pay_status_id = 2
  expect(page.needsPaymentVoucher.value).toBe(true)
  await page.submit()
  expect(uni.showToast).toHaveBeenCalledWith({title: '请上传付款凭证', icon: 'none'})
  expect(api.update).not.toHaveBeenCalled()
})

const registeredOrder = {
  can_edit: true,
  status_options: { pay_statuses: [{ id: 2, name: '已付款' }, { id: 3, name: '已收款' }] },
  order: {
    ...editableOrder.order,
    freight: { ...editableOrder.order.freight, edit_locked: true },
    finance_review: { status: 'pending', actual_cents: null },
    pay_status_id: 2, payment_voucher_asset_id: 72, payment_method: '微信支付',
  },
}

it('directly saves free shipping with an existing voucher without asserting any receipts', async () => {
  api.detail.mockResolvedValueOnce(registeredOrder)
  api.update.mockResolvedValueOnce({ order_id: 19 })
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  expect(page.finance.value.action).toBe('保存修改')
  page.form.value.freight_state!.free = true
  page.form.value.freight_state!.preserveExisting = false
  page.freightEstimator.value = { preview: async () => ({ token: 'new' }), payload: () => ({
    freight_override: { free_shipping: true }, expected_freight_token: 'fee-r1', freight_quote_token: 'new', shipping_amount: 0,
  }) }
  await page.submit()
  expect(api.update).toHaveBeenCalledTimes(1)
  const body = api.update.mock.calls[0][2]
  expect(body).toMatchObject({ payment_voucher_asset_id: 72, pay_status_id: 2, shipping_amount: 0, expected_freight_token: 'fee-r1' })
  expect(body).not.toHaveProperty('submit_correction')
  expect(body).not.toHaveProperty('payment_goods_amount')
  expect(body).not.toHaveProperty('payment_shipping_amount')
  expect(uni.showModal).not.toHaveBeenCalled()
})

it('keeps a late finance lock on the same draft, only submitting a correction on a second explicit tap', async () => {
  api.detail.mockResolvedValueOnce(registeredOrder)
  api.update.mockRejectedValueOnce(new MiniRequestError('财务已完成对账，请提交财务更正', 409, 'finance_correction_required'))
    .mockResolvedValueOnce({ order_id: 19, correction_id: 87 })
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  page.form.value.notes = '调整订单备注'
  page.form.value.discount_amount = 6
  await page.submit()
  expect(api.update).toHaveBeenCalledTimes(1)
  expect(uni.navigateBack).not.toHaveBeenCalled()
  expect(page.finance.value.action).toBe('提交财务更正')
  expect(page.form.value.notes).toBe('调整订单备注')
  await page.submit()
  expect(api.update).toHaveBeenCalledTimes(2)
  expect(api.update.mock.calls[1][2]).toMatchObject({ submit_correction: true, notes: '调整订单备注', discount_amount: 6, edit_revision: 'order-r1' })
  expect(uni.showToast).toHaveBeenCalledWith(expect.objectContaining({ title: '已提交财务更正' }))
  expect(api.createOrder).not.toHaveBeenCalled()
  expect(page.finance.value.awaiting).toBe(true)
  await page.submit()
  expect(api.update).toHaveBeenCalledTimes(2)
})

it('never sends a normal save on a closed account or allows a repeat request', async () => {
  api.detail.mockResolvedValueOnce({ ...registeredOrder, order: { ...registeredOrder.order, finance_review: { status: 'closed' } } })
  api.update.mockResolvedValueOnce({ order_id: 19, correction_id: 89 })
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  expect(page.finance.value.action).toBe('提交财务更正')
  page.form.value.notes = '月结后更正'
  await page.submit()
  expect(api.update.mock.calls[0][2].submit_correction).toBe(true)
  await page.submit()
  expect(api.update).toHaveBeenCalledTimes(1)
})

it('switches an edit to the new customer catalog and recipient without losing the original voucher and order identity', async () => {
  const target = { id: 77, name: '新客户', receiver_name: '收件乙', receiver_address: '上海市测试路 2 号' }
  api.detail.mockResolvedValueOnce(registeredOrder)
  api.base.mockResolvedValueOnce({ ...base, customers: [...base.customers, target] })
  const { page, load } = setup()
  load({ edit_id: '19' })
  await settle()
  expect(api.base).not.toHaveBeenCalled()
  await page.openCustomerSelector()
  api.catalog.mockResolvedValueOnce({ ...catalog, revision: 'n', selected_price_table_ids: [18], product_families: [
    { customer_id: 77, parent_product_id: 10, name: '新报价', specs: [{ product_id: 11, spec_label: '227g', tiers: [{ unit_price: 46, publication_id: 18 }] }] },
  ] })
  await page.chooseCustomer(target)
  expect(page.form.value).toMatchObject({
    customer_id: 77, receiver_name: '收件乙', receiver_address: '上海市测试路 2 号', edit_revision: 'order-r1',
    payment_voucher_asset_id: 72, selected_price_table_ids: [18], notes: '原单备注',
  })
  expect(page.form.value.items[0]).toMatchObject({ item_id: 23, unit_price: 46, bean_list_publication_id: 18 })
  expect(page.form.value.freight_state?.preserveExisting).toBeFalsy()
  expect(api.warehouses).toHaveBeenCalledWith('employee', 77)
  expect(api.draft).not.toHaveBeenCalled()
})
