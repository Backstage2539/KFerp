<template>
  <section class="history">
    <h3>{{ fees ? '购豆挂耳加工费' : '销售订单附带的挂耳加工' }}</h3>
    <p v-if="error" role="alert">{{ error }} <button @click="load(next)">重试</button></p>
    <p v-if="loading" role="status">正在读取加工记录…</p>
    <article v-for="row in rows" :key="row.source_item_id">
      <div><button class="link-button" @click="$emit('open-order', {id:row.order_id, order_no:row.order_no})">{{ row.order_no }}</button> · <strong>{{ row.product_name }}</strong></div>
      <div>加工 {{ row.processed }} 袋（{{ row.input_grams }}g），{{ row.grams }}g 挂耳预计 {{ row.expected }} 袋，合格 {{ row.qualified }} 袋</div>
      <template v-if="fees">
        <div>预计加工费 ¥{{ money(row.estimate) }} · {{ feeStatus(row) }}</div>
        <div v-if="row.unbilled_actual != null">已完工待出账 ¥{{ money(row.unbilled_actual) }}</div>
        <div v-for="bill in row.bills" :key="bill.number">{{ bill.number }} · 本行出账 ¥{{ money(bill.amount) }} · 已收 ¥{{ money(bill.paid) }} · 待收 ¥{{ money(bill.amount - bill.paid) }}</div>
      </template>
      <template v-else>
        <div v-if="!row.jobs.some(job => job.status !== 'cancelled')">待排产</div>
        <div v-for="job in row.jobs" :key="job.id">{{ job.stage }} · {{ job.number }} · {{ jobStatus(job.status) }}</div>
      </template>
    </article>
    <button v-if="next && !error" :disabled="loading" @click="load(next)">查看更多</button>
    <p v-if="!loading && !error && !rows.length">暂无购豆加工记录</p>
  </section>
</template>
<script setup>
import { ref, watch } from 'vue'
import { apiGet } from '../api/client'
const props = defineProps({customerId: Number, portal: Boolean, fees: Boolean})
defineEmits(['open-order'])
const rows = ref([]), next = ref(0), loading = ref(false), error = ref('')
let sequence = 0
const money = value => Number(value).toFixed(2)
const jobStatus = status => ({released:'已下达',in_progress:'生产中',running:'生产中',completed:'已完工',cancelled:'已取消'}[status] || status)
function feeStatus(row) {
  if (row.unbilled_actual != null) return '已完工待出账'
  if (row.bills?.length) return '已有出账记录'
  return '预计，待完工'
}
async function load(before = 0) {
  const token = ++sequence
  loading.value = true
  error.value = ''
  if (!before) { rows.value = []; next.value = 0 }
  const base = props.portal ? '/api/customer-processing/portal/fulfillment' : `/api/customer-fulfillment/${props.customerId}`
  try {
    const data = await apiGet(`${base}/purchase-processing?fees=${props.fees ? 1 : 0}${before ? '&before=' + before : ''}`)
    if (token === sequence) { rows.value = [...rows.value, ...(data.rows || [])]; next.value = data.next }
  } catch (e) { if (token === sequence) error.value = e.message || '无法读取加工记录' }
  finally { if (token === sequence) loading.value = false }
}
watch(() => [props.customerId, props.portal, props.fees], () => load(), { immediate: true })
</script>
<style scoped>.history { display:grid; gap:.6rem; } .history article { display:grid; gap:.3rem; border-top:1px solid #ddd; padding-block:.65rem; }</style>
