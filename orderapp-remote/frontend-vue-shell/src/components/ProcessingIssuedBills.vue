<template>
  <section v-if="canRead" class="billing-panel processing-issued" aria-label="已出账加工账单">
    <header>
      <h3>加工账单</h3>
      <button type="button" :disabled="busy" @click="load()">刷新账单</button>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="loading" role="status">正在读取加工账单…</p>
    <div v-else-if="rows.length" class="scroll">
      <table class="ledger" aria-label="已出账加工账单列表">
        <thead><tr><th>账单号</th><th>出账日期</th><th>状态</th><th class="amount">出账金额</th><th>操作</th></tr></thead>
        <tbody v-for="row in rows" :key="row.settlement_batch_id">
          <tr>
            <td>
              <strong>{{ row.settlement_no }}</strong>
              <small v-if="row.run_kind">{{ kindLabel(row.run_kind) }} · {{ row.source_billing_run_id ? '原账单 #' + row.source_billing_run_id : row.work_order_count + ' 张工单' }}</small>
            </td>
            <td data-label="出账日期">{{ row.confirmed_at?.slice(0, 10) || '—' }}</td>
            <td data-label="状态">{{ statusLabel(row.status) }}</td>
            <td data-label="出账金额" class="amount"><strong>¥{{ money(row.total_amount) }}</strong></td>
            <td class="operations">
              <div class="actions">
                <button type="button" :aria-expanded="active === row" :disabled="writing" @click="toggleDetail(row)">{{ active === row ? '收起' : '明细' }}</button>
                <button type="button" :disabled="busy" @click="download(row, 'pdf')">PDF</button>
                <button type="button" :disabled="busy" @click="download(row, 'xlsx')">Excel</button>
                <template v-if="canWrite">
                  <button v-if="row.status === 'confirmed'" type="button" :disabled="busy" @click="payBill(row)">登记付款</button>
                  <template v-if="canCorrect(row)">
                    <button type="button" :disabled="busy" @click="openAdjustment(row)">新增调整单</button>
                    <button class="danger" type="button" :disabled="busy" @click="reverseBill(row)">冲销账单</button>
                  </template>
                </template>
              </div>
            </td>
          </tr>
          <tr v-if="active === row" class="expanded">
            <td colspan="5">
              <p v-if="detailLoading" role="status">正在读取账单明细…</p>
              <template v-if="detail">
                <p v-if="row.reason" class="muted">备注 {{ row.reason }}</p>
                <p v-if="row.paid_at || row.reversed_at" class="muted">
                  <span v-if="row.paid_at">付款时间 {{ row.paid_at }} </span>
                  <span v-if="row.reversed_at">冲销时间 {{ row.reversed_at }}</span>
                </p>
                <article v-for="group in groups" :key="group.id" class="work-group">
                  <h4>
                    <span>{{ group.work?.work_order_no || (group.id ? '工单 #' + group.id : '账单调整') }} · {{ group.work?.product_name || '未关联商品' }}</span>
                    <span>¥{{ moneyFromCents(group.cents) }}</span>
                  </h4>
                  <small v-if="group.work?.source_order_no">销售订单 {{ group.work.source_order_no }} · {{ group.work.source_item_name }}</small>
                  <div v-for="(line, i) in group.lines" :key="i" class="fee-row">
                    <span>
                      <template v-if="line.operation_name && line.operation_name !== line.fee_name">{{ line.operation_name }} · </template>{{ line.fee_name }}
                      <em v-if="line.manual">手动改费</em>
                      <small v-if="line.basis">{{ lineBasis(line.basis) }}</small>
                    </span>
                    <span>{{ line.base_quantity == null ? '—' : '数量 ' + line.base_quantity }} {{ line.billing_unit }}</span>
                    <span>
                      <template v-if="line.unit_price != null">{{ line.basis === 'factory_material_actual_cost' ? '倍率' : '单价 ¥' }}{{ line.unit_price }}</template>
                      <template v-else>—</template>
                      <small v-if="line.tier_min_quantity != null">阶梯起点 {{ line.tier_min_quantity }} {{ line.billing_unit }}</small>
                    </span>
                    <strong>
                      <template v-if="line.manual">
                        <small v-if="line.calculated_amount != null && line.calculated_amount !== ''">原试算 ¥{{ money(line.calculated_amount) }} → </small>调整后 </template>¥{{ money(line.amount) }}
                    </strong>
                  </div>
                </article>
                <p v-if="!groups.length" class="muted">该账单未记录费用明细</p>
                <form v-if="adjusting && canWrite" class="adjustment" @submit.prevent="submitAdjustment(row)">
                  <h4>新增调整单 · {{ row.settlement_no }}</h4>
                  <label>调整原因<input v-model.trim="adjustment.reason" required name="reason" /></label>
                  <label>费用类型
                    <select v-model="adjustment.fee_type" name="fee_type">
                      <option v-for="type in adjustmentTypes" :key="type" :value="type">{{ businessLabel(type) }}</option>
                    </select>
                  </label>
                  <label>费用名称<input v-model.trim="adjustment.fee_name" required name="fee_name" /></label>
                  <label>关联工单
                    <select v-model.number="adjustment.work_order_id" name="work_order_id">
                      <option :value="0">不指定工单</option>
                      <option v-for="work in detail.work_orders" :key="work.work_order_id" :value="work.work_order_id">{{ work.work_order_no }} · {{ work.product_name }}</option>
                    </select>
                  </label>
                  <label>调整金额（退费填负数）<input v-model.number="adjustment.amount" name="amount" type="number" step="0.01" required /></label>
                  <div class="actions">
                    <button type="submit" class="primary" :disabled="busy">确认新增调整单</button>
                    <button type="button" :disabled="busy" @click="adjusting = false">取消</button>
                  </div>
                </form>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="!error" class="muted">暂无已出账加工账单</p>
    <PaginationControls v-if="total > 10" :page="page" :page-size="limit" :total="total" :disabled="busy" @change="load" />
  </section>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client.js'
