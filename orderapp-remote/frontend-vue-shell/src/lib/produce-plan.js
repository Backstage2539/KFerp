import { normalizeCapacityCostMethod } from './workstation-capacity-costing.js'

export function producePlanKey(productId, specG, bomSpecID = 0) {
  const normalizedBomSpecID = Number(bomSpecID || 0)
  if (normalizedBomSpecID > 0) return `product:${Number(productId || 0)}:bom_spec:${normalizedBomSpecID}`
  return `${productId}-${specG}`
}

function defaultSelectionKey(row) {
	const scoped = String(row?.selection_id || row?.selection_key || '').trim()
	if (scoped) return scoped
  return producePlanKey(row.parent_product_id || row.product_id, row.spec_g, row.bom_spec_id)
}

export function insufficientSelectionState(rows, selected, keyForRow = defaultSelectionKey) {
  const keys = (rows || []).map(keyForRow)
  const selectedCount = keys.filter((key) => !!selected?.[key]).length
  const total = keys.length
  return {
    checked: total > 0 && selectedCount === total,
    indeterminate: selectedCount > 0 && selectedCount < total,
    selectedCount,
    total,
  }
}

export function buildInsufficientSelection(rows, checked, keyForRow = defaultSelectionKey) {
  if (!checked) return {}
  return Object.fromEntries((rows || []).map((row) => [keyForRow(row), true]))
}

const PRODUCTION_DEMAND_STATUS = {
  unplanned: { label: '待计划', tone: 'unplanned' },
  in_production: { label: '生产中', tone: 'in-production' },
  completed: { label: '生产完成', tone: 'completed' },
}

const PRODUCTION_DEMAND_STATUS_VALUES = new Set(Object.keys(PRODUCTION_DEMAND_STATUS))

export function defaultProductionDemandStatusFilter() {
  return 'unplanned'
}

export function productionDemandStatusOptions() {
  return [
    { value: '', label: '全部' },
    ...Object.entries(PRODUCTION_DEMAND_STATUS).map(([value, item]) => ({ value, label: item.label })),
  ]
}

export function productionDemandStatusFilterValue(status, fallback = '') {
  const value = String(status || '').trim()
  if (PRODUCTION_DEMAND_STATUS_VALUES.has(value)) return value
  return fallback
}

function normalizedProductionDemandStatus(status) {
  return productionDemandStatusFilterValue(status, 'unplanned')
}

export function productionDemandStatusLabel(status) {
  const key = normalizedProductionDemandStatus(status)
  return PRODUCTION_DEMAND_STATUS[key]?.label || '-'
}

export function productionDemandStatusTone(status) {
  const key = normalizedProductionDemandStatus(status)
  return PRODUCTION_DEMAND_STATUS[key]?.tone || 'unplanned'
}

export function demandSourceKey(row = {}) {
  return row.demand_source === 'customer_processing' || Number(row.processing_request_item_id || 0) > 0
    ? 'customer_processing'
    : 'sales_order'
}

export function demandSourceLabel(row = {}) {
  return demandSourceKey(row) === 'customer_processing' ? '客户工单' : '销售订单'
}

export function demandGroupSourceLabel(rows = []) {
  return [...new Set(rows.map(demandSourceLabel))].join('、')
}

export function productionDemandPanelTitle(status) {
  const value = String(status || '').trim()
  if (!value) return '生产需求'
  return `${productionDemandStatusLabel(value)}需求`
}

export function productionDemandPanelEmptyText(status) {
  const value = String(status || '').trim()
  if (!value) return '暂无生产需求'
  return `暂无${productionDemandStatusLabel(value)}需求`
}

export function productionDemandSelectable(row) {
  if (String(row?.blocking_reason || '').trim()) return false
  if (row?.demand_selectable === false) return false
  return productionDemandGapQuantity(row) > 0 && normalizedProductionDemandStatus(row?.demand_status) === 'unplanned'
}

export function productionDemandBlockingReasons(rows = []) {
  return [...new Set(rows.map(row => {
    const reason = String(row?.blocking_reason || '').trim()
    if (reason.includes('default production BOM is no longer an active output BOM')) return '默认 BOM 已停用或不再产出此商品，请在生产配置 → 生产 BOM 核对产出商品及默认版本。'
    if (reason.includes('conflicting default production BOM configuration')) return '存在冲突的默认 BOM 配置，请在生产配置 → 生产 BOM 核对并保留正确的默认配置。'
    if (reason.includes('BOM specification does not belong to an active BOM of the frozen parent product or its frozen version is unavailable')) return '订单锁定的 BOM 规格或版本不可用，请核对原订单规格与对应 BOM 版本；不要直接套用新版本。'
    return reason
  }).filter(Boolean))]
}

export function isBomSpecProductionDemand(row = {}) {
  return Number(row?.bom_spec_id || row?.bomSpecID || 0) > 0
}

export function productionDemandGapQuantity(row = {}) {
  if (isBomSpecProductionDemand(row)) return Math.max(0, Number(row?.gap_inventory_qty || 0))
  return Math.max(0, Number(row?.gap_g || 0))
}

function productionDemandQuantity(value, unit) {
  const amount = Math.max(0, Number(value || 0))
  const formatted = Number.isInteger(amount) ? String(amount) : String(Number(amount.toFixed(6)))
  return unit ? `${formatted} ${unit}` : formatted
}

export function productionDemandQuantityLabel(row = {}, kind = 'need') {
  if (isBomSpecProductionDemand(row)) {
    const fields = { need: 'need_inventory_qty', available: 'available_inventory_qty', gap: 'gap_inventory_qty' }
    return productionDemandQuantity(row?.[fields[kind] || fields.need], String(row?.inventory_unit || row?.output_unit || '').trim())
  }
  const fields = { need: 'need_g', available: 'inv_g', gap: 'gap_g' }
  return `${Math.max(0, Number(row?.[fields[kind] || fields.need] || 0))}g`
}

function productionDemandSelectionKeys(rows) {
  return (rows || []).filter(productionDemandSelectable).map(defaultSelectionKey)
}

export function productionDemandSelectionState(rows, selected) {
  const keys = productionDemandSelectionKeys(rows)
  const selectedCount = keys.filter((key) => !!selected?.[key]).length
  const total = keys.length
  return {
    checked: total > 0 && selectedCount === total,
    indeterminate: selectedCount > 0 && selectedCount < total,
    selectedCount,
    total,
  }
}

export function buildProductionDemandSelection(rows, checked) {
  if (!checked) return {}
  return Object.fromEntries(productionDemandSelectionKeys(rows).map((key) => [key, true]))
}

export function buildProductionGroupSelection(rows, selected, checked) {
  const result = { ...selected }
  for (const row of rows || []) {
    const key = defaultSelectionKey(row)
    if (checked && productionDemandSelectable(row)) result[key] = true
    else delete result[key]
  }
  return result
}

function productionSalesQuantity(row, kind) {
  const unit = String(row.sales_unit || (row.bom_spec_id ? row.inventory_unit : '') || '件').trim()
  let need = Number(row.sales_spec_count || row.need_units || 0)
  if (!need && Number(row.spec_g) > 0) need = Number(row.need_g || 0) / Number(row.spec_g)
  if (!Number.isFinite(need) || need <= 0) return { unit, unknown: true, qty: 0 }
  // A BOM configuration failure does not invalidate an order's known quantity.
  // Stock coverage still needs a valid conversion; legacy inferred counts must
  // not turn a blocked historical demand into a guessed bag/box quantity.
  if (row.blocking_reason && (!String(row.sales_unit || '').trim() || !(Number(row.sales_spec_count) > 0) || (kind !== 'need' && !(Number(row.inventory_qty_per_sales_unit) > 0)))) return { unit, unknown: true, qty: 0 }
  let gap = Number(row.gap_sales_spec_count || 0)
  if (productionDemandGapQuantity(row) > 0 && gap <= 0) {
    gap = row.bom_spec_id ? (Number(row.inventory_qty_per_sales_unit) > 0 ? Number(row.gap_inventory_qty) / Number(row.inventory_qty_per_sales_unit) : need) : (row.spec_g > 0 ? Number(row.gap_g) / Number(row.spec_g) : need)
  }
  gap = Math.min(need, Math.max(0, gap))
  return { unit, qty: kind === 'gap' ? gap : kind === 'available' ? need - gap : need }
}

export function productionSalesQuantityLabel(rows, kind = 'need') {
  const totals = new Map()
  let unknown = false
  for (const row of rows || []) {
    const value = productionSalesQuantity(row, kind)
    unknown ||= !!value.unknown
    if (!value.unknown) totals.set(value.unit, (totals.get(value.unit) || 0) + value.qty)
  }
  const parts = [...totals].map(([unit, qty]) => productionDemandQuantity(qty, unit))
  if (unknown) parts.push('件数待确认')
  return parts.join(' / ') || '0'
}

export function groupProductionDemands(rows) {
  const groups = new Map()
  for (const row of rows || []) {
    const key = String(row.parent_product_id || row.product_id)
    if (!groups.has(key)) groups.set(key, { key, product_id: Number(key), product: row.parent_product_name || row.product, rows: [], specs: [], specMap: new Map() })
    const group = groups.get(key)
    const specKey = row.bom_spec_id ? `bom:${row.bom_spec_id}` : `legacy:${row.product_id}:${row.spec_label || row.spec_g}:${row.sales_unit}`
    if (!group.specMap.has(specKey)) {
      const spec = { key: `${key}:${specKey}`, label: row.spec_label || (row.spec_g > 0 ? `${row.spec_g}g` : '规格待确认'), rows: [] }
      group.specMap.set(specKey, spec)
      group.specs.push(spec)
    }
    group.rows.push(row)
    group.specMap.get(specKey).rows.push(row)
  }
  for (const group of groups.values()) {
    for (const entry of [group, ...group.specs]) {
      entry.need_label = productionSalesQuantityLabel(entry.rows)
      const weight = entry.rows.reduce((total, row) => total + Math.max(0, Number(row.need_g || 0)), 0)
      entry.need_weight_label = weight > 0 ? `${Number((weight / 1000).toFixed(6))} kg` : ''
      entry.available_label = productionSalesQuantityLabel(entry.rows, 'available')
      entry.gap_label = productionSalesQuantityLabel(entry.rows, 'gap')
      entry.order_nos = [...new Set(entry.rows.flatMap(row => String(row.order_nos || '').split(',')).filter(Boolean))].sort().join('、')
    }
    delete group.specMap
  }
  return [...groups.values()]
}

export function buildProductionDemandSummaryQuery(filters = {}, plan = false, selectedKeys = []) {
  const params = new URLSearchParams()
  const from = String(filters.from || '').trim()
  const to = String(filters.to || '').trim()
  const customerID = Number(filters.customer_id || 0)
  const demandStatus = String(filters.demand_status || '').trim()
  if (from) params.set('from', from)
  if (to) params.set('to', to)
  if (customerID > 0) params.set('customer_id', String(customerID))
  if (PRODUCTION_DEMAND_STATUS_VALUES.has(demandStatus)) params.set('demand_status', demandStatus)
  if (plan && selectedKeys.length) {
    params.set('plan', '1')
    params.set('selected', selectedKeys.join(','))
  }
  const query = params.toString()
  return `/api/produce/unproduced${query ? `?${query}` : ''}`
}

export function buildProductionPlanCreatePayload(filters, selectedKeys) {
  filters = filters || {}
  selectedKeys = selectedKeys || []
  return {
    from: filters.from || '',
    to: filters.to || '',
    customer_id: Number(filters.customer_id || 0),
    selected: selectedKeys,
    source_type: 'erp_order',
  }
}

const PRODUCTION_PLAN_STATUS = {
  draft: { label: '草稿', tone: 'draft' },
  submitted: { label: '已提交工单', tone: 'submitted' },
  in_progress: { label: '生产中', tone: 'in-progress' },
  completed: { label: '已完成', tone: 'completed' },
  cancelled: { label: '已取消', tone: 'cancelled' },
  replanned: { label: '已撤回重排', tone: 'cancelled' },
}

