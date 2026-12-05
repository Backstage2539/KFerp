import type { ProcessingStockPrefill, ProcessingStockSource } from './processingStockRoute'

export type WorkOrderSource = ProcessingStockSource & { name: string; available_qty_g: number; kind?: string; source_request_no?:string }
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
