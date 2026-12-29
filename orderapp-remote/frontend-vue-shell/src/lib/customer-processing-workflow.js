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
  if (!item?.can_increase) throw new Error('加工订单已锁定，请刷新查看进度')
  const total = Number(quantity)
  if (!validProcessingQuantity(total,item.inventory_unit) || total <= Number(item.qty)) throw new Error('新总量必须大于原数量')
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

const processingWeightFactors = {
  kg:1000, kilogram:1000, kilograms:1000, 公斤:1000, 千克:1000,
  g:1, gram:1, grams:1, 克:1, lb:453.59237, lbs:453.59237, pound:453.59237, pounds:453.59237, 磅:453.59237,
  oz:28.349523125, ounce:28.349523125, ounces:28.349523125, 盎司:28.349523125,
}
export function processingQuantityStep(unit) {
  return processingWeightFactors[String(unit || '').trim().toLowerCase()] > 1 ? 0.001 : 1
}
export function validProcessingQuantity(quantity, unit) {
  const steps = Number(quantity) * (processingQuantityStep(unit) === 1 ? 1 : 1000)
  return steps >= 1 && Number.isSafeInteger(Math.round(steps)) && Math.abs(steps - Math.round(steps)) < 1e-8
}

export function processingOrderNotice(preview) {
  const shortage = preview?.materials_ready === false ? '库存不足，仍可下单。' : ''
  return shortage + '下单不占用库存，由生产计划核料并安排工单。'
}

export function processingMaterialSourceLabel(row) {
  if (row.owner_type === 'factory') return '工厂提供'
  return row.is_semi_finished || row.upstream ? '前道半成品' : '客户提供'
}

export function processingMaterialQuantities(material) {
  const unit = material.unit || (material.required_g ? 'g' : '件')
  const factor = processingWeightFactors[unit.trim().toLowerCase()]
  const grams = Number(material.required_g || 0) > 0 || (!material.required_units && !!factor)
  const ledgerUnit = grams ? '_g' : '_units'
  const divisor = grams ? factor || 1 : 1
  const label = grams && !factor ? 'g' : unit
  const value = key => Number(material[key + ledgerUnit] || 0)
  const display = amount => String(Number((amount / divisor).toFixed(6))) + ' ' + label
  return { required: display(value('required')), physical: display(value('available') - value('virtual_available')),
    virtual: display(value('virtual_available')), reserved: display(value('reserved')), shortage: display(value('shortage')) }
}

export function processingRequestDestination(customerID,requestID) {
  return {key:'customerFulfillment',params:{customer_id:Number(customerID),tab:'workOrders',processing_request_id:Number(requestID)}}
}

export function processingWorkOrders(item) {
  const orders=new Map()
  for(const step of item.production_steps || []) {
    if(!orders.has(step.work_order_id)) orders.set(step.work_order_id,{id:step.work_order_id,no:step.work_order_no,steps:[]})
    orders.get(step.work_order_id).steps.push(step)
  }
  if(item.work_order_id && !orders.has(item.work_order_id)) orders.set(item.work_order_id,{id:item.work_order_id,no:item.work_order_no,steps:[]})
  return [...orders.values()]
}

export async function optionalProcessingRequest(request) {
  try {
    return (await request).request || null
  } catch (error) {
    if (error.status === 403) return null
    throw error
  }
}
