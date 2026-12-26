<template>
  <section class="capacity-workspace">
    <header class="workspace-header">
      <button class="back-button" type="button" :disabled="saving" @click="$emit('back')">← 返回生产计划</button>
      <div class="header-main">
        <div>
          <div class="eyebrow">生产计划 · 产能拆分</div>
          <div class="title-row">
            <h1>{{ detail.plan_no || '生产计划' }}</h1>
            <span class="status-pill">{{ isDraft ? '草稿' : '只读' }}</span>
            <span v-if="dirty" class="unsaved-pill">未保存</span>
          </div>
          <p>按本次计划冻结的工艺路线安排工位和产量，工序名称随计划实际配置展示。</p>
        </div>
        <button class="secondary" type="button" :disabled="loading || saving" @click="$emit('refresh')">重新计算工位安排</button>
      </div>
      <nav v-if="isDraft" class="plan-steps" aria-label="生产计划步骤"><span>1 物料准备</span><strong>2 产能安排</strong></nav>
      <div class="plan-summary">
        <article><span>计划内容</span><strong>{{ productSummary }}</strong><small>{{ itemCount }} 项生产任务</small></article>
        <article><span>本次工序</span><strong>{{ groups.length }} 个</strong><small>{{ groups.map((group) => group.operation).join(' → ') || '暂无工序' }}</small></article>
        <article><span>来源订单</span><strong>{{ orderCount }} 张</strong><small>每条任务保留订单数量</small></article>
        <article><span>拆分状态</span><strong>{{ readinessTitle }}</strong><small>{{ readinessHint }}</small></article>
      </div>
    </header>

    <slot name="semi-finished" />
    <div v-if="unhandledMaterials.length" class="review-error" role="alert">本计划的物料尚未进入 WIP 仓：<span v-for="row in unhandledMaterials" :key="row.id">{{ row.name }} 待入仓 {{ row.missing_label }}；</span>半成品可在上方直接转入 WIP 仓；其他物料请在物料准备中处理。 <button type="button" @click="$emit('back')">返回物料准备</button></div>
    <div v-if="pendingTransferDocuments.length" class="review-error" role="alert">仍有待处理调拨单：{{ pendingTransferDocuments.map(row => row.entry_no || `#${row.id}`).join('、') }}；相关半成品可在上方转入 WIP 仓，其他单据请在物料准备中处理。</div>
    <div v-if="needsSupplyRecheck" class="review-error" role="alert">供应数量已变化，请核对工位安排并确认。</div>
    <div v-if="error && groups.length" class="review-error" role="alert">{{ error }}</div>
    <div v-if="loading" class="workspace-state">正在加载本次计划的工序和产能…</div>
    <div v-else-if="error && !groups.length" class="workspace-state error-state">{{ error }}</div>
    <div v-else class="workspace-body">
      <main class="workspace-main">
        <section class="operation-overview">
          <div>
            <span class="section-index">工序</span>
            <div><h2>本次计划涉及 {{ groups.length }} 个工序</h2><p>先选择工序，再逐项核对任务数量和工位安排。</p></div>
          </div>
          <nav class="operation-tabs" aria-label="本次计划工序">
            <button
              v-for="(group, index) in groups"
              :key="group.key"
              type="button"
              :class="{ active: group.key === activeGroupKey }"
              @click="activeGroupKey = group.key"
            >
              <span>{{ String(index + 1).padStart(2, '0') }}</span>
              <strong>{{ group.operation }}</strong>
              <em :class="statusTone(groupStatus(group))">{{ statusLabel(groupStatus(group)) }}</em>
            </button>
          </nav>
        </section>

        <section v-if="activeGroup" class="operation-section">
          <div class="operation-heading">
            <div><span class="operation-seq">{{ activeGroupIndex }}</span><div><h2>{{ activeGroup.operation }}</h2><p>{{ activeGroup.tasks.length }} 项任务，以下名称和顺序来自本计划的工艺快照。</p></div></div>
            <button class="secondary" type="button" :disabled="saving || !isDraft" @click="autoGroup(activeGroup)">自动安排本工序</button>
          </div>

          <article v-for="task in activeGroup.tasks" :key="task.key" class="task-card">
            <div class="task-head">
              <div>
                <span class="task-kind">{{ taskKind(task.item) }}</span>
                <h3>{{ task.name }} <b v-if="task.spec_label">· {{ task.spec_label }}</b></h3>
                <p>{{ task.sources.length ? `${task.sources.length} 条来源任务` : task.order_nos.length ? `${task.order_nos.length} 张来源订单` : '备货任务' }}</p>
              </div>
              <span :class="['task-status', statusTone(task.status)]">{{ statusLabel(task.status) }}</span>
            </div>

            <div class="quantity-summary">
              <article><span>计划数量</span><strong>{{ task.required_label }}</strong></article>
              <article><span>已安排</span><strong>{{ task.arranged_label }}</strong></article>
              <article :class="statusTone(task.status)"><span>{{ task.status === 'over' ? '超排数量' : task.status === 'matched' ? '差额' : '不足数量' }}</span><strong>{{ task.status === 'over' ? quantityLabel(task.diff_qty, task.quantity_unit) : task.remaining_label }}</strong></article>
            </div>

            <div v-if="task.sources.length || task.order_nos.length" class="source-orders">
              <div class="subsection-title"><strong>来源订单</strong><span>订单任务不会因商品相同而丢失</span></div>
              <table v-if="task.sources.length">
                <thead><tr><th>订单号</th><th>客户</th><th>任务数量</th></tr></thead>
                <tbody>
                  <tr v-for="source in task.sources" :key="source.key"><td>{{ source.order_no || '-' }}</td><td>{{ source.customer_name || '-' }}</td><td>{{ source.quantity_label }}</td></tr>
                </tbody>
              </table>
              <div v-else class="order-chips"><span v-for="orderNo in task.order_nos" :key="orderNo">{{ orderNo }}</span></div>
            </div>

            <div class="allocation-section">
              <div class="subsection-title">
                <div><strong>工位产能</strong><span>{{ processingRoastLabel(task.item, task.operation) || '按产能方式编辑批次或承担数量' }}</span></div>
                <div class="allocation-actions">
                  <button type="button" :disabled="saving || !isDraft" @click="$emit('auto', task.item, task.operation)">自动拆分</button>
                  <button v-if="!processingRoastGrams(task.item, task.operation)" type="button" :disabled="saving || !isDraft" @click="$emit('add', task.item, task.operation)">添加工位</button>
                </div>
              </div>
              <div v-for="(split, splitIndex) in taskSplits(task)" :key="split.local_key || split.id" class="allocation-row">
                <div class="capacity-field"><span>{{ processingRoastGrams(task.item, task.operation) && split.custom_batch_size_qty != null ? '自定义投料 · 参考产能' : '工位 / 产能' }}</span><button class="station-link" type="button" :disabled="saving || !isDraft || !canEditWorkstation || !split.workstation_id" @click="openWorkstation(split)">{{ split.workstation || '未选择工位' }}</button><select :aria-label="`${task.name}工位产能`" :value="split.workstation_capacity_id || 0" :disabled="saving || !isDraft" @change="changeCapacity(split, $event)"><option v-if="!processingRoastGrams(task.item, task.operation)" :value="0">请选择适用产能</option><option v-if="split.workstation_capacity_id && !taskCapacities(task, split).some(c => Number(c.id) === Number(split.workstation_capacity_id))" :value="split.workstation_capacity_id">{{ split.workstation_capacity_name || '原产能' }}（不可用）</option><option v-for="capacity in taskCapacities(task, split)" :key="capacity.id" :value="capacity.id">{{ capacityLabel(capacity) }}</option></select></div>
                <label v-if="split.scheduling_mode === 'quantity'" class="quantity-field"><span>承担数量（{{ split.batch_size_unit || task.quantity_unit }}）</span><input :value="split.planned_qty" type="number" min="0" step="0.001" :disabled="saving || !isDraft" @input="$emit('quantity-change', split, $event.target.value)" /></label><div v-else class="metric quantity-field"><span>承担产量（{{ split.batch_size_unit || task.quantity_unit }}）</span><strong>{{ metrics(split).planned_qty }}</strong><small v-if="isLegacyPartialCapacitySplit(split)">历史尾批 · 修改后按整批计算</small></div>
                <div class="metric"><span>预计用时</span><strong>{{ metrics(split).planned_minutes == null ? '未配置参考速度' : `${metrics(split).planned_minutes} 分钟` }}</strong></div>
                <div class="metric"><span>工序成本</span><strong>{{ metrics(split).planned_operation_cost == null ? '未配置参考速度' : `¥${metrics(split).planned_operation_cost}` }}</strong></div>
                <div v-if="!processingRoastGrams(task.item, task.operation)" class="row-actions"><button class="take-all" type="button" :disabled="saving || !isDraft || !!availabilityError(split, task, false)" @click="$emit('take-all', split, task.item)">{{ split.scheduling_mode === 'quantity' ? '承担全部数量' : '承担所有批次' }}</button>
                <button class="remove-button" type="button" :disabled="saving || !isDraft" @click="$emit('remove', split)">删除</button></div>
                <CapacityBatchEditor v-if="split.scheduling_mode !== 'quantity' && split.workstation_capacity_id && !processingRoastGrams(task.item, task.operation)" :split="split" :rows="taskSplits(task)" :item="task.item" :capacities="capacities" :disabled="saving || !isDraft" :can-save-preset="canEditWorkstation" @update="$emit('split-change', split, $event)" @preset-saved="$emit('preset-saved', $event)" />
                <p v-if="availabilityError(split, task)" class="split-error" role="alert">{{ availabilityError(split, task) }}</p>
                <div v-if="batchCards(split).length" class="batch-summary">
                  <span v-for="batch in batchCards(split)" :key="`${split.local_key}-${batch.label}`" :class="{ underfilled: batch.underfilled }">{{ processingRoastGrams(task.item, task.operation) ? '第' + (splitIndex + 1) + '批' : batch.label }} {{ quantityLabel(batch.planned_qty, batch.batch_size_unit) }}<em v-if="batch.underfilled">尾批</em></span>
                </div>
              </div>
              <div v-if="roastIssue(task)" class="empty-allocation">{{ roastIssue(task) }}</div>
              <div v-else-if="!taskSplits(task).length" class="empty-allocation">尚未安排工位。保存草稿允许暂缺，确认安排前必须补齐。</div>
            </div>
          </article>
        </section>

        <section v-else class="workspace-state">本计划没有可拆分的工序，请先检查工艺路线。</section>
      </main>

      <aside class="review-panel">
        <div class="review-title"><button type="button" class="review-toggle" :aria-expanded="reviewExpanded" aria-controls="capacity-review-details" @click="reviewExpanded = !reviewExpanded">{{ reviewExpanded ? '收起' : '展开' }}</button><span class="section-index">核对</span><div><h2>拆分核对</h2><p>按任务逐项判断，合计相同也不能抵消单项差异。</p></div></div>
        <p class="review-summary">{{ readiness.short_count }} 项不足 · {{ readiness.over_count }} 项超排<span v-if="readiness.missing_count"> · {{ readiness.missing_count }} 项未安排</span></p>
        <div v-if="previewLoading" class="review-loading">正在重新计算…</div>
        <div v-if="previewError" class="review-error">{{ previewError }}</div>
        <div v-show="reviewExpanded" id="capacity-review-details" class="review-list">
          <article v-for="group in groups" :key="`review-${group.key}`">
            <div class="review-operation"><strong>{{ group.operation }}</strong><span :class="statusTone(groupStatus(group))">{{ statusLabel(groupStatus(group)) }}</span></div>
            <div v-for="task in group.tasks" :key="`review-${task.key}`" class="review-task"><div><strong>{{ task.name }}</strong><small>{{ task.spec_label || taskKind(task.item) }}</small></div><div><span>{{ task.arranged_label }} / {{ task.required_label }}</span><em :class="statusTone(task.status)">{{ statusLabel(task.status) }}</em></div></div>
          </article>
        </div>
        <p v-if="hasCustomerRoast" class="review-note">客户烘焙按确认的重量各排一批，自定义投料沿用所选工位的工时和费率。</p>
        <p v-else class="review-note">不足和超排仅作数量提示，均可确认安排并继续提交计划。</p>
        <div v-show="reviewExpanded" class="source-check">
          <strong>用料与来源</strong>
          <p v-if="sourceIssueCount">仍有 {{ sourceIssueCount }} 项来源或供应问题；可先保存拆分，返回计划详情继续处理。</p>
          <p v-else>当前计划没有来源仓库或供应缺口阻断。</p>
        </div>
        <div v-show="reviewExpanded" class="review-note"><strong>提交前核对</strong><p>请先保存并核对产能安排，满足物料条件后提交生成工单。</p></div>
      </aside>
    </div>

    <Teleport to="body">
      <div v-if="editingWorkstation" class="workstation-overlay" @click.self="closeWorkstation">
        <section class="workstation-drawer" role="dialog" aria-modal="true" aria-label="编辑工位及产能" @keydown.esc.stop="closeWorkstation">
          <header><div><strong>工位设置</strong><p>保存会更新全局工位配置，并刷新本次拆分；产能拆分仍需单独保存。</p></div><button type="button" @click="closeWorkstation">关闭</button></header>
          <ManufacturingWorkstationEditor ref="workstationEditor" embedded :workstation-id="editingWorkstation.workstation_id" :capacity-id="editingWorkstation.workstation_capacity_id" @updated="$emit('workstations-updated', $event)" />
        </section>
      </div>
    </Teleport>
    <footer class="workspace-footer">
      <div><strong>{{ footerTitle }}</strong><span>{{ footerHint }}</span></div>
      <div class="footer-actions">
        <button class="secondary" type="button" :disabled="saving" @click="$emit('back')">上一步：物料准备</button>
        <button class="secondary" type="button" :disabled="saving || hasInvalidRows || (!dirty && !needsSupplyRecheck)" @click="$emit('save')">{{ saving ? '正在保存…' : '保存草稿' }}</button>
        <button class="primary" type="button" :disabled="!canSubmit" @click="$emit('submit')">提交生成工单</button>
      </div>
    </footer>
  </section>
