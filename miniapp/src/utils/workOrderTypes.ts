import { validProcessingQuantity } from './customerFulfillment'

export type WorkOrderBomComponent = {
  is_semi_finished?: boolean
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
  dynamic_processing?: boolean
  roast_required?: boolean
  roast_downstream?: boolean
  input_kind: string
  output_kind: 'private_product' | 'bulk_roasted' | 'drip' | 'bagged'
  output_unit: string
  output_grams: number
  yield_rate: number
  product_id?: number
  bom_spec_id?: number
  bom_variant_id?: number
  product_name?: string
  spec_name?: string
  bom_components?: WorkOrderBomComponent[]
}

export type WorkOrderProduct = WorkOrderType & { product_id: number; bom_spec_id: number }
export type WorkOrderProductPrefill = { typeID: number; versionID: number; productID: number; specID: number }

export function groupWorkOrderProducts(products: WorkOrderProduct[]): WorkOrderProduct[][] {
  const groups = new Map<number, WorkOrderProduct[]>()
  for (const product of products) {
    const group = groups.get(product.product_id) || []
    group.push(product)
    groups.set(product.product_id, group)
  }
  return [...groups.values()]
}

export function isWorkOrderProduct(type: WorkOrderType): type is WorkOrderProduct {
  return positiveID(type.product_id) > 0 && positiveID(type.bom_spec_id) > 0 && positiveID(type.version_id) > 0
}

function positiveID(value: unknown): number {
  const id = Number(value)
  return Number.isSafeInteger(id) && id > 0 ? id : 0
}

export function parseWorkOrderProductPrefill(query: Record<string, unknown> = {}): WorkOrderProductPrefill | null {
  const typeID = positiveID(query.work_order_type_id)
  const versionID = positiveID(query.type_version_id)
  const productID = positiveID(query.product_id)
  const specID = positiveID(query.bom_spec_id)
  return typeID && versionID && productID && specID ? {typeID, versionID, productID, specID} : null
}

export function workOrderProductPath(product: WorkOrderProduct): string {
  return '/pages/processing-request-create/processing-request-create?work_order_type_id=' + product.id +
    '&type_version_id=' + product.version_id + '&product_id=' + product.product_id + '&bom_spec_id=' + product.bom_spec_id
}

export function makeCatalogWorkOrderPayload(product: WorkOrderProduct, qty: number, key: string, revision?: string) {
  return { work_order_type_id: product.id, type_version_id: product.version_id, product_id: product.product_id,
    bom_spec_id: product.bom_spec_id, qty, idempotency_key: key,
    ...(product.dynamic_processing ? {dynamic_processing:true, ...(revision ? {plan_revision:revision} : {})} : {}),
  }
}

export function sameWorkOrderProduct(product: WorkOrderProduct, prefill: WorkOrderProductPrefill): boolean {
  return product.id === prefill.typeID && product.version_id === prefill.versionID && product.product_id === prefill.productID && product.bom_spec_id === prefill.specID
}

export function supplyOwnerLabel(owner?: string): string {
  if (owner === 'customer') return '客户提供'
  if (owner === 'factory') return '工厂提供'
  return ''
}

export function canBuildWorkOrder(product: WorkOrderProduct, qty: number): boolean {
  return isWorkOrderProduct(product) && (product.dynamic_processing || (!product.roast_required && !product.roast_downstream)) && validProcessingQuantity(qty, product.output_unit)
}
