<script setup lang="ts">
import {employeeOrderProgressLabel} from '../../utils/orderProgress'
import OrderDetailsCopyButton from '../../components/OrderDetailsCopyButton.vue'
import EmployeePaymentSummary from '../../components/EmployeePaymentSummary.vue'
import EmployeeOrderListStatus from '../../components/EmployeeOrderListStatus.vue'
import EmployeeVoucherPreview from '../../components/EmployeeVoucherPreview.vue'
import { computed, ref } from 'vue'
import { MiniRequestError } from '../../api/client'
import { onShow, onReachBottom, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import {
  defaultMiniappShare,
  defaultMiniappTimelineShare,
  refreshMiniappShareMenu,
} from '../../utils/miniappShare'
import { fetchEmployeeOrderPage, fetchEmployeeOrderDetail, type EmployeeOrder, type EmployeeOrderFilterKey, type EmployeeOrderFilterOptions } from '../../api/customerPortal'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useSessionStore } from '../../stores/session'
import {
  employeeOrderListQuery,
  employeeOrderNavigationRows,
  rememberEmployeeOrderListQuery,
  type EmployeeOrderNavigationRow,
} from '../../utils/employeeOrderDetail'

import { copyOrderURL } from '../../utils/prepayment'
function copyOrder(id: number) {
  const url = copyOrderURL(id)
  if (url) { rememberListQuery(); uni.navigateTo({ url }) }
}

const session = useSessionStore()
const development = import.meta.env.VITE_KFERP_ENVIRONMENT === 'development'
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const q = ref(employeeOrderListQuery(session.employeeID))
const filters = ref<Partial<Record<EmployeeOrderFilterKey, string>>>({})
const options = ref<EmployeeOrderFilterOptions>()
const pickers = computed(() => {
  if (!options.value) return []
  const picker = (key: EmployeeOrderFilterKey, label: string, statuses?: string[]) => {
    const selected = filters.value[key] || ''
    const values = ['全部' + label, ...(statuses || [])]
    if (selected && !values.includes(selected)) values.push(selected)
    const display = selected === '预付款（付款未完成）' ? '预付款' : selected
    return { key, label, display, values, index: Math.max(0, values.indexOf(selected)) }
  }
  return [
    picker('pay_status', '付款状态', options.value.pay_statuses),
    picker('ship_status', '发货状态', options.value.ship_statuses),
    picker('process_status', '生产状态', options.value.process_statuses),
  ]
})
const filtered = computed(() => Object.values(filters.value).some(Boolean))

async function selectFilter(key: EmployeeOrderFilterKey, value: number | string) {
  const picker = pickers.value.find(item => item.key === key)
  const index = Number(value)
  if (!picker || !picker.values[index] || picker.index === index) return
  filters.value[key] = index === 0 ? '' : picker.values[index]
  await load()
}

async function resetSearch() {
  q.value = ''
  filters.value = {}
  await load()
}

const rows = ref<EmployeeOrderNavigationRow<EmployeeOrder>[]>([])
const loading = ref(false)
const error = ref('')

const nextCursor = ref('')
const hasNext = ref(false)
let activeQuery = ''
let retryAppend = false
let sequence = 0
let returningOrderID = 0
let loadedToken = session.token
let paymentEditing = false
let refreshDeferred = false

function onPaymentEditing(active: boolean) {
  paymentEditing = active
  if (!active && refreshDeferred) void load()
}

async function load(append = false) {
  if (append && (loading.value || !hasNext.value || q.value.trim() !== activeQuery)) return
  const requestSequence = ++sequence
  const query = q.value.trim()
  const token = session.token
  rememberEmployeeOrderListQuery(query, session.employeeID)
  if (!append) {
    paymentEditing = false
    refreshDeferred = false
    nextCursor.value = ''
    hasNext.value = false
    rows.value = []
  }
  loading.value = true
  error.value = ''
  try {
    const response = await fetchEmployeeOrderPage(token, query, append ? nextCursor.value : '', filters.value)
    if (requestSequence !== sequence || token !== session.token) return
    if (!append) options.value = response.filter_options
    const incoming = employeeOrderNavigationRows(response.rows)
    const existingIDs = new Set(append ? rows.value.map(row => row.id) : [])
    rows.value = append ? [...rows.value, ...incoming.filter(row => !existingIDs.has(row.id))] : incoming
    nextCursor.value = response.next_cursor || ''
    hasNext.value = response.has_next
    activeQuery = query
    loadedToken = session.token
  } catch (cause) {
    if (requestSequence === sequence && token === session.token) {
      retryAppend = append
      error.value = cause instanceof Error ? cause.message : '订单加载失败'
    }
  } finally {
    if (requestSequence === sequence) loading.value = false
  }
}