const PRODUCTION_PLAN_TIME_FIELDS = new Set(['created_at', 'submitted_at', 'completed_at'])

const PRODUCTION_PLAN_STEPS = [
  { key: 'selectDemand', label: '选需求' },
  { key: 'reviewGap', label: '核对缺口' },
]

export function productionPlanSteps() {
  return PRODUCTION_PLAN_STEPS.map((step) => ({ ...step }))
}

export function currentProductionPlanStep(state = {}) {
  const status = String(state.plan?.status || '').trim()
  if (['draft', 'submitted', 'in_progress', 'completed', 'cancelled'].includes(status)) return 'planDetail'
  return Number(state.selectedCount || 0) > 0 ? 'reviewGap' : 'selectDemand'
}

export function productionPlanDraftUpdateEndpoint(plan = {}) {
  const id = Number(plan?.id || 0)
  if (id <= 0 || String(plan?.status || '').trim() !== 'draft') return ''
  return `/api/production-plans/${id}`
}

export function buildProductionPlanDraftUpdatePayload(plan = {}, selected = [], requestID = '') {
  return {
    revision: Math.max(0, Number(plan?.revision || 0)),
    request_id: String(requestID || '').trim(),
    selected: (selected || []).map((key) => String(key || '').trim()).filter(Boolean),
  }
}

export function buildProductionPlanNextActions(result = {}) {
  const firstSuccess = Array.isArray(result.success) ? result.success[0] : null
  const workOrder = Array.isArray(firstSuccess?.work_orders) ? firstSuccess.work_orders[0] : null
  const jobCard = Array.isArray(firstSuccess?.job_cards) ? firstSuccess.job_cards[0] : null
  const workOrderID = Number(workOrder?.id || jobCard?.work_order_id || 0)
  const jobCardID = Number(jobCard?.id || 0)
  return [
    { key: 'workOrders', label: '打开工单', view: 'workOrders', params: compactPositiveParams({ work_order_id: workOrderID }) },
    { key: 'jobCards', label: '打开工序卡', view: 'jobCards', params: compactPositiveParams({ job_card_id: jobCardID, work_order_id: workOrderID }) },
    { key: 'assignWorkstation', label: '查看工位排班', view: 'productionSchedule', params: compactPositiveParams({ work_order_id: workOrderID, job_card_id: jobCardID }) },
    { key: 'issueWip', label: '生产领料', view: 'stockOperations', params: compactPositiveParams({ tab: 'stockEntries', action: 'issue', return_source: 'work_order', work_order_id: workOrderID, job_card_id: jobCardID }) },
  ]
}

function compactPositiveParams(params = {}) {
  const out = {}
  for (const [key, value] of Object.entries(params)) {
    if (typeof value === 'string') {
      if (value.trim()) out[key] = value
      continue
    }
    const number = Number(value || 0)
    if (number > 0) out[key] = number
  }
  return out
}

export function productionPlanStatusLabel(status) {
  const key = String(status || '').trim()
  return PRODUCTION_PLAN_STATUS[key]?.label || key || '-'
}

export function productionPlanStatusTone(status) {
  const key = String(status || '').trim()
  return PRODUCTION_PLAN_STATUS[key]?.tone || 'unknown'
}

export function productionPlanSelectable(plan) {
  return Number(plan?.id || 0) > 0 && String(plan?.status || '').trim() === 'draft'
}

function productionPlanSelectionKeys(plans) {
  return (plans || []).filter(productionPlanSelectable).map((plan) => String(Number(plan.id)))
}

export function productionPlanSelectionState(plans, selected) {
  const keys = productionPlanSelectionKeys(plans)
  const selectedCount = keys.filter((key) => !!selected?.[key]).length
  const total = keys.length
  return {
    checked: total > 0 && selectedCount === total,
    indeterminate: selectedCount > 0 && selectedCount < total,
    selectedCount,
    total,
  }
}

export function buildProductionPlanSelection(plans, checked) {
  if (!checked) return {}
  return Object.fromEntries(productionPlanSelectionKeys(plans).map((key) => [key, true]))
}

export function buildProductionPlanBatchSubmitPayload(selected) {
  const ids = Object.keys(selected || {})
    .filter((key) => !!selected[key])
    .map((key) => Number(key))
    .filter((id) => Number.isInteger(id) && id > 0)
  return { ids }
}

export function buildCurrentProductionPlanSubmitPayload(plan) {
  const id = Number(plan?.id || 0)
  if (!Number.isInteger(id) || id <= 0) return { ids: [] }
  return { ids: [id] }
}

export function productionPlanBatchSubmitEndpoint() {
  return '/api/production-plans/submit'
}

export function productionPlanDetailEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}`
}

export function productionPlanDraftEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}/draft`
}

export function buildProductionPlanDraftPayload(plan = {}) {
  return {
    draft_token: String(plan?.draft_token || '').trim(),
    items: (plan?.items || []).map((item) => ({
      id: Number(item?.id || 0),
      target_warehouse: String(item?.target_warehouse || '').trim(),
    })).filter((item) => item.id > 0),
    component_sources: (plan?.component_sources || []).map((source) => ({
      production_plan_item_id: Number(source?.production_plan_item_id || 0),
      component_type: String(source?.component_type || '').trim(),
      component_id: Number(source?.component_id || 0),
      component_bom_spec_id: Number(source?.component_bom_spec_id || 0),
      component_spec_g: Number(source?.component_spec_g || 0),
      ...(source?.picking_version ? { allocation_mode: source.allocation_mode || 'auto', manual_allocations: source.manual_allocations || [] } : {}),
      source_warehouse: String(source?.source_warehouse || '').trim(),
      source_owner_customer_id: Number(source?.source_owner_customer_id || 0),
    })).filter((source) => source.production_plan_item_id > 0 && source.component_type && source.component_id > 0),
    operation_splits: buildProductionPlanOperationSplitPayload(plan?.operation_splits || []).items,
  }
}

function parsedProductionPlanSnapshot(raw) {
  if (raw && typeof raw === 'object') return raw
  try { return JSON.parse(String(raw || '{}')) || {} } catch (_) { return {} }
}

function productionPlanSalesUnit(item = {}) {
  const snapshot = parsedProductionPlanSnapshot(item.sales_spec_snapshot_json)
  return String(snapshot.sales_unit || item.sales_unit || (!['g', 'kg', '克', '千克', '公斤'].includes(String(item.inventory_unit || '').trim().toLowerCase()) ? item.inventory_unit : '') || '件').trim()
}

function productionPlanTaskQuantityLabel(item = {}) {
  if (String(item.output_type || '').trim() === 'material') {
    return productionDemandQuantity(item.output_qty, String(item.output_unit || '').trim())
  }
  if (Number(item.sales_spec_count || 0) > 0) {
    return productionDemandQuantity(item.sales_spec_count, productionPlanSalesUnit(item))
  }
  if (Number(item.planned_inventory_qty || 0) > 0 && String(item.inventory_unit || '').trim()) {
    return productionDemandQuantity(item.planned_inventory_qty, item.inventory_unit)
  }
  return productionPlanLegacyGramLabel(item.planned_output_g || item.gap_g)
}

function productionPlanItemOperations(item = {}) {
  const snapshot = parsedProductionPlanSnapshot(item.process_snapshot_json)
  return Array.isArray(snapshot.operations) ? snapshot.operations : []
}

function productionPlanStageTitle(tasks, level) {
  const operations = [...new Set(tasks.flatMap((task) => productionPlanItemOperations(task.item).map((row) => String(row.operation || row.name || '').trim())).filter(Boolean))]
  if (operations.length === 1) return operations[0]
  if (tasks.every((task) => String(task.item.output_type || '').trim() === 'material')) return '上游生产'
  if (tasks.every((task) => String(task.item.output_type || 'product').trim() === 'product')) return '商品生产'
  return `生产阶段 ${level + 1}`
}

export function buildProductionPlanStages(detail = {}) {
  const items = (detail?.items || []).map((item, index) => ({ ...item, _source_index: index }))
  const byID = new Map(items.map((item) => [Number(item.id || 0), item]))
  const edges = (detail?.manufacturing_plan?.edges || []).filter((edge) => byID.has(Number(edge.consumer_plan_item_id || 0)) && byID.has(Number(edge.supplier_plan_item_id || 0)))
  const levels = new Map(items.map((item) => [Number(item.id || 0), 0]))
  for (let pass = 0; pass < items.length; pass += 1) {
    let changed = false
    for (const edge of edges) {
      const consumerID = Number(edge.consumer_plan_item_id || 0)
      const supplierID = Number(edge.supplier_plan_item_id || 0)
      const next = Math.max(levels.get(consumerID) || 0, (levels.get(supplierID) || 0) + 1)
      if (next !== levels.get(consumerID)) {
        levels.set(consumerID, next)
        changed = true
      }
    }
    if (!changed) break
  }
  const supplies = new Map(items.map((item) => [Number(item.id || 0), []]))
  const dependencies = new Map(items.map((item) => [Number(item.id || 0), []]))
  for (const edge of edges) {
    const consumerID = Number(edge.consumer_plan_item_id || 0)
    const supplierID = Number(edge.supplier_plan_item_id || 0)
    const qtyLabel = Number(edge.required_g || 0) > 0
      ? `${compactProductionQuantity(Number(edge.required_g) / 1000)} kg`
      : productionDemandQuantity(edge.required_units || edge.required_qty, edge.required_units ? '件' : '')
    supplies.get(supplierID)?.push({ item: byID.get(consumerID), quantity_label: qtyLabel })
    dependencies.get(consumerID)?.push({ item: byID.get(supplierID), quantity_label: qtyLabel })
  }
  const stageMap = new Map()
  for (const item of items) {
    const level = levels.get(Number(item.id || 0)) || 0
    item._source_stage_level = level
    if (!stageMap.has(level)) stageMap.set(level, [])
    stageMap.get(level).push({
      id: Number(item.id || 0), item,
      kind_label: String(item.output_type || 'product') === 'material' ? '自制物料' : '成品任务',
      quantity_label: productionPlanTaskQuantityLabel(item),
      order_nos: String(item.order_nos || '').split(',').map((value) => value.trim()).filter(Boolean),
      supplies: supplies.get(Number(item.id || 0)) || [],
      dependencies: dependencies.get(Number(item.id || 0)) || [],
    })
  }
  return [...stageMap.entries()].sort(([a], [b]) => a - b).map(([level, tasks]) => ({
    key: `stage-${level}`,
    level,
    title: productionPlanStageTitle(tasks, level),
    tasks: tasks.sort((a, b) => a.item._source_index - b.item._source_index),
  }))
}

function stableSnapshotValue(value) {
  if (Array.isArray(value)) return value.map(stableSnapshotValue)
  if (!value || typeof value !== 'object') return value
  return Object.fromEntries(Object.keys(value).sort().map((key) => [key, stableSnapshotValue(value[key])]))
}

function stableSnapshot(raw) {
  const parsed = parsedProductionPlanSnapshot(raw)
  return JSON.stringify(stableSnapshotValue(parsed))
}

function productionPlanGroupSpecification(item = {}) {
  const snapshot = parsedProductionPlanSnapshot(item.sales_spec_snapshot_json)
  return {
    bom_spec_id: Number(item.bom_spec_id || 0),
    bom_variant_id: Number(item.bom_variant_id || 0),
    spec_g: Number(item.spec_g || 0),
    spec_label: String(snapshot.spec_label || item.spec_label || '').trim(),
    sales_unit: String(snapshot.sales_unit || item.sales_unit || '').trim(),
    inventory_unit: String(snapshot.inventory_unit || item.inventory_unit || '').trim(),
    inventory_qty_per_sales_unit: Number(snapshot.inventory_qty_per_sales_unit || item.inventory_qty_per_sales_unit || 0),
  }
}

