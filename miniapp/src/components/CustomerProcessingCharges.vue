<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {getProcessingCharges,historyPath,type ProcessingCharges} from '../api/processingHistory'
import {openMiniappFileOutput} from '../utils/fileOutput'

const props=defineProps<{token:string;customerId:number;requestNo?:string;estimate?:number}>()
const data=ref<ProcessingCharges|null>(null),error=ref(''),loading=ref(false)
const money=(cents:number)=>(cents/100).toFixed(2)
const difference=computed(()=>(data.value?.net_cents || 0)-Math.round((props.estimate || 0)*100))
const due=computed(()=>(data.value?.net_cents || 0)-(data.value?.received_cents || 0))
watch(()=>[props.token,props.customerId,props.requestNo],async(_,__,invalidate)=>{
 let active=true
 invalidate(()=>{active=false})
 data.value=null;error.value='';loading.value=true
 try {
   const result=await getProcessingCharges(props.token,props.requestNo)
   if(active)data.value=result
 } catch(e){if(active)error.value=e instanceof Error?e.message:'加工费用读取失败'}
 finally{if(active)loading.value=false}
},{immediate:true})
async function download(id:number){
 try{await openMiniappFileOutput({path:historyPath('bill/'+id+'.pdf'),token:props.token,kind:'pdf',loadingTitle:'打开加工账单'})}
 catch(e){error.value=e instanceof Error?e.message:'账单下载失败'}
}
</script>
<template>
 <view class="charges">
  <text class="title">{{requestNo?'实际加工费':'累计费用'}}</text>
  <text v-if="loading">正在读取加工账单…</text><text v-if="error">{{error}}</text>
  <template v-if="data">
   <template v-if="requestNo">
    <template v-if="data.bills.length">
     <text class="amount">¥{{money(data.net_cents)}} · 已出账，含冲销</text>
     <text v-if="estimate != null">{{difference===0?'与预估一致':(difference<0?'比预估少 ¥':'比预估多 ¥')+money(Math.abs(difference))}}</text>
     <view v-for="bill in data.bills" :key="bill.id" class="bill">
      <text>{{bill.number}} · {{bill.status}} · 本申请 ¥{{money(bill.amount_cents)}}</text>
      <text v-for="(line,i) in bill.lines" :key="i">{{line.work_order || '工单未记录'}} · {{line.service}} · {{line.quantity}} {{line.unit || '单位未记录'}} · 单价 ¥{{line.unit_price}}<text v-if="line.tier_min_quantity != null">（{{line.tier_min_quantity}} {{line.unit}}起）</text> · 金额 ¥{{money(line.amount_cents)}}</text>
      <button size="mini" @tap="download(bill.id)">下载账单 PDF</button>
     </view>
    </template><text v-else>正式加工费待出账</text>
   </template>
   <template v-else><text>加工已出账净额　¥{{money(data.net_cents)}}</text><text>加工已收　¥{{money(data.received_cents)}}</text><text>{{due<0?'加工应退':'加工待收'}}　¥{{money(Math.abs(due))}}</text><text>代发服务费　¥{{money(data.direct_ship_cents)}}</text><text>已核定客户运费　¥{{money(data.freight_cents)}}</text></template>
  </template>
 </view>
</template>
<style scoped>
.charges,.bill{display:flex;flex-direction:column;gap:10rpx}.charges{margin:20rpx 0;padding:24rpx;background:white;border:1rpx solid #d8e4dc;border-radius:14rpx;color:#365043;font-size:26rpx}.title,.amount{font-weight:650;color:#173a28}.title{font-size:30rpx}.bill{border-top:1rpx solid #d8e4dc;padding-top:12rpx}.bill button{margin:0;align-self:flex-start}
</style>
