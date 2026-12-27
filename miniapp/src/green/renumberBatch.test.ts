import { afterEach, expect, it, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import BatchPage from './batch.vue'
import RenumberBatch from './RenumberBatch.vue'
import BatchValue from './BatchValue.vue'
import FieldSelection from './FieldSelection.vue'
import { clientRender, renderer, settle, find, text, hasClass, type Node } from '../utils/pageRuntimeTestSupport'
import type { Batch, Config } from '../utils/greenBatch'

const mocks = vi.hoisted(() => ({
  request: vi.fn(), modal: vi.fn(), load: [] as Function[], show: [] as Function[],
  session: {token: 'one', permissions: ['green_batches.write']},
}))
vi.mock('../api/client', async importOriginal => ({
  ...await importOriginal<typeof import('../api/client')>(), miniRequest: mocks.request,
}))
vi.mock('../stores/session', () => ({useSessionStore: () => mocks.session}))
vi.mock('../utils/miniappShare', () => ({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app', () => ({
  onLoad: (fn: Function) => mocks.load.push(fn), onShow: (fn: Function) => mocks.show.push(fn),
  onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))
for (const [component, path] of [[BatchPage,'batch'],[RenumberBatch,'RenumberBatch'],[FieldSelection,'FieldSelection'],[BatchValue,'BatchValue']] as const) {
  clientRender(component, '../green/' + path + '.vue')
}
const config: Config = {
  version: 18, defaults: ['quantity'], fields: [
    {id:'quantity', group:'收果', name:'鲜果数量', kind:'number', active:true},
    {id:'rack', group:'干燥', name:'晒架号', kind:'range', active:true, multiple:true},
    {id:'records', group:'干燥', name:'干燥数据', kind:'table', active:true},
  ],
}
const before: Batch = { no:'旧B1+2-03', version: 7, display: null, values: {quantity:0,rack:['1','2']},
  issued: [{field:'text_id',kind:'text',field_name:'序列',value:'旧号'}],
}
const base = '/api/mini/employee/green'
const path = (no: string) => base + '/batches/' + encodeURIComponent(no)
const oldPath = path(before.no)
const renumber = oldPath + '/renumber'
const dispose:Function[]=[]
afterEach(() => {
  dispose.splice(0).forEach(fn => fn())
  vi.unstubAllGlobals()
})

async function open(changes:Partial<Config>={}, options:Record<string,string>={no: encodeURIComponent(before.no)}) {
  const holder={record:before}
  const issue = vi.fn().mockImplementation(async (data) => {
    holder.record={...holder.record, no:data.no || 'G01',version:8,corrections:[{
      field:'batch_no',name:'批次号',before:before.no,after:data.no||'G01',actor:'mini-employee:1:王禾',at:'2026-12-26T00:00:00Z',
    }]}
    return holder.record
  })
  const preview = vi.fn().mockResolvedValue({no:'B1+2-04'})
  mocks.load=[];mocks.show=[];mocks.session.token='one'
  mocks.modal.mockReset().mockResolvedValue({confirm:true})
  mocks.request.mockReset().mockImplementation(async (url,{data,method}) => {
    if (url === base+'/config') return {...config,...changes}
    if (url === base+'/preview') return preview(data)
    if (url === renumber) return issue(data)
    if (url === path(holder.record.no)) return method === 'PUT' ? {...holder.record,...data} : holder.record
    throw Error('unexpected request '+url)
  })
  vi.stubGlobal('uni',{showModal:mocks.modal, setNavigationBarTitle:vi.fn(),showToast:vi.fn(),navigateTo:vi.fn()})
  const root:Node={type:'root',children:[],props:{}}
  const app=renderer.createApp({setup:()=>()=>h(BatchPage)})
  app.provide(ssrContextKey,{modules:new Set()})
  app.mount(root)
  dispose.push(()=>app.unmount())
  for (const cb of mocks.load) cb(options)
  const show = async () => {for (const cb of mocks.show) await cb(); await settle()}
  await show()
  function btn(label:string) {
    const target=find(root,n=>n.props.onTap && (text(n).includes(label)||n.props['aria-label']===label)).at(-1)
    expect(target,label).toBeDefined()
    return target!
  }
  const tap = async (label:string) => {await btn(label).props.onTap({stopPropagation(){}});await settle()}
  const input = async (value:string,index=0) => {
    find(root,n=>n.type==='input')[index].props.onInput({detail:{value}});await settle()
  }
  return {root,issue,preview,btn,tap,input,show}
}

it('requires an explicit manual confirmation, then uses the returned number and version everywhere',async()=>{
  const {root,tap,input,issue,show}=await open()
  await tap('修改批次号')
  expect(text(root)).toContain('按规则重新生成')
  const next='新A_3.5+01'
  await input(' '+next+' ')
  mocks.modal.mockResolvedValueOnce({confirm:false})
  await tap('确认修改')
  expect(mocks.modal.mock.calls[0][0].content).toContain(before.no)
  expect(mocks.modal.mock.calls[0][0].content).toContain(next)
  expect(issue).not.toHaveBeenCalled()
  await tap('确认修改')
  expect(mocks.request).toHaveBeenCalledWith(renumber,{method:'POST',token:'one',data:{version:7,config_version:18,mode:'manual',no:next}})
  expect(text(root)).toContain('王禾')
  expect(text(root)).toContain('上次自动发号')
  await show()
  expect(mocks.request).toHaveBeenCalledWith(path(next),expect.objectContaining({method:'GET'}))
  await tap('打开表格')
  expect(uni.navigateTo).toHaveBeenCalledWith({url:'/green/instance?batch='+encodeURIComponent(next)+'&field=records'})
  await tap('编辑批次')
  expect(text(root)).not.toContain('修改批次号')
  await tap('保存批次')
  expect(mocks.request).toHaveBeenCalledWith(path(next),expect.objectContaining({method:'PUT',data:expect.objectContaining({version:8})}))
  expect(issue).toHaveBeenCalledTimes(1)
})

it('previews regeneration with saved values, matches text by ID, clears old text, and ignores stale previews', async()=>{
  const {root,tap,input,preview,btn}=await open({rule:[
    {field:'quantity',kind:'number'},{field:'rack',kind:'range'},
    {field:'text_id',name:'编号',kind:'text'},{field:'text_other',name:'序列',kind:'text'},
  ]})
  let finish!:Function
  preview.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve}))
  await tap('修改批次号')
  await tap('按规则重新生成')
  await vi.waitFor(()=>expect(preview).toHaveBeenCalledWith({config_version:18,values:before.values,text_values:{text_id:'旧号',text_other:''}}))
  expect(find(root,n=>n.type==='input').map(n=>n.props.value)).toEqual(['旧号',''])
  await input('')
  await input(' 乙003 ',1)
  expect(btn('确认生成').props.disabled).toBe(true)
  await vi.waitFor(()=>expect(text(root)).toContain('B1+2-04'))
  finish({no:'错误的旧预览'})
  await settle()
  expect(text(root)).not.toContain('错误的旧预览')
  await tap('确认生成')
  expect(mocks.modal.mock.calls[0][0].content).toContain('B1+2-04')
  expect(mocks.request).toHaveBeenCalledWith(renumber, {method:'POST',token:'one',
    data:{version:7,config_version:18,mode:'regenerate',inputs:{text_id:'',text_other:'乙003'}}})
})

