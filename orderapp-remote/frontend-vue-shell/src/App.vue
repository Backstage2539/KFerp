<template>
  <div class="layout">
    <div v-if="isMobile && mobileOpen" class="overlay" @click="mobileOpen = false"></div>

    <aside class="sidebar" :class="sidebarClass">
      <div class="brand">ERP</div>
      <nav>
        <template v-for="g in availableMenuGroups" :key="g.id">
          <button
            class="section-toggle"
            :class="{ active: currentGroupId === g.id }"
            type="button"
            :aria-expanded="isGroupOpen(g.id)"
            @click="toggleGroup(g.id)">
            <span class="section-name">{{ g.name }}</span>
            <span class="section-caret">{{ isGroupOpen(g.id) ? 'v' : '>' }}</span>
          </button>
          <div v-show="isGroupOpen(g.id)" class="section-items">
            <button
              v-for="item in g.items"
              :key="item.key"
              class="menu"
              :class="{ active: currentKey === item.key }"
              @click="open(item.key)">
              {{ item.label }}
            </button>
          </div>
        </template>
      </nav>
    </aside>

    <main ref="content" class="content" :style="notificationStackStyle">
      <header class="top" :class="{ compact: !showTitle }">
        <button class="toggle" @click="toggleMenu">{{ toggleLabel }}</button>
        <div v-if="showTitle" class="title">{{ title }}</div>
        <div v-if="showViewContextSelector" class="view-context-switcher workspace-switcher" role="group" aria-label="当前视图">
          <span class="view-context-caption">当前视图</span>
          <button
            type="button"
            :class="{ active: currentViewContext.type === FACTORY_VIEW_CONTEXT }"
            @click="setViewContextType(FACTORY_VIEW_CONTEXT)">
            工厂总览
          </button>
          <button
            type="button"
            :class="{ active: currentViewContext.type === CUSTOMER_VIEW_CONTEXT }"
            @click="setViewContextType(CUSTOMER_VIEW_CONTEXT)">
            客户
          </button>
          <button
            type="button"
            :class="{ active: currentViewContext.type === ORDER_VIEW_CONTEXT }"
            @click="setViewContextType(ORDER_VIEW_CONTEXT)">
            订单
          </button>
        </div>
        <label v-if="showWorkspaceCustomerSelector" class="workspace-customer">
          <span>客户</span>
          <SearchableSelect
            v-model="workspaceCustomerId"
            :options="sortedWorkspaceCustomers"
            :option-label="customerOptionLabel"
            :option-meta="customerOptionMeta"
            :option-value="optionNumericValue"
            placeholder="选择客户"
            empty-text="没有匹配客户"
            @open="loadWorkspaceCustomers"
            @select="rememberWorkspaceCustomer" />
        </label>
        <label v-if="showWorkspaceOrderSelector" class="workspace-customer view-context-order">
          <span>订单</span>
          <SearchableSelect
            v-model="workspaceOrderId"
            :options="workspaceOrderOptions"
            :option-label="orderOptionLabel"
            :option-meta="orderOptionMeta"
            :option-value="optionNumericValue"
            placeholder="选择订单"
            empty-text="没有匹配订单"
            @open="loadWorkspaceOrders" />
        </label>
        <div v-if="currentViewContextLabel" class="view-context-label">当前视图：{{ currentViewContextLabel }}</div>
        <div v-if="showViewContextSelector" class="view-context-presets" aria-label="保存视图">
          <select v-model.number="selectedViewContextPresetId" @focus="loadViewContextPresets" @change="applySelectedViewContextPreset">
            <option :value="0">常用视图</option>
            <option v-for="preset in viewContextPresets" :key="preset.id" :value="preset.id">{{ preset.name }}</option>
          </select>
          <button type="button" @click="saveCurrentViewContextPreset">保存当前视图</button>
          <button type="button" :disabled="!selectedViewContextPresetId" @click="disableSelectedViewContextPreset">停用视图</button>
          <button type="button" @click="resetViewContextToDefault">恢复默认视图</button>
        </div>
        <div v-if="actorName" class="actor">{{ actorName }}</div>
        <button v-if="currentActor" class="logout" type="button" @click="logout">退出</button>
      </header>
      <div v-if="shellUpdateAvailable" class="shell-update-notice" role="status">系统已更新，请先保存当前内容，再刷新页面使用新版本。</div>
      <div
        v-if="allNotifications.length"
        ref="notificationStack"
        class="global-notification-stack"
        :class="{ layered: visibleNotifications.length > 1 }">
        <div class="notification-window-toolbar">
          <span class="notification-window-count">{{ notificationWindowSummary }}</span>
          <div class="notification-window-actions">
            <button
              class="notification-arrow"
              type="button"
              aria-label="上一条通知"
              :disabled="!canScrollNotificationUp"
              @click="scrollNotificationWindow(-1)">↑</button>
            <button
              class="notification-arrow"
              type="button"
              aria-label="下一条通知"
              :disabled="!canScrollNotificationDown"
              @click="scrollNotificationWindow(1)">↓</button>
            <button class="notification-clear" type="button" @click="clearAllNotifications">清空</button>
          </div>
        </div>
        <div class="notification-window-list">
          <div
            v-for="(item, idx) in visibleNotifications"
            :key="item.id || idx"
            class="global-notification"
            :class="notificationToneClass(item)"
            :style="{ '--stack-index': idx }">
            <button class="notification-main" type="button" @click="openNotification(item)">
              <strong>{{ item.title }}</strong>
              <span>{{ item.body || '点击查看订单' }}</span>
            </button>
            <button class="notification-close" type="button" aria-label="关闭通知" @click="dismissNotification(item)">x</button>
          </div>
        </div>
      </div>
      <div v-if="authLoading" class="status">加载中</div>
      <div v-else-if="authError" class="status">{{ authError }}</div>
      <div v-else-if="!isCurrentAllowed" class="status">无权访问</div>
      <div v-else-if="needsCustomerSelection(currentViewContext)" class="status" role="status">请先在顶部选择客户，再查看该客户的业务。</div>
      <div v-else-if="currentViewContext.type === CUSTOMER_VIEW_CONTEXT && !supportsCustomerView(currentKey)" class="status" role="status">
        此页面包含工厂全局数据，请切换到工厂总览查看。
      </div>
      <ProductSettingsView
        v-else-if="isProductSettingsView"
        :key="currentViewIdentity"
        class="internal-view"
        :title="title"
        :view-key="currentKey"
        :section-mode="productSettingsSectionMode"
        :view-params="renderedViewParams"
        :workspace-mode="workspaceMode"
        :view-context="currentViewContext"
        :customer-context-id="workspaceCustomerContextId"
        :customer-context-label="workspaceCustomerLabel"
        :customer-account-actor="isCustomerActor"
        :portal-page="currentKey" />
      <component
        v-else
        :key="currentViewIdentity"
        :is="resolveInternalView(currentKey)"
        class="internal-view"
        :title="title"
        :view-key="currentKey"
        :view-params="renderedViewParams"
        :workspace-mode="workspaceMode"
        :view-context="currentViewContext"
        :customer-context-id="workspaceCustomerContextId"
        :customer-context-label="workspaceCustomerLabel"
        :customer-account-actor="isCustomerActor"
        :actor="currentActor"
        :portal-page="currentKey" />
    </main>
  </div>
</template>

