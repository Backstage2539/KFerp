import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { h, ref, ssrContextKey } from 'vue'
import { clientRender, find, labels, renderer, settle, text, type Node } from '../utils/pageRuntimeTestSupport'
import type { Config, Tag } from '../utils/greenBatch'
import type { GreenCriteria } from './queryCriteria'
import LedgerFilter from './LedgerFilter.vue'

const findTags = vi.hoisted(() => vi.fn())
vi.mock('./api', () => ({ findTags, errorText: (error: Error) => error.message }))
clientRender(LedgerFilter, '../green/LedgerFilter.vue')

const config: Config = {
  version: 4, defaults: [], groups: ['鲜果信息', '空分类', '干燥', '加工'], tag_fields: ['variety', 'process', 'off'],
  fields: [
    { id: 'process', name: '处理法', active: true, group: '加工', kind: 'text' },
    { id: 'rack', name: '晒架号', active: true, group: '干燥', kind: 'range', min: 1, max: 110 },
    { id: 'variety', name: '品种', active: true, group: '鲜果信息', kind: 'text' },
    { id: 'off', name: '已停用', active: false, group: '鲜果信息', kind: 'text' },
    { id: 'image', name: '照片', active: true, group: '空分类', kind: 'image' },
  ],
}
const tags = (...names: string[]): Tag[] => names.map((name, i) => ({ name, id: i + 1, code: '' }))
const tick = async () => { await settle(); await vi.advanceTimersByTimeAsync(220); await settle() }
let unmount: () => void

beforeEach(() => {
  vi.useFakeTimers()
  findTags.mockReset().mockImplementation(async (field: string, q: string) => {
    const data = field === 'variety' ? ['萨琪姆', '黄波旁'] : field === 'process' ? ['水洗', '蜜处理'] : ['1', '0001', '2f']
    return tags(...data.filter(name => name.includes(q)))
  })
})
afterEach(() => {
  unmount?.()
  vi.useRealTimers()
})

async function mount(quick = '', filters: Record<string, string> = {}, cfg = config, criteria?: GreenCriteria) {
  const applied = vi.fn(), closed = vi.fn(), quickId = ref(quick)
  const root: Node = { type: 'root', children: [], props: {} }
  const app = renderer.createApp({setup: () => () => h(LedgerFilter, {
    quickId: quickId.value, config: cfg, filters, criteria, onApply: applied, onClose: closed,
  })})
  app.provide(ssrContextKey, { modules: new Set() })
  app.mount(root)
  unmount = () => app.unmount()
  await tick()
  const tap = async (name: string) => {
    const node = find(root, n => n.props.onTap && (n.props['aria-label'] === name || text(n).trim() === name)).at(-1)
    expect(node, name).toBeDefined()
    node!.props.onTap({ stopPropagation() {} })
    await tick()
  }
  const search = async (value: string) => {
    const input = find(root, n => n.type === 'input')[0]
    expect(input?.props.focus).toBeFalsy()
    input.props.onInput({ detail: { value } })
    await tick()
  }
  return { root, tap, applied, closed, quickId, search }
}

it('applies a shortcut immediately and keeps other exact filters and leading zeroes', async () => {
  const filters = { variety: '萨琪姆', rack: '1' }
  const { root, tap, search, applied } = await mount('rack', filters)
  expect(text(root)).toContain('选择晒架号')
  expect(text(root)).not.toContain('查看结果')
  expect(find(root, n => n.props['aria-label'] === '1')).toHaveLength(1)
  expect(text(root)).not.toContain('110')
  await tap('更多数字')
  expect(labels(root, 'ledger-choice')).toContain('110')
  await search(' 0001 ')
  expect(findTags).toHaveBeenLastCalledWith('rack', '0001', 1)
  expect(labels(root, 'ledger-choice')).toEqual(['0001'])
  await tap('0001')
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({ variety: '萨琪姆', rack: '0001' })
  expect(filters).toEqual({ variety: '萨琪姆', rack: '1' })
})

it('clears only the requested dimension when tapping 不限', async () => {
  const { tap, applied } = await mount('rack', { variety: '萨琪姆', rack: '00001' })
  await tap('不限')
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({ variety: '萨琪姆' })
})

