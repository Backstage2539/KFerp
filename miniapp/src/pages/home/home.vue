<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { canUseEmployeePriceCenter } from '../../utils/priceCenterAccess'
import { isUnauthorizedRequestError } from '../../api/client'
import { fetchStaffNotifications } from '../../api/samples'
import { onHide, onShow, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import {
  defaultMiniappShare,
  defaultMiniappTimelineShare,
  refreshMiniappShareMenu,
} from '../../utils/miniappShare'
import {
  fetchMe,
  fetchServicePage,
  fetchCustomerIssuedBills,
  type CustomerFulfillmentSettings,
} from '../../api/customerPortal'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import MainTabBar from '../../components/MainTabBar.vue'
import EmployeeOrderForm from '../../components/EmployeeOrderForm.vue'
import RecipientConsent from '../../components/RecipientConsent.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { employeeOrderEntryPath, useHomeOrderEntry } from '../../composables/useHomeOrderEntry'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useSessionStore } from '../../stores/session'
import { hasProcessingWithoutPrices } from '../../utils/beanCenter'
import { visibleHomeEntries } from '../../utils/capabilities'
import { previewSafeEntries } from '../../utils/customerPreview'
import { miniappThemeClass, miniappThemeMeta } from '../../utils/themes'

const session = useSessionStore()
const {
  stage: orderStage, handoffID: orderHandoffID, customers: orderCustomers, canCreate: canCreateOrderCustomer, query: orderQuery,
  error: orderError, open: openOrder, dismiss: closeOrder, load: loadOrder, navigate: continueOrder,
} = useHomeOrderEntry()
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const orderResumeVersion = ref(0)
const showingOrderForm = computed(() => orderStage.value === 'form')
const orderFormOptions = computed(() => ({ home_entry: orderHandoffID.value }))
let homeVisible = true
let orderTitle = false
function syncOrderTitle() {
  if (!homeVisible || orderTitle === showingOrderForm.value) return
  orderTitle = showingOrderForm.value
  uni.setNavigationBarTitle({ title: orderTitle ? '录单' : '客户中心' })
}
watch(showingOrderForm, syncOrderTitle)
function closeInlineOrder() {
  if (showingOrderForm.value) closeOrder()
}
const staffUnread = ref(0)
const loading = ref(false)
const errorMessage = ref('')
const fulfillmentSettings = ref<CustomerFulfillmentSettings>()
const orderCounts = ref<{ accepted: number; in_production: number; shipped: number } | null>(null)
const unpaidBills = ref<{ count: number; cents: number } | null>(null)
const overviewError = ref(false)
let contextVersion = 0
const progressCards = [{key: 'accepted', label: '已接单'}, {key: 'in_production', label: '生产中'}, {key: 'shipped', label: '已发货'}] as const
const hasFulfillmentOverview = computed(() => session.capabilities.some(item => item.enabled && (item.code === 'direct_ship' || item.code === 'settlement')))
const canSeeBills = computed(() => session.capabilities.some(item => item.enabled && item.code === 'settlement'))

const entries = computed(() => visibleHomeEntries(session.capabilities, fulfillmentSettings.value, session.hasProcessingHistory))
const employeeEntries = [
  { key: 'priceCenter', label: '价格表中心', url: '/pages/bean-list-center/bean-list-center' },
  { key: 'sampleRequests', label: '样品工单', url: '/pages/sample-requests/sample-requests' },
  { key: 'staffNotifications', label: '员工通知', url: '/pages/employee-notifications/employee-notifications' },
  { key: 'employeeOrderEntry', label: '录单', url: employeeOrderEntryPath },
  { key: 'employeeOrders', label: '查看订单', url: '/pages/employee-orders/employee-orders' },
  { key: 'employeeCustomers', label: '客户维护', url: '/pages/employee-customers/employee-customers' },
  { key: 'customerPreview', label: '代客操作', url: '/pages/admin-customer-preview/admin-customer-preview' },
  { key: 'greenBatches', label: '生豆管理', url: '/green/list' },
  { key: 'employeeProfile', label: '个人中心', url: '/pages/profile/profile' },
]
const visibleEntries = computed(() => {
  if (session.accountType !== 'employee') return session.isReadOnlyPreview ? previewSafeEntries(entries.value) : entries.value
  const canMaintainCustomers = session.permissions.includes('customers.read')
    && session.permissions.includes('customers.write')
  const sales = canUseEmployeePriceCenter(session)
  return employeeEntries.filter(({ key }) => {
    switch (key) {
      case 'greenBatches': return session.permissions.includes('green_batches.write')
      case 'employeeProfile': return true
      case 'employeeCustomers': return sales && canMaintainCustomers
      case 'employeeOrderEntry': return sales && session.permissions.includes('orders.write')
      case 'employeeOrders': return sales && session.permissions.includes('orders.read')
      case 'customerPreview': return true
      default: return sales
    }
  })
})
const customerName = computed(() => session.accountType === 'employee' ? `${session.employeeName || '员工'} · 简易 ERP` : (session.currentCustomerName || '客户中心'))
const themeClass = computed(() => miniappThemeClass(session.themeKey))
const themeMeta = computed(() => miniappThemeMeta(session.themeKey))
const subtitle = computed(() => session.accountType !== 'employee' && session.currentCustomerID > 0
  && hasProcessingWithoutPrices(session.capabilities, session.hasBoundPriceTable)
  ? '查看代加工进度和寄存库存。'
  : themeMeta.value.subtitle)

function openEntry(url: string) {
  if (url === employeeOrderEntryPath && session.accountType === 'employee') openOrder()
  else uni.navigateTo({ url })
}

async function loadContext() {
  const version = ++contextVersion
  if (!session.token) {
    uni.reLaunch({ url: '/pages/index/index' })
    return
  }

  loading.value = true
  errorMessage.value = ''
  const requestToken = session.token

  try {
    const response = await fetchMe(requestToken)
    if (version !== contextVersion || session.token !== requestToken) return
    session.applyContext(response)
 if(response.account_type!=='employee'&&!response.current_customer_id){uni.reLaunch({url:'/pages/index/index'});return}
    fulfillmentSettings.value = undefined
    if (response.account_type !== 'employee') {
      fulfillmentSettings.value = {customer_id:response.current_customer_id,revision:0,modes:(response.fulfillment_modes||[]).map(mode=>({mode,enabled:true,warehouse_code:'',fee_configured:false,fixed_fee_cents:0,per_package_fee_cents:0,shipping_template_id:0}))}
      orderCounts.value = null
      unpaidBills.value = null
      overviewError.value = false
      const customerID = response.current_customer_id
      if (hasFulfillmentOverview.value) {
      const results = await Promise.allSettled([
        fetchServicePage(requestToken, 'orders', { page: 1, page_size: 1 }),
        canSeeBills.value ? fetchCustomerIssuedBills(requestToken, { status: 'unpaid', page: 1, limit: 1 }) : Promise.resolve(null),
      ])
      if (version !== contextVersion || session.token !== requestToken || session.currentCustomerID !== customerID) return
      if (results[0].status === 'fulfilled') orderCounts.value = results[0].value.progress_counts || null
      else overviewError.value = true
      if (results[1].status === 'fulfilled' && results[1].value) {
        const summary = results[1].value.summary
        unpaidBills.value = { count: summary.unpaid_count, cents: summary.due_amount_cents }
      } else if (results[1].status === 'rejected') overviewError.value = true
      }
    }
    if(canUseEmployeePriceCenter(session)){try{staffUnread.value=(await fetchStaffNotifications(session.token,true)).unread_count||0}catch{staffUnread.value=0}}
  } catch (error) {
    if (version !== contextVersion || session.token !== requestToken) return
    if (showingOrderForm.value && !isUnauthorizedRequestError(error)) return
    errorMessage.value = error instanceof Error ? error.message : '客户信息加载失败'
    session.clearSession()
    uni.reLaunch({ url: '/pages/index/index' })
  } finally {
    if (version === contextVersion) loading.value = false
  }
}

onHide(() => { homeVisible = false })
onShow(() => {
  homeVisible = true
  syncOrderTitle()
  if (showingOrderForm.value) ++orderResumeVersion.value
  void loadContext()
})

onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>

<template>
  <view
    class="page pull-up-brand-page"
    :class="[themeClass, { 'pull-up-brand-page-with-tabbar': session.accountType !== 'employee' }]"
    @touchstart="handlePullUpBrandTouchStart"
    @touchmove="handlePullUpBrandTouchMove"
    @touchend="handlePullUpBrandTouchEnd"
    @touchcancel="handlePullUpBrandTouchCancel"
  >
    <EnvironmentBadge />
    <view class="header">
      <text class="eyebrow">{{ themeMeta.eyebrow }}</text>
      <text class="title">{{ customerName }}</text>
      <text class="subtitle">{{ subtitle }}</text>
    </view>

    <view v-if="session.accountType !== 'employee' && hasFulfillmentOverview && !loading" class="overview-grid">
      <view v-for="card in progressCards" :key="card.key" class="overview-card" @tap="openEntry(`/pages/service/service?key=orders&source=official&progress=${card.key}`)">
        <text>{{ card.label }}</text><strong>{{ orderCounts ? orderCounts[card.key] : '—' }}</strong>
      </view>
      <view v-if="canSeeBills" class="overview-card" @tap="openEntry('/pages/service/service?key=settlement&status=unpaid')">
        <text>待付款账单</text><strong>{{ unpaidBills ? unpaidBills.count : '—' }}</strong>
        <text v-if="unpaidBills" class="overview-hint">未付 ¥{{ (unpaidBills.cents / 100).toFixed(2) }}</text>
      </view>
    </view>
    <text v-if="overviewError && session.accountType !== 'employee'" class="overview-hint">部分数据加载失败，请刷新页面重试</text>

    <view v-if="loading" class="state">
      <text>加载中...</text>
    </view>

    <view v-else-if="errorMessage" class="state error">
      <text>{{ errorMessage }}</text>
    </view>

    <view v-else-if="visibleEntries.length">
      <view class="grid">
      <view v-for="entry in visibleEntries" :key="entry.key" class="entry" hover-class="entry-pressed" @tap="openEntry(entry.url)">
        <text class="entry-label">{{ entry.label }}{{entry.key==='staffNotifications'&&staffUnread?' ('+staffUnread+')':''}}</text>
      </view>
      </view>
    </view>

    <view v-else class="state">
      <text>暂无可用服务</text>
    </view>

    <view class="pull-up-brand-footer-anchor">
      <PullUpBrandFooter
        :with-fixed-tabbar="session.accountType !== 'employee'"
        :revealed="pullUpBrandRevealed"
      />
    </view>
    <MainTabBar v-if="session.accountType !== 'employee'" current="home" />
    <view v-if="orderStage !== 'closed' && !showingOrderForm" class="order-overlay" @tap.self="closeOrder">
      <view class="order-sheet" @tap.stop>
        <RecipientConsent v-if="orderStage === 'consent'" employee-entry @accepted="loadOrder" @declined="closeOrder" />
        <template v-else>
          <view class="sheet-head">
            <text class="sheet-title">选择客户</text>
            <view class="sheet-actions">
              <text v-if="orderStage === 'ready' && canCreateOrderCustomer" class="sheet-action" @tap="continueOrder({kind:'create'})">新增客户</text>
              <text v-if="orderStage !== 'opening'" class="sheet-action" @tap="closeOrder">关闭</text>
            </view>
          </view>
          <input v-model="orderQuery" class="search-input" focus confirm-type="search"
            placeholder="搜索客户名称 / 拼音 / 首字母" />
          <scroll-view scroll-y class="option-list">
            <text v-if="orderStage === 'loading'" class="order-state">正在读取可选客户和草稿…</text>
            <text v-else-if="orderStage === 'opening'" class="order-state">正在打开录单…</text>
            <view v-else-if="orderStage === 'error'" class="order-state">
              <text>{{ orderError }}</text><button class="retry-action" @tap="loadOrder">重试</button>
            </view>
            <template v-else>
              <view v-for="customer in orderCustomers" :key="customer.id" class="option-row"
                @tap="continueOrder({kind:'customer', customerId:customer.id})">{{ customer.name }}</view>
              <text v-if="!orderCustomers.length" class="order-state">没有找到客户</text>
            </template>
          </scroll-view>
          <text v-if="orderStage === 'ready'" class="result-hint">最多显示 20 条，请输入更多关键词缩小范围</text>
        </template>
      </view>
    </view>
  </view>
  <page-container v-if="session.accountType === 'employee'" :show="showingOrderForm" :duration="0"
    :overlay="false" custom-style="height:100%; background:#f4f7f5" @beforeleave="closeInlineOrder">
    <view v-if="showingOrderForm" class="inline-order">
      <view class="inline-order-toolbar">
        <button class="inline-order-back" @tap="closeInlineOrder">返回工作台</button>
      </view>
      <scroll-view scroll-y class="inline-order-scroll">
        <EmployeeOrderForm :key="orderHandoffID" embedded :options="orderFormOptions"
          :resume-version="orderResumeVersion" @exit="closeInlineOrder" @submitted="closeInlineOrder" />
      </scroll-view>
    </view>
  </page-container>
</template>

<style scoped>
.inline-order { display: flex; flex-direction: column; height: 100%; }
.inline-order-toolbar { flex: none; padding: 6rpx 26rpx; background: #fff; border-bottom: 1rpx solid #dce5df; }
.inline-order-back { margin: 0; padding: 10rpx 4rpx; width: fit-content; color: #28624a; background: transparent; font-size: 26rpx; line-height: 1.6; }
.inline-order-back::after { border: 0; }
.inline-order-scroll { flex: 1; min-height: 0; height: 0; }

.order-overlay { position: fixed; inset: 0; z-index: 100; display: flex; align-items: flex-end; background: rgba(16, 28, 22, .48); }
.order-sheet { width: 100%; max-height: 78vh; overflow-y: auto; padding: 28rpx 28rpx calc(24rpx + env(safe-area-inset-bottom)); box-sizing: border-box; border-radius: 24rpx 24rpx 0 0; background: #fff; }
.sheet-head, .sheet-actions { display: flex; align-items: center; justify-content: space-between; gap: 12rpx; }
.sheet-head { margin-bottom: 20rpx; }
.sheet-title { color: #1e362a; font-size: 32rpx; font-weight: 800; }
.sheet-action { padding: 12rpx; color: #28624a; font-size: 26rpx; }
.search-input { width: 100%; min-height: 78rpx; padding: 0 22rpx; box-sizing: border-box; border: 2rpx solid #b8ccc0; border-radius: 12rpx; background: #f9fbfa; }
.option-list { height: 42vh; margin-top: 14rpx; }
.option-row { padding: 18rpx 8rpx; border-bottom: 1rpx solid #e3eae6; color: #172c22; font-size: 29rpx; font-weight: 700; }
.order-state, .result-hint { display: block; color: #67756d; text-align: center; }
.order-state { padding: 50rpx 16rpx; }
.result-hint { padding-top: 14rpx; font-size: 22rpx; }
.retry-action { margin-top: 16rpx; }
.overview-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16rpx; margin-bottom: 24rpx; }
.overview-card { display: flex; flex-direction: column; gap: 8rpx; padding: 24rpx; border: 1rpx solid #e7e2d9; border-radius: 16rpx; background: #fff; color: #333; font-size: 25rpx; }
.overview-card strong { font-size: 38rpx; }
.overview-hint { color: #777; font-size: 23rpx; }
.page {
  min-height: 100vh;
  padding: 32rpx 32rpx 160rpx;
  background: #f7f2ea;
  box-sizing: border-box;
}

.page.theme-coffee-factory {
  background: #f7f2ea;
}

.page.theme-clean-ops {
  background: #f5f7f6;
}

.page.theme-premium-partner {
  background: #fbf7ef;
}

.header {
  display: flex;
  flex-direction: column;
  gap: 14rpx;
  padding: 30rpx 28rpx 34rpx;
  margin-bottom: 24rpx;
  border-radius: 28rpx;
  background: linear-gradient(135deg, #2b2118 0%, #6b4b2b 100%);
}

.theme-clean-ops .header {
  background: #ffffff;
  border: 1rpx solid #dfe7e2;
}

.theme-premium-partner .header {
  background: linear-gradient(135deg, #111111 0%, #513018 55%, #b88a46 100%);
}

.eyebrow {
  color: rgba(255, 248, 235, 0.78);
  font-size: 24rpx;
  font-weight: 900;
}

.theme-clean-ops .eyebrow {
  color: #28624a;
}

.title {
  color: #fff8eb;
  font-size: 42rpx;
  font-weight: 900;
  line-height: 1.18;
}

.theme-clean-ops .title {
  color: #14201a;
}

.subtitle {
  color: rgba(255, 248, 235, 0.82);
  font-size: 26rpx;
  line-height: 1.55;
}

.theme-clean-ops .subtitle {
  color: #66756c;
}

.grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20rpx;
}

.entry {
  min-height: 168rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24rpx;
  background: #fffaf2;
  border: 1rpx solid #ead9bd;
  border-radius: 16rpx;
  box-sizing: border-box;
}

.theme-clean-ops .entry {
  background: #ffffff;
  border-color: #dde7e1;
}

.theme-premium-partner .entry {
  background: #fffdf8;
  border-color: #eadab7;
}

.entry-pressed {
  transform: scale(.99);
  opacity: .86;
}

.entry-label {
  color: #171717;
  font-size: 30rpx;
  font-weight: 800;
  line-height: 1.35;
  text-align: center;
}

.state {
  min-height: 180rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #666666;
  font-size: 28rpx;
}

.error {
  color: #b42318;
}
</style>
