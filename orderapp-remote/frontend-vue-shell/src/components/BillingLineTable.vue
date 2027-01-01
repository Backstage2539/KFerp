<template>
  <div class="billing-lines">
    <div v-if="mode === 'unbilled' && (expandable.length || $slots.totals)" class="order-tools">
      <slot name="totals" />
      <div v-if="expandable.length" class="expand-actions" role="group" aria-label="本页费用明细">
        <button type="button" :disabled="loading || expanded.size === expandable.length" @click="expandable.forEach(row => expanded.add(row))">
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 7 5-5 5 5M5 13l5 5 5-5"/></svg>全部展开
        </button>
        <button type="button" :disabled="loading || !expanded.size" @click="expanded.clear()">
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 3 5 5 5-5M5 17l5-5 5 5"/></svg>全部收起
        </button>
      </div>
    </div>
    <table class="billing-table" :class="{ 'fee-table': mode !== 'preview', 'unbilled-table': mode === 'unbilled', 'issued-table': mode === 'issued' }" aria-label="账单费用明细">
      <thead>
        <tr>
          <th v-if="$slots.select" class="selection"><label v-if="$slots['select-all']"><slot name="select-all" /><span>全选本页履约费用</span></label></th>
          <th>订单日期</th>
          <template v-if="mode === 'issued'"><th>费用类型</th><th>单号</th></template>
          <th v-else :colspan="mode === 'preview' ? 3 : 2">订单号 / 费用项目</th>
          <template v-if="mode === 'issued'">
            <th class="amount">出账金额</th><th class="amount">{{ issuedReceivedLabel }}</th><th class="amount">{{ issuedDueLabel }}</th>
          </template>
          <template v-else-if="mode === 'unbilled'">
            <th class="amount">应收</th><th class="amount">已收</th><th class="amount">未收</th><th>{{ canBill ? '状态 / 操作' : '确认状态' }}</th>
          </template>
          <template v-else>
            <th class="amount">应收</th><th class="amount">出账前已收</th><th class="amount">本次出账</th>
          </template>
          <th v-if="mode !== 'preview'" class="disclosure">明细</th>
        </tr>
      </thead>
      <tbody v-for="(line, index) in displayLines" :key="line.id || `${line.charge_type}-${line.source_type}-${line.source_id}`">
        <tr class="line-summary" :class="{ 'order-summary': line.orderItems }" @click="onSummaryClick($event, line)">
          <td v-if="$slots.select" class="selection">
            <input v-if="line.orderItems && selected" type="checkbox" :aria-label="'选择' + line.source_no"
              :disabled="!line.orderItems.some(isSelectableBillingRow)" :checked="selections.get(line).checked"
              :indeterminate="selections.get(line).indeterminate" @change="$emit('select-order', line.orderItems, $event.target.checked)" />
            <slot v-else-if="!line.orderItems || !canBill" name="select" :line="line" />
          </td>
          <td data-label="订单日期">{{ line.occurred_at || '未记录' }}</td>
          <td v-if="line.orderItems" class="source order-number" :colspan="mode === 'preview' ? 3 : 2">
            <div>
              <button v-if="mode === 'unbilled'" type="button" :aria-label="'查看原订单 ' + line.source_no"
                @click="$emit('open-order', { id: line.order_id })">{{ line.source_no }}</button>
              <strong v-else>{{ line.source_no }}</strong>
              <span v-if="selections.get(line)?.indeterminate" class="fee-count partial">已选 {{ selections.get(line).count }}/{{ line.orderItems.length }}</span>
              <span v-else class="fee-count">{{ line.orderItems.length }} 项</span>
            </div>
            <small v-if="links.requests.has(index)" class="related-orders">
              代加工
              <template v-for="number in links.requests.get(index)" :key="number">
                <button v-if="links.processing.has(number)" type="button" :aria-label="'定位本页代加工单 ' + number"
                  @click="showRelated(links.processing.get(number))">{{ number }}</button>
                <span v-else>{{ number }}</span>
              </template>
            </small>
            <small v-if="mode === 'unbilled' && !expanded.has(line)">{{ feeNames(line) }}</small>
          </td>
          <td v-if="!line.orderItems" data-label="费用类型" class="charge">
            <template v-if="line.processing_items?.length">
              <template v-if="line.processing_outputs?.length">
                <div class="finished-output" v-for="output in finishedOutputs(line)" :key="output.work_order_id">{{ processingOutputLabel(output) }}</div>
              </template>
              <template v-else>{{ productLabel(line) }}</template>
              <small class="stage-trail">{{ stageTrail(line) }}</small>
            </template>
            <template v-else>{{ chargeTypeLabel(line.charge_type) }}</template>
            <small v-if="line.processing_items?.length && line.processing_items.some(row=>row.processing.updated)">费用已更新</small>
            <small v-else-if="mode === 'unbilled' && line.service_fee">{{ businessLabel(line.service_fee.mode) }} · {{ serviceFeeSummary(line.service_fee) }}</small>
            <small v-else-if="mode !== 'preview' && !line.processing_items?.length && line.description && line.description !== chargeTypeLabel(line.charge_type)">
              <template v-if="line.processing?.operation_name && line.processing.operation_name !== line.description">{{ line.processing.operation_name }} · </template>{{ line.description }}
            </small>
            <small v-if="mode === 'issued' && line.charge_type === 'order_goods' && line.detail?.delivery_mode === 'customer_stock' && !line.description?.includes('购货留厂')">购货留厂</small>
          </td>
          <td v-if="!line.orderItems" data-label="单号" class="source">
            <button v-if="mode === 'unbilled' && line.charge_type === 'purchase_processing' && !financeOnly" type="button" @click="$emit('open-processing', { id: line.order_id, order_no: line.source_no })">{{ line.source_no }}</button>
            <button v-else-if="linkedOrder(line)" type="button" @click="$emit('open-order', { id: linkedOrder(line) })">{{ sourceNumber(line) }}</button>
            <span v-else>{{ sourceNumber(line) }}</span>
            <small v-if="line.processing_items?.length && links.orders.has(line.source_no)" class="related-orders">
              本页代发
              <button v-for="position in links.orders.get(line.source_no).slice(0, expanded.has(line) ? undefined : 1)"
                :key="position" type="button" :aria-label="'定位本页代发单 ' + displayLines[position].source_no"
                @click="showRelated([position])">{{ displayLines[position].source_no }}</button>
              <span v-if="!expanded.has(line) && links.orders.get(line.source_no).length > 1">等 {{ links.orders.get(line.source_no).length }} 单</span>
            </small>
            <small v-if="showBillSource && line.source_settlement_no">来源 {{ line.source_settlement_no }}</small>
            <small v-if="mode === 'unbilled' && !line.processing_items?.length && line.processing?.work_order_no && line.processing.work_order_no !== sourceNumber(line)">{{ line.processing.work_order_no }}</small>
          </td>
          <td v-if="mode === 'preview' && !line.orderItems" data-label="费用名称" class="description" :class="{ redundant: !line.description || line.description === chargeTypeLabel(line.charge_type) }">{{ line.description || chargeTypeLabel(line.charge_type) }}</td>
          <template v-if="mode === 'unbilled'">
            <td data-label="应收" class="amount">{{ isProcessing(line) ? processingFeeAmount(line) : moneyFromCents(line.receivable_cents) }}
              <small v-if="line.processing_items?.some(row=>row.outside_filter)">整单 ¥{{ moneyFromCents(line.processing_total_cents) }}</small>
            </td>
            <td data-label="已收" class="amount">{{ isProcessing(line) ? '—' : moneyFromCents(line.received_cents) }}</td>
            <td data-label="未收" class="amount" :class="{ balance: !isProcessing(line) }">{{ isProcessing(line) ? '—' : moneyFromCents(line.due_cents) }}</td>
            <td :data-label="canBill ? '状态 / 操作' : '确认状态'" class="status">
              <button class="preview-work" type="button" v-if="canBill && line.processing_items?.length" @click="$emit('preview-work',processingWorks(line))">{{ line.confirmation_status === 'needs_review' ? '核价出账' : '预览出账' }}</button>
              <span v-else :class="line.confirmation_status">{{ confirmationLabel(line.confirmation_status) }}</span></td>
          </template>
          <template v-else-if="mode === 'issued'">
            <td data-label="出账金额" class="amount">
              {{ moneyFromCents(line.amount_cents) }}
              <small v-if="line.adjustment_cents > 0" class="credit">已冲减 ¥{{ moneyFromCents(line.adjustment_cents) }}</small>
            </td>
            <td :data-label="issuedReceivedLabel" class="amount">{{ moneyFromCents(line.received_cents) }}</td>
            <td :data-label="issuedDueLabel" class="amount balance">{{ moneyFromCents(line.due_cents) }}</td>
          </template>
          <template v-else>
            <td data-label="应收" class="amount">{{ moneyFromCents(line.receivable_cents) }}</td>
            <td data-label="出账前已收" class="amount">{{ moneyFromCents(line.issued_received_cents ?? line.received_cents) }}</td>
            <td data-label="本次出账" class="amount balance">{{ moneyFromCents(line.amount_cents) }}</td>
          </template>
          <td v-if="mode !== 'preview'" class="disclosure">
            <button v-if="canExpand(line)" type="button" :id="`${detailId}-toggle-${index}`"
              :aria-expanded="expanded.has(line)" :aria-controls="expanded.has(line) ? `${detailId}-${index}` : undefined"
              :aria-label="`${expanded.has(line) ? '收起' : '展开'}${sourceNumber(line)} ${line.orderItems ? '费用' : line.description || chargeTypeLabel(line.charge_type)}明细`"
              @click="toggleDetail(line)">{{ expanded.has(line) ? '收起' : '展开' }}</button>
          </td>
        </tr>
        <template v-if="line.orderItems && (mode === 'preview' || expanded.has(line))">
          <tr v-for="(fee, i) in line.orderItems" :key="fee.id || i" class="order-fee"
              :id="i === 0 ? `${detailId}-${index}` : undefined">
            <td :colspan="mode === 'preview' || $slots.select ? 4 : 3" class="fee-name">
              <div class="fee-entry">
                <slot v-if="selected" name="select" :line="fee" :order-number="line.source_no" />
                <div>
                  <strong>{{ chargeTypeLabel(fee.charge_type) }}</strong>
                  <template v-if="line.detail?.fulfillment_mode !== 'stock'">
                    <span v-if="fee.charge_type === 'shipping'">运单号 {{ fee.source_no || '未记录' }}</span>
                    <span v-if="fee.description && fee.description !== chargeTypeLabel(fee.charge_type)">{{ fee.description }}</span>
                    <BillingServiceFeeBasis v-if="serviceFee(fee)" :mode="mode" :line="fee" :fee="serviceFee(fee)" />
                    <span v-else-if="mode === 'unbilled' && fee.charge_type === 'direct_ship_service'">原单未记录计费依据，请核对</span>
                    <span v-if="mode === 'preview' && fee.adjustment_cents">订单处理调整 ¥{{ moneyFromCents(-fee.adjustment_cents) }}</span>
                  </template>
                </div>
              </div>
            </td>
            <td data-label="应收" class="amount">{{ moneyFromCents(fee.receivable_cents) }}</td>
            <template v-if="mode === 'unbilled'">
              <td data-label="已收" class="amount">{{ moneyFromCents(fee.received_cents) }}</td>
              <td data-label="未收" class="amount balance">{{ moneyFromCents(fee.due_cents) }}</td>
              <td class="status"><span :class="fee.confirmation_status">{{ confirmationLabel(fee.confirmation_status) }}</span></td>
              <td class="disclosure"></td>
            </template>
            <template v-else>
              <td data-label="出账前已收" class="amount">{{ moneyFromCents(fee.issued_received_cents ?? fee.received_cents) }}</td>
              <td data-label="本次出账" class="amount balance">{{ moneyFromCents(fee.amount_cents) }}</td>
            </template>
          </tr>
        </template>
        <tr v-if="(mode === 'preview' || expanded.has(line)) && (!line.orderItems || line.detail)"
            :id="line.orderItems ? undefined : `${detailId}-${index}`" class="line-detail" :class="{ 'order-detail': line.orderItems }">
          <td v-if="line.detail?.fulfillment_mode === 'stock'" :colspan="detailColumns($slots.select)">
            <div>收货地址：{{ line.detail.receiver_address || '未记录' }}</div>
            <div class="order-cargo">
              <strong>订单货物</strong>
              <span v-if="!line.detail.cargo?.length && !line.detail.items?.length">未记录</span>
              <div v-for="(item, i) in dispatchCargo(line.detail)" :key="i" class="product">
                <span>{{ item.name || '未记录' }}</span>
                <span v-if="!item.spec || !item.name?.includes(item.spec)">{{ item.spec || '规格未记录' }}</span>
              </div>
            </div>
            <div v-if="mode === 'unbilled' && line.processing_sources?.length" class="order-cargo">
              <strong>实际出库来源</strong>
              <div v-for="(source, i) in line.processing_sources" :key="i" class="product dispatch-batch">
                <strong>{{ source.request_no ? '代加工 ' + source.request_no : '未追溯到代加工单' }}</strong>
                <span>{{ processingOutputLabel({ ...source, spec_name: source.spec }) }}</span>
                <span v-if="source.batch_no">生产子单 {{ source.batch_no }}</span>
                <span v-if="source.batch_code">库存批次 {{ source.batch_code }}</span>
                <span v-if="source.tracking_no">运单号 {{ source.tracking_no }}</span>
              </div>
            </div>
          </td>
          <td v-else :colspan="detailColumns($slots.select)">
            <div v-if="mode === 'issued'" class="fee-basis">
              <span>{{ line.adjustment_cents ? '调整后应收' : '应收' }} ¥{{ moneyFromCents(line.receivable_cents) }}</span>
              <span>出账前已收 ¥{{ moneyFromCents(line.issued_received_cents) }}</span>
              <strong v-if="line.adjustment_cents > 0 && line.source_type === 'order'">货款已冲减 ¥{{ moneyFromCents(line.adjustment_cents) }}</strong>
            </div>
            <ProcessingStageList v-if="mode === 'unbilled' && line.processing_items?.length" :group="line" :can-write="canBill"
              @edit="$emit('edit-work',$event)" @preview="$emit('preview-work',$event)" />
            <div v-else-if="mode === 'unbilled' && line.processing" class="fee-basis">
              <strong>{{ line.processing.product_name || line.description }}</strong>
              <span>工单 {{ line.processing.work_order_no }}</span>
              <span v-if="line.processing.batch_no">批次 {{ line.processing.batch_no }}</span>
              <span v-if="line.processing.operation_name">工序 {{ line.processing.operation_name }}</span>
              <span v-if="line.processing.version_no">费用模板 V{{ line.processing.version_no }}</span>
              <template v-if="line.confirmation_status !== 'needs_review'">
                <span v-if="line.processing.basis">{{ basisLabel(line.processing.basis) }}</span>
                <span>计费数量 {{ line.processing.base_quantity }} {{ line.processing.billing_unit }}</span>
                <span v-if="line.processing.basis === 'factory_material_actual_cost'">倍率 {{ line.processing.unit_price }}</span>
                <span v-else>单价 ¥{{ line.processing.unit_price }}</span>
              </template>
            </div>
            <BillingServiceFeeBasis v-if="!line.orderItems && serviceFee(line)" :mode="mode" :line="line" :fee="serviceFee(line)">
              <span v-if="mode === 'unbilled' && line.description && line.description !== chargeTypeLabel(line.charge_type)">{{ line.description }}</span>
            </BillingServiceFeeBasis>
            <div v-else-if="!line.orderItems && mode === 'unbilled' && line.charge_type === 'direct_ship_service'" class="fee-basis">原单未记录计费依据，请核对</div>
            <div v-if="mode === 'preview' || line.detail?.order_id || (mode === 'issued' && (line.source_type === 'order' || line.detail?.order_no || line.detail?.shipments?.length))" class="order-info">
              <div v-if="!line.orderItems"><span>订单：</span>{{ line.detail?.order_no || (line.source_type === 'order' && line.source_no) || '未记录' }}</div>
              <div><span>收货地址：</span>{{ line.detail?.receiver_address || '未记录' }}</div>
              <div class="shipments">
                <div v-for="(shipment, index) in line.detail?.shipments" :key="index">
                  <div><span>发货时间：</span>{{ shipment.shipped_at || '未记录' }}</div>
                  <div><span>运单号：</span>{{ shipment.tracking_no || '未记录' }}</div>
                  <div><span>寄件重量：</span>{{ shipment.settlement_weight_kg ? `${shipment.settlement_weight_kg} kg` : '未记录' }}</div>
                </div>
                <div v-if="!line.detail?.shipments?.length">
                  <div><span>发货时间：</span>{{ line.detail?.delivery_mode === 'customer_stock' ? '—' : '未记录' }}</div>
                  <template v-if="['shipping', 'direct_ship_service'].includes(line.charge_type)">
                    <div><span>运单号：</span>未记录</div>
                    <div><span>寄件重量：</span>未记录</div>
                  </template>
                </div>
              </div>
            </div>
            <div v-if="mode === 'issued' && line.detail?.information_source === '原单当前信息'">历史账单缺少明细，以上为原单当前信息。</div>
            <div v-else-if="mode === 'issued' && line.detail?.receiver_address_source === '订单当前收货地址' && line.detail?.delivery_mode !== 'customer_stock'">历史账单未保存地址，此处显示原单当前地址。</div>
            <div v-if="line.detail?.cargo?.length" class="order-cargo">
              <strong>订单货物</strong>
              <span v-if="line.detail.cargo_source === '原单当前信息'">（原单当前信息）</span>
              <div v-for="(item, i) in line.detail.cargo" :key="i" class="product">
                <span>{{ item.name || '未记录' }}</span>
                <span v-if="!item.spec || !item.name?.includes(item.spec)">{{ item.spec || '规格未记录' }}</span>
                <span>{{ item.quantity || '数量未记录' }}{{ item.unit }}</span>
              </div>
            </div>
            <div v-else-if="mode === 'issued' && line.detail?.order_id && ['shipping', 'direct_ship_service'].includes(line.charge_type)" class="order-cargo">订单货物未记录</div>
            <div v-for="(item, index) in line.detail?.items" :key="index" class="product">
              <span>商品：{{ item.item_name || '未记录' }}</span><span>规格：{{ item.spec || '未记录' }}</span><span>数量：{{ item.qty || '未记录' }}{{ item.unit }}</span>
              <span>单价：{{ item.unit_price || '未记录' }}</span><span>金额：{{ item.line_total || '未记录' }}</span>
            </div>
            <div v-if="line.detail && ['order_goods', 'product'].includes(line.charge_type)">
              订单优惠：¥{{ moneyFromCents(line.detail.discount_cents) }}<span v-if="!line.detail.items?.length"> · 商品明细：未记录</span>
            </div>
            <div v-if="line.detail?.other_fee_cents">其他费用 ¥{{ moneyFromCents(line.detail.other_fee_cents) }}{{ line.detail.other_fee_note ? '（' + line.detail.other_fee_note + '）' : '' }}</div>
            <div v-if="mode === 'preview' && line.adjustment_cents">订单处理调整 ¥{{ moneyFromCents(-line.adjustment_cents) }}</div>
            <div v-if="mode === 'issued' && line.source_type === 'customer_fee_item' && line.adjustment_cents">
              费用冲减 ¥{{ moneyFromCents(line.adjustment_cents) }} · 原收款 ¥{{ moneyFromCents(line.cash_received_cents) }} · 资金已处置 ¥{{ moneyFromCents(line.settled_out_cents) }}。原出账和收款凭据保留。
            </div>
          </td>
        </tr>
      </tbody>
      <tbody v-if="mode === 'unbilled' && !loading && !lines.length"><tr><td :colspan="$slots.select ? 9 : 8">没有符合条件的未出账费用</td></tr></tbody>
    </table>
  </div>
