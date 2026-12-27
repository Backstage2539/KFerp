import { afterEach, expect, it, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import { MiniRequestError } from '../api/client'
import { clientRender, find, hasClass, labels, renderer, settle, text, type Node } from '../utils/pageRuntimeTestSupport'
import Settings from './settings.vue'
import QuickFilterSettings from './QuickFilterSettings.vue'
import FieldSelection from './FieldSelection.vue'

const hooks = vi.hoisted(() => ({ show: [] as Function[] }))
const api = vi.hoisted(() => ({ getSettings: vi.fn(), changeConfig: vi.fn(), errorText: String }))
const session = vi.hoisted(() => ({ token: 'first', permissions: ['green_batches.configure'] }))
vi.mock('./api', () => api)
vi.mock('../stores/session', () => ({ useSessionStore: () => session }))
vi.mock('../utils/miniappShare', () => ({ defaultMiniappShare: vi.fn(), defaultMiniappTimelineShare: vi.fn(), refreshMiniappShareMenu: vi.fn() }))
vi.mock('@dcloudio/uni-app', () => ({
  onShow: (f: Function) => hooks.show.push(f),
  onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(), onPageScroll: vi.fn(),
}))
clientRender(Settings, '../green/settings.vue')
clientRender(QuickFilterSettings, '../green/QuickFilterSettings.vue')
clientRender(FieldSelection, '../green/FieldSelection.vue')

const field = (id: string, name: string, group = '鲜果信息') => ({ id, name, group, active: true, kind: 'text' })
const config = {
  version: 5, defaults: ['farmer'], tag_fields: ['variety', 'farmer', 'process', 'retired'],
  quick_filters: ['variety', 'process', 'rack'], quick_filters_version: 3,
  groups: ['加工', '鲜果信息'],
  fields: [
    field('farmer', '农户'), field('variety', '品种'), field('process', '处理法', '加工'),
    { ...field('rack', '棚架号', '加工'), kind: 'range', min: 1, max: 100 },
    { ...field('retired', '已停用'), active: false }, field('note', '自由文本'),
  ],
}
async function reload() {
  for (const hook of hooks.show) await hook()
  await settle()
}
let unmount: () => void
async function mount() {
  hooks.show = []
  api.getSettings.mockReset().mockResolvedValue(config)
  api.changeConfig.mockReset().mockImplementation(async cmd => ({
    ...config, quick_filters_version: 4, quick_filters: cmd.fields,
  }))
  vi.stubGlobal('uni', { showToast: vi.fn(), navigateBack: vi.fn() })
  const root: Node = {type: 'root', children: [], props: {}}
  const app = renderer.createApp({ setup: () => () => h(Settings) })
  app.provide(ssrContextKey, {modules: new Set()})
  app.mount(root)
  unmount = () => app.unmount()
  await reload()
  const button = (name: string) => find(root, n => n.props.onTap && (n.props['aria-label'] || text(n)) === name)[0]
  const tap = async (name: string) => {
    const node = button(name)
    expect(node, name).toBeDefined()
    await node.props.onTap({stopPropagation: vi.fn()})
    await settle()
  }
  return { root, tap, button, preview: () => labels(root, 'quick-preview')[0] }
}
afterEach(() => {
  unmount()
  vi.unstubAllGlobals()
  session.token = 'first'
  session.permissions = ['green_batches.configure']
})

it('replaces from eligible fields by group, prevents duplicates, previews and saves only ordered shortcut IDs', async () => {
  const {root, tap, button, preview} = await mount()
  await tap('首页快捷筛选')
  expect(preview()).toMatch(/品种.*处理法.*棚架号.*筛选/)
  expect(button('上移品种').props.disabled).toBe(true)
  expect(button('下移棚架号').props.disabled).toBe(true)
  expect(button('添加快捷项')).toBeUndefined()
  await tap('更换处理法')
  const sheet = labels(root, 'quick-sheet')[0]
  expect(sheet).toMatch(/加工.*鲜果信息/)
  expect(sheet).not.toMatch(/已停用|自由文本/)
  expect(button('品种').props.disabled).toBe(true)
  await tap('品种')
  await tap('农户')
  await tap('上移农户')
  expect(preview()).toMatch(/农户.*品种.*棚架号/)
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  expect(api.changeConfig).toHaveBeenCalledWith({
    action: 'quick_filters', fields: ['farmer','variety','rack'], version: 5, quick_filters_version: 3,
  })
  expect(uni.navigateBack).toHaveBeenCalledOnce()
})

it('supports removing all, adding, canceling and restoring defaults separately from unsaved display fields', async () => {
  const {root, tap, preview} = await mount()
  await tap('品种')
  expect(text(root)).toContain('2/10')
  await tap('首页快捷筛选')
  await tap('移除处理法')
  await tap('添加快捷项')
  await tap('农户')
  await tap('下移品种')
  expect(preview()).toMatch(/棚架号.*品种.*农户/)
  await tap('取消')
  expect(api.changeConfig).not.toHaveBeenCalled()
  await tap('首页快捷筛选')
  expect(preview()).toMatch(/品种.*处理法.*棚架号/)
  for (const item of ['品种','处理法','棚架号']) await tap('移除'+item)
  expect(preview()).toContain('筛选')
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenCalledWith(expect.objectContaining({ fields: [], action: 'quick_filters' }))
  expect(uni.navigateBack).not.toHaveBeenCalled()
  expect(text(root)).toContain('2/10')
  await tap('首页快捷筛选')
  expect(preview()).not.toContain('品种')
  await tap('恢复默认')
  expect(preview()).toMatch(/品种.*处理法.*棚架号/)
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenLastCalledWith(expect.objectContaining({fields: config.quick_filters, quick_filters_version: 4}))
})

it('reloads a shortcut-only conflict and never retries stale IDs automatically', async () => {
  const {tap, preview} = await mount()
  await tap('首页快捷筛选')
  await tap('移除棚架号')
  api.getSettings.mockResolvedValueOnce({...config, quick_filters: ['farmer'], quick_filters_version: 4})
  api.changeConfig.mockRejectedValueOnce(new MiniRequestError('配置冲突', 409))
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  expect(preview()).toContain('农户')
  expect(preview()).not.toContain('处理法')
  expect(uni.navigateBack).not.toHaveBeenCalled()
  expect(uni.showToast).toHaveBeenCalledWith(expect.objectContaining({title: expect.stringContaining('刷新')}))
})

it('guards save after a session change and hides the shortcut editor without maintenance rights', async () => {
  const {root, tap} = await mount()
  await tap('首页快捷筛选')
  await tap('移除棚架号')
  session.token = 'other'
  await tap('保存快捷筛选')
  expect(api.changeConfig).not.toHaveBeenCalled()
  expect(text(root)).not.toContain('保存快捷筛选')
  session.permissions = []
  await reload()
  expect(text(root)).not.toContain('首页快捷筛选')
  expect(text(root)).toContain('需要生豆维度设置权限')
})

it('preserves a draft on return and drops the picker and stale IDs after an eligibility change', async () => {
  const {root, tap, preview} = await mount()
  await tap('首页快捷筛选')
  await tap('上移棚架号')
  await reload()
  expect(preview()).toMatch(/品种.*棚架号.*处理法/)
  await tap('更换处理法')
  api.getSettings.mockResolvedValueOnce({
    ...config, version: 6, quick_filters_version: 4,
    quick_filters: ['variety','rack'], tag_fields: ['variety','farmer'],
  })
  await reload()
  expect(labels(root, 'quick-sheet')).toEqual([])
  expect(preview()).not.toContain('处理法')
  await tap('恢复默认')
  expect(preview()).not.toContain('处理法')
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenLastCalledWith({
    action:'quick_filters', fields:['variety','rack'], version:6, quick_filters_version:4,
  })
})

it('disables duplicate saves and ignores a late save after a login switch', async () => {
  const {root, tap, button} = await mount()
  await tap('首页快捷筛选')
  await tap('移除品种')
  let resolve!: (config: object) => void
  api.changeConfig.mockReturnValueOnce(new Promise(done => {resolve = done}))
  await tap('保存快捷筛选')
  expect(button('保存快捷筛选').props.disabled).toBe(true)
  await tap('保存快捷筛选')
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  session.token = 'other'
  api.getSettings.mockResolvedValueOnce({...config, quick_filters: ['farmer']})
  await reload()
  resolve({...config, quick_filters_version: 4, quick_filters: []})
  await settle()
  expect(labels(root, 'quick-summary')).toEqual(['农户'])
  expect(uni.navigateBack).not.toHaveBeenCalled()
  expect(uni.showToast).not.toHaveBeenCalled()
})

it('saves a category across groups and restores inheritance without losing default drafts', async () => {
  const {root, tap, button} = await mount()
  expect(text(root)).toContain('展示策略')
  await tap('品种')
  await tap('设置加工展示')
  expect(text(root)).toContain('跟随默认展示')
  expect(text(root)).toContain('1/10')
  expect(button('已停用')).toBeUndefined()
  await tap('处理法')
  api.changeConfig.mockResolvedValueOnce({...config,version:6,group_displays:{加工:['farmer','process']}})
  await tap('保存分类展示')
  expect(api.changeConfig).toHaveBeenCalledWith({action:'group_display', version:5, id:'加工', fields:['farmer','process']})
  await tap('默认展示')
  expect(text(root)).toContain('2/10')
  await tap('设置加工展示')
  await tap('处理法')
  await tap('农户')
  api.changeConfig.mockResolvedValueOnce({...config,version:7,group_displays:{加工:[]}})
  await tap('保存分类展示')
  expect(api.changeConfig).toHaveBeenLastCalledWith({action:'group_display',version:6,id:'加工',fields:[]})
  expect(text(root)).toContain('不展示维度卡片')
  api.changeConfig.mockResolvedValueOnce({...config,version:8})
  await tap('恢复默认展示')
  expect(api.changeConfig).toHaveBeenLastCalledWith({action:'reset_group_display',version:7,id:'加工'})
  expect(text(root)).toContain('1/10')
  expect(button('恢复默认展示')).toBeUndefined()
  await tap('默认展示')
  expect(text(root)).toContain('2/10')
})

it('forgets the editing category and its pending choices on an account change', async () => {
  const {root, tap, button} = await mount()
  await tap('设置加工展示')
  await tap('品种')
  session.token = 'second'
  api.getSettings.mockResolvedValueOnce({...config, defaults: []})
  await reload()
  expect(button('保存分类展示')).toBeUndefined()
  expect(text(root)).toContain('0/10')
  await tap('设置加工展示')
  expect(text(root)).toContain('0/10')
})
