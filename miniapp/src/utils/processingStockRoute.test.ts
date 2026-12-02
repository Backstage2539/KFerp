import { describe, expect, it } from 'vitest'
import { buildStockProcessingLine, selectedProcessingStockRoutes } from './processingStockRoute'
import type { ProcessingStockPrefill, ProcessingStockRoute } from './processingStockRoute'

const source = { inventory_type: 'finished_product' as const, item_id: 1, product_id: 1, bom_spec_id: 3, bom_variant_id: 5 }
const pack: ProcessingStockRoute = { action: 'pack', product_id: 2, bom_spec_id: 4, bom_variant_id: 6, inventory_unit: '袋', product_name: '袋装咖啡豆 A', spec_name: '250 g' }
const drip: ProcessingStockRoute = { ...pack, action: 'drip', product_id: 11, bom_spec_id: 14, bom_variant_id: 16 }
const prefill: ProcessingStockPrefill = { source, action: 'pack', name: '散装熟豆 A', routes: [pack, drip] }

describe('processing stock route', () => {
  it('only offers compatible output specifications for the selected stock action', () => {
    expect(selectedProcessingStockRoutes(prefill)).toEqual([pack])
    expect(selectedProcessingStockRoutes({ ...prefill, action: 'drip' })).toEqual([drip])
  })

  it('keeps target and source identities distinct and leaves quantity empty', () => {
    expect(buildStockProcessingLine(pack)).toMatchObject({ product_id: 2, bom_spec_id: 4, bom_variant_id: 6, qty: 0, spec_g: 0, spec_label: '250 g' })
  })
})
