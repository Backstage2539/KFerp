import { readEntryPart } from './employeeEntry'
import type {FulfillmentProgress} from "../utils/orderProgress"
import type { OrderWeightSnapshot } from '../utils/orderWeights'
import type { RegistrationProfile } from './registration'
import type { PriceTableOption } from '../utils/priceTables'
import { miniRequest, miniUpload } from './client'
import type { Capability } from '../utils/capabilities'
import type { MallOrderPayload, MallProduct } from '../utils/mall'
import type { ServiceKey } from '../utils/servicePage'
import type { MiniappThemeKey } from '../utils/themes'
import type { ProcessingStockRoute } from '../utils/processingStockRoute'

export type ProductKind = 'roasted' | 'roasted_bean' | 'green_bean' | 'drip_bag'
export type SalesUnit = 'bag' | 'box'

export type CustomerBinding = {
  customer_id: number
  customer_name: string
  role: string
  status: string
}

export type LoginResponse = {
 registration_complete?: boolean
 registration?: RegistrationProfile
  token: string
  mini_user_id: number
  current_customer_id: number
  theme_key?: MiniappThemeKey | string
  miniapp_entry_mode?: MiniappEntryMode | string
  account_type?: 'employee' | 'customer' | string
  employee_id?: number
  employee_name?: string
  roles?: string[]
  permissions?: string[]
  bindings: CustomerBinding[]
  capabilities: Capability[]
}

export type MeResponse = {
  can_act_for_customer?: boolean
  acting_employee_id?: number
  has_processing_history?: boolean
  has_bound_price_table?: boolean
 fulfillment_modes?: ('stock'|'on_demand')[]
 registration_complete?: boolean
 registration?: RegistrationProfile
  mini_user_id: number
  current_customer_id: number
  current_customer_name: string
  current_customer_contact?: string
  current_customer_phone?: string
  current_customer_address?: string
  business_contact_name?: string
  business_contact_phone?: string
  theme_key?: MiniappThemeKey | string
  miniapp_entry_mode?: MiniappEntryMode | string
  account_type?: 'employee' | 'customer' | string
  employee_id?: number
  employee_name?: string
  roles?: string[]
  permissions?: string[]
  bindings: CustomerBinding[]
  capabilities: Capability[]
}

export type CustomerRecipientAddress = {
  id: number
  customer_id: number
  recipient_name: string
  phone: string
  company?: string
  province?: string
  city?: string
  district?: string
  detail_address: string
  is_default: boolean
  revision: number
  updated_at?: string
}

export type CustomerRecipientAddressPayload = Omit<CustomerRecipientAddress, 'id' | 'customer_id' | 'revision' | 'updated_at'> & {
  expected_revision?: number
}

export type MiniappEntryMode = 'services' | 'mall'

export type ServiceMetric = {
  label: string
  value: string
}

export type BeanListSummary = {
  id: number
  list_type: string
  version_no: string
  status: string
  published_at: string
  changelog: string
  pdf_url?: string
  cache_key: string
  title?: string
  subtitle?: string
  list_type_label?: string
  brand_name?: string
  brand_intro?: string
  layout_style?: 'card' | 'table' | string
  cards_per_row?: number
  show_version?: boolean
  show_changelog?: boolean
  show_category_numbers?: boolean
  requires_acknowledgement?: boolean
  diff?: BeanListDiffSummary
  background_color?: string
  font_color?: string
  background_image?: string
  logo_image?: string
  groups?: BeanListGroupSummary[]
}

export type BeanListDiffSummary = {
  previous_version_no?: string
  added?: BeanListDiffItem[]
  removed?: BeanListDiffItem[]
  changed?: BeanListDiffChange[]
}

export type BeanListDiffItem = {
  code?: string
  name: string
}

export type BeanListDiffChange = {
  code?: string
  name: string
  fields?: string[]
}

export type BeanListGroupSummary = {
  category: string
  show_category?: boolean
  items: BeanListProductSummary[]
}

export type BeanListProductAttribute = {
 key: string
 label: string
 value: string
 template_id?: number
 template_position?: number
 position?: number
}

export type BeanListProductSummary = {
  product_id?: number
  sample_key?: string
  product_attributes?: BeanListProductAttribute[]
  attribute_lines?: string[]
  code?: string
  name: string
  badge?: string
  badge_label?: string
  recommended_use?: string
  flavor?: string
  description?: string
  bean_list_quality?: BeanListQualitySummary
  highlight_terms?: string[]
  prices?: BeanListPriceSummary[]
}

export type BeanListQualitySummary = {
  factory_flavor_description?: string
  moisture?: string
  density?: string
  inspection_created_at?: string
  inspection_reference_no?: string
}

export type BeanListPriceSummary = {
  label: string
  value: string
  red?: boolean
}

export type ResaleGradientTemplateTier = {
  id: number
  label: string
  min_weight_g: number
  max_weight_g?: number | null
  position?: number
}

export type ResaleGradientTemplate = {
  id: number
  name: string
  display_unit: string
  tiers?: ResaleGradientTemplateTier[]
}

export type ResaleBeanListPage = {
  factory_supply_bean_lists: BeanListSummary[]
  customer_resale_bean_lists: BeanListSummary[]
  gradient_templates: ResaleGradientTemplate[]
  factory_price_table_groups?: CustomerPriceTableGroup[]
  customer_price_table_groups?: CustomerPriceTableGroup[]
  current_customer_id?: number
  current_customer_name?: string
}

export type CustomerProductClassificationTemplate = {
  id: number
  customer_id: number
  derived_from_template_id?: number
  name: string
  read_only?: boolean
}

export type CustomerProductCategory = {
  id: number
  template_id: number
  parent_id: number
  name: string
  level: number
  sort_order: number
  product_count?: number
}

export type CustomerProductSummary = {
  id: number
  product_id: number
  code?: string
  name: string
  product_kind?: string
  list_type: string
  list_type_label: string
  category_id?: number
  category_name?: string
  sort_order?: number
}

export type CustomerPriceTableGroup = {
  list_type: string
  list_type_label: string
  product_count: number
  price_table_count: number
  latest_version?: BeanListSummary
  versions?: BeanListSummary[]
}

export type CustomerProductsPage = {
  current_customer_id?: number
  current_customer_name?: string
  classification_template?: CustomerProductClassificationTemplate
  categories: CustomerProductCategory[]
  products: CustomerProductSummary[]
  factory_price_table_groups: CustomerPriceTableGroup[]
  customer_price_table_groups: CustomerPriceTableGroup[]
}

export type CustomerProductCategoryPayload = {
  name?: string
  parent_id?: number
  sort_order?: number
}

export type CustomerProductCategoryMovePayload = {
  direction?: 'up' | 'down' | string
  parent_id?: number
  sort_order?: number
}

export type CustomerProductCategoryAssignPayload = {
  category_id: number
  sort_order?: number
}

export type ResaleBeanListEditor = {
  copy_source_type?: 'factory_supply' | 'customer_resale' | string
  source: BeanListSummary
  price_source?: BeanListSummary
  next_version_no: string
  gradient_templates?: ResaleGradientTemplate[]
}

export type ResaleBeanListPriceRule = {
  add_amount: number
  multiplier: number
}

export type ResaleBeanListItemOverride = {
  code: string
  label?: string
  price?: number
  badge_label?: string
  clear_badge?: boolean
  recommended_use?: string
  description?: string
  highlight_terms?: string[]
  clear_highlight_terms?: boolean
}

export type ResaleBeanListCategoryDraft = {
  id?: string
  source_category?: string
  name: string
  item_codes?: string[]
  collapsed?: boolean
  deleted?: boolean
  sort_order?: number
}

export type ResaleBeanListCommand = {
  source_publication_id: number
  version_no: string
  gradient_template_id: number
  selected_item_codes: string[]
  category_drafts?: ResaleBeanListCategoryDraft[]
  config: Record<string, unknown>
  price_rule: ResaleBeanListPriceRule
  item_overrides?: ResaleBeanListItemOverride[]
  changelog?: string
}

export type ProductSummary = {
  bean_list_publication_id?: number
  price_table_name?: string
  id: number
  bom_spec_id?: number
  bom_variant_id?: number
  name: string
  spec_name?: string
  inventory_unit?: string
  migration_state?: string
  is_default?: boolean
  sort_order?: number
  roast_level: string
  default_price: string
  retail_price_100g: string
  retail_price_200g: string
  retail_price_227g: string
  retail_price_250g: string
  product_kind?: ProductKind
  sales_units?: SalesUnit[]
  drip_bag_grams?: number
  drip_box_bag_count?: number
}

export type CustomerOrderSummary = {
  logistics_event?: { tracking_no?: string; event_time?: string; status?: string; description?: string; location?: string }
  order_kind?: 'purchase' | 'dropship'
  confirmation_status?: string
  is_void?: boolean
  fee_summary?: import('../utils/customerOrderFees').CustomerFeeSummary

  fulfillment_progress?: FulfillmentProgress

 freight?:FreightSnapshot
  delivery_status?: 'pending_receipt' | 'partially_received' | 'received' | string
  delivery_mode?: 'ship' | 'customer_stock'
  delivery_warehouse_code?: string
  fulfillment_mode?: FulfillmentMode
  prepayment_amount?: string
  paid_amount?: string
  unpaid_amount?: string
  id: number
  order_no: string
  order_date: string
  receiver_name: string
  receiver_phone: string
  receiver_address: string
  process_status: string
  pay_status: string
  payment_method: string
  ship_status: string
  ship_tracking_no: string
  grand_total: string
  shipping_amount: string
  other_fee?: string
  other_fee_note?: string
  sales_order_url?: string
  delivery_note_url?: string
  items?: CustomerOrderItemSummary[]
}

export type PurchaseProcessingStatus = { estimate:number;expected:number;input_grams:number;whole:number;qualified:number;billed:number;paid:number }
export type CustomerOrderItemSummary = OrderWeightSnapshot & {
  purchase_processing_status?: PurchaseProcessingStatus
  id: number
  item_name: string
  product_kind?: string
  spec: string
  qty: string
  unit: string
  unit_price: string
  line_total: string
  bean_list_publication_id: number
  bean_list_version_no: string
}

export type DirectShipBatch = {
  id: number
  batch_no: string
  source_name: string
  status: string
  total_rows: number
  valid_rows: number
  invalid_rows: number
  note: string
  expected_completion_date?: string
  created_at: string
}

export type InventoryItem = {
  id: number
  item_type: string
  item_id: number
  item_name: string
  spec_g: number
  warehouse: string
  qty_g: number
  qty_units: number
  status: string
  note: string
  updated_at: string
}

