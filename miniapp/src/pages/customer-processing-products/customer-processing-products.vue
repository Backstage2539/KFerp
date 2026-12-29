<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { fetchCustomerAssetInventory, fetchDirectShipCatalog, fetchWorkOrderTypes, type CustomerAssetInventory, type EmployeeOrderProductSpec } from '../../api/customerPortal'
import MainTabBar from '../../components/MainTabBar.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useProcessingProductStartStore } from '../../stores/processingProductStart'
import { useInventoryShipPrefillStore } from '../../stores/inventoryShipPrefill'
import { useSessionStore } from '../../stores/session'
import { stockReservableQuantity } from '../../utils/directShipScenario'
import { customerUnit } from '../../utils/customerInventory'
import { customerDestinationURL } from '../../utils/customerNavigation'
import { groupWorkOrderProducts, isWorkOrderProduct, workOrderProductPath, type WorkOrderProduct } from '../../utils/workOrderTypes'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'

const session = useSessionStore()
const shipPrefill = useInventoryShipPrefillStore()
const processingStart = useProcessingProductStartStore()
const products = ref<WorkOrderProduct[]>([])
const stock = ref<CustomerAssetInventory[]>([])
const pendingSpecs = ref<EmployeeOrderProductSpec[]>([])
const stockFailed = ref(false)
const pendingFailed = ref(false)
const pendingLoading = ref(false)
const loadedCustomerID = ref(0)
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const loading = ref(false)
const error = ref('')
const navigating = ref(false)
const canAccess = computed(() => !session.isReadOnlyPreview && session.capabilities.some(capability => capability.enabled && capability.code === 'processing'))
const canShip = computed(() => canAccess.value && session.fulfillmentModes.includes('stock') &&
  session.capabilities.some(capability => capability.enabled && capability.code === 'direct_ship'))
let loadRevision = 0

async function load() {
  const version = ++loadRevision
  const { token, currentCustomerID } = session
  if (!token || !currentCustomerID || !canAccess.value) return
  loading.value = true
  error.value = ''
  loadedCustomerID.value = 0
  products.value = []
  stock.value = []
  pendingSpecs.value = []
  stockFailed.value = false
  pendingFailed.value = false
  pendingLoading.value = canShip.value
  const current = () => version === loadRevision && token === session.token && currentCustomerID === session.currentCustomerID && canAccess.value
  // Pending supply can arrive after the product cards. A slow catalogue
  // must not block a physical dispatch or the start of a production request.
  if (canShip.value) {
    void fetchDirectShipCatalog(token, 'stock').then(catalog => {
      if (!current() || !canShip.value) return
      if (catalog.current_customer_id !== currentCustomerID || catalog.fulfillment_mode !== 'stock') {
        pendingFailed.value = true
        return
      }
      pendingSpecs.value = catalog.product_families.flatMap(family => family.specs || [])
    }).catch(() => {
      if (current()) pendingFailed.value = true
    }).finally(() => {
      if (current()) pendingLoading.value = false
    })
  }
  try {
    const [catalog, inventory] = await Promise.all([
      fetchWorkOrderTypes(token),
      canShip.value ? fetchCustomerAssetInventory(token, 'finished_product').catch(() => null) : null,
    ])
    if (!current()) return
    products.value = (catalog.rows || []).filter(isWorkOrderProduct)
    stockFailed.value = canShip.value && !inventory
    stock.value = inventory?.rows || []
    loadedCustomerID.value = currentCustomerID
  } catch (failure) {
    if (current()) error.value = failure instanceof Error ? failure.message : '商品加载失败'
  } finally {
    if (version === loadRevision) loading.value = false
  }
}

function readyToOpen(product: WorkOrderProduct): boolean {
  return canAccess.value && loadedCustomerID.value === session.currentCustomerID && !loading.value && !navigating.value && products.value.some(item => item === product)
}

