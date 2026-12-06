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
