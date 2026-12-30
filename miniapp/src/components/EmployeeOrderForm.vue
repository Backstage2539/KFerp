<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import EmployeePurchaseProcessing from './EmployeePurchaseProcessing.vue'
import EmployeeFreightEstimate from './EmployeeFreightEstimate.vue'
import {emptyFreightState,freightStateFromOrder} from '../utils/orderFreight'
import type {FreightSnapshot} from '../api/customerPortal'
import EmployeeVoucherPreview from './EmployeeVoucherPreview.vue'
import { chooseEmployeePaymentVoucher, employeePaymentNeedsVoucher } from '../utils/employeePaymentVoucher'
import { isFreeSampleOrder } from '../utils/sampleSettlement'
function isFrozenConversion(item: EmployeeOrderDraftItem) { return ['converted_tier','bom_tier'].includes(item.price_selection_mode || '') && item.spec_conversion?.reprice === false && isEditMode.value }
import { priceTableGroups, priceTableLabel, replaceSelectedPriceTable, type PriceTableGroup } from '../utils/priceTables'
import { prepaymentPresets, prepaymentByRate } from '../utils/prepayment'
import { employeeOrderFinance, employeePaymentOptions } from '../utils/employeeOrderFinance'
import EmployeeCustomerEditor from './EmployeeCustomerEditor.vue'
import ProductFamilyPickerSheet from './ProductFamilyPickerSheet.vue'
import {
  createEmployeeOrder,
  deleteEmployeeOrderDraft,
  fetchEmployeeCustomers,
  fetchEmployeeOrderDraft,
  fetchEmployeeOrderDetail,

  saveEmployeeOrderDraft,
  updateEmployeeOrder,
  type EmployeeCustomer,
  type EmployeeCustomersResponse,
  type EmployeeOrderCustomer,
  type EmployeeOrderDetail,
  type EmployeeOrderDraft,
  type EmployeeOrderDraftItem,
  type EmployeeOrderDraftPayload,
  type EmployeeOrderForm,
  type EmployeeOrderFinanceReview,
  type EmployeeOrderProductFamily,
  type EmployeeOrderProductSpec,
} from '../api/customerPortal'
import { isAuthenticationExpiredRequestError, MiniRequestError } from '../api/client'
import EmployeeRecipientGate from './EmployeeRecipientGate.vue'
import { consentScope, hasRecipientConsent } from '../utils/recipientConsent'
import PullUpBrandFooter from './PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../composables/usePullUpBrandGesture'
import {
  buildEmployeeOrderItemsPayload,
  applyEmployeeOrderQuantityChange,
  chooseEmployeeOrderPriceTier,
  createEmployeeOrderItem,
  customerProductFamilies,
  customerShippingDefaults,
  defaultProductSpec,
  employeeOrderItemForSpecSelection,
  employeeOrderItemsTotal,
  employeeOrderGrandTotal,
  employeeOrderItemDiscountAmount,
  employeeOrderEditableOrderDiscount,
  employeeOrderOutsourceTotal,
  employeeOrderProductFamilyKey,
  employeeOrderShippingChanged,
  employeeOrderCopyPayload,
  copyEmployeeOrderItems,
  filterEmployeeOrderCustomers,
  hydrateEmployeeOrderEditItems,
  isEmployeeOrderNonNegativeMoney,
  isEmployeeOrderUnitPriceValid,
  productSpecLabel,
  preserveEmployeeOrderDraftItemsForMissingCustomer,
  revalidateEmployeeOrderItems,
  repriceEmployeeCustomerItems,
  restoreEmployeeOrderAutomaticPrice,
  salesUnitLabel,
  shanghaiToday,
  type EmployeeOrderShippingSnapshot,
} from '../utils/employeeOrder'
import { useSessionStore } from '../stores/session'

import { fetchEntryBase, fetchEntryCatalog, fetchEntryPriceTables, fetchEntryWarehouses, peekEntryCatalog } from '../api/employeeEntry'
import { takeOrderForEditor } from '../utils/employeeOrderHandoff'
import { takeHomeOrderEntry, type HomeOrderBase } from '../utils/homeOrderHandoff'

const props = defineProps<{
  options?: { home_entry?: string; edit_id?: string | number; copy_id?: string | number }
  resumeVersion?: number
  embedded?: boolean
}>()
const emit = defineEmits<{ exit: []; submitted: [] }>()

type HomeSelection = NonNullable<ReturnType<typeof takeHomeOrderEntry>>['selection']

const session = useSessionStore()
const recipientAllowed = computed(() => hasRecipientConsent(session))
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const formData = ref<EmployeeOrderForm>()
const customerContext = ref<EmployeeCustomersResponse>()
const loading = ref(false)
const productCatalogLoading = ref(false)
const earlyPriceTablesReady = ref(false)
const cachedPricePreview = shallowRef<Pick<EmployeeOrderForm, 'price_table_options' | 'selected_price_table_ids'>>()
const priceTablePickerDisabled = computed(() => productCatalogLoading.value && !earlyPriceTablesReady.value)
const warehouseLoading = ref(false)
const warehouseError = ref('')
const pendingEditCatalog = ref<EmployeeOrderDetail>()
const saving = ref(false)
const voucherUploading = ref(false)
const voucherTempPath = ref('')
const originalPaymentStatusID = ref(0)
const savingDraft = ref(false)
const clearingDraft = ref(false)
const loadError = ref('')
const authExpired = ref(false)
const customerSelectorOpen = ref(false)
const customerSelectorBusy = ref(false)
const editCustomers = ref<EmployeeOrderCustomer[]>([])
const originalCustomerID = ref(0)
const originalWarehouseCode = ref('')
const originalTotal = ref('')
const financeReview = ref<EmployeeOrderFinanceReview>()
const finance = computed(() => employeeOrderFinance(financeReview.value))
const customerQuery = ref('')
const productSelectorOpen = ref(false)
const editingItemKey = ref('')
const customerEditorOpen = ref(false)
const editingCustomerID = ref(0)
const editingCustomerMode = ref<'create' | 'edit'>('create')
const quantityInputs = ref<Record<string, string>>({})
const draftRecord = ref<EmployeeOrderDraft | null>(null)
const editOrderID = ref(0)
const copyOrderID = ref(0)
const preservedOutsourceTotal = ref(0)
const preservedRoundToInt = ref(false)
const editingSampleOrder = ref(false)
const isEditMode = computed(() => editOrderID.value > 0)
const isCopyMode = computed(() => copyOrderID.value > 0 && !isEditMode.value)
const canCreateCustomer = computed(() => session.permissions.includes('customers.read')
  && session.permissions.includes('customers.write'))
let customerEditorIntentSequence = 0
let customerContextLoadPromise: Promise<boolean> | undefined
let catalogRevision = ''
let pickerRevision = ''
let pickerCheck: Promise<boolean> | undefined
let selectingCustomerCatalog: Promise<boolean> | undefined
let pickerIntent = 0
let productCatalogLoadSequence = 0
let warehouseLoadSequence = 0
let recipientRevision = 0
let routeLoaded = false
let homeEntryID = ''
let formLoadingRevision: number | undefined

function emptyShippingSnapshot(): EmployeeOrderShippingSnapshot {
  return {
    receiver_name: '',
    receiver_phone: '',
    receiver_address: '',
    receiver_company: '',
  }
}

const shippingBaseline = ref<EmployeeOrderShippingSnapshot>(emptyShippingSnapshot())

const receiptMethods = ['微信支付', '支付宝', '银行转账', '对公银行', '现金', 'POS刷卡', '其他']
const freeSampleSettlement = computed(() => isFreeSampleOrder(editingSampleOrder.value,form.value.items.map(item=>Number(item.unit_price)),Number(form.value.shipping_amount || 0),preservedOutsourceTotal.value + Number(form.value.other_fee || 0),orderGrandTotal.value))
const paymentOptions = computed(() => employeePaymentOptions(formData.value?.pay_statuses || [], originalPaymentStatusID.value))
const selectedPaymentStatus = computed(() => freeSampleSettlement.value ? '无需收款' : formData.value?.pay_statuses.find(s => s.id === form.value.pay_status_id)?.name || '')
// WeChat can hoist a minified loop variable over the voucher import in validateOrder.
const needsPaymentVoucher = computed(() => !newRetainedOrder.value && employeePaymentNeedsVoucher(selectedPaymentStatus.value))
async function choosePaymentVoucher() {
  if (voucherUploading.value || saving.value) return
  voucherUploading.value = true
  const revision = recipientRevision
  const customerID = form.value.customer_id
  try {
    const asset = await chooseEmployeePaymentVoucher(session.token, editOrderID.value)
    if (revision === recipientRevision && asset && customerID === form.value.customer_id) {
      voucherTempPath.value = asset.tempPath
      form.value.payment_voucher_asset_id = asset.id
    }
  } catch (cause) {
    if (revision !== recipientRevision) return
    uni.showToast({ title: cause instanceof Error ? cause.message : '凭证上传失败，请重试', icon: 'none' })
  } finally {
    if (revision === recipientRevision) voucherUploading.value = false
  }
}
function selectPaymentStatus(event: { detail: { value: string | number } }) {
  form.value.pay_status_id = paymentOptions.value[Number(event.detail.value)]?.id || 0
  if (!selectedPaymentStatus.value.includes('预付款')) prepaymentRate.value = 0
}

function createOrderForm(): EmployeeOrderDraftPayload {
  return {
    selected_price_table_ids: [],
    order_date: shanghaiToday(),
    customer_id: 0,
    delivery_mode: 'ship',
    delivery_warehouse_code: '',
    source_id: 0,
    order_type_id: 0,
    pay_status_id: 0,
    prepayment_amount: 0,
    payment_method: '',
    ship_status_id: 0,
    receiver_name: '',
    receiver_phone: '',
    receiver_address: '',
    receiver_company: '',
    freight_state:emptyFreightState(),
    shipping_amount: 0,
    discount_amount: 0,
    other_fee: 0,
    other_fee_note: '',
    notes: '',
    items: [createEmployeeOrderItem()],
  }
}

const form = ref<EmployeeOrderDraftPayload>(createOrderForm())
const retainedOrder = computed(() => form.value.delivery_mode === 'customer_stock')
const newRetainedOrder = computed(() => retainedOrder.value && !isEditMode.value)
const editCustomerChanged = computed(() => isEditMode.value && form.value.customer_id !== originalCustomerID.value)
const needsWarehouseSelection = computed(() => newRetainedOrder.value || (retainedOrder.value && editCustomerChanged.value))
const deliveryWarehouses = computed(() => formData.value?.delivery_warehouses || [])
const deliveryWarehouseIndex = computed(() => deliveryWarehouses.value.findIndex(row => row.code === form.value.delivery_warehouse_code))
function selectDeliveryMode(event: { detail: { value: string | number } }) {
  const retained = Number(event.detail.value) === 1
  form.value.delivery_mode = retained ? 'customer_stock' : 'ship'
  form.value.delivery_warehouse_code = ''
  if (retained) {
    prepaymentRate.value = 0
    form.value.shipping_amount = 0
    form.value.freight_state = emptyFreightState()
    form.value.prepayment_amount = 0
    form.value.pay_status_id = 0
    form.value.payment_method = ''
  } else applyDefaultOptions()
}
function selectDeliveryWarehouse(event: { detail: { value: string | number } }) {
  form.value.delivery_warehouse_code = deliveryWarehouses.value[Number(event.detail.value)]?.code || ''
}
const orderFreight=ref<FreightSnapshot|undefined>()
const freightLocked = computed(() => !financeReview.value && !!orderFreight.value?.edit_locked)
const freightEstimator=ref<InstanceType<typeof EmployeeFreightEstimate>|null>(null)
let lastSubmission:{fingerprint:string;key:string}|undefined
const freightItems=computed(()=>form.value.items.filter(i=>Number(i.product_id)>0&&Number(i.qty)>0).map(i=>({product_id:Number(i.product_id),bom_spec_id:Number(i.bom_spec_id||0),bom_variant_id:Number(i.bom_variant_id||0),qty:Number(i.qty),purchase_processing:i.purchase_processing,name:String(i.product_name||'')})))