function navigate(url: string, clear?: () => void) {
  navigating.value = true
  uni.navigateTo({
    url,
    fail: () => { clear?.(); uni.showToast({ title: '页面打开失败，请重试', icon: 'none' }) },
    complete: () => { navigating.value = false },
  })
}

function produce(product: WorkOrderProduct) {
  if ((product.roast_downstream && !product.dynamic_processing) || !readyToOpen(product)) return
  processingStart.stage(session.currentCustomerID, { typeID: product.id, versionID: product.version_id, productID: product.product_id, specID: product.bom_spec_id })
  navigate(workOrderProductPath(product), () => processingStart.clear())
}

function sameSpec(product: WorkOrderProduct, item: CustomerAssetInventory | EmployeeOrderProductSpec) {
  const productID = 'sku_id' in item ? item.sku_id || item.product_id : item.product_id
  return productID === product.product_id && item.bom_spec_id === product.bom_spec_id &&
    (item.bom_variant_id || 0) === (product.bom_variant_id || 0)
}

function supplyFor(product: WorkOrderProduct) {
  const inventory = stock.value.find(item => sameSpec(product, item) && item.stock_actions?.includes('dispatch'))
  const pending = stockReservableQuantity(pendingSpecs.value.find(item => sameSpec(product, item)))
  return {
    product, inventory, physical: Math.max(0, Number(inventory?.dispatch_available_qty || 0)),
    pending,
  }
}

const productGroups = computed(() => {
  if (loadedCustomerID.value !== session.currentCustomerID) return []
  const visible = products.value.filter(item => canShip.value || item.dynamic_processing || !item.roast_downstream)
  return groupWorkOrderProducts(visible).map(group => {
    const rows = group.map(supplyFor)
    return {
      first: group[0], rows,
      hasPending: rows.some(row => row.pending > 0),
      hasEmpty: rows.some(row => !row.physical),
    }
  })
})

function ship(product: WorkOrderProduct) {
  if (!readyToOpen(product) || !canShip.value || stockFailed.value) return
  const { inventory, physical } = supplyFor(product)
  if (!inventory || !(physical > 0)) return
  shipPrefill.stage(session.currentCustomerID, {
    product_id: product.product_id,
    bom_spec_id: product.bom_spec_id,
    bom_variant_id: inventory.bom_variant_id || product.bom_variant_id,
    product_name: product.product_name || product.name,
    spec_label: product.spec_name || '',
    inventory_unit: product.output_unit,
    spec_g: product.output_grams,
    available_qty: physical,
  })
  navigate(customerDestinationURL('directShip', { fulfillment_mode: 'stock', inventory_dispatch: true }), () => shipPrefill.clear())
}

function openSupplyPage(product: WorkOrderProduct, reserve: boolean) {
  if (!readyToOpen(product) || !canShip.value) return
  navigate(reserve ? customerDestinationURL('directShip', { fulfillment_mode: 'stock' }) : customerDestinationURL('processing'))
}

onShow(() => { void load(); void refreshMiniappShareMenu() })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onBeforeUnmount(() => { loadRevision++ })
</script>

