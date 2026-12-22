<script setup lang="ts">
import {computed,ref} from 'vue'
import {onLoad,onShow,onShareAppMessage,onShareTimeline} from '@dcloudio/uni-app'
import {defaultMiniappShare,defaultMiniappTimelineShare,refreshMiniappShareMenu} from '../utils/miniappShare'
import {useSessionStore} from '../stores/session'
import {MiniRequestError} from '../api/client'
import {getConfig,errorText} from './api'
import {instance,saveColumnOrder,sheetColumns,listTemplates,lookupTableDraft,moveReading,newID,pickTemplate,saveReading,type Instance,type TableRow,type RecordTable} from './records'
import TableRowEditor from './TableRowEditor.vue'
import RecordGrid from './RecordGrid.vue'

const session=useSessionStore()
const field=ref('')
const batch=ref('')
const draftKey=ref('')
const state=ref<Instance>()
const templates=ref<RecordTable[]>([])
const selecting=ref(false)
const pending=ref<{template:RecordTable;current:Instance}>()
const editing=ref<TableRow>()
const busy=ref(false)
const error=ref('')
const page=ref(1)
const columns=computed(()=>state.value?.table?.columns.filter(c=>!c.deleted) || [])

const editorColumns=computed(()=>sheetColumns(columns.value,state.value?.table?.column_order).flatMap(c=>c.field?[c.field]:[]))