</template>

<script setup>
import { computed, ref, watch, onMounted } from 'vue'
import ManufacturingWorkstationEditor from './ManufacturingWorkstationEditor.vue'
import CapacityBatchEditor from './CapacityBatchEditor.vue'
import { fetchCurrentActor } from '../api/auth'
import { actorHasFullViewAccess } from '../lib/menu-permissions'
import {
  applicableOperationCapacities,
  processingRoastGrams,
  processingRoastLabel,
  roastAllocationError,
  isLegacyPartialCapacitySplit,
  capacitySplitAvailabilityError,
  capacitySplitMatchesOperation,
  buildProductionPlanCapacityGroups,
  operationSplitPreviewStatusLabel,
  operationSplitPreviewStatusTone,
  plannedCapacitySplitMetrics,
  productionPlanCapacityReadiness,
  productionPlanSplitBatchCards,
} from '../lib/produce-plan'

const props = defineProps({
  detail: { type: Object, required: true },
  rows: { type: Array, default: () => [] },
  capacities: { type: Array, default: () => [] },
  preview: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  previewLoading: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  error: { type: String, default: '' },
  previewError: { type: String, default: '' },
  dirty: { type: Boolean, default: false },
  needsSupplyRecheck: { type: Boolean, default: false },
  submissionReady: { type: Boolean, default: false },
})
const emit = defineEmits(['back', 'save', 'confirm', 'submit', 'refresh', 'auto', 'add', 'remove', 'capacity-change', 'batch-change', 'quantity-change', 'take-all', 'workstations-updated', 'split-change', 'preset-saved'])