const namedPriceTableGroups = computed(() => priceTableGroups(cachedPricePreview.value?.price_table_options ?? formData.value?.price_table_options ?? []))
const selectedCustomer = computed(() => formData.value?.customers.find(
  (row) => Number(row.id) === Number(form.value.customer_id),
))
const filteredCustomers = computed(() => filterEmployeeOrderCustomers(
  isEditMode.value ? editCustomers.value : formData.value?.customers || [],
  customerQuery.value,
))
const productFamilies = computed(() => customerProductFamilies(
  formData.value?.product_families || [],
  form.value.customer_id,
))
const editingItem = computed(() => form.value.items.find((item) => item.key === editingItemKey.value))
const prepaymentRate = ref(0)
function selectPrepaymentStatus() {
  if (Number(form.value.prepayment_amount) <= 0) return
  const status = formData.value?.pay_statuses.find(item => item.name.includes('预付款'))
  if (status) form.value.pay_status_id = status.id
}
function applyPrepaymentPreset(rate: number) {
  prepaymentRate.value = rate
  form.value.prepayment_amount = prepaymentByRate(orderGrandTotal.value, rate)
  selectPrepaymentStatus()
}
function onManualPrepayment() {
  prepaymentRate.value = 0
  selectPrepaymentStatus()
}
const orderItemsTotal = computed(() => employeeOrderItemsTotal(form.value.items))
const orderGrandTotal = computed(() => employeeOrderGrandTotal(
  form.value.items,
  retainedOrder.value ? 0 : Number(form.value.shipping_amount || 0),
  Number(form.value.discount_amount || 0),
  preservedOutsourceTotal.value,
  preservedRoundToInt.value,
  Number(form.value.other_fee || 0),
))
watch(orderGrandTotal, () => { if (prepaymentRate.value) applyPrepaymentPreset(prepaymentRate.value) })
watch(freeSampleSettlement,(free,previous)=>{
 if(free) form.value.pay_status_id=formData.value?.pay_statuses.find(item=>['已收款','已付款'].includes(item.name))?.id || form.value.pay_status_id
 else if(previous) form.value.pay_status_id=formData.value?.pay_statuses.find(item=>['未收款','未付款'].includes(item.name))?.id || form.value.pay_status_id
})

function currentShippingSnapshot(): EmployeeOrderShippingSnapshot {
  return {
    receiver_name: form.value.receiver_name,
    receiver_phone: form.value.receiver_phone,
    receiver_address: form.value.receiver_address,
    receiver_company: form.value.receiver_company,
  }
}

function applyCustomerShipping(customer: EmployeeOrderCustomer) {
  const defaults = customerShippingDefaults(customer)
  Object.assign(form.value, defaults)
  shippingBaseline.value = { ...defaults }
}

function familyForItem(item: EmployeeOrderDraftItem): EmployeeOrderProductFamily | undefined {
  return productFamilies.value.find((family) => employeeOrderProductFamilyKey(family) === item.product_family_key)
}

function specLabelsForItem(item: EmployeeOrderDraftItem): string[] {
  return familyForItem(item)?.specs.map(productSpecLabel) || []
}

function purchaseOptions(item:EmployeeOrderDraftItem) {return familyForItem(item)?.specs.find(s=>s.bom_variant_id && s.bom_variant_id===item.bom_variant_id)?.purchase_processing}

function selectedSpecIndexForItem(item: EmployeeOrderDraftItem): number {
  const family = familyForItem(item)
  return Math.max(0, family?.specs.findIndex(
    (spec) => item.migration_state === 'cutover'
      ? Number(spec.bom_spec_id || 0) === Number(item.bom_spec_id || 0)
      : Number(spec.product_id || spec.sku_id) === Number(item.product_id),
  ) ?? 0)
}

function priceTierChoicesForItem(item: EmployeeOrderDraftItem) {
  const family = familyForItem(item)
  const spec = family?.specs.find((candidate) => item.migration_state === 'cutover'
    ? Number(candidate.bom_spec_id || 0) === Number(item.bom_spec_id || 0)
    : Number(candidate.product_id || candidate.sku_id) === Number(item.product_id))
  return (spec?.tiers || []).filter((tier) => String(tier.price_row_key || '').trim() && Number(tier.unit_price || tier.price || 0) > 0)
}

function priceTierLabel(tier: NonNullable<EmployeeOrderProductSpec['tiers']>[number]): string {
  const minimum = Number(tier.min_qty ?? tier.min ?? 0)
  const maximum = Number(tier.max_qty ?? tier.max ?? 0)
  const range = maximum > 0 ? `${minimum}–${maximum}` : `${minimum}+`
  const label = String((tier as typeof tier & { tier_label?: string }).tier_label || '').trim() || '价格档'
  return `${label}（${range}，¥${Number(tier.unit_price || tier.price || 0).toFixed(2)}）`
}

function priceTierPickerLabels(item: EmployeeOrderDraftItem): string[] {
  const automatic = item.price_selection_mode === 'tier' || item.price_selection_mode === 'manual'
    ? `恢复自动匹配（${Number(item.unit_price || 0).toFixed(2)}）`
    : `按数量自动匹配（${Number(item.unit_price || 0).toFixed(2)}）`
  return [automatic, ...priceTierChoicesForItem(item).map(priceTierLabel)]
}

function selectedPriceTierIndex(item: EmployeeOrderDraftItem): number {
  if (item.price_selection_mode !== 'tier') return 0
  return priceTierChoicesForItem(item).findIndex((tier) => tier.price_row_key === item.selected_price_row_key) + 1
}

function choosePriceTier(item: EmployeeOrderDraftItem, event: unknown) {
  const index = Number(employeeOrderInputValue(event) || 0)
  const tiers = priceTierChoicesForItem(item)
  const next = index <= 0
    ? restoreEmployeeOrderAutomaticPrice(item, familyForItem(item))
    : chooseEmployeeOrderPriceTier(item, familyForItem(item), String(tiers[index - 1]?.price_row_key || ''))
  Object.assign(item, next)
}

function displayedSalesUnit(item: EmployeeOrderDraftItem): string {
  return salesUnitLabel(item.sales_unit)
}

function hasPendingQuantity(item: EmployeeOrderDraftItem): boolean {
  return Object.prototype.hasOwnProperty.call(quantityInputs.value, item.key)
}

function quantityInputValue(item: EmployeeOrderDraftItem): number | string {
  if (hasPendingQuantity(item)) return quantityInputs.value[item.key]
  return Number(item.qty) > 0 ? item.qty : ''
}

function unitPriceInputValue(item: EmployeeOrderDraftItem): number | string {
  if (hasPendingQuantity(item)) return ''
  return Number(item.unit_price) > 0 || (editingSampleOrder.value && item.price_override && Number(item.unit_price) === 0) ? item.unit_price : ''
}

function clearPendingQuantity(item: EmployeeOrderDraftItem) {
  const next = { ...quantityInputs.value }
  delete next[item.key]
  quantityInputs.value = next
}

function employeeOrderInputValue(event: unknown): number | string {
  const detail = (event as { detail?: unknown } | undefined)?.detail
  if (detail && typeof detail === 'object' && 'value' in detail) {
    const value = (detail as { value?: unknown }).value
    return typeof value === 'number' || typeof value === 'string' ? value : ''
  }
  return ''
}

function upsertOrderCustomer(customer: EmployeeCustomer) {
  if (!formData.value) return
  const index = formData.value.customers.findIndex((row) => Number(row.id) === Number(customer.id))
  if (index >= 0) {
    const current = formData.value.customers[index]
    formData.value.customers.splice(index, 1, {
      ...current,
      ...customer,
      can_maintain: customer.can_maintain ?? current.can_maintain,
    })
  } else {
    formData.value.customers.unshift({ ...customer, can_maintain: customer.can_maintain ?? true })
  }
}

const canSearchCustomer = computed(() => recipientAllowed.value && !loadError.value && !saving.value
  && (loading.value ? !isCopyMode.value && !isEditMode.value : !!formData.value)
  && (!isEditMode.value || (!productCatalogLoading.value && !voucherUploading.value && !finance.value.blocked)))

async function openCustomerSelector() {
  if (!canSearchCustomer.value) return
  const intent = ++customerEditorIntentSequence
  customerQuery.value = ''
  customerSelectorOpen.value = true
  if (!isEditMode.value) return
  // Defer the authorized customer list until an employee actually wants to switch.
  customerSelectorBusy.value = true
  try {
    const data = await fetchEntryBase(session.token)
    if (intent !== customerEditorIntentSequence) return
    editCustomers.value = data.customers || []
  } catch (cause) {
    if (intent !== customerEditorIntentSequence) return
    closeCustomerSelector()
    uni.showToast({ title: cause instanceof Error ? cause.message : '客户列表加载失败', icon: 'none' })
  } finally {
    if (intent === customerEditorIntentSequence) customerSelectorBusy.value = false
  }
}

function closeCustomerSelector() {
  customerEditorIntentSequence += 1
  customerSelectorBusy.value = false
  customerSelectorOpen.value = false
}

async function replaceOrderCustomer(customerID: number) {
  if (customerID === form.value.customer_id) {
    closeCustomerSelector()
    return
  }
  const target = editCustomers.value.find(customer => Number(customer.id) === customerID)
  if (!target || !customerSelectorOpen.value || customerSelectorBusy.value || !canSearchCustomer.value) return
  const intent = ++customerEditorIntentSequence
  customerSelectorBusy.value = true
  try {
    // Keep the entire original draft in place until the new catalog is available.
    const catalog = await fetchEntryCatalog(session.token, customerID, [])
    if (intent !== customerEditorIntentSequence || !formData.value) return
    const families = catalog.product_families || []
    const items = repriceEmployeeCustomerItems(form.value.items, families, customerID)
    closeProductSelector()
    pendingEditCatalog.value = undefined
    catalogRevision = catalog.selected_revision || catalog.revision
    formData.value = {
      ...formData.value, customers: [target], delivery_warehouses: [],
      product_families: families, price_table_options: catalog.price_table_options || [],
    }
    form.value.customer_id = customerID
    form.value.selected_price_table_ids = catalog.selected_price_table_ids || []
    form.value.delivery_warehouse_code = customerID === originalCustomerID.value ? originalWarehouseCode.value : ''
    form.value.items = items
    quantityInputs.value = {}
    form.value.freight_state = emptyFreightState()
    form.value.shipping_amount = 0
    applyCustomerShipping(target)
    closeCustomerSelector()
    void loadCustomerWarehouses(customerID)
    uni.showToast({ title: items.some(item => item.validation_error)
      ? '部分商品需重新选择，请核对' : '已更新客户资料和价格，请核对', icon: 'none' })
  } catch (cause) {
    if (intent !== customerEditorIntentSequence) return
    uni.showToast({ title: cause instanceof Error ? cause.message : '新客户目录加载失败，请重试', icon: 'none' })
  } finally {
    if (intent === customerEditorIntentSequence) customerSelectorBusy.value = false
  }
}

function clearUnavailableCustomerData(cause: unknown) {
  if (!(cause instanceof MiniRequestError) || ![401, 403, 404].includes(cause.statusCode)) return false
  ++productCatalogLoadSequence
  ++warehouseLoadSequence
  cachedPricePreview.value = undefined
  catalogRevision = ''
  productCatalogLoading.value = false
  warehouseLoading.value = false
  if (formData.value) {
    formData.value.product_families = []
    formData.value.price_table_options = []
    formData.value.delivery_warehouses = []
  }
  form.value.selected_price_table_ids = []
  closeProductSelector()
  if (cause.statusCode === 401) session.clearSession()
  return true
}