<script setup>
import { computed, defineAsyncComponent, h, markRaw, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { apiGet } from './api/client'
import { createShellUpdateMonitor } from './lib/shell-update-monitor.js'
import { customerWorkspaceMenu, customerWorkspacePages } from './lib/customer-workspace'
import { customerAccountView } from './lib/customer-account'
const AsyncViewLoading = {
  name: 'AsyncViewLoading',
  setup() {
    return () => h('section', { class: 'view-loading', role: 'status' }, [
      h('strong', '正在打开页面'),
      h('span', '正在加载当前页面数据与功能…'),
    ])
  },
}

const AsyncViewError = {
  name: 'AsyncViewError',
  setup() {
    return () => h('section', { class: 'view-load-error', role: 'alert' }, [
      h('strong', '页面加载失败'),
      h('span', '可能是版本文件已更新，请重试；未保存的表单不会自动刷新。'),
      h('button', { type: 'button', onClick: () => window.dispatchEvent(new Event('kferp:retry-view')) }, '重试'),
    ])
  },
}

function lazyView(loader) {
  return defineAsyncComponent({
    loader,
    loadingComponent: AsyncViewLoading,
    errorComponent: AsyncViewError,
    delay: 0,
    timeout: 30000,
    onError(error, retry, fail, attempts) {
      if (attempts < 2) retry()
      else fail(error)
    },
  })
}
const AllocationLogsView = lazyView(() => import('./views/AllocationLogsView.vue'))
const AuditView = lazyView(() => import('./views/AuditView.vue'))
const BusinessSettingsView = lazyView(() => import('./views/BusinessSettingsView.vue'))
const CompanyProfileView = lazyView(() => import('./views/CompanyProfileView.vue'))
const CompanyStaffView = lazyView(() => import('./views/CompanyStaffView.vue'))
const ContractsView = lazyView(() => import('./views/ContractsView.vue'))
const CostingView = lazyView(() => import('./views/CostingView.vue'))
const CustomerCapabilityTemplatesView = lazyView(() => import('./views/CustomerCapabilityTemplatesView.vue'))
const SampleRequestsView = lazyView(() => import('./views/SampleRequestsView.vue'))
const CustomersView = lazyView(() => import('./views/CustomersView.vue'))
const CustomerFulfillmentView = lazyView(() => import('./views/CustomerFulfillmentView.vue'))
const CustomerAccountView = lazyView(() => import('./views/CustomerAccountView.vue'))
const CustomerProcessingPortalView = lazyView(() => import('./views/CustomerProcessingPortalView.vue'))
const CustomerPortalSettingsView = lazyView(() => import('./views/CustomerPortalSettingsView.vue'))
const DeliveryNoteView = lazyView(() => import('./views/DeliveryNoteView.vue'))
const FinanceClosingView = lazyView(() => import('./views/FinanceClosingView.vue'))
const FinanceDashboardView = lazyView(() => import('./views/FinanceDashboardView.vue'))
const FinanceExpensesView = lazyView(() => import('./views/FinanceExpensesView.vue'))
const FinanceReportView = lazyView(() => import('./views/FinanceReportView.vue'))
const FinanceSettingsView = lazyView(() => import('./views/FinanceSettingsView.vue'))
const FinanceTaxLedgerView = lazyView(() => import('./views/FinanceTaxLedgerView.vue'))
const InventoryView = lazyView(() => import('./views/InventoryView.vue'))
const IndustryFieldTemplatesView = lazyView(() => import('./views/IndustryFieldTemplatesView.vue'))
const JobCardsView = lazyView(() => import('./views/JobCardsView.vue'))
const LogisticsSettingsView = lazyView(() => import('./views/LogisticsSettingsView.vue'))
const MachinesView = lazyView(() => import('./views/MachinesView.vue'))
const MallSettingsView = lazyView(() => import('./views/MallSettingsView.vue'))
const ManufacturingOperationsView = lazyView(() => import('./views/ManufacturingOperationsView.vue'))
const ManufacturingWorkstationsView = lazyView(() => import('./views/ManufacturingWorkstationsView.vue'))
const MaterialBatchesView = lazyView(() => import('./views/MaterialBatchesView.vue'))
const MaterialsView = lazyView(() => import('./views/MaterialsView.vue'))
const OrderEntryView = lazyView(() => import('./views/OrderEntryView.vue'))
const OrderInvoiceView = lazyView(() => import('./views/OrderInvoiceView.vue'))
const OrdersView = lazyView(() => import('./views/OrdersView.vue'))
const OperationManualView = lazyView(() => import('./views/OperationManualView.vue'))
const ProcessingBillingView = lazyView(() => import('./views/ProcessingBillingView.vue'))
const OutsourceSettingsView = lazyView(() => import('./views/OutsourceSettingsView.vue'))
const NotificationSettingsView = lazyView(() => import('./views/NotificationSettingsView.vue'))
const ProducePlanView = lazyView(() => import('./views/ProducePlanView.vue'))
const ProduceRunningView = lazyView(() => import('./views/ProduceRunningView.vue'))
const ProductionCostsView = lazyView(() => import('./views/ProductionCostsView.vue'))
const ProductionFlowView = lazyView(() => import('./views/ProductionFlowView.vue'))
const ProductionLogsView = lazyView(() => import('./views/ProductionLogsView.vue'))
const ProductionScheduleView = lazyView(() => import('./views/ProductionScheduleView.vue'))
const ProductionSystemCheckView = lazyView(() => import('./views/ProductionSystemCheckView.vue'))
const ProductionSettingsView = lazyView(() => import('./views/ProductionSettingsView.vue'))
const SpecTemplatesView = lazyView(() => import('./views/SpecTemplatesView.vue'))
const ProcessTemplatesView = lazyView(() => import('./views/ProcessTemplatesView.vue'))
const ProductSettingsView = lazyView(() => import('./views/ProductSettingsView.vue'))
const ProductCreatorView = lazyView(() => import('./views/ProductCreatorView.vue'))
const PurchaseView = lazyView(() => import('./views/PurchaseView.vue'))
const QualityInspectionsView = lazyView(() => import('./views/QualityInspectionsView.vue'))
const RequirementsView = lazyView(() => import('./views/RequirementsView.vue'))
const SalesOrderSettingsView = lazyView(() => import('./views/SalesOrderSettingsView.vue'))
const SalesOrderView = lazyView(() => import('./views/SalesOrderView.vue'))
const SenderSettingsView = lazyView(() => import('./views/SenderSettingsView.vue'))
const StockBatchesView = lazyView(() => import('./views/StockBatchesView.vue'))
const StockLedgerView = lazyView(() => import('./views/StockLedgerView.vue'))
const StockOperationsView = lazyView(() => import('./views/StockOperationsView.vue'))
const StockOutboundLogsView = lazyView(() => import('./views/StockOutboundLogsView.vue'))
const UISettingsView = lazyView(() => import('./views/UISettingsView.vue'))
const GroupTemplatesView = lazyView(() => import('./views/GroupTemplatesView.vue'))
const WarehouseInventoryView = lazyView(() => import('./views/WarehouseInventoryView.vue'))
const WorkstationView = lazyView(() => import('./views/WorkstationView.vue'))
const WorkOrdersView = lazyView(() => import('./views/WorkOrdersView.vue'))

import { clearStoredAuthToken, fetchCurrentActor, hasStoredAuthToken, logoutCurrentSession } from './api/auth.js'
import { appURL } from './api/client.js'
import { sampleNotificationNavigation, actorCanUseSamples } from './lib/samples.js'
import { fetchCustomerProcessingPortalOverview } from './api/customer-fulfillment.js'
import { fetchERPNotifications, fetchScopedERPNotifications, markNotificationRead } from './api/message-center.js'
import { fetchUISettings } from './api/ui-settings.js'
import {
  disableViewContextPreset as disableViewContextPresetAPI,
  fetchAllCustomerOptions,
  fetchViewContextPresets,
  fetchWorkspaceOrderOptions,
  saveViewContextPreset,
} from './api/view-context.js'
import {
  clampNotificationWindowStart,
  dedupeNotifications,
  filterDismissedNotifications,
  notificationBackendIDs,
  notificationWindow,
} from './lib/global-notifications.js'
import { relativeURLForHistory, replaceHistoryURL, viewNavigationURL } from './lib/url-state.js'
import { installTableAutoPagination } from './lib/table-auto-pagination.js'
import SearchableSelect from './components/SearchableSelect.vue'
import {
  defaultExpandedGroups,
  groupForView,
  menuGroups,
  menuMap,
  restoreExpandedGroups,
  toggleExpandedGroup,
} from './lib/menu-ia.js'
import { actorHasFullViewAccess, filterMenuGroups, isViewAllowed } from './lib/menu-permissions.js'
import {
  CUSTOMER_WORKSPACE_MODE,
  FACTORY_WORKSPACE_MODE,
  WORKSPACE_CUSTOMERS_REFRESH_EVENT,
  customerOptionLabel,
  customerOptionMeta,
  recentCustomerKey,
  parseRecentCustomerIDs,
  sortCustomersByRecency,
  defaultWorkspaceEntryKey,
  isCustomerAccountActor,
  menuGroupsForWorkspaceMode,
  normalizeWorkspaceMode,
} from './lib/workspace-mode.js'
import {
  CUSTOMER_VIEW_CONTEXT,
  EXTERNAL_CUSTOMER_VIEW_CONTEXT,
  FACTORY_VIEW_CONTEXT,
  ORDER_VIEW_CONTEXT,
  currentViewLabel,
  customerIDForViewContext,
  customerViewContextFromOption,
  externalCustomerViewContext,
  legacyWorkspaceModeForViewContext,
  menuGroupsForViewContext,
  needsCustomerSelection,
  supportsCustomerView,
  switchedViewParams,
  normalizeViewContext,
  orderIDForViewContext,
  orderViewContextFromOption,
  viewContextFromURL,
  viewContextToURLParams,
  viewContextViewParams,
} from './lib/view-context.js'

const collapsed = ref(false)
const content = ref(null)
const notificationStack = ref(null)
const viewAliases = {
  productionOverview: 'workstationView',
  userPermissions: 'employees',
  materialReceipts: 'purchase',
  wipMaterials: 'stockOperations',
  stockAdjustments: 'stockOperations',
  bom: 'productionConfig',
}
function normalizeViewKey(key) {
  return viewAliases[key] || key
}
const viewContextStorageKey = 'kferp.view-context'
const workspaceModeStorageKey = 'kferp.workspace.mode'
const workspaceCustomerStorageKey = 'kferp.workspace.customerId'
const workspaceOrderStorageKey = 'kferp.workspace.orderId'
const requestedURLParams = new URL(window.location.href).searchParams
const requestedViewParam = requestedURLParams.get('view')
const requestedView = normalizeViewKey(requestedViewParam)
const requestedViewFromUrl = !!requestedViewParam
const freshLogin = requestedURLParams.get('fresh_login') === '1'
const initialViewContext = initialViewContextFromRequest()
const currentViewContext = ref(initialViewContext)
const workspaceMode = ref(legacyWorkspaceModeForViewContext(initialViewContext))
const workspaceCustomerId = ref(customerIDForViewContext(initialViewContext))
const workspaceOrderId = ref(orderIDForViewContext(initialViewContext))
const workspaceCustomerOptions = ref([])
const recentCustomerIDs = ref([])
const sortedWorkspaceCustomers = computed(() => sortCustomersByRecency(workspaceCustomerOptions.value, recentCustomerIDs.value))
const workspaceOrderOptions = ref([])
const viewContextPresets = ref([])
const workspaceCustomersLoaded = ref(false)
const workspaceOrdersLoaded = ref(false)
const viewContextPresetsLoaded = ref(false)
const viewLoadGeneration = ref(0)
const selectedViewContextPresetId = ref(0)
const unknownRequestedView = requestedViewFromUrl && requestedView && !menuMap[requestedView] ? requestedView : ''
const currentKey = ref(requestedView && menuMap[requestedView] ? requestedView : (unknownRequestedView || 'order'))
const currentViewParams = ref(viewContextViewParams(readViewParams(), currentViewContext.value))
const transientReturnNavigation = ref(null)
const externalCustomerContextType = EXTERNAL_CUSTOMER_VIEW_CONTEXT // external_customer
const isMobile = ref(false)
const mobileOpen = ref(false)
let touchStartX = 0
let touchStartY = 0
const mobileSwipeMinDistance = 60
const mobileSwipeMaxVerticalDrift = 80
const expandedGroups = ref(defaultExpandedGroups(menuGroupsForViewContext(menuGroups, currentViewContext.value), currentKey.value))
const menuStorageKey = 'kferp.menu.expandedGroups'
const authLoading = ref(true)
const authError = ref('')
const currentActor = ref(null)
const customerAccountContext = ref(null)
const uiSettings = ref({ hide_customer_account_fulfillment: true })
const dismissedNotificationStorageKey = 'kferp.dismissed-notifications.v1'
const notificationFetchLimit = 100
const notificationWindowSize = 3
const notifications = ref([])
const localNotifications = ref([])
const dismissedNotificationIDs = ref(readDismissedNotificationIDs())
const notificationWindowStart = ref(0)
const notificationStackSpace = ref(0)
const workspaceCustomersRefreshEventName = WORKSPACE_CUSTOMERS_REFRESH_EVENT
let notificationTimer = 0
let stopTableAutoPagination = null

const UnknownView = {
  name: 'UnknownView',
  props: {
    title: { type: String, default: '' },
    viewKey: { type: String, default: '' },
  },
  setup(props) {
    return () => h('section', { class: 'unknown-view' }, [
      h('h2', '未知页面'),
      h('p', `当前链接中的 view=${props.viewKey || '-'} 没有匹配的 Vue 页面。`),
    ])
  },
}

const internalViews = {
  sampleRequests: SampleRequestsView,
  sampleRequestsManual: OperationManualView,
  miniappEmployeeManual: OperationManualView,
  greenBatchManual: OperationManualView,
  order: OrderEntryView,
  orders: OrdersView,
  contracts: ContractsView,
  orderSalesManual: OperationManualView,
  orderResolutionManual: OperationManualView,
  orderInvoice: OrderInvoiceView,
  salesOrder: SalesOrderView,
  deliveryNote: DeliveryNoteView,
  warehouseInventory: WarehouseInventoryView,
  stockOperations: StockOperationsView,
  purchase: PurchaseView,
  materials: MaterialsView,
  materialBatches: MaterialBatchesView,
  stockLedger: StockLedgerView,
  stockBatches: StockBatchesView,
  stockOutboundLogs: StockOutboundLogsView,
  inventoryMaterialsManual: OperationManualView,
  stockManual: OperationManualView,
  processTemplates: ProcessTemplatesView,
  manufacturingOperations: ManufacturingOperationsView,
  manufacturingWorkstations: ManufacturingWorkstationsView,
  industryFieldTemplates: IndustryFieldTemplatesView,
  productMaster: ProductSettingsView,
  productCreator: ProductCreatorView,
  productCreatorManual: OperationManualView,
  groupManagement: GroupTemplatesView,
  groupTemplates: GroupTemplatesView,
  productCategoryManagement: ProductSettingsView,
  productPriceManagement: ProductSettingsView,
  productSpecTemplates: SpecTemplatesView,
  productConfigTemplates: ProductSettingsView,
  pricingGradientTemplates: ProductSettingsView,
  productUnitTemplates: ProductSettingsView,
  productSettings: ProductSettingsView,
  products: ProductSettingsView,
  mallSettings: MallSettingsView,
  costing: CostingView,
  costingManual: OperationManualView,
  greenBeanSalesManual: OperationManualView,
  financeDashboard: FinanceDashboardView,
  financeExpenses: FinanceExpensesView,
  processingBilling: ProcessingBillingView,
  financeClosing: FinanceClosingView,
  financeReport: FinanceReportView,
  financeTaxLedger: FinanceTaxLedgerView,
  financeSettings: FinanceSettingsView,
  financeManual: OperationManualView,
  producePlan: ProducePlanView,
  productionFlow: ProductionFlowView,
  workstationView: WorkstationView,
  // Compatibility for stale links; records now live in the work-order detail.
  productionAcceptance: WorkOrdersView,
  productionSystemCheck: ProductionSystemCheckView,
  productionConfig: ProductionSettingsView,
  produceRunning: ProduceRunningView,
  produceLogs: ProductionLogsView,
  workOrders: WorkOrdersView,
  jobCards: JobCardsView,
  productionSchedule: ProductionScheduleView,
  qualityInspections: QualityInspectionsView,
  productionCosts: ProductionCostsView,
  productionManual: OperationManualView,
  allocationLogs: AllocationLogsView,
  customers: CustomersView,
  products: ProductSettingsView,
  departments: CompanyStaffView,
  employees: CompanyStaffView,
  inventory: InventoryView,
  machines: MachinesView,
  companyProfile: CompanyProfileView,
  businessSettings: BusinessSettingsView,
  salesOrderSettings: SalesOrderSettingsView,
  logisticsSettings: LogisticsSettingsView,
  senderSettings: SenderSettingsView,
  outsourceSettings: OutsourceSettingsView,
  processingManagement: OutsourceSettingsView,
  notificationSettings: NotificationSettingsView,
  notificationManual: OperationManualView,
  customerCapabilityTemplates: CustomerCapabilityTemplatesView,
  customerPortalSettings: CustomerPortalSettingsView,
  customerPortalManual: OperationManualView,
  wechatOfficialManual: OperationManualView,
  pageEntryManual: OperationManualView,
  beanListCenterManual: OperationManualView,
  customerFulfillment: CustomerFulfillmentView,
  customerFulfillmentManual: OperationManualView,
  workspaceModeManual: OperationManualView,
  customerProcessingPortal: CustomerProcessingPortalView,
  customerOrders: CustomerAccountView,
  ...Object.fromEntries(customerWorkspacePages.map(([key]) => [key, CustomerProcessingPortalView])),
  customerOrderFees: CustomerAccountView,
  customerSettlement: CustomerAccountView,
  uiSettings: UISettingsView,
  settingsAuditManual: OperationManualView,
  freightManual: OperationManualView,
  shippingReturnManual: OperationManualView,
  audit: AuditView,
  reqProduct: RequirementsView,
  reqDev: RequirementsView,
  reqUnit: RequirementsView,
  reqApi: RequirementsView,
  reqReview: RequirementsView,
  requirementsManual: OperationManualView,
}

function resolveInternalView(key) {
  if (key === 'processingBilling' && currentViewParams.value?.finance_fees_only && !isCustomerActor.value) return markRaw(CustomerFulfillmentView)
  if (isCustomerActor.value && key === 'customerProcessingPortal') return markRaw(CustomerFulfillmentView)
  return markRaw(internalViews[key] || UnknownView)
}

const customerAccountActorMenuGroups = computed(() => customerWorkspaceMenu(customerAccountContext.value?.capabilities || []))

function readViewParams() {
  const params = new URL(window.location.href).searchParams
  const out = {}
  if (params.get('production_plan_id')) out.production_plan_id = params.get('production_plan_id')
  for (const key of ['warehouse', 'item_type', 'batch', 'ship_ready', 'scope', 'highlight_order_id', 'customer_id', 'order_id', 'order_no', 'processing_request_id', 'processing_request_no', 'stock_entry_id', 'work_center', 'operation_id', 'employee_id', 'work_order_id', 'work_order_no', 'job_card_id', 'running_item_id', 'material_id', 'shortage_g', 'reference_no', 'focus', 'batch_id', 'tab', 'action', 'return_source', 'production_bom_id', 'bom_id', 'entry', 'section', 'publication_id', 'template_id', 'type_id']) {
    const value = params.get(key)
    if (value) out[key] = value
  }
  if (requestedView === 'productCreator' && params.has('run_id')) out.run_id = params.get('run_id')
  if (requestedView === 'productSpecTemplates') {
    for (const key of ['ownerCustomerId', 'owner_customer_id', 'spec_template_id', 'spec_template_version_id']) {
      if (params.has(key)) out[key] = params.get(key)
    }
  }
  if (requestedViewParam === 'wipMaterials') {
    out.tab ||= 'stockEntries'
    out.action ||= 'issue'
  }
  if (requestedViewParam === 'stockAdjustments') {
    out.tab ||= 'adjustments'
  }
  if (requestedViewParam === 'bom') {
    out.tab ||= 'bom'
  }
  return out
}

function readStoredViewContext() {
  try {
    const raw = window.localStorage.getItem(viewContextStorageKey)
    if (raw) return normalizeViewContext(JSON.parse(raw))
  } catch {
    // Ignore invalid or unavailable localStorage.
  }
  const legacyMode = normalizeWorkspaceMode(readStorage(workspaceModeStorageKey))
  const legacyCustomerID = Number(readStorage(workspaceCustomerStorageKey) || 0)
  if (legacyMode === CUSTOMER_WORKSPACE_MODE || legacyCustomerID > 0) {
    return normalizeViewContext({ type: CUSTOMER_VIEW_CONTEXT, customerID: legacyCustomerID })
  }
  return { type: FACTORY_VIEW_CONTEXT }
}

function initialViewContextFromRequest() {
  return normalizeViewContext(viewContextFromURL(window.location.href, readStoredViewContext()))
}

function readStorage(key) {
  try {
    return window.localStorage.getItem(key) || ''
  } catch {
    return ''
  }
}

function writeStorage(key, value) {
  try {
    window.localStorage.setItem(key, String(value || ''))
  } catch {
    // Workspace preferences are a convenience; private mode should not block navigation.
  }
}

function dismissedNotificationIDList(value) {
  try {
    const raw = typeof value === 'string' ? JSON.parse(value || '[]') : value
    return Array.isArray(raw)
      ? raw.map((id) => Number(id || 0)).filter((id) => id > 0)
      : []
  } catch {
    return []
  }
}

function readDismissedNotificationIDs() {
  return dismissedNotificationIDList(readStorage(dismissedNotificationStorageKey))
}

function saveDismissedNotificationIDs(ids = []) {
  const unique = []
  const seen = new Set()
  for (const id of dismissedNotificationIDList(ids)) {
    if (seen.has(id)) continue
    seen.add(id)
    unique.push(id)
    if (unique.length >= 200) break
  }
  writeStorage(dismissedNotificationStorageKey, JSON.stringify(unique))
}

function rememberDismissedNotification(item) {
  const id = Number(item?.id || 0)
  if (id <= 0) return
  const next = [id, ...dismissedNotificationIDs.value.filter((existing) => Number(existing) !== id)]
  dismissedNotificationIDs.value = next.slice(0, 200)
  saveDismissedNotificationIDs(dismissedNotificationIDs.value)
}

function rememberDismissedNotificationIDs(ids = []) {
  const next = [
    ...notificationBackendIDs((ids || []).map((id) => ({ id }))),
    ...dismissedNotificationIDs.value,
  ]
  dismissedNotificationIDs.value = next.slice(0, 200)
  saveDismissedNotificationIDs(dismissedNotificationIDs.value)
}

function workspaceContext() {
  return { mode: workspaceMode.value, customerID: customerIDForViewContext(currentViewContext.value) || workspaceCustomerId.value }
}

function optionNumericValue(option) {
  return Number(option?.id || 0)
}

function applyViewContextToUrl(url) {
  for (const key of ['view_context', 'context', 'workspace', 'customer_id', 'customer_name', 'order_id', 'order_no']) {
    url.searchParams.delete(key)
  }
  const params = viewContextToURLParams(currentViewContext.value)
  for (const [key, value] of Object.entries(params)) {
    if (value) url.searchParams.set(key, value)
  }
  // Compatibility: old links using workspace=customer continue to round-trip.
  return url
}

function applyKeyToUrl(key, params = {}) {
  const url = new URL(window.location.href)
  replaceHistoryURL(applyViewContextToUrl(viewNavigationURL(url, key, viewContextViewParams(params, currentViewContext.value))))
}

function isProductSettingsKey(key) {
  return ['productMaster', 'productPriceManagement', 'productConfigTemplates', 'pricingGradientTemplates', 'productUnitTemplates', 'productSettings', 'products'].includes(key)
}

function hardNavigateToView(key, params = {}) {
  const requestedKey = key
  if (isCustomerActor.value) {
    const tab = { customerProcessing: 'workOrders', customerOrders: 'orders', customerDirectShip: 'dispatch', customerInventory: 'inventory', customerOrderFees: 'fees', customerSettlement: 'fees' }[key]
    if (tab) { key = 'customerProcessingPortal'; params = { ...params, tab } }
  }
  key = normalizeViewKey(key)
  if (requestedKey === 'bom') params = { ...params, tab: params?.tab || 'bom' }
  const url = applyViewContextToUrl(viewNavigationURL(new URL(window.location.href), key, viewContextViewParams(params, currentViewContext.value)))
  window.location.assign(relativeURLForHistory(url))
}

function scrollCurrentViewToTop() {
  nextTick(() => {
    if (content.value && typeof content.value.scrollTo === 'function') {
      content.value.scrollTo({ top: 0, left: 0, behavior: 'auto' })
    } else if (content.value) {
      content.value.scrollTop = 0
      content.value.scrollLeft = 0
    }
    if (window.scrollY || window.scrollX) {
      window.scrollTo({ top: 0, left: 0, behavior: 'auto' })
    }
  })
}

function open(key, params = {}, options = {}) {
  const requestedKey = key
  if (isCustomerActor.value) {
    const tab = { customerProcessing: 'workOrders', customerOrders: 'orders', customerDirectShip: 'dispatch', customerInventory: 'inventory', customerOrderFees: 'fees', customerSettlement: 'fees' }[key]
    if (tab) { key = 'customerProcessingPortal'; params = { ...params, tab } }
  }
  key = normalizeViewKey(key)
  if (requestedKey === 'bom') params = { ...params, tab: params?.tab || 'bom' }
  if (!menuMap[key]) return
  if (!isViewAllowed(key, allowedViewKeys.value)) return
  if (!window.dispatchEvent(new CustomEvent('kferp:before-navigate', { cancelable: true, detail: { key, params } }))) return
  transientReturnNavigation.value = options.returnNavigation
    ? { ...options.returnNavigation, targetKey: key }
    : null
  currentKey.value = key
  currentViewParams.value = viewContextViewParams(params, currentViewContext.value)
  ensureCurrentGroupOpen(key)
  applyKeyToUrl(key, currentViewParams.value)
  scrollCurrentViewToTop()
  if (isMobile.value) mobileOpen.value = false
}

function setCurrentViewContext(context, { reopen = true } = {}) {
  if (isCustomerActor.value) return
  const next = normalizeViewContext(context)
  const previous = currentViewContext.value
  const params = switchedViewParams(currentViewParams.value, previous, next)
  if (previous.type !== next.type || customerIDForViewContext(previous) !== customerIDForViewContext(next)
      || orderIDForViewContext(previous) !== orderIDForViewContext(next)) {
    if (reopen && !window.dispatchEvent(new CustomEvent('kferp:before-navigate', { cancelable: true, detail: { key: currentKey.value, params } }))) {
      workspaceCustomerId.value = customerIDForViewContext(previous)
      workspaceOrderId.value = orderIDForViewContext(previous)
      return
    }
    transientReturnNavigation.value = null
  }
  currentViewContext.value = next
  workspaceMode.value = legacyWorkspaceModeForViewContext(next)
  const customerID = customerIDForViewContext(next)
  workspaceCustomerId.value = customerID
  workspaceOrderId.value = orderIDForViewContext(next)
  writeStorage(viewContextStorageKey, JSON.stringify(next))
  writeStorage(workspaceModeStorageKey, workspaceMode.value)
  if (customerID > 0) writeStorage(workspaceCustomerStorageKey, customerID)
  if (workspaceOrderId.value > 0) writeStorage(workspaceOrderStorageKey, workspaceOrderId.value)
  expandedGroups.value = defaultExpandedGroups(availableMenuGroups.value, currentKey.value)
  if (reopen && !groupForView(availableMenuGroups.value, currentKey.value)
      && !(next.type === CUSTOMER_VIEW_CONTEXT && supportsCustomerView(currentKey.value) && isViewAllowed(currentKey.value, allowedViewKeys.value))) {
    const first = firstAllowedMenuKey()
    if (first) { open(first); return }
  }
  currentViewParams.value = params
  applyKeyToUrl(currentKey.value, currentViewParams.value)
  scrollCurrentViewToTop()
}

function setViewContextType(type) {
  if (type === FACTORY_VIEW_CONTEXT) {
    setCurrentViewContext({ type: FACTORY_VIEW_CONTEXT })
    return
  }
  if (type === ORDER_VIEW_CONTEXT) {
    const option = workspaceOrderOptions.value.find((item) => Number(item.id || item.order_id || 0) === Number(workspaceOrderId.value || 0))
    setCurrentViewContext(option ? orderViewContextFromOption(option) : { type: ORDER_VIEW_CONTEXT })
    return
  }
  const option = workspaceCustomerOptions.value.find((item) => Number(item.id || item.customer_id || 0) === Number(workspaceCustomerId.value || 0))
  setCurrentViewContext(option ? customerViewContextFromOption(option) : { type: CUSTOMER_VIEW_CONTEXT, customerID: workspaceCustomerId.value })
}

function setWorkspaceMode(mode) {
  if (isCustomerActor.value) {
    workspaceMode.value = CUSTOMER_WORKSPACE_MODE
    open('customerProcessingPortal')
    return
  }
  const nextMode = normalizeWorkspaceMode(mode)
  setViewContextType(nextMode === CUSTOMER_WORKSPACE_MODE ? CUSTOMER_VIEW_CONTEXT : FACTORY_VIEW_CONTEXT)
}

function persistExpandedGroups() {
  try {
    window.localStorage.setItem(menuStorageKey, JSON.stringify(expandedGroups.value))
  } catch {
    // localStorage may be unavailable in private or embedded contexts.
  }
}

function readStoredExpandedGroups() {
  try {
    return window.localStorage.getItem(menuStorageKey)
  } catch {
    return null
  }
}

function ensureCurrentGroupOpen(key) {
  const group = groupForView(availableMenuGroups.value, key)
  if (!group || expandedGroups.value.includes(group.id)) return
  expandedGroups.value = [...expandedGroups.value, group.id]
  persistExpandedGroups()
}

function isGroupOpen(id) {
  return expandedGroups.value.includes(id)
}

function toggleGroup(id) {
  expandedGroups.value = toggleExpandedGroup(expandedGroups.value, id)
  persistExpandedGroups()
}

function handleResize() {
  isMobile.value = window.innerWidth <= 900
  if (!isMobile.value) {
    mobileOpen.value = false
  }
  syncNotificationStackSpace()
}

function syncNotificationStackSpace() {
  nextTick(() => {
    if (!isMobile.value || !visibleNotifications.value.length || !notificationStack.value) {
      notificationStackSpace.value = 0
      return
    }
    const bottom = Number(notificationStack.value.getBoundingClientRect().bottom || 0)
    notificationStackSpace.value = bottom > 0 ? Math.ceil(bottom + 10) : 0
  })
}

function handleTouchStart(event) {
  if (!isMobile.value || !event.touches?.length) return
  const touch = event.touches[0]
  touchStartX = Number(touch.clientX || 0)
  touchStartY = Number(touch.clientY || 0)
}

function handleTouchEnd(event) {
  if (!isMobile.value || !touchStartX || !event.changedTouches?.length) return
  const touch = event.changedTouches[0]
  const deltaX = Number(touch.clientX || 0) - touchStartX
  const deltaY = Math.abs(Number(touch.clientY || 0) - touchStartY)
  touchStartX = 0
  touchStartY = 0
  if (deltaY > mobileSwipeMaxVerticalDrift || Math.abs(deltaX) < mobileSwipeMinDistance) return
  if (deltaX > 0 && !mobileOpen.value) {
    mobileOpen.value = true
    return
  }
  if (deltaX < 0 && mobileOpen.value) {
    mobileOpen.value = false
  }
}

function toggleMenu() {
  if (isMobile.value) {
    mobileOpen.value = !mobileOpen.value
    return
  }
  collapsed.value = !collapsed.value
}

function handleNavigateView(event) {
  const key = event?.detail?.key
  const canonicalKey = normalizeViewKey(key)
  if (!isCustomerActor.value && event?.detail?.viewContext) {
    setCurrentViewContext(event.detail.viewContext, { reopen: false })
  }
  if (!isCustomerActor.value && canonicalKey === 'customerFulfillment' && Number(event?.detail?.customerContext?.customerID) > 0) {
    setCurrentViewContext({ type: CUSTOMER_VIEW_CONTEXT, ...event.detail.customerContext }, { reopen: false })
  }
  if (key && menuMap[canonicalKey] && isViewAllowed(canonicalKey, allowedViewKeys.value)) {
    open(key, event?.detail?.params || {}, { returnNavigation: event?.detail?.returnNavigation || event?.detail?.return_navigation || null })
  }
}

function handleRetryView() {
  viewLoadGeneration.value += 1
}

function handleWorkspaceCustomerChange(event) {
  const nextCustomerID = Number(event?.detail?.customerID || 0)
  if (nextCustomerID > 0 && currentViewContext.value.type === CUSTOMER_VIEW_CONTEXT) {
    const option = workspaceCustomerOptions.value.find((item) => Number(item.id || item.customer_id || 0) === nextCustomerID)
    setCurrentViewContext(option ? customerViewContextFromOption(option) : { type: CUSTOMER_VIEW_CONTEXT, customerID: nextCustomerID })
  }
}

function loadRecentCustomers(event) {
  const key = recentCustomerKey(currentActor.value)
  if (event?.key && event.key !== key) return
  recentCustomerIDs.value = key ? parseRecentCustomerIDs(readStorage(key)) : []
}

async function rememberWorkspaceCustomer(option) {
  // Let the view switch run first. A blocked navigation must not promote the attempted choice.
  await nextTick()
  const id = optionNumericValue(option)
  if (!showWorkspaceCustomerSelector.value || !id || customerIDForViewContext(currentViewContext.value) !== id) return
  recentCustomerIDs.value = [id, ...recentCustomerIDs.value.filter(previous => previous !== id)]
  const key = recentCustomerKey(currentActor.value)
  if (key) writeStorage(key, JSON.stringify(recentCustomerIDs.value))
}

function handleWorkspaceCustomersRefresh() {
  workspaceCustomersLoaded.value = false
  void loadWorkspaceCustomers({ force: true }).catch(() => {})
}

async function loadWorkspaceCustomers({ force = false } = {}) {
  if (workspaceCustomersLoaded.value && !force) return workspaceCustomerOptions.value
  const rows = await fetchAllCustomerOptions()
  workspaceCustomerOptions.value = rows
  workspaceCustomersLoaded.value = true
  return rows
}

async function loadWorkspaceOrders({ force = false } = {}) {
  if (workspaceOrdersLoaded.value && !force) return workspaceOrderOptions.value
  const rows = await fetchWorkspaceOrderOptions()
  workspaceOrderOptions.value = rows
  workspaceOrdersLoaded.value = true
  return rows
}

async function loadViewContextPresets({ force = false } = {}) {
  if (viewContextPresetsLoaded.value && !force) return viewContextPresets.value
  const rows = await fetchViewContextPresets()
  viewContextPresets.value = rows
  viewContextPresetsLoaded.value = true
  return rows
}

function presetPayloadForCurrentViewContext(name) {
  return {
    name,
    context_type: currentViewContext.value.type,
    context_json: contextJSONForPreset(currentViewContext.value),
    menu_keys_json: availableMenuGroups.value.flatMap((group) => (group.items || []).map((item) => item.key)),
    sort_order: viewContextPresets.value.length + 1,
  }
}

function contextJSONForPreset(context) {
  const ctx = normalizeViewContext(context)
  const out = { type: ctx.type }
  if (ctx.customerID) out.customer_id = ctx.customerID
  if (ctx.customerName) out.customer_name = ctx.customerName
  if (ctx.orderID) out.order_id = ctx.orderID
  if (ctx.orderNo) out.order_no = ctx.orderNo
  return out
}

async function saveCurrentViewContextPreset() {
  const defaultName = currentViewContextLabel.value || '当前视图'
  const name = window.prompt('保存当前视图', defaultName)
  if (!name || !name.trim()) return
  try {
    const data = await saveViewContextPreset(presetPayloadForCurrentViewContext(name.trim()))
    await loadViewContextPresets({ force: true })
    selectedViewContextPresetId.value = Number(data?.preset?.id || 0)
  } catch (err) {
    window.alert(err.message || '保存视图失败')
  }
}

function applySelectedViewContextPreset() {
  const preset = viewContextPresets.value.find((row) => Number(row.id || 0) === Number(selectedViewContextPresetId.value || 0))
  if (!preset) return
  setCurrentViewContext({
    ...(preset.context_json || {}),
    type: preset.context_type,
  })
}

async function disableSelectedViewContextPreset() {
  const id = Number(selectedViewContextPresetId.value || 0)
  if (!id) return
  try {
    await disableViewContextPresetAPI(id)
    selectedViewContextPresetId.value = 0
    await loadViewContextPresets({ force: true })
  } catch (err) {
    window.alert(err.message || '停用视图失败')
  }
}

function resetViewContextToDefault() {
  selectedViewContextPresetId.value = 0
  setCurrentViewContext({ type: FACTORY_VIEW_CONTEXT })
}

function orderOptionLabel(option) {
  return option?.label || option?.order_no || `订单 #${option?.order_id || option?.id || ''}`
}

function orderOptionMeta(option) {
  const parts = []
  if (option?.customer_name) parts.push(option.customer_name)
  if (option?.order_date) parts.push(option.order_date)
  if (option?.status) parts.push(option.status)
  return parts.join(' / ')
}

async function loadCustomerAccountContext() {
  const data = await apiGet('/api/customer-processing/portal/workspace?page=context')
  customerAccountContext.value = data || {}
  const customerID = Number(data?.customer_id || 0)
  if (customerID <= 0) return
  currentViewContext.value = externalCustomerViewContext(data)
  workspaceCustomerId.value = customerID
  workspaceMode.value = CUSTOMER_WORKSPACE_MODE
  if (workspaceCustomerOptions.value.some((item) => Number(item.id) === customerID)) return
  workspaceCustomerOptions.value = [
    ...workspaceCustomerOptions.value,
    {
      id: customerID,
      name: data?.customer_name || `客户 #${customerID}`,
      company_name: data?.customer_name || '',
    },
  ]
}

let notificationRequest = 0
watch(() => [currentViewContext.value.type, customerIDForViewContext(currentViewContext.value)], () => {
  notifications.value = []
  localNotifications.value = []
  notificationWindowStart.value = 0
  void loadNotifications()
}, { flush: 'sync' })

async function loadNotifications() {
  const request = ++notificationRequest
  if (needsCustomerSelection(currentViewContext.value)) return
  if (!currentActor.value || !isViewAllowed('orders', allowedViewKeys.value)) return
  try {
    const data = currentViewContext.value.type === CUSTOMER_VIEW_CONTEXT
      ? await fetchScopedERPNotifications(notificationFetchLimit, customerIDForViewContext(currentViewContext.value))
      : await fetchERPNotifications(notificationFetchLimit)
    if (notificationRequest !== request) return
    notifications.value = dedupeNotifications(filterDismissedNotifications(data.notifications || [], dismissedNotificationIDs.value))
  } catch {
    // Notification polling must not block the main ERP workspace.
  }
}

async function clearAllNotifications() {
  const ids = notificationBackendIDs(allNotifications.value)
  rememberDismissedNotificationIDs(ids)
  localNotifications.value = []
  notifications.value = []
  notificationWindowStart.value = 0
  if (!ids.length) return
  try {
    await Promise.allSettled(ids.map((id) => markNotificationRead(id)))
  } catch {
    // Local dismissal already clears the stack; server read sync can retry on future item-level closes.
  }
}

async function loadUISettings() {
  try {
    const data = await fetchUISettings()
    uiSettings.value = {
      hide_customer_account_fulfillment: data?.settings?.hide_customer_account_fulfillment !== false,
    }
  } catch {
    uiSettings.value = { hide_customer_account_fulfillment: true }
  }
}

function startNotificationPolling() {
  stopNotificationPolling()
  loadNotifications()
  notificationTimer = window.setInterval(loadNotifications, 15000)
}

function stopNotificationPolling() {
  if (!notificationTimer) return
  window.clearInterval(notificationTimer)
  notificationTimer = 0
}

async function dismissNotification(item) {
  if (item?.local_notice) {
    localNotifications.value = localNotifications.value.filter((row) => String(row.id) !== String(item?.id))
    return
  }
  rememberDismissedNotification(item)
  notifications.value = filterDismissedNotifications(notifications.value, dismissedNotificationIDs.value)
  if (item?.id) {
    try {
      await markNotificationRead(item.id)
    } catch {
      // Local dismissal already hides the notice; server read sync can recover on the next close/open cycle.
    }
  }
}

async function openNotification(item) {
  if (item?.local_notice) {
    await dismissNotification(item)
    return
  }
  const sampleNavigation = sampleNotificationNavigation(item)
  if (sampleNavigation) {
    const returnNavigation = { key: currentKey.value, params: { ...currentViewParams.value }, label: '返回来源操作' }
    await dismissNotification(item)
    window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail: { ...sampleNavigation, returnNavigation } }))
    return
  }
  const payload = item?.payload || {}
  const orderID = Number(payload.highlight_order_id || payload.order_id || item?.source_id || 0)
  await dismissNotification(item)
  open('orders', {
    scope: payload.orders_scope || 'fulfillment',
    highlight_order_id: orderID || undefined,
  })
}

