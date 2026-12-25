import { afterEach, expect, it, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import { clientRender, find, hasClass, renderer, settle, text, type Node } from '../utils/pageRuntimeTestSupport'
import type { Config } from '../utils/greenBatch'
import { MiniRequestError } from '../api/client'
import Settings from './settings.vue'
import DimensionSettings from './DimensionSettings.vue'
import FieldSelection from './FieldSelection.vue'
import TagPicker from './TagPicker.vue'

const hooks = vi.hoisted(() => ({show: [] as Function[], hide: [] as Function[], scroll: [] as Function[]}))
const api = vi.hoisted(() => ({getSettings:vi.fn(), changeConfig:vi.fn(), errorText:(e:Error)=>e.message}))
const session = vi.hoisted(() => ({token:'one', permissions:['green_batches.configure']}))
vi.mock('./api', () => api)
vi.mock('../stores/session', () => ({useSessionStore: () => session}))
vi.mock('../utils/miniappShare', () => ({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app', () => ({
  onHide:(f:Function)=>hooks.hide.push(f), onShow:(f:Function)=>hooks.show.push(f), onPageScroll:(f:Function)=>hooks.scroll.push(f),
  onShareAppMessage:vi.fn(),onShareTimeline:vi.fn(),
}))
for (const [component,path] of [[Settings,'settings'],[DimensionSettings,'DimensionSettings'],[FieldSelection,'FieldSelection'],[TagPicker,'TagPicker']] as const) {
  clientRender(component,'../green/'+path+'.vue')
}
const rack = {id:'rack', name:'晒架号', code:'B', active:true, group:'加工', kind:'range' as const, min:1, max:100, multiple:true, scan_qr:true}
const config:Config = {version:7, defaults:['rack'], groups:['加工','干燥','入库'], fields:[rack]}
const moved = {...config, version:8, fields:[{...rack,group:'干燥'}]}
const finger = (y:number,x=100)=>({touches:[{clientX:x, clientY:y}]})
const boxes = [
  {top:80, bottom:205, left:16, right:340},
  {top:220, bottom:385, left:16, right:340},
  {top:400, bottom:550, left:16, right:340},
]
let unmount:()=>void
async function mount() {
  hooks.show=[]; hooks.hide=[]; hooks.scroll=[]
  api.getSettings.mockReset().mockResolvedValue(config)
  api.changeConfig.mockReset().mockResolvedValue(moved)
  const query = {in:()=>query,selectAll:()=>query,boundingClientRect:()=>query,exec:vi.fn((cb:Function)=>cb([boxes]))}
  vi.stubGlobal('uni',{
    getWindowInfo:()=>({windowWidth:360,windowHeight:400}),createSelectorQuery:()=>query,showToast:vi.fn(),
    pageScrollTo:vi.fn(({scrollTop})=>hooks.scroll.forEach(cb=>cb({scrollTop}))),
  })
  const root:Node={type:'root', children:[],props:{}}
  const app=renderer.createApp({setup:()=>()=>h(Settings)})
  app.provide(ssrContextKey,{modules:new Set()});app.mount(root)
  unmount=()=>app.unmount()
  for(const show of hooks.show) await show()
  await settle()
  const tab=find(root,n=>text(n)==='维度管理' && !!n.props.onTap)[0]
  if (tab) await tab.props.onTap()
  await settle()
  return {root,query,card:find(root,n=>hasClass(n,'dimension-card'))[0],
    control:(label:string)=>find(root,n=>n.props['aria-label']===label)[0]}
}
afterEach(()=>{
  unmount?.()
  session.token='one'; session.permissions=['green_batches.configure']
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('moves only adjacent groups and disables out-of-range and in-flight commands',async()=>{
  const {control,root}=await mount()
  expect(control('上移加工')?.props.disabled).toBe(true)
  expect(control('下移入库').props.disabled).toBe(true)
  let finish!:(reply:Config)=>void
  api.changeConfig.mockReturnValueOnce(new Promise(resolve=>{finish=resolve}))
  control('下移加工').props.onTap()
  await settle()
  expect(api.changeConfig).toHaveBeenCalledWith({version:7,action:'move_group',id:'加工',delta:1})
  expect(control('上移干燥').props.disabled).toBe(true)
  control('上移干燥').props.onTap()
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  finish({...config,version:8,groups:['干燥','加工','入库']})
  await settle()
  expect(find(root,n=>hasClass(n,'label')).map(text)).toEqual(['干燥','加工','入库'])
  control('上移加工').props.onTap();await settle()
  expect(api.changeConfig).toHaveBeenLastCalledWith({version:8,action:'move_group',id:'加工',delta:-1})
})

it('highlights an empty category, sends only the assignment and suppresses a trailing tap',async()=>{
  const {root,card}=await mount()
  card.props.onLongpress(finger(140));await settle()
  expect(find(root,n=>hasClass(n,'drag-preview')).map(text)).toEqual(['晒架号'])
  card.props.onTouchmove(finger(290));await settle()
  expect(find(root,n=>hasClass(n,'drop-target')).map(text)[0]).toContain('干燥')
  expect(api.changeConfig).not.toHaveBeenCalled()
  card.props.onTouchend({changedTouches: finger(290).touches})
  card.props.onTap();await settle()
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  expect(api.changeConfig).toHaveBeenCalledWith({version:7,action:'field',id:'rack',group:'干燥'})
  expect(find(root,n=>hasClass(n,'dimension-group')).map(text)[1]).toContain('晒架号')
  expect(text(root)).not.toContain('编辑维度')
  expect(find(root,n=>hasClass(n,'drop-target')||hasClass(n,'drag-preview'))).toHaveLength(0)
})

it('keeps scrolling, cancellation, original group, gaps, and outside drops write-free',async()=>{
  const {card,root,query}=await mount()
  card.props.onTouchmove(finger(290));card.props.onTouchend(finger(290))
  expect(query.exec).not.toHaveBeenCalled()
  for(const pos of [finger(205-1),finger(210),finger(300,10),finger(-1),finger(410)]) {
    card.props.onLongpress(finger(140));card.props.onTouchend(pos)
  }
  card.props.onLongpress(finger(140));card.props.onTouchmove(finger(300));card.props.onTouchcancel()
  card.props.onTouchend(finger(300));await settle()
  expect(api.changeConfig).not.toHaveBeenCalled()
  card.props.onTouchstart(finger(140));card.props.onTap();await settle()
  expect(text(root)).toContain('编辑维度')
  expect(text(root)).toContain('所属分类')
})

it('scrolls at the edge, follows the new viewport and stops immediately on release',async()=>{
  vi.useFakeTimers()
  const {card}=await mount()
  card.props.onLongpress(finger(140));card.props.onTouchmove(finger(390));await settle()
  await vi.advanceTimersByTimeAsync(200)
  expect(uni.pageScrollTo).toHaveBeenCalled()
  card.props.onTouchend(finger(390));await settle()
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  expect(api.changeConfig).toHaveBeenCalledWith({version:7,action:'field',id:'rack',group:'入库'})
  vi.mocked(uni.pageScrollTo).mockClear()
  await vi.advanceTimersByTimeAsync(250)
  expect(uni.pageScrollTo).not.toHaveBeenCalled()
})

it('ignores measurements that arrive after leaving the page', async()=>{
  const {card,query}=await mount()
  let resolve!:(result:unknown)=>void
  query.exec.mockImplementationOnce(cb=>{resolve=result=>cb(result)})
  card.props.onLongpress(finger(140))
  hooks.hide.forEach(cb=>cb())
  resolve([boxes]); card.props.onTouchend(finger(290));await settle()
  expect(api.changeConfig).not.toHaveBeenCalled()
})

it('never reverses scroll direction when dragging below the last group on an already scrolled page',async()=>{
  vi.useFakeTimers()
  const {card,query}=await mount()
  hooks.scroll.forEach(cb=>cb({scrollTop:230}));await settle()
  const scrolled = [{...boxes[0],top:-20,bottom:110},{...boxes[1],top:130,bottom:195},{...boxes[2],top:205,bottom:320}]
  query.exec.mockImplementationOnce(cb=>cb([scrolled]))
  card.props.onLongpress(finger(100));card.props.onTouchmove(finger(390));await settle()
  await vi.advanceTimersByTimeAsync(200)
  card.props.onTouchend(finger(390));await settle()
  expect(uni.pageScrollTo).not.toHaveBeenCalled()
  expect(api.changeConfig).not.toHaveBeenCalled()
})

it('uses the press origin if the longpress event has no touch and waits for measurement on a quick drop',async()=>{
  const {card,query,root}=await mount()
  let resolve!:(result:unknown)=>void
  query.exec.mockImplementationOnce(cb=>{resolve=result=>cb(result)})
  card.props.onTouchstart(finger(140))
  card.props.onLongpress({detail:{}})
  await settle()
  expect(find(root,n=>n.type==='page-meta')[0].props['page-style']).toContain('overflow:hidden')
  card.props.onTouchend({changedTouches:finger(250).touches})
  expect(api.changeConfig).not.toHaveBeenCalled()
  resolve([boxes]);await settle()
  expect(api.changeConfig).toHaveBeenCalledWith({version:7,action:'field',id:'rack',group:'干燥'})
  expect(find(root,n=>n.type==='page-meta')[0].props['page-style']).toBe('')
})

it('reloads after a conflict without replaying stale moves, and reports failed writes',async()=>{
  const {control,root}=await mount()
  api.changeConfig.mockRejectedValueOnce(new MiniRequestError('版本冲突',409))
  api.getSettings.mockResolvedValueOnce({...config,version:11})
  control('上移干燥').props.onTap();await settle()
  expect(api.getSettings).toHaveBeenCalledTimes(2)
  expect(api.changeConfig).toHaveBeenCalledTimes(1)
  expect(uni.showToast).toHaveBeenCalledWith(expect.objectContaining({title:expect.stringContaining('刷新')}))
  api.changeConfig.mockRejectedValueOnce(new Error('网络断开'))
  control('上移干燥').props.onTap();await settle()
  expect(api.changeConfig).toHaveBeenLastCalledWith({version:11,action:'move_group',id:'干燥',delta:-1})
  expect(find(root,n=>hasClass(n,'label')).map(text)).toEqual(config.groups)
  expect(text(root)).toContain('网络断开')
})

it('does not expose controls without permission, or write under a different login',async()=>{
  const {control}=await mount()
  session.token='two'
  control('上移干燥').props.onTap();await settle()
  expect(api.changeConfig).not.toHaveBeenCalled()
  unmount()
  session.permissions=[]
  const {root}=await mount()
  expect(text(root)).toContain('需要生豆维度设置权限')
  expect(api.getSettings).not.toHaveBeenCalled()
})
