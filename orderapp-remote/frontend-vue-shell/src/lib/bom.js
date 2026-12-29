export function normalizedBomProductKind(row = {}) {
  const kind = String(row.product_kind || row.productKind || '').trim().toLowerCase()
  return kind || 'roasted_bean'
}

export function isActiveBomProductOption(row = {}) {
  if (row.active === false || row.active === 0) return false
  const status = String(row.status || row.product_status || row.productStatus || '').trim().toLowerCase()
  if (['inactive', 'disabled', 'deprecated', 'deactivated', 'archived', 'false', '0', '失效'].includes(status)) return false
  return true
}

export function isBomProductCandidate(row = {}) {
  return isActiveBomProductOption(row) && normalizedBomProductKind(row) !== 'green_bean'
}

export function isProductionBomOutputProductCandidate(row = {}) {
  return isActiveBomProductOption(row)
}

export function bomProductCode(row = {}) {
  const explicit = String(row.product_code || row.productCode || row.sku_code || row.skuCode || row.code || '').trim()
  if (explicit) return explicit
  const id = Number(row.product_id || row.productID || row.id || 0)
  return id > 0 ? `SKU-${String(id).padStart(6, '0')}` : ''
}

export function bomProductOptionLabel(row = {}) {
  const name = String(row.name || row.product_name || row.productName || row.product || '').trim()
  const code = bomProductCode(row)
  if (!name) return code
  if (!code || name.toLowerCase().includes(code.toLowerCase())) return name
  return `${code} ${name}`
}

export function materialOptionLabel(row = {}) {
  const name = String(row.name || row.material_name || row.materialName || '').trim()
  const code = String(row.product_code || row.productCode || row.code || '').trim()
  const base = !name ? (code || `物料 #${Number(row.material_id || row.id || 0)}`) : (!code || name.toLowerCase().includes(code.toLowerCase()) ? name : `${code} ${name}`)
  const hasOwner = Object.hasOwn(row, 'owner_customer_id') || Object.hasOwn(row, 'customer_id') || Boolean(String(row.owner_name || '').trim())
  if (!hasOwner) return base
  const ownerID = Number(row.owner_customer_id ?? row.customer_id ?? 0)
  const owner = String(row.owner_name || '').trim() || (ownerID > 0 ? `客户 #${ownerID}` : '本公司')
  return `${base} · 归属：${owner}`
}

export function moveBomDraftVariant(variants, index, step) {
  const target = index + step
  if (Math.abs(step) !== 1 || !variants[index] || !variants[target]) return false

  // Keep the existing position numbers. Older drafts may have ties, including all zeros.
  const orders = variants.map(variant => Number(variant.sort_order || 0))
  const [moved] = variants.splice(index, 1)
  variants.splice(target, 0, moved)
  variants.forEach((variant, i) => {
    variant.sort_order = i ? Math.max(orders[i], variants[i - 1].sort_order + 1) : orders[i]
  })
  return true
}

export function nextSpecKey(existingKeys = []) {
  let max = 0
  for (const raw of existingKeys) {
    const match = /^spec-(\d+)$/.exec(String(raw || '').trim().toLowerCase())
    if (match) {
      const n = Number(match[1])
      if (Number.isFinite(n) && n > max) max = n
    }
  }
  return `spec-${max + 1}`
}

export function assignVariantSpecKeys(variants = []) {
  const rows = Array.isArray(variants) ? variants : []
  const existing = new Set()
  for (const variant of rows) {
    const key = String(variant?.spec_key || '').trim()
    if (!key) continue
    const normalized = key.toLowerCase()
    if (existing.has(normalized)) throw new Error(`规格键重复：${key}`)
    existing.add(normalized)
  }
  for (const variant of rows) {
    if (!String(variant?.spec_key || '').trim()) {
      const generated = nextSpecKey([...existing])
      variant.spec_key = generated
      existing.add(generated.toLowerCase())
    }
  }
  return rows
}

export function bomRowCustomerID(row = {}) {
  return Number(row.customer_id ?? row.customerID ?? 0)
}

function bomOrderUsageCount(row = {}) {
  const raw = row.order_usage_count ?? row.orderUsageCount ?? row.order_count ?? row.orderCount ?? 0
  const value = Number(raw || 0)
  return Number.isFinite(value) ? value : 0
}

export function sortBomContextProducts(rows = [], customerID = 0) {
  const selectedCustomerID = Number(customerID || 0)
  return [...rows].sort((a, b) => {
    if (selectedCustomerID > 0) {
      const aOwned = bomRowCustomerID(a) === selectedCustomerID ? 0 : 1
      const bOwned = bomRowCustomerID(b) === selectedCustomerID ? 0 : 1
      if (aOwned !== bOwned) return aOwned - bOwned
    }
    const usageDiff = bomOrderUsageCount(b) - bomOrderUsageCount(a)
    if (usageDiff !== 0) return usageDiff
    return String(a.name || a.product || '').localeCompare(String(b.name || b.product || ''))
  })
}

