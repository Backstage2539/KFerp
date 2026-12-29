<script setup>
import { computed } from 'vue'
const emit = defineEmits(['batch'])
const props = defineProps({ busy:Boolean, requestId:Number, inbound:Number, plan: {type:Object, required:true}, snapshot:Boolean, canSubmit:Boolean })
const hasShortBatch = computed(() => props.plan.pending_qty > 0 && props.plan.batches?.some(batch =>
  batch.status === 'completed' && batch.actual_qty != null && batch.actual_qty < batch.qty))
const operations = computed(() => {
  const steps = (props.plan.nodes || []).filter(node => node.operation)
    .sort((a,b) => b.depth-a.depth)
    .map(({operation,produce,unit}) => ({operation,produce,unit}))
  if (props.plan.output_operation) {
    steps.push({operation:props.plan.output_operation,produce:props.plan.snapshot_qty ?? props.plan.target_qty,unit:props.plan.unit})
  }
  return steps
})
const units = {pic:'个',pc:'个',pcs:'个',bag:'袋',bags:'袋'}
function amount(qty,unit) {
  return qty == null ? '未记录' : String(qty) + ' ' + (units[String(unit).toLowerCase()] || unit || '件')
}
function stage(status) {
  return ({
    awaiting_materials:'待补料',planned:'已排产',pending:'待排产',submitted:'已提交',awaiting_schedule:'待排产',
    ready:'待开工',released:'待开工',running:'生产中',in_progress:'生产中',paused:'已暂停',
    partially_completed:'部分入库',completed:'已完工',cancelled:'已取消',stopped:'已终止',
  })[status] || '待核对'
}
</script>

