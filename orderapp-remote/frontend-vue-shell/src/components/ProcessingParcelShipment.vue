<template>
  <section class="parcel-panel" aria-label="登记包裹实发">
    <header><h3>{{ order.order_no }} · 登记本次实发</h3><button type="button" @click="$emit('close')">关闭</button></header>
    <form @submit.prevent="ship">
      <label>本包裹快递公司
        <select v-model.number="carrier" :disabled="busy" required>
          <option :value="0" disabled>请选择快递公司</option>
          <option v-for="company in carriers" :key="company.id" :value="company.id">{{ company.name }}</option>
        </select>
      </label>
      <label>本次运单号 <input v-model.trim="tracking" maxlength="96" required :disabled="busy" /></label>
      <div v-for="line in rows" :key="line.order_item_id" class="parcel-line">
        <label>{{ line.name }}<span v-if="line.spec"> · 规格 {{ line.spec }}</span> · 本次实发（{{ line.unit }}）
          <input v-model.number="qty[line.order_item_id]" type="number" min="0" :max="line.available" step="1" :disabled="busy || !line.available" />
        </label>
        <small>订单 {{ line.ordered }} · 已发 {{ line.shipped }} · 实物可发 {{ line.available }}</small>
      </div>
      <p v-if="!busy && !rows.length">当前订单没有库存代发明细。</p>
      <p v-if="message" role="status">{{ message }}</p>
      <button class="primary" type="submit" :disabled="busy || !valid">确认本次实发</button>
    </form>
  </section>
</template>
<script setup>
import { computed,ref,watch } from 'vue'
import { apiGet,apiSend } from '../api/client'
const props=defineProps({customerId:{type:Number,required:true},order:{type:Object,required:true}})
const emit=defineEmits(['close','shipped'])
const path=computed(()=>`/api/customer-fulfillment/${props.customerId}/orders/${props.order.id}/parcel-shipments`)
const carriers=ref([]),carrier=ref(0)
const tracking=ref(''), qty=ref({}), rows=ref([]), busy=ref(false), message=ref('')
const items=computed(()=>rows.value.filter(r=>Number(qty.value[r.order_item_id])>0).map(r=>({order_item_id:r.order_item_id,qty:qty.value[r.order_item_id]})))
const valid=computed(()=>carrier.value>0 && tracking.value && items.value.length && rows.value.every(r=>{const v=Number(qty.value[r.order_item_id] || 0);return Number.isSafeInteger(v) && v>=0 && v<=r.available}))
async function load(url) {
  const result=await apiGet(url)
  if(path.value===url) {
   rows.value=result.rows || []
   carriers.value=(result.carriers || []).filter(c=>c.active)
   const existing=Number(rows.value[0]?.carrier_id || 0)
   if(!carrier.value && carriers.value.some(c=>c.id===existing)) carrier.value=existing
  }
}
watch(path,async url=>{
  rows.value=[]; qty.value={}; carrier.value=0; carriers.value=[]; tracking.value=''; message.value=''; busy.value=true
  try {await load(url)} catch(e){if(path.value===url) message.value=e.message}
  finally {if(path.value===url) busy.value=false}
},{immediate:true})
async function ship() {
  if(busy.value || !valid.value) return
  const url=path.value;busy.value=true;message.value=''
  try {
    const p=await apiSend(url,{body:{carrier_id:carrier.value,tracking_no:tracking.value,items:items.value}})
    if(path.value!==url)return
    qty.value={};tracking.value='';message.value=p.complete?'本单已全部发货。':'本次包裹已登记，剩余数量可继续分批发货。'
    emit('shipped');await load(url)
  } catch(e){if(path.value===url)message.value=e.message}
  finally{if(path.value===url)busy.value=false}
}
</script>
<style scoped>
.parcel-panel{padding:16px;border:1px solid #d0d9df;border-radius:8px;margin:12px 0}.parcel-panel header{display:flex;align-items:center;justify-content:space-between}.parcel-panel form,.parcel-line{display:grid;gap:8px}.parcel-line{margin:8px 0}.parcel-panel input{max-width:180px;margin-left:5px}.parcel-panel button{justify-self:start}
</style>
