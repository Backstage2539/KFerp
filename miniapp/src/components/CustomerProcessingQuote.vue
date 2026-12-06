<script setup lang="ts">
import { computed } from 'vue'
import type { ProcessingQuote } from '../api/customerPortal'

const props = defineProps<{ quote?: ProcessingQuote; splitMaterialFees?: boolean }>()
const materialFees = computed(() => (props.quote?.lines || []).filter(line => line.fee_type === 'material')
  .reduce((total, line) => total + Number(line.amount), 0))
const processingFees = computed(() => Number(props.quote?.total_amount || 0) - materialFees.value)
const showSplit = computed(() => props.splitMaterialFees || (props.quote?.lines || []).some(line => line.fee_type === 'material'))
</script>
<template>
  <view class="quote">
    <text>{{ showSplit ? '预计生产费用' : '预计加工费' }}</text>
    <template v-if="quote"><text>{{ quote.template_name }} V{{ quote.version_no }} · 已估合计 ¥{{ Number(quote.total_amount).toFixed(2) }}</text>
      <template v-if="showSplit">
        <text>预计加工费 ¥{{ processingFees.toFixed(2) }}</text>
        <text>预计厂供材料费 ¥{{ materialFees.toFixed(2) }}</text>
      </template>
      <text v-for="(line,index) in quote.lines" :key="index">{{ line.fee_name }} · {{ line.base_quantity }} {{ line.billing_unit }} × ¥{{ Number(Number(line.unit_price).toFixed(4)) }} = ¥{{ Number(line.amount).toFixed(2) }}<text v-if="line.tier_min_quantity != null">（{{ line.tier_min_quantity }} {{ line.billing_unit }}起）</text></text>
      <text v-for="item in quote.pending" :key="item">待核定 · {{ item }}</text>
    </template>
    <text v-else>未记录报价</text>
  </view>
</template>
<style scoped>.quote{display:flex;flex-direction:column;gap:8rpx;padding:20rpx 0;font-size:25rpx}</style>