const groups = computed(() => buildProductionPlanCapacityGroups(props.detail, props.preview || {}))
const activeGroupKey = ref('')
const reviewExpanded = ref(typeof window === 'undefined' || !window.matchMedia?.('(max-width: 1120px)')?.matches)
const actor = ref(null)
const canEditWorkstation = computed(() => actorHasFullViewAccess(actor.value) || (actor.value?.permissions || []).includes('bom.write'))
const editingWorkstation = ref(null)
const workstationEditor = ref(null)
onMounted(async () => { actor.value = await fetchCurrentActor().catch(() => null) })
function openWorkstation(split) { if (canEditWorkstation.value && isDraft.value) editingWorkstation.value = { workstation_id: Number(split.workstation_id), workstation_capacity_id: Number(split.workstation_capacity_id) } }
function closeWorkstation() {
  if (workstationEditor.value?.hasUnsavedChanges && !window.confirm('工位设置有未保存修改，确认关闭？')) return
  editingWorkstation.value = null
}
function availabilityError(split, task, checkInput = true) { return capacitySplitAvailabilityError(checkInput ? split : { ...split, batch_input: false, planned_qty: undefined }, task.item, task.operation, props.capacities) }
function roastIssue(task) { return roastAllocationError(task.item, task.operation, taskSplits(task)) }
const roastTasks = computed(() => groups.value.flatMap(group => group.tasks).filter(task => processingRoastGrams(task.item, task.operation)))
const hasCustomerRoast = computed(() => roastTasks.value.length > 0)
const needsRoastCorrection = computed(() => roastTasks.value.some(task => !!roastIssue(task)))
const hasInvalidRows = computed(() => groups.value.some(group => group.tasks.some(task => taskSplits(task).some(split => !!availabilityError(split, task)))))
watch(groups, (next) => { if (!next.some((group) => group.key === activeGroupKey.value)) activeGroupKey.value = next[0]?.key || '' }, { immediate: true })
const activeGroup = computed(() => groups.value.find((group) => group.key === activeGroupKey.value) || groups.value[0] || null)
const activeGroupIndex = computed(() => String(Math.max(0, groups.value.findIndex((group) => group.key === activeGroup.value?.key)) + 1).padStart(2, '0'))
const readiness = computed(() => productionPlanCapacityReadiness(props.preview || {}))
const isDraft = computed(() => String(props.detail?.status || '') === 'draft')
const productNames = computed(() => [...new Set((props.detail?.items || []).map((item) => item.output_name || item.product_name).filter(Boolean))])
const productSummary = computed(() => productNames.value.slice(0, 2).join('、') || '备货计划')
const itemCount = computed(() => (props.detail?.items || []).length)
const orderCount = computed(() => new Set((props.detail?.items || []).flatMap((item) => (item.demand_sources || []).map((row) => row.order_no).concat(String(item.order_nos || '').split(','))).map((value) => String(value || '').trim()).filter(Boolean)).size)
const pendingMaterials = computed(() => (props.detail?.component_sources || []).flatMap((source) => {
  const grams = Math.max(0, Number(source.required_g || 0) - Number(source.wip_covered_g || 0))
  const units = Math.max(0, Number(source.required_units || 0) - Number(source.wip_covered_units || 0))
  if (!grams && !units) return []
  const unit = String(source.unit || '').toLowerCase()
  const missing = grams ? `${unit === 'kg' ? Number((grams / 1000).toFixed(6)) : grams} ${unit === 'kg' ? 'kg' : 'g'}` : `${units} ${source.unit || '件'}`
  return [{ id: source.id, name: source.component_name || '物料', missing_label: missing, handled_by_selection: source.allocation_mode === 'semi_finished_selected' && (Number(source.transfer_g || 0) > 0 || Number(source.transfer_units || 0) > 0) && !Number(source.shortage_g || 0) && !Number(source.shortage_units || 0) }]
}))
const unhandledMaterials = computed(() => pendingMaterials.value.filter(row => !row.handled_by_selection))
const pendingTransferDocuments = computed(() => [...new Map((props.detail?.material_transfer_documents || [])
  .filter(row => row.status === 'draft').map(row => [Number(row.id), row])).values()])
