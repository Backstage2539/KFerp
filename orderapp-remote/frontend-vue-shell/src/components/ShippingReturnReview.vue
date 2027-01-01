<template>
  <Teleport to="body">
    <div class="review-mask" @keydown.esc.stop="close">
      <section role="dialog" aria-modal="true" aria-labelledby="sf-review-title">
        <header>
          <div>
            <h2 id="sf-review-title">{{ results ? '本次回填结果' : '本次回传 · 批量核对与回填' }}<template v-if="customerLabel"> · {{ customerLabel }}</template></h2>
            <p v-if="results" role="status">已确认 {{ succeeded.length }} 单，实际运费 {{ cost(succeeded) }}，其余 {{ results.length - succeeded.length }} 单请核对结果。</p>
            <p v-else>共 {{ rows.length }} 行。按快递下单日排除后续订单。请核对两侧收件人和电话后四位，只有同月、双方唯一且可发货的订单可批量回填。</p>
          </div>
          <button ref="closeButton" type="button" :disabled="busy" @click="close">关闭</button>
        </header>
        <nav aria-label="回填分类">
          <button v-for="tab in tabs" :key="tab.key" type="button" :disabled="busy" :aria-pressed="group === tab.key" @click="switchGroup(tab.key)">
            {{ tab.label }} <b>{{ tab.count }}</b>
          </button>
        </nav>
        <div class="tools">
          <label v-if="!results" class="check">
            <input type="checkbox" :disabled="busy || !eligible.length || !canWrite" :checked="eligible.length > 0 && eligible.length === chosen.length"
              :indeterminate="chosen.length > 0 && chosen.length < eligible.length" @change="toggleAll($event.target.checked)">
            跨页全选当前范围（{{ eligible.length }}）
          </label>
          <span v-else>以下为本次提交时的核对信息</span>
          <input v-model.trim="query" type="search" aria-label="搜索核对表" placeholder="订单号、姓名、电话、运单号或行号" :disabled="busy">
        </div>
        <div ref="scroll" class="table-scroll">
          <table v-if="visible.length">
            <thead>
              <tr>
                <th v-if="!results">选择</th><th>订单号 / 日期</th>
                <th class="erp">订单收件人</th><th class="erp">订单电话</th>
                <th class="sf">快递收件人</th><th class="sf">电话尾号</th>
                <th>运单号 / 结算重量</th><th>下单 / 揽件</th><th>实际运费</th><th>核对结果</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="e in visible" :key="e.row.id">
                <td v-if="!results" class="choice">
                  <input v-if="e.group === 'ready'" type="checkbox" :aria-label="'选择订单 ' + e.order.order_no" :checked="selected.has(e.row.id)"
                    :disabled="busy || !canWrite" @change="toggle(e, $event.target.checked)">
                  <small>第 {{ e.row.row_no }} 行</small>
                </td>
                <td class="order">
                  <template v-if="e.order"><b>{{ e.order.order_no || '#' + e.order.order_id }}</b><small>{{ e.order.order_date || '日期未记录' }}</small></template>
                  <template v-else>{{ e.row.candidates?.length ? e.row.candidates.length + ' 张候选订单' : '无可选订单' }}</template>
                </td>
                <td class="erp" data-label="订单收件人">{{ e.order?.order_receiver || '—' }}</td>
                <td class="erp phone" data-label="订单电话">
                  <template v-if="orderPhone(e).length === 11">{{ orderPhone(e).slice(0,-4) }}<mark :class="{ mismatch:orderPhone(e).slice(-4) !== e.tail }">{{ orderPhone(e).slice(-4) }}</mark></template>
                  <template v-else>{{ e.order?.order_phone || '—' }}</template>
                </td>
                <td class="sf" data-label="快递收件人">{{ e.row.receiver || '—' }}</td>
                <td class="sf phone" data-label="电话尾号">
                  <mark v-if="e.tail" :class="{ mismatch:orderPhone(e).slice(-4) !== e.tail }">{{ e.tail }}</mark>
                  <template v-else>—</template>
                </td>
                <td data-label="运单号">{{ e.row.tracking_no || '未记录' }}<small>{{ e.row.settlement_weight_kg ? e.row.settlement_weight_kg + ' kg' : '重量未记录' }}</small></td>
                <td data-label="下单 / 揽件">{{ e.row.time || '未记录' }}<small>{{ e.row.pickup_time || '揽件时间未记录' }}</small></td>
                <td data-label="实际运费">{{ e.group === 'skipped' ? '—' : money(e.row.actual_cents) }}</td>
                <td class="outcome">
                  <template v-if="results"><span :class="e.success ? 'ok' : 'warning'">{{ e.success ? '已确认' : e.error }}</span></template>
                  <template v-else>
                    <span :class="{ok:e.group === 'ready', warning:e.group === 'manual'}">{{ labels[e.group] }}</span>
                    <small v-if="e.reason">{{ e.reason }}</small>
                    <template v-if="e.group === 'manual' || e.group === 'hold'">
                      <button v-for="c in e.row.candidates" :key="c.order_id" type="button" class="link" :disabled="busy" @click="emit('pick',c)">
                        核对 {{ c.order_no || '#' + c.order_id }}
                      </button>
                    </template>
                  </template>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-else class="empty">{{ customerContextId && !rows.length ? '本次寄件列表中，当前客户没有候选或已回填订单。' : '当前范围没有记录' }}</p>
        </div>
        <div class="pages">
          <span>共 {{ filtered.length }} 行</span>
          <button type="button" :disabled="page === 1 || busy" @click="page--">上一页</button>
          {{ page }} / {{ pageCount }}
          <button type="button" :disabled="page >= pageCount || busy" @click="page++">下一页</button>
        </div>
        <footer v-if="!results">
          <div>
            <strong>本次选中 {{ chosen.length }} 单 · 实际运费 {{ cost(chosen) }}</strong>
            <span v-if="selected.size > chosen.length" class="warning">　范围外 {{ selected.size - chosen.length }} 单不提交</span>
            <p>仅提交当前分类与搜索范围内已勾选的订单。确认会回填运单、确认运费、发货并扣库存，可能调整客户应收及发送通知。</p>
          </div>
          <button type="button" class="primary" :disabled="busy || !canWrite || !chosen.length" @click="submit">
            {{ busy ? '提交中 ' + completed + ' / ' + chosen.length : '一键回填并发货（' + chosen.length + '）' }}
          </button>
        </footer>
        <footer v-else>
          <p>已确认的运单无需重复操作。结果待核实或未提交时，请先刷新核对表。</p>
          <button type="button" class="primary" @click="emit('refresh')">刷新核对表</button>
        </footer>
      </section>
    </div>
  </Teleport>