export type ProcessingQuote = {
 dynamic_processing?:boolean
 template_name:string; version_no:number; total_amount:number; pending?:string[];
 lines:Array<{fee_type?:string; fee_name:string; base_quantity:number; billing_unit:string; unit_price:number; tier_min_quantity?:number; amount:number}>
}
export type ProcessingPlan = {
  output_operation?: string
  snapshot_qty?: number
  revision: string
  unit: string
  target_qty: number
  ready_qty: number
  pending_qty: number
  closed_qty?: number
  batches?: Array<{ id?: number; qty: number; actual_qty?: number; request_no: string; status: string }>
  nodes?: Array<{
    depth: number; name: string; unit: string; required: number; available: number
    used: number; produce: number; shortage: number; operation: string
    owner_type?: 'customer' | 'factory'
  }>
}
export type ProcessingRequest = {
  processing_plan?: ProcessingPlan
  can_replace_roast?: boolean
  replaces_request_id?: number
  replaced_by_request_id?: number
  roast_batch?: import('../utils/roastOrder').RoastBatch
  work_order_type_name?: string
  work_order_type_id?: number
  pricing_quote?:ProcessingQuote
  id: number
  request_no: string
  input_material_id: number
  input_material_name: string
  input_qty_g: number
  target_product_id: number
  target_product_name: string
  target_spec_g: number
  target_qty: number
  status: string
  note: string
  expected_completion_date?: string
  created_at: string
  accepted_at: string
  started_at?: string
  completed_at?: string
  requested_qty?: number
  actual_inbound_qty?: number
  output_reserved_qty?: number
  output_converted_qty?: number
  output_released_qty?: number
  output_shortfall_qty?: number
  remaining_reservable_qty?: number
  linked_work_order_id: number
  items?: Array<ProcessingTargetItem & {
    id?: number
    line_no: number
    product_name: string
    status: string
    work_order_id?: number
    work_order_no?: string
    production_plan_id?: number
    actual_inbound_qty?: number
    accepted_at?: string
    started_at?: string
    completed_at?: string
    current_operation?: string
    target_warehouse?: string
    target_warehouse_name?: string
    bom_version_no?: string
    material_reserved_g?: number
    material_reserved_units?: number
    material_reserved_by_unit?: Record<string,number>
    materials?: ProcessingMaterialPreview[]
    output_reserved_qty?: number
    output_converted_qty?: number
    output_released_qty?: number
    output_shortfall_qty?: number
    supply_reserved_qty?: number
    supply_links?: Array<{ replenishment_plans?: Array<{ plan_no:string; status:string }>; id: number; source_request_no: string; source_warehouse: string; source_warehouse_name?: string; consumer_request_no: string; component_name: string; unit: string; required:number; converted:number; shortfall:number; status:string }>
    related_orders?: Array<{
      order_id: number
      order_no: string
      status: string
      reserved_qty: number
      converted_qty: number
      released_qty: number
      shortfall_qty: number
    }>
  }>
}

export type FulfillmentOrder = {
  order_id: number
  order_no: string
  portal_service_code: string
  source_warehouse: string
}

export type MallPageResponse = {
  theme_key?: MiniappThemeKey | string
  miniapp_entry_mode?: MiniappEntryMode | string
  current_customer_id: number
  current_customer_name: string
  products: MallProduct[]
}

export type FeeItem = {
  id: number
  source_type: string
  source_id: number
  fee_type: string
  amount: string
  currency: string
  occurred_at: string
  settlement_batch_id: number
  status: string
  note: string
}

export type SettlementBatch = {
  id: number
  settlement_no: string
  period_from: string
  period_to: string
  status: string
  total_amount: string
  confirmed_at: string
  paid_at: string
  created_at: string
}

export type ServicePageResponse = {
 progress_counts?: { accepted: number; in_production: number; shipped: number }
 page?: number
 page_size?: number
 has_more?: boolean
  price_table_options?: PriceTableOption[]
  selected_price_table_ids?: number[]
  key: ServiceKey
  title: string
  capability: string
  theme_key?: MiniappThemeKey | string
  miniapp_entry_mode?: MiniappEntryMode | string
  current_customer_id: number
  current_customer_name: string
  summary: ServiceMetric[]
  bean_lists?: BeanListSummary[]
  products?: ProductSummary[]
  orders?: CustomerOrderSummary[]
  direct_ship_batches?: DirectShipBatch[]
  inventory?: InventoryItem[]
  processing_requests?: ProcessingRequest[]
  fee_items?: FeeItem[]
  settlement_batches?: SettlementBatch[]
}

export type CreateDirectShipBatchPayload = {
  source_name: string
  total_rows: number
  note?: string
}

export type ProcessingExecutionStep = {work_order_id:number; work_order_no:string; sequence:number; operation:string; status:string; actual_input_qty:number|null; input_unit?:string; actual_output_qty:number|null; output_unit?:string}
export type ProcessingOperation = { step_id: number; operation_id: number; operation_name: string; output_name: string }
export type PurchaseProcessingSelection = { cancel?:boolean; processed_units:number; target_variant_id:number; quote_token?:string }
export type PurchaseProcessingOptions = { default_grams:number; label:string; options:Array<{target_variant_id:number;grams:number}> }
export type PurchaseProcessingQuote = { token:string; whole_units:number; input_grams:number; bags:number; fee:number }

export type ProcessingTargetItem = OrderWeightSnapshot & {
 purchase_processing?:PurchaseProcessingSelection
 processing_quote?:PurchaseProcessingQuote
  stock_source?: import('../utils/processingStockRoute').ProcessingStockSource
  stock_action?: import('../utils/processingStockRoute').ProcessingStockAction
  operation_step_ids?: number[]
  operations?: ProcessingOperation[]
  production_steps?: ProcessingExecutionStep[]
  can_increase?: boolean
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g: number
  qty: number
  product_name?: string
  sku_code?: string
  spec_label?: string
  spec_name?: string
  bom_spec_name?: string
  inventory_unit?: string
  sales_unit?: string
  unit_price?: number
  line_amount?: number
  is_processing_product?: boolean
  stock_reserved_qty?: number
  production_reserved_qty?: number
  production_converted_qty?: number
  production_shortfall_qty?: number
}

export type CreateProcessingRequestPayload = {
  idempotency_key?: string
  items: ProcessingTargetItem[]
  note?: string
  expected_completion_date?: string
}

export type ProcessingReservationLink = { id: number; request_no: string }

export type ProcessingMaterialPreview = {
  reserved_by?: ProcessingReservationLink[]
  is_semi_finished?: boolean
  upstream?: {
    material_id: number
    material_name: string
    required_g: number
    available_g: number
    reserved_g?: number
    reserved_by?: ProcessingReservationLink[]
    shortage_g: number
    output_g: number
  }
  owner_type?: 'customer' | 'factory'
  ratio_pct?: number
  virtual_available_g?: number
  virtual_available_units?: number
  material_id: number
  material_name: string
  unit: string
  component_type: string
  required_g: number
  required_units: number
  factory_inventory_g: number
  factory_inventory_units: number
  factory_wip_g: number
  factory_wip_units: number
  customer_inventory_g: number
  customer_inventory_units: number
  customer_wip_g: number
  customer_wip_units: number
  reserved_g: number
  reserved_units: number
  available_g: number
  available_units: number
  shortage_g: number
  shortage_units: number
}

export type ProcessingTargetPreview = ProcessingTargetItem & {
  line_no: number
  product_name: string
  parent_product_id: number
  need_g: number
  target_warehouse: string
  bom_version_id: number
  bom_version_no: string
  bom_source_product_id: number
  bom_inherited: boolean
  max_producible_qty: number
  material_snapshot?: Record<string, unknown>
  materials: ProcessingMaterialPreview[]
}

export type ProcessingRequestPreview = {
  processing_plan?: ProcessingPlan
  roast_batch?: import('../utils/roastOrder').RoastBatch
  stock_input?: {required_g: number; available_g: number}
  pricing_quote?:ProcessingQuote
  configuration_valid: boolean
  materials_ready: boolean
  can_submit: boolean
  complete?: boolean
  items: ProcessingTargetPreview[]
  materials: ProcessingMaterialPreview[]
}

export type DirectShipRequestPayload = {
  source_entitlement_id?: number
  physical_stock_only?: boolean
	delivery_mode?: 'ship' | 'customer_stock'
	delivery_warehouse_code?: string
	fulfillment_mode?: FulfillmentMode
	freight_protocol?: string
  fee_quote_token?: string
	idempotency_key: string
	price_quote_token?: string
	order_date?: string
  recipient_name: string
  recipient_phone: string
  province?: string
  city?: string
  district?: string
  detail_address: string
  recipient_company?: string
  items: ProcessingTargetItem[]
  note?: string
}

export type DirectShipCatalog = {
  targets?: Array<{product_id:number; bom_spec_id?:number; bom_variant_id?:number; spec_g?:number; operations?:ProcessingOperation[]}>
  current_customer_id: number
  categories?: Array<{ key: string; label: string }>
  product_families: EmployeeOrderProductFamily[]
  price_tables?: DirectShipPriceTable[]
  fulfillment_settings?: CustomerFulfillmentSettings
  fulfillment_mode?: FulfillmentMode
}

export type FulfillmentMode = 'stock' | 'on_demand'
export type CustomerFulfillmentSettings = {
  customer_id: number
  revision: number
  modes: Array<{ mode: FulfillmentMode; enabled: boolean; warehouse_code?: string; fixed_fee_cents: number; fee_configured: boolean; shipping_template_id: number }>
}
export type FreightSnapshot = {edit_token?:string;charge_mode?:string;manual_amount_cents?:number|null;parcel_weight_g?:number;weight_source?:string;template_id?:number;edit_locked?:boolean;item_weights?:{product_id:number;bom_spec_id:number;bom_variant_id:number;qty:number;logistics_unit_weight_g:number|null;missing_reason?:string}[];destination?:import("../utils/orderFreight").FreightDestination;carrier_id?:number;logistics_product_id?:number;service_fee_cents?:number;service_due_cents?:number;billing_status?:string;actual_cost_cents?:number|null;billed_cents?:number;protocol:string;status:string;estimate_known:boolean;estimated_total_cents:number;surcharge_cents:number;waiver_cents:number;current_receivable_cents:number;token:string;cost_pending_reason?:string;estimate:{base_cents:number;chargeable_weight_g:number};policy:{free_shipping:boolean;template_id?:number}}
export type FulfillmentFeeQuote = {
 freight?:FreightSnapshot
  fulfillment_mode: FulfillmentMode
  settings_revision: number
  shipping_template_id: number
  shipping_template_revision: number
  package_qty: number
  net_weight_g: number
  chargeable_weight_g: number
  service_fee_cents: number
  shipping_fee_cents: number
  fee_quote_token: string
}

export type DirectShipPriceTable = {
  id: number
  table_key: string
  table_name: string
  version_no: string
  list_type: string
}

export type OrderPriceTablePreviewRow = {
	publication_id: number
	table_name: string
	version_no: string
	product_id: number
	product_name: string
	bom_spec_id?: number
	bom_variant_id?: number
	spec_name: string
	sales_unit: string
	min_qty: number
	max_qty?: number
	unit_price: number
	sort_order?: number
	is_default?: boolean
}

export type OrderPriceTablePreview = {
	current_customer_id: number
	usage_code: 'direct_ship' | 'product_order'
	price_tables: DirectShipPriceTable[]
	rows: OrderPriceTablePreviewRow[]
}

