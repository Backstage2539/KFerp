export function relativeURLForHistory(url) {
  const parsed = url instanceof URL ? url : new URL(String(url), window.location.href)
  return `${parsed.pathname}${parsed.search}${parsed.hash}`
}

const viewScopedParams = [
  'edit_id',
  'request_id',
  'mini_user_id',
  'owner_customer_id',
  'ownerCustomerId',
  'createSpecTemplate',
  'run_id',
  'owner_type',
  'spec_template_id',
  'spec_template_version_id',
  'stock_entry_id',
  'work_order_no',
  'reference_no',
  'focus',
  'action',
  'return_source',
  'expense_id',
  'search',
  'copy_id',
  'amendment_id',
  'mode',
  'q',
  'from',
  'to',
  'void',
  'page',
  'limit',
  'pay_status_id',
  'ship_status_id',
  'process_status_id',
  'customer_id',
  'product_id',
  'status',
  'plan',
  'selected',
  'production_plan_id',
  'planning_step',
  'per_page',
  'warehouse',
  'item_type',
  'batch',
  'ship_ready',
  'shipping_return_batch_id',
  'order_kind',
  'scope',
  'highlight_order_id',
  'tab',
  'work_order_id',
  'processing_request_id',
  'processing_request_no',
  'job_card_id',
  'work_center',
  'operation_id',
  'employee_id',
  'running_item_id',
  'log_id',
  'batch_id',
  'operator',
  'material_id',
  'shortage_g',
  'gap_g',
  'production_bom_id',
  'bom_id',
  'entry',
  'section',
  'publication_id',
  'template_id',
  'type_id',
]

export function viewNavigationURL(currentURL, key, params = {}) {
  const url = currentURL instanceof URL ? new URL(currentURL.toString()) : new URL(String(currentURL), window.location.href)
  url.searchParams.set('view', key)
  for (const name of viewScopedParams) {
    url.searchParams.delete(name)
  }
  Object.entries(params || {}).forEach(([name, value]) => {
    if (name === 'createSpecTemplate') return
    if (value !== undefined && value !== null && String(value) !== '') {
      url.searchParams.set(name, String(value))
    }
  })
  return url
}

export function replaceHistoryURL(url) {
  window.history.replaceState({}, '', relativeURLForHistory(url))
}