function productionPlanTaskGroupIdentity(item = {}) {
  const outputType = String(item.output_type || 'product').trim()
  const outputID = outputType === 'material'
    ? Number(item.output_material_id || 0)
    : Number(item.output_product_id || item.product_id || item.parent_product_id || 0)
  return JSON.stringify({
    output_type: outputType,
    output_id: outputID,
    output_unit: String(item.output_unit || '').trim(),
    specification: productionPlanGroupSpecification(item),
    bom_version_id: Number(item.bom_version_id || 0),
    bom_source_product_id: Number(item.bom_source_product_id || 0),
    bom_source: String(item.bom_source || '').trim(),
    bom_inherited: Boolean(item.bom_inherited),
    operation_template_id: Number(item.operation_template_id || 0),
    process_route_id: Number(item.process_route_id || 0),
    target_warehouse: String(item.target_warehouse || '').trim(),
    material_snapshot: stableSnapshot(item.material_snapshot),
    process_snapshot: stableSnapshot(item.process_snapshot_json),
    production_config_snapshot: stableSnapshot(item.production_config_snapshot_json),
  })
}

function productionPlanTaskQuantity(item = {}) {
  if (String(item.output_type || '').trim() === 'material') {
    return { value: Number(item.output_qty || 0), unit: String(item.output_unit || '').trim() }
  }
  if (Number(item.sales_spec_count || 0) > 0) {
    return { value: Number(item.sales_spec_count), unit: productionPlanSalesUnit(item) }
  }
  if (Number(item.planned_inventory_qty || 0) > 0 && String(item.inventory_unit || '').trim()) {
    return { value: Number(item.planned_inventory_qty), unit: String(item.inventory_unit).trim() }
  }
  if (Number(item.planned_output_g || item.gap_g || 0) > 0) {
    return { value: Number(item.planned_output_g || item.gap_g) / 1000, unit: 'kg' }
  }
  return { value: 0, unit: productionPlanSalesUnit(item) }
}

function productionPlanPreparationValue(source = {}, key) {
  const gramField = `${key}_g`
  const unitField = `${key}_units`
  const grams = Number(source[gramField] || 0)
  const units = Number(source[unitField] || 0)
  if (grams > 0) return { field: gramField, value: grams }
  if (units > 0) return { field: unitField, value: units }
  if (key === 'demand') {
    const requiredG = Number(source.required_g || 0)
    const requiredUnits = Number(source.required_units || 0)
    if (requiredG > 0) return { field: 'demand_g', value: requiredG }
    if (requiredUnits > 0) return { field: 'demand_units', value: requiredUnits }
  }
  const unit = String(source.unit || '').trim().toLowerCase()
  return { field: ['g', 'kg', '克', '千克', '公斤'].includes(unit) ? gramField : unitField, value: 0 }
}

function productionPlanPreparationIdentity(source = {}) {
  if (!Number(source.component_id || 0)) return JSON.stringify(['source', Number(source.id || 0)])
  const unit = String(source.unit || '').trim().toLowerCase()
  const normalizedUnit = ['g', 'kg', '克', '千克', '公斤'].includes(unit) ? 'weight_g' : unit
  return JSON.stringify([
    String(source.component_type || ''),
    Number(source.component_id || 0),
    Number(source.component_bom_spec_id || 0),
    Number(source.component_bom_variant_id || 0),
    Number(source.component_spec_g || 0),
    normalizedUnit,
  ])
}

function productionPlanPreparationStatus(summary) {
  const sources = summary.members.map((member) => member.source)
  const states = new Set(sources.map((source) => source.preparation_status))
  if (states.has('shortage') || summary.shortage_g > 0 || summary.shortage_units > 0) return { key: 'shortage', label: '缺料' }
  const awaitingProduction = states.has('awaiting_production') || summary.upstream_g > 0 || summary.upstream_units > 0
  const awaitingTransfer = states.has('awaiting_transfer') || summary.transfer_g > 0 || summary.transfer_units > 0
  if (awaitingProduction) {
    if (awaitingTransfer) return { key: 'awaiting_supply', label: '待生产入库及领料' }
    return { key: 'awaiting_production', label: '待生产入库' }
  }
  if (awaitingTransfer) return { key: 'awaiting_transfer', label: '供给已落实' }
  const ready = sources.every((source) => {
    if (source.preparation_status === 'ready') return true
    const demandG = Number(source.demand_g || source.required_g || 0)
    const demandUnits = Number(source.demand_units || source.required_units || 0)
    return (demandG > 0 || demandUnits > 0)
      && Number(source.wip_covered_g || 0) >= demandG
      && Number(source.wip_covered_units || 0) >= demandUnits
  })
  return ready ? { key: 'ready', label: '现场已齐套' } : { key: 'unknown', label: '待核对备料' }
}

export function buildProductionPlanTaskGroups(stage = {}, detail = {}) {
  const groups = new Map()
  const sources = Array.isArray(detail?.component_sources) ? detail.component_sources : []
  for (const task of stage?.tasks || []) {
    const identity = productionPlanTaskGroupIdentity(task.item)
    if (!groups.has(identity)) {
      const spec = productionPlanGroupSpecification(task.item)
      groups.set(identity, {
        key: `plan-group-${stage.key}-${identity}`,
        spec_label: spec.spec_label || (spec.spec_g > 0 ? `${spec.spec_g}g` : task.quantity_label),
        tasks: [],
        orders: [],
        quantity_label: '',
        preparations: [],
      })
    }
    const group = groups.get(identity)
    group.tasks.push({
      ...task,
      component_sources: sources.filter((source) => Number(source.production_plan_item_id || 0) === Number(task.id)),
    })
    for (const orderNo of task.order_nos || []) {
      if (!group.orders.includes(orderNo)) group.orders.push(orderNo)
    }
  }

  for (const group of groups.values()) {
    const quantities = group.tasks.map((task) => productionPlanTaskQuantity(task.item))
    const units = new Set(quantities.map((row) => row.unit))
    group.quantity_label = units.size === 1
      ? productionDemandQuantity(quantities.reduce((total, row) => total + row.value, 0), quantities[0]?.unit || '')
      : group.tasks.map((task) => task.quantity_label).join(' + ')

    const preparations = new Map()
    for (const task of group.tasks) {
      for (const source of task.component_sources) {
        const identity = productionPlanPreparationIdentity(source)
        if (!preparations.has(identity)) {
          preparations.set(identity, {
            key: `preparation-${identity}`,
            component_type: source.component_type,
            component_id: Number(source.component_id || 0),
            component_name: source.component_name,
            component_bom_spec_id: Number(source.component_bom_spec_id || 0),
            component_bom_variant_id: Number(source.component_bom_variant_id || 0),
            component_spec_g: Number(source.component_spec_g || 0),
            unit: source.unit,
            demand_g: 0, demand_units: 0,
            wip_covered_g: 0, wip_covered_units: 0,
            transfer_g: 0, transfer_units: 0,
            upstream_g: 0, upstream_units: 0,
            shortage_g: 0, shortage_units: 0,
            members: [],
          })
        }
        const summary = preparations.get(identity)
        for (const key of ['demand', 'wip_covered', 'transfer', 'upstream', 'shortage']) {
          const value = productionPlanPreparationValue(source, key)
          summary[value.field] += value.value
        }
        summary.members.push({ id: source.id, task_id: task.id, task, source })
      }
    }
    group.preparations = [...preparations.values()].map((summary) => {
      const status = productionPlanPreparationStatus(summary)
      return { ...summary, status_key: status.key, state_label: status.label }
    })
  }
  return [...groups.values()]
}

export function findUnlinkedProductionPlanComponentSources(detail = {}) {
  const itemIDs = new Set((detail?.items || []).map((item) => Number(item.id || 0)))
  return (detail?.component_sources || []).filter((source) => !itemIDs.has(Number(source.production_plan_item_id || 0)))
}

export function productionPlanIssueTargetId(issue = {}) {
  if (issue.component_source_id) return `component-source-${issue.component_source_id}`
  if (issue.production_plan_item_id) return `plan-item-${issue.production_plan_item_id}`
  return 'plan-stages'
}

export function expandProductionPlanIssueTarget(node) {
  for (let parent = node; parent; parent = parent.parentElement) {
    if (String(parent.tagName || '').toLowerCase() === 'details') parent.open = true
  }
  return node
}

export function productionPlanOperationSplitsEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}/operation-splits`
}

export function productionPlanOperationSplitsPreviewEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}/operation-splits/preview`
}

function compactProductionQuantity(value) {
  const number = Number(value || 0)
  if (!Number.isFinite(number)) return '0'
  return String(Number(number.toFixed(9)))
}

function productionInventoryUnitLabel(unit) {
  const value = String(unit || '').trim()
  if (value.toLowerCase() === 'kg') return 'Kg'
  return value
}

export function productionPlanItemQuantitySummary(item = {}) {
  const count = Number(item.sales_spec_count || 0)
  const quantityPerUnit = Number(item.inventory_qty_per_sales_unit || 0)
  const plannedQuantity = Number(item.planned_inventory_qty || 0)
  const unit = productionInventoryUnitLabel(item.inventory_unit)
  if (count > 0 && quantityPerUnit > 0 && plannedQuantity > 0 && unit) {
    return `${compactProductionQuantity(count)}件、${compactProductionQuantity(quantityPerUnit)}${unit}/件、合计${compactProductionQuantity(plannedQuantity)}${unit}`
  }
  const legacySpecG = Number(item.spec_g || 0)
  if (legacySpecG > 0) return `${compactProductionQuantity(legacySpecG)}g`
  return '按商品单位'
}

export function productionPlanLegacyGramLabel(value) {
  const grams = Number(value || 0)
  if (!Number.isFinite(grams)) return '0g'
  return `${compactProductionQuantity(grams)}g`
}

export function productionPlanBomSummary(row = {}) {
  if (String(row.bom_summary_error || '').trim()) return 'BOM 配置待完善'
  const lossRate = Number(row.bom_material_loss_rate || 0)
  if (!Number.isFinite(lossRate) || lossRate <= 0 || lossRate >= 1) return '默认 BOM'
  return `BOM原料损耗 ${(lossRate * 100).toFixed(2)}%`
}

export function productionPlanItemBomSourceLabel(item = {}) {
  const versionID = Number(item.bom_version_id || 0)
  const versionLabel = versionID > 0 ? `BOM版本 #${versionID}` : '默认 BOM'
  if (item.bom_inherited === true) return `${versionLabel} · 继承父商品BOM`
  if (Number(item.bom_source_product_id || 0) > 0) return `${versionLabel} · 具体SKU BOM`
  return versionLabel
}

const OPERATION_SPLIT_PREVIEW_STATUS = {
  matched: { label: '已覆盖', tone: 'matched' },
  short: { label: '不足', tone: 'short' },
  over: { label: '超排', tone: 'over' },
  missing: { label: '未安排', tone: 'missing' },
}

export function operationSplitPreviewStatusLabel(status) {
  return OPERATION_SPLIT_PREVIEW_STATUS[String(status || '').trim()]?.label || '-'
}

export function operationSplitPreviewStatusTone(status) {
  return OPERATION_SPLIT_PREVIEW_STATUS[String(status || '').trim()]?.tone || 'missing'
}

function capacityQuantityLabel(value, unit = '') {
  const number = Number(value || 0)
  const rounded = Number.isFinite(number) ? Number(number.toFixed(4)) : 0
  return `${rounded.toLocaleString('zh-CN', { maximumFractionDigits: 4 })}${String(unit || '').trim()}`
}

function capacityCoverageMatches(coverage = {}, item = {}, operation = {}) {
  if (Number(coverage.production_plan_item_id || 0) !== Number(item.id || 0)) return false
  const seq = operationSeqOf(operation)
  const coverageSeq = Number(coverage.operation_seq || 0)
  if (seq > 0 && coverageSeq > 0) return seq === coverageSeq
  const operationID = operationIDOf(operation)
  const coverageOperationID = Number(coverage.operation_id || 0)
  if (operationID > 0 && coverageOperationID > 0) return operationID === coverageOperationID
  return String(coverage.operation || '').trim() === String(operation.operation || operation.name || '').trim()
}

function capacityTaskFallbackUnit(item = {}) {
  if (Number(item.sales_spec_count || 0) > 0) return productionPlanSalesUnit(item)
  return String(item.output_unit || item.inventory_unit || 'g').trim()
}

