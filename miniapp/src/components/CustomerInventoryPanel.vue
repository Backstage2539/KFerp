<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  fetchCustomerAssetInventory,
  fetchCustomerAssetInventoryLedger,
  type CustomerAssetInventory,
  type CustomerAssetInventoryLedgerEntry,
  type CustomerPendingInbound,
  type CustomerAssetInventoryScopeWarehouse,
} from '../api/customerPortal'
import { useInventoryShipPrefillStore } from '../stores/inventoryShipPrefill'
import { customerInventoryDetailPath, customerInventoryTypeOptions, customerUnit } from '../utils/customerInventory'

const props = defineProps<{ token: string; customerId: number; customerName?: string; refreshRevision?: number; readOnly?: boolean }>()
const inventoryShipPrefill = useInventoryShipPrefillStore()
const loading = ref(false)
const errorMessage = ref('')
const rows = ref<CustomerAssetInventory[]>([])
const pendingInbound = ref<CustomerPendingInbound[]>([])
const authorizedTypes = ref<string[] | undefined>()
const authorizedWarehouses = ref<CustomerAssetInventoryScopeWarehouse[]>([])
const queryInput = ref('')
const query = ref('')
const activeType = ref('')
const navigating = ref(false)
const detailKey = ref('')
const ledger = ref<CustomerAssetInventoryLedgerEntry[]>([])
const ledgerLoading = ref(false)
const ledgerError = ref('')
let loadVersion = 0
let ledgerVersion = 0

const typeOptions = computed(() => customerInventoryTypeOptions(authorizedTypes.value, rows.value))
const customerWarehouseLine = computed(() => [props.customerName, authorizedWarehouses.value.length === 1
  ? authorizedWarehouses.value[0].warehouse_name || authorizedWarehouses.value[0].warehouse_code
  : '寄存库存'].filter(Boolean).join(' · '))

const categoryLabels: Record<string, string> = {
  bagged_coffee: '袋装成品', drip_bag: '挂耳成品', finished_product: '成品',
  green_bean: '生豆原料', raw_material: '客户原料', semi_finished: '半成品原料', packaging: '包材',
}
function itemKey(item: CustomerAssetInventory): string {
  return [item.inventory_type, item.item_id, item.bom_spec_id || 0, item.bom_variant_id || 0, item.spec_g || 0].join(':')
}

function quantity(value: number, unit: string): string {
  return `${Number(value || 0).toLocaleString('zh-CN', { maximumFractionDigits: 3 })} ${customerUnit(unit)}`
}

function thumbnail(item: CustomerAssetInventory): string {
  if (item.display_category === 'bagged_coffee') return '/static/inventory/coffee-bag.jpg'
  if (item.display_category === 'semi_finished' && (item.inventory_type === 'finished_product' || item.stock_actions?.includes('pack'))) {
    return '/static/inventory/loose-roasted-beans.jpg'
  }
  return ''
}

function stockQuantity(item: CustomerAssetInventory) {
  if (item.legacy) return { label: '账面库存', qty: item.available_qty }
  if (item.stock_actions?.includes('dispatch')) return { label: '可发货', qty: item.dispatch_available_qty || 0 }
  if (item.display_category === 'bagged_coffee' || item.display_category === 'drip_bag') {
    return { label: '实物可用', qty: item.physical_available_qty ?? 0 }
  }
  const label = ['green_bean', 'semi_finished'].includes(item.display_category || item.inventory_type) ? '可加工' : '实物可用'
  return { label, qty: item.physical_available_qty ?? item.available_qty }
}

