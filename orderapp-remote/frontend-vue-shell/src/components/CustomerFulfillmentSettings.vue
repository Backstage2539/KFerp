<template>
  <component :is="embedded ? 'section' : 'details'" class="fulfillment-settings" :open="embedded" @toggle="onToggle">
    <summary v-if="!embedded">一件代发履约设置</summary>
    <p>直接修改客户有特殊约定的项目，其他项目沿用原规则。点击“保存履约设置”一次保存全部场景。</p>
    <p>修改服务费会更新此客户该场景下所有未出账的自动计费订单。填 0 表示免费。人工调整和已出账金额保持不变。</p>
    <div v-if="error" class="error" role="alert">{{ error }}</div>
    <div v-if="message" class="ok" role="status">{{ message }}</div>
    <span v-if="loading">正在加载履约设置…</span>
    <template v-else-if="loaded">
      <div v-if="form.modes.some(row => row.enabled)" class="automatic-ordering">
        <label class="toggle"><input type="checkbox" checked disabled />商品下单已自动开启</label>
        <p class="hint">库存代发或无库存代发开启期间，商品下单不能单独关闭；价格仍按客户已绑定的商品下单价格表核对。</p>
      </div>
      <fieldset :disabled="saving"><legend>购买商品加工</legend>
        <label class="toggle"><input v-model="form.purchase_processing.enabled" type="checkbox" /> 购买咖啡豆时允许代加工挂耳</label>
        <template v-if="form.purchase_processing.enabled">
          <p>使用此客户绑定的代加工费用模板。</p>
          <label>默认挂耳规格（克/袋）<input v-model.number="form.purchase_processing.default_grams" type="number" min="1" step="1" /></label>
          <label>标签及印刷要求<input v-model.trim="form.purchase_processing.label" maxlength="500" /></label>
        </template>
      </fieldset>
      <fieldset v-for="mode in form.modes" :key="mode.mode" :disabled="saving">
        <legend><label class="toggle"><input v-model="mode.enabled" type="checkbox" /> {{ mode.mode === 'stock' ? '库存代发' : '现做现发' }}</label></legend>
        <template v-if="mode.enabled">
          <div v-if="form.defaults_revision" class="configuration-source">
            <span>{{ mode.inherited_fields.length === fulfillmentDefaultFields.length ? '跟随共享默认' : `自定义 ${fulfillmentDefaultFields.length - mode.inherited_fields.length} 项` }} · 默认 V{{ form.defaults_revision }}</span>
            <button type="button" class="source-link" @click="restoreFulfillmentDefaults(mode, form.defaults)">全部恢复默认</button>
          </div>
          <p v-else class="hint">尚未设置共享默认，请填写本场景的服务费，免费填 0。</p>
          <div v-if="mode.mode === 'stock'" class="warehouse-picker">
            <label>客户成品仓
              <select v-model="mode.warehouse_code"><option value="">请选择此客户的成品仓</option><option v-if="mode.warehouse_code && !warehouses.some(row => row.code === mode.warehouse_code)" :value="mode.warehouse_code" disabled>原仓库不可用，请重新选择</option><option v-for="warehouse in warehouses" :key="warehouse.code" :value="warehouse.code">{{ warehouse.name || warehouse.code }}</option></select>
            </label>
            <button type="button" class="secondary" @click="warehouseDrawerOpen = true">打开仓库</button>
          </div>
          <p v-if="mode.mode === 'stock' && !warehouses.length" class="hint">尚无可用客户成品仓，可点击“打开仓库”新增或绑定虚拟子仓。</p>
          <label>默认运费模板
            <select v-model.number="mode.shipping_template_id" @change="customizeFulfillmentField(mode, 'shipping_template_id')">
              <option :value="0">继承客户档案／系统默认</option>
              <option v-if="mode.shipping_template_id && !templates.some(row => Number(row.id) === Number(mode.shipping_template_id))" :value="mode.shipping_template_id" disabled>原模板不可用，请重新选择</option>
              <option v-for="template in templates" :key="template.id" :value="template.id" :disabled="!template.active">{{ template.name }} · V{{ template.revision }}{{ template.active ? '' : '（停用）' }}</option>
            </select>
          </label>
          <div class="fees-grid">
            <label>每票固定附加运费（元）
              <input v-model="mode.surcharge" type="number" min="0" step="0.01" @input="customizeFulfillmentField(mode, 'shipping_surcharge_cents')" />
            </label>
            <label>每单固定服务费（元）
              <input v-model="mode.fixed_fee" type="number" min="0" step="0.01" placeholder="免费填写 0" @input="customizeFulfillmentField(mode, 'fixed_fee_cents')" />
            </label>
          </div>
          <label class="toggle shipping-free">
            <input v-model="mode.shipping_free" type="checkbox" @change="customizeFulfillmentField(mode, 'shipping_free')" />
            客户包邮（免基础运费及附加运费）
          </label>
          <p class="hint">服务费按单收取，包邮不减免服务费。下单时仅预估运费，实际运费另行出账。</p>
          <p v-if="mode.mode === 'on_demand'" class="hint">无库存代发沿用“商品 → 商品价格表”中该类别已指定的一件代发价格表，无需配置仓库。</p>
        </template>
      </fieldset>
      <div class="actions"><button type="button" @click="save" :disabled="saving">{{ saving ? '保存中…' : '保存履约设置' }}</button><button type="button" class="secondary" @click="load" :disabled="saving">重新载入</button></div>
    </template>
    <VirtualWarehouseDrawer v-if="warehouseDrawerOpen" :customer-id="props.customerId" @close="warehouseDrawerOpen = false" @changed="handleWarehouseChanged" />
  </component>
