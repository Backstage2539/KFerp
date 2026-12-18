<template>
  <section class="shortfall" aria-label="前道完工后的补产">
    <strong>{{ entry.source.material_name }} · 前道 {{ entry.source.source_work_order_no }} 已完工</strong>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="result">
      <p>{{ result.status === 'submitted' ? '补产工单已下达' : '已创建补产草稿，请处理以下待办' }} · {{ result.plan_no }}</p>
      <p v-for="issue in blockers" :key="issue.code + issue.message">{{ issue.message }}</p>
      <button type="button" @click="$emit('open-plan', result.id)">查看补产计划</button>
    </template>
    <template v-else>
      <button v-for="plan in preview?.linked_plans || []" :key="plan.id" type="button" @click="$emit('open-plan', plan.id)">{{ plan.status === 'draft' ? '处理补产草稿' : '查看补产计划' }} {{ plan.plan_no }}</button>
      <p v-if="preview" aria-live="polite">{{ preview.output_qty > 0 ? '待补产 ' + preview.output_qty + ' ' + preview.unit : '现有库存和已安排的供应已覆盖缺口' }}</p>
      <button v-if="preview?.output_qty > 0" class="primary" type="button" :disabled="busy" @click="confirm">确认补产</button>
      <button type="button" :disabled="busy" @click="refresh">{{ busy ? '核对中…' : '重新核对差额' }}</button>
    </template>
  </section>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import { apiSend } from '../api/client'
const props = defineProps({ entry: { type: Object, required: true } })
defineEmits(['open-plan'])
const preview = ref(null)
const result = ref(null)
const busy = ref(false)
const error = ref('')
const blockers = computed(() => (result.value?.readiness?.issues || []).filter(issue => issue.severity === 'blocking'))
const endpoint = '/api/production/work-orders/replenishment'
let key = ''
const identity = computed(() => [props.entry.consumerID, props.entry.source.source_work_order_id].join('/'))
function requestBody() {
  return {source_work_order_id: props.entry.source.source_work_order_id, consumer_work_order_ids: [props.entry.consumerID]}
}
async function refresh() {
  const id = identity.value
  busy.value = true
  error.value = ''
  try {
    const next = await apiSend(endpoint + '/preview', {body:requestBody()})
    if (identity.value === id) {
      if (next.version !== preview.value?.version) key = ''
      preview.value = next
    }
  } catch (err) {
    if (identity.value === id) { preview.value = null; error.value = err.message }
  } finally {
    if (identity.value === id) busy.value = false
  }
}
async function confirm() {
  if (busy.value || !preview.value?.output_qty) return
  const id = identity.value
  busy.value = true
  error.value = ''
  key ||= globalThis.crypto?.randomUUID?.() || 'replenish-' + Date.now() + '-' + Math.random().toString(36).slice(2)
  try {
    const plan = await apiSend(endpoint, {body:{...requestBody(),release:true,expected_version:preview.value.version,request_id:key}})
    if (identity.value === id) result.value = plan
  } catch (err) {
    if (identity.value !== id) return
    if (err.status === 409) {
      await refresh()
      if (preview.value) error.value = '供应已变化，请核对最新差额。'
    } else error.value = err.message
  } finally {
    if (identity.value === id) busy.value = false
  }
}
watch(identity, () => { preview.value = null; result.value = null; key = ''; refresh() }, {immediate:true})
</script>
<style scoped>
.shortfall { margin-top: 12px; padding: 12px; background: #fff8ed; border-radius: 8px; }
.shortfall p { margin: 6px 0; }
.shortfall button { margin: 4px 8px 0 0; }
</style>
