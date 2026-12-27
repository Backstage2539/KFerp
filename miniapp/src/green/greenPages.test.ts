import { it, expect, vi } from 'vitest'
import { h, ssrContextKey } from 'vue'
import InstancePage from './instance.vue'
import RecordGrid from './RecordGrid.vue'
import TableRowEditor from './TableRowEditor.vue'
import {registerTableDraft,lookupTableDraft,draftPayload,type LocalTable} from './records'
import List from './list.vue'
import MilestoneTrack from './MilestoneTrack.vue'
import Batch from './batch.vue'
import CardEditor from './CardEditor.vue'
import DimensionSettings from './DimensionSettings.vue'
import Settings from './settings.vue'
import TagPicker from './TagPicker.vue'
import NumberRule from './NumberRule.vue'
import Selection from './FieldSelection.vue'
import Value from './BatchValue.vue'
import { clientRender, renderer, settle, find, text, hasClass, type Node } from '../utils/pageRuntimeTestSupport'
import { localTime, type Config } from '../utils/greenBatch'

const hooks = vi.hoisted(() => ({load: [] as Function[], show: [] as Function[]}))
const api = vi.hoisted(() => ({choosePhotos:vi.fn(),request:vi.fn(),getBatch: vi.fn(), downloadPhoto: vi.fn(), findBatches: vi.fn(),queryBatches:vi.fn(),deleteBatch: vi.fn(),findTags: vi.fn(), saveTag: vi.fn(), previewNumber: vi.fn(), getConfig: vi.fn(),getSettings: vi.fn(),saveBatch: vi.fn(),changeConfig: vi.fn(),errorText: String}))
vi.mock('./api', () => api)
vi.mock('../stores/session', () => ({useSessionStore: () => ({token:'test',employeeName:'王禾',permissions:['green_batches.configure']})}))
vi.mock('../utils/miniappShare', () => ({defaultMiniappShare:vi.fn(),defaultMiniappTimelineShare:vi.fn(),refreshMiniappShareMenu:vi.fn()}))
vi.mock('@dcloudio/uni-app', () => ({
 onReachBottom:vi.fn(),onPageScroll:vi.fn(),onHide:vi.fn(),onLoad:(f: Function) => hooks.load.push(f), onShow:(f: Function) => hooks.show.push(f),
 onShareAppMessage:vi.fn(),onShareTimeline:vi.fn(),
}))
for (const [component,path] of [[InstancePage,'instance'],[RecordGrid,'RecordGrid'],[TableRowEditor,'TableRowEditor'],[List,'list'],[MilestoneTrack,'MilestoneTrack'],[Batch,'batch'],[Settings,'settings'],[CardEditor,'CardEditor'],[DimensionSettings,'DimensionSettings'],[Selection,'FieldSelection'],[Value,'BatchValue'],[TagPicker,'TagPicker'],[NumberRule,'NumberRule']] as const) {
 clientRender(component,'../green/'+path+'.vue')
}
const ids = ['farmer','plot','variety','quantity','process','yard']
const names = ['农户','地块','品种','鲜果数量','处理法','晒场号']
const config:Config = {version:1,defaults:ids.slice(0,5),fields:ids.map((id,i) => ({id,name:names[i],code:id==='process'?'P':'X'+i,kind:id==='quantity'?'number':'text',group:'鲜果信息',active:true}))}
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
  const node=find(root,n=>n.props.onTap && (text(n).includes(label)||n.props['aria-label']===label)).at(-1)
  expect(node,label).toBeDefined();await node!.props.onTap();await settle()
 }
 return {root,app,tap}
}
function headerAction(root:Node, label:string) {
 const actions=find(root,n=>n.type==='button' && ['编辑批次','保存批次'].includes(text(n)))
 expect(actions.map(text)).toEqual([label])
 expect(hasClass(actions[0].parent!,'batch-heading')).toBe(true)
 return actions[0]
}
function lastSection(root:Node) {
 return text(find(root,n=>hasClass(n,'section')).at(-1)!)
}
it('edits the batch note and appends and removes individual gallery photos',async()=>{
 const photo={id:'photo',kind:'image',name:'入库照片',group:'入库记录',active:true,multiple:true}
 const prior={no:'GB-01',version:1,display:null,note:'摊薄翻晒',values:{photo:'first'}}
 api.getConfig.mockResolvedValue({...config,fields:[photo]})
 api.getBatch.mockResolvedValue(prior)
 api.saveBatch.mockResolvedValue({...prior,note:'晚班复查',values:{photo:['second','third']}})
 api.downloadPhoto.mockImplementation(async(id:string)=>'wxfile://'+id)
 api.choosePhotos.mockImplementation(async(count:number,uploaded:Function)=>{expect(count).toBe(9);uploaded({id:'second'});uploaded({id:'third'})})
 const {root,app,tap}=await mount(Batch,{no:'GB-01'})
 try{
  headerAction(root,'编辑批次')
  expect(text(root)).toContain('摊薄翻晒')
  await tap('编辑批次')
  const note=find(root,n=>n.type==='textarea')[0]
  expect(note.props.value).toBe('摊薄翻晒')
  note.props.onInput({detail:{value:'晚班复查'}})
  await tap('入库照片');await tap('添加照片')
  const remove=find(root,n=>n.props['aria-label']==='移除第1张照片')[0]
  expect(remove).toBeDefined()
  await remove.props.onTap({stopPropagation(){}});await settle()
  await tap('保存卡片');await tap('保存批次')
  expect(api.saveBatch).toHaveBeenLastCalledWith('GB-01',expect.objectContaining({note:'晚班复查',values:{photo:['second','third']}}))
  expect(find(root,n=>n.type==='image').map(n=>n.props.src)).toEqual(['wxfile://second','wxfile://third'])
 }finally{app.unmount()}
})
it('copies into an editable new batch and issues only on save',async()=>{
 api.getConfig.mockResolvedValue(config)
 api.getBatch.mockResolvedValue({no:'PW-08',version:8,display:['quantity','retired'],values:{quantity:0,farmer:'李禾',retired:'历史'},issued:[{field:'plot'}]})
 api.saveBatch.mockClear().mockResolvedValue({no:'PW-09',version:1,display:['quantity'],values:{quantity:2,farmer:'李禾'}})
 const {root,app,tap}=await mount(Batch,{copy_from:'PW-08'})
 try {
  expect(api.getBatch).toHaveBeenCalledWith('PW-08')
  expect(api.saveBatch).not.toHaveBeenCalled()
  expect(uni.setNavigationBarTitle).toHaveBeenCalledWith({title:'复制批次'})
  expect(text(root)).toContain('复制自 PW-08')
  expect(text(root)).not.toContain('批次号自定义文本')
  await tap('鲜果数量')
  const input=find(root,n=>n.props.placeholder==='填写鲜果数量')[0]
  expect(input.props.value).toBe('0')
  await input.props.onInput({detail:{value:'2'}});await tap('保存卡片')
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('',expect.objectContaining({version:0,copy_from:'PW-08',display:['quantity'],values:{quantity:2,farmer:'李禾'}}))
  expect(text(root)).toContain('PW-09')
 } finally {app.unmount()}
})
it('accepts optional named text and fruit date for numbering and previews their actual inputs',async()=>{
 const fields=[...config.fields,{id:'fruit_date',name:'鲜果日期',kind:'text',group:'鲜果信息',active:true}]
 const rule=[{kind:'date',field:'fruit_date',format:'MD'},{kind:'text',field:'text_1',name:'编号'}]
 api.getConfig.mockResolvedValue({...config,fields,rule})
 api.previewNumber.mockReset().mockResolvedValue({no:'1218-田007-01'})
 api.saveBatch.mockClear().mockImplementation(async(_,cmd)=>({...cmd,no:'1218-田007-01',version:1,issued:[
  {kind:'date',field:'fruit_date',field_name:'鲜果日期',value:'2026-12-18',segment:'1218'},
  {kind:'text',field:'text_1',field_name:'编号',value:'田007',segment:'田007'},
 ]}))
 const {root,app,tap}=await mount(Batch)
 try {
  await tap('本批次展示字段')
  expect(lastSection(root)).toContain('批次号自定义文本')
  expect(text(root)).not.toContain('新建批次')
  expect(headerAction(root,'保存批次').props.disabled).toBe(true)
  await vi.waitFor(()=>expect(api.previewNumber).toHaveBeenCalledWith(1,{},{ }))
  find(root,n=>n.type==='picker' && n.props.mode==='date')[0].props.onChange({detail:{value:'2026-12-18'}})
  await settle()
  const input=find(root,n=>n.props.placeholder==='填写编号')[0]
  input.props.onInput({detail:{value:'田007'}})
  await vi.waitFor(()=>expect(text(root)).toContain('预计批次号　1218-田007-01'))
  expect(headerAction(root,'保存批次').props.disabled).toBe(false)
  expect(api.previewNumber).toHaveBeenCalledWith(1,{fruit_date:'2026-12-18'},{text_1:'田007'})
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('',expect.objectContaining({values:{fruit_date:'2026-12-18'},text_values:{text_1:'田007'}}))
  expect(text(root)).toContain('编号 · 田007')
  headerAction(root,'编辑批次')
  await tap('编辑批次')
  headerAction(root,'保存批次')
  expect(text(root)).not.toContain('批次号自定义文本')
 } finally {app.unmount()}
})
it('opens every filled detail field and historical text regardless of the list override',async()=>{
 const fields=[...config.fields,
  {id:'retired',name:'旧地名',kind:'text',group:'历史',active:false},
  {id:'photo',name:'入库照片',kind:'image',group:'入库',active:true},
  {id:'links',name:'关联批次',kind:'link',group:'入库',active:true}]
 api.getConfig.mockResolvedValue({...config,fields,rule:[]})
 const no='旧A-007-03'
 api.getBatch.mockResolvedValue({no,version:2,display:[],values:{farmer:'李禾',plot:'南坡',variety:'黄波旁',process:'水洗',quantity:0,retired:'大地块',photo:'photo-id',links:['田2-01','GB-01']},issued:[
  {kind:'text',field:'text_1',field_name:'采收编号',value:'007',segment:'007'}]})
 api.downloadPhoto.mockResolvedValue('wxfile://saved-photo')
 const {root,app,tap}=await mount(Batch,{no:encodeURIComponent(no)})
 try {
  expect(api.getBatch).toHaveBeenLastCalledWith(no)
  for(const value of ['李禾','南坡','黄波旁','水洗','0 kg','旧地名（历史）','大地块','入库照片','田2-01','GB-01','采收编号 · 007']) expect(text(root)).toContain(value)
  expect(text(root)).not.toContain('晒场号')
  expect(find(root,n=>n.type==='image' && n.props.src==='wxfile://saved-photo')).toHaveLength(1)
  const link=find(root,n=>text(n).includes('田2-01') && hasClass(n,'batch-link'))[0]
  link.props.onTap({stopPropagation:()=>{}})
  expect(uni.navigateTo).toHaveBeenCalledWith({url:'/green/batch?no='+encodeURIComponent('田2-01')})
  await tap('编辑批次')
  expect(find(root,n=>n.props.placeholder==='填写采收编号')).toHaveLength(0)
 } finally {app.unmount()}
})
it('copies only matching named text IDs from the source issuance',async()=>{
 const no='旧-02'
 api.getConfig.mockResolvedValue({...config,rule:[{kind:'text',field:'same',name:'现名'},{kind:'text',field:'fresh',name:'同名旧项'}]})
 api.getBatch.mockResolvedValue({no,version:1,values:{},display:null,issued:[
  {kind:'text',field:'same',field_name:'原名',value:'00a',segment:'00a'},
  {kind:'text',field:'obsolete',field_name:'同名旧项',value:'旧',segment:'旧'}]})
 const {root,app}=await mount(Batch,{copy_from:encodeURIComponent(no)})
 try {
  expect(api.getBatch).toHaveBeenLastCalledWith(no)
  expect(lastSection(root)).toContain('批次号自定义文本')
  expect(find(root,n=>n.props.placeholder==='填写现名')[0].props.value).toBe('00a')
  expect(find(root,n=>n.props.placeholder==='填写同名旧项')[0].props.value || '').toBe('')
  expect(text(root)).not.toContain('必填')
 } finally {app.unmount()}
})
it('refreshes the same batch milestone on return from settings without changing its number or date',async()=>{
 const rack={id:'rack',kind:'range',name:'晒架号',active:true,group:'加工'}
 const process={...config.fields[4],group:'加工'}
 const groups=['鲜果信息','加工','干燥']
 const row={no:'B1-01',updated_at:'2026-12-18T10:00:00Z',version:4,display:['farmer'],values:{farmer:'王禾',rack:['0001']}}
 api.getConfig.mockResolvedValue({...config,groups,fields:[config.fields[0],process,rack]})
 api.queryBatches.mockResolvedValue({rows:[row],next:''})
 const {root,app}=await mount(List)
 const nodes=()=>find(root,n=>hasClass(n,'milestone-node'))
 try {
  expect(nodes().map(text)).toEqual(['鲜果信息','加工'])
  expect(text(root)).toMatch(/B1-01.*最后更新.*鲜果信息.*加工.*王禾/s)
  expect(text(root)).not.toContain('0001')
  api.getConfig.mockResolvedValue({...config,version:2,groups,fields:[config.fields[0],process,{...rack,group:'干燥'}]})
  for (const show of hooks.show) await show()
  await settle()
  expect(nodes().map(text)).toEqual(groups)
  expect(nodes().map(n=>hasClass(n,'milestone-filled'))).toEqual([true,false,true])
  expect(hasClass(nodes()[2],'milestone-current')).toBe(true)
  expect(text(root)).toContain('B1-01')
  expect(text(root)).toContain(localTime(row.updated_at))
 } finally {app.unmount()}
})
it('uses the visible milestone for each inherited card while leaving batch overrides intact on refresh',async()=>{
 const record={id:'data',kind:'table',name:'记录',active:true,group:'发酵'}
 const fields=[...config.fields,record]
 const base={...config,fields,groups:['鲜果信息','发酵'],defaults:['farmer'],group_displays:{发酵:['variety']}}
 const fresh={no:'V1',version:1,display:null,values:{farmer:'王禾',variety:'黄波旁',quantity:0},table_fields:['data']}
 const ferment={...fresh,no:'V2',filled_table_fields:['data']}
 const rows=[fresh,ferment,{...ferment,no:'V3',display:['quantity']},{...ferment,no:'V4',display:[]}]
 api.getConfig.mockResolvedValue(base)
 api.queryBatches.mockResolvedValue({rows,next:''})
 const {root,app}=await mount(List)
 const cards=()=>find(root,n=>hasClass(n,'swipe-card')).map(card=>find(card,n=>hasClass(n,'card-name')).map(text))
 try {
  expect(cards()).toEqual([['农户'],['品种'],['鲜果数量'],[]])
  api.getConfig.mockResolvedValue({...base,version:2,groups:['发酵','鲜果信息']})
  for (const show of hooks.show) await show()
  await settle()
  expect(cards()).toEqual([['农户'],['农户'],['鲜果数量'],[]])
 } finally {app.unmount()}
})
it('swipes a single card and confirms the exact batch before deleting',async()=>{
 const rows=['PW-01','PW-02'].map(no=>({no,version:4,display:[],values:{}}))
 api.getConfig.mockResolvedValue(config)
 api.queryBatches.mockResolvedValue({rows,next:""})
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
  api.queryBatches.mockResolvedValueOnce({rows:rows.slice(0,1),next:""})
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
  await tap('鲜果数量')
  const input=find(root,n=>n.props.placeholder==='填写鲜果数量')[0]
  await input.props.onInput({detail:{value:'0'}});await tap('保存卡片')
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
  await tap('处理法');await input('搜索或输入新标签','蜜处理')
  await vi.waitFor(()=>expect(find(root,n=>n.props.placeholder==='标签代表值，如 W')).toHaveLength(1))
  await input('标签代表值，如 W','H');await tap('确定新增')
  expect(api.saveTag).toHaveBeenCalledWith('process','蜜处理','H',false,'')
  await vi.waitFor(()=>expect(text(root)).toContain('预计批次号　PH-01'))
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenLastCalledWith('',expect.objectContaining({values:{process:'蜜处理'},config_version:1}))
  expect(text(root)).toContain('发号时的编号明细')
 } finally {app.unmount()}
})
it('applies a candidate to the batch draft with a single tap',async()=>{
 api.getConfig.mockResolvedValue({...config,tag_fields:['process']})
 api.getBatch.mockResolvedValue({no:'PW-01',version:1,values:{process:'水洗'},display:null})
 api.findTags.mockResolvedValue([{id:2,name:'日晒',code:'S'}]);api.saveBatch.mockClear()
 const {root,app,tap}=await mount(Batch,{no:'PW-01'})
 try{
  await tap('编辑批次');await tap('处理法')
  await vi.waitFor(()=>expect(text(root)).toContain('日晒'))
  await tap('日晒')
  expect(text(root)).not.toContain('确定新增');expect(text(root)).toContain('日晒')
  expect(api.saveBatch).not.toHaveBeenCalled()
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('PW-01',expect.objectContaining({values:{process:'日晒'}}))
 }finally{app.unmount()}
})
it('opens the batch and field instance while preserving historical values',async()=>{
 api.getConfig.mockResolvedValue({...config,fields:config.fields.map(f=>f.id==='yard'?{...f,kind:'table',legacy_kind:'text'}:f)})
 api.getBatch.mockResolvedValue({no:'PW-01',version:1,values:{yard:'棚一'},display:[]})
 const {root,app,tap}=await mount(Batch,{no:'PW-01'})
 try{
  expect(text(root)).toContain('历史值');expect(text(root)).toContain('棚一')
  const button=find(root,n=>n.props.onTap && text(n).includes('打开表格')).at(-1)!
  button.props.onTap({stopPropagation(){}})
  expect(uni.navigateTo).toHaveBeenCalledWith({url:'/green/instance?batch=PW-01&field=yard'})
 }finally{app.unmount()}
})
it('uses configured group order for detail, edit and creation while retaining historical values',async()=>{
 const fields=[config.fields[0],{...config.fields[3],group:'称重'},{...config.fields[4],active:false,group:'旧分类'}]
 api.getConfig.mockResolvedValue({...config,groups:['称重','空分类','鲜果信息'],fields})
 api.getBatch.mockResolvedValue({no:'GB-1',version:1,display:[],values:{farmer:'王禾',quantity:0,process:'日晒'}})
 const {root,app,tap}=await mount(Batch,{no:'GB-1'})
 try {
  expect(text(root)).toMatch(/称重.*鲜果信息.*旧分类.*日晒/s)
  expect(text(root)).not.toContain('空分类')
  await tap('编辑批次')
  expect(text(root)).toMatch(/称重.*鲜果信息/s)
  expect(text(root)).not.toContain('旧分类')
 } finally {app.unmount()}
 const create=await mount(Batch)
 try {
  expect(text(create.root)).toMatch(/称重.*鲜果信息/s)
  expect(text(create.root)).not.toContain('空分类')
 } finally {create.app.unmount()}
})
it('orders the numbering chooser by group without modifying existing rule parts',async()=>{
 const fields=[config.fields[4],{...config.fields[3],group:'称重'}]
 const rule=[{field:'process',code:'P'},{field:'quantity',kind:'number',code:'Q'}]
 api.getSettings.mockResolvedValue({...config,groups:['称重','鲜果信息'],fields,rule,tag_fields:['process']})
 const {app,tap}=await mount(Settings)
 try {
  await tap('批次号管理')
  await tap('选择编号维度')
  const opts=vi.mocked(uni.navigateTo).mock.lastCall?.[0]!
  const emit=vi.fn()
  opts.success!({eventChannel:{emit}} as unknown as Parameters<NonNullable<typeof opts.success>>[0])
  expect(emit).toHaveBeenCalledWith('choices',{fields:[fields[1],fields[0]],selected:['process','quantity']})
 } finally {app.unmount()}
})
it('orders required rule parts without choosing default business values',async()=>{
 api.getSettings.mockResolvedValue({...config,fields:[...config.fields,{id:'fruit_date',name:'鲜果日期',kind:'text',group:'鲜果信息',active:true}],tag_fields:['process']})
 api.changeConfig.mockResolvedValue({...config,version:2})
 const {root,app,tap}=await mount(Settings)
 try {
  await tap('批次号管理')
  const choose = async (id:string) => {
   await tap('选择编号维度')
   const opts=vi.mocked(uni.navigateTo).mock.lastCall?.[0]!
   expect(opts.url).toBe('/green/rule-fields')
   opts.events!.selectField(id)
   for(const cb of hooks.show)await cb()
   await settle()
  }
  expect(text(root)).not.toContain('添加鲜果日期')
  await choose('process')
  expect(text(root)).not.toContain('选择或维护标签')
  await tap('添加自定义文本')
  const name=find(root,n=>n.props.placeholder==='名称，如 编号')[0]
  name.props['onUpdate:modelValue']('编号');await settle()
  await choose('fruit_date')
  const dates=find(root,n=>n.type==='checkbox-group')[0]
  dates.props.onChange({detail:{value:['D','M']}});await settle()
  await tap('上移')
  await tap('保存默认规则')
  expect(api.changeConfig).toHaveBeenLastCalledWith({action:'rule',version:1,rule:[
   {field:'process',code:'P'},
   {kind:'date',field:'fruit_date',format:'MD'},
   {kind:'text',field:expect.stringMatching(/^text_[a-z0-9_]+$/),name:'编号'},
  ]})
 } finally {app.unmount()}
})
it('allows a sixth default field and saves an explicit empty default',async()=>{
 api.getSettings.mockResolvedValue(config)
 api.changeConfig.mockResolvedValue({...config,version:2,defaults:[]})
 const {root,app,tap}=await mount(Settings)
 try {
  await tap('晒场号');expect(text(root)).toContain('6/10')
  for (const name of names) await tap(name)
  expect(text(root)).toContain('0/10');await tap('保存默认展示字段')
  expect(api.changeConfig).toHaveBeenCalledWith({action:'defaults',fields:[],version:1})
 } finally {app.unmount()}
})

