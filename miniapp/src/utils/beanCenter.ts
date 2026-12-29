import type { Capability } from './capabilities'
import { customerDestinations } from './customerNavigation'

export const beanCenterPath = customerDestinations.beans.url
export function beanCards<T extends {name:string;version:string}>(rows:T[],q:string):T[]{const term=q.trim().toLowerCase();return rows.filter(row=>!term||`${row.name} ${row.version}`.toLowerCase().includes(term))}
export type CustomerTabKey='home'|'beans'|'orders'|'billing'|'mine'
type CustomerTab = { key: CustomerTabKey; label: string; url: string }

export function hasProcessingWithoutPrices(capabilities: Capability[], bound?: boolean): boolean {
  if (!capabilities.some(item => item.enabled && item.code === 'processing')) return false
  if (bound !== undefined) return !bound
  // Older servers imply ordering for stock dispatch even if no price list is assigned.
  return !capabilities.some(item => item.enabled && item.code === 'product_order' && !item.config?.required_by_fulfillment)
}

export function customerMainTabs(customer: boolean, capabilities: Capability[] = [], accountType = '', bound?: boolean): CustomerTab[] {
  if (accountType === 'employee') return []
  const tabs: CustomerTab[] = [{ key: 'home', ...customerDestinations.home }]
  if (!customer || !hasProcessingWithoutPrices(capabilities, bound)) {
    tabs.push({ key: 'beans', ...customerDestinations.beans })
  }
  if (customer) {
    tabs.push({ key: 'orders', ...customerDestinations.orders })
    if (capabilities.some(item => item.code === 'settlement' && item.enabled)) {
      tabs.push({ key: 'billing', ...customerDestinations.billing })
    }
  }
  tabs.push({ key: 'mine', ...customerDestinations.mine })
  return tabs
}