function notificationToneClass(item) {
  return `tone-${item?.tone || 'info'}`
}

function scrollNotificationWindow(delta) {
  notificationWindowStart.value = clampNotificationWindowStart(
    notificationWindowStart.value + Number(delta || 0),
    allNotifications.value.length,
    notificationWindowSize,
  )
}

function handleLocalNotification(event) {
  const detail = event?.detail || {}
  const title = String(detail.title || detail.message || '操作提示').trim()
  const body = String(detail.body || detail.message || '').trim()
  const rawTone = detail.tone || detail.type || 'info'
  const tone = rawTone === 'error' ? 'danger' : (rawTone === 'success' ? 'info' : rawTone)
  const id = `local-${Date.now()}-${Math.random().toString(36).slice(2)}`
  localNotifications.value = [
    {
      id,
      local_notice: true,
      title,
      body,
      tone,
    },
    ...localNotifications.value,
  ].slice(0, 5)
  window.setTimeout(() => {
    localNotifications.value = localNotifications.value.filter((row) => row.id !== id)
  }, 4200)
}

function firstAllowedMenuKey() {
  if (isCustomerActor.value) return 'customerProcessingPortal'
  const primary = defaultWorkspaceEntryKey(availableMenuGroups.value)
  if (primary) return primary
  if (isViewAllowed('customerProcessingPortal', allowedViewKeys.value)) return 'customerProcessingPortal'
  return ''
}

