<template>
  <div class="overview">
    <ProductionReturnLink :source="viewParams.return_navigation" />
    <section class="billing-panel">
      <header>
        <div>
          <h2>代加工账单</h2>
          <p class="muted">进入「客户费用」核对工序明细、出账和收款。</p>
        </div>
        <form v-if="!accessDenied" class="search" @submit.prevent="search">
          <input v-model.trim="keyword" type="search" aria-label="客户名称或编号" placeholder="搜索客户名称或编号" />
          <button type="submit" class="primary" :disabled="loading">查询</button>
          <button type="button" :disabled="loading" @click="reset">重置</button>
        </form>
      </header>
      <div v-if="error" role="alert">{{ error }} <button type="button" @click="load()">重新检查</button></div>
      <p v-else-if="loading" role="status">正在汇总各客户账单…</p>
      <template v-else>
        <table class="ledger" aria-label="各客户代加工账单概览">
          <thead><tr><th>客户</th><th class="amount">未出账</th><th class="amount">已出账待收</th><th class="amount">已收</th><th class="action">操作</th></tr></thead>
          <tbody>
            <tr v-for="row in rows" :key="row.customer_id">
              <td class="name"><strong>{{ row.customer_name }}</strong><small>客户 #{{ row.customer_id }}</small></td>
              <td class="amount" data-label="未出账"><strong>¥{{ moneyFromCents(row.pending_cents) }}</strong><small>{{ row.pending_count }} 张工单</small>
                <small v-if="row.review_count" class="to-review">另有 {{ row.review_count }} 张待核价</small></td>
              <td class="amount" data-label="已出账待收"><strong>¥{{ moneyFromCents(row.unpaid_cents) }}</strong><small>{{ row.unpaid_count }} 笔</small></td>
              <td class="amount" data-label="已收"><strong>¥{{ moneyFromCents(row.paid_cents) }}</strong><small>{{ row.paid_count }} 笔</small></td>
              <td class="action"><button type="button" @click="openFees(row)">客户费用</button></td>
            </tr>
            <tr v-if="!rows.length"><td colspan="5" class="muted">未找到符合条件的客户</td></tr>
          </tbody>
        </table>
        <p class="muted">未出账按已核价的完工工单统计。已出账按账单统计，含调整，已冲销的账单和对应冲销单不计入。</p>
      </template>
      <PaginationControls v-if="total > 10 && !error" :page="page" :page-size="limit" :total="total" :disabled="loading" @change="load" />
    </section>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { apiGet } from '../api/client.js'
import { actorHasFullViewAccess, isViewAllowed } from '../lib/menu-permissions.js'
import { moneyFromCents } from '../lib/customer-billing.js'
import { normalizePageSize } from '../lib/pagination.js'
import PaginationControls from '../components/PaginationControls.vue'
import ProductionReturnLink from '../components/ProductionReturnLink.vue'

const props = defineProps({
  viewParams: { type: Object, default: () => ({}) },
  viewContext: { type: Object, default: () => ({ type: 'factory' }) },
  actor: Object,
})
const keyword = ref(props.viewParams.keyword || '')
const appliedKeyword = ref(keyword.value)
const page = ref(Math.max(1, Number(props.viewParams.page) || 1))
const limit = ref(normalizePageSize(props.viewParams.limit || 20))
const rows = ref([])
const total = ref(0)
const loading = ref(false)
const error = ref('')
const accessDenied = ref(false)
let sequence = 0

async function load({ page: next = page.value, pageSize = limit.value } = {}) {
  const current = ++sequence
  loading.value = true
  error.value = ''
  const params = new URLSearchParams({ keyword: appliedKeyword.value, page: next, limit: pageSize })
  try {
    const data = await apiGet('/api/finance/customer-processing-billing/overview?' + params)
    if (current !== sequence) return
    accessDenied.value = false
    rows.value = data.rows || []
    total.value = Number(data.total || 0)
    page.value = Number(data.page || next)
    limit.value = Number(data.limit || pageSize)
  } catch (err) {
    if (current !== sequence) return
    accessDenied.value = err.status === 403
    error.value = accessDenied.value ? '当前账号没有代加工账单查看权限' : err.message || '加载账单概览失败'
    rows.value = []
    total.value = 0
  } finally {
    if (current === sequence) loading.value = false
  }
}
function search() {
  appliedKeyword.value = keyword.value
  load({ page: 1 })
}
function reset() {
  keyword.value = ''
  search()
}
function openFees(row) {
  const actor = props.actor
  const full = actorHasFullViewAccess(actor) || (isViewAllowed('customerFulfillment', actor?.allowed_views) &&
    actor?.permissions?.some(code => code === 'stock.read' || code === 'stock.write'))
  const customerID = Number(row.customer_id)
  const params = { customer_id: customerID, tab: 'fees' }
  if (!full) Object.assign(params, { finance_fees_only: true, customer_name: row.customer_name })
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail: {
    key: full ? 'customerFulfillment' : 'processingBilling',
    params,
    viewContext: { type: 'customer', customerID, customerName: row.customer_name },
    returnNavigation: {
      key: 'processingBilling', label: '返回代加工账单概览', viewContext: props.viewContext,
      params: { keyword: appliedKeyword.value, page: page.value, limit: limit.value },
    },
  } }))
}
onMounted(load)
</script>

<style scoped src="./processing-billing.css"></style>
<style scoped>
.ledger small.to-review { color: #974a0f; }
.overview { background: #f7f9fb; padding: clamp(10px, 2vw, 24px); }
.billing-panel { border-radius: 10px; border: 1px solid #dce6e1; padding: clamp(12px, 2vw, 24px); background: #fff; }
.search { display: flex; gap: 8px; max-width: 100%; }
.search input { width: 210px; min-width: 0; }
.ledger small { display: block; font-size: 12px; color: #60716b; margin-top: 3px; }
.action { text-align: center; width: 130px; }
@container processing-billing (max-width: 680px) {
  .ledger, .ledger tbody { display: block; }
  .ledger thead { display: none; }
  .ledger tr { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; align-items: center; border-top: 1px solid #dbe5de; padding: 12px 0; }
  .ledger td { padding: 0; border: none; }
  .name { grid-column: span 2; }
  .action { grid-column: 3; grid-row: 1; text-align: right; width: auto; }
  .ledger .amount { text-align: left; white-space: normal; overflow-wrap: anywhere; }
  .amount::before { content: attr(data-label); font-size: 12px; color: #60716b; display: block; }
  .ledger .muted { grid-column: 1 / -1; }
}
</style>