</template>
<script setup>
import { ref, watch, onMounted } from 'vue'
import VirtualWarehouseDrawer from './VirtualWarehouseDrawer.vue'
import { apiGet, apiSend } from '../api/client'
import { fulfillmentSettingsForm, fulfillmentSettingsPayload, customerFinishedWarehouses, fulfillmentDefaultFields, customizeFulfillmentField, restoreFulfillmentDefaults } from '../lib/fulfillment-settings'
const props = defineProps({ customerId: { type: Number, required: true }, embedded: { type: Boolean, default: false } })
const emit = defineEmits(['warehouses-changed', 'settings-changed'])
const form = ref(fulfillmentSettingsForm()), warehouses = ref([]), templates = ref([]), error = ref(''), message = ref(''), loading = ref(false), saving = ref(false), loaded = ref(false), warehouseDrawerOpen = ref(false)
let sequence = 0
onMounted(() => { if (props.embedded) load() })
watch(() => props.customerId, () => { sequence++; loaded.value = false; warehouseDrawerOpen.value = false; error.value = ''; message.value = ''; form.value = fulfillmentSettingsForm(); warehouses.value = [] })
function onToggle(event) { if (event.target.open && !loaded.value) load() }
async function load() {
  const request = ++sequence, customerID = props.customerId
  loading.value = true; error.value = ''; message.value = ''
  try {
    const results = await Promise.all([apiGet(`/api/customer-fulfillment/${customerID}/settings`), apiGet(`/api/stock/warehouses?customer_id=${customerID}`)])
    if (request !== sequence || customerID !== props.customerId) return
    form.value = fulfillmentSettingsForm(results[0]); if (!form.value.revision && form.value.defaults_revision) for(const mode of form.value.modes) restoreFulfillmentDefaults(mode, form.value.defaults); warehouses.value = customerFinishedWarehouses(results[1].rows, customerID); templates.value = results[0].shipping_templates || []; loaded.value = true
    emit('settings-changed', { customerId: customerID, modes: results[0].modes || [] })
  } catch (err) { if (request === sequence) error.value = err.message || '履约设置加载失败' }
  finally { if (request === sequence) loading.value = false }
}
async function handleWarehouseChanged(change) {
  const customerID = props.customerId, request = sequence
  try {
    const data = await apiGet(`/api/stock/warehouses?customer_id=${customerID}`)
    if (request !== sequence || customerID !== props.customerId) return
    warehouses.value = customerFinishedWarehouses(data.rows, customerID)
    const stock = form.value.modes.find(row => row.mode === 'stock')
    if (stock && change.action === 'create' && warehouses.value.some(row => row.code === change.warehouse?.code)) stock.warehouse_code = change.warehouse.code
    if (stock?.warehouse_code && !warehouses.value.some(row => row.code === stock.warehouse_code)) { stock.warehouse_code = ''; message.value = '原选仓库已不可用，请重新选择客户成品仓' }
    emit('warehouses-changed', { customerId: customerID, warehouses: data.rows || [] })
  } catch (err) { error.value = err.message || '仓库已保存，但候选刷新失败，请重新打开仓库核对' }
}
async function save() {
  if (saving.value) return
  const customerID = props.customerId, request = sequence
  saving.value = true; error.value = ''; message.value = ''
  try {
    const data = await apiSend(`/api/customer-fulfillment/${customerID}/settings`, { method: 'PUT', body: fulfillmentSettingsPayload(form.value) })
    if (request !== sequence || customerID !== props.customerId) return
    form.value = fulfillmentSettingsForm(data); message.value = '此客户全部履约设置已保存'
    emit('settings-changed', { customerId: customerID, modes: data.modes || [], saved: true })
  } catch (err) { if (request === sequence && customerID === props.customerId) error.value = err.message || '履约设置保存失败' }
  finally { saving.value = false }
}
</script>
<style scoped>
.fulfillment-settings{margin-top:16px;padding-top:12px;border-top:1px solid #dce5df;min-width:0}summary{cursor:pointer;font-weight:700;color:#245c41}p{font-size:12px;line-height:1.65;color:#627269}fieldset{margin:12px 0;padding:12px;border:1px solid #dce5df;border-radius:8px;min-width:0}label{display:grid;gap:6px;font-size:12px;color:#42584b;margin-bottom:10px}.toggle{display:flex;align-items:center;gap:8px;margin:0}.toggle input{width:16px;height:16px;flex:none}.shipping-free{margin-bottom:14px;line-height:1.5}input,select{width:100%;box-sizing:border-box;padding:8px;border:1px solid #cbd8cf;border-radius:6px;min-width:0}.fees-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,155px),1fr));column-gap:10px}.warehouse-picker{display:flex;gap:8px;align-items:end;margin-bottom:10px}.warehouse-picker label{flex:1;min-width:0;margin:0}.warehouse-picker button{flex:none}.actions{display:flex;gap:8px;flex-wrap:wrap}button{border:1px solid #28624a;border-radius:6px;padding:8px 12px;background:#28624a;color:white;cursor:pointer}button:disabled{opacity:.5}.secondary{background:white;color:#28624a}.error,.ok{padding:8px;font-size:12px;border-radius:6px;margin:8px 0}.error{background:#fff1ed;color:#ab2b20}.ok{background:#eef8ef;color:#28624a}@media(max-width:600px){.fees-grid{grid-template-columns:1fr}.warehouse-picker{align-items:stretch;flex-direction:column}}
.configuration-source{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:12px;background:#e8f6ed;padding:10px 12px;border-radius:7px;margin:6px 0 14px;font-size:12px;color:#278456}.source-link{background:none;border:0;color:#278456;padding:0;font-size:12px}.fulfillment-settings[open]{margin-top:0}
</style>
