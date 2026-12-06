<template>
  <section class="processing-quote">
    <h4>{{ quote?.lines?.some(line => line.fee_type === 'material') ? '预计生产费用' : '预计加工费' }}</h4>
    <template v-if="quote">
      <p>{{ quote.template_name }} · V{{ quote.version_no }} · 已估合计 ¥{{ Number(quote.total_amount).toFixed(2) }}</p>
      <p v-for="(line,index) in quote.lines" :key="index">{{ line.fee_name }} · {{ line.base_quantity }} {{ line.billing_unit }} × ¥{{ Number(Number(line.unit_price).toFixed(4)) }} = ¥{{ Number(line.amount).toFixed(2) }}<span v-if="line.tier_min_quantity != null">（{{ line.tier_min_quantity }} {{ line.billing_unit }}起）</span></p>
      <p v-for="item in quote.pending" :key="item">待核定 · {{ item }}</p>
    </template>
    <p v-else>未记录报价</p>
  </section>
</template>
<script setup>
defineProps({quote:{type:Object,default:null}})
</script>
