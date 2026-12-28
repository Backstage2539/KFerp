<template>
  <div class="shipping-correction">
    <div v-if="!open" class="actions">
      <button type="button" @click="begin">更正快递与收件信息</button>
      <button v-if="canSelect" type="button" class="primary" @click="emit('pick')">重新选择快递单</button>
    </div>
    <template v-else>
      <p v-if="loading" role="status">正在核对运单和实际运费…</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <template v-if="snapshot">
        <p>仅更正 ERP 本单记录，不改客户地址簿，不会拦截包裹或更改实际配送地址。已发货和扣库记录保留，不重复发货、扣库或发送通知。</p>
        <fieldset :disabled="saving">
          <label>收件人<input v-model.trim="recipient.receiver_name" aria-label="本单收件人" /></label>
          <label>电话<input v-model.trim="recipient.receiver_phone" type="tel" aria-label="本单收件电话" /></label>
          <label class="wide">单位（选填）<input v-model.trim="recipient.receiver_company" aria-label="本单收件单位" /></label>
          <label class="wide">收件地址（请填完整省市区及详细地址）<textarea v-model.trim="recipient.receiver_address" rows="2" aria-label="本单收件地址" /></label>
          <template v-if="snapshot.tracking_no">
            <label class="wide remove">
              <input v-model="remove" type="checkbox" aria-label="移除错误运单" />
              移除错误运单 {{ snapshot.tracking_no }}
            </label>
            <p v-if="remove" class="wide warning" role="status">保存后将冲回未结实际运费 ¥{{ yuan(snapshot.actual_cents) }}，并反向冲回本票运费调整 ¥{{ yuan(snapshot.billed_cents) }}。请按本单姓名和电话，重新选择同一快递公司的一票运单。</p>
          </template>
          <label class="wide">更正原因（必填）<input v-model.trim="reason" aria-label="更正原因" /></label>
        </fieldset>
      </template>
      <div class="actions">
        <button v-if="snapshot" type="button" class="primary" :disabled="!canSave" @click="save">{{ saving ? '保存中…' : '保存更正' }}</button>
        <button type="button" :disabled="saving" @click="close">取消更正</button>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onUnmounted, reactive, ref } from 'vue'
import { apiGet, apiSend } from '../api/client.js'
import { normalizeTrackingInput } from '../lib/order-shipping.js'

const props = defineProps({ orderId: { type: Number, required: true }, canSelect: Boolean })
const emit = defineEmits(['saved', 'pick'])
const open = ref(false)
const loading = ref(false)
const saving = ref(false)
defineExpose({ saving, open })
const error = ref('')
const snapshot = ref(null)
const remove = ref(false)
const reason = ref('')
const recipient = reactive({ receiver_name: '', receiver_phone: '', receiver_company: '', receiver_address: '' })
const changed = computed(() => Object.keys(recipient).some(key => recipient[key] !== (snapshot.value?.[key] || '')))
const canSave = computed(() => Boolean(snapshot.value && !saving.value && reason.value.trim() &&
  (remove.value || changed.value) && recipient.receiver_name.trim() && recipient.receiver_phone.trim() && recipient.receiver_address.trim()))
const yuan = cents => (Number(cents) / 100).toFixed(2)
let sequence = 0

function close() {
  sequence++
  open.value = false
  snapshot.value = null
  loading.value = false
  error.value = ''
  remove.value = false
  reason.value = ''
}
onUnmounted(close)

async function begin() {
  if (open.value) return
  open.value = true
  loading.value = true
  const token = ++sequence
  try {
    const data = await apiGet('/api/orders/' + props.orderId + '/shipping-correction')
    if (token !== sequence) return
    if (Number(data?.order_id) !== props.orderId || !data.version || normalizeTrackingInput(data.tracking_no).length > 1) {
      throw new Error('订单或运单已变化，请重新打开订单核对')
    }
    for (const key of Object.keys(recipient)) recipient[key] = data[key] || ''
    snapshot.value = data
  } catch (err) {
    if (token === sequence) error.value = err.message || '读取运单失败，请重新打开订单核对'
  } finally {
    if (token === sequence) loading.value = false
  }
}

async function save() {
  if (!canSave.value) return
  const token = sequence
  const orderId = props.orderId
  const body = { version: snapshot.value.version, tracking_no: snapshot.value.tracking_no || '',
    remove_tracking: !!snapshot.value.tracking_no && remove.value, reason: reason.value.trim(), ...recipient }
  saving.value = true
  error.value = ''
  try {
    const data = await apiSend('/api/orders/' + orderId + '/shipping-correction', { body })
    if (token !== sequence) return
    if (!data?.ok) throw new Error('未能确认更正结果，请重新打开订单核对')
    close()
    emit('saved', { orderId, removed: body.remove_tracking })
  } catch (err) {
    if (token === sequence) error.value = err.message || '保存失败，请重新核对运单'
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.shipping-correction { margin-top: 12px; font-size: 14px; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; }
button { cursor: pointer; background: #fff; border: 1px solid #cfc8bf; border-radius: 6px; padding: 8px 12px; font: inherit; }
button.primary { background: #235a42; border-color: #235a42; color: white; }
button:disabled { cursor: not-allowed; opacity: .55; }
p { margin: 0 0 10px; color: #526257; line-height: 1.6; }
[role=alert], .warning { color: #99391e; }
fieldset { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: 10px; padding: 0; border: none; margin: 0 0 12px; min-width: 0; }
label { display: grid; gap: 4px; color: #504a43; }
.wide { grid-column: 1 / -1; }
input, textarea { min-width: 0; width: 100%; box-sizing: border-box; border-radius: 6px; border: 1px solid #cfc8bf; padding: 8px; font: inherit; resize: vertical; }
.remove { display: flex; align-items: center; cursor: pointer; overflow-wrap: anywhere; }
.remove input { width: 17px; height: 17px; flex: none; margin: 0 4px 0 0; }
@media (max-width: 480px) { fieldset { grid-template-columns: minmax(0,1fr); } }
</style>