export function filterBomContextProducts(rows = [], customerID = 0) {
  const selectedCustomerID = Number(customerID || 0)
  return sortBomContextProducts(rows.filter((row) => {
    if (!isBomProductCandidate(row)) return false
    const rowCustomerID = bomRowCustomerID(row)
    return selectedCustomerID > 0 ? rowCustomerID === 0 || rowCustomerID === selectedCustomerID : rowCustomerID === 0
  }), selectedCustomerID)
}

export function filterBomRowsByProductFocus(rows = [], productID = 0) {
  const focusProductID = Number(productID || 0)
  if (focusProductID <= 0) return rows
  return rows.filter((row) => Number(row.product_id || row.id || 0) === focusProductID)
}

function firstPresent(...values) {
  return values.find((value) => value !== undefined && value !== null && value !== '')
}

export function productionBomOutputIdentity(row = {}) {
  const explicitType = String(row.output_type || row.outputType || '').trim().toLowerCase()
  const type = explicitType === 'material' || (!explicitType && Number(row.output_material_id || row.outputMaterialID || 0) > 0)
    ? 'material'
    : 'product'
  const typedID = type === 'material'
    ? Number(row.output_material_id || row.outputMaterialID || 0)
    : Number(row.output_product_id || row.outputProductID || row.product_id || 0)
  const genericID = Number(row.output_id || row.outputID || 0)
  return {
    type,
    id: genericID > 0 ? genericID : typedID,
    name: String(type === 'material'
      ? (row.output_material_name || row.outputMaterialName || row.output_name || row.outputName || '')
      : (row.output_product_name || row.outputProductName || row.output_name || row.outputName || row.product_name || '')).trim(),
    code: String(type === 'material'
      ? (row.output_material_code || row.outputMaterialCode || row.output_code || row.outputCode || '')
      : (row.output_product_code || row.outputProductCode || row.output_code || row.outputCode || row.product_code || '')).trim(),
    unit: String(row.output_unit || row.outputUnit || '').trim(),
  }
}

export function productionBomOutputPayload(row = {}) {
  const identity = productionBomOutputIdentity(row)
  return {
    output_type: identity.type,
    output_id: identity.id,
    output_product_id: identity.type === 'product' ? identity.id : 0,
    output_material_id: identity.type === 'material' ? identity.id : 0,
  }
}

export function productionBomOutputLabel(row = {}) {
  const identity = productionBomOutputIdentity(row)
  const typeLabel = identity.type === 'material' ? '物料' : '商品'
  const name = identity.name || identity.code || (identity.id > 0 ? `#${identity.id}` : '未设置')
  return `${typeLabel} · ${name}`
}

