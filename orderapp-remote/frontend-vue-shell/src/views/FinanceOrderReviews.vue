<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { apiFetch } from '../api/client.js'
import { fetchOrderReviews, submitOrderReview } from '../api/finance.js'
import { changedReviewFields, paymentReview, reviewDifference, reviewRequest, voucherPath, yuan } from '../lib/order-finance-review.js'
import PaginationControls from '../components/PaginationControls.vue'

const props = defineProps({ month: { type: String, required: true }, initialStatus: {type:String, default:'all'} })
const emit = defineEmits(['close','updated'])
const panel = ref(null)
const reviewDialog = ref(null)
const voucherDialog = ref(null)
const month = ref(props.month)
const status = ref(props.initialStatus)
const query = ref('')
const checked = ref([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const notice = ref('')
const items = ref([])
const canWrite = ref(false)
const canAdjust = ref(false)
const drafts = reactive({})
const pendingCount = ref(0)
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const plan = ref(null)
const previewURL = ref('')
const previewType = ref('')
const previewError = ref('')
const previewNo = ref('')
const statuses = [['all','全部'],['pending','待处理'],['confirmed','已对账'],['correction','更正待处理'],['closed','已月结']]
const actions = {confirm:'确认对账',approve:'确认更正并对账',reject:'退回更正',adjust:'登记结账后调整'}
const pendingRows = computed(()=>items.value.filter(row=>row.finance_review?.status === 'pending' && !row.review.pendingCorrection))
const selectedRows = computed(()=>pendingRows.value.filter(row=>checked.value.includes(row.order_id)))
const allSelected = computed(()=>pendingRows.value.length>0 && pendingRows.value.length===selectedRows.value.length)
let loadVersion = 0
let previewVersion = 0

function toggleAll(event) {
  checked.value = event.target.checked ? pendingRows.value.map(row=>row.order_id) : []
}
function editable(row) {
  return canWrite.value && (row.finance_review?.status==='pending' || (row.review.pendingCorrection && !row.review.closed))
}
function expected(row) {
  return row.review.pendingCorrection ? row.correction?.proposed_cents : row.receivable_cents
}
function time(value) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? date.toLocaleString('zh-CN',{hour12:false}) : value
}
async function load(next = 1, message = '', outdated = []) {
  const version = ++loadVersion
  page.value = next
  error.value = ''
  notice.value = message
  loading.value = true
  checked.value = []
  items.value = []
  canWrite.value = false
  canAdjust.value = false
  try {
    const data = await fetchOrderReviews({month:month.value,status:status.value,q:query.value,page:next,pageSize:pageSize.value})
    if(version !== loadVersion) return
    if (!data.items?.length && next > 1) return load(next - 1, message, outdated)
    total.value = data.total || 0
    pendingCount.value = data.pending_count || 0
    canWrite.value = data.can_write === true
    canAdjust.value = data.can_adjust === true
    items.value = (data.items || []).map(row => {
      const stamp = JSON.stringify([row.edit_revision, row.finance_review?.status, row.finance_review?.correction_id])
      const id = row.order_id
      if (drafts[id]?.stamp !== stamp) {
        if (drafts[id]?.amount || drafts[id]?.note) notice.value = row.order_no + ' 已更新。请核对新版本后重新填写。'
        drafts[id] = { stamp, amount:'', note:'' }
      }
      const previous = outdated.find(item => item.order_id === id)
      const changes = changedReviewFields(previous, row)
      return { ...row, review:paymentReview(row), changes, updated:previous && previous.edit_revision !== row.edit_revision }
    })
  } catch (err) {
    if (version === loadVersion) error.value = err.message || '对账清单读取失败'
  } finally {
    if (version === loadVersion) loading.value = false
  }
}
function openPlan(action, rows) {
  if (saving.value || loading.value || !canWrite.value || (action === 'adjust' && !canAdjust.value)) return
  error.value = ''
  notice.value = ''
  try {
    const payload = reviewRequest(action, rows, drafts)
    plan.value = {action, payload, rows}
    reviewDialog.value.showModal()
  } catch (err) { error.value = err.message }
}
async function submit() {
  if (saving.value || !plan.value) return
  const {action,payload,rows} = plan.value
  let outdated = []
  saving.value = true
  let message = ''
  try {
    const response = await submitOrderReview(payload)
    if (!response?.ok) throw new Error('提交结果待核实，请刷新清单')
    message = actions[action] + '成功，共 ' + response.count + ' 笔。'
    emit('updated')
  } catch(err) {
    outdated = rows
    message = err.message || '结果待核实，请按最新记录重新核对'
  } finally {
    // Never silently replay amounts or approvals against a refreshed version.
    for (const item of payload.items) delete drafts[item.order_id]
    reviewDialog.value.close()
    plan.value = null
    saving.value = false
    await load(page.value,message,outdated)
  }
}
function clearPreview() {
  ++previewVersion
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
  previewType.value = ''
  previewError.value = ''
}
async function preview(row, proposed = false) {
  clearPreview()
  const version = previewVersion
  previewNo.value = row.order_no + (proposed ? " · 更正申请" : "")
  voucherDialog.value.showModal()
  try {
    const path = voucherPath(proposed ? row.correction?.proposed_voucher_url : row.voucher_url)
    if (!path) throw new Error('付款凭证地址无效')
    const response = await apiFetch(path,{redirect:'error'})
    if (!response.ok) throw new Error('无权读取或凭证已不存在')
    const blob = await response.blob()
    if (version !== previewVersion) return
    if (!/^image\/(?:png|jpeg|webp|gif|avif|bmp)$/.test(blob.type) && blob.type !== 'application/pdf') throw new Error('暂不支持预览此文件格式')
    previewURL.value = URL.createObjectURL(blob)
    previewType.value = blob.type
  } catch(err) {
    if (version === previewVersion) previewError.value = err.message || '凭证加载失败'
  }
}
onMounted(()=>{panel.value.showModal();load()})
onBeforeUnmount(()=>{loadVersion++;clearPreview();panel.value?.close()})
</script>

<template>
  <dialog ref="panel" class="reviews" aria-label="订单对账" @cancel.prevent="!saving && emit('close')">
    <header class="review-head">
      <div><h2>订单对账</h2><p>按实际流水核对每单到账金额。员工的付款登记和凭证仅供参考。</p></div>
      <button type="button" :disabled="saving" @click="emit('close')">关闭</button>
    </header>
    <form class="filters" @submit.prevent="load()">
      <label>订单月份<input v-model="month" type="month" @change="load()" :disabled="saving" /></label>
      <button type="button" :disabled="!month || saving" @click="month='';load()">全部月份</button>
      <label>状态<select v-model="status" :disabled="saving" @change="load()"><option v-for="s in statuses" :key="s[0]" :value="s[0]">{{ s[1] }}</option></select></label>
      <label class="query">订单号或客户<input v-model.trim="query" type="search" placeholder="输入订单号或客户" :disabled="saving" /></label>
      <button type="submit" :disabled="saving || loading" class="primary">查询</button>
    </form>
    <div v-if="error" class="alert" role="alert">{{ error }}</div>
    <div v-if="notice" class="notice" role="status">{{ notice }}</div>
    <div v-if="loading" class="empty" role="status">正在读取订单…</div>
    <template v-else-if="items.length">
      <div class="batch">
        <label v-if="canWrite && pendingRows.length" class="inline"><input type="checkbox" :checked="allSelected" :indeterminate.prop="checked.length>0 && !allSelected" aria-label="选择本页待对账订单" @change="toggleAll" />全选本页待对账</label>
        <span>待处理 {{ pendingCount }} 笔</span>
        <span v-if="!canWrite">当前账号仅可查看</span>
        <button v-if="canWrite && pendingRows.length" type="button" class="primary" :disabled="!selectedRows.length || saving" @click="openPlan('confirm', selectedRows)">批量确认 {{ selectedRows.length }} 笔</button>
      </div>
      <div class="scroll">
        <article v-for="row in items" :key="row.order_id" class="record">
          <div class="order-heading">
            <input v-if="canWrite && row.finance_review?.status==='pending'" v-model="checked" type="checkbox" :value="row.order_id" :aria-label="'选择 '+row.order_no" />
            <strong>{{ row.order_no }}</strong><span>{{ row.customer }}</span><time>{{ row.order_date }}</time>
            <span class="tag" :class="{pending:!row.review.checked}">{{ row.review.label }}</span>
            <span v-if="row.finance_review?.adjusted" class="tag">已登记结账后调整</span>
            <span v-if="row.review.pendingCorrection" class="tag pending">更正待处理</span>
          </div>
          <div class="summary">
            <div><small>订单应收</small><b>{{ yuan(row.receivable_cents) }}</b></div>
            <div><small>员工登记</small><span>{{ row.pay_status || '未登记' }} {{ row.payment_method }}</span>
              <button v-if="row.voucher_url" type="button" class="link" @click="preview(row)">查看付款凭证</button><small v-else>未上传凭证</small>
            </div>
            <div><small>收款流水登记</small><span>{{ row.receipt_count ? yuan(row.receipt_cents) + ' · ' + row.receipt_count + ' 笔' : '无独立记录' }}</span></div>
            <div><small>财务核实实收</small><b>{{ row.review.actual === null ? '待核对' : yuan(row.review.actual) }}</b><small>{{ row.review.balance }}</small></div>
          </div>
          <details v-if="row.receipts?.length">
            <summary>收款流水明细 · {{ row.receipts.length }} 笔</summary>
            <div v-for="receipt in row.receipts" :key="receipt.id">{{ receipt.receipt_date }}　{{ receipt.receipt_no }}　{{ receipt.payment_method }}　{{ yuan(receipt.amount_cents) }}</div>
          </details>
          <details><summary>商品与费用明细</summary>
            <div v-for="(item,index) in row.items" :key="index">{{ item.name }} · {{ item.spec }} × {{ item.qty }}{{ item.unit }} · 单价 {{ yuan(item.unit_price_cents) }}</div>
            <p>运费 {{ yuan(row.shipping_cents) }}　优惠 {{ yuan(row.discount_cents) }}　其他费用 {{ yuan(row.other_fee_cents) }}</p>
            <p v-if="row.notes">订单备注　{{ row.notes }}</p>
            <p v-if="row.fulfillment_notice">{{ row.fulfillment_notice }}</p>
          </details>
          <p v-if="row.finance_review?.confirmed_by" class="stamp">{{ row.finance_review.confirmed_by }} · {{ time(row.finance_review.confirmed_at) }} 完成对账</p>
          <section v-if="row.updated" class="diff conflict">
            <b>订单已更新，请按最新版本重新核对。</b>
            <div v-for="change in row.changes" :key="change.label" class="change"><b>{{ change.label }}</b><span>{{ change.before }}</span><span>→</span><span>{{ change.after }}</span></div>
          </section>
          <section v-if="row.correction" class="diff">
            <div class="order-heading"><b>申请更正 #{{ row.correction.id }}</b><span>{{ row.correction.actor }}</span><time>{{ time(row.correction.created_at) }}</time></div>
            <div v-for="(change,i) in row.correction.changes" :key="i" class="change"><b>{{ change.label }}</b><span>{{ change.before || '—' }}</span><span>→</span><span>{{ change.after || '—' }}</span></div>
            <button v-if="row.correction.proposed_voucher_url" type="button" class="link" @click="preview(row,true)">查看更正凭证</button>
            <p>更正后应收 <b>{{ yuan(row.correction.proposed_cents) }}</b></p>
            <p v-if="row.review.closed">原月结快照保留。{{ canAdjust ? '按更正前后的收入差额登记结账后调整。' : '请有月结权限的财务人员处理调整。' }}</p>
          </section>
          <div v-if="canWrite && (editable(row) || row.review.pendingCorrection)" class="entry">
            <label v-if="editable(row)">{{ row.review.pendingCorrection ? '复核' : '核实' }}到账（元）
              <input v-model.trim="drafts[row.order_id].amount" type="text" inputmode="decimal" autocomplete="off" placeholder="按流水填写" :aria-label="row.order_no + ' 核实到账'" />
            </label>
            <label class="note">核对说明<input maxlength="1000" v-model.trim="drafts[row.order_id].note" :aria-label="row.order_no + ' 核对说明'" :placeholder="row.review.pendingCorrection?'退回或结账后调整时必填':'可填交易号或说明'" /></label>
            <template v-if="row.review.pendingCorrection">
              <button type="button" @click="openPlan('reject',[row])">退回</button>
              <button v-if="!row.review.closed" type="button" class="primary" @click="openPlan('approve',[row])">确认更正并对账</button>
              <button v-else-if="canAdjust" type="button" class="primary" @click="openPlan('adjust',[row])">登记结账后调整</button>
            </template>
            <button v-else type="button" class="primary" @click="openPlan('confirm',[row])">确认对账</button>
          </div>
          <p v-if="editable(row) && drafts[row.order_id].amount" class="balance">{{ reviewDifference(drafts[row.order_id].amount, expected(row)) || '请核对金额格式及应收金额' }}</p>
        </article>
      </div>
      <PaginationControls class="pager" :page="page" :total="total" :page-size="pageSize" :page-size-options="[10,20,50]" :disabled="saving" @change="pageSize=$event.pageSize;load($event.page)" />
    </template>
    <p v-else-if="!error" class="empty">当前筛选下没有订单。</p>
  </dialog>
  <dialog ref="reviewDialog" aria-labelledby="review-confirm" class="pop" @cancel.prevent="!saving && reviewDialog.close()">
    <template v-if="plan">
      <h3 id="review-confirm">{{ actions[plan.action] }} · {{ plan.rows.length }} 笔</h3>
      <div class="check-list">
        <div v-for="(row,index) in plan.rows" :key="row.order_id">
          <b>{{ row.order_no }}　{{ row.customer }}</b>
          <p v-if="plan.action==='adjust'">收入调整 {{ yuan(row.correction.proposed_cents - row.receivable_cents) }}，原订单与月结快照保留。</p>
          <p v-else-if="plan.action==='reject'">保留原订单和对账记录。</p>
          <p v-else>应收 {{ yuan(expected(row)) }}　实收 {{ yuan(plan.payload.items[index].actual_cents) }}　{{ reviewDifference(drafts[row.order_id].amount,expected(row)) }}</p>
          <p v-if="plan.payload.items[index].note">{{ plan.payload.items[index].note }}</p>
        </div>
      </div>
      <p v-if="plan.action==='confirm' || plan.action==='approve'">确认后，员工修改订单须提交财务更正。不会自动收款或退款。</p>
      <div class="actions"><button type="button" :disabled="saving" @click="reviewDialog.close()">返回核对</button><button type="button" class="primary" :disabled="saving" @click="submit">{{ saving ? '提交中…' : '确认提交' }}</button></div>
    </template>
  </dialog>
  <dialog ref="voucherDialog" aria-label="查看付款凭证" class="pop voucher" @close="clearPreview">
    <header class="review-head"><strong>{{ previewNo }} · 付款凭证</strong><button type="button" @click="voucherDialog.close()">关闭</button></header>
    <p v-if="previewError" role="alert">{{ previewError }}</p>
    <p v-else-if="!previewURL" role="status">读取凭证中…</p>
    <iframe v-else-if="previewType==='application/pdf'" title="付款凭证" :src="previewURL" />
    <img v-else :src="previewURL" alt="付款凭证" />
  </dialog>
</template>

<style scoped>
* {box-sizing:border-box}
dialog {color:#182e26; border:1px solid #d5e1d8; border-radius:16px; padding:0; background:#fff; font-size:14px; max-width:calc(100vw - 20px); max-height:94dvh; box-shadow:0 20px 60px #102c201f}
dialog::backdrop {background:rgba(10,32,22,.42)}
.reviews[open] {display:flex; flex-direction:column; width:950px; min-height:min(430px,90dvh)}
.review-head,.filters,.batch,.order-heading,.actions,.entry,.inline {display:flex;align-items:center;flex-wrap:wrap;gap:10px}
.review-head,.filters,.batch,.pager {padding:14px 22px;flex:none}
.review-head {justify-content:space-between;border-bottom:1px solid #dee8e0}
h2,h3,p {margin:0}
h2 {font-size:20px}
p,small,time,.batch {color:#566b60;font-size:13px;line-height:1.55}
.review-head p {margin-top:4px}
.filters,.entry {align-items:flex-end}
.filters label,.entry label {display:grid;gap:5px;font-weight:550;font-size:13px}
label.query,label.note {flex:1;min-width:140px}
button,input,select {font:inherit;background:white;color:#234238;border:1px solid #c7d5cb;border-radius:8px;min-width:0}
button,input:not([type=checkbox]),select {font-size:14px;height:37px;padding:6px 10px}
input:not([type=checkbox]) {font-weight:400;width:100%}
input[type=checkbox] {width:16px;height:16px;accent-color:#176448}
button,summary,.inline {cursor:pointer}
button {font-weight:580;white-space:nowrap}
button:disabled {opacity:.5;cursor:default}
button.primary {background:#1e664a;color:white;border-color:#1e664a}
button.link {border:none;padding:0;color:#1e664a;height:auto;text-align:left;font-weight:560;font-size:13px;width:max-content}
button:not(:disabled):hover {filter:brightness(.94)}
.batch {background:#edf4ef;padding-block:9px}
.batch button {margin-left:auto;height:32px;font-size:13px}
.scroll {overflow-y:auto;min-height:130px;overscroll-behavior:contain}
.record {padding:17px 22px;border-bottom:1px solid #dce5df;overflow-wrap:anywhere}
.order-heading strong {font-size:16px}
.tag {border-radius:6px;font-size:12px;color:#176448;font-weight:600;padding:3px 8px;background:#e9f5ec}
.tag.pending {color:#885317;background:#fff2de}
.summary {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:14px;padding:12px 0}
.summary div {display:flex;flex-direction:column;gap:4px;align-items:start}
.summary b {font-size:17px;font-variant-numeric:tabular-nums}
details {font-size:13px;line-height:1.75}
summary {color:#256347;font-weight:580}
.stamp,.diff {margin-top:10px}
.diff {background:#f5f7f5;border:1px solid #deeadf;border-radius:9px;padding:13px;line-height:1.65}
.diff.conflict {background:#fff8e9;border-color:#f0d59e}
.change {display:grid;grid-template-columns:minmax(70px,.6fr) 1fr auto 1fr;gap:12px;font-size:13px;margin:6px 0;padding:4px 0;white-space:pre-wrap;border-bottom:1px solid #e0e7e1}
.entry {margin-top:13px}
.entry label:first-child:not(.note) {max-width:155px}
.entry .note {max-width:500px}
.balance {margin-top:6px;color:#71511a;font-weight:600}
.pager {margin-top:0;border-top:1px solid #e0e7e1}
.alert,.notice,.empty {padding:11px 22px}
.alert {background:#feeeeb;color:#973919}
.notice {background:#edf5ee;color:#214f37}
.empty {color:#53685d;text-align:center;margin:auto}
.pop {width:480px;padding:22px;overflow-wrap:anywhere}
.check-list {max-height:50vh;overflow:auto;padding:8px 0 14px}
.check-list div {padding:12px 0;border-bottom:1px solid #e1e9e4}
.check-list p {margin-top:5px}
.actions {justify-content:flex-end;margin-top:17px}
.voucher {width:760px;padding:12px}
.voucher .review-head {padding:3px 6px 10px}
.voucher img {display:block;max-width:100%;margin:auto}
.voucher iframe {border:none;width:100%;height:76vh}
@media(max-width:700px) {
  .reviews[open] {max-height:97dvh;display:block;overflow:auto}
  .filters {display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px}
  .query {grid-column:span 2;grid-row:2}
  .review-head,.filters,.pager,.batch,.record {padding:12px}
  .review-head>div {flex:1}
  .batch {position:sticky;top:0}
  .batch,.batch button {font-size:12px;gap:6px}
  .summary {grid-template-columns:repeat(2,minmax(0,1fr))}
  .entry label,.entry label:first-child:not(.note),.entry .note {max-width:100%;width:100%;flex:1 1 125px}
  .entry button {flex:1 0 auto}
  .change {grid-template-columns:1fr auto 1fr}
  .change b {grid-column:1/-1}
  .scroll {overflow:visible}
  .pop {padding:15px}
}
</style>
