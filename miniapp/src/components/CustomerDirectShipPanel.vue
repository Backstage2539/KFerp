<script setup lang="ts">
import PurchaseProcessingChoice from './PurchaseProcessingChoice.vue'
import { priceUsageForMode } from '../utils/customerOrderFees'
import {orderProgressLabel, directShipProgressLabel} from '../utils/orderProgress'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onShow, onHide } from '@dcloudio/uni-app'
import {
  cancelDirectShipRequest,
  createDirectShipRequest,
  createProductOrder,
  fetchDirectShipCatalog,
  fetchInventoryDispatchAvailability,
  fetchDirectShipRequests,
  fetchProductOrderCatalog,
  fetchRecipientAddresses,
  previewDirectShipRequest,
  previewProductOrder,
  type CustomerRecipientAddress,
  type DirectShipCatalog,
  type DirectShipPreview,
  type DirectShipRequest,
  type EmployeeOrderProductFamily,
  type EmployeeOrderProductSpec,
  type FulfillmentMode,
} from '../api/customerPortal'
import { useCustomerOrderDraftStore, type CustomerOrderMode, type CustomerOrderRecipient } from '../stores/customerOrderDraft'
import { employeeOrderProductFamilyKey, productSpecLabel, shanghaiToday } from '../utils/employeeOrder'
import { directShipAllocationSourceLabel, directShipPreviewSupplyRows, directShipStatusLabel, showDirectShipSupplyPreview } from '../utils/customerFulfillment'
import OrderItemWeights from './OrderItemWeights.vue'
import RecipientConsent from './RecipientConsent.vue'
import {
  buildDirectShipDraftItems,
  createDirectShipDraftLine,
  directShipDraftValidation,
  selectDirectShipDraftProduct,
  selectDirectShipDraftSpec,
  type DirectShipDraftLine,
} from '../utils/directShipDraft'
import {
  directShipDatePresetRange,
  directShipRequestTitle,
  normalizeDirectShipDateRange,
  type DirectShipDatePreset,
} from '../utils/directShipFilters'
import { customerOrderCatalogError, customerPriceTableEmptyMessage, filterRecipientAddresses, recipientAddressSummary, tierQuantityLabel } from '../utils/customerOrderEntry'
import ProductFamilyPickerSheet from './ProductFamilyPickerSheet.vue'
import { enabledDirectShipModes, initialDirectShipMode, purchaseDeliveryMode, stockItemKey, stockOverviewRows, stockTopupFromCatalog } from '../utils/directShipScenario'
import { useCustomerOrderQuote } from '../composables/useCustomerOrderQuote'
import { MiniRequestError } from '../api/client'
import { inventoryDispatchLine, inventoryDispatchRemaining, type InventoryShipSelection } from '../stores/inventoryShipPrefill'

const props = withDefaults(defineProps<{ token: string; customerId: number; showCreate?: boolean; orderMode?: CustomerOrderMode; entryMode?: FulfillmentMode; stockPurchase?: boolean; readOnly?: boolean; recipientAccess?: boolean; inventorySelection?: InventoryShipSelection | null }>(), { showCreate: true, orderMode: 'direct_ship', stockPurchase: false, readOnly: false })
type PickerChangeEvent = { detail?: { value?: string | number } }
type RecipientEvent = { customerID?: number; orderMode?: CustomerOrderMode; fulfillmentMode?: FulfillmentMode }

const orderDraft = useCustomerOrderDraftStore()
const loading = ref(false)
const submitting = ref(false)
const openingStockPurchase = ref(false)
const errorMessage = ref('')
const catalog = ref<DirectShipCatalog>({ current_customer_id: 0, product_families: [] })
const catalogLoaded = ref(false)
const catalogLoadError = ref('')
const requests = ref<DirectShipRequest[]>([])
const recipientAddresses = ref<CustomerRecipientAddress[]>([])
const selectedRecipient = ref<CustomerOrderRecipient | null>(null)
const recipientSelectorOpen = ref(false)
const recipientQuery = ref('')
const orderDate = ref(shanghaiToday())
const note = ref('')
const fulfillmentMode = ref<FulfillmentMode | ''>('')
const deliveryMode = ref<'ship' | 'customer_stock'>('ship')
const deliveryWarehouseCode = ref('')
const returnToDirectShip = ref(false)
function initialLines(): DirectShipDraftLine[] {
  return [props.inventorySelection ? inventoryDispatchLine(props.inventorySelection) : createDirectShipDraftLine()]
}
const lines = ref<DirectShipDraftLine[]>(initialLines())
const inventoryAvailable = ref(props.inventorySelection?.available_qty || 0)
const inventoryRemaining = computed(() => inventoryDispatchRemaining(inventoryAvailable.value, Number(lines.value[0]?.qty || 0)))
const inventoryQuantityTooHigh = computed(() => Number(lines.value[0]?.qty || 0) > inventoryAvailable.value)
const preview = ref<DirectShipPreview | null>(null)
const productSelectorOpen = ref(false)
const editingLineKey = ref('')
const idempotencyKey = ref(newIdempotencyKey())
const shipmentQueryInput = ref('')
const shipmentQuery = ref('')
const shippedFrom = ref('')
const shippedTo = ref('')
const activeDatePreset = ref<DirectShipDatePreset | ''>('')
const currentPage = ref(1)
const pageLimit = ref(10)
const totalRows = ref(0)
const totalPages = ref(1)
const jumpPage = ref('1')
const pageLimitOptions = [10, 20, 50]
const pageLimitLabels = pageLimitOptions.map((value) => `每页 ${value} 条`)
let loadVersion = 0
let initialized = false
let identityRevision = 0
let disposed = false
let restoredMode: FulfillmentMode | '' | null = null

const isProductOrder = computed(() => props.orderMode === 'product_order')
const retainedPurchase = computed(() => isProductOrder.value && deliveryMode.value === 'customer_stock')
const orderFormAvailable = computed(() => retainedPurchase.value || props.recipientAccess === true)
const createTitle = computed(() => isProductOrder.value ? retainedPurchase.value ? '下单库存' : '商品下单' : fulfillmentMode.value === 'on_demand' ? '无库存代发' : '一件代发')
const submitTitle = computed(() => isProductOrder.value ? retainedPurchase.value ? '提交购货订单' : '提交订单' : '提交代发订单')
const selectedSummary = computed(() => lines.value.filter((line) => Number(line.product_id || 0) > 0).map((line) => `${line.product_name} ${line.spec_label} × ${line.qty}`).join('；'))
const filteredRecipients = computed(() => filterRecipientAddresses(recipientAddresses.value, recipientQuery.value))
const selectedRecipientSummary = computed(() => recipientAddressSummary(selectedRecipient.value))
const totalAmount = computed(() => preview.value?.total_amount ?? 0)
const availableFulfillmentModes = computed(() => enabledDirectShipModes(catalog.value.fulfillment_settings))
const activeFulfillmentSetting = computed(() => catalog.value.fulfillment_settings?.modes.find(row => row.mode === fulfillmentMode.value))
const rawWarehouses = computed(() => catalog.value.raw_warehouses || [])
const greenPurchase = computed(() => {
  const selected = lines.value.filter(line => line.product_id > 0)
  return selected.length > 0 && selected.every(line => catalog.value.product_families.some(family =>
    family.specs.some(spec => Number(spec.product_id) === line.product_id && (spec.product_kind || family.product_kind) === 'green_bean')))
})
const purchaseWarehouse = computed(() => {
  if (greenPurchase.value) {
    const chosen = rawWarehouses.value.find(w => w.warehouse_code === deliveryWarehouseCode.value)
    return chosen?.warehouse_code || (rawWarehouses.value.length === 1 ? rawWarehouses.value[0].warehouse_code : '')
  }
  return catalog.value.fulfillment_settings?.modes.find(row => row.mode === 'stock' && row.enabled)?.warehouse_code || ''
})
function changeRawWarehouse(event: {detail:{value:string|number}}) {
  deliveryWarehouseCode.value = rawWarehouses.value[Number(event.detail.value)]?.warehouse_code || ''
  invalidatePreview()
}
const stockScenario = computed(() => !isProductOrder.value && fulfillmentMode.value === 'stock')
const priceTableEmptyMessage = computed(() => customerPriceTableEmptyMessage({ loaded: catalogLoaded.value, loading: loading.value, failed: Boolean(catalogLoadError.value), error: catalogLoadError.value, stock: stockScenario.value }))
const showSupplyPreview = computed(() => showDirectShipSupplyPreview({ fulfillmentMode: fulfillmentMode.value, isProductOrder: isProductOrder.value, retainedPurchase: retainedPurchase.value }))
const serviceFee = computed(() => Number(preview.value?.fees?.service_fee_cents || 0) / 100)
const shippingFee = computed(() => Number(preview.value?.fees?.shipping_fee_cents || 0) / 100)
const payableAmount = computed(() => totalAmount.value + serviceFee.value + shippingFee.value)
const processingAllocationQty = computed(() => (preview.value?.production_allocations || []).reduce((sum, item) => sum + Number(item.qty || 0), 0))
const blockingShortages = computed(() => (preview.value?.shortages || []).filter((item) => item.blocking))
const previewSupplyRows = computed(() => directShipPreviewSupplyRows({
  lines: lines.value,
  specs: catalog.value.product_families.flatMap((family) => family.specs || []),
  preview: preview.value,
}))
const stockOverview = computed(() => stockOverviewRows(catalog.value, lines.value))
const stockHasGap = computed(() => stockOverview.value.some(row => row.gap > 0))
const fulfillmentMessage = computed(() => {
  if (!showSupplyPreview.value) return ''
  if (!preview.value || preview.value.stock_ready) return ''
  if (blockingShortages.value.length) return '代加工商品可履约数量不足，整单不能提交。请先提交代加工申请或减少数量。'
  if (processingAllocationQty.value > 0) return `成品库存优先占用，不足部分已从有效在制产出预订 ${processingAllocationQty.value} 件；全部入库后自动转为待发货库存。`
  return '成品库存优先占用；普通商品未覆盖数量仍可提交，ERP 只对实际缺口安排生产。'
})

