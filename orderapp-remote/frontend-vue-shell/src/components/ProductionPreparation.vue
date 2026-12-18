<template>
  <div class="preparation" aria-label="备料情况">
    <p v-if="showNote" class="preparation-note">先用 WIP 现场库存，其余生成领料建议。供给落实后可提交，领料齐套后才能开工。</p>
    <div v-if="!sources.length" class="empty">暂无备料项</div>
    <div v-if="planningDraft" class="plan-material-list">
      <article v-for="source in sources" :id="`component-source-${source.id}`" :key="source.id" class="plan-material-row">
        <button class="material-name" type="button" @click="$emit('material-stock', source)">{{ grinding ? '投料 · ' + roastedBeanName(source.component_name) : source.component_name }}</button>
        <div><span>需求</span><strong>{{ amount(source, 'demand') }}</strong></div>
        <div><span>WIP库存</span><strong>{{ amount(source, 'wip_covered') }}</strong><b v-if="stockMissing(source)" class="missing">{{ grinding && !source.shortage_g && source.transfer_g ? '待调入' : '缺料' }} {{ stockMissingAmount(source) }}</b><b v-if="upstreamWaiting(source)" class="waiting">{{ upstreamLabel(source) }} {{ upstreamAmount(source) }}<template v-for="order in upstreamOrders(source)" :key="order.supplier_work_order_id"> · {{ order.supplier_work_order_no }}</template></b><b v-if="!stockMissing(source) && !upstreamWaiting(source)">充足</b></div>
        <div v-if="grinding && stockMissing(source) && source.allocations?.some(a => a.warehouse !== 'wip')"><span>从现货仓调入</span><strong v-for="a in source.allocations.filter(a => a.warehouse !== 'wip')" :key="a.warehouse">{{ a.warehouse_name || a.warehouse }} · {{ quantity(a.qty_g,a.qty_units,source) }}</strong></div>
        <p v-if="source.missing_manufacturing_bom && (source.shortage_g || source.shortage_units)" class="missing">{{ source.component_name }}缺少已发布的生产配方</p>
        <button v-if="transferAvailable(source) && ((!grinding && !upstreamWaiting(source)) || stockMissing(source))" type="button" :disabled="saving" @click="$emit('material-transfer', source)">生成调拨单</button>
        <p v-for="doc in documentsFor(source)" :key="`${doc.id}-${doc.source_id}`" class="plan-transfer-document">
          <span>{{ doc.entry_no || `#${doc.id}` }} · {{ documentStatus(doc.status) }} · {{ quantity(doc.qty_g, doc.qty_units, source) }}</span>
          <button v-if="doc.id > 0" type="button" class="document-link" :disabled="saving" :aria-label="`在库存作业中打开 ${doc.entry_no || '#' + doc.id}`" @click="$emit('open-transfer', doc.id)">去库存作业</button>
        </p>
      </article>
    </div>
    <template v-else>
    <details v-for="source in sources" :id="`component-source-${source.id}`" :key="source.id" class="preparation-row" :class="{shortage: source.preparation_status === 'shortage'}">
      <summary>
        <div class="material"><strong>{{ source.component_name }}</strong><small>{{ itemName(source) }}<span v-if="source.allocation_mode === 'manual'"> · 已手工调整</span></small></div>
        <dl><div><dt>需求</dt><dd>{{ amount(source, 'demand') }}</dd></div><div><dt>WIP 已有</dt><dd>{{ amount(source, 'wip_covered') }}</dd></div><div><dt>待领</dt><dd>{{ amount(source, 'transfer') }}</dd></div><div><dt>真实缺口</dt><dd :class="{missing: source.shortage_g || source.shortage_units}">{{ amount(source, 'shortage') }}</dd></div></dl>
        <span class="state">{{ stateLabel(source) }}</span>
        <span class="expand-label">查看明细</span>
      </summary>
      <div class="preparation-detail">
        <p v-if="source.upstream_g || source.upstream_units" class="upstream">{{ upstreamFinished(source) ? '前道已完工，原计划供应' : '待生产入库' }} {{ amount(source, 'upstream') }}<span v-for="workOrder in upstreamOrders(source)" :key="workOrder.supplier_work_order_id"> · {{ workOrder.supplier_work_order_no }}</span></p>
        <p v-if="source.adjustment_message" role="status" class="warning">{{ source.adjustment_message }}</p>
        <ul class="allocations">
          <li v-for="(allocation, index) in source.allocations || []" :key="`${allocation.warehouse}-${allocation.owner_customer_id}-${index}`">
            <div><strong>{{ allocation.warehouse_name || allocation.warehouse }}</strong><small>{{ allocation.owner_name || '工厂' }} · {{ allocation.warehouse === 'wip' ? '现场已有' : '领入 WIP' }}</small></div>
            <strong>{{ quantity(allocation.qty_g, allocation.qty_units, source) }}</strong>
            <div v-if="allocation.batches?.length" class="batches"><span v-for="batch in allocation.batches" :key="batch.batch_id">{{ batch.batch_code }} · {{ quantity(batch.qty_g, batch.qty_units, source) }}</span></div>
          </li>
        </ul>
        <p v-if="!(source.allocations || []).length" class="empty">暂无可领现货{{ source.upstream_g || source.upstream_units ? (upstreamFinished(source) ? '，请核对实际供应' : '，等待生产入库') : '，请补齐供给后刷新' }}</p>
        <div v-if="editable" class="adjust-actions">
          <button v-if="editing !== source.id" type="button" :disabled="saving" @click="beginAdjustment(source)">调整来源与数量</button>
          <button v-if="source.allocation_mode === 'manual' && editing !== source.id" type="button" :disabled="saving" @click="$emit('adjust', source, null)">恢复自动建议</button>
        </div>
        <form v-if="editable && editing === source.id" class="adjustment" @submit.prevent="applyAdjustment(source)">
          <p>填写需要固定的数量，其余需求由系统自动补齐。这里保存建议，不会转仓。</p>
          <label v-for="row in edits" :key="`${row.warehouse}-${row.owner_customer_id}`">
            <span>{{ row.warehouse_name || row.warehouse }} · {{ row.owner_name || '工厂' }}<small>可用 {{ quantity(row.available_g, row.available_units, source) }}</small></span>
            <input v-model.number="row.quantity" type="number" min="0" :disabled="saving" :step="isWeight(source) ? '0.001' : '1'" :aria-label="`${row.warehouse_name || row.warehouse} 分配数量`" />
            <span>{{ displayUnit(source) }}</span>
          </label>
          <p v-if="editError" role="alert" class="missing">{{ editError }}</p>
          <div class="adjust-actions"><button type="submit" :disabled="saving">保存调整</button><button type="button" :disabled="saving" @click="editing = null">取消</button></div>
        </form>
      </div>
    </details>
    </template>
    <div v-if="!editable && issueOrders.length" class="issue-orders"><strong>待补入 WIP</strong><button v-for="order in issueOrders" :key="order.id" type="button" @click="$emit('issue', order)">去库存作业补料 · {{ order.work_order_no }}</button></div>
  </div>
