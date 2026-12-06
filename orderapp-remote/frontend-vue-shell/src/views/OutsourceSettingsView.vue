<template>
  <div class="page">
    <section v-if="templateAccessDenied" class="panel permission-note">
      <strong>当前账号没有代加工模板维护权限</strong>
      <p class="muted">请联系管理员开通模板维护权限。</p>
      <button class="secondary" type="button" @click="loadTemplates">重新检查</button>
    </section>

    <section v-else class="panel">
      <div class="panel-head">
        <div>
          <h2>代加工费用模板</h2>
          <p class="muted">每次保存都会发布不可修改的新版本；历史工单账单继续使用生成时的版本和计算快照。</p>
        </div>
        <button class="secondary" type="button" @click="loadTemplates" :disabled="loading">刷新</button>
      </div>
      <div v-if="templateError" class="error">{{ templateError }}</div>
      <div v-if="templateOK" class="ok">已发布模板新版本</div>

      <div class="form-grid">
        <label>
          <span>模板名称</span>
          <input v-model.trim="form.name" placeholder="代加工默认模板" />
        </label>
        <label class="check">
          <input v-model="form.is_default" type="checkbox" />
          <span>设为默认模板</span>
        </label>
      </div>

      <div class="rule-head">
        <div>
          <strong>费用规则</strong>
          <span class="muted">只按真实完工数据计费</span>
        </div>
        <button class="secondary" type="button" @click="addRule">增加规则</button>
      </div>
      <div class="rules">
        <div v-for="(rule, index) in form.rules" :key="rule.local_id" class="rule-row">
          <label>
            <span>费用名称</span>
            <input v-model.trim="rule.name" placeholder="例如：烘焙费" />
          </label>
          <label>
            <span>费用类型</span>
            <select v-model="rule.fee_type" :disabled="rule.basis === 'factory_material_consumed'">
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
          <label v-if="rule.basis === 'factory_material_consumed'">
            <span>工厂原料</span>
            <select v-model.number="rule.material_id" @change="selectMaterial(rule)">
              <option :value="0">选择厂供物料</option>
              <option v-for="row in materials" :key="row.id" :value="row.id">{{ row.name }}</option>
            </select>
          </label>
          <label><span>适用工序</span><select v-model.number="rule.operation_id"><option :value="0">整工单通用</option><option v-for="op in operations" :key="op.id" :value="op.id">{{ op.name }}</option></select></label>
          <label><span>计价单位</span><select v-model="rule.billing_unit"><option v-for="unit in unitsFor(rule.basis, rule.material_id)" :key="unit">{{ unit }}</option></select></label>
          <div class="price-tiers">
            <div v-for="(tier, j) in rule.tiers" :key="j" class="tier-inputs">
              <label><span>满 {{ rule.billing_unit }}</span><input v-model.number="tier.min_quantity" :disabled="j === 0" type="number" min="0" step="any"></label>
              <label><span>单价/倍率</span><input v-model.number="tier.unit_price" type="number" min="0" step="0.0001"></label>
              <button v-if="j > 0" class="secondary" type="button" @click="rule.tiers.splice(j, 1)">删除该档</button>
            </div>
            <button class="secondary" type="button" @click="rule.tiers.push({min_quantity: Number(rule.tiers.at(-1).min_quantity) + 1, unit_price: rule.tiers.at(-1).unit_price})">增加阶梯</button>
          </div>
          <button class="danger compact" type="button" @click="removeRule(index)">删除</button>
        </div>
        <div v-if="!form.rules.length" class="empty">请至少增加一条费用规则。</div>
      </div>

      <details class="legacy-fields">
        <summary>旧模板兼容价格字段</summary>
        <div class="form-grid legacy-grid">
          <label><span>烘焙单价</span><input v-model.number="form.roast_unit_price" type="number" min="0" step="0.01" /></label>
          <label><span>咖啡豆包装费单价</span><input v-model.number="form.bean_pack_unit_price" type="number" min="0" step="0.01" /></label>
          <label><span>挂耳包装费单价</span><input v-model.number="form.drip_pack_unit_price" type="number" min="0" step="0.01" /></label>
          <label><span>SC挂靠费单价</span><input v-model.number="form.sc_unit_price" type="number" min="0" step="0.01" /></label>
        </div>
      </details>
      <button class="primary" type="button" @click="saveTemplate" :disabled="saving || !form.rules.length">保存并发布新版本</button>
    </section>

    <section v-if="!templateAccessDenied" class="panel">
      <div class="section-title">现有模板与当前发布版本</div>
      <div class="table-wrap">
        <table>
          <thead><tr><th>模板</th><th>默认</th><th>当前发布版本</th><th>规则</th></tr></thead>
          <tbody>
            <tr v-for="row in templates" :key="row.id">
              <td><button class="secondary compact-action" type="button" @click="editTemplate(row)">{{ row.name }}</button></td>
              <td>{{ row.is_default ? '是' : '否' }}</td>
              <td>{{ row.current_version_no ? `V${row.current_version_no}` : '历史模板' }}</td>
              <td>
                <div v-if="row.rules?.length" class="rule-tags">
                  <span v-for="rule in row.rules" :key="rule.id">{{ rule.name }} · {{ basisLabel(rule.basis) }} · {{ rule.operation_name || '整工单' }} · {{ rule.tiers?.length ? rule.tiers.map(t => t.min_quantity + (rule.billing_unit || '') + '起 ¥' + t.unit_price).join(' / ') : money(rule.unit_price) }}</span>
                </div>
                <span v-else class="muted">暂无可计费规则</span>
              </td>
            </tr>
            <tr v-if="!templates.length"><td colspan="4" class="muted">暂无模板</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { apiGet, apiSend } from '../api/client'

