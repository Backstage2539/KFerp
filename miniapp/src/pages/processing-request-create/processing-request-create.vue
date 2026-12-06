<script setup lang="ts">
import { onLoad, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { ref } from 'vue'
import CustomerProcessingPanel from '../../components/CustomerProcessingPanel.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useProcessingPrefillStore } from '../../stores/processingPrefill'
import { useSessionStore } from '../../stores/session'
import { processingStockLabels, type ProcessingStockPrefill } from '../../utils/processingStockRoute'
import type { ProcessingPrefillItem } from '../../utils/customerInventory'
import { parseWorkOrderProductPrefill, type WorkOrderProductPrefill } from '../../utils/workOrderTypes'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'

const session = useSessionStore()
const prefill = useProcessingPrefillStore()
const items = ref<ProcessingPrefillItem[]>([])
const stockSource = ref<ProcessingStockPrefill | null>(null)
const productPrefill = ref<WorkOrderProductPrefill | null>(null)
const invalidProduct = ref(false)
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()

onLoad((query) => {
  if (query && ('product_id' in query || 'bom_spec_id' in query || 'work_order_type_id' in query)) {
    productPrefill.value = parseWorkOrderProductPrefill(query)
    invalidProduct.value = !productPrefill.value
    return
  }
  stockSource.value = prefill.consumeSource(session.currentCustomerID)
  if (stockSource.value) {
    uni.setNavigationBarTitle({ title: processingStockLabels[stockSource.value.action] })
  } else {
    items.value = prefill.consume(session.currentCustomerID)
  }
})
onShow(() => { void refreshMiniappShareMenu() })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
</script>

<template>
  <view class="page pull-up-brand-page" @touchstart="handlePullUpBrandTouchStart" @touchmove="handlePullUpBrandTouchMove" @touchend="handlePullUpBrandTouchEnd" @touchcancel="handlePullUpBrandTouchCancel">
    <EnvironmentBadge />
    <text v-if="invalidProduct">商品或规格信息不完整，请返回商品列表。</text>
    <CustomerProcessingPanel v-else :key="session.currentCustomerID" :token="session.token" :customer-id="session.currentCustomerID" :prefill-items="items" :stock-source="stockSource" :product-prefill="productPrefill" standalone />
    <view class="pull-up-brand-footer-anchor"><PullUpBrandFooter :revealed="pullUpBrandRevealed" /></view>
  </view>
</template>

<style scoped>
.page{min-height:100vh;padding:26rpx;box-sizing:border-box;background:#f7f9fb;color:#2b2118}.customer-card{display:flex;flex-direction:column;gap:8rpx;padding:28rpx;margin-bottom:20rpx;border-radius:22rpx;background:linear-gradient(135deg,#2b2118,#75502f);color:#fff8eb}.eyebrow{font-size:22rpx;font-weight:800;opacity:.8}.customer-name{font-size:38rpx;font-weight:900}.hint{font-size:23rpx;opacity:.8}
</style>
