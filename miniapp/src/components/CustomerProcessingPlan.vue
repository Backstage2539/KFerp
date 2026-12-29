<script setup lang="ts">
import {computed} from 'vue'
import type { ProcessingPlan } from '../api/customerPortal'
import { customerUnit } from '../utils/customerInventory'
import { productionStatusLabel } from '../utils/customerFulfillment'

const props = defineProps<{plan:ProcessingPlan; snapshot?:boolean; canSubmit?:boolean; requestId?:number; inbound?:number}>()
function openBatch(id?: number) {
  if (!id || !Number.isSafeInteger(id) || id <= 0) return
  uni.navigateTo({url:'/pages/processing-request-detail/processing-request-detail?id=' + id})
}
const unit = computed(() => customerUnit(props.plan.unit))
const hasShortBatch = computed(() => props.plan.pending_qty > 0 && props.plan.batches?.some(batch =>
  batch.status === 'completed' && batch.actual_qty != null && batch.actual_qty < batch.qty))
const operations = computed(() => {
  const steps = (props.plan.nodes || []).filter(node => node.operation)
    .sort((a,b) => b.depth-a.depth)
    .map(({operation,produce,unit}) => ({operation,produce,unit}))
  if (props.plan.output_operation) {
    steps.push({operation:props.plan.output_operation,produce:props.plan.snapshot_qty ?? props.plan.target_qty,unit:props.plan.unit})
  }
  return steps
})
function amount(qty?:number,rawUnit?:string) {
  return qty == null ? '未记录' : qty + ' ' + customerUnit(rawUnit)
}
</script>

<template>
  <view class="plan">
    <view v-if="snapshot" class="progress">
      <text class="title">生产进度</text>
      <text>目标 {{ plan.target_qty }} {{ unit }} · 待安排 {{ plan.pending_qty }} {{ unit }}</text>
      <text v-if="inbound != null">累计入库 {{ inbound }} {{ unit }}</text>
      <text v-if="plan.closed_qty">已结束 {{ plan.closed_qty }} {{ unit }}</text>
      <text v-if="hasShortBatch" class="warn">有批次实际入库少于计划，全单合计待安排 {{ plan.pending_qty }} {{ unit }}。</text>
      <text v-else-if="plan.pending_qty" class="muted">上次核料可做 {{ plan.ready_qty }} {{ unit }}，工厂补料后可继续分批安排。</text>
      <view v-for="(batch,index) in plan.batches || []" :key="batch.request_no || index" class="batch">
        <view class="ref">
          <text>第 {{ index+1 }} 批</text>
          <button v-if="batch.id && batch.id !== requestId && batch.request_no" class="batch-link" @tap="openBatch(batch.id)">{{ batch.request_no }}</button>
          <text v-else>{{ batch.request_no }}</text>
        </view>
        <text>计划 {{ batch.qty }} {{ unit }}<template v-if="batch.status === 'completed' && batch.actual_qty != null"> · 实际入库 {{ batch.actual_qty }} {{ unit }}</template> · {{ productionStatusLabel(batch.status,'批次') }}</text>
      </view>
      <text v-if="!plan.batches?.length && plan.pending_qty" class="muted">暂无已安排批次</text>
    </view>
    <view class="top">
      <text class="title">BOM 依赖与库存</text>
      <text class="muted">{{ snapshot ? '上次核料快照' : '试算不占用库存' }}<template v-if="snapshot && plan.snapshot_qty"> · {{ plan.snapshot_qty }} {{ unit }}</template></text>
    </view>
    <view v-for="(node,index) in plan.nodes || []" :key="index" class="part" :style="{marginLeft: Math.min(3,node.depth || 0)*16+'rpx'}">
      <view class="top">
        <text class="name">{{ node.name }}</text>
        <text v-if="node.owner_type" class="muted">{{ node.owner_type==='factory'?'厂供':'客供' }}</text>
      </view>
      <text>需求 {{ amount(node.required,node.unit) }} · 可用 {{ amount(node.available,node.unit) }}</text>
      <view class="actions">
        <text>库存抵扣 {{ amount(node.used,node.unit) }}</text>
        <text v-if="node.produce">需生产 {{ amount(node.produce,node.unit) }}</text>
        <text v-if="node.shortage" class="warn">缺 {{ amount(node.shortage,node.unit) }}</text>
      </view>
    </view>
    <text v-if="!plan.nodes?.length" class="muted">暂无用料明细</text>
    <view v-if="operations.length" class="steps">
      <text class="title">本单工序</text>
      <view v-for="(node,index) in operations" :key="index" class="top">
        <text>{{ node.operation }}</text>
        <text>{{ node.produce ? amount(node.produce,node.unit) : '无需生产' }}</text>
      </view>
    </view>
    <view v-if="!snapshot" class="summary" :class="{short:plan.ready_qty < plan.target_qty}">
      <text class="name">当前可做 {{ plan.ready_qty }} / {{ plan.target_qty }} {{ unit }}</text>
      <text v-if="canSubmit && plan.ready_qty < plan.target_qty">可先提交全部需求，齐料部分先安排，其余待补料后分批生产。</text>
    </view>
  </view>
</template>

<style scoped>
.ref{display:flex;align-items:center;gap:10rpx;flex-wrap:wrap}
.batch-link{color:#155c42;font-size:24rpx;background:transparent;line-height:1.5;text-decoration:underline;padding:8rpx 0;margin:0;overflow-wrap:anywhere}
.batch-link::after{border:none}
.plan,.progress,.steps,.part,.summary{display:flex;flex-direction:column;gap:12rpx}
.plan{color:#253e33;background:#fff;border:1rpx solid #dce7df;border-radius:20rpx;padding:24rpx;margin-bottom:18rpx;font-size:25rpx;line-height:1.55;overflow-wrap:anywhere}
.top,.batch,.actions{display:flex;justify-content:space-between;gap:12rpx;flex-wrap:wrap;align-items:center}
.name,.title{font-weight:700}.title{font-size:29rpx}.muted{color:#64746d;font-size:23rpx}
.progress,.steps,.part{padding:14rpx 0;border-bottom:1rpx solid #e7eee8}
.part{border-left:4rpx solid #bad6c8;padding-left:16rpx;gap:6rpx}
.actions{justify-content:flex-start;color:#206745}.summary{background:#e7f5ed;padding:16rpx;border-radius:12rpx}
.short,.warn{color:#91451b}.short{background:#fff3e3}.batch{font-size:24rpx}
</style>