</template>

<script setup>
import BillingServiceFeeBasis from './BillingServiceFeeBasis.vue'
import ProcessingStageList from './ProcessingStageList.vue'
import { finishedOutputs, processingOutputLabel, processingWorks, productLabel, stageTrail } from '../lib/processing-fee-groups.js'
import { computed, nextTick, reactive, useId, watch } from 'vue'
import { shouldToggleOrderRow } from '../lib/order-list-inline.js'
import { basisLabel } from '../lib/processing-fee-basis.js'
import { groupBillingOrderLines, isSelectableBillingRow, moneyFromCents, pageSelectionState } from '../lib/customer-billing.js'
import { fulfillmentBusinessLabel as businessLabel } from '../lib/fulfillment-operations.js'

const props = defineProps({
  mode: { type: String, required: true },
  showBillSource: Boolean,
  mergedSource: Boolean,
  lines: { type: Array, default: () => [] },
  chargeTypeLabel: { type: Function, required: true },
  loading: Boolean,
  canBill: Boolean,
  financeOnly: Boolean,
  selected: Map,
})
defineEmits(['select-order', 'open-order', 'open-processing','preview-work','edit-work'])

const issuedReceivedLabel = computed(() => props.mergedSource ? '合并时已收' : '出账后已收')
const issuedDueLabel = computed(() => props.mergedSource ? '合并时未收' : '当前未收')
const displayLines = computed(() => props.mode === 'issued' ? props.lines : groupBillingOrderLines(props.lines))
// A PJ may have separate rows for priced work and work awaiting review.
// Keep off-page numbers visible without inferring a target from product names.
const links = computed(() => {
  const requests = new Map(), processing = new Map(), orders = new Map()
  if (props.mode === 'unbilled') displayLines.value.forEach((line, index) => {
    if (line.processing_items?.length && line.source_no) {
      if (!processing.has(line.source_no)) processing.set(line.source_no, [])
      processing.get(line.source_no).push(index)
    }
    if (!line.orderItems || !line.processing_sources?.length) return
    const numbers = new Set(line.processing_sources.map(source => source.request_no).filter(Boolean))
    if (numbers.size) requests.set(index, numbers)
    for (const number of numbers) {
      if (!orders.has(number)) orders.set(number, [])
      orders.get(number).push(index)
    }
  })
  return { requests, processing, orders }
})
const expandable = computed(() => displayLines.value.filter(canExpand))
const selections = computed(() => {
  const states = new Map()
  if (props.selected) {
    for (const line of displayLines.value) {
      if (!line.orderItems) continue
      const state = pageSelectionState(line.orderItems, props.selected)
      const count = line.orderItems.filter(row => props.selected.has(String(row.id))).length
      states.set(line, { ...state, count })
    }
  }
  return states
})

