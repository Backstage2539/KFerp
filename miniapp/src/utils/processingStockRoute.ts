import type { ProcessingPrefillDraftLine } from './customerInventory'

export type ProcessingStockAction = 'roast' | 'pack' | 'drip'
export type ProcessingStockSource = {
  inventory_type: 'green_bean' | 'raw_material' | 'semi_finished' | 'finished_product' | 'expected_roasted'
  supplier_request_item_id?: number
  item_id: number
  product_id?: number
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g?: number
}

export type ProcessingStockRoute = {
  action: ProcessingStockAction | 'repeat'
  product_id: number
  bom_spec_id: number
  bom_variant_id: number
  product_name: string
  spec_name: string
  inventory_unit: string
}

export type ProcessingStockPrefill = {
  source: ProcessingStockSource
  action: ProcessingStockAction
  name: string
  routes: ProcessingStockRoute[]
}

export const processingStockLabels: Record<ProcessingStockAction, string> = {
  roast: '申请烘焙',
  pack: '分装成袋',
  drip: '做成挂耳',
}

export function selectedProcessingStockRoutes(prefill: ProcessingStockPrefill): ProcessingStockRoute[] {
  return prefill.routes.filter(route => route.action === prefill.action && route.product_id > 0 && route.bom_spec_id > 0 && route.bom_variant_id > 0)
}

export function buildStockProcessingLine(route: ProcessingStockRoute): ProcessingPrefillDraftLine {
  return {
    product_id: route.product_id,
    bom_spec_id: route.bom_spec_id,
    bom_variant_id: route.bom_variant_id,
    spec_g: 0,
    product_name: route.product_name,
    spec_label: route.spec_name,
    inventory_unit: route.inventory_unit,
    qty: 0,
  }
}
