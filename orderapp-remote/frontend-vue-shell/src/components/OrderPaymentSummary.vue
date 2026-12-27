<script setup>
import { computed } from 'vue'
import { listBillingPayment } from '../lib/order-row-state.js'
import { paymentReview, yuan } from '../lib/order-finance-review.js'
const props = defineProps({ order: { type: Object, required: true } })
const billing = computed(() => listBillingPayment(props.order))
const review = computed(() => paymentReview(props.order))
</script>
<template>
  <div v-if="!order.is_void" class="payment-summary">
    <span v-if="order.settlement_reason === 'free_sample'" class="paid">无需收款</span>
    <span v-else-if="billing" :class="billing.label === '已结账' ? 'paid' : billing.rowClass ? 'pending' : 'amount'">{{ billing.label }}</span>
    <span v-if="order.finance_review" :class="review.checked ? 'paid' : 'pending'">财务{{ review.label }}</span>
    <span v-if="review.actual !== null" class="amount">实收 {{ yuan(review.actual) }}</span>
    <span v-else-if="!billing && order.settlement_reason !== 'free_sample'" class="pending">实收待核对</span>
    <span v-if="review.balance" :class="review.balance === '已结清' ? 'paid' : 'pending'">{{ review.balance }}</span>
    <span v-if="order.finance_review?.adjusted" class="paid">已登记结账后调整</span>
    <span v-if="review.pendingCorrection" class="pending">更正待处理</span>
    <span v-if="order.finance_review?.edit_followup_count > 0" class="pending">业务待办 {{ order.finance_review.edit_followup_count }}</span>
  </div>
</template>
<style scoped>
.payment-summary { display:flex; flex-wrap:wrap; gap:5px; margin-top:5px; font-size:12px; }
.payment-summary span { padding:3px 7px; border-radius:5px; font-weight:550; }
.paid{background:#e6f5eb;color:#14613d}.pending{background:#fdf2df;color:#83520c}.amount{background:#f0f3f6;color:#3c4e59}
</style>
