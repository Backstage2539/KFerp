import { capacitySplitInputError } from './produce-plan.js'

export function workOrderStatusOptions() {
  return [
    { value: '', label: '全部' },
    { value: 'draft', label: '草稿' },
    { value: 'released', label: '未开工' },
    { value: 'running', label: '生产中' },
    { value: 'partially_completed', label: '部分完成' },
    { value: 'completed', label: '已完成' },
    { value: 'cancelled', label: '已取消' },
    { value: 'stopped', label: '已停止剩余生产' },
  ]
}

export function canStartWorkOrder(row) {
  return Number(row?.id || 0) > 0 && String(row?.status || '').trim() === 'released'
}

export function canEditWorkOrderSplits(row) {
  return Number(row?.id || 0) > 0 && String(row?.status || '').trim() === 'released' && Number(row?.running_item_id || 0) <= 0
}

export function canCancelWorkOrder(row) {
  return Number(row?.id || 0) > 0 && String(row?.status || '').trim() === 'released' && Number(row?.running_item_id || 0) <= 0
}

// A roast shortfall owns the released task until the operator has reviewed
// the downstream impact. The server supplies the quantities and their units.
export function roastShortfall(row) {
  const raw = row?.sales_spec_snapshot_json
  if (row?.status !== 'released' || typeof raw !== 'string' || !raw.includes('"roast_shortfall"')) return null
  let info
  try {
    info = JSON.parse(raw)?.roast_shortfall
  } catch {
    return null
  }
  if (!info || typeof info !== 'object') return null
  const downstream = Array.isArray(info.downstream) ? info.downstream : []
  const producible = entry => Number.isFinite(entry?.suggested) && entry.suggested > 0 &&
    Number.isFinite(entry.minimum) && entry.minimum >= 0 && entry.suggested >= entry.minimum
  const canConfirm = canCancelWorkOrder(row) && producible(info) && info.suggested < info.planned && downstream.every(producible)
  return {
    ...info,
    downstream,
    canConfirm,
    detail: `本批需 ${info.required} ${info.unit}，实收 ${info.delivered} ${info.unit}，缺 ${info.required - info.delivered} ${info.unit}`,
  }
}

export function workOrderPlannedOutput(row = {}) {
  const explicitUnits = Math.max(0, Math.floor(Number(row.planned_units || 0)))
  const explicitLooseG = Math.max(0, Math.round(Number(row.planned_loose_g || 0)))
  if (explicitUnits > 0 || explicitLooseG > 0) {
    return { units: explicitUnits, loose_g: explicitLooseG }
  }
  const plannedG = Math.max(0, Math.round(Number(row.planned_output_g || row.finished_g || row.planned_g || 0)))
  const specG = Math.max(0, Math.round(Number(row.spec_g || 0)))
  if (plannedG <= 0 || specG <= 0) return { units: 0, loose_g: 0 }
  return {
    units: Math.floor(plannedG / specG),
    loose_g: plannedG % specG,
  }
}

export function formatWorkOrderPlannedOutput(row = {}) {
  const typedOutput = workOrderOutputIdentity(row)
  if (typedOutput.qty > 0 && typedOutput.unit) {
    return `${typedOutput.qty.toLocaleString('zh-CN', { maximumFractionDigits: 3 })} ${typedOutput.unit}`
  }
  const output = workOrderPlannedOutput(row)
  return `${output.units} 袋 + ${output.loose_g}g`
}

export function workOrderOutputIdentity(row = {}) {
  const type = String(row.output_type || '').trim().toLowerCase() === 'material' || (!row.output_type && Number(row.output_material_id || 0) > 0)
    ? 'material'
    : 'product'
  return {
    type,
    id: Number(row.output_id || (type === 'material' ? row.output_material_id : row.output_product_id || row.product_id) || 0),
    name: String(row.output_name || (type === 'material' ? row.output_material_name : row.output_product_name || row.product_name) || '').trim(),
    qty: Number(row.output_qty ?? row.planned_output_qty ?? row.planned_inventory_qty ?? 0),
    unit: String(row.output_unit || row.inventory_unit || '').trim(),
  }
}

