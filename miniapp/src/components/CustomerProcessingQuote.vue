<script setup lang="ts">
import { computed } from 'vue'
import type { ProcessingQuote } from '../api/customerPortal'

const props = defineProps<{ quote?: ProcessingQuote; splitMaterialFees?: boolean; dynamic?: boolean; locked?: boolean }>()
const showBoxAllocation = computed(() => props.dynamic && props.quote?.lines?.some(line => line.billing_unit === '盒'))
const materialFees = computed(() => (props.quote?.lines || []).filter(line => line.fee_type === 'material')
  .reduce((total, line) => total + Number(line.amount), 0))
const processingFees = computed(() => Number(props.quote?.total_amount || 0) - materialFees.value)
const showSplit = computed(() => props.splitMaterialFees || (props.quote?.lines || []).some(line => line.fee_type === 'material'))
</script>
<template>
  <view class="quote">
    <text v-if="locked">已锁价 · 按提交时的计费模板核算</text>
    <text>{{ showSplit ? '预计生产费用' : '预计加工费' }}</text>
    <template v-if="quote"><text>{{ quote.template_name }} V{{ quote.version_no }} · 已估合计 ¥{{ Number(quote.total_amount).toFixed(2) }}</text>
      <template v-if="showSplit && !dynamic">
        <text>预计加工费 ¥{{ processingFees.toFixed(2) }}</text>
        <text>预计厂供材料费 ¥{{ materialFees.toFixed(2) }}</text>
      </template>
      <text v-for="(line,index) in quote.lines" :key="index">{{ line.fee_name }} · {{ line.base_quantity }} {{ line.billing_unit }} × ¥{{ Number(Number(line.unit_price).toFixed(4)) }} = ¥{{ Number(line.amount).toFixed(2) }}<text v-if="line.tier_min_quantity != null">（{{ line.tier_min_quantity }} {{ line.billing_unit }}起）</text></text>
      <text v-if="showBoxAllocation" class="allocation">如按组合价计费，现有袋装成品按装盒单价、新制袋按制袋和装盒组合价分摊。分摊数量只用于计费。</text>
      <text v-for="item in quote.pending" :key="item">待核定 · {{ item }}</text>
    </template>
    <text v-else>未记录报价</text>
  </view>
</template>
<style scoped>.allocation{font-size:24rpx;color:#546b61;line-height:1.55}.quote{display:flex;flex-direction:column;gap:8rpx;padding:20rpx 0;font-size:25rpx}</style>