export type DirectShipPackage = {
  shipped_items?: Array<{ name: string; spec: string; unit: string; qty: number }>
 fulfillment_progress?: FulfillmentProgress
  id: number
  order_id: number
  order_no: string
  warehouse: string
  status: string
  process_status?: string
  ship_status?: string
  carrier_name?: string
  tracking_no?: string
  shipped_at?: string
  delivered_at?: string
  items?: ProcessingTargetItem[]
  events?: Array<{
    time?: string
    status?: string
    description?: string
    location?: string
  }>
}

export function fetchOrderShippingPackages(token: string, orderID: number) {
  return miniRequest<{ packages: DirectShipPackage[] }>(`/api/mini/orders/${orderID}/packages`, { token })
}

export type DirectShipRequest = {
 freight?:FreightSnapshot
  fulfillment_mode?: FulfillmentMode
  id: number
  request_no: string
  status: string
  recipient_name: string
  recipient_phone: string
  province?: string
  city?: string
  district?: string
  detail_address: string
  recipient_company?: string
  items: ProcessingTargetItem[]
  packages?: DirectShipPackage[]
  order_id?: number
  order_no?: string
  total_amount?: number
  price_tables?: DirectShipPriceTable[]
  created_at: string
  note?: string
}

export type DirectShipRequestListFilters = {
  q?: string
  shipped_from?: string
  shipped_to?: string
  page?: number
  limit?: number
}

export type DirectShipRequestListResponse = {
  rows: DirectShipRequest[]
  total: number
  total_pages: number
  page: number
  limit: number
  has_next?: boolean
}

export type DirectShipPreview = {
  physical_available_qty?: number
  fulfillment_mode?: FulfillmentMode
  fees?: FulfillmentFeeQuote
  freight_protocol?: string
  fee_quote_token?: string
  needs_topup?: boolean
  purchase_gap_qty?: number
  can_submit: boolean
  stock_ready: boolean
  total_amount: number
  price_quote_token: string
  price_tables?: DirectShipPriceTable[]
  items?: ProcessingTargetItem[]
  warehouses: Array<{ warehouse: string; items: ProcessingTargetItem[] }>
  shortages?: Array<ProcessingTargetItem & {
    available_qty: number
    stock_available_qty: number
    production_available_qty: number
    blocking: boolean
    blocking_reason?: string
  }>
  production_allocations?: Array<{
    processing_request_id: number
    processing_request_item_id: number
    product_id: number
    bom_spec_id?: number
    bom_variant_id?: number
    spec_g: number
    qty: number
  }>
}

export type CustomerInventorySummary = {
  physical_available_qty?: number
  pending_inbound_qty?: number
  pending_reserved_qty?: number
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  bom_spec_key?: string
  bom_spec_name?: string
  inventory_unit?: string
  is_default_spec?: boolean
  product_name: string
  parent_product_id?: number
  sku_code?: string
  spec_g: number
  available_qty: number
  reserved_qty: number
  total_qty: number
  warehouses: string[]
}

export type CustomerInventoryListFilters = {
  q?: string
  page?: number
  limit?: number
}

export type CustomerInventoryListResponse = {
  rows: CustomerInventorySummary[]
  total: number
  total_pages: number
  page: number
  limit: number
  has_next?: boolean
}

export type CustomerInventoryBatch = {
  batch_id: number
  batch_no: string
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  bom_spec_key?: string
  bom_spec_name?: string
  inventory_unit?: string
  product_name: string
  sku_code?: string
  spec_g: number
  warehouse: string
  production_date?: string
  inbound_at?: string
  available_qty: number
  reserved_qty: number
  quality_status: string
  historical_without_production_date?: boolean
  source_processing_request_id?: number
  source_processing_request_no?: string
  source_work_order_id?: number
  source_work_order_no?: string
  source_stock_entry_id?: number
  source_stock_entry_no?: string
  related_orders?: Array<{ order_id: number; order_no: string; reserved_qty: number; status: string }>
}

export type CustomerAssetWarehouseBalance = {
  total_qty?: number
  warehouse_code: string
  warehouse_name: string
  available_qty: number
  occupied_qty: number
  in_production_qty: number
}

export type CustomerAssetInventoryScopeWarehouse = {
  warehouse_code: string
  warehouse_name: string
  kind: string
}

export type CustomerPendingInbound = {
  entitlement_id: number
  order_id: number
  order_no: string
  product_id: number
  item_name: string
  bom_spec_id: number
  bom_variant_id: number
  spec_g: number
  spec: string
  unit: string
  warehouse_code: string
  warehouse_name: string
  pending_inbound_qty: number
  pending_reserved_qty: number
  available_to_reserve_qty: number
  orderable_qty: number
  can_reserve_dispatch: boolean
}

export type CustomerAssetInventoryResponse = {
  pending_inbound?: CustomerPendingInbound[]
  rows: CustomerAssetInventory[]
  inventory_types?: Array<CustomerAssetInventory['inventory_type']>
  warehouses?: CustomerAssetInventoryScopeWarehouse[]
}

export type CustomerAssetInventoryBatch = {
  batch_id: number
  batch_no: string
  warehouse_code: string
  warehouse_name: string
  total_qty: number
  available_qty: number
  occupied_qty: number
  in_production_qty: number
  quality_status: string
  inbound_at?: string
}

export type CustomerStockAction = 'dispatch' | 'pack' | 'drip' | 'roast' | 'repeat'

export type CustomerAssetInventory = {
  display_category?: 'bagged_coffee' | 'drip_bag' | CustomerAssetInventory['inventory_type']
  stock_actions?: CustomerStockAction[]
  dispatch_available_qty?: number
  processing_routes?: ProcessingStockRoute[]
  physical_available_qty?: number
  pending_inbound_qty?: number
  pending_reserved_qty?: number
  inventory_type: 'finished_product' | 'green_bean' | 'raw_material' | 'packaging' | 'semi_finished'
  item_id: number
  product_id?: number
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g?: number
  item_code?: string
  item_name: string
  spec?: string
  unit: string
  total_qty: number
  available_qty: number
  occupied_qty: number
  in_production_qty: number
  quality_status: string
  legacy?: boolean
  can_create_processing_request?: boolean
  warehouses: CustomerAssetWarehouseBalance[]
  batches: CustomerAssetInventoryBatch[]
}

export type CustomerAssetInventoryLedgerEntry = {
  balance_after?: number
  id: number
  occurred_at: string
  movement_type: string
  source_type: string
  source_id?: number
  source_no?: string
  batch_no?: string
  warehouse_code?: string
  warehouse_name?: string
  quantity_delta: number
  unit: string
  note?: string
}

export type CustomerBillSummary = {
  id: number
  settlement_no: string
  status: string
  total_amount: string
  currency: string
  confirmed_at?: string
  paid_at?: string
  work_order_count: number
  summary?: string
}

export type CustomerBillDetail = CustomerBillSummary & {
  work_orders: Array<{ work_order_id: number; work_order_no: string; product_name: string; completed_at?: string }>
  lines: Array<{
    work_order_id: number
    fee_type: string
    fee_name: string
    basis: string
    operation_name?: string
    tier_min_quantity?: string
    billing_unit?: string
    base_quantity: string | number
    unit_price: string
    amount: string
  }>
}

export type CustomerAccountSummary = {
  count: number
  goods_cents: number
  shipping_cents: number
  other_fee_cents?: number
  discount_cents: number
  total_cents: number
  paid_cents: number
  due_cents: number
  processing_cents: number
  direct_ship_service_cents: number
  fee_shipping_cents: number
  adjustment_cents: number
  refund_cents: number
  additional_fee_cents: number
  payable_cents: number
}

export type CustomerAccountOrder = {
  other_fee_note?: string
 freight?:FreightSnapshot
  id: number
  order_no: string
  order_date: string
  receiver_name: string
  receiver_phone: string
  receiver_address: string
  ship_status: string
  ship_tracking_no: string
  pay_status: string
  payment_status: 'unpaid' | 'partial' | 'paid' | string
  portal_service_code: string
  process_status: string
  goods_cents: number
  shipping_cents: number
  other_fee_cents?: number
  discount_cents: number
  total_cents: number
  paid_cents: number
  due_cents: number
  items?: Array<{
    item_name: string
    spec: string
    qty: string
    unit: string
    unit_price: string
    line_total: string
  }>
  in_period?: boolean
}

export type CustomerAccountFee = {
  id: number
  order_id: number
  order_no: string
  fee_type: string
  fee_name: string
  amount_cents: number
  currency: string
  occurred_at: string
  settlement_id: number
  settlement_no: string
  settlement_status: string
  payment_status: string
  source_type: string
  source_id: number
  included_in_order: boolean
  shipment_id?: number
  tracking_no?: string
}

export type CustomerStatementDispute = {
  id: number
  settlement_id: number
  fee_item_id?: number
  statement_revision: string
  reason: string
  status: string
  created_at: string
  reply?: string
  replied_by?: string
  replied_at?: string
}

export type CustomerAccountSettlement = {
  id: number
  settlement_no: string
  period_from: string
  period_to: string
  status: string
  total_cents: number
  confirmed_at?: string
  paid_at?: string
  fees?: CustomerAccountFee[]
  statement_revision: string
  reconciliation_status: 'pending' | 'confirmed' | 'changed' | 'disputed' | string
  reconciled_at?: string
  disputes?: CustomerStatementDispute[]
}

export type CustomerAccountData = {
  customer_name: string
  date_from: string
  date_to: string
  as_of: string
  rows: CustomerAccountOrder[]
  summary: CustomerAccountSummary
  fees: CustomerAccountFee[]
  settlements: CustomerAccountSettlement[]
  total: number
  page: number
  limit: number
  total_pages: number
  view?: 'order_fees' | string
  charge_type?: string
  unpaid_only?: boolean
  fee_summary?: {
    goods_cents: number
    processing_cents: number
    direct_ship_service_cents: number
    shipping_cents: number
    other_cents: number
    payable_cents: number
    paid_cents: number
    due_cents: number
    refund_cents: number
  }
  order_fee_groups?: CustomerOrderFeeGroup[]
}

export type CustomerAccountShipment = {
  order_id: number
  order_no: string
  tracking_no: string
  shipped_at: string
  pickup_at: string
  settlement_weight_kg: string
  shipping_cents: number
  source: string
}

export type CustomerAccountFeeLine = CustomerAccountFee & { category: string; receivable_cents?: number; received_cents?: number }

export type CustomerOrderFeeGroup = {
  order: CustomerAccountOrder
  unlinked?: boolean
  payable_cents: number
  paid_cents: number
  due_cents: number
  refund_cents: number
  fee_lines: CustomerAccountFeeLine[]
  shipments: CustomerAccountShipment[]
}

export type CustomerAccountFilters = {
  view?: 'order_fees' | string
  charge_type?: string
  period?: 'week' | 'month'
  anchor?: string
  date_from?: string
  date_to?: string
  unpaid_only?: boolean
  pay_status?: string
  ship_status?: string
  q?: string
  page?: number
  limit?: number
}

