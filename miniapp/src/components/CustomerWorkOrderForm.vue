<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createProcessingRequest, fetchWorkOrderTypes, previewProcessingRequest, type ProcessingRequest, type ProcessingRequestPreview } from '../api/customerPortal'
import { processingMaterialAmount, processingQuantityStep } from '../utils/customerFulfillment'
import CustomerWorkOrderReceipt from './CustomerWorkOrderReceipt.vue'
import type { ProcessingStockPrefill } from '../utils/processingStockRoute'
import {
  canBuildWorkOrder, choicesForStock, isWorkOrderProduct, makeCatalogWorkOrderPayload, makeWorkOrderPayload,
  sameWorkOrderProduct, sameWorkOrderSource, supplyOwnerLabel, type WorkOrderProductPrefill, type WorkOrderType,
} from '../utils/workOrderTypes'
import CustomerProcessingQuote from './CustomerProcessingQuote.vue'

const props = defineProps<{
  token:string; customerId:number; customerName:string; stock?:ProcessingStockPrefill|null;
  productPrefill?:WorkOrderProductPrefill|null; showFees:boolean
}>()
const types = ref<WorkOrderType[]>([])
const selected = ref<WorkOrderType|null>(null)
const step = ref<'type'|'product'|'quantity'>('type')
const sourceIndex = ref(-1)
const quantity = ref('')
const loading = ref(true)
const busy = ref(false)
const previewing = ref(false)
const error = ref('')
const preview = ref<ProcessingRequestPreview|null>(null)
const receipt = ref<ProcessingRequest|null>(null)
const typeChoices = computed(() => types.value.filter((item, index, items) => items.findIndex(option => option.id === item.id) === index))
const productChoices = computed(() => types.value.filter(isWorkOrderProduct).filter(item => item.id === selected.value?.id))
const product = computed(() => selected.value && isWorkOrderProduct(selected.value) ? selected.value : null)
const source = computed(() => selected.value?.sources?.[sourceIndex.value])
const sourceLabels = computed(() => (selected.value?.sources || []).map(s => s.inventory_type==='expected_roasted'
  ? `${s.name} · 预计 · ${s.source_request_no || ''}` : `${s.name} · 现货`))
const qty = computed(() => Number(quantity.value))
const valid = computed(() => canBuildWorkOrder(selected.value, source.value, qty.value))
const grams = (value: number) => Number((value / 1000).toFixed(3))
const description: Record<WorkOrderType['output_kind'], string> = {bulk_roasted:'生豆加工成散装熟豆', drip:'挂耳咖啡', bagged:'袋装咖啡豆'}
let timer: ReturnType<typeof setTimeout> | undefined
let revision = 0
let loadId = 0
let retryKey = ''

function next() {
  if (!selected.value) return
  if (!props.productPrefill && step.value === 'type' && productChoices.value.length > 1) {
    step.value = 'product'
    return
  }
  const sources = selected.value.sources || []
  sourceIndex.value = props.stock ? sources.findIndex(s => sameWorkOrderSource(s,props.stock!.source)) : sources.length === 1 ? 0 : -1
  quantity.value = ''
  error.value = ''
  step.value = 'quantity'
}

function payload() {
  if (product.value) return makeCatalogWorkOrderPayload(product.value, qty.value, retryKey)
  if (selected.value && source.value) return makeWorkOrderPayload(selected.value, source.value, qty.value, retryKey)
  return null
}

