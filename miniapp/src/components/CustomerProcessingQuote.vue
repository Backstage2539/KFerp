<script setup lang="ts">
import type {ProcessingQuote} from '../api/customerPortal'
defineProps<{quote?:ProcessingQuote}>()
</script>
<template>
  <view class="quote">
    <text>预计加工费</text>
    <template v-if="quote"><text>{{ quote.template_name }} V{{ quote.version_no }} · 已估合计 ¥{{ Number(quote.total_amount).toFixed(2) }}</text>
      <text v-for="(line,index) in quote.lines" :key="index">{{ line.fee_name }} · {{ line.base_quantity }} {{ line.billing_unit }} × ¥{{ Number(Number(line.unit_price).toFixed(4)) }} = ¥{{ Number(line.amount).toFixed(2) }}<text v-if="line.tier_min_quantity != null">（{{ line.tier_min_quantity }} {{ line.billing_unit }}起）</text></text>
      <text v-for="item in quote.pending" :key="item">待核定 · {{ item }}</text>
    </template>
    <text v-else>未记录报价</text>
  </view>
</template>
<style scoped>.quote{display:flex;flex-direction:column;gap:8rpx;padding:20rpx 0;font-size:25rpx}</style>