export type CreateFulfillmentOrderPayload = {
  bean_list_publication_id?: number
  service_code: 'direct_ship' | 'processing_ship' | 'product_order' | string
  recipient_name: string
  recipient_phone: string
  recipient_address: string
  recipient_company?: string
  product_id: number
  bom_spec_id?: number
  bom_variant_id?: number
  inventory_unit?: string
  product_name?: string
  spec_g: number
  qty: number
  sales_unit?: SalesUnit
  unit_bag_count?: number
  unit_bean_g?: number
  note?: string
}

export type ServicePageFilters = {
 order_kind?: string
 progress?: string
 order_id?: number
 page?: number
 page_size?: number
  selected_price_table_ids?: number[]
  q?: string
  date_from?: string
  date_to?: string
  process_status?: string
  pay_status?: string
  ship_status?: string
}

export type MiniLoginMode = 'wechat' | 'phone_verify' | 'phone_identify'

export type MiniLoginFields = {
  code: string
  phone?: string
  phoneCode?: string
  nickname?: string
}

export function buildMiniLoginPayload(mode: MiniLoginMode, fields: MiniLoginFields): Record<string, string> {
  const payload: Record<string, string> = {
    mode,
    code: String(fields.code || '').trim(),
  }
  if (String(fields.phone || '').trim()) payload.phone = String(fields.phone || '').trim()
  if (String(fields.phoneCode || '').trim()) payload.phone_code = String(fields.phoneCode || '').trim()
  if (String(fields.nickname || '').trim()) payload.nickname = String(fields.nickname || '').trim()
  return payload
}

export function loginWithCode(code: string, phone?: string, nickname?: string): Promise<LoginResponse> {
  return miniRequest<LoginResponse>('/api/mini/login', {
    method: 'POST',
    data: buildMiniLoginPayload('wechat', { code, phone, nickname }),
  })
}

export function loginWithPhoneVerify(code: string, phoneCode: string, nickname?: string): Promise<LoginResponse> {
  return miniRequest<LoginResponse>('/api/mini/login', {
    method: 'POST',
    data: buildMiniLoginPayload('phone_verify', { code, phoneCode, nickname }),
  })
}

export function loginWithPhoneIdentify(code: string, phoneCode: string): Promise<LoginResponse> {
  return miniRequest<LoginResponse>('/api/mini/login', {
    method: 'POST',
    data: buildMiniLoginPayload('phone_identify', { code, phoneCode }),
  })
}

export function fetchMiniLoginOptions(): Promise<{ show_password_login: boolean }> {
  return miniRequest('/api/mini/login-options')
}

export function buildPasswordLoginPath(): string {
  return '/api/mini/login/password'
}

export function loginWithPassword(login: string, password: string): Promise<LoginResponse> {
  return miniRequest<LoginResponse>(buildPasswordLoginPath(), {
    method: 'POST',
    data: { login, password },
  })
}

export function fetchMe(token: string): Promise<MeResponse> {
  return miniRequest<MeResponse>('/api/mini/me', { token })
}

export function logoutEmployee(token: string): Promise<unknown> {
  return miniRequest('/api/mini/employee/logout', { method: 'POST', token })
}

export type EmployeeOrderForm = {
  delivery_warehouses?: Array<{ code: string; name: string }>
  catalog_updated?: boolean
  price_table_options?: PriceTableOption[]
  selected_price_table_ids?: number[]
  today: string
  customers: EmployeeOrderCustomer[]
  sources: Array<{ id: number; name: string }>
  order_types: Array<{ id: number; name: string }>
  pay_statuses: Array<{ id: number; name: string }>
  ship_statuses: Array<{ id: number; name: string }>
  product_families: EmployeeOrderProductFamily[]
  product_bom_spec_options?: EmployeeOrderBOMSpecOption[]
  products?: EmployeeOrderLegacyProduct[]
}

export type EmployeeOrderCustomer = {
  id: number
  name: string
  py?: string
  pyi?: string
  customer_type?: string
  default_source_id?: number
  default_order_type_id?: number
  contact?: string
  phone?: string
  address?: string
  company_name?: string
  company_address?: string
  company_phone?: string
  receiver_name?: string
  receiver_phone?: string
  receiver_address?: string
  receiver_company?: string
  responsible_employee_id?: number
  responsible_employee_name?: string
  can_maintain?: boolean
}

export type EmployeeCustomer = EmployeeOrderCustomer & {
  active?: boolean
  portal_enabled?: boolean
  capability_template_key?: string
  updated?: string
}

export type EmployeeCustomerOption = {
  id: number
  name: string
}

export type EmployeeCustomerTypeOption = {
  value: string
  label: string
}

export type EmployeeCustomersResponse = {
  rows: EmployeeCustomer[]
  sources: EmployeeCustomerOption[]
  order_types: EmployeeCustomerOption[]
  employees: EmployeeCustomerOption[]
  customer_type_options: EmployeeCustomerTypeOption[]
  is_admin: boolean
  total?: number
  has_next?: boolean
}

export type EmployeeCustomerListQuery = {
  q?: string
  page?: number
  limit?: number
}

export type EmployeeCustomerPayload = {
  name: string
  customer_type: string
  company_name?: string
  company_address?: string
  company_phone?: string
  contact?: string
  phone?: string
  address?: string
  default_source_id: number
  default_order_type_id: number
  responsible_employee_id?: number
  active?: boolean
  portal_enabled?: boolean
}

export type EmployeeCustomerRecipientParseResponse = {
  recipient_name: string
  phone: string
  address: string
  province?: string
  city?: string
  district?: string
  detail_address?: string
}

export type EmployeeOrderDraftItem = {
 processing_cancelled?:boolean
 purchase_processing?:PurchaseProcessingSelection
 processing_quote?:PurchaseProcessingQuote
  item_id?: number
  key: string
  product_family_key: string
  product_family_id: number
  customer_product_alias_id: number
  product_id: number
  migration_state?: string
  bom_spec_id?: number
  bom_variant_id?: number
  product_name: string
  product_kind: string
  spec_label: string
  spec_g: number
  sales_unit: string
  unit_bag_count: number
  unit_bean_g: number
  qty: number
  unit_price: number
  bean_list_publication_id?: number
  bean_list_version_no?: string
  price_override?: boolean
  price_selection_mode?: 'auto' | 'tier' | 'manual' | 'converted_tier' | 'bom_tier'
  spec_conversion?: SpecConversionSelection
  bom_current_rule_revision?: string
  bom_current_rule_context?: string
  bom_catalog?: SpecConversionCatalog
  bom_generation?: number
  bom_tier_origin?: 'auto' | 'manual'
  selected_price_row_key?: string
  price_source_json?: string
  discount_type?: string
  discount_value?: number
  discount_amount?: number
  retail_order?: boolean
  validation_error?: string
}

export type EmployeeOrderDraftPayload = {
  payment_voucher_asset_id?: number
  payment_goods_amount?: string
  payment_shipping_amount?: string
  delivery_mode?: 'ship' | 'customer_stock'
  delivery_warehouse_code?: string
 freight_state?:import("../utils/orderFreight").FreightState
 expected_freight_token?:string
 freight_destination?:string[]
 freight_protocol?:string
 freight_quote_token?:string
 shipping_province?:string
 shipping_city?:string
 shipping_district?:string
 freight_override?:{manual_amount_cents?:number;surcharge_cents?:number;free_shipping?:boolean;reason?:string}

  selected_price_table_ids?: number[]
  prepayment_amount?: number
  payment_method?: string
  edit_revision?: string
  order_date: string
  customer_id: number
  source_id: number
  order_type_id: number
  pay_status_id: number
  ship_status_id: number
  receiver_name: string
  receiver_phone: string
  receiver_address: string
  receiver_company: string
  shipping_amount: number
  discount_amount: number
  other_fee?: number
  other_fee_note?: string
  notes: string
  items: EmployeeOrderDraftItem[]
}

export type EmployeeOrderDraft = {
  id: number
  payload: EmployeeOrderDraftPayload
  updated_at: string
}

export type EmployeeOrderLegacyProduct = {
  id: number
  name: string
  product_kind?: string
  sales_units?: string[]
  retail_specs?: number[]
}

export type EmployeeOrderProductTier = {
  id?: number
  price_row_key?: string
  tier_label?: string
  unit_price: number
  price?: number
  min?: number
  max?: number | null
  min_qty?: number
  max_qty?: number | null
  sales_unit?: string
  unit_bag_count?: number
  publication_id?: number
  bean_list_publication_id?: number
  publication_version_no?: string | number
  bean_list_version_no?: string | number
  list_type?: string
  price_source_json?: string
}

export type EmployeeOrderProductSpec = {
 purchase_processing?:PurchaseProcessingOptions
  purchased_qty?: number | null
  received_qty?: number | null
  physical_available_qty?: number
  pending_inbound_qty?: number
  pending_reserved_qty?: number
  stock_available_qty?: number
  available_qty?: number
  product_id: number
  migration_state?: string
  bom_spec_id?: number
  bom_variant_id?: number
  spec_code?: string
  barcode?: string
  spec_key?: string
  spec_name?: string
  inventory_unit?: string
  is_default?: boolean
  sort_order?: number
  published?: boolean
  sku_id?: number
  sku_code?: string
  sku_name?: string
  py?: string
  pyi?: string
  spec_label?: string
  net_content_qty?: number
  net_content_unit?: string
  is_default_sku?: boolean
  product_kind?: string
  sales_unit?: string
  unit_price?: number
  price_tiers?: EmployeeOrderProductTier[]
  unit_bag_count?: number
  unit_bean_g?: number
  default_publication_id?: number
  default_publication_version_no?: string | number
  tiers?: EmployeeOrderProductTier[]
}

export type EmployeeOrderBOMSpecOption = {
  parent_product_id: number
  legacy_child_product_id?: number
  bom_id: number
  bom_version_id?: number
  bom_version_no?: string
  bom_spec_id: number
  bom_variant_id?: number
  spec_code?: string
  barcode?: string
  spec_key: string
  spec_name: string
  inventory_unit: string
  published: boolean
  is_default: boolean
  sort_order: number
  migration_state: string
  write_product_id: number
  write_bom_spec_id?: number
  write_bom_variant_id?: number
  tiers?: EmployeeOrderProductTier[]
}

export type EmployeeOrderProductFamily = {
  price_table_categories?: Array<{ key: string; label: string; publication_id: number }>
  parent_product_id: number
  migration_state?: string
  bom_spec_migration_state?: string
  default_bom_spec_id?: number
  parent_product_name?: string
  name: string
  alias_name?: string
  customer_product_display_name?: string
  customer_item_code?: string
  code?: string
  py?: string
  pyi?: string
  product_code?: string
  product_type_name?: string
  customer_id?: number
  customer_product_alias_id?: number
  default_sku_id?: number
  product_kind?: string
  default_publication_id?: number
  default_publication_version_no?: string | number
  specs: EmployeeOrderProductSpec[]
}

export type EmployeeOrderFinanceReview = {
  status: 'pending' | 'confirmed' | 'closed'
  actual_cents?: number | null
  correction_id?: number
  fulfillment_started?: boolean
  adjusted?: boolean
}