</template>
<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { cleanReturnPhone, reviewRows, submitReview } from '../lib/shipping-return-review.js'

const props = defineProps({
  rows: { type:Array, required:true },
  batchId: { type:Number, required:true },
  customerContextId: { type:[Number, String], default:0 },
  customerLabel: { type:String, default:'' },
  canWrite: { type:Boolean, default:false },
})
const emit = defineEmits(['close','finished','refresh','pick'])
const closeButton = ref(null)
const scroll = ref(null)
let trigger
onMounted(() => { trigger = document.activeElement; closeButton.value?.focus() })
onUnmounted(() => { if (trigger?.isConnected) trigger.focus() })
const busy = ref(false)
const completed = ref(0)
const results = ref(null)
const page = ref(1)
const query = ref('')
const pageSize = 20
const entries = reviewRows(props.rows, props.batchId)
const selected = ref(new Set(props.canWrite ? entries.filter(e=>e.group === 'ready').map(e=>e.row.id) : []))
const group = ref(selected.value.size ? 'ready' : 'all')
const labels = { ready:'可批量回填', manual:'需人工核对', hold:'未就绪', unmatched:'未匹配', skipped:'已跳过', applied:'已回填', all:'全部' }
const succeeded = computed(() => results.value?.filter(e=>e.success) || [])
const tabs = computed(() => {
  if (results.value) return [
    { key:'all', label:'全部结果', count:results.value.length },
    { key:'failed', label:'需核实', count:results.value.length - succeeded.value.length },
    { key:'success', label:'已确认', count:succeeded.value.length },
  ]
  const counts = new Map()
  for (const e of entries) counts.set(e.group, (counts.get(e.group) || 0) + 1)
  return Object.entries(labels).map(([key,label]) => ({ key, label, count:key==='all' ? entries.length : counts.get(key) || 0 }))
})
const filtered = computed(() => {
  const text = query.value.toLowerCase()
  return (results.value || entries).filter(e => {
    const status = results.value ? (e.success ? 'success' : 'failed') : e.group
    if (group.value !== 'all' && status !== group.value) return false
    if (!text || String(e.row.row_no) === text) return true
    const fields = [e.row.tracking_no,e.row.receiver,e.tail]
    for (const c of e.row.candidates || [e.order]) fields.push(c?.order_no,c?.order_receiver,c?.order_phone)
    return fields.some(f => String(f || '').toLowerCase().includes(text))
  })
})
const eligible = computed(() => filtered.value.filter(e => e.group === 'ready'))
const chosen = computed(() => eligible.value.filter(e => selected.value.has(e.row.id)))
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)))
const visible = computed(() => filtered.value.slice((page.value - 1)*pageSize, page.value*pageSize))
watch([query, group], () => { page.value = 1 })
watch([query, group, page, results], () => { if (scroll.value) scroll.value.scrollTop = 0 })
const orderPhone = e => cleanReturnPhone(e.order?.order_phone)
const money = cents => Number.isSafeInteger(cents) ? '¥' + (cents / 100).toFixed(2) : '—'
const cost = entries => money(entries.reduce((total,e)=>total + e.row.actual_cents,0))

