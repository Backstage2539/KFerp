import type { ProcessingStockPrefill, ProcessingStockSource } from './processingStockRoute'
import { validProcessingQuantity } from './customerFulfillment'

export type WorkOrderSource = ProcessingStockSource & { name: string; available_qty_g: number; kind?: string; source_request_no?:string }
export type WorkOrderBomComponent = {
  material_id: number
  name: string
  owner_type: 'customer' | 'factory'
  unit: string
  quantity_per_unit: number
  ratio_pct?: number
}

export type WorkOrderType = {
  id: number
  version_id: number
  name: string
  input_kind: string
  output_kind: 'bulk_roasted' | 'drip' | 'bagged'
  output_unit: string
  output_grams: number
  yield_rate: number
  sources: WorkOrderSource[]
  product_id?: number
  bom_spec_id?: number
  bom_variant_id?: number
  product_name?: string
  spec_name?: string
  bom_components?: WorkOrderBomComponent[]
}

export type WorkOrderProduct = WorkOrderType & { product_id: number; bom_spec_id: number }
export type WorkOrderProductPrefill = { typeID: number; productID: number; specID: number }

export function isWorkOrderProduct(type: WorkOrderType): type is WorkOrderProduct {
  return Number(type.product_id) > 0 && Number(type.bom_spec_id) > 0
}

function positiveID(value: unknown): number {
  const id = Number(value)
  return Number.isSafeInteger(id) && id > 0 ? id : 0
}

export function parseWorkOrderProductPrefill(query: Record<string, unknown> = {}): WorkOrderProductPrefill | null {
  const typeID = positiveID(query.work_order_type_id)
  const productID = positiveID(query.product_id)
  const specID = positiveID(query.bom_spec_id)
  return typeID && productID && specID ? {typeID, productID, specID} : null
}

export function workOrderProductPath(product: WorkOrderProduct): string {
  return '/pages/processing-request-create/processing-request-create?work_order_type_id=' + product.id +
    '&product_id=' + product.product_id + '&bom_spec_id=' + product.bom_spec_id
}

export function makeCatalogWorkOrderPayload(product: WorkOrderProduct, qty: number, key: string) {
  return { work_order_type_id: product.id, type_version_id: product.version_id, product_id: product.product_id,
    bom_spec_id: product.bom_spec_id, qty, idempotency_key: key }
}

export function sameWorkOrderProduct(product: WorkOrderProduct, prefill: WorkOrderProductPrefill): boolean {
  return product.id === prefill.typeID && product.product_id === prefill.productID && product.bom_spec_id === prefill.specID
}

export function supplyOwnerLabel(owner?: string): string {
  if (owner === 'customer') return '客户提供'
  if (owner === 'factory') return '工厂提供'
  return ''
}

export function canBuildWorkOrder(type: WorkOrderType | null, source: WorkOrderSource | undefined, qty: number): boolean {
  return !!type && (isWorkOrderProduct(type) || !!source) && validProcessingQuantity(qty, type.output_unit)
}
export function sameWorkOrderSource(a: ProcessingStockSource, b: ProcessingStockSource) {
  return Number(a.supplier_request_item_id || 0) === Number(b.supplier_request_item_id || 0) && a.inventory_type === b.inventory_type && a.item_id === b.item_id &&
    Number(a.product_id || 0) === Number(b.product_id || 0) &&
    Number(a.bom_spec_id || 0) === Number(b.bom_spec_id || 0) &&
    Number(a.bom_variant_id || 0) === Number(b.bom_variant_id || 0) &&
    (Number(a.bom_spec_id || 0) > 0 || Number(a.spec_g || 0) === Number(b.spec_g || 0))
}
const stockAction = { bulk_roasted: 'roast', drip: 'drip', bagged: 'pack' } as const
export function choicesForStock(types: WorkOrderType[], stock?: ProcessingStockPrefill | null) {
  if (!stock) return types
  return types.filter(type => stockAction[type.output_kind] === stock.action && type.sources?.some(source => sameWorkOrderSource(source, stock.source)))
}
export function makeWorkOrderPayload(type: WorkOrderType, source: WorkOrderSource, qty: number, key: string) {
  const { inventory_type, item_id, product_id, bom_spec_id, bom_variant_id, spec_g, supplier_request_item_id } = source
  return { work_order_type_id: type.id, type_version_id: type.version_id, qty, idempotency_key: key,
    stock_source: {inventory_type, item_id, product_id, bom_spec_id, bom_variant_id, ...(supplier_request_item_id ? {supplier_request_item_id} : {}), ...(spec_g === undefined ? {} : {spec_g})} }
}