async function loadTypes() {
  const id = ++loadId
  loading.value = true
  error.value = ''
  try {
    const res = await fetchWorkOrderTypes(props.token)
    if (id !== loadId) return
    if (props.productPrefill) {
      const prefill = props.productPrefill
      types.value = (res.rows || []).filter(isWorkOrderProduct).filter(item => sameWorkOrderProduct(item, prefill))
    } else {
      types.value = choicesForStock(res.rows || [],props.stock)
    }
    if ((props.stock || props.productPrefill) && types.value.length === 1) {
      selected.value = types.value[0]
      next()
    }
  } catch(e) { if (id === loadId) error.value = e instanceof Error ? e.message : '工单类型加载失败' }
  finally { if (id === loadId) loading.value = false }
}
async function calculate(id = ++revision) {
  const request = payload()
  if (!valid.value || !request) return
  previewing.value = true
  error.value = ''
  try {
    const result = await previewProcessingRequest(props.token, request)
    if (id === revision) preview.value = result
  } catch(e) { if (id === revision) error.value = e instanceof Error ? e.message : '用料试算失败' }
  finally { if (id === revision) previewing.value = false }
}
watch([selected,source,quantity,step], () => {
  const id = ++revision
  clearTimeout(timer)
  preview.value = null
  previewing.value = false
  error.value = ''
  retryKey = 'mini-work-order-'+Date.now()+'-'+Math.random().toString(36).slice(2,10)
  if (step.value === 'quantity' && valid.value) timer = setTimeout(() => void calculate(id), 220)
}, {flush:'sync'})
async function submit() {
  const request = payload()
  if (busy.value || receipt.value || !valid.value || !preview.value?.can_submit || !request) return
  busy.value = true
  try {
    receipt.value = await createProcessingRequest(props.token, request)
  } catch(e) {
    const reason = e instanceof Error ? e.message : '工单提交失败'
    preview.value = null
    await calculate()
    error.value = reason
  } finally { busy.value = false }
}
onMounted(loadTypes)
onBeforeUnmount(() => { loadId++; revision++; clearTimeout(timer) })
</script>

<template>
  <view class="form">
    <CustomerWorkOrderReceipt v-if="receipt" :order="receipt" :type-name="selected?.name" />
    <template v-else-if="step==='type'">
      <text class="context">{{ customerName }}</text><text class="heading">选择工单类型</text>
      <text v-if="loading" class="hint">加载中…</text>
      <button v-for="item in typeChoices" :key="item.id" class="choice" :class="{selected:selected?.id===item.id}" @tap="selected=item">
        <view><text class="name">{{ item.name }}</text><text v-if="description[item.output_kind]" class="hint">{{ description[item.output_kind] }}<template v-if="item.output_kind!=='bulk_roasted'"> · {{ item.output_grams }} g/{{ item.output_unit }}</template></text></view>
        <text class="radio">{{ selected?.id===item.id ? '●' : '○' }}</text>
      </button>
      <text v-if="!loading && !error && !types.length" class="hint">{{ productPrefill ? '该商品或规格已不可用于生产，请返回商品列表' : stock ? '该原料暂无可用工单类型' : '当前客户暂无已发布的工单类型' }}</text>
      <button v-if="error" @tap="loadTypes">重新加载</button>
      <button class="primary" :disabled="!selected || loading" @tap="next">下一步</button>
    </template>
    <template v-else-if="step==='product'">
      <view class="row"><text class="heading">选择生产商品</text><button class="link" @tap="step='type'">更换类型</button></view>
      <button v-for="item in productChoices" :key="item.product_id + ':' + item.bom_spec_id" class="choice" @tap="selected=item; next()">
        <view><text class="name">{{ item.product_name || item.name }}</text><text class="hint">{{ item.spec_name || item.output_unit }}</text></view>
      </button>
    </template>
    <template v-else-if="selected">
      <view class="row"><text class="heading">{{ product?.product_name || selected.name }}</text><button v-if="typeChoices.length>1 && !busy" class="link" @tap="step='type'">更换类型</button><button v-else-if="productChoices.length>1 && !busy" class="link" @tap="step='product'">更换商品</button></view>
      <text v-if="product" class="hint">{{ product.spec_name || product.output_unit }} · {{ selected.name }}</text>
      <template v-else>
      <text class="label">我的原料</text>
      <picker :range="sourceLabels" :value="Math.max(sourceIndex,0)" :disabled="!!stock || busy" @change="sourceIndex=Number($event.detail.value)">
        <view class="field row"><text>{{ sourceLabels[sourceIndex] || (selected.sources?.length ? '选择我的原料' : '没有可用的客户原料') }}</text><text v-if="source" class="hint">{{ source.inventory_type==='expected_roasted' ? '预计可用' : '实物可用' }} {{ grams(source.available_qty_g) }} kg</text></view>
      </picker>
      </template>
      <text class="label">{{ selected.output_kind==='bulk_roasted' ? '目标熟豆重量' : '目标数量' }}</text>
      <view class="field row"><input v-model="quantity" :disabled="busy" :type="processingQuantityStep(selected.output_unit) < 1 ? 'digit' : 'number'" placeholder="填写目标产出" /><text>{{ selected.output_unit }}</text></view>
      <text v-if="quantity && !valid && (product || source)" class="warning">{{ processingQuantityStep(selected.output_unit) < 1 ? '重量须大于零，最多三位小数' : '数量须为正整数' }}</text>
      <view v-if="product?.bom_components?.length && !preview" class="quote">
        <text class="name">BOM 组成</text>
        <view v-for="(component,index) in product.bom_components" :key="index" class="row">
          <text>{{ component.name }} · {{ supplyOwnerLabel(component.owner_type) }}</text>
          <text v-if="component.ratio_pct != null">{{ component.ratio_pct }}%</text>
        </view>
      </view>
      <text v-if="previewing" class="hint">正在试算…</text>
      <view v-if="preview" class="quote">
        <text class="name">{{ product ? 'BOM 组成与用料试算' : '用料试算' }}</text>
        <view v-if="!product" class="row"><text>{{ selected.output_kind === 'drip' ? '制袋出成率' : '预计出成率' }}</text><text>{{ Number((selected.yield_rate*100).toFixed(3)) }}%</text></view>
        <template v-if="preview.stock_input">
          <view class="row"><text>预计需用原料</text><text>{{ grams(preview.stock_input.required_g) }} kg</text></view>
          <view class="row"><text>{{ preview.stock_input.available_g >= preview.stock_input.required_g ? '提交后可用' : '原料缺口' }}</text><text>{{ grams(Math.abs(preview.stock_input.available_g-preview.stock_input.required_g)) }} kg</text></view>
        </template>
        <view v-for="(material,index) in preview.materials || []" :key="material.component_type+':'+material.material_id+':'+index" class="row">
          <text>{{ material.material_name }}<template v-if="material.owner_type"> · {{ supplyOwnerLabel(material.owner_type) }}</template><template v-if="material.ratio_pct != null"> · {{ material.ratio_pct }}%</template></text>
          <text>{{ processingMaterialAmount(material,'required') }}<template v-if="material.shortage_g || material.shortage_units"> · 缺 {{ processingMaterialAmount(material,'shortage') }}</template></text>
        </view>
        <text v-if="preview.items?.[0]?.operations?.length" class="hint">{{ preview.items[0].operations.map(op=>op.operation_name).join(' → ') }}</text>
        <CustomerProcessingQuote v-if="showFees" :quote="preview.pricing_quote" :split-material-fees="!!product"/>
        <text v-if="!preview.can_submit" class="warning">当前用料或配置不足，无法提交</text>
      </view>
      <button v-if="error && valid && !preview" class="link" @tap="calculate()">重新试算</button>
      <button class="primary" :disabled="busy || !preview?.can_submit" @tap="submit">{{ busy ? '提交中…' : '确认提交' }}</button>
    </template>
    <text v-if="error" class="warning">{{ error }}</text>
  </view>