it('copies an exact rack candidate and shows an unmatched historical value without assigning it',async()=>{
 const fields=[...config.fields,{id:'rack',name:'晒架号',kind:'range',min:1,max:100,group:'加工',active:true}]
 api.getConfig.mockResolvedValue({...config,fields,rule:[]})
 api.findTags.mockResolvedValue([{id:6,name:'2f',code:''}])
 for(const [raw,hint] of [['032',true],['2f',false],['32',false]] as const){
  api.getBatch.mockResolvedValue({no:'旧号',version:1,values:{rack:raw},display:[]})
  api.saveBatch.mockResolvedValue({no:'新号',values:{},display:[],version:1})
  const {app,tap,root}=await mount(Batch,{copy_from:'旧号'})
  try {
   expect(text(root).includes('待选择')).toBe(hint)
   if(hint) expect(text(root)).toContain('032')
   await tap('保存批次')
   expect(api.saveBatch).toHaveBeenLastCalledWith('',expect.objectContaining({values:hint?{}:{rack:raw}}))
  } finally {app.unmount()}
 }
})

it('creates a single calendar date dimension in the selected category', async () => {
 const ferment = {id:'ferment_start', name:'开始发酵时间', kind:'date', group:'发酵', code:'FS', active:true}
 api.getSettings.mockResolvedValue({...config, groups:['发酵'], fields:[ferment]})
 api.changeConfig.mockResolvedValue({...config, version:2})
 const {app,root,tap} = await mount(Settings)
 try {
  await tap('维度管理')
  await tap('添加维度')
  const picker = find(root,n=>n.type==='picker' && text(n).includes('数据类型'))[0]
  expect(picker.props.range).toContain('时间')
  picker.props.onChange({detail:{value:picker.props.range.indexOf('时间')}})
  find(root,n=>n.props.placeholder==='维度名称')[0].props['onUpdate:modelValue']('开始发酵时间')
  find(root,n=>n.props.placeholder==='字母或数字，如 B')[0].props['onUpdate:modelValue']('FS')
  await settle()
  expect(text(root)).not.toContain('允许多选')
  await tap('保存维度')
  expect(api.changeConfig).toHaveBeenLastCalledWith(expect.objectContaining({action:'add',kind:'date',group:'发酵',name:'开始发酵时间',code:'FS',multiple:false}))
 } finally { app.unmount() }
})

