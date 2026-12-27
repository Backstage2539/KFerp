import { expect, it, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import List from './list.vue'
import { clientRender, renderer, settle, find, text, hasClass, labels, type Node } from '../utils/pageRuntimeTestSupport'

const api = vi.hoisted(() => ({getConfig:vi.fn(), queryBatches:vi.fn(), sumBatches:vi.fn(), exportBatches:vi.fn(), errorText:String}))
const session=vi.hoisted(()=>({token:'T',permissions:[] as string[]}))
const hooks = vi.hoisted(()=>({ show: [] as Function[], hide: [] as Function[], bottom:vi.fn() }))
vi.mock('./api',()=>api)
vi.mock('../stores/session',()=>({useSessionStore:()=>session}))
vi.mock('../utils/miniappShare',()=>({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app',()=>({
 onReachBottom:(f: Function)=>{hooks.bottom=f as any},onShow:(f: Function)=>hooks.show.push(f),onHide:(f: Function)=>hooks.hide.push(f),
 onShareAppMessage:vi.fn(),onShareTimeline:vi.fn(),
}))
// Drive both sheet events through the actual list wrapper. The sheet has its own selection tests.
vi.mock('./LedgerFilter.vue',async()=>{
 const {h}=await import('vue')
 return {default:{props:['config','filters','quickId','criteria'],emits:['apply','close'],
   setup:(p:any,{emit}:any)=>()=>h('view',{},[
     h('button',{onTap:()=>emit('apply',{...p.filters,[p.quickId||'variety']:'萨琪姆'})},'选定'+(p.quickId||'组合')),
     h('button',{onTap:()=>emit('apply',p.filters,{stage:'加工',ranges:{fermentation:{from:'2026-12-01',to:'2026-12-31'}}})},'选择状态与区间'),
     h('button',{onTap:()=>emit('apply',{...p.filters,fermentation:'2028-02-29'},{})},'选择单日'),
     h('button',{onTap:()=>emit('close')},'关闭面板')])}}
})
clientRender(List,'../green/list.vue')
const cfg={version:1,defaults:[],quick_filters:['variety','rack','process'],tag_fields:['process','variety'],
 fields:['variety','rack','process'].map((id,i)=>({id,name:['品种','晒架号','处理法'][i],kind:id==='rack'?'range':'text',group:'加工',active:true}))}
async function mount(admin=false) {
 hooks.show=[];hooks.hide=[]
 session.token='T';session.permissions=admin?['green_batches.configure']:[]
 api.getConfig.mockReset().mockResolvedValue(cfg)
 api.queryBatches.mockReset().mockResolvedValue({rows:[],next:''})
 api.sumBatches.mockReset()
 api.exportBatches.mockReset()
 vi.stubGlobal('Document',class {});vi.stubGlobal('ShadowRoot',class {})
 vi.stubGlobal('uni',{showToast:vi.fn(),navigateTo:vi.fn(),scanCode:vi.fn().mockResolvedValue({result:'0001'})})
 const root:Node={type:'root',children:[],props:{}}
 const app=renderer.createApp({setup:()=>()=>h(List)});app.provide(ssrContextKey,{modules:new Set()});app.mount(root)
 const show=async()=>{for(const cb of hooks.show)await cb();await settle()}
 await show()
 const tap=async(label:string)=>{
   const n=find(root,n=>n.props.onTap && (text(n).trim()===label||n.props['aria-label']===label)).at(-1)
   expect(n,label+' in '+text(root)).toBeDefined()
   await n!.props.onTap({stopPropagation:vi.fn()});await settle()
 }
 const input=async(value:string)=>{
   find(root,n=>n.type==='input')[0].props.onInput({detail:{value}}); await settle()
 }
 const hide=()=>hooks.hide.forEach(cb=>cb())
 return {root,app,tap,show,hide,input}
}
it('uses configured order, applies one shortcut immediately and cancels the full panel',async()=>{
 const {root,app,tap,hide,show}=await mount()
 try{
  expect(labels(root,'quick-item')).toEqual(['品种','晒架号','处理法'])
  expect(text(root)).not.toContain('表格管理')
  await tap('品种');await tap('选定variety')
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{variety:'萨琪姆'}, {})
  expect(text(root)).toContain('没有匹配的批次')
  await tap('全部筛选');await tap('关闭面板')
  expect(api.queryBatches).toHaveBeenCalledTimes(2)
  await tap('扫一扫')
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{variety:'萨琪姆',rack:'0001'}, {})
  await tap('移除晒架号筛选')
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{variety:'萨琪姆'}, {})
  api.getConfig.mockResolvedValue({...cfg,quick_filters:[],tag_fields:[]})
  hide(); await show()
  expect(labels(root,'quick-item')).toEqual([])
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{}, {})
  expect(text(root)).toContain('暂无加工批次')
 }finally{app.unmount()}
})
it('commits only explicit search, retains sort during paging and clears all on account change',async()=>{
 const {root,app,tap,input,hide,show}=await mount()
 try{
  await input('  VB ');await tap('搜索')
  await input('pending')
  await tap('最新添加')
  expect(find(root,n=>n.type==='picker')).toHaveLength(0)
  expect(find(root,n=>hasClass(n,'sort-option'))).toHaveLength(4)
  api.queryBatches.mockResolvedValueOnce({rows:[],next:'pg2'})
  await tap('最近更新')
  expect(api.queryBatches).toHaveBeenLastCalledWith('VB','updated','desc','',{}, {})
  await hooks.bottom();await settle()
  expect(api.queryBatches).toHaveBeenLastCalledWith('VB','updated','desc','pg2',{}, {})
  await tap('清除全部查询条件')
  expect(api.queryBatches).toHaveBeenLastCalledWith('','updated','desc','',{}, {})
  await tap('扫一扫')
  hide();session.token='OTHER';await show()
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{}, {})
  expect(text(root)).not.toContain('0001')
 }finally{app.unmount()}
})
it('limits settings to maintainers, distinguishes full export and defaults to no photos',async()=>{
 for(const admin of [false,true]){
  const {root,app,tap}=await mount(admin)
  try{
   await tap('管理')
   expect(text(root)).toContain('表格管理')
   expect(text(root).includes('列表与维度设置')).toBe(admin)
   await tap('全量导出 Excel')
   expect(text(root)).toContain('全部在册批次')
   await tap('导出 Excel')
   expect(api.exportBatches).toHaveBeenCalledWith(false)
  }finally{app.unmount()}
 }
})
it('discards slower results from a prior sort and preserves a submitted keyword under an unsubmitted edit',async()=>{
 const {root,app,tap,input}=await mount()
 try{
  let release!: (list: {rows: never[]; next: string})=>void
  api.queryBatches.mockResolvedValueOnce({rows:[],next:''})
  await input('  萨琪姆  ')
  await find(root,n=>n.type==='input')[0].props.onConfirm({detail:{value:'  萨琪姆  '}})
  await input('草稿')
  api.queryBatches.mockReturnValueOnce(new Promise(resolve=>{release=resolve}))
  await tap('最新添加')
  const pending=tap('最早添加')
  await settle()
  await tap('最早添加')
  await tap('最近更新')
  release({rows:[],next:'obsolete'})
  await pending
  expect(api.queryBatches).toHaveBeenLastCalledWith('萨琪姆','updated','desc','',{}, {})
  expect(text(root)).not.toContain('加载更多')
  expect(text(root)).toContain('搜索 萨琪姆')
 }finally{app.unmount()}
})

