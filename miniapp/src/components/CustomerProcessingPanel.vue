<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  createProcessingRequest,
  fetchProcessingCatalog,
  fetchProcessingRequests,
  previewProcessingRequest,
  type DirectShipCatalog,
  type EmployeeOrderProductFamily,
  type EmployeeOrderProductSpec,
  type ProcessingRequest,
  type ProcessingRequestPreview,
} from '../api/customerPortal'
import {
  mergeProcessingTargetLines,
  processingPreviewErrorMessage,
  processingQuantityStep,
  processingMaterialAmount,
  processingPreviewValidationError,
  productionStatusLabel,
} from '../utils/customerFulfillment'
import {
  normalizeProcessingPrefillItems,
  resolveProcessingPrefillLines,
  type ProcessingPrefillDraftLine,
  type ProcessingPrefillItem,
} from '../utils/customerInventory'
import { buildStockProcessingLine, processingStockLabels, selectedProcessingStockRoutes, type ProcessingStockPrefill } from '../utils/processingStockRoute'
import { productSpecLabel, productSpecWeightG } from '../utils/employeeOrder'
import CustomerProcessingQuote from './CustomerProcessingQuote.vue'
import CustomerProductSelector from './CustomerProductSelector.vue'

const props = withDefaults(defineProps<{
  token: string
  customerId: number
  prefillProductId?: number
  prefillSpecG?: number
  prefillBomSpecId?: number
  prefillBomVariantId?: number
  prefillInventoryUnit?: string
  prefillItems?: ProcessingPrefillItem[]
  standalone?: boolean
  stockSource?: ProcessingStockPrefill | null
}>(), {
  prefillProductId: 0,
  prefillSpecG: 0,
  prefillBomSpecId: 0,
  prefillBomVariantId: 0,
  prefillInventoryUnit: '',
  prefillItems: () => [],
  standalone: false,
  stockSource: null,
})

const emit = defineEmits<{ prefillConsumed: [] }>()
type DraftLine = ProcessingPrefillDraftLine
const loading = ref(false)
const submitting = ref(false)
const errorMessage = ref('')
const prefillWarning = ref('')
const catalog = ref<DirectShipCatalog>({ current_customer_id: 0, product_families: [] })
const requests = ref<ProcessingRequest[]>([])
const lines = ref<DraftLine[]>([])
const stockRoutes = computed(() => props.stockSource ? selectedProcessingStockRoutes(props.stockSource) : [])
const stockOptions = computed(() => stockRoutes.value.map(route => `${route.product_name} · ${route.spec_name}`))
const selectedStockTarget = ref(-1)
const stockTitle = computed(() => props.stockSource ? processingStockLabels[props.stockSource.action] : '提交生产工单')

function selectStockTarget(index: number) {
  const route = stockRoutes.value[index]
  if (!route) return
  selectedStockTarget.value = index
  lines.value = [buildStockProcessingLine(route)]
  schedulePreview()
}
const note = ref('')
const expectedCompletionDate = ref('')
const idempotencyKey = ref(newProcessingIdempotencyKey())
const showCreate = ref(props.standalone)
const preview = ref<ProcessingRequestPreview | null>(null)
let previewTimer: ReturnType<typeof setTimeout> | null = null
let previewVersion = 0
let prefillApplied = false
const readyToSubmit = computed(() => Boolean(preview.value && preview.value.configuration_valid !== false && preview.value.can_submit))
const submissionBlock = computed(() => {
  if (props.stockSource) return preview.value?.can_submit === false ? '请调整数量后再提交' : ''
  return readyToSubmit.value ? '' : '商品不可用或生产配置不完整'
})

