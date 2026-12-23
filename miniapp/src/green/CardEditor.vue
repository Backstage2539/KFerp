<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {hasValue,photoIDs,usesFieldValue,matchingRangeValues,regularChoice,type Field,type Tag,type Value} from '../utils/greenBatch'
import {choosePhotos,errorText,findTags,saveTag} from './api'
import BatchValue from './BatchValue.vue'
import BatchLinks from './BatchLinks.vue'
import { scanRack } from './rackScan'
const props=defineProps<{field:Field;value?:Value;tagged:boolean;current:string;hint?:string}>()
const emit=defineEmits<{commit:[value?:Value];cancel:[];update:[value?:Value]}>()
const draft=ref<Value>(props.value ?? '')
const query=ref('')
const code=ref('')
const tags=ref<Tag[]>([])
const page=ref(0)
const more=ref(false)
const loading=ref(false)
const busy=ref(false)
const error=ref('')
const isRange=props.field.kind==='range'
const direct=usesFieldValue(props.field)
const choices=isRange || props.field.kind==='text' && (props.tagged || !!props.field.multiple)
const selected=computed(()=>Array.isArray(props.value)?props.value:props.value===undefined?[]:[String(props.value)])
function choose(name:string){
 if(!props.field.multiple){emit('commit',name);return}
 const next=selected.value.includes(name)?selected.value.filter(v=>v!==name):[...selected.value,name]
 emit('update',next.length?next:undefined)
 query.value=''
}

async function scan() {
 if (busy.value) return
 busy.value=true
 error.value=''
 try {
  const rack=await scanRack(props.field)
  if (rack===undefined) return
  query.value=''
  if (!props.field.multiple) { emit('commit',rack); return }
  if (!selected.value.includes(rack)) emit('update',[...selected.value,rack])
  else uni.showToast({title:'已选此晒架',icon:'none'})
 } catch(e) { error.value=errorText(e) }
 finally {busy.value=false}
}

