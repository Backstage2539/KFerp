import type { EmployeeOrderProductFamily } from '../api/customerPortal'
import { customerUnit } from './customerInventory'
import type { Capability } from './capabilities'
import {
  filterEmployeeOrderProductFamilies,
  type EmployeeOrderProductCategory,
} from './employeeOrder'

export type ProcessingTargetLine = {
  operation_step_ids?: number[]
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  inventory_unit?: string
  spec_g: number
  qty: number
}

export function directShipAllocationSourceLabel(allocation: { processing_request_id?: number }): string {
  return Number(allocation.processing_request_id || 0) > 0 ? `生产申请 #${allocation.processing_request_id}` : '购货留厂待入库'
}

export type ProductionPreviewMaterial = {
  material_id: number
  required_g?: number
  required_units?: number
  available_g?: number
  available_units?: number
  shortage_g?: number
  shortage_units?: number
}

export type ProductionPreviewLike = {
  complete?: boolean
  canSubmit?: boolean
  materials?: ProductionPreviewMaterial[]
}

export function scopedFulfillmentProductFamilies(
  families: EmployeeOrderProductFamily[] = [],
  customerID = 0,
  query = '',
  category: EmployeeOrderProductCategory = 'all',
): EmployeeOrderProductFamily[] {
  return filterEmployeeOrderProductFamilies(families, customerID, query, category)
}

export function mergeProcessingTargetLines(lines: ProcessingTargetLine[] = []): ProcessingTargetLine[] {
  const merged = new Map<string, ProcessingTargetLine>()
  for (const line of lines) {
    const productID = Number(line.product_id || 0)
    const bomSpecID = Number(line.bom_spec_id || 0)
    const bomVariantID = Number(line.bom_variant_id || 0)
    const specG = Number(line.spec_g || 0)
    const qty = Number(line.qty || 0)
    if (productID <= 0 || qty <= 0) continue
    const canonical = bomSpecID > 0 || bomVariantID > 0
    if (canonical && (bomSpecID <= 0 || bomVariantID <= 0)) continue
    const steps = Array.from(new Set(line.operation_step_ids || []))
    const selected = steps.length ? {operation_step_ids:steps} : {}
    const identity = canonical ? `${productID}:bom_spec:${bomSpecID}:${bomVariantID}` : `${productID}:legacy:${specG}`
    const key = `${identity}:${[...steps].sort((a,b)=>a-b).join(',')}`
    const current = merged.get(key)
    if (current) current.qty += qty
    else if (canonical) {
      merged.set(key, {
        ...selected,
        product_id: productID,
        bom_spec_id: bomSpecID,
        bom_variant_id: bomVariantID,
        inventory_unit: String(line.inventory_unit || '').trim() || undefined,
        spec_g: 0,
        qty,
      })
    } else merged.set(key, { ...selected, product_id: productID, spec_g: specG, qty })
  }
  return Array.from(merged.values())
}

const processingWeightFactors: Record<string,number> = {
  kg:1000, kilogram:1000, kilograms:1000, 公斤:1000, 千克:1000,
  g:1, gram:1, grams:1, 克:1, lb:453.59237, lbs:453.59237, pound:453.59237, pounds:453.59237, 磅:453.59237,
  oz:28.349523125, ounce:28.349523125, ounces:28.349523125, 盎司:28.349523125,
}
export function processingQuantityStep(unit?: string) {
  return processingWeightFactors[String(unit || '').trim().toLowerCase()] > 1 ? 0.001 : 1
}
export function validProcessingQuantity(quantity: number, unit?: string) {
  const steps = Number(quantity) * (processingQuantityStep(unit) === 1 ? 1 : 1000)
  return steps >= 1 && Number.isSafeInteger(Math.round(steps)) && Math.abs(steps - Math.round(steps)) < 1e-8
}

export function processingMaterialAmount(item: import('../api/customerPortal').ProcessingMaterialPreview, key: 'required' | 'available' | 'reserved' | 'shortage' | 'factory_inventory' | 'factory_wip' | 'customer_inventory' | 'customer_wip' | 'virtual_available'): string {
  const factor=processingWeightFactors[String(item.unit || '').trim().toLowerCase()]
  const grams=item.required_g>0 || (!item.required_units && !!factor)
  const value=grams ? (item[`${key}_g`] || 0)/(factor || 1) : item[`${key}_units`] || 0
  return Number(value.toFixed(6))+' '+(grams && !factor ? 'g' : customerUnit(item.unit))
}

export function processingPreviewValidationError(
  lines: ProcessingTargetLine[] = [],
  expectedCompletionDate = '',
  { requireCompletionDate = true }: { requireCompletionDate?: boolean } = {},
): string {
  const invalid=lines.find(line=>line.product_id && Number(line.qty)>0 && !validProcessingQuantity(Number(line.qty),line.inventory_unit))
  if(invalid) return processingQuantityStep(invalid.inventory_unit)===1 ? '该规格须填写整数数量' : '重量最多可填三位小数'
  const items = mergeProcessingTargetLines(lines)
  if (!items.length) return '请选择至少一个目标商品规格'
  if (requireCompletionDate && !String(expectedCompletionDate || '').trim()) return '请填写期望完成日期'
  return ''
}

