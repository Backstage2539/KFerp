<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { EmployeeOrderProductFamily, EmployeeOrderProductSpec } from '../api/customerPortal'
import { customerUnit } from '../utils/customerInventory'
import { stockScenarioMetrics, stockReservableQuantity } from '../utils/directShipScenario'
import {
  customerProductFamilies,
  employeeOrderProductCategories,
  employeeOrderProductCategoriesForFamilies,
  employeeOrderProductCategory,
  employeeOrderProductFamilyKey,
  filterEmployeeOrderProductFamilies,
  productSpecLabel,
  type EmployeeOrderProductCategory,
} from '../utils/employeeOrder'

const props = withDefaults(defineProps<{
  visible: boolean
  families: EmployeeOrderProductFamily[]
  customerId: number
  loading?: boolean
  keepMounted?: boolean
  customerFacingNames?: boolean
  browseOnly?: boolean
  stockScenario?: boolean
}>(), { loading: false, customerFacingNames: false })

const openedOnce = ref(props.visible)

const emit = defineEmits<{
  close: []
  select: [family: EmployeeOrderProductFamily]
}>()

const query = ref('')
const category = ref<EmployeeOrderProductCategory>('all')
const categories = computed(() => {
  if (!props.stockScenario) return employeeOrderProductCategoriesForFamilies(props.families, props.customerId)
  const options = new Map<EmployeeOrderProductCategory, string>([['all', '全部']])
  for (const family of customerProductFamilies(props.families, props.customerId)) {
    const label = stockCategoryLabel(family)
    options.set(`type:${label}`, label)
  }
  return [...options].map(([key, label]) => ({ key, label }))
})
const pageSize = 30
const shown = ref(pageSize)
const paginated = computed(() => props.browseOnly || props.stockScenario)
const matches = computed(() => {
  const rows = filterEmployeeOrderProductFamilies(
    props.families, props.customerId, query.value,
    props.stockScenario ? 'all' : category.value,
    paginated.value ? props.families.length : undefined,
  )
  if (!props.stockScenario || category.value === 'all') return rows
  return rows.filter(family => `type:${stockCategoryLabel(family)}` === category.value)
})
const filteredFamilies = computed(() => matches.value.slice(0, shown.value))
watch([query, category], () => { shown.value = pageSize })

watch(() => props.visible, (visible) => {
  if (visible) openedOnce.value = true
  shown.value = pageSize
  query.value = ''
  category.value = 'all'
})

watch(categories, (options) => {
  if (!options.some(option => option.key === category.value)) category.value = 'all'
})

function stockCategoryLabel(family: EmployeeOrderProductFamily): string {
  // Preserve a customer-defined category. Legacy coffee orders often have
  // "默认熟豆" even for 10g drip bags, so resolve those from the actual SKU.
  const type = family.product_type_name?.trim() || ''
  if (type && !/^(默认(熟豆|生豆|挂耳|分类|商品)?|通用商品|其他商品|未分类)$/.test(type)) return type
  const kind = employeeOrderProductCategory({ ...family, product_type_name: '' })
  const explicit = employeeOrderProductCategories.find(row => row.key === kind)
  const specs = family.specs.map(spec => spec.spec_name || spec.spec_label || '')
  if (kind === 'roasted' && type === '默认熟豆' && specs.length && specs.every(name => name.includes('挂耳'))) return '挂耳'
  if (explicit) return explicit.label
  const names = [family.parent_product_name, family.name, displayName(family), ...specs].join(' ')
  if (/挂耳/.test(names)) return '挂耳'
  if (/生豆/.test(names)) return '生豆'
  if (/熟豆|烘焙豆|深烘|浅烘|中烘/.test(names)) return '熟豆'
  return type.replace(/^默认/, '') || '其他商品'
}

function stockSummary(spec: EmployeeOrderProductSpec): string {
  if (spec.physical_available_qty == null && spec.stock_available_qty == null) return '现货待核对'
  const { physical } = stockScenarioMetrics(spec)
  const unit = customerUnit(spec.inventory_unit || spec.sales_unit)
  const reservable = stockReservableQuantity(spec)
  return `现货 ${physical}${unit} · 可预订 ${reservable}${unit}`
}

function categoryLabel(family: EmployeeOrderProductFamily): string {
  if (family.price_table_categories?.length) return family.price_table_categories.map(row => row.label).join(' / ')
  const key = employeeOrderProductCategory(family)
  return employeeOrderProductCategories.find((row) => row.key === key)?.label || '未分类'
}

function displayName(family: EmployeeOrderProductFamily): string {
  if (!props.customerFacingNames) return String(family.name || '').trim()
  return String(family.customer_product_display_name || family.alias_name || family.name || '').trim()
}
</script>

