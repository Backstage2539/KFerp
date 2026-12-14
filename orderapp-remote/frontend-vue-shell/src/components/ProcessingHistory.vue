<script setup>
import { computed, ref, watch } from 'vue'
import { apiGet } from '../api/client'
import { downloadCustomerFile } from '../api/customer-account'
import { historyPath } from '../lib/processing-history'
import PaginationControls from './PaginationControls.vue'

defineEmits(['open-order'])
const props = defineProps({
  customerId: { type: Number, required: true },
  customerPortal: Boolean,
  initialSection: { type: String, default: 'inventory' },
  initialProduct: { type: String, default: '' },
})
const titles = { inventory:'库存收发存', movements:'库存流水', production:'生产工单', operations:'工序', expected:'预计占用', shipping:'发货包裹', fees:'费用明细', bills:'加工账单' }
const open = ref(false), section = ref(props.initialSection), page = ref(1), limit = ref(20)
const startingFilters = () => props.initialProduct ? { product: props.initialProduct } : {}
const filters = ref(startingFilters()), applied = ref(startingFilters()), data = ref(null), bill = ref(null), error = ref(''), loading = ref(false), downloading = ref(false)
let version = 0
const path = (part, values) => historyPath(props.customerId, props.customerPortal, part, values)
const matching = computed(() => data.value?.sections || [section.value])
async function load() {
 const seq = ++version
 bill.value = null; error.value = ''; loading.value = true
 try {
   const next = await apiGet(path(section.value, {...applied.value, page:page.value, limit:limit.value}))
   if (seq === version) data.value = next
 } catch(e) { if (seq===version) {data.value=null;error.value=e.message} }
 finally {if(seq===version) loading.value=false}
}
function cellText(column, value) {
 if (value == null) return '未记录'
 return typeof value === 'number' && column.endsWith('（元）') ? value.toFixed(2) : value
}
function toggle() {open.value=!open.value;if(open.value) load();else version++}
function search() {applied.value={...filters.value};page.value=1;load()}
function select(key) {section.value=key;page.value=1;load()}
function paginate(next) {page.value=next.page;limit.value=next.pageSize;load()}
async function detail(id) {
 const seq=version;error.value='';bill.value=null
 try {const result=await apiGet(path('bill/'+id));if(seq===version)bill.value=result} catch(e){if(seq===version)error.value=e.message}
}
async function download(part) {
 error.value='';downloading.value=true
 try {await downloadCustomerFile(path(part,part==='report.xlsx'?applied.value:{}))} catch(e){error.value=e.message} finally {downloading.value=false}
}
watch(()=>[props.customerId,props.initialSection,props.initialProduct],()=>{version++;data.value=null;bill.value=null;open.value=false;section.value=props.initialSection;filters.value=startingFilters();applied.value=startingFilters();page.value=1})
</script>
<template>
 <section class="history-panel">
  <button type="button" class="toggle" :aria-expanded="open" @click="toggle">{{ initialSection === 'bills' ? '加工账单与历史报表' : initialSection === 'movements' ? '库存流水' : '代加工历史与报表' }} {{open?'收起':'查看'}}</button>
  <template v-if="open">
   <form class="filters" @submit.prevent="search"><label>起始日期<input v-model="filters.date_from" type="date"></label><label>截止日期<input v-model="filters.date_to" type="date" :min="filters.date_from"></label><label>商品或物料<input v-model.trim="filters.product" type="search"></label><label>单号或运单号<input v-model.trim="filters.document" type="search"></label><label>状态<input v-model.trim="filters.status" type="search"></label><button type="submit">查询</button></form>
   <div class="sections"><button v-for="key in matching" :key="key" type="button" :aria-pressed="section===key" @click="select(key)">{{titles[key]}}</button><button :disabled="downloading || loading || !data" @click="download('report.xlsx')">下载综合 Excel</button></div>
   <p v-if="error" role="alert">{{error}}</p><p v-if="loading" role="status">正在读取历史记录…</p>
   <template v-else-if="data"><div class="scroll"><table><thead><tr><th v-for="c in data.columns" :key="c">{{c}}</th><th v-if="section==='bills'">账单</th></tr></thead><tbody><tr v-for="(row,i) in data.rows" :key="i"><td v-for="(v,k) in row.cells" :key="k">{{cellText(data.columns[k], v)}}</td><td v-if="section==='bills'"><button @click="detail(row.bill_id)">明细</button><button :disabled="downloading" @click="download('bill/'+row.bill_id+'.pdf')">PDF</button><button :disabled="downloading" @click="download('bill/'+row.bill_id+'.xlsx')">Excel</button></td></tr><tr v-if="!data.rows.length"><td :colspan="data.columns.length+1">当前条件暂无记录</td></tr></tbody></table></div>
   <PaginationControls :page="page" :page-size="limit" :page-size-options="[10,20,50,100]" :total="data.total" @change="paginate"/>
   </template>
   <section v-if="bill" class="bill"><h4>{{bill.settlement_no}} · {{bill.total_amount}} {{bill.currency}}</h4><div v-for="work in bill.work_orders?.filter(row => row.source_order_id)" :key="work.work_order_id"><button type="button" @click="$emit('open-order', {id:work.source_order_id, order_no:work.source_order_no})">{{ work.source_order_no }}</button> · {{ work.source_item_name }} · {{ work.work_order_no }} · 已收 ¥{{ (work.received_cents / 100).toFixed(2) }} · 待收 ¥{{ (work.due_cents / 100).toFixed(2) }}</div><p v-for="(line,i) in bill.lines" :key="i">{{bill.work_orders?.find(w=>w.work_order_id===line.work_order_id)?.work_order_no || '历史工单未记录'}} · {{line.operation_name||line.fee_name}} · {{line.base_quantity}} {{line.billing_unit||'单位未记录'}} × {{line.unit_price}} = {{line.amount}} 元 · 阶梯起点 {{line.tier_min_quantity||'未记录'}}</p></section>
  </template>
 </section>
</template>
<style scoped>
.history-panel{padding:16px;border:1px solid #d3dbd5;border-radius:9px;background:white;margin:12px 0}.toggle{font-weight:650}.filters,.sections{display:flex;align-items:end;gap:10px;flex-wrap:wrap;margin:14px 0}.filters label{display:grid;gap:4px;font-size:13px}.filters input{max-width:155px;padding:6px}.history-panel button{cursor:pointer;padding:6px 10px;border-radius:5px;border:1px solid #a5b8ab;background:white;color:#203c2b}.sections button[aria-pressed=true]{color:white;background:#375948}.scroll{overflow:auto}.scroll table{border-collapse:collapse;width:100%}.scroll td,.scroll th{padding:8px;border-bottom:1px solid #dce4de;text-align:left;white-space:nowrap}.bill{border-top:1px solid #d3dbd5}
</style>
