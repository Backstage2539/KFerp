import { it, expect, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import List from './list.vue'
import Batch from './batch.vue'
import Settings from './settings.vue'
import TagPicker from './TagPicker.vue'
import NumberRule from './NumberRule.vue'
import Selection from './FieldSelection.vue'
import Value from './BatchValue.vue'
import { clientRender, renderer, settle, find, text, hasClass, type Node } from '../utils/pageRuntimeTestSupport'
import { type Config } from '../utils/greenBatch'

const hooks = vi.hoisted(() => ({load: [] as Function[], show: [] as Function[]}))
const api = vi.hoisted(() => ({getBatch: vi.fn(),findBatches: vi.fn(),deleteBatch: vi.fn(),findTags: vi.fn(), saveTag: vi.fn(), previewNumber: vi.fn(), getConfig: vi.fn(),getSettings: vi.fn(),saveBatch: vi.fn(),changeConfig: vi.fn(),errorText: String}))
vi.mock('./api', () => api)
vi.mock('../stores/session', () => ({useSessionStore: () => ({token:'test',permissions:['green_batches.configure']})}))
vi.mock('../utils/miniappShare', () => ({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app', () => ({
 onReachBottom:vi.fn(),onHide:vi.fn(),onLoad:(f: Function) => hooks.load.push(f), onShow:(f: Function) => hooks.show.push(f),
 onShareAppMessage:vi.fn(),onShareTimeline:vi.fn(),
}))
for (const [component,path] of [[List,'list'],[Batch,'batch'],[Settings,'settings'],[Selection,'FieldSelection'],[Value,'BatchValue'],[TagPicker,'TagPicker'],[NumberRule,'NumberRule']] as const) {
 clientRender(component,'../green/'+path+'.vue')
}
const ids = ['farmer','plot','variety','quantity','process','yard']
const names = ['农户','地块','品种','鲜果数量','处理法','晒场号']
const config:Config = {version:1,defaults:ids.slice(0,5),fields:ids.map((id,i) => ({id,name:names[i],kind:id==='quantity'?'number':'text',group:'鲜果信息',active:true}))}
async function mount(component:any, options:Record<string,string>={}) {
 hooks.load=[];hooks.show=[]
 vi.stubGlobal('Document',class {});vi.stubGlobal('ShadowRoot',class {})
 vi.stubGlobal('uni',{setNavigationBarTitle:vi.fn(),showToast:vi.fn(),navigateTo:vi.fn(),showModal:vi.fn()})
 const root:Node={type:'root',children:[],props:{}}
 const app=renderer.createApp({setup:()=>()=>h(component)});app.provide(ssrContextKey,{modules:new Set()});app.mount(root)
 for (const cb of hooks.load) cb(options)
 for (const cb of hooks.show) await cb()
 await settle()
 const tap = async (label:string) => {
  const node=find(root,n=>n.props.onTap && text(n).includes(label)).at(-1)
  expect(node,label).toBeDefined();await node!.props.onTap();await settle()
 }
 return {root,app,tap}
}
it('copies into an editable new batch and issues only on save',async()=>{
 api.getConfig.mockResolvedValue(config)
 api.getBatch.mockResolvedValue({no:'PW-08',version:8,display:['quantity','retired'],values:{quantity:0,farmer:'李禾',retired:'历史'},issued:[{field:'plot'}]})
 api.saveBatch.mockClear().mockResolvedValue({no:'PW-09',version:1,display:['quantity'],values:{quantity:2,farmer:'李禾'}})
 const {root,app,tap}=await mount(Batch,{copy_from:'PW-08'})
 try {
  expect(api.getBatch).toHaveBeenCalledWith('PW-08')
  expect(api.saveBatch).not.toHaveBeenCalled()
  expect(text(root)).toContain('复制批次')
  const input=find(root,n=>n.props.placeholder==='填写鲜果数量')[0]
  expect(input.props.value).toBe('0')
  await input.props.onInput({detail:{value:'2'}})
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('',expect.objectContaining({version:0,copy_from:'PW-08',display:['quantity'],values:{quantity:2,farmer:'李禾'}}))
  expect(text(root)).toContain('PW-09')
 } finally {app.unmount()}
})
it('swipes a single card and confirms the exact batch before deleting',async()=>{
 const rows=['PW-01','PW-02'].map(no=>({no,version:4,display:[],values:{}}))
 api.getConfig.mockResolvedValue(config)
 api.findBatches.mockResolvedValue(rows)
 api.deleteBatch.mockReset()
 const {root,app}=await mount(List)
 const card=(index:number)=>find(root,n=>hasClass(n,'swipe-card'))[index]
 const action=(label:string)=>find(root,n=>n.type==='button' && text(n)===label)[0]
 async function event(target:Node,type:'Touchstart'|'Touchmove'|'Touchend'|'Touchcancel'|'Tap',x=315,y=100) {
  const point={clientX:x,clientY:y}
  const data={type:type.toLowerCase(),target:{dataset:{action:target.props['data-action']}},
   touches:type==='Touchend'?[]:[point],changedTouches:[point]}
  for(let node:Node|undefined=target;node;node=node.parent) {
   if(node.props['on'+type]) { await node.props['on'+type](data); break }
  }
  await settle()
 }
 async function swipe(index:number,x:number,y:number) {
  const target=card(index)
  await event(target,'Touchstart',350,100)
  await event(target,'Touchmove',x,y)
  await event(target,'Touchend',x,y)
 }
 async function press(target:Node) {
  await event(target,'Touchstart');await event(target,'Touchend');await event(target,'Tap')
 }
 try {
  await swipe(0,348,10)
  expect(text(root)).not.toContain('删除')
  await swipe(0,305,101)
  // WeChat may deliver the swipe's trailing tap to the newly exposed button.
  vi.mocked(uni.showModal).mockResolvedValue({confirm:false,cancel:true} as any)
  await event(action('删除'),'Tap')
  expect(uni.showModal).not.toHaveBeenCalled()
  await event(action('复制'),'Tap')
  expect(uni.navigateTo).not.toHaveBeenCalled()
  await event(action('删除'),'Touchstart')
  await event(action('删除'),'Touchcancel')
  await event(action('删除'),'Tap')
  expect(uni.showModal).not.toHaveBeenCalled()
  await event(action('复制'),'Touchstart')
  await event(action('删除'),'Touchend')
  await event(action('删除'),'Tap')
  expect(uni.showModal).not.toHaveBeenCalled()
  await press(action('复制'))
  expect(uni.navigateTo).toHaveBeenCalledWith({url:'/green/batch?copy_from=PW-01'})
  await swipe(1,180,99)
  await swipe(0,300,99)
  expect(find(root,n=>n.type==='button' && text(n)==='删除')).toHaveLength(1)
  await press(action('删除'))
  expect(uni.showModal).toHaveBeenCalledTimes(1)
  expect(api.deleteBatch).not.toHaveBeenCalled()
  await swipe(1,210,99)
  vi.mocked(uni.showModal).mockResolvedValueOnce({confirm:true,cancel:false} as any)
  api.findBatches.mockResolvedValueOnce(rows.slice(0,1))
  await press(action('删除'))
  expect(uni.showModal).toHaveBeenLastCalledWith(expect.objectContaining({content:expect.stringContaining('PW-02')}))
  expect(api.deleteBatch).toHaveBeenCalledTimes(1)
  expect(api.deleteBatch).toHaveBeenCalledWith('PW-02',4)
  expect(text(root)).not.toContain('PW-02')
  await press(card(0))
  expect(uni.navigateTo).toHaveBeenLastCalledWith({url:'/green/batch?no=PW-01'})
 } finally {app.unmount()}
})
it('fills the new-batch form, selects a custom subset and saves zero quantity',async()=>{
 api.getConfig.mockResolvedValue(config)
 api.saveBatch.mockImplementation(async(_,cmd)=>({...cmd,no:'GB-20261218-0001',version:1}))
 const {root,app,tap}=await mount(Batch)
 try {
  const input=find(root,n=>n.props.placeholder==='填写鲜果数量')[0]
  await input.props.onInput({detail:{value:'0'}})
  await tap('本批次展示字段');await tap('自定义');await tap('农户');await tap('晒场号')
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('',expect.objectContaining({values:{quantity:0},display:['plot','variety','quantity','process','yard']}))
  expect(text(root)).toContain('GB-20261218-0001');expect(text(root)).toContain('0 kg')
 } finally {app.unmount()}
})
it('adds a numbered tag during entry and saves the previewed combination',async()=>{
 const rule = [{field:'process',code:'P'}]
 api.getConfig.mockResolvedValue({...config,tag_fields:['process'],rule})
 api.findTags.mockResolvedValue([])
 api.saveTag.mockResolvedValue({id:1,name:'蜜处理',code:'H'})
 api.previewNumber.mockResolvedValue({no:'PH-01'})
 api.saveBatch.mockImplementation(async(_,cmd)=>({...cmd,no:'PH-01',version:1,issued:[{field:'process',field_name:'处理法',code:'P',tag:{id:1,name:'蜜处理',code:'H'}}]}))
 const {root,app,tap}=await mount(Batch)
 const input = async (placeholder:string,value:string) => {
  const node=find(root,n=>n.props.placeholder===placeholder)[0]
  node.props['onUpdate:modelValue'](value);await settle()
 }
 try {
  expect(text(root)).toContain('编号必填：处理法')
  await tap('选择标签');await input('搜索或输入新标签','蜜处理')
  await vi.waitFor(()=>expect(text(root)).toContain('新增「蜜处理」'))
  await tap('新增「蜜处理」');await input('标签代表值，如 W','H');await tap('保存并选用')
  expect(api.saveTag).toHaveBeenCalledWith('process','蜜处理','H',false,'')
  await vi.waitFor(()=>expect(text(root)).toContain('预计批次号　PH-01'))
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenLastCalledWith('',expect.objectContaining({values:{process:'蜜处理'},config_version:1}))
  expect(text(root)).toContain('发号时的标签')
 } finally {app.unmount()}
})
it('sets the default numbering rule and previews a selected tag in settings',async()=>{
 api.getSettings.mockResolvedValue({...config,tag_fields:['process']})
 api.findTags.mockResolvedValue([{id:1,name:'水洗',code:'W'}])
 api.changeConfig.mockResolvedValue({...config,tag_fields:['process'],rule:[{field:'process',code:'P'}],version:2})
 const {root,app,tap}=await mount(Settings)
 try {
  await tap('批次号管理')
  const picker=find(root,n=>n.type==='picker')[0]
  picker.props.onChange({detail:{value:'0'}});await settle()
  const input=find(root,n=>n.props.placeholder==='维度代表值，如 P')[0]
  input.props['onUpdate:modelValue']('P');await settle()
  await tap('选择或维护标签')
  await vi.waitFor(()=>expect(text(root)).toContain('水洗 W'))
  await tap('水洗 W')
  expect(text(root)).toContain('编号样例　PW-01')
  await tap('保存默认规则')
  expect(api.changeConfig).toHaveBeenLastCalledWith({action:'rule',rule:[{field:'process',code:'P'}],version:1})
 } finally {app.unmount()}
})
it('enforces five default fields and saves an explicit empty default',async()=>{
 api.getSettings.mockResolvedValue(config)
 api.changeConfig.mockResolvedValue({...config,version:2,defaults:[]})
 const {root,app,tap}=await mount(Settings)
 try {
  await tap('晒场号');expect(text(root)).toContain('5/5')
  for (const name of names.slice(0,5)) await tap(name)
  expect(text(root)).toContain('0/5');await tap('保存默认展示字段')
  expect(api.changeConfig).toHaveBeenCalledWith({action:'defaults',fields:[],version:1})
 } finally {app.unmount()}
})