export function productionBomDetailAsRecipeDetail(detail = {}, fallback = {}) {
  const output = productionBomOutputIdentity({ ...fallback, ...detail })
  const bomID = Number(firstPresent(detail.id, detail.production_bom_id, fallback.production_bom_id, fallback.id, 0))
  const versionID = Number(firstPresent(detail.latest_version_id, detail.latest_bom_version_id, fallback.production_bom_version_id, fallback.latest_version_id, 0))
  const versionNo = String(firstPresent(detail.latest_version_no, detail.latest_bom_version_no, fallback.production_bom_version_no, fallback.latest_version_no, fallback.latest_bom_version_no, '')).trim()
  const items = Array.isArray(detail.items) ? detail.items : []
  const totalRatio = items.reduce((sum, item) => {
    if ((item?.component_type || 'material') !== 'material') return sum
    if ((item?.consume_unit || 'ratio_pct') !== 'ratio_pct') return sum
    return sum + Number(item?.ratio_pct || 0)
  }, 0)

  return {
    product_id: output.type === 'product' ? output.id : 0,
    product: output.name || '未设置产出对象',
    product_name: output.name || '未设置产出对象',
    output_type: output.type,
    output_id: output.id,
    output_name: output.name,
    output_code: output.code,
    output_material_id: output.type === 'material' ? output.id : 0,
    output_material_name: output.type === 'material' ? output.name : '',
    output_material_code: output.type === 'material' ? output.code : '',
    output_product_id: Number(firstPresent(detail.output_product_id, fallback.output_product_id, 0)),
    output_product_name: detail.output_product_name || fallback.output_product_name || '',
    output_product_code: detail.output_product_code || fallback.output_product_code || '',
    product_kind: 'roasted_bean',
    roast_level: '',
    status: detail.status === 'inactive' ? 'inactive' : 'active',
    items,
    total_ratio: totalRatio,
    expected_loss_rate: Number(firstPresent(detail.expected_loss_rate, fallback.expected_loss_rate, 0)),
    expected_yield_rate: Number(firstPresent(detail.expected_yield_rate, detail.yield_rate, fallback.expected_yield_rate, fallback.yield_rate, 0)),
    yield_rate: Number(firstPresent(detail.yield_rate, detail.expected_yield_rate, fallback.yield_rate, fallback.expected_yield_rate, 0)),
    updated_at: detail.updated_at || fallback.updated_at || '',
    can_edit_bom: true,
    bom_source_type: 'unbound_production_bom',
    effective_product_id: 0,
    effective_bom_version_id: versionID,
    production_bom_id: bomID,
    production_bom_code: detail.code || detail.production_bom_code || fallback.production_bom_code || fallback.code || '',
    production_bom_name: detail.name || detail.production_bom_name || fallback.production_bom_name || fallback.name || '',
    production_bom_group_id: Number(firstPresent(detail.business_group_id, detail.group_id, detail.production_bom_group_id, fallback.business_group_id, fallback.production_bom_group_id, fallback.group_id, 0)),
    production_bom_group_name: detail.business_group_name || detail.group_name || detail.production_bom_group_name || fallback.business_group_name || fallback.production_bom_group_name || fallback.group_name || '',
    production_bom_group_category_id: Number(firstPresent(detail.group_item_id, detail.business_group_item_id, detail.group_category_id, detail.production_bom_group_category_id, fallback.group_item_id, fallback.business_group_item_id, fallback.production_bom_group_category_id, fallback.group_category_id, 0)),
    production_bom_group_category_name: detail.group_item_name || detail.group_category_name || detail.production_bom_group_category_name || fallback.group_item_name || fallback.production_bom_group_category_name || fallback.group_category_name || '',
    production_bom_version_id: versionID,
    production_bom_version_no: versionNo,
    latest_bom_version_id: versionID,
    latest_bom_version_no: versionNo,
    is_latest_bom_version: true,
    referenced_products: Array.isArray(detail.referenced_products) ? detail.referenced_products : [],
    used_by_boms: Array.isArray(detail.used_by_boms) ? detail.used_by_boms : [],
  }
}

export function filterProductionBomCatalog(rows = [], { status = 'active', query = '', groupID = 0, groupItemID = 0 } = {}) {
  const statusMode = String(status || 'active').trim().toLowerCase()
  const keyword = String(query || '').trim().toLowerCase()
  const selectedGroupID = Number(groupID || 0)
  const selectedGroupItemID = Number(groupItemID || 0)
  return rows.filter((row) => {
    const rowStatus = String(row.status || 'active').trim().toLowerCase()
    if (statusMode === 'active' && rowStatus === 'inactive') return false
    if (statusMode === 'inactive' && rowStatus !== 'inactive') return false
    const rowGroupID = Number(row.business_group_id || row.group_id || row.production_bom_group_id || 0)
    const rowGroupItemID = Number(row.group_item_id || row.business_group_item_id || row.group_category_id || row.production_bom_group_category_id || 0)
    if (selectedGroupID > 0 && selectedGroupItemID > 0 && (rowGroupID !== selectedGroupID || rowGroupItemID !== selectedGroupItemID)) return false
    if (selectedGroupID > 0 && selectedGroupItemID === -1 && rowGroupID === selectedGroupID && rowGroupItemID > 0) return false
    if (selectedGroupID > 0) {
      if (!keyword) return true
    } else {
      if (selectedGroupItemID > 0 && rowGroupItemID !== selectedGroupItemID) return false
      if (selectedGroupItemID === -1 && rowGroupItemID > 0) return false
      if (selectedGroupID === -1 && rowGroupID > 0) return false
    }
    if (!keyword) return true
    const haystack = [
      row.product,
      row.code,
      row.name,
      row.output_product_name,
      row.output_product_code,
      row.output_material_name,
      row.output_material_code,
      row.output_name,
      row.output_code,
      row.production_bom_code,
      row.production_bom_name,
      row.classification_path,
      row.owner_name,
      row.group_name,
      row.production_bom_group_name,
      row.group_category_name,
      row.production_bom_group_category_name,
      row.latest_version_no,
      row.production_bom_version_no,
      row.status,
    ].map((value) => String(value || '').toLowerCase()).join(' ')
    return haystack.includes(keyword)
  })
}

export function bomContextCustomerIDs(products = [], bomRows = []) {
  const ids = new Set()
  for (const row of [...products, ...bomRows]) {
    if (!isBomProductCandidate(row)) continue
    const customerID = bomRowCustomerID(row)
    if (customerID > 0) ids.add(customerID)
  }
  return ids
}