function detailColumns(select) {
  return props.mode === 'unbilled' ? (select ? 9 : 8) : 7
}

function dispatchCargo(detail) {
  if (detail.cargo?.length) return detail.cargo
  return detail.items?.map(item => ({ name: item.item_name, spec: item.spec }))
}

function feeNames(line) {
  const names = line.orderItems.map(row => {
    const label = props.chargeTypeLabel(row.charge_type)
    if (row.charge_type === 'shipping' && row.source_no) return label + ' ' + row.source_no
    if (row.service_fee && row.service_fee.pricing_source !== 'current') return label + '（' + serviceFeeSummary(row.service_fee) + '）'
    return label
  })
  return [...new Set(names)].join(' · ')
}

function canExpand(line) {
  return props.mode === 'issued' || line.orderItems || line.detail?.order_id || line.processing_items?.length || line.processing || line.service_fee
}

function onSummaryClick(event, line) {
  if (props.mode === 'unbilled' && line.orderItems && shouldToggleOrderRow(event, window.getSelection()?.toString())) toggleDetail(line)
}

const detailId = useId()
const expanded = reactive(new Set())
watch(() => props.lines, lines => {
  if (props.mode !== 'issued') return expanded.clear()
  // Keep open details attached to the same charge when the display order changes.
  const current = new Set(lines)
  for (const line of expanded) if (!current.has(line)) expanded.delete(line)
})

