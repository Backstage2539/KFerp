<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad, onShow, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import CustomerRoastOrder from '../../components/CustomerRoastOrder.vue'
import { roastWeight, roastResults, replacementProducts } from '../../utils/roastOrder'
import CustomerProcessingCharges from '../../components/CustomerProcessingCharges.vue'
import CustomerProcessingPlan from '../../components/CustomerProcessingPlan.vue'
import CustomerProcessingQuote from '../../components/CustomerProcessingQuote.vue'
import { fetchWorkOrderTypes, increaseProcessingRequest, fetchDirectShipCatalog, fetchProcessingRequestDetail, type ProcessingRequest, type ProcessingExecutionStep, type EmployeeOrderProductSpec } from '../../api/customerPortal'
import MainTabBar from '../../components/MainTabBar.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import PullUpBrandFooter from '../../components/PullUpBrandFooter.vue'
import { usePullUpBrandGesture } from '../../composables/usePullUpBrandGesture'
import { useSessionStore } from '../../stores/session'
import { useCustomerOrderDraftStore } from '../../stores/customerOrderDraft'
import { createDirectShipDraftLine, selectDirectShipDraftSpec } from '../../utils/directShipDraft'
import { stockScenarioMetrics } from '../../utils/directShipScenario'
import { shanghaiToday } from '../../utils/employeeOrder'
import { processingMaterialAmount, processingRequestProgress, processingRequestTimeline, productionStatusLabel, processingQuantityStep, validProcessingQuantity } from '../../utils/customerFulfillment'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'
import { customerUnit } from '../../utils/customerInventory'
import { customerDestinationURL } from '../../utils/customerNavigation'
import { supplyOwnerLabel, isWorkOrderProduct, type WorkOrderProduct } from '../../utils/workOrderTypes'

function backToWorkOrders(){
  uni.redirectTo({url:'/pages/service/service?key=processing'})
}
function planStatusLabel(status:string) {
  return ({draft:'草稿',submitted:'已提交工单',in_progress:'生产中',completed:'已完成',cancelled:'已取消',replanned:'已撤回重排'} as Record<string,string>)[status] || status
}
const session = useSessionStore()
const orderDraft = useCustomerOrderDraftStore()
const requestID = ref(0)
const loading = ref(false)
const dispatchableSpecs = ref(new Map<string,EmployeeOrderProductSpec>())
type ProcessingItem = NonNullable<ProcessingRequest['items']>[number]
function stockKey(item:{product_id?:number;sku_id?:number;bom_spec_id?:number;bom_variant_id?:number}) {
  return [item.sku_id || item.product_id,item.bom_spec_id,item.bom_variant_id].join(':')
}
const errorMessage = ref('')
const request = ref<ProcessingRequest | null>(null)
const justSubmitted = ref(false)
const batch = computed(() => request.value?.roast_batch)
const correction = ref<WorkOrderProduct[]|null>(null)
const saving = ref(false)
const canCorrect = computed(() => request.value?.can_replace_roast && !session.isReadOnlyPreview &&
  session.capabilities.some(c=>c.enabled && c.code==='processing'))