const quoteFlow = useCustomerOrderQuote<DirectShipPreview>({
  validate,
  quote: () => isProductOrder.value ? previewProductOrder(props.token, payload()) : previewDirectShipRequest(props.token, payload()),
  clear: () => { preview.value = null; errorMessage.value = '' },
  apply: checked => {
    preview.value = checked
    if (props.inventorySelection && checked.physical_available_qty !== undefined) inventoryAvailable.value = checked.physical_available_qty
    if (props.inventorySelection) {
      errorMessage.value = checked.can_submit ? '' : `当前可发 ${inventoryAvailable.value} ${props.inventorySelection.inventory_unit}，请调整数量`
    } else {
      errorMessage.value = checked.can_submit || (stockScenario.value && checked.needs_topup) ? '' : '当前可履约数量不足，请核对商品数量'
    }
  },
  error: message => { errorMessage.value = message },
})
const previewing = quoteFlow.previewing
const catalogReady = quoteFlow.ready

function newIdempotencyKey(): string {
  return `mini-${props.orderMode === 'product_order' ? 'po' : 'ds'}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

function currentOrderMode(): CustomerOrderMode { return isProductOrder.value ? props.stockPurchase ? 'stock_purchase' : 'product_order' : 'direct_ship' }
function draftFulfillmentMode(): FulfillmentMode | undefined { return isProductOrder.value ? undefined : fulfillmentMode.value || props.entryMode || 'stock' }

function saveDraft() {
  if (props.inventorySelection || props.readOnly || !orderFormAvailable.value) return
  orderDraft.saveDraft(props.customerId, currentOrderMode(), {
    order_date: orderDate.value,
    recipient: retainedPurchase.value ? null : selectedRecipient.value,
    note: note.value,
    lines: lines.value,
    idempotency_key: idempotencyKey.value,
    fulfillment_mode: fulfillmentMode.value || undefined,
    delivery_mode: deliveryMode.value,
    delivery_warehouse_code: deliveryWarehouseCode.value,
    return_to_direct_ship: returnToDirectShip.value,
  }, draftFulfillmentMode())
}

function restoreDraft() {
  if (props.inventorySelection || props.readOnly || !orderFormAvailable.value) return
  const mode = draftFulfillmentMode()
  restoredMode = mode || ''
  const draft = orderDraft.restoreDraft(props.customerId, currentOrderMode(), mode, !retainedPurchase.value)
  if (!draft) return
  orderDate.value = draft.order_date || shanghaiToday()
  selectedRecipient.value = draft.recipient
  note.value = draft.note || ''
  lines.value = draft.lines?.length ? draft.lines : [createDirectShipDraftLine()]
  idempotencyKey.value = draft.idempotency_key || newIdempotencyKey()
  fulfillmentMode.value = props.entryMode || draft.fulfillment_mode || ''
  deliveryWarehouseCode.value = draft.delivery_warehouse_code || ''
  returnToDirectShip.value = Boolean(draft.return_to_direct_ship)
}

function consumeReturnedRecipient(event?: RecipientEvent) {
  if (props.readOnly || !props.recipientAccess || retainedPurchase.value || props.stockPurchase) return
  if (event && (Number(event.customerID || 0) !== props.customerId || event.orderMode !== currentOrderMode())) return
  if (event?.fulfillmentMode !== undefined && event.fulfillmentMode !== draftFulfillmentMode()) return
  const recipient = orderDraft.consumeRecipient(props.customerId, currentOrderMode(), draftFulfillmentMode())
  if (!recipient) return
  applyRecipientAddress(recipient)
  saveDraft()
}

async function loadCatalog(current: () => boolean) {
    loading.value = true
    errorMessage.value = ''
    catalogLoaded.value = false; catalogLoadError.value = ''
    try {
      let value = isProductOrder.value
        ? await fetchProductOrderCatalog(props.token)
        : await fetchDirectShipCatalog(props.token, props.entryMode || fulfillmentMode.value || undefined)
      if (!current()) return
      if (!isProductOrder.value) {
        const selected = props.entryMode || initialDirectShipMode(value.fulfillment_settings)
        if (selected && selected !== value.fulfillment_mode) value = await fetchDirectShipCatalog(props.token, selected)
        if (!current()) return
        fulfillmentMode.value = selected
        if (restoredMode !== selected) {
          lines.value = [createDirectShipDraftLine()]; note.value = ''; selectedRecipient.value = null; idempotencyKey.value = newIdempotencyKey()
          restoreDraft()
        }
      }
      if (props.readOnly && Number(value.current_customer_id) !== props.customerId) throw new Error('客户数据不匹配，请返回后重试')
      catalog.value = value
      catalogLoaded.value = true
      if (isProductOrder.value) {
        deliveryMode.value = props.stockPurchase ? 'customer_stock' : purchaseDeliveryMode(value.fulfillment_settings)
        if (restoredMode === null) restoreDraft()
        if (!deliveryWarehouseCode.value) deliveryWarehouseCode.value = value.fulfillment_settings?.modes.find(row => row.mode === 'stock' && row.enabled)?.warehouse_code || ''
        returnToDirectShip.value = props.stockPurchase
      }
      if (retainedPurchase.value || !props.recipientAccess) return
      const addressData = await fetchRecipientAddresses(props.token)
      if (!current() || !props.recipientAccess) return
      if (props.readOnly && (addressData.rows || []).some(row => Number(row.customer_id) !== props.customerId)) throw new Error('客户数据不匹配，请返回后重试')
      recipientAddresses.value = addressData.rows || []
      const defaultAddress = recipientAddresses.value.find(row => row.is_default)
      if (!retainedPurchase.value && defaultAddress && !selectedRecipient.value) selectedRecipient.value = { ...defaultAddress }
    } catch (error) {
      if (current()) catalogLoadError.value = customerOrderCatalogError(error, isProductOrder.value)
      throw new Error(customerOrderCatalogError(error, isProductOrder.value))
    } finally {
      if (current()) loading.value = false
    }
}
async function load() {
  if (props.inventorySelection) {
    const selection = props.inventorySelection
    const token = props.token
    return quoteFlow.refresh(async current => {
      loading.value = true
      try {
        const [stock, addresses] = await Promise.all([
          fetchInventoryDispatchAvailability(token, selection),
          props.recipientAccess ? fetchRecipientAddresses(token) : null,
        ])
        if (!current()) return
        inventoryAvailable.value = stock.available_qty
        if (addresses && props.recipientAccess) {
          recipientAddresses.value = addresses.rows || []
          const defaultAddress = recipientAddresses.value.find(row => row.is_default)
          if (defaultAddress && !selectedRecipient.value) selectedRecipient.value = { ...defaultAddress }
        }
      } finally {
        if (current()) loading.value = false
      }
    })
  }
  if (props.showCreate && props.readOnly) {
    const version = ++loadVersion, token = props.token, customerId = props.customerId
    try { await loadCatalog(() => version === loadVersion && token === props.token && customerId === props.customerId) }
    catch (error) { if (version === loadVersion) errorMessage.value = error instanceof Error ? error.message : '库存加载失败，请重试' }
    return
  }
  if (props.showCreate) {
    const token = props.token, customerId = props.customerId, readOnly = props.readOnly
    return quoteFlow.refresh(current => loadCatalog(() => current() && token === props.token && customerId === props.customerId && readOnly === props.readOnly))
  }
  const version = ++loadVersion
  loading.value = true
  errorMessage.value = ''
  try {
      const value = await fetchDirectShipRequests(props.token, { q: shipmentQuery.value, shipped_from: shippedFrom.value, shipped_to: shippedTo.value, page: currentPage.value, limit: pageLimit.value })
      if (version !== loadVersion) return
      requests.value = value.rows || []
      totalRows.value = Math.max(0, Number(value.total ?? requests.value.length) || 0)
      pageLimit.value = Math.max(1, Number(value.limit ?? pageLimit.value) || pageLimit.value)
      totalPages.value = Math.max(1, Number(value.total_pages) || Math.ceil(totalRows.value / pageLimit.value) || 1)
      currentPage.value = Math.min(totalPages.value, Math.max(1, Number(value.page ?? currentPage.value) || 1))
      jumpPage.value = String(currentPage.value)
  } catch (error) {
    if (version !== loadVersion) return
    errorMessage.value = error instanceof Error ? error.message : '信息加载失败'
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

function applyRecipientAddress(address: CustomerOrderRecipient, schedule = true) {
  if (props.readOnly || !props.recipientAccess) return
  selectedRecipient.value = { ...address }
  recipientSelectorOpen.value = false
  invalidatePreview(schedule)
}

function openRecipientSelector() {
  if (submitting.value || !props.recipientAccess) return
  recipientQuery.value = ''
  recipientSelectorOpen.value = true
}

function closeRecipientSelector() { recipientSelectorOpen.value = false }

function openRecipientEditor(addressID = 0) {
  if (props.readOnly || !props.recipientAccess) return
  saveDraft()
  recipientSelectorOpen.value = false
  const id = Math.max(0, Number(addressID || 0))
  uni.navigateTo({ url: `/pages/customer-addresses/customer-addresses?order_mode=${currentOrderMode()}${draftFulfillmentMode() ? `&fulfillment_mode=${draftFulfillmentMode()}` : ''}${id ? `&address_id=${id}` : ''}` })
}

function openPriceTablePreview() {
  saveDraft()
  uni.navigateTo({ url: `/pages/order-price-table-preview/order-price-table-preview?usage_code=${isProductOrder.value ? 'product_order' : priceUsageForMode(fulfillmentMode.value === 'on_demand' ? 'on_demand' : 'stock')}` })
}

function fulfillmentModeLabel(value: string) { return value === 'stock' ? '库存代发' : '无库存代发' }
function stockRow(line: DirectShipDraftLine) { return stockOverview.value.find(row => row.key === stockItemKey(line)) }
function firstStockLine(line: DirectShipDraftLine) { return lines.value.find(row => stockItemKey(row) === stockItemKey(line))?.key === line.key }
async function startTopup() {
  if (props.readOnly) { uni.navigateTo({ url: '/pages/service/service?key=productOrder&stock_purchase=1' }); return }
  const revision = identityRevision, token = props.token, customerId = props.customerId, current = () => !disposed && revision === identityRevision && token === props.token && customerId === props.customerId && !props.readOnly
  if (submitting.value || openingStockPurchase.value) return
  openingStockPurchase.value = true
  saveDraft()
  try {
    if (!await load() || !current()) return
    const topupLines = stockTopupFromCatalog(lines.value, catalog.value)
    orderDraft.saveDraft(props.customerId, 'stock_purchase', {
      order_date: orderDate.value, recipient: null, note: '库存代发补购', lines: topupLines,
      idempotency_key: `mini-topup-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`,
      delivery_mode: 'customer_stock', delivery_warehouse_code: activeFulfillmentSetting.value?.warehouse_code || '', return_to_direct_ship: true,
    })
    await new Promise<void>((resolve, reject) => uni.navigateTo({ url: '/pages/service/service?key=productOrder&stock_purchase=1', success: () => resolve(), fail: () => reject(new Error('页面打开失败，请重试')) }))
  } catch (error) { if (current()) errorMessage.value = error instanceof Error ? error.message : '页面打开失败，请重试' }
  finally { if (current()) openingStockPurchase.value = false }
}
function returnToDraft() { saveDraft(); uni.navigateBack() }

function validateRecipient(): string {
  if (!props.recipientAccess) return '请先阅读协议并同意使用收件信息'
  const row = selectedRecipient.value
  return !row?.recipient_name?.trim() || !row.phone?.trim() || !row.detail_address?.trim() ? '请选择完整的收件客户信息' : ''
}

function invalidatePreview(schedule = true) {
  if (props.readOnly) return
  quoteFlow.invalidate()
  if (schedule && props.showCreate) quoteFlow.schedule()
  if (initialized) saveDraft()
}

function addLine() {
  if (props.readOnly) return
  if (submitting.value) return
  lines.value.push(createDirectShipDraftLine())
  invalidatePreview()
}

function removeLine(index: number) {
  if (props.readOnly) return
  if (submitting.value) return
  if (lines.value.length === 1) lines.value.splice(0, 1, createDirectShipDraftLine(lines.value[0]?.key))
  else lines.value.splice(index, 1)
  invalidatePreview()
}

function familyForLine(line: DirectShipDraftLine): EmployeeOrderProductFamily | undefined {
  return catalog.value.product_families.find((family) => employeeOrderProductFamilyKey(family) === line.product_family_key)
    || catalog.value.product_families.find(family => family.specs.some(spec => Number(line.bom_spec_id || 0) > 0
      ? Number(spec.bom_spec_id || 0) === Number(line.bom_spec_id) && Number(spec.bom_variant_id || 0) === Number(line.bom_variant_id || 0) && Number(spec.sku_id || spec.product_id || 0) === Number(line.product_id)
      : Number(spec.sku_id || spec.product_id || 0) === Number(line.product_id)))
}

function selectedSpecForLine(line: DirectShipDraftLine): EmployeeOrderProductSpec | undefined {
  return familyForLine(line)?.specs.find((spec) => Number(line.bom_spec_id || 0) > 0
    ? Number(spec.bom_spec_id || 0) === Number(line.bom_spec_id) && Number(spec.bom_variant_id || 0) === Number(line.bom_variant_id || 0)
    : Number(spec.sku_id || spec.product_id || 0) === Number(line.product_id || 0))
}

function previewItemForLine(line: DirectShipDraftLine) {
  return (preview.value?.items || []).find((item) => Number(item.product_id || 0) === Number(line.product_id || 0)
    && (Number(line.bom_spec_id || 0) > 0
      ? Number(item.bom_spec_id || 0) === Number(line.bom_spec_id || 0)
        && (Number(line.bom_variant_id || 0) <= 0 || Number(item.bom_variant_id || 0) === Number(line.bom_variant_id || 0))
      : Number(item.spec_g || 0) === Number(line.spec_g || 0)))
}

function lineUnitPrice(line: DirectShipDraftLine): number { return Number(previewItemForLine(line)?.unit_price || 0) }
function lineAmount(line: DirectShipDraftLine): number { return lineUnitPrice(line) * Number(line.qty || 0) }
function money(value?: number): string { return Number(value || 0).toFixed(2) }

function priceTableLabel(item: { table_name?: string; version_no?: string; list_type?: string }): string {
  return [item.table_name || item.list_type || '指定价格表', item.version_no ? `版本 ${item.version_no}` : ''].filter(Boolean).join(' · ')
}

function openProductSelector(lineKey: string) {
  if (props.readOnly) return
  if (loading.value || submitting.value) return
  editingLineKey.value = lineKey
  productSelectorOpen.value = true
}

function closeProductSelector() { productSelectorOpen.value = false; editingLineKey.value = '' }

function chooseProduct(family: EmployeeOrderProductFamily) {
  if (props.readOnly) return
  const line = lines.value.find((item) => item.key === editingLineKey.value)
  if (!line) return
  const selected = selectDirectShipDraftProduct(line, family)
  if (!selected) { uni.showToast({ title: '该商品暂无可选规格', icon: 'none' }); return }
  Object.assign(line, selected)
  closeProductSelector()
  invalidatePreview()
}

function chooseInlineSpec(line: DirectShipDraftLine, spec: EmployeeOrderProductSpec) {
  if (props.readOnly) return
  if (submitting.value) return
  Object.assign(line, selectDirectShipDraftSpec(line, spec))
  invalidatePreview()
}

function setOrderDate(event: PickerChangeEvent) { if (props.readOnly) return; orderDate.value = String(event.detail?.value || shanghaiToday()); invalidatePreview() }

function payload() {
  const recipient = props.recipientAccess && !retainedPurchase.value ? selectedRecipient.value : null
  return {
    physical_stock_only: props.inventorySelection ? true : undefined,
    fulfillment_mode: isProductOrder.value ? undefined : fulfillmentMode.value || undefined,
    delivery_mode: isProductOrder.value ? deliveryMode.value : undefined,
    delivery_warehouse_code: isProductOrder.value && deliveryMode.value === 'customer_stock' ? purchaseWarehouse.value : undefined,
    idempotency_key: idempotencyKey.value,
    order_date: orderDate.value,
    recipient_name: recipient?.recipient_name?.trim() || '',
    recipient_phone: recipient?.phone?.trim() || '',
    province: recipient?.province?.trim() || '',
    city: recipient?.city?.trim() || '',
    district: recipient?.district?.trim() || '',
    detail_address: recipient?.detail_address?.trim() || '',
    recipient_company: recipient?.company?.trim() || '',
    items: buildDirectShipDraftItems(lines.value),
    note: note.value.trim(),
  }
}

function validate(): string {
  if (props.inventorySelection) {
    const qty = Number(lines.value[0]?.qty || 0)
    if (!Number.isSafeInteger(qty) || qty <= 0) return `请填写大于零的寄出数量（${props.inventorySelection.inventory_unit}）`
    return validateRecipient() || directShipDraftValidation(lines.value)
  }
  if (props.stockPurchase && !availableFulfillmentModes.value.includes('stock')) return '当前客户未开通库存代发，无法下单库存'
  if (!isProductOrder.value && catalog.value.fulfillment_settings && !fulfillmentMode.value) return availableFulfillmentModes.value.length ? '请选择库存代发或无库存代发场景' : '请联系工厂开通代发场景'
  if (isProductOrder.value && deliveryMode.value === 'customer_stock' && !purchaseWarehouse.value) return greenPurchase.value ? (rawWarehouses.value.length ? '请选择生豆收货原料仓' : '请先联系工厂设置客户原料仓') : '请先联系工厂绑定客户成品仓库'
  return (retainedPurchase.value ? '' : validateRecipient()) || directShipDraftValidation(lines.value)
}

async function previewRequest(silent = false): Promise<DirectShipPreview | null> {
  if (props.readOnly) return null
  return quoteFlow.preview(silent)
}

async function submitRequest() {
  if (props.readOnly) return
  if (submitting.value || loading.value || !catalogReady.value || openingStockPurchase.value) return
  const validation = validate()
  if (validation) { errorMessage.value = validation; return }
  const command = payload()
  const displayedQuote = preview.value
  const revision = identityRevision, token = props.token, customerId = props.customerId, current = () => !disposed && revision === identityRevision && token === props.token && customerId === props.customerId && !props.readOnly
  submitting.value = true
  errorMessage.value = ''
  try {
    const checked = await previewRequest()
    if (!checked || !current() || !orderFormAvailable.value) return
    if (!checked.can_submit) {
      if (!props.inventorySelection && (!stockScenario.value || !checked.needs_topup)) errorMessage.value = '当前可履约数量不足，请核对商品数量'
      return
    }
    if (!checked.price_quote_token) throw new Error('报价版本缺失，请重新提交')
    const hasProcessing=command.items.some(item=>item.purchase_processing)
    if ((props.inventorySelection || hasProcessing) && (displayedQuote?.price_quote_token !== checked.price_quote_token || displayedQuote?.fee_quote_token !== checked.fee_quote_token)) {
      errorMessage.value = '代发费用已更新，请核对后再提交'
      return
    }
    const quotedCommand = { ...command, freight_protocol: 'deferred_freight_v1', price_quote_token: checked.price_quote_token, fee_quote_token: checked.fee_quote_token || checked.fees?.fee_quote_token }
    if (isProductOrder.value) await createProductOrder(token, quotedCommand)
    else await createDirectShipRequest(token, quotedCommand)
    if (!current()) return
    if (props.inventorySelection) {
      uni.showToast({ title: '代发申请已提交', icon: 'success' })
      leaveShippingForm()
      return
    }
    quoteFlow.suspend()
    lines.value = [createDirectShipDraftLine()]
    note.value = ''
    idempotencyKey.value = newIdempotencyKey()
    orderDraft.clearDraft(props.customerId, currentOrderMode(), draftFulfillmentMode())
    submitting.value = false
    uni.showToast({ title: isProductOrder.value ? retainedPurchase.value ? '购货订单已创建' : '订单已创建' : '代发订单已创建', icon: 'success' })
    if (isProductOrder.value && returnToDirectShip.value) uni.navigateBack(); else await load()
  } catch (error) {
    if (!current()) return
    errorMessage.value = error instanceof Error ? error.message : '订单提交失败'
    if (props.inventorySelection && error instanceof MiniRequestError && error.code === 'physical_stock_changed') {
      try {
        const stock = await fetchInventoryDispatchAvailability(token, props.inventorySelection)
        if (current()) inventoryAvailable.value = stock.available_qty
      } catch {
        // Keep the stock change message from the write and allow another preview.
      }
    }
  } finally {
    if (current()) submitting.value = false
  }
}

async function cancelRequest(item: DirectShipRequest) {
  if (props.readOnly) return
  const revision = identityRevision, token = props.token, customerId = props.customerId, current = () => !disposed && revision === identityRevision && token === props.token && customerId === props.customerId && !props.readOnly
  try { await cancelDirectShipRequest(token, item.id); if (!current()) return; uni.showToast({ title: '代发申请已取消', icon: 'success' }); await load() }
  catch (error) { if (current()) errorMessage.value = error instanceof Error ? error.message : '取消失败' }
}

function directShipItemSpecLabel(item: { bom_spec_id?: number; spec_name?: string; bom_spec_name?: string; spec_label?: string; spec_g?: number }): string {
  if (Number(item.bom_spec_id || 0) > 0) return String(item.spec_name || item.bom_spec_name || item.spec_label || '').trim() || '当前 BOM 规格'
  return String(item.spec_label || '').trim() || `${Number(item.spec_g || 0)}g`
}
function directShipItemQtyLabel(item: { qty?: number; bom_spec_id?: number; inventory_unit?: string }): string { return `${Number(item.qty || 0)} ${Number(item.bom_spec_id || 0) > 0 ? String(item.inventory_unit || '').trim() || '件' : '件'}` }
async function applyShipmentFilters() { shipmentQuery.value = shipmentQueryInput.value.trim(); const range = normalizeDirectShipDateRange(shippedFrom.value, shippedTo.value); shippedFrom.value = range.shipped_from || ''; shippedTo.value = range.shipped_to || ''; activeDatePreset.value = ''; currentPage.value = 1; await load() }
async function applyDatePreset(preset: DirectShipDatePreset) { shipmentQuery.value = shipmentQueryInput.value.trim(); const range = directShipDatePresetRange(preset); shippedFrom.value = range.shipped_from; shippedTo.value = range.shipped_to; activeDatePreset.value = preset; currentPage.value = 1; await load() }
function setShippedFrom(event: PickerChangeEvent) { shippedFrom.value = String(event.detail?.value || ''); activeDatePreset.value = '' }
function setShippedTo(event: PickerChangeEvent) { shippedTo.value = String(event.detail?.value || ''); activeDatePreset.value = '' }
async function clearShipmentFilters() { shipmentQueryInput.value = ''; shipmentQuery.value = ''; shippedFrom.value = ''; shippedTo.value = ''; activeDatePreset.value = ''; currentPage.value = 1; await load() }
async function goToPage(value: number | string) { const target = Math.min(totalPages.value, Math.max(1, Math.trunc(Number(value) || 1))); jumpPage.value = String(target); if (target === currentPage.value) return; currentPage.value = target; await load() }
async function changePageLimit(event: PickerChangeEvent) { const index = Math.max(0, Number(event.detail?.value || 0)); pageLimit.value = pageLimitOptions[index] || pageLimitOptions[0]; currentPage.value = 1; await load() }

function setInventoryShipQuantity(event: InputEvent | PickerChangeEvent) {
  const text = typeof event.detail === 'object'
    ? event.detail?.value
    : 'target' in event ? (event.target as HTMLInputElement | null)?.value : undefined
  lines.value[0].qty = Number(text || 0)
  invalidatePreview()
}

function leaveShippingForm() {
  uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/home' }) })
}

function recipientEventHandler(event: RecipientEvent) { consumeReturnedRecipient(event) }
onMounted(() => { fulfillmentMode.value = props.entryMode || ''; if (props.showCreate && !isProductOrder.value) restoreDraft(); initialized = true; uni.$on('customer-order-recipient-selected', recipientEventHandler); void load() })
onShow(() => { if (!initialized) return; if (props.showCreate) consumeReturnedRecipient(); void load() })
watch(() => [props.token, props.customerId, props.readOnly, props.recipientAccess], (identity, previous) => {
  const sameCustomer = identity[0] === previous[0] && identity[1] === previous[1] && identity[2] === previous[2]
  if (props.inventorySelection && sameCustomer) {
    loadVersion++; identityRevision++
    quoteFlow.suspend()
    recipientAddresses.value = []; selectedRecipient.value = null; recipientQuery.value = ''
    recipientSelectorOpen.value = false; preview.value = null; errorMessage.value = ''
    submitting.value = false
    if (initialized) void load()
    return
  }
  loadVersion++; identityRevision++
  quoteFlow.suspend()
  lines.value = initialLines(); note.value = ''; orderDate.value = shanghaiToday()
  inventoryAvailable.value = props.inventorySelection?.available_qty || 0
  fulfillmentMode.value = props.entryMode || ''; restoredMode = null; deliveryMode.value = 'ship'; deliveryWarehouseCode.value = ''; returnToDirectShip.value = false
  idempotencyKey.value = newIdempotencyKey(); preview.value = null; submitting.value = false; openingStockPurchase.value = false
  productSelectorOpen.value = false; recipientSelectorOpen.value = false; editingLineKey.value = ''; errorMessage.value = ''
  catalog.value = { current_customer_id: 0, product_families: [] }
  recipientAddresses.value = []; selectedRecipient.value = null; recipientQuery.value = ''; catalogLoaded.value = false
  if (props.showCreate && !isProductOrder.value) restoreDraft()
  if (initialized) void load()
}, { flush: 'pre' })
onHide(() => { if (props.readOnly) loadVersion++; if (initialized && props.showCreate) { if (lines.value.some(line => line.product_id) || note.value) saveDraft(); quoteFlow.suspend(); loading.value = false } })
onBeforeUnmount(() => { disposed = true; identityRevision++; quoteFlow.dispose(); loadVersion++; uni.$off('customer-order-recipient-selected', recipientEventHandler) })
</script>

<template>
  <view class="workspace">
    <view v-if="showCreate && inventorySelection" class="inventory-ship-form">
      <view class="inventory-ship-card inventory-ship-product">
        <image v-if="inventorySelection.image_url" class="inventory-ship-image" :src="inventorySelection.image_url" mode="aspectFit" />
        <view class="inventory-ship-copy">
          <text class="inventory-ship-name">{{ inventorySelection.product_name }}</text>
          <text class="muted">{{ inventorySelection.spec_label }}</text>
          <text class="inventory-ship-stock">可发 {{ inventoryAvailable }} {{ inventorySelection.inventory_unit }}</text>
        </view>
      </view>
      <template v-if="orderFormAvailable">
        <view class="inventory-ship-card">
          <text class="field-label">寄出数量</text>
          <view class="quantity-field inventory-ship-quantity">
            <input :value="lines[0].qty || ''" type="number" :disabled="readOnly || submitting" placeholder="填写数量" @input="setInventoryShipQuantity" />
            <text>{{ inventorySelection.inventory_unit }}</text>
          </view>
          <text v-if="inventoryRemaining !== null" class="muted">寄出后剩余 {{ inventoryRemaining }} {{ inventorySelection.inventory_unit }}</text>
          <text v-else-if="inventoryQuantityTooHigh" class="shortage">最多可发 {{ inventoryAvailable }} {{ inventorySelection.inventory_unit }}</text>
        </view>
        <view class="inventory-ship-card">
          <text class="field-label">收件人</text>
          <view class="selector-field recipient-field" @tap="openRecipientSelector">
            <text :class="{ muted: !selectedRecipient }">{{ selectedRecipient?.recipient_name || '选择收件人' }}</text><text class="chevron">›</text>
          </view>
          <text v-if="selectedRecipientSummary" class="muted">{{ selectedRecipientSummary }}</text>
        </view>
        <view v-if="preview?.fees" class="inventory-ship-card inventory-ship-fees">
          <text>代发服务费 ¥{{ money(serviceFee) }}</text>
          <text v-if="preview.fees.freight?.status === 'free'">包邮</text>
          <text v-else-if="preview.fees.freight">预估运费 ¥{{ money(preview.fees.freight.estimated_total_cents / 100) }}，以实际出账为准</text>
          <text v-else>运费 ¥{{ money(shippingFee) }}</text>
        </view>
        <button v-if="!catalogReady && !loading" class="secondary" @tap="load">刷新可发库存</button>
        <view class="inventory-ship-submit">
          <button class="primary" :disabled="readOnly || loading || submitting || !catalogReady || previewing || !preview?.can_submit || Boolean(validate())" @tap="submitRequest">{{ submitting ? '提交中…' : '提交代发申请' }}</button>
        </view>
      </template>
      <RecipientConsent v-else-if="!readOnly" @declined="leaveShippingForm" />
    </view>
    <view v-else-if="showCreate" class="order-panel">
      <text class="title">{{ createTitle }}</text>
      <text v-if="readOnly" class="muted">客户只读预览：可查看库存和下单页面，不能编辑或提交订单。</text>
      <view v-if="stockScenario" class="stock-overview">
        <view class="section-head"><text class="subtitle">客户库存</text></view>
        <text v-if="loading" class="muted">正在刷新库存…</text>
        <text v-else-if="!stockOverview.length" class="muted">暂无可安排代发的库存，可先下单库存</text>
        <view v-for="row in stockOverview" :key="row.key" class="stock-overview-row" :class="{ 'stock-selected': row.requested > 0 }">
          <view class="stock-overview-copy"><text class="line-name">{{ row.name }}</text><text class="muted">{{ row.spec }}</text></view>
          <view class="stock-overview-copy"><text>现货可用 {{ row.physical }}{{ row.unit }}</text><text>虚拟库存可下单 {{ row.pendingAvailable }}{{ row.unit }}</text><text>待入库已预订 {{ row.reserved }}{{ row.unit }}</text></view>
        </view>
        <button class="secondary" :loading="openingStockPurchase" :disabled="submitting || openingStockPurchase || loading" @tap="startTopup">商品下单</button>
      </view>
      <template v-if="!orderFormAvailable">
        <RecipientConsent v-if="!readOnly && (!isProductOrder || catalogLoaded)" @declined="leaveShippingForm" />
        <button v-if="catalogLoaded && catalog.price_tables?.length" class="text-button" @tap="openPriceTablePreview">查看价格表</button>
        <button v-if="catalogLoadError && !loading" class="secondary" @tap="load">重新加载库存与商品</button>
        <text v-if="errorMessage" class="error">{{ errorMessage }}</text>
      </template>
      <template v-else>
      <view v-if="retainedPurchase && greenPurchase" class="field-block">
        <text class="field-label">生豆收货原料仓</text>
        <picker :disabled="readOnly || !rawWarehouses.length" :range="rawWarehouses" range-key="warehouse_name" @change="changeRawWarehouse">
          <view class="selector-field">{{ rawWarehouses.find(w => w.warehouse_code === purchaseWarehouse)?.warehouse_name || '选择客户原料仓' }}</view>
        </picker>
        <text class="muted">实收后可直接用于代加工。</text>
      </view>
      <text v-else-if="retainedPurchase" class="purchase-hint">本次购买的商品留在工厂，备货入库后供你安排代发。</text>
      <button v-if="returnToDirectShip" class="text-button" :disabled="submitting" @tap="returnToDraft">返回代发草稿</button>
      <view class="field-block">
        <text class="field-label">订单日期</text>
        <picker mode="date" :disabled="readOnly" :value="orderDate" @change="setOrderDate"><view class="selector-field"><text>{{ orderDate }}</text><text class="chevron">›</text></view></picker>
      </view>
      <view v-if="!retainedPurchase" class="field-block">
        <view class="field-head"><text class="field-label">收件客户</text><text v-if="!readOnly" class="manage-link" @tap="openRecipientEditor(Number(selectedRecipient?.id || 0))">维护发货地址簿</text></view>
        <view class="selector-field recipient-field" @tap="openRecipientSelector"><text :class="{ muted: !selectedRecipientSummary }">{{ selectedRecipientSummary || '搜索并选择收件客户 *' }}</text><text class="chevron">›</text></view>
      </view>
      <view v-if="!stockScenario || (catalogLoaded && catalog.price_tables?.length)" class="price-table-card">
        <view class="price-table-copy"><text class="field-label">当前价格表</text><template v-if="catalogLoaded"><text v-for="table in catalog.price_tables || []" :key="table.id" class="muted">{{ priceTableLabel(table) }}</text></template><text v-if="!catalogLoaded || !catalog.price_tables?.length" class="muted">{{ priceTableEmptyMessage }}</text><text v-if="stockScenario" class="muted">库存代发不重复收取商品货款</text></view>
        <button class="text-button" :disabled="loading || !catalogLoaded || !catalog.price_tables?.length" @tap="openPriceTablePreview">查看价格表</button>
      </view>

      <view v-if="readOnly && catalogLoaded" class="preview-catalog">
        <text class="subtitle">可用商品及规格</text>
        <text v-if="!catalog.product_families.length" class="muted">暂无可用商品</text>
        <view v-for="family in catalog.product_families" :key="family.parent_product_id" class="stock-overview-copy">
          <text>{{ family.customer_product_display_name || family.name }}</text>
          <text v-for="spec in family.specs" :key="`${spec.product_id}:${spec.bom_spec_id || 0}:${spec.bom_variant_id || 0}`" class="muted">{{ productSpecLabel(spec) }}</text>
        </view>
      </view>
      <view class="section-head"><text class="subtitle">商品明细</text><text class="muted">价格由 ERP 自动计算</text></view>
      <view v-for="(line, index) in lines" :key="line.key" class="line-card">
        <view class="line-head"><text class="line-name">商品 {{ index + 1 }}</text><button class="remove" :disabled="readOnly" @tap="removeLine(index)">删除本行</button></view>
        <text class="field-label">商品</text>
        <view class="selector-field" @tap="openProductSelector(line.key)"><text :class="{ muted: !line.product_name }">{{ line.product_name || '搜索并选择商品' }}</text><text class="chevron">›</text></view>
        <text class="field-label">规格</text>
        <view v-if="familyForLine(line)?.specs?.length" class="spec-choice-list">
          <button
            v-for="spec in familyForLine(line)?.specs || []"
            :key="`${line.key}:${spec.bom_spec_id || 0}:${spec.bom_variant_id || 0}:${spec.sku_id || spec.product_id || 0}`"
            class="spec-choice"
            :class="{ selected: selectedSpecForLine(line) === spec }"
            type="button"
            :disabled="readOnly"
            @tap="chooseInlineSpec(line, spec)"
          >
            <text>{{ productSpecLabel(spec) }}</text>
            <text v-if="selectedSpecForLine(line) === spec" class="spec-check">✓</text>
          </button>
        </view>
        <text v-else class="spec-empty">请先选择商品</text>
        <text class="field-label">数量（{{ line.sales_unit || line.inventory_unit || '件' }}）</text>
        <view class="quantity-field"><input v-model.number="line.qty" type="number" :disabled="readOnly || submitting" placeholder="填写数量" @input="invalidatePreview()" /><text>{{ line.sales_unit || line.inventory_unit || '件' }}</text></view>
        <PurchaseProcessingChoice v-if="isProductOrder && !retainedPurchase && selectedSpecForLine(line)?.purchase_processing" :options="selectedSpecForLine(line)!.purchase_processing!" :selection="line.purchase_processing" :purchased="line.qty" :disabled="readOnly || submitting" :quote="previewItemForLine(line)?.processing_quote" @change="value => { line.purchase_processing=value; invalidatePreview() }" />
        <view v-if="stockScenario && stockRow(line) && firstStockLine(line)" class="stock-line-status">
          <text v-if="stockRow(line)!.gap > 0" class="stock-gap">还能安排{{ stockRow(line)!.available }}{{ stockRow(line)!.unit }}，本单{{ stockRow(line)!.requested }}{{ stockRow(line)!.unit }}，还需购货{{ stockRow(line)!.gap }}{{ stockRow(line)!.unit }}。</text>
          <text v-else-if="stockRow(line)!.requested > stockRow(line)!.physical" class="muted">本单还需等{{ stockRow(line)!.requested - stockRow(line)!.physical }}{{ stockRow(line)!.unit }}备货完成，入库齐全后发货。商品货款不重复收取。</text>
        </view>
        <text v-if="!stockScenario && selectedSpecForLine(line)?.price_tiers?.length" class="tier-hint">数量报价：{{ selectedSpecForLine(line)?.price_tiers?.map(tier => `${tierQuantityLabel(tier)} ¥${money(tier.unit_price)}`).join('；') }}</text>
        <OrderItemWeights v-if="previewItemForLine(line)?.weight_snapshot_json" :item="previewItemForLine(line)" />
        <view class="line-price"><text>{{ stockScenario ? '已购商品' : '销售单价（只读）' }}</text><text>{{ stockScenario ? '不重复计货款' : lineUnitPrice(line) > 0 ? `¥${money(lineUnitPrice(line))}` : '自动核价' }}</text><text>小计 {{ stockScenario ? '¥0.00' : lineAmount(line) > 0 ? `¥${money(lineAmount(line))}` : '--' }}</text></view>
      </view>
      <button class="add-line" :disabled="readOnly || submitting" @tap="addLine">新增商品</button>
      <view class="total-card"><text>商品估算合计</text><text class="amount">{{ readOnly ? '提交前核算' : previewing ? '核价中…' : `¥${money(totalAmount)}` }}</text></view>
      <view v-if="preview?.fees" class="fee-breakdown"><text>代发服务费 ¥{{ money(serviceFee) }}</text><text v-if="preview.fees.freight">{{ preview.fees.freight.status === 'free' ? '包邮' : `预估运费 ¥${money(preview.fees.freight.estimated_total_cents / 100)} · 待出账` }}</text><text v-else>运费 ¥{{ money(shippingFee) }}</text><text class="amount">本次应付 ¥{{ money(payableAmount) }}</text><text class="muted">预估运费不计入当前应付，实际运费核对出账后另行收取。</text></view>
      <textarea v-model="note" class="textarea" :disabled="readOnly || submitting" placeholder="订单备注（可选）" @input="saveDraft" />
      <text v-if="selectedSummary" class="selected-summary">已选：{{ selectedSummary }}</text>
      <text v-if="fulfillmentMessage" class="shortage">{{ fulfillmentMessage }}</text>
      <view v-if="showSupplyPreview && previewSupplyRows.length" class="supply-board">
        <view class="section-head"><text class="subtitle">履约来源预览</text><text class="muted">提交后才形成实际占用</text></view>
        <view v-for="item in previewSupplyRows" :key="`supply:${item.product_id}:${item.bom_spec_id || 0}:${item.spec_g}`" class="supply-row">
          <view class="supply-title"><text>{{ item.product_name || `商品 ${item.product_id}` }}</text><text>本次可下单 {{ item.orderableQty }}</text></view>
          <view class="supply-metrics"><text>现货可用 {{ item.stock_available_qty || 0 }}</text><text>工单可预订 {{ item.production_available_qty || 0 }}</text><text>本单拟占用现货 {{ item.stockQty }}</text><text>本单拟占用在制 {{ item.productionQty }}</text></view>
          <text v-for="(allocation, allocationIndex) in item.allocations" :key="`${allocation.processing_request_id}:${allocation.processing_request_item_id}:${allocationIndex}`" class="allocation">{{ directShipAllocationSourceLabel(allocation) }} · 拟预订 {{ allocation.qty }} · 提交后剩余 {{ item.remainingProductionQty }}</text>
        </view>
        <text v-for="table in preview?.price_tables || []" :key="`preview-table:${table.id}`" class="price-source">价格来源：{{ priceTableLabel(table) }}</text>
      </view>
      <view v-if="showSupplyPreview && blockingShortages.length" class="shortage-detail">
        <text v-for="item in blockingShortages" :key="`${item.product_id}:${item.bom_spec_id || 0}`">需求 {{ item.qty }}；成品库存 {{ item.stock_available_qty || 0 }}；在制产出 {{ item.production_available_qty || 0 }}；缺口 {{ Math.max(0, Number(item.qty || 0) - Number(item.available_qty || 0)) }}</text>
      </view>
      <button v-if="(readOnly ? !catalogLoaded : !catalogReady) && !loading" class="secondary" @tap="load">重新加载库存与商品</button>
      <button class="primary submit" :disabled="readOnly || submitting || loading || !catalogReady || openingStockPurchase || (stockScenario && stockHasGap) || Boolean(preview && !preview.can_submit)" @tap="submitRequest">{{ submitting ? '提交中...' : submitTitle }}</button>
      </template>
    </view>

    <view v-if="!showCreate" class="list-panel">
      <text class="title">发货中心</text>
      <view class="filters">
        <input v-model="shipmentQueryInput" class="input" confirm-type="search" placeholder="搜索收件客户/公司、收件人、电话、目的地" @confirm="applyShipmentFilters" />
        <text class="filter-label">按实际发货时间</text>
        <view class="date-presets"><button class="chip" :class="{ active: activeDatePreset === 'today' }" @tap="applyDatePreset('today')">当天</button><button class="chip" :class="{ active: activeDatePreset === 'last3' }" @tap="applyDatePreset('last3')">三天内</button><button class="chip" :class="{ active: activeDatePreset === 'last7' }" @tap="applyDatePreset('last7')">一周内</button><button class="chip" :class="{ active: activeDatePreset === 'month' }" @tap="applyDatePreset('month')">当月</button></view>
        <view class="date-range"><picker mode="date" :value="shippedFrom" @change="setShippedFrom"><view class="picker-field">{{ shippedFrom || '发货开始日期' }}</view></picker><picker mode="date" :value="shippedTo" @change="setShippedTo"><view class="picker-field">{{ shippedTo || '发货结束日期' }}</view></picker></view>
        <view class="filter-actions"><button class="secondary compact" @tap="clearShipmentFilters">清除</button><button class="primary compact" @tap="applyShipmentFilters">查询</button></view>
      </view>
      <text v-if="loading" class="muted">加载中...</text>
      <view v-for="item in requests" :key="item.id" class="request">
        <view class="request-head"><text class="line-name">{{ directShipRequestTitle(item) }}</text><text class="status">{{ directShipProgressLabel(item) }}</text></view>
        <text v-if="item.fulfillment_mode" class="muted">{{ fulfillmentModeLabel(item.fulfillment_mode) }}{{ item.fulfillment_mode === 'stock' ? ' · 已购商品不重复计货款' : '' }}</text>
        <text v-if="item.order_no" class="muted">系统订单：{{ item.order_no }} · 金额 ¥{{ money(item.total_amount) }}</text>
        <text v-for="table in item.price_tables || []" :key="`${item.id}:table:${table.id}`" class="muted">价格快照：{{ priceTableLabel(table) }}</text>
        <text v-if="item.recipient_company" class="muted">收件客户/公司：{{ item.recipient_company }}</text>
        <text class="muted">{{ item.recipient_phone }} · {{ item.province }}{{ item.city }}{{ item.district }}{{ item.detail_address }}</text>
        <view v-for="line in item.items || []" :key="`${line.product_id}:${line.bom_spec_id || 0}:${line.bom_variant_id || 0}:${line.spec_g}`">
          <text class="muted">{{ line.product_name || `商品 ${line.product_id}` }} · {{ directShipItemSpecLabel(line) }} · {{ directShipItemQtyLabel(line) }}</text>
          <OrderItemWeights :item="line" />
          <text v-if="line.production_reserved_qty" class="muted">在制预订 {{ line.production_reserved_qty }} 件，已转成品 {{ line.production_converted_qty || 0 }} 件</text>
          <text v-if="line.production_shortfall_qty" class="shortage">实际入库减少，当前缺口 {{ line.production_shortfall_qty }} 件，请联系工厂处理</text>
        </view>
        <view v-for="pkg in item.packages || []" :key="pkg.id" class="package"><text>{{ pkg.order_no }} · {{ pkg.warehouse }} · {{ directShipStatusLabel(pkg.status) }}</text><text class="muted">{{ orderProgressLabel(pkg) }}</text><text v-for="line in pkg.items || []" :key="`${pkg.id}:item:${line.product_id}:${line.bom_spec_id || 0}:${line.spec_g}`" class="muted">{{ line.product_name }} · {{ directShipItemSpecLabel(line) }} · {{ directShipItemQtyLabel(line) }}</text><text v-for="(line, ix) in pkg.shipped_items || []" :key="`actual:${pkg.id}:${ix}`" class="muted">包裹实发：{{ line.name }} {{ line.spec }} · {{ line.qty }} {{ line.unit }}</text><text v-if="['shipped','delivered'].includes(pkg.status) && !pkg.shipped_items?.length" class="muted">包裹实发数量：未记录</text><text v-if="pkg.shipped_at" class="muted">发货时间：{{ pkg.shipped_at }}</text><text class="muted">{{ pkg.tracking_no ? `${pkg.carrier_name || '承运商待录入'} ${pkg.tracking_no}` : '运单号尚未录入' }}</text><view v-for="(event, index) in pkg.events || []" :key="`${pkg.id}:event:${index}`" class="event"><text class="muted">{{ event.time || '' }} {{ event.description || directShipStatusLabel(event.status) }}</text><text v-if="event.location" class="muted">{{ event.location }}</text></view><text v-if="pkg.tracking_no && !(pkg.events || []).length" class="muted">暂未获取物流轨迹</text></view>
        <button v-if="['pending','reserved','待处理','待发货'].includes(item.status)" class="secondary compact" @tap="cancelRequest(item)">取消发货</button>
      </view>
      <text v-if="!loading && !requests.length" class="muted">暂无发货记录</text>
      <view v-if="totalPages > 1" class="pagination"><text class="muted">共 {{ totalRows }} 条 · 共 {{ totalPages }} 页</text><view class="page-actions"><button class="secondary compact" :disabled="currentPage <= 1 || loading" @tap="goToPage(currentPage - 1)">上一页</button><text class="page-current">第 {{ currentPage }} / {{ totalPages }} 页</text><button class="secondary compact" :disabled="currentPage >= totalPages || loading" @tap="goToPage(currentPage + 1)">下一页</button></view><view class="page-jump"><picker mode="selector" :range="pageLimitLabels" :value="Math.max(0, pageLimitOptions.indexOf(pageLimit))" @change="changePageLimit"><view class="picker-field">每页 {{ pageLimit }} 条</view></picker><input v-model="jumpPage" class="jump-input" type="number" @confirm="goToPage(jumpPage)" /><button class="secondary compact" @tap="goToPage(jumpPage)">跳页</button></view></view>
    </view>

    <text v-if="errorMessage" class="error">{{ errorMessage }}</text>
    <ProductFamilyPickerSheet :visible="productSelectorOpen" :families="catalog.product_families" :customer-id="customerId" :loading="loading" customer-facing-names @close="closeProductSelector" @select="chooseProduct" />
    <view v-if="recipientAccess && recipientSelectorOpen" class="overlay recipient-overlay" @tap.self="closeRecipientSelector">
      <view class="recipient-sheet" @tap.stop>
        <view class="sheet-head"><view><text class="sheet-title">选择收件客户</text><text class="sheet-subtitle">选择后返回录单，已录商品会保留</text></view><text class="sheet-close" @tap="closeRecipientSelector">关闭</text></view>
        <input v-model="recipientQuery" class="search-input" focus confirm-type="search" placeholder="搜索姓名、电话、公司或地址" />
        <scroll-view scroll-y class="recipient-list">
          <view v-for="row in filteredRecipients" :key="row.id" class="recipient-row" @tap="applyRecipientAddress(row)"><view class="recipient-copy"><view class="recipient-head"><text class="recipient-name">{{ row.recipient_name }} · {{ row.phone }}</text><text v-if="row.is_default" class="badge">默认</text></view><text v-if="row.company" class="muted">{{ row.company }}</text><text class="recipient-address">{{ row.province }}{{ row.city }}{{ row.district }}{{ row.detail_address }}</text></view><text v-if="!readOnly" class="edit-link" @tap.stop="openRecipientEditor(row.id)">编辑</text></view>
          <text v-if="!filteredRecipients.length" class="empty">暂无匹配的收件客户</text>
        </scroll-view>
        <button v-if="!readOnly" class="primary" @tap="openRecipientEditor(0)">新增收件客户</button>
      </view>
    </view>
  </view>
</template>

<style scoped>
.inventory-ship-form { display:flex; flex-direction:column; gap:24rpx; min-height:calc(100vh - 230rpx); padding-bottom:18rpx; }
.inventory-ship-card { display:flex; flex-direction:column; gap:16rpx; padding:26rpx; border-radius:22rpx; background:#fff; }
.inventory-ship-product { display:flex; flex-direction:row; align-items:center; gap:26rpx; }
.inventory-ship-image { width:130rpx; height:142rpx; flex:none; border-radius:12rpx; }
.inventory-ship-copy { display:flex; flex-direction:column; gap:10rpx; }
.inventory-ship-name { font-size:34rpx; font-weight:700; color:#2b2118; }
.inventory-ship-stock { font-size:30rpx; font-weight:700; color:#17613f; }
.inventory-ship-quantity.quantity-field { padding:14rpx 18rpx; }
.inventory-ship-quantity input { font-size:42rpx; font-weight:650; }
.inventory-ship-fees { font-size:25rpx; color:#5d5249; }
.inventory-ship-submit { margin-top:auto; padding-top:28rpx; }
.inventory-ship-submit .primary { width:100%; background:#4a2819; color:#fff; border-radius:16rpx; font-weight:700; }
.inventory-ship-submit .primary[disabled] { background:#decfc5; color:#56473e; opacity:1; }

.stock-overview{display:flex;flex-direction:column;gap:18rpx;padding:24rpx;border:2rpx solid #b5cdbc;border-radius:16rpx;background:#f2f8f3}.stock-overview-row{display:flex;align-items:center;justify-content:space-between;gap:16rpx;padding:16rpx 0;border-top:1rpx solid #d8e5dc}.stock-selected{padding:18rpx 14rpx;border-radius:10rpx;background:#e3f0e6}.stock-overview-copy{display:flex;flex:1;min-width:0;flex-direction:column;gap:8rpx}.stock-remaining{font-size:42rpx;font-weight:850;color:#245c41;white-space:nowrap}.stock-unit{font-size:23rpx;margin-left:8rpx;font-weight:500}.stock-line-status{display:flex;flex-direction:column;gap:14rpx}.stock-gap{display:block;padding:16rpx;border-radius:10rpx;background:#fff1ee;color:#b42318;font-size:25rpx;line-height:1.6}.purchase-hint{display:block;padding:18rpx;border-radius:10rpx;background:#eff6f0;color:#42644e;line-height:1.7;font-size:24rpx}
.workspace{display:flex;flex-direction:column;gap:18rpx}.order-panel,.list-panel{display:flex;flex-direction:column;gap:22rpx;padding:28rpx;border:1rpx solid #dce5df;border-radius:20rpx;background:#fff}.title{font-size:38rpx;font-weight:900;color:#173126}.subtitle{font-size:31rpx;font-weight:850;color:#173126}.field-block,.price-table-copy,.line-card,.filters,.request,.package,.event{display:flex;flex-direction:column;gap:12rpx}.field-head,.section-head,.line-head,.line-price,.total-card,.request-head,.sheet-head,.recipient-head,.recipient-row{display:flex;align-items:center;justify-content:space-between;gap:14rpx}.field-label,.line-name{font-weight:800;color:#29483a}.manage-link,.edit-link,.text-button{color:#28624a;font-weight:750}.selector-field,.quantity-field,.input,.textarea,.picker-field,.search-input{width:100%;min-height:86rpx;padding:0 22rpx;border:1rpx solid #d6e0da;border-radius:13rpx;box-sizing:border-box;background:#fafcfb}.selector-field,.quantity-field{display:flex;align-items:center;justify-content:space-between;gap:16rpx}.selector-field text:first-child{flex:1}.chevron{color:#718078;font-size:38rpx}.price-table-card{display:flex;align-items:center;justify-content:space-between;gap:18rpx;padding:22rpx;border:1rpx solid #dbe5df;border-radius:16rpx;background:#f7faf8}.text-button{min-width:150rpx;min-height:62rpx;margin:0;padding:0 12rpx;border:1rpx solid #b8cec1;border-radius:10rpx;background:#fff;font-size:23rpx}.text-button::after,.remove::after,.spec-choice::after{border:0}.line-card{padding:24rpx;border:1rpx solid #dbe5df;border-radius:18rpx;background:#fbfdfc}.remove{min-height:58rpx;margin:0;padding:0 18rpx;border:1rpx solid #e2c5c0;border-radius:10rpx;background:#fff;color:#9e3e35;font-size:23rpx}.spec-choice-list{display:flex;flex-wrap:wrap;gap:12rpx}.spec-choice{display:flex;align-items:center;gap:10rpx;min-height:64rpx;margin:0;padding:0 20rpx;border:1rpx solid #cddbd3;border-radius:12rpx;background:#fff;color:#29483a;font-size:24rpx}.spec-choice.selected{border-color:#28624a;background:#eaf4ee;color:#1f5d42;font-weight:800}.spec-check{color:#17603f}.spec-empty,.tier-hint,.selected-summary,.muted{color:#74827a;font-size:23rpx;line-height:1.55}.quantity-field input{flex:1}.line-price{padding-top:10rpx;color:#53675d;font-size:23rpx}.line-price text:nth-child(2),.amount{color:#17603f;font-weight:900}.add-line{min-height:76rpx;margin:0;border:1rpx dashed #7ea28e;border-radius:12rpx;background:#fff;color:#28624a;font-size:26rpx}.total-card{padding:24rpx;border-radius:16rpx;background:#eaf4ee;color:#244839;font-size:29rpx;font-weight:850}.amount{font-size:34rpx}.textarea{min-height:120rpx;padding-top:18rpx}.primary,.secondary{min-height:76rpx;margin:0;border-radius:12rpx;font-size:26rpx}.primary{background:#28624a;color:#fff}.secondary{border:1rpx solid #cbd8d1;background:#fff;color:#315844}.submit{margin-top:2rpx}.error,.shortage{padding:18rpx;border-radius:10rpx;color:#b42318;background:#fff4f1;font-size:24rpx}.ready{color:#28624a}.filters{padding:18rpx;background:#fafcfb;border-radius:12rpx}.date-presets,.date-range,.filter-actions,.page-actions,.page-jump{display:flex;gap:12rpx}.date-range picker,.filter-actions button,.page-actions button{flex:1}.chip{min-height:56rpx;margin:0;padding:0 14rpx;border:1rpx solid #d4ded8;border-radius:30rpx;background:#fff;font-size:22rpx}.chip.active{background:#e6f2eb;color:#28624a}.compact{min-height:60rpx}.request,.package{padding:20rpx;border:1rpx solid #e2e8e4;border-radius:12rpx}.package{background:#f8faf9}.status{color:#28624a;font-weight:800}.pagination{display:flex;flex-direction:column;gap:14rpx}.page-current{display:flex;align-items:center}.page-jump{align-items:center}.page-jump picker{flex:1}.jump-input{width:120rpx;min-height:60rpx;border:1rpx solid #d5ddd8;border-radius:8rpx;text-align:center}.overlay{position:fixed;inset:0;z-index:1110;display:flex;align-items:flex-end;background:rgba(16,28,22,.48)}.recipient-sheet{width:100%;max-height:82vh;padding:28rpx 28rpx calc(24rpx + env(safe-area-inset-bottom));border-radius:24rpx 24rpx 0 0;box-sizing:border-box;background:#fff}.sheet-title,.sheet-subtitle{display:block}.sheet-title{font-size:32rpx;font-weight:850;color:#173126}.sheet-subtitle{margin-top:6rpx;color:#7a8880;font-size:22rpx}.sheet-close{padding:12rpx;color:#607268}.search-input{margin:18rpx 0}.recipient-list{height:46vh}.recipient-row{padding:20rpx 8rpx;border-bottom:1rpx solid #edf1ee}.recipient-copy{display:flex;flex:1;flex-direction:column;gap:8rpx}.recipient-name{font-size:28rpx;font-weight:800;color:#213b2f}.recipient-address{color:#53655b;font-size:24rpx}.badge{padding:3rpx 10rpx;border-radius:999rpx;background:#e6f3eb;color:#28624a;font-size:20rpx}.empty{display:block;padding:70rpx 20rpx;color:#7d8982;text-align:center}
.shortage-detail{display:flex;flex-direction:column;gap:8rpx;padding:18rpx;border-radius:10rpx;color:#b42318;background:#fff4f1;font-size:24rpx}
.scenario-card,.fee-breakdown{display:flex;flex-direction:column;gap:14rpx;padding:22rpx;border:1rpx solid #cbded2;border-radius:14rpx;background:#f1f8f4}
.supply-board{display:flex;flex-direction:column;gap:14rpx;padding:22rpx;border:1rpx solid #dac5ad;border-radius:16rpx;background:#fffaf3}.supply-row{display:flex;flex-direction:column;gap:10rpx;padding-top:14rpx;border-top:1rpx solid #eadfd1}.supply-title{display:flex;justify-content:space-between;gap:12rpx;font-weight:850}.supply-metrics{display:grid;grid-template-columns:1fr 1fr;gap:8rpx;color:#665749;font-size:22rpx}.allocation,.price-source{color:#8a5d30;font-size:22rpx}
</style>
