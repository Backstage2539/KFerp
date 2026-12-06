<script setup lang="ts">
import { onLoad, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { computed, onBeforeUnmount, ref } from 'vue'
import { fetchWorkOrderTypes } from '../../api/customerPortal'
import CustomerWorkOrderForm from '../../components/CustomerWorkOrderForm.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useProcessingProductStartStore } from '../../stores/processingProductStart'
import { useSessionStore } from '../../stores/session'
import { customerDestinationURL } from '../../utils/customerNavigation'
import { isWorkOrderProduct, parseWorkOrderProductPrefill, sameWorkOrderProduct, type WorkOrderProduct, type WorkOrderProductPrefill } from '../../utils/workOrderTypes'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'

const session = useSessionStore()
const start = useProcessingProductStartStore()
const product = ref<WorkOrderProduct | null>(null)
const loading = ref(true)
const loadError = ref('')
const redirected = ref(false)
const showFees = computed(() => session.capabilities.some(cap => cap.enabled && cap.code === 'settlement'))
const mayProduce = computed(() => !!session.token && !!session.currentCustomerID && !session.isCustomerPreview &&
  session.capabilities.some(cap => cap.enabled && cap.code === 'processing'))
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
let active = true
let requested: WorkOrderProductPrefill | null = null
let requestCustomer = 0

function openProductList() {
  redirected.value = true
  loading.value = false
  product.value = null
  uni.redirectTo({ url: customerDestinationURL('processingProducts') })
}

async function load() {
  const prefill = requested
  if (!prefill || !mayProduce.value || session.currentCustomerID !== requestCustomer) {
    openProductList()
    return
  }
  const token = session.token
  loading.value = true
  loadError.value = ''
  try {
    const { rows } = await fetchWorkOrderTypes(token)
    if (!active) return
    if (token !== session.token || !mayProduce.value || requestCustomer !== session.currentCustomerID) {
      openProductList()
      return
    }
    product.value = (rows || []).filter(isWorkOrderProduct).find(item => sameWorkOrderProduct(item, prefill)) || null
    if (!product.value) openProductList()
  } catch (error) {
    if (active) loadError.value = error instanceof Error ? error.message : '商品加载失败'
  } finally { if (active) loading.value = false }
}

onLoad(query => {
  requestCustomer = session.currentCustomerID
  requested = parseWorkOrderProductPrefill(query)
  if (!start.consume(requestCustomer, requested)) requested = null
  void load()
})
onShow(() => { void refreshMiniappShareMenu() })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onBeforeUnmount(() => { active = false })
</script>

<template>
  <view class="page pull-up-brand-page" @touchstart="handlePullUpBrandTouchStart" @touchmove="handlePullUpBrandTouchMove" @touchend="handlePullUpBrandTouchEnd" @touchcancel="handlePullUpBrandTouchCancel">
    <EnvironmentBadge />
    <text v-if="loading" class="state">正在核对商品…</text>
    <view v-else-if="loadError" class="state">
      <text>{{ loadError }}</text>
      <button size="mini" @tap="load">重试</button>
    </view>
    <CustomerWorkOrderForm v-else-if="product && mayProduce && requestCustomer === session.currentCustomerID" :token="session.token" :product="product" :show-fees="showFees" />
    <view v-else-if="redirected" class="state">
      <text>请从代加工商品选择要生产的商品。</text>
      <button size="mini" @tap="openProductList">返回代加工商品</button>
    </view>
    <view class="pull-up-brand-footer-anchor"><PullUpBrandFooter :revealed="pullUpBrandRevealed" /></view>
  </view>
</template>

<style scoped>
.page { min-height: 100vh; padding: 26rpx; box-sizing: border-box; background: #f7f9fb; color: #142033; }
.state { display: flex; flex-direction: column; gap: 16rpx; padding: 24rpx; }
</style>
