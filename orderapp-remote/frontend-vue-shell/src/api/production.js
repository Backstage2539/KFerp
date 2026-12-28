import { apiGet, apiSend } from './client'
import { productionCustomerPath } from '../lib/production-customer.js'

export async function fetchRunningProduction(customerID = 0) {
  return apiGet(productionCustomerPath('/api/produce/running', customerID))
}

export async function finishRunningProduction(payload) {
  return apiSend('/api/produce/running/finish', { body: payload })
}

export async function cancelRunningProduction(id) {
  return apiSend('/api/produce/running/cancel', { body: { id } })
}

export async function fetchProductionWorkstationOverview(params = {}) {
  const query = new URLSearchParams()
  if (params.customer_id) query.set('customer_id', String(params.customer_id))
  if (params.limit) query.set('limit', String(params.limit))
  if (params.scope) query.set('scope', String(params.scope))
  const suffix = query.toString()
  return apiGet(`/api/production/workstation-overview${suffix ? `?${suffix}` : ''}`)
}

export async function assignProductionSchedule(payload) {
  return apiSend('/api/production-schedule/assign', { body: payload })
}

export async function runProductionTaskAction(endpoint, payload = {}) {
  return apiSend(endpoint, { body: payload })
}