it('opens a date shortcut with day and range selection and keeps the rack and sort', async () => {
  const { root, app, tap, hide, show } = await mount()
  try {
    api.getConfig.mockResolvedValue({
      ...cfg, quick_filters: ['fermentation', 'rack'],
      fields: [...cfg.fields, { id: 'fermentation', name: '开始发酵时间', kind: 'date', group: '加工', active: true }],
    })
    hide()
    await show()
    await tap('扫一扫')
    await tap('最新添加')
    await tap('最近更新')
    await tap('开始发酵时间')
    await tap('选择单日')
    expect(api.queryBatches).toHaveBeenLastCalledWith('', 'updated', 'desc', '', { rack: '0001', fermentation: '2028-02-29' }, {})
    expect(text(root)).toContain('开始发酵时间 2028-02-29')
    await tap('移除开始发酵时间筛选')
    expect(api.queryBatches).toHaveBeenLastCalledWith('', 'updated', 'desc', '', { rack: '0001' }, {})
  } finally { app.unmount() }
})

const moreFields = {
  ...cfg, quick_filters: ['fermentation', 'rack'],
  fields: [...cfg.fields,
    {id:'fermentation',name:'开始发酵时间',kind:'date',group:'加工',active:true},
    {id:'quantity',name:'鲜果数量',kind:'number',group:'收果',active:true},
    {id:'old',name:'停用重量',kind:'number',group:'收果',active:false},
  ],
}
it('sums over the committed query and all matching pages and keeps date and stage chips independent', async () => {
  const { app, root, tap, input, hide, show } = await mount()
  try {
    api.getConfig.mockResolvedValue(moreFields)
    hide()
    await show()
    expect(text(root)).not.toContain('统计')
    await input('批次 A')
    await tap('搜索')
    await tap('扫一扫')
    await tap('全部筛选')
    api.queryBatches.mockResolvedValueOnce({rows:[],next:'cursor2'})
    await tap('选择状态与区间')
    const criteria = {stage:'加工',ranges:{fermentation:{from:'2026-12-01',to:'2026-12-31'}}}
    expect(text(root)).toContain('当前状态 加工')
    expect(text(root)).toContain('2026-12-01 至 2026-12-31')
    expect(text(root)).toMatch(/清空筛选.*统计/)
    await hooks.bottom()
    await settle()
    expect(api.queryBatches).toHaveBeenLastCalledWith('批次 A','created','desc','cursor2',{rack:'0001'},criteria)
    await input('尚未提交')
    await tap('统计')
    expect(api.sumBatches).not.toHaveBeenCalled()
    await tap('求和')
    expect(labels(root,'sum-field')).toEqual(['鲜果数量'])
    api.sumBatches.mockResolvedValueOnce({matched:21,filled:18,total:'123456789012345.67'})
    await tap('鲜果数量')
    expect(api.sumBatches).toHaveBeenCalledWith('批次 A',{rack:'0001'},criteria,'quantity')
    expect(text(root)).toContain('123456789012345.67')
    expect(text(root)).toContain('21 个批次')
    expect(text(root)).toContain('18 个有值')
    await tap('关闭')
    await tap('移除当前状态筛选')
    expect(text(root)).not.toContain('当前状态 加工')
    expect(text(root)).toContain('2026-12-31')
    await tap('移除开始发酵时间筛选')
    expect(text(root)).toContain('0001')
    await tap('清空筛选')
    expect(text(root)).not.toContain('0001')
    expect(text(root)).toContain('批次 A')
  } finally {app.unmount()}
})
it('handles a single filter, empty numeric options, missing values, retries and late totals',async()=>{
  const {app,root,tap,hide,show}=await mount()
  try {
    await tap('扫一扫')
    await tap('统计')
    await tap('求和')
    expect(text(root)).toContain('没有可求和的数字维度')
    await tap('关闭')
    api.getConfig.mockResolvedValue(moreFields)
    hide()
    await show()
    await tap('统计')
    await tap('求和')
    api.sumBatches.mockRejectedValueOnce(new Error('稍后再试'))
    await tap('鲜果数量')
    expect(text(root)).toContain('稍后再试')
    api.sumBatches.mockResolvedValueOnce({matched:9,filled:0,total:'0'})
    await tap('重试')
    expect(text(root)).toContain('0 个有值')
    await tap('更换维度')
    let finish!: (value:object)=>void
    api.sumBatches.mockReturnValueOnce(new Promise(resolve=>{finish=resolve}))
    const pending=tap('鲜果数量')
    await settle()
    await tap('关闭')
    await tap('统计')
    finish({matched:10,filled:10,total:'987654.32'})
    await pending
    expect(text(root)).not.toContain('987654.32')
    expect(text(root)).toContain('求和')
  }finally{app.unmount()}
})
