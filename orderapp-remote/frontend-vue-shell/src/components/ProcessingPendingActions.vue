<script setup>
import {computed,ref,watch,onBeforeUnmount} from 'vue'
import {apiSend} from '../api/client'
import {processingQuantityStep,validProcessingQuantity} from '../lib/customer-processing-workflow'
import ProcessingPlanSummary from './ProcessingPlanSummary.vue'

const props = defineProps({base:{type:String,required:true},request:{type:Object,required:true}})
const emit = defineEmits(['busy','updated'])
const preview=ref(null),qty=ref(''),busy=ref(false),error=ref(''),closing=ref(false)
const plan=computed(()=>preview.value?.processing_plan)
const ready=computed(()=> Boolean(preview.value?.can_submit && plan.value?.revision &&
  validProcessingQuantity(qty.value,plan.value.unit) && Number(qty.value)<=Number(plan.value.ready_qty) &&
  Number(qty.value)<=Number(props.request.processing_plan.pending_qty)))
let generation=0
let attempt
function reset() {
  generation++
  preview.value=null
  qty.value=''
  error.value=''
  closing.value=false
  attempt=null
  if (busy.value) { busy.value=false; emit('busy',false) }
}
watch([()=>props.base,()=>props.request], reset, {flush:'sync'})
onBeforeUnmount(reset)
async function send(action) {
  if (busy.value || !props.request.id || !(props.request.processing_plan.pending_qty>0)) return
  if (action==='arrange' && !ready.value) return
  if (action==='close' && (!closing.value || !props.request.processing_plan.revision)) return
  const check = action==='preview'
  const version = ++generation
  const body = {pending_request_id:props.request.id}
  if (check) {
    preview.value=null
    attempt=null
  } else {
    if (action==='arrange') Object.assign(body,{plan_revision:plan.value.revision,qty:Number(qty.value)})
    else {
      body.close_pending=true
      body.plan_revision=props.request.processing_plan.revision
    }
    const signature=JSON.stringify(body)
    if (attempt?.signature!==signature) attempt={signature,key:crypto.randomUUID()}
    body.idempotency_key=attempt.key
  }
  error.value=''
  busy.value=true
  emit('busy',true)
  try {
    const result=await apiSend(props.base+'/processing-requests'+(check?'/preview':''),{body})
    if (version!==generation) return
    if (check) {
      if (!result.processing_plan?.revision) throw Error('核料结果不完整，请重新核料。')
      preview.value=result
      qty.value=Number(plan.value.ready_qty) || ''
    } else {
      const updated=result.request || result
      if (updated.id!==props.request.id) throw Error('返回工单不匹配，请重新打开工单。')
      emit('updated',updated)
    }
  } catch (failure) {
    if (version!==generation) return
    error.value=failure.message || '操作失败，请重试。'
    if (failure.status===409 || failure.status===400) {
      preview.value=null
      closing.value=false
      attempt=null
    }
  } finally {
    if(version===generation){busy.value=false;emit('busy',false)}
  }
}
</script>

<template>
  <section class="pending-actions">
    <div class="buttons">
      <button type="button" :disabled="busy || closing" @click="send('preview')">重新核料并安排</button>
      <button type="button" class="quiet" :disabled="busy || closing || !request.processing_plan.revision" @click="closing=true;error=''">结束剩余需求</button>
    </div>
    <template v-if="plan && !closing">
      <ProcessingPlanSummary :plan="plan" />
      <div v-if="plan.ready_qty>0 && preview.can_submit" class="buttons">
        <label>本批数量 <input v-model="qty" type="number" aria-label="本批数量" :disabled="busy"
          :min="processingQuantityStep(plan.unit)" :step="processingQuantityStep(plan.unit)" :max="plan.ready_qty" /> {{ plan.unit }}</label>
        <button type="button" class="primary" :disabled="busy || !ready" @click="send('arrange')">确认安排</button>
      </div>
      <p v-else role="status">暂不能安排，请补足物料或核对配置后重新核料。</p>
    </template>
    <div v-if="closing" class="confirm-mask" @keydown.esc="!busy && (closing=false)">
      <section role="dialog" aria-modal="true" aria-label="确认结束剩余需求">
        <h4>结束剩余 {{ request.processing_plan.pending_qty }} {{ request.processing_plan.unit }} 需求？</h4>
        <p>仅关闭未安排的部分并释放相应预订，已安排的批次不受影响。</p>
        <p v-if="error" role="alert">{{error}}</p>
        <div class="buttons">
          <button type="button" :disabled="busy" @click="closing=false;error=''">返回</button>
          <button type="button" :disabled="busy" @click="send('close')">确认结束</button>
        </div>
      </section>
    </div>
    <p v-if="!closing && error" role="alert">{{error}}</p>
  </section>
</template>

<style scoped>
.pending-actions{padding:14px;background:#f4f8f5;border-radius:12px;margin:14px 0}
.buttons{display:flex;flex-wrap:wrap;gap:12px;align-items:center}
.buttons button{border:1px solid #29644f;border-radius:8px;background:white;color:#23543f;padding:9px 14px;cursor:pointer}
.buttons .primary{color:white;background:#205641}.buttons .quiet,.confirm-mask button:last-child{color:#8b441c;border-color:#cca283}
.buttons button:disabled{opacity:.55;cursor:default}.buttons input{width:100px;padding:8px;border:1px solid #aac2b6;border-radius:7px}
.confirm-mask{position:fixed;inset:0;z-index:50;background:#14271f66;display:grid;place-items:center;padding:20px}
.confirm-mask>section{background:#fff;padding:24px;max-width:440px;border-radius:15px;box-shadow:0 8px 40px #0002}
.confirm-mask h4{margin:0;font-size:18px}.confirm-mask .buttons{justify-content:flex-end}[role=alert]{color:#993d25}
</style>
