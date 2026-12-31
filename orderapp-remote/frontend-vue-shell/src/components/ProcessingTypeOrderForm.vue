<script setup>
import { computed, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client'
import {
  processingMaterialQuantities,
  processingOrderNotice,
  processingMaterialSourceLabel,
  processingQuantityStep,
  validProcessingQuantity,
} from '../lib/customer-processing-workflow'
import { sourceKey, workOrderStockSource, workOrderSourceLabel } from '../lib/work-order-types'
import ProcessingPlanSummary from './ProcessingPlanSummary.vue'
import ProcessingQuote from './ProcessingQuote.vue'
import RoastOrderForm from './RoastOrderForm.vue'

const props = defineProps({ base: { type: String, required: true }, prefill: Object, canReadCharges: Boolean, canConfigureWorkstations: Boolean })
const emit = defineEmits(['created', 'cancel'])
const types = ref([]),
  typeID = ref(0),
  sourceID = ref(''),
  qty = ref(''),
  step = ref(1)
const loading = ref(false),
  previewing = ref(false),
  submitting = ref(false),
  error = ref(''),
  preview = ref(null)
const note = ref(''),
  date = ref('')
const type = computed(() => types.value.find((t) => t.id === typeID.value))
const hasSpecSelector = computed(() => props.prefill?.product && types.value.length > 1)
const roastOnly = computed(() => props.prefill?.product && types.value.length && types.value.every(t => t.roast_required && !t.dynamic_processing))
const byRoast = ref(false)
const roastProducts = computed(() => types.value.filter(t => t.roast_required))
const useRoast = computed(() => type.value?.roast_required && (!type.value.dynamic_processing || byRoast.value))
const dynamic = computed(() => !!type.value?.dynamic_processing && !useRoast.value)
const ready = computed(() => preview.value?.can_submit && (!dynamic.value || !!preview.value.processing_plan?.revision))
const boundProduct = computed(() => Number(type.value?.product_id) > 0)
const sources = computed(() =>
  (type.value?.sources || []).filter((s) => !props.prefill || sourceKey(s) === sourceKey(props.prefill.source)),
)
const source = computed(() => sources.value.find((row) => sourceKey(row) === sourceID.value))
const unit = computed(() => type.value?.output_unit || '')
const valid = computed(() => (boundProduct.value || source.value) && validProcessingQuantity(qty.value, unit.value))
const materials = computed(() => boundProduct.value
  ? preview.value?.items?.[0]?.materials || preview.value?.materials || []
  : preview.value?.materials || [])
const maxQty = computed(() => preview.value?.items?.[0]?.max_producible_qty)
const stock = computed(() => preview.value?.stock_input)
let sequence = 0,
  key = ''
function kg(grams) {
  return Number((grams / 1000).toFixed(3)) + ' kg'
}
function specLabel(row) {
  return row.spec_name?.trim() || '未记录规格'
}
function upstreamAction(row) {
  const steps = preview.value?.items?.[0]?.operations || []
  return steps.filter(step => step.output_type === 'material' && step.output_id === row.material_id)
    .map(step => step.operation_name).filter(Boolean).join(' → ') || '前道加工'
}
function back() {
  step.value = 1
  invalidate()
}
function next() {
  step.value = 2
  sourceID.value = sources.value.length === 1 ? sourceKey(sources.value[0]) : ''
}
function body() {
  return {
    work_order_type_id: type.value.id,
    type_version_id: type.value.version_id,
    ...(boundProduct.value
      ? { product_id: type.value.product_id, bom_spec_id: type.value.bom_spec_id }
      : { stock_source: workOrderStockSource(source.value) }),
    ...(dynamic.value ? {dynamic_processing:true} : {}),
    qty: Number(qty.value),
    expected_completion_date: date.value,
    note: note.value,
  }
}
function invalidate() {
  sequence++
  preview.value = null
  previewing.value = false
  key = ''
  error.value = ''
}
watch(typeID, () => { byRoast.value = false }, {flush:'sync'})
watch([typeID, byRoast, sourceID, qty, date, note], invalidate, { flush: 'sync' })
watch(
  () => [props.base, props.prefill],
  async (_, __, onCleanup) => {
    let current = true
    onCleanup(() => {
      current = false
      sequence++
    })
    invalidate()
    loading.value = true
    step.value = 1
    typeID.value = 0
    types.value = []
    qty.value = ''
    sourceID.value = ''
    note.value = ''
    date.value = ''
    try {
      const res = await apiGet(props.base + '/work-order-types')
      if (!current) return
      types.value = (res.rows || []).filter(t => t.dynamic_processing || !t.roast_downstream).filter(
        (t) =>
          !props.prefill ||
          (props.prefill.product
            ? t.product_id === props.prefill.product.product_id && (!props.prefill.product.bom_spec_id || t.bom_spec_id === props.prefill.product.bom_spec_id)
            : props.prefill.typeIDs.includes(t.id) &&
            t.sources?.some((s) => sourceKey(s) === sourceKey(props.prefill.source))),
      )
      if (props.prefill && types.value.length === 1) {
        typeID.value = types.value[0].id
        next()
      } else if (props.prefill?.product && types.value.length > 1) {
        step.value = 2
      }
    } catch (e) {
      if (current) error.value = e.message
    } finally {
      if (current) loading.value = false
    }
  },
  { immediate: true },
)

async function calculate() {
  if (!valid.value || submitting.value) return
  const mine = ++sequence
  error.value = ''
  previewing.value = true
  preview.value = null
  try {
    const result = await apiSend(props.base + '/processing-requests/preview', { body: body() })
    if (mine === sequence) preview.value = result
  } catch (e) {
    if (mine === sequence) error.value = e.message
  } finally {
    if (mine === sequence) previewing.value = false
  }
}
async function submit() {
  if (!ready.value || !valid.value || submitting.value || useRoast.value) return
  const mine = sequence
  submitting.value = true
  error.value = ''
  if (!key) key = crypto.randomUUID()
  try {
    const result = await apiSend(props.base + '/processing-requests', {
      body: { ...body(), ...(dynamic.value ? {plan_revision:preview.value.processing_plan.revision} : {}), idempotency_key: key },
    })
    if (sequence === mine) emit('created', result.request || result)
  } catch (e) {
    if (sequence === mine) {
      error.value = e.message
      if (e.status === 409 || e.status === 400) preview.value = e.preview || null
    }
  } finally {
    submitting.value = false
  }
}
</script>
<template>
  <section class="type-order" aria-label="新建加工订单">
    <header>
      <h3>{{ prefill?.product ? prefill.product.product_name : step === 1 ? '选择加工类型' : type?.product_name || type?.name }} <span v-if="roastOnly" class="roast-tag">咖啡烘焙</span></h3>
      <button type="button" class="quiet" :disabled="submitting" @click="emit('cancel')">返回商品</button>
    </header>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="loading" role="status">正在读取可用加工类型…</p>
    <template v-else-if="step === 1">
      <p v-if="!types.length && !error">当前没有可用的加工类型，请联系工厂配置。</p>
      <label v-for="row in types" :key="row.id" class="type-option" :class="{ selected: typeID === row.id }">
        <input v-model="typeID" type="radio" :value="row.id" name="work-order-type" /><strong>{{
          row.name
        }}</strong>
        <span>{{
          row.product_id ? [row.product_name, row.spec_name].filter(Boolean).join(' · ')
            : row.output_kind === 'bulk_roasted'
            ? '散装熟豆'
            : row.output_grams
              ? row.output_grams + ' g/' + row.output_unit
              : row.output_unit
        }}</span>
      </label>
      <footer><button type="button" class="primary" :disabled="!type" @click="next">下一步</button></footer>
    </template>
    <RoastOrderForm v-else-if="roastOnly" inline-title :base="base" :products="types" :show-fees="canReadCharges" :can-configure-workstations="canConfigureWorkstations"
      @busy="submitting=$event" @created="emit('created',$event)" />
    <form v-else @submit.prevent="submit">
      <fieldset :disabled="submitting">
        <label v-if="hasSpecSelector">加工规格
          <select v-model.number="typeID" required>
            <option :value="0" disabled>请选择规格</option>
            <option v-for="row in types" :key="row.id" :value="row.id">{{ specLabel(row) }}（{{ row.output_unit }}）</option>
          </select>
        </label>
        <div v-if="type?.dynamic_processing && type.roast_required" class="mode" role="group" aria-label="下单方式">
          <button type="button" :aria-pressed="!byRoast" @click="byRoast=false">按成品目标</button>
          <button type="button" :aria-pressed="byRoast" @click="byRoast=true">按烘焙批次</button>
        </div>
        <div v-if="boundProduct && dynamic && !hasSpecSelector" class="target-spec">
          产品规格<strong class="roast-tag">{{ specLabel(type) }}</strong>
        </div>
        <section v-if="boundProduct && !useRoast && !dynamic" class="bom-summary">
          <p>{{ type.spec_name }} · {{ type.name }}</p>
          <h4>BOM 组成</h4>
          <ul>
            <li v-for="row in type.bom_components || []" :key="row.material_id">
              {{ row.name }} · {{ processingMaterialSourceLabel(row) }} ·
              {{ row.quantity_per_unit }} {{ row.unit }}/{{ unit }}
              <span v-if="row.ratio_pct > 0">（{{ row.ratio_pct }}%）</span>
            </li>
          </ul>
        </section>
        <label v-else-if="type && !prefill?.product && !boundProduct"
          >我的原料<select v-model="sourceID">
            <option value="" disabled>选择我的原料</option>
            <option v-for="row in sources" :key="sourceKey(row)" :value="sourceKey(row)">
              {{ workOrderSourceLabel(row) }}
            </option>
          </select></label
        >
        <p v-if="type && !boundProduct && !sources.length">当前没有适用的原料库存。</p>
        <label v-if="type && !useRoast"
          >{{ type?.output_kind === 'bulk_roasted' ? '目标熟豆重量' : '目标产量' }}（{{ unit }}）<input
            v-model="qty"
            type="number"
            :min="processingQuantityStep(unit)"
            :step="processingQuantityStep(unit)"
        /></label>
        <details v-if="!useRoast">
          <summary>期望日期和备注</summary>
          <label>期望日期<input v-model="date" type="date" /></label
          ><label>备注<input v-model.trim="note" /></label>
        </details>
      </fieldset>
      <RoastOrderForm v-if="useRoast" :base="base" :products="byRoast ? roastProducts : [type]" :key="type.id" :show-fees="canReadCharges" :can-configure-workstations="canConfigureWorkstations"
        @busy="submitting=$event" @created="emit('created',$event)" />
      <section v-else-if="dynamic && preview" class="trial" aria-live="polite">
        <ProcessingPlanSummary v-if="preview.processing_plan" :plan="preview.processing_plan" />
        <p v-if="ready" role="status" :class="{ warning: preview.materials_ready === false }">{{ processingOrderNotice(preview) }}</p>
        <p v-else role="status">试算未通过，请核对生产配置后重新试算。</p>
        <ProcessingQuote v-if="canReadCharges && preview.pricing_quote" :quote="preview.pricing_quote" dynamic />
      </section>
      <section v-else-if="preview" class="trial" aria-live="polite">
        <h4>用料试算</h4>
        <p>
          目标产出 <strong>{{ qty }} {{ unit }}</strong>
        </p>
        <p v-if="type.output_kind === 'drip' && source?.kind === 'roasted' && type.grind_route_id">
          工序 <strong>研磨 → 挂耳生产</strong>
        </p>
        <p v-if="!boundProduct">
          {{ type.output_kind === 'drip' ? '制袋出成率' : '预计出成率' }}
          <strong>{{ Number((type.yield_rate * 100).toFixed(3)) }}%</strong>
        </p>
        <p v-if="type.output_kind === 'drip' && source?.kind === 'roasted' && type.grind_yield_rate">
          研磨出成率 <strong>{{ Number((type.grind_yield_rate * 100).toFixed(3)) }}%</strong>
        </p>
        <template v-if="stock">
          <p v-if="source?.source_request_no">
            预计原料来源 <strong>{{ source.source_request_no }}</strong>
          </p>
          <p>
            预计需用原料 <strong>{{ kg(stock.required_g) }}</strong>
          </p>
          <p>
            {{ stock.required_g > stock.available_g ? '原料缺口' : '预计剩余' }}
            <strong>{{ kg(Math.abs(stock.available_g - stock.required_g)) }}</strong>
          </p>
        </template>
        <p v-if="maxQty != null && !preview.materials_ready">
          当前最多可做 <strong>{{ maxQty }} {{ unit }}</strong>
        </p>
        <details v-if="materials.length" :open="boundProduct">
          <summary>原料及包材明细</summary>
          <template v-for="(row, index) in materials" :key="index">
            <div v-if="row.upstream?.output_g > 0" class="upstream">
              <p>
                <strong>{{ row.material_name || row.name }} · {{ processingMaterialSourceLabel(row) }}</strong>
                <span>需 {{ processingMaterialQuantities(row).required }}</span>
              </p>
              <p>
                <span v-if="row.required_g > row.upstream.output_g">已有供应 {{ kg(row.required_g - row.upstream.output_g) }}</span>
                <strong>{{ upstreamAction(row) }} {{ kg(row.upstream.output_g) }}</strong>
              </p>
              <p class="upstream-input">
                <span>{{ row.upstream.material_name }} · 客户提供</span>
                <span>需 {{ kg(row.upstream.required_g) }}</span>
              </p>
              <p>
                <span>原料可用 {{ kg(row.upstream.available_g) }}</span>
                <strong v-if="row.upstream.shortage_g > 0" class="error">缺 {{ kg(row.upstream.shortage_g) }}</strong>
              </p>
            </div>
            <p v-else>
              <span>{{ row.material_name || row.name }}<template v-if="row.owner_type || row.is_semi_finished"> · {{ processingMaterialSourceLabel(row) }}</template> · 需 {{ processingMaterialQuantities(row).required }}</span>
              <span v-if="row.shortage_g || row.shortage_units" class="error">缺 {{ processingMaterialQuantities(row).shortage }}</span>
            </p>
          </template>
        </details>
        <p v-if="ready" role="status" :class="{ warning: preview.materials_ready === false }">{{ processingOrderNotice(preview) }}</p>
        <p v-else role="status">试算未通过，请核对加工配置和目标数量。</p>
        <ProcessingQuote v-if="canReadCharges" :quote="preview.pricing_quote" />
      </section>
      <footer v-if="!useRoast">
        <button
          v-if="types.length > 1 && !prefill?.product"
          type="button"
          :disabled="submitting"
          @click="back"
        >
          上一步
        </button>
        <button type="button" :disabled="!valid || previewing || submitting" @click="calculate">
          {{ previewing ? '正在试算…' : '用料试算' }}
        </button>
        <button class="primary" :disabled="!ready || submitting">
          {{ submitting ? '提交中…' : '确认下单' }}
        </button>
      </footer>
    </form>
  </section>
</template>
<style scoped>
.mode{display:flex;gap:8px;padding:6px;background:#edf3ef;border-radius:10px}
.mode button{background:transparent;border:0;border-radius:7px;padding:10px 16px;color:#28513e}
.mode button[aria-pressed=true]{color:white;background:#205641}
.roast-tag{margin-left:6px;display:inline-block;background:#eaf6ef;color:#13724b;padding:4px 9px;border-radius:6px;font-size:13px;font-weight:500;vertical-align:middle}
.type-order {
  max-width: 680px;
  margin: auto;
  color: #142033;
}
.type-order header,
.type-order footer,
.trial p {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.type-order h3,
.type-order h4 {
  margin: 0;
}
.type-order header {
  margin-bottom: 20px;
}
.type-order header button {
  white-space: nowrap;
}
.type-order h3,
.target-spec,
.bom-summary {
  overflow-wrap: anywhere;
}
.type-option {
  display: flex;
  align-items: center;
  gap: 12px;
  border: 1px solid #dce4df;
  border-radius: 8px;
  margin-bottom: 10px;
  padding: 15px;
  cursor: pointer;
}
.type-option.selected,
.trial {
  background: #edf6f0;
}
.selected {
  border-color: #278456;
}
.type-option span {
  margin-left: auto;
  color: #53685c;
}
.type-order input[type='radio'] {
  width: auto;
  accent-color: #278456;
}
.type-order fieldset {
  border: 0;
  padding: 0;
  margin: 0;
  display: grid;
  gap: 16px;
}
.type-order fieldset label {
  display: grid;
  gap: 6px;
}
.type-order input,
.type-order select {
  padding: 8px;
  border: 1px solid #c5d1cb;
  border-radius: 6px;
  font: inherit;
}
.type-order button {
  border: 1px solid #d6ded9;
  border-radius: 6px;
  padding: 8px 14px;
  background: white;
  cursor: pointer;
}
.type-order button.primary {
  background: #278456;
  color: white;
  border-color: #278456;
}
.type-order button:disabled {
  opacity: 0.5;
  cursor: default;
}
.type-order footer {
  justify-content: flex-end;
  margin-top: 18px;
}
.trial {
  margin-top: 16px;
  padding: 16px;
  border-radius: 8px;
}
.upstream {
  padding: 12px;
  margin: 12px 0;
  background: white;
  border-radius: 6px;
}
.upstream p {
  flex-wrap: wrap;
  gap: 4px 12px;
  margin: 0;
  overflow-wrap: anywhere;
}
.upstream p + p {
  margin-top: 6px;
}
.upstream .upstream-input {
  border-top: 1px solid #dce4df;
  padding-top: 8px;
  margin-top: 8px;
}
.warning {
  color: #914408;
}
.error {
  color: #ab3228;
}
.type-order details {
  font-size: 0.9em;
}
.type-order details summary {
  cursor: pointer;
}
</style>
