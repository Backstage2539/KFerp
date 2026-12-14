import test from 'node:test'
import assert from 'node:assert/strict'
import { orderProcessingTotals, draftProcessingLine } from './purchase-processing-display.js'

test('熟豆货款与加工预估分别计算，取消一行后预估同步更新', () => {
  const lines = [59, 57].map(price => draftProcessingLine({qty:2,unit_price:price,purchase_processing:{processed_units:2}},2*price,{whole_units:0,bags:90,fee:108,route:{drip_grams:10}}))
  assert.deepEqual(lines.map(line=>line.goods), [118,114])
  assert.deepEqual(orderProcessingTotals(888,lines), { goods:888, estimate:216,total:1104 })
  assert.equal(orderProcessingTotals(888,[lines[0]]).total,996)
})