const canSubmit = computed(() => !props.saving && !props.previewLoading && !props.previewError && !hasInvalidRows.value && !needsRoastCorrection.value && readiness.value.can_confirm && !props.dirty && !props.needsSupplyRecheck && !!props.submissionReady && pendingMaterials.value.length === 0 && pendingTransferDocuments.value.length === 0)
const sourceIssueCount = computed(() => (props.detail?.readiness?.issues || []).filter((issue) => ['source', 'supply'].includes(String(issue.category || ''))).length)
const readinessTitle = computed(() => needsRoastCorrection.value ? '烘焙批次待核对' : readiness.value.can_confirm ? '产能已安排' : readiness.value.missing_count ? `${readiness.value.missing_count} 项未安排` : '正在核对')
const readinessHint = computed(() => hasCustomerRoast.value ? '请按客户确认的批次安排烘焙' : readiness.value.can_confirm ? '不足或超排均可继续' : '草稿仍可保存')
const footerTitle = computed(() => props.dirty ? '当前拆分尚未保存' : readiness.value.can_confirm ? '产能安排已保存' : '拆分已保存，仍有工序未安排')
const footerHint = computed(() => needsRoastCorrection.value ? '请核对烘焙批次后再提交。' : readiness.value.missing_count ? `${readiness.value.missing_count} 项工序尚未安排工位；可先保存草稿。` : hasCustomerRoast.value ? '烘焙各批数量确认且物料齐套后可生成工单。' : '不足或超排不阻止提交，物料齐套后可生成工单。')

