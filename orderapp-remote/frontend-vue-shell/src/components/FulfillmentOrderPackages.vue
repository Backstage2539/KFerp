<script setup>
import { ref, watch } from 'vue'
import { apiGet } from '../api/client'

const props = defineProps({ customerId: Number, orderId: Number, customerPortal: Boolean, trackingNo: String })
const packages = ref([]), loading = ref(false), error = ref('')
watch(() => [props.customerId, props.orderId, props.customerPortal], async ([customer, order, portal], _, cleanup) => {
  let current = true
  cleanup(() => { current = false })
  packages.value = []
  error.value = ''
  if (!customer || !order) return
  loading.value = true
  const base = portal ? '/api/customer-processing/portal' : `/api/customer-fulfillment/${customer}`
  try {
    const data = await apiGet(`${base}/orders/${order}/packages`)
    if (current) packages.value = data.packages || []
  } catch (e) {
    if (current) error.value = e.message || '包裹读取失败'
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })
</script>
<template>
  <section class="order-packages">
    <h4>发货包裹</h4>
    <p v-if="loading">正在读取包裹…</p>
    <p v-else-if="error" role="alert">{{ error }}</p>
    <p v-else-if="!packages.length">{{ trackingNo ? '运单号：' + trackingNo : '暂无发货包裹' }}</p>
    <article v-for="pkg in packages" :key="pkg.id">
      <strong>{{ pkg.carrier_name || '承运商待登记' }} · {{ pkg.tracking_no || '待发货' }}</strong>
      <div v-if="pkg.shipped_at">发货时间 {{ pkg.shipped_at }}</div>
      <div v-for="(line, i) in pkg.shipped_items" :key="i">本包实发 {{ line.name }} {{ line.spec }} · {{ line.qty }} {{ line.unit }}</div>
      <div v-if="pkg.shipped_at && !pkg.shipped_items?.length">本包实发数量未记录</div>
      <div v-for="(event, i) in pkg.events" :key="i">{{ event.time }} {{ event.description || event.status }} {{ event.location }}</div>
      <div v-if="pkg.tracking_no && !pkg.events?.length">暂未获取物流轨迹</div>
    </article>
  </section>
</template>
<style scoped>
.order-packages article {padding:8px 0;border-top:1px solid #e1e6e2;line-height:1.6}.order-packages article div {font-size:13px}
</style>