function newProcessingIdempotencyKey(): string {
  return `mini-processing-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

async function load() {
  loading.value = true
  errorMessage.value = ''
  try {
    if (props.stockSource) {
      if (stockRoutes.value.length === 1 && selectedStockTarget.value < 0) selectStockTarget(0)
      return
    }
    const [catalogValue, requestValue] = await Promise.all([
      fetchProcessingCatalog(props.token),
      fetchProcessingRequests(props.token),
    ])
    catalog.value = catalogValue
    requests.value = requestValue.rows || []
    applyPrefill()
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '生产工单加载失败'
  } finally {
    loading.value = false
  }
}

function applyPrefill() {
  if (prefillApplied) return
  const requested = normalizeProcessingPrefillItems(
    props.prefillItems?.length
      ? props.prefillItems
      : (props.prefillProductId > 0 ? [{
          product_id: props.prefillProductId,
          bom_spec_id: props.prefillBomSpecId,
          bom_variant_id: props.prefillBomVariantId,
          spec_g: props.prefillSpecG,
          inventory_unit: props.prefillInventoryUnit,
          product_name: `商品 ${props.prefillProductId}`,
        }] : []),
  )
  if (!requested.length) return
  prefillApplied = true
  const resolved = resolveProcessingPrefillLines(requested, catalog.value.product_families || [])
  lines.value.push(...resolved.lines.map((item) => ({ ...item, qty: 0 })))
  if (resolved.unavailable.length) {
    prefillWarning.value = `以下商品当前不可生产（商品不可用或未配置有效 BOM），无法添加生产工单：${resolved.unavailable
      .map((item) => item.product_name || item.sku_code || `商品 ${item.product_id}`)
      .join('、')}`
  }
  emit('prefillConsumed')
}

function addProduct(value: { family: EmployeeOrderProductFamily; spec: EmployeeOrderProductSpec }) {
  const bomSpecID = Number(value.spec.bom_spec_id || 0)
  const bomVariantID = Number(value.spec.bom_variant_id || 0)
  const canonical = bomSpecID > 0 || bomVariantID > 0
  const productID = canonical
    ? Number(value.family.parent_product_id || value.spec.product_id || 0)
    : Number(value.spec.sku_id || value.spec.product_id || 0)
  const specG = canonical ? 0 : productSpecWeightG(value.spec)
  const existing = lines.value.find((item) => (
    item.product_id === productID
    && Number(item.bom_spec_id || 0) === bomSpecID
    && Number(item.bom_variant_id || 0) === bomVariantID
    && item.spec_g === specG
  ))
  if (existing) existing.qty += 1
  else lines.value.push({
    product_id: productID,
    bom_spec_id: canonical ? bomSpecID : undefined,
    bom_variant_id: canonical ? bomVariantID : undefined,
    product_name: value.spec.sku_name || value.family.customer_product_display_name || value.family.name,
    spec_g: specG,
    spec_label: productSpecLabel(value.spec),
    inventory_unit: canonical ? String(value.spec.inventory_unit || '').trim() : undefined,
    qty: 1,
  })
  schedulePreview()
}

function removeLine(index: number) {
  lines.value.splice(index, 1)
  schedulePreview()
}

function changeLineQty(index: number, delta: number) {
  const line = lines.value[index]
  if (!line) return
  line.qty = Math.max(0, Number(line.qty || 0) + delta)
  schedulePreview()
}

function lineOperations(line:DraftLine) {
  return catalog.value.targets?.find(t=>t.product_id===line.product_id && (t.bom_spec_id||0)===(line.bom_spec_id||0) &&
    (t.bom_variant_id||0)===(line.bom_variant_id||0) && (t.spec_g||0)===(line.spec_g||0))?.operations || []
}
function chooseSteps(line:DraftLine,event:{detail:{value:string[]}}) {
  line.operation_step_ids=event.detail.value.map(Number)
  schedulePreview()
}
function previewForLine(line: DraftLine) {
  return (preview.value?.items || []).find((item) => (
    Number(item.product_id || 0) === Number(line.product_id || 0)
    && Number(item.bom_spec_id || 0) === Number(line.bom_spec_id || 0)
    && Number(item.bom_variant_id || 0) === Number(line.bom_variant_id || 0)
    && Number(item.spec_g || 0) === Number(line.spec_g || 0)
  ))
}

function validateDraft(): string {
  return processingPreviewValidationError(lines.value, expectedCompletionDate.value, { requireCompletionDate: !props.stockSource })
}

function schedulePreview() {
  previewVersion += 1
  preview.value = null
  errorMessage.value = ''
  if (previewTimer) clearTimeout(previewTimer)
  if (validateDraft()) return
  previewTimer = setTimeout(() => { void runPreview() }, 300)
}

function payload() {
  const stock = props.stockSource
  return {
    idempotency_key: idempotencyKey.value,
    items: mergeProcessingTargetLines(lines.value.map(({
      product_id,
      bom_spec_id,
      bom_variant_id,
      inventory_unit,
      spec_g,
      operation_step_ids,
      qty,
    }) => ({
      operation_step_ids,
      product_id,
      bom_spec_id,
      bom_variant_id,
      inventory_unit,
      spec_g,
      qty: Number(qty || 0),
    }))).map(item => stock ? { ...item, stock_source: stock.source, stock_action: stock.action } : item),
    note: note.value.trim(),
    expected_completion_date: expectedCompletionDate.value,
  }
}

function targetSpecLabel(item: {
  bom_spec_id?: number
  spec_name?: string
  bom_spec_name?: string
  spec_label?: string
  inventory_unit?: string
  spec_g?: number
}): string {
  if (Number(item.bom_spec_id || 0) > 0) {
    return String(item.spec_name || item.bom_spec_name || item.spec_label || '').trim() || '当前 BOM 规格'
  }
  return String(item.spec_label || '').trim() || `${Number(item.spec_g || 0)}g`
}

function targetQtyLabel(item: { qty?: number; inventory_unit?: string; bom_spec_id?: number }): string {
  const unit = Number(item.bom_spec_id || 0) > 0 ? String(item.inventory_unit || '').trim() : '件'
  return `${Number(item.qty || 0)} ${unit || '件'}`
}

async function runPreview() {
  const requestVersion = ++previewVersion
  const missingStep=lines.value.some(line=>lineOperations(line).length && !line.operation_step_ids?.length)
  const validationError = missingStep ? '请选择要加工的工序' : validateDraft()
  if (validationError) { errorMessage.value = validationError; return }
  errorMessage.value = ''
  try {
    const value = await previewProcessingRequest(props.token, payload())
    if (requestVersion !== previewVersion) return
    preview.value = value
    errorMessage.value = ''
  } catch (error) {
    if (requestVersion !== previewVersion) return
    errorMessage.value = processingPreviewErrorMessage(error, !props.stockSource)
  }
}

async function submit() {
  if (submitting.value || !readyToSubmit.value) {
    errorMessage.value = submissionBlock.value || '请先完成 BOM 试算'
    return
  }
  submitting.value = true
  errorMessage.value = ''
  try {
    const created = await createProcessingRequest(props.token, payload())
    lines.value = []
    preview.value = null
    note.value = ''
    expectedCompletionDate.value = ''
    idempotencyKey.value = newProcessingIdempotencyKey()
    showCreate.value = false
    uni.showToast({ title: '生产工单申请已提交', icon: 'success' })
    if (props.standalone) {
      uni.redirectTo({ url: `/pages/processing-request-detail/processing-request-detail?id=${created.id}` })
      return
    }
    await load()
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '生产工单提交失败'
  } finally {
    submitting.value = false
  }
}

function openCreate() {
  uni.navigateTo({ url: '/pages/processing-request-create/processing-request-create' })
}

function openDetail(requestID: number) {
  uni.navigateTo({ url: `/pages/processing-request-detail/processing-request-detail?id=${requestID}` })
}

function cancelCreate() {
  if (props.standalone) uni.navigateBack()
  else showCreate.value = false
}

onMounted(() => { void load() })
onBeforeUnmount(() => { if (previewTimer) clearTimeout(previewTimer) })
</script>

<template>
  <view class="workspace">
    <view v-if="showCreate" class="panel create-panel">
      <text class="title">{{ stockTitle }}</text>
      <view v-if="stockSource" class="stock-source">
        <text class="subtitle">加工原料</text><text>{{ stockSource.name }}</text>
        <picker v-if="stockOptions.length > 1" :value="Math.max(0, selectedStockTarget)" :range="stockOptions" @change="selectStockTarget(Number($event.detail.value))">
          <view class="stock-picker">{{ stockOptions[selectedStockTarget] || '请选择成品规格' }} ›</view>
        </picker>
        <text v-if="!stockOptions.length" class="warning">当前没有可加工的规格，请返回库存刷新。</text>
      </view>
      <text v-else class="hint">只选择目标 SKU、规格和数量；系统按当前有效 BOM 自动汇总物料需求，提交时重新核对并立即预订物料。</text>
      <text v-if="prefillWarning" class="warning">{{ prefillWarning }}</text>
      <CustomerProductSelector v-if="!stockSource" :families="catalog.product_families" :customer-id="customerId" @select="addProduct" />
      <view v-for="(line, index) in lines" :key="`${line.product_id}:${line.bom_spec_id || 0}:${line.bom_variant_id || 0}:${line.spec_g}`" class="line">
        <view class="line-copy"><text class="line-name">{{ line.product_name }}</text><text class="hint">{{ line.spec_label }}</text></view>
        <view class="qty-stepper">
          <text class="hint">目标数量（{{ line.inventory_unit || '件' }}）</text>
          <button class="qty-button" :disabled="Number(line.qty || 0) <= 0" @tap="changeLineQty(index, -1)">−</button>
          <input v-model.number="line.qty" class="qty" :type="processingQuantityStep(line.inventory_unit) === 1 ? 'number' : 'digit'" @input="schedulePreview" />
          <button class="qty-button" @tap="changeLineQty(index, 1)">+</button>
        </view>
        <button v-if="!stockSource" class="remove" @tap="removeLine(index)">删除</button>
        <checkbox-group v-if="!stockSource && lineOperations(line).length" class="process-steps" @change="chooseSteps(line,$event)">
          <label v-for="op in lineOperations(line)" :key="op.step_id"><checkbox :value="String(op.step_id)" :checked="line.operation_step_ids?.includes(op.step_id)" />{{ op.operation_name }} · {{ op.output_name }}</label>
        </checkbox-group>
        <text v-if="previewForLine(line)" class="max-production">最大可生产 {{ previewForLine(line)?.max_producible_qty }} {{ line.inventory_unit || '件' }}</text>
      </view>
      <textarea v-if="!stockSource" v-model="note" class="textarea" placeholder="生产要求（可选）" />
      <view v-if="!stockSource" class="field-row"><text class="hint">期望完成日期</text><input v-model="expectedCompletionDate" class="date-input" type="date" @change="schedulePreview" /></view>
      <button class="secondary" :disabled="loading || (Boolean(stockSource) && !lines.length)" @tap="runPreview">{{ stockSource ? '核对原料和数量' : 'BOM 试算' }}</button>

      <view v-if="preview" class="preview">
        <text :class="preview.materials_ready ? 'ready' : 'warning'">{{ preview.materials_ready ? '当前物料齐套；提交后立即预订物料' : '当前物料有缺口，不能提交；请按最大可生产数量调整' }}</text>
        <text class="subtitle">{{ stockSource ? '预计产出' : '目标商品' }}</text>
        <view v-for="item in preview.items" :key="item.line_no" class="preview-row">
          <text>{{ item.product_name }} · {{ targetSpecLabel(item) }} · {{ targetQtyLabel(item) }}</text>
          <text v-if="!stockSource" class="hint">BOM {{ item.bom_version_no || '未配置' }}{{ item.bom_inherited ? '（继承父商品）' : '' }} · 最大可生产 {{ item.max_producible_qty }} {{ item.inventory_unit || '件' }}</text>
        </view>
        <view v-if="stockSource && preview.stock_input" class="preview-row">
          <text>需用 {{ stockSource.name }} {{ preview.stock_input.required_g / 1000 }} kg</text>
          <text class="hint">本原料可加工 {{ preview.stock_input.available_g / 1000 }} kg</text>
        </view>
        <view v-if="stockSource && preview.items[0]?.operations?.length" class="preview-row">
          <text class="hint">{{ preview.items[0].operations.map(op => op.operation_name).join(' → ') }}</text>
        </view>
        <CustomerProcessingQuote :quote="preview.pricing_quote" />
        <text class="subtitle">汇总物料</text>
        <view v-for="item in preview.materials" :key="`${item.material_id}:${item.component_type}`" class="preview-row" :class="{ shortage: item.shortage_g > 0 || item.shortage_units > 0 }">
          <text>{{ item.material_name }} · 需求 {{ processingMaterialAmount(item,'required') }}</text>
          <text v-if="!stockSource" class="hint">客户库存 {{ processingMaterialAmount(item,'customer_inventory') }}；客户在制品 {{ processingMaterialAmount(item,'customer_wip') }} · 虚拟可用 {{ processingMaterialAmount(item,'virtual_available') }}</text>
          <text v-if="!stockSource" class="hint">工厂库存 {{ processingMaterialAmount(item,'factory_inventory') }}；工厂在制品 {{ processingMaterialAmount(item,'factory_wip') }}；已有预留 {{ processingMaterialAmount(item,'reserved') }}</text>
          <text v-if="item.shortage_g > 0 || item.shortage_units > 0" class="danger">缺口 {{ processingMaterialAmount(item,'shortage') }}</text>
        </view>
      </view>
      <text v-if="submissionBlock" class="submission-block">{{ submissionBlock }}</text>
      <button class="primary" :disabled="submitting || !readyToSubmit" @tap="submit">{{ stockSource ? '提交加工申请' : '提交生产工单' }}</button>
      <button v-if="!stockSource" class="secondary" @tap="cancelCreate">取消新建</button>
    </view>

    <view v-if="!standalone" class="panel requests-panel">
      <view class="request-head"><text class="title">生产工单</text><button class="primary compact" @tap="openCreate">新建工单</button></view>
      <view v-for="item in requests" :key="item.id" class="request" @tap="openDetail(item.id)">
        <view class="request-head"><text class="line-name">{{ item.request_no }}</text><text class="status">{{ productionStatusLabel(item.status) }}</text></view>
        <text class="hint">申请 {{ item.created_at }}{{ item.expected_completion_date ? ` · 期望 ${item.expected_completion_date}` : '' }}</text>
        <view v-for="target in item.items || []" :key="target.id || target.line_no" class="preview-row">
          <text>{{ target.product_name }} · {{ targetSpecLabel(target) }} · {{ targetQtyLabel(target) }}</text>
          <text class="hint">{{ productionStatusLabel(target.status) }}{{ target.work_order_no ? ` · ${target.work_order_no}` : '' }}</text>
          <text class="hint">申请 {{ target.qty }} {{ target.inventory_unit || '件' }} · 实际入库 {{ target.actual_inbound_qty || 0 }} {{ target.inventory_unit || '件' }}<template v-if="target.status === 'completed' && Number(target.actual_inbound_qty || 0) < target.qty">（已完工，少产 {{ Number((target.qty - Number(target.actual_inbound_qty || 0)).toFixed(3)) }} {{ target.inventory_unit || '件' }}）</template><template v-else-if="Number(target.actual_inbound_qty || 0) > 0 && Number(target.actual_inbound_qty) < target.qty">（部分完成）</template></text>
        </view>
      </view>
      <text v-if="!loading && !requests.length" class="hint">暂无生产工单</text>
    </view>
    <text v-if="errorMessage" class="error">{{ errorMessage }}</text>
  </view>
</template>

<style scoped>
.stock-source{display:flex;flex-direction:column;gap:12rpx}.stock-picker{padding:16rpx;background:#f5f1eb;border-radius:12rpx}.process-steps{display:flex;flex-direction:column;gap:12rpx;width:100%;font-size:25rpx}
.workspace,.panel,.preview,.request,.preview-row,.line-copy{display:flex;flex-direction:column;gap:15rpx}.panel{padding:24rpx;margin-bottom:20rpx;border:1rpx solid #e6e0d8;border-radius:8rpx;background:#fff}.title{font-size:30rpx;font-weight:900}.subtitle,.line-name{font-size:27rpx;font-weight:800}.hint{color:#707070;font-size:23rpx;line-height:1.5}.warning{display:block;padding:14rpx 16rpx;border-radius:8rpx;background:#fff4e5;color:#8a4b08;font-size:23rpx;line-height:1.5}.ready{color:#28624a;font-weight:800}.line,.request-head,.field-row{display:flex;align-items:center;gap:12rpx}.line{padding:14rpx 0;border-top:1rpx solid #eee;flex-wrap:wrap}.line-copy{flex:1;min-width:220rpx;gap:4rpx}.qty-stepper{display:flex;align-items:center;gap:6rpx}.qty{width:104rpx;min-height:72rpx;padding:0 10rpx;border:1rpx solid #ddd;border-radius:8rpx;box-sizing:border-box;text-align:center}.qty-button{width:66rpx;min-height:66rpx;margin:0;padding:0;border:1rpx solid #d9c8b5;border-radius:12rpx;background:#fff8ef;color:#70491f;font-size:32rpx}.max-production{flex-basis:100%;padding:14rpx 18rpx;border-radius:12rpx;background:#fff1d8;color:#8b571f;font-size:27rpx;font-weight:900}.date-input{flex:1;min-height:72rpx;padding:0 16rpx;border:1rpx solid #ddd;border-radius:8rpx;box-sizing:border-box}.remove{margin:0;color:#a22;background:#fff;border:1rpx solid #e5caca}.textarea{min-height:112rpx;padding:16rpx;border:1rpx solid #ddd;border-radius:8rpx;background:#fafafa;box-sizing:border-box}.primary,.secondary{min-height:76rpx;margin:0;border-radius:8rpx;font-size:25rpx}.primary{background:#2b2118;color:#fff}.primary.compact{min-height:64rpx;padding:0 24rpx}.secondary{background:#fff;border:1rpx solid #d8d8d8}.preview,.request{padding:16rpx;border:1rpx solid #eee;border-radius:8rpx}.preview-row{gap:6rpx;padding:12rpx 0;border-top:1rpx solid #eee}.preview-row.shortage{background:#fff6f4}.request-head{justify-content:space-between;flex-direction:row}.status{color:#28624a;font-weight:800}.submission-block{display:block;padding:14rpx 16rpx;border-radius:10rpx;background:#f3eee8;color:#77685b;font-size:22rpx}.danger,.error{color:#b42318}.error{display:block;padding:18rpx}
</style>
