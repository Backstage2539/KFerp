<template>
  <section class="processing-quote">
    <h4><span v-if="locked">已锁价 · </span>{{ quote?.lines?.some(line => line.fee_type === 'material') ? '预计生产费用' : '预计加工费' }}</h4>
    <template v-if="quote">
      <p>{{ quote.template_name }} · V{{ quote.version_no }} · 已估合计 ¥{{ Number(quote.total_amount).toFixed(2) }}</p>
      <p v-for="(line,index) in quote.lines" :key="index">{{ line.fee_name }} · {{ line.base_quantity }} {{ line.billing_unit }} × ¥{{ Number(Number(line.unit_price).toFixed(4)) }} = ¥{{ Number(line.amount).toFixed(2) }}<span v-if="line.tier_min_quantity != null">（{{ line.tier_min_quantity }} {{ line.billing_unit }}起）</span></p>
      <p v-if="dynamic && quote.lines?.some(line => line.billing_unit === '盒')" class="allocation">如按组合价计费，现有袋装成品按装盒单价、新制袋按制袋和装盒组合价分摊。分摊数量只用于计费。</p>
      <p v-for="item in quote.pending" :key="item">待核定 · {{ item }}</p>
    </template>
    <p v-else>未记录报价</p>
  </section>
</template>
<script setup>
defineProps({locked:Boolean,dynamic:Boolean,quote:{type:Object,default:null}})
</script>

<style scoped>
.processing-quote{padding:16px;border:1px solid #cee0d5;border-radius:12px;background:#f6faf8;margin:12px 0;color:#234a39}
.processing-quote h4{margin:0 0 10px}.processing-quote p{line-height:1.6;overflow-wrap:anywhere;font-variant-numeric:tabular-nums}
.processing-quote .allocation{font-size:13px;color:#55695e}
</style>
