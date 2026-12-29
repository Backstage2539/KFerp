<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { apiSend } from '../api/client'
import { processingQuantityStep, validProcessingQuantity } from '../lib/customer-processing-workflow.js'
import { productionCustomerPath } from '../lib/production-customer.js'
import ProcessingPlanSummary from './ProcessingPlanSummary.vue'

const props = defineProps({
  request: { type: Object, required: true },
  customerContextId: { type: [Number, String], default: 0 },
})
const emit = defineEmits(['close', 'arranged'])
const dialog = ref(null)
const preview = ref(null)
const plan = computed(() => preview.value?.processing_plan)
const shortages = computed(() => (plan.value?.nodes || []).filter(node => node.shortage > 0))
const qty = ref('')
const busy = ref('')
const error = ref('')
const available = computed(() => {
  const p = plan.value
  if (!p || !preview.value.can_submit || !(p.ready_qty > 0)) return 0
  if (p.fixed_batch) return p.ready_qty === p.target_qty ? p.ready_qty : 0
  return Math.min(p.ready_qty, p.target_qty)
})
const valid = computed(() => !busy.value && available.value > 0 &&
  validProcessingQuantity(qty.value, plan.value.unit) && Number(qty.value) <= available.value)
let attempt
let active = true

function path(action) {
  return productionCustomerPath('/api/production/processing-requests/' + props.request.request_id + '/' + action, props.customerContextId)
}

async function checkMaterials() {
  if (busy.value) return
  busy.value = 'preview'
  preview.value = null
  attempt = null
  error.value = ''
  try {
    const result = await apiSend(path('preview'), { body: {} })
    if (!active) return
    if (!result?.processing_plan?.revision) throw Error('核料结果不完整，请重新核料。')
    preview.value = result
    qty.value = available.value || ''
  } catch (err) {
    error.value = err.message || '核料失败，请重试。'
  } finally {
    busy.value = ''
  }
}

async function arrange() {
  if (!valid.value) return
  busy.value = 'arrange'
  error.value = ''
  try {
    // Keep the same key on a retry after a lost response.
    if (attempt?.qty !== Number(qty.value)) {
      attempt = { qty: Number(qty.value), plan_revision: plan.value.revision, idempotency_key: crypto.randomUUID() }
    }
    const row = await apiSend(path('arrange'), { body: attempt })
    if (!active) return
    if (row?.id !== props.request.request_id) throw Error('返回订单与本次选择不符，请刷新并核对。')
    emit('arranged', row)
  } catch (err) {
    error.value = err.message || '安排失败，请重试。'
    if (err.status === 409 || err.status === 400) preview.value = null
  } finally {
    busy.value = ''
  }
}

onMounted(() => {
  dialog.value.showModal()
  checkMaterials()
})
onBeforeUnmount(() => { active = false })
</script>

<template>
  <dialog ref="dialog" aria-label="核对客户订单物料" @cancel.prevent="busy !== 'arrange' && emit('close')">
    <header>
      <div>
        <h3>核对物料 · {{ request.request_no }}</h3>
        <p>{{ request.customer_name }} · {{ request.product_name }} · 待安排 {{ plan?.target_qty ?? request.pending_qty }} {{ plan?.unit || request.unit }}</p>
      </div>
      <button type="button" :disabled="busy === 'arrange'" @click="emit('close')">关闭</button>
    </header>
    <p v-if="busy === 'preview'" role="status">正在核对库存和用料…</p>
    <template v-if="plan">
      <ul v-if="plan.fixed_batch && preview.items?.length">
        <li v-for="(item, index) in preview.items" :key="index">
          {{ item.product_name }} {{ item.spec_name }} · {{ item.qty }} {{ item.inventory_unit }}
        </li>
      </ul>
      <ul v-if="shortages.length" class="review-shortages">
        <li v-for="(item, index) in shortages" :key="index">{{ item.name }} 缺 {{ item.shortage }} {{ item.unit }}</li>
      </ul>
      <ProcessingPlanSummary :plan="plan" />
      <p v-if="available">核料不占库存。确认后将安排本批生产，需手动排产的批次会进入「待计划」。</p>
      <p v-else role="status">暂不能安排，请核对物料缺口和生产配置，补料后重新核料。</p>
    </template>
    <footer>
      <p v-if="error" role="alert">{{ error }}</p>
      <button type="button" :disabled="!!busy" @click="checkMaterials">重新核料</button>
      <template v-if="available">
        <strong v-if="plan.fixed_batch">整单安排 {{ available }} {{ plan.unit }}</strong>
        <label v-else>本批数量
          <input v-model="qty" type="number" aria-label="本批数量" :disabled="!!busy"
            :min="processingQuantityStep(plan.unit)" :step="processingQuantityStep(plan.unit)" :max="available" />
          {{ plan.unit }}
        </label>
        <button class="confirm" type="button" :disabled="!valid" @click="arrange">{{ busy === 'arrange' ? '安排中…' : '确认安排' }}</button>
      </template>
    </footer>
  </dialog>
</template>

<style scoped>
dialog{width:min(880px,94vw);max-height:90dvh;box-sizing:border-box;border:0;border-radius:16px;padding:0 18px;color:#203d31;background:white;overflow:auto;overscroll-behavior:contain;font-size:14px;line-height:1.5}
dialog::backdrop{background:#14271f66}
header,footer{display:flex;align-items:center;gap:12px;padding:14px 0;position:sticky;background:white;z-index:1}
header{top:0;justify-content:space-between;border-bottom:1px solid #dce6e0}
footer{bottom:0;flex-wrap:wrap;justify-content:flex-end;border-top:1px solid #dce6e0;margin-top:12px}
footer button:first-of-type{margin-right:auto}
h3,p{margin:0;overflow-wrap:anywhere}
p{color:#526b5d;margin-top:4px}
[role=alert]{flex-basis:100%;color:#a23d18}
button,input{font:inherit;border:1px solid #b4cabc;border-radius:8px;padding:8px 12px;color:#23543f;background:white}
button{white-space:nowrap;cursor:pointer}
input{width:90px;padding:7px}
.confirm{background:#205641;color:white;border-color:#205641}
button:disabled{opacity:.55;cursor:default}
.review-shortages{display:none}
@media(max-width:640px){.review-shortages{display:block;padding:8px 10px;border-radius:8px;background:#fff3e4;color:#8b4e21;list-style:none;overflow-wrap:anywhere}}
</style>
