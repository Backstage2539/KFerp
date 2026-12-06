<template>
  <main class="manager">
    <h2>代加工管理</h2>
    <nav class="tabs" aria-label="代加工管理">
      <button
        v-for="tab in tabs"
        :key="tab"
        type="button"
        :aria-pressed="activeTab === tab"
        @click="activeTab = tab"
      >
        {{ tab }}
      </button>
    </nav>
    <OutsourceSettingsView v-if="activeTab === '代加工费用模板'" />
    <template v-else>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <p v-if="notice" role="status" class="notice">{{ notice }}</p>
      <div v-if="loading" role="status">正在读取工单类型…</div>
      <div v-else class="workspace">
        <aside class="card type-list">
          <header>
            <h3>工单类型</h3>
            <button type="button" class="primary" @click="choose(newWorkOrderType())">＋ 新增类型</button>
          </header>
          <p v-if="!rows.length" class="hint">暂无工单类型</p>
          <button
            v-for="row in rows"
            :key="row.id"
            type="button"
            class="type-option"
            :aria-pressed="row.id === form.id"
            @click="choose(row)"
          >
            <span>{{ row.name }}</span
            ><small>{{ statusLabel(row.status) }}</small>
          </button>
        </aside>
        <form class="card form" @submit.prevent="save(true)">
          <header>
            <h3>{{ form.name || '新增工单类型' }}</h3>
            <span class="state">{{ statusLabel(form.status) }}</span>
          </header>
          <label v-if="!productBinding">类型名称<input v-model.trim="form.name" placeholder="例如：咖啡代烘焙" required /></label>
          <label v-if="!form.version_id || productBinding">配置方式
            <select v-model="productBinding" :disabled="Boolean(form.version_id)">
              <option :value="true">商品创建器模板与客户商品</option>
              <option :value="false">原料快捷工单</option>
            </select>
          </label>
          <section v-if="productBinding">
            <label>代加工客户<select v-model.number="bindingCustomerID" :disabled="Boolean(form.id)" required>
              <option :value="0" disabled>选择一个客户</option>
              <option v-for="row in customers" :key="row.id" :value="row.id">{{ row.name }}</option>
            </select></label>
            <label>已发布的商品创建器模板<select v-model.number="form.creator_version_id" @change="clearBoundProduct" required>
              <option :value="0" disabled>选择商品创建器模板</option>
              <option v-for="row in creatorTemplates" :key="row.id" :value="row.id">{{ row.name }}</option>
            </select></label>
            <button type="button" class="link" :disabled="!canCreateProduct || busy" @click="startCustomerProduct">用模板创建客户商品</button>
            <label>客户商品及 BOM 规格<select :value="boundSpecKey" @change="chooseBoundProduct($event.target.value)" required>
              <option value="" disabled>选择已发布的客户商品规格</option>
              <option v-for="row in boundSpecs" :key="boundKey(row)" :value="boundKey(row)">{{ row.name }}</option>
            </select></label>
            <p v-if="!boundSpecs.length" class="hint">先在商品创建器指定客户归属及每种物料的供料方，再发布商品 BOM。</p>
          </section>
          <template v-else>
          <label
            >预选工艺<select v-model.number="form.operation_step_id">
              <option :value="0">请选择工艺及工序</option>
              <option v-for="s in steps" :key="s.id" :value="s.id">{{ s.name }}</option>
            </select></label
          >
          <section>
            <h4>BOM 模板</h4>
            <div class="flow">
              <span>{{ inputNames[form.input_kind] }}</span
              ><b>→</b><span>{{ stepLabel }}</span
              ><b>→</b><span>{{ outputNames[form.output_kind] }}</span>
            </div>
            <div class="pair">
              <label
                >产出形态<select :value="form.output_kind" @change="changeKind($event.target.value)">
                  <option v-for="(v, k) in outputNames" :key="k" :value="k">{{ v }}</option>
                </select></label
              >
              <label
                >客户投入<select v-model="form.input_kind">
                  <option v-for="k in allowedInputs" :key="k" :value="k">{{ inputNames[k] }}</option>
                </select></label
              >
            </div>
            <template v-if="form.output_kind !== 'bulk_roasted'"
              ><label
                >产出规格<select
                  :value="form.spec_template_variant_id"
                  @change="chooseSpec(Number($event.target.value))"
                >
                  <option :value="0">选择已发布的规格</option>
                  <option v-for="s in specs.filter((s) => s.grams > 0)" :key="s.id" :value="s.id">
                    {{ s.name }}
                  </option>
                </select></label
              >
              <label
                >单位净重（g）<input
                  v-model.number="form.output_grams"
                  readonly
                  type="number"
                  min="1"
                  step="1" /></label
            ></template>
            <div class="pair">
              <label
                >产出单位<output>{{ form.output_unit || '请选择产出规格' }}</output></label
              ><label
                >预计出成率（%）<input
                  v-model.number="yieldPct"
                  type="number"
                  min="0.01"
                  max="100"
                  step="any"
              /></label>
            </div>
            <div v-if="form.output_kind === 'drip' && form.input_kind !== 'powder'" class="pair">
              <label
                >研磨工艺<select v-model.number="form.grind_step_id">
                  <option :value="0">请选择研磨工序</option>
                  <option v-for="s in steps" :key="s.id" :value="s.id">{{ s.name }}</option>
                </select></label
              ><label
                >研磨出成率（%）<input
                  v-model.number="grindPct"
                  type="number"
                  min="0.01"
                  max="100"
                  step="any"
              /></label>
            </div>
          </section>
          <label
            >开放范围<select v-model="form.all_customers">
              <option :value="false">指定代加工客户</option>
              <option :value="true">全部已开通代加工的客户</option>
            </select></label
          >
          <div v-if="!form.all_customers" class="customer-scope">
            <label>添加客户<input v-model.trim="customerQuery" placeholder="搜索客户名称" /></label>
            <div class="checks">
              <label v-for="c in visibleCustomers" :key="c.id"
                ><input v-model="form.customer_ids" type="checkbox" :value="c.id" />{{ c.name }}</label
              >
            </div>
          </div>
          <p v-if="form.canvas_error" class="error" role="alert">{{ form.canvas_error }}</p>
          <button type="button" class="link" :disabled="busy" @click="editCreator">在商品创建器中编辑</button>
          </template>
          <footer>
            <button
              v-if="form.version_id && form.status !== 'disabled'"
              type="button"
              :disabled="busy"
              @click="save(false, 'disabled')"
            >
              停用类型</button
            ><button type="button" :disabled="busy || (productBinding && !selectedBoundSpec)" @click="save(false)">保存草稿</button
            ><button type="submit" class="primary" :disabled="busy || (productBinding && !selectedBoundSpec)">发布类型</button>
          </footer>
        </form>
        <aside class="card preview">
          <h3>客户下单预览</h3>
          <template v-if="productBinding">
            <dl><dt>工单类型</dt><dd>{{ selectedCreator?.name || form.name || '请选择商品创建器模板' }}</dd><dt>客户商品</dt><dd>{{ selectedBoundSpec?.name || '请选择客户商品规格' }}</dd></dl>
            <p v-if="selectedBoundSpec">客户填写生产件数后，系统按商品 BOM 试算用料和费用。</p>
          </template>
          <template v-else>
          <dl>
            <dt>工单类型</dt>
            <dd>{{ form.name || '未填写' }}</dd>
            <dt>我的原料</dt>
            <dd>
              <select
                v-if="form.input_kind === 'roasted_or_powder'"
                v-model="previewSource"
                aria-label="预览投入原料"
              >
                <option value="roasted">熟豆</option>
                <option value="powder">咖啡粉</option></select
              ><template v-else>{{ inputNames[form.input_kind] }}</template>
            </dd>
          </dl>
          <label
            >目标{{ outputNames[form.output_kind] }}（{{ form.output_unit }}）<input
              v-model.number="previewQty"
              type="number"
              min="0.001"
              step="any"
          /></label>
          <div class="result">
            <span>预计需用原料</span
            ><strong>{{
              needed === null
                ? '—'
                : (needed / 1000).toLocaleString('zh-CN', { maximumFractionDigits: 3 }) + ' kg'
            }}</strong>
          </div>
          </template>
        </aside>
      </div>
    </template>
  </main>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import { apiGet, apiSend } from '../api/client'
