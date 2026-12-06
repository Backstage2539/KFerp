<template>
  <div class="creator-customer-picker">
    <SearchableSelect
    :model-value="modelValue"
    :options="visibleCustomers"
    :option-label="customerLabel"
    :option-meta="customerMeta"
    :disabled="disabled"
    :remote="true"
    placeholder="搜索客户名称、联系人或手机号"
    empty-text="没有匹配客户"
    @input="search"
    @open="resetSearch"
    @update:model-value="emit('update:modelValue', Number($event) || 0)"
      @select="selectCustomer"
    />
    <small v-if="searchError" role="status">客户查询失败，请重新输入搜索。</small>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { apiGet } from '../api/client'
import { filterSearchableOptions } from '../lib/searchable-select.js'
import SearchableSelect from './SearchableSelect.vue'

const props = defineProps({
  modelValue: { type: Number, default: 0 },
  options: { type: Array, default: () => [] },
  disabled: Boolean,
})
const emit = defineEmits(['update:modelValue', 'select'])
const keyword = ref('')
const remoteCustomers = ref([])
const selected = ref(null)
const searchError = ref(false)
let timer
let revision = 0

const customerLabel = (row) => row.label || row.name || `客户 ${row.id}`
const customerMeta = (row) => [row.code || `#${row.id}`, row.contact, row.phone || row.company_phone].filter(Boolean).join(' · ')
const visibleCustomers = computed(() => {
  const rows = filterSearchableOptions(props.options, keyword.value, customerLabel)
  const choices = new Map([...remoteCustomers.value, ...rows].map(row => [Number(row.id), row]))
  if (selected.value && Number(selected.value.id) === props.modelValue) choices.set(props.modelValue, selected.value)
  return [...choices.values()]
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
