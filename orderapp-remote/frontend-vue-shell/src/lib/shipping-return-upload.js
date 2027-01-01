export function shippingReturnURL(path, customerId) {
  if (customerId == null || customerId === 0) return path
  const id = Number(customerId)
  if (!Number.isSafeInteger(id) || id <= 0) throw new Error('请重新选择客户')
  return path + '?customer_id=' + id
}

export function shippingReturnUploadMessage(data) {
  if (data.rematched) {
    return `已重新匹配；待选择 ${Number(data.pending || 0)} 条；补录寄件重量 ${Number(data.weight_backfilled || 0)} 条；重量冲突或异常跳过 ${Number(data.weight_skipped || 0)} 条。本次未执行发货。`
  }
  if (data.batch_id) {
    return `已上传，待选择 ${Number(data.pending || 0)} 条。本次未执行发货。`
  }
  if (Number.isSafeInteger(data.total) && Number.isSafeInteger(data.updated)) {
    return `已回填 ${data.updated} 条，跳过 ${data.total - data.updated} 条。`
  }
  return `已回填 ${Number(data.updated || 0)} 条；待选择 ${Number(data.pending || 0)} 条；跳过 ${Number(data.skipped || 0)} 条`
}

// Older report rows can inherit the enclosing report's identity. Explicit
// mismatches must never be relabeled as part of the active upload.
export function currentReturnRows(rows, batchID) {
  if (!batchID) return []
  const inBatch = row => row.batch_id == null || Number(row.batch_id) === batchID
  return rows.filter(inBatch).map(row => {
    if (!row.candidates?.some(candidate => !inBatch(candidate))) return row
    return { ...row, candidates: row.candidates.filter(inBatch) }
  })
}

export function shippingReturnBatchMatches(rows, batchID) {
  const orderIDs = new Set()
  const candidatesByOrder = new Map()
  let pendingCount = 0
  for (const row of currentReturnRows(rows, batchID)) {
    if (row.status === 'applied' && row.order_id) orderIDs.add(row.order_id)
    if (row.status !== 'pending' || !row.candidates?.length) continue
    pendingCount++
    for (const candidate of row.candidates) {
      const orderID = Number(candidate.order_id)
      orderIDs.add(orderID)
      if (!candidatesByOrder.has(orderID)) candidatesByOrder.set(orderID, [])
      candidatesByOrder.get(orderID).push({ ...row, ...candidate, id: row.id, batch_id: batchID })
    }
  }
  return { orderCount: orderIDs.size, pendingCount, candidatesByOrder }
}
