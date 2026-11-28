import { beforeEach, expect, it, vi } from 'vitest'
import { miniRequest, MiniRequestError } from './client'
import { fetchEntryCatalog, fetchEntryBase, peekEntryCatalog, fetchEntryPriceTables, fetchEntryWarehouses } from './employeeEntry'
import { employeeEntryCache } from '../utils/employeeEntryCache'

vi.mock('./client', async (original) => ({ ...await original<typeof import('./client')>(), miniRequest: vi.fn() }))
const request = vi.mocked(miniRequest)
beforeEach(() => { employeeEntryCache.clear(); request.mockReset() })
it('validates the resolved selection without downloading the original default or another customer’s catalog', async () => {
  request.mockResolvedValueOnce({revision:'default', selected_revision:'named', selected_price_table_ids:[9,3], product_families:[{name:'A'}]})
  await fetchEntryCatalog('token',7)
  request.mockResolvedValueOnce({revision:'named',unchanged:true})
  expect((await fetchEntryCatalog('token',7,[3,9])).product_families).toEqual([{name:'A'}])
  expect(request.mock.calls[1][0]).toMatch(/customer_id=7&selected_price_table_ids=3,9&known_revision=named$/)
  request.mockResolvedValueOnce({revision:'B',product_families:[]})
  await fetchEntryCatalog('token',8,[3,9])
  expect(request.mock.calls[2][0]).not.toContain('known_revision')
})
it('drops cached contacts when the authorized session expires', async () => {
  request.mockResolvedValueOnce({revision:'contacts',customers:[{id:1}]})
  await fetchEntryBase('token')
  request.mockRejectedValueOnce(new MiniRequestError('过期',401))
  await expect(fetchEntryBase('token')).rejects.toThrow('过期')
  request.mockResolvedValueOnce({revision:'new',customers:[]})
  await fetchEntryBase('other')
  expect(request.mock.calls[2][0]).not.toContain('known_revision')
})

it('shows the same session and customer catalog while its network verification is pending', async () => {
  request.mockResolvedValueOnce({ revision: 'A', product_families: [{ name: '旧目录' }] })
  await fetchEntryCatalog('employee', 7)
  let finish!: (r: unknown) => void
  request.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const verifying = fetchEntryCatalog('employee', 7)
  expect(peekEntryCatalog('employee', 7)?.product_families).toEqual([{ name: '旧目录' }])
  expect(peekEntryCatalog('employee', 8)).toBeUndefined()
  expect(peekEntryCatalog('other-login', 7)).toBeUndefined()
  finish({ revision: 'B', product_families: [{ name: '新目录' }] })
  await verifying
  expect(peekEntryCatalog('employee', 7)?.revision).toBe('B')
  employeeEntryCache.clear()
  expect(peekEntryCatalog('employee', 7)).toBeUndefined()
})

it('verifies cached price-table names separately from the full catalog for this customer and login', async () => {
  const tables = { revision: 'p', selected_price_table_ids: [9] }
  request.mockResolvedValueOnce(tables)
  expect(await fetchEntryPriceTables('staff', 7)).toEqual(tables)
  expect(request.mock.calls[0][0]).toBe('/api/mini/employee/order-entry/price-tables?customer_id=7')
  expect(peekEntryCatalog('staff', 7)).toBeUndefined()
  request.mockResolvedValueOnce({ revision: 'p', unchanged: true })
  expect(await fetchEntryPriceTables('staff', 7)).toEqual(tables)
  expect(request.mock.calls[1][0]).toContain('known_revision=p')
  request.mockResolvedValueOnce({ revision: 'another', selected_price_table_ids: [] })
  await fetchEntryPriceTables('staff', 8)
  expect(request.mock.calls[2][0]).not.toContain('known_revision')
  request.mockResolvedValueOnce(tables)
  await fetchEntryPriceTables('other-staff', 7)
  expect(request.mock.calls[3][0]).not.toContain('known_revision')
})

it.each([
  ['catalog', fetchEntryCatalog], ['warehouses', fetchEntryWarehouses],
] as const)('evicts cached default and selected prices after an authoritative customer 404 from %s', async (_part, read) => {
  request.mockResolvedValueOnce({ revision: 'default', selected_revision: 'explicit', selected_price_table_ids: [9] })
  await fetchEntryCatalog('staff', 7)
  expect(peekEntryCatalog('staff', 7)?.revision).toBe('default')
  expect(peekEntryCatalog('staff', 7, [9])?.revision).toBe('explicit')
  request.mockRejectedValueOnce(new MiniRequestError('客户不存在', 404))
  await expect(read('staff', 7)).rejects.toThrow('客户不存在')
  expect(peekEntryCatalog('staff', 7)).toBeUndefined()
  expect(peekEntryCatalog('staff', 7, [9])).toBeUndefined()
})