function clearFreshLoginFlag() {
  if (!freshLogin) return
  const url = new URL(window.location.href)
  url.searchParams.delete('fresh_login')
  replaceHistoryURL(url)
}

async function loadActor() {
  authLoading.value = true
  authError.value = ''
  if (!hasStoredAuthToken()) {
    redirectToLogin()
    return
  }
  try {
    currentActor.value = await fetchCurrentActor()
    loadRecentCustomers()
    await loadUISettings()
    if (isCustomerAccountActor(currentActor.value)) {
      await loadCustomerAccountContext()
      currentKey.value = customerAccountView(currentKey.value)
      const sharedTab = { customerProcessing: 'workOrders', customerOrders: 'orders', customerDirectShip: 'dispatch', customerInventory: 'inventory', customerOrderFees: 'fees', customerSettlement: 'fees' }[currentKey.value]
      if (sharedTab) { currentKey.value = 'customerProcessingPortal'; currentViewParams.value = { ...currentViewParams.value, tab: sharedTab } }
      if (!customerAccountActorMenuGroups.value.flatMap(group => group.items.map(item => item.key)).includes(currentKey.value)) {
        currentKey.value = 'customerProcessingPortal'
        currentViewParams.value = {}
      } else {
        currentViewParams.value = viewContextViewParams(currentViewParams.value, currentViewContext.value)
      }
      applyKeyToUrl(currentKey.value, currentViewParams.value)
    }
    expandedGroups.value = freshLogin
      ? defaultExpandedGroups(availableMenuGroups.value, currentKey.value)
      : restoreExpandedGroups(
        availableMenuGroups.value,
        readStoredExpandedGroups(),
        currentKey.value,
      )
    clearFreshLoginFlag()
    if (requestedViewParam && requestedView !== requestedViewParam) {
      applyKeyToUrl(currentKey.value, currentViewParams.value)
    }
    if (!requestedViewFromUrl && !isViewAllowed(currentKey.value, allowedViewKeys.value)) {
      const first = firstAllowedMenuKey()
      if (first) open(first)
    }
    startNotificationPolling()
  } catch (err) {
    if (err.status === 401) {
      clearStoredAuthToken()
      redirectToLogin()
      return
    }
    authError.value = err.message || '权限加载失败'
  } finally {
    authLoading.value = false
  }
}

