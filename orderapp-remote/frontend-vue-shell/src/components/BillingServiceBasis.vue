<template>
  <div v-if="line.service_fee" class="fee-basis">
    <strong>原单计价 · {{ businessLabel(line.service_fee.mode) }} · 履约设置 V{{ line.service_fee.settings_revision }}</strong>
    <span v-if="!line.service_fee.per_package_fee_cents">每单固定费 ¥{{ moneyFromCents(line.service_fee.fixed_fee_cents) }}</span>
    <span v-else>固定费 ¥{{ moneyFromCents(line.service_fee.fixed_fee_cents) }} + 商品数量 {{ line.service_fee.package_qty }} 份 × ¥{{ moneyFromCents(line.service_fee.per_package_fee_cents) }}/份 = ¥{{ moneyFromCents(line.service_fee.calculated_service_fee_cents) }}</span>
    <strong v-if="line.service_fee.calculated_service_fee_cents !== line.service_fee.service_fee_cents">调整后 ¥{{ moneyFromCents(line.service_fee.service_fee_cents) }}</strong>
    <strong v-if="line.receivable_cents != null && line.receivable_cents !== line.service_fee.service_fee_cents">当前应收 ¥{{ moneyFromCents(line.receivable_cents) }}</strong>
    <span v-if="line.description && line.description !== label">{{ line.description }}</span>
  </div>
  <div v-else-if="line.charge_type === 'direct_ship_service'" class="fee-basis">原单未记录计费依据</div>
</template>

<script setup>
import { moneyFromCents } from '../lib/customer-billing.js'
import { fulfillmentBusinessLabel as businessLabel } from '../lib/fulfillment-operations.js'

defineProps({ line: { type: Object, required: true }, label: String })
</script>

<style scoped>
.fee-basis { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 16px; color: #526574; font-size: 13px; }
.fee-basis strong { color: #204d3c; }
</style>