function capacityTaskFallbackRequired(item = {}) {
  if (Number(item.sales_spec_count || 0) > 0) return Number(item.sales_spec_count || 0)
  if (Number(item.output_qty || 0) > 0) return Number(item.output_qty || 0)
  return Number(item.planned_g || item.planned_output_g || 0)
}

export function buildProductionPlanCapacityGroups(detail = {}, preview = {}) {
  const groups = new Map()
  const coverageRows = Array.isArray(preview?.operation_coverage) ? preview.operation_coverage : []
  const stageByItemID = new Map()
  buildProductionPlanStages(detail).forEach((stage, stageIndex) => {
    for (const task of stage.tasks || []) stageByItemID.set(Number(task.item?.id || 0), stageIndex)
  })
  for (const item of detail?.items || []) {
    for (const [routeIndex, operation] of productionPlanItemOperations(item).entries()) {
      const operationName = String(operation.operation || operation.name || '').trim() || '未命名工序'
      const operationID = Number(operation.operation_id || operation.id || 0)
      const operationSeq = Number(operation.seq || operation.sequence_no || 0)
      const stageOrder = stageByItemID.get(Number(item.id || 0)) ?? Number.MAX_SAFE_INTEGER
      const key = operationName.toLocaleLowerCase('zh-CN') || `operation:${operationID || operationSeq}`
      if (!groups.has(key)) {
        groups.set(key, { key, operation: operationName, operation_id: operationID, first_stage: stageOrder, first_seq: operationSeq, tasks: [] })
      }
      groups.get(key).first_stage = Math.min(groups.get(key).first_stage, stageOrder)
      groups.get(key).first_seq = Math.min(groups.get(key).first_seq, operationSeq)
      const coverage = coverageRows.find((row) => capacityCoverageMatches(row, item, operation)) || {}
      const unit = String(coverage.unit || capacityTaskFallbackUnit(item)).trim()
      const required = Number(coverage.required_qty ?? capacityTaskFallbackRequired(item))
      const arranged = Number(coverage.arranged_qty || 0)
      const diff = Number(coverage.diff_qty ?? (arranged - required))
      const snapshot = parsedProductionPlanSnapshot(item.sales_spec_snapshot_json)
      const sources = (item.demand_sources || []).map((source, sourceIndex) => ({
        ...source,
        key: Number(source.order_item_id || 0) > 0 ? `order-item:${source.order_item_id}` : `source:${sourceIndex}`,
        quantity_label: capacityQuantityLabel(source.quantity, source.sales_unit || productionPlanSalesUnit(item)),
      }))
      groups.get(key).tasks.push({
        key: `${Number(item.id || 0)}:${operationSeq || routeIndex + 1}`,
        route_index: routeIndex,
        item,
        operation,
        coverage,
        name: item.output_name || item.product_name || '生产任务',
        spec_label: String(snapshot.spec_label || (Number(item.spec_g || 0) > 0 ? `${item.spec_g}g` : '')).trim(),
        quantity_unit: unit,
        required_qty: required,
        arranged_qty: arranged,
        diff_qty: diff,
        required_label: capacityQuantityLabel(required, unit),
        arranged_label: capacityQuantityLabel(arranged, unit),
        remaining_label: capacityQuantityLabel(Math.max(0, -diff), unit),
        status: String(coverage.status || (arranged <= 0 ? 'missing' : arranged < required ? 'short' : arranged > required ? 'over' : 'matched')),
        sources,
        order_nos: String(item.order_nos || '').split(',').map((value) => value.trim()).filter(Boolean),
      })
    }
  }
  const stableGroups = [...groups.values()].sort((a, b) => a.first_stage - b.first_stage || a.first_seq - b.first_seq || a.operation.localeCompare(b.operation, 'zh-CN'))
  return orderCapacityGroups(stableGroups, detail.manufacturing_plan?.edges || [])
}

function orderCapacityGroups(groups, supplyEdges) {
  const routes = new Map()
  const predecessors = new Map()
  for (const group of groups) {
    for (const task of group.tasks) {
      const id = Number(task.item.id)
      if (!routes.has(id)) routes.set(id, [])
      routes.get(id).push(task)
      predecessors.set(task, [])
    }
  }
  for (const route of routes.values()) {
    route.sort((a, b) => (operationSeqOf(a.operation) || a.route_index + 1) - (operationSeqOf(b.operation) || b.route_index + 1))
    for (let i = 1; i < route.length; i++) predecessors.get(route[i]).push(route[i - 1])
  }
  for (const edge of supplyEdges) {
    const supplier = routes.get(Number(edge.supplier_plan_item_id))
    const consumer = routes.get(Number(edge.consumer_plan_item_id))
    if (consumer && supplier) predecessors.get(consumer[0]).push(supplier.at(-1))
  }

  const ordered = []
  const done = new Set()
  const pending = groups.map(group => ({ ...group }))
  while (pending.length) {
    const ready = pending.map(group => group.tasks.filter(task => predecessors.get(task).every(previous => done.has(previous))))
    // Delay an independent packaging task until its dependent peers can join it.
    let index = ready.findIndex((tasks, i) => tasks.length === pending[i].tasks.length)
    if (index < 0) index = ready.findIndex(tasks => tasks.length > 0)
    if (index < 0) return [...ordered, ...pending] // Keep malformed historical supply cycles visible.
    const group = pending[index]
    const tasks = ready[index]
    ordered.push({ ...group, tasks })
    for (const task of tasks) done.add(task)
    group.tasks = group.tasks.filter(task => !done.has(task))
    if (group.tasks.length) group.key = JSON.stringify([group.operation, group.tasks[0].key])
    else pending.splice(index, 1)
  }
  return ordered
}

export function productionPlanCapacityReadiness(preview = {}, overAcknowledged = false) {
  const rows = Array.isArray(preview?.operation_coverage) ? preview.operation_coverage : []
  const shortCount = rows.filter((row) => String(row.status || '') === 'short').length
  const missingCount = rows.filter((row) => String(row.status || 'missing') === 'missing').length
  const overCount = rows.filter((row) => String(row.status || '') === 'over').length
  return {
    rows,
    can_save_draft: true,
    can_confirm: rows.length > 0 && missingCount === 0,
    short_count: shortCount,
    missing_count: missingCount,
    over_count: overCount,
    requires_over_acknowledgement: false,
  }
}

const COUNT_CAPACITY_UNITS = new Set(['件', '个', '袋', '盒', 'unit', 'units', 'pc', 'pcs'])
const MATERIAL_WEIGHT_UNITS = new Set(['g', 'kg', '克', '千克', '公斤'])

function normalizedCapacityUnit(unit) {
  return String(unit || '').trim().toLowerCase()
}

function isWeightCapacityUnit(unit) {
  const normalized = normalizedCapacityUnit(unit)
  return normalized === 'kg' || normalized === '千克' || normalized === '公斤' || normalized === 'g' || normalized === '克'
}

function isCountCapacityUnit(unit) {
  return COUNT_CAPACITY_UNITS.has(normalizedCapacityUnit(unit))
}

function plannedCapacitySplitQtyG(qty, unit, specG = 0, salesSpecCount = 0, targetG = 0) {
  const normalized = String(unit || '').trim().toLowerCase()
  if (normalized === 'kg' || normalized === '千克' || normalized === '公斤') return Math.round(qty * 1000)
  if (normalized === 'g' || normalized === '克') return Math.round(qty)
  if (isCountCapacityUnit(unit) && Number(salesSpecCount || 0) > 0 && Number(targetG || 0) > 0) {
    return Math.round(qty * Number(targetG) / Number(salesSpecCount))
  }
  if (isCountCapacityUnit(unit) && Number(specG || 0) > 0) return Math.round(qty * Number(specG || 0))
  return 0
}

export function productionPlanItemTargetG(item = {}) {
  return Math.max(0, Number(item.planned_g || item.planned_output_g || item.gap_g || 0))
}

export function productionPlanItemOutputTargetG(item = {}) {
  const frozenOutputG = Math.max(0, Number(item.planned_output_g || 0))
  if (frozenOutputG > 0) return frozenOutputG

  const inventoryUnit = String(item.inventory_unit || '').trim().toLowerCase()
  const toGrams = (quantity) => {
    const value = Math.max(0, Number(quantity || 0))
    if (inventoryUnit === 'g' || inventoryUnit === '克') return Math.round(value)
    if (inventoryUnit === 'kg' || inventoryUnit === '千克' || inventoryUnit === '公斤') return Math.round(value * 1000)
    if (inventoryUnit === 'lb' || inventoryUnit === '磅') return Math.round(value * 453.59237)
    return 0
  }

  const plannedInventoryG = toGrams(item.planned_inventory_qty)
  if (plannedInventoryG > 0) return plannedInventoryG

  const count = Math.max(0, Number(item.sales_spec_count || 0))
  const inventoryQtyPerSalesUnit = Math.max(0, Number(item.inventory_qty_per_sales_unit || 0))
  const convertedG = toGrams(count * inventoryQtyPerSalesUnit)
  if (convertedG > 0) return convertedG

  const specG = Math.max(0, Number(item.spec_g || 0))
  if (count > 0 && specG > 0) return Math.round(count * specG)
  return productionPlanItemTargetG(item)
}

function isProductionMaterialWeightUnit(unit) {
  return MATERIAL_WEIGHT_UNITS.has(String(unit || '').trim().toLowerCase())
}

export function productionMaterialQuantity(item = {}, field) {
  const value = Math.max(0, Number(item?.[field] || 0))
  if (value > 0 || isProductionMaterialWeightUnit(item?.unit)) return value
  if (field !== 'purchase_suggestion_g' && field !== 'shortage_g') return value
  const qty = Math.max(0, Number(item?.qty || 0))
  const available = Math.max(0, Number(item?.available_g || item?.wip_g || 0))
  const raw = Math.max(0, Number(item?.raw_g || 0))
  return Math.max(0, qty - available - raw)
}

export function qtyFromGForCapacityUnit(qtyG, unit, specG = 0) {
  const normalized = normalizedCapacityUnit(unit)
  const value = Number(qtyG || 0)
  if (value <= 0) return 0
  if (normalized === 'kg' || normalized === '千克' || normalized === '公斤') return roundedSplitQty(value / 1000)
  if (normalized === 'g' || normalized === '克') return roundedSplitQty(value)
  if (isCountCapacityUnit(unit) && Number(specG || 0) > 0) return roundedSplitQty(value / Number(specG || 0))
  return 0
}

export function capacitySplitInputError(split = {}) {
  if (split.custom_batch_size_qty != null) {
    const qty = Number(split.custom_batch_size_qty)
    if (split.scheduling_mode === 'quantity' || !Number.isFinite(qty) || qty <= 0 || qty >= 1e10 || Math.abs(qty * 1000 - Math.round(qty * 1000)) > 0.000001) return '自定义每批数量必须大于 0 且小于 100 亿，最多保留 3 位小数'
  }
  if (split.batch_input && (!Number.isSafeInteger(Number(split.planned_batch_count)) || Number(split.planned_batch_count) <= 0)) return '批次数必须是正整数'
  return ''
}

export function withCapacityBatchCount(split, value, capacity = null) {
  const current = capacity ? applyCapacityBatchSnapshot(split, capacity) : split
  const next = { ...current, batch_input: true, batch_count_source: 'manual', planned_batch_count: value, planned_qty_g: 0 }
  next.planned_qty = capacitySplitInputError(next) ? 0 : roundedSplitQty(Number(value) * Number(next.batch_size_qty || 0))
  return next
}

export function isLegacyPartialCapacitySplit(split = {}) {
  return !split.batch_input && Number(split.planned_qty) > 0 && Number(split.batch_size_qty) > 0 &&
    Math.abs(Number(split.planned_qty) - Number(split.batch_size_qty) * Number(split.planned_batch_count || Math.ceil(Number(split.planned_qty) / Number(split.batch_size_qty) - 1e-9))) > 0.000001
}

