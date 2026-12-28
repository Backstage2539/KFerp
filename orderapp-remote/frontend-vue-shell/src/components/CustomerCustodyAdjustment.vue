<template>
  <p class="hint">这里只调整客户托管账。更正仓库实物数量请使用「盘点调整」。</p>
  <label>归属客户
    <SearchableSelect v-model="customerId" :options="customers" :disabled="saving"
      :option-label="customerFulfillmentCustomerOptionLabel" :option-meta="customerFulfillmentCustomerOptionMeta"
      placeholder="搜索客户名称" empty-text="没有匹配的履约客户" @input="queueSearch" />
  </label>
  <p v-if="directoryError" class="error" role="alert">{{ directoryError }}</p>
  <p v-if="loading" role="status">正在读取客户库存…</p>
  <p v-else-if="error" class="error" role="alert">{{ error }}</p>
  <form v-if="enabled" @submit.prevent="save">
    <label>类型
      <select v-model="type" :disabled="saving">
        <option value="raw_bean">生豆</option>
        <option value="packaging">包材</option>
        <option value="product">成品</option>
      </select>
    </label>
    <label>名称
      <SearchableSelect :key="type" v-model="itemKey" :options="items" :option-value="keyOf"
        :option-label="row => row.item_name" :option-meta="itemMeta"
        :disabled="saving" empty-value="" placeholder="搜索已有库存" empty-text="没有匹配库存" />
    </label>
    <label class="full">规格<input v-model.trim="spec" :disabled="saving" placeholder="可选" /></label>
    <label>克重增减（g）<input v-model.number="grams" type="number" step="1" :disabled="saving" /></label>
    <label>件数增减（件）<input v-model.number="units" type="number" step="1" :disabled="saving" /></label>
    <small class="full">增加填正数，减少填负数。至少填写一项增减量。</small>
    <label class="full">调整原因<input v-model.trim="note" placeholder="手工调整原因" :disabled="saving" required /></label>
    <p v-if="success" class="full success" role="status">{{ success }}</p>
    <button class="full primary" type="submit" :disabled="!canSave">{{ saving ? '保存中…' : '保存调整' }}</button>
  </form>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import SearchableSelect from './SearchableSelect.vue'
import {
  adjustCustomerFulfillmentCustodyInventory, fetchCustomerFulfillmentCustomers,
  fetchCustomerFulfillmentOptions, fetchCustomerFulfillmentOverview,
} from '../api/customer-fulfillment.js'
import {
  activeCustomerFulfillmentCustomers, customerFulfillmentCustomerOptionLabel,
  customerFulfillmentCustomerOptionMeta, customerFulfillmentWorkbenchSections,
} from '../lib/customer-fulfillment.js'

const emit = defineEmits(['saving'])
const customerId = ref(0)
const customers = ref([])
const directoryError = ref('')
const enabled = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const success = ref('')
const inventory = ref([])
const type = ref('raw_bean')
const itemKey = ref('')
const spec = ref('')
const grams = ref(0)
const units = ref(0)
const note = ref('')
const items = computed(() => inventory.value.filter(row => row.item_type === type.value))
const keyOf = row => JSON.stringify([row.item_id, row.item_name, row.spec])
function itemMeta(row) {
  return [row.spec, row.item_id && '#' + row.item_id, row.quantity_g && row.quantity_g + ' g',
    row.quantity_units && row.quantity_units + ' 件'].filter(Boolean).join(' · ')
}
const item = computed(() => items.value.find(row => keyOf(row) === itemKey.value))
const canSave = computed(() => enabled.value && customerId.value && item.value && !saving.value &&
  note.value && Number.isSafeInteger(grams.value || 0) && Number.isSafeInteger(units.value || 0) &&
  Boolean(grams.value || units.value))

let searchVersion = 0
let searchTimer
function queueSearch(query) {
  clearTimeout(searchTimer)
  const version = ++searchVersion
  searchTimer = setTimeout(() => searchCustomers(query, version), 220)
}
onBeforeUnmount(() => clearTimeout(searchTimer))
async function searchCustomers(query, version) {
  directoryError.value = ''
  try {
    const data = await fetchCustomerFulfillmentCustomers(query)
    if (version === searchVersion && !customerId.value) customers.value = activeCustomerFulfillmentCustomers(data)
  } catch (e) {
    if (version === searchVersion) directoryError.value = e.message || '读取履约客户失败'
  }
}
onMounted(() => searchCustomers('', ++searchVersion))

function resetDelta() {
  grams.value = units.value = 0
  note.value = ''
}
watch(type, () => {
  itemKey.value = spec.value = success.value = ''
  resetDelta()
})
watch(item, row => {
  spec.value = row?.spec || ''
  resetDelta()
  success.value = ''
  if (enabled.value) error.value = ''
})
watch(customerId, async (id, _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  enabled.value = false
  inventory.value = []
  type.value = 'raw_bean'
  itemKey.value = spec.value = error.value = success.value = ''
  resetDelta()
  loading.value = Boolean(id)
  if (!id) {
    if (!searchTimer) queueSearch('')
    return
  }
  clearTimeout(searchTimer)
  searchTimer = undefined
  searchVersion++
  directoryError.value = ''
  try {
    const overview = await fetchCustomerFulfillmentOverview(id)
    if (!current) return
    if (Number(overview.customer_id) !== id) throw new Error('客户信息已变化，请重新选择')
    if (!customerFulfillmentWorkbenchSections(overview.capabilities).inventory) throw new Error('该客户未开通库存托管')
    const data = await fetchCustomerFulfillmentOptions(id)
    if (!current) return
    inventory.value = data.custody_items || []
    enabled.value = true
  } catch (e) {
    if (current) error.value = e.message || '读取客户库存失败'
  } finally {
    if (current) loading.value = false
  }
})

async function save() {
  if (!canSave.value) return
  saving.value = true
  emit('saving', true)
  error.value = success.value = ''
  try {
    const row = await adjustCustomerFulfillmentCustodyInventory(customerId.value, {
      item_type: type.value, item_name: item.value.item_name, spec: spec.value,
      quantity_g_delta: grams.value || 0, quantity_units_delta: units.value || 0, note: note.value,
    })
    success.value = `已调整托管库存 · ${row.item_name} · 余额 ${row.quantity_g} g / ${row.quantity_units} 件`
    resetDelta()
  } catch (e) {
    error.value = e.message || '库存调整失败'
  } finally {
    saving.value = false
    emit('saving', false)
  }
}
</script>

<style scoped>
form { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 12px; }
label { display: grid; gap: 6px; min-width: 0; font-size: 14px; }
input, select, button { box-sizing: border-box; min-width: 0; min-height: 38px; font: inherit; border: 1px solid #d1d5db; border-radius: 6px; padding: 7px 10px; }
.full { grid-column: 1 / -1; }
p { margin: 0; font-size: 14px; line-height: 1.6; }
.hint, small { color: #596579; }
.error { color: #b91c1c; }
.success { color: #047857; }
button { background: #111; color: white; border: 0; cursor: pointer; }
button:disabled { opacity: .45; cursor: default; }
@media (max-width: 480px) { form { grid-template-columns: minmax(0, 1fr); } }
</style>
