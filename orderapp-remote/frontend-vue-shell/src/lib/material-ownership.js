import { ownerIDForFilter, ownershipFilterOptions, ownershipFilterValue } from './ownership-filter.js'

export function materialOwnerOptions(customers) {
  return ownershipFilterOptions(customers, { includeAll: false }).map(option =>
    option.value === 'factory' ? { ...option, label: '本公司', name: '工厂' } : option)
}

export function customerOptionMeta(customer = {}) {
  return [customer.company_name, customer.contact, customer.phone].map(value => String(value || '').trim()).filter(Boolean).join(' · ')
}

export function materialOwnerSelection(type, id) {
  if (type === 'factory') return 'factory'
  return type === 'customer' && id > 0 ? ownershipFilterValue(id) : ''
}

export function materialOwnerFromSelection(value, previousType) {
  const id = ownerIDForFilter(value)
  // Searching another customer clears the ID first. Preserve row-level supply modes while typing.
  if (id === null) return { ownerType: previousType === 'customer' ? 'customer' : '', customerID: 0 }
  return { ownerType: id > 0 ? 'customer' : 'factory', customerID: id }
}

export function materialOwnerLabel(material = {}, fallbackCompanyName = '本公司') {
  return String(material.owner_name || '').trim() || (Number(material.owner_customer_id || 0) > 0 ? `客户 #${Number(material.owner_customer_id)}` : fallbackCompanyName)
}

export function filterMaterialsByOwnership(materials = [], ownership = 'all') {
  const selected = String(ownership || 'all').trim()
  if (!selected || selected === 'all') return [...(materials || [])]
  if (selected === 'factory') return (materials || []).filter((row) => Number(row.owner_customer_id || 0) === 0)
  if (selected.startsWith('customer:')) {
    const id = Number(selected.slice('customer:'.length) || 0)
    return (materials || []).filter((row) => Number(row.owner_customer_id || 0) === id)
  }
  const query = selected.toLowerCase()
  return (materials || []).filter((row) => Number(row.owner_customer_id || 0) > 0 && materialOwnerLabel(row).toLowerCase().includes(query))
}

export function buildMaterialCreatePayload(materialPayload = {}, ownerType = '', ownerCustomerID = 0) {
  const type = String(ownerType || '').trim().toLowerCase()
  if (!['factory', 'customer'].includes(type)) throw new Error('请选择物料归属')
  const customerID = Number(ownerCustomerID || 0)
  if (type === 'customer' && customerID <= 0) throw new Error('请选择归属客户')
  return { ...materialPayload, owner_type: type, owner_customer_id: type === 'customer' ? customerID : 0 }
}
