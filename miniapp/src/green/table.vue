<script setup lang="ts">
import {computed,ref} from 'vue'
import {onLoad,onShow,onShareAppMessage,onShareTimeline} from '@dcloudio/uni-app'
import {defaultMiniappShare,defaultMiniappTimelineShare,refreshMiniappShareMenu} from '../utils/miniappShare'
import {MiniRequestError} from '../api/client'
import {errorText,getConfig} from './api'
import {newID,getTable,rows,saveSchema,saveRow,type RecordTable,type TableRow,type Column} from './records'
import type {Field} from '../utils/greenBatch'
import TableSchema from './TableSchema.vue'
import TableRowEditor from './TableRowEditor.vue'
import BatchValue from './BatchValue.vue'
const id=ref('')
const table=ref<RecordTable>()
const records=ref<TableRow[]>([])
const active=computed(()=>table.value?.columns.filter(c=>!c.deleted) || [])
const schema=ref(false)
const draft=ref<TableRow>()
const page=ref(0)
const more=ref(false)
const busy=ref(false)
const error=ref('')
const conflict=ref(false)
function fail(e:unknown){
 error.value=errorText(e)
 if(e instanceof MiniRequestError){
  conflict.value=e.statusCode===409
  if([401,403].includes(e.statusCode)){table.value=undefined;records.value=[];draft.value=undefined;schema.value=false}
 }
}
async function load(){
 busy.value=true;error.value='';conflict.value=false
 try{
  if(!id.value){
   await getConfig()
   table.value={id:newID(),version:0,name:'',columns:[{id:newID(),name:'',kind:'text'}]}
   schema.value=true;return
  }
  const [t,r]=await Promise.all([getTable(id.value),rows(id.value,1)])
  table.value=t;records.value=r;page.value=1;more.value=r.length===50
  uni.setNavigationBarTitle({title:t.name})
 }catch(e){fail(e)}finally{busy.value=false}
}
async function reload(){
 if ((draft.value || schema.value) && !(await uni.showModal({title:'读取最新记录？',content:'当前未保存的修改将被清除。'})).confirm)return
 draft.value=undefined;schema.value=false;await load()
}
async function next(){
 if(busy.value || !more.value)return
 busy.value=true
 try{const r=await rows(id.value,page.value+1);const existing=new Set(records.value.map(v=>v.id));records.value.push(...r.filter(v=>!existing.has(v.id)));page.value++;more.value=r.length===50}
 catch(e){fail(e)} finally{busy.value=false}
}
async function persistSchema(t:RecordTable){
 if(busy.value)return
 busy.value=true;error.value=''
 try{table.value=await saveSchema(t);id.value=table.value.id;schema.value=false;await load()}
 catch(e){fail(e)}finally{busy.value=false}
}
async function persistRow(r:TableRow){
 if(!table.value || busy.value)return
 busy.value=true;error.value=''
 try{await saveRow(table.value,r);draft.value=undefined;await load()}
 catch(e){fail(e)}finally{busy.value=false}
}
function editRow(r?:TableRow){draft.value=r || {id:newID(),version:0,values:{}};error.value=''}
function cancelSchema(){if(!table.value?.version)uni.navigateBack();else schema.value=false}
function photoField(c:Column):Field{return {id:c.id,name:c.name,kind:'image',active:true,group:''}}
onLoad(o=>{id.value=String(o?.id || '')})
onShow(async()=>{
 if(table.value && (schema.value || draft.value)){try{await getConfig()}catch(e){fail(e)};return}
 await load()
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(()=>{void refreshMiniappShareMenu()})
</script>
<template>
 <view class="green-page">
  <view v-if="error" class="error">{{ error }}　<text v-if="conflict || !table" @tap="reload">核对最新记录</text></view>
  <template v-if="table">
   <TableSchema v-if="schema" :table="table" :busy="busy" @cancel="cancelSchema" @save="persistSchema" />
   <TableRowEditor v-else-if="draft" :key="draft.id" :row="draft" :columns="active" :busy="busy" @save="persistRow" @cancel="draft=undefined" />
   <template v-else>
    <view class="section"><text class="title">{{ table.name }}</text><view class="toolbar"><text class="action" @tap="schema=true">管理列</text><button size="mini" class="primary" :disabled="!active.length || busy" @tap="editRow()">＋ 新增记录</button></view></view>
    <view v-if="records.length" class="section sheet"><scroll-view scroll-x>
     <view class="sheet-row head"><text class="edit-cell">记录</text><text v-for="c in active" :key="c.id" class="data-cell">{{ c.name }}</text></view>
     <view v-for="r in records" :key="r.id" class="sheet-row"><text class="edit-cell action" @tap="editRow(r)">更正 ›</text>
      <view v-for="c in active" :key="c.id" class="data-cell"><BatchValue v-if="c.kind==='image' && r.values[c.id]" :field="photoField(c)" :value="r.values[c.id]" /><text v-else>{{ c.kind==='datetime' ? String(r.values[c.id] ?? '—').replace('T',' ') : r.values[c.id] ?? '—' }}</text></view>
     </view>
    </scroll-view><button v-if="more" :disabled="busy" @tap="next">更多记录</button></view>
    <view v-else class="section muted">暂无记录</view>
   </template>
  </template>
 </view>
</template>
<style scoped>
@import "./green.css";
.sheet {padding:0;overflow:hidden}
.sheet-row {display:flex;min-width:100%;width:max-content;border-bottom:1rpx solid #dce5df}
.sheet-row.head {background:#eaf1ed;font-weight:650}
.edit-cell,.data-cell {box-sizing:border-box;padding:18rpx 12rpx;flex:0 0 190rpx;width:190rpx;overflow-wrap:anywhere;border-right:1rpx solid #e5ebe7}
.data-cell {flex-grow:1}
.edit-cell {flex-basis:120rpx;width:120rpx;white-space:nowrap}
</style>