export function formatWorkOrderTypedOutput(row = {}) {
  const output = workOrderOutputIdentity(row)
  const typeLabel = output.type === 'material' ? '物料' : '商品'
  const name = output.name || (output.id > 0 ? `#${output.id}` : '-')
  const quantity = output.qty > 0 ? ` · ${output.qty.toLocaleString('zh-CN', { maximumFractionDigits: 3 })} ${output.unit || ''}`.trimEnd() : ''
  return `${typeLabel} · ${name}${quantity}`
}

export function workOrderUpstreamBlockers(row = {}) {
  const rows = row.upstream_blockers || row.upstream_dependencies || row.blocked_by_work_orders || []
  if (Array.isArray(rows) && rows.length) return rows.filter((dependency) => {
    const delivered = Number(dependency.delivered_g || 0) > 0 || Number(dependency.delivered_units || 0) > 0
    const upstreamDone = dependency.completed === true || String(dependency.status || '').toLowerCase() === 'completed'
    return dependency.supply_ready !== true && !upstreamDone && !delivered
  })
  const ids = row.upstream_work_order_ids || []
  return Array.isArray(ids) ? ids.map((id) => ({ work_order_id: Number(id || 0) })) : []
}

export function workOrderHasUpstreamBlocker(row = {}) {
  const dependencies = row.upstream_blockers || row.upstream_dependencies || row.blocked_by_work_orders || []
  if (Array.isArray(dependencies) && dependencies.length) return workOrderUpstreamBlockers(row).length > 0
  return Boolean(row.upstream_blocked || row.has_unfinished_dependencies || workOrderUpstreamBlockers(row).length)
}

function formatDependencyQuantity(grams, units, unit) {
  if (Number(grams || 0) > 0) {
    const value = Number(grams)
    return value >= 1000 ? `${(value / 1000).toLocaleString('zh-CN', { maximumFractionDigits: 3 })}kg` : `${value.toLocaleString('zh-CN')}g`
  }
  return `${Number(units || 0).toLocaleString('zh-CN')} ${unit || '件'}`.trim()
}

export function workOrderUpstreamSupplyText(row = {}) {
  const dependencies = row.upstream_dependencies || row.upstream_blockers || []
  if (!Array.isArray(dependencies)) return ''
  return dependencies.filter((dependency) => {
    const done = dependency.completed === true || String(dependency.status || '').toLowerCase() === 'completed'
    return done || Number(dependency.delivered_g || 0) > 0 || Number(dependency.delivered_units || 0) > 0
  }).map((dependency) => {
    const no = String(dependency.depends_on_work_order_no || '').trim() || `上游工单 #${Number(dependency.depends_on_work_order_id || dependency.work_order_id || 0)}`
    const required = formatDependencyQuantity(dependency.required_g, dependency.required_units, dependency.output_unit)
    const delivered = formatDependencyQuantity(dependency.delivered_g, dependency.delivered_units, dependency.output_unit)
    const shortageG = Math.max(0, Number(dependency.required_g || 0) - Number(dependency.delivered_g || 0))
    const shortageUnits = Math.max(0, Number(dependency.required_units || 0) - Number(dependency.delivered_units || 0))
    const shortage = formatDependencyQuantity(shortageG, shortageUnits, dependency.output_unit)
    return `${no}：已分配 ${delivered} / ${required}${shortageG || shortageUnits ? `，尚缺 ${shortage}` : ''}`
  }).join('；')
}