export type EmployeeOrder = {
  customer_history_only?: boolean
  has_payment_voucher?: boolean
  finance_review?: EmployeeOrderFinanceReview
  confirmation_required?: boolean
 delivery_mode?: string
 delivery_status?: string

  fulfillment_progress?: FulfillmentProgress

  settlement_reason?: string
  prepayment_amount?: string
  paid_amount?: string
  unpaid_amount?: string
  id: number
  order_no: string
  order_date: string
  customer: string
  grand_total: string
  pay_status: string
  ship_status: string
  process_status: string
  responsible_name: string
}

export type EmployeeOrderDetailItem = OrderWeightSnapshot & {
  purchase_processing_status?: PurchaseProcessingStatus
  id?: number
  item_id?: number
  line_no?: number
  product_id: number
  parent_product_id?: number
  migration_state?: string
  bom_spec_id?: number
  bom_variant_id?: number
  customer_product_alias_id?: number
  product_name: string
  customer_product_display_name_snapshot?: string
  customer_item_code_snapshot?: string
  brand_name_snapshot?: string
  product_code_snapshot?: string
  product_name_snapshot?: string
  note?: string
  spec?: string
  qty: string
  unit?: string
  unit_price: string
  line_total: string
  price_override?: boolean
  price_selection_mode?: 'auto' | 'tier' | 'manual' | 'converted_tier' | 'bom_tier'
  spec_conversion?: SpecConversionSelection
  bom_current_rule_revision?: string
  bom_current_rule_context?: string
  bom_catalog?: SpecConversionCatalog
  bom_generation?: number
  bom_tier_origin?: 'auto' | 'manual'
  selected_price_row_key?: string
  bean_list_publication_id?: number
  bean_list_version_no?: string
  product_kind?: string
  sales_unit?: string
  unit_bag_count?: number
  unit_bean_g?: string
  matched_price_qty?: string
  unit_conversion_label?: string
  price_source_json?: string
  spec_g?: number | string
  discount_type?: string
  discount_value?: string | number
  discount_amount?: string | number
}

export type EmployeeOrderTrace = {
  product_id?: number
  product_name?: string
  productName?: string
  tier_label?: string
  tierLabel?: string
  price_list_publication_id?: number
  price_list_name?: string
  price_list_owner_name?: string
  price_list_owner_type?: string
  price_list_published_at?: string
  price_list_version?: string
  final_unit_price?: string | number
  price_unit?: string
  pricing_rule_version?: string
  manual_adjusted?: boolean
  source_label?: string
  bom_version_no?: string
  process_route_name?: string
  process_card_no?: string
  work_order_no?: string
  material_batch_no?: string
}

export type EmployeeOrderAsset = {
  id: number
  kind: string
  filename: string
  content_type: string
  bytes: number
  created_at: string
  created_by: string
  url?: string
}

export type EmployeeOrderDetail = EmployeeOrder & {
  delivery_warehouse_code?: string
 freight?:FreightSnapshot
  is_sample_order?: boolean
  edit_revision?: string
  document_date?: string
  customer_id?: number
  source_id?: number
  source?: string
  order_type_id?: number
  order_type?: string
  pay_status_id?: number
  payment_method?: string
  ship_status_id?: number
  process_status_id?: number
  invoice_status?: string
  receiver_name?: string
  receiver_phone?: string
  receiver_company?: string
  receiver_address?: string
  ship_method?: string
  ship_tracking_no?: string
  logistics_company_id?: number
  logistics_company?: string
  logistics_product_id?: number
  logistics_product?: string
  sender_id?: number
  sender_label?: string
  sender_name?: string
  payment_goods_amount?: string
  payment_shipping_amount?: string
  other_fee?: string
  other_fee_note?: string
  payment_voucher_asset_id?: number
  payment_voucher?: EmployeeOrderAsset
  responsible_type?: string
  responsible_id?: number
  portal_service_code?: string
  source_warehouse?: string
  bean_list_publication_id?: number
  bean_list_version_no?: string
  total_amount?: string
  shipping_amount?: string
  discount_amount?: string
  order_discount_amount?: string | number
  rounding_amount?: string
  round_to_int?: boolean
  express_fee?: string
  outsource_material_fee?: string
  outsource_roast_fee?: string
  outsource_packaging_fee?: string
  outsource_manual_fee?: string
  outsource_tax_fee?: string
  outsource_other_fee?: string
  outsource_total_fee?: string
  created_by_employee?: string
  notes?: string
  is_void?: boolean
  voided_at?: string
  void_reason?: string
  invoice_filename?: string
  invoice_file_url?: string
  items: EmployeeOrderDetailItem[]
  quote_source_trace?: EmployeeOrderTrace[]
  production_source_trace?: EmployeeOrderTrace[]
  can_edit?: boolean
  edit_block_reason?: string
}

export type EmployeeOrderDocumentKind = 'sales-order' | 'delivery-note'
export type EmployeeOrderDocumentFormat = 'pdf' | 'png'

export type EmployeeOrderDocumentAsset = {
  available?: boolean
  version_no?: number | string
  filename?: string
  content_type?: string
  generated?: boolean
  download_url?: string
  url?: string
  path?: string
}

export type EmployeeOrderDocumentGroup = {
  pdf?: EmployeeOrderDocumentAsset
  png?: EmployeeOrderDocumentAsset
}

export type EmployeeOrderDocuments = {
  sales_order?: EmployeeOrderDocumentGroup
  delivery_note?: EmployeeOrderDocumentGroup
  sales_order_pdf?: EmployeeOrderDocumentAsset
  sales_order_png?: EmployeeOrderDocumentAsset
  delivery_note_pdf?: EmployeeOrderDocumentAsset
  delivery_note_png?: EmployeeOrderDocumentAsset
}

export type EmployeeOrderDetailResponse = {
  can_cancel?: boolean
  order: EmployeeOrderDetail
  documents?: EmployeeOrderDocuments
  can_edit?: boolean
  edit_block_reason?: string
  can_update_status?: boolean
  status_update_block_reason?: string
  can_update_ship_status?: boolean
  ship_status_update_block_reason?: string
  status_options?: EmployeeOrderStatusOptions
}

export type EmployeeOrderStatusOptions = {
  pay_statuses: Array<{ id: number; name: string }>
  ship_statuses: Array<{ id: number; name: string }>
}

export type EmployeeOrderStatusPayload = {
  edit_revision: string
  payment_unchanged?: boolean
  pay_status_id: number
  ship_status_id: number
  payment_method: string
  prepayment_amount?: number
  payment_goods_amount?: number
  payment_shipping_amount?: number
  payment_voucher_asset_id?: number
}

export type EmployeeOrderDocumentGenerateResponse = EmployeeOrderDocumentAsset & {
  document?: EmployeeOrderDocumentAsset
  asset?: EmployeeOrderDocumentAsset
}

export type EmployeeShareSettings = {
  image_need_show_entrance: boolean
  share_scope: EmployeeShareScope
}

export type EmployeeShareScope = 'admin' | 'employee' | 'all'

export type EmployeeShareSettingsResponse = {
  settings: EmployeeShareSettings
  can_manage: boolean
}

export type MiniappSharePolicyResponse = {
  settings: EmployeeShareSettings
  can_share: boolean
}

const employeeOrderDocumentFiles: Record<
  EmployeeOrderDocumentKind,
  Record<EmployeeOrderDocumentFormat, string>
> = {
  'sales-order': { pdf: 'sales-order.pdf', png: 'sales-order.png' },
  'delivery-note': { pdf: 'delivery-note.pdf', png: 'delivery-note.png' },
}

export function fetchEmployeeOrderForm(token: string, customerID = 0, selectedPriceTableIDs: number[] = [], preferredPriceTableIDs: number[] = []): Promise<EmployeeOrderForm> {
  const path = buildEmployeeOrderFormPath(customerID)
  const selection = selectedPriceTableIDs.length ? `${path.includes('?') ? '&' : '?'}selected_price_table_ids=${selectedPriceTableIDs.join(',')}` : ''
  const preferred = preferredPriceTableIDs.length ? `${path.includes('?') || selection ? '&' : '?'}preferred_price_table_ids=${preferredPriceTableIDs.join(',')}` : ''
  return miniRequest<EmployeeOrderForm>(path + selection + preferred, { token })
}

export function fetchEmployeeOrders(token: string, q = ''): Promise<{ rows: EmployeeOrder[]; has_next: boolean }> {
  const suffix = q.trim() ? `?q=${encodeURIComponent(q.trim())}` : ''
  return miniRequest(`${buildEmployeeOrdersPath()}${suffix}`, { token })
}

export type EmployeeOrderFilterKey = 'pay_status' | 'ship_status' | 'process_status'
export type EmployeeOrderFilterOptions = {
  pay_statuses: string[]
  ship_statuses: string[]
  process_statuses: string[]
}
export function fetchEmployeeOrderPage(
  token: string, q: string, cursor = '', filters: Partial<Record<EmployeeOrderFilterKey, string>> = {},
): Promise<{ rows: EmployeeOrder[]; has_next: boolean; next_cursor: string; filter_options?: EmployeeOrderFilterOptions }> {
  const params = ['lightweight=1', 'limit=4']
  if (q.trim()) params.push(`q=${encodeURIComponent(q.trim())}`)
  for (const key of ['pay_status', 'ship_status', 'process_status'] as const) {
    const value = filters[key]?.trim()
    if (value) params.push(`${key}=${encodeURIComponent(value)}`)
  }
  if (cursor) params.push(`cursor=${encodeURIComponent(cursor)}`)
  return miniRequest(`${buildEmployeeOrdersPath()}?${params.join('&')}`, { token })
}

export function fetchEmployeeOrderDetail(token: string, orderID: number, includeDocuments = false): Promise<EmployeeOrderDetailResponse> {
  const path = buildEmployeeOrderDetailPath(orderID)
  return miniRequest<EmployeeOrderDetailResponse>(includeDocuments ? path : path + '?include_documents=false', { token })
}

export function fetchEmployeeShareSettings(token: string): Promise<EmployeeShareSettingsResponse> {
  return miniRequest<EmployeeShareSettingsResponse>('/api/mini/employee/share-settings', { token })
}

export function fetchMiniappSharePolicy(token = ''): Promise<MiniappSharePolicyResponse> {
  if (!token) return miniRequest<MiniappSharePolicyResponse>('/api/mini/share-settings')
  return miniRequest<MiniappSharePolicyResponse>('/api/mini/share-settings', { token })
}

export function saveEmployeeShareSettings(token: string, imageNeedShowEntrance: boolean): Promise<EmployeeShareSettingsResponse> {
  return miniRequest<EmployeeShareSettingsResponse>('/api/mini/employee/share-settings', {
    method: 'PUT',
    token,
    data: { image_need_show_entrance: imageNeedShowEntrance },
  })
}

export function saveEmployeeShareScope(token: string, shareScope: EmployeeShareScope): Promise<EmployeeShareSettingsResponse> {
  return miniRequest<EmployeeShareSettingsResponse>('/api/mini/employee/share-settings', {
    method: 'PUT',
    token,
    data: { share_scope: shareScope },
  })
}

