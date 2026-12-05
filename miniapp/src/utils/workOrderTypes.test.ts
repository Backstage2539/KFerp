import { describe, expect, it } from 'vitest'
import { choicesForStock, makeWorkOrderPayload, sameWorkOrderSource, type WorkOrderType } from './workOrderTypes'
import { customerDestinations } from './customerNavigation'

const source = {inventory_type: 'finished_product' as const, item_id: 8, product_id: 8, bom_spec_id: 21, bom_variant_id: 13, name: '熟豆 A', available_qty_g: 2000}
const type = {id: 7, version_id: 23, name: '咖啡豆分装', input_kind: 'roasted', output_kind: 'bagged' as const, output_unit: '袋', output_grams: 250, yield_rate: 1, sources: [source]}
describe('客户从工单类型或已选库存创建工单', () => {
  it('offers only the published action and exact input stock specification', () => {
    const stock = {source, action: 'pack' as const, name: source.name, routes: []}
    expect(choicesForStock([type, {...type, output_kind: 'drip'}], stock)).toEqual([type])
    expect(choicesForStock([type], {...stock, source: {...source, bom_variant_id: 16}})).toEqual([])
    expect(customerDestinations.processing.label).toBe('工单')
  })
  it('submits the type version, owned input and quantity, omitting catalog outputs and stock display metadata', () => {
    expect(makeWorkOrderPayload(type, source, 8, 'retry')).toEqual({
      work_order_type_id: 7, type_version_id: 23, qty: 8, idempotency_key: 'retry',
      stock_source: {inventory_type: 'finished_product',item_id:8,product_id:8,bom_spec_id:21,bom_variant_id:13}
    })
  })
})

it('keeps the upstream work order on expected beans even when two lots have the same specification', () => {
  const type = {id:22,version_id:23} as WorkOrderType
  const a = {inventory_type:'expected_roasted' as const,item_id:4,product_id:4,bom_spec_id:8,bom_variant_id:11,supplier_request_item_id:14,name:'预计熟豆',available_qty_g:2000}
  const b = {...a,supplier_request_item_id:15}
  expect(sameWorkOrderSource(a,b)).toBe(false)
  expect(makeWorkOrderPayload(type,a,25,'a').stock_source.supplier_request_item_id).toBe(14)
})
