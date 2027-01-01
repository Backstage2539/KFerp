<template>
  <section class="dispatch" :aria-label="'代加工订单 ' + line.source_no">
    <div class="parent">
      <div class="info">
        <div class="request">
          <slot v-if="hasWork && canBill" name="select" :line="line" />
          <b>{{ line.source_no }}</b>
          <time>{{ line.occurred_at }}</time>
          <span v-if="!hasWork">仅列代发</span>
          <span v-else-if="line.confirmation_status === 'needs_review'">待核价</span>
          <span v-else-if="line.processing_items.some(item => item.processing?.updated)">费用已更新</span>
        </div>
        <template v-if="hasWork">
          <div v-for="output in outputs" :key="output.work_order_id">{{ processingOutputLabel(output) }}</div>
          <div v-if="!outputs.length">{{ productLabel(line) }}</div>
        </template>
        <div v-else>{{ sourceProducts }}</div>
      </div>
      <div class="numbers">
        <div>加工费<strong>{{ money(!hasWork || line.confirmation_status === 'needs_review' ? null : line.display_amount_cents ?? 0) }}</strong>
          <small v-if="line.processing_items?.some(item => item.outside_filter)">整单 {{ money(line.processing_total_cents) }}</small>
        </div>
        <div>代发费用<strong>{{ money(line.dispatch.total) }}</strong></div>
      </div>
      <div class="actions">
        <button v-if="hasWork && canBill" type="button" class="preview" @click="$emit('preview-work', processingWorks(line))">
          {{ line.confirmation_status === 'needs_review' ? '核价出账' : '预览出账' }}
        </button>
        <button v-if="hasWork" type="button" class="toggle" :aria-expanded="expanded.has(line)"
          :aria-label="actionLabel(line, '加工明细')" @click="$emit('toggle', line)">加工明细</button>
        <button type="button" class="toggle orders" :aria-expanded="!collapsed" :aria-controls="collapsed ? undefined : id"
          :aria-label="(collapsed ? '展开' : '收起') + line.source_no + ' 的 ' + line.dispatch.orders.length + ' 笔代发订单'"
          @click="$emit('toggle-list')">代发 {{ line.dispatch.orders.length }} 单</button>
      </div>
    </div>
    <div v-if="hasWork && expanded.has(line)" class="processing-detail">
      <ProcessingStageList :group="line" :can-write="canBill"
        @edit="$emit('edit-work', $event)" @preview="$emit('preview-work', $event)" />
    </div>
    <div v-if="!collapsed" :id="id" class="branch">
      <table :aria-label="line.source_no + ' 的库存代发订单'">
        <thead><tr>
          <th scope="col">库存代发订单</th><th scope="col">发出数量</th>
          <th scope="col">代发服务费</th><th scope="col">运费</th><th scope="col">代发小计</th><th scope="col"></th>
        </tr></thead>
        <tbody>
          <template v-for="(order, index) in line.dispatch.orders" :key="order.id">
            <tr class="order" :class="{ open: expanded.has(order), last: index === line.dispatch.orders.length - 1 }">
              <td class="number">
                <input v-if="selected && !order.feeParent" type="checkbox" :aria-label="'选择' + order.source_no"
                  :disabled="!order.orderItems.some(isSelectableBillingRow)" :checked="selections.get(order).checked"
                  :indeterminate="selections.get(order).indeterminate" @change="$emit('select-order', order.orderItems, $event.target.checked)" />
                <div>
                  <button type="button" :aria-label="'查看原订单 ' + order.source_no" @click="$emit('open-order', { id: order.order_id })">{{ order.source_no }}</button>
                  <time>{{ order.occurred_at }}</time>
                  <small v-if="order.orderItems && order.due_cents > (order.total || 0)">另有费用 {{ money(order.due_cents - (order.total || 0)) }}</small>
                </div>
              </td>
              <td class="quantity">{{ order.quantity }}</td>
              <td v-if="order.feeParent" class="reference" colspan="3">费用见 {{ order.feeParent }}</td>
              <template v-else>
                <td data-field="代发服务费">{{ money(order.service) }}</td>
                <td data-field="运费">{{ money(order.freight) }}</td>
                <td data-field="代发小计" class="subtotal">{{ money(order.total) }}</td>
              </template>
              <td class="more">
                <button class="toggle" type="button" :aria-expanded="expanded.has(order)" :aria-label="actionLabel(order, '费用明细')"
                  @click="$emit('toggle', order)">{{ expanded.has(order) ? '收起' : '明细' }}</button>
              </td>
            </tr>
            <tr v-if="expanded.has(order)" class="detail">
              <td colspan="6">
                <div v-if="!order.feeParent" class="fees">
                  <div v-for="fee of order.orderItems" :key="fee.id">
                    <slot v-if="selected" name="select" :line="fee" :order-number="order.source_no" />
                    {{ chargeTypeLabel(fee.charge_type) }}
                    <span v-if="fee.charge_type === 'shipping' && fee.source_no">运单号 {{ fee.source_no }}</span>
                    <span v-if="fee.description && fee.description !== chargeTypeLabel(fee.charge_type)">{{ fee.description }}</span>
                    <b>{{ money(fee.due_cents) }}</b>
                    <span>{{ confirmationLabel(fee.confirmation_status) }}</span>
                    <span v-if="fee.received_cents">应收 {{ money(fee.receivable_cents) }} · 已收 {{ money(fee.received_cents) }}</span>
                    <BillingServiceFeeBasis v-if="fee.charge_type === 'direct_ship_service' && fee.service_fee"
                      mode="unbilled" :line="fee" :fee="fee.service_fee" />
                    <span v-else-if="fee.charge_type === 'direct_ship_service'">原单未记录计费依据，请核对</span>
                  </div>
                </div>
                <div v-for="(source, i) in order.feeParent ? order.sources : order.processing_sources" :key="i" class="batch">
                  <b>{{ source.request_no || '未追溯到代加工单' }}</b>
                  <span>{{ processingOutputLabel({ ...source, spec_name: source.spec }) }}</span>
                  <span v-if="source.batch_no">生产子单 {{ source.batch_no }}</span>
                  <span v-if="source.batch_code">出库批次 {{ source.batch_code }}</span>
                  <span v-if="source.tracking_no">运单号 {{ source.tracking_no }}</span>
                </div>
                <div v-if="order.detail?.receiver_address">收货地址 {{ order.detail.receiver_address }}</div>
              </td>
            </tr>
          </template>
        </tbody>
        <tfoot v-if="line.dispatch.orders.length > 1"><tr>
          <td>{{ line.dispatch.orders.length }} 笔代发合计</td><td class="quantity">{{ line.dispatch.quantity }}</td>
          <td data-field="代发服务费">{{ money(line.dispatch.service) }}</td><td data-field="运费">{{ money(line.dispatch.freight) }}</td>
          <td data-field="代发小计" class="subtotal">{{ money(line.dispatch.total) }}</td><td></td>
        </tr></tfoot>
      </table>
    </div>
  </section>