export function generateEmployeeOrderDocument(
  token: string,
  orderID: number,
  kind: EmployeeOrderDocumentKind,
  format: EmployeeOrderDocumentFormat,
): Promise<EmployeeOrderDocumentGenerateResponse> {
  return miniRequest<EmployeeOrderDocumentGenerateResponse>(buildEmployeeOrderDocumentPath(orderID, kind, format), {
    method: 'POST',
    token,
    data: {},
  })
}

export function quoteEmployeePurchaseProcessing(token:string,data:Record<string,unknown>){
 return miniRequest<PurchaseProcessingQuote>('/api/mini/employee/purchase-processing/quote',{method:'POST',token,data})
}
export function createEmployeeOrder(token: string, data: Record<string, unknown>): Promise<{ order_id: number; order_no: string }> {
  return miniRequest(buildEmployeeOrdersPath(), { method: 'POST', token, data })
}

export function updateEmployeeOrder(
  token: string,
  orderID: number,
  data: Record<string, unknown>,
): Promise<{ order_id: number; order_no: string; correction_id?: number }> {
  return miniRequest(buildEmployeeOrderUpdatePath(orderID), { method: 'PUT', token, data })
}

export const employeeCancelReasons = [
  { value: 'customer_cancel', label: '客户取消' },
  { value: 'entry_error', label: '录单错误' },
  { value: 'duplicate', label: '重复订单' },
] as const

export type EmployeeCancelReason = typeof employeeCancelReasons[number]['value']

export function cancelEmployeeOrder(token: string, orderID: number, reason: EmployeeCancelReason): Promise<{ order_id: number }> {
  return miniRequest(`${buildEmployeeOrderDetailPath(orderID)}/cancel`, { method: 'POST', token, data: { reason } })
}

export function updateEmployeeOrderStatus(
  token: string,
  orderID: number,
  data: EmployeeOrderStatusPayload,
): Promise<{ order_id: number; order_no: string }> {
  return miniRequest(`${buildEmployeeOrderDetailPath(orderID)}/status`, { method: 'PUT', token, data })
}

export function buildEmployeeVoucherPath(orderID: number): string {
  return `${buildEmployeeOrderDetailPath(orderID)}/payment-voucher`
}

export function uploadEmployeeOrderPaymentVoucher(token: string, orderID: number, filePath: string): Promise<{ asset: EmployeeOrderAsset }> {
  const path = orderID === 0 ? '/api/mini/employee/order/payment-voucher' : buildEmployeeVoucherPath(orderID)
  return miniUpload(path, filePath, token)
}

export function fetchEmployeeCustomers(token: string, query: EmployeeCustomerListQuery = {}): Promise<EmployeeCustomersResponse> {
  return miniRequest<EmployeeCustomersResponse>(buildEmployeeCustomersPath(query), { token })
}

export function fetchEmployeeCustomer(token: string, customerID: number): Promise<{ customer: EmployeeCustomer }> {
  return miniRequest<{ customer: EmployeeCustomer }>(buildEmployeeCustomerPath(customerID), { token })
}

export function parseEmployeeCustomerRecipient(
  token: string,
  text: string,
): Promise<EmployeeCustomerRecipientParseResponse> {
  return miniRequest<EmployeeCustomerRecipientParseResponse>('/api/customer-recipient/parse', {
    method: 'POST',
    token,
    data: { text: String(text || '').trim() },
  })
}

export function createEmployeeCustomer(token: string, data: EmployeeCustomerPayload): Promise<{ customer: EmployeeCustomer }> {
  return miniRequest<{ customer: EmployeeCustomer }>(buildEmployeeCustomersPath(), { method: 'POST', token, data })
}

export function updateEmployeeCustomer(token: string, customerID: number, data: EmployeeCustomerPayload): Promise<{ customer: EmployeeCustomer }> {
  return miniRequest<{ customer: EmployeeCustomer }>(buildEmployeeCustomerPath(customerID), { method: 'PUT', token, data })
}

export function fetchEmployeeOrderDraft(token: string): Promise<{ draft: EmployeeOrderDraft | null }> {
  return miniRequest<{ draft: EmployeeOrderDraft | null }>(buildEmployeeOrderDraftPath(), { token })
}

export function saveEmployeeOrderDraft(token: string, payload: EmployeeOrderDraftPayload): Promise<{ draft: EmployeeOrderDraft }> {
  return miniRequest<{ draft: EmployeeOrderDraft }>(buildEmployeeOrderDraftPath(), {
    method: 'PUT',
    token,
    data: { payload },
  })
}

export function deleteEmployeeOrderDraft(token: string): Promise<{ deleted: boolean }> {
  return miniRequest<{ deleted: boolean }>(buildEmployeeOrderDraftPath(), { method: 'DELETE', token })
}

export function buildEmployeeOrderFormPath(customerID = 0): string {
  const id = Number(customerID || 0)
  return `/api/mini/employee/order-form${id > 0 ? `?customer_id=${id}` : ''}`
}

export function buildEmployeeOrdersPath(): string {
  return '/api/mini/employee/orders'
}

export function buildEmployeeOrderDetailPath(orderID: number): string {
  return `${buildEmployeeOrdersPath()}/${Number(orderID || 0)}`
}

export function buildEmployeeOrderUpdatePath(orderID: number): string {
  return buildEmployeeOrderDetailPath(orderID)
}

export function buildEmployeeOrderDocumentPath(
  orderID: number,
  kind: EmployeeOrderDocumentKind,
  format: EmployeeOrderDocumentFormat,
): string {
  return `${buildEmployeeOrderDetailPath(orderID)}/documents/${employeeOrderDocumentFiles[kind][format]}`
}

export function buildEmployeeCustomersPath(query: EmployeeCustomerListQuery = {}): string {
  const params = [
    ['q', String(query.q || '').trim()],
    ['page', Number(query.page || 0) > 0 ? String(Number(query.page)) : ''],
    ['limit', Number(query.limit || 0) > 0 ? String(Number(query.limit)) : ''],
  ]
    .filter(([, value]) => value !== '')
    .map(([name, value]) => `${name}=${encodeURIComponent(value)}`)
  return `/api/mini/employee/customers${params.length ? `?${params.join('&')}` : ''}`
}

export function buildEmployeeCustomerPath(customerID: number): string {
  return `${buildEmployeeCustomersPath()}/${Number(customerID || 0)}`
}

export function buildEmployeeOrderDraftPath(): string {
  return '/api/mini/employee/order-draft'
}

export function buildServicePagePath(key: ServiceKey, filters: ServicePageFilters = {}): string {
  const params = [
    ['order_kind', filters.order_kind],
    ['progress', filters.progress],
    ['order_id',filters.order_id],
    ['page',filters.page],
    ['page_size',filters.page_size],
    ['selected_price_table_ids', filters.selected_price_table_ids?.join(',')],
    ['q', filters.q],
    ['date_from', filters.date_from],
    ['date_to', filters.date_to],
    ['process_status', filters.process_status],
    ['pay_status', filters.pay_status],
    ['ship_status', filters.ship_status],
  ]
    .filter(([, value]) => String(value || '').trim() !== '')
    .map(([name, value]) => `${name}=${encodeURIComponent(String(value).trim())}`)
  const suffix = params.length ? `?${params.join('&')}` : ''
  return `/api/mini/services/${key}${suffix}`
}

export function buildDirectShipCatalogPath(mode?: FulfillmentMode): string {
  return `/api/mini/direct-ship/catalog${mode ? `?fulfillment_mode=${mode}` : ''}`
}

export function buildProductOrderCatalogPath(): string {
  return '/api/mini/product-orders/catalog'
}

export function buildOrderPriceTablePreviewPath(usageCode: 'direct_ship' | 'product_order'): string {
	return `/api/mini/order-price-tables/preview?usage_code=${usageCode}`
}

export function buildDirectShipRequestsPath(filters: DirectShipRequestListFilters = {}): string {
  const query = String(filters.q || '').trim().replace(/\s+/g, ' ')
  const shippedFrom = String(filters.shipped_from || '').trim()
  const shippedTo = String(filters.shipped_to || '').trim()
  const page = Math.trunc(Number(filters.page || 0))
  const limit = Math.trunc(Number(filters.limit || 0))
  const params: Array<[string, string | number]> = []
  if (query) params.push(['q', query])
  if (shippedFrom) params.push(['shipped_from', shippedFrom])
  if (shippedTo) params.push(['shipped_to', shippedTo])
  if (page > 0) params.push(['page', page])
  if (limit > 0) params.push(['limit', limit])
  const suffix = params.length
    ? `?${params.map(([name, value]) => `${name}=${encodeURIComponent(String(value))}`).join('&')}`
    : ''
  return `/api/mini/direct-ship/requests${suffix}`
}

export function buildDirectShipRequestDetailPath(requestID: number): string {
  return `${buildDirectShipRequestsPath()}/${Number(requestID || 0)}`
}

export function buildProcessingRequestsPath(): string {
  return '/api/mini/processing-requests'
}

export function buildProcessingCatalogPath(): string {
  return '/api/mini/processing/catalog'
}

export function buildProcessingRequestDetailPath(requestID: number): string {
  return `${buildProcessingRequestsPath()}/${Number(requestID || 0)}`
}

export function buildCustomerInventoryPath(filters: CustomerInventoryListFilters = {}): string {
  const query = String(filters.q || '').trim().replace(/\s+/g, ' ')
  const page = Math.trunc(Number(filters.page || 0))
  const limit = Math.trunc(Number(filters.limit || 0))
  const params: Array<[string, string | number]> = []
  if (query) params.push(['q', query])
  if (page > 0) params.push(['page', page])
  if (limit > 0) params.push(['limit', limit])
  const suffix = params.length
    ? `?${params.map(([name, value]) => `${name}=${encodeURIComponent(String(value))}`).join('&')}`
    : ''
  return `/api/mini/customer-inventory${suffix}`
}

export type CustomerInventoryIdentityQuery = {
  bom_spec_id?: number
  bom_variant_id?: number
  spec_g?: number
}

export function buildCustomerInventoryBatchesPath(
  productID: number,
  identity: number | CustomerInventoryIdentityQuery = 0,
): string {
  const path = `${buildCustomerInventoryPath()}/${Number(productID || 0)}/batches`
  if (typeof identity === 'number') {
    return Number(identity || 0) > 0 ? `${path}?spec_g=${Number(identity)}` : path
  }
  const bomSpecID = Number(identity.bom_spec_id || 0)
  const bomVariantID = Number(identity.bom_variant_id || 0)
  if (bomSpecID > 0) {
    return bomVariantID > 0
      ? `${path}?bom_spec_id=${bomSpecID}&bom_variant_id=${bomVariantID}`
      : `${path}?bom_spec_id=${bomSpecID}`
  }
  const specG = Number(identity.spec_g || 0)
  return specG > 0 ? `${path}?spec_g=${specG}` : path
}

export function buildCustomerAssetInventoryPath(inventoryType = '', q = '', workOrderTypes = false): string {
  const params: string[] = []
  if (String(inventoryType || '').trim()) params.push(`type=${encodeURIComponent(String(inventoryType).trim())}`)
  if (String(q || '').trim()) params.push(`q=${encodeURIComponent(String(q).trim())}`)
  if (workOrderTypes) params.push('work_order_types=1')
  return `/api/mini/customer-inventory/assets${params.length ? `?${params.join('&')}` : ''}`
}

