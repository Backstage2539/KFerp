import { createPinia, setActivePinia } from 'pinia'
import { describe, expect, it } from 'vitest'
import { inventoryDispatchLine, inventoryDispatchRemaining, useInventoryShipPrefillStore } from './inventoryShipPrefill'

const bagged = {
  product_id: 14,
  bom_spec_id: 21,
  bom_variant_id: 31,
  spec_g: 250,
  spec_label: '250 g / 袋',
  product_name: '袋装咖啡豆 A',
  inventory_unit: '袋',
  available_qty: 40,
}

describe('客户库存的现货代发', () => {
  it('按登录客户一次带入原商品及规格，禁止串户', () => {
    setActivePinia(createPinia())
    const store = useInventoryShipPrefillStore()
    store.stage(310, bagged)
    expect(store.consume(311)).toBeNull()
    expect(store.consume(310)).toBeNull()
    store.stage(310, bagged)
    expect(store.consume(310)).toEqual(bagged)
    expect(store.consume(310)).toBeNull()
  })

  it('按袋显示寄出后的余量且保持规格身份', () => {
    expect(inventoryDispatchLine(bagged)).toMatchObject({
      product_id: 14, bom_spec_id: 21, bom_variant_id: 31, spec_g: 0, inventory_unit: '袋', qty: 0,
    })
    expect(inventoryDispatchRemaining(40, 6)).toBe(34)
    expect(inventoryDispatchRemaining(5, 6)).toBeNull()
  })
})
