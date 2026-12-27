import { expect, it, vi } from 'vitest'
import { queryBatches, sumBatches } from './api'

const miniRequest = vi.hoisted(() => vi.fn())
vi.mock('../api/client', () => ({ miniRequest }))
vi.mock('../stores/session', () => ({ useSessionStore: () => ({ token: 'test-ledger' }) }))

it('sends identical applied criteria to sum and list, with no pagination on totals', async () => {
  const criteria = {stage: '发酵 & 记录', ranges: {day:{from:'2026-12-01',to:'2026-12-31'}}}
  const filters = {rack:'0001',variety:'萨琪姆'}
  await queryBatches('A+B', 'updated','desc','next batch',filters,criteria)
  await sumBatches('A+B',filters,criteria,'quantity')
  const [list,sum] = miniRequest.mock.calls.map(([path,options])=>{
    expect(options).toMatchObject({method:'GET',token:'test-ledger'})
    return new URL(path,'https://example.test')
  })
  expect(sum.pathname).toBe('/api/mini/employee/green/sum')
  expect(list.searchParams.get('cursor')).toBe('next batch')
  expect(sum.searchParams.has('cursor')).toBe(false)
  expect(sum.searchParams.get('field')).toBe('quantity')
  for (const params of [list.searchParams,sum.searchParams]) {
    expect(params.get('q')).toBe('A+B')
    expect(JSON.parse(params.get('filters')!)).toEqual(filters)
    expect(params.get('stage')).toBe(criteria.stage)
    expect(JSON.parse(params.get('date_ranges')!)).toEqual(criteria.ranges)
  }
})
