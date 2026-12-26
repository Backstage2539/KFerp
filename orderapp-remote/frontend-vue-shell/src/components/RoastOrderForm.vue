<script setup>
import { computed, reactive, ref, onBeforeUnmount, watch } from 'vue'
import { apiSend, appURL } from '../api/client'
import { RoastOrder, roastWeight } from '../lib/roast-order'
import { processingMaterialQuantities } from '../lib/customer-processing-workflow'
import ProcessingQuote from './ProcessingQuote.vue'

const props = defineProps({ base:String, products:Array, showFees:Boolean, previous:Object, inlineTitle:Boolean, canConfigureWorkstations:Boolean })
const emit = defineEmits(['created','busy'])
const saving = ref(false)
const date = ref(props.previous?.expected_completion_date || '')
const note = ref(props.previous?.note || '')
const body = payload => ({
  ...payload, expected_completion_date:date.value, note:note.value,
  ...(props.previous ? {replaces_request_id:props.previous.id} : {}),
})
const order = reactive(new RoastOrder(payload =>
  apiSend(props.base + '/processing-requests/preview', {body:body(payload)})))
const missingSpecifications = computed(() => (order.catalog?.options || [])
  .filter(o => !o.minimum_qty)
  .map(o => [o.product_name, o.spec_name].filter(Boolean).join(' ')))
let active = true
if (props.previous || props.products.length === 1) order.start(props.products[0],props.previous?.roast_batch)
watch([date,note], () => order.changed(true), {flush:'sync'})
onBeforeUnmount(()=>{active=false;order.dispose()})

async function submit() {
  if (!order.ready || saving.value) return
  saving.value = true
  emit('busy',true)
  try {
    const result = await apiSend(props.base + '/processing-requests', {body:body(order.payload())})
    if (active) emit('created',result.request || result)
  } catch (error) {
    if (active) order.failed(error.message || '提交失败，请重新试算。')
  } finally {
    saving.value = false
    emit('busy',false)
  }
}
</script>