async function loadCustomerWarehouses(customerID: number, pending?: ReturnType<typeof fetchEntryWarehouses>) {
  const sequence = ++warehouseLoadSequence
  const revision = recipientRevision
  function isCurrent() {
    return revision === recipientRevision && sequence === warehouseLoadSequence && customerID === Number(form.value.customer_id)
  }
  warehouseLoading.value = true
  warehouseError.value = ''
  try {
    const data = await (pending ?? fetchEntryWarehouses(session.token, customerID))
    if (isCurrent() && formData.value) formData.value.delivery_warehouses = data.delivery_warehouses || []
  } catch (cause) {
    if (!isCurrent()) return
    if (formData.value) formData.value.delivery_warehouses = []
    const message = cause instanceof Error ? cause.message : '客户仓库加载失败'
    warehouseError.value = message
    if (clearUnavailableCustomerData(cause)) uni.showToast({ title: message, icon: 'none' })
  } finally {
    if (isCurrent()) warehouseLoading.value = false
  }
}

async function showPriceTablesWhenReady(customerID: number, sequence: number, request: ReturnType<typeof fetchEntryPriceTables>) {
  try {
    const prices = await request
    if (sequence !== productCatalogLoadSequence || Number(form.value.customer_id) !== customerID
      || !formData.value || !productCatalogLoading.value) return
    cachedPricePreview.value = undefined
    formData.value.price_table_options = prices.price_table_options || []
    form.value.selected_price_table_ids = prices.selected_price_table_ids || []
    earlyPriceTablesReady.value = true
  } catch (cause) {
    if (sequence !== productCatalogLoadSequence || Number(form.value.customer_id) !== customerID) return
    // A full catalog can still provide prices when the summary request fails.
    if (cause instanceof MiniRequestError && [401, 403].includes(cause.statusCode)) {
      clearUnavailableCustomerData(cause)
      uni.showToast({ title: cause.message, icon: 'none' })
    }
  }
}

async function loadCustomerProductCatalog(
  targetCustomerID: number, loadWarehouses = true, selection?: HomeSelection, showDefaultTables = false,
): Promise<boolean> {
  if (!recipientAllowed.value) return false
  const sequence = ++productCatalogLoadSequence
  productCatalogLoading.value = true
  earlyPriceTablesReady.value = false
  cachedPricePreview.value = undefined
  try {
    if (showDefaultTables) {
      const cached = peekEntryCatalog(session.token, targetCustomerID)
      let prices = selection?.priceTables
      if (cached) {
        cachedPricePreview.value = { price_table_options: cached.price_table_options, selected_price_table_ids: cached.selected_price_table_ids }
      } else if (!selection) {
        prices = fetchEntryPriceTables(session.token, targetCustomerID)
      }
      if (prices) void showPriceTablesWhenReady(targetCustomerID, sequence, prices)
    }
    const catalog = selection?.catalog ?? fetchEntryCatalog(session.token, targetCustomerID, form.value.selected_price_table_ids || [])
    if (loadWarehouses) void loadCustomerWarehouses(targetCustomerID, selection?.warehouses)
    const data = await catalog
    if (sequence !== productCatalogLoadSequence || Number(form.value.customer_id) !== targetCustomerID) return false
    if (!formData.value) return false
    const verifiedRevision = data.selected_revision || data.revision
    if (verifiedRevision === catalogRevision) return true
    catalogRevision = verifiedRevision
    form.value.selected_price_table_ids = data.selected_price_table_ids || []
    if (data.catalog_updated) uni.showToast({ title: '价格表已更新，请核对商品和价格', icon: 'none' })
    formData.value = {
      ...formData.value,
      ...data,
      delivery_warehouses: formData.value.delivery_warehouses,
      customers: data.customers || formData.value.customers || [],
      sources: data.sources || formData.value.sources || [],
      order_types: data.order_types || formData.value.order_types || [],
      pay_statuses: data.pay_statuses || formData.value.pay_statuses || [],
      ship_statuses: data.ship_statuses || formData.value.ship_statuses || [],
      product_families: data.product_families || [],
    }
    return true
  } catch (cause) {
    if (sequence !== productCatalogLoadSequence || Number(form.value.customer_id) !== targetCustomerID) return false
    if (cause instanceof MiniRequestError && cause.statusCode === 400 && form.value.selected_price_table_ids?.length && /价格表/.test(cause.message)) {
      form.value.selected_price_table_ids = []
      return await loadCustomerProductCatalog(targetCustomerID, false)
    }
    clearUnavailableCustomerData(cause)
    uni.showToast({ title: cause instanceof Error ? cause.message : '客户可售商品加载失败', icon: 'none' })
    return false
  } finally {
    if (sequence === productCatalogLoadSequence) {
      cachedPricePreview.value = undefined
      productCatalogLoading.value = false
    }
  }
}

function selectedNamedPriceTable(group: PriceTableGroup) {
  const ids = cachedPricePreview.value?.selected_price_table_ids ?? form.value.selected_price_table_ids
  return group.options.find(table => ids?.includes(table.id)) || group.options.find(table => table.is_default) || group.options[0]
}

async function changeNamedPriceTable(group: PriceTableGroup, event: { detail: { value: string | number } }) {
  const table = group.options[Number(event.detail.value)]
  if (!table || priceTablePickerDisabled.value) return
  catalogRevision = ''
  if (formData.value) formData.value.product_families = []
  form.value.selected_price_table_ids = replaceSelectedPriceTable(form.value.selected_price_table_ids || [], group, table.id)
  const catalog = loadCustomerProductCatalog(Number(form.value.customer_id), false)
  selectingCustomerCatalog = catalog
  const loaded = await catalog
  if (selectingCustomerCatalog !== catalog) return
  selectingCustomerCatalog = undefined
  if (!loaded) return
  form.value.items = revalidateEmployeeOrderItems(form.value.items, formData.value?.product_families || [], Number(form.value.customer_id), { preserveUnavailable: true, clearPriceSelection: true, preserveSampleManualPrice: editingSampleOrder.value })
  quantityInputs.value = {}
}

async function chooseCustomer(customer: EmployeeOrderCustomer, selection?: HomeSelection) {
  if (loading.value || !formData.value) return
  if (isEditMode.value) return replaceOrderCustomer(Number(customer.id))
  const revision = recipientRevision
  const selectedBefore = form.value.items.filter((item) => item.product_id > 0).length
  const customerChanged = Number(form.value.customer_id || 0) !== Number(customer.id)
  form.value.customer_id = Number(customer.id)
  if (customerChanged) {
    catalogRevision = ''
    closeProductSelector()
    formData.value.product_families = []
    formData.value.price_table_options = []
    voucherTempPath.value = ''
    form.value.payment_voucher_asset_id = undefined
    form.value.payment_goods_amount = undefined
    form.value.payment_shipping_amount = undefined
    form.value.delivery_warehouse_code = ''
    if (formData.value) formData.value.delivery_warehouses = []
    form.value.selected_price_table_ids = []
    form.value.items = [createEmployeeOrderItem()]
    quantityInputs.value = {}
  }
  applyCustomerShipping(customer)
  if (Number(customer.default_source_id || 0) > 0) form.value.source_id = Number(customer.default_source_id)
  if (Number(customer.default_order_type_id || 0) > 0) form.value.order_type_id = Number(customer.default_order_type_id)
  closeCustomerSelector()
  const customerCatalog = loadCustomerProductCatalog(Number(customer.id), true, selection, customerChanged && !isCopyMode.value)
  selectingCustomerCatalog = customerCatalog
  const catalogLoaded = await customerCatalog
  if (selectingCustomerCatalog !== customerCatalog) return
  selectingCustomerCatalog = undefined
  if (revision !== recipientRevision || Number(form.value.customer_id) !== Number(customer.id)) return
  form.value.items = revalidateEmployeeOrderItems(
    form.value.items,
    formData.value?.product_families || [],
    form.value.customer_id,
    catalogLoaded ? {} : { preserveUnavailable: true, preserveUnitPrice: true },
  )
  const selectedAfter = form.value.items.filter((item) => item.product_id > 0).length
  if (selectedAfter < selectedBefore) {
    uni.showToast({ title: '部分商品不适用于该客户，已清空', icon: 'none' })
  }
}

async function refreshCurrentProductCatalog(loadWarehouses = true): Promise<boolean> {
  if (pendingEditCatalog.value) {
    await openEditCatalog()
    return !pendingEditCatalog.value
  }
  const customerID = Number(form.value.customer_id || 0)
  if (customerID <= 0) return false
  const previous = catalogRevision
  const loaded = await loadCustomerProductCatalog(customerID, loadWarehouses)
  if (!loaded || previous === catalogRevision) return loaded
  if (Number(form.value.customer_id || 0) !== customerID) return false
  form.value.items = revalidateEmployeeOrderItems(
    form.value.items,
    formData.value?.product_families || [],
    customerID,
    { preserveUnavailable: true, preserveManualPrice: true, preserveSampleManualPrice: editingSampleOrder.value },
  )
  return loaded
}

async function ensureCustomerContext(): Promise<boolean> {
  if (!recipientAllowed.value) return false
  if (customerContext.value) return true
  if (!customerContextLoadPromise) {
    customerContextLoadPromise = (async () => {
      const revision = recipientRevision
      try {
        const data = await fetchEmployeeCustomers(session.token)
        if (revision !== recipientRevision) return false
        customerContext.value = data
        return true
      } catch (cause) {
        if (revision !== recipientRevision) return false
        uni.showToast({ title: cause instanceof Error ? cause.message : '客户维护数据加载失败', icon: 'none' })
        return false
      }
    })()
  }
  const pending = customerContextLoadPromise
  try {
    return await pending
  } finally {
    if (customerContextLoadPromise === pending) customerContextLoadPromise = undefined
  }
}

async function openCustomerCreate() {
  if (!canCreateCustomer.value) return
  const intentSequence = ++customerEditorIntentSequence
  if (!await ensureCustomerContext()) return
  if (intentSequence !== customerEditorIntentSequence || !canCreateCustomer.value) return
  editingCustomerMode.value = 'create'
  editingCustomerID.value = 0
  customerSelectorOpen.value = false
  customerEditorOpen.value = true
}

async function openSelectedCustomerEdit() {
  const intentSequence = ++customerEditorIntentSequence
  const targetCustomerID = Number(selectedCustomer.value?.id || 0)
  if (targetCustomerID <= 0 || !selectedCustomer.value?.can_maintain) return
  if (!await ensureCustomerContext()) return
  if (intentSequence !== customerEditorIntentSequence) return
  if (Number(selectedCustomer.value?.id || 0) !== targetCustomerID || !selectedCustomer.value?.can_maintain) return
  editingCustomerMode.value = 'edit'
  editingCustomerID.value = targetCustomerID
  customerEditorOpen.value = true
}

function closeCustomerEditor() {
  customerEditorIntentSequence += 1
  customerEditorOpen.value = false
}

