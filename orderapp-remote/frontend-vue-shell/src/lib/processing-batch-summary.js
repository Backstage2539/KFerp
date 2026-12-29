// Bill lines are rounded to cents on the server. Sum those same cents so the
// comparison agrees with both the line items and the confirmed amount.
export function processingBatchSummaries(preview) {
  const cents = new Map()
  for (const line of preview?.lines || []) {
    const id = line.work_order_id
    cents.set(id, (cents.get(id) || 0) + Math.round(line.amount * 100))
  }
  return (preview?.work_orders || []).filter(row => row.dynamic_processing).map(row => {
    const actual = cents.get(row.work_order_id) || 0
    const estimate = Math.round((row.estimated_amount || 0) * 100)
    return { ...row, actual: actual / 100, difference: (actual - estimate) / 100 }
  })
}