export function processingPreviewErrorMessage(cause: unknown, requireCompletionDate = true): string {
  const message = cause instanceof Error ? cause.message.trim() : ''
  if (!message || message === 'invalid request') {
    return requireCompletionDate ? 'BOM 试算请求无效，请检查商品、数量和期望完成日期' : '无法核对加工数量，请检查规格和数量'
  }
  return message
}

export function productionSubmissionBlockReason(preview?: ProductionPreviewLike | null): string {
  if (!preview) return '请先完成 BOM 试算'
  if (preview.complete === false) return '当前目标商品没有可用 BOM 配置'
  const hasShortage = (preview.materials || []).some((item) => (
    Number(item.shortage_g || 0) > 0
    || Number(item.shortage_units || 0) > 0
    || Number(item.required_g || 0) > Number(item.available_g || 0)
    || Number(item.required_units || 0) > Number(item.available_units || 0)
  ))
  if (hasShortage) return '物料库存不足，无法提交生产工单'
  return preview.canSubmit === false ? '当前生产配置无法提交' : ''
}

const productionStatusLabels: Record<string, string> = {
  awaiting_materials: '待补料',
  pending: '待处理',
  ready: '待开工',
  stopped: '已终止',
  submitted: '已提交',
  in_progress: '生产中',
  awaiting_schedule: '待接单',
  planned: '待接单',
  released: '已接单',
  running: '开始生产',
  paused: '开始生产（暂停）',
  partially_completed: '开始生产（部分入库）',
  completed: '生产完成',
  cancelled: '已取消',
  canceled: '已取消',
}

const directShipStatusLabels: Record<string, string> = {
  pending: '待处理',
  reserved: '待发货',
  partially_shipped: '部分发货',
  shipped: '已发货',
  delivered: '已签收',
  cancelled: '已取消',
  canceled: '已取消',
}

export function productionStatusLabel(status?: string, typeName?: string): string {
  const value = String(status || '').trim()
  if (typeName) {
    const workOrderStatuses: Record<string,string> = {submitted:'待排产',awaiting_schedule:'待排产',planned:'已排产',released:'待开工',running:'生产中',paused:'生产暂停',partially_completed:'部分入库',completed:'已完工'}
    if (workOrderStatuses[value]) return workOrderStatuses[value]
  }
  return productionStatusLabels[value] || value || '待接单'
}

export function directShipStatusLabel(status?: string): string {
  const value = String(status || '').trim()
  return directShipStatusLabels[value] || value || '待处理'
}

type ProcessingProgressItem = {
  status?: string
  supply_reserved_qty?: number
  qty?: number
  actual_inbound_qty?: number
  output_reserved_qty?: number
  output_converted_qty?: number
  output_released_qty?: number
}

export function processingRequestProgress(request: { items?: ProcessingProgressItem[] } = {}) {
  const items = Array.isArray(request.items) ? request.items : []
  return items.reduce((result, item) => {
    const requested = Math.max(0, Number(item.qty || 0))
    const inbound = Math.min(requested, Math.max(0, Number(item.actual_inbound_qty || 0)))
    const reserved = Math.max(0, Number(item.output_reserved_qty || 0))
    const converted = Math.max(0, Number(item.output_converted_qty || 0))
    const released = Math.max(0, Number(item.output_released_qty || 0))
    result.requestedQty += requested
    result.inboundQty += inbound
    result.activeReservedQty += Math.max(0, reserved - converted - released)
    if (!['completed','cancelled','stopped'].includes(item.status || '')) result.remainingReservableQty += Math.max(0, requested - inbound - Math.max(0, reserved - converted - released) - Number(item.supply_reserved_qty || 0))
    return result
  }, { requestedQty: 0, inboundQty: 0, activeReservedQty: 0, remainingReservableQty: 0 })
}

type ProcessingTimelineInput = {
  work_order_type_name?: string
  status?: string
  created_at?: string
  accepted_at?: string
  started_at?: string
  completed_at?: string
}

export function processingRequestTimeline(request: ProcessingTimelineInput = {}) {
  const statusRank: Record<string, number> = {
    awaiting_schedule: 0,
    planned: 0,
    released: 1,
    paused: 2,
    running: 2,
    partially_completed: 2,
    completed: 3,
  }
  const currentRank = statusRank[String(request.status || '')] ?? 0
  const steps = [
    { key: 'submitted', label: '待接单', time: request.created_at },
    { key: 'accepted', label: '已接单', time: request.accepted_at },
    { key: 'running', label: '开始生产', time: request.started_at },
    { key: 'completed', label: '生产完成', time: request.completed_at },
  ]
  if(request.work_order_type_name){
    steps[0].label='已提交'
    steps[1].label='已接单排产'
  }
  return steps.map((step, index) => ({
    ...step,
    time: String(step.time || '').trim() || '暂无记录',
    state: index < currentRank ? 'done' : index === currentRank ? 'current' : 'pending',
  }))
}