export function applyCapacityBatchSnapshot(split = {}, capacity = {}, preserveLegacy = false) {
  const count = split.batch_input ? split.planned_batch_count : plannedCapacitySplitMetrics(split).planned_batch_count || 1
  const keepQuantity = preserveLegacy && isLegacyPartialCapacitySplit(split) && Number(split.batch_size_qty) === Number(capacity.batch_size_qty) && String(split.batch_size_unit) === String(capacity.batch_size_unit)
  const next = { ...split, workstation_capacity_id: Number(capacity.id), workstation_id: Number(capacity.workstation_id || 0), workstation: capacity.workstation || '', workstation_capacity_name: capacity.name || '',
    scheduling_mode: capacity.scheduling_mode || 'batch', throughput_per_hour: Number(capacity.throughput_per_hour || 0), batch_size_qty: Number(split.custom_batch_size_qty ?? capacity.batch_size_qty ?? 0), batch_size_unit: capacity.batch_size_unit || '', standard_minutes: Number(capacity.standard_minutes || 0), hourly_rate: Number(capacity.hourly_rate || 0), cost_method: normalizeCapacityCostMethod(capacity), piece_rate: Number(capacity.piece_rate || 0) }
  return next.scheduling_mode === 'quantity' ? { ...next, custom_batch_size_qty: null, batch_input: false, planned_batch_count: 0, planned_qty: Number(split.planned_qty || 0) } : keepQuantity ? next : { ...withCapacityBatchCount(next, count), batch_count_source: split.batch_count_source || 'manual' }
}

export function withCustomCapacityBatchSize(split, value, rows = [], item = {}, capacity = null) {
  const custom = { ...split, custom_batch_size_qty: value }
  let next = capacity ? applyCapacityBatchSnapshot(custom, capacity) : { ...custom, batch_size_qty: Number(value || 0) }
  const source = split.batch_count_source || 'manual'
  let count = split.batch_input ? split.planned_batch_count : plannedCapacitySplitMetrics(split).planned_batch_count || 1
  if (source === 'auto' && !capacitySplitInputError({ ...next, batch_input: false })) {
    const recommendation = capacityBatchRecommendation(next, rows.map(row => row === split ? next : row), item)
    if (recommendation?.batch_count > 0) count = recommendation.batch_count
  }
  return { ...withCapacityBatchCount(next, count), batch_count_source: source }
}

function signedSplitQty(qty) { return Number(Number(qty).toFixed(3)) }

function capacityRowBaseQty(split, kind) {
  const metrics = plannedCapacitySplitMetrics(split)
  return kind === 'weight' ? metrics.planned_qty_g : metrics.planned_qty
}

export function capacityBatchRecommendation(split, rows = [], item = {}) {
  if (split.scheduling_mode === 'quantity' || capacitySplitInputError({ ...split, batch_input: false })) return null
  const basis = capacityBaseQty(split, item)
  if (!(basis.batchBaseQty > 0 && basis.targetBaseQty > 0)) return null
  const others = rows.filter(row => row !== split && !(split.local_key && row.local_key === split.local_key) && splitRowsSameOperation(row, split))
  const used = others.reduce((sum, row) => sum + capacityRowBaseQty(row, basis.kind), 0)
  const remaining = Math.max(0, basis.targetBaseQty - used)
  const count = Math.ceil(remaining / basis.batchBaseQty - 1e-9)
  const lower = Math.max(0, count - 1)
  const toQty = value => basis.kind === 'weight' && ['kg', '千克', '公斤'].includes(normalizedCapacityUnit(split.batch_size_unit)) ? value / 1000 : value
  return {
    batch_count: count,
    planned_qty: signedSplitQty(count * Number(split.batch_size_qty)),
    diff_qty: signedSplitQty(toQty(used + count * basis.batchBaseQty - basis.targetBaseQty)),
    lower_batch_count: lower,
    lower_planned_qty: signedSplitQty(lower * Number(split.batch_size_qty)),
    lower_diff_qty: signedSplitQty(toQty(used + lower * basis.batchBaseQty - basis.targetBaseQty)),
    remaining_qty: signedSplitQty(toQty(remaining)),
    unit: String(split.batch_size_unit || ''),
  }
}

export function capacityOperationVariance(rows = [], item = {}, operation = {}) {
  const matching = rows.filter(row => capacitySplitMatchesOperation(row, operation))
  const reference = matching.find(row => capacityBaseQty(row, item).batchBaseQty > 0)
  if (!reference) return null
  const basis = capacityBaseQty(reference, item)
  const arranged = matching.reduce((sum, row) => sum + capacityRowBaseQty(row, basis.kind), 0)
  const factor = basis.kind === 'weight' && ['kg', '千克', '公斤'].includes(normalizedCapacityUnit(reference.batch_size_unit)) ? 1000 : 1
  return { required_qty: signedSplitQty(basis.targetBaseQty / factor), arranged_qty: signedSplitQty(arranged / factor), diff_qty: signedSplitQty((arranged - basis.targetBaseQty) / factor), unit: reference.batch_size_unit }
}

export function workOrderCapacitySummary(rows = [], item = {}, operation = {}) {
  const variance = capacityOperationVariance(rows, item, operation)
  return variance ? { ...variance, output_g: productionPlanItemOutputTargetG(item) } : null
}

export function capacitySplitAvailabilityError(split, item, operation, capacities = []) {
  const inputError = capacitySplitInputError(split)
  if (inputError) return inputError
  const capacity = capacities.find(row => Number(row.id) === Number(split.workstation_capacity_id))
  if (!capacity) return '请选择有效产能'
  if (capacity.status !== 'active' || capacity.workstation_status === 'inactive') return '工位或产能已停用，请重新选择'
  const frozenOperation = productionPlanItemOperations(item).find(op => capacitySplitMatchesOperation(split, op)) || operation
  if (!capacityAppliesToOperation(capacity, frozenOperation)) return '工位已不适用于当前工序，请重新选择'
  const issue = processingCapacityError(item, frozenOperation, capacity, split)
  if (issue) return issue
  const basis = capacityBaseQty(capacity, item)
  if (!(basis.batchBaseQty > 0 && basis.targetBaseQty > 0)) return '当前产能单位无法换算本任务数量'
  return ''
}

export function takeAllCapacityBatches(rows, split, item, capacity = null) {
  const current = capacity ? applyCapacityBatchSnapshot(split, capacity) : split
  const basis = capacityBaseQty(current, item)
  if (!(basis.batchBaseQty > 0 && basis.targetBaseQty > 0)) throw new Error('当前产能单位无法换算本任务数量')
  const next = current.scheduling_mode === 'quantity' ? { ...current, batch_input: false, planned_batch_count: 0, planned_qty: qtyFromBaseForCapacity(basis.targetBaseQty, current.batch_size_unit, item.spec_g || 0) } : withCapacityBatchCount(current, Math.ceil(basis.targetBaseQty / basis.batchBaseQty - 1e-9))
  return rows.flatMap(row => row === split ? [next] : splitRowsSameOperation(row, split) ? [] : [row])
}

export function plannedCapacitySplitMetrics(split = {}) {
  const batchSizeQty = Math.max(0, Number(split.batch_size_qty || 0))
  const standardMinutes = Math.max(0, Math.round(Number(split.standard_minutes || 0)))
  const hourlyRate = Math.max(0, Number(split.hourly_rate || 0))
  const legacyBatchCount = Math.max(0, Math.round(Number(split.planned_batch_count || 0)))
  const specG = Number(split.spec_g || split.item_spec_g || 0)
  const salesSpecCount = Number(split.sales_spec_count || split.item_sales_spec_count || 0)
  const itemTargetG = Number(split.item_target_g || split.planned_item_g || 0)
  let plannedQty = split.batch_input ? (capacitySplitInputError(split) ? 0 : Number(split.planned_batch_count) * batchSizeQty) : Math.max(0, Number(split.planned_qty || 0))
  if (!split.batch_input && plannedQty <= 0 && legacyBatchCount > 0 && batchSizeQty > 0) {
    plannedQty = legacyBatchCount * batchSizeQty
  }
  plannedQty = Number(plannedQty.toFixed(3))
  const isQuantity = split.scheduling_mode === 'quantity'
  const plannedBatchCount = isQuantity ? 0 : plannedQty > 0 && batchSizeQty > 0
    ? Math.ceil(plannedQty / batchSizeQty - 1e-9)
    : split.batch_input ? 0 : legacyBatchCount
  let plannedQtyG = plannedCapacitySplitQtyG(plannedQty, split.batch_size_unit, specG, salesSpecCount, itemTargetG)
  if (!split.batch_input && plannedQtyG <= 0 && Number(split.planned_qty_g || 0) > 0) {
    plannedQtyG = Math.round(Number(split.planned_qty_g || 0))
  }
  const speed = Number(split.throughput_per_hour || 0)
  const plannedSeconds = isQuantity ? (speed > 0 ? Number((plannedQty / speed * 3600).toFixed(6)) : null) : plannedBatchCount * standardMinutes * 60
  const plannedMinutes = plannedSeconds == null ? null : plannedSeconds / 60
  const plannedOperationCost = normalizeCapacityCostMethod(split) === 'piece'
    ? Number((plannedQty * Math.max(0, Number(split.piece_rate || 0))).toFixed(2))
    : plannedMinutes == null ? null : Number((((isQuantity ? plannedQty / speed : plannedMinutes / 60)) * hourlyRate).toFixed(2))
  return {
    planned_batch_count: plannedBatchCount,
    planned_qty: plannedQty,
    planned_qty_g: plannedQtyG,
    planned_minutes: plannedMinutes,
    ...(isQuantity ? { planned_seconds: plannedSeconds } : {}),
    planned_operation_cost: plannedOperationCost,
  }
}

function roundedSplitQty(qty) {
  return Number(Math.max(0, Number(qty || 0)).toFixed(3))
}

export function capacityDefaultPlannedQty(capacity = {}) {
  return roundedSplitQty(capacity.batch_size_qty)
}

export function productionPlanSplitBatchCards(split = {}) {
  const metrics = plannedCapacitySplitMetrics(split)
  const plannedBatchCount = Math.max(0, Math.round(Number(metrics.planned_batch_count || 0)))
  if (plannedBatchCount <= 0) return []

  const batchSizeQty = roundedSplitQty(split.batch_size_qty)
  const standardMinutes = Math.max(0, Math.round(Number(split.standard_minutes || 0)))
  const unit = String(split.batch_size_unit || '').trim()
  const capacityName = String(split.workstation_capacity_name || '').trim()
  const plannedQty = roundedSplitQty(metrics.planned_qty)
  let remaining = plannedQty

  return Array.from({ length: plannedBatchCount }, (_, index) => {
    const isLast = index === plannedBatchCount - 1
    let plannedQtyForBatch = batchSizeQty > 0
      ? (isLast ? remaining : Math.min(batchSizeQty, remaining))
      : (plannedBatchCount > 0 ? plannedQty / plannedBatchCount : 0)
    if (isLast && plannedQtyForBatch <= 0 && batchSizeQty > 0) plannedQtyForBatch = batchSizeQty
    plannedQtyForBatch = roundedSplitQty(plannedQtyForBatch)
    remaining = roundedSplitQty(remaining - plannedQtyForBatch)

    return {
      label: `第${index + 1}批`,
      workstation_capacity_name: capacityName,
      batch_size_qty: batchSizeQty,
      batch_size_unit: unit,
      planned_qty: plannedQtyForBatch,
      planned_qty_g: plannedCapacitySplitQtyG(
        plannedQtyForBatch,
        unit,
        split.spec_g || split.item_spec_g || 0,
        split.sales_spec_count || split.item_sales_spec_count || 0,
        split.item_target_g || split.planned_item_g || 0,
      ),
      planned_minutes: standardMinutes,
      underfilled: batchSizeQty > 0 && plannedQtyForBatch > 0 && plannedQtyForBatch < batchSizeQty,
    }
  })
}

function operationIDOf(operation = {}) {
  return Number(operation.operation_id || operation.id || 0)
}

function operationSeqOf(operation = {}) {
  return Math.max(0, Math.round(Number(operation.seq || operation.operation_seq || operation.sequence_no || 0)))
}