<template>
  <fieldset class="roast" :disabled="saving">
    <legend v-if="!inlineTitle">咖啡烘焙</legend>
    <p v-if="previous">按当前配方及费率重新试算，确认后将用新工单替换 {{ previous.request_no }}。</p>
    <div class="choices">
      <div class="group" role="group" aria-label="包装规格">
        <span>包装规格</span>
        <button v-for="p in products" :key="p.id" type="button" :aria-pressed="p.id===order.product?.id"
          @click="order.switchProduct(p)">{{ p.spec_name || p.name }}</button>
      </div>
    </div>
    <div v-if="order.capacities.length" class="batch-choice">
      <div class="group" role="group" aria-label="烘焙数量">
        <span>烘焙数量（可多选）</span>
        <button v-for="g in order.capacities" :key="g" type="button" :aria-pressed="order.presets.includes(g)" @click="order.chooseBatch(g)">{{ roastWeight(g) }}</button>
        <label class="custom-kg">自定义
          <input type="text" inputmode="decimal" aria-label="自定义烘焙数量（kg）" :aria-invalid="!!order.customError"
            :placeholder="'大于 '+order.capacities[0]/1000" :value="order.customKg" @input="order.setCustomKg($event.target.value,true)" /> kg
        </label>
        <strong v-if="order.input" class="total">合计 {{ roastWeight(order.input) }}</strong>
      </div>
      <p v-if="order.customError" class="alert" role="alert">{{ order.customError }}</p>
      <p v-else-if="!order.input">可单独填写自定义数量，也可与所选档位相加。按预计熟豆量自动装满。</p>
    </div>
    <section v-if="order.plan" class="balance" aria-label="预计熟豆分配" aria-live="polite">
      <div class="stats">
        <div>预计产出<strong>{{ order.plan.output_g }} g</strong></div>
        <div>已分配<strong>{{ order.plan.output_g - order.plan.remaining_g }} g</strong></div>
        <div>熟豆余料<strong>{{ order.plan.remaining_g }} g</strong></div>
      </div>
      <div class="meter" aria-hidden="true"><i v-for="row in order.rows" :key="row.id" :style="{width:row.share,background:row.color}"></i></div>
    </section>
    <section v-for="row in order.rows" :key="row.id" class="line">
      <div class="row">
        <div class="group">
          <i class="dot" :style="{background:row.color}"></i>
          <select v-if="row.variants.length" :value="row.id" aria-label="挂耳单袋规格" @change="order.replace(row.index,Number($event.target.value))">
            <option :value="row.id">{{ row.label }}</option>
            <option v-for="other in row.variants" :key="other.id" :value="other.id">{{ other.label }}</option>
          </select>
          <strong v-else>{{ row.label }}</strong>
        </div>
        <div class="group">
          <button type="button" :aria-pressed="row.fill" @click="order.setQuantity(row.index,null)">装满</button>
          <div class="counter">
            <button type="button" :aria-label="row.label+' 减少一袋'" :disabled="!Number(row.amount)" @click="order.adjust(row.index,-1)">−</button>
            <input type="number" inputmode="numeric" step="1" :min="row.index ? 1 : 0" :aria-label="row.label+' 袋数'"
              :aria-invalid="!!row.error" :value="row.amount" @input="order.setQuantity(row.index,$event.target.value,true)" />
            <button type="button" :aria-label="row.label+' 增加一袋'" :disabled="row.amount==='' || row.amount>=row.maximum" @click="order.adjust(row.index,1)">＋</button>
          </div>
          袋
          <button v-if="row.index" class="link" type="button" @click="order.remove(row.index)">移除</button>
        </div>
      </div>
      <p v-if="row.error" class="alert" role="alert">{{ row.error }}</p>
      <p v-else-if="order.plan">最低 {{ row.minimum }} 袋　·　最多 {{ row.maximum }} 袋　·　用豆 {{ row.used }} g</p>
      <div v-if="row.boxes.length && order.plan" class="boxing">
        <div class="group">
          <span>装盒规格</span>
          <button type="button" :aria-pressed="!row.box" @click="order.pack(row.index,0)">不装盒</button>
          <button v-for="box in row.boxes" :key="box.id" type="button" :aria-pressed="box.selected" :disabled="!box.fits"
            @click="order.pack(row.index,box.id)">{{ box.label }}<small v-if="box.hint">{{ box.hint }}</small></button>
        </div>
        <strong v-if="row.packing">{{ row.packing }}</strong>
      </div>
    </section>
    <section v-if="order.offers.length">
      <h4>还可生产</h4>
      <div class="group">
        <button v-for="offer in order.offers" :key="offer.id" type="button" @click="order.add(offer.id)">
          ＋ {{ offer.label }}<small>最多 {{ offer.maximum }} 袋 · 最低 {{ offer.minimum }} 袋</small>
        </button>
      </div>
    </section>
    <p v-for="notice in order.notices" :key="notice">{{ notice }}</p>
    <div v-if="order.pending" role="status">正在试算…</div>
    <div v-if="order.problem" class="alert" role="alert">{{ order.problem }}
      <button v-if="order.error || !order.capacities.length" type="button" @click="order.refresh()">重新试算</button>
    </div>
    <aside v-if="canConfigureWorkstations && order.catalog && !order.pending && (!order.capacities.length || missingSpecifications.length)">
      <p v-if="!order.capacities.length">请核对已启用的烘焙工位和整批投料档。</p>
      <p v-if="missingSpecifications.length">请核对以下规格的工位及最低生产量：{{ missingSpecifications.join('、') }}</p>
      <a :href="appURL('/vue-shell?view=manufacturingWorkstations')" target="_blank" rel="noopener">打开工位/设备</a>
    </aside>
    <template v-if="order.input">
      <details v-if="order.preview?.materials?.length" :open="!order.preview.can_submit">
        <summary>原料及包材明细</summary>
        <p v-for="(row,i) in order.preview.materials" :key="i">
          {{ row.material_name || row.name }}<template v-if="row.owner_type"> · {{ row.owner_type==='factory' ? '工厂提供' : '客户提供' }}</template> · 需 {{ processingMaterialQuantities(row).required }}
          <span v-if="row.shortage_g || row.shortage_units" class="alert">缺 {{ processingMaterialQuantities(row).shortage }}</span>
        </p>
      </details>
      <ProcessingQuote v-if="showFees && order.preview?.pricing_quote" :quote="order.preview.pricing_quote" />
      <details><summary>期望日期和备注</summary>
        <div class="group"><label>期望日期<input v-model="date" type="date" /></label><label>备注<input v-model.trim="note" /></label></div>
      </details>
      <div class="row submit">
        <div><small>工单预览</small><strong>{{ order.summary || '—' }}</strong></div>
        <button type="button" class="primary" :disabled="!order.ready || saving" @click="submit">{{ saving ? '提交中…' : previous ? '确认调整' : '确认提交' }}</button>
      </div>
    </template>
  </fieldset>
