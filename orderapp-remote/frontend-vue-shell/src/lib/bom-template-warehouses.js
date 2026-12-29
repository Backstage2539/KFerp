import { computed, ref, shallowRef, watch } from 'vue'
import { apiGet } from '../api/client.js'

// One lazy catalogue per template editor. Each row only keeps its own temporary filter.
export function useTemplateMaterialWarehouses(ownerID, versionID, materials, ownerLabel) {
  const warehouses = shallowRef(null)
  const loading = ref(false)
  const error = ref('')
  let revision = 0
  watch([ownerID, versionID], () => {
    revision++
    warehouses.value = null
    loading.value = false
    error.value = ''
  }, { flush: 'sync' })

  async function loadWarehouses() {
    const owner = ownerID.value
    if (owner === null || loading.value || warehouses.value !== null) return
    const request = revision
    loading.value = true
    error.value = ''
    try {
      const rows = await apiGet('/api/bom/material-warehouses?owner_customer_id=' + owner)
      if (request !== revision) return
      warehouses.value = rows.filter(row => row.code && (Number(row.customer_id) === 0 || Number(row.customer_id) === owner))
        .map(row => ({ ...row, label: [row.name, ownerLabel(row.customer_id), row.code].filter(Boolean).join(' · ') }))
    } catch (err) {
      if (request !== revision) return
      error.value = err.status === 403 ? '按仓库筛选需要库存查看权限，仍可按物料档案选择。' : '仓库加载失败，请重新展开重试。'
    } finally {
      if (request === revision) loading.value = false
    }
  }

  const warehouseEmptyText = computed(() => loading.value ? '加载仓库中…'
    : error.value || (warehouses.value?.length ? '没有匹配的仓库' : '当前归属暂无可用仓库，可直接选择物料。'))
  const warehouseMaterials = computed(() => {
    const byID = new Map(materials.value.map(material => [material.id, material]))
    const choices = new Map()
    for (const row of warehouses.value || []) {
      const customer = Number(row.customer_id)
      const ids = new Set((row.material_ids || []).map(Number))
      const rows = [...ids].map(id => byID.get(id)).filter(item => item &&
        (!customer || Number(item.owner_customer_id ?? item.customer_id) === customer))
      choices.set(row.code, rows)
    }
    return choices
  })
  function materialChoices(item) {
    return item.warehouse_filter ? warehouseMaterials.value.get(item.warehouse_filter) || [] : materials.value
  }
  function outsideWarehouse(item) {
    return item.component_type === 'material' && item.warehouse_filter && Number(item.material_id) > 0
      && !materialChoices(item).some(row => row.id === Number(item.material_id))
  }
  return { warehouses, loadWarehouses, warehouseEmptyText, materialChoices, outsideWarehouse }
}
