import { defineStore } from 'pinia'
import type { WorkOrderProductPrefill } from '../utils/workOrderTypes'

export const useProcessingProductStartStore = defineStore('processing-product-start', {
  state: () => ({
    pending: null as { customerID: number; product: WorkOrderProductPrefill } | null,
  }),
  actions: {
    stage(customerID: number, product: WorkOrderProductPrefill) {
      this.pending = { customerID, product: { ...product } }
    },
    consume(customerID: number, requested: WorkOrderProductPrefill | null): boolean {
      const staged = this.pending
      this.clear()
      if (!staged || !requested || staged.customerID !== customerID) return false
      const { product } = staged
      return product.typeID === requested.typeID && product.versionID === requested.versionID &&
        product.productID === requested.productID && product.specID === requested.specID
    },
    clear() { this.pending = null },
  },
})
