export function workOrderStockSource(row) {
  if (!row) return null
  const source = { inventory_type: row.inventory_type, item_id: Number(row.item_id) }
  for (const key of ['product_id', 'bom_spec_id', 'bom_variant_id', 'spec_g', 'supplier_request_item_id']) {
    if (Number(row[key]) > 0) source[key] = Number(row[key])
  }
  return source
}

export function sourceKey(row) {
  return JSON.stringify(workOrderStockSource(row))
}

export function inventoryWorkOrderActions(asset, types) {
  const actions = new Map()
  for (const type of types) {
    const source = type.sources?.find((row) => sourceKey(row) === sourceKey(asset))
    if (!source) continue
    const label = { bulk_roasted: '申请烘焙', bagged: '分装成袋', drip: '做成挂耳' }[type.output_kind] || type.name
    if (!actions.has(label)) actions.set(label, { label, source, typeIDs: [] })
    actions.get(label).typeIDs.push(type.id)
  }
  return [...actions.values()]
}

export function workOrderTab(params = {}) {
  if (params.processing_request_id || params.processing_request_no) return 'workOrders'
  return ['inventory', 'processingProducts', 'workOrders', 'orders', 'dispatch', 'fees'].includes(params.tab) ? params.tab : 'overview'
}

export function workOrderSourceLabel(row) {
  const qty = Number((Number(row.available_qty_g || 0) / 1000).toFixed(3))
  if (row.inventory_type === 'expected_roasted')
    return [row.name, row.source_request_no, '预计可用 ' + qty + ' kg'].filter(Boolean).join(' · ')
  return row.name + ' · 实物可用 ' + qty + ' kg'
}
