<template>
  <div class="templates">
    <section v-if="templateAccessDenied" class="permission-note">
      <strong>当前账号没有代加工模板维护权限</strong>
      <p>请联系管理员开通模板维护权限。</p>
      <button type="button" @click="loadTemplates" :disabled="loading">重新检查</button>
    </section>

    <section v-else class="catalog" aria-label="代加工费用模板">
      <header class="toolbar">
        <h2>代加工费用模板 <small v-if="!listError && !loading">共 {{ templates.length }} 个</small></h2>
        <div class="actions">
          <button type="button" @click="loadTemplates" :disabled="loading" aria-label="刷新" title="刷新">
            <IconRefresh :size="16" /><span class="refresh-label">刷新</span>
          </button>
          <button type="button" class="primary" :disabled="loading || !!listError" @click="openEditor()">
            <IconPlus :size="17" />新增模板
          </button>
        </div>
      </header>
      <p v-if="published" class="success" role="status">已发布「{{ published }}」的新版本</p>
      <p v-if="listError" class="error" role="alert">{{ listError }}，请刷新列表重试。</p>
      <div v-else-if="!templates.length" class="empty" role="status">
        <IconFileInvoice :size="32" :stroke="1.5" />
        <strong>{{ loading ? '正在加载模板…' : '暂无模板' }}</strong>
        <span v-if="!loading">点击「新增模板」设置第一套费用规则。</span>
      </div>

      <div v-else class="template-list" :aria-busy="loading">
        <div class="columns headings" aria-hidden="true">
          <span>模板名称</span><span>当前发布版本</span><span>费用规则</span><span>操作</span>
        </div>
        <article v-for="row in templates" :key="row.id">
          <div class="columns summary">
            <div class="identity">
              <span class="file"><IconFileInvoice :size="20" :stroke="1.6" /></span>
              <button type="button" class="text name" :disabled="loading" @click="openEditor(row)">{{ row.name }}</button>
              <span v-if="row.is_default" class="default">默认</span>
              <span v-if="row.rules?.some(rule => rule.dynamic_processing)" class="default">分批锁价</span>
            </div>
            <span class="version" :class="{ current: row.current_version_no }">{{ row.current_version_no ? 'V' + row.current_version_no : '历史模板' }}</span>
            <button v-if="row.rules?.length" type="button" class="text preview"
              :aria-expanded="expandedId === row.id" :aria-controls="'rules-' + row.id"
              :title="expandedId === row.id ? '收起规则' : '查看计费明细'" @click="expandedId = expandedId === row.id ? null : row.id">
              <span class="count">{{ row.rules.length }} 条</span>
              <span class="names">{{ row.rules.map(rule => rule.name).join('、') }}</span>
              <IconChevronDown :size="16" />
            </button>
            <span v-else class="preview">暂无可计费规则</span>
            <button type="button" class="edit" :disabled="loading" @click="openEditor(row)"><IconPencil :size="15" />编辑</button>
          </div>
          <div v-if="expandedId === row.id" :id="'rules-' + row.id" class="breakdown">
            <div class="details headings">
              <span>费用名称</span><span>计费来源</span><span>适用工序</span><span>单价 / 倍率</span>
            </div>
            <div v-for="rule in row.rules" :key="rule.id" class="details">
              <strong>{{ rule.name }}<small v-if="rule.product_id" class="scope-name">{{ rule.product_name }} · {{ rule.spec_name }}</small></strong>
              <span>{{ basisLabel(rule.basis) }}<template v-if="rule.material_name"> · {{ rule.material_name }}</template></span>
              <span><template v-if="rule.combined_operation_id">{{ rule.combined_operation_name }} ＋ </template>{{ rule.operation_name || '整工单通用' }}</span>
              <div class="prices">
                <span v-for="tier in priceTiers(rule)" :key="tier.min_quantity">
                  <span v-if="rule.tiers?.length > 1" class="threshold">{{ tier.min_quantity }} {{ ruleUnit(rule) }} 起</span>
                  {{ rule.basis === 'factory_material_actual_cost' ? '×' + tier.unit_price : '¥' + tier.unit_price + ' / ' + ruleUnit(rule) }}
                </span>
              </div>
            </div>
          </div>
        </article>
      </div>
    </section>

    <dialog v-if="form" ref="editor" aria-labelledby="editor-title" @cancel.prevent="closeEditor">
      <header class="dialog-head">
        <h2 id="editor-title">{{ editingName ? '编辑模板' : '新增模板' }}</h2>
        <button type="button" class="text" aria-label="关闭" :disabled="saving" @click="closeEditor"><IconX :size="20" /></button>
      </header>
      <div class="scroll">
        <fieldset :disabled="saving">
          <div class="basics">
            <label>
              <span>模板名称</span>
              <input v-model.trim="form.name" autofocus placeholder="例如：标准烘焙加工" />
            </label>
            <label class="check"><input v-model="form.is_default" type="checkbox" />设为默认模板</label>
          </div>
          <p v-if="editingName && form.name && form.name !== editingName" class="notice">改名后将另存为新模板，原模板的规则保持不变。</p>

          <p v-if="form.is_default && templates.some(row => row.is_default && row.name !== form.name)" class="notice">发布后，此模板将替换当前默认模板。</p>

          <div class="lock-setting">
            <label class="check"><input v-model="form.dynamic_processing" type="checkbox" />按下单量锁价，分批按实结算</label>
            <p v-if="form.dynamic_processing">每个商品规格单独定档。普通、手封等同一工序的不同价格请选择对应规格，未指定规格的规则作为通用价。</p>
            <p v-else>沿用原有计费方式。启用锁价后可按商品规格和制袋装盒组合定价，新版本只用于新订单。</p>
          </div>
          <div class="rule-head">
            <strong>费用规则</strong>
            <button type="button" @click="addRule"><IconPlus :size="15" />增加规则</button>
          </div>
          <div v-for="(rule, index) in form.rules" :key="rule.local_id" class="rule">
            <div class="rule-head">
              <strong>规则 {{ index + 1 }}</strong>
              <button type="button" class="text remove" @click="form.rules.splice(index, 1)"><IconTrash :size="15" />删除规则</button>
            </div>
            <div class="fields" :class="{ material: isMaterial(rule) }">
              <label>
                <span>费用名称</span>
                <input v-model.trim="rule.name" placeholder="例如：烘焙费" />
              </label>
              <label>
                <span>费用类型</span>
                <select v-if="isMaterial(rule)" disabled><option>物料费</option></select>
                <select v-else v-model="rule.fee_type">
                  <option value="roasting">烘焙费</option>
                  <option value="labor">人工费</option>
                  <option value="material">物料费</option>
                  <option value="processing">代加工费</option>
                  <option value="packaging">包装费</option>
                  <option value="storage">仓储费</option>
                </select>
              </label>
              <label>
                <span>计费来源</span>
                <select v-model="rule.basis" @change="changeBasis(rule)">
                  <option v-for="option in basisOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
                </select>
              </label>
              <label v-if="isMaterial(rule)">
                <span>工厂原料</span>
                <select v-model.number="rule.material_id" @change="selectMaterial(rule)">
                  <option :value="0">选择厂供物料</option>
                  <option v-for="row in materials" :key="row.id" :value="row.id">{{ row.name }}</option>
                </select>
              </label>
              <label v-else>
                <span>适用工序</span>
                <select v-model.number="rule.operation_id">
                  <option :value="0">整工单通用</option>
                  <option v-for="op in operations" :key="op.id" :value="op.id">{{ op.name }}</option>
                </select>
              </label>
              <label>
                <span>计价单位</span>
                <select v-if="isMaterial(rule)" disabled><option>{{ rule.material_unit || '先选物料' }}</option></select>
                <select v-else v-model="rule.billing_unit">
                  <option v-for="unit in unitsFor(rule.basis, rule.material_id)" :key="unit">{{ unit }}</option>
                </select>
              </label>
              <label v-if="isMaterial(rule)">
                <span>单价（元）</span>
                <input v-model.number="rule.material_price" placeholder="填写约定单价" type="number" min="0" step="0.0001" />
              </label>
            </div>
            <div v-if="form.dynamic_processing && !isMaterial(rule)" class="scope-fields">
              <div class="spec-picker">
                <label :for="'fee-spec-' + rule.local_id">适用商品规格</label>
                <small>可搜客户、商品、规格或编号</small>
                <SearchableSelect
                  :input-id="'fee-spec-' + rule.local_id"
                  :model-value="rule.specKey || 'general'"
                  :options="specOptions"
                  :max-options="specOptions.length"
                  :disabled="saving"
                  require-explicit-selection
                  placeholder="输入关键词，空格分隔"
                  empty-text="没有匹配的规格，试试其他关键词"
                  @select="rule.specKey = $event.key"
                >
                  <template #option="{ option }">
                    <strong>{{ option.title }}</strong>
                    <small v-if="option.meta" :class="{ related: option.related }">{{ option.meta }}</small>
                  </template>
                </SearchableSelect>
                <small v-if="specSummaries.has(rule.specKey)" class="spec-summary">已选 · {{ specSummaries.get(rule.specKey) }}</small>
                <p v-else-if="rule.specKey" class="error">
                  {{ rule.specLabel }} #{{ rule.specKey }}（已失效，请重新选择）
                </p>
              </div>
              <label v-if="canCombine(rule)">
                <span>制袋＋装盒组合价</span>
                <select v-model.number="rule.combined_operation_id">
                  <option :value="0">单独装盒</option>
                  <option v-for="op in operations.filter(o => o.id !== rule.operation_id)" :key="op.id" :value="op.id">含前道 · {{ op.name }}</option>
                </select>
              </label>
              <p v-if="canCombine(rule)" class="combo-help">
                适用工序选装盒。组合价再选包含的制袋工序，另加一条单独装盒规则。新制袋和现货袋按每盒袋数分摊，已含制袋的部分不再收制袋费。
              </p>
            </div>
            <div v-if="!isMaterial(rule)" class="tiers">
              <div v-for="(tier, j) in rule.tiers" :key="j" class="tier">
                <label><span>起计量（{{ rule.billing_unit }}）</span><input v-model.number="tier.min_quantity" :disabled="j === 0" type="number" min="0" step="any" /></label>
                <label><span>{{ rule.basis === 'factory_material_actual_cost' ? '倍率' : '单价（元）' }}</span><input v-model.number="tier.unit_price" type="number" min="0" step="0.0001" /></label>
                <button v-if="j > 0" class="text remove" type="button" @click="rule.tiers.splice(j, 1)">删除该档</button>
                <button v-else type="button" class="text add-tier" @click="addTier(rule)"><IconPlus :size="15" />增加阶梯</button>
              </div>
            </div>
          </div>
          <p v-if="!form.rules.length">请至少增加一条费用规则。</p>

          <details class="legacy">
            <summary>旧模板兼容价格字段</summary>
            <div class="fields">
              <label><span>烘焙单价</span><input v-model.number="form.roast_unit_price" type="number" min="0" step="0.01" /></label>
              <label><span>咖啡豆包装费单价</span><input v-model.number="form.bean_pack_unit_price" type="number" min="0" step="0.01" /></label>
              <label><span>挂耳包装费单价</span><input v-model.number="form.drip_pack_unit_price" type="number" min="0" step="0.01" /></label>
              <label><span>SC挂靠费单价</span><input v-model.number="form.sc_unit_price" type="number" min="0" step="0.01" /></label>
            </div>
          </details>
        </fieldset>
      </div>
      <footer>
        <p v-if="saveError" class="error" role="alert">{{ saveError }}</p>
        <div class="actions">
          <span>只按实际完工数据计费，历史账单保留原版本。</span>
          <button type="button" :disabled="saving" @click="closeEditor">取消</button>
          <button type="button" class="primary" :disabled="saving || !form.rules.length" @click="saveTemplate">
            {{ saving ? '发布中…' : '保存并发布新版本' }}
          </button>
        </div>
      </footer>
    </dialog>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { IconChevronDown, IconFileInvoice, IconPencil, IconPlus, IconRefresh, IconTrash, IconX } from '@tabler/icons-vue'
