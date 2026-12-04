import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import * as flow from './customer-processing-workflow.js'

const source = path => fs.readFileSync(new URL(path, import.meta.url), 'utf8')
test('fractional kilograms keep the original stock unit in edits and material previews', () => {
  assert.equal(flow.increasedQuantity({id:2, qty:0.25, inventory_unit:'kg', can_increase:true}, 0.5, 'edit').qty, 0.5)
  assert.throws(() => flow.increasedQuantity({id:2, qty:2, inventory_unit:'袋', can_increase:true}, 2.5, 'edit'))
  assert.equal(flow.processingMaterialQuantities({unit:'kg', required_g:1000, available_g:500, shortage_g:500}).required, '1 kg')
})
test('customer and staff orders use the same processing request list, alongside legacy custody orders', () => {
  const view=source('../views/CustomerFulfillmentView.vue')
  assert.match(view, /<CustomerProcessingPortalView[^>]*list-only/s)
  assert.match(view, /托管加工工单/)
  assert.match(view, /:customer-account-actor="customerAccountActor"/)
})
test('employee return targets the exact customer and application in fulfillment', () => {
  assert.deepEqual(flow.processingRequestDestination(310,8),{
    key:'customerFulfillment',params:{customer_id:310, tab:'orders',processing_request_id:8}
  })
  const view=source('../views/CustomerProcessingPortalView.vue')
  assert.match(view,/processingWorkOrders\(item\)/)
  const orders=flow.processingWorkOrders({work_order_id:12,work_order_no:'WO12',production_steps:[{work_order_id:11,work_order_no:'WO11',operation:'研磨'}]})
  assert.deepEqual(orders.map(row=>row.no),['WO11','WO12'])
  assert.deepEqual(orders[0].steps.map(row=>row.operation),['研磨'])
  assert.match(view,/customerAccountActor/)
})

test('a production operator can read the work order when customer fulfillment access is absent', async () => {
  const forbidden=Object.assign(new Error('role'),{status:403})
  assert.equal(await flow.optionalProcessingRequest(Promise.reject(forbidden)),null)
  assert.deepEqual(await flow.optionalProcessingRequest(Promise.resolve({request:{id:3}})),{id:3})
  await assert.rejects(flow.optionalProcessingRequest(Promise.reject(new Error('network'))),/network/)
})