it('edits a calendar date directly on the batch card and clears the draft independently', async () => {
 const ferment = {id:'ferment_start', name:'开始发酵时间', kind:'date', group:'发酵', code:'FS', active:true}
 const prior = {no:'GB-01',version:1,display:null,values:{ferment_start:'2028-02-28'}}
 api.getConfig.mockResolvedValue({...config,fields:[ferment]})
 api.getBatch.mockResolvedValue(prior)
 api.saveBatch.mockClear().mockImplementation(async (_no, cmd)=>({...prior,...cmd,version:2}))
 api.findTags.mockClear()
 const {app,root,tap} = await mount(Batch,{no:'GB-01'})
 try {
  expect(text(root)).toContain('2028-02-28')
  await tap('编辑批次')
  const datePicker = () => find(root,n=>n.type==='picker' && n.props.mode==='date')[0]
  expect(datePicker()?.props.value).toBe('2028-02-28')
  datePicker().props.onChange({detail:{value:'2028-02-29'}})
  await settle()
  expect(text(datePicker())).toContain('2028-02-29')
  expect(api.saveBatch).not.toHaveBeenCalled()
  await tap('清除开始发酵时间')
  expect(text(datePicker())).toContain('选择日期')
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenLastCalledWith('GB-01',expect.objectContaining({values:{}}))
  expect(api.findTags).not.toHaveBeenCalled()
 } finally { app.unmount() }
})