import { downloadCustomerFile } from '../api/customer-account.js'
import { historyPath } from '../lib/processing-history.js'
import { basisLabel } from '../lib/processing-fee-basis.js'
import { actorHasFullViewAccess, isCustomerAccountMode } from '../lib/menu-permissions.js'
import { fulfillmentBusinessLabel as businessLabel } from '../lib/fulfillment-operations.js'
import { moneyFromCents } from '../lib/customer-billing.js'
import PaginationControls from './PaginationControls.vue'

const props = defineProps({ customerId: { type: Number, required: true }, actor: Object, customerPortal: Boolean })
const emit = defineEmits(['changed'])
const portal = computed(() => props.customerPortal || isCustomerAccountMode(props.actor))
const allowed = permission => actorHasFullViewAccess(props.actor) || props.actor?.permissions?.includes(permission)
const canRead = computed(() => portal.value || allowed('finance.read'))
const canWrite = computed(() => !portal.value && allowed('finance.write'))
const runsAPI = '/api/finance/customer-processing-billing/runs'
const money = value => Number(value).toFixed(2)
const lineBasis = basis => ({ reversal: '原账单冲销', manual_adjustment: '手工调整' })[basis] || basisLabel(basis)
const kindLabel = kind => ({ standard: '正式账单', adjustment: '调整单', reversal: '冲销单' })[kind] || kind
const statusLabel = status => ({ confirmed: '已确认', paid: '已付款', settled: '已结算', reversed: '已冲销' })[status] || status
const canCorrect = row => ['confirmed', 'paid'].includes(row.status) && row.run_kind !== 'reversal'
const adjustmentTypes = ['roasting', 'labor', 'material', 'packaging', 'processing', 'storage']

const rows = ref([]), page = ref(1), limit = ref(20), total = ref(0)
const active = ref(null), detail = ref(null), adjusting = ref(false), adjustment = ref({})
const error = ref(''), notice = ref('')
const loading = ref(false), detailLoading = ref(false), writing = ref(false), downloading = ref(false)
const busy = computed(() => loading.value || detailLoading.value || writing.value || downloading.value)
let generation = 0, detailGeneration = 0

const groups = computed(() => {
  const works = new Map((detail.value?.work_orders || []).map(work => [work.work_order_id, work]))
  const grouped = new Map()
  for (const line of detail.value?.lines || []) {
    const id = line.work_order_id || 0
    if (!grouped.has(id)) grouped.set(id, { id, work: works.get(id), lines: [], cents: 0 })
    const group = grouped.get(id)
    group.lines.push(line)
    group.cents += Math.round(Number(line.amount) * 100)
  }
  return [...grouped.values()]
})

// The portal reports settlement batch IDs only. Financial writes instead require the internal run ID.
function portalRow({ bill_id, cells }) {
  const [confirmed_at, settlement_no, , , status, total_amount] = cells
  return { settlement_batch_id: bill_id, confirmed_at, settlement_no, status, total_amount }
}
function detailPath(row, extension = '') {
  return historyPath(props.customerId, portal.value, 'bill/' + row.settlement_batch_id + extension)
}
function closeDetail() {
  detailGeneration++
  active.value = null
  detail.value = null
  adjusting.value = false
  detailLoading.value = false
}
async function load({ page: next = page.value, pageSize = limit.value } = {}) {
  const current = ++generation
  closeDetail()
  error.value = ''
  rows.value = []
  total.value = 0
  loading.value = false
  if (!props.customerId || !canRead.value) return
  loading.value = true
  try {
    const path = portal.value
      ? historyPath(props.customerId, true, 'bills', { page: next, limit: pageSize })
      : runsAPI + '?' + new URLSearchParams({ customer_id: props.customerId, page: next, limit: pageSize })
    const data = await apiGet(path)
    if (current !== generation) return
    rows.value = portal.value ? (data.rows || []).map(portalRow) : (data.rows || []).filter(row => row.customer_id === props.customerId)
    total.value = Number(data.total ?? rows.value.length)
    page.value = Number(data.page || next)
    limit.value = Number(data.limit || pageSize)
  } catch (err) {
    if (current === generation) error.value = err.message || '读取加工账单失败'
  } finally {
    if (current === generation) loading.value = false
  }
}
watch(() => [props.customerId, portal.value, canRead.value, canWrite.value], () => {
  notice.value = ''
  writing.value = false
  downloading.value = false
  load({ page: 1 })
}, { immediate: true })