function statusLabel(status) { return operationSplitPreviewStatusLabel(status) }
function statusTone(status) { return operationSplitPreviewStatusTone(status) }
function taskKind(item) { return String(item?.output_type || 'product') === 'material' ? '自制物料' : '商品任务' }
function operationIdentity(row = {}) { return { seq: Number(row.seq || row.operation_seq || row.sequence_no || 0), id: Number(row.operation_id || row.id || 0), name: String(row.operation || row.name || '').trim() } }
function splitMatches(split, operation) { return capacitySplitMatchesOperation(split, operation) }
function taskSplits(task) { return props.rows.filter((split) => Number(split.production_plan_item_id || 0) === Number(task.item.id || 0) && splitMatches(split, task.operation)) }
function taskCapacities(task, split) { return applicableOperationCapacities(task.operation, props.capacities, task.item, split) }
function metrics(split) { return plannedCapacitySplitMetrics(split) }
function batchCards(split) { return productionPlanSplitBatchCards(split) }
function quantityLabel(value, unit = '') { const number = Number(value || 0); return `${Number(number.toFixed(3)).toLocaleString('zh-CN', { maximumFractionDigits: 3 })}${unit || ''}` }
function capacityLabel(capacity) { const details = capacity.scheduling_mode === 'quantity' ? (capacity.throughput_per_hour > 0 ? `${capacity.throughput_per_hour}${capacity.batch_size_unit}/小时` : '未配置参考速度') : `${quantityLabel(capacity.batch_size_qty, capacity.batch_size_unit)} / 批 · ${capacity.standard_minutes || 0} 分钟`; return `${capacity.workstation || '未命名工位'} / ${capacity.name || '未命名产能'} · ${details}` }
function changeCapacity(split, event) { emit('capacity-change', split, Number(event.target.value || 0)) }
function changeBatchCount(split, event) { emit('batch-change', split, event.target.value) }
function groupStatus(group) { const statuses = group.tasks.map((task) => task.status); if (statuses.some((status) => ['short', 'missing'].includes(status))) return 'short'; if (statuses.some((status) => status === 'over')) return 'over'; return statuses.length ? 'matched' : 'missing' }
function autoGroup(group) { for (const task of group.tasks) emit('auto', task.item, task.operation) }
</script>

