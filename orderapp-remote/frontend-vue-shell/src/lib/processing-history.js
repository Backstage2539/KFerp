export function historyPath(customerID, portal, section, filters = {}) {
  const base = portal ? '/api/customer-processing/portal/history' : `/api/customer-fulfillment/${customerID}/processing-history`
  const params = new URLSearchParams()
  for (const key of ['date_from', 'date_to', 'product', 'document', 'status', 'request_no', 'page', 'limit']) {
    if (section === 'report.xlsx' && ['page', 'limit'].includes(key)) continue
    if (filters[key]) params.set(key, filters[key])
  }
  return `${base}/${section}${params.size ? '?' + params.toString() : ''}`
}
