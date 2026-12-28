<template>
  <section class="daily panel">
    <div class="heading"><div><h3>每日经营走势</h3><p>按订单日期统计不含税销售收入和对应成本。实际到账以收款记录为准。税费按月估算。</p></div><span v-if="daily?.available === false" class="notice">历史月结未保存每日明细</span></div>
    <div v-if="!daily" class="empty">正在加载每日数据…</div>
    <template v-else-if="daily.available !== false">
      <div v-if="daily.has_monthly_adjustments" class="notice">结账后月度调整未计入每日流水，日合计可能与月报不同。</div>
      <div class="legend"><span class="income">● 不含税收入</span><span class="cost">● 成本费用</span><span class="profit">● 税前经营利润</span><span>成本待核算的日期，成本和利润曲线会断开</span></div>
      <div v-if="days.some(day => day.cost_unavailable)" class="notice">所示日期已知销售成本小计：{{ money(knownCost) }}；未核算完整的成本和利润不计为零。</div>
      <div v-if="days.length" class="chart-scroll">
        <svg class="chart" viewBox="0 0 900 240" role="group" aria-label="每日收入、成本费用及税前经营利润曲线">
          <line x1="56" x2="876" :y1="chart.zeroY" :y2="chart.zeroY" stroke="#d6ddd8" />
          <text x="2" y="20">{{ money(chart.max) }}</text><text x="2" y="203">{{ money(chart.min) }}</text>
          <g v-for="field in fields" :key="field.key" :stroke="field.color" fill="none" stroke-width="2.5">
            <polyline v-for="(segment, index) in chart.series[field.key]" :key="index" :points="segment.map(p => `${p.x},${p.y}`).join(' ')" />
            <template v-for="(segment, index) in chart.series[field.key]" :key="`points-${index}`"><circle v-for="point in segment" :key="point.date" :cx="point.x" :cy="point.y" r="3" :fill="field.color" /></template>
          </g>
          <g v-for="(day, index) in days" :key="day.date" class="day-point" tabindex="0" role="button" :aria-pressed="date === day.date" :aria-label="day.date + ' 查看流水'" @click="selectDate(day.date)" @keydown.enter.prevent="selectDate(day.date)" @keydown.space.prevent="selectDate(day.date)">
            <rect :x="chart.positions[index].x - 11" y="8" width="22" height="202" fill="transparent" />
            <text v-if="index === 0 || index === days.length - 1 || index % 5 === 0" :x="chart.positions[index].x" y="225" text-anchor="middle">{{ day.date.slice(5) }}</text>
            <title>{{ day.date }} 收入 {{ display(day.revenue) }}；成本费用 {{ display(day.cost_expenses) }}；利润 {{ display(day.profit) }}</title>
          </g>
        </svg>
      </div>
      <div v-else class="empty">暂无可展示的日期</div>
      <div v-if="selectedDay" class="day-summary" aria-live="polite" :aria-label="`${selectedDay.date} 经营摘要`">
        <strong>{{ selectedDay.date }}</strong>
        <span>不含税收入 <b>{{ display(selectedDay.revenue) }}</b></span>
        <span>已知销售成本 <b>{{ display(selectedDay.known_cost) }}</b></span>
        <span>期间费用 <b>{{ display(selectedDay.period_expenses) }}</b></span>
        <span>毛利 <b>{{ selectedDay.cost_unavailable ? '待核算' : money((Math.round(Number(selectedDay.revenue || 0) * 100) - Math.round(Number(selectedDay.known_cost || 0) * 100)) / 100) }}</b></span>
        <span>税前经营利润 <b>{{ selectedDay.cost_unavailable ? '待核算' : display(selectedDay.profit) }}</b></span>
      </div>
      <h3 class="ledger-title">每日经营流水</h3>
      <div class="filters">
        <label>日期 <input v-model="date" type="date" :min="`${month}-01`" :max="dateMax" @change="filterChanged" /></label>
        <label>类别 <select v-model="section" @change="filterChanged"><option value="">全部</option><option value="revenue">收入</option><option value="main_cost">成本</option><option value="period_expense">费用</option></select></label>
        <label class="check"><input v-model="unavailable" type="checkbox" @change="filterChanged" /> 只看待核算</label>
        <button type="button" class="secondary" @click="clearFilters">清除筛选</button>
      </div>
      <div v-if="error" class="error">{{ error }}</div>
      <div v-else-if="loading" class="empty">正在加载流水…</div>
      <div v-else-if="!rows.length" class="empty">暂无符合条件的流水</div>
      <div v-else class="table-scroll"><table class="ledger-table">
        <thead><tr><th>日期</th><th>来源单据</th><th>客户／经办人</th><th class="amount">不含税收入</th><th class="amount">主营成本</th><th class="amount">期间费用</th></tr></thead>
        <tbody><tr v-for="(entry, index) in rows" :key="entry.date + '-' + (entry.order_id || 'source') + '-' + index">
          <td class="date">{{ entry.date }}</td>
          <td><button v-if="entry.order_id" type="button" class="link" aria-haspopup="dialog" @click="showOrder(entry)">{{ entry.name }}</button>
            <button v-else-if="ledgerRoute(entry.source.link)" class="link" type="button" @click="openSource(entry.source)">{{ entry.name }}</button>
            <span v-else>{{ entry.name }}</span></td>
          <td>{{ entry.source.counterparty || '—' }}</td><td class="amount">{{ optionalMoney(entry.revenue) }}</td>
          <td class="amount"><template v-if="entry.pending"><span class="notice">待核算</span><small v-if="entry.cost != null">已知 {{ money(entry.cost) }}</small></template><template v-else>{{ optionalMoney(entry.cost) }}</template></td>
          <td class="amount">{{ optionalMoney(entry.expense) }}</td>
        </tr></tbody>
      </table></div>
      <PaginationControls v-model:page="page" v-model:page-size="pageSize" :total="total" :disabled="loading" @change="loadLedger" />
      <dialog v-if="selectedEntry" ref="orderDialog" class="order-dialog" aria-labelledby="ledger-order-title" @close="selectedEntry = null">
        <header><div><h3 id="ledger-order-title">{{ selectedEntry.name }}</h3><p>{{ selectedEntry.source.counterparty }} · {{ selectedEntry.date }}</p></div>
          <button type="button" class="secondary" autofocus @click="orderDialog.close()">关闭</button></header>
        <p class="order-totals">不含税收入 <b>{{ optionalMoney(selectedEntry.revenue) }}</b>　主营成本 <b>{{ selectedEntry.pending ? '待核算' : optionalMoney(selectedEntry.cost) }}</b><span v-if="selectedEntry.pending && selectedEntry.cost != null">（已知 {{ money(selectedEntry.cost) }}）</span></p>
        <template v-if="selectedEntry.items.length">
          <h4>订单商品</h4>
          <div class="table-scroll"><table><thead><tr><th>商品／规格</th><th>订购数量</th><th class="amount">销售单价</th><th class="amount">商品小计</th></tr></thead>
            <tbody><tr v-for="(item, index) in selectedEntry.items" :key="index"><td>{{ item.name }}<small v-if="item.spec">{{ item.spec }}</small></td><td>{{ item.quantity }} {{ item.unit }}</td><td class="amount">{{ optionalMoney(item.unit_price) }}</td><td class="amount">{{ optionalMoney(item.line_total) }}</td></tr></tbody>
          </table></div>
        </template>
        <p v-else-if="selectedEntry.rows.some(row => row.source_type === 'order_revenue')">这笔流水未保存商品销售明细，可查看原订单。</p>
        <template v-if="selectedEntry.costs.length"><h4>成本明细</h4>
          <div class="table-scroll"><table><thead><tr><th>商品</th><th>核算数量</th><th class="amount">销售成本</th><th>核算依据</th></tr></thead>
            <tbody><tr v-for="(line, index) in selectedEntry.costs" :key="index"><td>{{ costName(line, selectedEntry.name) }}</td><td>{{ line.quantity == null ? '—' : line.quantity + ' ' + (line.unit || '') }}</td><td class="amount">{{ line.cost_unavailable ? '待核算' : optionalMoney(line.amount) }}</td><td>{{ line.pending_reason || line.cost_source || '—' }}</td></tr></tbody>
          </table></div>
        </template>
        <p v-for="(credit, index) in selectedEntry.credits" :key="index">订单收入冲减　{{ optionalMoney(credit.amount) }}</p>
        <button v-if="ledgerRoute(selectedEntry.source.link)" type="button" class="link original" @click="openSource(selectedEntry.source)">查看原订单</button>
      </dialog>
    </template>
  </section>
