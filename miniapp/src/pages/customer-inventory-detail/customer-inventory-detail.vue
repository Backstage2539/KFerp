<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { onLoad, onShow, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import {
  defaultMiniappShare,
  defaultMiniappTimelineShare,
  refreshMiniappShareMenu,
} from '../../utils/miniappShare'
import {
  fetchCustomerAssetInventory,
  fetchCustomerInventory,
  fetchCustomerInventoryBatches,
  fetchProcessingRequests,
  type CustomerAssetInventory,
  type CustomerStockAction,
  type CustomerInventoryBatch,
  type CustomerInventorySummary,
  type ProcessingRequest,
} from '../../api/customerPortal'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useProcessingPrefillStore } from '../../stores/processingPrefill'
import { useInventoryShipPrefillStore } from '../../stores/inventoryShipPrefill'
import { useSessionStore } from '../../stores/session'
import { matchesCustomerInventoryIdentity } from '../../utils/customerInventory'
import { customerDestinationURL } from '../../utils/customerNavigation'
import { processingRequestProgress, productionStatusLabel } from '../../utils/customerFulfillment'

const session = useSessionStore()
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const processingPrefill = useProcessingPrefillStore()
const inventoryShipPrefill = useInventoryShipPrefillStore()
const asset = ref<CustomerAssetInventory | null>(null)
const actionLabels: Record<CustomerStockAction, string> = { pack:'分装成袋', drip:'做成挂耳', roast:'申请烘焙', dispatch:'寄给收件人', repeat:'再做一批' }
const productID = ref(0)
const specG = ref(0)
const bomSpecID = ref(0)
const bomVariantID = ref(0)
const inventoryUnit = ref('')
const loading = ref(false)
const errorMessage = ref('')
const navigating = ref(false)
const summary = ref<CustomerInventorySummary | null>(null)
const batches = ref<CustomerInventoryBatch[]>([])
const processingRequests = ref<ProcessingRequest[]>([])
let navigationUnlockTimer: ReturnType<typeof setTimeout> | null = null
let loadVersion = 0

const firstBatch = computed(() => batches.value[0])
const productName = computed(() => summary.value?.product_name || firstBatch.value?.product_name || `商品 ${productID.value}`)
const skuCode = computed(() => summary.value?.sku_code || firstBatch.value?.sku_code || `SKU ${productID.value}`)
const warehouses = computed(() => summary.value?.warehouses || Array.from(new Set(batches.value.map((item) => item.warehouse))))
const canonicalIdentity = computed(() => bomSpecID.value > 0)
const specLabel = computed(() => {
  if (canonicalIdentity.value) {
    const name = summary.value?.bom_spec_name || firstBatch.value?.bom_spec_name || ''
    const unit = summary.value?.inventory_unit || firstBatch.value?.inventory_unit || inventoryUnit.value
    return [name, unit].filter(Boolean).join(' · ') || '当前 BOM 规格'
  }
  return `${specG.value}g`
})
const sourceRequestLines = computed(() => processingRequests.value.flatMap((request) => (request.items || [])
  .filter((item) => matchesCustomerInventoryIdentity(item, {
    product_id: productID.value,
    bom_spec_id: bomSpecID.value,
    bom_variant_id: bomVariantID.value,
    spec_g: specG.value,
  }))
  .map((item) => ({ request, item, progress: processingRequestProgress({ items: [item] }) }))))
const incompleteReservableQty = computed(() => sourceRequestLines.value.reduce((sum, row) => sum + row.progress.remainingReservableQty, 0))