export function buildCustomerAssetInventoryLedgerPath(item: CustomerAssetInventory): string {
  const params: string[] = []
  if (Number(item.bom_spec_id || 0) > 0) params.push(`bom_spec_id=${Number(item.bom_spec_id)}`)
  if (Number(item.spec_g || 0) > 0) params.push(`spec_g=${Number(item.spec_g)}`)
  const suffix = params.length ? `?${params.join('&')}` : ''
  return `/api/mini/customer-inventory/assets/${encodeURIComponent(item.inventory_type)}/${Number(item.item_id || 0)}/ledger${suffix}`
}

export function buildCustomerBillsPath(): string {
  return '/api/mini/customer-bills'
}

export function buildCustomerBillDetailPath(billID: number): string {
  return `${buildCustomerBillsPath()}/${Number(billID || 0)}`
}

export function buildCustomerAccountPath(filters: CustomerAccountFilters = {}): string {
  const params = Object.entries(filters)
    .filter(([, value]) => String(value ?? '').trim() !== '')
    .map(([name, value]) => `${encodeURIComponent(name)}=${encodeURIComponent(String(value).trim())}`)
  return `/api/mini/customer-account${params.length ? `?${params.join('&')}` : ''}`
}

export function buildCustomerAccountDocumentPath(kind: 'pdf' | 'xlsx', filters: CustomerAccountFilters = {}): string {
  const exportFilters: CustomerAccountFilters = {
    view: 'order_fees',
    period: filters.period,
    anchor: filters.anchor,
    date_from: filters.date_from,
    date_to: filters.date_to,
    unpaid_only: filters.unpaid_only,
  }
  return buildCustomerAccountPath(exportFilters).replace('/api/mini/customer-account', `/api/mini/customer-account/statements.${kind}`)
}

export function buildCustomerStatementConfirmPath(settlementID: number): string {
  return `/api/mini/customer-account/settlements/${Number(settlementID || 0)}/confirm`
}

export function buildCustomerStatementDisputePath(settlementID: number): string {
  return `/api/mini/customer-account/settlements/${Number(settlementID || 0)}/disputes`
}

export function buildMallPagePath(): string {
  return '/api/mini/mall'
}

export function buildMallOrderPath(): string {
  return '/api/mini/mall/orders'
}

export function buildBeanListAckPath(publicationID: number): string {
  return `/api/mini/bean-lists/${Number(publicationID || 0)}/ack`
}

export function buildBeanListPDFPath(publicationID: number): string {
  return `/api/mini/bean-lists/${Number(publicationID || 0)}.pdf`
}

export function buildBeanListPNGPath(publicationID: number): string {
  return `/api/mini/bean-lists/${Number(publicationID || 0)}.png`
}

export function buildResaleBeanListsPath(): string {
  return '/api/mini/resale-bean-lists'
}

export function buildResaleBeanListEditorPath(sourcePublicationID: number): string {
  return `/api/mini/resale-bean-lists/${Number(sourcePublicationID || 0)}/editor`
}

export function buildResaleBeanListPDFPath(publicationID: number): string {
  return `/api/mini/resale-bean-lists/${Number(publicationID || 0)}.pdf`
}

export function buildResaleBeanListPNGPath(publicationID: number): string {
  return `/api/mini/resale-bean-lists/${Number(publicationID || 0)}.png`
}

export function buildCustomerProductsPath(): string {
  return '/api/mini/customer-products'
}

export function buildCustomerProductCategoriesPath(): string {
  return '/api/mini/customer-products/categories'
}

export function buildCustomerProductCategoryPath(categoryID: number): string {
  return `/api/mini/customer-products/categories/${Number(categoryID || 0)}`
}

export function buildCustomerProductCategoryMovePath(categoryID: number): string {
  return `/api/mini/customer-products/categories/${Number(categoryID || 0)}/move`
}

export function buildCustomerProductCategoryAssignPath(productID: number): string {
  return `/api/mini/customer-products/${Number(productID || 0)}/category`
}

export function buildSwitchCustomerPath(): string {
  return '/api/mini/current-customer'
}

export function fetchServicePage(token: string, key: ServiceKey, filters: ServicePageFilters = {}): Promise<ServicePageResponse> {
  return miniRequest<ServicePageResponse>(buildServicePagePath(key, filters), { token })
}

export function fetchMallPage(token: string): Promise<MallPageResponse> {
  return miniRequest<MallPageResponse>(buildMallPagePath(), { token })
}

