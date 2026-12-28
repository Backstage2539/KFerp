import { apiGet, apiSend } from '../api/client.js'
import { isSystemDefaultBusinessGroup } from './product-settings.js'

export async function fetchCustomerCatalogProjection(customerID) {
  const id = Number(customerID || 0)
  if (!id) return customerCatalogProjection()
  const data = await apiGet(`/api/product-settings/customer-catalog?customer_id=${id}`)
  return customerCatalogProjection(data)
}

export async function fetchMaterialCustomerClassifications(customerID) {
  const id = Number(customerID || 0)
  if (!id) return customerCatalogProjection()
  const data = await apiGet(`/api/materials/customer-classifications?customer_id=${id}`)
  const groups = customerCatalogProjection(data).groups.filter(group => !isSystemDefaultBusinessGroup(group))
  return { groups, mode: data.mode || 'customer', configured: Boolean(data.configured) }
}

export function saveMaterialCustomerClassificationMode(customerID, mode) {
  return apiSend(`/api/materials/customer-classifications?customer_id=${Number(customerID)}`, {
    method: 'PUT', body: { mode },
  })
}

export function materialClassificationGroups(catalog, defaults) {
  if (catalog?.mode === 'default') return defaults
  return catalog?.groups || []
}

export function materialClassificationReference(catalog, groupID, itemID) {
  if (catalog?.mode === 'default') return { use_default_material_group: true }
  const node = customerClassificationNodeID(catalog?.groups || [], groupID, itemID)
  if (!node) throw new Error('请重新选择客户分组')
  return { customer_catalog_node_id: node }
}

export function customerCatalogCustomerID(ownership, contextID = 0) {
  return Number(contextID || (String(ownership).startsWith('customer:') ? String(ownership).slice(9) : 0)) || 0
}
export function customerCatalogCopyPayload(customerID, mode, ids = []) {
  if (!(Number(customerID) > 0) || !['all', 'selected'].includes(mode)) throw new Error('请选择客户和复制范围')
  const productIDs = mode === 'all' ? [] : [...new Set(ids.map(Number).filter(id => id > 0))]
  if (mode === 'selected' && !productIDs.length) throw new Error('请选择商品')
  return { customer_id: Number(customerID), mode, product_ids: productIDs }
}
export function customerCatalogProjection(data = {}) {
  const nodes = data.nodes || []
  const groups = nodes.filter(n => !Number(n.source_item_id) && Number(n.source_group_id) > 0).map(root => {
    const rows = nodes.filter(n => Number(n.source_group_id) === Number(root.source_group_id) && Number(n.source_item_id) > 0)
    const items = rows.map(n => ({ id: Number(n.source_item_id), group_id: Number(n.source_group_id), parent_id: Number(n.parent_source_item_id || 0), name: n.name, code: n.code || '', active: true, sort_order: n.sort_order, customer_catalog_node_id: n.id, children: [] }))
    const byID = new Map(items.map(i => [i.id, i]))
    for (const item of items) if (byID.has(item.parent_id)) byID.get(item.parent_id).children.push(item)
    return { id: Number(root.source_group_id), name: root.name, code: root.code || '', active: true, sort_order: root.sort_order, customer_catalog_node_id: root.id, items: items.filter(i => !byID.has(i.parent_id)) }
  })
  return { groups, assignments: data.assignments || [], groupIDs: groups.map(g => g.id) }
}
export function customerCatalogProductRows(rows, references, customerID) {
  if (!(Number(customerID) > 0)) return rows
  const refs = new Map(references.filter(r => Number(r.customer_id) === Number(customerID) && r.active !== false).map(r => [Number(r.product_id), r]))
  return rows.map(row => {
    const ref = refs.get(Number(row.id))
    if (Number(row.customer_id) === Number(customerID)) return ref ? { ...row, customer_reference: ref } : row
    const name = String(ref?.customer_display_name || '').trim()
    return name ? { ...row, canonical_name: row.canonical_name || row.name, name, customer_reference: ref } : row
  })
}

export function customerClassificationNodeID(groups, groupID, itemID) {
  const group = groups.find(row => Number(row.id) === groupID)
  if (!group) return 0
  if (!itemID) return Number(group.customer_catalog_node_id || 0)
  const stack = [...(group.items || [])]
  while (stack.length) {
    const item = stack.pop()
    if (Number(item.id) === itemID) return Number(item.customer_catalog_node_id || 0)
    stack.push(...(item.children || []))
  }
  return 0
}
