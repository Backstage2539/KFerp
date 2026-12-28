<template>
  <div class="batch-mask" @click.self="close">
    <aside class="batch-drawer" role="dialog" aria-modal="true" aria-label="新建物料">
      <header><h3>新建物料</h3><button type="button" class="secondary" :disabled="saving" @click="close">关闭</button></header>
      <form @submit.prevent="save" novalidate>
        <fieldset :disabled="saving">
          <div class="common">
            <label>归属方
              <strong v-if="lockedCustomerId">{{ customerName || ('客户 #' + lockedCustomerId) }}</strong>
              <SearchableSelect v-else v-model="ownerSelection" :options="ownerOptions" option-value="value"
                :option-label="ownershipFilterOptionLabel" :option-meta="customerOptionMeta" empty-value=""
                :disabled="saving" placeholder="本公司或搜索客户名称" empty-text="没有匹配的客户" />
            </label>
            <label>默认取得方式<select v-model="defaults.supplyMode"><option v-for="mode in supplyModes" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></label>
            <label>默认库存单位<select v-model="defaults.unit"><option v-for="unit in units" :key="unit.code" :value="unit.code">{{ unit.label || unit.code }}</option></select></label>
            <label>默认分组<select v-model="defaults.groupKey" :disabled="catalogLoading"><option value="">未分类</option><option v-for="group in groupOptions" :key="group.key" :value="group.key">{{ group.label }}</option></select></label>
            <label>行业字段模板<select v-model.number="defaults.templateID"><option :value="0">不使用模板</option><option v-for="tpl in templates" :key="tpl.id" :value="tpl.id">{{ tpl.name }}</option></select></label>
          </div>
          <div class="table-scroll">
            <table aria-label="新增物料明细">
              <thead><tr><th>行</th><th>物料名称 *</th><th>批次号</th><th>库存单位</th><th>分组</th><th>取得方式</th><th>警戒线</th><th v-for="field in fields" :key="field.field_key">{{ field.field_key }}</th><th>操作</th></tr></thead>
              <tbody><tr v-for="(row, index) in rows" :key="row.key" :class="{ invalid: errorRow === index + 1 }">
                <td>{{ index + 1 }}</td>
                <td><input v-model.trim="row.name" :aria-label="'第 '+(index+1)+' 行物料名称'" required /></td>
                <td><input v-model.trim="row.batchNo" aria-label="批次号" /></td>
                <td><select v-model="row.unit" aria-label="库存单位"><option value="">默认 · {{ defaults.unit }}</option><option v-for="unit in units" :key="unit.code" :value="unit.code">{{ unit.label || unit.code }}</option></select></td>
                <td><select v-model="row.groupKey" aria-label="分组" :disabled="catalogLoading"><option value="">默认 · {{ defaultGroupLabel }}</option><option value="unclassified">未分类</option><option v-for="group in groupOptions" :key="group.key" :value="group.key">{{ group.label }}</option></select></td>
                <td><select v-model="row.supplyMode" aria-label="取得方式"><option value="">默认 · {{ defaultSupplyLabel }}</option><option v-for="mode in supplyModes" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></td>
                <td><input type="number" v-model="row.minLevel" step="any" min="0" aria-label="警戒线" /></td>
                <td v-for="field in fields" :key="field.field_key"><select v-if="field.field_type === 'select'" v-model="row.fields[field.field_key]" :aria-label="field.field_key"><option value="">不填</option><option v-for="choice in fieldOptions(field)" :key="choice" :value="choice">{{ choice }}</option></select><input v-else v-model="row.fields[field.field_key]" :aria-label="field.field_key" /></td>
                <td><button class="secondary" type="button" :aria-label="'删除第 '+(index+1)+' 行'" @click="rows.splice(index, 1)">删除</button></td>
              </tr></tbody>
            </table>
          </div>
          <button type="button" class="secondary" @click="addRow">添加一行</button>
        </fieldset>
        <p v-if="error || catalogError" role="alert">{{ error || catalogError }}</p>
        <footer><button type="submit" class="primary" :disabled="saving || catalogLoading || !rows.length">{{ saving ? '保存中…' : '保存 '+rows.length+' 种物料' }}</button></footer>
      </form>
    </aside>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { apiSend } from '../api/client'
import { ownershipFilterOptionLabel } from '../lib/ownership-filter.js'
import { customerOptionMeta, materialOwnerOptions, materialOwnerSelection, materialOwnerFromSelection } from '../lib/material-ownership.js'
import { buildMaterialBatch } from '../lib/material-batch'
import { businessGroupClassificationOptions } from '../lib/business-grouping'
import { fetchMaterialCustomerClassifications, materialClassificationGroups, materialClassificationReference } from '../lib/customer-catalog'
import SearchableSelect from './SearchableSelect.vue'