it('uses a custom date field and its own code in the numbering rule', async () => {
 const ferment = {id:'ferment_start', name:'开始发酵时间', kind:'date', group:'发酵', code:'FS', active:true}
 api.getSettings.mockResolvedValue({...config,fields:[ferment]})
 api.changeConfig.mockResolvedValue({...config,version:2})
 const {root,app,tap} = await mount(Settings)
 try {
  await tap('批次号管理')
  await tap('选择编号维度')
  const opts = vi.mocked(uni.navigateTo).mock.lastCall?.[0]!
  opts.events!.selectField(ferment.id)
  await settle()
  expect(text(root)).toContain('FS260307')
  await tap('保存默认规则')
  expect(api.changeConfig).toHaveBeenLastCalledWith({action:'rule',version:1,rule:[{kind:'date',field:ferment.id,format:'YMD'}]})
 } finally { app.unmount() }
})

it('maintains group, bounds and card color in dimension settings',async()=>{
 const rack={id:'rack',name:'晒架号',code:'B',group:'加工',active:true,color:'#DBE5C5',kind:'range',min:1,max:100}
 api.getSettings.mockResolvedValue({...config,groups:['加工','入库'],fields:[rack]})
 api.changeConfig.mockImplementation(async cmd=>({...config,version:2,fields:[{...rack,...cmd}]}))
 const {app,root,tap}=await mount(Settings)
 try{
  await tap('维度管理');await tap('晒架号')
  const group=find(root,n=>n.type==='picker')[0]
  group.props.onChange({detail:{value:'1'}})
  find(root,n=>n.props.placeholder==='#DAECDC')[0].props['onUpdate:modelValue']('#44CCAA')
  await tap('保存维度')
  expect(api.changeConfig).toHaveBeenLastCalledWith(expect.objectContaining({action:'field',id:'rack',group:'入库',min:1,max:100,color:'#44CCAA'}))
 }finally{app.unmount()}
})
it('keeps new-batch readings in the owning draft and requires consent to replace its template',async()=>{
 const templates=['厌氧发酵','常规发酵'].map((name,i)=>({id:'tmpl'+i,name,version:1,columns:[{id:'temp',name:'温度',kind:'number' as const}]}))
 const drafts:Record<string,LocalTable>={}
 const close=registerTableDraft('batch-request','test',drafts)
 api.getConfig.mockResolvedValue({...config,fields:[{id:'ferment',kind:'table',name:'发酵数据',active:true}]})
 api.request.mockReset().mockImplementation(async(path)=>{expect(path).toBe('/templates');return templates})
 const {root,app,tap}=await mount(InstancePage,{draft:'batch-request',field:'ferment'})
 try{
  await tap('厌氧发酵');await tap('新增记录')
  for(const label of ['序号','时间','操作人','王禾','随批次保存'])expect(text(root)).toContain(label)
  find(root,n=>n.props.placeholder==='输入数字')[0].props.onInput({detail:{value:'0'}})
  await tap('保存记录')
  expect(drafts.ferment.rows[0]).toMatchObject({row_no:1,created_by:'王禾'})
  expect(text(root)).toContain('王禾')
  expect(draftPayload(drafts)).toEqual({ferment:{template_id:'tmpl0',template_version:1,rows:[{id:expect.any(String),values:{temp:0}}]}})
  await tap('更换模板')
  await tap('常规发酵')
  expect(text(root)).toContain('1 行记录')
  await tap('取消')
  expect(text(root)).toContain('1 行记录')
  await tap('更换模板')
  await tap('常规发酵');await tap('清空并更换')
  expect(text(root)).toContain('暂无记录')
  expect(draftPayload(drafts).ferment).toEqual({template_id:'tmpl1',template_version:1,rows:[]})
  expect(()=>lookupTableDraft('batch-request','other')).toThrow()
 }finally{app.unmount();close()}
 expect(()=>lookupTableDraft('batch-request','test')).toThrow()
})
it('sends the revision the employee saw before confirming a saved-batch template change',async()=>{
 const table={id:'instance-id',name:'晒棚日报',version:3,columns:[{id:'temp',name:'温度',kind:'number'}]}
 const next={...table,id:'second',name:'精细干燥',version:5}
 const state={table,template_id:'first',active:true,field_name:'干燥',revision:8,count:1,rows:[{id:'r',version:1,values:{temp:12}}]}
 api.request.mockReset().mockImplementation(async(path,method)=>{
  if(path==='/templates')return [next]
  if(method==='PUT')return {}
  return state
 })
 const {app,tap}=await mount(InstancePage,{batch:'A-01',field:'dry'})
 try{
  await tap('更换模板')
  await tap('精细干燥');await tap('清空并更换')
  expect(api.request).toHaveBeenCalledWith('/batches/A-01/tables/dry','PUT',{template_id:'second',template_version:5,revision:8,clear:true})
 }finally{app.unmount()}
})
it('shows original recording metadata while editing and keeps custom columns with the same name',async()=>{
 const table={id:'d1',name:'干燥日报',version:1,columns:[{id:'temp',name:'时间',kind:'text'}]}
 const row={id:'r',version:2,values:{temp:'第一天'},row_no:5,created_at:'2026-03-07T09:12:00+08:00',created_by:'mini-employee:7:李禾',actor:'mini-employee:8:更正人'}
 api.request.mockReset().mockResolvedValue({table,template_id:'t',active:true,field_name:'干燥数据',count:1,rows:[row],revision:3})
 const {root,app,tap}=await mount(InstancePage,{batch:'A-01',field:'dry'})
 try {
  for(const s of ['序号','5','时间','操作人','李禾',localTime(row.created_at),'时间（自定义）','第一天'])expect(text(root)).toContain(s)
  const header=find(root,n=>hasClass(n,'head'))[0]
  expect(text(header)).toMatch(/序号.*时间（自定义）.*时间.*操作人/)
  expect(text(root)).not.toContain('更正 ›')
  await tap('第一天')
  expect(text(root)).toContain('李禾')
  expect(text(root)).not.toContain('更正人')
  expect(find(root,n=>n.type==='input')).toHaveLength(1)
 }finally{app.unmount()}
})
it.each(['草稿','已有批次'])('拖动%s的第3行到第1行，取消手势或轻触不会移动',async mode=>{
 const draft=mode==='草稿'
 const table={id:'dry-template',name:'干燥日报',version:1,columns:[{id:'value',name:'读数',kind:'number' as const}]}
 const rows=['甲','乙','丙'].map((name,i)=>({id:'r'+(i+1),row_no:i+1,version:1,created_by:name,values:{value:20+i}}))
 const local={dry:{template:table,rows}}
 const close=registerTableDraft('order-draft','test',local)
 api.getConfig.mockResolvedValue({...config,fields:[{id:'dry',kind:'table',name:'干燥',active:true}]})
 api.request.mockReset().mockImplementation(async(_path,method)=>method==='PUT'?{revision:5}:{table,rows,revision:4,count:3,active:true,field_name:'干燥'})
 const {root,app}=await mount(InstancePage,draft?{draft:'order-draft',field:'dry'}:{batch:'A-01',field:'dry'})
 try{
  const boxes=[{top:40,bottom:80},{top:80,bottom:120},{top:120,bottom:160}]
  const query={in:()=>query,select:()=>query,selectAll:()=>query,boundingClientRect:()=>query,exec:(cb:Function)=>cb([{top:0,bottom:160},boxes])}
  Object.assign(uni,{createSelectorQuery:()=>query})
  const handle=find(root,n=>hasClass(n,'drag-handle'))[2]
  const ev=(y:number)=>({touches:[{clientY:y}],stopPropagation(){},preventDefault(){}})
  handle.props.onTouchstart(ev(140));handle.props.onTouchend(ev(140))
  handle.props.onTouchstart(ev(140));handle.props.onTouchmove(ev(60));handle.props.onTouchcancel(ev(60))
  expect(api.request.mock.calls.filter(c=>c[1]==='PUT')).toHaveLength(0)
  handle.props.onTouchstart(ev(140));handle.props.onTouchmove(ev(60));handle.props.onTouchend(ev(60))
  await settle()
  const ordered=find(root,n=>hasClass(n,'record-row'))
  expect(ordered.map(n=>text(find(n,c=>hasClass(c,'actor-cell'))[0]))).toEqual(['丙','甲','乙'])
  expect(ordered.map(n=>text(find(n,c=>hasClass(c,'drag-handle'))[0]))).toEqual(['≡1','≡2','≡3'])
  if(draft){
   expect(draftPayload(local).dry.rows.map(r=>r.id)).toEqual(['r3','r1','r2'])
   expect(api.request).not.toHaveBeenCalled()
  }else{
   expect(api.request).toHaveBeenCalledWith('/batches/A-01/tables/dry/rows/r3/position','PUT',{target_id:'r1',revision:4})
   expect(api.request.mock.calls.filter(c=>c[1]==='PUT')).toHaveLength(1)
  }
 }finally{app.unmount();close()}
})

