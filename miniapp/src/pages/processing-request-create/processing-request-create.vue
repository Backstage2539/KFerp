<script setup lang="ts">
import { onLoad, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { computed, onBeforeUnmount, ref } from 'vue'
import { fetchWorkOrderTypes } from '../../api/customerPortal'
import CustomerRoastOrder from '../../components/CustomerRoastOrder.vue'
import CustomerWorkOrderForm from '../../components/CustomerWorkOrderForm.vue'
import MainTabBar from '../../components/MainTabBar.vue'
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
const specifications = ref<WorkOrderProduct[]>([])
const byRoast = ref(false)
const roastOnly = computed(() => specifications.value.every(row => row.roast_required && !row.dynamic_processing))
const roastProducts = computed(() => specifications.value.filter(row => row.roast_required))
const useRoast = computed(() => roastOnly.value || (!!product.value?.roast_required && (!product.value.dynamic_processing || byRoast.value)))
const formBusy = ref(false)
const submitted = ref(false)
const loading = ref(true)
const loadError = ref('')
const redirected = ref(false)
const showFees = computed(() => session.capabilities.some(cap => cap.enabled && cap.code === 'settlement'))
const mayProduce = computed(() => !!session.token && !!session.currentCustomerID && !session.isReadOnlyPreview &&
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
    const available = (rows || []).filter(isWorkOrderProduct).filter(row => row.dynamic_processing || !row.roast_downstream)
    const requestedProduct = available.find(item => sameWorkOrderProduct(item, prefill))
    specifications.value = available.filter(item => item.product_id === prefill.productID)
    if (!requestedProduct) openProductList()
    else product.value = specifications.value.length === 1 ? requestedProduct : null
  } catch (error) {
    if (active) loadError.value = error instanceof Error ? error.message : '商品加载失败'
  } finally { if (active) loading.value = false }
}

function selectSpecification(event: { detail: { value: string | number } }) {
  if (formBusy.value || submitted.value) return
  const selected = specifications.value[Number(event.detail.value)]
  if (selected) { byRoast.value = false; product.value = selected }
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
    <MainTabBar v-if="session.isCustomerPreview" banner-only />
    <text v-if="loading" class="state">正在核对商品…</text>
    <view v-else-if="loadError" class="state">
      <text>{{ loadError }}</text>
      <button size="mini" @tap="load">重试</button>
    </view>
    <template v-else-if="specifications.length && mayProduce && requestCustomer === session.currentCustomerID">
      <view v-if="!roastOnly && specifications.length > 1 && !submitted" class="specification">
        <text>生产规格</text>
        <picker :range="specifications.map(item => item.spec_name || item.output_unit)" :disabled="formBusy" @change="selectSpecification">
          <view class="spec-picker">{{ product ? (product.spec_name || product.output_unit) : '请选择规格' }} ▾</view>
        </picker>
      </view>
      <view v-if="product?.dynamic_processing && product.roast_required && !submitted" class="method">
        <button :class="{ chosen: !byRoast }" :disabled="formBusy" @tap="byRoast=false">按成品目标</button>
        <button :class="{ chosen: byRoast }" :disabled="formBusy" @tap="byRoast=true">按烘焙批次</button>
      </view>
      <CustomerRoastOrder v-if="useRoast" :key="roastOnly ? 0 : product?.id" :token="session.token"
        :products="roastOnly || !product || byRoast ? roastProducts : [product]" :show-fees="showFees"
        @busy="formBusy = $event" @submitted="submitted = true" />
      <CustomerWorkOrderForm v-else-if="product" :token="session.token" :product="product" :show-fees="showFees" @busy="formBusy = $event" @submitted="submitted = true" />
    </template>
    <view v-else-if="redirected" class="state">
      <text>请从代加工工单选择要生产的商品。</text>
      <button size="mini" @tap="openProductList">返回代加工工单</button>
    </view>
    <view class="pull-up-brand-footer-anchor"><PullUpBrandFooter :revealed="pullUpBrandRevealed" /></view>
  </view>
</template>

<style scoped>
.method{display:flex;padding:8rpx;gap:8rpx;background:#e9efeb;border-radius:18rpx}
.method button{flex:1;color:#43554e;font-size:26rpx;background:transparent}
.method button::after{border:none}
.method .chosen{color:white;background:#205844}
.page { min-height: 100vh; padding: 26rpx; box-sizing: border-box; background: #f7f9fb; color: #142033; }
.state { display: flex; flex-direction: column; gap: 16rpx; padding: 24rpx; }
.specification { display:flex; flex-direction:column; gap:14rpx; background:white; padding:24rpx; margin-bottom:16rpx; border-radius:18rpx; }
.spec-picker { border:2rpx solid #e1e7ee; border-radius:12rpx; padding:20rpx; }
</style>