</template>

<script setup>
import { computed, useId } from 'vue'
import { isSelectableBillingRow, moneyFromCents, pageSelectionState } from '../lib/customer-billing.js'
import { finishedOutputs, processingOutputLabel, processingWorks, productLabel } from '../lib/processing-fee-groups.js'
import BillingServiceFeeBasis from './BillingServiceFeeBasis.vue'
import ProcessingStageList from './ProcessingStageList.vue'

const props = defineProps({
  line: { type: Object, required: true },
  chargeTypeLabel: { type: Function, required: true },
  confirmationLabel: { type: Function, required: true },
  selected: Map,
  expanded: { type: Set, required: true },
  collapsed: Boolean,
  canBill: Boolean,
})
defineEmits(['open-order', 'toggle', 'toggle-list', 'select-order', 'preview-work', 'edit-work'])

const id = useId()
const hasWork = computed(() => Boolean(props.line.processing_items?.length))
const outputs = computed(() => finishedOutputs(props.line))
const sourceProducts = computed(() => {
  const labels = props.line.dispatch.orders.flatMap(order => order.sources).map(source =>
    [source.product_name, source.spec && !source.product_name?.includes(source.spec) ? source.spec : ''].filter(Boolean).join(' · '))
  return [...new Set(labels.filter(Boolean))].join('、')
})
const selections = computed(() => {
  const result = new Map()
  for (const order of props.line.dispatch.orders) {
    if (order.orderItems) result.set(order, pageSelectionState(order.orderItems, props.selected))
  }
  return result
})
function money(value) {
  return value == null ? '—' : '¥' + moneyFromCents(value)
}
function actionLabel(row, label) {
  return (props.expanded.has(row) ? '收起' : '展开') + row.source_no + ' ' + label
}
</script>

