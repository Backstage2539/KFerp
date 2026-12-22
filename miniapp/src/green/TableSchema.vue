<script setup lang="ts">
import {computed,ref} from 'vue'
import RecordGrid from './RecordGrid.vue'
import {types,newID,sheetColumns,type RecordTable,type Column,type ColumnKind} from './records'
const props=defineProps<{table:RecordTable;busy:boolean}>()
const emit=defineEmits<{save:[v:RecordTable];cancel:[]}>()
const draft=ref<RecordTable>(JSON.parse(JSON.stringify(props.table)))
const visible=computed(()=>draft.value.columns.filter(c=>!c.deleted))
const layout=computed(()=>sheetColumns(visible.value,draft.value.column_order))
const orderedFields=computed(()=>layout.value.flatMap(c=>c.field?[c.field]:[]))
const showDeleted=ref(false)
const kinds=Object.keys(types) as ColumnKind[]
const labels=kinds.map(k=>types[k])
function add(){draft.value.columns.push({id:newID(),name:'',kind:'text'})}
function setKind(col:Column,index:number){col.kind=kinds[index];col.options=undefined}
function options(col:Column,event:unknown){col.options=(event as {detail:{value:string}}).detail.value.split(/[，,、\n]/).map(v=>v.trim())}
async function archive(col:Column){
 if((await uni.showModal({title:'删除模板列？',content:'「'+col.name+'」可在已删除列中恢复。已建批次仍沿用原列。',confirmText:'删除'})).confirm) {
  if(props.table.columns.some(c=>c.id===col.id))col.deleted=true
  else draft.value.columns=draft.value.columns.filter(c=>c.id!==col.id)
 }
}
function submit(){
 const columns=draft.value.columns.map(c=>({...c,name:c.name.trim(),options:c.kind==='select'?c.options?.filter(Boolean):undefined}))
 emit('save',{...draft.value,name:draft.value.name.trim(),columns,column_order:layout.value.map(c=>c.id)})
}
</script>
<template>
 <view class="section">
  <text class="label">模板名称</text><input v-model="draft.name" placeholder="例如：晒棚日记" maxlength="100" />
  <text class="muted">拖动表头可调整模板列顺序。序号、首次保存时间和操作人由系统记录。</text>
  <RecordGrid :rows="[]" :columns="visible" :order="draft.column_order" :busy="busy" editable header-only @reorder="draft.column_order=$event" />
  <view v-for="col in orderedFields" :key="col.id" class="column">
   <input v-model="col.name" placeholder="列名" maxlength="100" />
   <view class="row"><picker :range="labels" :value="kinds.indexOf(col.kind)" @change="setKind(col,Number($event.detail.value))"><view class="action">{{ types[col.kind] }} ›</view></picker>
    <text class="action" @tap="archive(col)">删除列</text></view>
   <textarea v-if="col.kind==='select'" :value="col.options?.join('，')" placeholder="候选项，用逗号分隔" @input="options(col,$event)" />
  </view>
  <view class="row"><text class="action" @tap="add">＋ 添加列</text><text class="action" @tap="showDeleted=!showDeleted">{{ showDeleted ? '收起' : '已删除列' }}</text></view>
  <template v-if="showDeleted"><view v-for="col in draft.columns.filter(c=>c.deleted)" :key="col.id" class="row"><text>{{ col.name }} · {{ types[col.kind] }}</text><text class="action" @tap="col.deleted=false">恢复</text></view></template>
  <view class="toolbar"><button :disabled="busy" @tap="emit('cancel')">取消</button><button class="primary" :disabled="busy || !draft.name.trim()" @tap="submit">保存模板</button></view>
 </view>
</template>
<style scoped>
@import "./green.css";
.column {margin:24rpx 0;padding:16rpx;border:1rpx solid #dce5df;border-radius:12rpx}
textarea {width:100%;height:120rpx}
</style>