const props = defineProps({
  lockedCustomerId: Number, initialCustomerId: Number, initialOwnerType: String, customerName: String,
  customers: Array, units: Array, templates: Array, factoryGroups: Array, fieldOptions: Function,
})
const emit = defineEmits(['close', 'saved'])
const initialOwner = props.lockedCustomerId ? 'customer' : props.initialOwnerType || ''
const defaults = reactive({
  ownerType: initialOwner, customerID: props.lockedCustomerId || props.initialCustomerId || 0,
  unit: 'kg', supplyMode: initialOwner === 'customer' ? 'customer_supplied' : 'purchase', groupKey: '', templateID: 0,
})
const ownerOptions = computed(() => materialOwnerOptions(props.customers))
const ownerSelection = computed({
  get: () => materialOwnerSelection(defaults.ownerType, defaults.customerID),
  set: value => Object.assign(defaults, materialOwnerFromSelection(value, defaults.ownerType)),
})
const saving = ref(false)
const error = ref('')
const catalogError = ref('')
const catalogLoading = ref(false)
const customerCatalog = ref(null)
const rows = ref([])
let nextKey = 1
let lastBody = ''
let requestKey = ''
function addRow() {
  rows.value.push({ key: nextKey++, name: '', batchNo: '', unit: '', groupKey: '', supplyMode: '', minLevel: '', fields: {} })
}
addRow()
const errorRow = computed(() => Number(error.value.match(/第\s*(\d+)\s*行/)?.[1] || 0))
const supplyModes = computed(() => [
  ...(defaults.ownerType === 'customer' ? [{ value: 'customer_supplied', label: '客户物料' }] : []),
  { value: 'purchase', label: '外购' }, { value: 'manufacture', label: '自制' },
])
const fields = computed(() => (props.templates.find(t => t.id === defaults.templateID)?.fields || []).slice().sort((a, b) => a.sort_order - b.sort_order))
const groupOptions = computed(() => {
  const customer = defaults.ownerType === 'customer'
  const groups = customer ? materialClassificationGroups(customerCatalog.value, props.factoryGroups) : props.factoryGroups
  return businessGroupClassificationOptions(groups, { selectedTemplateIDs: groups.map(g => g.id), usageKey: customer && customerCatalog.value?.mode === 'customer' ? '' : 'material_catalog' }).map(opt => ({
    ...opt,
    label: [opt.group_name, opt.path_label].filter(Boolean).join(' / '),
    ...(customer ? materialClassificationReference(customerCatalog.value, opt.group_id, opt.group_item_id) : {}),
  }))
})
const defaultGroupLabel = computed(() => groupOptions.value.find(option => option.key === defaults.groupKey)?.label || '未分类')
const defaultSupplyLabel = computed(() => supplyModes.value.find(option => option.value === defaults.supplyMode)?.label || '')
watch(() => defaults.ownerType, owner => {
  defaults.supplyMode = owner === 'customer' ? 'customer_supplied' : 'purchase'
  if (owner !== 'customer') defaults.customerID = 0
  rows.value.forEach(row => { row.supplyMode = '' })
})
watch(() => [defaults.ownerType, defaults.customerID], async ([owner, id], _, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  defaults.groupKey = ''
  for (const row of rows.value) row.groupKey = ''
  customerCatalog.value = null
  catalogError.value = ''
  catalogLoading.value = owner === 'customer' && Boolean(id)
  if (!catalogLoading.value) return
  try {
    const result = await fetchMaterialCustomerClassifications(id)
    if (active) customerCatalog.value = result
  } catch (err) {
    if (active) catalogError.value = err.message || '读取客户分组失败'
  } finally {
    if (active) catalogLoading.value = false
  }
}, { immediate: true })
function close() { if (!saving.value) emit('close') }
async function save() {
  if (saving.value || catalogLoading.value) return
  error.value = ''
  saving.value = true
  try {
    const body = buildMaterialBatch(defaults, rows.value, groupOptions.value, fields.value)
    const signature = JSON.stringify(body)
    if (signature !== lastBody) {
      requestKey = globalThis.crypto?.randomUUID?.() || `materials-${Date.now()}-${Math.random().toString(36).slice(2)}`
      lastBody = signature
    }
    const result = await apiSend('/api/materials/batch', { body, headers: { 'Idempotency-Key': requestKey } })
    emit('saved', result.rows)
  } catch (err) {
    error.value = err.message || '保存物料失败，请重试'
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.batch-mask { position: fixed; inset: 0; z-index: 80; display: flex; justify-content: flex-end; background: #17263455; }
.batch-drawer { width: min(1200px, 100%); height: 100%; overflow: auto; box-sizing: border-box; padding: 22px; background: white; color: #1f3446; }
header, footer { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
h3 { margin: 0; }
button { min-height: 36px; border-radius: 6px; border: 1px solid #1f1f1f; padding: 0 12px; font: inherit; background: white; cursor: pointer; }
button:disabled { opacity: .55; cursor: not-allowed; }
button.primary { background: #1f1f1f; color: white; }
fieldset { border: 0; margin: 0; padding: 0; min-width: 0; }
.common { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 14px; margin: 20px 0; }
label { display: grid; align-content: start; gap: 6px; font-size: 13px; }
input, select { box-sizing: border-box; width: 100%; min-height: 36px; padding: 5px 8px; border: 1px solid #cbd5dc; border-radius: 5px; }
.table-scroll { overflow: auto; margin-bottom: 10px; }
table { border-collapse: collapse; width: 100%; }
th, td { padding: 7px; text-align: left; white-space: nowrap; border-bottom: 1px solid #e0e6e9; }
th { background: #f4f7f9; font-size: 13px; }
td input, td select { min-width: 92px; }
td:nth-child(2) input { min-width: 155px; }
.invalid { background: #fff1ee; }
p[role=alert] { color: #ab3629; }
footer { margin-top: 16px; justify-content: flex-end; }
@media (max-width: 620px) { .batch-drawer { padding: 12px; } .common { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
