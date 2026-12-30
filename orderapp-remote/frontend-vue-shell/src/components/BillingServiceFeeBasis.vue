<template>
  <div class="fee-basis">
    <strong>{{ basisTitle }}</strong>
    <span v-if="!current && !manual && !fee.settings_revision && !fee.per_package_fee_cents">记录金额 ¥{{ money(fee.service_fee_cents) }}</span>
    <span v-else-if="current || !fee.per_package_fee_cents">每单固定费 ¥{{ money(fee.fixed_fee_cents) }}</span>
    <span v-else>固定费 ¥{{ money(fee.fixed_fee_cents) }} + 商品数量 {{ fee.package_qty }} 份 × ¥{{ money(fee.per_package_fee_cents) }}/份 = ¥{{ money(fee.calculated_service_fee_cents) }}</span>
    <strong v-if="manual || fee.calculated_service_fee_cents !== fee.service_fee_cents">调整后 ¥{{ money(fee.service_fee_cents) }}</strong>
    <strong v-if="mode !== 'issued' && line.receivable_cents != null && line.receivable_cents !== fee.service_fee_cents">当前应收 ¥{{ money(line.receivable_cents) }}</strong>
    <span v-if="mode !== 'issued' && current">确认出账前随设置更新</span>
    <span v-else-if="mode !== 'issued' && !manual" class="review">请核对原单和履约设置</span>
    <slot />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { moneyFromCents as money } from '../lib/customer-billing.js'
import { fulfillmentBusinessLabel as businessLabel } from '../lib/fulfillment-operations.js'

const props = defineProps({
  mode: { type: String, required: true },
  line: { type: Object, required: true },
  fee: { type: Object, required: true },
})
const current = computed(() => props.fee.pricing_source === 'current')
const manual = computed(() => props.fee.pricing_source === 'manual')
const basisTitle = computed(() => {
  const { fee, mode } = props
  const parts = [businessLabel(fee.mode)]
  let label = mode === 'issued' ? '出账时履约设置' : '现行履约设置'
  if (manual.value) {
    parts.unshift('人工调整')
    label = '参考履约设置'
  } else if (!current.value) {
    parts.unshift(fee.settings_revision || fee.per_package_fee_cents ? '原单计价' : '历史金额')
    label = '原履约设置'
  }
  if (fee.settings_revision) parts.push(label + ' V' + fee.settings_revision)
  else if (current.value) parts.push(label)
  if (fee.defaults_revision) parts.push('共享默认 V' + fee.defaults_revision)
  return parts.join(' · ')
})
</script>

<style scoped>
strong { color: #204d3c; }
.review { color: #95501b; }
</style>