async function toggleCorrection() {
  if (correction.value) { correction.value=null; return }
  if (!canCorrect.value || !batch.value || saving.value) return
  const current = request.value
  const {token, currentCustomerID} = session
  saving.value=true
  try {
    const catalog = await fetchWorkOrderTypes(token)
    if (session.token!==token || session.currentCustomerID!==currentCustomerID || current!==request.value) return
    correction.value = replacementProducts(batch.value,(catalog.rows || []).filter(isWorkOrderProduct))
  } catch (error) {
    uni.showToast({title:error instanceof Error ? error.message : '读取商品失败',icon:'none'})
  } finally { saving.value=false }
}
function openRelatedRequest(id:number) {
  if (!saving.value && id>0) uni.redirectTo({url:'/pages/processing-request-detail/processing-request-detail?id='+id})
}
const {
  pullUpBrandRevealed,
  handlePullUpBrandTouchStart,
  handlePullUpBrandTouchMove,
  handlePullUpBrandTouchEnd,
  handlePullUpBrandTouchCancel,
} = usePullUpBrandGesture()
const progressByUnit = computed(() => {
  const groups = new Map<string, ProcessingItem[]>()
  for (const item of request.value?.items || []) {
    const unit = customerUnit(item.inventory_unit)
    if (!groups.has(unit)) groups.set(unit, [])
    groups.get(unit)!.push(item)
  }
  return [...groups].map(([unit,items]) => ({unit, ...processingRequestProgress({items})}))
})
function reservedCounts(item: ProcessingItem) {
  const counts = new Map<string,number>()
  for (const [raw,qty] of Object.entries(item.material_reserved_by_unit || {})) {
    const unit = customerUnit(raw)
    if (qty > 0) counts.set(unit,(counts.get(unit) || 0) + qty)
  }
  if (!counts.size && item.material_reserved_units) counts.set('件', item.material_reserved_units)
  return [...counts].map(([unit,qty]) => ({unit,qty}))
}
function warehouseLabel(name?:string) {
  return name?.trim() && !/^virtual_/i.test(name.trim()) ? name.trim() : '仓库名称未记录'
}
const timeline = computed(() => processingRequestTimeline(request.value || {}))
const currentOperation = computed(() => {
  const rows = request.value?.items || []
  if (rows.some((item) => item.status === 'paused')) return '生产暂停，请联系工厂确认'
  if (rows.some((item) => Number(item.output_shortfall_qty || 0) > 0)) return '产出存在缺口，关联订单可能受影响'
  const active = rows.find((item) => ['running', 'paused', 'partially_completed'].includes(item.status))
  if (active?.current_operation) return `当前工序：${active.current_operation}`
  if (active) return '生产工序执行中'
  return productionStatusLabel(request.value?.status, request.value?.work_order_type_name)
})