<style scoped>
.allocation-row{grid-template-columns:minmax(220px,1.4fr) minmax(110px,.7fr) 90px 85px 140px!important}
@media(max-width:760px){.allocation-row{grid-template-columns:1fr!important}}
.plan-steps{display:flex;gap:32px;margin-top:16px;color:#677772}.plan-steps strong{color:#16834f}.station-link{border:0;background:none;color:#1669b2;text-align:left;font-weight:700;padding:0;cursor:pointer}.row-actions{display:flex;flex-wrap:wrap;gap:6px;align-items:center}.take-all{border:1px solid #bad7c6;border-radius:6px;color:#11653e;background:#eff8f2;padding:6px;cursor:pointer}.split-error{grid-column:1/-1;margin:0;color:#a33e31;font-size:12px}.quantity-field small{color:#92580b;font-size:11px}.review-title{flex-wrap:wrap}.review-toggle{margin-left:auto;order:3;border:0;background:#edf4f0;color:#11653e;padding:5px 9px;cursor:pointer}.review-summary{font-size:12px;color:#677772}.workstation-overlay{position:fixed;inset:0;background:#142a2666;z-index:1000;display:flex;justify-content:flex-end}.workstation-drawer{width:min(900px,100vw);height:100%;overflow:auto;background:#fff;box-shadow:-8px 0 24px #0002}.workstation-drawer>header{position:sticky;top:0;z-index:2;display:flex;justify-content:space-between;gap:20px;padding:16px;background:#f4faf6;border-bottom:1px solid #dde6e1}.workstation-drawer>header p{font-size:12px;color:#61716b;margin:6px 0 0}


.capacity-workspace{--ink:#162f29;--muted:#677772;--line:#dde6e1;--green:#16834f;--green-dark:#11653e;--green-soft:#eaf6ef;--amber:#c66a0b;--amber-soft:#fff7e9;min-height:100vh;background:#f7f9f7;color:var(--ink);padding-bottom:82px}.workspace-header{padding:18px 28px;background:rgba(255,255,255,.97);border-bottom:1px solid var(--line);box-shadow:0 6px 22px rgba(22,47,41,.05)}.back-button{border:0;background:none;color:#1669b2;font-weight:700;padding:0;margin-bottom:12px;cursor:pointer}.header-main,.title-row,.operation-overview>div,.operation-heading,.operation-heading>div,.task-head,.subsection-title,.allocation-actions,.review-title,.review-operation,.workspace-footer{display:flex;align-items:center}.header-main{justify-content:space-between;gap:20px}.eyebrow,.section-index,.task-kind{font-size:11px;font-weight:800;letter-spacing:.06em;color:#71817c}.title-row{gap:10px;margin:4px 0}.title-row h1{font-size:25px;margin:0}.header-main p,.operation-overview p,.operation-heading p{margin:0;color:var(--muted);font-size:13px}.status-pill,.unsaved-pill,.task-status{padding:5px 9px;border-radius:6px;font-size:12px;font-weight:800}.status-pill{background:#eef2f0}.unsaved-pill{background:#fff0d8;color:#92580b}.plan-summary{display:grid;grid-template-columns:1.4fr .8fr .8fr 1fr;gap:10px;margin-top:16px;padding:13px 16px;border-radius:10px;background:linear-gradient(90deg,#edf8f2,#f5faf7)}.plan-summary article{display:grid;gap:2px;min-width:0;padding-right:12px;border-right:1px solid #dcebe3}.plan-summary article:last-child{border:0}.plan-summary span,.plan-summary small{font-size:11px;color:var(--muted)}.plan-summary strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.workspace-body{display:grid;grid-template-columns:minmax(0,1fr) 310px;gap:20px;max-width:1480px;margin:0 auto;padding:22px 28px}.workspace-main{display:grid;gap:16px}.operation-overview,.operation-section,.review-panel{background:#fff;border:1px solid var(--line);border-radius:12px;box-shadow:0 7px 24px rgba(22,47,41,.04)}.operation-overview{padding:18px 20px}.operation-overview>div{align-items:flex-start;gap:10px}.operation-overview h2,.operation-heading h2,.review-title h2{margin:0 0 4px;font-size:18px}.section-index,.operation-seq{display:grid;place-items:center;min-width:34px;height:26px;border-radius:6px;background:var(--green-soft);color:var(--green);font-size:12px;font-weight:850}.operation-tabs{display:flex;gap:8px;margin-top:15px;overflow-x:auto}.operation-tabs button{display:grid;grid-template-columns:auto 1fr auto;align-items:center;gap:8px;min-width:180px;padding:10px 12px;border:1px solid var(--line);border-radius:8px;background:#fff;color:var(--ink);text-align:left;cursor:pointer}.operation-tabs button.active{border-color:#7fc39f;background:var(--green-soft);box-shadow:inset 3px 0 var(--green)}.operation-tabs button>span{display:grid;place-items:center;width:24px;height:24px;border-radius:50%;background:#edf2ef;color:var(--green);font-size:11px}.operation-tabs em,.review-operation span,.review-task em{font-size:11px;font-style:normal;font-weight:800}.matched{color:var(--green-dark)}.short,.missing{color:#b85c0a}.over{color:#8a4b12}.operation-section{padding:20px}.operation-heading{justify-content:space-between;gap:18px;padding-bottom:16px;border-bottom:1px solid var(--line)}.operation-heading>div{gap:11px}.operation-heading p{font-size:12px}.task-card{margin-top:16px;padding:17px;border:1px solid var(--line);border-radius:11px;background:#fff}.task-head{justify-content:space-between;gap:20px}.task-head h3{font-size:16px;margin:4px 0}.task-head h3 b{font-weight:650;color:#52645e}.task-head p{margin:0;font-size:11px;color:var(--muted)}.task-status.matched{background:var(--green-soft)}.task-status.short,.task-status.missing,.task-status.over{background:var(--amber-soft)}.quantity-summary{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;margin:14px 0}.quantity-summary article{display:grid;gap:3px;padding:10px 12px;border-radius:8px;background:#f4f7f5}.quantity-summary span{font-size:11px;color:var(--muted)}.quantity-summary strong{font-size:17px}.subsection-title{justify-content:space-between;gap:12px;margin-bottom:9px}.subsection-title>div{display:grid;gap:2px}.subsection-title span{font-size:11px;color:var(--muted);margin-left:8px}.source-orders{padding:12px;border:1px solid #e6ece8;border-radius:8px;background:#fbfcfb}.source-orders table{width:100%;border-collapse:collapse;font-size:12px}.source-orders th,.source-orders td{padding:7px 9px;border-top:1px solid #e9eeeb;text-align:left}.source-orders th{color:#687873;background:#f1f4f2}.order-chips{display:flex;flex-wrap:wrap;gap:6px}.order-chips span{padding:5px 8px;border-radius:5px;background:#eef3f0;font-size:12px}.allocation-section{margin-top:14px}.allocation-actions{gap:6px}.allocation-actions button{border:0;background:none;color:#14724a;font-weight:750;cursor:pointer}.allocation-row{display:grid;grid-template-columns:minmax(220px,1.4fr) minmax(110px,.7fr) 78px 90px 85px 110px;align-items:end;gap:9px;padding:12px;border:1px solid var(--line);border-radius:9px;margin-top:8px;background:#fcfdfc}.allocation-row label,.allocation-row .capacity-field,.metric{display:grid;gap:4px}.allocation-row label>span,.capacity-field>span,.metric span{font-size:10px;color:var(--muted)}select,input{width:100%;box-sizing:border-box;min-height:36px;border:1px solid #cfdad5;border-radius:7px;background:#fff;padding:6px 8px;color:var(--ink)}.metric{padding-bottom:4px}.metric strong{font-size:12px}.remove-button{height:36px;border:0;background:none;color:#a33e31;font-weight:700;cursor:pointer}.batch-summary{grid-column:1/-1;display:flex;flex-wrap:wrap;gap:6px;padding-top:5px}.batch-summary>span{padding:4px 7px;border-radius:5px;background:#edf4f0;color:#3f5c51;font-size:10px}.batch-summary>span.underfilled{background:var(--amber-soft);color:#9a580b}.batch-summary em{font-style:normal;margin-left:4px}.empty-allocation{padding:12px;border:1px dashed #d8c7a9;border-radius:8px;background:#fffaf1;color:#8a5a20;font-size:12px}.review-panel{position:sticky;top:12px;align-self:start;padding:18px}.review-title{align-items:flex-start;gap:9px}.review-title p{margin:0;color:var(--muted);font-size:11px;line-height:1.5}.review-loading,.review-error{margin-top:12px;padding:9px;border-radius:7px;background:#f4f7f5;font-size:12px}.review-error{background:#fff3ed;color:#a54022}.review-list{display:grid;gap:10px;margin-top:14px}.review-list>article{padding:11px;border:1px solid var(--line);border-radius:8px}.review-operation{justify-content:space-between;padding-bottom:7px;border-bottom:1px solid #edf1ef;font-size:13px}.review-task{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;padding-top:8px}.review-task>div{display:grid;gap:2px}.review-task>div:last-child{text-align:right}.review-task strong,.review-task span{font-size:11px}.review-task small{color:var(--muted);font-size:10px}.over-ack{display:flex;align-items:flex-start;gap:8px;margin-top:12px;padding:10px;border-radius:8px;background:var(--amber-soft);font-size:11px;line-height:1.45}.over-ack input{width:auto;min-height:auto;margin-top:2px}.source-check,.review-note{margin-top:12px;padding:11px;border-radius:8px;background:#f3f6f4}.source-check p,.review-note p{margin:5px 0 0;color:var(--muted);font-size:11px;line-height:1.5}.workspace-footer{position:sticky;bottom:0;z-index:14;justify-content:space-between;gap:20px;padding:13px 28px;background:rgba(255,255,255,.98);border-top:1px solid var(--line);box-shadow:0 -7px 22px rgba(22,47,41,.08)}.workspace-footer>div:first-child{display:grid;gap:2px}.workspace-footer span{font-size:11px;color:var(--muted)}.footer-actions{display:flex;gap:9px}button.primary,button.secondary{min-height:38px;padding:0 15px;border-radius:8px;font-weight:750;cursor:pointer}button.primary{border:1px solid var(--green);background:var(--green);color:#fff}button.secondary{border:1px solid #cbd8d2;background:#fff;color:var(--ink)}button:disabled{opacity:.45;cursor:not-allowed}.workspace-state{padding:42px;text-align:center;color:var(--muted)}.error-state{color:#a54022}
@media(max-width:1120px){.workspace-body{grid-template-columns:1fr}.review-panel{position:relative;top:auto;order:-1}.allocation-row{grid-template-columns:minmax(150px,1.4fr) minmax(95px,1fr) 70px 90px}.plan-summary{grid-template-columns:repeat(2,1fr)}.plan-summary article:nth-child(2){border:0}}
@media(max-width:760px){.workspace-header{position:static}.workspace-header,.workspace-body,.workspace-footer{padding-left:15px;padding-right:15px}.header-main,.workspace-footer{align-items:flex-start;flex-direction:column}.plan-summary,.quantity-summary,.allocation-row{grid-template-columns:1fr}.plan-summary article{border:0;border-bottom:1px solid #dcebe3;padding-bottom:7px}.operation-tabs button{min-width:150px}.allocation-row>*{grid-column:1}.footer-actions{width:100%}.footer-actions button{flex:1}.capacity-workspace{padding-bottom:125px}}
</style>
