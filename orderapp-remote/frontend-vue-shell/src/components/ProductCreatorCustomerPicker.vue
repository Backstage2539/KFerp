<template>
  <div class="creator-customer-picker">
    <SearchableSelect
      :model-value="selectedValue"
      :options="visibleCustomers"
      :option-value="owner ? 'value' : 'id'"
      :option-label="owner ? ownershipFilterOptionLabel : customerLabel"
      :option-meta="customerMeta"
      :disabled="disabled"
      :remote="!owner || !keyword"
      placeholder="搜索客户名称、联系人或手机号"
      empty-text="没有匹配客户"
      @input="search"
      @open="resetSearch"
      @update:model-value="updateCustomer"
      @select="choose"
    />
    <small v-if="searchError" role="status">客户查询失败，请重新输入搜索。</small>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { apiGet } from '../api/client'
import { filterSearchableOptions } from '../lib/searchable-select.js'
import { ownershipFilterOptions, ownershipFilterOptionLabel, ownershipFilterValue, ownerIDForFilter } from '../lib/ownership-filter.js'
import SearchableSelect from './SearchableSelect.vue'

const props = defineProps({
  modelValue: { type: Number, default: 0 },
  owner: { type: String, default: '' },
  allowDeferred: Boolean,
  options: { type: Array, default: () => [] },
  disabled: Boolean,
})
const emit = defineEmits(['update:modelValue', 'select', 'owner-change'])
const keyword = ref('')
const remoteCustomers = ref([])
const selected = ref(null)
const searchError = ref(false)
let timer
let revision = 0

const customerLabel = (row) => row.label || row.name || `客户 ${row.id}`
const customerMeta = (row) => row.id ? [row.code || `#${row.id}`, row.contact, row.phone || row.company_phone].filter(Boolean).join(' · ') : ''
const selectedValue = computed(() => {
  if (!props.owner) return props.modelValue
  if (props.owner === 'factory') return 'factory'
  return props.modelValue > 0 ? ownershipFilterValue(props.modelValue) : 'deferred'
})
const visibleCustomers = computed(() => {
  // Keep the selected owner available to restore on Escape; SearchableSelect filters the menu while typing.
  const rows = props.owner ? props.options : filterSearchableOptions(props.options, keyword.value, customerLabel)
  const choices = new Map([...remoteCustomers.value, ...rows].map(row => [Number(row.id), row]))
  if (selected.value && Number(selected.value.id) === props.modelValue) choices.set(props.modelValue, selected.value)
  if (!props.owner) return [...choices.values()]
  const [factory, ...customers] = ownershipFilterOptions([...choices.values()], { includeAll: false })
  const defaults = [{ ...factory, label: '本公司' }]
  if (props.allowDeferred) defaults.push({ value: 'deferred', label: '客户（由使用者选择）' })
  return [...defaults, ...customers]
})

function search(query) {
  const current = ++revision
  clearTimeout(timer)
  keyword.value = query.trim()
  searchError.value = false
  remoteCustomers.value = []
  if (!keyword.value) return
  const params = new URLSearchParams({ active: 'true', limit: '60', q: keyword.value })
  timer = setTimeout(async () => {
    try {
      const data = await apiGet('/api/customers?' + params)
      if (current === revision) remoteCustomers.value = (data.rows || []).filter(row => row.active !== false && Number(row.id) > 0)
    } catch {
      if (current === revision) searchError.value = true
    }
  }, 220)
}

function resetSearch() {
  search('')
}

function updateCustomer(id) {
  // Typing or clearing the search must not reassign the draft or clear classifications.
  if (!props.owner) emit('update:modelValue', Number(id) || 0)
}

function choose(row) {
  if (row.id) selectCustomer(row)
  if (!props.owner) return
  const customerID = ownerIDForFilter(row.value)
  emit('owner-change', { owner: customerID === 0 ? 'factory' : 'customer', customer_id: customerID || 0 })
  resetSearch()
}

function selectCustomer(row) {
  selected.value = row
  emit('select', row)
}

watch(() => props.modelValue, async (id, _, onCleanup) => {
  if (!id || selected.value?.id === id || props.options.some(row => Number(row.id) === id)) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const data = await apiGet('/api/customers/' + id)
    if (current && Number(data.customer?.id) === id) selectCustomer(data.customer)
  } catch { /* Keep the selected ID unchanged when display metadata is unavailable. */ }
}, { immediate: true })

onBeforeUnmount(() => { revision++; clearTimeout(timer) })
</script>