<template>
  <view v-if="visible || (keepMounted && openedOnce)" :class="{ 'overlay-hidden': !visible }" class="overlay" @tap.self="emit('close')">
    <view class="select-sheet product-sheet" @tap.stop>
      <view class="sheet-head">
        <view class="sheet-heading">
          <text class="sheet-title">{{ browseOnly ? '可用商品及规格' : '选择商品' }}</text>
          <text v-if="browseOnly" class="count">{{ matches.length }} 款</text>
        </view>
        <text class="sheet-close" @tap="emit('close')">关闭</text>
      </view>
      <input
        v-if="visible"
        v-model="query"
        class="search-input"
        :focus="!browseOnly"
        confirm-type="search"
        placeholder="商品 / 别名 / 拼音 / 编码 / 规格"
      />
      <scroll-view scroll-x class="category-scroll" :show-scrollbar="false">
        <view class="category-row">
          <button
            v-for="item in categories"
            :key="item.key"
            class="category-button"
            :class="{ active: category === item.key }"
            @tap="category = item.key"
          >
            {{ item.label }}
          </button>
        </view>
      </scroll-view>
      <scroll-view scroll-y class="option-list product-list">
        <view
          v-for="family in filteredFamilies"
          :key="employeeOrderProductFamilyKey(family)"
          class="option-row product-row"
          @tap="!browseOnly && emit('select', family)"
        >
          <template v-if="stockScenario">
            <text class="option-name">{{ displayName(family) }}</text>
            <text class="option-meta">{{ stockCategoryLabel(family) }} · {{ family.specs.length }} 个规格</text>
            <view v-for="spec in family.specs" :key="`${spec.product_id}:${spec.bom_spec_id || 0}:${spec.bom_variant_id || 0}:${spec.spec_label || spec.net_content_qty || 0}`" class="stock-spec">
              <text class="spec-tag">{{ productSpecLabel(spec) }}</text>
              <text class="stock-count">{{ stockSummary(spec) }}</text>
            </view>
            <text v-if="!family.specs.length" class="option-specs">暂无规格</text>
          </template>
          <view v-else-if="browseOnly" class="catalog-row">
            <text class="option-name">{{ displayName(family) }}</text>
            <view class="catalog-specs">
              <text v-for="spec in family.specs" :key="`${spec.product_id}:${spec.bom_spec_id || 0}:${spec.bom_variant_id || 0}:${spec.spec_label || spec.net_content_qty || 0}`" class="spec-tag">{{ productSpecLabel(spec) }}</text>
              <text v-if="!family.specs.length" class="option-specs">暂无规格</text>
            </view>
          </view>
          <template v-else>
            <text class="option-name">{{ displayName(family) }}</text>
            <text class="option-meta">{{ categoryLabel(family) }} · {{ family.specs.length }} 个规格</text>
            <text class="option-specs">{{ family.specs.map(productSpecLabel).join('、') || '暂无规格' }}</text>
          </template>
        </view>
        <button v-if="paginated && matches.length > shown" class="more" @tap="shown += pageSize">加载更多（剩余 {{ matches.length - shown }} 款）</button>
        <text v-if="loading" class="empty-state">商品目录加载中...</text>
        <text v-else-if="!filteredFamilies.length" class="empty-state">没有找到符合条件的商品</text>
      </scroll-view>
      <text v-if="!browseOnly" class="result-hint">每个商品只显示一条，最多显示 30 条</text>
    </view>
  </view>
</template>

<style scoped>
.overlay{position:fixed;inset:0;z-index:1100;display:flex;align-items:flex-end;background:rgba(16,28,22,.48)}
.overlay-hidden{display:none}
.sheet-heading { display: flex; align-items: center; gap: 16rpx; }
.count { font-size: 24rpx; color: #64766b; }
.stock-spec { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8rpx 16rpx; }
.stock-count { color: #315640; font-size: 24rpx; line-height: 1.5; overflow-wrap: anywhere; }
.catalog-row { display: flex; justify-content: space-between; align-items: center; gap: 20rpx; }
.catalog-row .option-name { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.catalog-specs { display: flex; flex-wrap: wrap; justify-content: flex-end; max-width: 58%; gap: 10rpx; }
.spec-tag { padding: 7rpx 16rpx; border-radius: 10rpx; background: #edf5f0; color: #276046; font-size: 24rpx; overflow-wrap: anywhere; }
.more { margin: 16rpx 0; font-size: 25rpx; color: #276046; background: #f4f8f5; }
.select-sheet{width:100%;max-height:86vh;padding:28rpx 28rpx calc(24rpx + env(safe-area-inset-bottom));border-radius:24rpx 24rpx 0 0;box-sizing:border-box;background:#fff}
.sheet-head{display:flex;align-items:center;justify-content:space-between;margin-bottom:20rpx}
.sheet-title{color:#1e362a;font-size:32rpx;font-weight:800}
.sheet-close{padding:12rpx;color:#718078;font-size:26rpx}
.search-input{width:100%;min-height:78rpx;padding:0 22rpx;border:2rpx solid #b8ccc0;border-radius:12rpx;box-sizing:border-box;background:#f9fbfa}
.category-scroll{width:100%;margin:18rpx 0 8rpx;white-space:nowrap}
.category-row{display:inline-flex;gap:12rpx;padding-right:20rpx}
.category-button{display:inline-flex;align-items:center;margin:0;padding:0 22rpx;min-height:62rpx;line-height:62rpx;border:1rpx solid #cad6cf;border-radius:32rpx;background:#fff;color:#516159;font-size:24rpx}
.category-button::after{border:0}
.category-button.active{border-color:#28624a;background:#eaf3ee;color:#28624a;font-weight:750}
.option-list{height:48vh;margin-top:14rpx}
.option-row{display:flex;flex-direction:column;gap:8rpx;padding:22rpx 10rpx;border-bottom:1rpx solid #edf1ee}
.option-name{color:#172c22;font-size:29rpx;font-weight:700}
.option-meta{color:#7b5a25;font-size:23rpx}
.option-specs{color:#6d7b73;font-size:23rpx;line-height:1.5}
.empty-state{display:block;padding:80rpx 20rpx;color:#7d8982;text-align:center}
.result-hint{display:block;padding-top:14rpx;color:#89958e;font-size:21rpx;text-align:center}
</style>