function customerSaved(customer: EmployeeCustomer) {
  if (customer.active === false) {
    const customerIndex = formData.value?.customers.findIndex((row) => Number(row.id) === Number(customer.id)) ?? -1
    if (customerIndex >= 0) formData.value?.customers.splice(customerIndex, 1)
    if (Number(form.value.customer_id) === Number(customer.id)) {
      form.value.customer_id = 0
      form.value.source_id = 0
      form.value.order_type_id = 0
      shippingBaseline.value = emptyShippingSnapshot()
      form.value.items = preserveEmployeeOrderDraftItemsForMissingCustomer(form.value.items)
    }
    uni.showToast({ title: '客户已停用，请重新选择启用客户', icon: 'none' })
    return
  }
  upsertOrderCustomer(customer)
  if (editingCustomerMode.value === 'create') {
    void chooseCustomer(customer)
    uni.showToast({ title: '客户已新增并选中', icon: 'success' })
    return
  }
  if (Number(form.value.customer_id) !== Number(customer.id)) return
  if (Number(customer.default_source_id || 0) > 0) form.value.source_id = Number(customer.default_source_id)
  if (Number(customer.default_order_type_id || 0) > 0) form.value.order_type_id = Number(customer.default_order_type_id)

  if (!employeeOrderShippingChanged(currentShippingSnapshot(), shippingBaseline.value)) {
    applyCustomerShipping(customer)
    return
  }
  uni.showModal({
    title: '客户资料已更新',
    content: '本单收货资料已手动修改，是否同步客户最新收货资料？',
    confirmText: '同步',
    cancelText: '保留本单',
    success: (result) => {
      if (result.confirm) applyCustomerShipping(customer)
    },
  })
}

function addItem() {
  form.value.items.push(createEmployeeOrderItem())
}

function removeItem(index: number) {
  if (form.value.items[index]) clearPendingQuantity(form.value.items[index])
  if (form.value.items.length === 1) {
    form.value.items.splice(0, 1, createEmployeeOrderItem(form.value.items[0]?.key))
    return
  }
  form.value.items.splice(index, 1)
}

async function openProductSelector(itemKey: string) {
  if (!form.value.customer_id) {
    uni.showToast({ title: '请先选择客户', icon: 'none' })
    return
  }
  if (loading.value || !formData.value) return
  const intent = ++pickerIntent
  const cached = !catalogRevision
    ? peekEntryCatalog(session.token, Number(form.value.customer_id), form.value.selected_price_table_ids || [])
    : undefined
  if (cached) {
    formData.value.product_families = cached.product_families || []
  } else if (!catalogRevision && !await (selectingCustomerCatalog ?? refreshCurrentProductCatalog(false))) {
    return
  }
  if (intent !== pickerIntent) return
  if (!form.value.items.some((item) => item.key === itemKey)) return
  editingItemKey.value = itemKey
  pickerRevision = cached?.selected_revision || cached?.revision || catalogRevision
  productSelectorOpen.value = true
  void checkPickerCatalog()
}

function checkPickerCatalog(): Promise<boolean> {
  if (pickerCheck) return pickerCheck
  const task = (selectingCustomerCatalog ?? refreshCurrentProductCatalog(false)).finally(() => {
    if (pickerCheck === task) pickerCheck = undefined
  })
  pickerCheck = task
  return task
}

function closeProductSelector() {
  ++pickerIntent
  pickerCheck = undefined
  productSelectorOpen.value = false
  editingItemKey.value = ''
}

function applySpec(family: EmployeeOrderProductFamily, spec: EmployeeOrderProductSpec, item?: EmployeeOrderDraftItem) {
  const target = item || editingItem.value
  if (!target) return
  clearPendingQuantity(target)
  Object.assign(target, employeeOrderItemForSpecSelection(target, family, spec))
}

function markPriceOverride(item: EmployeeOrderDraftItem, event: unknown) {
  if (isFrozenConversion(item)) return
  item.unit_price = Number(employeeOrderInputValue(event) || 0)
  item.price_override = true
  item.price_selection_mode = 'manual'
  item.selected_price_row_key = ''
  item.discount_amount = employeeOrderItemDiscountAmount(item)
}

function quantityChanged(item: EmployeeOrderDraftItem, event: unknown) {
  const rawQuantity = String(employeeOrderInputValue(event) ?? '')
  quantityInputs.value = { ...quantityInputs.value, [item.key]: rawQuantity }
  const family = familyForItem(item)
  const result = applyEmployeeOrderQuantityChange(item, family, rawQuantity, editingSampleOrder.value)
  if (!result.accepted) return
  Object.assign(item, result.item)
  clearPendingQuantity(item)
}

function quantityBlurred(item: EmployeeOrderDraftItem) {
  if (!hasPendingQuantity(item)) return
  const family = familyForItem(item)
  const result = applyEmployeeOrderQuantityChange(item, family, quantityInputs.value[item.key], editingSampleOrder.value)
  clearPendingQuantity(item)
  if (!result.accepted) {
    uni.showToast({ title: result.error, icon: 'none' })
    return
  }
  Object.assign(item, result.item)
}

async function chooseProduct(family: EmployeeOrderProductFamily) {
  const observed = pickerRevision
  const intent = pickerIntent
  const verified = await checkPickerCatalog()
  if (intent !== pickerIntent || !productSelectorOpen.value || !recipientAllowed.value) return
  if (!verified) return
  const current = formData.value?.product_families.find(row => employeeOrderProductFamilyKey(row) === employeeOrderProductFamilyKey(family))
  if (observed !== catalogRevision || !current) {
    pickerRevision = catalogRevision
    uni.showToast({title: '商品配置已更新，请核对后重新选择', icon: 'none'})
    return
  }
  const spec = defaultProductSpec(current)
  if (!spec) {
    uni.showToast({ title: '该商品暂无可选规格', icon: 'none' })
    return
  }
  applySpec(current, spec)
  closeProductSelector()
}

async function chooseSpec(item: EmployeeOrderDraftItem, event: { detail?: { value?: number | string } }) {
  const family = familyForItem(item)
  const spec = family?.specs[Number(event.detail?.value || 0)]
  if (!family || !spec) return
  const revision = catalogRevision
  if (!await refreshCurrentProductCatalog(false)) return
  if (revision !== catalogRevision) {
    uni.showToast({title: '规格已更新，请核对后重新选择', icon: 'none'})
    return
  }
  if (form.value.items.includes(item)) applySpec(family, spec, item)
}

function goToLogin() {
  session.clearSession()
  uni.reLaunch({ url: '/pages/login/login' })
}

function normalizeDraftItems(items: EmployeeOrderDraftItem[] | undefined): EmployeeOrderDraftItem[] {
  if (!Array.isArray(items) || !items.length) return [createEmployeeOrderItem()]
  return items.map((item, index) => ({
    ...createEmployeeOrderItem(String(item?.key || `draft-${index + 1}`)),
    ...item,
    key: String(item?.key || `draft-${index + 1}`),
    qty: item?.qty == null ? 1 : Number(item.qty),
    unit_price: Number(item?.unit_price || 0),
  }))
}

async function restoreDraft(draft: EmployeeOrderDraft, selection?: HomeSelection) {
  const revision = recipientRevision
  const payload = draft.payload || ({} as EmployeeOrderDraftPayload)
  const customer = formData.value?.customers.find((row) => Number(row.id) === Number(payload.customer_id || 0))
  form.value = {
    ...createOrderForm(),
    ...payload,
    customer_id: customer ? Number(payload.customer_id) : 0,
    items: normalizeDraftItems(payload.items),
  }
  draftRecord.value = draft
  if (customer) {
    shippingBaseline.value = customerShippingDefaults(customer)
    // The draft snapshot can be edited while its catalog is being verified.
    loading.value = false
    const loaded = await loadCustomerProductCatalog(Number(customer.id), true, selection)
    if (revision !== recipientRevision || Number(form.value.customer_id) !== Number(customer.id)) return
    if (!loaded) return
    form.value.items = revalidateEmployeeOrderItems(
      form.value.items,
      formData.value?.product_families || [],
      form.value.customer_id,
      { preserveManualPrice: true, preserveUnavailable: true },
    )
  } else {
    shippingBaseline.value = emptyShippingSnapshot()
    form.value.items = preserveEmployeeOrderDraftItemsForMissingCustomer(form.value.items)
  }
}

async function loadEntryForCustomer(customerID: number, preferred: number[], homeBase?: HomeOrderBase) {
  const revision = recipientRevision
  const [base, catalog, warehouses] = await Promise.all([
    homeBase ?? fetchEntryBase(session.token),
    customerID ? fetchEntryCatalog(session.token, customerID, [], preferred) : undefined,
    customerID ? fetchEntryWarehouses(session.token, customerID) : undefined,
  ])
  if (revision !== recipientRevision) throw new Error('录单授权已变化')
  catalogRevision = catalog?.selected_revision || catalog?.revision || ''
  return { ...base, ...catalog, ...warehouses, customers:[...(base.customers || [])],
    sources:base.sources || [], order_types:base.order_types || [], pay_statuses:base.pay_statuses || [],
    ship_statuses:base.ship_statuses || [], today:shanghaiToday(), product_families:catalog?.product_families || [] }
}

function applyDefaultOptions() {
  form.value.source_id ||= formData.value?.sources[0]?.id || 0
  form.value.order_type_id ||= formData.value?.order_types[0]?.id || 0
  form.value.pay_status_id ||= paymentOptions.value[0]?.id || 0
  form.value.ship_status_id ||= formData.value?.ship_statuses[0]?.id || 0
}

function storedPriceTables(detail?: EmployeeOrderDetail): number[] {
  const ids = (detail?.items || []).map(row => Number(row.bean_list_publication_id || 0))
  return [...new Set(ids.filter(id => id > 0))]
}

async function openEditCatalog() {
  const detail = pendingEditCatalog.value
  if (!detail || productCatalogLoading.value || saving.value) return
  const revision = recipientRevision
  productCatalogLoading.value = true
  try {
    const customerID = Number(detail.customer_id)
    const catalog = await fetchEntryCatalog(session.token, customerID, [], storedPriceTables(detail))
    if (revision !== recipientRevision || !formData.value || pendingEditCatalog.value !== detail) return
    catalogRevision = catalog.selected_revision || catalog.revision
    const families = catalog.product_families || []
    const retail = /零售|retail/i.test(detail.order_type || '')
    form.value.items = hydrateEmployeeOrderEditItems(detail.items, families, customerID, retail, editingSampleOrder.value, true)
    form.value.selected_price_table_ids = catalog.selected_price_table_ids || []
    formData.value = { ...formData.value, product_families: families, price_table_options: catalog.price_table_options }
    pendingEditCatalog.value = undefined
  } catch (cause) {
    if (revision !== recipientRevision) return
    uni.showToast({ title: cause instanceof Error ? cause.message : '商品目录加载失败，请重试', icon: 'none' })
  } finally {
    if (revision === recipientRevision) productCatalogLoading.value = false
  }
}