const exact=computed(()=>tags.value.find(t=>t.name===query.value.trim()))
const needsConfirm=computed(()=>!!query.value.trim() && !loading.value && (isRange ? !regularChoice(props.field,query.value.trim()) && !exact.value : direct ? !exact.value : !exact.value?.code))
function pick(tag:Tag) {
 if(busy.value) return
 if(!direct && !isRange && !tag.code) {query.value=tag.name;return}
 choose(tag.name)
}
const limit=ref(100)
const regulars=computed(()=>matchingRangeValues(props.field,query.value))
let generation=0
async function search(next:number,token:number) {
 try {
  const result=await findTags(props.field.id,query.value.trim(),next)
  if(token!==generation) return
  tags.value=next===1 ? result : [...tags.value,...result]
  page.value=next;more.value=result.length===50
 } catch(e) {if(token===generation) error.value=errorText(e)}
 finally {if(token===generation) loading.value=false}
}
watch(query,(_,__,cleanup)=>{
 if(!choices) return
 const token=++generation
 tags.value=[];more.value=false;code.value='';loading.value=true;error.value='';limit.value=100
 const timer=setTimeout(()=>void search(1,token),80)
 cleanup(()=>clearTimeout(timer))
},{immediate:true})
async function moreTags() {if(!loading.value){loading.value=true;await search(page.value+1,generation)}}
async function photo() {
 if(busy.value) return
 busy.value=true; error.value=''
 try {
  await choosePhotos(props.field.multiple ? 9 : 1, ({id})=>{
   draft.value=props.field.multiple ? [...photoIDs(draft.value),id] : id
  })
 }
 catch(e) {if(!String((e as {errMsg?:string})?.errMsg).includes('cancel')) error.value=errorText(e)}
 finally {busy.value=false}
}
function removePhoto(id:string) {
 if(!busy.value) draft.value=photoIDs(draft.value).filter(photo=>photo!==id)
}
function input(event:unknown){draft.value=(event as {detail:{value:string}}).detail.value}
async function commit(){
 if(busy.value || (choices && loading.value)) return
 busy.value=true;error.value=''
 try {
  if(choices) {
   const name=query.value.trim()
   if(!name){emit('commit');return}
   if((direct || isRange && !regularChoice(props.field,name)) && !exact.value) {
    // A scanned rack may already be selected in this draft. Register it only when the batch saves.
    if (!(props.field.id==='rack' && isRange && props.field.scan_qr)) {
     await saveTag(props.field.id,name,'',false,'')
    }
   } else if(!direct && !isRange && !exact.value?.code) {
    if(!/^[A-Za-z0-9]{1,16}$/.test(code.value.trim())) throw new Error('请填写 1 至 16 位字母或数字作为标签代号')
    await saveTag(props.field.id,name,code.value.trim(),false,'')
   }
   choose(name)
  } else if(typeof draft.value==='string' && !draft.value.trim()) {
   emit('commit')
  } else if(props.field.kind==='number') {
   const n=Number(draft.value)
   if(!Number.isFinite(n) || (props.field.id==='quantity' && n<0)) throw new Error('请填写有效数字')
   emit('commit',n)
  } else {emit('commit',hasValue(draft.value) ? draft.value : undefined)}
 } catch(e){error.value=errorText(e)}
 finally{busy.value=false}
}
</script>
<template>
 <view class="card-editor">
  <template v-if="choices">
   <input v-model="query"  :placeholder="isRange ? '搜索数字或输入特殊架位' : direct ? '输入'+field.name : '搜索或输入新标签'" />
   <button v-if="field.id==='rack' && isRange && field.scan_qr" size="mini" :disabled="busy" @tap="scan">扫码录入</button>
   <scroll-view scroll-y class="candidate-scroll">
    <view class="choice-grid">
     <text v-for="n in regulars.slice(0,limit)" :key="n" class="candidate" :class="{chosen:selected.includes(n)}" @tap="!busy && choose(n)">{{ n }}</text>
     <text v-for="tag in tags" :key="tag.id" class="candidate" :class="{chosen:selected.includes(tag.name)}" @tap="pick(tag)">{{ tag.name }}</text>
    </view>
    <text v-if="limit<regulars.length" class="action" @tap="limit+=100">更多数字</text>
    <text v-if="more" class="action" @tap="moreTags">更多候选</text>
   </scroll-view>
   <text v-if="loading" class="muted">读取候选…</text>
   <input v-if="!direct && !isRange && !loading && query.trim() && !exact?.code" v-model="code" placeholder="标签代表值，如 W" maxlength="16" />
   <text v-if="isRange && query.trim() && !loading && !regularChoice(field,query.trim()) && !exact" class="muted">{{ field.id==='rack' && field.scan_qr ? '保存批次后加入特殊架位' : '保存后加入特殊架位' }}</text>
  </template>
  <picker v-else-if="field.id==='fruit_date'" mode="date" :value="String(draft)" @change="draft=$event.detail.value"><view class="row">{{ draft || '选择日期' }} ›</view></picker>
  <template v-else-if="field.kind==='image'">
   <BatchValue v-if="hasValue(draft)" :field="field" :value="draft" :removable="field.multiple && !busy" @remove="removePhoto" />
   <button size="mini" :loading="busy" :disabled="busy" @tap="photo">{{ field.multiple ? '添加照片' : '选择照片' }}</button>
  </template>
  <BatchLinks v-else-if="field.kind==='link'" :current="current" :selected="Array.isArray(draft)?draft:[]" @change="draft=$event" />
  <input v-else  :value="String(draft)" :type="field.id==='quantity'?'digit':'text'" :placeholder="'填写'+field.name" maxlength="4000" @input="input" />
  <text v-if="error" class="error">{{ error }}</text>
  <view class="edit-actions">
   <text v-if="hasValue(value)" class="action" @tap="!busy && emit('commit')">清除</text>
   <button size="mini" :disabled="busy" @tap="emit('cancel')">{{ field.multiple && choices?'收起':'取消' }}</button>
   <button v-if="!choices || needsConfirm" size="mini" class="primary" :disabled="busy || loading" @tap="commit">{{ choices ? (exact ? '确定代号' : '确定新增') : '保存卡片' }}</button>
  </view>
 </view>
</template>
<style scoped>
@import "./green.css";
.card-editor {padding:16rpx;background:white;border-radius:12rpx;color:#20372a;margin-top:12rpx}
.candidate-scroll {max-height:320rpx;margin:10rpx 0}
.choice-grid,.edit-actions {display:flex;flex-wrap:wrap;gap:10rpx}
.candidate {min-width:50rpx;text-align:center;padding:10rpx;border-radius:10rpx;background:#f1f5f2}
.chosen {background:#28624a;color:white}
.edit-actions {align-items:center;justify-content:flex-end}
</style>
