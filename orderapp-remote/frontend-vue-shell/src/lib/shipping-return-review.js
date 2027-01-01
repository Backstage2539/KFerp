import { currentReturnRows, shippingReturnURL } from './shipping-return-upload.js'
import { apiSend } from '../api/client.js'

export function cleanReturnPhone(value) {
  return String(value || '').trim().replace(/[ （）-]/g, '').replace(/^\+86/, '')
}

function sameRecipient(row, order) {
  const recipient = String(order.order_receiver || '').trim()
  const mask = String(row.receiver || '').trim()
  const phone = cleanReturnPhone(order.order_phone)
  const courier = cleanReturnPhone(row.phone)
  if (!/^1\d{10}$/.test(phone) || !/^1\d{2}(?:\d{4}|\*{4})\d{4}$/.test(courier)) return false
  if (courier !== phone && courier !== phone.slice(0,3) + '****' + phone.slice(-4)) return false
  if (!recipient || recipient.includes('*') || !mask.replaceAll('*', '').trim()) return false
  // A run of stars hides at least one character. Compare the visible pieces literally.
  const parts = mask.split(/\*+/)
  if (parts.length === 1) return mask === recipient
  const start = parts.shift()
  const end = parts.pop()
  if (!recipient.startsWith(start) || !recipient.endsWith(end)) return false
  let at = start.length
  for (const piece of parts) {
    const found = recipient.indexOf(piece, at + 1)
    if (found < 0) return false
    at = found + piece.length
  }
  return at < recipient.length - end.length
}

export function reviewRows(report, batchId) {
  const rows = currentReturnRows(report, batchId)
  // Count before applying any display filter, including blocked candidates.
  const orders = new Map(), tracks = new Map(), ids = new Map()
  const trackingKey = row => String(row.tracking_no || '').trim().toUpperCase()
  const count = (map, key) => map.set(key, (map.get(key) || 0) + 1)
  for (const row of rows) {
    count(tracks, trackingKey(row))
    count(ids, row.id)
    for (const c of row.candidates || []) count(orders, c.order_id)
  }
  return rows.map(row => {
    const candidates = row.candidates || []
    const order = row.status === 'applied' ? row : candidates.length === 1 ? candidates[0] : null
    const tail = cleanReturnPhone(row.phone).match(/\d{4}$/)?.[0] || ''
    const entry = { row, order, tail }
    if (row.status !== 'pending') return { ...entry, group:row.status, reason:row.error }
    const manual = reason => ({ ...entry, group:'manual', reason:row.bulk_reason || reason })
    if (candidates.some(candidate => candidate.correction)) return manual('已发货订单请单独更正一票运单')
    if (!order || orders.get(order.order_id) !== 1 || tracks.get(trackingKey(row)) !== 1 || ids.get(row.id) !== 1) return manual('有多个匹配或重复运单')
    if ((order.batch_id != null && order.batch_id !== batchId) || (order.id != null && order.id !== row.id)) {
      return manual('候选运单已变化，请刷新核对')
    }
    if (order.can_select !== true) return { ...entry, group:'hold', reason:order.block_reason || row.bulk_reason || '暂不满足发货条件' }
    if (!sameRecipient(row, order)) return manual('请核对姓名和电话')
    if (row.bulk_eligible !== true || !batchId || row.batch_id !== batchId || !row.id || !order.order_id
      || !trackingKey(row) || !order.version || !Number.isSafeInteger(row.actual_cents) || row.actual_cents < 0) {
      return manual('请单独核对')
    }
    return { ...entry, group:'ready' }
  })
}

function requestItem({row, order}) {
  return { row_id:row.id, order_id:order.order_id, version:order.version, tracking_no:row.tracking_no, actual_cents:row.actual_cents }
}

// Correlate by both identifiers. A lost response may follow a committed shipment.
export async function submitReview(batchId, entries, progress, customerId) {
  const results = []
  for (let offset = 0; offset < entries.length; offset += 50) {
    const chunk = entries.slice(offset, offset + 50)
    try {
      const response = await apiSend(shippingReturnURL(`/api/orders/shipping-return-batches/${batchId}/confirm`, customerId), {
        body: { items:chunk.map(requestItem) },
      })
      const byID = new Map(response.results.map(item => [item.row_id, item]))
      if (byID.size !== chunk.length || response.results.length !== chunk.length) throw new Error('返回行数异常')
      const outcomes = chunk.map(entry => {
        const item = byID.get(entry.row.id)
        if (item?.order_id !== entry.order.order_id || typeof item.success !== 'boolean') throw new Error('返回订单异常')
        return { ...entry, success:item.success, error:item.success ? '' : item.error || '未回填，请重新核对' }
      })
      results.push(...outcomes)
      progress(results.length)
    } catch (err) {
      for (const entry of chunk) results.push({ ...entry, error:'结果待核实，请刷新核对。' + err.message })
      for (const entry of entries.slice(offset + chunk.length)) results.push({ ...entry, error:'未提交，上一组结果待核实' })
      break
    }
  }
  return results
}
