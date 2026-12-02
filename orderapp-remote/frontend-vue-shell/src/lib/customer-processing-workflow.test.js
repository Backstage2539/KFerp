import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { customerReceiptPayload, increasedQuantity, processingSteps } from './customer-processing-workflow.js'

test('staff can open customer processing inside the existing fulfillment permission scope', () => {
  const view = readFileSync(new URL('../views/CustomerFulfillmentView.vue', import.meta.url), 'utf8')
  assert.match(view, /@click="activeAction = 'processingRequests'">代加工申请与进度/)
  assert.match(view, /<CustomerProcessingPortalView[^>]*canInternal\('stock\.write'\)[^>]*portal-page="customerProcessing" embedded/s)
})

test('incoming coffee retains gram precision, owner, unit and supplier lot', () => {
 const item = {id: 91,unit: 'kg',owner_customer_id: 777}
 const payload = customerReceiptPayload(777,item,'client_raw',' A-01 ','11.765','retry-id')
 assert.equal(payload.qty_g,11765)
 assert.equal(payload.lot_no,'A-01')
 assert.throws(()=>customerReceiptPayload(778,item,'client_raw','A-01','1','id'))
 assert.throws(()=>customerReceiptPayload(777,item,'client_raw','A-01','0.0001','id'))
 assert.throws(()=>customerReceiptPayload(777,{...item,unit:'袋'},'client_raw','A-01','1.5','id'))
})
test('increase submits a new total conditional on saved quantity and first start', () => {
 assert.deepEqual(increasedQuantity({id:17,qty:10,can_increase:true},12,'retry'),{item_id:17,expected_qty:10,qty:12,idempotency_key:'retry'})
 assert.throws(()=>increasedQuantity({id:17,qty:10,can_increase:false},12,'retry'))
 assert.throws(()=>increasedQuantity({id:17,qty:10,can_increase:true},10,'retry'))
})
test('submitted services use route steps from the selected BOM variant', () => {
 assert.deepEqual(processingSteps({operations:[{step_id:2},{step_id:4}]},[4,2,2]),[2,4])
 assert.throws(()=>processingSteps({operations:[{step_id:2}]},[7]))
})
