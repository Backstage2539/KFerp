<template>
  <div class="stock-operation-page" :class="{ embedded: props.embedded }">
    <section class="panel">
      <div class="panel-head">
        <div>
          <h2>盘点调整</h2>
          <p>{{ isMaterialCostAdjustment ? '选择物料和批次，核对剩余库存后更正成本。' : '先选仓库，再选本仓的物料或成品。目标数量请填写盘点后的总数。' }}</p>
        </div>
        <button class="secondary" type="button" @click="loadOptions" :disabled="loading || loadingStock || saving">刷新</button>
      </div>
      <div v-if="error" class="error" role="alert">{{ error }}</div>
      <div v-if="ok" class="ok" role="status">调整单已提交：#{{ ok }}</div>
      <fieldset class="operation-grid" :disabled="loading || saving">
        <label>
          <span>调整类型</span>
          <select v-model="form.adjustment_type">
            <option value="quantity">库存数量</option>
            <option value="material_cost">批次成本</option>
          </select>
        </label>
        <label>
          <span>类型</span>
          <select v-model="form.item_type" :disabled="isMaterialCostAdjustment">
            <option value="material">物料</option>
            <option value="finished_product">成品</option>
          </select>
        </label>
        <label v-if="!isMaterialCostAdjustment">
          <span>仓库</span>
          <select v-model="form.warehouse">
            <option disabled value="">请选择仓库</option>
            <option v-for="row in warehouseOptions" :key="row.code" :value="row.code">{{ row.name }}</option>
          </select>
        </label>
        <label :class="{ 'span-2': isMaterialCostAdjustment }">
          <span>对象</span>
          <SearchableSelect
            :key="form.adjustment_type + ':' + form.item_type + ':' + form.warehouse"
            v-model="form.item_id"
            :options="currentOptions"
            :option-label="itemLabel"
            :disabled="loading || saving || loadingStock || (!isMaterialCostAdjustment && !currentOptions.length)"
            :placeholder="placeholder"
            empty-text="没有匹配对象"
          />
        </label>
        <div v-if="emptyWarehouse" role="status" class="notice">该仓库暂无{{ isFinished ? '成品' : '物料' }}库存记录，请选择其他仓库。</div>
        <template v-if="isMaterialCostAdjustment">
          <label class="span-2">
            <span>原料批次</span>
            <SearchableSelect
              v-model="form.material_batch_id"
              :options="materialBatches"
              :option-label="batchLabel"
              placeholder="选择要修正成本的批次"
              empty-text="当前物料没有可用批次"
            />
          </label>
          <label class="span-2">
            <span>目标成本（元/{{ selectedMaterialUnitLabel }}）</span>
            <input type="number" min="0" step="0.0001" v-model.number="form.target_unit_cost" />
            <small>重量及袋、件、盒等离散物料均按批次剩余库存计算价值变化。</small>
          </label>
        </template>
        <template v-else-if="stock">
          <label v-if="isFinished">
            <span>{{ hasBOMSpecs ? 'BOM 规格' : '规格(g)' }}</span>
            <select v-model="form.spec">
              <option v-for="row in specs" :key="specKey(row)" :value="specKey(row)">
                {{ row.bom_spec_id ? row.bom_spec_name + '（' + row.unit_code + '）' : row.spec_g + 'g' }}
              </option>
            </select>
          </label>
          <div class="balance-card span-2" role="status">
            <strong>当前仓库账面库存 <b>{{ stock.book_qty }} {{ stock.unit_code }}</b></strong>
            <template v-if="!isFinished">
              <span>可用库存 {{ stock.available_qty }} {{ stock.unit_code }}</span>
              <span v-if="stock.frozen_qty > 0">冻结库存 {{ stock.frozen_qty }} {{ stock.unit_code }}</span>
            </template>
            <span v-else-if="isLegacy">散装 {{ stock.loose_g || 0 }} g</span>
          </div>
          <div v-if="blockedReason" class="notice error">{{ blockedReason }}</div>
          <template v-else-if="!isFinished">
            <label>
              <span>目标数量（{{ selectedMaterialUnitLabel }}）</span>
              <input type="number" min="0" :step="selectedMaterialUsesCount ? 1 : 0.001" v-model.number="form.target_qty" placeholder="填写盘点后的总数" />
            </label>
            <label>
              <span>补录成本（元/{{ selectedMaterialUnitLabel }}）</span>
              <input type="number" min="0" step="0.0001" v-model.number="form.target_unit_cost" placeholder="不填则用物料默认采购价" />
            </label>
          </template>
          <template v-else>
            <label>
              <span>{{ isLegacy ? '成品目标件数' : '目标数量（' + stock.unit_code + '）' }}</span>
              <input type="number" min="0" step="1" v-model.number="form.target_units" placeholder="填写盘点后的总数" />
            </label>
            <label v-if="isLegacy"><span>目标散装g</span><input type="number" min="0" step="1" v-model.number="form.target_g" /></label>
          </template>
        </template>
        <label class="span-3"><span>原因</span><input v-model.trim="form.reason" placeholder="实物盘点差异 / 批次成本更正" /></label>
        <button class="primary" type="button" @click="submit" :disabled="saving || loadingStock || (isMaterialCostAdjustment ? !form.material_batch_id : !stock || !!blockedReason)">{{ isMaterialCostAdjustment ? '提交成本调整' : '提交调整' }}</button>
      </fieldset>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client'
