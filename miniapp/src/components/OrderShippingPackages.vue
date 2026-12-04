<script setup lang="ts">
import { ref, watch } from 'vue'
import { fetchOrderShippingPackages, type DirectShipPackage } from '../api/customerPortal'

const props = defineProps<{ token: string; customerId: number; orderId: number; trackingNo?: string }>()
const packages = ref<DirectShipPackage[]>([])
const loading = ref(false), error = ref('')
watch(() => [props.token, props.customerId, props.orderId] as const, async ([token, customer, order], _, cleanup) => {
  let current = true
  cleanup(() => { current = false })
  error.value = ''
  packages.value = []
  if (!token || !customer || !order) return
  loading.value = true
  try {
    const data = await fetchOrderShippingPackages(token, order)
    if (current) packages.value = data.packages || []
  } catch (e) {
    if (current) error.value = e instanceof Error ? e.message : '包裹读取失败'
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })
</script>
<template>
  <view class="shipping-packages">
    <text class="title">发货包裹</text>
    <text v-if="loading">正在读取包裹…</text>
    <text v-else-if="error">{{ error }}</text>
    <text v-else-if="!packages.length">{{ trackingNo ? '运单号：' + trackingNo : '暂无发货包裹' }}</text>
    <view v-for="pkg in packages" :key="pkg.id" class="package">
      <text selectable>{{ pkg.carrier_name || '承运商待登记' }} · {{ pkg.tracking_no || '待发货' }}</text>
      <text v-if="pkg.shipped_at">发货时间 {{ pkg.shipped_at }}</text>
      <text v-for="(line, i) in pkg.shipped_items" :key="i">本包实发 {{ line.name }} {{ line.spec }} · {{ line.qty }} {{ line.unit }}</text>
      <text v-if="pkg.shipped_at && !pkg.shipped_items?.length">本包实发数量未记录</text>
      <text v-for="(event, i) in pkg.events" :key="i">{{ event.time }} {{ event.description || event.status }} {{ event.location }}</text>
      <text v-if="pkg.tracking_no && !pkg.events?.length">暂未获取物流轨迹</text>
    </view>
  </view>
</template>
<style scoped>
.shipping-packages text {display:block;margin-top:6rpx}.shipping-packages {margin-top:16rpx}.title {font-weight:600}.package {padding:12rpx 0;border-top:1rpx solid #dce2dd}
</style>