function redirectToLogin() {
  window.location.replace(appURL('/login'))
}

async function logout() {
  stopNotificationPolling()
  try {
    await logoutCurrentSession()
  } catch {
    // Local logout should still complete if the session is already invalid.
  }
  clearStoredAuthToken()
  redirectToLogin()
}

const shellUpdateAvailable = ref(false)
let shellUpdateMonitor = null

onMounted(async () => {
  shellUpdateMonitor = createShellUpdateMonitor({ document, location: window.location, fetch: window.fetch.bind(window), setInterval: window.setInterval.bind(window), clearInterval: window.clearInterval.bind(window), onUpdate: () => { shellUpdateAvailable.value = true } })
  void shellUpdateMonitor.start()
  handleResize()
  stopTableAutoPagination = installTableAutoPagination(document.querySelector('.content') || document.body)
  expandedGroups.value = restoreExpandedGroups(
    availableMenuGroups.value,
    readStoredExpandedGroups(),
    currentKey.value,
  )
  await loadActor()
  if (!isCustomerActor.value && workspaceCustomerId.value > 0) void loadWorkspaceCustomers()
  if (workspaceOrderId.value > 0) void loadWorkspaceOrders()
  window.addEventListener('resize', handleResize)
  window.addEventListener('storage', loadRecentCustomers)
  window.addEventListener('touchstart', handleTouchStart, { passive: true })
  window.addEventListener('touchend', handleTouchEnd, { passive: true })
  window.addEventListener('kferp:navigate-view', handleNavigateView)
  window.addEventListener('kferp:retry-view', handleRetryView)
  window.addEventListener('kferp:notify', handleLocalNotification)
  window.addEventListener('kferp:workspace-customer-change', handleWorkspaceCustomerChange)
  window.addEventListener(workspaceCustomersRefreshEventName, handleWorkspaceCustomersRefresh)
})

