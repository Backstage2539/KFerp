export function customerReceiptPayload(customerId, material, warehouse, lot, quantity, key) {
  if (!material?.id || Number(material.owner_customer_id) !== Number(customerId)) throw new Error('请选择本客户名下的物料')
  if (!warehouse || !lot?.trim()) throw new Error('请选择收货仓库并填写来料批号')
  const unit = String(material.unit || '').trim()
  const factor = { kg: 1000, '千克': 1000, '公斤': 1000, lb: 453.59237, oz: 28.349523125, g: 1, '克': 1 }[unit.toLowerCase()]
  const value = Number(quantity) * (factor || 1)
  const rounded = Math.round(value)
  if (!Number.isSafeInteger(rounded) || rounded <= 0 || Math.abs(value - rounded) > 1e-8) {
    throw new Error(factor ? '实收重量请精确到克' : '实收件数必须是正整数')
  }
  return { customer_id: customerId, material_id: material.id, warehouse, lot_no: lot.trim(), unit,
    qty_g: factor ? rounded : 0, qty_units: factor ? 0 : rounded, request_key: key }
}

export function increasedQuantity(item, quantity, key) {
  if (!item?.can_increase) throw new Error('工单已锁定，请刷新查看进度')
  const total = Number(quantity)
  if (!Number.isSafeInteger(total) || total <= Number(item.qty)) throw new Error('新总量必须大于原数量')
  return { item_id: item.id, expected_qty: item.qty, qty: total, idempotency_key: key }
}

// The same draft identity guards stale previews and retries after an interrupted submit.
export function processingDraftKey(customerPath, items, date = '', note = '') {
  return JSON.stringify([customerPath, items, date, note])
}

export function processingSteps(target, selected = []) {
  const allowed = (target?.operations || []).map(op => Number(op.step_id))
  if (selected.some(step => !allowed.includes(Number(step)))) throw new Error('工序已变化，请重新选择')
  return allowed.filter(step => selected.map(Number).includes(step))
}