async function loadForm() {
  if (!recipientAllowed.value || formLoadingRevision === recipientRevision) return
  const revision = recipientRevision
  formLoadingRevision = revision
  voucherTempPath.value = ''
  editingSampleOrder.value = false
  prepaymentRate.value = 0
  loading.value = true
  loadError.value = ''
  authExpired.value = false
  preservedOutsourceTotal.value = 0
  preservedRoundToInt.value = false
  try {
    if (!session.token) throw new Error('登录已失效')
    const candidate = homeEntryID ? takeHomeOrderEntry(homeEntryID, session.token, consentScope(session)) : undefined
    homeEntryID = ''
    const homeIntent = candidate?.intent
    const homeCustomer = homeIntent?.kind === 'customer'
      ? candidate?.base.customers?.find(row => Number(row.id) === homeIntent.customerId) : undefined
    const home = homeIntent?.kind === 'customer' && !homeCustomer ? undefined : candidate
    const handoff = isEditMode.value ? takeOrderForEditor(session.token, editOrderID.value) : undefined
    const detailResponse = handoff ?? (isEditMode.value || isCopyMode.value
      ? await fetchEmployeeOrderDetail(session.token, isEditMode.value ? editOrderID.value : copyOrderID.value)
      : undefined)
    if (detailResponse?.order.customer_history_only) throw new Error('该历史订单仅可查看，无法编辑或复制')
    if (detailResponse && isEditMode.value) {
      const allowed = detailResponse.can_edit ?? detailResponse.order.can_edit
      const state = employeeOrderFinance(detailResponse.order.finance_review)
      if (state.blocked) throw new Error(state.hint)
      if (allowed === false) {
        throw new Error(detailResponse.edit_block_reason || detailResponse.order.edit_block_reason || '订单当前不能编辑')
      }
    }
    if (revision !== recipientRevision) return
    const targetCustomerID = Number(detailResponse?.order.customer_id || 0)
    const edit = isEditMode.value ? detailResponse?.order : undefined
    financeReview.value = edit?.finance_review
    originalCustomerID.value = Number(edit?.customer_id || 0)
    originalWarehouseCode.value = edit?.delivery_warehouse_code || ''
    originalTotal.value = edit?.grand_total || ''
    pendingEditCatalog.value = edit
    const [initial, draftResponse] = edit ? [undefined, undefined] : await Promise.all([
      loadEntryForCustomer(targetCustomerID, storedPriceTables(detailResponse?.order), home?.base),
      !home && !isCopyMode.value ? fetchEmployeeOrderDraft(session.token) : undefined,
    ])
    const data: EmployeeOrderForm = edit ? {
      today: shanghaiToday(),
      customers: [{ id: targetCustomerID, name: edit.customer || '', receiver_name: edit.receiver_name, receiver_phone: edit.receiver_phone, receiver_company: edit.receiver_company, receiver_address: edit.receiver_address }],
      sources: [{ id: Number(edit.source_id || 0), name: edit.source || '' }],
      order_types: [{ id: Number(edit.order_type_id || 0), name: edit.order_type || '' }],
      pay_statuses: detailResponse?.status_options?.pay_statuses || [],
      ship_statuses: detailResponse?.status_options?.ship_statuses || [],
      product_families: [],
    } : initial!
    if (revision !== recipientRevision) return
    formData.value = {
      ...data,
      customers: data.customers || [],
      sources: data.sources || [],
      order_types: data.order_types || [],
      pay_statuses: data.pay_statuses || [],
      ship_statuses: data.ship_statuses || [],
      product_families: data.product_families || [],
    }
    applyDefaultOptions()
    if (detailResponse) {
      const detail = detailResponse.order
      editingSampleOrder.value = isEditMode.value && detail.is_sample_order === true
      const customer = formData.value.customers.find((row) => Number(row.id) === targetCustomerID)
      const editOrderTypeName = String(formData.value.order_types.find(
        (row) => Number(row.id) === Number(detail.order_type_id || 0),
      )?.name || '')
      const editRetailOrder = /零售|retail/i.test(editOrderTypeName)
      if (isCopyMode.value) {
        let copiedItems = copyEmployeeOrderItems(detail.items || [], formData.value.product_families, targetCustomerID, editRetailOrder)
        const namedIDs = new Set((data.price_table_options || []).filter(table => table.release_id).map(table => table.id))
        const currentItems = revalidateEmployeeOrderItems(copiedItems, formData.value.product_families, targetCustomerID, { preserveUnavailable: true })
        copiedItems = copiedItems.map((item, index) => namedIDs.has(Number(currentItems[index]?.bean_list_publication_id)) ? currentItems[index] : item)
        form.value = {
          ...createOrderForm(),
          ...employeeOrderCopyPayload(detail, copiedItems),
        }
        preservedOutsourceTotal.value = 0
        preservedRoundToInt.value = false
      } else {
        originalPaymentStatusID.value = Number(detail.pay_status_id || 0)
        preservedOutsourceTotal.value = employeeOrderOutsourceTotal(detail)
        preservedRoundToInt.value = Boolean(detail.round_to_int)
        form.value = {
          ...createOrderForm(),
          edit_revision: String(detail.edit_revision || ''),
          order_date: String(detail.order_date || detail.document_date || shanghaiToday()),
          customer_id: targetCustomerID,
          delivery_mode: detail.delivery_mode === 'customer_stock' ? 'customer_stock' : 'ship',
          delivery_warehouse_code: detail.delivery_warehouse_code || '',
          source_id: Number(detail.source_id || 0),
          order_type_id: Number(detail.order_type_id || 0),
          pay_status_id: Number(detail.pay_status_id || 0),
          prepayment_amount: Number(detail.prepayment_amount || 0),
          payment_method: detail.payment_method || '',
          payment_voucher_asset_id: Number(detail.payment_voucher_asset_id || 0),
          payment_goods_amount: detail.payment_goods_amount ?? '',
          payment_shipping_amount: detail.payment_shipping_amount ?? '',
          ship_status_id: Number(detail.ship_status_id || 0),
          receiver_name: String(detail.receiver_name || ''),
          receiver_phone: String(detail.receiver_phone || ''),
          receiver_address: String(detail.receiver_address || ''),
          receiver_company: String(detail.receiver_company || ''),
          shipping_amount: detail.delivery_mode === 'customer_stock' ? 0 : Number(detail.shipping_amount || 0),
          discount_amount: employeeOrderEditableOrderDiscount(
            detail.discount_amount,
            detail.items || [],
            detail.order_discount_amount,
          ),
          other_fee: Number(detail.other_fee || 0),
          other_fee_note: String(detail.other_fee_note || ''),
          notes: String(detail.notes || ''),
          items: hydrateEmployeeOrderEditItems(detail.items || [], formData.value.product_families, targetCustomerID, editRetailOrder, editingSampleOrder.value, Boolean(edit)),
        }
      }
      orderFreight.value=isCopyMode.value?undefined:detail.freight
      form.value.freight_state=freightStateFromOrder(detail)
      shippingBaseline.value = customer ? customerShippingDefaults(customer) : currentShippingSnapshot()
      applyDefaultOptions()
    }
    form.value.selected_price_table_ids = data.selected_price_table_ids || []
    if (edit) void openEditCatalog()
    if (draftResponse?.draft) await restoreDraft(draftResponse.draft)
    if (home?.intent.kind === 'draft') await restoreDraft(home.intent.draft, home.selection)
    if (homeCustomer) {
      loading.value = false
      await chooseCustomer(homeCustomer, home?.selection)
    }
    if (home?.intent.kind === 'create') {
      loading.value = false
      await openCustomerCreate()
    }
  } catch (cause) {
    if (revision !== recipientRevision) return
    authExpired.value = !session.token || isAuthenticationExpiredRequestError(cause)
    if (authExpired.value) session.clearSession()
    closeCustomerSelector()
    formData.value = undefined
    loadError.value = authExpired.value
      ? '登录已失效，请重新登录'
      : (cause instanceof Error ? cause.message : '录单数据加载失败')
  } finally {
    if (revision === recipientRevision) {
      loading.value = false
      formLoadingRevision = undefined
    }
  }
}

async function saveDraft() {
  if (!recipientAllowed.value) return
  if (isEditMode.value) return
  if (productCatalogLoading.value) return
  if (clearingDraft.value || savingDraft.value || saving.value) return
  savingDraft.value = true
  const revision = recipientRevision
  try {
    const response = await saveEmployeeOrderDraft(session.token, {
      ...form.value,
      items: form.value.items.map((item) => ({ ...item })),
    })
    if (revision !== recipientRevision) return
    draftRecord.value = response.draft
    uni.showToast({ title: '草稿已保存', icon: 'success' })
  } catch (cause) {
    if (revision !== recipientRevision) return
    uni.showToast({ title: cause instanceof Error ? cause.message : '草稿保存失败', icon: 'none' })
  } finally {
    if (revision === recipientRevision) savingDraft.value = false
  }
}

function clearDraft() {
  if (!recipientAllowed.value || isEditMode.value) return
  if (saving.value || savingDraft.value || clearingDraft.value) return
  const revision = recipientRevision
  const token = session.token
  uni.showModal({
    title: '清除草稿',
    content: '确定清除服务器上的当前录单草稿吗？',
    confirmText: '清除',
    confirmColor: '#a7352a',
    success: async (result) => {
      if (!result.confirm || revision !== recipientRevision || clearingDraft.value || savingDraft.value || saving.value) return
      clearingDraft.value = true
      try {
        await deleteEmployeeOrderDraft(token)
        if (revision !== recipientRevision) return
        resetAfterSubmit()
        uni.showToast({ title: '草稿已清除', icon: 'success' })
      } catch (cause) {
        if (revision !== recipientRevision) return
        uni.showToast({ title: cause instanceof Error ? cause.message : '草稿清除失败', icon: 'none' })
      } finally {
        if (revision === recipientRevision) clearingDraft.value = false
      }
    },
  })
}

function validateOrder(): boolean {
  if (needsPaymentVoucher.value) {
    if ((!isEditMode.value || form.value.pay_status_id !== originalPaymentStatusID.value) && !form.value.payment_voucher_asset_id) {
      uni.showToast({ title: '请上传付款凭证', icon: 'none' })
      return false
    }
    if (!financeReview.value && selectedPaymentStatus.value.includes('已收款') && (!/^\d+(\.\d{1,2})?$/.test(String(form.value.payment_goods_amount ?? '')) || !/^\d+(\.\d{1,2})?$/.test(String(form.value.payment_shipping_amount ?? '')))) {
      uni.showToast({ title: '请填写实收货款和运费', icon: 'none' })
      return false
    }
  }
  if (!form.value.customer_id) {
    uni.showToast({ title: '请选择客户', icon: 'none' })
    return false
  }
  if (needsWarehouseSelection.value && (warehouseLoading.value || !deliveryWarehouses.value.some(row => row.code === form.value.delivery_warehouse_code))) {
    uni.showToast({ title: '请选择客户仓库', icon: 'none' })
    return false
  }
  let completeCount = 0
  for (let index = 0; index < form.value.items.length; index += 1) {
    const item = form.value.items[index]
    const blank = !item.product_id && !item.product_name && !item.spec_label
    if (blank) continue
    if (!item.product_id || !item.spec_label) {
      uni.showToast({ title: `第${index + 1}行请选择商品和规格`, icon: 'none' })
      return false
    }
    if (item.migration_state === 'cutover' && Number(item.bom_spec_id || 0) <= 0) {
      uni.showToast({ title: `第${index + 1}行请选择 BOM 规格`, icon: 'none' })
      return false
    }
    if (item.validation_error) {
      uni.showToast({ title: `第${index + 1}行${item.validation_error}`, icon: 'none' })
      return false
    }
    if (!Number.isFinite(Number(item.qty)) || Number(item.qty) <= 0) {
      uni.showToast({ title: `第${index + 1}行数量不正确`, icon: 'none' })
      return false
    }
    if (!isEmployeeOrderUnitPriceValid(item.unit_price, editingSampleOrder.value)) {
      uni.showToast({ title: editingSampleOrder.value ? `第${index + 1}行样品单价必须大于或等于 0` : `第${index + 1}行销售单价必须大于 0`, icon: 'none' })
      return false
    }
    completeCount += 1
  }
  if (!completeCount) {
    uni.showToast({ title: '请至少添加一个商品', icon: 'none' })
    return false
  }
  if (!isEmployeeOrderNonNegativeMoney(form.value.shipping_amount)
    || !isEmployeeOrderNonNegativeMoney(form.value.discount_amount)) {
    uni.showToast({ title: '运费和优惠必须是大于或等于 0 的有效数字', icon: 'none' })
    return false
  }
  if (String(form.value.other_fee ?? '').trim() !== '' && !/^\d+(\.\d{1,2})?$/.test(String(form.value.other_fee))) {
    uni.showToast({ title: '其他费用必须是非负金额，最多两位小数', icon: 'none' })
    return false
  }
  return true
}

function resetAfterSubmit() {
  prepaymentRate.value = 0
  form.value = createOrderForm()
  quantityInputs.value = {}
  shippingBaseline.value = emptyShippingSnapshot()
  draftRecord.value = null
  applyDefaultOptions()
}