</template>
<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { fetchFinanceDailyLedger } from '../api/finance.js'
import PaginationControls from '../components/PaginationControls.vue'
import { money } from '../lib/finance.js'
import { buildDailyChart, ledgerEntry, ledgerRoute, shanghaiToday } from '../lib/finance-daily.js'
const props = defineProps({ customerContextId: { type: Number, default: 0 }, month: { type: String, required: true }, daily: { type: Object, default: null }, initialDate: { type: String, default: '' } })
const emit = defineEmits(['return-date-consumed'])
const fields = [{ key: 'revenue', color: '#228357' }, { key: 'cost_expenses', color: '#c87b23' }, { key: 'profit', color: '#466ac8' }]
const days = computed(() => (props.daily?.days || []).filter(day => day.date?.startsWith(`${props.month}-`) && day.date <= shanghaiToday()))
const chart = computed(() => buildDailyChart(days.value))
const selectedDay = computed(() => days.value.find(day => day.date === date.value))
const knownCost = computed(() => days.value.reduce((sum, day) => sum + Math.round(Number(day.known_cost || 0) * 100), 0) / 100)
const dateMax = computed(() => { if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(props.month)) return ''; const [year, month] = props.month.split('-').map(Number); const end = new Date(Date.UTC(year, month, 0)).toISOString().slice(0, 10); return end < shanghaiToday() ? end : shanghaiToday() })
const date = ref(''), section = ref(''), unavailable = ref(false), page = ref(1), total = ref(0), rows = ref([]), loading = ref(false), error = ref('')
const pageSize = ref(20)
let requestVersion = 0
function display(value) { return value === null || value === undefined ? '待核算' : money(value) }
const orderDialog = ref(null)
const selectedEntry = ref(null)
function optionalMoney(value) { return value == null ? '—' : money(value) }
function costName(line, orderNo) {
  const prefix = orderNo + ' · '
  return line.name?.startsWith(prefix) ? line.name.slice(prefix.length) : line.name || '—'
}
async function showOrder(entry) {
  selectedEntry.value = entry
  await nextTick()
  orderDialog.value?.showModal()
}
async function loadLedger() {
  orderDialog.value?.close()
  const version = ++requestVersion
  if (!props.month || !props.daily || props.daily.available === false) { rows.value = []; total.value = 0; loading.value = false; return }
  loading.value = true; error.value = ''
  try {
    const data = await fetchFinanceDailyLedger({ customerId: props.customerContextId, month: props.month, date: date.value, section: section.value, unavailable: unavailable.value, page: page.value, pageSize: pageSize.value })
    if (version !== requestVersion) return
    rows.value = (data.entries || []).map(ledgerEntry); total.value = Number(data.total || 0)
    if (data.available === false) { rows.value = []; error.value = '历史月结未保存每日明细' }
  } catch (err) { if (version === requestVersion) { rows.value = []; total.value = 0; error.value = err.message || '加载流水失败' } }
  finally { if (version === requestVersion) loading.value = false }
}
function filterChanged() { page.value = 1; loadLedger() }
function selectDate(value) { date.value = date.value === value ? '' : value; filterChanged() }
function clearFilters() { date.value = ''; section.value = ''; unavailable.value = false; filterChanged() }
function openSource(row) {
  const detail = ledgerRoute(row.link, { month: props.month, date: date.value }, row)
  if (!detail) return
  if (props.customerContextId && detail.customerContext) {
    if (detail.customerContext.customerID !== props.customerContextId) return
    delete detail.returnNavigation.viewContext
  }
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail }))
}
watch(() => [props.month, props.daily], () => {
  const restored = props.initialDate && props.initialDate.startsWith(`${props.month}-`) && props.initialDate <= dateMax.value && days.value.some(day => day.date === props.initialDate)
  date.value = restored ? props.initialDate : ''
  if (props.initialDate && props.daily) emit('return-date-consumed')
  page.value = 1
  loadLedger()
}, { immediate: true })
</script>
<style scoped>
.daily{border:1px solid #e3e3e3;border-radius:8px;background:#fff;padding:14px;min-width:0}.heading{display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}h3{margin:0;font-size:16px}p{margin:5px 0;color:#66716a;font-size:13px}.notice{color:#986813}.legend,.filters{display:flex;align-items:center;gap:16px;flex-wrap:wrap}.legend{margin:16px 0 8px;color:#68746d;font-size:12px}.income{color:#228357}.cost{color:#c87b23}.profit{color:#466ac8}.chart-scroll,.table-scroll{overflow-x:auto}.chart{display:block;width:100%;min-width:620px;height:auto;max-height:280px}.chart text{fill:#66716a;font-size:11px}.day-point{cursor:pointer}.day-point:focus{outline:2px solid #228357}.day-summary{display:flex;gap:14px;align-items:center;flex-wrap:wrap;background:#f6f9f7;border-radius:6px;padding:12px;font-size:13px}.day-summary span{display:flex;gap:5px;color:#58665d}.day-summary b{color:#17291e}.ledger-title{margin:18px 0 12px}.filters{gap:12px;margin-bottom:12px;font-size:13px}.filters label{display:flex;align-items:center;gap:6px}.filters input:not([type=checkbox]),select{height:34px;border:1px solid #cfcfcf;border-radius:6px;padding:4px 7px;background:white}.check input{width:16px;height:16px}.secondary{border:1px solid #ccc;border-radius:6px;background:#fff;padding:7px 10px;cursor:pointer}.secondary:disabled{opacity:.5;cursor:default}table{width:100%;border-collapse:collapse;min-width:800px;font-size:13px}th,td{text-align:left;padding:10px 8px;border-bottom:1px solid #eee;vertical-align:top}th{color:#66716a;font-weight:600}.link{border:0;padding:0;background:none;color:#23714b;text-decoration:underline;cursor:pointer;font:inherit}.empty{padding:20px 0;color:#777}.error{color:#8a1f1f;background:#fff0f0;padding:10px;border-radius:6px}

.ledger-table{min-width:620px}.date,.amount{white-space:nowrap}.amount{text-align:right;font-variant-numeric:tabular-nums}small{display:block;margin-top:3px;color:#66716a}.order-dialog{box-sizing:border-box;width:min(700px,94vw);max-height:85vh;border:1px solid #dce2de;border-radius:10px;padding:20px;color:#17291e}.order-dialog::backdrop{background:rgba(20,32,26,.4)}.order-dialog header{display:flex;justify-content:space-between;align-items:flex-start;gap:12px}.order-dialog h4{margin:18px 0 4px}.order-dialog table{min-width:380px}.order-totals{padding:10px 0;color:#34483c;border-bottom:1px solid #eee}.original{margin-top:16px}.order-dialog td:last-child{overflow-wrap:anywhere}
</style>
