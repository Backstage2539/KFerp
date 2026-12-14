<script setup lang="ts">
import {ref,watch} from 'vue'
import PurchaseProcessingChoice from './PurchaseProcessingChoice.vue'
import {quoteEmployeePurchaseProcessing,type EmployeeOrderDraftItem,type PurchaseProcessingOptions,type PurchaseProcessingSelection} from '../api/customerPortal'
const props=defineProps<{item:EmployeeOrderDraftItem;options:PurchaseProcessingOptions;customerId:number;token:string}>()
const error=ref('')
function change(value:PurchaseProcessingSelection|undefined){props.item.processing_cancelled=!value;props.item.purchase_processing=value}
watch(()=>[props.customerId,props.item.product_id,props.item.bom_spec_id,props.item.bom_variant_id,props.item.qty,props.item.purchase_processing?.processed_units,props.item.purchase_processing?.target_variant_id],(_,old,cleanup)=>{
 const item=props.item,selection=item.purchase_processing
 item.processing_quote=undefined;error.value=''
 if(!selection)return
 selection.quote_token=''
 if(!props.options.options.some(s=>s.target_variant_id===selection.target_variant_id)){change(undefined);return}
 let current=true
 const timer=setTimeout(async()=>{
 try{
 const q=await quoteEmployeePurchaseProcessing(props.token,{customer_id:props.customerId,product_id:item.product_id,bom_spec_id:item.bom_spec_id,bom_variant_id:item.bom_variant_id,purchased_units:item.qty,processed_units:selection.processed_units,target_variant_id:selection.target_variant_id})
 if(current){item.processing_quote=q;selection.quote_token=q.token}
 }catch(e){if(current)error.value=e instanceof Error?e.message:'加工试算失败'}
 },180)
 cleanup(()=>{current=false;clearTimeout(timer)})
},{immediate:true})
</script>
<template><PurchaseProcessingChoice :options="options" :selection="item.purchase_processing" :purchased="Number(item.qty)" :quote="item.processing_quote" @change="change" /><text v-if="error">{{ error }}</text></template>