import SearchableSelect from '../components/SearchableSelect.vue'
import { inventoryUnitWeightInGrams } from '../lib/production-execution-hub'
import { buildFinishedAdjustmentPayload } from '../lib/stock-bom-spec'

const props = defineProps({
  embedded: { type: Boolean, default: false },
})

const warehouses = ref([])
const stocks = ref([])
const costMaterials = ref([])
const materialBatches = ref([])
const loading = ref(false)
const loadingStock = ref(false)
const saving = ref(false)
const error = ref('')
const ok = ref('')
const form = reactive({
  adjustment_type: 'quantity', item_type: 'material', warehouse: '', item_id: 0, spec: '',
  target_qty: '', target_g: '', target_units: '', material_batch_id: 0, target_unit_cost: '', reason: '',
})
const isMaterialCostAdjustment = computed(() => form.adjustment_type === 'material_cost')
const isFinished = computed(() => form.item_type === 'finished_product')
const warehouseOptions = computed(() => warehouses.value.filter(row =>
  row.active !== false && (row.kind === 'finished') === isFinished.value))
const currentOptions = computed(() => {
  if (isMaterialCostAdjustment.value) return costMaterials.value
  const items = new Map()
  for (const row of stocks.value) {
    if (row.warehouse !== form.warehouse || row.item_type !== form.item_type) continue
    if (!items.has(row.item_id)) {
      items.set(row.item_id, { id: row.item_id, name: row.item_name, code: row.item_code, specs: [] })
    }
    items.get(row.item_id).specs.push(row)
  }
  return [...items.values()]
})
const selectedItem = computed(() => currentOptions.value.find(row => row.id === form.item_id))
const specs = computed(() => selectedItem.value?.specs || [])
const stock = computed(() => isFinished.value
  ? specs.value.find(row => specKey(row) === form.spec)
  : specs.value[0])
const hasBOMSpecs = computed(() => specs.value.some(row => row.bom_spec_id > 0))
const isLegacy = computed(() => isFinished.value && stock.value && !stock.value.bom_spec_id)
const selectedMaterialUnitLabel = computed(() => stock.value?.unit_code || selectedItem.value?.unit || selectedItem.value?.Unit || '库存单位')
const selectedMaterialUsesCount = computed(() => !(stock.value?.is_weight ?? (inventoryUnitWeightInGrams(selectedMaterialUnitLabel.value) > 0)))
const blockedReason = computed(() => {
  if (stock.value?.blocked_reason) return stock.value.blocked_reason
  if (stock.value?.bom_spec_id && inventoryUnitWeightInGrams(stock.value.unit_code) > 0) {
    return '该规格按重量管理，不能用件数调整计重库存。'
  }
  return ''
})
const emptyWarehouse = computed(() => !isMaterialCostAdjustment.value && form.warehouse && !loadingStock.value && !error.value && !currentOptions.value.length)
const placeholder = computed(() => {
  if (!isMaterialCostAdjustment.value && !form.warehouse) return '请先选择仓库'
  if (loadingStock.value) return '正在读取库存…'
  if (emptyWarehouse.value) return '暂无可选对象'
  return '输入名称 / 编号'
})

function specKey(row) {
  return row.bom_spec_id > 0 ? row.bom_spec_id : 'legacy-' + row.spec_g
}