async function refreshRow(id: number) {
  // Only the server can tell whether an edited order still matches recipient, amount and status filters.
  if (activeQuery || filtered.value || (refreshDeferred && rows.value.some(row => row.customer_history_only))) return load()
  refreshDeferred = false
  const requestSequence = sequence
  const token = session.token
  try {
    const response = await fetchEmployeeOrderDetail(token, id)
    if (requestSequence !== sequence || token !== session.token) return
    const order = response.order
    if (order.is_void) {
      rows.value = rows.value.filter(row => row.id !== id)
      return
    }
    rows.value = rows.value.map(row => row.id === id ? {
      ...row,
      has_payment_voucher: Boolean(order.payment_voucher_asset_id || order.payment_voucher?.id),
      finance_review: order.finance_review,
      customer: order.customer,
      order_date: order.order_date,
      grand_total: order.grand_total,
      responsible_name: order.responsible_name,
      customer_history_only: order.customer_history_only,
      pay_status: order.pay_status,
      ship_status: order.ship_status,
      process_status: order.process_status,
      fulfillment_progress: order.fulfillment_progress,
      prepayment_amount: order.prepayment_amount,
      paid_amount: order.paid_amount,
      unpaid_amount: order.unpaid_amount,
      delivery_status: order.delivery_status,
    } : row)
  } catch (cause) {
    if (requestSequence !== sequence || token !== session.token) return
    if (cause instanceof MiniRequestError && [403, 404].includes(cause.statusCode)) {
      rows.value = rows.value.filter(row => row.id !== id)
      return
    }
    uni.showToast({ title: '订单刷新失败，请重新查询', icon: 'none' })
  }
}

function rememberListQuery(id = 0) {
  rememberEmployeeOrderListQuery(q.value, session.employeeID)
  returningOrderID = id
}
onShow(() => {
  if (loadedToken !== session.token) {
    loadedToken = session.token
    q.value = ''
    filters.value = {}
    options.value = undefined
    rows.value = []
    hasNext.value = false
    returningOrderID = 0
  } else if (paymentEditing) {
    // Returning from the camera, album or preview must not unmount the row holding the draft.
    refreshDeferred = true
    return
  }
  const id = returningOrderID
  returningOrderID = 0
  // Assignment may change while the app is hidden, including for an empty search.
  if (id && !rows.value.some(row => row.customer_history_only)) void refreshRow(id)
  else void load()
})
onReachBottom(() => void load(true))

onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>

