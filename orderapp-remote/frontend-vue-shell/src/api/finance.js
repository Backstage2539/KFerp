import { apiGet, apiSend } from './client.js'
import { currentMonth } from '../lib/finance.js'

function monthValue(month) {
  return encodeURIComponent(month || currentMonth())
}

function customerQuery(customerId = 0) {
  const id = Number(customerId || 0)
  return id > 0 ? `?customer_id=${encodeURIComponent(id)}` : ''
}

export function fetchFinanceSettings() {
  return apiGet('/api/finance/settings')
}

export function saveFinanceSettings(payload) {
  return apiSend('/api/finance/settings', { body: payload })
}

export function switchFinanceClosingMode(mode) {
  return apiSend('/api/finance/settings/closing-mode', { body: { mode } })
}

export function fetchFinanceDashboard(month, customerId = 0) {
  const params = new URLSearchParams({ month: month || currentMonth() })
  if (Number(customerId) > 0) params.set('customer_id', String(customerId))
  return apiGet(`/api/finance/dashboard?${params}`)
}

export function fetchFinanceExpenses(month, employeeId = 0, customerId = 0) {
  const params = new URLSearchParams({ month: month || currentMonth() })
  if (Number(employeeId) > 0) {
    params.set('employee_id', String(Number(employeeId)))
  }
  if (Number(customerId) > 0) {
    params.set('customer_id', String(Number(customerId)))
  }
  return apiGet(`/api/finance/expenses?${params.toString()}`)
}

export function createFinanceExpense(payload) {
  return apiSend('/api/finance/expenses', { body: payload })
}

export function fetchFinanceReport(month, customerId = 0) {
  return apiGet(`/api/finance/reports/${monthValue(month)}${customerQuery(customerId)}`)
}

export function fetchFinanceClosingReview(month, customerId = 0) {
  return apiGet(`/api/finance/reports/${monthValue(month)}/closing-review${customerQuery(customerId)}`)
}

export function fetchFinanceReportDrilldown(month, customerId = 0) {
  return apiGet(`/api/finance/reports/${monthValue(month)}/drilldown${customerQuery(customerId)}`)
}

export function fetchFinanceTaxLedger(month) {
  return apiGet(`/api/finance/tax-ledger?month=${monthValue(month)}`)
}

export function saveFinanceTaxLedgerEntry(payload) {
  return apiSend('/api/finance/tax-ledger', { body: payload })
}

export function closeFinanceMonth(month) {
  return apiSend(`/api/finance/reports/${monthValue(month)}/close`, { body: {} })
}

export function createFinanceAdjustment(payload) {
  return apiSend('/api/finance/adjustments', { body: payload })
}

export function fetchFinanceDailyLedger({ month, customerId = 0, date = '', section = '', unavailable = false, page = 1, pageSize = 20 } = {}) {
  const params = new URLSearchParams({ month: month || currentMonth(), group_by: 'order', page: String(page), page_size: String(pageSize) })
  if (Number(customerId) > 0) params.set('customer_id', String(customerId))
  if (date) params.set('date', date)
  if (section) params.set('section', section)
  if (unavailable) params.set('unavailable', 'true')
  return apiGet(`/api/finance/daily-ledger?${params.toString()}`)
}

export function fetchOrderReviews({month, q, status = 'all', page = 1, pageSize = 30}) {
  const filter = new URLSearchParams({status, page: String(page), page_size: String(pageSize)})
  if (month) filter.set('month', month)
  if (q?.trim()) filter.set('q', q.trim())
  return apiGet(`/api/finance/order-reviews?${filter}`)
}

export function submitOrderReview(body) {
  return apiSend('/api/finance/order-reviews', {body})
}