function operationNameOf(operation = {}) {
  return String(operation.operation || operation.name || '').trim()
}

export function capacityAppliesToOperation(capacity = {}, operation = {}) {
  const opID = operationIDOf(operation)
  const ids = Array.isArray(capacity.applicable_operation_ids)
    ? capacity.applicable_operation_ids.map((id) => Number(id || 0)).filter((id) => id > 0)
    : []
  if (ids.length > 0 && opID > 0) return ids.includes(opID)
  if (ids.length === 0 && Array.isArray(capacity.applicable_operations) && capacity.applicable_operations.length > 0) {
    const opName = operationNameOf(operation)
    return capacity.applicable_operations.some((item) => Number(item?.id || 0) === opID || (opName && String(item?.name || '').trim() === opName))
  }
  return false
}

export function processingRoastGrams(item = {}, operation = {}) {
  const snapshot = parsedProductionPlanSnapshot(item?.sales_spec_snapshot_json)
  return Number(snapshot.roast_operation_id) === operationIDOf(operation) ? Number(snapshot.roast_input_g || 0) : 0
}

// Confirmed loads use grams independently of the selected workstation's unit.
// Earlier requests only froze the weight of one preset.
function confirmedRoastLoads(item, operation) {
  const total = processingRoastGrams(item, operation)
  if (!total) return null
  const snapshot = parsedProductionPlanSnapshot(item.sales_spec_snapshot_json)
  const presets = snapshot.roast_preset_g || []
  const custom = Number(snapshot.roast_custom_g || 0)
  if (!Array.isArray(presets) || new Set(presets).size !== presets.length) return []
  const loads = presets.map(value => ({ grams: Number(value), custom: false }))
  if (custom) loads.push({ grams: custom, custom: true })
  if (!loads.length) return [{ grams: total, custom: false }]
  if (loads.some(load => !Number.isSafeInteger(load.grams) || load.grams <= 0) ||
      loads.reduce((sum, load) => sum + load.grams, 0) !== total) return []
  return loads
}

export function processingRoastLabel(item, operation) {
  const loads = confirmedRoastLoads(item, operation)
  if (!loads) return ''
  if (!loads.length) return '客户确认的烘焙量与批次不符，请核对工单'
  return '客户确认投料 ' + loads.map(load => (load.custom ? '自定义 ' : '') + load.grams / 1000 + ' kg').join(' + ')
}

function roastCapacityGrams(capacity) {
  if ((capacity.scheduling_mode || 'batch') !== 'batch' || !isWeightCapacityUnit(capacity.batch_size_unit)) return 0
  const grams = plannedCapacitySplitQtyG(capacity.batch_size_qty, capacity.batch_size_unit)
  return grams > 0 && qtyFromGForCapacityUnit(grams, capacity.batch_size_unit) === Number(capacity.batch_size_qty) ? grams : 0
}

function matchesRoastLoad(load, capacity, split) {
  const preset = roastCapacityGrams(capacity)
  if (!preset || (!load.custom && load.grams !== preset)) return false
  if (!split) return true
  const qty = qtyFromGForCapacityUnit(load.grams, split.batch_size_unit)
  return qty > 0 && Number(split.batch_size_qty) === qty && (split.custom_batch_size_qty != null) === load.custom &&
    (!load.custom || Number(split.custom_batch_size_qty) === qty) &&
    Number(split.planned_qty) === qty && Number(split.planned_batch_count || 1) === 1
}

export function roastAllocationError(item, operation, rows) {
  const loads = confirmedRoastLoads(item, operation)
  if (!loads) return ''
  const message = '请按客户确认的重量各安排一批，可用自动拆分重新安排'
  if (!loads.length || loads.length !== rows.length) return message
  for (const row of rows) {
    const index = loads.findIndex(load => matchesRoastLoad(load, row, row))
    if (index === -1) return message
    loads.splice(index, 1)
  }
  return ''
}

// Keep the confirmed custom input when changing from kg to g (or back).
// An ordinary task retains the existing reset-on-capacity-change behaviour.
export function selectOperationCapacity(split, capacity, item = {}, refresh = false) {
  const operation = productionPlanItemOperations(item).find(op => capacitySplitMatchesOperation(split, op)) || split
  const loads = confirmedRoastLoads(item, operation)
  if (refresh && !loads) return applyCapacityBatchSnapshot(split, capacity, true)
  const custom = split.custom_batch_size_qty != null && loads?.find(load => load.custom)
  // Do not turn a changed station preset into another customer-selected load.
  if (refresh && loads && !custom && roastCapacityGrams(split) !== roastCapacityGrams(capacity)) return split
  const quantity = custom ? qtyFromGForCapacityUnit(custom.grams, capacity.batch_size_unit) : null
  return applyCapacityBatchSnapshot({ ...split, custom_batch_size_qty: quantity }, capacity)
}

function processingCapacityError(item, operation, capacity, split) {
  const loads = confirmedRoastLoads(item, operation)
  if (loads && !loads.some(load => matchesRoastLoad(load, capacity, split))) {
    return '须按客户确认的烘焙数量逐批选择对应的工位产能，每行整批安排 1 批'
  }
  const rules = item?.processing_minimums?.filter(row => Number(row.operation_id) === operationIDOf(operation))
  if (!rules?.length) return ''
  const rule = rules.find(row => Number(row.workstation_id) === Number(capacity.workstation_id))
  const unit = normalizedCapacityUnit(capacity.batch_size_unit)
  if (!rule || capacity.scheduling_mode !== 'quantity' || !isCountCapacityUnit(unit) || (['袋', '包', '条', '盒'].includes(unit) && rule.unit !== unit)) {
    return '该工位产能不适用于本次代加工规格'
  }
  const target = Number(item.sales_spec_count || item.planned_inventory_qty || item.output_qty || 0)
  const qty = Number(split?.planned_qty ?? target)
  if (!Number.isSafeInteger(qty) || qty < rule.minimum_qty) return `该工位每次最低生产量为 ${rule.minimum_qty} ${rule.unit}，请整件安排`
  if (qty > target) return `本次代加工已确认 ${target} ${rule.unit}，请按确认数量安排`
  return ''
}

export function applicableOperationCapacities(operation = {}, capacities = [], item = {}, split = null) {
  const frozenSplit = split && processingRoastGrams(item, operation) ? split : null
  return (capacities || [])
    .filter((capacity) => String(capacity?.status || 'active').trim() === 'active')
    .filter((capacity) => capacity?.workstation_status !== 'inactive')
    .filter((capacity) => capacity?.scheduling_mode === 'quantity' || Number(capacity?.batch_size_qty || 0) > 0)
    .filter((capacity) => capacityAppliesToOperation(capacity, operation))
    .filter((capacity) => !processingCapacityError(item, operation, capacity, frozenSplit))
}

export function operationCapacityAutoSplitError(item = {}, operation = {}, capacities = []) {
  if (productionPlanItemTargetG(item) <= 0 && Number(item.sales_spec_count || 0) <= 0) return '当前计划行缺少计划产量，无法自动拆分'
  const loads = confirmedRoastLoads(item, operation)
  if (loads) return scheduleRoastLoads(item, operation, capacities, loads).error || ''
  if (!applicableOperationCapacities(operation, capacities, item).length) {
    if (item.processing_minimums?.some(row => Number(row.operation_id) === operationIDOf(operation))) return '当前数量没有满足最低生产量的可用工位，请检查工位设置'
    return '当前工序没有可用的工位产能，或工位产能未绑定该工序'
  }
  return ''
}

function capacityBaseQty(capacity = {}, item = {}) {
  const batchSizeQty = capacity.scheduling_mode === 'quantity' ? 1 : Number(capacity.batch_size_qty || 0)
  const unit = capacity.batch_size_unit
  const targetG = productionPlanItemTargetG(item)
  if (batchSizeQty <= 0) return { kind: '', batchBaseQty: 0, targetBaseQty: 0 }
  if (isWeightCapacityUnit(unit)) {
    const batchBaseQty = plannedCapacitySplitQtyG(batchSizeQty, unit, item.spec_g || item.item_spec_g || 0)
    return { kind: 'weight', batchBaseQty, targetBaseQty: targetG }
  }
  if (isCountCapacityUnit(unit) && Number(item.sales_spec_count || 0) > 0) {
    return { kind: 'count', batchBaseQty: batchSizeQty, targetBaseQty: Number(item.sales_spec_count) }
  }
  if (isCountCapacityUnit(unit) && Number(item.spec_g || 0) > 0) {
    return { kind: 'count', batchBaseQty: batchSizeQty, targetBaseQty: qtyFromGForCapacityUnit(targetG, unit, item.spec_g || 0) }
  }
  return { kind: '', batchBaseQty: 0, targetBaseQty: 0 }
}

function qtyFromBaseForCapacity(baseQty, unit, specG = 0) {
  const normalized = normalizedCapacityUnit(unit)
  if (normalized === 'kg' || normalized === '千克' || normalized === '公斤') return roundedSplitQty(baseQty / 1000)
  if (normalized === 'g' || normalized === '克') return roundedSplitQty(baseQty)
  if (isCountCapacityUnit(unit)) return roundedSplitQty(baseQty)
  if (Number(specG || 0) > 0) return qtyFromGForCapacityUnit(baseQty, unit, specG)
  return roundedSplitQty(baseQty)
}

export function capacitySplitMatchesOperation(split = {}, operation = {}) {
  const leftSeq = Number(split.operation_seq || split.seq || 0)
  const rightSeq = Number(operation.operation_seq || operation.seq || operation.sequence_no || 0)
  if (leftSeq > 0 && rightSeq > 0) return leftSeq === rightSeq
  const leftID = Number(split.operation_id || 0)
  const rightID = Number(operation.operation_id || operation.id || 0)
  if (leftID > 0 && rightID > 0) return leftID === rightID
  return String(split.operation || '').trim() === String(operation.operation || operation.name || '').trim()
}

function splitRowsSameOperation(row, split) {
  if (Number(row?.production_plan_item_id || 0) !== Number(split?.production_plan_item_id || 0)) return false
  const leftSeq = Math.max(0, Math.round(Number(row?.operation_seq || 0)))
  const rightSeq = Math.max(0, Math.round(Number(split?.operation_seq || 0)))
  if (leftSeq > 0 || rightSeq > 0) return leftSeq === rightSeq
  const leftID = Number(row?.operation_id || 0)
  const rightID = Number(split?.operation_id || 0)
  if (leftID > 0 || rightID > 0) return leftID === rightID
  return String(row?.operation || '').trim() === String(split?.operation || '').trim()
}

export function maxAssignableQtyForCapacitySplit(split = {}, rows = [], target = {}) {
  const specG = Number(target.spec_g || split.spec_g || split.item_spec_g || 0)
  const plannedG = productionPlanItemTargetG(target)
  const salesSpecCount = Number(target.sales_spec_count || split.sales_spec_count || split.item_sales_spec_count || 0)
  if (isCountCapacityUnit(split.batch_size_unit) && salesSpecCount > 0) {
    const usedQty = (rows || [])
      .filter((row) => row !== split && splitRowsSameOperation(row, split))
      .reduce((sum, row) => sum + Number(plannedCapacitySplitMetrics(row).planned_qty || 0), 0)
    const remainingQty = Math.max(0, salesSpecCount - usedQty)
    const batchQty = Number(split.batch_size_qty || 0)
    if (remainingQty <= 0) return 0
    if (batchQty > 0 && remainingQty >= batchQty) return roundedSplitQty(Math.floor(remainingQty / batchQty) * batchQty)
    return roundedSplitQty(remainingQty)
  }
  const usedG = (rows || [])
    .filter((row) => row !== split && splitRowsSameOperation(row, split))
    .reduce((sum, row) => sum + (plannedCapacitySplitMetrics({ ...row, spec_g: row.spec_g || specG }).planned_qty_g || 0), 0)
  const remainingG = Math.max(0, plannedG - usedG)
  const batchG = plannedCapacitySplitQtyG(Number(split.batch_size_qty || 0), split.batch_size_unit, specG)
  if (remainingG <= 0) return 0
  if (batchG > 0 && remainingG >= batchG) {
    return qtyFromGForCapacityUnit(Math.floor(remainingG / batchG) * batchG, split.batch_size_unit, specG)
  }
  return qtyFromGForCapacityUnit(remainingG, split.batch_size_unit, specG)
}