function itemLabel(row) {
  const name = String(row?.name || row?.Name || '').trim()
  const code = String(row?.code || row?.Code || '').trim()
  return code ? `${name} (${code})` : name
}

function batchLabel(row) {
  if (!row) return ''
  const remaining = Number(row.remaining_units || 0) > 0
    ? `${Number(row.remaining_units || 0)}${selectedMaterialUnitLabel.value}`
    : `${(Number(row.remaining_g || 0) / 1000).toFixed(3)}kg`
  const cost = row.cost_unavailable ? '成本待核算' : `${Number(row.unit_cost || 0).toFixed(2)}元/${selectedMaterialUnitLabel.value}`
  return `${row.batch_code} · 剩余${remaining} · ${cost}`
}

async function loadOptions() {
  loading.value = true
  error.value = ''
  try {
    if (isMaterialCostAdjustment.value) {
      const mat = await apiGet('/api/materials?limit=500')
      costMaterials.value = mat.rows || []
      if (!selectedItem.value) form.item_id = 0
      await loadMaterialBatches()
    } else {
      const wh = await apiGet('/api/stock/warehouses')
      warehouses.value = wh.rows || []
      if (!warehouseOptions.value.some(row => row.code === form.warehouse)) form.warehouse = ''
      else await loadStock()
    }
  } catch (err) {
    stocks.value = []
    costMaterials.value = []
    form.item_id = 0
    error.value = err.message || '加载失败'
  } finally {
    loading.value = false
  }
}

let stockRequest = 0
async function loadStock() {
  const request = ++stockRequest
  const warehouse = form.warehouse
  if (!warehouse || isMaterialCostAdjustment.value) {
    loadingStock.value = false
    return
  }
  error.value = ''
  loadingStock.value = true
  try {
    const params = new URLSearchParams({ warehouse, item_type: form.item_type })
    const data = await apiGet('/api/stock/adjustment-options?' + params)
    if (request !== stockRequest) return
    stocks.value = data.rows || []
    if (!selectedItem.value) form.item_id = 0
  } catch (err) {
    if (request !== stockRequest) return
    stocks.value = []
    form.item_id = 0
    error.value = err.message || '读取该仓库存失败，请刷新重试'
  } finally {
    if (request === stockRequest) loadingStock.value = false
  }
}

let batchRequest = 0
async function loadMaterialBatches() {
  const request = ++batchRequest
  materialBatches.value = []
  form.material_batch_id = 0
  if (!isMaterialCostAdjustment.value || !form.item_id) return
  try {
    const params = new URLSearchParams({ material_id: form.item_id, active_only: '1', limit: '500' })
    const data = await apiGet('/api/stock/material-batches?' + params)
    if (request === batchRequest) materialBatches.value = data.rows || []
  } catch (err) {
    if (request === batchRequest) error.value = err.message || '加载批次失败'
  }
}

function adjustmentBody() {
  if (isMaterialCostAdjustment.value) {
    return {
      adjustment_type: 'material_cost', item_type: 'material', item_id: form.item_id,
      material_batch_id: form.material_batch_id, target_unit_cost: Number(form.target_unit_cost || 0), reason: form.reason,
    }
  }
  const row = stock.value
  if (!row || row.warehouse !== form.warehouse || blockedReason.value) throw new Error('请选择该仓库的可盘点对象')
  if (!isFinished.value) {
    if (!Number.isFinite(form.target_qty) || form.target_qty < 0 || (selectedMaterialUsesCount.value && !Number.isSafeInteger(form.target_qty))) {
      throw new Error('请填写盘点后的物料数量，清零请输入 0')
    }
    return {
      adjustment_type: 'quantity', item_type: 'material', item_id: form.item_id, warehouse: form.warehouse,
      target_qty: form.target_qty, unit_code: row.unit_code, target_unit_cost: Number(form.target_unit_cost || 0), reason: form.reason,
    }
  }
  if (!Number.isSafeInteger(form.target_units) || form.target_units < 0) throw new Error('请填写盘点后的成品总数，清零请输入 0')
  if (isLegacy.value && (!Number.isSafeInteger(form.target_g) || form.target_g < 0)) throw new Error('请填写盘点后的散装克数')
  return buildFinishedAdjustmentPayload({ ...form, spec_g: row.spec_g, bom_spec_id: row.bom_spec_id }, {
    bom_spec_authoritative: row.bom_spec_id > 0,
    bom_specs: [{ bom_spec_id: row.bom_spec_id, unit: row.unit_code }],
  })
}