it('晒场号使用录入值并保留前导零和大小写',async()=>{
 api.getConfig.mockResolvedValue({...config,tag_fields:['yard'],rule:[{field:'yard',code:'Y'}]})
 api.findTags.mockResolvedValue([])
 api.saveTag.mockClear()
 const {root,app,tap}=await mount(Batch)
 try{
  await tap('晒场号')
  find(root,n=>n.props.placeholder==='输入晒场号')[0].props['onUpdate:modelValue']('033f')
  await vi.waitFor(()=>expect(text(root)).toContain('确定新增'))
  expect(find(root,n=>n.props.placeholder==='标签代表值，如 W')).toHaveLength(0)
  await tap('确定新增')
  expect(api.saveTag).toHaveBeenCalledWith('yard','033f','',false,'')
  expect(text(root)).toContain('033f')
 }finally{app.unmount()}
})

it.each([true,false])('从表头拖动操作人到业务列前，只调整列序 (draft=%s)',async draft=>{
 const table={id:'t',name:'晒场',version:1,columns:[{id:'time',name:'时间',kind:'text' as const}]}
 const rows=[{id:'r',version:1,row_no:1,values:{time:'第一天'}}]
 const local={dry:{template:table,rows}}
 const close=registerTableDraft('header-draft','test',local)
 api.getConfig.mockResolvedValue({...config,fields:[{id:'dry',kind:'table',name:'表格',active:true}]})
 api.request.mockReset().mockImplementation(async(_,method)=>method==='PUT'?{revision:8}:{table,rows,revision:7,count:1,active:true})
 const {root,app}=await mount(InstancePage,draft?{draft:'header-draft',field:'dry'}:{batch:'A-01',field:'dry'})
 try{
  const boxes=[0,60,120,180].map(left=>({left,right:left+60}))
  const query={in:()=>query,select:()=>query,selectAll:()=>query,boundingClientRect:()=>query,exec:(cb:Function)=>cb([{left:0,right:240},boxes])}
  Object.assign(uni,{createSelectorQuery:()=>query})
  const handle=find(root,n=>hasClass(n,'column-handle'))[3]
  const ev=(x:number)=>({touches:[{clientX:x}],stopPropagation(){},preventDefault(){}})
  handle.props.onTouchstart(ev(210));handle.props.onTouchmove(ev(90));handle.props.onTouchcancel(ev(90))
  expect(api.request.mock.calls.filter(c=>c[1]==='PUT')).toHaveLength(0)
  handle.props.onTouchstart(ev(210));handle.props.onTouchmove(ev(90));handle.props.onTouchend(ev(90));await settle()
  const order=[':row',':actor','time',':time']
  expect(text(find(root,n=>hasClass(n,'head'))[0])).toMatch(/序号.*操作人.*时间（自定义）.*时间/)
  if(draft)expect(draftPayload(local).dry.column_order).toEqual(order)
  else expect(api.request).toHaveBeenCalledWith('/batches/A-01/tables/dry/column-order','PUT',{revision:7,column_order:order})
 }finally{app.unmount();close()}
})