it('groups eligible dimensions by configured order and applies a removable draft once', async () => {
  const filters = { process: '水洗' }
  const { root, tap, applied } = await mount('', filters)
  expect(labels(root, 'ledger-group')).toEqual(['鲜果信息', '干燥', '加工'])
  expect(text(root)).not.toContain('已停用')
  expect(text(root)).not.toContain('照片')
  expect(findTags).toHaveBeenCalledWith('variety', '', 1)
  await tap('萨琪姆')
  await tap('晒架号')
  await tap('1')
  await tap('移除处理法水洗')
  expect(filters).toEqual({ process: '水洗' })
  expect(applied).not.toHaveBeenCalled()
  await tap('查看结果')
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({ variety: '萨琪姆', rack: '1' })
})

it.each(['关闭筛选', '关闭遮罩'])('discards unsubmitted changes on %s', async label => {
  const filters = { rack: '0001' }
  const { applied, closed, tap } = await mount('', filters)
  await tap('萨琪姆')
  await tap('重置')
  await tap(label)
  expect(applied).not.toHaveBeenCalled()
  expect(closed).toHaveBeenCalledTimes(1)
  expect(filters).toEqual({ rack: '0001' })
})

it('applies an intentionally empty draft after reset and supports an empty configuration', async () => {
  const { root, applied, tap } = await mount('', {}, { ...config, fields: [] })
  expect(text(root)).toContain('暂无可筛选的维度')
  expect(findTags).not.toHaveBeenCalled()
  await tap('重置')
  await tap('查看结果')
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({})
})

it('switches shortcuts without leaking stale data, requests or local search text', async () => {
  let finish!: (t: Tag[]) => void
  findTags.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const { root, tap, search, applied, quickId } = await mount('variety')
  expect(text(root)).toContain('加载中')
  await search('萨')
  expect(text(root)).toContain('萨琪姆')
  quickId.value = 'process'
  await tick()
  expect(findTags).toHaveBeenLastCalledWith('process', '', 1)
  finish(tags('旧候选'))
  await tick()
  expect(text(root)).not.toContain('旧候选')
  expect(text(root)).not.toContain('萨琪姆')
  await tap('水洗')
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({ process: '水洗' })
})

it('retains page one on page two errors, retries and deduplicates across pages', async () => {
  findTags.mockResolvedValueOnce(tags(...Array.from({ length: 50 }, (_, i) => '候选' + i)))
    .mockRejectedValueOnce(new Error('网络超时')).mockResolvedValueOnce(tags('候选49', '候选50'))
  const { root, tap, search } = await mount('variety')
  await tap('更多标签')
  expect(text(root)).toContain('网络超时')
  expect(text(root)).toContain('候选0')
  await tap('重试')
  expect(findTags).toHaveBeenLastCalledWith('variety', '', 2)
  expect(labels(root, 'ledger-choice').filter(label => label === '候选49')).toHaveLength(1)
  expect(labels(root, 'ledger-choice')).toContain('候选50')
  await search('不存在')
  expect(text(root)).toContain('没有匹配')
  await tap('清空搜索')
  expect(findTags).toHaveBeenLastCalledWith('variety', '', 1)
})

it('does not submit a selection twice on rapid taps', async () => {
  const { root, applied } = await mount('variety')
  const pick = find(root, n => n.props['aria-label'] === '萨琪姆')[0].props.onTap
  pick()
  pick()
  expect(applied).toHaveBeenCalledTimes(1)
  expect(applied).toHaveBeenCalledWith({ variety: '萨琪姆' })
})

it('cancels a pending search on unmount', async () => {
  const { root } = await mount('variety')
  find(root, n => n.type === 'input')[0].props.onInput({ detail: { value: '萨琪姆' } })
  await settle()
  unmount()
  unmount = () => {}
  await tick()
  expect(findTags).toHaveBeenCalledTimes(1)
})

it('keeps scans even when the rack field cannot be selected manually', async () => {
  const cfg = { ...config, fields: config.fields.filter(field => field.id !== 'rack') }
  const { tap, applied } = await mount('variety', { rack: '00001' }, cfg)
  await tap('萨琪姆')
  expect(applied).toHaveBeenCalledWith({ rack: '00001', variety: '萨琪姆' })
})

