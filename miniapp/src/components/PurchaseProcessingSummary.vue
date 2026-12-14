<script setup lang="ts">
import type { PurchaseProcessingStatus } from '../api/customerPortal'
defineProps<{ s: PurchaseProcessingStatus }>()
</script>
<template>
  <view class="summary"><text>整豆交付 {{ s.whole }} 袋 · 加工投入 {{ s.input_grams }}g · 挂耳预计 {{ s.expected }} 袋，已完工 {{ s.qualified }} 袋</text><text>加工费预计 ¥{{ s.estimate.toFixed(2) }} · 已出账 ¥{{ s.billed.toFixed(2) }} · 已支付 ¥{{ s.paid.toFixed(2) }}</text></view>
</template>
<style scoped>
.summary { display: flex; flex-direction: column; gap: 4rpx; color: #355643; font-size: 26rpx; }
</style>
