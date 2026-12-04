export function warehouseDirectory(warehouses, search) {
  const query = String(search || '').trim().toLowerCase()
  const physical = []
  const owners = new Map()
  for (const warehouse of warehouses) {
    if (warehouse.active === false) continue
    if (query && ![warehouse.customer_name, warehouse.name, warehouse.code].some(value => String(value || '').toLowerCase().includes(query))) continue
    if (!warehouse.is_virtual) {
      physical.push(warehouse)
      continue
    }
    const id = Number(warehouse.customer_id || 0)
    if (!owners.has(id)) owners.set(id, { id, name: warehouse.customer_name || (id ? `客户 #${id}` : '未绑定客户'), rows: [] })
    owners.get(id).rows.push(warehouse)
  }
  const groups = [...owners.values()].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
  return { physical, groups }
}

export function customerWarehouseDestination(customer, warehouse) {
  if (!customer?.id || !warehouse?.code || (warehouse.customer_id && Number(warehouse.customer_id) !== Number(customer.id))) return null
  return {
    key: 'warehouseInventory',
    params: { warehouse: warehouse.code },
    viewContext: { type: 'customer', customerID: Number(customer.id), customerName: customer.name },
    returnNavigation: { key: 'customerPortalSettings', params: { search: customer.name }, label: '返回客户门户配置', viewContext: { type: 'factory' } },
  }
}

export function hasCustomerWarehouse(customer, kind) {
  return (customer.warehouses || []).some(warehouse => warehouse.kind === kind && warehouse.active !== false)
}
