import { describe, it, expect } from 'vitest'
import { beanCards, customerMainTabs } from './beanCenter'
import { safeLoginReturn } from './loginReturn'
describe('bean centre visitor flow',()=>{
 it('filters directory without changing its order',()=>{
 const cards=[{key:'b',name:'挂耳',version:'v2'},{key:'a',name:'咖啡豆',version:'v1'}]
 expect(beanCards(cards,' 咖啡 ')).toEqual([cards[1]])
 expect(beanCards(cards,'').map(c=>c.key)).toEqual(['b','a'])
 })
 it('visitors only have home beans and mine; customers retain business navigation',()=>{
 expect(customerMainTabs(false).map(t=>t.key)).toEqual(['home','beans','mine'])
 expect(customerMainTabs(true, [{code:'settlement',enabled:true}]).map(t=>t.key)).toEqual(['home','beans','orders','billing','mine'])
 expect(customerMainTabs(true).find(t=>t.key==='orders')?.url).toContain('source=official')
 })
 it('requires settlement permission for fees and suppresses every customer tab for employee sessions',()=>{
 expect(customerMainTabs(true).map(t=>t.key)).toEqual(['home','beans','orders','mine'])
 expect(customerMainTabs(true,[{code:'settlement',enabled:false}]).some(t=>t.key==='billing')).toBe(false)
 expect(customerMainTabs(true,[{code:'settlement',enabled:true}],'employee')).toEqual([])
 })
 it('allows catalogue return and rejects injected destinations',()=>{
 expect(safeLoginReturn('/pages/bean-list-center/bean-list-center')).toBe('/pages/bean-list-center/bean-list-center')
 expect(safeLoginReturn('/pages/bean-list-center/bean-list-center?url=https://evil.example')).toBe('')
 })
})

describe('processing customer price tab', () => {
  const processing = { code: 'processing', enabled: true }
  const stock = [
    processing, { code: 'direct_ship', enabled: true },
    { code: 'product_order', enabled: true, config: { required_by_fulfillment: true } },
    { code: 'settlement', enabled: true },
  ]

  it('does not advertise prices for processing or an automatically enabled stock purchase', () => {
    expect(customerMainTabs(true, [processing]).map(t => t.key)).toEqual(['home', 'orders', 'mine'])
    expect(customerMainTabs(true, stock, 'customer').map(t => t.key)).toEqual(['home', 'orders', 'billing', 'mine'])
    expect(customerMainTabs(true, stock, 'preview', false).map(t => t.key)).toEqual(['home', 'orders', 'billing', 'mine'])
  })

  it('keeps mixed customers with a binding and leaves other accounts unchanged', () => {
    expect(customerMainTabs(true, stock, 'customer', true).map(t => t.key)).toEqual(['home', 'beans', 'orders', 'billing', 'mine'])
    expect(customerMainTabs(true, [{...processing, enabled: false}], 'customer', false).map(t => t.key)).toEqual(['home', 'beans', 'orders', 'mine'])
    expect(customerMainTabs(false, stock, '', false).map(t => t.key)).toEqual(['home', 'beans', 'mine'])
    expect(customerMainTabs(true, stock, 'employee', true)).toEqual([])
  })
})
