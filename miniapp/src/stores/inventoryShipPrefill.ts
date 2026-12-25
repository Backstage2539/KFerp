import { defineStore } from 'pinia'
import { createDirectShipDraftLine, type DirectShipDraftLine } from '../utils/directShipDraft'

export type InventoryShipSelection = {
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g?: number
  product_name: string
  spec_label: string
  inventory_unit: string
  available_qty: number
  image_url?: string
  source_entitlement_id?: number
  order_no?: string
}

export const useInventoryShipPrefillStore = defineStore('inventory-ship-prefill', {
  state: () => ({ pending: null as { customerID: number; item: InventoryShipSelection } | null }),
  actions: {
    stage(customerID: number, item: InventoryShipSelection) {
      this.pending = customerID > 0 && item.product_id > 0 ? { customerID, item: { ...item } } : null
    },
    consume(customerID: number) {
      const current = this.pending
      this.clear()
      return current?.customerID === customerID ? current.item : null
    },
    clear() { this.pending = null },
  },
})

export function inventoryDispatchLine(item: InventoryShipSelection): DirectShipDraftLine {
  return {
    ...createDirectShipDraftLine(),
    product_id: item.product_id,
    bom_spec_id: item.bom_spec_id,
    bom_variant_id: item.bom_variant_id,
    spec_g: item.bom_spec_id ? 0 : Number(item.spec_g || 0),
    product_name: item.product_name,
    spec_label: item.spec_label,
    inventory_unit: item.inventory_unit,
    qty: 0,
  }
}

export function inventoryDispatchRemaining(available: number, requested: number): number | null {
  return Number.isSafeInteger(requested) && requested > 0 && requested <= available
    ? available - requested
    : null
}
