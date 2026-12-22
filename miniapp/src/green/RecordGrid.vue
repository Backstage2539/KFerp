<script setup lang="ts">
import type {Column,TableRow} from './records'
import type {Field} from '../utils/greenBatch'
import BatchValue from './BatchValue.vue'
defineProps<{rows:TableRow[];columns:Column[];editable?:boolean;history?:boolean}>()
const emit=defineEmits<{edit:[row:TableRow];audit:[row:TableRow]}>()
function photoField(c:Column):Field{return {id:c.id,name:c.name,kind:'image',active:true,group:''}}
</script>
<template>
 <view v-if="rows.length" class="section sheet"><scroll-view scroll-x>
  <view class="sheet-row head"><text v-if="editable || history" class="edit-cell">记录</text><text v-for="c in columns" :key="c.id" class="data-cell">{{ c.name }}{{ c.deleted?'（已删除）':'' }}</text></view>
  <view v-for="r in rows" :key="r.id" class="sheet-row">
   <text v-if="editable" class="edit-cell action" @tap="emit('edit',r)">更正 ›</text>
   <text v-else-if="history" class="edit-cell action" @tap="emit('audit',r)">更正记录 ›</text>
   <view v-for="c in columns" :key="c.id" class="data-cell">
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
.sheet-row {display:flex;min-width:100%;width:max-content;border-bottom:1rpx solid #dce5df}
.sheet-row.head {background:#eaf1ed;font-weight:650}
.edit-cell,.data-cell {box-sizing:border-box;padding:18rpx 12rpx;flex:0 0 190rpx;width:190rpx;overflow-wrap:anywhere;border-right:1rpx solid #e5ebe7}
.data-cell {flex-grow:1}
.edit-cell {flex-basis:120rpx;width:120rpx;white-space:nowrap}
</style>
