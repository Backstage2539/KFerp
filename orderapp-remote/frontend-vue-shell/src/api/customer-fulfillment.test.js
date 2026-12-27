import test from 'node:test'
import assert from 'node:assert/strict'

import {
  adjustCustomerFulfillmentCustodyInventory,
  createCustomerFulfillmentSettlement,
  createCustomerFulfillmentExternalUser,
  fetchCustomerFulfillmentCustomers,
  fetchCustomerFulfillmentExternalUsers,
  fetchCustomerFulfillmentERPBindings,
  fetchCustomerFulfillmentOrderDetail,
  fetchCustomerFulfillmentOrders,
  fetchCustomerFulfillmentOptions,
  fetchCustomerFulfillmentOverview,
  fetchCustomerProcessingPortalOverview,
  fetchCustomerProcessingPortalOptions,
  previewCustomerProcessingProduct,
  submitCustomerFulfillmentDirectShipOrder,
  submitCustomerFulfillmentProcessingWorkOrder,
  resetCustomerFulfillmentExternalUserPassword,
  setCustomerFulfillmentExternalUserLoginEnabled,
  submitCustomerDirectShipOrder,
  submitCustomerProcessingWorkOrder,
  upsertCustomerFulfillmentERPBinding,
} from './customer-fulfillment.js'

test('archive readiness probes the exact published customer SKU and preserves legacy SKU preview', async () => {
  const previousFetch = globalThis.fetch
  const calls = []
  globalThis.fetch = async (url, init={}) => {
    const path = new URL(url).pathname
    calls.push({path, body:init.body ? JSON.parse(init.body) : null})
    const rows = [
      {id:4,version_id:9,product_id:12,bom_spec_id:81,bom_variant_id:101},
      {id:7,version_id:15,product_id:1169,bom_spec_id:481,bom_variant_id:582},
      {id:8,version_id:16,product_id:1169,bom_spec_id:490,bom_variant_id:589},
    ]
    const data = path.endsWith('/work-order-types') ? {rows} : {can_submit:false,items:[{target_warehouse:'customer_314_finished'}],materials:[{required_g:250,shortage_g:250}]}
    return new Response(JSON.stringify(data), {status:200,headers:{'Content-Type':'application/json'}})
  }
  const previousWindow = globalThis.window
  globalThis.window = {location:{origin:'https://erp.qacoohee.com'},localStorage:{getItem:()=>''}}
  try{
    const preview=await previewCustomerProcessingProduct(314,{productID:1169,legacyProductID:12,specID:481,variantID:582})
    assert.equal(preview.items[0].target_warehouse,'customer_314_finished')
    assert.equal(preview.can_submit,false)
    await previewCustomerProcessingProduct(314,{productID:16,legacyProductID:12,specID:81,variantID:101})
    await assert.rejects(previewCustomerProcessingProduct(314,{productID:1169,legacyProductID:1169,specID:481,variantID:999}), /默认 BOM.*规格/)
    assert.deepEqual(calls,[
      {path:'/api/customer-processing/internal/314/work-order-types',body:null},
      {path:'/api/customer-processing/internal/314/processing-requests/preview',body:{work_order_type_id:7,type_version_id:15,product_id:1169,bom_spec_id:481,qty:1}},
      {path:'/api/customer-processing/internal/314/work-order-types',body:null},
      {path:'/api/customer-processing/internal/314/processing-requests/preview',body:{items:[{product_id:12,bom_spec_id:81,bom_variant_id:101,qty:1}]}},
      {path:'/api/customer-processing/internal/314/work-order-types',body:null},
    ])
  }finally{globalThis.fetch=previousFetch;globalThis.window=previousWindow}
})