it('multi-selects rack numbers without focusing an input or closing the card',async()=>{
 const field={id:'rack',name:'晒架号',code:'B',kind:'range' as const,group:'鲜果信息',active:true,min:1,max:10,multiple:true}
 api.getConfig.mockResolvedValue({...config,fields:[field]})
 api.findTags.mockResolvedValue([])
 const {root,app,tap}=await mount(Batch)
 try{
  await tap('晒架号')
  expect(find(root,n=>n.type==='input').some(n=>n.props.focus===true)).toBe(false)
  const rack=(value:string)=>find(root,n=>n.props.onTap && text(n)===value).at(-1)!
  await rack('3').props.onTap();await settle();await rack('1').props.onTap();await settle()
  expect(rack('3')).toBeDefined()
  await tap('收起')
  expect(text(root)).toContain('3、1')
 }finally{app.unmount()}
})

it('scans into the current rack draft without toggling duplicates or writing candidates',async()=>{
 const field={id:'rack',name:'加工架',code:'B',kind:'range',min:1,max:100,active:true,group:'加工',multiple:true,scan_qr:true}
 api.getConfig.mockResolvedValue({...config,rule:[],fields:[field]})
 api.findTags.mockResolvedValue([])
 api.getBatch.mockResolvedValue({no:'A-01',version:1,display:null,values:{rack:['1','2']}})
 api.saveBatch.mockClear().mockResolvedValue({no:'A-01',version:2,values:{},display:[]})
 api.saveTag.mockClear()
 const {root,app,tap}=await mount(Batch,{no:'A-01'})
 try{
  const camera=vi.fn().mockResolvedValueOnce({result:'0001'}).mockResolvedValueOnce({result:'0001'}).mockResolvedValueOnce({result:'00001'})
  Object.assign(uni,{scanCode:camera})
  await tap('编辑批次'); await tap('加工架')
  await tap('扫码'); await tap('扫码'); await tap('扫码')
  expect(text(root)).toContain('1、2、0001、00001')
  expect(camera).toHaveBeenCalledWith(expect.objectContaining({scanType:['qrCode']}))
  expect(api.saveTag).not.toHaveBeenCalled()
  expect(api.saveBatch).not.toHaveBeenCalled()
  await tap('保存批次')
  expect(api.saveBatch).toHaveBeenCalledWith('A-01',expect.objectContaining({values:{rack:['1','2','0001','00001']}}))
 }finally{app.unmount()}
})
it('scans the exact rack filter from the list with card scanning disabled',async()=>{
 api.getConfig.mockResolvedValue({...config,fields:[{id:'rack',kind:'range',name:'晒架号',active:true,group:'加工'}]})
 api.queryBatches.mockClear().mockResolvedValue({rows:[],next:''})
 const {root,app,tap}=await mount(List)
 try{
  const camera=vi.fn().mockResolvedValueOnce({result:'00001'}).mockRejectedValueOnce({errMsg:'scanCode:fail cancel'})
  Object.assign(uni,{scanCode:camera})
  await tap('扫一扫')
  expect(api.queryBatches).toHaveBeenLastCalledWith('','created','desc','',{rack:'00001'}, {})
  expect(text(root)).toContain('00001')
  const calls=api.queryBatches.mock.calls.length
  await tap('扫一扫')
  expect(api.queryBatches.mock.calls).toHaveLength(calls)
 }finally{app.unmount()}
})