function scheduleRoastLoads(item, operation, capacities, loads) {
  if (!loads.length) return { error: '客户确认的烘焙量与批次不符，请核对工单' }
  const eligible = applicableOperationCapacities(operation, capacities, item)
  const rows = []
  for (const load of loads) {
    // A custom amount borrows the closest enabled capacity's time/cost, not its quantity.
    const capacity = eligible.filter(c => matchesRoastLoad(load, c))
      .sort((a,b) => Math.abs(roastCapacityGrams(a) - load.grams) - Math.abs(roastCapacityGrams(b) - load.grams) ||
        Number(a.workstation_id) - Number(b.workstation_id) || Number(a.id) - Number(b.id))[0]
    if (!capacity) return { error: `没有匹配客户烘焙量 ${load.grams} g 的启用产能，请检查工位设置` }
    rows.push(applyCapacityBatchSnapshot({
      production_plan_item_id: Number(item.id || item.production_plan_item_id || 0),
      operation_seq: operationSeqOf(operation),
      operation_id: operationIDOf(operation),
      operation: operationNameOf(operation),
      item_target_g: productionPlanItemOutputTargetG(item),
      batch_input: true, planned_batch_count: 1, batch_count_source: 'auto',
      ...(load.custom ? { custom_batch_size_qty: qtyFromGForCapacityUnit(load.grams, capacity.batch_size_unit) } : {}),
      note: '',
    }, capacity))
  }
  return { rows }
}

export function buildOperationCapacityAutoSplits(item = {}, operation = {}, capacities = [], { wholeBatches = true } = {}) {
  const inputTargetG = productionPlanItemTargetG(item)
  const outputTargetG = productionPlanItemOutputTargetG(item)
  if (inputTargetG <= 0 && Number(item.sales_spec_count || 0) <= 0) return []
  const loads = confirmedRoastLoads(item, operation)
  if (loads) return scheduleRoastLoads(item, operation, capacities, loads).rows || []
  const candidates = []
  for (const capacity of applicableOperationCapacities(operation, capacities, item)) {
    const { batchBaseQty, targetBaseQty } = capacityBaseQty(capacity, item)
    if (!(batchBaseQty > 0 && targetBaseQty > 0)) continue
    const byQuantity = capacity.scheduling_mode === 'quantity'
    const batches = byQuantity ? 1 : Math.ceil(targetBaseQty / batchBaseQty)
    const fullAmount = byQuantity ? targetBaseQty : batches * batchBaseQty
    // A relative excess is comparable even when candidates use pieces and grams.
    candidates.push({ capacity, batches, excess: (fullAmount - targetBaseQty) / targetBaseQty,
      amount: wholeBatches ? fullAmount : targetBaseQty })
  }
  candidates.sort((a, b) => a.excess - b.excess || a.batches - b.batches ||
    Number(a.capacity.workstation_id) - Number(b.capacity.workstation_id) || Number(a.capacity.id) - Number(b.capacity.id))
  if (!candidates.length) return []
  const { capacity, amount, batches } = candidates[0]
  return [{
    production_plan_item_id: Number(item.id || item.production_plan_item_id || 0),
    operation_seq: operationSeqOf(operation),
    operation_id: operationIDOf(operation),
    operation: operationNameOf(operation),
    workstation_id: Number(capacity.workstation_id || 0),
    workstation: String(capacity.workstation || ''),
    workstation_capacity_id: Number(capacity.id || 0),
    workstation_capacity_name: String(capacity.name || ''),
    scheduling_mode: capacity.scheduling_mode || 'batch',
    throughput_per_hour: Number(capacity.throughput_per_hour || 0),
    batch_size_qty: Number(capacity.batch_size_qty || 0),
    batch_size_unit: String(capacity.batch_size_unit || ''),
    standard_minutes: Math.max(0, Math.round(Number(capacity.standard_minutes || 0))),
    hourly_rate: Math.max(0, Number(capacity.hourly_rate || 0)),
    cost_method: normalizeCapacityCostMethod(capacity),
    piece_rate: Math.max(0, Number(capacity.piece_rate || 0)),
    spec_g: Number(item.spec_g || 0),
    sales_spec_count: Number(item.sales_spec_count || 0),
    item_target_g: outputTargetG,
    planned_qty: qtyFromBaseForCapacity(amount, capacity.batch_size_unit, item.spec_g || 0),
    ...(wholeBatches && capacity.scheduling_mode !== 'quantity' ? { batch_input: true, batch_count_source: 'auto', planned_batch_count: batches } : {}),
    note: '',
  }]
}

export function buildProductionPlanOperationSplitPayload(rows = []) {
  for (const row of rows) {
    const error = capacitySplitInputError(row)
    if (error) throw new Error(error)
  }
  const items = (rows || [])
    .map((row) => {
      return {
        production_plan_item_id: Number(row.production_plan_item_id || 0),
        operation_seq: Math.max(0, Math.round(Number(row.operation_seq || 0))),
        operation: String(row.operation || '').trim(),
        workstation_capacity_id: Number(row.workstation_capacity_id || 0),
        ...(row.custom_batch_size_qty != null ? { custom_batch_size_qty: Number(row.custom_batch_size_qty) } : {}),
        ...(row.batch_input ? { planned_batch_count: Number(row.planned_batch_count) } : { planned_qty: plannedCapacitySplitMetrics(row).planned_qty }),
      }
    })
    .filter((row) => row.production_plan_item_id > 0 && row.workstation_capacity_id > 0 && (row.planned_qty > 0 || row.planned_batch_count > 0))
  return { items }
}

export function buildProductionPlanListQuery(filters = {}) {
  const params = new URLSearchParams()
  const status = String(filters.status || '').trim()
  const timeField = PRODUCTION_PLAN_TIME_FIELDS.has(String(filters.time_field || '').trim())
    ? String(filters.time_field || '').trim()
    : 'created_at'
  const from = String(filters.from || '').trim()
  const to = String(filters.to || '').trim()
  let limit = Number(filters.limit || 50)
  if (!Number.isFinite(limit) || limit <= 0) limit = 50
  if (limit > 500) limit = 500

  if (status) params.set('status', status)
  params.set('time_field', timeField)
  if (from) params.set('from', from)
  if (to) params.set('to', to)
  params.set('limit', String(Math.round(limit)))
  return `/api/production-plans?${params.toString()}`
}

export function productionPlanSubmitEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}/submit`
}

export function productionPlanCancelEndpoint(plan) {
  const id = Number(plan?.id || 0)
  if (id <= 0) return ''
  return `/api/production-plans/${id}/cancel`
}

export function productionPlanItemTargetWarehouseEndpoint(plan, item) {
  const planID = Number(plan?.id || 0)
  const itemID = Number(item?.id || item?.production_plan_item_id || 0)
  if (planID <= 0 || itemID <= 0) return ''
  return `/api/production-plans/${planID}/items/${itemID}/target-warehouse`
}

export function buildProductionPlanItemTargetWarehousePayload(targetWarehouse) {
  return { target_warehouse: String(targetWarehouse || '').trim() }
}

export function productionPlanItemComponentSourcesEndpoint(plan, item) {
  const planID = Number(plan?.id || 0)
  const itemID = Number(item?.id || item?.production_plan_item_id || 0)
  if (planID <= 0 || itemID <= 0) return ''
  return `/api/production-plans/${planID}/items/${itemID}/component-sources`
}

export function buildProductionPlanComponentSourcesPayload(sources = []) {
  return {
    sources: (sources || []).map((source) => ({
      component_type: String(source?.component_type || '').trim(),
      component_id: Number(source?.component_id || 0),
      component_bom_spec_id: Number(source?.component_bom_spec_id || 0),
      component_spec_g: Number(source?.component_spec_g || 0),
      ...(source?.picking_version ? { allocation_mode: source.allocation_mode || 'auto', manual_allocations: source.manual_allocations || [] } : {}),
      source_warehouse: String(source?.source_warehouse || '').trim(),
      source_owner_customer_id: Number(source?.source_owner_customer_id || 0),
    })),
  }
}

export function productionPlanCanCancelSubmitted(plan) {
  if (Number(plan?.id || 0) <= 0 || String(plan?.status || '').trim() !== 'submitted') return false
  const workOrders = Array.isArray(plan?.related_work_orders) ? plan.related_work_orders : []
  if (!workOrders.length) return false
  return workOrders.every((row) => {
    const status = String(row?.status || '').trim()
    return ['released', 'cancelled'].includes(status) && Number(row?.running_item_id || 0) <= 0
  })
}

export function productionPlanCancelTargetsCurrentPlan(cancelledPlan, currentPlan) {
  const cancelledID = Number(cancelledPlan?.id || 0)
  const currentID = Number(currentPlan?.id || 0)
  return cancelledID > 0 && cancelledID === currentID
}

function manufacturingOutputType(item = {}) {
  return String(item.type || item.output_type || item.item_type || '').trim().toLowerCase() === 'material' ? 'material' : 'product'
}

function manufacturingOutputID(item = {}, type = manufacturingOutputType(item)) {
  const typedID = type === 'material'
    ? item.output_material_id || item.material_id
    : item.output_product_id || item.product_id
  return Number(typedID || item.output_id || item.id || item.item_id || 0)
}

function manufacturingOutputName(item = {}) {
  return String(item.name || item.output_name || item.item_name || '').trim()
}

function manufacturingNodeKey(item = {}) {
  const explicitKey = String(item.key || item.node_key || '').trim()
  if (explicitKey) return explicitKey
  const type = manufacturingOutputType(item)
  const base = `${type}:${manufacturingOutputID(item, type)}${Number(item.bom_spec_id || 0) > 0 ? `:bom_spec:${item.bom_spec_id}` : ''}`
  return item.scope ? `${base}::${item.scope}` : base
}

function manufacturingItemLabel(item = {}) {
  const type = manufacturingOutputType(item)
  const typeLabel = type === 'material' ? '物料' : '商品'
  const name = manufacturingOutputName(item) || `#${manufacturingOutputID(item, type)}`
  return `${typeLabel} · ${name}`
}

function manufacturingActionLabel(action = '') {
  return ({ inventory: '库存覆盖', manufacture: '安排生产', purchase: '采购/补料' })[String(action || '').trim().toLowerCase()] || '待处理'
}

