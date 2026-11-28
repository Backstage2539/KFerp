import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fetchEntryCatalog, fetchEntryPriceTables, fetchEntryWarehouses, peekEntryCatalog } from '../api/employeeEntry'
import { cancelHomeOrderEntry, clearHomeOrderEntry, passHomeOrderEntry, takeHomeOrderEntry } from './homeOrderHandoff'

vi.mock('../api/employeeEntry', () => ({
  fetchEntryCatalog: vi.fn(),
  fetchEntryPriceTables: vi.fn(),
  fetchEntryWarehouses: vi.fn(),
  peekEntryCatalog: vi.fn(),
}))

const base = { revision: '1', customers: [{ id: 14, name: '测试客户' }] }
const customer = { kind: 'customer', customerId: 14 } as const

describe('首页录单交接', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.mocked(fetchEntryCatalog).mockResolvedValue({ revision: 'catalog' })
    vi.mocked(fetchEntryPriceTables).mockResolvedValue({ revision: 'tables', selected_price_table_ids: [13] })
    vi.mocked(fetchEntryWarehouses).mockResolvedValue({ revision: 'warehouses' })
    vi.mocked(peekEntryCatalog).mockReturnValue(undefined)
  })
  afterEach(() => {
    clearHomeOrderEntry()
    vi.clearAllMocks()
    vi.useRealTimers()
  })
  it('选中的客户在导航前并行加载目录、价表和仓库，一次消费同一份基础资料和请求', async () => {
    const id = passHomeOrderEntry('s', 'scope', base, customer)
    expect(fetchEntryCatalog).toHaveBeenCalledTimes(1)
    expect(fetchEntryCatalog).toHaveBeenCalledWith('s', 14, [])
    expect(fetchEntryWarehouses).toHaveBeenCalledTimes(1)
    expect(fetchEntryWarehouses).toHaveBeenCalledWith('s', 14)
    expect(fetchEntryPriceTables).toHaveBeenCalledTimes(1)
    expect(fetchEntryPriceTables).toHaveBeenCalledWith('s', 14)
    const result = takeHomeOrderEntry(id, 's', 'scope')
    expect(result?.base).toBe(base)
    expect(result?.intent).toEqual(customer)
    expect(await result?.selection?.catalog).toEqual({ revision: 'catalog' })
    expect(await result?.selection?.warehouses).toEqual({ revision: 'warehouses' })
    expect(await result?.selection?.priceTables).toEqual({ revision: 'tables', selected_price_table_ids: [13] })
    expect(takeHomeOrderEntry(id, 's', 'scope')).toBeUndefined()
  })
  it('同一员工和客户已有默认目录时只核验目录，不再请求轻量价格表', () => {
    vi.mocked(peekEntryCatalog).mockImplementation((token, id, selected = []) =>
      token === 's' && id === 14 && !selected.length ? { revision: 'warm', selected_price_table_ids: [13] } : undefined)
    const id = passHomeOrderEntry('s', 'scope', base, customer)
    const result = takeHomeOrderEntry(id, 's', 'scope')
    expect(fetchEntryCatalog).toHaveBeenCalledWith('s', 14, [])
    expect(fetchEntryPriceTables).not.toHaveBeenCalled()
    expect(result?.selection?.priceTables).toBeUndefined()
  })
  it('过期、切换账号/授权范围和撤回后均不能消费交接', () => {
    for (const [token, scope] of [['other', 'scope'], ['s', 'other']]) {
      const id = passHomeOrderEntry('s', 'scope', base, { kind: 'create' })
      expect(takeHomeOrderEntry(id, token, scope)).toBeUndefined()
      expect(takeHomeOrderEntry(id, 's', 'scope')).toBeUndefined()
    }
    const expired = passHomeOrderEntry('s', 'scope', base, { kind: 'create' })
    vi.advanceTimersByTime(31_000)
    expect(takeHomeOrderEntry(expired, 's', 'scope')).toBeUndefined()
    const cleared = passHomeOrderEntry('s', 'scope', base, { kind: 'create' })
    clearHomeOrderEntry()
    expect(takeHomeOrderEntry(cleared, 's', 'scope')).toBeUndefined()
  })
  it('旧导航的取消与消费均不会影响刚选中的新客户', () => {
    const old = passHomeOrderEntry('s', 'scope', base, { kind: 'create' })
    const current = passHomeOrderEntry('s', 'scope', base, customer)
    cancelHomeOrderEntry(old)
    expect(takeHomeOrderEntry(old, 's', 'scope')).toBeUndefined()
    expect(takeHomeOrderEntry(current, 's', 'scope')?.intent).toEqual(customer)
    const failed = passHomeOrderEntry('s', 'scope', base, { kind: 'create' })
    cancelHomeOrderEntry(failed)
    expect(takeHomeOrderEntry(failed, 's', 'scope')).toBeUndefined()
  })
  it('未验证的客户不能触发客户数据预取', () => {
    expect(() => passHomeOrderEntry('s', 'scope', base, { kind: 'customer', customerId: 23 })).toThrow()
    expect(fetchEntryCatalog).not.toHaveBeenCalled()
    expect(fetchEntryWarehouses).not.toHaveBeenCalled()
    expect(fetchEntryPriceTables).not.toHaveBeenCalled()
  })
})
