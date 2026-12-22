<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {archiveCorrections,type RowCorrection,type RecordTable} from './records'
import {errorText} from './api'
import BatchValue from './BatchValue.vue'
const props=defineProps<{table:RecordTable;row:string}>()
const emit=defineEmits<{back:[]}>()
const entries=ref<RowCorrection[]>([])
const page=ref(0)
const more=ref(true)
const busy=ref(false)
const error=ref('')
async function next(){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
  const result=await archiveCorrections(props.table.id,props.row,page.value+1)
  entries.value.push(...result);page.value++;more.value=result.length===50
 }catch(e){entries.value=[];page.value=0;more.value=true;error.value=errorText(e)}
 finally{busy.value=false}
}
onMounted(next)
function actor(id:string){return id.replace(/^mini-employee:\d+:/,'')}
function time(value:string){return value.replace('T',' ').replace(/\.\d+/,'')}
</script>
<template>
 <view class="section"><view class="toolbar"><text class="label">更正记录</text><text class="action" @tap="emit('back')">返回表格</text></view>
  <text v-if="error" class="error">{{ error }}</text>
  <text v-if="!entries.length && !busy && !error" class="muted">此行暂无更正记录</text>
  <view v-for="(change,i) in entries" :key="i" class="entry">
   <text class="label">{{ actor(change.actor) }} · {{ time(change.at) }}</text>
   <view v-for="c in table.columns.filter(col=>change.before[col.id]!==change.after[col.id])" :key="c.id">
    <text class="muted">{{ c.name }}</text>
    <view v-if="c.kind==='image'" class="row">
     <BatchValue v-if="change.before[c.id]" :field="{id:c.id,name:c.name,kind:'image',active:true,group:''}" :value="change.before[c.id]" /><text v-else>—</text><text>→</text>
     <BatchValue v-if="change.after[c.id]" :field="{id:c.id,name:c.name,kind:'image',active:true,group:''}" :value="change.after[c.id]" /><text v-else>—</text>
    </view>
    <text v-else>{{ change.before[c.id] ?? '—' }} → {{ change.after[c.id] ?? '—' }}</text>
   </view>
  </view>
  <button v-if="more && !busy" @tap="next">{{ error?'重试':'更多更正' }}</button>
 </view>
</template>
<style scoped>
@import "./green.css";
.entry {padding:18rpx 0;border-top:1rpx solid #edf1ee}
</style>