export function workOrderLinkedReplenishmentSources(row = {}) {
  const dependencies = row.upstream_dependencies || row.upstream_blockers || []
  if (!Array.isArray(dependencies)) return []
  const seen = new Set()
  return dependencies.filter((dependency) => {
    const sourceID = Number(dependency.depends_on_work_order_id || 0)
    const materialID = Number((dependency.output_type === 'product' ? dependency.output_product_id : dependency.output_material_id || dependency.material_id) || 0)
    const isManufactured = ['material', 'product'].includes(dependency.output_type)
    const done = dependency.completed === true || String(dependency.status || '').toLowerCase() === 'completed'
    const shortG = Math.max(0, Number(dependency.required_g || 0) - Number(dependency.delivered_g || 0))
    const shortUnits = Math.max(0, Number(dependency.required_units || 0) - Number(dependency.delivered_units || 0))
    const key = `${sourceID}:${materialID}`
    if (!done || !isManufactured || sourceID <= 0 || materialID <= 0 || (!shortG && !shortUnits) || seen.has(key)) return false
    seen.add(key)
    return true
  }).map((dependency) => ({
    source_work_order_id: Number(dependency.depends_on_work_order_id || 0),
    source_work_order_no: String(dependency.depends_on_work_order_no || '').trim(),
    material_id: Number((dependency.output_type === 'product' ? dependency.output_product_id : dependency.output_material_id || dependency.material_id) || 0),
    material_name: String(dependency.output_name || dependency.material_name || '').trim(),
    unit: String(dependency.output_unit || '').trim(),
    required_g: Number(dependency.required_g || 0),
    required_units: Number(dependency.required_units || 0),
    delivered_g: Number(dependency.delivered_g || 0),
    delivered_units: Number(dependency.delivered_units || 0),
  }))
}

export function workOrderHasLinkedReplenishmentSource(row, sourceID) {
  const id = Number(sourceID || 0)
  if (id <= 0) return false
  return workOrderLinkedReplenishmentSources(row).some((source) => source.source_work_order_id === id)
}

export function workOrderUpstreamBlockerLabel(row = {}) {
  const blocker = workOrderUpstreamBlockers(row)[0]
  if (!blocker) return workOrderHasUpstreamBlocker(row) ? String(row.dependency_blocking_reason || row.upstream_blocking_reason || '等待上游工单') : '无阻塞'
  if (row.dependency_blocking_reason && !blocker.work_order_no && !blocker.output_name) return String(row.dependency_blocking_reason)
  const no = String(blocker.depends_on_work_order_no || blocker.work_order_no || blocker.no || '').trim() || `工单 #${Number(blocker.work_order_id || blocker.id || 0)}`
  const name = String(blocker.output_name || blocker.product_name || blocker.material_name || '').trim()
  return `等待 ${no}${name ? ` · ${name}` : ''}`
}

export function workOrderStartEndpoint(row) {
  const id = Number(row?.id || 0)
  if (id <= 0) return ''
  return `/api/produce/work-orders/${id}/start`
}

export function workOrderCancelEndpoint(row) {
  const id = Number(row?.id || row?.work_order_id || 0)
  if (id <= 0) return ''
  return `/api/produce/work-orders/${id}/cancel`
}

export function workOrderOperationSplitsEndpoint(row) {
  const id = Number(row?.id || 0)
  if (id <= 0) return ''
  return `/api/work-orders/${id}/operation-splits`
}

export function buildWorkOrderOperationSplitPayload(rows = []) {
  for (const row of rows) {
    const error = capacitySplitInputError(row)
    if (error) throw new Error(error)
  }
  const items = (rows || [])
    .map((row) => ({
      operation_seq: Math.max(0, Math.round(Number(row.operation_seq || row.sequence_no || 0))),
      operation_id: Number(row.operation_id || 0),
      operation: String(row.operation || '').trim(),
      workstation_capacity_id: Number(row.workstation_capacity_id || 0),
      ...(row.batch_input ? { planned_batch_count: Number(row.planned_batch_count) } : { planned_qty: Number(row.planned_qty || 0) }),
      ...(row.custom_batch_size_qty != null ? { custom_batch_size_qty: Number(row.custom_batch_size_qty) } : {}),
      note: String(row.note || '').trim(),
    }))
    .filter((row) => row.workstation_capacity_id > 0 && (row.planned_qty > 0 || row.planned_batch_count > 0))
  return { items }
}