<template>
  <view class="page pull-up-brand-page" @touchstart="handlePullUpBrandTouchStart" @touchmove="handlePullUpBrandTouchMove" @touchend="handlePullUpBrandTouchEnd" @touchcancel="handlePullUpBrandTouchCancel">
    <EnvironmentBadge />
    <MainTabBar v-if="session.isCustomerPreview" banner-only />
    <view class="heading">
      <text>代加工工单</text>
    </view>
    <text v-if="!canAccess" class="state">当前客户未开通代加工</text>
    <text v-else-if="loading" class="state">正在加载商品…</text>
    <view v-else-if="error" class="state">
      <text>{{ error }}</text>
      <button size="mini" @tap="load">重新加载</button>
    </view>
    <text v-else-if="!productGroups.length" class="state">暂无可生产的商品</text>
    <template v-else>
      <view v-if="canShip && (stockFailed || pendingFailed)" class="state">
        <text>{{ stockFailed ? '现货库存加载失败，暂不能发货。' : '预订数量加载失败，仍可按现货发货。' }}</text>
        <button size="mini" @tap="load">重新加载库存</button>
      </view>
      <text v-if="canShip && pendingLoading" class="hint">正在核对可预订数量…</text>
      <view v-for="group in productGroups" :key="group.first.product_id" class="product-card">
        <view class="product-heading">
          <text class="name">{{ group.first.product_name || group.first.name }}</text>
          <text v-if="group.rows.length > 1" class="hint">共 {{ group.rows.length }} 个规格</text>
        </view>
        <view v-for="row in group.rows" :key="row.product.id" class="spec-row">
          <view class="spec-info">
            <text>{{ row.product.spec_name || row.product.output_unit }}</text>
            <text v-if="canShip && !stockFailed" :class="row.physical > 0 ? 'balance' : 'hint'">可发货 {{ row.physical }} {{ customerUnit(row.product.output_unit) }}</text>
            <text v-if="canShip && row.pending > 0" class="hint">可预订 {{ row.pending }} {{ customerUnit(row.product.output_unit) }}</text>
          </view>
          <view class="actions">
            <button v-if="row.product.dynamic_processing || !row.product.roast_downstream" class="produce" :disabled="navigating" @tap="produce(row.product)">生产</button>
            <button v-if="canShip && !stockFailed && row.physical > 0" class="ship" :disabled="navigating" @tap="ship(row.product)">发货</button>
          </view>
        </view>
        <template v-if="canShip">
          <view v-if="group.hasPending" class="next-step">
            <text>待入库商品可在一件代发中预订，入库后发货。</text>
            <button class="link" :disabled="navigating" @tap="openSupplyPage(group.first, true)">去一件代发</button>
          </view>
          <view v-else-if="!stockFailed && !pendingLoading && group.hasEmpty" class="next-step">
            <text>无现货的规格可先安排生产，已有工单可查看进度。</text>
            <button class="link" :disabled="navigating" @tap="openSupplyPage(group.first, false)">工单记录</button>
          </view>
        </template>
      </view>
    </template>
    <view class="pull-up-brand-footer-anchor"><PullUpBrandFooter :revealed="pullUpBrandRevealed" /></view>
  </view>
</template>

<style scoped>
.page {
  min-height: 100vh;
  box-sizing: border-box;
  padding: 28rpx;
  background: #f7f9fb;
  color: #142033;
}
.heading, .product-heading, .product-card, .state {
  display: flex;
  flex-direction: column;
  gap: 12rpx;
}
.heading { font-size: 40rpx; font-weight: 700; margin: 10rpx 0 24rpx; }
.hint { font-size: 25rpx; color: #5c6975; }
.product-card, .state {
  background: #fff;
  border: 1rpx solid #e1e7ee;
  border-radius: 18rpx;
  margin-bottom: 18rpx;
  padding: 25rpx;
}
.product-card { gap: 20rpx; }
.name { font-size: 34rpx; font-weight: 700; }
.balance { font-weight: 600; color: #216344; }
.spec-row,.next-step { display:flex; align-items:center; gap:14rpx; justify-content:space-between; border-top:1rpx solid #edf1f5; padding-top:18rpx; }
.spec-info { flex:1; min-width:0; overflow-wrap:anywhere; display:flex; flex-direction:column; gap:6rpx; font-size:28rpx; }
.next-step { color:#526477; line-height:1.55; font-size:25rpx; }
.link { flex:none; margin:0; padding:0 6rpx; background:transparent; font-size:26rpx; color:#216344; font-weight:600; }
.link::after { border:none; }
.actions { display: flex; flex:none; gap:12rpx; }
.actions button { flex: none; margin: 0; padding:0 24rpx; border-radius:12rpx; font-size:28rpx; line-height:80rpx; }
.actions button::after { border: 0; }
.produce { color: #fff; background: #278456; }
.ship { background: #edf6f0; color: #245c40; }
</style>
