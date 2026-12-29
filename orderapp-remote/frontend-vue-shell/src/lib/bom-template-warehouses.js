import { computed, ref, shallowRef, watch } from 'vue'
import { apiGet } from '../api/client.js'
import { bomProductOptionLabel, materialOptionLabel } from './bom.js'

function productKey(productID, specID = 0) {
  return 'product:' + productID + ':' + specID
}

export function templateObjectKey(item) {
  if (item.component_type === 'product') {
    return productKey(item.component_product_id, item.warehouse_filter ? item.component_bom_spec_id : 0)
  }
  return item.material_id ? 'material:' + item.material_id : ''
}

export function templateProductLabel(product, spec, owner) {
  return [bomProductOptionLabel(product), spec?.name, spec?.bom_spec_id && '#' + spec.bom_spec_id, spec?.inventory_unit, owner].filter(Boolean).join(' · ')
}

// One lazy catalogue per template editor. Each row only keeps its own temporary filter.
export function useTemplateWarehouses(ownerID, versionID, materials, products, ownerLabel) {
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
      error.value = err.status === 403 ? '按仓库筛选需要库存查看权限，仍可按档案选择。' : '仓库加载失败，请重新展开重试。'
    } finally {
      if (request === revision) loading.value = false
    }
  }

  const warehouseEmptyText = computed(() => loading.value ? '加载仓库中…'
    : error.value || (warehouses.value?.length ? '没有匹配的仓库' : '当前归属暂无可用仓库，可直接选择对象。'))
  function productChoice(product, spec) {
    const owner = ownerLabel(product.owner_customer_id ?? product.customer_id)
    return {
      ...product,
      value: productKey(product.id, spec?.bom_spec_id),
      type: 'product',
      spec,
      label: templateProductLabel(product, spec, owner),
    }
  }

  const archive = computed(() => {
    const materialRows = materials.value.map(material => ({
      ...material, value: 'material:' + material.id, type: 'material', label: materialOptionLabel(material),
    }))
    return { materialRows, all: materialRows.concat(products.value.map(product => productChoice(product))) }
  })

  const byWarehouse = computed(() => {
    const materialIndex = new Map(archive.value.materialRows.map(row => [row.id, row]))
    const productIndex = new Map(products.value.map(row => [row.id, row]))
    const result = new Map()
    for (const warehouse of warehouses.value || []) {
      const customer = Number(warehouse.customer_id)
      const ids = new Set((warehouse.material_ids || []).map(Number))
      const materialRows = [...ids].map(id => materialIndex.get(id)).filter(item => item &&
        (!customer || Number(item.owner_customer_id ?? item.customer_id) === customer))
      const all = [...materialRows]
      const added = new Set()
      for (const row of warehouse.product_specs || []) {
        // 客户库存可以持有工厂商品。仓库接口已核实货权，此处只与可用商品档案相交。
        const product = productIndex.get(Number(row.product_id))
        const specID = Number(row.bom_spec_id)
        const unit = String(row.inventory_unit || '').trim()
        if (!product || !(specID > 0) || !unit) continue
        const option = productChoice(product, { bom_spec_id: specID, name: row.bom_spec_name, inventory_unit: unit })
        if (added.has(option.value)) continue
        added.add(option.value)
        all.push(option)
      }
      result.set(warehouse.code, { materialRows, all })
    }
    return result
  })

  function objectChoices(item, ratioOnly = false) {
    const group = item.warehouse_filter ? byWarehouse.value.get(item.warehouse_filter) : archive.value
    return (ratioOnly ? group?.materialRows : group?.all) || []
  }
  function outsideWarehouse(item) {
    if (!item.warehouse_filter || !(item.material_id || item.component_product_id)) return false
    const key = templateObjectKey(item)
    return !objectChoices(item).some(row => row.value === key)
  }
  return { warehouses, loadWarehouses, warehouseEmptyText, objectChoices, outsideWarehouse }
}