function withMockFetch(fn) {
  const previousWindow = globalThis.window
  const previousFetch = globalThis.fetch
  const requests = []
  globalThis.window = {
    location: { origin: 'https://erp.qacoohee.com' },
    localStorage: { getItem: () => '' },
  }
  globalThis.fetch = async (url, init = {}) => {
    requests.push({ url, init })
    return new Response(JSON.stringify({ ok: true }), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }
  return Promise.resolve()
    .then(() => fn(requests))
    .finally(() => {
      globalThis.window = previousWindow
      globalThis.fetch = previousFetch
    })
}

test('customer fulfillment API wrappers call the expected endpoints', async () => {
  await withMockFetch(async (requests) => {
    await fetchCustomerFulfillmentOverview(147)
    await fetchCustomerFulfillmentOptions(147)
    await fetchCustomerFulfillmentCustomers('誉观山', 60)
    await createCustomerFulfillmentSettlement(147, { period_from: '2026-03-01', period_to: '2026-03-31' })
    await adjustCustomerFulfillmentCustodyInventory(147, { item_type: 'raw_bean', item_name: '埃塞花魁', quantity_g_delta: 1000 })
    await fetchCustomerFulfillmentExternalUsers(147)
    await createCustomerFulfillmentExternalUser(147, { name: '誉观山账号', phone: '13800138075', password: 'secret123' })
    await resetCustomerFulfillmentExternalUserPassword(147, 23, 'secret456')
    await setCustomerFulfillmentExternalUserLoginEnabled(147, 23, false)
    await fetchCustomerFulfillmentERPBindings(147)
    await upsertCustomerFulfillmentERPBinding(147, { employee_id: 23, status: 'active' })
    await submitCustomerFulfillmentProcessingWorkOrder(147, { product_name: '誉观山冷萃豆', input_quantity_g: 5000, planned_output_units: 50 })
    await submitCustomerFulfillmentDirectShipOrder(147, { receiver_name: '张三', receiver_phone: '13800000000', receiver_address: '杭州', product_name: '誉观山冷萃豆', quantity_units: 1 })
    await fetchCustomerFulfillmentOrders(147, { page: 2, limit: 15 })
    await fetchCustomerFulfillmentOrderDetail(88)
    await fetchCustomerProcessingPortalOverview()
    await fetchCustomerProcessingPortalOptions()
    await submitCustomerProcessingWorkOrder({ product_name: '誉观山冷萃豆', input_quantity_g: 5000, planned_output_units: 50 })
    await submitCustomerDirectShipOrder({ receiver_name: '张三', receiver_phone: '13800000000', receiver_address: '杭州', product_name: '誉观山冷萃豆', quantity_units: 1 })

    assert.deepEqual(requests.map((req) => [new URL(req.url).pathname, req.init.method || 'GET']), [
      ['/api/customer-fulfillment/147/overview', 'GET'],
      ['/api/customer-fulfillment/147/options', 'GET'],
      ['/api/customer-fulfillment/customers', 'GET'],
      ['/api/customer-fulfillment/147/settlements', 'POST'],
      ['/api/customer-fulfillment/147/custody-adjustments', 'POST'],
      ['/api/customer-fulfillment/147/external-users', 'GET'],
      ['/api/customer-fulfillment/147/external-users', 'POST'],
      ['/api/customer-fulfillment/147/external-users/23/password/reset', 'POST'],
      ['/api/customer-fulfillment/147/external-users/23/login-enabled', 'POST'],
      ['/api/customer-fulfillment/147/erp-bindings', 'GET'],
      ['/api/customer-fulfillment/147/erp-bindings', 'POST'],
      ['/api/customer-fulfillment/147/work-orders', 'POST'],
      ['/api/customer-fulfillment/147/direct-ship-orders', 'POST'],
      ['/api/orders', 'GET'],
      ['/api/orders/88/detail', 'GET'],
      ['/api/customer-processing/portal/overview', 'GET'],
      ['/api/customer-processing/portal/options', 'GET'],
      ['/api/customer-processing/portal/work-orders', 'POST'],
      ['/api/customer-processing/portal/direct-ship-orders', 'POST'],
    ])
    assert.equal(new URL(requests[2].url).searchParams.get('q'), '誉观山')
    assert.equal(new URL(requests[2].url).searchParams.get('limit'), '60')
    assert.equal(new URL(requests[13].url).searchParams.get('scope'), 'fulfillment')
    assert.equal(new URL(requests[13].url).searchParams.get('customer_id'), '147')
    assert.equal(new URL(requests[13].url).searchParams.get('page'), '2')
    assert.equal(new URL(requests[13].url).searchParams.get('limit'), '15')
    assert.equal(new URL(requests[14].url).search, '?lightweight=1')
    assert.equal(JSON.parse(requests[3].init.body).period_from, '2026-03-01')
    assert.equal(JSON.parse(requests[4].init.body).item_name, '埃塞花魁')
    assert.equal(JSON.parse(requests[6].init.body).phone, '13800138075')
    assert.equal(JSON.parse(requests[7].init.body).password, 'secret456')
    assert.equal(JSON.parse(requests[8].init.body).login_enabled, false)
    assert.equal(JSON.parse(requests[10].init.body).employee_id, 23)
    assert.equal(JSON.parse(requests[11].init.body).product_name, '誉观山冷萃豆')
    assert.equal(JSON.parse(requests[12].init.body).receiver_name, '张三')
    assert.equal(JSON.parse(requests[17].init.body).product_name, '誉观山冷萃豆')
    assert.equal(JSON.parse(requests[18].init.body).receiver_name, '张三')
  })
})