function manufacturingPlanFallbackRows(plan = {}) {
  const items = Array.isArray(plan.items) ? plan.items : []
  const gaps = Array.isArray(plan.supply_gaps) ? plan.supply_gaps : []
  if (!items.length && !gaps.length) return []

  const itemByPlanID = new Map()
  const itemRows = items.map((item, index) => {
    const type = String(item.output_type || '').trim().toLowerCase() === 'material' || (!item.output_type && Number(item.output_material_id || 0) > 0)
      ? 'material'
      : 'product'
    const output = {
      type,
      id: Number(item.output_id || (type === 'material' ? item.output_material_id : item.output_product_id || item.product_id) || 0),
      name: String(item.output_name || (type === 'material' ? item.output_material_name : item.product_name) || '').trim(),
      unit: String(item.output_unit || item.inventory_unit || '').trim(),
    }
    const required = Number(item.required_qty ?? item.total_required_qty ?? item.output_qty ?? item.planned_inventory_qty ?? 0)
    const covered = Number(item.stock_covered_qty ?? item.inventory_covered_qty ?? 0)
    const shortage = Number(item.shortage_qty ?? item.net_shortage_qty ?? item.output_qty ?? Math.max(0, required - covered))
    const explicitDepth = Number(item.depth ?? item.dependency_depth)
    const depth = Number.isFinite(explicitDepth) && explicitDepth >= 0 ? explicitDepth : (type === 'material' ? 1 : 0)
    const consumerPlanItemID = Number(item.consumer_plan_item_id || item.downstream_plan_item_id || item.parent_plan_item_id || 0)
    const row = {
      ...item,
      key: manufacturingNodeKey(output),
      plan_item_id: Number(item.id || item.production_plan_item_id || 0),
      consumer_plan_item_id: consumerPlanItemID,
      depth,
      type,
      type_label: type === 'material' ? '物料' : '商品',
      name: output.name || (output.id > 0 ? `#${output.id}` : `计划行 #${Number(item.id || index + 1)}`),
      unit: output.unit,
      required_qty: required,
      stock_covered_qty: covered,
      shortage_qty: shortage,
      action_label: manufacturingActionLabel(item.action || 'manufacture'),
      blocking: Boolean(item.blocking),
      dependency_label: type === 'material' ? '供给计划内商品' : '最终产出',
      _index: index,
      _output: output,
    }
    if (row.plan_item_id > 0) itemByPlanID.set(row.plan_item_id, row)
    return row
  })

  for (const row of itemRows) {
    const consumer = itemByPlanID.get(row.consumer_plan_item_id)
    if (!consumer) continue
    row.depth = Math.max(row.depth, consumer.depth + 1)
    row.dependency_label = `供给 ${manufacturingItemLabel(consumer._output)}`
  }

  const gapRows = gaps.map((gap, index) => {
    const type = String(gap.item_type || gap.component_type || '').trim().toLowerCase() === 'product' ? 'product' : 'material'
    const id = Number(gap.item_id || gap.material_id || gap.product_id || 0)
    const consumer = itemByPlanID.get(Number(gap.production_plan_item_id || gap.consumer_plan_item_id || 0))
    const requiredG = Number(gap.required_g || 0)
    const requiredUnits = Number(gap.required_units || 0)
    const required = requiredG > 0 ? requiredG : requiredUnits
    const status = String(gap.status || '').trim().toLowerCase()
    return {
      ...gap,
      key: `gap:${type}:${id}:${Number(gap.id || index + 1)}`,
      depth: consumer ? consumer.depth + 1 : 1,
      type,
      type_label: type === 'material' ? '物料' : '商品',
      name: String(gap.item_name || gap.material_name || gap.product_name || '').trim() || (id > 0 ? `#${id}` : '待补足对象'),
      unit: requiredG > 0 ? 'g' : (requiredUnits > 0 ? '件' : String(gap.unit || '').trim()),
      required_qty: required,
      stock_covered_qty: 0,
      shortage_qty: required,
      action_label: manufacturingActionLabel('purchase'),
      blocking: !['resolved', 'completed', 'closed'].includes(status),
      dependency_label: consumer ? `阻断 ${manufacturingItemLabel(consumer._output)}` : '待补足上游供应',
      _index: items.length + index,
    }
  })

  return [...itemRows, ...gapRows]
    .sort((a, b) => a.depth - b.depth || a._index - b._index)
    .map(({ _index, _output, ...row }) => row)
}

export function manufacturingPlanRows(payload = {}) {
  const plan = payload.multilevel_plan || payload.manufacturing_plan || payload
  const nodes = Array.isArray(plan.nodes) ? plan.nodes : []
  const edges = Array.isArray(plan.edges) ? plan.edges : []
  if (!nodes.length) {
    return manufacturingPlanFallbackRows({
      ...payload,
      ...plan,
      items: plan.items || payload.items || [],
      supply_gaps: plan.supply_gaps || payload.supply_gaps || [],
    })
  }
  const byKey = new Map(nodes.map((node) => {
    const item = node.item || node.output || node
    return [manufacturingNodeKey(item), { node, item }]
  }))
  const suppliersByConsumer = new Map()
  const consumersBySupplier = new Map()
  for (const edge of edges) {
    const consumer = String(edge.consumer_key || edge.consumerKey || '').trim()
    const supplier = String(edge.supplier_key || edge.supplierKey || '').trim()
    if (!consumer || !supplier) continue
    if (!suppliersByConsumer.has(consumer)) suppliersByConsumer.set(consumer, [])
    suppliersByConsumer.get(consumer).push(supplier)
    if (!consumersBySupplier.has(supplier)) consumersBySupplier.set(supplier, [])
    consumersBySupplier.get(supplier).push(consumer)
  }
  const roots = [...byKey.keys()].filter((key) => !(consumersBySupplier.get(key) || []).length)
  const ordered = []
  const seen = new Set()
  const visit = (key, depth) => {
    if (!byKey.has(key) || seen.has(key)) return
    seen.add(key)
    ordered.push({ key, depth })
    for (const supplier of suppliersByConsumer.get(key) || []) visit(supplier, depth + 1)
  }
  for (const key of roots) visit(key, 0)
  for (const key of byKey.keys()) visit(key, 0)
  return ordered.map(({ key, depth }) => {
    const { node, item } = byKey.get(key)
    const consumers = [...new Set(consumersBySupplier.get(key) || [])]
      .map((consumerKey) => byKey.get(consumerKey)?.item)
      .filter(Boolean)
    const backendDepth = Number(node.depth)
    const displayDepth = Number.isFinite(backendDepth) && backendDepth >= 0 ? backendDepth : depth
    const type = key.startsWith('material:') ? 'material' : 'product'
    return {
      ...node,
      key,
      depth: displayDepth,
      type,
      type_label: type === 'material' ? '物料' : '商品',
      name: manufacturingOutputName(item) || `#${manufacturingOutputID(item, type)}`,
      unit: String(item.unit || node.output_unit || '').trim(),
      required_qty: Number(node.required_qty || 0),
      stock_covered_qty: Number(node.stock_covered_qty || 0),
      shortage_qty: Number(node.shortage_qty || 0),
      action_label: Number(node.inflight_covered_qty || 0) > 0 && Number(node.shortage_qty || 0) <= 0 ? '等待已分配产出' : manufacturingActionLabel(node.action),
      blocking: Boolean(node.blocking),
      dependency_label: consumers.length
        ? `供给 ${consumers.map((consumer) => manufacturingItemLabel(consumer)).join('；')}`
        : '最终产出',
    }
  })
}

function productionGapQuantityLabel(value, unit = '') {
  const amount = Math.max(0, Number(value || 0))
  const formatted = Number.isInteger(amount) ? String(amount) : String(Number(amount.toFixed(3)))
  return unit ? `${formatted} ${String(unit).trim()}` : formatted
}

function productionGapOrderDetails(row = {}) {
  if (Array.isArray(row.order_details) && row.order_details.length) return row.order_details
  return String(row.order_nos || '').split(/[,，、]/).map((orderNo) => orderNo.trim()).filter(Boolean).map((orderNo) => ({
    order_no: orderNo,
    customer_name: '',
    quantity: Number(row.sales_spec_count || row.need_units || 0),
    sales_unit: String(row.sales_unit || row.inventory_unit || '').trim(),
  }))
}

export function productionGapProductRows(rows = []) {
  const groups = new Map()
  for (const [rowIndex, row] of (rows || []).entries()) {
    const productID = Number(row.parent_product_id || row.product_id || 0)
    const productIdentity = productID > 0
      ? `product:${productID}`
      : `unresolved:${String(row.selection_id || row.selection_key || `row-${rowIndex}`).trim()}`
    const specID = Number(row.bom_spec_id || 0)
    const specIdentity = specID > 0 ? `bom_spec:${specID}` : `legacy:${Number(row.spec_g || 0)}:${String(row.spec_label || row.sales_unit || '').trim()}`
    const key = `${productIdentity}:${specIdentity}`
    if (!groups.has(key)) groups.set(key, { key, product: String(row.parent_product_name || row.product || '').trim(), spec_label: String(row.spec_label || row.sales_unit || '').trim(), rows: [], order_details: [] })
    const group = groups.get(key)
    group.rows.push(row)
    group.order_details.push(...productionGapOrderDetails(row))
  }
  return [...groups.values()].map((group) => {
    const orderLines = new Map()
    const orderNumbers = new Set()
    for (const detail of group.order_details) {
      const orderIdentity = Number(detail.order_id || 0) > 0 ? `id:${detail.order_id}` : `no:${String(detail.order_no || '').trim()}`
      const key = `${orderIdentity}:${String(detail.customer_name || '').trim()}:${String(detail.sales_unit || '').trim()}`
      orderNumbers.add(orderIdentity)
      if (!orderLines.has(key)) orderLines.set(key, { ...detail, quantity: 0 })
      orderLines.get(key).quantity += Number(detail.quantity || 0)
    }
    const orderDetails = [...orderLines.values()]
    return {
      ...group,
      order_details: orderDetails,
      order_count: orderNumbers.size,
      need_label: productionSalesQuantityLabel(group.rows, 'need'),
      available_label: productionSalesQuantityLabel(group.rows, 'available'),
      gap_label: productionSalesQuantityLabel(group.rows, 'gap'),
    }
  })
}

export function productionGapMaterialRows(payload = {}) {
  const groups = new Map()
  for (const row of manufacturingPlanRows(payload).filter((item) => item.type === 'material')) {
    const materialID = Number(row.item?.id || row.output_material_id || row.item_id || row.material_id || row.component_id || 0)
    const materialIdentity = materialID > 0 ? `material:${materialID}` : `name:${String(row.name || '').trim()}`
    const key = `${materialIdentity}:${String(row.unit || '').trim().toLowerCase()}`
    if (!groups.has(key)) groups.set(key, { ...row, key, required_qty: 0, stock_covered_qty: 0, inflight_covered_qty: 0, shortage_qty: 0, usages: [] })
    const group = groups.get(key)
    group.required_qty += Number(row.required_qty || 0)
    group.stock_covered_qty += Number(row.stock_covered_qty || 0)
    group.inflight_covered_qty += Number(row.inflight_covered_qty || 0)
    group.shortage_qty += Number(row.shortage_qty || 0)
    if (row.dependency_label && !group.usages.includes(row.dependency_label)) group.usages.push(row.dependency_label)
    if (String(row.action || '').toLowerCase() === 'manufacture') group.action = 'manufacture'
    else if (!group.action || group.action === 'inventory') group.action = String(row.action || '').toLowerCase()
    group.blocking ||= Boolean(row.blocking)
  }
  const priority = { manufacture: 0, purchase: 1, waiting: 2, satisfied: 3 }
  return [...groups.values()].map((row) => {
    let status = 'satisfied'
    if (row.shortage_qty > 0) status = row.action === 'manufacture' ? 'manufacture' : 'purchase'
    else if (row.inflight_covered_qty > 0) status = 'waiting'
    const statusLabel = ({ manufacture: '需制造', purchase: '待补料', waiting: '在产覆盖', satisfied: '库存满足' })[status]
    return {
      ...row,
      status,
      status_label: statusLabel,
      usage_label: row.usages.filter((label) => label !== '最终产出').join('；') || '生产用料',
      required_label: productionGapQuantityLabel(row.required_qty, row.unit),
      stock_label: productionGapQuantityLabel(row.stock_covered_qty, row.unit),
      inflight_label: productionGapQuantityLabel(row.inflight_covered_qty, row.unit),
      shortage_label: productionGapQuantityLabel(row.shortage_qty, row.unit),
    }
  }).sort((a, b) => priority[a.status] - priority[b.status] || a.name.localeCompare(b.name, 'zh-CN'))
}

export function productionGapConclusion(productRows = [], materialRows = []) {
  if (!productRows.length) return '请选择要安排生产的商品'
  const product = productRows[0]
  const manufacture = materialRows.find((row) => row.status === 'manufacture')
  const productSummary = productRows.length === 1
    ? `${product.product || '商品'} ${product.gap_label}`
    : `${productRows.length} 种商品`
  if (manufacture) return `本次需生产 ${productSummary}，需先制造${manufacture.name} ${manufacture.shortage_label}`
  return `本次需生产 ${productSummary}，生产用料已满足`
}

export function isPurchasedGrindingTask(item) {
  if (item?.output_type !== 'material') return false
  try {
    const snapshot = typeof item.sales_spec_snapshot_json === 'string' ? JSON.parse(item.sales_spec_snapshot_json) : item.sales_spec_snapshot_json
    return Number(snapshot?.purchase_source_item_id) > 0
  } catch { return false }
}
