<script setup lang="ts">
import type { PurchaseProcessingOptions, PurchaseProcessingSelection, PurchaseProcessingQuote } from '../api/customerPortal'
const props=defineProps<{ options:PurchaseProcessingOptions; selection?:PurchaseProcessingSelection; quote?:PurchaseProcessingQuote; purchased:number; disabled?:boolean }>()
const emit=defineEmits<{ change:[value:PurchaseProcessingSelection|undefined] }>()
function toggle(){
  if(props.selection){emit('change',undefined);return}
  const first=props.options.options.find(x=>x.grams===props.options.default_grams)||props.options.options[0]
  if(first) emit('change',{processed_units:1,target_variant_id:first.target_variant_id})
}
function quantity(event: Event) {
 const e = event as Event & { detail?: { value?: string } }
 const value = e.detail?.value ?? (e.target as HTMLInputElement | null)?.value
 if(props.selection) emit('change',{target_variant_id:props.selection.target_variant_id,processed_units:Number(value)})
}
</script>
<template>
  <view class="processing">
    <button type="button" :disabled="disabled" @tap="toggle">{{ selection ? '取消挂耳加工' : '其中部分制作挂耳' }}</button>
    <template v-if="selection">
      <text>用于加工的购买数量（共 {{ purchased }} 份）</text>
      <input type="number" :value="selection.processed_units" :disabled="disabled" @input="quantity" />
      <view><button v-for="s in options.options" :key="s.target_variant_id" size="mini" :disabled="disabled" @tap="emit('change',{ processed_units:selection.processed_units,target_variant_id:s.target_variant_id })">{{ s.grams }}g{{ selection.target_variant_id===s.target_variant_id ? ' ✓' : '' }}</button></view>
      <text v-if="options.label">标签要求　{{ options.label }}</text>
      <text v-if="quote">整豆 {{ quote.whole_units }} 袋，挂耳预计 {{ quote.bags }} 袋。预计加工费 ¥{{ quote.fee.toFixed(2) }}，按实际合格袋数结算。</text>
    </template>
  </view>
</template>
<style scoped>
.processing{display:flex;flex-direction:column;gap:12rpx}.processing button{margin:0}.processing input{border:1px solid #bccfc4;padding:12rpx}
</style>
