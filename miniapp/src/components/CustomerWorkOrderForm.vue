<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { createProcessingRequest, previewProcessingRequest, type ProcessingRequest, type ProcessingRequestPreview } from '../api/customerPortal'
import { processingMaterialAmount, processingQuantityStep } from '../utils/customerFulfillment'
import { canBuildWorkOrder, makeCatalogWorkOrderPayload, supplyOwnerLabel, type WorkOrderProduct } from '../utils/workOrderTypes'
import CustomerWorkOrderReceipt from './CustomerWorkOrderReceipt.vue'
import CustomerProcessingPlan from './CustomerProcessingPlan.vue'
import CustomerProcessingQuote from './CustomerProcessingQuote.vue'

const props = defineProps<{token: string; product: WorkOrderProduct; showFees: boolean}>()
const emit = defineEmits<{(event: 'busy', busy: boolean): void; (event: 'submitted'): void}>()
const quantity = ref('')
const qty = computed(() => Number(quantity.value))
const valid = computed(() => canBuildWorkOrder(props.product, qty.value))
const busy = ref(false)
const previewing = ref(false)
const error = ref('')
const preview = ref<ProcessingRequestPreview|null>(null)
const receipt = ref<ProcessingRequest|null>(null)
const ready = computed(() => preview.value?.can_submit && (!props.product.dynamic_processing || !!preview.value.processing_plan?.revision))
const operationNames = computed(() => (preview.value?.items?.[0]?.operations || []).map(op => op.operation_name))
const upstreamAction = computed(() => operationNames.value.some(name => /磨粉|研磨/.test(name)) ? '磨粉' : '前道加工')
const hasShortage = computed(() => preview.value?.materials?.some(m => m.shortage_g || m.shortage_units || m.upstream?.shortage_g))
function viewReservation(id: number) {
  if (busy.value || !Number.isSafeInteger(id) || id <= 0) return
  uni.navigateTo({
    url: '/pages/processing-request-detail/processing-request-detail?id=' + id,
    fail: () => uni.showToast({ title: '工单打开失败，请重试', icon: 'none' }),
  })
}
function kg(grams: number) {
  return Math.max(0, grams) / 1000 + ' kg'
}
let timer: ReturnType<typeof setTimeout> | undefined
let revision = 0
let retryKey = ''

async function calculate(id = ++revision) {
  if (!valid.value) return
  previewing.value = true
  error.value = ''
  try {
    const result = await previewProcessingRequest(props.token, makeCatalogWorkOrderPayload(props.product, qty.value, retryKey))
    if (id === revision) preview.value = result
  } catch (failure) {
    if (id === revision) error.value = failure instanceof Error ? failure.message : '用料试算失败'
  } finally {
    if (id === revision) previewing.value = false
  }
}
watch([quantity, () => props.product, () => props.token], () => {
  const id = ++revision
  clearTimeout(timer)
  preview.value = null
  previewing.value = false
  error.value = ''
  retryKey = 'mini-work-order-' + Date.now() + '-' + Math.random().toString(36).slice(2, 10)
  if (valid.value) timer = setTimeout(() => { void calculate(id) }, 220)
}, {flush:'sync'})

async function submit() {
  if (busy.value || receipt.value || !valid.value || !ready.value) return
  const id = revision
  busy.value = true
  emit('busy', true)
  try {
    const created = await createProcessingRequest(props.token, makeCatalogWorkOrderPayload(props.product, qty.value, retryKey, preview.value?.processing_plan?.revision))
    if (id !== revision) return
    receipt.value = created
    emit('submitted')
    if (receipt.value.id) uni.redirectTo({ url: '/pages/processing-request-detail/processing-request-detail?id=' + receipt.value.id })
  } catch (failure) {
    if (id !== revision) return
    const reason = failure instanceof Error ? failure.message : '工单提交失败'
    preview.value = null
    await calculate(id)
    if (id === revision) error.value = reason
  } finally { busy.value = false; emit('busy', false) }
}
onBeforeUnmount(() => { revision++; clearTimeout(timer) })
</script>