import { newWorkOrderType, publicationPayload, previewInputGrams } from '../lib/work-order-type-settings.js'
import OutsourceSettingsView from './OutsourceSettingsView.vue'
const props = defineProps({ viewParams: Object })
const tabs = ['代加工配置', '代加工费用模板'],
  activeTab = ref('代加工配置')
const rows = ref([]),
  steps = ref([]),
  specs = ref([]),
  customers = ref([]),
  form = ref(newWorkOrderType()),
  customerQuery = ref('')
const creatorTemplates = ref([]), products = ref([]), productBinding = ref(true)
const lockedProduct = ref(null)
const bindingCustomerID = computed({
  get: () => Number(form.value.customer_ids?.[0] || 0),
  set: (id) => {
    form.value.customer_ids = id ? [id] : []
    clearBoundProduct()
  },
})
const selectedCreator = computed(() => creatorTemplates.value.find(row => row.id === form.value.creator_version_id))
const canCreateProduct = computed(() => bindingCustomerID.value > 0 && selectedCreator.value)
const boundSpecs = computed(() => products.value.filter(row =>
  row.customer_id === bindingCustomerID.value && row.creator_version_id === form.value.creator_version_id &&
  (!lockedProduct.value || (row.parent_id === lockedProduct.value.productID && row.id === lockedProduct.value.specID)),
))
const boundKey = (row) => [row.parent_id, row.id, row.variant_id].join(':')
const selectedBoundSpec = computed(() => boundSpecs.value.find(row =>
  row.id === form.value.bom_spec_id && row.variant_id === form.value.bom_variant_id && row.parent_id === form.value.product_id,
))
const boundSpecKey = computed(() => selectedBoundSpec.value ? boundKey(selectedBoundSpec.value) : '')
const busy = ref(false),
  loading = ref(true),
  error = ref(''),
  notice = ref(''),
  previewQty = ref(10)