async function submit() {
  saving.value = true
  error.value = ''
  ok.value = ''
  try {
    const data = await apiSend('/api/stock/adjustments', { body: adjustmentBody() })
    ok.value = data.adjustment_id
    form.reason = ''
    form.target_unit_cost = ''
    if (isMaterialCostAdjustment.value) await loadMaterialBatches()
    else await loadStock()
  } catch (err) {
    error.value = err.message || '提交失败'
  } finally {
    saving.value = false
  }
}

watch(() => form.adjustment_type, () => {
  form.item_type = 'material'
  form.warehouse = ''
  form.item_id = 0
  form.reason = ''
  error.value = ''
  ok.value = ''
  if (isMaterialCostAdjustment.value) loadOptions()
})
watch(() => form.item_type, () => { form.warehouse = '' })
watch(() => form.warehouse, () => {
  form.item_id = 0
  form.reason = ''
  stocks.value = []
  error.value = ''
  ok.value = ''
  loadStock()
})
watch(() => form.item_id, () => {
  form.target_unit_cost = ''
  form.spec = ''
  loadMaterialBatches()
})
watch(specs, rows => {
  if (!isFinished.value || !rows.length || rows.some(row => specKey(row) === form.spec)) return
  const preferred = rows.find(row => row.is_default && !row.blocked_reason) || rows.find(row => !row.blocked_reason) || rows[0]
  form.spec = specKey(preferred)
})
function initializeMaterialTargetFromBalance(row) {
  form.target_qty = row && !isFinished.value ? row.book_qty : ''
}
watch(stock, row => {
  initializeMaterialTargetFromBalance(row)
  form.target_units = ''
  form.target_g = isLegacy.value ? Number(row.loose_g || 0) : ''
})
onMounted(loadOptions)
</script>

<style scoped>
.stock-operation-page { padding:16px; display:grid; gap:16px; }
.stock-operation-page.embedded { padding:0; }
.panel { border:1px solid #e5e7eb; border-radius:8px; padding:12px; background:#fff; }
.panel-head { display:flex; justify-content:space-between; align-items:flex-start; gap:12px; margin-bottom:12px; }
.panel-head button { flex-shrink:0; white-space:nowrap; }
.panel-head h2 { margin:0 0 4px; font-size:18px; }
.panel-head p { margin:0; color:#6b7280; font-size:13px; }
.operation-grid { min-width:0; padding:0; margin:0; border:0; display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:10px; align-items:end; }
.span-2 { grid-column:span 2; }
.span-3 { grid-column:span 3; }
.notice { grid-column:1/-1; font-size:14px; color:#475569; padding:10px; background:#f8fafc; border-radius:6px; }
.balance-card b { font-size:17px; color:#1e40af; padding-left:4px; }
.balance-card { box-sizing:border-box; display:flex; flex-wrap:wrap; gap:8px 18px; min-height:38px; align-items:center; padding:8px 10px; border:1px solid #bfdbfe; border-radius:6px; background:#eff6ff; font-size:13px; }
label { min-width:0; position:relative; }
label span { display:block; color:#666; font-size:12px; margin-bottom:5px; }
label small { display:block; color:#6b7280; font-size:12px; line-height:1.4; margin-top:4px; }
input, select, button { font:inherit; min-height:38px; border-radius:6px; }
input, select { box-sizing:border-box; width:100%; border:1px solid #d1d5db; padding:7px 9px; }
input:disabled { background:#f9fafb; color:#6b7280; }
button { padding:8px 12px; cursor:pointer; }
button:disabled { cursor:not-allowed; opacity:.6; }
.primary { border:1px solid #111; background:#111; color:#fff; }
.secondary { border:1px solid #9ca3af; background:#fff; color:#111; }
.error, .ok { border-radius:8px; padding:10px; margin-bottom:12px; }
.error { background:#ffecec; border:1px solid #ffb9b9; }
.ok { background:#e9ffe9; border:1px solid #b8f5b8; }
@media (max-width:900px){ .stock-operation-page{padding:12px;} .operation-grid{grid-template-columns:1fr;} .span-2,.span-3{grid-column:auto;} }
</style>