export function normalizeProductionBomName(value = '') {
  let name = String(value || '').trim()
  name = name.replace(/^BOM-?\d+\s*/i, '')
  name = name.replace(/\s*\/\s*V\d+\s*$/i, '')
  name = name.replace(/\s+(?:生产\s*BOM|Production\s+BOM|BOM)((?:\s+(?:特殊属性)?副本)*)\s*$/i, '$1')
  return name.trim()
}

export function productionBomLabel(row = {}) {
  const code = String(row.production_bom_code || row.productionBomCode || row.code || '').trim()
  const rawName = String(row.production_bom_name || row.productionBomName || row.name || '').trim()
  const name = normalizeProductionBomName(rawName)
  const version = String(row.production_bom_version_no || row.productionBomVersionNo || row.latest_bom_version_no || row.latestBomVersionNo || row.latest_version_no || row.latestVersionNo || '').trim()
  const status = String(row.bom_status || row.status || '').trim()
  if (name) return name
  if (status === 'missing') return '无生产 BOM'
  if (rawName || code || version || Number(row.production_bom_id || row.productionBomID || row.bom_id || row.id || 0) > 0) return '未命名 BOM'
  return '无生产 BOM'
}

export function productionBomListName(row = {}) {
  const name = normalizeProductionBomName(row.production_bom_name || row.productionBomName || row.name || '')
  return name || '未命名 BOM'
}

export function productionBomVersionWarning(row = {}) {
  const current = String(row.production_bom_version_no || row.productionBomVersionNo || '').trim()
  const latest = String(row.latest_bom_version_no || row.latestBomVersionNo || '').trim()
  const rawLatest = row.is_latest_bom_version ?? row.isLatestBomVersion
  const isLatest = rawLatest === true || rawLatest === 'true' || rawLatest === 1
  if (!current || !latest || isLatest || current === latest) return ''
  return `当前引用 ${current}，最新 ${latest}`
}

export function productionBomSpecTemplateReapplyStrategy(persistedMode = '', versions = [], { outputChanged = false, sourceVersionID = 0 } = {}) {
  if (outputChanged) {
    const hasPublished = versions.some((version) => ['published', 'archived', 'active'].includes(version.status))
    return hasPublished ? { mode: 'replacement', sourceVersionID: Number(sourceVersionID) } : { mode: 'convert', sourceVersionID: 0 }
  }
  if (String(persistedMode || '').trim().toLowerCase() === 'spec_group') {
    return { mode: 'reapply', sourceVersionID: 0 }
  }
  const published = (Array.isArray(versions) ? versions : [])
    .filter((version) => ['published', 'active'].includes(String(version?.status || '').trim().toLowerCase()))
    .sort((left, right) => Number(right?.id || 0) - Number(left?.id || 0))[0]
  if (Number(published?.id || 0) > 0) {
    return { mode: 'replacement', sourceVersionID: Number(published.id) }
  }
  return { mode: 'convert', sourceVersionID: 0 }
}

export function productionBomDraftItemKey(item = {}, index = 0) {
  const localKey = String(item.local_key || '').trim()
  if (localKey) return localKey
  const id = Number(item.id || 0)
  if (id > 0) return `bom-item:${id}`
  return `bom-item:index:${index}`
}

export function removeProductionBomDraftItem(items = [], targetKey = '') {
  const key = String(targetKey || '').trim()
  if (!key) return Array.isArray(items) ? [...items] : []
  return (Array.isArray(items) ? items : []).filter((item, index) => productionBomDraftItemKey(item, index) !== key)
}

function normalizedMaterialLossRate(value) {
  const rate = Number(value || 0)
  return Number.isFinite(rate) && rate > 0 && rate < 1 ? rate : 0
}

export function applyVersionMaterialLossRate(items = [], value = 0) {
  const rate = normalizedMaterialLossRate(value)
  return (Array.isArray(items) ? items : []).map((item) => {
    const isMaterialRatio = String(item?.component_type || 'material') === 'material'
      && String(item?.consume_unit || 'ratio_pct') === 'ratio_pct'
    return { ...item, material_loss_rate: isMaterialRatio ? rate : 0 }
  })
}

export function materialLossAdjustedRatioPct(item = {}, fallbackLossRate = 0) {
  if (String(item?.component_type || 'material') !== 'material' || String(item?.consume_unit || 'ratio_pct') !== 'ratio_pct') return 0
  const rate = normalizedMaterialLossRate(item?.material_loss_rate || fallbackLossRate)
  const ratioPct = Number(item?.ratio_pct || 0)
  return rate > 0 ? ratioPct / (1 - rate) : ratioPct
}

export function bomSourceLabel(row = {}) {
  return productionBomLabel(row)
}
