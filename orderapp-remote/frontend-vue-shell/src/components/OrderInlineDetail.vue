<template>
  <section :id="`inline-order-${row.id}`" class="inline-detail" :aria-label="`${row.order_no} 极简详情`" :aria-busy="state.loading">
    <p v-if="state.loading" role="status" class="muted">正在加载订单明细…</p>
    <div v-else-if="state.error" role="alert" class="inline-detail-error">
      <span>{{ state.error }}</span><button class="secondary" type="button" @click="$emit('retry')">重试</button>
    </div>
    <template v-else-if="detail">
      <div v-if="isCustomerStockOrder(row) || isCustomerStockOrder(detail)" class="inline-recipient">留厂库存 · 无需发货</div>
      <div v-else class="inline-recipient">
        <span>收件人：<strong>{{ detail.receiver_name || '未填写' }}</strong></span>
        <span>电话：{{ detail.receiver_phone || '未填写' }}</span>
        <span class="address">收件地址：{{ detail.receiver_address || '未填写' }}</span>
      </div>
      <table class="inline-items">
        <thead><tr><th>商品</th><th>规格</th><th>数量</th><th class="money-cell">单价</th><th class="money-cell">小计</th></tr></thead>
        <tbody>
          <tr v-for="item in inlineOrderItems(detail)" :key="item.key">
            <td>
              <strong>{{ item.name }}</strong>
              <OrderItemWeights :item="item.weightSnapshot" />
              <p v-if="!customerView && item.note" class="inline-note">{{ item.note }}</p>
            </td>
            <td>{{ item.spec }}</td>
            <td data-label="数量">{{ item.quantity }}</td>
            <td class="money-cell" data-label="单价">{{ item.price }}</td>
            <td class="money-cell" data-label="小计">{{ item.subtotal }}</td>
          </tr>
          <tr v-if="!detail.items?.length"><td colspan="5" class="muted">暂无商品明细</td></tr>
        </tbody>
      </table>
      <div class="inline-totals">
        <slot v-if="!customerView" />
        <span v-for="line in totals" :key="line.label" :class="{ emphasized: line.emphasized }">{{ line.label }}：{{ line.value }}</span>
      </div>
      <p v-if="!customerView" class="inline-note order-note"><span>订单备注：</span>{{ detail.notes || '—' }}</p>
    </template>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { isCustomerStockOrder } from '../lib/customer-stock-entry.js'
import { inlineOrderItems, inlineOrderTotals } from '../lib/order-list-inline.js'
import OrderItemWeights from './OrderItemWeights.vue'

const props = defineProps({
  row: { type: Object, required: true },
  state: { type: Object, required: true },
  customerView: Boolean,
})
defineEmits(['retry'])
const detail = computed(() => props.state.detail)
const totals = computed(() => {
  const order = detail.value
  if (!props.customerView) return inlineOrderTotals(order)
  // Keep customer totals, without exposing internal freight costs or notes.
  const finalCents = order.freight?.final_receivable_cents
  return inlineOrderTotals({
    shipping_amount: finalCents == null ? order.shipping_amount : finalCents / 100,
    grand_total: finalCents == null ? order.grand_total : Number(order.grand_total || 0) - Number(order.shipping_amount || 0) + finalCents / 100,
    other_fee: order.other_fee,
    discount_amount: order.discount_amount,
  })
})
</script>

<style scoped>
.inline-detail { width: min(100%, calc(100vw - 100px)); box-sizing: border-box; position: sticky; left: 0; padding: 12px 16px; border-left: 3px solid #26734d; color: #273b32; white-space: normal; }
.inline-recipient { display: flex; flex-wrap: wrap; gap: 6px 20px; padding: 4px 8px 10px; line-height: 1.5; font-size: 13px; overflow-wrap: anywhere; border-bottom: 1px solid #dde5df; }
.address { flex: 1 1 260px; white-space: pre-wrap; }
table.inline-items { min-width: 0; width: 100%; border-collapse: collapse; table-layout: fixed; }
.inline-items th, .inline-items td { padding: 8px; text-align: left; vertical-align: top; border-bottom: 1px solid #dde5df; }
.inline-items th { position: static; background: transparent; font-size: 12px; color: #6b736d; font-weight: 500; }
.inline-items th:first-child { width: 38%; }
.inline-items th:nth-child(2) { width: 23%; }
.inline-items th:nth-child(3) { width: 13%; }
.inline-items td { overflow-wrap: anywhere; font-size: 13px; }
.inline-items .money-cell { text-align: right; }
.inline-note { white-space: pre-wrap; overflow-wrap: anywhere; margin: 4px 0 0; color: #626b65; font-size: 12px; }
.order-note { margin: 8px 8px 0; }
.inline-totals { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px 22px; padding: 12px 8px 0; font-size: 13px; overflow-wrap: anywhere; }
.inline-totals .emphasized { font-weight: 700; color: #205a3a; }
.inline-detail-error { display: flex; gap: 12px; align-items: center; color: #9f3030; }
@media (max-width: 700px) {
  .inline-detail { padding: 8px; }
  .inline-recipient { padding: 4px 4px 8px; }
  table.inline-items, .inline-items tbody { display: block; }
  .inline-items thead { display: none; }
  .inline-items tbody tr { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); padding: 8px 0; border-bottom: 1px solid #dde5df; }
  .inline-items td { border: 0; padding: 3px 4px; }
  .inline-items td:nth-child(-n+2) { grid-column: 1 / -1; }
  .inline-items td[data-label]::before { content: attr(data-label); display: block; color: #68716b; font-size: 11px; margin-bottom: 2px; }
  .inline-totals { justify-content: flex-start; gap: 6px 12px; }
}
</style>