<template>
  <view class="form">
    <CustomerWorkOrderReceipt v-if="receipt" :order="receipt" :type-name="product.name" />
    <template v-else>
      <text class="heading">{{ product.product_name || product.name }}</text>
      <text class="hint">{{ product.spec_name || product.output_unit }}<template v-if="product.product_name !== product.name"> · {{ product.name }}</template></text>
      <text class="label">目标数量</text>
      <view class="field row">
        <input v-model="quantity" :disabled="busy" :type="processingQuantityStep(product.output_unit) < 1 ? 'digit' : 'number'" placeholder="填写目标产出" />
        <text>{{ product.output_unit }}</text>
      </view>
      <text v-if="quantity && !valid" class="warning">{{ processingQuantityStep(product.output_unit) < 1 ? '重量须大于零，最多三位小数' : '数量须为正整数' }}</text>
      <view v-if="!product.dynamic_processing && product.bom_components?.length && !preview" class="quote">
        <text class="name">BOM 组成</text>
        <view v-for="(component,index) in product.bom_components" :key="index" class="row">
          <text>{{ component.name }} · {{ component.is_semi_finished ? '加工半成品' : supplyOwnerLabel(component.owner_type) }}</text>
          <text v-if="component.ratio_pct != null">{{ component.ratio_pct }}%</text>
        </view>
      </view>
      <text v-if="previewing" class="hint">正在试算…</text>
      <view v-if="preview?.processing_plan" class="quote">
        <CustomerProcessingPlan :plan="preview.processing_plan" :can-submit="!!ready" />
        <CustomerProcessingQuote v-if="showFees && preview.pricing_quote" :quote="preview.pricing_quote" dynamic />
        <text v-if="!ready" class="warning">试算未通过，请核对生产配置后重新试算。</text>
      </view>
      <view v-else-if="preview && !product.dynamic_processing" class="quote">
        <text class="name">BOM 组成与用料试算</text>
        <text v-if="operationNames.length" class="hint">{{ operationNames.join(' → ') }}</text>
        <view v-for="(material,index) in preview.materials || []" :key="material.component_type+':'+material.material_id+':'+index" class="material">
          <text class="material-title">{{ material.material_name }}<template v-if="material.is_semi_finished || material.upstream"> · 加工半成品</template><template v-else-if="material.owner_type"> · {{ supplyOwnerLabel(material.owner_type) }}</template><template v-if="material.ratio_pct != null"> · {{ material.ratio_pct }}%</template></text>
          <template v-if="material.upstream">
            <text>需 {{ processingMaterialAmount(material,'required') }} · 现有可用 {{ kg(material.available_g - (material.virtual_available_g || 0)) }} · 需{{ upstreamAction }} {{ kg(material.upstream.output_g) }}</text>
            <text class="material-title">{{ material.upstream.material_name }} · 客户提供</text>
            <text>需 {{ kg(material.upstream.required_g) }} · 可用 {{ kg(material.upstream.available_g) }}<template v-if="material.upstream.reserved_g"> · 已占用 {{ kg(material.upstream.reserved_g) }}</template></text>
            <button v-for="link in material.upstream.reserved_by" :key="link.id" class="link reservation" :disabled="busy" @tap="viewReservation(link.id)">查看占用工单 {{ link.request_no }}</button>
            <text v-if="material.upstream.shortage_g" class="warning">需补 {{ kg(material.upstream.shortage_g) }} {{ material.upstream.material_name }}</text>
            <text v-else class="hint">提交后由工厂安排{{ upstreamAction }}，无需另送半成品。</text>
          </template>
          <template v-else>
            <text>需 {{ processingMaterialAmount(material,'required') }}<template v-if="material.owner_type === 'customer'"> · 可用 {{ processingMaterialAmount(material,'available') }}<template v-if="material.reserved_g || material.reserved_units"> · 已占用 {{ processingMaterialAmount(material,'reserved') }}</template></template></text>
            <text v-if="material.shortage_g || material.shortage_units" class="warning">{{ material.is_semi_finished ? '请联系工厂核对前道供料，尚缺' : material.owner_type === 'customer' ? '需补' : '工厂缺料' }} {{ processingMaterialAmount(material,'shortage') }}</text>
          </template>
          <button v-for="link in material.reserved_by" :key="link.id" class="link reservation" :disabled="busy" @tap="viewReservation(link.id)">查看占用工单 {{ link.request_no }}</button>
        </view>
        <CustomerProcessingQuote v-if="showFees" :quote="preview.pricing_quote" split-material-fees/>
        <text v-if="!preview.can_submit" class="warning">{{ hasShortage ? '可用量已扣除占用，请补足缺料后再提交。' : '暂不能提交，请联系工厂核对生产配置。' }}</text>
      </view>
      <text v-if="preview && product.dynamic_processing && !preview.processing_plan" class="warning">暂未获取生产计划，请重新试算。</text>
      <button v-if="valid && !previewing && ((error && !preview) || (product.dynamic_processing && preview && !ready))" class="link" @tap="calculate()">重新试算</button>
      <button class="primary" :disabled="busy || !ready" @tap="submit">{{ busy ? '提交中…' : '确认提交' }}</button>
    </template>
    <text v-if="error" class="warning">{{ error }}</text>
  </view>
</template>

<style scoped>
.form,.quote{display:flex;flex-direction:column}
.form{gap:22rpx;background:white;color:#142033;border:1rpx solid #e1e7ee;border-radius:18rpx;padding:30rpx}
.hint{font-size:25rpx;color:#5c6975}
.heading{font-size:38rpx;font-weight:700}
.field,.row{display:flex;align-items:center;justify-content:space-between;gap:10rpx}
.field{border:2rpx solid #e1e7ee;border-radius:14rpx;padding:23rpx;width:100%;box-sizing:border-box}
.link::after,.primary::after{border:0}
.name,.label{font-size:29rpx;font-weight:650}
.field input{flex:1;min-width:0}
.material{display:flex;flex-direction:column;gap:8rpx;border-top:1rpx solid #cbded2;padding-top:16rpx;overflow-wrap:anywhere;line-height:1.5}
.material-title{font-weight:600}
.reservation{align-self:flex-start;text-align:left;max-width:100%;white-space:normal;word-break:break-all}
.quote{gap:15rpx;background:#edf6f0;border-radius:14rpx;padding:24rpx;font-size:26rpx}
.primary{margin:18rpx 0 0;width:100%;background:#278456;color:white;font-size:30rpx}
.primary[disabled]{background:#e3e9e5;color:#65726b}
.link{color:#278456;background:transparent;padding:0;margin:0;font-size:25rpx}
.warning{color:#97420a;font-size:25rpx}
</style>