<style scoped>
.dispatch {
  --action: #0d6944;
  --sub: #536976;
  --line: #d8e3df;
  --tree: #a1c9b8;
  background: #fff;
  border: 1px solid var(--line);
  border-radius: 9px;
  overflow: clip;
  color: #192d37;
  font-size: 14px; line-height: 1.5;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.parent {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: 18px;
  align-items: center;
  padding: 15px 16px;
  background: #f1f7f4;
  border-left: 3px solid var(--action);
}
.info { font-size: 13px; font-weight: 520; }
.request, .actions, .numbers, .batch, .fees, .fees > div { display: flex; gap: 7px; align-items: center; flex-wrap: wrap; }
.request { margin-bottom: 5px; }
.request b { color: var(--action); font-size: 16px; }
.request span, time { color: var(--sub); font-size: 12px; font-weight: 400; }
.numbers { gap: 20px; text-align: right; color: var(--sub); font-size: 12px; }
.numbers strong { display: block; color: #192d37; font-size: 17px; font-weight: 620; line-height: 1.35; }
.numbers > div:last-child strong, tfoot .subtotal { color: var(--action); }
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: none;
  padding: 0;
  background: transparent;
  color: var(--action);
  cursor: pointer;
  text-align: left;
  font: inherit;
  overflow-wrap: anywhere;
}
button:hover { text-decoration: underline; text-underline-offset: 3px; }
button:focus-visible { outline: 2px solid var(--action); outline-offset: 2px; }
.actions button { padding: 5px 7px; min-height: 34px; white-space: nowrap; font-size: 13px; }
.actions :is(.preview, .orders) { background: #fff; border: 1px solid var(--tree); border-radius: 6px; font-weight: 550; }
.actions :is(.preview, .orders):hover { background: #e8f5ee; text-decoration: none; }
.toggle::after {
  content: '';
  width: 6px;
  height: 6px;
  border: solid currentColor;
  border-width: 0 1.5px 1.5px 0;
  transform: translateY(-2px) rotate(45deg);
}
.toggle[aria-expanded=true]::after { transform: translateY(2px) rotate(225deg); }
input[type=checkbox], :slotted(input[type=checkbox]) { width: 17px; height: 17px; margin: 0; accent-color: var(--action); }
.processing-detail { padding: 12px; border-bottom: 1px solid var(--line); background: #f5f9f7; }
.branch { padding: 0 14px 0 34px; }
table { width: 100%; border-collapse: collapse; text-align: right; }
td, th { padding: 10px 7px; text-align: right; vertical-align: middle; }
th { font-size: 12px; font-weight: 500; color: var(--sub); padding-bottom: 6px; }
td:first-child, th:first-child { text-align: left; padding-left: 3px; }
th:first-child { width: 32%; }
th:last-child, .more { width: 55px; padding-right: 0; }
.order, tfoot { border-top: 1px solid var(--line); }
.order:hover, .open, .detail { background: #f6f8f8; }
.number, .detail td { position: relative; }
.number::before, .detail:not(:last-child) td::before {
  content: '';
  position: absolute;
  top: -1px;
  bottom: 0;
  left: -17px;
  width: 1px;
  background: var(--tree);
}
.order:first-child .number::before { top: -38px; }
.last .number::before { bottom: 50%; }
.number::after {
  content: '';
  position: absolute;
  top: calc(50% - 7px);
  left: -17px;
  width: 13px;
  height: 8px;
  border: solid var(--tree);
  border-width: 0 0 1px 1px;
  border-radius: 0 0 0 5px;
}
.number > div { display: inline-block; vertical-align: middle; }
.number input { vertical-align: middle; margin-right: 8px; }
.number input + div { max-width: calc(100% - 25px); }
.number button { font-weight: 600; }
.number time { display: block; margin-top: 2px; }
.number small { color: #855224; }
.more button { padding: 5px 3px; font-size: 12px; }
.subtotal { font-weight: 650; }
tfoot td { font-weight: 600; font-size: 13px; }
tfoot .subtotal { font-size: 15px; }
.detail td { color: var(--sub); font-size: 13px; padding: 10px 12px; }
.fees, .batch { gap: 4px 18px; margin-bottom: 5px; }
.fee-basis { display: flex; flex-wrap: wrap; gap: 3px 12px; }
.fees b, .batch b { color: #29443d; }
.reference { font-size: 13px; color: var(--sub); }
@container bill (max-width: 870px) {
  .parent { grid-template-columns: minmax(0, 1fr) auto; gap: 10px 12px; padding: 12px; }
  .info { grid-column: 1 / -1; }
  .numbers { text-align: left; }
  .numbers strong { font-size: 15px; }
  .branch { padding: 0 9px 0 26px; }
  td, th { padding-inline: 4px; }
}
@container bill (max-width: 660px) {
  .parent { grid-template-columns: 1fr; gap: 10px; padding: 11px; }
  .actions { gap: 6px; }
  .numbers { gap: 19px; }
  .numbers strong { display: inline; margin-left: 6px; }
  .branch { padding: 0 9px 0 24px; }
  table, tbody, tfoot, .detail, .detail td { display: block; }
  thead { display: none; }
  .order, tfoot tr {
    display: grid;
    grid-template-columns: repeat(3, minmax(0,1fr));
    align-items: center;
    gap: 8px 5px;
    padding: 10px 3px;
  }
  td, td:first-child { text-align: left; font-size: 13px; padding: 0; }
  td:first-child { grid-column: 1 / 3; }
  .quantity, .more { text-align: right; grid-column: 3; grid-row: 1; }
  .quantity { align-self: start; }
  .order .quantity { padding-bottom: 26px; }
  .more { align-self: end; width: auto; }
  .number::before { top: -11px; bottom: -67px; }
  .order:first-child .number::before { top: -11px; }
  .detail:not(:last-child) td::before { left: -14px; }
  .detail td { padding: 9px; }
  td[data-field]::before { content: attr(data-field); display: block; font-size: 11px; font-weight: 400; color: var(--sub); }
  td[data-field="运费"] { text-align: center; }
  td.subtotal { text-align: right; }
  tfoot td:last-child { display: none; }
  .reference { grid-column: 1 / -1; }
}
</style>