function returnToOrderDetail() {
  const revision = recipientRevision
  uni.navigateBack({
    delta: 1,
    fail: () => {
      if (revision === recipientRevision) uni.redirectTo({ url: `/pages/employee-order-detail/employee-order-detail?id=${editOrderID.value}` })
    },
  })
}

function isPriceCatalogInvalidationError(cause: unknown): boolean {
  return cause instanceof MiniRequestError
    && (cause.statusCode === 400 || cause.statusCode === 409)
    && /当前价格表|价格表已更新|价格目录/.test(cause.message)
}

async function submit() {
  if (!recipientAllowed.value) return
  if (clearingDraft.value || savingDraft.value || saving.value || voucherUploading.value) return
  if (productCatalogLoading.value || customerSelectorBusy.value || finance.value.blocked) return
  if (!validateOrder()) return
  saving.value = true
  const revision = recipientRevision
  const token = session.token
  try {
    const payload = {
      selected_price_table_ids: [...new Set([...(form.value.selected_price_table_ids || []), ...form.value.items.filter(isFrozenConversion).map(item => Number(item.bean_list_publication_id))])],
      order_date: form.value.order_date,
      customer_id: form.value.customer_id,
      delivery_mode: form.value.delivery_mode || 'ship',
      delivery_warehouse_code: retainedOrder.value ? form.value.delivery_warehouse_code || '' : '',
      source_id: form.value.source_id,
      order_type_id: form.value.order_type_id,
      pay_status_id: newRetainedOrder.value ? 0 : form.value.pay_status_id,
      prepayment_amount: newRetainedOrder.value ? 0 : Number(form.value.prepayment_amount || 0),
      payment_method: newRetainedOrder.value ? '' : form.value.payment_method || '',
      ...(needsPaymentVoucher.value && form.value.payment_voucher_asset_id
        ? { payment_voucher_asset_id: form.value.payment_voucher_asset_id } : {}),
      ...(!financeReview.value && !newRetainedOrder.value && selectedPaymentStatus.value.includes('已收款') ? {
        payment_goods_amount: Number(form.value.payment_goods_amount), payment_shipping_amount: Number(form.value.payment_shipping_amount),
      } : {}),
      ship_status_id: form.value.ship_status_id,
      receiver_name: form.value.receiver_name,
      receiver_phone: form.value.receiver_phone,
      receiver_address: form.value.receiver_address,
      receiver_company: form.value.receiver_company,
      shipping_amount: retainedOrder.value ? 0 : Number(form.value.shipping_amount || 0),
      discount_amount: Number(form.value.discount_amount || 0),
      other_fee: Number(form.value.other_fee || 0),
      other_fee_note: Number(form.value.other_fee || 0) > 0 ? String(form.value.other_fee_note || '').trim() : '',
      notes: form.value.notes,
      items: buildEmployeeOrderItemsPayload(form.value.items),
    }
    if (!retainedOrder.value && !freightLocked.value) {
      const quote = await freightEstimator.value?.preview()
      if (revision !== recipientRevision) return
      if (!quote && !form.value.freight_state?.preserveExisting) throw new Error('请完善收件地区和运费配置后重试')
      Object.assign(payload, freightEstimator.value?.payload())
    }
    if (isEditMode.value) {
      const result = await updateEmployeeOrder(token, editOrderID.value, {
        ...payload,
        ...(finance.value.locked ? { submit_correction: true } : {}),
        edit_revision: String(form.value.edit_revision || ''),
      })
      if (revision !== recipientRevision) return
      if (result?.correction_id) {
        financeReview.value = { status: 'confirmed', ...financeReview.value, correction_id: result.correction_id }
        uni.showToast({ title: '已提交财务更正', icon: 'success' })
      } else {
        uni.showToast({ title: '订单已更新', icon: 'success' })
      }
      returnToOrderDetail()
      return
    }
    const fingerprint=JSON.stringify(payload)
    if (!lastSubmission || lastSubmission.fingerprint!==fingerprint) lastSubmission={fingerprint,key:`employee-${Date.now()}-${Math.random().toString(36).slice(2)}`}
    const result = await createEmployeeOrder(token, {...payload, request_id:lastSubmission.key})
    lastSubmission=undefined
    if (revision !== recipientRevision) return
    // The backend creates the order and clears the employee draft atomically.
    resetAfterSubmit()
    uni.showModal({
      title: isCopyMode.value ? '复制录单成功' : '录单成功',
      content: result.order_no,
      showCancel: false,
      success: () => {
        if (revision !== recipientRevision) return
        uni.navigateTo({
          url: '/pages/employee-orders/employee-orders',
          success: () => { if (props.embedded && revision === recipientRevision) emit('submitted') },
        })
      },
    })
  } catch (cause) {
    if (revision !== recipientRevision) return
    if (isAuthenticationExpiredRequestError(cause)) {
      authExpired.value = true
      loadError.value = '登录已失效，请重新登录'
      session.clearSession()
      return
    }
    if (cause instanceof Error && cause.message.includes('bom_configuration_updated')) {
      if (await refreshCurrentProductCatalog()) {
        await nextTick()
        if (revision !== recipientRevision) return
        await freightEstimator.value?.preview()
        if (revision !== recipientRevision) return
        uni.showModal({ title: '生产配置已更新', content: '已刷新规格及运费，商品、数量和报价选择已保留。请核对后重新保存。', showCancel: false })
      }
      return
    }
    if (isPriceCatalogInvalidationError(cause)) {
      if (await refreshCurrentProductCatalog() && revision === recipientRevision) {
        uni.showToast({ title: '价格目录已更新，请检查商品和价格后重试', icon: 'none' })
      }
      return
    }
    if (isEditMode.value && cause instanceof MiniRequestError && cause.statusCode === 409) {
      if (cause.code === 'finance_correction_required' || cause.message.includes('请提交财务更正')) {
        // Keep the local draft. Only the next explicit submit may create a request.
        const closed = cause.message.includes('结账')
        financeReview.value = { ...financeReview.value, status: closed ? 'closed' : 'confirmed', actual_cents: null }
        uni.showModal({
          title: closed ? '本月已结账' : '财务已完成对账',
          content: '修改内容已保留，原单未更改。请核对后点击“提交财务更正”。',
          showCancel: false,
        })
        return
      }
      if (cause.message.includes('不能跨已结账月份')) {
        uni.showModal({ title: '请核对订单日期', content: cause.message, showCancel: false })
        return
      }
      uni.showModal({
        title: cause.code === 'finance_correction_pending' ? '请查看财务处理记录' : '订单已不能编辑',
        content: cause.message || '订单状态已经变化，请返回详情查看最新状态',
        showCancel: false,
        success: () => { if (revision === recipientRevision) returnToOrderDetail() },
      })
      return
    }
    uni.showToast({ title: cause instanceof Error ? cause.message : (isEditMode.value ? '订单更新失败' : '录单失败'), icon: 'none' })
  } finally {
    if (revision === recipientRevision) saving.value = false
  }
}

watch(() => recipientAllowed.value ? consentScope(session) + session.token : '', (allowed) => {
  recipientRevision++
  homeEntryID = ''
  productCatalogLoadSequence++
  selectingCustomerCatalog = undefined
  cachedPricePreview.value = undefined
  catalogRevision = ''
  closeProductSelector()
  customerEditorIntentSequence++
  customerContextLoadPromise = undefined
  formData.value = undefined
  form.value = createOrderForm()
  customerSelectorOpen.value = false
  customerSelectorBusy.value = false
  editCustomers.value = []
  financeReview.value = undefined
  originalCustomerID.value = 0
  originalWarehouseCode.value = ''
  originalTotal.value = ''
  originalPaymentStatusID.value = 0
  customerQuery.value = ''
  customerEditorOpen.value = false
  customerContext.value = undefined
  draftRecord.value = null
  saving.value = false
  savingDraft.value = false
  clearingDraft.value = false
  voucherUploading.value = false
  voucherTempPath.value = ''
  productCatalogLoading.value = false
  warehouseLoading.value = false
  warehouseError.value = ''
  pendingEditCatalog.value = undefined
  orderFreight.value = undefined
  shippingBaseline.value = emptyShippingSnapshot()
  quantityInputs.value = {}
  loading.value = false
  if (props.embedded) {
    emit('exit')
    return
  }
  if (allowed && routeLoaded) void loadForm()
}, { flush: 'sync' })

onScopeDispose(() => {
  recipientRevision++
  productCatalogLoadSequence++
  customerEditorIntentSequence++
})

watch(() => props.options, (options) => {
  if (!options || routeLoaded) return
  routeLoaded = true
  if (props.embedded && (!recipientAllowed.value || session.accountType !== 'employee' || session.isCustomerPreview)) {
    emit('exit')
    return
  }
  editOrderID.value = Number(options.edit_id || 0)
  copyOrderID.value = Number(options.copy_id || 0)
  if (!isEditMode.value && !isCopyMode.value && recipientAllowed.value && session.accountType === 'employee' && !session.isCustomerPreview) {
    homeEntryID = String(options.home_entry || '')
  }
  void loadForm()
}, { immediate: true, flush: 'sync' })

watch(() => props.resumeVersion, () => {
  handlePullUpBrandTouchCancel()
  if (!routeLoaded || !recipientAllowed.value || pendingEditCatalog.value || loading.value
    || productCatalogLoading.value || Number(form.value.customer_id || 0) <= 0) return
  void refreshCurrentProductCatalog()
})
</script>

