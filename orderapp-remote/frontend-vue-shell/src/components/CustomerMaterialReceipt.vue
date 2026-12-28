<template>
  <form class="receipt-form" @submit.prevent="receive">
    <label>查询客户物料<input v-model.trim="search" placeholder="豆种、包材名称或编号" /></label>
    <label>物料
      <select v-model.number="materialId" required>
        <option :value="0">选择客户物料</option>
        <option v-for="row in materials" :key="row.id" :value="row.id">{{ row.name }} · {{ row.code }}</option>
      </select>
    </label>
    <label>收货仓
      <select v-model="warehouse" required>
        <option value="">选择客户仓库</option>
        <option v-for="row in warehouses" :key="row.code" :value="row.code">{{ row.name }}</option>
      </select>
    </label>
    <label>来料批号<input v-model.trim="lot" maxlength="80" required /></label>
    <label>实收数量（{{ material?.unit || '库存单位' }}）<input v-model="quantity" type="number" min="0.001" step="any" required /></label>
    <button class="primary" :disabled="saving || !material || !warehouse">确认来料入库</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="success" role="status">{{ success }}</p>
  </form>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client'
import { customerReceiptPayload } from '../lib/customer-processing-workflow'

const props = defineProps({ customerId: { type: Number, required: true } })
const emit = defineEmits(['received', 'saving'])
const search = ref('')
const materials = ref([])
const warehouses = ref([])
const materialId = ref(0)
const warehouse = ref('')
const lot = ref('')
const quantity = ref('')
const error = ref('')
const success = ref('')
const saving = ref(false)
const material = computed(() => materials.value.find(row => row.id === materialId.value))
let requestKey = ''
let lastPayload = ''
let searchVersion = 0

async function loadMaterials() {
  const version = ++searchVersion
  const params = new URLSearchParams({ owner_type: 'customer', owner_customer_id: props.customerId, q: search.value, limit: 100 })
  try {
    const data = await apiGet('/api/materials?' + params)
    if (version === searchVersion) materials.value = (data.rows || []).filter(row => !row.is_semi_finished)
  } catch (e) {
    if (version === searchVersion) error.value = e.message
  }
}

watch(search, loadMaterials)
onMounted(async () => {
  loadMaterials()
  try {
    const data = await apiGet('/api/stock/warehouses?customer_id=' + props.customerId)
    warehouses.value = (data.rows || []).filter(row => row.active && Number(row.customer_id) === props.customerId)
    if (warehouses.value.length === 1) warehouse.value = warehouses.value[0].code
  } catch (e) {
    error.value = e.message
  }
})

async function receive() {
  if (saving.value) return
  saving.value = true
  emit('saving', true)
  error.value = ''
  success.value = ''
  try {
    const body = customerReceiptPayload(props.customerId, material.value, warehouse.value, lot.value, quantity.value, '')
    const signature = JSON.stringify(body)
    if (signature !== lastPayload) {
      requestKey = crypto.randomUUID()
      lastPayload = signature
    }
    body.request_key = requestKey
    const result = await apiSend('/api/stock/customer-material-receipts', { body })
    success.value = '已入库 ' + result.entry_no + ' · ' + result.items[0].batch_code
    lastPayload = ''
    lot.value = ''
    quantity.value = ''
    emit('received', result)
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
    emit('saving', false)
  }
}
</script>
<style scoped>
.receipt-form { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: end; gap: 14px 12px; }
.receipt-form label { display: grid; min-width: 0; gap: 6px; font-size: 14px; }
.receipt-form input, .receipt-form select, .receipt-form button { box-sizing: border-box; width: 100%; min-width: 0; min-height: 38px; font: inherit; border: 1px solid #d1d5db; border-radius: 6px; padding: 7px 10px; }
.receipt-form button { background: #111; color: white; border: 0; cursor: pointer; }
.receipt-form button:disabled { opacity: .45; cursor: default; }
.receipt-form p { grid-column: 1 / -1; margin: 0; }
.receipt-form .error { color: #b91c1c; }
@media (max-width: 480px) { .receipt-form { grid-template-columns: minmax(0, 1fr); } }
</style>
