<template>
  <div class="work-stages">
    <div v-if="filtered" class="filter-note">
      筛中金额 ¥{{ moneyFromCents(group.display_amount_cents) }} · 整单 ¥{{ moneyFromCents(group.processing_total_cents) }}。出账包含所选工单的全部工序。
    </div>
    <section v-for="work in works" :key="work.id" class="work-stage">
      <header>
        <strong class="finished-output" v-if="outputLabels.has(work.id)">{{ outputLabels.get(work.id) }}</strong>
        <strong v-else>{{ work.product_name }} <template v-if="work.product_quantity">{{ work.product_quantity }} {{ work.product_unit }}</template></strong>
        <span>{{ work.work_order_no }}</span>
        <span v-if="work.batch_no">批次 {{ work.batch_no }}</span>
        <span v-if="work.version_no">模板 V{{ work.version_no }}</span>
        <span v-if="work.updated" class="flag">费用已更新</span>
        <div v-if="canWrite" class="actions">
          <button type="button" @click="$emit('edit',work)">{{ work.template_version_id ? '修改费用' : '选模板改费' }}</button>
          <button type="button" v-if="works.length > 1" @click="$emit('preview',[work])">本工单出账</button>
        </div>
      </header>
      <div v-if="group.confirmation_status==='needs_review'" class="review">
        {{ work.template_version_id ? '请核对工单实绩及计费规则' : '无锁价记录，预览时请先选择费用模板' }}
      </div>
      <ol v-else>
        <li v-for="(stage, idx) in operations(work.items)" :key="stage.key" class="stage">
          <div class="operation"><b>{{ idx + 1 }}</b>{{ stage.title }}</div>
          <div class="entries">
            <div v-for="item in stage.items" :key="item.id" class="entry" :class="{ faded: item.outside_filter }">
              <span>{{ item.description }} <em v-if="item.processing.manual">手动改费</em></span>
              <span>{{ basisLabel(item.processing.basis) }} {{ item.processing.base_quantity }} {{ item.processing.billing_unit }}
                × {{ item.processing.basis === 'factory_material_actual_cost' ? '' : '¥' }}{{ item.processing.unit_price }}
                <template v-if="item.processing.manual"> · 原计 ¥{{ moneyFromCents(item.processing.calculated_cents) }}</template>
              </span>
              <strong>¥{{ moneyFromCents(item.display_amount_cents) }}</strong>
            </div>
          </div>
        </li>
      </ol>
      <footer v-if="works.length > 1 && group.confirmation_status !== 'needs_review'">本工单 ¥{{ moneyFromCents(work.total) }}</footer>
    </section>
    <section v-for="output in unchargedOutputs" :key="output.work_order_id" class="work-stage">
      <header class="output">
        <span class="operation">{{ output.operation_name || '成品' }}</span>
        <strong class="finished-output">{{ processingOutputLabel(output) }}</strong>
        <span>{{ output.work_order_no }}</span>
        <span v-if="output.batch_no">批次 {{ output.batch_no }}</span>
        <span class="no-charge">不单独收费</span>
      </header>
    </section>
  </div>
</template>
<script setup>
import { computed } from 'vue'
import { basisLabel } from '../lib/processing-fee-basis.js'
import { moneyFromCents } from '../lib/customer-billing.js'
import { processingOutputLabel, processingWorks } from '../lib/processing-fee-groups.js'
const props = defineProps({ group: { type:Object, required:true }, canWrite:Boolean })
defineEmits(['edit','preview'])
const works = computed(() => processingWorks(props.group))
const outputLabels = computed(() => new Map((props.group.processing_outputs || [])
  .filter(output => !output.uncharged).map(output => [Number(output.work_order_id), processingOutputLabel(output)])))
const unchargedOutputs = computed(() => (props.group.processing_outputs || []).filter(output => output.uncharged))
const filtered = computed(() => props.group.processing_items.some(item => item.outside_filter))
function operations(items) {
  const stages = new Map()
  for (const item of items) {
    const detail = item.processing
    const key = detail.operation_id || detail.operation_name || item.description
    if (!stages.has(key)) stages.set(key, { key, title: detail.operation_name || '加工费用', items: [] })
    stages.get(key).items.push(item)
  }
  return [...stages.values()]
}
</script>
<style scoped>
.work-stages { display:grid; gap:12px; padding:2px 0; color:#29443d; }
.work-stage { border-radius:9px; background:white; padding:14px 18px; border:1px solid #d9e7e1; }
header,.actions,.operation {display:flex; align-items:center; gap:8px 14px; flex-wrap:wrap}
header { color:#576a6d; border-bottom:1px solid #e2ebe6; padding-bottom:10px }
header strong {color:#173c30;font-size:14px}
.output {border-bottom:0;padding-bottom:0}
.output .operation {color:#116442}
.finished-output {word-break:keep-all;overflow-wrap:anywhere;text-wrap:balance}
.no-charge {margin-left:auto;color:#47685c;white-space:nowrap}
.flag,em {background:#fff3da;color:#854d00;font-style:normal;padding:1px 5px;border-radius:4px}
.actions {margin-left:auto;gap:8px}
button {background:#fff;color:#116442;border:1px solid #8ab9a9;border-radius:6px;font:inherit;cursor:pointer;padding:4px 11px}
button:hover {background:#e9f5ef}
.review,.filter-note {color:#865111;padding:6px}
ol {padding:0;margin:4px 0 0;list-style:none}
.stage {position:relative;display:grid;grid-template-columns:minmax(125px,22%) 1fr;align-items:baseline;gap:10px;padding:9px 0}
.stage:not(:last-child)::before {content:'';position:absolute;top:30px;bottom:-10px;left:10px;width:1px;background:#9abfb0}
.operation {gap:8px;font-weight:600;flex-wrap:nowrap}
.operation b {flex-shrink:0;background:#e2f1ea;color:#116542;border-radius:50%;width:21px;line-height:21px;text-align:center}
.entry {display:grid;grid-template-columns:1fr 1.5fr max-content;gap:6px 12px;align-items:baseline}
.entry + .entry {margin-top:8px}
.entry span:nth-child(2),.faded {color:#67797d}
.entry strong,footer {text-align:right;font-size:14px;color:#172e2a}
.faded strong {color:#67797d}
footer {border-top:1px solid #e2ebe6;padding-top:8px}
@container bill (max-width:740px){
 .work-stage{padding:10px}
 header{gap:5px 10px}
 header strong{width:100%}
 .actions{margin-left:0}
 .stage{grid-template-columns:1fr; gap:4px}
 .entry{grid-template-columns:1fr auto;margin-left:29px}
 .entry span:nth-child(2){grid-area:2/1/3/3}
}
</style>
