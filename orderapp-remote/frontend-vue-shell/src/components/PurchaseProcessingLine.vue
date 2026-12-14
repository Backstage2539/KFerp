<template>
  <div class="processing-line">
    <span>购入 {{ line.purchased }} 袋 × ¥{{ money(line.unit_price) }}，熟豆货款 ¥{{ money(line.goods) }}</span>
    <span>送加工 {{ line.processed }} 袋，整豆交付 {{ line.whole }} 袋。{{ line.grams }}g 挂耳预计 {{ line.expected }} 袋<span v-if="line.qualified != null">，已完工 {{ line.qualified }} 袋</span></span>
    <span v-if="showFees">预计加工费 ¥{{ money(line.estimate) }}，本行预计合计 ¥{{ money(line.goods + line.estimate) }}</span>
    <span v-if="showFees && line.billed != null">加工费已出账 ¥{{ money(line.billed) }}，已收 ¥{{ money(line.paid) }}</span>
  </div>
</template>
<script setup>
defineProps({ showFees: {type: Boolean, default: true}, line: { type: Object, required: true } })
const money = value => Number(value).toFixed(2)
</script>
<style scoped>.processing-line { display: grid; gap: .2rem; grid-column: 1/-1; font-size: .9rem; }</style>
