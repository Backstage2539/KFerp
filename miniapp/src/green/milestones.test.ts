import { expect, it, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import type { Batch, Config, Field } from '../utils/greenBatch'
import { clientRender, find, hasClass, labels, renderer, text, type Node } from '../utils/pageRuntimeTestSupport'
import MilestoneTrack from './MilestoneTrack.vue'
import { milestoneTracks } from './milestones'

clientRender(MilestoneTrack, '../green/MilestoneTrack.vue')

function field(id: string, group: string, kind: Field['kind'] = 'text'): Field {
  return { id, name: id, group, kind, active: true }
}
const config: Config = {
  version: 1,
  defaults: ['farmer'],
  groups: ['鲜果', '空分类', '发酵', '干燥', '入库', '已停用'],
  fields: [
    field('photo', '入库', 'image'), field('dry', '干燥'), field('rack', '干燥', 'range'),
    field('ferment', '发酵', 'table'), field('farmer', '鲜果'), field('weight', '鲜果', 'number'),
    field('source', '鲜果', 'link'), { ...field('legacy', '已停用'), active: false },
  ],
}
const batch: Batch = {
  no: 'GB-1', version: 1, display: [], note: '不影响节点',
  values: { weight: 0, rack: ['1', '0002'], legacy: '有历史数据' },
  table_fields: ['ferment'],
}

function render(config: Config, batch: Batch) {
  const [track] = milestoneTracks(config, [batch])
  vi.stubGlobal('Document', class {})
  vi.stubGlobal('ShadowRoot', class {})
  const root: Node = { type: 'root', children: [], props: {} }
  const app = renderer.createApp({ setup: () => () => h(MilestoneTrack, { track }) })
  app.provide(ssrContextKey, { modules: new Set() })
  try {
    app.mount(root)
    const nodes = find(root, n => hasClass(n, 'milestone-node'))
    const lines = find(root, n => hasClass(n, 'milestone-line'))
    return {
      content: text(root),
      names: labels(root, 'milestone-name'),
      filled: nodes.map(n => hasClass(n, 'milestone-filled')),
      current: nodes.findIndex(n => hasClass(n, 'milestone-current')),
      lines: lines.map(n => hasClass(n, 'milestone-reached')),
    }
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
}

it('uses all active groups in configured order and spans empty intermediate nodes without filling them', () => {
  expect(render(config, batch)).toMatchObject({
    names: ['鲜果', '发酵', '干燥', '入库'],
    filled: [true, false, true, false], current: 2, lines: [true, true, false],
  })
})

it('ignores table selection and legacy values, counting only actual table cells from that batch', () => {
  const empty = { ...batch, values: { ferment: '旧文本', farmer: '   ', photo: [], source: [], legacy: '历史' } }
  const filled = { ...empty, no: 'GB-2', filled_table_fields: ['ferment'] }
  const tracks = milestoneTracks(config, [empty, filled, { ...filled, filled_table_fields: [] }])
  expect(tracks.map(track => track.current)).toEqual([-1, 1, -1])
  expect(render(config, empty)).toMatchObject({
    filled: [false, false, false, false], current: -1, lines: [false, false, false],
  })
})

it('recalculates from today’s group order and field membership even for an unchanged older batch', () => {
  const reordered = { ...config, groups: ['入库', '干燥', '发酵', '鲜果'] }
  expect(render(reordered, batch)).toMatchObject({
    filled: [false, true, false, true], current: 3, lines: [true, true, true],
  })
  const moved = { ...config, fields: config.fields.map(f => f.id === 'rack' ? { ...f, group: '入库' } : f) }
  expect(render(moved, batch)).toMatchObject({
    filled: [true, false, false, true], current: 3, lines: [true, true, true],
  })
  const saved = { ...batch, values: { source: ['A'], photo: ['img'] } }
  expect(render(moved, saved).current).toBe(3)
  expect(render(moved, { ...saved, values: { source: ['A'] } })).toMatchObject({
    current: 0, lines: [false, false, false],
  })
})

it('handles no groups, a single group, and dense or long groups without hiding the current name or any node', () => {
  expect(render({ ...config, fields: [] }, batch)).toMatchObject({ filled: [], lines: [], content: '' })
  const one = field('farmer', '收果')
  const first = { ...batch, values: { farmer: '王' } }
  expect(render({ ...config, fields: [one] }, first)).toMatchObject({
    names: ['收果'], filled: [true], current: 0, lines: [],
  })
  const long = '低温慢速干燥及批次复核'
  const many = { ...config, fields: [...Array.from({ length: 10 }, (_, i) => field('field' + i, '分类' + i)), field('farmer', long)] }
  const result = render(many, first)
  expect(result.filled).toHaveLength(11)
  expect(result.lines).toHaveLength(10)
  expect(result.current).toBe(10)
  expect(result.content).toContain(long)
  expect(result.content).not.toContain('分类0')
})
