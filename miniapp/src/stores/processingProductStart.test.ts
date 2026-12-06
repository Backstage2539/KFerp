import { createPinia } from 'pinia'
import { describe, expect, it } from 'vitest'
import { useProcessingProductStartStore } from './processingProductStart'

const product = { typeID: 4, versionID: 12, productID: 27, specID: 193 }

describe('production navigation from the customer catalogue', () => {
  it('consumes the selected product once and verifies the customer', () => {
    const start = useProcessingProductStartStore(createPinia())
    start.stage(314, product)
    expect(start.consume(315, product)).toBe(false)
    expect(start.consume(314, product)).toBe(false)
    start.stage(314, product)
    expect(start.consume(314, product)).toBe(true)
    expect(start.consume(314, product)).toBe(false)
  })

  it('rejects different type versions even for the same product and spec', () => {
    const start = useProcessingProductStartStore(createPinia())
    start.stage(314, product)
    expect(start.consume(314, { ...product, versionID: 13 })).toBe(false)
  })
})