async function load() {
  const version = ++loadVersion
  loading.value = true
  errorMessage.value = ''
  try {
    const result = await fetchCustomerAssetInventory(props.token, activeType.value, query.value)
    if (version !== loadVersion) return
    authorizedTypes.value = result.inventory_types
    authorizedWarehouses.value = result.warehouses || []
    rows.value = result.rows || []
    pendingInbound.value = result.pending_inbound || []
    if (detailKey.value && !rows.value.some(row => itemKey(row) === detailKey.value)) {
      ledgerVersion++
      detailKey.value = ''
    }
  } catch (error) {
    if (version !== loadVersion) return
    rows.value = []
    pendingInbound.value = []
    detailKey.value = ''
    errorMessage.value = error instanceof Error ? error.message : '库存加载失败'
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

async function selectType(key: string) {
  if (activeType.value === key) return
  activeType.value = key
  await load()
}

async function applySearch() {
  query.value = queryInput.value.trim()
  await load()
}

async function openInventoryDetail(item: CustomerAssetInventory) {
  const version = ++ledgerVersion
  const key = itemKey(item)
  const closing = detailKey.value === key
  detailKey.value = closing ? '' : key
  ledger.value = []
  ledgerError.value = ''
  ledgerLoading.value = !closing
  if (closing) return
  try {
    const result = await fetchCustomerAssetInventoryLedger(props.token, item)
    if (version === ledgerVersion) ledger.value = result.rows || []
  } catch (error) {
    if (version === ledgerVersion) ledgerError.value = error instanceof Error ? error.message : '库存流水加载失败'
  } finally {
    if (version === ledgerVersion) ledgerLoading.value = false
  }
}

function goTo(url: string, clear?: () => void) {
  if (navigating.value) return
  navigating.value = true
  uni.navigateTo({
    url,
    fail: () => {
      clear?.()
      uni.showToast({ title: '页面打开失败，请重试', icon: 'none' })
    },
    complete: () => { navigating.value = false },
  })
}

function reserveInbound(item: CustomerPendingInbound) {
  if (navigating.value || props.readOnly || !props.customerId || !item.can_reserve_dispatch) return
  inventoryShipPrefill.stage(props.customerId, {
    product_id: item.product_id, bom_spec_id: item.bom_spec_id, bom_variant_id: item.bom_variant_id,
    spec_g: item.spec_g, inventory_unit: item.unit, product_name: item.item_name, spec_label: item.spec,
    source_entitlement_id: item.entitlement_id, order_no: item.order_no, available_qty: item.orderable_qty,
  })
  goTo('/pages/service/service?key=directShip&fulfillment_mode=stock&reserve_inbound=1', () => inventoryShipPrefill.clear())
}

function shipFromStock(item: CustomerAssetInventory) {
  if (navigating.value || !item.stock_actions?.includes('dispatch') || props.readOnly || !props.customerId) return
  inventoryShipPrefill.stage(props.customerId, {
    product_id: Number(item.product_id || 0),
    bom_spec_id: item.bom_spec_id,
    bom_variant_id: item.bom_variant_id,
    spec_g: Number(item.spec_g || 0),
    inventory_unit: item.unit,
    product_name: item.item_name,
    spec_label: item.spec || '',
    available_qty: Number(item.dispatch_available_qty || 0),
    image_url: thumbnail(item) || undefined,
  })
  goTo('/pages/service/service?key=directShip&fulfillment_mode=stock&inventory_dispatch=1', () => inventoryShipPrefill.clear())
}

onMounted(() => { void load() })
watch(() => props.refreshRevision, () => { if (props.token && props.customerId) void load() })
onBeforeUnmount(() => { loadVersion++; ledgerVersion++ })
</script>

<template>
  <view class="stock-workspace">
    <text v-if="customerWarehouseLine" class="warehouse-line">{{ customerWarehouseLine }}</text>
    <view class="search-row">
      <input v-model="queryInput" class="search" placeholder="搜索名称、编码或规格" confirm-type="search" @confirm="applySearch" />
      <button class="search-button" @tap="applySearch">查询</button>
    </view>
    <scroll-view class="type-tabs" scroll-x>
      <view class="type-tab-row">
        <button v-for="option in typeOptions" :key="option.key || 'all'" class="type-tab"
          :class="{ active: activeType === option.key }" @tap="selectType(option.key)">{{ option.label }}</button>
      </view>
    </scroll-view>

    <text v-if="errorMessage" class="error">{{ errorMessage }}</text>
    <text v-if="loading && !rows.length" class="hint empty-state">库存加载中...</text>
    <text v-if="rows.length" class="section-label">实物库存</text>
    <view v-for="item in rows" :key="itemKey(item)" class="stock-card">
      <view class="inventory-main" @tap="openInventoryDetail(item)">
        <image v-if="thumbnail(item)" :src="thumbnail(item)" class="thumb" mode="aspectFit" />
        <view class="product-copy">
          <text class="category" :class="{ material: ['semi_finished','green_bean'].includes(item.display_category || item.inventory_type) }">{{ categoryLabels[item.display_category || item.inventory_type] }}</text>
          <text class="product-name">{{ item.item_name }}</text>
          <text v-if="item.spec && item.spec !== item.item_name" class="hint">{{ item.spec }}</text>
        </view>
        <text class="chevron">{{ detailKey === itemKey(item) ? '⌄' : '›' }}</text>
      </view>
      <view class="stock-balance">
        <text>{{ stockQuantity(item).label }}</text>
        <text class="stock-qty">{{ quantity(stockQuantity(item).qty, item.unit) }}</text>
      </view>
      <view v-if="!readOnly && item.stock_actions?.includes('dispatch')" class="stock-actions">
        <button class="stock-action main" :disabled="navigating || loading" @tap="shipFromStock(item)">寄给收件人</button>
      </view>
      <view v-if="detailKey === itemKey(item)" class="stock-details">
        <view class="detail-summary"><text>总库存 {{ quantity(item.total_qty, item.unit) }}</text><text>已占用 {{ quantity(item.occupied_qty, item.unit) }}</text><text>生产中 {{ quantity(item.in_production_qty, item.unit) }}</text></view>
        <view v-for="warehouse in item.warehouses" :key="warehouse.warehouse_code" class="detail-row">
          <text>{{ warehouse.warehouse_name || warehouse.warehouse_code }}</text><text>实物 {{ quantity(warehouse.total_qty ?? warehouse.available_qty + warehouse.occupied_qty, item.unit) }} · 可用 {{ quantity(warehouse.available_qty, item.unit) }}</text>
        </view>
        <text class="section-label">批次</text>
        <view v-for="batch in item.batches" :key="`${batch.batch_id}:${batch.warehouse_code}`" class="detail-row">
          <text>{{ batch.batch_no }}</text><text>{{ quantity(batch.total_qty, item.unit) }}</text>
        </view>
        <text v-if="!item.batches?.length" class="hint">暂无批次记录</text>
        <text class="section-label">库存流水</text>
        <text v-if="ledgerLoading" class="hint">流水加载中...</text>
        <text v-else-if="ledgerError" class="error">{{ ledgerError }}</text>
        <text v-else-if="!ledger.length" class="hint">暂无流水</text>
        <view v-for="entry in ledger" :key="entry.id" class="detail-row">
          <text>{{ entry.occurred_at }} · 单号 {{ entry.source_no || '未记录' }}{{ entry.batch_no ? ' · 批次 ' + entry.batch_no : '' }}</text>
          <text>{{ entry.quantity_delta > 0 ? '+' : '' }}{{ quantity(entry.quantity_delta, entry.unit) }} · 结存 {{ entry.balance_after == null ? '未记录' : quantity(entry.balance_after, entry.unit) }}</text>
        </view>
        <button v-if="item.product_id && (item.bom_spec_id || item.spec_g)" class="stock-action quiet"
          @tap="goTo(customerInventoryDetailPath({ ...item, product_id: item.product_id, spec_g: item.spec_g || 0, inventory_unit: item.unit }))">查看生产及关联单据 ›</button>
      </view>
    </view>
    <text v-if="pendingInbound.length" class="section-label">已购待入库</text>
    <view v-for="item in pendingInbound" :key="item.entitlement_id" class="stock-card">
      <text class="product-name">{{ item.item_name }} · {{ item.spec }}</text>
      <text class="hint">{{ item.order_no }} · {{ item.warehouse_name || item.warehouse_code }}</text>
      <text>已购待入库 {{ quantity(item.pending_inbound_qty, item.unit) }} · 已预订 {{ quantity(item.pending_reserved_qty, item.unit) }}</text>
      <text>可预订余量 {{ quantity(item.available_to_reserve_qty, item.unit) }} · 可新下代发量 {{ quantity(item.orderable_qty, item.unit) }}</text>
      <button v-if="!readOnly && item.can_reserve_dispatch" class="stock-action main" :disabled="loading || navigating" @tap="reserveInbound(item)">预订代发</button>
    </view>
    <text v-if="!loading && !rows.length && !pendingInbound.length && !errorMessage" class="hint empty-state">{{ query ? '没有找到匹配库存' : '当前分类暂无库存' }}</text>
  </view>
</template>

<style scoped>
.stock-workspace,.product-copy,.stock-details { display:flex;flex-direction:column;gap:16rpx; }
.warehouse-line { color:#6a5e56;font-size:26rpx;margin:0 6rpx 4rpx; }
.search-row,.inventory-main,.stock-balance,.stock-actions,.detail-row { display:flex;align-items:center;gap:18rpx; }
.search { min-width:0;flex:1;min-height:76rpx;padding:0 24rpx;border-radius:18rpx;background:#eae5df;font-size:26rpx; }
.search-button,.type-tab { width:auto;min-height:64rpx;margin:0;padding:0 22rpx;border-radius:14rpx;background:#fff;color:#573827;font-size:24rpx; }
.type-tabs { width:100%;white-space:nowrap; }
.type-tab-row { display:inline-flex;gap:12rpx; }
.type-tab { min-height:58rpx;border-radius:999rpx; }
.type-tab.active { background:#573827;color:#fff; }
.stock-card { padding:26rpx;background:#fff;border:1rpx solid #eee7df;border-radius:24rpx;color:#261f1a; }
.inventory-main { min-height:104rpx; }
.thumb { flex:0 0 136rpx;width:136rpx;height:136rpx; }
.product-copy { flex:1;min-width:0;gap:7rpx; }
.category { align-self:flex-start;padding:4rpx 12rpx;border-radius:10rpx;background:#eaf3e2;color:#35622a;font-size:21rpx;font-weight:650; }
.category.material { background:#f6eadb;color:#704a2f; }
.product-name { font-size:32rpx;line-height:1.25;font-weight:750;word-break:break-all; }
.hint { color:#645d57;font-size:24rpx;line-height:1.5; }
.chevron { color:#74675e;font-size:38rpx; }
.stock-balance { justify-content:space-between;margin-top:18rpx;padding-top:16rpx;border-top:1rpx solid #eee7df;font-size:27rpx; }
.stock-qty { white-space:nowrap;color:#285e20;font-size:39rpx;font-weight:800; }
.stock-actions { margin-top:16rpx; }
.stock-action { flex:1;min-width:0;min-height:76rpx;margin:0;padding:0 14rpx;border:1rpx solid #6e4430;border-radius:15rpx;background:#fff;color:#573827;font-size:27rpx;font-weight:700; }
.stock-action.main { background:#5a3523;color:#fff; }
.stock-action.quiet { border-color:transparent; }
.stock-action[disabled] { opacity:.55; }
.stock-details { margin-top:22rpx;padding-top:20rpx;border-top:1rpx solid #eee7df;font-size:24rpx; }
.detail-summary { display:flex;flex-wrap:wrap;gap:12rpx 20rpx; }
.detail-row { justify-content:space-between; }
.detail-row text:first-child { min-width:0;overflow-wrap:anywhere; }
.detail-row text:last-child { flex-shrink:0; }
.section-label { font-weight:700; }
.empty-state { display:block;text-align:center;padding:32rpx 0; }
.error { display:block;color:#ab3126;font-size:24rpx; }
</style>