import { apiGet, apiSend } from '../api/client'
import SearchableSelect from '../components/SearchableSelect.vue'
import { basisLabel, basisOptions } from '../lib/processing-fee-basis'

const loading = ref(false)
const saving = ref(false)
const listError = ref('')
const saveError = ref('')
const published = ref('')
const templates = ref([])
const operations = ref([])
const specs = ref([])
const materials = ref([])
const templateAccessDenied = ref(false)
const expandedId = ref(null)
const editor = ref(null)
const editingName = ref('')
const form = ref(null)
let nextRuleID = 1

const specKey = r => r.product_id && r.bom_spec_id ? r.product_id + '/' + r.bom_spec_id : ''
const specSummaries = computed(() => new Map(specs.value.map(spec => [
  specKey(spec), spec.spec_name + '（' + spec.inventory_unit + '） · #' + specKey(spec),
])))
const specOptions = computed(() => {
  // Renaming publishes a different template. Never infer bindings from a name.
  const templateID = form.value?.name === editingName.value ? form.value?.id : 0
  const related = []
  const others = []
  for (const spec of specs.value) {
    const key = specKey(spec)
    const matches = templateID > 0 && spec.owner_customer_id > 0 && spec.processing_price_template_id === templateID
    const owner = spec.owner_customer_name || (spec.owner_customer_id > 0 ? '客户 #' + spec.owner_customer_id : '未指定客户')
    const title = spec.product_name + ' · ' + spec.spec_name + '（' + spec.inventory_unit + '）'
    const meta = [matches ? '关联客户 · ' + owner : owner, '#' + key, spec.spec_code].filter(Boolean).join(' · ')
    const option = { id: key, key, title, meta, related: matches, label: title + ' · ' + owner + ' · #' + key, code: spec.spec_code }
    if (matches) related.push(option)
    else others.push(option)
  }
  return [{ id: 'general', key: '', title: '通用价', label: '通用价' }, ...related, ...others]
})
const canCombine = rule => rule.basis === 'actual_units' && rule.billing_unit === '盒' && ['processing', 'packaging'].includes(rule.fee_type)
function isMaterial(rule) { return rule.basis === 'factory_material_consumed' }
function priceTiers(rule) {
  return rule.tiers?.length ? rule.tiers : [{ min_quantity: 0, unit_price: rule.unit_price }]
}
function unitsFor(basis, materialID) {
  if (basis === 'factory_material_consumed') {
    const unit = materials.value.find(row => row.id === materialID)?.unit
    return !unit ? [] : ['kg', 'g', '克', '千克', '公斤'].includes(String(unit).trim().toLowerCase()) ? ['kg'] : [unit]
  }
  return ({ actual_input_kg: ['kg'], actual_output_kg: ['kg'], actual_units: ['袋','盒','件'], actual_minutes: ['分钟'], fixed_per_work_order: ['工单'], factory_material_actual_cost: ['元'] })[basis] || []
}
function ruleUnit(rule) {
  return rule.billing_unit || (rule.basis === 'actual_units' ? '件' : unitsFor(rule.basis, rule.material_id)[0]) || ''
}
function selectMaterial(rule) {
  rule.material_unit = unitsFor(rule.basis, rule.material_id)[0] || ''
  rule.material_price = ''
  const material = materials.value.find(row => row.id === rule.material_id)
  if (material && (!rule.name || rule.name.startsWith('厂供材料费 · '))) rule.name = '厂供材料费 · ' + material.name
}
function changeBasis(rule) {
  if (isMaterial(rule)) return
  const units = unitsFor(rule.basis)
  if (!units.includes(rule.billing_unit)) rule.billing_unit = units[0] || ''
}

