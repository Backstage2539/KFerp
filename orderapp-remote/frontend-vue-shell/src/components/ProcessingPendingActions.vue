<script setup>
import {ref,watch,onBeforeUnmount} from 'vue'
import {apiSend} from '../api/client'

const props = defineProps({base:{type:String,required:true},request:{type:Object,required:true}})
const emit = defineEmits(['busy','updated'])
const busy=ref(false),error=ref(''),closing=ref(false)
let generation=0
let attempt
function reset() {
  generation++
  error.value=''
  closing.value=false
  attempt=null
  if (busy.value) { busy.value=false; emit('busy',false) }
}
watch([()=>props.base,()=>props.request], reset, {flush:'sync'})
onBeforeUnmount(reset)
async function closeRemaining() {
  const {id,processing_plan:plan} = props.request
  if (busy.value || !closing.value || !id || !(plan?.pending_qty>0) || !plan.revision) return
  const version = ++generation
  const body = {pending_request_id:id,close_pending:true,plan_revision:plan.revision}
  const signature=JSON.stringify(body)
  if (attempt?.signature!==signature) attempt={signature,key:crypto.randomUUID()}
  body.idempotency_key=attempt.key
  error.value=''
  busy.value=true
  emit('busy',true)
  try {
    const result=await apiSend(props.base+'/processing-requests',{body})
    if (version!==generation) return
    const updated=result.request || result
    if (updated.id!==id) throw Error('返回订单不匹配，请重新打开加工订单。')
    emit('updated',updated)
  } catch (failure) {
    if (version!==generation) return
    error.value=failure.message || '操作失败，请重试。'
    if (failure.status===409 || failure.status===400) {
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
      <button type="button" class="quiet" :disabled="busy || closing || !request.processing_plan.revision" @click="closing=true;error=''">结束剩余需求</button>
    </div>
    <div v-if="closing" class="confirm-mask" @keydown.esc="!busy && (closing=false)">
      <section role="dialog" aria-modal="true" aria-label="确认结束剩余需求">
        <h4>结束剩余 {{ request.processing_plan.pending_qty }} {{ request.processing_plan.unit }} 需求？</h4>
        <p>只结束尚未安排的部分。有相关预订时将一并释放，已安排批次不受影响。</p>
        <p v-if="error" role="alert">{{error}}</p>
        <div class="buttons">
          <button type="button" :disabled="busy" @click="closing=false;error=''">返回</button>
          <button type="button" :disabled="busy" @click="closeRemaining">确认结束</button>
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
.buttons .quiet,.confirm-mask button:last-child{color:#8b441c;border-color:#cca283}
.buttons button:disabled{opacity:.55;cursor:default}
.confirm-mask{position:fixed;inset:0;z-index:50;background:#14271f66;display:grid;place-items:center;padding:20px}
.confirm-mask>section{background:#fff;padding:24px;max-width:440px;border-radius:15px;box-shadow:0 8px 40px #0002}
.confirm-mask h4{margin:0;font-size:18px}.confirm-mask .buttons{justify-content:flex-end}[role=alert]{color:#993d25}
</style>