</template>
<script setup>
import { computed, ref } from 'vue'
const props = defineProps({grinding:Boolean,dependencies:{type:Array,default:()=>[]},sources:{type:Array,default:()=>[]},documents:{type:Array,default:()=>[]},items:{type:Array,default:()=>[]},supplyAllocations:{type:Array,default:()=>[]},workOrders:{type:Array,default:()=>[]},editable:{type:Boolean,default:false},saving:{type:Boolean,default:false},showNote:{type:Boolean,default:true},planningDraft:{type:Boolean,default:false}})
const emit=defineEmits(['adjust','issue','material-stock','material-transfer','open-transfer'])
const editing=ref(null), edits=ref([]), editError=ref('')
function roastedBeanName(name = '') {
  const base = name.replace(/-半成品$/, '')
  return base.endsWith('熟豆') ? base : base + '熟豆'
}
const isProduct=(s)=>['product','finished_product'].includes(String(s.component_type||''))
const isWeight=(s)=>(!props.planningDraft||!(isProduct(s)&&(Number(s.demand_units||0)>0||Number(s.required_units||0)>0)))&&Number(s.demand_g||s.required_g||0)>0
const displayUnit=(s)=>isWeight(s)?(['kg','g'].includes(s.unit)?s.unit:'g'):(props.planningDraft&&isProduct(s)?'件':(s.unit||'件'))
const quantity=(g,n,s)=>`${Number((isWeight(s)?Number(g||0)/(displayUnit(s)==='kg'?1000:1):Number(n||0)).toFixed(6))} ${displayUnit(s)}`
const amount=(s,key)=>quantity(s[`${key}_g`] ?? (key==='demand'?s.required_g:0),s[`${key}_units`] ?? (key==='demand'?s.required_units:0),s)
const documentsFor=(source)=>props.documents.filter(doc=>Number(doc.source_id)===Number(source.id))
const documentStatus=(status)=>({draft:'待仓库确认',submitted:'已确认',cancelled:'已取消'})[status]||status||'待核对'
const stockRequired=(s,key)=>Math.max(0,Number(s[`required_${key}`]??Math.max(0,Number(s[`demand_${key}`]||0)-Number(s[`upstream_${key}`]||0)))-Number(s[`wip_covered_${key}`]||0))
const stockMissing=(s)=>stockRequired(s,isWeight(s)?'g':'units')>0
const stockMissingAmount=(s)=>quantity(stockRequired(s,'g'),stockRequired(s,'units'),s)
const upstreamWaiting=(s)=>Number(s[isWeight(s)?'upstream_g':'upstream_units']||0)>0
function supplierOperation(source) {
  const type = isProduct(source) ? 'product' : source.component_type
  const names = new Set()
  for (const {item} of props.dependencies) {
    if (item.output_type !== type || Number(type === 'product' ? item.output_product_id : item.output_material_id) !== Number(source.component_id)) continue
    if (type === 'product' && Number(source.component_bom_spec_id || 0) !== Number(item.bom_spec_id || 0)) continue
    let route = item.process_snapshot_json
    if (typeof route === 'string') {
      try { route = JSON.parse(route) } catch { continue }
    }
    const op = route?.operations?.at(-1)
    if (op?.operation || op?.name) names.add(op.operation || op.name)
  }
  return [...names].join('、')
}
function upstreamLabel(source) {
  const name = supplierOperation(source)
  if (name) return '等待前道' + name
  return props.grinding ? '等待前道烘焙' : '等待前道生产'
}
function upstreamAmount(source) {
  if (supplierOperation(source) && displayUnit(source) === 'kg') return (source.upstream_g / 1000).toFixed(3) + ' kg'
  return amount(source, 'upstream')
}
function transferAvailable(source) {
  const key = isWeight(source) ? 'g' : 'units'
  if (documentsFor(source).some(doc => doc.status === 'draft') || !Array.isArray(source.options)) return true
  const hasExternalStock = source.options.some(o => o.warehouse !== 'wip' && Number(o[`available_${key}`] || 0) > 0)
  return hasExternalStock || (stockRequired(source,key) > 0 && !upstreamWaiting(source) && !source.missing_manufacturing_bom)
}
const itemName=(s)=>{const i=props.items.find(i=>Number(i.id)===Number(s.production_plan_item_id));return i?.output_name||i?.product_name||''}
function upstreamFinished(source) {
  const product = isProduct(source)
  const dependencies = props.workOrders.filter(order => Number(order.production_plan_item_id) === Number(source.production_plan_item_id))
    .flatMap(order => order.upstream_dependencies || [])
    .filter(dep => dep.output_type === (product ? 'product' : 'material') &&
      Number(product ? dep.output_product_id : dep.output_material_id) === Number(source.component_id) &&
      (!product || ['component_bom_spec_id','component_bom_variant_id','component_spec_g'].every(k => Number(dep[k] || 0) === Number(source[k] || 0))))
  return dependencies.length > 0 && dependencies.every(dep => dep.status === 'completed')
}
const stateLabel=(s)=>s.preparation_status==='awaiting_production' && upstreamFinished(s)?'前道已完工':s.preparation_status==='shortage'?'缺料':s.preparation_status==='awaiting_production'?'待生产入库':s.preparation_status==='awaiting_transfer'?'供给已落实':'现场已齐套'
const upstreamOrders=(s)=>props.supplyAllocations.filter(a=>Number(a.production_plan_item_id)===Number(s.production_plan_item_id)&&Number(a.material_id)===Number(s.component_id))
const issueOrders=computed(()=>props.workOrders.filter(w=>['released','running','partially_completed'].includes(w.status)&&props.sources.some(s=>Number(s.production_plan_item_id)===Number(w.production_plan_item_id)&&(s.transfer_g>0||s.transfer_units>0))))
function beginAdjustment(source){editing.value=source.id;editError.value='';edits.value=(source.options||[]).map(o=>{const a=(source.manual_allocations||[]).find(a=>a.warehouse===o.warehouse&&a.owner_customer_id===o.owner_customer_id);return {...o,quantity:a?Number(isWeight(source)?a.qty_g/(displayUnit(source)==='kg'?1000:1):a.qty_units):0}})}
function applyAdjustment(source){
 const allocations=edits.value.filter(r=>Number(r.quantity)>0).map(r=>({warehouse:r.warehouse,owner_customer_id:r.owner_customer_id,qty_g:isWeight(source)?Math.round(Number(r.quantity)*(displayUnit(source)==='kg'?1000:1)):0,qty_units:isWeight(source)?0:Number(r.quantity)}))
 if(edits.value.some(r=>!Number.isFinite(Number(r.quantity))||Number(r.quantity)<0)||allocations.some(a=>!Number.isInteger(a.qty_units))){editError.value='请填写有效数量，计件物料须为整数';return}
 if(allocations.reduce((v,a)=>v+a.qty_g,0)>Number(source.required_g||0)||allocations.reduce((v,a)=>v+a.qty_units,0)>Number(source.required_units||0)){editError.value='固定数量不能超过本项待落实需求';return}
 emit('adjust',source,allocations);editing.value=null
}
</script>
<style scoped>
.plan-material-row b.waiting{color:#8a631c}
.preparation .document-link{background:none;border:0;padding:4px 0;color:#2563a5;text-decoration:underline;text-underline-offset:2px;font:inherit}
.plan-transfer-document{display:flex;align-items:center;flex-wrap:wrap;gap:0 12px;grid-column:1/-1;margin:0;color:#657771;font-size:12px;overflow-wrap:anywhere}
.plan-material-row{display:grid;grid-template-columns:minmax(150px,1.4fr) minmax(70px,.7fr) minmax(110px,1fr) auto;gap:12px;align-items:center;border-top:1px solid #e5ece8;padding:12px 0}.plan-material-row>div{display:grid;gap:4px}.plan-material-row span{color:#657771;font-size:12px}.plan-material-row b{color:#16834f;font-size:12px}.plan-material-row b.missing{color:#b22920}.preparation .material-name{border:0;background:none;padding:0;text-align:left;color:#2563a5;font-weight:700;overflow-wrap:anywhere}.preparation{font-size:14px;color:#18352e;min-width:0}.preparation-note{color:#657771;font-size:13px;margin:0 0 16px;line-height:1.6}.preparation-row{border:1px solid #dfe7e3;border-radius:10px;margin:9px 0;background:#fff;scroll-margin-top:220px}.preparation-row.shortage{border-color:#eab88c}.preparation-row summary{cursor:pointer;display:grid;grid-template-columns:minmax(120px,1fr) minmax(240px,2fr) auto;gap:14px;padding:15px;align-items:center;list-style:none}.preparation-row summary::-webkit-details-marker{display:none}.material{display:grid;gap:5px;overflow-wrap:anywhere}.material small,dt,.expand-label{font-size:12px;color:#657771}.preparation-row dl{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px;margin:0}.preparation-row dd{margin:5px 0 0;font-weight:700;white-space:nowrap}.state{font-size:12px;color:#196145;background:#eaf5ef;border-radius:20px;padding:5px 9px;white-space:nowrap}.shortage .state{background:#fff1e2;color:#9e501a}.expand-label{grid-column:1/-1;text-align:right;line-height:1}.preparation-row[open] .expand-label{display:none}.preparation-detail{padding:0 15px 16px;border-top:1px solid #eef1ef}.allocations{list-style:none;margin:0;padding:0}.allocations li{display:grid;grid-template-columns:1fr auto;gap:8px;padding:12px 0;border-bottom:1px solid #eef1ef}.allocations small{display:block;color:#657771;margin-top:4px}.batches{grid-column:1/-1;display:flex;gap:6px;flex-wrap:wrap;color:#657771;font-size:12px}.batches span{padding:4px 8px;border-radius:4px;background:#f5f8f6}.missing,.warning{color:#a34a1a}.upstream{padding:10px;background:#f4f7f5}.adjust-actions,.issue-orders{display:flex;gap:10px;flex-wrap:wrap;margin-top:12px}.preparation button{padding:8px 12px;background:#fff;border:1px solid #c5d8ce;border-radius:6px;color:#1e6a50;cursor:pointer}.preparation button:disabled{opacity:.5;cursor:wait}.adjustment{background:#f5f8f6;margin-top:12px;padding:12px;border-radius:8px}.adjustment p{font-size:12px;color:#657771}.adjustment label{display:grid;grid-template-columns:1fr 90px 28px;align-items:center;gap:8px;margin:10px 0}.adjustment label small{display:block;color:#657771}.adjustment input{width:100%;min-width:0;box-sizing:border-box;padding:8px;border:1px solid #c5d8ce;border-radius:5px}.empty{color:#657771;padding:12px}.issue-orders{align-items:center}.preparation button:focus-visible,.preparation summary:focus-visible{outline:2px solid #1e6a50;outline-offset:3px}
@media(max-width:850px){.plan-material-row{grid-template-columns:minmax(120px,1fr) 1fr}.plan-material-row .material-name{grid-column:1/-1}.preparation-row summary{grid-template-columns:1fr auto}.preparation-row dl{grid-column:1/-1;grid-row:2;grid-template-columns:repeat(2,minmax(0,1fr))}.state{grid-column:2;grid-row:1}.preparation-row dd{white-space:nowrap}.preparation-detail{padding:0 12px 12px}}
</style>
