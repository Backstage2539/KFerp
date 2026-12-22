<script setup lang="ts">
import {ref} from 'vue'
import {choosePhoto,errorText} from './api'
import {creationTime,recordColumnName,type Column,type TableRow,type Cell} from './records'
import BatchValue from './BatchValue.vue'
import {employeeName,type Field} from '../utils/greenBatch'
const props=defineProps<{row:TableRow;columns:Column[];draft?:boolean;busy:boolean}>()
const emit=defineEmits<{save:[row:TableRow];cancel:[]}>()
const values=ref<Record<string,Cell>>({...props.row.values})
const uploading=ref(false)
const error=ref('')
function datePart(id:string){return String(values.value[id] || '').split('T')[0]}
function timePart(id:string){return String(values.value[id] || '').split('T')[1] || ''}
function setDate(id:string,date:string,time:string){values.value[id]=date+'T'+time}
function photoField(c:Column):Field{return {id:c.id,kind:'image',name:c.name,active:true,group:''}}
async function photo(c:Column){
 if(uploading.value)return
 uploading.value=true;error.value=''
 try{values.value[c.id]=(await choosePhoto()).id}
 catch(e){if(!String((e as {errMsg?:string})?.errMsg).includes('cancel'))error.value=errorText(e)}
 finally{uploading.value=false}
}
function input(id:string,event:unknown){values.value[id]=(event as {detail:{value:string}}).detail.value}
function submit(){
 const result:Record<string,Cell>={}
 for(const c of props.columns){
  const val=values.value[c.id]
  if(val===undefined || String(val).trim()==='')continue
  if(c.kind==='number' && !Number.isFinite(Number(val))){error.value='请填写有效数字：'+c.name;return}
  if(c.kind==='datetime' && (!datePart(c.id) || !timePart(c.id))){error.value='请选择日期和时间：'+c.name;return}
  result[c.id]=c.kind==='number'?Number(val):val
 }
 emit('save',{...props.row,values:result})
}
</script>
<template>
 <view class="section">
  <text class="title">{{ row.version ? '编辑记录' : '新增记录' }}</text>
  <view class="metadata">
   <view><text class="muted">序号</text><text>{{ !row.version && !draft ? '预计 ' : '' }}{{ row.row_no ?? '—' }}</text></view>
  </view>
  <view v-for="c in columns" :key="c.id" class="cell">
   <view class="row"><text class="label">{{ recordColumnName(c) }}</text><text v-if="values[c.id]!==undefined" class="action" @tap="delete values[c.id]">清空</text></view>
   <template v-if="c.kind==='datetime'"><view class="toolbar">
    <picker mode="date" :value="datePart(c.id)" @change="setDate(c.id,$event.detail.value,timePart(c.id))"><view class="action">{{ datePart(c.id) || '选择日期' }} ›</view></picker>
    <picker mode="time" :value="timePart(c.id)" @change="setDate(c.id,datePart(c.id),$event.detail.value)"><view class="action">{{ timePart(c.id) || '选择时间' }} ›</view></picker>
   </view></template>
   <picker v-else-if="c.kind==='select'" :range="c.options" @change="values[c.id]=c.options![Number($event.detail.value)]"><view class="action">{{ values[c.id] || '请选择' }} ›</view></picker>
   <view v-else-if="c.kind==='image'"><BatchValue v-if="values[c.id]" :field="photoField(c)" :value="values[c.id]" /><button size="mini" :disabled="uploading" @tap="photo(c)">选择照片</button></view>
   <input v-else :value="String(values[c.id] ?? '')" :placeholder="c.kind==='number'?'输入数字':'输入文本'" maxlength="4000" @input="input(c.id,$event)" />
  </view>
  <view class="metadata">
   <view><text class="muted">时间</text><text>{{ creationTime(row,draft) }}</text></view>
   <view><text class="muted">操作人</text><text>{{ row.created_by ? employeeName(row.created_by) : '历史未记录' }}</text></view>
  </view>
  <view v-if="error" class="error">{{ error }}</view>
  <view class="toolbar"><button :disabled="busy || uploading" @tap="emit('cancel')">取消</button><button class="primary" :disabled="busy || uploading" @tap="submit">保存记录</button></view>
 </view>
</template>
<style scoped>
@import "./green.css";
.metadata {display:flex;gap:24rpx;padding:0 0 20rpx;margin-bottom:16rpx;border-bottom:1rpx solid #dce5df;overflow-wrap:anywhere}
.metadata .muted {margin:0 0 4rpx}
.cell {margin-bottom:18rpx}
</style>