function toggleDetail(line) {
  if (expanded.has(line)) expanded.delete(line)
  else expanded.add(line)
}

async function showRelated(positions) {
  const page = displayLines.value
  for (const index of positions) expanded.add(page[index])
  await nextTick()
  if (page !== displayLines.value) return
  const toggle = document.getElementById(`${detailId}-toggle-${positions[0]}`)
  toggle?.focus({ preventScroll: true })
  toggle?.closest('tr')?.scrollIntoView?.({ block: 'nearest' })
}

function serviceFee(line) {
  if (line.charge_type !== 'direct_ship_service') return null
  return props.mode === 'unbilled' ? line.service_fee : line.detail?.service_fee
}

function serviceFeeSummary(fee) {
  if (fee.pricing_source === 'manual') return '人工调整'
  if (fee.pricing_source === 'current') return '每单固定费'
  return fee.per_package_fee_cents ? fee.package_qty + ' 份 · 待核对' : '待核对'
}

function isProcessing(row) {
  return row.charge_type === 'purchase_processing' || row.charge_type === 'processing_work'
}

function linkedOrder(line) {
  if (props.mode === 'preview') return null
  if (props.mode === 'issued' && line.detail?.order_id) return line.detail.order_id
  return line.source_type === 'order' ? line.source_id : null
}

