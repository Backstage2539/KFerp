<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { ProcessingRequest } from '../api/customerPortal'
import { productionStatusLabel } from '../utils/customerFulfillment'
import { customerDestinationURL } from '../utils/customerNavigation'

const props = defineProps<{ order: ProcessingRequest; typeName?: string }>()
const navigating = ref(false)
const error = ref('')

function openDestination(destination: 'detail' | 'list') {
  if (navigating.value || (destination === 'detail' && !props.order.id)) return
  error.value = ''
  navigating.value = true
  const callbacks = {
    fail: () => { error.value = destination === 'detail' ? '详情暂时未能打开，请重试或返回工单列表。' : '工单列表暂时未能打开，请重试。' },
    complete: () => { navigating.value = false },
  }
  if (destination === 'detail') {
    uni.navigateTo({ url:'/pages/processing-request-detail/processing-request-detail?id='+props.order.id, ...callbacks })
  } else {
    uni.reLaunch({ url:customerDestinationURL('processing'), ...callbacks })
  }
}
onMounted(() => {
  uni.setNavigationBarTitle({title:'工单已提交'})
  uni.pageScrollTo({scrollTop:0,duration:0})
})
</script>

<template>
  <view class="receipt">
    <text class="heading">工单已提交</text>
    <text v-if="order.work_order_type_name || typeName" class="name">{{ order.work_order_type_name || typeName }}</text>
    <view class="summary">
      <view class="row"><text>工单号</text><text selectable>{{ order.request_no || '待同步' }}</text></view>
      <view class="row"><text>当前状态</text><text>{{ order.status ? productionStatusLabel(order.status,order.work_order_type_name) : '待同步' }}</text></view>
    </view>
    <button class="primary" :disabled="!order.id || navigating" @tap="openDestination('detail')">查看工单详情</button>
    <button class="secondary" :disabled="navigating" @tap="openDestination('list')">返回工单列表</button>
    <text v-if="error" class="warning">{{ error }}</text>
  </view>
</template>

<style scoped>
.receipt,.summary{display:flex;flex-direction:column;gap:20rpx}
.heading{font-size:38rpx;font-weight:700}.name{font-size:29rpx;font-weight:650}
.summary{background:#edf6f0;border-radius:14rpx;padding:24rpx;font-size:27rpx}
.row{display:flex;justify-content:space-between;align-items:center;gap:12rpx}
.primary,.secondary{width:100%;margin:0;font-size:29rpx}
.primary{background:#278456;color:white}.primary[disabled]{background:#e3e9e5;color:#65726b}
.secondary{background:white;color:#278456}.primary::after,.secondary::after{border:0}
.warning{color:#97420a;font-size:25rpx}
</style>
