<template>
  <div class="manual-freight">
    <p v-if="saved" class="recorded" role="status">
      实际运费已录入 ¥{{ money(saved.actual_cents) }} · {{ deltaLabel(saved) }} ¥{{ money(Math.abs(saved.delta_cents)) }}
      <span v-if="saved.confirmation_reason"> · {{ saved.confirmation_reason }}</span>
    </p>
    <p v-else-if="actualCents != null" class="recorded" role="status">实际运费已录入 ¥{{ money(actualCents) }}</p>
    <button v-else-if="!open" type="button" @click="begin">填写实际运费</button>
    <div v-else class="freight-entry" role="group" aria-label="填写实际运费">
      <div class="heading">
        <strong>实际运费</strong>
        <span>{{ preview?.carrier_name }} {{ source.tracking_no }}</span>
      </div>
      <label>
        <span>快递成本（元）</span>
        <input ref="input" v-model="amount" inputmode="decimal" autocomplete="off" aria-label="实际运费（元）"
          :disabled="busy" placeholder="请输入金额" @keydown.enter.prevent="!preview && submit(false)" />
      </label>
      <p>填写本票实际快递成本，不含附加费。{{ cents === 0 ? '成本为 0 时仍可能收取附加费，请核对预览。' : '' }}</p>
      <p v-if="amount.trim() && cents == null" role="alert">请填写有效的非负金额，最多两位小数。</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div v-if="preview" class="review" aria-live="polite">
        <div><strong>待确认入账</strong> · {{ preview.customer_name }} · {{ preview.order_no }}</div>
        <dl>
          <div><dt>快递成本</dt><dd>¥{{ money(preview.actual_cents) }}</dd></div>
          <div><dt>附加费</dt><dd>¥{{ money(preview.surcharge_cents) }}</dd></div>
          <div><dt>最终运费应收</dt><dd>¥{{ money(preview.final_receivable_cents) }}</dd></div>
          <div class="delta"><dt>{{ deltaLabel(preview) }}</dt><dd>¥{{ money(Math.abs(preview.delta_cents)) }}</dd></div>
        </dl>
        <p v-if="preview.confirmation_reason || preview.free_shipping">{{ preview.confirmation_reason || '包邮，仅记录成本' }}</p>
      </div>
      <div class="actions">
        <button v-if="preview" class="primary" type="button" :disabled="busy" @click="submit(true)">{{ saving ? '入账中…' : '确认入账' }}</button>
        <button v-else class="primary" type="button" :disabled="busy || cents == null" @click="submit(false)">{{ busy ? '预览中…' : '预览费用' }}</button>
        <button type="button" :disabled="saving" @click="cancel">取消</button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { apiSend } from '../api/client.js'
import { moneyFromCents as money } from '../lib/customer-billing.js'
import { parseCombinedMoneyCents } from '../lib/combined-order-payment.js'

const props = defineProps({ source: { type: Object, required: true }, actualCents: Number })
const emit = defineEmits(['saved'])
const input = ref(null)
const open = ref(false)
const busy = ref(false)
const saving = ref(false)
defineExpose({ saving })
const amount = ref('')
const error = ref('')
const preview = ref(null)
const saved = ref(null)
const cents = computed(() => {
  try {
    const value = parseCombinedMoneyCents(amount.value)
    return value <= 999999999999 ? value : null
  } catch { return null }
})
const deltaLabel = row => row.delta_cents < 0 ? '本次减少应收' : '本次新增应收'

let sequence = 0
function begin() {
  open.value = true
  nextTick(() => input.value?.focus())
}
function cancel() {
  sequence++
  open.value = false
  busy.value = false
  amount.value = ''
  preview.value = null
  error.value = ''
}
onBeforeUnmount(() => { sequence++ })
watch(amount, () => {
  preview.value = null
  error.value = ''
}, { flush: 'sync' })
watch(() => props.actualCents, value => {
  if (value != null && !saving.value) {
    cancel()
    if (saved.value && saved.value.actual_cents !== value) saved.value = null
  }
})

async function submit(confirm) {
  if (!open.value || busy.value || props.actualCents != null || cents.value == null || confirm !== Boolean(preview.value)) return
  const body = { ...props.source, actual_cents: cents.value }
  if (confirm) body.preview_token = preview.value.preview_token
  const token = ++sequence
  busy.value = true
  saving.value = confirm
  error.value = ''
  try {
    const data = await apiSend('/api/settings/logistics/manual-freight/' + (confirm ? 'confirm' : 'preview'), { body })
    if (token !== sequence) return
    if (data?.order_id !== body.order_id || data.customer_id !== body.customer_id || data.tracking_no !== body.tracking_no ||
        data.actual_cents !== body.actual_cents || !Number.isSafeInteger(data.delta_cents) ||
        (confirm ? !(Number.isSafeInteger(data.entry_id) && data.entry_id > 0)
          : !data.preview_token || !Number.isSafeInteger(data.final_receivable_cents) || !Number.isSafeInteger(data.surcharge_cents))) {
      throw new Error(confirm ? '未能确认入账结果，请重新打开订单核对。' : '运单或费用信息有误，请重新打开订单核对。')
    }
    if (confirm) {
      saved.value = data
      emit('saved', data)
    } else {
      preview.value = data
    }
  } catch (err) {
    if (token !== sequence) return
    preview.value = null
    error.value = err.message || (confirm ? '未能确认入账结果，请重新打开订单核对。' : '预览失败，请重试。')
  } finally {
    if (token === sequence) {
      busy.value = false
      saving.value = false
    }
  }
}
</script>

<style scoped>
.manual-freight { margin-top: 12px; color: #24362c; font-size: 14px; line-height: 1.5; overflow-wrap: anywhere; }
button, input { border: 1px solid #c6d2ca; border-radius: 6px; background: white; padding: 8px 12px; font: inherit; color: inherit; }
button { cursor: pointer; }
button.primary { color: white; background: #235a42; border-color: #235a42; }
button:disabled { opacity: .55; cursor: not-allowed; }
.freight-entry, .review { display: grid; gap: 8px; grid-template-columns: minmax(0, 1fr); }
.freight-entry { border: 1px solid #cedfd2; background: #f5f9f6; border-radius: 8px; padding: 12px; }
.heading, label, .actions { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 10px; }
.heading { justify-content: space-between; }
input { box-sizing: border-box; width: 154px; min-width: 0; max-width: 100%; font-size: 16px; }
p { margin: 0; color: #56655c; font-size: 13px; }
[role=alert] { color: #9d311b; }
dl { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; padding: 10px 0 0; margin: 0; border-top: 1px solid #d4ded6; }
dt { font-size: 13px; }
dd { margin: 2px 0 0; font-size: 16px; font-variant-numeric: tabular-nums; }
.recorded, .delta { color: #175a3d; font-weight: 600; }
@media (max-width: 700px) { dl { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
