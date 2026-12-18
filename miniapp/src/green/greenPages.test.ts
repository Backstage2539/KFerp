import { it, expect, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import Batch from './batch.vue'
import Settings from './settings.vue'
import Selection from './FieldSelection.vue'
import Value from './BatchValue.vue'
import { clientRender, renderer, settle, find, text, type Node } from '../utils/pageRuntimeTestSupport'
import { type Config } from '../utils/greenBatch'

const hooks = vi.hoisted(() => ({load: [] as Function[], show: [] as Function[]}))
const api = vi.hoisted(() => ({getConfig: vi.fn(),getSettings: vi.fn(),saveBatch: vi.fn(),changeConfig: vi.fn(),errorText: String}))
vi.mock('./api', () => api)
vi.mock('../stores/session', () => ({useSessionStore: () => ({token:'test',permissions:['green_batches.configure']})}))
vi.mock('../utils/miniappShare', () => ({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app', () => ({
 onLoad:(f: Function) => hooks.load.push(f), onShow:(f: Function) => hooks.show.push(f),
 onShareAppMessage:vi.fn(),onShareTimeline:vi.fn(),
}))
for (const [component,path] of [[Batch,'batch'],[Settings,'settings'],[Selection,'FieldSelection'],[Value,'BatchValue']] as const) {
 clientRender(component,'../green/'+path+'.vue')
}
const ids = ['farmer','plot','variety','quantity','process','yard']
const names = ['农户','地块','品种','鲜果数量','处理法','晒场号']
const config:Config = {version:1,defaults:ids.slice(0,5),fields:ids.map((id,i) => ({id,name:names[i],kind:id==='quantity'?'number':'text',group:'鲜果信息',active:true}))}
async function mount(component:any) {
 hooks.load=[];hooks.show=[]
 vi.stubGlobal('Document',class {});vi.stubGlobal('ShadowRoot',class {})
 vi.stubGlobal('uni',{setNavigationBarTitle:vi.fn(),showToast:vi.fn()})
 const root:Node={type:'root',children:[],props:{}}
 const app=renderer.createApp({setup:()=>()=>h(component)});app.provide(ssrContextKey,{modules:new Set()});app.mount(root)
 for (const cb of hooks.load) cb({})
 for (const cb of hooks.show) await cb()
 await settle()
 const tap = async (label:string) => {
  const node=find(root,n=>n.props.onTap && text(n).includes(label)).at(-1)
  expect(node,label).toBeDefined();await node!.props.onTap();await settle()
 }
 return {root,app,tap}
}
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
