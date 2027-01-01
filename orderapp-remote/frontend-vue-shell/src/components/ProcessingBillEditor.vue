<template>
  <Teleport to="body">
    <div class="processing-backdrop">
      <section class="processing-editor" ref="panel" role="dialog" aria-modal="true" aria-labelledby="processing-editor-title" tabindex="-1">
        <header>
          <div>
            <h3 id="processing-editor-title">{{ editing ? '修改加工费用' : '加工账单预览' }}</h3>
            <p>{{ preview?.customer_name || customerName }} · {{ scopeText }}</p>
          </div>
          <button type="button" aria-label="关闭" class="close" :disabled="saving" @click="close">×</button>
        </header>
        <div class="content">
          <div class="switch" v-if="editing && versionID">
            <button v-for="option in modes" :key="option.key" type="button" :aria-pressed="mode===option.key"
              :disabled="saving || (mixed && option.key==='manual')" @click="switchMode(option.key)">{{ option.title }}</button>
          </div>
          <label v-else-if="!versionID && !mixed">
            这张工单没有锁价记录，请选择费用模板
            <select v-model.number="templateID" :disabled="saving" @change="load">
              <option :value="0">选择已发布模板</option>
              <option v-for="row in templates" :key="row.id" :value="row.id">{{ row.name }} · V{{ row.current_version_no }}</option>
            </select>
          </label>
          <p v-if="flow && mixed" class="notice">各工单使用的模板版本不同，请先按最新模板统一核价。</p>
          <p role="alert" v-if="error">{{ error }}</p>
          <p role="status" v-if="loading">正在核算工序费用…</p>
          <template v-if="preview">
            <div class="summary">
              <div>
                <strong>{{ preview.template_name }} V{{ preview.template_version_no }}</strong>
                <p v-if="editing">{{ versionID ? '调整前 ' + versions : '原试算' }} · ¥{{ moneyFromCents(before) }}</p>
                <p v-else>{{ preview.updated ? '已应用出账前调整' : '按工单锁价或所选模板核算' }} · {{ works.length }} 张工单</p>
              </div>
              <div class="amount">
                <strong>¥{{ total == null ? '—' : moneyFromCents(total) }}</strong>
                <p v-if="editing && total != null">差额 {{ signed(total - before) }}</p>
              </div>
            </div>
            <p v-if="mode==='latest'" class="notice">采用原模板最新发布版本，按实际完工量重算全部工序。{{ flow ? '可直接调整下方金额。保存会覆盖这些工单原有的手动改费，保留原申请报价。' : '保存会覆盖本工单原有手动改费，保留原申请报价。' }}</p>
            <p v-else-if="!editing" class="notice">出账包含所选工单的全部费用。确认后费用锁定，可在「已出账」查看。</p>
            <section v-for="work in works" :key="work.id" class="work">
              <strong>{{ work.output ? processingOutputLabel(work.output) : work.product_name }} · {{ work.work_order_no }}</strong>
              <p v-if="flow && !preview.lines.some(line => line.work_order_id === work.id)" class="no-charge">
                {{ work.operation_name || '本工序' }}不单独收费。{{ mode === 'manual' ? '如需收费，可选「按最新模板更新」预览此工序的费用。' : '请到「生产管理 → 代加工费用模板」核对原模板中的适用工序和商品规格。' }}
              </p>
              <template v-for="batch in batches.filter(row=>row.work_order_id===work.id)" :key="batch.work_order_id">
                <p>原下单 {{ batch.ordered_qty }} {{ batch.batch_unit }} · 本批计划 {{ batch.batch_qty }} {{ batch.batch_unit }} · 实际入库 {{ batch.actual_units }} {{ batch.batch_unit }}</p>
                <p v-if="batch.stock_bags || batch.new_bags">现货 {{ batch.stock_bags || 0 }} 袋 · 新制 {{ batch.new_bags || 0 }} 袋</p>
                <p v-if="!editing">本批预估 ¥{{ moneyFromCents(cents(batch.estimated_amount)) }} · 差额 {{ signed(cents(batch.difference)) }}</p>
              </template>
              <div class="line" v-for="line in preview.lines.filter(item=>item.work_order_id===work.id)" :key="line.rule_id">
                <div>
                  <strong>{{ line.operation_name ? line.operation_name + ' · ' : '' }}{{ line.fee_name }}</strong>
                  <p>{{ basisLabel(line.basis) }} {{ line.base_quantity }} {{ line.billing_unit }} × {{ line.basis==='factory_material_actual_cost' ? '' : '¥' }}{{ line.unit_price }}</p>
                  <p v-if="line.manual">手动改费 · 原计 ¥{{ moneyFromCents(cents(line.calculated_amount)) }}</p>
                  <p v-if="flow && mode==='latest'">
                    {{ oldAmount(line) == null ? '新增费用' : '原 ¥' + moneyFromCents(oldAmount(line)) }} · 模板试算 ¥{{ moneyFromCents(cents(line.amount)) }}
                  </p>
                </div>
                <label v-if="editable" class="edit">
                  <span>¥</span>
                  <input :aria-label="line.fee_name + '金额'" :value="entries[lineKey(line)]" :disabled="saving"
                    type="number" step="0.01" min="0" inputmode="decimal" @input="entries[lineKey(line)]=$event.target.value" />
                </label>
                <div v-else class="amount">
                  <strong>¥{{ moneyFromCents(cents(line.amount)) }}</strong>
                  <p v-if="mode==='latest' && oldAmount(line)!=null">原 ¥{{ moneyFromCents(oldAmount(line)) }}</p>
                </div>
              </div>
            </section>
            <p v-if="editable && total == null" role="alert">请输入非负金额，最多两位小数。</p>
            <label v-if="editing" class="reason">调整原因
              <textarea rows="2" v-model.trim="reason" :disabled="saving" maxlength="500" placeholder="必填，保存后记入操作日志"></textarea>
            </label>
          </template>
        </div>
        <footer>
          <button type="button" :disabled="saving" @click="close">取消</button>
          <button v-if="error && !preview && (!mixed || flow)" type="button" :disabled="loading" @click="load">重新预览</button>
          <button type="button" class="submit" :disabled="!canSubmit" @click="submit">{{ saving ? '提交中…' : editing ? '保存费用' : '确认加工出账' }}</button>
        </footer>
      </section>
    </div>
  </Teleport>