function sourceNumber(line) {
  if (line.processing) return line.source_no || line.processing.work_order_no || '未记录'
  if (line.charge_type === 'shipping') return line.source_no || '未记录'
  if (props.mode === 'issued' && linkedOrder(line)) return line.detail?.order_no || line.source_no || '未记录'
  return line.source_no || (props.mode === 'unbilled' ? `${businessLabel(line.source_type)} #${line.source_id}` : line.source_id)
}

function processingFeeAmount(row) {
  if (row.confirmation_status === 'needs_review') return '—'
  const amount = '¥' + moneyFromCents(row.display_amount_cents)
  if (row.confirmation_status === 'pending_billing') return amount
  if (row.confirmation_status === 'partially_billed') return '原行预计 ' + amount
  return '预计 ' + amount
}

function confirmationLabel(value) {
  if (value === 'mixed') return '多种状态'
  if (value === 'needs_review') return '待核价'
  if (value === 'awaiting_completion') return '待完工'
  if (value === 'partially_billed') return '部分已出账，余量待完工'
  if (value === 'confirmed') return '已确认'
  if (value === 'pending_confirmation') return '待确认'
  if (value === 'pending_billing') return '待出账'
  return businessLabel(value)
}

</script>

<style scoped>
.preview-work {font:inherit;font-size:13px;white-space:nowrap;cursor:pointer;border:1px solid #bedccc;background:#f4faf7;color:#125a40;border-radius:6px;padding:5px 8px}
.preview-work:hover {background:#dcefe6}
.unbilled-table .charge .stage-trail {color:#2c7357;margin-top:3px}
.billing-lines {
  container: bill / inline-size;
  min-width: 0;
  font-variant-numeric: tabular-nums;
}
.billing-table {
  width: 100%;
  border-spacing: 0;
  color: #182b34;
  font-size: 15px;
  line-height: 1.55;
  text-align: left;
}
th, td {
  padding: 10px 8px;
  white-space: normal;
  overflow-wrap: anywhere;
}
th {
  background: #f1f5f5;
  font-size: 14px;
  font-weight: 600;
  color: #475967;
  white-space: nowrap;
}
.selection { width: 20px; }
.selection span { display: none; }
.selection :slotted(input) { width: 17px; height: 17px; margin: 0; vertical-align: middle; }
.line-summary { background: #fff; }
.source button {
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  text-align: inherit;
  color: #176742;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.source button:hover { text-decoration: underline; }
.amount { text-align: right; }
.balance { font-weight: 650; color: #176742; }
.line-detail { background: #f5f9f7; }
.line-detail td, .line-summary:last-child td { border-bottom: 1px solid #cadbd3; }
.order-info { display: grid; grid-template-columns: 1fr 1.5fr 1fr; gap: 16px; }
.order-info span { color: #485f55; }
.shipments > div + div { border-top: 1px solid #d7e2dd; padding-top: 6px; margin-top: 6px; }
.product { display: flex; flex-wrap: wrap; gap: 2px 16px; margin: 6px 0; }

.order-cargo { margin-top: 8px; border-top: 1px solid #d7e2dd; padding-top: 8px; }
.order-cargo strong { color: #204d3c; }
.order-cargo .product { border: none; padding: 0; margin: 3px 0 0; }

.fee-table { font-size: 14px; }
.fee-table th {
  background: #254c42;
  color: #fff;
  font-size: 13px;
  padding: 9px 10px;
}
.fee-table th:first-child { border-radius: 7px 0 0 0; }
.fee-table th:last-child { border-radius: 0 7px 0 0; }
.fee-table .line-summary td {
  padding: 10px;
  vertical-align: middle;
  border-bottom: 1px solid #e0e7e5;
}
.fee-table .line-summary:hover { background: #f6f9f8; }
.fee-table .line-summary:not(:last-child) { background: #edf6f0; }
.fee-table .charge { font-weight: 600; }
.finished-output { word-break: keep-all; overflow-wrap: anywhere; text-wrap: balance; }
.issued-table .credit { color: #95501b; font-size: 12px; }
.fee-table small {
  display: block;
  color: #5e6f78;
  font-weight: 400;
  font-size: 13px;
}
.fee-table .status span { font-size: 13px; color: #526574; }
.fee-table .status .pending_billing { color: #176742; }
.fee-table .status :is(.needs_review, .pending_confirmation) { color: #9a510a; }
.disclosure { text-align: center; width: 54px; }
.disclosure button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px;
  background: transparent;
  color: #176742;
  font: inherit;
  font-size: 13px;
  white-space: nowrap;
  border: none;
  cursor: pointer;
}
.disclosure button::after {
  content: '';
  width: 6px;
  height: 6px;
  border: solid currentColor;
  border-width: 0 1.5px 1.5px 0;
  transform: translateY(-2px) rotate(45deg);
}
.disclosure button[aria-expanded=true]::after { transform: translateY(2px) rotate(225deg); }
.disclosure button:hover { text-decoration: underline; }
.fee-table .line-detail td {
  border-left: 3px solid #6b9a83;
  padding: 12px 20px;
  color: #425660;
  font-size: 13px;
  line-height: 1.7;
}
.fee-basis { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 16px; }
.fee-basis strong { color: #204d3c; }
.fee-basis + .order-info { border-top: 1px solid #d7e2dd; margin-top: 8px; padding-top: 8px; }

@container bill (width > 950px) {
  .fee-table td:is(.amount, [data-label="订单日期"]) { white-space: nowrap; }
  .fee-table .source { min-width: 154px; max-width: 260px; }
  .fee-table .charge { max-width: 245px; }
}
@container bill (max-width: 950px) {
  table, thead, tbody, tr, td { display: block; }
  th:not(.selection) { display: none; }
  .selection { width: auto; }
  th.selection { display: block; background: transparent; padding: 0 0 8px; }
  .selection label { display: flex; gap: 8px; align-items: center; }
  .selection span { display: inline; }
  tbody { border: 1px solid #d5e1dc; border-radius: 8px; overflow: hidden; }
  tbody + tbody { margin-top: 16px; }
  td { padding: 0; }
  .line-summary {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 8px;
    padding: 12px;
    align-items: start;
  }
  .line-summary td { font-size: 16px; }
  .line-summary .selection { grid-column: span 1; }
  .line-summary td[data-label="订单日期"] { grid-column: span 3; }
  .line-summary td[data-label="费用类型"] { grid-column: span 2; }
  .line-summary .amount { grid-column: span 2; }
  .line-summary td[data-label]::before {
    content: attr(data-label);
    display: block;
    font-size: 14px;
    font-weight: 400;
    color: #526574;
  }
  .source, .description, .status { grid-column: 1 / -1; }
  .line-summary td:is(.source, .description, .status)::before { display: inline; margin-right: 10px; }
  .description.redundant { display: none; }
  .amount { text-align: left; }
  .line-detail td { padding: 12px; font-size: 16px; }
  .line-detail td, .line-summary:last-child td { border: 0; }
  .order-info { grid-template-columns: 1fr; gap: 4px; }
  .shipments > div > div + div { margin-top: 4px; }
  .product { border-top: 1px solid #d7e2dd; padding-top: 8px; }
  .fee-table th.selection { background: transparent; color: #334c44; padding: 0 0 8px; }
  .fee-table .line-summary { align-items: center; }
  .fee-table .line-summary td { border: none; padding: 0; font-size: 15px; }
  .fee-table .line-summary td[data-label="订单日期"] { grid-column: span 2; }
  .fee-table .line-summary .charge { grid-column: span 3; }
  .fee-table .line-summary .status { grid-column: span 4; }
  .fee-table .line-summary .disclosure { grid-column: span 2; width: auto; text-align: right; }
  .issued-table .line-summary td[data-label="订单日期"], .issued-table .line-summary .charge { grid-column: span 3; }
  .issued-table .line-summary .source { grid-column: span 4; }
  .issued-table .line-summary .amount { order: 1; }
  .fee-table .line-summary td[data-label]::before { font-size: 12px; }
  .fee-table .line-summary td.amount { padding-top: 6px; border-top: 1px solid #e1e8e4; }
  .fee-table .line-detail td { padding: 12px; font-size: 14px; }
  .fee-basis { display: grid; }
}
@container bill (max-width: 390px) {
  .unbilled-table .line-summary td[data-label="订单日期"] { grid-column: span 5; }
  .unbilled-table .line-summary .charge { grid-column: 1 / -1; }
  .unbilled-table .line-summary .charge::before { display: inline; margin-right: 10px; }
}
@container bill (max-width: 290px) {
  .billing-table:not(.issued-table) .line-summary .amount { grid-column: span 3; }
  .issued-table .line-summary td.amount { font-size: 14px; }
}

.order-tools, .expand-actions, .order-number > div, .fee-entry {
  display: flex; align-items: center; gap: 8px;
}
.order-tools { flex-wrap: wrap; gap: 12px; margin-bottom: 12px; }
.expand-actions { margin-left: auto; }
.expand-actions button {
  display: inline-flex; align-items: center; justify-content: center;
  gap: 6px; min-height: 33px; padding: 6px 11px;
  background: white; border: 1px solid #b8d2c4; border-radius: 6px;
  font: inherit; font-size: 13px; color: #106b43; cursor: pointer;
}
.expand-actions button:disabled { opacity: .48; cursor: default; }
.expand-actions button:not(:disabled):hover { background: #eef8f3; }
.expand-actions svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.65; stroke-linecap: round; stroke-linejoin: round; }
.unbilled-table .order-summary { cursor: pointer; }
.unbilled-table .order-summary:not(:last-child) { box-shadow: inset 3px 0 #106b43; }
.unbilled-table th { color: #526574; background: #f1f5f4; }
.order-number > div { flex-wrap: wrap; gap: 3px 9px; }
.order-number button { font-weight: 600; font-size: 15px; }
.order-number small { margin-top: 2px; }
.unbilled-table .related-orders {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 7px;
  align-items: baseline;
}
.related-orders button { font-size: inherit; font-weight: 550; text-decoration: underline dotted; text-underline-offset: 3px; }
.dispatch-batch span { text-wrap: pretty; }
.order-cargo .dispatch-batch + .dispatch-batch { border-top: 1px dashed #d7e2dd; padding-top: 5px; margin-top: 5px; }
.fee-count { font-size: 12px; border-radius: 4px; background: #f1f5f4; color: #586e77; padding: 1px 6px; }
.fee-count.partial, .order-summary:not(:last-child) .fee-count { background: #dcefe5; color: #106b43; }
.order-summary .balance { font-size: 16px; }
.billing-lines input[type=checkbox], .billing-lines :slotted(input[type=checkbox]) { accent-color: #106b43; cursor: pointer; }
.selection input, .fee-entry :slotted(input) { flex: none; width: 17px; height: 17px; vertical-align: middle; margin: 0; }
.order-fee { color: #344c58; font-size: 13px; background: #f8fbfa; }
.order-fee td { padding: 11px 10px; vertical-align: middle; border-bottom: 1px solid #e0e7e5; }
.order-fee .fee-name { position: relative; padding-left: 43px; }
.order-fee .fee-name::before {
  content: ''; position: absolute; left: 19px; top: 0; width: 13px; height: 50%;
  border: solid #b8d2c4; border-width: 0 0 1.5px 1.5px; border-radius: 0 0 0 5px;
}
.order-fee:has(+ .order-fee) .fee-name::after { content:''; position: absolute; left: 19px; top: 46%; bottom: -1px; border-left: 1.5px solid #b8d2c4; }
.fee-entry { gap: 12px; }
.fee-entry > div { min-width: 0; display: flex; flex-wrap: wrap; gap: 2px 12px; align-items: baseline; }
.fee-entry strong { font-size: 14px; color: #182b34; font-weight: 550; }
.fee-entry span { color: #566c76; }
.order-detail .order-info { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
.order-detail .shipments > div { display: flex; flex-wrap: wrap; gap: 2px 12px; }
.order-detail td { color: #495e68; font-size: 13px; }
.order-summary:not(:last-child) { background: #eef8f3; }
@container bill (width > 950px) {
  .unbilled-table .order-number { min-width: 220px; max-width: 450px; }
  .unbilled-table .status { width: 96px; }
  .unbilled-table .amount { min-width: 65px; }
}
@container bill (max-width: 950px) {
  .order-summary .order-number { grid-column: 1 / -1; }
  .order-fee { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; padding: 10px 12px; border-top: 1px solid #dce6e2; }
  .order-fee td { padding: 0; border: 0; }
  .order-fee .fee-name { grid-column: 1 / -1; padding-left: 19px; }
  .order-fee .fee-name::before { left: 6px; width: 8px; }
  .order-fee:has(+ .order-fee) .fee-name::after { display: none; }
  .order-fee .amount::before { content: attr(data-label); display: block; font-size: 12px; color: #526574; font-weight: 400; }
  .order-fee .status { grid-column: 1 / -1; }
  .order-fee .disclosure { display: none; }
  .order-detail .order-info { grid-template-columns: 1fr; }
  .order-detail .shipments > div > div { margin: 0; }
  .unbilled-table .order-summary td[data-label="订单日期"] { grid-column: span 5; }
  .order-summary td[data-label="订单日期"] { grid-column: 1 / -1; }
}
@container bill (max-width: 545px) {
  .expand-actions { width: 100%; }
  .expand-actions button { flex: 1; padding-inline: 4px; }
  .order-number button { font-size: 14px; }
  .order-fee .amount { font-size: 13px; }
}
</style>
