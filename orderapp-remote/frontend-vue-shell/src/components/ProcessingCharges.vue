<script setup>
import { computed, ref, watch } from 'vue'
import { apiGet } from '../api/client'
import { downloadCustomerFile } from '../api/customer-account'
import { historyPath } from '../lib/processing-history'

const props = defineProps({customerId: Number, customerPortal: Boolean, requestNo: String, estimate: Number})
const charges = ref(null), error = ref(''), loading = ref(false)
const money = cents => (cents / 100).toFixed(2)
const difference = computed(() => charges.value.net_cents - Math.round(props.estimate * 100))
const balance = computed(() => charges.value.net_cents - charges.value.received_cents)
const path = (part, filters) => historyPath(props.customerId, props.customerPortal, part, filters)
watch(() => [props.customerId, props.customerPortal, props.requestNo], async (_, __, invalidate) => {
 let active = true
 invalidate(() => { active = false })
 charges.value = null
 error.value = ''
 loading.value = true
 try {
   const result = await apiGet(path('charges', {request_no: props.requestNo}))
   if (active) charges.value = result
 } catch (e) { if (active) error.value = e.message || '加工费用读取失败' }
 finally { if (active) loading.value = false }
}, {immediate:true})
async function download(id) {
 try {await downloadCustomerFile(path('bill/' + id + '.pdf'))}
 catch (e) {error.value = e.message || '账单下载失败'}
}
</script>
<template>
 <section class="processing-charges">
   <h4>{{requestNo ? '实际加工费' : '累计费用'}}</h4>
   <p v-if="loading" role="status">正在读取加工账单…</p>
   <p v-if="error" role="alert">{{error}}</p>
   <template v-if="charges">
     <template v-if="requestNo">
       <template v-if="charges.bills.length">
         <p><strong>¥{{money(charges.net_cents)}}</strong> · 已出账，含冲销</p>
         <p v-if="estimate != null">{{difference === 0 ? '与预估一致' : (difference < 0 ? '比预估少 ¥' : '比预估多 ¥') + money(Math.abs(difference))}}</p>
         <article v-for="bill in charges.bills" :key="bill.id">
           <header><b>{{bill.number}}</b><span>{{bill.status}} · 本申请 ¥{{money(bill.amount_cents)}}</span><button type="button" @click="download(bill.id)">下载账单 PDF</button></header>
           <p v-for="(line,i) in bill.lines" :key="i">{{line.work_order || '工单未记录'}} · {{line.service}} · {{line.quantity}} {{line.unit || '单位未记录'}} · 单价 ¥{{line.unit_price}}<span v-if="line.tier_min_quantity != null">（{{line.tier_min_quantity}} {{line.unit}}起）</span> · 金额 ¥{{money(line.amount_cents)}}</p>
         </article>
       </template>
       <p v-else>正式加工费待出账</p>
     </template>
     <dl v-else><div><dt>加工已出账净额</dt><dd>¥{{money(charges.net_cents)}}</dd></div><div><dt>加工已收</dt><dd>¥{{money(charges.received_cents)}}</dd></div><div><dt>{{balance < 0 ? '加工应退' : '加工待收'}}</dt><dd>¥{{money(Math.abs(balance))}}</dd></div><div><dt>代发服务费</dt><dd>¥{{money(charges.direct_ship_cents)}}</dd></div><div><dt>已核定客户运费</dt><dd>¥{{money(charges.freight_cents)}}</dd></div></dl>
   </template>
 </section>
</template>
<style scoped>
.processing-charges{border:1px solid #d8e4dc;border-radius:8px;background:#fff;padding:14px;margin:12px 0}.processing-charges h4,.processing-charges dl,.processing-charges dd{margin:0}.processing-charges dl,.processing-charges header{display:flex;gap:10px 24px;flex-wrap:wrap;align-items:baseline}.processing-charges dl{margin-top:10px}.processing-charges dt,.processing-charges p{color:#526459;font-size:14px}.processing-charges dd,.processing-charges strong{font-size:18px;font-weight:650;color:#183a28}.processing-charges article{border-top:1px solid #e1e8e3;padding-top:10px}.processing-charges button{cursor:pointer;color:#16663a;background:white;border:1px solid #adbfaf;border-radius:5px;padding:4px 8px}
</style>
