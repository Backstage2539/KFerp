// Only the shell selects the customer. A URL carried from a previous view is not a scope.
export function scopedStockURL(url, { workspaceMode, customerContextId }) {
  url.searchParams.delete('customer_id')
  if (workspaceMode === 'customer') {
    const id = Number(customerContextId)
    if (!Number.isSafeInteger(id) || id <= 0) throw new Error('请先在顶部选择客户')
    url.searchParams.set('customer_id', String(id))
  }
  return url
}