async function load() {
  const version = ++loadVersion
  const token = session.token
  const customerID = session.currentCustomerID
  const requestedProductID = productID.value
  const requestedSpecG = specG.value
  const requestedBomSpecID = bomSpecID.value
  const requestedBomVariantID = bomVariantID.value
  const requestedCanonical = requestedBomSpecID > 0 || requestedBomVariantID > 0
  if (!token) {
    loading.value = false
    summary.value = null
    batches.value = []
    errorMessage.value = '登录已失效，请返回后重新登录'
    return
  }
  if (
    requestedProductID <= 0
    || (requestedCanonical && requestedBomSpecID <= 0)
    || (!requestedCanonical && requestedSpecG <= 0)
  ) {
    loading.value = false
    summary.value = null
    batches.value = []
    errorMessage.value = '库存商品参数不正确'
    return
  }
  loading.value = true
  errorMessage.value = ''
  try {
    const [inventoryResponse, batchResponse, processingResponse, assetResponse] = await Promise.all([
      fetchCustomerInventory(token),
      fetchCustomerInventoryBatches(token, requestedProductID, requestedCanonical ? {
        bom_spec_id: requestedBomSpecID,
        bom_variant_id: requestedBomVariantID,
      } : requestedSpecG),
      fetchProcessingRequests(token),
      fetchCustomerAssetInventory(token),
    ])
    if (
      version !== loadVersion
      || token !== session.token
      || customerID !== session.currentCustomerID
      || requestedProductID !== productID.value
      || requestedSpecG !== specG.value
      || requestedBomSpecID !== bomSpecID.value
      || requestedBomVariantID !== bomVariantID.value
    ) return
    const requestedIdentity = {
      product_id: requestedProductID,
      bom_spec_id: requestedBomSpecID,
      bom_variant_id: requestedBomVariantID,
      spec_g: requestedSpecG,
    }
    const currentSummary = (inventoryResponse.rows || []).find((item) => matchesCustomerInventoryIdentity(item, requestedIdentity)) || null
    if (!currentSummary) {
      summary.value = null
      batches.value = []
      errorMessage.value = '当前库存已变化，请返回库存列表刷新'
      return
    }
    asset.value = (assetResponse.rows || []).find(row => matchesCustomerInventoryIdentity({
      product_id: Number(row.product_id || 0), spec_g: Number(row.spec_g || 0), bom_spec_id: row.bom_spec_id,
    }, requestedIdentity)) || null
    summary.value = currentSummary
    batches.value = (batchResponse.rows || []).filter((item) => matchesCustomerInventoryIdentity(item, requestedIdentity))
    processingRequests.value = processingResponse.rows || []
    uni.setNavigationBarTitle({ title: `${productName.value}库存` })
  } catch (error) {
    if (version !== loadVersion) return
    errorMessage.value = error instanceof Error ? error.message : '库存详情加载失败'
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

function productionDate(item: CustomerInventoryBatch): string {
  if (item.historical_without_production_date || !item.production_date) return '历史库存，暂无生产日期'
  return item.production_date
}

function startStockAction(action: CustomerStockAction) {
  if (navigating.value) return
  const item = asset.value
  if (!item || !item.stock_actions?.includes(action) || session.currentCustomerID <= 0) return
  const product = {
    product_id: Number(item.product_id || 0), bom_spec_id: item.bom_spec_id, bom_variant_id: item.bom_variant_id,
    spec_g: Number(item.spec_g || 0), inventory_unit: item.unit, product_name: item.item_name,
  }
  let path = '/pages/processing-request-create/processing-request-create'
  if (action === 'dispatch') {
    if (!item.dispatch_available_qty) return
    inventoryShipPrefill.stage(session.currentCustomerID, {
      ...product, available_qty: item.dispatch_available_qty, spec_label: item.spec || '',
    })
    path = '/pages/service/service?key=directShip&fulfillment_mode=stock&inventory_dispatch=1'
  } else if (action === 'repeat') {
    const target = item.processing_routes?.find(route => route.action === action)
    if (!target) return
    processingPrefill.stage(session.currentCustomerID, [{ ...product, ...target }])
  } else {
    if (item.inventory_type === 'packaging' || item.inventory_type === 'raw_material') return
    const routes = (item.processing_routes || []).filter(route => route.action === action)
    if (!routes.length) return
    processingPrefill.stageSource(session.currentCustomerID, {
      source: { ...product, inventory_type: item.inventory_type, item_id: item.item_id },
      action, name: item.item_name, routes,
    })
  }
  navigating.value = true
  uni.navigateTo({
    url: path,
    fail: () => {
      if (action === 'dispatch') inventoryShipPrefill.clear()
      else processingPrefill.clear()
      navigating.value = false
    },
    success: () => { navigationUnlockTimer = setTimeout(() => { navigating.value = false }, 800) },
  })
}

function openProcessingRequest(id: number) {
  uni.navigateTo({ url: `/pages/processing-request-detail/processing-request-detail?id=${id}` })
}

function openRelatedOrder(orderNo: string) {
  uni.navigateTo({ url: customerDestinationURL('orders', { q: orderNo }) })
}

onLoad((query) => {
  productID.value = Number(query?.product_id || 0)
  specG.value = Number(query?.spec_g || 0)
  bomSpecID.value = Number(query?.bom_spec_id || 0)
  bomVariantID.value = Number(query?.bom_variant_id || 0)
  inventoryUnit.value = String(query?.inventory_unit || '')
})
onShow(() => { void load() })
onBeforeUnmount(() => {
  loadVersion += 1
  if (navigationUnlockTimer) clearTimeout(navigationUnlockTimer)
})

onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>

<template>
  <view
    class="page pull-up-brand-page"
    @touchstart="handlePullUpBrandTouchStart"
    @touchmove="handlePullUpBrandTouchMove"
    @touchend="handlePullUpBrandTouchEnd"
    @touchcancel="handlePullUpBrandTouchCancel"
  >
    <EnvironmentBadge />
    <view v-if="loading" class="state-card"><text>库存详情加载中...</text></view>
    <view v-else-if="errorMessage" class="state-card error-card">
      <text>{{ errorMessage }}</text>
      <button class="secondary retry" @tap="load">重试</button>
    </view>

    <template v-else>
      <view class="summary-card">
        <view class="summary-head">
          <view class="summary-copy">
            <text class="title">{{ productName }}</text>
            <text class="hint">{{ skuCode }} · 规格 {{ specLabel }}</text>
          </view>
          <text class="available">可用 {{ asset?.physical_available_qty ?? summary?.available_qty ?? 0 }}</text>
        </view>
        <view class="summary-grid">
          <view><text class="label">库存总数</text><text>{{ asset?.total_qty ?? summary?.total_qty ?? 0 }}</text></view>
          <view><text class="label">订单占用</text><text>{{ summary?.reserved_qty || 0 }}</text></view>
          <view><text class="label">实物可用</text><text>{{ asset?.physical_available_qty ?? summary?.physical_available_qty ?? summary?.available_qty ?? 0 }}</text></view>
          <view><text class="label">购货待入库</text><text>{{ summary?.pending_inbound_qty || 0 }}</text></view>
          <view><text class="label">待入库已预订</text><text>{{ summary?.pending_reserved_qty || 0 }}</text></view>
          <view><text class="label">加工未入库可预订</text><text>{{ incompleteReservableQty }}</text></view>
          <view class="wide"><text class="label">所在仓库</text><text>{{ warehouses.join('、') || '暂无记录' }}</text></view>
        </view>
        <view v-if="asset?.stock_actions?.length" class="action-row"><button v-for="(action, index) in asset.stock_actions" :key="action" :class="index === 0 ? 'primary' : 'secondary'" :disabled="navigating" @tap="startStockAction(action)">{{ actionLabels[action] }}</button></view>
      </view>

      <view class="section">
        <text class="section-title">生产完成与来源工单</text>
        <view v-for="row in sourceRequestLines" :key="`${row.request.id}:${row.item.id || row.item.line_no}`" class="source" @tap="openProcessingRequest(row.request.id)">
          <view><text class="batch-no">{{ row.request.request_no }}</text><text class="hint">{{ productionStatusLabel(row.item.status || row.request.status) }}{{ row.item.completed_at ? ` ${row.item.completed_at}` : '' }} · 本规格申请 {{ row.progress.requestedQty }} · 入库 {{ row.progress.inboundQty }} · 剩余可预订 {{ row.progress.remainingReservableQty }}</text></view><text class="available">查看 ›</text>
        </view>
        <text v-if="!sourceRequestLines.length" class="empty">历史库存暂无可追溯生产工单</text>
      </view>

      <view class="section">
        <text class="section-title">库存批次</text>
        <view v-for="batch in batches" :key="`${batch.batch_id}:${batch.batch_no}:${batch.warehouse}`" class="batch">
          <view class="batch-head"><text class="batch-no">批次 {{ batch.batch_no || batch.batch_id }}</text><text class="available">可用 {{ batch.available_qty }}</text></view>
          <text class="hint">生产日期：{{ productionDate(batch) }}</text>
          <text class="hint">所在仓库：{{ batch.warehouse }}</text>
          <text class="hint">入库时间：{{ batch.inbound_at || '暂无记录' }}</text>
          <text class="hint">已预留 {{ batch.reserved_qty }} · 质量状态 {{ batch.quality_status || '正常' }}</text>
          <text v-if="batch.source_stock_entry_no" class="hint">入库单：{{ batch.source_stock_entry_no }}</text>
          <text v-if="batch.source_work_order_no" class="hint">生产工单：{{ batch.source_work_order_no }}</text>
          <view v-for="order in batch.related_orders || []" :key="`${batch.batch_id}:${order.order_id}`" class="related-order" @tap.stop="openRelatedOrder(order.order_no)"><text>关联代发订单 {{ order.order_no }} · 占用 {{ order.reserved_qty }}</text><text class="available">查看 ›</text></view>
        </view>
        <text v-if="!batches.length" class="empty">当前库存已变化，暂无可追溯批次</text>
      </view>
    </template>

    <view class="pull-up-brand-footer-anchor">
      <PullUpBrandFooter :revealed="pullUpBrandRevealed" />
    </view>
  </view>
</template>

<style scoped>
.page{min-height:100vh;padding:28rpx;background:#f5f7f6;box-sizing:border-box;color:#172c22}.summary-card,.section,.state-card{margin-bottom:20rpx;padding:26rpx;border:1rpx solid #dfe7e2;border-radius:18rpx;background:#fff}.summary-copy,.batch,.state-card{display:flex;flex-direction:column;gap:12rpx}.summary-head,.batch-head{display:flex;align-items:flex-start;justify-content:space-between;gap:18rpx}.summary-copy{min-width:0;flex:1}.title{font-size:34rpx;font-weight:850;overflow-wrap:anywhere}.hint,.empty{color:#68766f;font-size:23rpx;line-height:1.55}.available{flex:0 0 auto;color:#28624a;font-weight:850}.summary-grid{display:grid;grid-template-columns:1fr 1fr;gap:18rpx;margin:24rpx 0}.summary-grid .wide{grid-column:1/-1}.summary-grid text:not(.label){display:block;font-size:25rpx;line-height:1.5}.label{display:block;margin-bottom:5rpx;color:#748078;font-size:22rpx}.primary,.secondary{width:100%;min-height:76rpx;margin:0;border-radius:10rpx}.primary{background:#2b2118;color:#fff}.secondary{background:#fff;border:1rpx solid #d8d8d8}.action-row{display:grid;grid-template-columns:1fr 1fr;gap:14rpx}.section-title{display:block;margin-bottom:18rpx;font-size:30rpx;font-weight:850}.batch{padding:18rpx 0;border-top:1rpx solid #edf1ee}.batch:first-of-type{border-top:0}.batch-no{font-size:26rpx;font-weight:800}.source{display:flex;align-items:center;justify-content:space-between;gap:16rpx;padding:18rpx 0;border-top:1rpx solid #edf1ee}.source>view{display:flex;flex-direction:column;gap:8rpx}.related-order{display:flex;align-items:center;justify-content:space-between;gap:12rpx;padding:12rpx;border-radius:10rpx;background:#f7f2eb;color:#6b4d2d;font-size:22rpx}.empty{display:block;padding:28rpx 0;text-align:center}.state-card{align-items:stretch}.error-card{color:#b42318}.retry{margin-top:10rpx}
</style>
