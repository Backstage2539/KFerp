import { describe, expect, it } from 'vitest'
import { visibleHomeEntries } from './capabilities'

describe('visibleHomeEntries', () => {
  it('separates the two enabled dropship entries and includes their explicit mode', () => {
    const modes = { customer_id: 9, revision: 1, modes: [{ mode: 'stock' as const, enabled: true }, { mode: 'on_demand' as const, enabled: true }] }
    const result = visibleHomeEntries([{ code: 'direct_ship', enabled: true }], modes as never)
    expect(result.map(row => row.label)).toEqual(['一件代发', '无库存代发'])
    expect(result.map(row => row.url)).toEqual(['/pages/service/service?key=directShip&fulfillment_mode=stock', '/pages/service/service?key=directShip&fulfillment_mode=on_demand'])
    expect(visibleHomeEntries([{ code: 'direct_ship', enabled: true }], { ...modes, modes: [modes.modes[1]] } as never).map(row => row.label)).toEqual(['无库存代发'])
  })
  it('keeps the work-order archive visible after processing is disabled', () => {
    expect(visibleHomeEntries([{code:'processing',enabled:false}],undefined,true).map(x=>x.key)).toEqual(['processing'])
  })
  it('shows no entries without customer capabilities', () => {
    expect(visibleHomeEntries()).toEqual([])
  })
  it('keeps inventory available for processing-only customers as permitted by the inventory API', () => {
    expect(visibleHomeEntries([{ code: 'processing', enabled: true }]).filter(entry => entry.key === 'inventory')).toHaveLength(1)
    expect(visibleHomeEntries([{ code: 'processing', enabled: false }]).some(entry => entry.key === 'inventory')).toBe(false)
  })

  it('shows only entries enabled by customer capabilities', () => {
    const entries = visibleHomeEntries([
      { code: 'direct_ship', enabled: true },
      { code: 'mall', enabled: true },
      { code: 'processing', enabled: false },
      { code: 'settlement', enabled: true },
    ])
    expect(entries.map((entry) => entry.key)).toEqual(['mall', 'directShip'])
  })

  it('renames the processing capability entrance to production work order', () => {
    const entries = visibleHomeEntries([{ code: 'processing', enabled: true }])

    expect(entries).toContainEqual({
      key: 'processing',
      label: '工单记录',
      capability: 'processing',
      url: '/pages/service/service?key=processing',
    })
  })

  it('uses the dedicated mall page for customer shopping', () => {
    const entries = visibleHomeEntries([{ code: 'mall', enabled: true }])
    expect(entries).toContainEqual({
      key: 'mall',
      label: '商城下单',
      capability: 'mall',
      url: '/pages/mall/mall',
    })
  })

  it('does not expose bean-list as a home shortcut because my products live in profile', () => {
    const entries = visibleHomeEntries([
      { code: 'bean_list', enabled: true },
      { code: 'direct_ship', enabled: true },
    ])

    expect(entries.map((entry) => entry.url)).toEqual([
      '/pages/service/service?key=directShip',
    ])
  })

  it('keeps order history out of the home grid because orders use a bottom entry', () => {
    for (const code of ['product_order', 'direct_ship', 'shipping_query', 'mall']) {
      const entries = visibleHomeEntries([{ code, enabled: true }])
      const orders = entries.find((entry) => entry.key === 'orders')
      expect(orders).toBeUndefined()
    }
  })

  it('does not expose logistics as a standalone home entry', () => {
    const entries = visibleHomeEntries([{ code: 'shipping_query', enabled: true }])

    expect(entries.map((entry) => entry.key)).toEqual([])
  })

  it('ignores unknown capability codes', () => {
    const entries = visibleHomeEntries([{ code: 'unknown', enabled: true }])
    expect(entries).toEqual([])
  })
})

it('hides product ordering only for customers with enabled dropship modes', () => {
 const capabilities = [{ code:'product_order', enabled:true },{code:'direct_ship',enabled:true}]
 const stock = {customer_id:9,revision:1,modes:[{mode:'stock',enabled:true}]} as never
 expect(visibleHomeEntries(capabilities,stock).some(e=>e.key==='productOrder')).toBe(false)
 expect(visibleHomeEntries(capabilities,{customer_id:9,modes:[]} as never).some(e=>e.key==='productOrder')).toBe(true)
 expect(visibleHomeEntries([{code:'product_order',enabled:true}],stock).some(e=>e.key==='productOrder')).toBe(true)
})