<template>
  <view
    class="page pull-up-brand-page"
    :class="{ development }"
    @touchstart="handlePullUpBrandTouchStart"
    @touchmove="handlePullUpBrandTouchMove"
    @touchend="handlePullUpBrandTouchEnd"
    @touchcancel="handlePullUpBrandTouchCancel"
  >
    <EnvironmentBadge />
    <view class="search">
      <input v-model="q" placeholder="单号、客户、收件人、收件地址、付款金额" confirm-type="search" @confirm="load(false)" />
      <button @tap="load(false)">查询</button>
    </view>
    <view class="filters" v-if="pickers.length">
      <picker v-for="picker in pickers" :key="picker.key" :range="picker.values" :value="picker.index" @change="selectFilter(picker.key, $event.detail.value)">
        <view class="filter" :class="{ active: picker.index > 0 }">
          <text class="filter-name">{{ picker.display || picker.label }}</text>
          <text>⌄</text>
        </view>
      </picker>
      <button class="reset" @tap="resetSearch">重置</button>
    </view>
    <text v-if="loading && !rows.length" class="state">加载中...</text>
    <text v-else-if="error && !rows.length" class="state error" @tap="load(false)">{{ error }}，点击重试</text>
    <view v-else-if="rows.length" class="list">
      <template v-for="row in rows" :key="row.id || row.order_no">
        <view v-if="row.detail_url" class="card">
        <navigator hover-class="card-active" :url="row.detail_url" @tap="rememberListQuery(row.id)">
          <view class="line"><text class="no">{{ row.order_no }}</text><text>¥{{ row.grand_total || '0.00' }}</text></view>
          <text class="customer">{{ row.customer }}</text>
          <text v-if="row.customer_history_only" class="meta">仅可查看 · 订单负责人 {{ row.responsible_name || '未设置' }}</text>
          <text class="meta">{{ row.order_date }} · {{ employeeOrderProgressLabel(row) }}</text>
          <text class="open-hint">查看完整订单 ›</text>
        </navigator>
        <EmployeeOrderListStatus :order="row" @payment-editing="onPaymentEditing" @changed="refreshRow" />
        <view class="payment-row">
          <EmployeePaymentSummary :order="row" />
          <EmployeeVoucherPreview class="voucher-link" v-if="!row.customer_history_only && row.has_payment_voucher" :order-id="row.id" />
        </view>
        <view v-if="!row.customer_history_only" class="card-actions">
          <OrderDetailsCopyButton :order-id="row.id" employee in-grid />
          <button class="copy-order" @tap.stop="copyOrder(row.id)">复制订单</button>
        </view>
        </view>
        <view v-else class="card card-disabled">
          <view class="line"><text class="no">{{ row.order_no }}</text><text>¥{{ row.grand_total || '0.00' }}</text></view>
          <text class="customer">{{ row.customer }}</text>
          <text class="meta">{{ row.order_date }} · {{ employeeOrderProgressLabel(row) }}</text>
          <text class="open-hint invalid-hint">订单编号异常，无法查看</text>
        </view>
      </template>
    </view>
    <text v-else-if="!loading" class="state">没有找到订单</text>
    <text v-if="rows.length && loading" class="state">加载中...</text>
    <text v-if="rows.length && error" class="state error" @tap="load(retryAppend)">{{ error }}，点击重试</text>

    <view class="pull-up-brand-footer-anchor">
      <PullUpBrandFooter :revealed="pullUpBrandRevealed" />
    </view>
  </view>
</template>

<style scoped>
.card-actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14rpx; margin-top: 18rpx; }
.copy-order { margin: 0; padding: 0 10rpx; width: 100%; line-height: 80rpx; color: #40564b; background: #f4f6f5; border-radius: 14rpx; font-size: 27rpx; font-weight: 600; white-space: nowrap; }
.copy-order::after { border: 0; }
.page.development { padding-top: 66rpx; }
.page{min-height:100vh;padding:28rpx;background:#f5f7f6;box-sizing:border-box}
.search { display: flex; gap: 12rpx; margin-bottom: 16rpx; }
.search input { flex: 1; min-width: 0; height: 80rpx; padding: 0 18rpx; box-sizing: border-box; border-radius: 14rpx; border: 1rpx solid #dfe7e2; background: #fff; font-size: 26rpx; }
.search button, .reset { margin: 0; padding: 0 26rpx; border-radius: 14rpx; background: #28624a; color: #fff; font-size: 27rpx; line-height: 80rpx; }
.search button::after, .reset::after { border: 0; }
.filters { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)) auto; align-items: center; gap: 12rpx; margin-bottom: 22rpx; }
.filter { display: flex; align-items: center; justify-content: space-between; gap: 6rpx; height: 70rpx; box-sizing: border-box; padding: 0 16rpx; border: 1rpx solid #dfe7e2; border-radius: 12rpx; background: #fff; color: #455e51; font-size: 25rpx; }
.filter.active { color: #145e3c; background: #e5f2e9; border-color: #87b69b; font-weight: 600; }
.filter-name { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.reset { padding: 0 8rpx; font-size: 25rpx; line-height: 70rpx; color: #28624a; background: transparent; }
.payment-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14rpx; }
.list{display:flex;flex-direction:column;gap:18rpx}.card{padding:24rpx;background:#fff;border:1rpx solid #dfe7e2;border-radius:16rpx}.card-active{background:#eef5f1}.card-disabled{background:#fafafa}.line{display:flex;justify-content:space-between}.no{font-weight:800}.customer{display:block;margin-top:12rpx}.meta{display:block;margin-top:10rpx;color:#69766f;font-size:24rpx}.open-hint{display:block;margin-top:14rpx;color:#28624a;font-size:23rpx;text-align:right}.invalid-hint{color:#b42318}.state{display:block;padding:60rpx;text-align:center;color:#69766f}.error{color:#b42318}
</style>