async function toggleDetail(row, edit = false) {
  const opened = active.value === row
  error.value = ''
  closeDetail()
  if (opened && !edit) return
  const current = detailGeneration
  active.value = row
  detailLoading.value = true
  try {
    const result = await apiGet(detailPath(row))
    if (current !== detailGeneration) return
    if (result.id !== row.settlement_batch_id) throw new Error('账单已变化，请刷新后重试')
    detail.value = result
    adjusting.value = edit
  } catch (err) {
    if (current !== detailGeneration) return
    closeDetail()
    error.value = err.message || '读取账单明细失败'
  } finally {
    if (current === detailGeneration) detailLoading.value = false
  }
}
async function download(row, kind) {
  const current = generation
  downloading.value = true
  error.value = ''
  try {
    await downloadCustomerFile(detailPath(row, '.' + kind))
  } catch (err) {
    if (current === generation) error.value = err.message || '下载账单失败'
  } finally {
    if (current === generation) downloading.value = false
  }
}
async function write(row, action, body, message) {
  if (busy.value || !canWrite.value || !row.id || !rows.value.includes(row) || row.customer_id !== props.customerId) return
  const current = generation
  writing.value = true
  error.value = notice.value = ''
  try {
    await apiSend(runsAPI + '/' + row.id + '/' + action, { body })
  } catch (err) {
    if (current === generation) error.value = err.message || '账单操作失败'
    return
  } finally {
    if (current === generation) writing.value = false
  }
  if (current !== generation) return
  notice.value = row.settlement_no + ' ' + message
  emit('changed')
  await load({ page: action === 'pay' ? page.value : 1 })
}
function payBill(row) {
  if (!window.confirm('确认账单 ' + row.settlement_no + '（¥' + money(row.total_amount) + '）已完成付款？')) return
  write(row, 'pay', { note: 'ERP 登记付款' }, '已登记付款')
}
function reverseBill(row) {
  const reason = window.prompt('请输入冲销账单 ' + row.settlement_no + ' 的原因')?.trim()
  if (reason) write(row, 'reverse', { reason }, '已冲销')
}
function openAdjustment(row) {
  adjustment.value = { reason: '', fee_type: 'labor', fee_name: '', amount: '', work_order_id: 0 }
  toggleDetail(row, true)
}
function submitAdjustment(row) {
  if (active.value !== row || !canCorrect(row)) return
  const { reason, ...line } = adjustment.value
  if (!reason || !line.fee_name || !Number.isFinite(line.amount) || !line.amount) {
    error.value = '请填写调整原因、费用名称及非零金额'
    return
  }
  write(row, 'adjustments', { reason, lines: [line] }, '已新增调整单')
}
</script>

<style scoped src="../views/processing-billing.css"></style>
<style scoped>
.processing-issued { padding-top: 16px; border-top: 1px solid #dbe4df; }
.scroll { overflow-x: auto; }
.ledger small { display: block; color: #586b72; font-size: 12px; }
.operations { max-width: 450px; }
.actions { gap: 6px; }
.actions button { padding: 4px 8px; }
.expanded { background: #f6faf8; }
.work-group { padding: 9px 0; }
.work-group h4 { display: flex; gap: 12px; justify-content: space-between; }
.fee-row { display: grid; grid-template-columns: 2fr 1fr 1fr 1fr; gap: 12px; align-items: center; border-left: 2px solid #97bdab; margin: 7px 0 0 6px; padding-left: 12px; font-size: 13px; }
.fee-row strong { text-align: right; }
.fee-row em { display: inline-block; white-space: nowrap; background: #fff3da; color: #854d00; font-style: normal; padding: 1px 5px; border-radius: 4px; }
.adjustment { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(190px, 100%), 1fr)); gap: 10px; padding: 14px; background: #fff; border: 1px solid #d5e2db; border-radius: 8px; }
.adjustment h4, .adjustment .actions { grid-column: 1 / -1; }
.adjustment label { display: grid; gap: 6px; font-size: 13px; }
.adjustment :is(input, select) { min-width: 0; width: 100%; }
@container processing-billing (max-width: 780px) {
  .ledger, .ledger tbody { display: block; }
  .ledger thead { display: none; }
  .ledger tbody { border: 1px solid #dbe5de; border-radius: 8px; margin-bottom: 10px; }
  .ledger tr { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); padding: 10px; gap: 10px; }
  .ledger td { border: 0; padding: 0; white-space: normal; }
  .ledger td[data-label]::before { display: block; content: attr(data-label); color: #586b72; font-size: 12px; }
  .ledger td:first-child, .operations, .expanded td { grid-column: 1 / -1; max-width: none; }
  .fee-row { grid-template-columns: 1fr 1fr; }
}
</style>