onBeforeUnmount(() => {
  shellUpdateMonitor?.stop()
  window.removeEventListener('resize', handleResize)
  window.removeEventListener('storage', loadRecentCustomers)
  window.removeEventListener('touchstart', handleTouchStart)
  window.removeEventListener('touchend', handleTouchEnd)
  window.removeEventListener('kferp:navigate-view', handleNavigateView)
  window.removeEventListener('kferp:retry-view', handleRetryView)
  window.removeEventListener('kferp:notify', handleLocalNotification)
  window.removeEventListener('kferp:workspace-customer-change', handleWorkspaceCustomerChange)
  window.removeEventListener(workspaceCustomersRefreshEventName, handleWorkspaceCustomersRefresh)
  if (stopTableAutoPagination) stopTableAutoPagination()
  stopNotificationPolling()
})

const sidebarClass = computed(() => ({
  collapsed: !isMobile.value && collapsed.value,
  mobile: isMobile.value,
  open: isMobile.value && mobileOpen.value,
}))

const showTitle = computed(() => !isMobile.value && !collapsed.value)
const allowedViewKeys = computed(() => {
  if (!currentActor.value) return []
  if (isCustomerAccountActor(currentActor.value)) return customerAccountActorMenuGroups.value.flatMap(group => group.items.map(item => item.key))
  if (actorHasFullViewAccess(currentActor.value)) return null
  const views = Array.isArray(currentActor.value.allowed_views) ? currentActor.value.allowed_views : []
  return actorCanUseSamples(currentActor.value) ? views : views.filter(key => !['sampleRequests', 'sampleRequestsManual'].includes(key))
})
const isCustomerActor = computed(() => isCustomerAccountActor(currentActor.value))
const showWorkspaceSwitcher = computed(() => Boolean(currentActor.value) && !isCustomerActor.value)
const showViewContextSelector = computed(() => Boolean(currentActor.value) && !isCustomerActor.value)
const showWorkspaceCustomerSelector = computed(() => currentViewContext.value.type === CUSTOMER_VIEW_CONTEXT && !isCustomerActor.value)
const showWorkspaceOrderSelector = computed(() => currentViewContext.value.type === ORDER_VIEW_CONTEXT && !isCustomerActor.value)
const workspaceMenuGroups = computed(() => (isCustomerActor.value ? customerAccountActorMenuGroups.value : menuGroupsForViewContext(menuGroups, currentViewContext.value)))
const availableMenuGroups = computed(() => filterMenuGroups(workspaceMenuGroups.value, allowedViewKeys.value, {
  actor: currentActor.value,
  workspaceMode: workspaceMode.value,
  hideCustomerAccountFulfillment: uiSettings.value.hide_customer_account_fulfillment,
}))
const currentGroupId = computed(() => groupForView(availableMenuGroups.value, currentKey.value)?.id || '')
const toggleLabel = computed(() => {
  if (isMobile.value) return '弹出菜单'
  return collapsed.value ? '弹出菜单' : '收起菜单'
})
const isUnknownRequestedView = computed(() => Boolean(unknownRequestedView && currentKey.value === unknownRequestedView))
const title = computed(() => menuMap[currentKey.value]?.title || (isUnknownRequestedView.value ? '未知页面' : ''))
const actorName = computed(() => currentActor.value?.name || '')
const isCurrentAllowed = computed(() => isUnknownRequestedView.value || (menuMap[currentKey.value] && isViewAllowed(currentKey.value, allowedViewKeys.value)))
const isProductSettingsView = computed(() => isProductSettingsKey(currentKey.value))
const productSettingsSectionMode = computed(() => {
  if (currentKey.value === 'productCategoryManagement') return 'productCategoryManagement'
  if (currentKey.value === 'productPriceManagement') return 'productPriceManagement'
  if (currentKey.value === 'productConfigTemplates') return 'templates'
  if (currentKey.value === 'pricingGradientTemplates') return 'pricingGradientTemplates'
  if (currentKey.value === 'productUnitTemplates') return 'productUnitTemplates'
  return 'master'
})
const currentViewIdentity = computed(() => `${currentKey.value}:${currentViewContext.value.type}:${workspaceCustomerContextId.value || 0}:${orderIDForViewContext(currentViewContext.value) || 0}:${viewLoadGeneration.value}`)
const renderedViewParams = computed(() => {
  const params = { ...(currentViewParams.value || {}) }
  if (transientReturnNavigation.value && transientReturnNavigation.value.targetKey === currentKey.value) {
    params.return_navigation = transientReturnNavigation.value
  }
  return params
})
const allNotifications = computed(() => dedupeNotifications([...localNotifications.value, ...filterDismissedNotifications(notifications.value, dismissedNotificationIDs.value)]))
const visibleNotifications = computed(() => notificationWindow(allNotifications.value, notificationWindowStart.value, notificationWindowSize))
const canScrollNotificationUp = computed(() => notificationWindowStart.value > 0)
const canScrollNotificationDown = computed(() => notificationWindowStart.value + notificationWindowSize < allNotifications.value.length)
const notificationWindowSummary = computed(() => {
  const total = allNotifications.value.length
  if (!total) return '0 / 0'
  const start = clampNotificationWindowStart(notificationWindowStart.value, total, notificationWindowSize)
  const end = Math.min(total, start + notificationWindowSize)
  return `${start + 1}-${end} / ${total}`
})
const notificationStackStyle = computed(() => ({
  '--kferp-notice-stack-space': isMobile.value && visibleNotifications.value.length
    ? `${notificationStackSpace.value}px`
    : '0px',
}))
const workspaceCustomerOption = computed(() => (
  workspaceCustomerOptions.value.find((item) => Number(item.id) === Number(workspaceCustomerId.value)) || null
))
const workspaceCustomerLabel = computed(() => {
  if (legacyWorkspaceModeForViewContext(currentViewContext.value) !== CUSTOMER_WORKSPACE_MODE) return ''
  if (isCustomerActor.value && customerAccountContext.value?.customer_name) {
    return customerAccountContext.value.customer_name
  }
  if (currentViewContext.value.customerName) return currentViewContext.value.customerName
  return workspaceCustomerOption.value ? customerOptionLabel(workspaceCustomerOption.value) : (workspaceCustomerId.value ? `客户 #${workspaceCustomerId.value}` : '')
})
const workspaceCustomerContextId = computed(() => (
  legacyWorkspaceModeForViewContext(currentViewContext.value) === CUSTOMER_WORKSPACE_MODE
    ? Number(customerAccountContext.value?.customer_id || customerIDForViewContext(currentViewContext.value) || workspaceCustomerId.value || 0)
    : 0
))
const currentViewContextLabel = computed(() => currentViewLabel(currentViewContext.value, workspaceCustomerOptions.value))

