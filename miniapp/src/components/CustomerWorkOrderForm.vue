<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { createProcessingRequest, previewProcessingRequest, type ProcessingRequest, type ProcessingRequestPreview } from '../api/customerPortal'
import { processingMaterialAmount, processingQuantityStep } from '../utils/customerFulfillment'
import { canBuildWorkOrder, makeCatalogWorkOrderPayload, supplyOwnerLabel, type WorkOrderProduct } from '../utils/workOrderTypes'
import CustomerWorkOrderReceipt from './CustomerWorkOrderReceipt.vue'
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
watch([quantity, () => props.product], () => {
  const id = ++revision
  clearTimeout(timer)
  preview.value = null
  previewing.value = false
  error.value = ''
  retryKey = 'mini-work-order-' + Date.now() + '-' + Math.random().toString(36).slice(2, 10)
  if (valid.value) timer = setTimeout(() => { void calculate(id) }, 220)
}, {flush:'sync'})

async function submit() {
  if (busy.value || receipt.value || !valid.value || !preview.value?.can_submit) return
  busy.value = true
  emit('busy', true)
  try {
    receipt.value = await createProcessingRequest(props.token, makeCatalogWorkOrderPayload(props.product, qty.value, retryKey))
    emit('submitted')
    if (receipt.value.id) uni.redirectTo({ url: '/pages/processing-request-detail/processing-request-detail?id=' + receipt.value.id })
  } catch (failure) {
    const reason = failure instanceof Error ? failure.message : '工单提交失败'
    preview.value = null
    await calculate()
    error.value = reason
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
      <view v-if="product.bom_components?.length && !preview" class="quote">
        <text class="name">BOM 组成</text>
        <view v-for="(component,index) in product.bom_components" :key="index" class="row">
          <text>{{ component.name }} · {{ supplyOwnerLabel(component.owner_type) }}</text>
          <text v-if="component.ratio_pct != null">{{ component.ratio_pct }}%</text>
        </view>
      </view>
      <text v-if="previewing" class="hint">正在试算…</text>
      <view v-if="preview" class="quote">
        <text class="name">BOM 组成与用料试算</text>
        <view v-for="(material,index) in preview.materials || []" :key="material.component_type+':'+material.material_id+':'+index" class="row">
          <text>{{ material.material_name }}<template v-if="material.owner_type"> · {{ supplyOwnerLabel(material.owner_type) }}</template><template v-if="material.ratio_pct != null"> · {{ material.ratio_pct }}%</template></text>
          <text>{{ processingMaterialAmount(material,'required') }}<template v-if="material.shortage_g || material.shortage_units"> · 缺 {{ processingMaterialAmount(material,'shortage') }}</template></text>
        </view>
        <text v-if="preview.items?.[0]?.operations?.length" class="hint">{{ preview.items[0].operations.map(op=>op.operation_name).join(' → ') }}</text>
        <CustomerProcessingQuote v-if="showFees" :quote="preview.pricing_quote" split-material-fees/>
        <text v-if="!preview.can_submit" class="warning">当前用料或配置不足，无法提交</text>
      </view>
      <button v-if="error && valid && !preview" class="link" @tap="calculate()">重新试算</button>
      <button class="primary" :disabled="busy || !preview?.can_submit" @tap="submit">{{ busy ? '提交中…' : '确认提交' }}</button>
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
.quote{gap:15rpx;background:#edf6f0;border-radius:14rpx;padding:24rpx;font-size:26rpx}
.primary{margin:18rpx 0 0;width:100%;background:#278456;color:white;font-size:30rpx}
.primary[disabled]{background:#e3e9e5;color:#65726b}
.link{color:#278456;background:transparent;padding:0;margin:0;font-size:25rpx}
.warning{color:#97420a;font-size:25rpx}
</style>
