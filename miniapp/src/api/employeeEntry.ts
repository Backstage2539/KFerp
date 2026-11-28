import { miniRequest, MiniRequestError, isUnauthorizedRequestError } from './client'
import type { EmployeeOrderForm } from './customerPortal'
import { employeeEntryCache } from '../utils/employeeEntryCache'

type Conditional = { revision: string; unchanged?: boolean }
type EntryFields = Partial<EmployeeOrderForm> & Conditional & { selected_revision?: string }

export async function readEntryPart<T extends Conditional>(token: string, path: string, verifiedCustomerID?: number): Promise<T> {
  try {
    return await employeeEntryCache.read<T>(token, path, known => {
      const suffix = known ? (path.includes('?') ? '&' : '?') + 'known_revision=' + encodeURIComponent(known) : ''
      return miniRequest<T>(path + suffix, { token })
    })
  } catch (err) {
    if (isUnauthorizedRequestError(err)) {
      employeeEntryCache.clear(token)
    } else if (verifiedCustomerID !== undefined && err instanceof MiniRequestError && err.statusCode === 404) {
      const customerParam = 'customer_id=' + verifiedCustomerID
      employeeEntryCache.invalidate(token, key => key.split('?')[1]?.split('&').includes(customerParam) === true)
    }
    throw err
  }
}

const root = '/api/mini/employee/order-entry/'
export function fetchEntryBase(token: string) {
  return readEntryPart<EntryFields>(token, root + 'base')
}
export function fetchEntryPriceTables(token: string, customer: number) {
  return readEntryPart<Pick<EntryFields, 'revision' | 'unchanged' | 'price_table_options' | 'selected_price_table_ids'>>(
    token, root + 'price-tables?customer_id=' + customer,
  )
}
function catalogPath(customer: number, selected: number[], preferred: number[]) {
  const ids = selected.length ? [...new Set(selected)].sort((a,b) => a-b) : preferred
  const key = selected.length ? 'selected_price_table_ids' : 'preferred_price_table_ids'
  return root + 'catalog?customer_id=' + customer + (ids.length ? '&' + key + '=' + ids.join(',') : '')
}
export function peekEntryCatalog(token: string, customer: number, selected: number[] = []) {
  return employeeEntryCache.peek<EntryFields>(token, catalogPath(customer, selected, []))
}
export async function fetchEntryCatalog(token: string, customer: number, selected: number[] = [], preferred: number[] = []) {
  const path = catalogPath(customer, selected, preferred)
  const result = await readEntryPart<EntryFields>(token, path, customer)
  const explicit = catalogPath(customer,result.selected_price_table_ids || [],[])
  if (result.selected_revision && explicit !== path && employeeEntryCache.peek(token, path) === result) {
    employeeEntryCache.remember(token, explicit, {...result, revision: result.selected_revision, catalog_updated:false})
  }
  return result
}
export function fetchEntryWarehouses(token: string, customer: number) {
  return readEntryPart<EntryFields>(token, root + 'warehouses?customer_id=' + customer, customer)
}
