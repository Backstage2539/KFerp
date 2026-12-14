<template>
  <div class="purchase-processing">
    <label><input type="checkbox" :checked="!!row.purchase_processing" @change="toggle($event.target.checked)" />其中部分制作挂耳</label>
    <template v-if="row.purchase_processing">
      <label>加工数量（袋）<input v-model.number="row.purchase_processing.processed_units" type="number" min="1" :max="row.qty" step="1" /></label>
      <label>挂耳规格<select v-model.number="row.purchase_processing.target_variant_id"><option v-for="s in options.options" :value="s.target_variant_id" :key="s.target_variant_id">{{ s.grams }}g / 袋</option></select></label>
      <span v-if="options.label">标签要求　{{ options.label }}</span>
      <span v-if="error" role="alert">{{ error }}</span>
      <template v-else-if="line"><PurchaseProcessingLine :line="line" /><small>加工费按实际合格袋数结算</small></template>
      <span v-else>正在试算加工数量和费用…</span>
    </template>
  </div>
</template>
<script setup>
import PurchaseProcessingLine from './PurchaseProcessingLine.vue'
import { draftProcessingLine } from '../lib/purchase-processing-display'
import {computed,ref,watch} from 'vue'
import {apiSend} from '../api/client'
const props=defineProps({ goods:{type:Number,required:true},row:{type:Object,required:true},customerId:{type:Number,required:true},options:{type:Object,required:true} })
const quote=ref(null),error=ref('')
const emit = defineEmits(['quote'])
const line = computed(() => draftProcessingLine(props.row, props.goods, quote.value))
watch(quote, value => emit('quote', value), { flush: 'sync' })
function toggle(on){
  const s=props.options.options.find(o=>o.grams===props.options.default_grams)||props.options.options[0]
  props.row.processing_cancelled=!on
  props.row.purchase_processing=on?{ processed_units:1,target_variant_id:s.target_variant_id }:undefined
}
watch(()=>[props.customerId,props.row.product_id,props.row.bom_spec_id,props.row.bom_variant_id,props.row.qty,props.row.purchase_processing?.processed_units,props.row.purchase_processing?.target_variant_id],(_,old,cleanup)=>{
  let current=true
  const selection=props.row.purchase_processing
  quote.value=null;error.value=''
  if (!selection) return
  const frozen=props.row.processing_quote
  if (frozen && props.row.qty-selection.processed_units===frozen.whole_units &&
      selection.processed_units*frozen.route.source_grams===frozen.input_grams &&
      selection.target_variant_id===frozen.route.bom_variant_id) {
    quote.value=frozen
    selection.quote_token=frozen.token
    return
  }
  selection.quote_token=''
  if(!props.options.options.some(s=>s.target_variant_id===selection.target_variant_id)){toggle(false);return}
  const timer=setTimeout(async()=>{
    try {
      const q=await apiSend('/api/order/purchase-processing/quote',{method:'POST',body:{customer_id:props.customerId,product_id:props.row.product_id,bom_spec_id:props.row.bom_spec_id,bom_variant_id:props.row.bom_variant_id,purchased_units:props.row.qty,processed_units:selection.processed_units,target_variant_id:selection.target_variant_id}})
      if(current){quote.value=q;selection.quote_token=q.token}
    } catch(e){if(current)error.value=e.message||'加工试算失败'}
  },180)
  cleanup(()=>{current=false;clearTimeout(timer)})
},{immediate:true})
</script>
<style scoped>.purchase-processing{grid-column:1/-1;display:flex;align-items:center;gap:12px;flex-wrap:wrap}.purchase-processing label{display:flex;align-items:center;gap:6px}.purchase-processing input[type=number]{width:70px}</style>