function draftRule(rule = { name: '', fee_type: 'processing', basis: 'actual_output_kg', unit_price: '' }) {
  return {
    specKey: specKey(rule), specLabel: [rule.product_name, rule.spec_name].filter(Boolean).join(' · '),
    combined_operation_id: rule.combined_operation_id || 0,
    local_id: nextRuleID++, name: rule.name, fee_type: rule.fee_type, basis: rule.basis,
    operation_id: rule.operation_id || 0, billing_unit: isMaterial(rule) ? '' : ruleUnit(rule),
    tiers: isMaterial(rule) ? [{ min_quantity: 0, unit_price: 0 }] : priceTiers(rule).map(tier => ({ ...tier })),
    // 厂供净用量使用独立的固定单价。切换来源时保留已填的工序和阶梯。
    material_id: rule.material_id || 0, material_unit: isMaterial(rule) ? ruleUnit(rule) : '',
    material_price: isMaterial(rule) ? rule.unit_price : '',
  }
}
async function openEditor(row) {
  published.value = ''
  saveError.value = ''
  editingName.value = row?.name || ''
  form.value = {
    id: row?.id || 0,
    dynamic_processing: Boolean(row?.rules?.some(rule => rule.dynamic_processing)),
    name: editingName.value, is_default: !!row?.is_default,
    roast_unit_price: row?.roast_unit_price || 0, bean_pack_unit_price: row?.bean_pack_unit_price || 0,
    drip_pack_unit_price: row?.drip_pack_unit_price || 0, sc_unit_price: row?.sc_unit_price || 0,
    rules: row ? (row.rules || []).map(draftRule) : [draftRule()],
  }
  await nextTick()
  editor.value?.showModal()
}
function closeEditor() {
  if (saving.value) return
  editor.value?.close()
  form.value = null
}
async function addRule() {
  form.value.rules.push(draftRule())
  await nextTick()
  editor.value?.querySelector('.rule:last-of-type input')?.focus()
}
function addTier(rule) {
  const last = rule.tiers.at(-1)
  rule.tiers.push({ min_quantity: Number(last.min_quantity) + 1, unit_price: last.unit_price })
}