</template>
<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { apiGet, apiSend } from '../api/client.js'
import { moneyFromCents } from '../lib/customer-billing.js'
import { amountCents, processingOutputLabel } from '../lib/processing-fee-groups.js'
import { basisLabel } from '../lib/processing-fee-basis.js'
import { processingBatchSummaries } from '../lib/processing-batch-summary.js'
import { useDialogFocus } from '../lib/dialog-focus.js'

const props = defineProps({ customerId:{ type:Number,required:true }, customerName:String, works:{ type:Array,required:true }, editing:Boolean })
const emit = defineEmits(['close','saved','issued'])
const modes = [{key:'manual',title:'手动修改金额'}, {key:'latest',title:'按最新模板更新'}]
const panel = ref(null), open = ref(false), loading = ref(false), saving = ref(false)
const templates = ref([]), templateID = ref(0)
const preview = ref(null), error = ref(''), reason = ref(''), entries = ref({})
const ids = [...new Set(props.works.map(work => work.id))].sort((a,b)=>a-b)
const flow = props.editing && props.works.length > 1
const flowID = props.works[0].flow_work_order_id
const pricedWorks = props.works.filter(work => !work.uncharged)
const versionID = Number(pricedWorks[0].template_version_id || 0)
const versions = [...new Set(props.works.map(work => work.version_no).filter(Boolean))].map(no => 'V' + no).join(' / ')
const mixed = props.works.some(row => (!row.uncharged || row.template_version_id) && Number(row.template_version_id || 0) !== versionID)
const mode = ref(!props.editing ? 'issue' : mixed ? 'latest' : 'manual')
const editable = computed(() => mode.value === 'manual' || flow)
const scopeText = [...new Set(props.works.map(work=>work.sourceNo || work.work_order_no))].join('、')
const batches = computed(()=>processingBatchSummaries(preview.value))
const cents = value => Math.round(Number(value || 0) * 100)
const signed = value => (value > 0 ? '+' : '') + moneyFromCents(value) + ' 元'
const before = computed(() => versionID
  ? props.works.reduce((sum, work) => sum + work.total, 0)
  : cents(preview.value?.total_amount))