export function createMallOrder(token: string, payload: MallOrderPayload): Promise<FulfillmentOrder> {
  return miniRequest<FulfillmentOrder>(buildMallOrderPath(), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function switchCurrentCustomer(token: string, customerID: number): Promise<MeResponse> {
  return miniRequest<MeResponse>(buildSwitchCustomerPath(), {
    method: 'POST',
    token,
    data: { customer_id: customerID },
  })
}

export function createDirectShipBatch(
  token: string,
  payload: CreateDirectShipBatchPayload,
): Promise<DirectShipBatch> {
  return miniRequest<DirectShipBatch>('/api/mini/direct-ship/batches', {
    method: 'POST',
    token,
    data: payload,
  })
}

export function increaseProcessingRequest(token:string, id:number, itemId:number, expected:number, quantity:number) {
  return miniRequest<ProcessingRequest>(`${buildProcessingRequestDetailPath(id)}/increase`, {method:'POST',token,
    data:{item_id:itemId, expected_qty:expected, qty:quantity, idempotency_key:`increase-${id}-${itemId}-${expected}-${quantity}`}})
}

type TypedWorkOrderPayload = ReturnType<typeof import('../utils/workOrderTypes').makeCatalogWorkOrderPayload>

export function createProcessingRequest(
  token: string,
  payload: CreateProcessingRequestPayload | TypedWorkOrderPayload,
): Promise<ProcessingRequest> {
  return miniRequest<ProcessingRequest>(buildProcessingRequestsPath(), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function previewProcessingRequest(
  token: string,
  payload: CreateProcessingRequestPayload | TypedWorkOrderPayload,
): Promise<ProcessingRequestPreview> {
  return miniRequest<ProcessingRequestPreview>(`${buildProcessingRequestsPath()}/preview`, {
    method: 'POST',
    token,
    data: payload,
  })
}

export function fetchWorkOrderTypes(token: string) {
  return miniRequest<{ rows: import('../utils/workOrderTypes').WorkOrderType[] }>('/api/mini/processing/work-order-types', {token})
}

export function fetchProcessingRequests(token: string, page?:number): Promise<{ rows: ProcessingRequest[]; has_next?: boolean }> {
  const path = buildProcessingRequestsPath()
  return miniRequest<{ rows: ProcessingRequest[]; has_next?:boolean }>(page ? `${path}?page=${page}&limit=30` : path, { token })
}

export function fetchProcessingCatalog(token: string): Promise<DirectShipCatalog> {
  return miniRequest<DirectShipCatalog>(buildProcessingCatalogPath(), { token })
}

export function fetchProcessingRequestDetail(token: string, requestID: number): Promise<{ request: ProcessingRequest }> {
  return miniRequest<{ request: ProcessingRequest }>(buildProcessingRequestDetailPath(requestID), { token })
}

export function fetchInventoryDispatchAvailability(
  token: string,
  item: { product_id: number; bom_spec_id?: number },
): Promise<{ available_qty: number }> {
  return miniRequest(`/api/mini/direct-ship/physical-availability?product_id=${Number(item.product_id)}&bom_spec_id=${Number(item.bom_spec_id || 0)}`, { token })
}

export function fetchDirectShipCatalog(token: string, mode?: FulfillmentMode): Promise<DirectShipCatalog> {
  return miniRequest<DirectShipCatalog>(buildDirectShipCatalogPath(mode), { token })
}

export function fetchProductOrderCatalog(token: string): Promise<DirectShipCatalog> {
  return miniRequest<DirectShipCatalog>(buildProductOrderCatalogPath(), { token })
}

export function fetchOrderPriceTablePreview(token: string, usageCode: 'direct_ship' | 'product_order'): Promise<OrderPriceTablePreview> {
	return miniRequest<OrderPriceTablePreview>(buildOrderPriceTablePreviewPath(usageCode), { token })
}

export function previewProductOrder(token: string, payload: DirectShipRequestPayload): Promise<DirectShipPreview> {
  return miniRequest<DirectShipPreview>('/api/mini/product-orders/preview', { method: 'POST', token, data: payload })
}

export function createProductOrder(token: string, payload: DirectShipRequestPayload): Promise<DirectShipRequest> {
  return miniRequest<DirectShipRequest>('/api/mini/product-orders', { method: 'POST', token, data: payload })
}

export function fetchRecipientAddresses(token: string): Promise<{ rows: CustomerRecipientAddress[] }> {
  return miniRequest<{ rows: CustomerRecipientAddress[] }>('/api/mini/recipient-addresses', { token })
}

export function createRecipientAddress(token: string, payload: CustomerRecipientAddressPayload): Promise<CustomerRecipientAddress> {
  return miniRequest<CustomerRecipientAddress>('/api/mini/recipient-addresses', { method: 'POST', token, data: payload })
}

export function updateRecipientAddress(token: string, id: number, payload: CustomerRecipientAddressPayload): Promise<CustomerRecipientAddress> {
  return miniRequest<CustomerRecipientAddress>(`/api/mini/recipient-addresses/${id}`, { method: 'PUT', token, data: payload })
}

export function deleteRecipientAddress(token: string, address: Pick<CustomerRecipientAddress, 'id' | 'revision'>): Promise<{ ok: boolean }> {
  return miniRequest<{ ok: boolean }>(`/api/mini/recipient-addresses/${address.id}?revision=${address.revision}`, { method: 'DELETE', token })
}

export function previewDirectShipRequest(token: string, payload: DirectShipRequestPayload): Promise<DirectShipPreview> {
  return miniRequest<DirectShipPreview>('/api/mini/direct-ship/preview', {
    method: 'POST',
    token,
    data: payload,
  })
}

export function createDirectShipRequest(token: string, payload: DirectShipRequestPayload): Promise<DirectShipRequest> {
  return miniRequest<DirectShipRequest>(buildDirectShipRequestsPath(), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function fetchDirectShipRequests(
  token: string,
  filters: DirectShipRequestListFilters = {},
): Promise<DirectShipRequestListResponse> {
  return miniRequest<DirectShipRequestListResponse>(buildDirectShipRequestsPath(filters), { token })
}

export function fetchDirectShipRequestDetail(token: string, requestID: number): Promise<{ request: DirectShipRequest }> {
  return miniRequest<{ request: DirectShipRequest }>(buildDirectShipRequestDetailPath(requestID), { token })
}

export function cancelDirectShipRequest(token: string, requestID: number): Promise<DirectShipRequest> {
  return miniRequest<DirectShipRequest>(`${buildDirectShipRequestDetailPath(requestID)}/cancel`, {
    method: 'POST',
    token,
  })
}

export function fetchCustomerInventory(
  token: string,
  filters: CustomerInventoryListFilters = {},
): Promise<CustomerInventoryListResponse> {
  return miniRequest<CustomerInventoryListResponse>(buildCustomerInventoryPath(filters), { token })
}

export function fetchCustomerInventoryBatches(
  token: string,
  productID: number,
  identity: number | CustomerInventoryIdentityQuery = 0,
): Promise<{ rows: CustomerInventoryBatch[] }> {
  return miniRequest<{ rows: CustomerInventoryBatch[] }>(buildCustomerInventoryBatchesPath(productID, identity), { token })
}

export function fetchCustomerAssetInventory(token: string, inventoryType = '', q = ''): Promise<CustomerAssetInventoryResponse> {
  return miniRequest<CustomerAssetInventoryResponse>(buildCustomerAssetInventoryPath(inventoryType, q, true), { token })
}

export function fetchCustomerAssetInventoryLedger(token: string, item: CustomerAssetInventory): Promise<{ rows: CustomerAssetInventoryLedgerEntry[] }> {
  return miniRequest<{ rows: CustomerAssetInventoryLedgerEntry[] }>(buildCustomerAssetInventoryLedgerPath(item), { token })
}

export function fetchCustomerBills(token: string): Promise<{ rows: CustomerBillSummary[] }> {
  return miniRequest<{ rows: CustomerBillSummary[] }>(buildCustomerBillsPath(), { token })
}

export function fetchCustomerBillDetail(token: string, billID: number): Promise<{ bill: CustomerBillDetail }> {
  return miniRequest<{ bill: CustomerBillDetail }>(buildCustomerBillDetailPath(billID), { token })
}

export function fetchCustomerAccount(token: string, filters: CustomerAccountFilters = {}): Promise<CustomerAccountData> {
  return miniRequest<CustomerAccountData>(buildCustomerAccountPath(filters), { token })
}

export function confirmCustomerStatement(
  token: string,
  settlementID: number,
  statementRevision: string,
): Promise<CustomerAccountSettlement> {
  return miniRequest<CustomerAccountSettlement>(buildCustomerStatementConfirmPath(settlementID), {
    method: 'POST',
    token,
    data: { statement_revision: statementRevision },
  })
}

export function createCustomerStatementDispute(
  token: string,
  settlementID: number,
  payload: { statement_revision: string; fee_item_id?: number; reason: string },
): Promise<CustomerStatementDispute> {
  return miniRequest<CustomerStatementDispute>(buildCustomerStatementDisputePath(settlementID), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function createFulfillmentOrder(
  token: string,
  payload: CreateFulfillmentOrderPayload,
): Promise<FulfillmentOrder> {
  return miniRequest<FulfillmentOrder>('/api/mini/fulfillment-orders', {
    method: 'POST',
    token,
    data: payload,
  })
}

export function acknowledgeBeanListVersion(token: string, publicationID: number): Promise<{ acknowledged: boolean }> {
  return miniRequest<{ acknowledged: boolean }>(buildBeanListAckPath(publicationID), {
    method: 'POST',
    token,
  })
}

export function fetchResaleBeanLists(token: string): Promise<ResaleBeanListPage> {
  return miniRequest<ResaleBeanListPage>(buildResaleBeanListsPath(), { token })
}

export function fetchCustomerProducts(token: string): Promise<CustomerProductsPage> {
  return miniRequest<CustomerProductsPage>(buildCustomerProductsPath(), { token })
}

export function createCustomerProductCategory(token: string, payload: CustomerProductCategoryPayload): Promise<CustomerProductCategory> {
  return miniRequest<CustomerProductCategory>(buildCustomerProductCategoriesPath(), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function updateCustomerProductCategory(token: string, categoryID: number, payload: CustomerProductCategoryPayload): Promise<CustomerProductCategory> {
  return miniRequest<CustomerProductCategory>(buildCustomerProductCategoryPath(categoryID), {
    method: 'PUT',
    token,
    data: payload,
  })
}

export function deleteCustomerProductCategory(token: string, categoryID: number): Promise<{ deleted: boolean }> {
  return miniRequest<{ deleted: boolean }>(buildCustomerProductCategoryPath(categoryID), {
    method: 'DELETE',
    token,
  })
}

export function moveCustomerProductCategory(token: string, categoryID: number, payload: CustomerProductCategoryMovePayload): Promise<CustomerProductCategory> {
  return miniRequest<CustomerProductCategory>(buildCustomerProductCategoryMovePath(categoryID), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function assignCustomerProductCategory(token: string, productID: number, payload: CustomerProductCategoryAssignPayload): Promise<CustomerProductSummary> {
  return miniRequest<CustomerProductSummary>(buildCustomerProductCategoryAssignPath(productID), {
    method: 'POST',
    token,
    data: payload,
  })
}

export function fetchResaleBeanListEditor(token: string, sourcePublicationID: number): Promise<ResaleBeanListEditor> {
  return miniRequest<ResaleBeanListEditor>(buildResaleBeanListEditorPath(sourcePublicationID), { token })
}

export function saveResaleBeanListDraft(token: string, payload: ResaleBeanListCommand): Promise<BeanListSummary> {
  return miniRequest<BeanListSummary>('/api/mini/resale-bean-lists/drafts', {
    method: 'POST',
    token,
    data: payload,
  })
}

export function publishResaleBeanList(token: string, payload: ResaleBeanListCommand): Promise<BeanListSummary> {
  return miniRequest<BeanListSummary>('/api/mini/resale-bean-lists/publications', {
    method: 'POST',
    token,
    data: payload,
  })
}

export type SpecConversionSelection = { pricing_method?:string;quote_revision?:string;current_rule_revision?:string; group_id:number;revision:number;source_bom_spec_id:number;source_bom_variant_id:number;reprice?:boolean }
export type SpecConversionGroup = { id:number;name:string;base_unit:string;revision:number;active:boolean;members:Array<{bom_spec_id?:number;template_id?:number;template_key?:string;inventory_unit:string;base_quantity:string}> }
export type SpecConversionCatalog = { source_tiers?: Array<{product_id:number;bom_spec_id:number;bom_variant_id:number;spec_name:string;inventory_unit:string;is_default?:boolean;sort_order?:number;template_id:number;template_key:string;price_row_key:string;tier_label:string;unit_price:string;min_qty?:number|null;max_qty?:number|null;quantity_basis?:string}>;groups:SpecConversionGroup[];specs:Array<{product_id:number;bom_spec_id:number;bom_variant_id:number;spec_name:string;inventory_unit:string;is_default?:boolean;sort_order?:number;template_id:number;template_key:string}> }
export type SpecConversionQuoteRequest = SpecConversionSelection & { customer_id:number;product_id:number;publication_id:number;price_row_key:string;target_bom_spec_id:number;target_bom_variant_id:number;quantity:number }
export type SpecConversionQuote = SpecConversionQuoteRequest & { tier_label?:string;pricing_rule_name?:string;pricing_rule_basis?:string;pricing_rule_updated_at?:string;calculation?:{formula_expression?:string;formula_expression_lines?:string[]}; group_name:string;base_unit:string;source_spec_name:string;target_spec_name:string;source_unit:string;target_unit:string;source_quantity:string;target_quantity:string;source_unit_price:string;unit_price:string;line_total:string;version_no:string;price_source_json:string }
export function fetchEmployeeSpecConversions(token:string,customerID:number,productID:number,publicationID:number):Promise<SpecConversionCatalog> { return miniRequest(`/api/mini/employee/spec-conversions?customer_id=${customerID}&product_id=${productID}&publication_id=${publicationID}`,{token}) }
export function quoteEmployeeSpecConversion(token:string,data:SpecConversionQuoteRequest):Promise<SpecConversionQuote> { return miniRequest('/api/mini/employee/spec-conversions/quote',{token,method:'POST',data}) }

export function previewEmployeeFreight(token:string,payload:Record<string,unknown>):Promise<FreightSnapshot>{return miniRequest<FreightSnapshot>('/api/mini/employee/freight-preview',{token,method:'POST',data:payload})}

export function resolveEmployeeShippingDestination(token:string,address:string){return miniRequest<{status:string;destination:import('../utils/orderFreight').FreightDestination;candidates:import('../utils/orderFreight').FreightDestination[]}>('/api/mini/employee/shipping-destination/resolve',{token,method:'POST',data:{address}})}
export function fetchEmployeeFreightRegions(token:string){return readEntryPart<{revision:string;regions:import('../utils/orderFreight').FreightRegion[]}>(token,'/api/mini/shipping-regions')}
export function fetchEmployeeFreightTemplates(token:string){return readEntryPart<{revision:string;templates:{id:number;name:string;active:boolean;revision:number;packaging_weight_g:number}[]}>(token,'/api/mini/employee/freight-templates')}

export type IssuedBillLine = {
  id: number; description: string; charge_type: string; source_no?: string; amount_cents: number; occurred_at?: string
  source_type?: string; source_id?: number
  adjustment_cents?: number; receivable_cents?: number; due_cents?: number; received_cents?: number
  issued_received_cents?: number; cash_received_cents?: number; settled_out_cents?: number
  detail?: {
    order_id?: number; order_no?: string; fulfillment_mode?: string; delivery_mode?: string; receiver_address?: string
    other_fee_cents?: number; other_fee_note?: string
    cargo?: Array<{ name: string; spec?: string }>
    items?: Array<{ item_name: string; spec: string; qty: string; unit: string; unit_price: string; line_total: string }>
    shipments?: Array<{ tracking_no: string; shipped_at: string; settlement_weight_kg?: string }>
  }
}
export type CustomerIssuedBill = { batch_id: number; settlement_no: string; issued_at: string; period_from: string; period_to: string; total_amount_cents: number; current_received_cents: number; current_due_amount_cents: number; adjustment_cents: number; lines?: IssuedBillLine[] }
export type CustomerIssuedBillSummary = { count: number; unpaid_count: number; total_amount_cents: number; received_cents: number; due_amount_cents: number; adjustment_cents: number }
export type CustomerIssuedBillFilters = { date_from?: string; date_to?: string; status?: string; page?: number; limit?: number }
export type CustomerIssuedBills = { rows: CustomerIssuedBill[]; total: number; page: number; limit: number; summary: CustomerIssuedBillSummary }
export function fetchCustomerIssuedBills(token: string, filters: CustomerIssuedBillFilters = {}): Promise<CustomerIssuedBills> {
  const query = Object.entries(filters).filter(([,value]) => value !== '' && value !== undefined).map(([key,value]) => `${encodeURIComponent(key)}=${encodeURIComponent(String(value))}`).join('&')
  return miniRequest<CustomerIssuedBills>(`/api/mini/customer-issued-bills${query ? `?${query}` : ''}`, { token })
}
export function fetchCustomerIssuedBill(token: string, id: number): Promise<CustomerIssuedBill> {
  return miniRequest<CustomerIssuedBill>(`/api/mini/customer-issued-bills/${id}`, { token })
}
export function customerIssuedBillDocumentPath(id: number, kind: 'pdf' | 'xlsx'): string {
  return `/api/mini/customer-issued-bills/${id}.${kind}`
}
