<script setup lang="ts">
import { roastWeight, roastSummary } from '../utils/roastOrder'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { fetchProcessingRequests, type ProcessingRequest } from '../api/customerPortal'
import { customerUnit } from '../utils/customerInventory'
import { productionStatusLabel } from '../utils/customerFulfillment'

const props = defineProps<{ token: string }>()
const loading = ref(false)
const errorMessage = ref('')
const requests = ref<ProcessingRequest[]>([])
const currentPage = ref(1)
const hasNext = ref(false)
let loadVersion = 0

async function load(page = 1) {
  const version = ++loadVersion
  loading.value = true
  errorMessage.value = ''
  try {
    const result = await fetchProcessingRequests(props.token, page)
    if (version !== loadVersion) return
    requests.value = result.rows || []
    currentPage.value = page
    hasNext.value = Boolean(result.has_next)
  } catch (error) {
    if (version === loadVersion) errorMessage.value = error instanceof Error ? error.message : '生产工单加载失败'
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

function targetSpecLabel(item: {
  bom_spec_id?: number
  spec_name?: string
  bom_spec_name?: string
  spec_label?: string
  inventory_unit?: string
  spec_g?: number
}): string {
  if (Number(item.bom_spec_id || 0) > 0) {
    return String(item.spec_name || item.bom_spec_name || item.spec_label || '').trim() || '当前 BOM 规格'
  }
  return String(item.spec_label || '').trim() || `${Number(item.spec_g || 0)}g`
}

function targetQtyLabel(item: { qty?: number; inventory_unit?: string }): string {
  return String(Number(item.qty || 0)) + ' ' + customerUnit(item.inventory_unit)
}

function openDetail(requestID: number) {
  uni.navigateTo({ url: `/pages/processing-request-detail/processing-request-detail?id=${requestID}` })
}

onMounted(() => { void load() })
onBeforeUnmount(() => { loadVersion++ })
</script>

<template>
  <view class="workspace">
    <view class="panel requests-panel">
      <text class="title">工单记录</text>
      <view v-for="item in requests" :key="item.id" class="request" @tap="openDetail(item.id)">
        <view class="request-head"><text class="line-name">{{ item.work_order_type_name || item.request_no }}</text><text class="status">{{ productionStatusLabel(item.status,item.processing_plan ? '生产需求' : item.work_order_type_name) }}</text></view>
        <text v-if="item.work_order_type_name" class="hint">{{ item.request_no }}</text>
        <text class="hint">申请 {{ item.created_at }}{{ item.expected_completion_date ? ` · 期望 ${item.expected_completion_date}` : '' }}</text>
        <view v-if="item.processing_plan" class="preview-row">
          <text>目标 {{ item.processing_plan.target_qty }} {{ customerUnit(item.processing_plan.unit) }} · 待安排 {{ item.processing_plan.pending_qty }} {{ customerUnit(item.processing_plan.unit) }}</text>
          <text v-if="item.actual_inbound_qty != null" class="hint">累计入库 {{ item.actual_inbound_qty }} {{ customerUnit(item.processing_plan.unit) }}</text>
          <text class="hint">已安排 {{ item.processing_plan.batches?.length || 0 }} 批<template v-if="item.processing_plan.closed_qty"> · 已结束 {{ item.processing_plan.closed_qty }} {{ customerUnit(item.processing_plan.unit) }}</template></text>
        </view>
        <view v-else-if="item.roast_batch" class="preview-row">
          <text>烘焙 {{ roastWeight(item.roast_batch.input_g) }} · {{ roastSummary(item.roast_batch) }}</text>
          <text class="hint">预计熟豆 {{ item.roast_batch.output_g }} g · 余料 {{ item.roast_batch.remaining_g }} g</text>
          <text v-if="item.roast_batch.actual_output_g != null" class="hint">实际熟豆 {{ item.roast_batch.actual_output_g }} g</text>
        </view>
        <view v-for="target in item.items || []" :key="target.id || target.line_no" class="preview-row">
          <text>{{ target.product_name }} · {{ targetSpecLabel(target) }} · {{ targetQtyLabel(target) }}</text>
          <text class="hint">{{ productionStatusLabel(target.status,item.work_order_type_name) }}{{ target.work_order_no ? ` · ${target.work_order_no}` : '' }}</text>
          <text v-if="!item.processing_plan" class="hint">申请 {{ target.qty }} {{ customerUnit(target.inventory_unit) }} · 实际入库 {{ target.actual_inbound_qty || 0 }} {{ customerUnit(target.inventory_unit) }}<template v-if="target.status === 'completed' && Number(target.actual_inbound_qty || 0) < target.qty">（已完工，少产 {{ Number((target.qty - Number(target.actual_inbound_qty || 0)).toFixed(3)) }} {{ customerUnit(target.inventory_unit) }}）</template><template v-else-if="Number(target.actual_inbound_qty || 0) > 0 && Number(target.actual_inbound_qty) < target.qty">（部分完成）</template></text>
        </view>
      </view>
      <view v-if="currentPage>1 || hasNext" class="request-head"><button class="secondary compact" :disabled="loading || currentPage===1" @tap="load(currentPage-1)">上一页</button><text>第 {{currentPage}} 页</text><button class="secondary compact" :disabled="loading || !hasNext" @tap="load(currentPage+1)">下一页</button></view>
      <text v-if="!loading && !requests.length" class="hint">暂无工单</text>
    </view>
    <text v-if="errorMessage" class="error">{{ errorMessage }}</text>
  </view>
</template>

<style scoped>
.workspace,.panel,.request,.preview-row{display:flex;flex-direction:column;gap:15rpx}
.panel{padding:24rpx;margin-bottom:20rpx;border:1rpx solid #e6e0d8;border-radius:8rpx;background:#fff}
.title{font-size:30rpx;font-weight:900}
.line-name{font-size:27rpx;font-weight:800}
.hint{color:#707070;font-size:23rpx;line-height:1.5}
.request-head{display:flex;align-items:center;justify-content:space-between;gap:12rpx}
.secondary{min-height:76rpx;margin:0;border-radius:8rpx;font-size:25rpx;background:#fff;border:1rpx solid #d8d8d8}
.request{padding:16rpx;border:1rpx solid #eee;border-radius:8rpx}
.preview-row{gap:6rpx;padding:12rpx 0;border-top:1rpx solid #eee}
.status{color:#28624a;font-weight:800}
.error{display:block;padding:18rpx;color:#b42318}
</style>