import { basisLabel, basisOptions } from '../lib/processing-fee-basis'

const loading = ref(false)
const saving = ref(false)
const templateError = ref('')
const templateOK = ref(false)
const templates = ref([])
const operations = ref([])
const materials = ref([])
const templateAccessDenied = ref(false)
let nextRuleID = 1
const form = reactive({
  name: '', is_default: false,
  roast_unit_price: 0, bean_pack_unit_price: 0, drip_pack_unit_price: 0, sc_unit_price: 0,
  rules: [],
})

function money(value) { return Number(value || 0).toFixed(2) }
function unitsFor(basis, materialID) {
  if (basis === 'factory_material_consumed') {
    const unit = materials.value.find(row => row.id === materialID)?.unit
    return !unit ? [] : ['kg', 'g', '克', '千克', '公斤'].includes(String(unit).trim().toLowerCase()) ? ['kg'] : [unit]
  }
  return ({ actual_input_kg: ['kg'], actual_output_kg: ['kg'], actual_units: ['袋','盒','件'], actual_minutes: ['分钟'], fixed_per_work_order: ['工单'], factory_material_actual_cost: ['元'] })[basis] || []
}
function selectMaterial(rule) {
  rule.billing_unit = unitsFor(rule.basis, rule.material_id)[0] || ''
  const material = materials.value.find(row => row.id === rule.material_id)
  if (material && (!rule.name || rule.name.startsWith('厂供材料费 · '))) rule.name = '厂供材料费 · ' + material.name
}
function changeBasis(rule) {
  if (rule.basis === 'factory_material_consumed') rule.fee_type = 'material'
  else rule.material_id = 0
  rule.billing_unit = unitsFor(rule.basis, rule.material_id)[0] || ''
}
function editTemplate(row) {
  Object.assign(form, {name:row.name, is_default:row.is_default, roast_unit_price:row.roast_unit_price, bean_pack_unit_price:row.bean_pack_unit_price, drip_pack_unit_price:row.drip_pack_unit_price, sc_unit_price:row.sc_unit_price})
  form.rules = (row.rules || []).map(rule => ({...rule, local_id:nextRuleID++, operation_id:rule.operation_id || 0, material_id:rule.material_id || 0, billing_unit:rule.billing_unit || (rule.basis === 'actual_units' ? '件' : unitsFor(rule.basis, rule.material_id)[0]), tiers:rule.tiers?.map(tier=>({...tier})) || [{min_quantity:0, unit_price:rule.unit_price}] }))
}
function addRule() {
  form.rules.push({ local_id: nextRuleID++, fee_type: 'processing', name: '', basis: 'actual_output_kg', operation_id: 0, billing_unit: 'kg', tiers: [{min_quantity: 0, unit_price: 0}], unit_price: 0, sort_order: form.rules.length * 10 + 10 })
}
function removeRule(index) { form.rules.splice(index, 1) }
function resetForm() {
  form.name = ''; form.is_default = false
  form.roast_unit_price = 0; form.bean_pack_unit_price = 0; form.drip_pack_unit_price = 0; form.sc_unit_price = 0
  form.rules = []
  addRule()
}
async function loadTemplates() {
  loading.value = true; templateError.value = ''; templateAccessDenied.value = false
  try {
    const data = await apiGet('/api/outsource/templates')
    templates.value = data.rows || []
    operations.value = data.operations || []
    materials.value = data.materials || []
  } catch (err) {
    templateAccessDenied.value = err.status === 403
    templates.value = []
    if (!templateAccessDenied.value) templateError.value = err.message || '加载模板失败'
  }
  finally { loading.value = false }
}

async function saveTemplate() {
  saving.value = true; templateError.value = ''; templateOK.value = false
  try {
    if (form.rules.some(rule => rule.basis === 'factory_material_consumed' && (!rule.material_id || !rule.billing_unit))) {
      templateError.value = '厂供物料实际净用量规则需选择工厂原料与计价单位。'
      return
    }
    await apiSend('/api/outsource/templates', { body: {
      name: form.name, is_default: Boolean(form.is_default),
      roast_unit_price: Number(form.roast_unit_price || 0), bean_pack_unit_price: Number(form.bean_pack_unit_price || 0),
      drip_pack_unit_price: Number(form.drip_pack_unit_price || 0), sc_unit_price: Number(form.sc_unit_price || 0),
      rules: form.rules.map((rule, index) => ({ fee_type: rule.fee_type, name: rule.name, basis: rule.basis, ...(rule.basis === 'factory_material_consumed' ? {material_id:rule.material_id} : {}), unit_price: Number(rule.tiers[0].unit_price), operation_id: rule.operation_id, billing_unit: rule.billing_unit, tiers: rule.tiers.map(tier => ({min_quantity: tier.min_quantity, unit_price: tier.unit_price})), sort_order: (index + 1) * 10 })),
    } })
    templateOK.value = true; resetForm(); await loadTemplates()
  } catch (err) { templateError.value = err.message || '发布模板失败' }
  finally { saving.value = false }
}

onMounted(() => { resetForm(); loadTemplates() })
</script>

<style scoped src="./processing-billing.css"></style>