it('keeps the selected rack in place while saved special values load', async () => {
  let finish!: (t: Tag[]) => void
  findTags.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const { root } = await mount('rack', { rack: '0001' })
  const before = labels(root, 'ledger-choice')
  expect(before.slice(0, 3)).toEqual(['不限', '0001', '1'])
  finish(tags('0001', '2f'))
  await tick()
  expect(labels(root, 'ledger-choice')).toEqual([...before, '2f'])
})

const datesConfig: Config = {
  ...config, fields: [
    { id: 'ferment', name: '开始发酵时间', active: true, group: '加工', kind: 'date' },
    { id: 'fruit_date', name: '鲜果日期', active: true, group: '鲜果信息', kind: 'text' },
    ...config.fields,
  ],
}

it('chooses exact calendar days in a combined draft without requesting tags or opening a keyboard', async () => {
  const filters = { fruit_date: '2028-02-29', rack: '0001' }
  const { root, tap, applied } = await mount('', filters, datesConfig)
  const picker = () => find(root, n => n.type === 'picker' && n.props.mode === 'date')[0]
  expect(picker()?.props.value).toBe('2028-02-29')
  expect(find(root, n => n.type === 'input')).toHaveLength(0)
  await tap('不限')
  await tap('开始发酵时间')
  picker().props.onChange({ detail: { value: '2028-03-01' } })
  await tick()
  expect(findTags).not.toHaveBeenCalled()
  expect(applied).not.toHaveBeenCalled()
  expect(filters).toEqual({ fruit_date: '2028-02-29', rack: '0001' })
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({ rack: '0001', ferment: '2028-03-01' })
})

it('preserves the previous calendar day when the draft is cancelled or the picker confirms the same day', async () => {
  const filters = { fruit_date: '2028-02-29' }
  const { root, tap, applied, closed } = await mount('', filters, datesConfig)
  const picker = find(root, n => n.type === 'picker' && n.props.mode === 'date')[0]
  expect(picker).toBeDefined()
  picker.props.onChange({ detail: { value: '2028-02-29' } })
  await tick()
  expect(labels(root, 'ledger-chip')).toEqual(['鲜果日期 2028-02-29×'])
  picker.props.onChange({ detail: { value: '2028-03-01' } })
  await tick()
  await tap('关闭筛选')
  expect(applied).not.toHaveBeenCalled()
  expect(closed).toHaveBeenCalledTimes(1)
  expect(filters.fruit_date).toBe('2028-02-29')
})

async function pickDay(root: Node, label: string, value: string) {
  const picker = find(root, n => n.type === 'picker' && n.props.mode === 'date' && n.props['aria-label'] === label)[0]
  expect(picker, label).toBeDefined()
  picker.props.onChange({ detail: { value } })
  await tick()
}

it('selects the current stage separately from dimension values, using the milestone order', async () => {
  const cfg = { ...datesConfig, groups: ['干燥', '空分类', '鲜果信息', '加工', '缺数据'] }
  const { root, tap, applied } = await mount('', { rack: '0001' }, cfg, {})
  expect(labels(root, 'ledger-field')[0]).toBe('当前状态')
  expect(findTags).toHaveBeenCalledWith('rack', '', 1)
  findTags.mockClear()
  await tap('当前状态')
  expect(labels(root, 'ledger-choice')).toEqual(['不限', '干燥', '空分类', '鲜果信息', '加工'])
  await tap('加工')
  expect(text(root)).toContain('当前状态 加工')
  await tap('鲜果日期')
  await tap('日期区间')
  await pickDay(root, '开始日期', '2028-02-29')
  await pickDay(root, '结束日期', '2028-03-01')
  expect(findTags).not.toHaveBeenCalled()
  expect(applied).not.toHaveBeenCalled()
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({ rack: '0001' }, {
    stage: '加工', ranges: { fruit_date: { from: '2028-02-29', to: '2028-03-01' } },
  })
})

