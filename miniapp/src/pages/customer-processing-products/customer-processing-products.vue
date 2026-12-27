<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { fetchCustomerAssetInventory, fetchWorkOrderTypes, type CustomerAssetInventory } from '../../api/customerPortal'
import MainTabBar from '../../components/MainTabBar.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useProcessingProductStartStore } from '../../stores/processingProductStart'
import { useInventoryShipPrefillStore } from '../../stores/inventoryShipPrefill'
import { useSessionStore } from '../../stores/session'
import { customerDestinationURL } from '../../utils/customerNavigation'
import { groupWorkOrderProducts, isWorkOrderProduct, workOrderProductPath, type WorkOrderProduct } from '../../utils/workOrderTypes'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'

const session = useSessionStore()
const shipPrefill = useInventoryShipPrefillStore()
const processingStart = useProcessingProductStartStore()
const products = ref<WorkOrderProduct[]>([])
const stock = ref<CustomerAssetInventory[]>([])
const loadedCustomerID = ref(0)
const productGroups = computed(() => loadedCustomerID.value === session.currentCustomerID ? groupWorkOrderProducts(products.value.filter(item=>canShip.value || !item.roast_downstream)) : [])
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
  const current = () => version === loadRevision && token === session.token && currentCustomerID === session.currentCustomerID && canAccess.value
  try {
    const [catalog, inventory] = await Promise.all([
      fetchWorkOrderTypes(token),
      canShip.value ? fetchCustomerAssetInventory(token, 'finished_product').catch(() => null) : null,
    ])
    if (!current()) return
    products.value = (catalog.rows || []).filter(isWorkOrderProduct)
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

function produce(group: WorkOrderProduct[]) {
  const product = group.find(item => !item.roast_downstream)
  if (!product || !readyToOpen(product)) return
  processingStart.stage(session.currentCustomerID, { typeID: product.id, versionID: product.version_id, productID: product.product_id, specID: product.bom_spec_id })
  navigate(workOrderProductPath(product), () => processingStart.clear())
}

function shippableStock(product: WorkOrderProduct) {
  return stock.value.find(item => item.product_id === product.product_id && item.bom_spec_id === product.bom_spec_id &&
    item.stock_actions?.includes('dispatch'))
}

function ship(product: WorkOrderProduct) {
  if (!readyToOpen(product) || !canShip.value) return
  const inventory = shippableStock(product)
  shipPrefill.stage(session.currentCustomerID, {
    product_id: product.product_id,
    bom_spec_id: product.bom_spec_id,
    bom_variant_id: inventory?.bom_variant_id || product.bom_variant_id,
    product_name: product.product_name || product.name,
    spec_label: product.spec_name || '',
    inventory_unit: product.output_unit,
    spec_g: product.output_grams,
    available_qty: Number(inventory?.dispatch_available_qty || 0),
  })
  navigate(customerDestinationURL('directShip', { fulfillment_mode: 'stock', inventory_dispatch: true }), () => shipPrefill.clear())
}

function shipGroup(group: WorkOrderProduct[]) {
  if (group.length === 1) return ship(group[0])
  uni.showActionSheet({
    itemList: group.map(item => item.spec_name || item.output_unit),
    success: result => { const item = group[result.tapIndex]; if (item) ship(item) },
  })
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
      <view v-for="group in productGroups" :key="group[0].product_id" class="product-card">
        <view class="product-heading">
          <text class="name">{{ group[0].product_name || group[0].name }}</text>
          <text class="hint">{{ group.length === 1 ? (group[0].spec_name || group[0].output_unit) : `共 ${group.length} 个规格` }}</text>
        </view>
        <text v-if="group.length === 1 && canShip && shippableStock(group[0])" class="balance">可发货 {{ shippableStock(group[0])?.dispatch_available_qty }} {{ group[0].output_unit }}</text>
        <view class="actions">
          <button v-if="group.some(item => !item.roast_downstream)" class="produce" :disabled="navigating" @tap="produce(group)">生产</button>
          <button v-if="canShip" class="ship" :disabled="navigating" @tap="shipGroup(group)">发货</button>
        </view>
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
.actions { display: flex; gap: 18rpx; }
.actions button { flex: 1; margin: 0; border-radius: 12rpx; font-size: 30rpx; }
.actions button::after { border: 0; }
.produce { color: #fff; background: #278456; }
.ship { background: #edf6f0; color: #245c40; }
</style>
