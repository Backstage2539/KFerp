<script setup lang="ts">
import {computed,ref} from 'vue'
import {getProcessingHistory,historyNames,historyPath,processingBillLines,type HistoryFilters,type HistoryPage} from '../api/processingHistory'
import type {CustomerBillDetail} from '../api/customerPortal'
import {miniRequest} from '../api/client'
import {customerUnit} from '../utils/customerInventory'
import {openMiniappFileOutput} from '../utils/fileOutput'
const props=defineProps<{token:string;initialSection:string}>()
const open=ref(false),section=ref(props.initialSection),filters=ref<HistoryFilters>({}),applied=ref<HistoryFilters>({}),page=ref(1)
const result=ref<HistoryPage|null>(null),bill=ref<CustomerBillDetail|null>(null),loading=ref(false),error=ref(''),busy=ref(false)
const billLines = computed(() => bill.value ? processingBillLines(bill.value) : [])
function cellText(column:string,value:string|number|null) {
 if(value==null) return '未记录'
 if(column.endsWith('单位') && typeof value==='string' && value.trim()) return customerUnit(value)
 if(column==='来源申请' && typeof value==='string' && /^virtual_/i.test(value)) return '仓库名称未记录'
 return typeof value==='number' && column.endsWith('（元）') ? value.toFixed(2) : value
}
const dirty = computed(() => historyPath('report.xlsx',filters.value) !== historyPath('report.xlsx',applied.value))
const canExport = computed(() => !busy.value && !loading.value && !!result.value && !dirty.value)
const exportRange = computed(() => {
 const { date_from: from, date_to: to } = applied.value
 if (from && to) return '将导出 ' + from + ' 至 ' + to + ' 的数据'
 if (from) return '将导出 ' + from + ' 起的数据'
 if (to) return '将导出截至 ' + to + ' 的数据'
 return '将导出全部日期的数据'
})
let generation=0
async function load(){const seq=++generation;loading.value=true;error.value='';bill.value=null
 try{const data=await getProcessingHistory(props.token,section.value,applied.value,page.value);if(seq===generation)result.value=data}
 catch(e){if(seq===generation){error.value=e instanceof Error?e.message:'历史读取失败';result.value=null}}
 finally{if(seq===generation)loading.value=false}}
function toggle(){open.value=!open.value;if(open.value)load();else generation++}
function search(){applied.value={...filters.value};page.value=1;load()}
function clearDates(){
 filters.value.date_from=''
 filters.value.date_to=''
 search()
}
function select(key:string){section.value=key;page.value=1;load()}
function changePage(n:number){page.value=n;load()}
function setDate(key:'date_from'|'date_to',e:any){filters.value[key]=String(e.detail.value||'')}
async function details(id:number){const seq=generation;error.value='';try{const v=await miniRequest<CustomerBillDetail>(historyPath('bill/'+id),{token:props.token});if(seq===generation)bill.value=v}catch(e){if(seq===generation)error.value=e instanceof Error?e.message:'账单读取失败'}}
async function file(part:string,kind:'xlsx'|'pdf'){if(busy.value || (part==='report.xlsx' && !canExport.value))return;busy.value=true;error.value=''
 try{await openMiniappFileOutput({path:historyPath(part,part==='report.xlsx'?applied.value:{}),token:props.token,kind,loadingTitle:'准备报表'})}
 catch(e){error.value=e instanceof Error?e.message:'下载失败'}finally{busy.value=false}}
</script>
<template>
 <view class="history"><button class="heading" @tap="toggle">{{initialSection==='bills'?'加工账单与历史报表':'代加工历史与报表'}} · {{open?'收起':'查看'}}</button>
 <view v-if="open">
  <view class="filter"><picker mode="date" :value="filters.date_from" @change="setDate('date_from',$event)"><text>{{filters.date_from||'开始日期'}}</text></picker><picker mode="date" :value="filters.date_to" @change="setDate('date_to',$event)"><text>{{filters.date_to||'截止日期'}}</text></picker><button @tap="clearDates">全部日期</button></view>
  <input v-model="filters.product" placeholder="商品或物料"/><input v-model="filters.document" placeholder="申请、工单、账单或运单号"/><input v-model="filters.status" placeholder="状态"/><button @tap="search">查询</button>
  <view class="filter"><button v-for="s in result?.sections || [section]" :key="s" :class="{selected:s===section}" @tap="select(s)">{{historyNames[s]}}</button></view>
  <text v-if="dirty" class="error">筛选条件已修改，请先查询再下载</text>
  <text v-else-if="result && !loading">{{exportRange}}</text>
  <button :disabled="!canExport" @tap="file('report.xlsx','xlsx')">下载综合 Excel</button><text v-if="error" class="error">{{error}}</text><text v-if="loading">正在读取…</text>
  <view v-else-if="result">
   <view v-for="(row,i) in result.rows" :key="i" class="record"><text v-for="(c,k) in result.columns" :key="c">{{c}}　{{cellText(c,row.cells[k])}}</text>
    <view v-if="row.bill_id && section==='bills'" class="filter"><button @tap="details(row.bill_id)">明细</button><button :disabled="busy" @tap="file('bill/'+row.bill_id+'.pdf','pdf')">PDF</button><button :disabled="busy" @tap="file('bill/'+row.bill_id+'.xlsx','xlsx')">Excel</button></view>
   </view>
   <text v-if="!result.total">当前条件暂无记录</text><view class="filter"><button :disabled="page<=1" @tap="changePage(page-1)">上一页</button><text>{{page}} / {{Math.max(1,Math.ceil(result.total/20))}}</text><button :disabled="page*20>=result.total" @tap="changePage(page+1)">下一页</button></view>
  </view>
  <view v-if="bill" class="record"><text>{{bill.settlement_no}}　{{bill.total_amount}} {{bill.currency}}</text><text v-for="(l,i) in billLines" :key="i">工单 {{l.work_order_no}}　{{l.operation_name||l.fee_name}}　{{l.base_quantity}} {{l.billing_unit||'单位未记录'}} × {{l.unit_price}} = {{l.amount}} 元　阶梯起点 {{l.tier_min_quantity||'未记录'}}</text></view>
 </view></view>
</template>
<style scoped>
.history{margin:20rpx 0;padding:20rpx;background:#fff;border:1rpx solid #d5ded8;border-radius:12rpx}.history button{padding:8rpx 16rpx;font-size:24rpx;border:1rpx solid #a4b5aa;background:#fff}.heading{width:100%;font-weight:700}.filter{display:flex;flex-wrap:wrap;align-items:center;gap:12rpx;margin:15rpx 0}.filter button{margin:0}.filter picker,.history input{padding:10rpx;border:1rpx solid #c6cec9;margin:6rpx 0}.filter .selected{color:white;background:#375948}.record{display:grid;gap:6rpx;padding:16rpx 0;font-size:25rpx;border-bottom:1rpx solid #d5ded8}.error{color:#9c2921}
</style>
