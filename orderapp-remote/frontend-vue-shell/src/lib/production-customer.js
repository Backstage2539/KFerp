// The top-level workspace is authoritative, including links with stale filters.
export function productionCustomerPath(path, customerID) {
  if (!path || !Number(customerID)) return path
  const url = new URL(path, window.location.origin)
  url.searchParams.set('customer_id', String(customerID))
  return url.pathname + url.search
}