function localTables(){return lookupTableDraft(draftKey.value,session.token)}
function fail(e:unknown){
 error.value=errorText(e)
 if(e instanceof MiniRequestError && [401,403].includes(e.statusCode)){
  state.value=undefined;editing.value=undefined;pending.value=undefined;templates.value=[]
 }
}
async function readState(){
 if(batch.value)return instance(batch.value,field.value)
 const cfg=await getConfig()
 const dimension=cfg.fields.find(f=>f.id===field.value && f.kind==='table' && f.active)
 if(!dimension)throw new Error('此表格维度已停用，请返回批次')
 const local=localTables()[field.value]
 return {field_name:dimension.name,active:true,table:local?.template,template_id:local?.template.id,
  count:local?.rows.length || 0,revision:0,rows:local?.rows.slice() || []}
}
async function load(openPicker=false){
 busy.value=true;error.value=''
 try{
  state.value=await readState();page.value=1
  uni.setNavigationBarTitle({title:state.value.field_name})
  selecting.value=state.value.active && (openPicker || !state.value.table)
  if(selecting.value)templates.value=await listTemplates()
 }catch(e){state.value=undefined;fail(e)}finally{busy.value=false}
}
async function reload(){
 if(editing.value && !(await uni.showModal({title:'重新读取记录？',content:'将放弃这一行尚未保存的修改。'})).confirm)return
 editing.value=undefined;await load()
}
function choose(t:RecordTable){
 const current=state.value
 if(!current?.active || busy.value)return
 if(current.template_id===t.id && (batch.value || current.table?.version===t.version)){selecting.value=false;return}
 if(current.count>0){pending.value={template:t,current};return}
 return applyTemplate(t,current)
}
function cancelSwitch(){pending.value=undefined;selecting.value=false}
async function applyTemplate(t:RecordTable,current:Instance){
 if(busy.value)return
 busy.value=true;error.value='';pending.value=undefined
 try{
  if(batch.value)await pickTemplate(batch.value,field.value,t,current.revision,current.count>0)
  else localTables()[field.value]={template:t,rows:[]}
  await load()
 }catch(e){
  if(e instanceof MiniRequestError && e.statusCode===409){
   await load()
   if(state.value)error.value='表格或模板已有更新。请核对最新记录后重新选择。'
  }else fail(e)
 }finally{busy.value=false}
}
function edit(r?:TableRow){
 if(busy.value || !state.value?.active)return
 editing.value=r || {
  id:newID(),version:0,values:{},row_no:state.value.count+1,
  created_by:session.employeeName || (session.employeeID?'员工 '+session.employeeID:'当前员工')
 }
 error.value=''
}
async function save(r:TableRow){
 if(busy.value || !state.value?.table)return
 busy.value=true;error.value=''
 try{
  if(batch.value)await saveReading(batch.value,field.value,state.value.table,r)
  else{
   const local=localTables()[field.value]
   const saved={...r,version:r.version+1}
   const index=local.rows.findIndex(row=>row.id===r.id)
   if(index===-1)local.rows.push(saved)
   else local.rows[index]=saved
  }
  editing.value=undefined;await load()
 }catch(e){fail(e)}finally{busy.value=false}
}
async function reorderColumns(order:string[]){
 const current=state.value
 if(busy.value || !current?.active || !current.table)return
 busy.value=true;error.value=''
 try{
  const revision=batch.value ? (await saveColumnOrder(batch.value,field.value,order,current.revision)).revision : current.revision
  const table={...current.table,column_order:order}
  if(!batch.value)localTables()[field.value].template=table
  state.value={...current,revision,table}
 }catch(e){
  if(e instanceof MiniRequestError && e.statusCode===409){await load();error.value='表格已更新，请重新拖动表头。'}
  else fail(e)
 }finally{busy.value=false}
}
async function move(source:string,target:string){
 const current=state.value
 if(busy.value || !current?.active || !current.table || source===target)return
 const rows=current.rows.slice()
 const from=rows.findIndex(r=>r.id===source)
 const to=rows.findIndex(r=>r.id===target)
 if(from<0 || to<0)return
 busy.value=true;error.value=''
 try{
  let revision=current.revision
  if(batch.value)revision=(await moveReading(batch.value,field.value,source,target,current.revision)).revision
  rows.splice(to,0,rows.splice(from,1)[0])
  const numbered=rows.map((row,index)=>({...row,row_no:index+1}))
  if(!batch.value)localTables()[field.value].rows=numbered
  state.value={...current,rows:numbered,revision}
 }catch(e){
  await load()
  if(e instanceof MiniRequestError && e.statusCode===409 && state.value)error.value='表格顺序已更新，请按最新位置重新拖动。'
  else fail(e)
 }finally{busy.value=false}
}
async function next(){
 if(!batch.value || !state.value || busy.value)return
 busy.value=true
 try{
  const nextPage=await instance(batch.value,field.value,page.value+1)
  if(nextPage.revision!==state.value.revision){await load();return}
  state.value.rows.push(...nextPage.rows);page.value++
 }catch(e){fail(e)}finally{busy.value=false}
}
function param(v:unknown){const raw=String(v || '');try{return decodeURIComponent(raw)}catch{return raw}}
onLoad(o=>{field.value=param(o?.field);batch.value=param(o?.batch);draftKey.value=param(o?.draft)})
onShow(async()=>{
 if(editing.value || pending.value){try{await getConfig();if(!batch.value)localTables()}catch(e){fail(e)};return}
 await load(selecting.value)
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(()=>{void refreshMiniappShareMenu()})
</script>
<template>
 <view class="green-page">
  <view v-if="error" class="error">{{ error }}　<text @tap="reload">重新读取</text></view>
  <template v-if="state">
   <view class="section">
    <text class="muted">{{ batch || '新批次 · 随批次保存' }} ／ {{ state.field_name }}</text>
    <text class="title">{{ selecting ? '选择表格模板' : state.table?.name }}</text>
    <text v-if="!selecting && state.table" class="muted">{{ state.count }} 行记录{{ state.active?'':' · 历史维度，只读' }}</text>
   </view>
   <view v-if="pending" class="section confirmation">
    <text class="title">清空并更换模板？</text>
    <text>换成「{{ pending.template.name }}」将清空{{ batch || '当前草稿' }}「{{ state.field_name }}」的 {{ pending.current.count }} 行记录。</text>
    <view class="toolbar"><button @tap="cancelSwitch">取消</button><button class="danger" @tap="applyTemplate(pending.template,pending.current)">清空并更换</button></view>
   </view>
   <view v-else-if="selecting" class="section">
    <view v-for="t in templates" :key="t.id" class="row" @tap="choose(t)"><text>{{ t.name }}</text><text class="action">{{ state.template_id===t.id?'当前模板':t.columns.filter(c=>!c.deleted).length+' 列' }} ›</text></view>
    <view v-if="!templates.length && !busy"><text class="muted">尚无可用模板</text><navigator url="/green/table" class="action">新建模板 ›</navigator></view>
    <button v-if="state.table" :disabled="busy" @tap="selecting=false">取消选择</button>
   </view>
   <TableRowEditor v-else-if="editing" :key="editing.id" :row="editing" :draft="!batch" :columns="editorColumns" :busy="busy" @save="save" @cancel="editing=undefined" />
   <template v-else-if="state.table">
    <view v-if="state.active" class="toolbar"><text class="action" @tap="load(true)">更换模板</text><button size="mini" class="primary" :disabled="!columns.length || busy" @tap="edit()">＋ 新增记录</button></view>
    <RecordGrid :draft="!batch" :order="state.table.column_order" :rows="state.rows" @reorder="reorderColumns" :columns="columns" :editable="state.active" :busy="busy" :revision="state.revision" @edit="edit" @move="move" />
    <button v-if="batch && state.rows.length<state.count" :disabled="busy" @tap="next">更多记录</button>
   </template>
  </template>
 </view>
</template>
<style scoped>
@import "./green.css";
.confirmation {border-color:#dfb9ae}
.confirmation .toolbar {margin:24rpx 0 0;justify-content:flex-end}
.danger {background:#933b2c;color:white}
</style>
