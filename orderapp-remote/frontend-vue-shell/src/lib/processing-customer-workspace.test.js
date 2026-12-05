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
test('customer and staff use a dedicated work order tab, alongside legacy custody orders', () => {
  const view=source('../views/CustomerFulfillmentView.vue')
  assert.match(view, /<CustomerProcessingPortalView[^>]*activeTab === \'workOrders\'/s)
  assert.match(view, /托管加工工单/)
  assert.match(view, /:customer-account-actor="customerAccountActor"/)
})
test('employee return targets the exact customer and application in fulfillment', () => {
  assert.deepEqual(flow.processingRequestDestination(310,8),{
    key:'customerFulfillment',params:{customer_id:310, tab:'workOrders',processing_request_id:8}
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

test('库存操作按原料、规格和变体精准匹配，并兼容旧工单链接', async () => {
  const {inventoryWorkOrderActions,workOrderTab}=await import('./work-order-types.js')
  const current={inventory_type:'finished_product',item_id:80,product_id:80,bom_spec_id:3,bom_variant_id:9,spec_g:0}
  const other={...current,bom_variant_id:8}
  const types=[{id:3,name:'袋装豆',output_kind:'bagged',sources:[other]}, {id:4,name:'挂耳',output_kind:'drip',sources:[current]}]
  assert.deepEqual(inventoryWorkOrderActions(current,types).map(a=>[a.label,a.typeIDs]),[['做成挂耳',[4]]])
  assert.equal(workOrderTab({tab:'orders',processing_request_no:'PJ-OLD'}),'workOrders')
  assert.equal(workOrderTab({tab:'orders'}),'orders')
})

test('相同熟豆的预计批次按上游工单行区分并显示真实来源', async () => {
  const {sourceKey,workOrderStockSource,workOrderSourceLabel}=await import('./work-order-types.js')
  const a={inventory_type:'expected_roasted',item_id:8,product_id:8,bom_spec_id:22,bom_variant_id:25,supplier_request_item_id:145,source_request_no:'PJ-57',name:'熟豆',available_qty_g:2000}
  assert.notEqual(sourceKey(a),sourceKey({...a,supplier_request_item_id:146}))
  assert.equal(workOrderStockSource(a).supplier_request_item_id,145)
  assert.equal(workOrderSourceLabel(a),'熟豆 · PJ-57 · 预计可用 2 kg')
})
