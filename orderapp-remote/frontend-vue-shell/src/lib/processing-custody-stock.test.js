import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import test from 'node:test'
import * as stock from './fulfillment-operations.js'
import * as trace from './customer-processing-trace.js'
const source = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

test('a closed shop order reports a shortage and never promises the missing bags', () => {
 const p=trace.customerProcessingProgress({qty:980,actual_inbound_qty:960,status:'completed'})
 assert.equal(p.remainingReservableQty, 0)
 assert.equal(p.completedShortfallQty, 20)
 assert.match(source('../components/ProductionExecutionHubDrawer.vue'), /customerProcessingProgress\(\{\s*\.\.\.customerProcessingItem\.value/)
})

test('inventory tabs use business identity and still allow the original physical batches to be opened', () => {
 assert.equal(stock.fulfillmentInventoryTab({inventory_type:'finished_product',display_category:'semi_finished'}), 'semi_finished')
 assert.equal(stock.fulfillmentInventoryTab({inventory_type:'finished_product',display_category:'bagged_coffee'}), 'finished_product')
 assert.equal(stock.fulfillmentInventoryTab({inventory_type:'raw_material'}), 'green_bean')
 assert.equal(stock.fulfillmentInventoryTab({inventory_type:'packaging'}), 'packaging')
})

test('inventory writes no longer mount or fetch adjustment options in the fulfillment workspace', () => {
 const workspace = source('../views/CustomerFulfillmentView.vue')
 assert.match(workspace, /<FulfillmentInventory /)
 assert.doesNotMatch(workspace, /CustomerMaterialReceipt|adjustCustomerFulfillmentCustodyInventory|fetchCustomerFulfillmentOptions|receiptFocus/)
 assert.doesNotMatch(source('../components/FulfillmentInventory.vue'), /receiptFocus/)
})