let loadedCustomer = 0
let loadedToken = ''
const canDispatch = computed(() => !session.isReadOnlyPreview && session.capabilities.some(c => c.enabled && c.code === 'direct_ship') && session.fulfillmentModes.includes('stock'))
async function load() {
  if (!session.token || requestID.value <= 0) return
  loading.value = true
  correction.value = null
  errorMessage.value = ''
  dispatchableSpecs.value = new Map()
  const token = session.token, id = requestID.value, customer = session.currentCustomerID
  try {
    const [detail, catalog] = await Promise.all([
      fetchProcessingRequestDetail(token,id),
      canDispatch.value ? fetchDirectShipCatalog(token,'stock').catch(() => null) : Promise.resolve(null),
    ])
    if (token !== session.token || customer !== session.currentCustomerID || id !== requestID.value) return
    loadedCustomer = customer
    loadedToken = token
    request.value = detail.request
    if (catalog?.current_customer_id === customer && catalog.fulfillment_mode === 'stock') {
      for (const family of catalog.product_families || []) {
        for (const spec of family.specs || []) {
          const { physical, pending, reserved } = stockScenarioMetrics(spec)
          const available = spec.available_qty ?? (physical + Math.max(0,pending - reserved))
          if (spec.bom_spec_id && spec.bom_variant_id && available > 0) dispatchableSpecs.value.set(stockKey(spec),spec)
        }
      }
    }
  }
  catch (error) { errorMessage.value = error instanceof Error ? error.message : '生产工单详情加载失败' }
  finally { loading.value = false }
}
const expandedWorkOrder=ref(0)
function workOrders(item:NonNullable<ProcessingRequest['items']>[number]) {
  const orders=new Map<number,{id:number;no:string;steps:ProcessingExecutionStep[]}>()
  for(const step of item.production_steps||[]) {
    if(!orders.has(step.work_order_id)) orders.set(step.work_order_id,{id:step.work_order_id,no:step.work_order_no,steps:[]})
    orders.get(step.work_order_id)!.steps.push(step)
  }
  if(item.work_order_id && !orders.has(item.work_order_id)) orders.set(item.work_order_id,{id:item.work_order_id,no:item.work_order_no || '编号未记录',steps:[]})
  return [...orders.values()].map(order => ({
    ...order,
    operation: [...new Set(order.steps.map(step => step.operation).filter(Boolean))].join('、') || '生产工单',
  }))
}
function executionQuantity(value:number|null,unit?:string){return value==null || !unit ? '未记录' : value+' '+customerUnit(unit)}
const quantities=ref<Record<number,string>>({})
const increasing=ref(false)
async function increase(item:NonNullable<ProcessingRequest['items']>[number]) {
  if(increasing.value || !item.id || !item.can_increase) return
  const total=Number(quantities.value[item.id])
  if(!validProcessingQuantity(total,item.inventory_unit) || total<=item.qty) {uni.showToast({title:'新总量须大于原数量',icon:'none'});return}
  increasing.value=true
  try {
    await increaseProcessingRequest(session.token,requestID.value,item.id,item.qty,total)
    delete quantities.value[item.id]
    await load()
    uni.showToast({title:'原工单已更新',icon:'success'})
  } catch(e) { uni.showToast({title:e instanceof Error?e.message:'更新失败',icon:'none'}) }
  finally {increasing.value=false}
}
function openOrder(orderNo: string) { uni.navigateTo({ url: customerDestinationURL('orders', { q: orderNo }) }) }
const continuing = ref(false)
async function continueOrder(item: ProcessingItem) {
  const current = request.value
  const {token, currentCustomerID:customer} = session
  const eligible = () => customer > 0 && token === loadedToken && customer === loadedCustomer &&
    session.token === token && session.currentCustomerID === customer && current === request.value &&
    canDispatch.value && dispatchableSpecs.value.has(stockKey(item))
  const spec = dispatchableSpecs.value.get(stockKey(item))
  if (continuing.value || !spec || !eligible()) return
  continuing.value = true
  const readDraft = () => orderDraft.restoreDraft(customer,'direct_ship','stock')
  const previous = readDraft()
  try {
    const lines = previous?.lines.filter(line => line.product_id || line.product_family_key || line.product_name || line.spec_label || line.qty !== 1) || []
    if (previous && (lines.length || previous.recipient || previous.note)) {
      const answer = await uni.showModal({
        title:'已有库存代发草稿', content:'是否追加“' + item.product_name + '”？原有商品、收件人和备注都会保留。',
        confirmText:'追加商品', cancelText:'保留草稿',
      })
      if (!answer.confirm || !eligible()) return
      if (JSON.stringify(previous) !== JSON.stringify(readDraft())) {
        uni.showToast({title:'草稿已更新，请重试',icon:'none'})
        return
      }
    }
    const match = lines.findIndex(line => stockKey(line) === stockKey(spec) && Number(line.qty) > 0)
    if (match >= 0) {
      lines[match] = { ...lines[match], qty: Number(lines[match].qty) + 1 }
    } else {
      lines.push(selectDirectShipDraftSpec({
        ...createDirectShipDraftLine(),
        product_family_key: 'processing:' + item.product_id,
        product_name: item.product_name,
      },spec))
    }
    const next = {
      ...previous,
      fulfillment_mode:'stock' as const,
      order_date: previous?.order_date || shanghaiToday(),
      recipient: previous?.recipient || null,
      note: previous?.note ?? '关联生产申请 ' + (current?.request_no || ''),
      lines,
      idempotency_key: 'processing-direct-ship-' + (current?.id || 0) + '-' + Date.now(),
    }
    orderDraft.saveDraft(customer,'direct_ship',next,'stock')
    try {
      await uni.navigateTo({url:'/pages/service/service?key=directShip&fulfillment_mode=stock'})
    } catch {
      if (JSON.stringify(next) === JSON.stringify(readDraft())) {
        if (previous) orderDraft.saveDraft(customer,'direct_ship',previous,'stock')
        else orderDraft.clearDraft(customer,'direct_ship','stock')
      }
      uni.showToast({title:'打开代发单失败，请重试',icon:'none'})
    }
  } catch {
    uni.showToast({title:'未追加商品，请重试',icon:'none'})
  } finally {
    continuing.value = false
  }
}
onLoad((query) => { requestID.value = Number(query?.id || 0); justSubmitted.value = query?.submitted === '1' })
onShow(() => { void load(); void refreshMiniappShareMenu() })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
</script>