<template>
  <view
    class="page pull-up-brand-page"
    @touchstart="handlePullUpBrandTouchStart"
    @touchmove="handlePullUpBrandTouchMove"
    @touchend="handlePullUpBrandTouchEnd"
    @touchcancel="handlePullUpBrandTouchCancel"
  >
    <EmployeeRecipientGate v-if="!recipientAllowed" />
    <template v-else>
    <view class="panel">
      <view class="title-row">
        <text class="title">{{ isEditMode ? (finance.locked ? '申请更正订单' : '编辑销售订单') : (isCopyMode ? '复制销售订单' : '新建销售订单') }}</text>
        <text v-if="!isEditMode && !isCopyMode && draftRecord" class="draft-meta">草稿 {{ draftRecord.updated_at }}</text>
      </view>

      <view v-if="loading && canSearchCustomer">
        <text class="label">客户</text>
        <view class="field selector-field customer-field" @tap="openCustomerSelector">
          <text>搜索并选择客户 *</text><text class="chevron">›</text>
        </view>
        <text class="hint">正在加载客户和草稿…</text>
      </view>
      <view v-else-if="loading" class="status-card">
        <text>{{ isEditMode ? '正在加载原订单…' : isCopyMode ? '正在加载订单和当前可售商品…' : '正在加载客户和草稿…' }}</text>
      </view>
      <view v-else-if="loadError" class="status-card error-card">
        <text>{{ loadError }}</text>
        <button v-if="authExpired" class="status-action" @tap="goToLogin">重新登录</button>
        <button v-else class="status-action" @tap="loadForm">重试</button>
      </view>

      <template v-else-if="formData">
      <view v-if="isEditMode && financeReview" class="finance-notice" :class="{ reviewed: finance.locked }">
        <view class="finance-status">
          <text>{{ finance.label }}</text>
          <text v-if="finance.actual">财务确认实收 ¥{{ finance.actual }}</text>
        </view>
        <text>{{ finance.hint }}</text>
        <text v-if="financeReview.fulfillment_started">订单已进入履约，修改后请核对生产和发货安排。</text>
      </view>
      <text class="label">订单日期</text>
      <picker mode="date" :value="form.order_date" @change="form.order_date = ($event.detail as any).value">
        <view class="field selector-field">{{ form.order_date }}</view>
      </picker>

      <text class="label">客户</text>
      <view class="customer-field-row">
        <view
          class="field selector-field customer-field"
          :class="{ muted: !canSearchCustomer }"
          @tap="openCustomerSelector"
        >
          <text>{{ selectedCustomer?.name || '搜索并选择客户 *' }}</text>
          <text class="chevron">›</text>
        </view>
        <button
          v-if="!isEditMode && selectedCustomer?.can_maintain"
          class="compact-action"
          @tap="openSelectedCustomerEdit"
        >
          维护
        </button>
      </view>

      <text v-if="editCustomerChanged" class="hint">已按新客户重选价格表和收件资料，请核对商品、单价和运费。</text>
      <text v-if="form.customer_id && priceTablePickerDisabled && !namedPriceTableGroups.length && !pendingEditCatalog" class="hint">正在读取下单价格表…</text>
      <view v-if="form.customer_id && namedPriceTableGroups.length" class="card named-price-tables">
      <text class="section-title">下单价格表</text>
      <view v-for="group in namedPriceTableGroups" :key="group.key" class="field">
        <text class="label">{{ group.label }}</text>
        <picker :range="group.options.map(priceTableLabel)" :value="Math.max(0, group.options.findIndex(table => table.id === selectedNamedPriceTable(group)?.id))" :disabled="priceTablePickerDisabled" @change="changeNamedPriceTable(group, $event)">
          <view class="input">{{ priceTableLabel(selectedNamedPriceTable(group)) }} ▾</view>
        </picker>
      </view>
      <text class="hint">{{ cachedPricePreview ? '正在核对价表版本…' : '商品、规格和价格随所选表切换。' }}</text>
    </view>

      <text class="label">交付方式</text>
      <view v-if="isEditMode" class="field">{{ retainedOrder ? '购货留厂' : '普通发货' }}</view>
      <picker v-else :range="['普通发货', '购货留厂']" :value="retainedOrder ? 1 : 0" @change="selectDeliveryMode">
        <view class="field selector-field">{{ retainedOrder ? '购货留厂' : '普通发货' }}<text>⌄</text></view>
      </picker>
      <view v-if="retainedOrder">
        <text class="label">目标客户仓库</text>
        <view v-if="!needsWarehouseSelection" class="field">{{ deliveryWarehouses[deliveryWarehouseIndex]?.name || form.delivery_warehouse_code || '原订单客户仓' }}</view>
        <picker v-else :range="deliveryWarehouses.map(row => row.name)" :value="Math.max(0, deliveryWarehouseIndex)" :disabled="warehouseLoading || !deliveryWarehouses.length" @change="selectDeliveryWarehouse">
          <view class="field selector-field">{{ warehouseLoading ? '正在加载客户仓库…' : deliveryWarehouses[deliveryWarehouseIndex]?.name || '请选择客户仓库' }}<text>⌄</text></view>
        </picker>
        <view v-if="warehouseError && needsWarehouseSelection" class="hint">
          <text>{{ warehouseError }}</text>
          <button class="compact-action" @tap="loadCustomerWarehouses(form.customer_id)">重试加载客户仓</button>
        </view>
        <text class="hint">本单留厂，不收运费。可在订单详情登记付款。</text>
      </view>

    <view class="section-head">
        <text class="section-title">商品明细</text>
      </view>

      <view v-if="pendingEditCatalog">
        <view v-for="item in form.items" :key="item.key" class="item-card">
          <text class="item-title">{{ item.product_name }} · {{ item.spec_label }}</text>
          <text class="saved-item-summary">{{ item.qty }} {{ displayedSalesUnit(item) }} × ¥{{ Number(item.unit_price).toFixed(2) }}</text>
        </view>
        <text v-if="productCatalogLoading" class="hint">正在加载商品和价格表…</text>
        <view v-else class="status-card error-card">
          <text>商品和价格表加载失败</text>
          <button class="status-action" :disabled="saving" @tap="openEditCatalog">重试</button>
        </view>
      </view>
      <view v-else>
      <view v-for="(item, index) in form.items" :key="item.key" class="item-card">
        <view class="item-head">
          <text class="item-title">商品 {{ index + 1 }}</text>
          <button class="remove-item" @tap="removeItem(index)">删除本行</button>
        </view>

        <text class="label">商品</text>
        <view
          class="field selector-field"
          :class="{ muted: !form.customer_id || productCatalogLoading || loading || !formData }"
          @tap="openProductSelector(item.key)"
        >
          <text>{{ item.product_name || (form.customer_id ? '搜索并选择商品 *' : '请先选择客户') }}</text>
          <text class="chevron">›</text>
        </view>
        <text v-if="item.validation_error" class="item-error">{{ item.validation_error }}</text>
        <text v-else-if="isEditMode && item.item_id && !familyForItem(item) && !isFrozenConversion(item) && !editingSampleOrder" class="hint">原规格不在当前价格表。修改商品时请重新选择。</text>

        <text class="label">规格</text>
        <picker
          mode="selector"
          :range="specLabelsForItem(item)"
          :value="selectedSpecIndexForItem(item)"
          :disabled="productCatalogLoading || !familyForItem(item)"
          @change="chooseSpec(item, $event)"
        >
          <view class="field selector-field" :class="{ muted: !familyForItem(item) }">
            <text>{{ item.spec_label || (familyForItem(item) ? '选择该商品的规格 *' : '请先选择商品') }}</text>
            <text class="chevron">›</text>
          </view>
        </picker>

        <EmployeePurchaseProcessing v-if="!retainedOrder && purchaseOptions(item)" :item="item" :options="purchaseOptions(item)!" :customer-id="Number(form.customer_id)" :token="session.token" />
        <text class="label">数量（{{ displayedSalesUnit(item) }}）</text>
        <view class="input-with-unit">
          <input :value="quantityInputValue(item)" type="number" class="field" :placeholder="`填写数量（${displayedSalesUnit(item)}） *`" @input="quantityChanged(item, $event)" @blur="quantityBlurred(item)" />
          <text class="unit-suffix">{{ displayedSalesUnit(item) }}</text>
        </view>

        <view v-if="!isFrozenConversion(item) && priceTierChoicesForItem(item).length" class="tier-choice-row">
          <text class="label">计价档位</text>
          <picker mode="selector" :range="priceTierPickerLabels(item)" :value="selectedPriceTierIndex(item)" @change="choosePriceTier(item, $event)">
            <view class="field selector-field"><text>{{ priceTierPickerLabels(item)[selectedPriceTierIndex(item)] || '按数量自动匹配' }}</text><text class="chevron">›</text></view>
          </picker>
        </view>
        <text class="label">销售单价（元/{{ displayedSalesUnit(item) }}）*</text>
        <view class="input-with-unit">
          <input :value="unitPriceInputValue(item)" type="digit" class="field" :disabled="isFrozenConversion(item) || hasPendingQuantity(item) || Number(item.qty) <= 0" :placeholder="Number(item.qty) > 0 && !hasPendingQuantity(item) ? `填写每${displayedSalesUnit(item)}单价` : '先填写数量后自动匹配'" @input="markPriceOverride(item, $event)" />
          <text class="unit-suffix">元/{{ displayedSalesUnit(item) }}</text>
        </view>
        <text class="price-mode-note">{{ isFrozenConversion(item) ? '历史订单冻结价格；换规格后只能使用当前价格表内的规格' : item.price_selection_mode === 'tier' ? '手动选档；数量变化时仍使用所选档价' : item.price_selection_mode === 'manual' || item.price_override ? '手动输入单价' : '按数量自动匹配' }}</text>
      </view>

      <button class="add-item add-item-after-list" @tap="addItem">新增商品</button>
      </view>

      <view class="order-total">
        <text>商品估算合计</text>
        <text class="order-total-value">¥{{ orderItemsTotal.toFixed(2) }}</text>
      </view>

      <EmployeeFreightEstimate v-if="!retainedOrder && form.customer_id" :key="form.customer_id" v-model="form.freight_state" ref="freightEstimator" :token="session.token" :customer-id="form.customer_id" :items="freightItems" :address="form.receiver_address" :order-id="isEditMode?editOrderID:0" :expected-token="orderFreight?.edit_token??orderFreight?.token??''" :locked="freightLocked" :stored-quote="editCustomerChanged ? undefined : orderFreight" @amount-change="form.shipping_amount=$event" />
      <view class="fee-editor-grid">
        <view>
          <text class="label">优惠（元）</text>
          <input v-model="form.discount_amount" type="digit" class="field" placeholder="0.00" />
        </view>
        <view>
          <text class="label">其他费用（元）</text>
          <input v-model="form.other_fee" type="digit" class="field" placeholder="0.00" />
        </view>
      </view>
      <text class="label">其他费用说明（选填，客户可见）</text>
      <input v-model="form.other_fee_note" :disabled="Number(form.other_fee || 0) <= 0" class="field" placeholder="例如定制包装" />
      <view v-if="isEditMode && (preservedOutsourceTotal > 0 || preservedRoundToInt)" class="preserved-pricing-hint">
        <text v-if="preservedOutsourceTotal > 0">原订单代加工费用（保留）：¥{{ preservedOutsourceTotal.toFixed(2) }}</text>
        <text v-if="preservedRoundToInt">原订单应收按原设置向下取整</text>
      </view>
      <view class="order-total grand-total">
        <view>
          <text>订单应收合计</text>
          <text v-if="isEditMode && originalTotal && Number(originalTotal) !== orderGrandTotal" class="previous-amount">原应收 ¥{{ originalTotal }}</text>
        </view>
        <text class="order-total-value">¥{{ orderGrandTotal.toFixed(2) }}</text>
      </view>

      <view class="section-title standalone">付款登记</view>
      <text v-if="newRetainedOrder" class="hint">保存订单后可登记付款。</text>
      <view v-else>
      <text class="label">付款状态</text>
      <view v-if="freeSampleSettlement" class="field">无需收款 · 已结清</view>
      <picker v-else :range="paymentOptions" range-key="name" :value="Math.max(0, paymentOptions.findIndex(s => s.id === form.pay_status_id))" @change="selectPaymentStatus">
        <view class="field">{{ selectedPaymentStatus || '选择付款状态' }}</view>
      </picker>
      <view v-if="!freeSampleSettlement && (selectedPaymentStatus.includes('预付款') || Number(form.prepayment_amount) > 0)" class="prepayment-editor">
        <text class="label">登记预付款（元）</text>
        <input v-model="form.prepayment_amount" class="field" type="digit" placeholder="填写预付款金额" @input="onManualPrepayment" />
        <view class="prepayment-presets">
          <button v-for="rate in prepaymentPresets" :key="rate" :class="{ selected: prepaymentRate === rate }" @tap="applyPrepaymentPreset(rate)">{{ rate }}%</button>
        </view>
        <text class="hint">按应收合计 ¥{{ orderGrandTotal.toFixed(2) }} 计算（含运费），可手动修改。</text>
      </view>
      <view v-if="selectedPaymentStatus.includes('预付款') || /已付|已收|已支付/.test(selectedPaymentStatus)">
        <text class="label">收款方式</text>
        <picker :range="receiptMethods" @change="form.payment_method = receiptMethods[Number($event.detail.value)]">
          <view class="field">{{ form.payment_method || '选择收款方式' }}</view>
        </picker>
      </view>
      <view v-if="!financeReview && selectedPaymentStatus.includes('已收款')">
        <text class="label">实收货款（元）</text>
        <input v-model="form.payment_goods_amount" class="field" type="digit" placeholder="填写实收货款" />
        <text class="label">实收运费（元）</text>
        <input v-model="form.payment_shipping_amount" class="field" type="digit" placeholder="无运费请填 0" />
      </view>
      <view v-if="needsPaymentVoucher || form.payment_voucher_asset_id" class="voucher-row">
        <EmployeeVoucherPreview v-if="form.payment_voucher_asset_id && (isEditMode || voucherTempPath)" :order-id="editOrderID" :temp-path="voucherTempPath" />
        <text v-else class="label">付款凭证</text>
        <button v-if="needsPaymentVoucher" :loading="voucherUploading" :disabled="saving || voucherUploading" @tap="choosePaymentVoucher">{{ form.payment_voucher_asset_id ? '更换凭证' : '上传付款截图' }}</button>
      </view>
      <text v-if="!freeSampleSettlement" class="hint">付款状态和凭证仅作登记，实收由财务核对。</text>
      </view>

      <view v-if="!retainedOrder">
      <view class="section-title standalone">收货信息</view>
      <text class="hint">选择客户后自动带入，可按本次订单修改</text>
      <text class="label">收货人</text>
      <input v-model="form.receiver_name" class="field" placeholder="收货人" />
      <text class="label">联系电话</text>
      <input v-model="form.receiver_phone" class="field" placeholder="联系电话（可含区号或分机）" />
      <text class="label">收货单位</text>
      <input v-model="form.receiver_company" class="field" placeholder="收货单位" />
      <text class="label">收货地址</text>
      <textarea v-model="form.receiver_address" class="field area" placeholder="收货地址" />
      </view>

      <text class="label">备注</text>
      <textarea v-model="form.notes" class="field area" placeholder="备注" />
      <view class="form-actions">
        <view v-if="!isEditMode" class="draft-action-group">
          <button
            v-if="draftRecord"
            class="clear-draft-button"
            :loading="clearingDraft"
            :disabled="savingDraft || saving || clearingDraft || productCatalogLoading"
            @tap="clearDraft"
          >
            清除草稿
          </button>
          <button
            class="draft-button"
            :loading="savingDraft"
            :disabled="savingDraft || saving || clearingDraft || loading || productCatalogLoading || Boolean(loadError)"
            @tap="saveDraft"
          >
            保存草稿
          </button>
        </view>
        <button
          class="submit"
          :loading="saving"
          :disabled="saving || savingDraft || clearingDraft || loading || productCatalogLoading || customerSelectorBusy || finance.blocked || Boolean(loadError)"
          @tap="submit"
        >
          {{ isEditMode ? finance.action : '提交订单' }}
        </button>
      </view>
      </template>
    </view>

    <view class="pull-up-brand-footer-anchor">
      <PullUpBrandFooter :revealed="pullUpBrandRevealed" />
    </view>

    <view v-if="customerSelectorOpen" class="overlay" @tap.self="closeCustomerSelector">
      <view class="select-sheet" @tap.stop>
        <view class="sheet-head">
          <text class="sheet-title">选择客户</text>
          <view class="sheet-actions">
            <text v-if="canCreateCustomer && !loading && !isEditMode" class="sheet-create" @tap="openCustomerCreate">新增客户</text>
            <text class="sheet-close" @tap="closeCustomerSelector">关闭</text>
          </view>
        </view>
        <input
          v-model="customerQuery"
          class="search-input"
          focus
          confirm-type="search"
          placeholder="搜索客户名称 / 拼音 / 首字母"
        />
        <scroll-view scroll-y class="option-list">
          <text v-if="loading || customerSelectorBusy" class="empty-state">正在读取可选客户和价格表…</text>
          <view v-for="customer in (loading || customerSelectorBusy ? [] : filteredCustomers)" :key="customer.id" class="option-row" @tap="chooseCustomer(customer)">
            <text class="option-name">{{ customer.name }}</text>
          </view>
          <text v-if="!loading && !customerSelectorBusy && !filteredCustomers.length" class="empty-state">没有找到客户</text>
        </scroll-view>
        <text class="result-hint">最多显示 20 条，请输入更多关键词缩小范围</text>
      </view>
    </view>

    <ProductFamilyPickerSheet
      v-if="form.customer_id"
      :key="form.customer_id"
      :keep-mounted="true"
      :visible="productSelectorOpen"
      :families="formData?.product_families || []"
      :customer-id="form.customer_id"
      :loading="productCatalogLoading"
      @close="closeProductSelector"
      @select="chooseProduct"
    />

    <EmployeeCustomerEditor
      v-if="customerContext"
      :visible="customerEditorOpen"
      :token="session.token"
      :customer-id="editingCustomerID"
      :context="customerContext"
      @close="closeCustomerEditor"
      @saved="customerSaved"
    />
    </template>
  </view>
