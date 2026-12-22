<script setup lang="ts">
import {computed,getCurrentInstance,onBeforeUnmount,ref,watch} from 'vue'
import {creationTime,movedColumns,sheetColumns,type Column,type TableRow} from './records'
import {employeeName,type Field} from '../utils/greenBatch'
import BatchValue from './BatchValue.vue'
const props=defineProps<{rows:TableRow[];columns:Column[];order?:string[];editable?:boolean;history?:boolean;draft?:boolean;busy?:boolean;revision?:number;headerOnly?:boolean}>()
const emit=defineEmits<{edit:[row:TableRow];audit:[row:TableRow];move:[source:string,target:string];reorder:[order:string[]]}>()
const layout=computed(()=>sheetColumns(props.columns,props.order))
function photoField(c:Column):Field{return {id:c.id,name:c.name,kind:'image',active:true,group:''}}
type Axis='row'|'column'
interface Bounds {top:number;bottom:number;left:number;right:number}
interface Finger {clientY:number;clientX:number}
interface FingerEvent {touches?:ArrayLike<Finger>;changedTouches?:ArrayLike<Finger>}
const scope=getCurrentInstance()?.proxy
const axis=ref<Axis>('row'),source=ref(''),target=ref(''),down=ref(false)
const scrollTopTo=ref(0),scrollLeftTo=ref(0)
let scrollTop=0,scrollLeft=0,startPoint=0,finger=0,measuredAt=0,generation=0,released=false
let viewport:Bounds|undefined
let boxes:Bounds[]=[]
let edgeTimer:ReturnType<typeof setInterval>|undefined
function reset(){
 generation++
 if(edgeTimer!==undefined)clearInterval(edgeTimer)
 edgeTimer=undefined;viewport=undefined;boxes=[]
 source.value='';target.value='';released=false
}
function points(){return axis.value==='column'?layout.value:props.rows}
function point(e:FingerEvent){
 const touch=e.touches?.[0] ?? e.changedTouches?.[0]
 return axis.value==='column'?touch?.clientX:touch?.clientY
}
function offset(){return axis.value==='column'?scrollLeft:scrollTop}
function far(box:Bounds){return axis.value==='column'?box.right:box.bottom}
function highlight(){
 if(!boxes.length || Math.abs(finger-startPoint)<5 && offset()===measuredAt){target.value='';return}
 const coordinate=finger+offset()-measuredAt
 const index=boxes.findIndex(box=>coordinate<far(box))
 const items=points()
 target.value=items[index<0?boxes.length-1:index]?.id || ''
 down.value=items.findIndex(r=>r.id===source.value)<items.findIndex(r=>r.id===target.value)
}
function finish(){
 if(!source.value || !boxes.length)return
 highlight()
 const from=source.value,to=target.value
 reset()
 if(!to || from===to)return
 if(axis.value==='row')emit('move',from,to)
 else emit('reorder',movedColumns(layout.value,from,to))
}
function edgeScroll(){
 if(!viewport || !target.value || released)return
 const near=axis.value==='column'?viewport.left:viewport.top
 const step=finger<near+30?-18:finger>far(viewport)-30?18:0
 if(!step)return
 const max=Math.max(0,measuredAt+far(boxes[boxes.length-1])-far(viewport))
 const next=Math.min(max,Math.max(0,offset()+step))
 if(axis.value==='column')scrollLeftTo.value=next
 else scrollTopTo.value=next
}
function start(direction:Axis,id:string,e:FingerEvent){
 reset();axis.value=direction
 const value=point(e)
 if(!props.editable || props.busy || value===undefined || points().length<2 || !scope)return
 source.value=id;startPoint=value;finger=value
 scrollTopTo.value=scrollTop;scrollLeftTo.value=scrollLeft
 const ticket=generation
 const q=uni.createSelectorQuery().in(scope)
 q.select('.sheet-window').boundingClientRect()
 q.selectAll(direction==='row'?'.record-row':'.head-cell').boundingClientRect()
 q.exec(([window,cells])=>{
  if(ticket!==generation)return
  if(!window || cells?.length!==points().length){reset();return}
  viewport=window;boxes=cells;measuredAt=offset()
  if(released){finish();return}
  highlight();edgeTimer=setInterval(edgeScroll,65)
 })
}
function track(e:FingerEvent){const value=point(e);if(source.value && value!==undefined){finger=value;highlight()}}
function end(e:FingerEvent){if(source.value){track(e);released=true;finish()}}
function scroll(e:{detail:{scrollTop:number;scrollLeft:number}}){
 scrollTop=e.detail.scrollTop || 0;scrollLeft=e.detail.scrollLeft || 0
 if(source.value)highlight()
}
watch(()=>[props.revision,props.rows,props.order,props.columns,props.editable,props.busy],reset)
onBeforeUnmount(reset)
</script>
<template>
 <view class="section sheet"><scroll-view class="sheet-window" :class="{'long-table':rows.length>6}" scroll-x :scroll-y="rows.length>6" :scroll-top="scrollTopTo" :scroll-left="scrollLeftTo" @scroll="scroll">
  <view class="sheet-table">
   <view class="sheet-row head">
    <view v-for="col in layout" :key="col.id" class="sheet-cell head-cell" :class="{'column-target':axis==='column' && target===col.id && target!==source}">
     <view v-if="editable" class="column-handle" :aria-label="'拖动列 '+col.label" @touchstart.stop="start('column',col.id,$event)" @touchmove.stop.prevent="track" @touchend.stop="end" @touchcancel.stop="reset">
      <text class="grip">⠿</text><text class="heading">{{ col.label }}</text>
     </view>
     <text v-else class="heading">{{ col.label }}</text>
    </view>
   </view>
   <view v-for="r in rows" :key="r.id" class="sheet-row record-row" :class="{'moving':axis==='row' && source===r.id,'insert-before':axis==='row' && target===r.id && target!==source && !down,'insert-after':axis==='row' && target===r.id && target!==source && down}">
    <view v-for="col in layout" :key="col.id" class="sheet-cell">
     <template v-if="col.id===':row'">
      <view v-if="editable && rows.length>1" class="drag-handle" :aria-label="'拖动第 '+r.row_no+' 行'" @touchstart.stop="start('row',r.id,$event)" @touchmove.stop.prevent="track" @touchend.stop="end" @touchcancel.stop="reset">
       <text class="grip">≡</text><text>{{ r.row_no }}</text>
      </view>
      <text v-else>{{ r.row_no ?? '—' }}</text>
      <text v-if="history" class="row-action" @tap="emit('audit',r)">查看历史 ›</text>
     </template>
     <text v-else-if="col.id===':time'" class="cell-content">{{ creationTime(r,draft) }}</text>
     <text v-else-if="col.id===':actor'" class="cell-content actor-cell">{{ r.created_by ? employeeName(r.created_by) : '历史未记录' }}</text>
     <view v-else-if="col.field" class="cell-content" @tap="editable && emit('edit',r)">
      <BatchValue v-if="col.field.kind==='image' && r.values[col.id]" :field="photoField(col.field)" :value="r.values[col.id]" />
      <text v-else>{{ col.field.kind==='datetime' ? String(r.values[col.id] ?? '—').replace('T',' ') : r.values[col.id] ?? '—' }}</text>
     </view>
    </view>
   </view>
  </view>
 </scroll-view><text v-if="!rows.length && !headerOnly" class="muted">暂无记录</text></view>
</template>
<style scoped>
@import "./green.css";
.sheet {padding:0;overflow:hidden}
.sheet-window {width:100%}
.long-table {height:56vh}
.sheet-table {display:table;table-layout:auto;border-collapse:collapse;min-width:100%}
.sheet-row {display:table-row}
.sheet-row.head {background:#eaf1ed;font-weight:650}
.sheet-cell {display:table-cell;box-sizing:border-box;padding:14rpx 12rpx;border:1rpx solid #e0e8e3;vertical-align:middle}
.cell-content,.heading {display:block;width:max-content;max-width:55vw;white-space:pre-wrap;overflow-wrap:anywhere;word-break:break-word}
.heading {min-width:2em}
.drag-handle,.column-handle {display:flex;gap:8rpx;align-items:center;min-height:56rpx;touch-action:none;user-select:none}
.grip,.row-action {color:#28624a}
.row-action {display:block;font-size:24rpx}
.moving {background:#edf5ef}
.insert-before .sheet-cell {border-top:4rpx solid #277153}
.insert-after .sheet-cell {border-bottom:4rpx solid #277153}
.column-target {box-shadow:inset 4rpx 0 #277153}
</style>