<template>
  <section class="plan">
    <section v-if="snapshot" class="progress">
      <h4>生产进度</h4>
      <div class="stats">
        <strong>目标 {{ amount(plan.target_qty,plan.unit) }}</strong>
        <strong>待安排 {{ amount(plan.pending_qty,plan.unit) }}</strong>
        <strong v-if="inbound != null">累计入库 {{ amount(inbound,plan.unit) }}</strong>
        <strong v-if="plan.closed_qty">已结束 {{ amount(plan.closed_qty,plan.unit) }}</strong>
        <span v-if="hasShortBatch" class="short-inbound">有批次实际入库少于计划，全单合计待安排 {{ amount(plan.pending_qty,plan.unit) }}。</span>
        <span v-else-if="plan.pending_qty">上次核料可做 {{ amount(plan.ready_qty,plan.unit) }}</span>
      </div>
      <div v-for="(batch,i) in plan.batches || []" :key="batch.request_no || i" class="batch">
        <span>第 {{ i+1 }} 批 ·
          <button v-if="batch.id && batch.id !== requestId && batch.request_no" type="button" :disabled="busy" @click="emit('batch',batch.id)">{{ batch.request_no }}</button>
          <span v-else>{{ batch.request_no }}</span>
        </span>
        <span class="batch-counts">
          <strong>计划 {{ amount(batch.qty,plan.unit) }}</strong>
          <strong v-if="batch.status === 'completed' && batch.actual_qty != null">实际入库 {{ amount(batch.actual_qty,plan.unit) }}</strong>
        </span>
        <span class="stage">{{ stage(batch.status) }}</span>
      </div>
      <small v-if="!plan.batches?.length && plan.pending_qty">暂无已安排批次</small>
    </section>
    <header><h4>BOM 依赖与库存</h4><small>{{ snapshot ? '上次核料快照' : '试算不占用库存' }}<template v-if="snapshot && plan.snapshot_qty"> · {{ amount(plan.snapshot_qty,plan.unit) }}</template></small></header>
    <div v-if="plan.nodes?.length" class="scroll">
      <table>
        <thead><tr><th>工序 / 用料</th><th>需求量</th><th>可用库存</th><th>库存抵扣</th><th>本次处理</th></tr></thead>
        <tbody>
          <tr v-for="(node,i) in plan.nodes" :key="i">
            <td :style="{paddingLeft: (10+Math.min(4,node.depth||0)*14)+'px'}">
              <span v-if="node.depth" class="branch" aria-hidden="true">└</span>{{ node.name }}
              <small v-if="node.owner_type"> · {{ node.owner_type==='factory' ? '厂供' : '客供' }}</small>
            </td>
            <td>{{ amount(node.required,node.unit) }}</td>
            <td>{{ amount(node.available,node.unit) }}</td>
            <td>{{ amount(node.used,node.unit) }}</td>
            <td>
              <strong v-if="node.produce">{{ node.operation || '生产' }} {{ amount(node.produce,node.unit) }}</strong>
              <strong v-if="node.shortage" class="missing">缺 {{ amount(node.shortage,node.unit) }}</strong>
              <span v-if="!node.produce && !node.shortage">{{ node.used ? '领用库存' : '无需领用' }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <small v-else>暂无用料明细</small>
    <div v-if="!snapshot" class="summary" :class="{short:plan.ready_qty < plan.target_qty}">
      <strong>当前可做 {{ plan.ready_qty }} / {{ amount(plan.target_qty,plan.unit) }}</strong>
      <span v-if="canSubmit && plan.ready_qty < plan.target_qty">可先提交全部需求，齐料部分先安排，其余补料后分批生产。</span>
    </div>
    <section v-if="operations.length">
      <h4>本单工序</h4>
      <div class="steps"><div v-for="(node,i) in operations" :key="i" :class="{idle:!node.produce}">
        <strong>{{ node.operation }}</strong>
        <span>{{ node.produce ? amount(node.produce,node.unit) : '无需生产' }}</span>
      </div></div>
    </section>
  </section>
</template>

<style scoped>
.batch-counts{display:flex;gap:4px 16px;flex-wrap:wrap;justify-content:flex-end}.short-inbound{color:#8b4e21}
.batch button{border:0;background:transparent;color:var(--green);padding:4px;cursor:pointer;text-decoration:underline}
.plan{--green:#205641;--stroke:#dce6e0;min-width:0;max-width:100%;box-sizing:border-box;display:grid;gap:14px;color:#203d31;border:1px solid var(--stroke);border-radius:14px;padding:16px;background:white;margin:14px 0;font-size:14px;line-height:1.5}
.plan h4{margin:0;font-size:16px}.plan small{color:#586f64}.plan header,.stats,.steps,.summary{display:flex;align-items:center;gap:12px;flex-wrap:wrap}.plan header{justify-content:space-between}.scroll{max-width:100%;overflow:auto}
.plan table{width:100%;min-width:508px;border-collapse:collapse}.plan td,.plan th{padding:10px 7px;text-align:right;white-space:nowrap;border-bottom:1px solid var(--stroke)}
.plan td:first-child,.plan th:first-child{text-align:left;white-space:normal;min-width:115px}.plan th{background:#f4f8f5;font-size:13px;color:#50685c}
.plan td strong{display:block;color:var(--green)}.branch{color:#82998d;margin-right:6px}.summary,.stats{border-radius:8px;padding:12px;background:#e9f5ed;color:var(--green)}
.summary.short{background:#fff3e4;color:#8b4e21}.plan td .missing{color:#9c481c}
.steps,.stats{margin-top:10px}.steps>div{display:grid;gap:4px;flex:1;min-width:96px;padding:10px;border:1px solid var(--stroke);border-radius:8px;color:var(--green)}
.steps .idle{color:#697971;background:#f6f8f7}.progress{display:grid;gap:4px}.batch{display:grid;grid-template-columns:1fr auto auto;gap:14px;align-items:center;border-bottom:1px solid var(--stroke);padding:10px 0;overflow-wrap:anywhere}.stage{color:var(--green);font-weight:600}
</style>