<template>
  <view class="page pull-up-brand-page" @touchstart="handlePullUpBrandTouchStart" @touchmove="handlePullUpBrandTouchMove" @touchend="handlePullUpBrandTouchEnd" @touchcancel="handlePullUpBrandTouchCancel">
    <EnvironmentBadge />
    <MainTabBar v-if="session.isCustomerPreview" banner-only />
    <view v-if="loading" class="state-card">生产工单加载中...</view>
    <view v-else-if="errorMessage" class="state-card error"><text>{{ errorMessage }}</text><button @tap="load">重试</button></view>
    <template v-else-if="request">
      <view v-if="justSubmitted" class="submitted">✓ 工单已提交 <button class="return-list" @tap="backToWorkOrders">返回工单记录</button></view>
      <view class="hero">
        <view><text class="eyebrow">{{ request.work_order_type_name ? request.request_no : '工单' }}</text><text class="title">{{ request.work_order_type_name || request.request_no }}</text><text class="hint">{{ request.created_at }} · {{ session.currentCustomerName }}</text></view>
        <text class="status">{{ productionStatusLabel(request.status,request.processing_plan ? '生产需求' : request.work_order_type_name) }}</text>
      </view>
      <CustomerProcessingPlan v-if="request.processing_plan" :plan="request.processing_plan" :request-id="request.id" :inbound="request.actual_inbound_qty" snapshot />
      <view v-else class="timeline">
        <view v-for="step in timeline" :key="step.key" class="timeline-step" :class="step.state"><view class="dot" /><view><text class="step-label">{{ step.label }}</text><text class="hint">{{ step.time }}</text></view></view>
      </view>
      <view v-if="batch" class="card roast-result">
        <text class="product">{{ batch.custom ? '自定义烘焙' : '烘焙' }} {{ roastWeight(batch.input_g) }}</text>
        <text>预计熟豆 {{ batch.output_g }} g · 预计余料 {{ batch.remaining_g }} g</text>
        <text v-if="batch.actual_output_g != null">实际熟豆 {{ batch.actual_output_g }} g <text v-if="batch.actual_remaining_g != null">· 实际余料 {{ batch.actual_remaining_g }} g</text></text>
        <view v-for="(line,index) in roastResults(batch)" :key="index" class="roast-line">
          <text class="product">{{ line.title }} · {{ line.fill ? '装满' : '指定数量' }}</text>
          <text>预计 {{ line.detail }}</text>
          <text v-if="line.actual">实际 {{ line.actual }}</text>
          <text v-if="line.error" class="error">{{ line.error }}</text>
        </view>
        <text v-if="batch.error" class="error">{{ batch.error }}</text>
        <button v-if="request.replaces_request_id" :disabled="saving" size="mini" @tap="openRelatedRequest(request.replaces_request_id)">查看原工单</button>
        <button v-if="request.replaced_by_request_id" :disabled="saving" size="mini" @tap="openRelatedRequest(request.replaced_by_request_id)">查看调整后工单</button>
        <button v-if="canCorrect" :disabled="saving" size="mini" @tap="toggleCorrection">{{ correction ? '取消调整' : '调整整单' }}</button>
      </view>
      <template v-else-if="!request.processing_plan">
        <view v-for="progress in progressByUnit" :key="progress.unit" class="metrics">
          <view><text>申请数量</text><strong>{{ progress.requestedQty }} {{ progress.unit }}</strong></view><view><text>累计入库</text><strong>{{ progress.inboundQty }} {{ progress.unit }}</strong></view><view><text>有效预订</text><strong>{{ progress.activeReservedQty }} {{ progress.unit }}</strong></view><view><text>剩余可预订</text><strong>{{ progress.remainingReservableQty }} {{ progress.unit }}</strong></view>
        </view>
      </template>
      <CustomerRoastOrder v-if="correction && canCorrect" :previous="request" :products="correction" :token="session.token"
        :show-fees="session.capabilities.some(c => c.enabled && c.code === 'settlement')" @busy="saving=$event" />
      <view v-if="!request.processing_plan" class="notice" :class="{ warning: request.status === 'paused' || Number(request.output_shortfall_qty || 0) > 0 }">{{ currentOperation }}</view>
      <CustomerProcessingCharges v-if="session.capabilities.some(item => item.enabled && item.code === 'settlement')" :token="session.token" :customer-id="session.currentCustomerID" :request-no="request.request_no" :estimate="request.pricing_quote?.total_amount" />
      <CustomerProcessingQuote v-if="session.capabilities.some(item => item.enabled && item.code === 'settlement')" :quote="request.pricing_quote" :dynamic="!!request.processing_plan || !!request.pricing_quote?.dynamic_processing" :locked="!!request.pricing_quote && (!!request.processing_plan || !!request.pricing_quote.dynamic_processing)" />
      <view v-for="item in request.items || []" :key="item.id || item.line_no" class="card">
        <button v-if="dispatchableSpecs.has(stockKey(item))" class="continue-order" :disabled="continuing" @tap="continueOrder(item)">使用现货或在制产出继续下单</button>
        <view class="card-head"><text class="product">{{ item.product_name }}</text><text>{{ productionStatusLabel(item.status,request.work_order_type_name) }}</text></view>
        <text class="hint">{{ item.spec_name || (item.spec_g ? `${item.spec_g}g` : '未记录规格') }} · BOM {{ item.bom_version_no || '暂无记录' }}</text>
        <view class="line-grid">
          <text>申请 {{ item.qty }} {{ customerUnit(item.inventory_unit) }}</text>
          <text>已入库 {{ item.actual_inbound_qty || 0 }}/{{ item.qty }} {{ customerUnit(item.inventory_unit) }}</text>
          <text v-if="batch">剩余可预订 {{ processingRequestProgress({items:[item]}).remainingReservableQty }} {{ customerUnit(item.inventory_unit) }}</text>
          <text v-if="item.output_shortfall_qty" class="error">产出缺口 {{ item.output_shortfall_qty }} {{ customerUnit(item.inventory_unit) }}</text>
          <text>目标仓库 {{ warehouseLabel(item.target_warehouse_name) }}</text>
          <text class="material-reservation" v-if="item.material_reserved_g">物料预订 {{ item.material_reserved_g / 1000 }} kg</text>
          <text class="material-reservation" v-for="count in reservedCounts(item)" :key="count.unit">物料预订 {{ count.qty }} {{ count.unit }}</text>
          <text v-if="!item.material_reserved_g && !item.material_reserved_units">暂无物料预订</text>
        </view>
        <view v-if="item.materials?.some(material => material.owner_type)" class="state-card">
          <text class="product">当时的 BOM 组成</text>
          <view v-for="(material,index) in item.materials" :key="index" class="line-grid">
            <text>{{ material.material_name }}<template v-if="material.is_semi_finished || material.upstream"> · 加工半成品</template><template v-else-if="material.owner_type"> · {{ supplyOwnerLabel(material.owner_type) }}</template></text>
            <text><template v-if="material.ratio_pct != null">{{ material.ratio_pct }}% · </template>{{ processingMaterialAmount(material,'required') }}</text>
          </view>
        </view>
        <text v-for="op in item.operations || []" :key="op.step_id" class="hint">{{ op.operation_name }} · {{ op.output_name }}</text>
        <view v-for="order in workOrders(item)" :key="order.id" class="state-card">
          <button size="mini" @tap="expandedWorkOrder=order.id">查看{{ order.operation }} · {{ order.no || '编号未记录' }}</button>
          <view v-if="expandedWorkOrder === order.id">
            <text v-if="!order.steps.length" class="hint">尚无工序报工记录</text>
            <view v-for="(step,index) in order.steps" :key="index" class="hint">{{ step.sequence }}. {{ step.operation }} · {{ productionStatusLabel(step.status) }} · 投入 {{ executionQuantity(step.actual_input_qty,step.input_unit) }} · 产出 {{ executionQuantity(step.actual_output_qty,step.output_unit) }}</view>
            <button size="mini" @tap="expandedWorkOrder=0">返回申请 {{ request.request_no }}</button>
          </view>
        </view>
        <view v-if="!batch && !request.processing_plan && item.can_increase && item.id && !session.isReadOnlyPreview && session.capabilities.some(c => c.enabled && c.code === 'processing')" class="order"><input v-model="quantities[item.id]" :type="processingQuantityStep(item.inventory_unit) === 1 ? 'number' : 'digit'" :placeholder="'加单后的总量（'+(customerUnit(item.inventory_unit))+'）'"/><button size="mini" :disabled="increasing" @tap="increase(item)">保存加量</button></view>
        <text v-else-if="request.started_at || item.started_at" class="hint">工序已开工，工单数量已锁定</text>
        <view v-for="link in item.supply_links || []" :key="link.id" class="order"><view>
          <text class="product">{{ link.component_name }} · {{ link.source_request_no || warehouseLabel(link.source_warehouse_name) }} → {{ link.consumer_request_no }}</text>
          <text class="hint">预订 {{ link.required }} {{ customerUnit(link.unit) }} · 实际交付 {{ link.converted }} {{ customerUnit(link.unit) }}</text>
          <text v-if="link.shortfall" class="hint">缺 {{ link.shortfall }} {{ customerUnit(link.unit) }}，{{ link.replenishment_plans?.length ? '已关联补产' : '待工厂处理' }}</text>
          <text v-for="plan in link.replenishment_plans || []" :key="plan.plan_no" class="hint">补产单 {{ plan.plan_no }} · {{ planStatusLabel(plan.status) }}</text>
        </view></view>
        <view v-for="order in item.related_orders || []" :key="order.order_id" class="order" @tap="openOrder(order.order_no)"><view><text class="product">{{ order.order_no }}</text><text class="hint">预订 {{ order.reserved_qty }} {{ customerUnit(item.inventory_unit) }} · 已转库存 {{ order.converted_qty }} {{ customerUnit(item.inventory_unit) }} · 缺口 {{ order.shortfall_qty }} {{ customerUnit(item.inventory_unit) }}</text></view><text>查看 ›</text></view>
      </view>
    </template>
    <view class="pull-up-brand-footer-anchor"><PullUpBrandFooter :revealed="pullUpBrandRevealed" /></view>
  </view>
