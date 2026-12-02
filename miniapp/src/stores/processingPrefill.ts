import { defineStore } from 'pinia'
import type { ProcessingStockPrefill } from '../utils/processingStockRoute'
import {
  normalizeProcessingPrefillItems,
  type ProcessingPrefillItem,
} from '../utils/customerInventory'

export const useProcessingPrefillStore = defineStore('processingPrefill', {
  state: () => ({
    customerID: 0,
    items: [] as ProcessingPrefillItem[],
    stockSource: null as ProcessingStockPrefill | null,
  }),
  actions: {
    stage(customerID: number, items: Array<Partial<ProcessingPrefillItem>>) {
      const expectedCustomerID = Math.max(0, Number(customerID || 0))
      if (expectedCustomerID <= 0) {
        this.clear()
        return
      }
      this.customerID = expectedCustomerID
      this.items = normalizeProcessingPrefillItems(items)
      this.stockSource = null
    },
    stageSource(customerID: number, stock: ProcessingStockPrefill) {
      this.stage(customerID, [])
      if (this.customerID > 0) this.stockSource = stock
    },
    consumeSource(customerID: number): ProcessingStockPrefill | null {
      if (!this.stockSource) return null
      const stock = this.customerID > 0 && this.customerID === Number(customerID) ? this.stockSource : null
      this.clear()
      return stock
    },
    consume(customerID: number): ProcessingPrefillItem[] {
      const expectedCustomerID = Math.max(0, Number(customerID || 0))
      const matchesCustomer = expectedCustomerID > 0 && this.customerID > 0 && this.customerID === expectedCustomerID
      const items = matchesCustomer ? this.items.slice() : []
      this.clear()
      return items
    },
    clear() {
      this.customerID = 0
      this.items = []
      this.stockSource = null
    },
  },
})