it('leaves single rack unchanged on cancellation or denied access, then replaces with raw scan', async()=>{
 const field={id:'rack',kind:'range',name:'晒架号',group:'加工',min:1,max:100,active:true,scan_qr:true}
 api.getConfig.mockResolvedValue({...config,rule:[],fields:[field]})
 api.getBatch.mockResolvedValue({no:'A-01',display:[],version:1,values:{rack:'2'}})
 api.findTags.mockResolvedValue([])
 const {root,app,tap}=await mount(Batch,{no:'A-01'})
 try{
  Object.assign(uni,{scanCode:vi.fn().mockRejectedValueOnce({errMsg:'scanCode:fail cancel'})
   .mockRejectedValueOnce({errMsg:'scanCode:fail auth deny'}).mockResolvedValueOnce({result:'00001'})})
  await tap('编辑批次');await tap('晒架号');await tap('扫码')
  expect(text(find(root,n=>hasClass(n,'card-content'))[0])).toBe('2')
  await tap('扫码');expect(text(root)).toContain('请允许使用相机')
  await tap('扫码');expect(text(find(root,n=>hasClass(n,'card-content'))[0])).toBe('00001')
  expect(find(root,n=>hasClass(n,'card-editor'))).toHaveLength(0)
 }finally{app.unmount()}
})