it('retains the full catalog fallback when an older server has no lightweight price-table route', async () => {
  request.mockResolvedValueOnce({ revision: 'catalog-v1', selected_price_table_ids: [9] })
  await fetchEntryCatalog('staff', 7)
  request.mockRejectedValueOnce(new MiniRequestError('接口不存在', 404))
  await expect(fetchEntryPriceTables('staff', 7)).rejects.toThrow('接口不存在')
  request.mockResolvedValueOnce({ revision: 'catalog-v1', unchanged: true })
  expect((await fetchEntryCatalog('staff', 7)).selected_price_table_ids).toEqual([9])
  expect(request.mock.calls[2][0]).toContain('known_revision=catalog-v1')
})

it.each([401, 403, 404])('ignores a previous employee’s late %i when invalidating cached price tables', async status => {
  let denyOld!: (error: MiniRequestError) => void
  request.mockImplementationOnce(() => new Promise((_resolve, reject) => { denyOld = reject }))
  const oldRead = fetchEntryWarehouses('previous-staff', 7)
  request.mockResolvedValueOnce({ revision: 'new-staff-prices', selected_price_table_ids: [8] })
  await fetchEntryCatalog('current-staff', 7)
  denyOld(new MiniRequestError('旧会话请求失败', status))
  await expect(oldRead).rejects.toThrow()
  expect(peekEntryCatalog('current-staff', 7)?.revision).toBe('new-staff-prices')
})

it('invalidates only the missing customer when a 404 arrives after another customer starts loading', async () => {
  const staff = 'same-employee'
  request.mockResolvedValueOnce({ revision: 'initial', selected_revision: 'initial-table', selected_price_table_ids: [9] })
  await fetchEntryCatalog(staff, 7)

  let rejectWarehouse!: (error: MiniRequestError) => void
  let finishOldCatalog!: (reply: unknown) => void
  let finishCurrentCatalog!: (reply: unknown) => void
  request.mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectWarehouse = reject }))
  request.mockImplementationOnce(() => new Promise(resolve => { finishOldCatalog = resolve }))
  request.mockImplementationOnce(() => new Promise(resolve => { finishCurrentCatalog = resolve }))
  const warehouse = fetchEntryWarehouses(staff, 7)
  const oldCatalog = fetchEntryCatalog(staff, 7)
  const currentCatalog = fetchEntryCatalog(staff, 70)

  rejectWarehouse(new MiniRequestError('客户已停用', 404))
  await expect(warehouse).rejects.toThrow('客户已停用')
  expect(peekEntryCatalog(staff, 7)).toBeUndefined()
  expect(peekEntryCatalog(staff, 7, [9])).toBeUndefined()
  finishCurrentCatalog({ revision: 'current', selected_revision: 'current-table', selected_price_table_ids: [9] })
  await expect(currentCatalog).resolves.toMatchObject({ revision: 'current' })
  finishOldCatalog({ revision: 'obsolete', selected_revision: 'obsolete-table', selected_price_table_ids: [10] })
  await expect(oldCatalog).rejects.toThrow()
  expect(peekEntryCatalog(staff, 7, [10])).toBeUndefined()
  expect(peekEntryCatalog(staff, 70, [9])?.revision).toBe('current-table')
})

it('does not restore a selection alias when a customer is removed between accepting the reply and storing the alias', async () => {
  const staff = 'same-employee'
  const read = employeeEntryCache.read
  const spy = vi.spyOn(employeeEntryCache, 'read').mockImplementation(async (session, key, fetch) => {
    const reply = await read(session, key, fetch)
    if (key.includes('/catalog?')) {
      await expect(fetchEntryWarehouses(staff, 7)).rejects.toThrow('客户已停用')
      await fetchEntryPriceTables(staff, 70)
    }
    return reply
  })
  try {
    request.mockResolvedValueOnce({ revision: 'obsolete', selected_revision: 'obsolete-table', selected_price_table_ids: [9] })
    request.mockRejectedValueOnce(new MiniRequestError('客户已停用', 404))
    request.mockResolvedValueOnce({ revision: 'active-customer' })
    await fetchEntryCatalog(staff, 7)
    expect(peekEntryCatalog(staff, 7)).toBeUndefined()
    expect(peekEntryCatalog(staff, 7, [9])).toBeUndefined()
  } finally {
    spy.mockRestore()
  }
})
