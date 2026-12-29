<template>
  <div class="page">
    <ProductionReturnLink :source="viewParams.return_navigation" />
    <section v-if="!billingAccessDenied" class="panel">
      <div class="panel-head">
        <div>
          <h2>客户生产工单账单</h2>
          <p class="muted">只允许选择已完工的客户真实工单；预览不会写入费用，确认后推送到账单。</p>
        </div>
        <button class="secondary" type="button" @click="loadBillingCandidates" :disabled="billingLoading || !billing.customer_id">刷新工单</button>
      </div>
      <div v-if="billingError" class="error">{{ billingError }}</div>
      <div v-if="billingOK" class="ok">{{ billingOK }}</div>
      <div class="form-grid">
        <label>
          <span>选择客户</span>
          <strong v-if="customerContextId">{{ customerContextLabel || `客户 #${customerContextId}` }}</strong>
          <SearchableSelect v-else v-model="billing.customer_id" :options="customers" :option-meta="customerOptionMeta"
            placeholder="搜索客户名称" @update:model-value="onCustomerChange" />
        </label>
        <label>
          <span>费用模板</span>
          <strong v-if="lockedSelection">{{ lockedSelection.locked_template_label }}（提交时已锁定）</strong>
          <select v-else v-model.number="billing.template_id" @change="clearPreview">
            <option :value="0">请选择模板</option>
            <option v-for="row in billableTemplates" :key="row.id" :value="Number(row.id)">{{ row.name }} / V{{ row.current_version_no }}</option>
          </select>
        </label>
      </div>

      <div class="section-title">选择已完工工单</div>
      <div class="candidate-list">
        <label v-for="row in candidates" :key="row.work_order_id" class="candidate" :class="{ billed: row.already_billed }">
          <input v-model="billing.work_order_ids" type="checkbox" :value="Number(row.work_order_id)" :disabled="row.already_billed" @change="clearPreview" />
          <span>
            <strong>{{ row.work_order_no }}</strong>
            <small>{{ row.product_name }}<template v-if="row.spec_g"> · {{ row.spec_g }}g</template> · {{ row.completed_at }} <template v-if="row.locked_template_label">· {{ row.locked_template_label }}</template></small>
          </span>
          <em>{{ row.already_billed ? '已计费' : '可计费' }}</em>
        </label>
        <div v-if="billing.customer_id && !candidates.length" class="empty">该客户暂无已完工生产工单。</div>
      </div>
      <p v-if="mixedVersions" class="error">请按锁定的价目版本分别出账。</p>
      <div class="action-row">
        <button class="secondary" type="button" @click="previewBill" :disabled="billingLoading || !canPreview">预览账单</button>
        <button class="primary" type="button" @click="confirmBill" :disabled="billingLoading || !preview">确认生成并推送账单</button>
      </div>

      <div v-if="preview" class="preview">
        <div class="preview-head">
          <strong>{{ preview.customer_name }} · {{ preview.template_name }} V{{ preview.template_version_no }}</strong>
          <strong>合计 ¥{{ money(preview.total_amount) }}</strong>
        </div>
        <div v-for="batch in batchSummaries" :key="batch.work_order_id" class="batch-summary">
          <strong>{{ batch.work_order_no }} · {{ batch.product_name }}</strong>
          <p>原下单 {{ quantity(batch.ordered_qty) }} {{ batch.batch_unit }} · 本批计划 {{ quantity(batch.batch_qty) }} {{ batch.batch_unit }} · 实际入库 {{ quantity(batch.actual_units) }} {{ batch.batch_unit }}</p>
          <p v-if="batch.stock_bags || batch.new_bags">现货 {{ quantity(batch.stock_bags) }} 袋 · 新制 {{ quantity(batch.new_bags) }} 袋</p>
          <p>本批预估 ¥{{ money(batch.estimated_amount) }} · 按原锁价结算 ¥{{ money(batch.actual) }} · 差额 {{ batch.difference > 0 ? '+' : '' }}{{ money(batch.difference) }} 元</p>
          <small v-if="batch.source_work_order_ids?.length > 1">含 {{ batch.source_work_order_ids.length - 1 }} 张前道工单，随本批合并结算。</small>
        </div>
        <div class="table-wrap">
          <table>
            <thead><tr><th>工单</th><th>费用</th><th>计算来源</th><th>实际数量</th><th>单价/倍率</th><th>金额</th></tr></thead>
            <tbody>
              <tr v-for="(line, index) in preview.lines || []" :key="`${line.work_order_id}-${line.rule_id}-${index}`">
                <td>{{ line.work_order_no }}</td><td>{{ line.fee_name }}</td><td>{{ basisLabel(line.basis) }}</td>
                <td>{{ quantity(line.base_quantity) }} {{ line.billing_unit }}</td><td>{{ line.unit_price }} <small>（{{ line.tier_min_quantity || 0 }} 起）</small></td><td>¥{{ money(line.amount) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="billing-lifecycle">
        <div class="panel-head lifecycle-head">
          <div>
            <h3>账单生命周期</h3>
            <p class="muted">付款、冲销和调整都会留痕；原账单计算快照不会被修改。</p>
          </div>
          <button class="secondary" type="button" @click="loadBillingRuns" :disabled="lifecycleLoading || !billing.customer_id">刷新账单</button>
        </div>
        <div class="table-wrap">
          <table>
            <thead><tr><th>账单</th><th>类型</th><th>状态</th><th>金额</th><th>关联</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="row in billingRuns" :key="row.id">
                <td>{{ row.settlement_no }}</td>
                <td>{{ runKindLabel(row.run_kind) }}</td>
                <td>{{ runStatusLabel(row.status) }}</td>
                <td>¥{{ money(row.total_amount) }}</td>
                <td>{{ row.source_billing_run_id ? `原账单 #${row.source_billing_run_id}` : `${row.work_order_count || 0} 张工单` }}</td>
                <td>
                  <div class="row-actions">
                    <button v-if="row.status === 'confirmed'" class="secondary compact-action" type="button" @click="payBill(row)">登记付款</button>
                    <button v-if="canCorrectBill(row)" class="danger compact-action" type="button" @click="reverseBill(row)">冲销账单</button>
                    <button v-if="canCorrectBill(row)" class="secondary compact-action" type="button" @click="openAdjustment(row)">新增调整单</button>
                  </div>
                </td>
              </tr>
              <tr v-if="billing.customer_id && !billingRuns.length"><td colspan="6" class="muted">该客户暂无已确认账单。</td></tr>
            </tbody>
          </table>
        </div>

        <div v-if="adjustment.billing_run_id" class="adjustment-form">
          <div class="section-title">新增调整单 · 原账单 #{{ adjustment.billing_run_id }}</div>
          <div class="form-grid">
            <label><span>调整原因</span><input v-model.trim="adjustment.reason" placeholder="必填，说明补收或退费原因" /></label>
            <label>
              <span>费用类型</span>
              <select v-model="adjustment.fee_type">
                <option value="roasting">烘焙费</option><option value="labor">人工费</option><option value="material">物料费</option>
                <option value="packaging">包装费</option><option value="processing">代加工费</option><option value="storage">仓储费</option>
              </select>
            </label>
            <label><span>费用名称</span><input v-model.trim="adjustment.fee_name" placeholder="例如：补收人工费" /></label>
            <label><span>关联工单 ID（可选）</span><input v-model.number="adjustment.work_order_id" type="number" min="0" /></label>
            <label><span>调整金额（退费填负数）</span><input v-model.number="adjustment.amount" type="number" step="0.01" /></label>
          </div>
          <div class="action-row">
            <button class="primary" type="button" @click="submitAdjustment" :disabled="lifecycleLoading">确认新增调整单</button>
            <button class="secondary" type="button" @click="closeAdjustment">取消</button>
          </div>
        </div>
      </div>
    </section>

    <section v-else class="panel permission-note">
      <strong>当前账号没有代加工账单查看权限</strong>
      <p class="muted">请联系管理员开通财务权限。</p>
      <button class="secondary" type="button" @click="loadBillingOptions">重新检查</button>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { apiGet, apiSend } from '../api/client'

import ProductionReturnLink from '../components/ProductionReturnLink.vue'
import SearchableSelect from '../components/SearchableSelect.vue'
import { customerOptionMeta } from '../lib/workspace-mode'
import { processingBatchSummaries } from '../lib/processing-batch-summary'
import { basisLabel } from '../lib/processing-fee-basis'

const props = defineProps({
  viewParams: { type: Object, default: () => ({}) },
  customerContextId: { type: Number, default: 0 },
  customerContextLabel: { type: String, default: '' },
})
const customers = ref([])
const billingTemplates = ref([])
const candidates = ref([])
const preview = ref(null)
const batchSummaries = computed(() => processingBatchSummaries(preview.value))
const billingLoading = ref(false)
const billingError = ref('')
const billingOK = ref('')
const billingAccessDenied = ref(false)
const billing = reactive({ customer_id: props.customerContextId, template_id: 0, work_order_ids: [] })
const billingRuns = ref([])
const lifecycleLoading = ref(false)
const adjustment = reactive({ billing_run_id: 0, reason: '', work_order_id: 0, fee_type: 'labor', fee_name: '', amount: 0 })
const billableTemplates = computed(() => billingTemplates.value.filter((row) => Number(row.current_version_id) > 0 && row.rules?.length))
const selectedCandidates = computed(() => candidates.value.filter(row => billing.work_order_ids.includes(Number(row.work_order_id))))
const lockedSelection = computed(() => selectedCandidates.value.find(row => row.locked_template_version_id > 0))
const mixedVersions = computed(() => new Set(selectedCandidates.value.map(row => Number(row.locked_template_version_id || 0))).size > 1)
const canPreview = computed(() => Number(billing.customer_id) > 0 && (lockedSelection.value || Number(billing.template_id) > 0) && !mixedVersions.value && billing.work_order_ids.length > 0)

function money(value) { return Number(value || 0).toFixed(2) }
function quantity(value) { return Number(value || 0).toFixed(4).replace(/\.?(0+)$/, '') || '0' }
function runKindLabel(value) { return ({ standard: '正式账单', adjustment: '调整单', reversal: '冲销单' })[value] || value || '-' }
function runStatusLabel(value) { return ({ confirmed: '已确认', paid: '已付款', reversed: '已冲销' })[value] || value || '-' }
function canCorrectBill(row) { return ['confirmed', 'paid'].includes(row.status) && row.run_kind !== 'reversal' }
function clearPreview() { preview.value = null; billingOK.value = '' }

async function loadBillingOptions() {
  billingLoading.value = true; billingError.value = ''; billingAccessDenied.value = false
  try {
    const data = await apiGet('/api/finance/customer-processing-billing/options')
    billingTemplates.value = data.options?.templates || []
    customers.value = props.customerContextId ? [] : (data.options?.customers || []).map(row => ({
      ...row, id: Number(row.customer_id || row.id), name: row.customer_name || row.name,
    }))
    if (!billableTemplates.value.some((row) => Number(row.id) === Number(billing.template_id))) {
      billing.template_id = billableTemplates.value.length ? Number(billableTemplates.value[0].id) : 0
      clearPreview()
    }
  } catch (err) {
    billingAccessDenied.value = err.status === 403
    billingTemplates.value = []
    customers.value = []
    billing.template_id = 0
    if (!billingAccessDenied.value) billingError.value = err.message || '加载客户与计费模板失败'
  }
  finally { billingLoading.value = false }
}

async function onCustomerChange() {
	billing.work_order_ids = []; billingRuns.value = []; closeAdjustment(); clearPreview()
	await Promise.all([loadBillingCandidates(), loadBillingRuns()])
}
async function loadBillingCandidates() {
  candidates.value = []
  if (!Number(billing.customer_id)) return
  billingLoading.value = true; billingError.value = ''
  try {
    const customerID = billing.customer_id
    const data = await apiGet(`/api/finance/customer-processing-billing/candidates?customer_id=${encodeURIComponent(customerID)}`)
    if (billing.customer_id === customerID) candidates.value = data.rows || []
  } catch (err) { billingError.value = err.message || '加载已完工工单失败' }
  finally { billingLoading.value = false }
}
async function previewBill() {
  billingLoading.value = true; billingError.value = ''; billingOK.value = ''
  try {
    const data = await apiSend('/api/finance/customer-processing-billing/preview', { body: {
      customer_id: Number(billing.customer_id), template_id: Number(billing.template_id), template_version_id: Number(lockedSelection.value?.locked_template_version_id || 0), work_order_ids: billing.work_order_ids.map(Number),
    } })
    preview.value = data.preview
  } catch (err) { billingError.value = err.message || '预览账单失败'; preview.value = null }
  finally { billingLoading.value = false }
}
async function confirmBill() {
  if (!preview.value) return
  billingLoading.value = true; billingError.value = ''; billingOK.value = ''
  try {
    const data = await apiSend('/api/finance/customer-processing-billing/confirm', { body: {
      customer_id: Number(billing.customer_id), template_version_id: Number(preview.value.template_version_id), work_order_ids: billing.work_order_ids.map(Number),
    } })
    billingOK.value = `已生成并推送账单 ${data.result?.settlement_no || ''}`
    preview.value = null; billing.work_order_ids = []; await Promise.all([loadBillingCandidates(), loadBillingRuns()])
  } catch (err) { billingError.value = err.message || '确认账单失败' }
  finally { billingLoading.value = false }
}

async function loadBillingRuns() {
  billingRuns.value = []
  if (!Number(billing.customer_id)) return
  lifecycleLoading.value = true; billingError.value = ''
  try {
    const customerID = billing.customer_id
    const data = await apiGet(`/api/finance/customer-processing-billing/runs?customer_id=${encodeURIComponent(customerID)}`)
    if (billing.customer_id === customerID) billingRuns.value = data.rows || []
  } catch (err) { billingError.value = err.message || '加载账单生命周期失败' }
  finally { lifecycleLoading.value = false }
}

async function payBill(row) {
  if (!window.confirm(`确认登记账单 ${row.settlement_no} 已付款？`)) return
  lifecycleLoading.value = true; billingError.value = ''; billingOK.value = ''
  try {
    await apiSend(`/api/finance/customer-processing-billing/runs/${Number(row.id)}/pay`, { body: { note: 'ERP 登记付款' } })
    billingOK.value = `账单 ${row.settlement_no} 已登记付款`
    await loadBillingRuns()
  } catch (err) { billingError.value = err.message || '登记付款失败' }
  finally { lifecycleLoading.value = false }
}

async function reverseBill(row) {
  const reason = window.prompt(`请输入冲销账单 ${row.settlement_no} 的原因`)
  if (!String(reason || '').trim()) return
  lifecycleLoading.value = true; billingError.value = ''; billingOK.value = ''
  try {
    await apiSend(`/api/finance/customer-processing-billing/runs/${Number(row.id)}/reverse`, { body: { reason: String(reason).trim() } })
    billingOK.value = `账单 ${row.settlement_no} 已冲销，已生成负数冲销单`
    await loadBillingRuns()
  } catch (err) { billingError.value = err.message || '冲销账单失败' }
  finally { lifecycleLoading.value = false }
}

function openAdjustment(row) {
  adjustment.billing_run_id = Number(row.id)
  adjustment.reason = ''; adjustment.work_order_id = 0; adjustment.fee_type = 'labor'; adjustment.fee_name = ''; adjustment.amount = 0
}
function closeAdjustment() { adjustment.billing_run_id = 0; adjustment.reason = ''; adjustment.work_order_id = 0; adjustment.fee_name = ''; adjustment.amount = 0 }
async function submitAdjustment() {
  lifecycleLoading.value = true; billingError.value = ''; billingOK.value = ''
  try {
    const sourceID = Number(adjustment.billing_run_id)
    await apiSend(`/api/finance/customer-processing-billing/runs/${sourceID}/adjustments`, { body: {
      reason: adjustment.reason,
      lines: [{ work_order_id: Number(adjustment.work_order_id || 0), fee_type: adjustment.fee_type, fee_name: adjustment.fee_name, amount: Number(adjustment.amount || 0) }],
    } })
    billingOK.value = `原账单 #${sourceID} 已新增调整单`
    closeAdjustment(); await loadBillingRuns()
  } catch (err) { billingError.value = err.message || '新增调整单失败' }
  finally { lifecycleLoading.value = false }
}

onMounted(async () => {
  await loadBillingOptions()
  if (props.customerContextId && !billingAccessDenied.value && !billingError.value) await onCustomerChange()
})
</script>

<style scoped src="./processing-billing.css"></style>
