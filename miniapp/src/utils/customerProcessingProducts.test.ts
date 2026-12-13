import { describe, expect, it } from 'vitest'
import { canBuildWorkOrder, groupWorkOrderProducts, makeCatalogWorkOrderPayload, parseWorkOrderProductPrefill, isWorkOrderProduct, workOrderProductPath } from './workOrderTypes'
import { visibleHomeEntries } from './capabilities'

const product = { id: 4, version_id: 12, name: '拼配袋装豆', input_kind: '', output_kind: 'bagged' as const, output_unit: '件', output_grams: 500, yield_rate: 1, sources: [], product_id: 27, product_name: 'A 产品', bom_spec_id: 193, bom_variant_id: 643, spec_name: '500 g' }

describe('customer processing products', () => {
  it('groups specifications by product identity, even when names match', () => {
    const otherSpec = { ...product, id: 5, bom_spec_id: 194, spec_name: '250 g' }
    const otherProduct = { ...product, id: 6, product_id: 28 }
    expect(groupWorkOrderProducts([product, otherSpec, otherProduct])).toEqual([[product, otherSpec], [otherProduct]])
  })
  it('keeps production and resale entries separate and gated by processing', () => {
    const entries = visibleHomeEntries([{ code: 'processing', enabled: true }])
    expect(entries.find(entry => entry.key === 'processingProducts')).toMatchObject({
      label: '代加工工单', url: '/pages/customer-processing-products/customer-processing-products',
    })
    expect(visibleHomeEntries([{ code: 'processing', enabled: false }], undefined, true).map(entry => entry.key)).toEqual(['processing'])
  })

  it('preserves the product and specification from list through production preview and submission', () => {
    expect(isWorkOrderProduct(product)).toBe(true)
    expect(isWorkOrderProduct({ ...product, product_id: 0 })).toBe(false)
    const path = workOrderProductPath(product)
    const query = Object.fromEntries(new URL('https://example.test' + path).searchParams)
    expect(parseWorkOrderProductPrefill(query)).toEqual({ typeID: 4, versionID: 12, productID: 27, specID: 193 })
    expect(parseWorkOrderProductPrefill({ work_order_type_id: '4', product_id: '27', bom_spec_id: '0' })).toBeNull()
    expect(canBuildWorkOrder(product, 50)).toBe(true)
    expect(canBuildWorkOrder(product, 50.5)).toBe(false)
    expect(makeCatalogWorkOrderPayload(product, 50, 'same-key')).toEqual({
      work_order_type_id: 4, type_version_id: 12, product_id: 27, bom_spec_id: 193, qty: 50, idempotency_key: 'same-key',
    })
  })
})