const outputNames = { bulk_roasted: '散装熟豆', drip: '挂耳咖啡', bagged: '袋装咖啡豆' },
  inputNames = { green: '客户生豆', roasted: '熟豆', powder: '咖啡粉', roasted_or_powder: '熟豆或咖啡粉' }
const allowedInputs = computed(
  () =>
    ({ bulk_roasted: ['green'], drip: ['roasted_or_powder', 'powder', 'roasted'], bagged: ['roasted'] })[
      form.value.output_kind
    ],
)
const visibleCustomers = computed(() =>
  customers.value.filter(
    (c) =>
      form.value.customer_ids.includes(c.id) || (customerQuery.value && c.name.includes(customerQuery.value)),
  ),
)
const stepLabel = computed(
  () =>
    steps.value
      .find((s) => s.id === form.value.operation_step_id)
      ?.name.split(' · ')
      .at(-1) || '请选择工艺',
)
const pct = (key) =>
  computed({
    get: () => Number((100 * Number(form.value[key] || 0)).toFixed(6)),
    set: (v) => (form.value[key] = Number(v) / 100),
  })
const yieldPct = pct('yield_rate'),
  grindPct = pct('grind_yield_rate')
const previewSource = ref('roasted')
const needed = computed(() =>
  previewInputGrams(
    form.value,
    previewQty.value,
    form.value.input_kind === 'roasted_or_powder' ? previewSource.value : form.value.input_kind,
  ),
)
const savedForm = ref('')
const statusLabel = (s) => ({ draft: '草稿', published: '已发布', disabled: '已停用' })[s] || '草稿'
function choose(row) {
  form.value = { ...newWorkOrderType(), creator_version_id: 0, product_id: 0, bom_spec_id: 0, bom_variant_id: 0, ...row, customer_ids: [...(row.customer_ids || [])] }
  productBinding.value = Boolean(row.product_id || (!row.id && !row.version_id))
  lockedProduct.value = row.id && row.product_id ? {productID:row.product_id,specID:row.bom_spec_id} : null
  savedForm.value = JSON.stringify(form.value)
  customerQuery.value = ''
  error.value = ''
  notice.value = ''
  previewQty.value = form.value.output_kind === 'bulk_roasted' ? 10 : 100
}
function clearBoundProduct() {
  Object.assign(form.value, {product_id:0, bom_spec_id:0, bom_variant_id:0})
}
function chooseBoundProduct(key) {
  const row = boundSpecs.value.find(spec => boundKey(spec) === key)
  if (!row) { clearBoundProduct(); return }
  Object.assign(form.value, {product_id:row.parent_id, bom_spec_id:row.id, bom_variant_id:row.variant_id})
  if (!form.value.name) form.value.name = selectedCreator.value?.name || row.name
}
function startCustomerProduct() {
  if (!canCreateProduct.value) return
  const returnParams = {
    ...(form.value.id ? { type_id: form.value.id } : {}),
    creator_version_id: selectedCreator.value.id,
    customer_id: bindingCustomerID.value,
    type_name: form.value.name,
  }
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', {
    detail: {
      key: 'productCreator',
      params: { template_id: selectedCreator.value.parent_id, start_run: true, processing_customer_id: bindingCustomerID.value },
      returnNavigation: { key:'processingManagement', params:returnParams, label:'返回代加工配置' },
    },
  }))
}
function changeKind(k) {
  Object.assign(form.value, {
    output_kind: k,
    input_kind: k === 'bulk_roasted' ? 'green' : k === 'bagged' ? 'roasted' : 'roasted_or_powder',
    output_unit: k === 'bulk_roasted' ? 'kg' : '',
    output_grams: k === 'bulk_roasted' ? 1000 : 0,
    yield_rate: k === 'bulk_roasted' ? 0.85 : 1,
    spec_template_version_id: 0,
    spec_template_variant_id: 0,
  })
  previewQty.value = k === 'bulk_roasted' ? 10 : 100
}
function chooseSpec(id) {
  const spec = specs.value.find((s) => s.id === id)
  Object.assign(form.value, {
    spec_template_variant_id: id,
    spec_template_version_id: spec?.parent_id || 0,
    output_unit: spec?.unit || '',
    output_grams: spec?.grams || 0,
  })
}
async function load() {
  try {
    const data = await apiGet('/api/outsource/work-order-types')
    rows.value = data.rows || []
    steps.value = data.steps || []
    specs.value = data.specs || []
    customers.value = data.customers || []
    creatorTemplates.value = data.creator_templates || []
    products.value = data.products || []
    const returnId = Number(
      props.viewParams?.type_id || new URLSearchParams(window.location.search).get('type_id'),
    )
    choose(rows.value.find((r) => r.id === returnId) || rows.value[0] || newWorkOrderType())
    if (props.viewParams?.creator_version_id && props.viewParams.customer_id) {
      if (!returnId) choose(newWorkOrderType())
      productBinding.value = true
      form.value.creator_version_id = Number(props.viewParams.creator_version_id)
      bindingCustomerID.value = Number(props.viewParams.customer_id)
      form.value.name = props.viewParams.type_name || form.value.name
      if (boundSpecs.value.length === 1) {
        chooseBoundProduct(boundKey(boundSpecs.value[0]))
      }
    }
  } catch (e) {
    error.value = e.message || '工单类型读取失败'
  } finally {
    loading.value = false
  }
}
async function save(publish, status) {
  if (busy.value) return
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    const body = productBinding.value ? {
      id: form.value.id,
      revision: form.value.revision,
      name: selectedCreator.value?.name || form.value.name,
      status: status || 'draft',
      output_kind: 'private_product',
      creator_template_id: selectedCreator.value?.parent_id || form.value.creator_template_id,
      creator_version_id: form.value.creator_version_id,
      customer_ids: form.value.customer_ids,
      product_id: form.value.product_id,
      bom_spec_id: form.value.bom_spec_id,
      bom_variant_id: form.value.bom_variant_id,
    } : publicationPayload({ ...form.value, status: status || 'draft' }, steps.value)
    const row = await apiSend('/api/outsource/work-order-types', { body: { ...body, publish } })
    rows.value = [...rows.value.filter((r) => r.id !== row.id), row].sort((a, b) => a.id - b.id)
    choose(row)
    notice.value = publish ? '工单类型已发布' : status === 'disabled' ? '工单类型已停用' : '草稿已保存'
    return row
  } catch (e) {
    error.value = e.message || '保存失败'
  } finally {
    busy.value = false
  }
}
async function editCreator() {
  const row = form.value.id && (form.value.canvas_error || savedForm.value === JSON.stringify(form.value)) ? form.value : await save(false)
  if (!row) return
  window.dispatchEvent(
    new CustomEvent('kferp:navigate-view', {
      detail: {
        key: 'productCreator',
        params: { template_id: row.creator_template_id, type_id: row.id },
        returnNavigation: {
          key: 'processingManagement',
          params: { type_id: row.id },
          label: '返回代加工配置',
        },
      },
    }),
  )
}
onMounted(load)
</script>
<style scoped>
.manager {
  color: #142033;
  background: #f7f9fb;
  padding: 22px;
  border-radius: 10px;
}
.manager h2,
.manager h3,
.manager h4 {
  margin: 0;
}
.tabs {
  display: flex;
  gap: 24px;
  border-bottom: 1px solid #d9e1e5;
  margin: 12px 0 18px;
}
.tabs button {
  background: transparent;
  border: 0;
  border-bottom: 2px solid transparent;
  border-radius: 0;
  padding: 12px 3px;
}
.tabs button[aria-pressed='true'] {
  border-color: #278456;
  color: #206b46;
}
.workspace {
  display: grid;
  grid-template-columns: minmax(170px, 0.8fr) minmax(320px, 1.8fr) minmax(200px, 0.9fr);
  gap: 12px;
  align-items: start;
}
.card {
  background: white;
  border: 1px solid #dce3e7;
  border-radius: 10px;
  padding: 18px;
}
.card header,
.card footer,
.result {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.manager button,
.manager input,
.manager select,
.manager output {
  font: inherit;
}
.manager button {
  cursor: pointer;
  border: 1px solid #dce3e7;
  background: white;
  color: #344054;
  border-radius: 6px;
  padding: 8px 11px;
}
.manager button:disabled {
  opacity: 0.55;
}
.manager button.primary {
  background: #278456;
  border-color: #278456;
  color: white;
}
.type-list header {
  margin-bottom: 16px;
  flex-wrap: wrap;
}
.type-option {
  width: 100%;
  display: flex;
  justify-content: space-between;
  align-items: center;
  text-align: left;
  margin: 4px 0;
}
.type-option[aria-pressed='true'],
.state,
.notice,
.result {
  background: #e8f6ed;
  color: #236844;
}
.type-option small,
.hint {
  color: #667487;
  font-size: 12px;
}
.state {
  font-size: 12px;
  border-radius: 5px;
  padding: 3px 8px;
}
.form {
  display: grid;
  gap: 15px;
}
.card label {
  display: grid;
  gap: 6px;
  font-size: 13px;
}
.card input,
.card select,
.card output,
.preview dd {
  width: 100%;
  box-sizing: border-box;
  border: 1px solid #d0d9df;
  border-radius: 6px;
  padding: 8px;
  background: white;
}
.form section {
  background: #f8fafb;
  border: 1px solid #e2e8e9;
  border-radius: 8px;
  padding: 12px;
  display: grid;
  gap: 12px;
}
.flow,
.pair {
  display: flex;
  gap: 8px;
  align-items: center;
}
.flow span {
  border: 1px solid #aed1bd;
  background: #fff;
  padding: 8px;
  border-radius: 6px;
  text-align: center;
  flex: 1;
}
.flow b,
.manager button.link {
  color: #278456;
}
.pair label {
  flex: 1;
  min-width: 0;
}
.manager button.link {
  justify-self: start;
  border: 0;
  background: transparent;
  text-decoration: underline;
  padding-left: 0;
}
.form footer {
  justify-content: flex-end;
  flex-wrap: wrap;
}
.checks {
  max-height: 140px;
  overflow: auto;
}
.checks label {
  display: flex;
  align-items: center;
  margin-top: 8px;
}
.checks input {
  width: auto;
}
.preview dl {
  margin: 18px 0;
  display: grid;
  gap: 8px;
}
.preview dd {
  background: #f7f9fb;
  margin: 0;
}
.preview dt {
  font-size: 13px;
}
.result {
  margin-top: 20px;
  padding: 10px;
  border-radius: 6px;
}
.error {
  color: #ad3124;
}
.notice {
  padding: 6px;
}
.hint {
  line-height: 1.5;
}
@media (max-width: 1080px) {
  .workspace {
    grid-template-columns: 180px 1fr;
  }
  .preview {
    grid-column: 2;
  }
}
@media (max-width: 700px) {
  .manager {
    padding: 8px;
  }
  .workspace {
    grid-template-columns: 1fr;
  }
  .preview {
    grid-column: auto;
  }
  .pair {
    align-items: stretch;
    flex-direction: column;
  }
}
</style>