</template>

<style scoped>
.voucher-row { display: flex; align-items: center; justify-content: space-between; gap: 14rpx; margin-top: 18rpx; }
.voucher-row button { margin: 0; padding: 0 20rpx; font-size: 26rpx; }
.voucher-row .label { margin: 0; }
.finance-notice { display: flex; flex-direction: column; gap: 6rpx; padding: 18rpx 20rpx; margin: 12rpx 0 24rpx; background: #edf6f1; border-radius: 14rpx; color: #365d48; font-size: 25rpx; line-height: 1.5; }
.finance-notice.reviewed { color: #804f10; background: #fff5e6; }
.finance-status { display: flex; justify-content: space-between; gap: 8rpx; flex-wrap: wrap; font-weight: 700; font-size: 27rpx; }
.previous-amount { display: block; font-size: 24rpx; line-height: 1.5; color: #62766b; font-weight: normal; }

.prepayment-presets{display:flex;gap:16rpx;margin:12rpx 0}.prepayment-presets button{flex:1;margin:0;font-size:28rpx;line-height:2.4;color:#2563eb;background:#eff6ff}.prepayment-presets button.selected{color:#fff;background:#2563eb}
.page { min-height: 100vh; padding: 28rpx; background: #f5f7f6; box-sizing: border-box; }
.panel { padding: 28rpx; background: #fff; border-radius: 18rpx; }
.title-row { display: flex; align-items: center; justify-content: space-between; gap: 16rpx; margin-bottom: 28rpx; }
.title { font-size: 36rpx; font-weight: 800; }
.draft-meta { color: #718078; font-size: 21rpx; }
.section-head { display: flex; align-items: center; justify-content: space-between; margin: 30rpx 0 18rpx; padding-top: 24rpx; border-top: 1rpx solid #edf1ee; }
.section-title { font-size: 30rpx; font-weight: 750; }
.section-title.standalone { margin: 30rpx 0 18rpx; padding-top: 24rpx; border-top: 1rpx solid #edf1ee; }
.label { display: block; margin: 0 0 8rpx 4rpx; color: #42524a; font-size: 25rpx; font-weight: 650; }
.hint { display: block; margin: -8rpx 0 20rpx; color: #718078; font-size: 23rpx; }
.field { width: 100%; min-height: 82rpx; margin-bottom: 18rpx; padding: 20rpx; border: 1rpx solid #dfe7e2; border-radius: 12rpx; box-sizing: border-box; background: #fff; }
.selector-field { display: flex; align-items: center; justify-content: space-between; gap: 16rpx; }
.customer-field-row { display: flex; align-items: stretch; gap: 12rpx; }
.customer-field { flex: 1; min-width: 0; }
.compact-action { flex: 0 0 auto; width: 110rpx; margin: 0 0 18rpx; padding: 0; min-height: 82rpx; line-height: 82rpx; border: 1rpx solid #28624a; background: #fff; color: #28624a; font-size: 24rpx; }
.chevron { color: #7b8780; font-size: 38rpx; line-height: 1; }
.muted { color: #9aa59f; background: #f7f9f8; }
.area { height: 130rpx; }
.input-with-unit { position: relative; }
.input-with-unit .field { padding-right: 150rpx; }
.unit-suffix { position: absolute; top: 25rpx; right: 22rpx; color: #65736b; font-size: 24rpx; }
.item-card { margin-bottom: 18rpx; padding: 22rpx; border: 1rpx solid #dce7e0; border-radius: 16rpx; background: #fbfdfc; }
.item-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 18rpx; }
.saved-item-summary { display: block; margin-top: 8rpx; font-size: 24rpx; color: #62766b; }
.item-title { color: #203b2e; font-size: 27rpx; font-weight: 750; }
.add-item, .remove-item { margin: 0; padding: 0 20rpx; min-height: 58rpx; line-height: 58rpx; border: 1rpx solid #28624a; background: #fff; color: #28624a; font-size: 23rpx; }
.add-item-after-list { width: 100%; margin: 2rpx 0 20rpx; border-style: dashed; }
.remove-item { border-color: #d7aaa3; color: #9a3e34; }
.item-error { display: block; margin: -8rpx 0 16rpx; color: #a7352a; font-size: 23rpx; }
.order-total { display: flex; align-items: center; justify-content: space-between; margin: 10rpx 0 24rpx; padding: 22rpx; border-radius: 12rpx; background: #edf5f0; color: #355345; font-size: 27rpx; font-weight: 700; }
.order-total-value { color: #1d5b3f; font-size: 32rpx; font-weight: 850; }
.fee-editor-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16rpx; }
.grand-total { margin-top: 0; background: #e4f1e9; }
.preserved-pricing-hint { display: flex; flex-direction: column; gap: 6rpx; margin: -4rpx 0 18rpx; color: #718078; font-size: 22rpx; }
.form-actions { display: flex; flex-wrap: wrap; gap: 14rpx; margin-top: 12rpx; }
.form-actions button { margin: 0; }
.draft-action-group { display: flex; flex: 1 1 100%; flex-wrap: wrap; gap: 14rpx; }
.form-actions .clear-draft-button { flex: 1 1 100%; border: 1rpx solid #d7aaa3; background: #fff; color: #9a3e34; }
.form-actions .draft-button, .form-actions .submit { flex: 1 1 0; }
.draft-button { border: 1rpx solid #28624a; background: #fff; color: #28624a; }
.submit { background: #28624a; color: #fff; }
.status-card { display: flex; align-items: center; justify-content: space-between; gap: 16rpx; margin-bottom: 22rpx; padding: 18rpx 20rpx; border-radius: 12rpx; background: #eef5f1; color: #355345; font-size: 24rpx; }
.error-card { background: #fff2f0; color: #a7352a; }
.status-action { flex: 0 0 auto; margin: 0; padding: 0 22rpx; min-height: 58rpx; line-height: 58rpx; background: #28624a; color: #fff; font-size: 24rpx; }
.overlay { position: fixed; inset: 0; z-index: 100; display: flex; align-items: flex-end; background: rgba(16, 28, 22, .48); }
.select-sheet { width: 100%; max-height: 78vh; padding: 28rpx 28rpx calc(24rpx + env(safe-area-inset-bottom)); border-radius: 24rpx 24rpx 0 0; box-sizing: border-box; background: #fff; }
.sheet-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 20rpx; }
.sheet-actions { display: flex; align-items: center; gap: 12rpx; }
.sheet-title { color: #1e362a; font-size: 32rpx; font-weight: 800; }
.sheet-create, .sheet-close { padding: 12rpx; color: #28624a; font-size: 26rpx; }
.sheet-close { color: #718078; }
.search-input { width: 100%; min-height: 78rpx; padding: 0 22rpx; border: 2rpx solid #b8ccc0; border-radius: 12rpx; box-sizing: border-box; background: #f9fbfa; }
.option-list { height: 52vh; margin-top: 14rpx; }
.option-row { display: flex; flex-direction: column; gap: 8rpx; padding: 22rpx 10rpx; border-bottom: 1rpx solid #edf1ee; }
.option-name { color: #172c22; font-size: 29rpx; font-weight: 700; }
.empty-state { display: block; padding: 80rpx 20rpx; color: #7d8982; text-align: center; }
.result-hint { display: block; padding-top: 14rpx; color: #89958e; font-size: 21rpx; text-align: center; }
@media (max-width: 380px) {
  .fee-editor-grid { grid-template-columns: 1fr; gap: 0; }
}
</style>
