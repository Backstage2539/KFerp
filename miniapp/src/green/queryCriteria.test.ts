import { expect, it } from 'vitest'
import { stageNames, validCriteria, formatRange } from './queryCriteria'
import { milestoneTracks } from './milestones'
import type { Config } from '../utils/greenBatch'

const config: Config = {
  version: 1, defaults: [], groups: ['发酵','干燥','待用'],
  fields: [
    {id: 'qty', name: '数量', kind: 'number', active: true, group: '干燥'},
    {id: 'day', name: '开始发酵', kind: 'date', active: true, group: '发酵'},
    {id: 'fruit_date', name: '鲜果日期', kind: 'text', active: true, group: '收果'},
    {id: 'end', name: '结束时间', kind: 'date', active: false, group: '待用'},
  ],
}
const range = {from:'2026-12-01', to:'2027-01-03'}
it('selects exactly the current ledger milestone groups, even for a legacy config', () => {
  const [track] = milestoneTracks(config, [{no:'A', values:{}, display:null, version:1}])
  expect(stageNames(config)).toEqual(['发酵','干燥','收果'])
  expect(stageNames(config)).toEqual(track.nodes.map(n => n.name))
})
it('removes retired date and stage criteria on return from settings', () => {
  const ranges = {day:range,fruit_date:range,end:range,qty:range}
  expect(validCriteria(config,{stage:'发酵',ranges})).toEqual({stage:'发酵',ranges:{day:range,fruit_date:range}})
  expect(validCriteria(config,{stage:'待用',ranges:{end:range}})).toEqual({})
  expect(formatRange(range)).toBe('2026-12-01 至 2027-01-03')
})
