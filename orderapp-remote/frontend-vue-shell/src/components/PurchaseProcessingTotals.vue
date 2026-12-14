<template>
  <p v-if="totals">商品货款 ¥{{ totals.goods.toFixed(2) }} ＋ 预计挂耳加工费 ¥{{ totals.estimate.toFixed(2) }} ＝ <strong>预计合计 ¥{{ totals.total.toFixed(2) }}</strong>（货款与加工费）</p>
</template>
<script setup>
defineProps({ totals: Object })
</script>