</template>

<style scoped>
.roast{display:grid;gap:14px;margin:0;padding:0;min-width:0;border:0;font-size:14px;line-height:1.5;color:#172638;font-variant-numeric:tabular-nums}
.roast legend{margin-bottom:14px;background:#eaf6ef;color:#13724b;padding:4px 9px;border-radius:6px}
.roast p,.roast h4{margin:0}
.roast h4{margin-bottom:8px}
.roast small,.roast p,.group>span,.stats{color:#596d83;font-size:13px}
.roast small,.stats strong{display:block}
.row,.choices,.group,.counter,.boxing{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.row,.choices,.boxing{justify-content:space-between}
.roast button,.roast input,.roast select{border:1px solid #d1dfd9;border-radius:8px;padding:7px 11px;background:white;min-height:36px;max-width:100%;font:inherit;color:inherit}
.roast button{cursor:pointer}
.roast button:hover:not(:disabled){border-color:#13724b}
.roast button:disabled{cursor:default;opacity:.55}
.roast button[aria-pressed=true]{background:#eaf6ef;color:#13724b;border-color:#13724b;font-weight:600}
.roast .link{color:#13724b;border:none;padding:4px}
.batch-choice{display:grid;gap:6px}
.custom-kg{display:inline-flex;align-items:center;gap:6px;font-size:13px;color:#44596d}
.custom-kg input{width:92px;text-align:center}
.custom-kg input[aria-invalid=true]{border-color:#bf5339}
.batch-choice .total{margin-left:auto;color:#13724b}
.balance,.boxing{padding:14px;border-radius:10px;background:#f3f7f9}
.stats{display:grid;grid-template-columns:repeat(3,1fr);gap:6px}
.stats strong{font-size:18px;color:#172638}
.stats>div:last-child strong{color:#13724b}
.meter{display:flex;overflow:hidden;height:7px;border-radius:8px;background:#dce5ec;margin-top:10px}
.dot{height:9px;width:9px;border-radius:50%}
.line,.submit{display:grid;gap:9px;padding-top:14px;border-top:1px solid #e1e9ef}
.counter{flex-wrap:nowrap;gap:0;border:1px solid #d1dfd9;border-radius:8px;overflow:hidden}
.counter button,.counter input{border:0;border-radius:0}
.counter input{width:62px;box-sizing:border-box;border-inline:1px solid #d1dfd9;text-align:center;appearance:textfield;padding:6px 3px}
.counter input::-webkit-inner-spin-button{appearance:none}
.roast .alert{color:#ab3824}
.roast summary{cursor:pointer;color:#536476}
.roast .submit{display:flex}
.submit div{flex:1;min-width:160px}
.roast .primary{background:#19794f;color:#fff;border-color:#19794f;padding:10px 20px}
@media(max-width:420px){
  .line .group,.row,.choices{gap:5px}
  .roast button{padding:7px 9px}
  .roast .link{padding:3px}
  .counter input{width:52px}
  .stats strong{font-size:16px}
}
</style>