it('offers status even if only non-filterable dimensions are enabled', async () => {
  const { root, tap, applied } = await mount('', {}, { ...config, fields: config.fields.filter(f => f.kind === 'image') }, {})
  expect(labels(root, 'ledger-choice')).toEqual(['不限', '空分类'])
  await tap('空分类')
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({}, { stage: '空分类' })
})

it('rejects incomplete and reversed intervals, and keeps the other query criteria when a shortcut is applied', async () => {
  const filters = { rack: '0001', ferment: '2028-01-01' }
  const { root, tap, applied } = await mount('ferment', filters, datesConfig, { stage: '加工' })
  await tap('日期区间')
  await pickDay(root, '开始日期', '2028-02-29')
  await tap('查看结果')
  expect(applied).not.toHaveBeenCalled()
  expect(text(root)).toContain('请选择结束日期')
  await pickDay(root, '结束日期', '2028-02-28')
  await tap('查看结果')
  expect(applied).not.toHaveBeenCalled()
  expect(text(root)).toContain('结束日期不能早于开始日期')
  await pickDay(root, '结束日期', '2028-02-29')
  expect(applied).not.toHaveBeenCalled()
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({ rack: '0001' }, {
    stage: '加工', ranges: { ferment: { from: '2028-02-29', to: '2028-02-29' } },
  })
  expect(filters.ferment).toBe('2028-01-01')
})

it('switches a date shortcut from range to single day and preserves other ranges', async () => {
  const jan = { from: '2028-01-01', to: '2028-01-31' }
  const criteria = { ranges: { fruit_date: jan, ferment: jan } }
  const { root, tap, applied } = await mount('ferment', {}, datesConfig, criteria)
  expect(find(root, n => n.type === 'picker').map(n => n.props.value)).toEqual([jan.from, jan.to])
  await tap('单日')
  await pickDay(root, '选择开始发酵时间', '2028-03-01')
  expect(applied).toHaveBeenCalledWith({ ferment: '2028-03-01' }, { ranges: { fruit_date: jan } })
  expect(criteria.ranges.ferment).toEqual(jan)
})

it('does not mutate saved dates on cancel and removes draft criteria on reset', async () => {
  const criteria = { stage: '干燥', ranges: { ferment: { from: '2028-01-01', to: '2028-01-31' } } }
  const { root, tap, applied, closed } = await mount('', {}, datesConfig, criteria)
  await tap('移除当前状态干燥')
  await tap('开始发酵时间')
  await pickDay(root, '开始日期', '2028-01-02')
  await tap('关闭筛选')
  expect(applied).not.toHaveBeenCalled()
  expect(closed).toHaveBeenCalledOnce()
  expect(criteria.ranges.ferment.from).toBe('2028-01-01')
  expect(criteria.stage).toBe('干燥')
  unmount()
  const again = await mount('', { rack: '1' }, datesConfig, criteria)
  await again.tap('重置')
  expect(labels(again.root, 'ledger-chip')).toHaveLength(0)
  await again.tap('查看结果')
  expect(again.applied).toHaveBeenCalledWith({}, {})
})

it('returns to the unfinished range across fields, and lets 不限 remove just that range', async () => {
  const { root, tap, applied } = await mount('', { rack: '1' }, datesConfig, { stage: '加工' })
  await tap('日期区间')
  await pickDay(root, '结束日期', '2028-03-01')
  await tap('开始发酵时间')
  await pickDay(root, '选择开始发酵时间', '2028-03-02')
  await tap('查看结果')
  expect(applied).not.toHaveBeenCalled()
  expect(text(root)).toContain('请选择开始日期')
  await tap('不限')
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({ rack: '1', ferment: '2028-03-02' }, { stage: '加工' })
})

it('removes an interval directly from its draft chip, even when a tag field is open', async () => {
  const { root, tap, applied } = await mount('', { rack: '1' }, datesConfig, {
    ranges: { ferment: { from: '2028-01-03', to: '2028-02-06' } },
  })
  await tap('品种')
  expect(labels(root, 'ledger-chip')).toContain('开始发酵时间 2028-01-03 至 2028-02-06×')
  await tap('移除开始发酵时间2028-01-03 至 2028-02-06')
  await tap('查看结果')
  expect(applied).toHaveBeenCalledWith({ rack: '1' }, {})
})