watch(workspaceCustomerId, (next) => {
  if (currentViewContext.value.type !== CUSTOMER_VIEW_CONTEXT || customerIDForViewContext(currentViewContext.value) === Number(next || 0)) return
  setViewContextType(CUSTOMER_VIEW_CONTEXT)
})

watch(workspaceOrderId, (next) => {
  if (currentViewContext.value.type !== ORDER_VIEW_CONTEXT || orderIDForViewContext(currentViewContext.value) === Number(next || 0)) return
  setViewContextType(ORDER_VIEW_CONTEXT)
})

watch(allNotifications, (rows) => {
  notificationWindowStart.value = clampNotificationWindowStart(notificationWindowStart.value, rows.length, notificationWindowSize)
}, { flush: 'post' })

watch([visibleNotifications, isMobile], syncNotificationStackSpace, { flush: 'post' })
</script>

<style scoped>
.shell-update-notice { padding: 10px 16px; color: #664b00; background: #fff4cf; border: 1px solid #e8d08b; border-radius: 6px; line-height: 1.5; }
.view-loading,.view-load-error{min-height:180px;display:grid;place-content:center;justify-items:center;gap:8px;padding:32px;color:#4b5563}.view-loading strong,.view-load-error strong{color:#111827}.view-load-error button{border:1px solid #9ca3af;background:#fff;border-radius:6px;padding:7px 14px;cursor:pointer}
* { box-sizing: border-box; }
.layout { display: flex; height: 100vh; overflow: hidden; font-family: system-ui, -apple-system, Segoe UI, Roboto, Helvetica, Arial; position: relative; }
.sidebar { width: 260px; flex: 0 0 260px; height: 100vh; border-right: 1px solid #eee; padding: 18px 14px; background: #fafafa; transition: width .2s ease, flex-basis .2s ease, transform .2s ease, padding .2s ease; overflow-y: auto; overflow-x: hidden; overscroll-behavior: contain; -webkit-overflow-scrolling: touch; }
.sidebar.collapsed { width: 0; flex-basis: 0; border-right: 0; padding: 0; overflow: hidden; }
.sidebar.collapsed .brand,
.sidebar.collapsed nav,
.sidebar.collapsed .section-toggle,
.sidebar.collapsed .section-items,
.sidebar.collapsed .menu { display: none; }
.brand { font-size: 28px; line-height: 1.15; font-weight: 800; margin: 4px 0 22px; white-space: nowrap; letter-spacing: 0; }
.section-toggle {
  width: 100%;
  min-height: 48px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  border: 1px solid #d8d8d8;
  background: #fff;
  border-radius: 8px;
  padding: 12px 10px;
  color: #666;
  cursor: pointer;
  margin-bottom: 10px;
}
.section-toggle:hover { border-color: #bdbdbd; }
.section-toggle.active { border-color: #111; box-shadow: 0 0 0 1px #111 inset; background: #fff; color: #111; }
.section-name { font-size: 16px; line-height: 1.25; font-weight: 800; }
.section-caret { width: 20px; text-align: center; font-size: 18px; line-height: 1; color: #666; }
.section-items { margin: -4px 0 8px; padding-left: 10px; }
.toggle { border: 1px solid #999; background: #fff; border-radius: 8px; padding: 6px 10px; cursor: pointer; }
.menu { width: 100%; min-height: 44px; text-align: left; border: 1px solid #ddd; background: #fff; border-radius: 8px; padding: 11px 12px; cursor: pointer; margin-bottom: 8px; font-size: 15px; line-height: 1.25; }
.menu.active { border-color: #111; background: #f5f5f5; color: #111; box-shadow: 0 0 0 1px #111 inset; }
.content { flex: 1; display: flex; flex-direction: column; min-width: 0; height: 100vh; overflow-y: auto; overflow-x: hidden; overscroll-behavior: contain; -webkit-overflow-scrolling: touch; }
.top { display: flex; align-items: center; gap: 10px; padding: 10px 12px; border-bottom: 1px solid #eee; flex-wrap: wrap; }
.top.compact { gap: 8px; }
.title { font-weight: 600; }
.workspace-switcher {
  display: inline-flex;
  align-items: center;
  border: 1px solid #d8d8d8;
  border-radius: 8px;
  overflow: hidden;
  background: #fff;
}
.view-context-caption {
  padding: 0 9px;
  color: #555;
  font-size: 13px;
  line-height: 32px;
  border-right: 1px solid #d8d8d8;
  white-space: nowrap;
}
.workspace-switcher button {
  min-height: 32px;
  border: 0;
  border-right: 1px solid #d8d8d8;
  background: #fff;
  padding: 6px 10px;
  font-size: 13px;
  line-height: 1.2;
  cursor: pointer;
  color: #333;
}
.workspace-switcher button:last-child { border-right: 0; }
.workspace-switcher button.active { background: #111; color: #fff; }
.view-context-label {
  max-width: min(420px, 100%);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  padding: 6px 10px;
  color: #444;
  background: #f9f9f9;
  font-size: 13px;
  line-height: 1.35;
}
.view-context-presets {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.view-context-presets select,
.view-context-presets button {
  min-height: 32px;
  border: 1px solid #d8d8d8;
  border-radius: 8px;
  background: #fff;
  padding: 6px 9px;
  color: #333;
  font-size: 13px;
  line-height: 1.2;
}
.view-context-presets button:disabled { color: #aaa; cursor: not-allowed; }
.workspace-customer {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: min(320px, 100%);
  color: #555;
  font-size: 13px;
}
.workspace-customer span { white-space: nowrap; }
.workspace-customer :deep(.searchable-select) { flex: 1; min-width: 180px; }
.workspace-customer :deep(.select-control input) { min-height: 32px; padding: 6px 70px 6px 8px; }
.workspace-customer :deep(.select-toggle) { min-height: 32px; }
.actor { margin-left: auto; color: #666; font-size: 13px; }
.logout { margin-left: auto; border: 1px solid #d8d8d8; background: #fff; border-radius: 8px; padding: 6px 10px; cursor: pointer; color: #333; }
.actor + .logout { margin-left: 0; }
.logout:hover { border-color: #999; }
.status { padding: 28px; color: #666; }
.internal-view { min-height: calc(100vh - 56px); background: #fff; }
.overlay { position: fixed; inset: 0; background: rgba(0,0,0,.25); z-index: 25; }
.global-notification-stack {
  display: grid;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid #eef0f5;
  background: #fff;
}
.notification-window-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.notification-window-count {
  color: #5f6368;
  font-size: 12px;
}
.notification-window-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.notification-window-actions button {
  min-height: 28px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  background: #fff;
  color: #1f2937;
  cursor: pointer;
}
.notification-window-actions button:disabled {
  opacity: .45;
  cursor: not-allowed;
}
.notification-arrow {
  width: 30px;
  padding: 0;
}
.notification-clear {
  padding: 3px 9px;
}
.notification-window-list {
  display: grid;
  gap: 8px;
}
.global-notification {
  display: flex;
  align-items: stretch;
  gap: 8px;
  padding: 8px 10px;
  border: 1px solid #d7eadf;
  border-radius: 8px;
  background: #edf9f1;
  color: #11442b;
  box-shadow: 0 8px 20px rgba(15, 23, 42, 0.08);
}
.global-notification.tone-warning { background: #fff7df; border-color: #ead99a; color: #684800; }
.global-notification.tone-danger { background: #fff0f0; border-color: #efb9b9; color: #8a1f1f; }
.global-notification.tone-info { background: #eef6ff; border-color: #cfe0f5; color: #143b68; }
.notification-main {
  flex: 1;
  min-height: 38px;
  display: flex;
  align-items: center;
  gap: 10px;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
  padding: 0;
}
.notification-main strong { font-size: 14px; }
.notification-main span { font-size: 13px; }
.notification-close {
  width: 32px;
  border: 1px solid currentColor;
  border-radius: 6px;
  background: transparent;
  color: inherit;
  cursor: pointer;
}

:global(.list-pagination-controls) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 12px;
  color: #333;
}
:global(.list-pagination-controls .pagination-summary) { font-size: 13px; color: #5f6368; }
:global(.list-pagination-controls .pagination-actions) { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
:global(.list-pagination-controls label) { display: inline-flex; align-items: center; gap: 6px; color: #666; font-size: 13px; }
:global(.list-pagination-controls input),
:global(.list-pagination-controls select) {
  height: 34px;
  border: 1px solid #cfc8bf;
  border-radius: 6px;
  padding: 6px 8px;
  font: inherit;
  background: #fff;
}
:global(.list-pagination-controls input) { width: 72px; }
:global(.list-pagination-controls button) {
  min-height: 34px;
  border-radius: 6px;
  border: 1px solid #999;
  padding: 6px 10px;
  font: inherit;
  background: #fff;
  color: #1f1f1f;
  cursor: pointer;
}
:global(.list-pagination-controls button:disabled) { cursor: not-allowed; opacity: .55; }
.unknown-view {
  max-width: 680px;
  margin: 56px auto;
  padding: 24px;
  border: 1px solid #ddd5ca;
  border-radius: 8px;
  background: #fff;
}
.unknown-view h2 { margin: 0 0 8px; font-size: 20px; }
.unknown-view p { margin: 0; color: #5f5a52; line-height: 1.6; }

@media (max-width: 900px) {
  .sidebar.mobile {
    position: fixed;
    left: 0;
    top: 0;
    bottom: 0;
    z-index: 30;
    width: 280px;
    transform: translateX(-110%);
    border-right: 1px solid #eee;
    padding: 18px 14px;
  }
  .sidebar.mobile.open { transform: translateX(0); }
  .content { margin-left: 0 !important; }
  .top { padding: 10px; }
  .global-notification-stack {
    position: relative;
    z-index: 65;
    gap: 6px;
    padding: 8px max(12px, env(safe-area-inset-right)) 10px max(12px, env(safe-area-inset-left));
    border-bottom: 0;
    background: transparent;
  }
  .notification-window-toolbar {
    padding: 0 2px;
  }
  .notification-window-actions button {
    min-height: 32px;
  }
  .notification-window-list {
    gap: 0;
  }
  .global-notification-stack .global-notification {
    min-height: 64px;
    border-radius: 14px;
    box-shadow: 0 14px 32px rgba(15, 23, 42, 0.14);
    transform: translateY(calc(var(--stack-index) * 0px)) scale(calc(1 - var(--stack-index) * .025));
    transform-origin: top center;
  }
  .global-notification-stack .global-notification + .global-notification {
    margin-top: -10px;
  }
  .global-notification-stack.layered .global-notification:not(:first-child) {
    opacity: .92;
  }
  .notification-main {
    align-items: flex-start;
    flex-direction: column;
    gap: 3px;
    justify-content: center;
  }
  .notification-main span {
    line-height: 1.35;
  }
}
</style>