function close() {
  if (!busy.value) emit('close')
}
function switchGroup(key) {
  query.value = ''
  group.value = key
  page.value = 1
}
function toggle(entry, checked) {
  if (busy.value || !props.canWrite || entry.group !== 'ready') return
  if (checked) selected.value.add(entry.row.id)
  else selected.value.delete(entry.row.id)
}
function toggleAll(checked) {
  for (const entry of eligible.value) toggle(entry, checked)
}
async function submit() {
  if (busy.value || results.value || !props.canWrite || !chosen.value.length) return
  const snapshot = chosen.value.slice()
  busy.value = true
  try {
    results.value = await submitReview(props.batchId, snapshot, count => { completed.value = count }, props.customerContextId)
    switchGroup('all')
    emit('finished', succeeded.value.length, snapshot.length - succeeded.value.length)
  } finally {
    busy.value = false
  }
}
</script>
<style scoped>
.review-mask { position:fixed; inset:0; z-index:1200; display:grid; place-items:center; background:#071d1766; font:14px/1.5 system-ui,sans-serif; color:#1e372e; font-variant-numeric:tabular-nums; }
section { background:white; width:min(1460px,96vw); max-height:93dvh; display:flex; flex-direction:column; overflow:hidden; border-radius:12px; box-shadow:0 14px 65px #05211933; }
header,footer,.tools,.pages,nav,.check { display:flex; align-items:center; gap:12px; }
header,footer,.tools { justify-content:space-between; padding:14px 20px; }
header,footer { background:#f5f9f6; }
h2,p { margin:0; }
h2 { font-size:19px; overflow-wrap:anywhere; }
p,small { color:#56675f; }
p { font-size:13px; margin-top:4px; }
button,input { font:inherit; }
button,input[type=search] { border:1px solid #c5d4ca; border-radius:7px; padding:7px 12px; background:white; color:inherit; }
button { cursor:pointer; white-space:nowrap; }
button:disabled { opacity:.5; cursor:not-allowed; }
button:enabled:hover { background:#edf5ef; }
input[type=checkbox] { width:17px; height:17px; accent-color:#156445; margin:0; cursor:pointer; }
input[type=search] { width:min(288px,100%); }
nav { overflow:auto; flex-shrink:0; padding:0 20px; border-bottom:1px solid #dce6df; }
nav button { padding:12px 6px; border:0; border-radius:0; border-bottom:3px solid transparent; }
nav b { color:#52645b; background:#eef2f0; padding:2px 6px; border-radius:4px; }
nav button[aria-pressed=true] { color:#156445; border-color:#156445; font-weight:600; }
nav button[aria-pressed=true] b,.primary { color:white; background:#156445; }
.check { gap:7px; cursor:pointer; }
.tools { padding-block:10px; font-size:13px; flex-wrap:wrap; }
.table-scroll { min-height:0; overflow:auto; overscroll-behavior:contain; }
table { width:100%; border-collapse:separate; border-spacing:0; font-size:13px; text-align:left; }
th,td { border-bottom:1px solid #e5ece7; padding:11px 10px; }
th { position:sticky; top:0; background:#f0f4f2; white-space:nowrap; font-weight:550; }
td { overflow-wrap:anywhere; }
th.erp { background:#e6f1ea; color:#295a42; }
th.sf { background:#edf3fa; color:#345772; }
td.erp { background:#f7faf8; }
td.sf { background:#fafbfe; }
tbody tr:hover td { background:#edf6ef; }
.choice { text-align:center; white-space:nowrap; }
.phone,.order { white-space:nowrap; }
small { display:block; margin-top:3px; font-size:12px; }
mark { font-weight:650; background:#dbf3e6; color:#0d6842; padding:2px 4px; border-radius:4px; }
mark.mismatch { background:#f2f2f2; color:#545454; }
.link { color:#165d43; font-size:12px; display:block; margin:3px 0; padding:4px 6px; }
.ok { color:#106c44; }
.warning { color:#98461c; }
.outcome { min-width:100px; max-width:225px; }
.pages { padding:10px 20px; justify-content:flex-end; font-size:13px; border-bottom:1px solid #dce6df; }
.pages button { padding:4px 9px; }
.primary { font-weight:600; padding:10px 18px; border-color:#156445; font-size:15px; }
.primary:enabled:hover { background:#094c34; }
footer strong { font-size:16px; color:#125438; }
.empty { padding:40px; text-align:center; }
@media (max-width:880px) {
  section { width:100vw; height:100dvh; max-height:100dvh; border-radius:0; overflow:auto; }
  header,footer,.tools,.pages,nav { padding:9px 12px; gap:7px; }
  header p { display:none; }
  nav { padding-block:0; }
  h2 { font-size:16px; }
  footer { flex-direction:column; align-items:stretch; }
  footer p { font-size:12px; line-height:1.4; }
  .tools input[type=search] { flex:1; min-width:160px; width:100%; }
  .table-scroll { min-height:150px; flex:1; padding:0 12px; }
  table,tbody { display:block; }
  thead { display:none; }
  tr { display:grid; grid-template-columns:1fr 1fr; border:1px solid #dce6df; border-radius:9px; margin-bottom:11px; overflow:hidden; }
  td { padding:7px 9px; min-width:0; }
  .order { grid-column:1/-1; grid-row:1; padding-right:85px; white-space:normal; }
  .choice { grid-column:2; grid-row:1; justify-self:end; display:flex; align-items:center; gap:4px; z-index:1; }
  td[data-label]::before { content:attr(data-label); color:#55665b; display:block; font-size:11px; margin-bottom:3px; }
  .erp.phone { grid-column:1; grid-row:3; }
  .sf.phone { grid-column:2; grid-row:3; }
  .phone { font-size:12px; }
  .outcome { max-width:none; min-width:0; }
  .link { white-space:normal; overflow-wrap:anywhere; text-align:left; }
  .pages { justify-content:center; }
}
</style>
