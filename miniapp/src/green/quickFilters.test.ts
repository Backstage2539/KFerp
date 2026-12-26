import { expect, it } from 'vitest'
import { defaultQuickFilters, eligibleFields, quickFilterIds, validFilters } from './quickFilters'
import type { Config } from '../utils/greenBatch'

const config: Config = {
  version: 1, defaults: ['photo'], tag_fields: ['farmer','process','variety','inactive'],
  fields: ['farmer','rack','process','variety','photo','inactive','notes'].map(id => ({
    id, name: id === 'process' ? '加工' : id, group:'coffee', active:id !== 'inactive',
    kind:id === 'photo' ? 'image' : id === 'rack' ? 'range' : 'text',
  })),
}
it('uses stable preset IDs, eligible fields and a deliberate empty list independently of card display', () => {
  expect(eligibleFields(config).map(f=>f.id)).toEqual(['farmer','rack','process','variety'])
  expect(defaultQuickFilters(config)).toEqual(['variety','process','rack'])
  expect(quickFilterIds(config)).toEqual(['variety','process','rack'])
  expect(quickFilterIds({...config,quick_filters:[]})).toEqual([])
  expect(quickFilterIds({...config,quick_filters:['rack','inactive','rack','notes','farmer','variety','process']})).toEqual(['rack','farmer','variety'])
})
it('keeps exact active filters when shortcuts change but drops stale manual filters',()=>{
  const next={...config,quick_filters:['farmer'],tag_fields:['variety']}
  expect(validFilters(next,{rack:'00001',variety:'萨琪姆',process:'水洗',inactive:'1'})).toEqual({rack:'00001',variety:'萨琪姆'})
  expect(defaultQuickFilters(next)).toEqual(['variety','rack'])
})
it('includes active date fields in quick and full filters, including older fruit date configurations', () => {
  const dateConfig: Config = {
    ...config, quick_filters: ['ferment', 'fruit_date', 'old_date'],
    fields: [...config.fields,
      { id: 'ferment', name: '开始发酵时间', group: '加工', active: true, kind: 'date' },
      { id: 'fruit_date', name: '鲜果日期', group: '收果', active: true, kind: 'text' },
      { id: 'old_date', name: '已停用日期', group: '加工', active: false, kind: 'date' },
    ],
  }
  expect(quickFilterIds(dateConfig)).toEqual(['ferment', 'fruit_date'])
  expect(validFilters(dateConfig, { ferment: '2028-02-29', fruit_date: '2028-02-28', old_date: '2028-02-27' }))
    .toEqual({ ferment: '2028-02-29', fruit_date: '2028-02-28' })
})
