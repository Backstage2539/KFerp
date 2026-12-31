import { apiFetch } from './client.js'

export async function fetchOrderDetailsText(id, customerPortal = false, customerID = 0) {
  const base = customerPortal ? '/api/customer-processing/portal/orders' : '/api/orders'
  const query = customerPortal && Number(customerID) > 0 ? `?customer_id=${Number(customerID)}` : ''
  return readDetails(`${base}/${id}/copy-details${query}`)
}

export async function fetchProcessingProductionText(row, scope) {
  const id = Number(row.processing_request_id)
  const customer = Number(row.customer_id)
  if (![id, customer].every(value => Number.isSafeInteger(value) && value > 0) || !row.order_no || row.is_void) {
    throw new Error('加工申请不可用，请刷新订单列表')
  }
  const params = new URLSearchParams({ order_kind: 'processing', processing_request_id: id, customer_id: customer, scope, void: 'all' })
  const data = await readDetails('/api/orders?' + params)
  const latest = data?.rows?.[0]
  if (data?.rows?.length !== 1 || latest?.order_type !== '代加工' || Number(latest.processing_request_id) !== id
      || Number(latest.customer_id) !== customer || latest.order_no !== row.order_no) {
    throw new Error('加工申请已变化或不可见，请刷新订单列表')
  }
  if (latest.is_void || latest.production_copy_blocked) throw new Error('该加工申请已失效或结束，不能复制生产信息')
  if (!latest.production_text?.trim()) throw new Error('生产信息不完整，请刷新订单列表')
  return { order_id: id, text: latest.production_text }
}

async function readDetails(url) {
  // Do not deduplicate across session/customer changes using apiGet's URL cache.
  const response = await apiFetch(url, { cache: 'no-store', headers: { Accept: 'application/json' } })
  const data = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(data.error || data.message || '读取订单详情失败，请重试')
  return data
}