async function loadTemplates() {
  loading.value = true
  listError.value = ''
  try {
    const data = await apiGet('/api/outsource/templates')
    templateAccessDenied.value = false
    templates.value = data.rows || []
    operations.value = data.operations || []
    specs.value = data.specs || []
    materials.value = data.materials || []
    expandedId.value = null
  } catch (err) {
    templateAccessDenied.value = err.status === 403
    templates.value = []
    if (!templateAccessDenied.value) listError.value = err.message || '加载模板失败'
  } finally {
    loading.value = false
  }
}

function validateDraft(draft) {
  if (!draft.name) return '请填写模板名称。'
  // 接口按名称发布版本，禁止新增或改名时误更新其他模板。
  if (draft.name !== editingName.value && templates.value.some(row => row.name === draft.name)) {
    return '模板名称已存在，请换一个名称，或从列表编辑已有模板。'
  }
  for (const [index, rule] of draft.rules.entries()) {
    if (!rule.name) return '请填写规则 ' + (index + 1) + ' 的费用名称。'
    if (isMaterial(rule)) {
      if (!rule.material_id || !rule.material_unit) return '请选择工厂原料并核对计价单位。'
      if (rule.material_price === '') return '请填写厂供物料的约定单价。'
      continue
    }
    if (!draft.dynamic_processing && (rule.specKey || (canCombine(rule) && rule.combined_operation_id))) {
      return '请重新启用按下单量锁价。若要改用原计费方式，请先选择「通用价」清除商品规格，取消组合工序，再核对各条单价。'
    }
    if (draft.dynamic_processing) {
      if (rule.specKey && !specSummaries.value.has(rule.specKey)) return '商品规格已变更，请重新选择已发布的规格。'
      if (['actual_units', 'actual_input_kg'].includes(rule.basis) && !rule.operation_id) return '按件或投入重量收费请选择具体的适用工序。'
      if (canCombine(rule) && rule.combined_operation_id) {
        if (rule.operation_id === rule.combined_operation_id) return '制袋和装盒须选择不同工序。'
        if (!draft.rules.some(other => canCombine(other) && other.operation_id === rule.operation_id &&
          !other.combined_operation_id && (!other.specKey || other.specKey === rule.specKey))) {
          return '请增加同一装盒工序的单独装盒规则，填写约定单价。'
        }
      }
    }
    if (rule.tiers.some(tier => tier.min_quantity === '' || tier.unit_price === '')) return '请填写完整的起计量和单价或倍率。'
  }
  return ''
}