function oldAmount(line) {
  const work = props.works.find(work => work.id === line.work_order_id)
  return work?.items.find(item=>item.description===line.fee_name && Number(item.processing.operation_id || 0)===Number(line.operation_id || 0))?.display_amount_cents
}
const lineKey = line => line.work_order_id + ':' + line.rule_id
const edits = computed(()=> (preview.value?.lines || []).map(line => ({
  ...(flow ? {work_order_id:line.work_order_id} : {}),
  rule_id:line.rule_id, amount_cents:amountCents(entries.value[lineKey(line)]),
})).filter((entry,i)=>entry.amount_cents!==cents(preview.value.lines[i].amount)))
const total = computed(()=>{
  if (!preview.value) return null
  if (!editable.value) return cents(preview.value.total_amount)
  const amounts=preview.value.lines.map(line=>amountCents(entries.value[lineKey(line)]))
  if (amounts.includes(null)) return null
  return amounts.reduce((sum,value)=>sum+value,0)
})
const canSubmit = computed(()=> !loading.value && !saving.value && Boolean(preview.value?.preview_hash) &&
  total.value!==null && (!props.editing || reason.value && (mode.value==='latest' || edits.value.length>0)))

let sequence = 0
function close() { if (!saving.value) { sequence++; open.value=false; emit('close') } }
useDialogFocus(open,panel,close)
onMounted(()=>{open.value=true;load()})
onBeforeUnmount(()=>{sequence++})
function switchMode(value) {
  if (mode.value===value || saving.value) return
  mode.value=value
  load()
}
function priceCommand() {
  return {
    customer_id:props.customerId, work_order_id:flow ? flowID : ids[0], mode:mode.value,
    ...(flow ? {work_order_ids:ids} : {}),
    ...(!versionID ? {template_id:templateID.value} : {}),
  }
}
function matchesSelection(data) {
  if (data?.customer_id !== props.customerId || !data.preview_hash || !data.lines?.length) return false
  const charged = new Set(data.lines.map(line => line.work_order_id))
  if ([...charged].some(id => !ids.includes(id)) || pricedWorks.some(work => !charged.has(work.id))) return false
  if (!flow) return true
  // A free stage has no price line. Its work order still belongs to the preview.
  const members = new Set(data.work_orders?.map(row => row.work_order_id))
  return data.work_orders?.length === ids.length && ids.every(id => members.has(id)) &&
    new Set(data.lines.map(lineKey)).size === data.lines.length
}
async function load(){
  const token=++sequence
  error.value=''; preview.value=null; entries.value={}
  if(mixed && !flow){error.value='所选工单使用不同费用模板版本，请展开后按版本分别出账。';return}
  if(flow && (!ids.includes(flowID) || props.works.some(work => work.flow_work_order_id !== flowID))){
    error.value='工单关联已变更，请刷新费用列表。';return
  }
  loading.value=true
  try{
    if(!versionID && !templateID.value){
      const result=await apiGet('/api/finance/customer-processing-billing/options')
      if(token===sequence) templates.value=result.options?.templates || []
      return
    }
    const result=props.editing ?
      await apiSend('/api/finance/customer-processing-billing/reprice/preview',{body:priceCommand()}) :
      await apiSend('/api/finance/customer-processing-billing/preview',{body:{
        customer_id:props.customerId,work_order_ids:ids,template_version_id:versionID,template_id:templateID.value,
      }})
    if(token!==sequence)return
    const data=result.preview
    if(!matchesSelection(data)){
      throw new Error('预览与所选工单不一致，请刷新费用列表。')
    }
    preview.value=data
    entries.value=Object.fromEntries(data.lines.map(row=>[lineKey(row),moneyFromCents(cents(row.amount))]))
  }catch(e){if(token===sequence)error.value=e.message || '读取费用失败'}
  finally{if(token===sequence)loading.value=false}
}
async function submit(){
  if(!canSubmit.value)return
  saving.value=true; error.value=''
  const token=sequence
  const preview_hash=preview.value.preview_hash
  try{
    if(props.editing){
      await apiSend('/api/finance/customer-processing-billing/reprice',{body:{
        ...priceCommand(), preview_hash,reason:reason.value,lines:editable.value?edits.value:[],
      }})
      if(token===sequence)emit('saved')
    }else{
      const result=await apiSend('/api/finance/customer-processing-billing/confirm',{body:{
        customer_id:props.customerId,template_version_id:preview.value.template_version_id,work_order_ids:ids,preview_hash,
      }})
      if(token===sequence)emit('issued',result.result)
    }
  }catch(e){
    if(token===sequence){error.value=e.message || '提交失败，请先刷新核对账单';preview.value=null}
  }finally{saving.value=false}
}
</script>
<style scoped>
.processing-backdrop{position:fixed;inset:0;background:#0b241f66;display:grid;place-items:center;padding:12px;z-index:2500}
.processing-editor{background:white;color:#19342d;width:min(670px,100%);min-width:0;max-height:90dvh;display:flex;flex-direction:column;border-radius:14px;overflow:hidden;font-size:14px;box-shadow:0 16px 60px #132b2638;line-height:1.5;font-variant-numeric:tabular-nums}
header,footer,.summary,.line,.switch,.edit{display:flex;align-items:center;gap:12px}
header,footer{padding:16px 22px;justify-content:space-between}
header{border-bottom:1px solid #dae6e1}
footer{justify-content:flex-end;border-top:1px solid #dae6e1}
h3,p{margin:0}
h3{font-size:18px}
p{font-size:13px;color:#526967;overflow-wrap:anywhere;margin-top:4px}
.content{padding:18px 22px;overflow:auto}
.summary,.line{justify-content:space-between}
.summary{background:#f0f7f4;border-radius:8px;padding:14px}
.summary .amount strong{font-size:21px}
.amount{text-align:right}
.line,.work{margin-top:12px;overflow-wrap:anywhere}
.no-charge{margin-top:6px;color:#47685c}
.line{border-top:1px solid #e5ece9;padding-top:10px}
.notice{margin:12px 0;color:#855619}
.switch{margin-bottom:14px;gap:4px;flex-wrap:wrap}
button{font:inherit;cursor:pointer;border-radius:7px;border:1px solid #c7d7cf;padding:7px 14px;background:white;color:#254c42}
.close{padding:0 10px;font-size:21px}
button[aria-pressed=true]{background:#e3f2ea;color:#11643d;border-color:#e3f2ea;font-weight:600}
.submit{background:#176744;color:white;border-color:#176744}
button:disabled{opacity:.5;cursor:default}
input,select,textarea{color:inherit;border-radius:6px;border:1px solid #adc7bc;padding:8px;font:inherit;background:white;box-sizing:border-box}
input{width:116px;text-align:right}
select,textarea{width:100%;margin-top:6px}
.edit{gap:6px}
.reason{display:block;margin-top:16px}
[role=alert]{color:#b13324;margin-bottom:8px}
@media(max-width:520px){header,footer,.content{padding:12px}button{padding:7px 9px}.line,.summary{flex-wrap:wrap}.summary .amount strong{font-size:17px}.amount,.edit{margin-left:auto}}
</style>