</template>

<style scoped>
.material-reservation{grid-column:1/-1}
.roast-result{font-size:26rpx}.roast-line{display:flex;flex-direction:column;gap:8rpx;padding-top:16rpx;border-top:1rpx solid #e5e9e5}
.return-list{display:inline-block;float:right;margin:0;padding:0 14rpx;background:transparent;color:inherit;font-size:24rpx;line-height:1.5}.return-list::after{border:0}
.submitted{color:#278456;font-size:33rpx;font-weight:700;padding:20rpx}
.page{min-height:100vh;padding:26rpx;box-sizing:border-box;background:#f5f1eb;color:#2b2118}.hero,.timeline,.metrics,.card,.state-card,.notice{padding:26rpx;margin-bottom:20rpx;border:1rpx solid #e6ded3;border-radius:20rpx;background:#fff}.hero,.card-head,.order{display:flex;justify-content:space-between;gap:18rpx}.hero>view{display:flex;flex-direction:column;gap:8rpx}.eyebrow,.hint,.metrics text{color:#82776d;font-size:22rpx}.title{font-size:36rpx;font-weight:900}.status{align-self:flex-start;padding:8rpx 16rpx;border-radius:999rpx;background:#e8f2eb;color:#245c40;font-weight:850}.timeline{display:grid;grid-template-columns:repeat(4,1fr);gap:4rpx}.timeline-step{display:flex;flex-direction:column;align-items:center;text-align:center;gap:10rpx}.timeline-step>view:last-child{display:flex;flex-direction:column;gap:5rpx}.dot{width:22rpx;height:22rpx;border-radius:50%;background:#d5cec5}.timeline-step.done .dot,.timeline-step.current .dot{background:#9a6938}.timeline-step.current .step-label{color:#9a6938}.step-label{font-size:22rpx;font-weight:850}.metrics{display:grid;grid-template-columns:repeat(4,1fr);gap:10rpx}.metrics view{display:flex;flex-direction:column;gap:8rpx;text-align:center}.metrics strong{font-size:32rpx}.notice{color:#315c44;background:#eef7f1}.notice.warning,.error{color:#a34432;background:#fff2ee}.continue-order{min-height:82rpx;margin:0 0 20rpx;border-radius:14rpx;background:#2b2118;color:#fff;font-size:26rpx;font-weight:850}.card{display:flex;flex-direction:column;gap:14rpx}.product{font-size:28rpx;font-weight:900}.line-grid{display:grid;grid-template-columns:1fr 1fr;gap:14rpx;font-size:23rpx}.order{align-items:center;padding:18rpx;border-radius:14rpx;background:#f8f5f0}.order>view{display:flex;flex-direction:column;gap:6rpx}.state-card{display:flex;flex-direction:column;gap:16rpx}
</style>