type DirectShipAvailabilityInput = {
  qty?: number
  stock_available_qty?: number
  production_available_qty?: number
  production_allocations?: Array<{ qty?: number; processing_request_id?: number }>
}

export function directShipAvailabilityBreakdown(input: DirectShipAvailabilityInput = {}) {
  const requested = Math.max(0, Number(input.qty || 0))
  const stockAvailable = Math.max(0, Number(input.stock_available_qty || 0))
  const productionAvailable = Math.max(0, Number(input.production_available_qty || 0))
  const stockQty = Math.min(requested, stockAvailable)
  const allocationQty = (input.production_allocations || []).reduce((sum, item) => sum + Math.max(0, Number(item.qty || 0)), 0)
  const productionQty = Math.min(Math.max(0, requested - stockQty), allocationQty || productionAvailable)
  return {
    stockQty,
    productionQty,
    orderableQty: stockAvailable + productionAvailable,
    remainingProductionQty: Math.max(0, productionAvailable - productionQty),
  }
}

type DirectShipIdentity = {
  product_id?: number
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g?: number
}

type DirectShipSupplyLine = DirectShipIdentity & {
  qty?: number
  product_name?: string
}

type DirectShipSupplySpec = DirectShipIdentity & {
  stock_available_qty?: number
  production_available_qty?: number
}

type DirectShipSupplyPreview = {
  shortages?: Array<DirectShipSupplyLine & DirectShipSupplySpec & { available_qty?: number; blocking?: boolean; blocking_reason?: string }>
  warehouses?: Array<{ warehouse?: string; items?: Array<DirectShipSupplyLine> }>
  production_allocations?: Array<DirectShipIdentity & { processing_request_id?: number; processing_request_item_id?: number; qty?: number }>
}

function sameDirectShipIdentity(left: DirectShipIdentity = {}, right: DirectShipIdentity = {}): boolean {
  if (Number(left.product_id || 0) !== Number(right.product_id || 0)) return false
  const leftCanonical = Number(left.bom_spec_id || 0) > 0 || Number(left.bom_variant_id || 0) > 0
  const rightCanonical = Number(right.bom_spec_id || 0) > 0 || Number(right.bom_variant_id || 0) > 0
  if (leftCanonical || rightCanonical) {
    return leftCanonical && rightCanonical
      && Number(left.bom_spec_id || 0) === Number(right.bom_spec_id || 0)
      && Number(left.bom_variant_id || 0) === Number(right.bom_variant_id || 0)
  }
  return Number(left.spec_g || 0) === Number(right.spec_g || 0)
}

export function directShipPreviewSupplyRows(input: {
  lines?: DirectShipSupplyLine[]
  specs?: DirectShipSupplySpec[]
  preview?: DirectShipSupplyPreview | null
} = {}) {
  const preview = input.preview || {}
  return (input.lines || []).filter((line) => Number(line.product_id || 0) > 0).map((line) => {
    const shortage = (preview.shortages || []).find((item) => sameDirectShipIdentity(item, line))
    const spec = (input.specs || []).find((item) => sameDirectShipIdentity(item, line))
    const allocations = (preview.production_allocations || []).filter((item) => sameDirectShipIdentity(item, line))
    const allocatedStockQty = (preview.warehouses || []).flatMap((warehouse) => warehouse.items || [])
      .filter((item) => sameDirectShipIdentity(item, line))
      .reduce((sum, item) => sum + Math.max(0, Number(item.qty || 0)), 0)
    const stockAvailableQty = Number(shortage?.stock_available_qty ?? spec?.stock_available_qty ?? allocatedStockQty)
    const productionAvailableQty = Number(shortage?.production_available_qty ?? spec?.production_available_qty
      ?? allocations.reduce((sum, item) => sum + Math.max(0, Number(item.qty || 0)), 0))
    return {
      ...line,
      ...(shortage || {}),
      stock_available_qty: stockAvailableQty,
      production_available_qty: productionAvailableQty,
      allocations,
      ...directShipAvailabilityBreakdown({
        qty: line.qty,
        stock_available_qty: stockAvailableQty,
        production_available_qty: productionAvailableQty,
        production_allocations: allocations,
      }),
    }
  })
}

export function canShowFactoryProductLinks(capabilities: Capability[] = []): boolean {
  const enabled = new Set(capabilities.filter((item) => item.enabled).map((item) => item.code))
  return enabled.has('product_order') && enabled.has('bean_list')
}

export function showDirectShipSupplyPreview(input: { fulfillmentMode?: string; isProductOrder?: boolean; retainedPurchase?: boolean } = {}): boolean {
  return !input.retainedPurchase && (Boolean(input.isProductOrder) || (input.fulfillmentMode !== 'stock' && input.fulfillmentMode !== 'on_demand'))
}
