<script setup lang="ts">
import {getCurrentInstance,onBeforeUnmount,ref,watch} from 'vue'
import {creationTime,recordColumnName,type Column,type TableRow} from './records'
import {employeeName,type Field} from '../utils/greenBatch'
import BatchValue from './BatchValue.vue'

const props=defineProps<{rows:TableRow[];columns:Column[];editable?:boolean;history?:boolean;draft?:boolean;busy?:boolean;revision?:number}>()
const emit=defineEmits<{edit:[row:TableRow];audit:[row:TableRow];move:[source:string,target:string]}>()
function photoField(c:Column):Field{return {id:c.id,name:c.name,kind:'image',active:true,group:''}}

interface Bounds {top:number;bottom:number}
interface FingerEvent {touches?:ArrayLike<{clientY:number}>;changedTouches?:ArrayLike<{clientY:number}>}
const scope=getCurrentInstance()?.proxy
const source=ref('')
const target=ref('')
const down=ref(false)
const scrollTo=ref(0)
let scrollTop=0
let startY=0
let fingerY=0
let released=false
let generation=0
let measuredAt=0
let viewport:Bounds|undefined
let boxes:Bounds[]=[]
let edgeTimer:ReturnType<typeof setInterval>|undefined

function reset(){
 generation++
 if(edgeTimer!==undefined)clearInterval(edgeTimer)
 edgeTimer=undefined;viewport=undefined;boxes=[]
 source.value='';target.value='';released=false
}
function point(e:FingerEvent){return e.touches?.[0]?.clientY ?? e.changedTouches?.[0]?.clientY}
function highlight(){
 if(!boxes.length || Math.abs(fingerY-startY)<5 && scrollTop===measuredAt){target.value='';return}
 const y=fingerY+scrollTop-measuredAt
 const index=boxes.findIndex(box=>y<box.bottom)
 const row=props.rows[index<0?boxes.length-1:index]
 target.value=row?.id || ''
 down.value=props.rows.findIndex(r=>r.id===source.value)<props.rows.findIndex(r=>r.id===target.value)
}
function finish(){
 if(!source.value || !boxes.length)return
 highlight()
 const from=source.value,to=target.value
 reset()
 if(to && from!==to)emit('move',from,to)
}
function edgeScroll(){
 if(!viewport || !source.value || !target.value || released)return
 const step=fingerY<viewport.top+30?-18:fingerY>viewport.bottom-30?18:0
 if(!step)return
 const last=boxes[boxes.length-1]
 const max=Math.max(0,measuredAt+last.bottom-viewport.bottom)
 scrollTo.value=Math.min(max,Math.max(0,scrollTop+step))
}
function start(id:string,e:FingerEvent){
 reset()
 const y=point(e)
 if(!props.editable || props.busy || y===undefined || props.rows.length<2 || !scope)return
 source.value=id;startY=y;fingerY=y
 scrollTo.value=scrollTop
 const ticket=generation
 const q=uni.createSelectorQuery().in(scope)
 q.select('.sheet-window').boundingClientRect()
 q.selectAll('.record-row').boundingClientRect()
 q.exec(([window,rows])=>{
  if(ticket!==generation)return
  if(!window || !rows?.length || rows.length!==props.rows.length){reset();return}
  viewport=window;boxes=rows;measuredAt=scrollTop
  if(released){finish();return}
  highlight()
  edgeTimer=setInterval(edgeScroll,65)
 })
}
function track(e:FingerEvent){
 const y=point(e)
 if(source.value && y!==undefined){fingerY=y;highlight()}
}
function end(e:FingerEvent){
 if(!source.value)return
 track(e);released=true;finish()
}
function scroll(e:{detail:{scrollTop:number}}){
 scrollTop=e.detail.scrollTop
 if(source.value)highlight()
}
watch(()=>[props.revision,props.rows,props.editable,props.busy],reset)
onBeforeUnmount(reset)
</script>
<template>
 <view v-if="rows.length" class="section sheet"><scroll-view class="sheet-window" :class="{'long-table':rows.length>6}" scroll-x :scroll-y="rows.length>6" :scroll-top="scrollTo" @scroll="scroll">
  <view class="sheet-row head">
   <text class="number-cell">序号</text><text class="time-cell">时间</text><text class="actor-cell">操作人</text>
   <text v-for="c in columns" :key="c.id" class="data-cell">{{ recordColumnName(c) }}{{ c.deleted?'（已删除）':'' }}</text>
  </view>
  <view v-for="r in rows" :key="r.id" class="sheet-row record-row" :class="{'moving':source===r.id,'insert-before':target===r.id && target!==source && !down,'insert-after':target===r.id && target!==source && down}">
   <view class="number-cell">
    <view v-if="editable && rows.length>1" class="drag-handle" :aria-label="'拖动第 '+r.row_no+' 行'" @touchstart.stop="start(r.id,$event)" @touchmove.stop.prevent="track" @touchend.stop="end" @touchcancel.stop="reset">
     <text class="grip">≡</text><text>{{ r.row_no }}</text>
    </view>
    <text v-else>{{ r.row_no ?? '—' }}</text>
    <text v-if="history" class="row-action" @tap="emit('audit',r)">查看历史 ›</text>
   </view>
   <text class="time-cell">{{ creationTime(r,draft) }}</text>
   <text class="actor-cell">{{ r.created_by ? employeeName(r.created_by) : '历史未记录' }}</text>
   <view v-for="c in columns" :key="c.id" class="data-cell" @tap="editable && emit('edit',r)">
    <BatchValue v-if="c.kind==='image' && r.values[c.id]" :field="photoField(c)" :value="r.values[c.id]" />
    <text v-else>{{ c.kind==='datetime' ? String(r.values[c.id] ?? '—').replace('T',' ') : r.values[c.id] ?? '—' }}</text>
   </view>
  </view>
 </scroll-view></view>
 <view v-else class="section muted">暂无记录</view>
</template>
<style scoped>
@import "./green.css";
.sheet {padding:0;overflow:hidden}
.sheet-window {width:100%}
.long-table {height:56vh}
.sheet-row {display:flex;min-width:100%;width:max-content;border-bottom:1rpx solid #dce5df}
.sheet-row.head {background:#eaf1ed;font-weight:650}
.data-cell,.number-cell,.time-cell,.actor-cell {box-sizing:border-box;padding:18rpx 12rpx;flex:0 0 190rpx;width:190rpx;overflow-wrap:anywhere;border-right:1rpx solid #e5ebe7}
.data-cell {flex-grow:1}
.number-cell {flex-basis:136rpx;width:136rpx}
.time-cell {flex-basis:190rpx;width:190rpx}
.actor-cell {flex-basis:134rpx;width:134rpx}
.drag-handle {display:flex;gap:12rpx;align-items:center;min-height:80rpx;margin:-16rpx -8rpx;padding:0 8rpx;touch-action:none;user-select:none}
.grip,.row-action {color:#28624a}
.row-action {display:block;font-size:24rpx}
.moving {background:#edf5ef}
.insert-before {box-shadow:inset 0 4rpx #277153}
.insert-after {box-shadow:inset 0 -4rpx #277153}
</style>