</template>

<style scoped>
.form,.choice>view,.quote{display:flex;flex-direction:column}.form{gap:22rpx;background:white;color:#142033;border:1rpx solid #e1e7ee;border-radius:18rpx;padding:30rpx}.context,.hint{font-size:25rpx;color:#5c6975}.heading{font-size:38rpx;font-weight:700}.choice,.field,.row{display:flex;align-items:center;justify-content:space-between}.choice,.field{border:2rpx solid #e1e7ee;border-radius:14rpx;padding:23rpx;width:100%;box-sizing:border-box;text-align:left;background:white;color:inherit}.choice{margin:0;line-height:1.6}.choice::after,.link::after,.primary::after{border:0}.choice.selected{border-color:#278456;background:#eef7f1}.name,.label{font-size:29rpx;font-weight:650}.radio,.link{color:#278456}.field input{flex:1;min-width:0}.quote{gap:15rpx;background:#edf6f0;border-radius:14rpx;padding:24rpx;font-size:26rpx}.primary{margin:18rpx 0 0;width:100%;background:#278456;color:white;font-size:30rpx}.primary[disabled]{background:#e3e9e5;color:#65726b}.link{background:transparent;padding:0;margin:0;font-size:25rpx}.warning{color:#97420a;font-size:25rpx}
</style>