function rulePayload(rule, index) {
  const base = { name: rule.name, basis: rule.basis, sort_order: (index + 1) * 10 }
  if (form.value.dynamic_processing) {
    base.dynamic_processing = true
    if (!isMaterial(rule) && rule.specKey) {
      const [product, spec] = rule.specKey.split('/').map(Number)
      base.product_id = product
      base.bom_spec_id = spec
    }
    if (canCombine(rule) && rule.combined_operation_id) base.combined_operation_id = rule.combined_operation_id
  }
  if (isMaterial(rule)) {
    return {
      ...base, fee_type: 'material', operation_id: 0, material_id: rule.material_id,
      billing_unit: rule.material_unit, unit_price: rule.material_price,
    }
  }
  return {
    ...base, fee_type: rule.fee_type, operation_id: rule.operation_id, billing_unit: rule.billing_unit,
    unit_price: rule.tiers[0].unit_price, tiers: rule.tiers,
  }
}
async function saveTemplate() {
  if (saving.value) return
  const draft = form.value
  saveError.value = validateDraft(draft)
  if (saveError.value) return
  saving.value = true
  try {
    await apiSend('/api/outsource/templates', { body: {
      name: draft.name, is_default: draft.is_default,
      roast_unit_price: Number(draft.roast_unit_price || 0), bean_pack_unit_price: Number(draft.bean_pack_unit_price || 0),
      drip_pack_unit_price: Number(draft.drip_pack_unit_price || 0), sc_unit_price: Number(draft.sc_unit_price || 0),
      rules: draft.rules.map(rulePayload),
    } })
  } catch (err) {
    saveError.value = err.message || '发布模板失败'
    return
  } finally {
    saving.value = false
  }
  published.value = draft.name
  closeEditor()
  await loadTemplates()
}

onMounted(loadTemplates)
</script>

<style scoped src="./outsource-settings.css"></style>