it('offers date-based numbering if no rule exists and guards duplicate confirmation', async()=>{
  const {tap,btn,root,issue}=await open()
  await tap('修改批次号')
  await tap('按规则重新生成')
  expect(text(root)).toContain('当天')
  const submit = btn('确认生成').props.onTap
  await Promise.all([submit(),submit()])
  expect(mocks.modal).toHaveBeenCalledTimes(1)
  expect(issue).toHaveBeenCalledOnce()
  expect(issue).toHaveBeenCalledWith({version:7,config_version:18,mode:'regenerate',inputs:{}})
})

it('blocks invalid or unchanged numbers, preserves the original when a request fails and permits edits',async()=>{
  const {tap,input,root,btn,issue}=await open()
  await tap('修改批次号')
  for(const value of [' ',before.no,'-+','a/b','a b','8'.repeat(101)]) {
    await input(value)
    expect(btn('确认修改').props.disabled).toBe(true)
  }
  expect(issue).not.toHaveBeenCalled()
  issue.mockRejectedValueOnce(new Error('批次号已被占用'))
  await input('0001')
  await tap('确认修改')
  expect(text(root)).toContain('批次号已被占用')
  expect(text(root)).toContain(before.no)
  await input('0002')
  await tap('确认修改')
  expect(text(root)).toContain('0002')
  expect(text(root)).not.toContain('批次号已被占用')
})

it('does not submit across an account switch or from a new or copied draft',async()=>{
  const {tap,input,issue}=await open()
  await tap('修改批次号')
  await input('NEW')
  mocks.modal.mockImplementationOnce(async()=>{mocks.session.token='two';return {confirm:true}})
  await tap('确认修改')
  expect(issue).not.toHaveBeenCalled()
  const routes:Record<string,string>[] = [{},{copy_from:encodeURIComponent(before.no)}]
  for(const options of routes) {
    const page=await open({},options)
    expect(find(page.root,n=>hasClass(n,'renumber-open'))).toHaveLength(0)
  }
})


it('copies the active stage policy when customizing and saves null when following it again',async()=>{
  const {tap,root,issue}=await open({group_displays:{干燥:['rack']}})
  await tap('编辑批次')
  await tap('本批次展示字段')
  expect(text(root)).toContain('优先跟随当前分类')
  await tap('自定义')
  expect(find(root,n=>n.type==='checkbox').map(n=>n.props.checked)).toEqual([false,true,false])
  await tap('跟随策略')
  await tap('保存批次')
  expect(mocks.request).toHaveBeenCalledWith(oldPath,expect.objectContaining({method:'PUT',data:expect.objectContaining({display:null})}))
  expect(issue).not.toHaveBeenCalled()
})

it('allows retrying a failed preview and closes without reserving a number',async()=>{
  const {tap,btn,preview,issue,root}=await open({rule:[{field:'rack',kind:'range'}]})
  preview.mockRejectedValueOnce(new Error('无法读取预计号'))
  await tap('修改批次号')
  await tap('按规则重新生成')
  await vi.waitFor(()=>expect(text(root)).toContain('无法读取预计号'))
  expect(btn('确认生成').props.disabled).toBe(true)
  await tap('重试')
  await vi.waitFor(()=>expect(text(root)).toContain('B1+2-04'))
  await tap('取消')
  expect(text(root)).not.toContain('按规则重新生成')
  expect(issue).not.toHaveBeenCalled()
})
