// Preserve contact and company fields for search, and distinguish duplicate display names.
export function ownershipFilterOptions(customers = [], { includeAll = true } = {}) {
  const active = customers.filter(row => row.active !== false && Number(row.id) > 0 && String(row.name || '').trim() !== '工厂自营')
  const counts = new Map()
  for (const row of active) {
    const name = String(row.name || '').trim()
    counts.set(name, (counts.get(name) || 0) + 1)
  }
  return [
    ...(includeAll ? [{ value: 'all', label: '全部' }] : []),
    { value: 'factory', label: '仅工厂' },
    ...active.map(row => {
      const name = String(row.name || '').trim()
      const company = String(row.company_name || '').trim()
      const label = counts.get(name) > 1
        ? `${name || '客户'}${company && company !== name ? ' · ' + company : ''} #${row.id}`
        : name || `客户 #${row.id}`
      return { ...row, value: `customer:${Number(row.id)}`, label }
    }),
  ]
}

export function ownershipFilterOptionLabel(option = {}) {
  return String(option.label || '').trim()
}

export function ownershipFilterValue(customerID) {
  if (customerID === 0 || customerID === '0') return 'factory'
  return Number(customerID) > 0 ? `customer:${Number(customerID)}` : 'all'
}

export function ownerIDForFilter(value) {
  if (value === 'factory') return 0
  const id = Number(/^customer:(\d+)$/.exec(value)?.[1])
  return Number.isSafeInteger(id) && id > 0 ? id : null
}
