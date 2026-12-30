import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createSSRApp, effectScope, ssrContextKey, type Ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import Page from '../pages/employee-orders/employee-orders.vue'
import Detail from '../pages/employee-order-detail/employee-order-detail.vue'
import { rememberEmployeeOrderListQuery } from './employeeOrderDetail'
import type { EmployeeOrder } from '../api/customerPortal'

const api = vi.hoisted(() => ({ request: vi.fn(), session: { token: 'staff', employeeID: 11 } }))
vi.mock('../api/client', async original => ({ ...await original<typeof import('../api/client')>(), miniRequest: api.request }))
vi.mock('../stores/session', () => ({ useSessionStore: () => api.session }))
vi.mock('@dcloudio/uni-app', () => ({
  onLoad: vi.fn(), onShow: vi.fn(), onHide: vi.fn(), onReachBottom: vi.fn(), onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))

const options = { pay_statuses: ['已付款', '无需收款'], ship_statuses: ['未发货', '无需发货'], process_statuses: ['生产中'] }
const result = { rows: [{ id: 9, has_payment_voucher: true }], has_next: true, next_cursor: 'a+b', filter_options: options }
let scope = effectScope()
function setup() {
  const app = createSSRApp({})
  app.provide(ssrContextKey, { modules: new Set() })
  scope = effectScope()
  type OrderPage = {
    rows: Ref<EmployeeOrder[]>, q: Ref<string>, nextCursor: Ref<string>, error: Ref<string>,
    pickers: Ref<Array<{ key: string; label: string; values: string[]; index: number }>>,
    rememberListQuery(id?: number): void,
    selectFilter(key: string, value: string | number): Promise<void>,
    load(append?: boolean): Promise<void>, resetSearch(): Promise<void>, refreshRow(id: number): Promise<void>,
  }
  const component = Page as unknown as { setup: (props: object, context: object) => OrderPage }
  return app.runWithContext(() => scope.run(() => component.setup({}, { expose: vi.fn() })))!
}
function params() {
  const [path, request] = api.request.mock.lastCall!
  expect(request.token).toBe(api.session.token)
  expect(path.split('?')[0]).toBe('/api/mini/employee/orders')
  return Object.fromEntries(new URLSearchParams(path.split('?')[1]))
}
beforeEach(() => {
  vi.resetAllMocks()
  api.session.token = 'staff'
  api.session.employeeID = 11
  api.request.mockResolvedValue(result)
  vi.stubGlobal('uni', { showToast: vi.fn(), hideShareMenu: vi.fn(), navigateTo: vi.fn() })
  rememberEmployeeOrderListQuery('')
})
afterEach(() => { scope.stop(); vi.unstubAllGlobals() })

it('combines keyword and three server dictionaries, retains filters on append and resets all from page one', async () => {
  const page = setup()
  await page.load()
  expect(params()).toEqual({ lightweight: '1', limit: '4' })
  expect(page.pickers.value.map(item => item.label)).toEqual(['付款状态','发货状态','生产状态'])
  expect(page.pickers.value[0].values).toEqual(['全部付款状态','已付款','无需收款'])
  page.q.value = '  张 & 李 + ¥12.30  '
  await page.selectFilter('pay_status', '1')
  await page.selectFilter('ship_status', 2)
  await page.selectFilter('process_status', 1)
  const expected = { lightweight: '1', limit: '4', q: '张 & 李 + ¥12.30', pay_status: '已付款', ship_status: '无需发货', process_status: '生产中' }
  expect(params()).toEqual(expected)
  api.request.mockResolvedValueOnce({ rows: [{ id: 9 }, { id: 2 }], has_next: false })
  await page.load(true)
  expect(params()).toEqual({ ...expected, cursor: 'a+b' })
  expect(page.rows.value.map(row => row.id)).toEqual([9, 2])
  expect(page.pickers.value.map(item => item.index)).toEqual([1, 2, 1])
  await page.selectFilter('ship_status', 0)
  expect(params()).toEqual({ ...expected, ship_status: undefined })
  await page.resetSearch()
  expect(params()).toEqual({ lightweight: '1', limit: '4' })
  expect(page.q.value).toBe('')
  expect(page.pickers.value.every(item => item.index === 0)).toBe(true)
})

it('ignores a stale page and does not present old orders under failed filters', async () => {
  const page = setup()
  await page.load()
  let finish!: (value: unknown) => void
  api.request.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const append = page.load(true)
  api.request.mockRejectedValueOnce(new Error('筛选失败'))
  await page.selectFilter('pay_status', 1)
  finish({ rows: [{ id: 1 }], has_next: true, next_cursor: 'old' })
  await append
  expect(page.rows.value).toEqual([])
  expect(page.error.value).toBe('筛选失败')
  expect(page.nextCursor.value).toBe('')
  await page.load()
  expect(params()).toEqual({ lightweight: '1', limit: '4', pay_status: '已付款' })
})

it('refreshes a changed voucher in place and reapplies server filters after a status edit', async () => {
  const page = setup()
  await page.load()
  api.request.mockResolvedValueOnce({ order: { id: 9, payment_voucher_asset_id: 0 } })
  await page.refreshRow(9)
  expect(page.rows.value[0].has_payment_voucher).toBe(false)
  await page.selectFilter('pay_status', 2)
  api.request.mockResolvedValueOnce({ rows: [], has_next: false, filter_options: options })
  await page.refreshRow(9)
  expect(params().pay_status).toBe('无需收款')
  expect(page.rows.value).toEqual([])
})

it('reloads an empty search on resume after assignment and removes all revoked history on detail return', async () => {
  const page = setup()
  page.q.value = '测试客户'
  api.request.mockResolvedValueOnce({ rows: [], has_next: false, filter_options: options })
  await page.load()
  const show = vi.mocked(onShow).mock.calls[0][0]
  const history = [9, 10].map(id => ({ id, customer_history_only: true }))
  api.request.mockResolvedValueOnce({ rows: history, has_next: false, filter_options: options })
  show()
  await vi.waitFor(() => expect(page.rows.value.map(row => row.id)).toEqual([9, 10]))
  expect(params().q).toBe('测试客户')
  api.request.mockResolvedValueOnce({ rows: history, has_next: false, filter_options: options })
  await page.resetSearch()
  page.rememberListQuery(9)
  api.request.mockResolvedValueOnce({ rows: [], has_next: false, filter_options: options })
  show()
  await vi.waitFor(() => expect(page.rows.value).toEqual([]))
  expect(params()).toEqual({ lightweight: '1', limit: '4' })
})

it('updates history access and the original owner when returning from a detail page', async () => {
  const page = setup()
  await page.load()
  api.request.mockResolvedValueOnce({ order: { id: 9, customer_history_only: true, responsible_name: '原销售' } })
  await page.refreshRow(9)
  expect(page.rows.value[0]).toMatchObject({ customer_history_only: true, responsible_name: '原销售' })
  api.request.mockResolvedValueOnce({ order: { id: 9, responsible_name: '本人' } })
  await page.refreshRow(9)
  expect(page.rows.value[0].customer_history_only).toBeFalsy()
})

it('clears active edits and closes document and copy access on a history-only detail refresh', async () => {
  const app = createSSRApp({})
  app.provide(ssrContextKey, { modules: new Set() })
  scope = effectScope()
  type DetailPage = {
    order: Ref<EmployeeOrder | undefined>,
    loadDetail(): Promise<void>, startStatusEdit(): void, openCopy(): void, openEditor(): void,
    canEdit: Ref<boolean>, canCancel: Ref<boolean>, canUpdateStatus: Ref<boolean>, statusEditing: Ref<boolean>,
    shareDocument(kind: string, format: string): Promise<void>,
  }
  const component = Detail as unknown as { setup: (props: object, context: object) => DetailPage }
  const page = app.runWithContext(() => scope.run(() => component.setup({}, { expose: vi.fn() })))!
  vi.mocked(onLoad).mock.calls[0][0]({ id: '9' })
  const permission = { can_edit: true, can_cancel: true, can_update_status: true }
  api.request.mockResolvedValueOnce({ ...permission, order: { id: 9 } })
  await page.loadDetail()
  page.startStatusEdit()
  expect(page.statusEditing.value).toBe(true)
  api.request.mockResolvedValueOnce({
    ...permission,
    order: { id: 9, customer_history_only: true, finance_review: { status: 'confirmed' } },
    status_options: { pay_statuses: null, ship_statuses: null },
  })
  await page.loadDetail()
  expect(page.order.value?.id).toBe(9)
  expect(page.statusEditing.value).toBe(false)
  expect(page.canEdit.value || page.canCancel.value || page.canUpdateStatus.value).toBe(false)
  expect(uni.hideShareMenu).toHaveBeenCalled()
  api.request.mockClear()
  page.openCopy()
  page.openEditor()
  await page.shareDocument('sales-order', 'pdf')
  expect(uni.navigateTo).not.toHaveBeenCalled()
  expect(api.request).not.toHaveBeenCalled()
})

it('discards previous employee results, filters and recipient searches on account changes', async () => {
  const page = setup()
  page.q.value = '原收件人'
  await page.load()
  await page.selectFilter('pay_status', 1)
  api.session.employeeID = 12
  api.session.token = 'new'
  vi.mocked(onShow).mock.calls[0][0]()
  expect(params()).toEqual({ lightweight: '1', limit: '4' })
  expect(page.q.value).toBe('')
  expect(page.rows.value).toEqual([])
})

it('keeps the selected production status visible alongside distinct fulfillment progress', async () => {
  const { employeeOrderProgressLabel } = await import('./orderProgress')
  expect(employeeOrderProgressLabel({ process_status: '生产中', fulfillment_progress: { label: '待发货' } })).toBe('生产中 · 待发货')
  expect(employeeOrderProgressLabel({ process_status: '生产中', fulfillment_progress: { label: '生产中 · 待入库' } })).toBe('生产中 · 待入库')
  expect(employeeOrderProgressLabel({ process_status: '生产中', ship_status: '未发货' })).toBe('生产中 · 未发货')
})
