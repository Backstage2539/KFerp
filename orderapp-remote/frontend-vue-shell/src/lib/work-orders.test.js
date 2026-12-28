import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'

import {
  buildWorkOrderOperationSplitPayload,
  canEditWorkOrderSplits,
  canStartWorkOrder,
  formatWorkOrderPlannedOutput,
  workOrderPlannedOutput,
  workOrderOperationSplitsEndpoint,
  workOrderStartEndpoint,
  workOrderStatusOptions,
} from './work-orders.js'
import * as workOrders from './work-orders.js'

test('work orders display frozen route operations from process snapshot when no job-card summary exists', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')

  assert.match(source, /processSnapshot\(row\)/)
  assert.match(source, /Array\.isArray\(snapshot\.operations\)/)
  assert.match(source, /operation:\s*item\.operation\s*\|\|\s*item\.operation_name/)
  assert.match(source, /workstation:\s*item\.workstation\s*\|\|\s*item\.workstation_name/)
  assert.match(source, /status:\s*item\.status\s*\|\|\s*'frozen'/)
  assert.match(source, /item\.workstation\s*\|\|\s*item\.workstation_name/)
})

test('work order list exposes the next action, split editing and cancellation without print or more menus', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  const template = source.slice(0, source.indexOf('<script setup>'))
  const rowActionsStart = template.indexOf('<td class="row-actions"')
  const rowActions = template.slice(rowActionsStart, template.indexOf('</td>', rowActionsStart) + 5)

  for (const marker of ['查看工单', '编辑拆分', '取消工单']) assert.match(rowActions, new RegExp(marker))
  for (const marker of ['更多', '打印', 'printWorkOrder', 'print-sheet']) assert.doesNotMatch(template, new RegExp(marker))
  for (const forbidden of ['开始生产', '完工入库', 'startWorkOrder(row)', "openStockDocument(row, 'finish')"]) {
    assert.doesNotMatch(rowActions, new RegExp(forbidden.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
  }
  assert.match(source, /@updated="load"/)
  assert.doesNotMatch(source, /async function startWorkOrder/)
})

test('completed or partly supplied upstream work is actionable and shows the remaining shortage', () => {
  const partiallySupplied = {
    upstream_blocked: true,
    upstream_dependencies: [{ status: 'completed', supply_ready: false, depends_on_work_order_no: 'WO-062', required_g: 103794, delivered_g: 84500 }],
  }
  assert.equal(workOrders.workOrderHasUpstreamBlocker(partiallySupplied), false)
  assert.match(workOrders.workOrderUpstreamSupplyText(partiallySupplied), /尚缺 19\.294kg/)
  assert.equal(workOrders.workOrderHasUpstreamBlocker({ upstream_dependencies: [{ status: 'running', supply_ready: false, required_g: 1000, delivered_g: 0 }] }), true)
})

test('completed upstream material shortages expose a linked replenishment source but ignore finished or non-material supply', () => {
  const row = { upstream_dependencies: [
    { depends_on_work_order_id: 62, depends_on_work_order_no: 'WO-062', status: 'completed', output_type: 'material', output_material_id: 10, output_name: '曜石2.0-半成品', output_unit: 'g', required_g: 103794, delivered_g: 84500 },
    { depends_on_work_order_id: 63, status: 'completed', output_type: 'material', output_material_id: 11, required_g: 1000, delivered_g: 1000 },
    { depends_on_work_order_id: 64, status: 'completed', output_type: 'product', output_material_id: 12, required_g: 1000, delivered_g: 0 },
    { depends_on_work_order_id: 65, status: 'running', output_type: 'material', output_material_id: 13, required_g: 500, delivered_g: 0 },
  ] }
  assert.deepEqual(workOrders.workOrderLinkedReplenishmentSources(row), [{
    source_work_order_id: 62,
    source_work_order_no: 'WO-062',
    material_id: 10,
    material_name: '曜石2.0-半成品',
    unit: 'g',
    required_g: 103794,
    required_units: 0,
    delivered_g: 84500,
    delivered_units: 0,
  }])
  assert.equal(workOrders.workOrderHasLinkedReplenishmentSource(row, 62), true)
  assert.equal(workOrders.workOrderHasLinkedReplenishmentSource(row, 63), false)
  const packaged = { ...row.upstream_dependencies[2], output_product_id: 23 }
  const [product] = workOrders.workOrderLinkedReplenishmentSources({ upstream_dependencies: [packaged] })
  assert.equal(product.material_id, 23)
  assert.equal(product.source_work_order_id, 64)
})

test('work orders and job cards surface frozen workstation capacity time and operation cost', () => {
  const workOrderSource = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  const jobCardSource = fs.readFileSync(new URL('../views/JobCardsView.vue', import.meta.url), 'utf8')

  for (const marker of [
    '工位产能',
    '计划分钟',
    '计划工序成本',
    'workstation_capacity_name',
    'planned_minutes',
    'planned_operation_cost',
    'operationPlanText',
  ]) {
    assert.match(workOrderSource, new RegExp(marker))
  }
  for (const marker of [
    '工位产能',
    '计划分钟',
    '实际分钟',
    '计划工序成本',
    '实际工序成本',
    'actual_minutes',
    'actual_operation_cost',
  ]) {
    assert.match(jobCardSource, new RegExp(marker))
  }
})

test('job card main table is a read-only execution record', () => {
  const source = fs.readFileSync(new URL('../views/JobCardsView.vue', import.meta.url), 'utf8')
  const template = source.slice(0, source.indexOf('<script setup>'))

  for (const forbidden of [
    '计划投入',
    '实际投入',
    '实际产出',
    'v-model.number="draftFor(row).planned_input_qty"',
    'v-model.number="draftFor(row).actual_input_qty"',
    'v-model.number="draftFor(row).actual_output_qty"',
    '<input',
    '保存实际',
    '>开始<',
    '>暂停<',
    '>继续<',
    '>完成<',
  ]) {
    assert.doesNotMatch(template, new RegExp(forbidden))
  }

  for (const required of [
    '实际分钟',
    '计划工序成本',
    '实际工序成本',
    '实际损耗',
    '损耗原因',
    '异常原因',
    '工序要求',
    '进入工位',
    '查看工单',
  ]) {
    assert.match(template, new RegExp(required))
  }

  assert.match(source, /row\.process_requirement \|\| '按冻结工艺路线执行'/)
  assert.match(source, /function openWorkstation\(row\)/)
  assert.match(source, /key: 'workstationView'/)
  assert.match(source, /focus: 'workstation_task'/)
  assert.doesNotMatch(source, /runJobCardAction/)
  assert.doesNotMatch(source, /saveActuals/)
})

test('job cards show product and BOM recipe context with execution navigation', () => {
  const source = fs.readFileSync(new URL('../views/JobCardsView.vue', import.meta.url), 'utf8')
  const template = source.slice(0, source.indexOf('<script setup>'))

  for (const marker of [
    '<th>商品 / 工单</th>',
    '<th>工序批次 / BOM</th>',
    'row.work_order_no',
    'openExecutionHub',
    'openWorkstation',
    'bomRecipeLabel',
  ]) {
    assert.match(source, new RegExp(marker))
  }
  assert.match(template, /button class="link-button work-order-link"/)
  assert.match(template, /{{ row\.product_name \|\| '-' }}/)
  assert.doesNotMatch(template, /#\{\{ row\.id \}\}/)
  assert.doesNotMatch(source, /job-card-work-order-drawer/)
})

test('work order list shows its source, target warehouse and current operation instead of print details', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  const template = source.slice(0, source.indexOf('<script setup>'))

  for (const want of ['来源销售订单', '生产计划 #', '目标仓库：', '工序进度', '当前待办']) {
    assert.match(template, new RegExp(want))
  }
  for (const forbidden of ['打印', 'printWorkOrder', 'print-sheet', '更多']) {
    assert.doesNotMatch(template, new RegExp(forbidden))
  }
})

test('current production views remove legacy expected yield and keep actual yield only', () => {
  const runningSource = fs.readFileSync(new URL('../views/ProduceRunningView.vue', import.meta.url), 'utf8')
  const workOrderSource = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  const logSource = fs.readFileSync(new URL('../views/ProductionLogsView.vue', import.meta.url), 'utf8')

  assert.doesNotMatch(runningSource, /预期产出率/)
  assert.doesNotMatch(runningSource, /bom_yield_rate/)
  assert.match(runningSource, /实际产出率/)

  assert.doesNotMatch(workOrderSource, /预期产出率|预期损耗率/)
  assert.doesNotMatch(workOrderSource, /expectedYield|expectedLoss\(/)
  assert.match(workOrderSource, /工序进度/)

  assert.doesNotMatch(logSource, /BOM预期产出率|row\.bom_yield_rate/)
  assert.match(logSource, /实际产出率/)
  assert.match(logSource, /productionLogYield/)
  assert.match(logSource, /实际投料/)
  assert.doesNotMatch(logSource, /ProductionTopNav/)
})

test('WorkOrdersView filters work orders only by status without BOM demand preview', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  const template = source.slice(0, source.indexOf('<script setup>'))
  const filterPanel = template.slice(
    template.indexOf('<section class="panel no-print">'),
    template.indexOf('<section class="panel table-wrap no-print">'),
  )
  const escapeRegExp = (value) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

  assert.match(filterPanel, /<span>状态<\/span>/)
  assert.match(filterPanel, /v-model="status"/)
  assert.match(filterPanel, /@click="load"/)

  for (const forbidden of [
    '按 BOM 预览生产需求',
    '生产 BOM',
    '选择 BOM',
    '生产数量',
    '多层展开策略',
    '冻结 BOM',
    '产出商品',
    '产出基准',
    'bom-workbench',
    'workbench-filters',
    'bom-freeze-summary',
    'compact-demand',
    'selectedBomID',
    'productionBoms',
    'productionBomDetails',
    'selectedBomDetail',
    'selectedBomVersion',
    'workOrderDemandRows',
    'loadSelectedBomDetail',
    'buildDemandRows',
    "apiGet('/api/production-boms?status=all')",
  ]) {
    assert.doesNotMatch(source, new RegExp(escapeRegExp(forbidden)))
  }
})

test('workOrderStatusOptions includes draft and released lifecycle states before running', () => {
  assert.deepEqual(workOrderStatusOptions().map((item) => item.value), [
    '',
    'draft',
    'released',
    'running',
    'partially_completed',
    'completed',
    'cancelled',
    'stopped',
  ])
})

test('canStartWorkOrder allows only released work orders', () => {
  assert.equal(canStartWorkOrder({ id: 41, status: 'released', running_item_id: 0 }), true)
  assert.equal(canStartWorkOrder({ id: 42, status: 'running', running_item_id: 99 }), false)
  assert.equal(canStartWorkOrder({ id: 43, status: 'draft', running_item_id: 0 }), false)
  assert.equal(canStartWorkOrder({ status: 'released', running_item_id: 0 }), false)
})

test('released work orders expose operation split editing before production starts', () => {
  assert.equal(canEditWorkOrderSplits({ id: 88, status: 'released', running_item_id: 0 }), true)
  assert.equal(canEditWorkOrderSplits({ id: 89, status: 'running', running_item_id: 99 }), false)
  assert.equal(workOrderOperationSplitsEndpoint({ id: 88 }), '/api/work-orders/88/operation-splits')
  assert.equal(workOrderOperationSplitsEndpoint({ id: 0 }), '')

  assert.deepEqual(buildWorkOrderOperationSplitPayload([{
    operation_seq: 1,
    operation_id: 7,
    operation: ' 烘焙 ',
    workstation_capacity_id: 5,
    planned_qty: 72,
    production_plan_item_id: 51,
  }]), {
    items: [{
      operation_seq: 1,
      operation_id: 7,
      operation: '烘焙',
      workstation_capacity_id: 5,
      planned_qty: 72,
      note: '',
    }],
  })
})

test('workOrderStartEndpoint uses formal work order start API', () => {
  assert.equal(workOrderStartEndpoint({ id: 41 }), '/api/produce/work-orders/41/start')
  assert.equal(workOrderStartEndpoint({ id: 0 }), '')
})

test('released unstarted work orders expose the formal cancel action and refresh the list', () => {
  assert.equal(workOrders.canCancelWorkOrder({ id: 41, status: 'released', running_item_id: 0 }), true)
  assert.equal(workOrders.canCancelWorkOrder({ id: 42, status: 'running', running_item_id: 99 }), false)
  assert.equal(workOrders.canCancelWorkOrder({ id: 43, status: 'released', running_item_id: 99 }), false)
  assert.equal(workOrders.workOrderCancelEndpoint({ id: 41 }), '/api/produce/work-orders/41/cancel')
  assert.equal(workOrders.workOrderCancelEndpoint({ id: 0 }), '')

  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  assert.match(source, /v-if="canCancelWorkOrder\(row\)"/)
  assert.match(source, /@click="cancelWorkOrder\(row\)"/)
  assert.match(source, /apiSend\(workOrderCancelEndpoint\(row\), \{ body: \{\} \}\)/)
  assert.match(source, /await load\(\)/)
})

test('work order planned output falls back to planned grams and spec when packed counts are absent', () => {
  assert.equal(formatWorkOrderPlannedOutput({ output_type: 'material', output_qty: 4.54, output_unit: 'kg', planned_g: 5640 }), '4.54 kg')
  assert.equal(formatWorkOrderPlannedOutput({ output_type: 'product', output_qty: 20, output_unit: '袋', planned_g: 4540 }), '20 袋')
  assert.deepEqual(workOrderPlannedOutput({ planned_g: 55706, spec_g: 454 }), {
    units: 122,
    loose_g: 318,
  })
  assert.equal(formatWorkOrderPlannedOutput({ planned_g: 55706, spec_g: 454 }), '122 袋 + 318g')
  assert.deepEqual(workOrderPlannedOutput({ planned_units: 3, planned_loose_g: 20, planned_g: 0, spec_g: 454 }), {
    units: 3,
    loose_g: 20,
  })
})

test('WorkOrdersView exposes capacity split editor drawer', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  for (const marker of [
    '编辑拆分',
    'work-order-split-drawer',
    'openWorkOrderSplitDrawer(row)',
    'saveWorkOrderOperationSplits',
    'plannedCapacitySplitMetrics',
    'productionPlanSplitBatchCards',
    'autoSplitWorkOrderOperation',
    'applicableOperationCapacities',
    '自动拆分',
  ]) {
    assert.ok(source.includes(marker), `missing ${marker}`)
  }
  assert.doesNotMatch(source, /assignRemainingWorkOrderSplitQty/)
  assert.doesNotMatch(source, /分配剩余产量/)
  assert.doesNotMatch(source, /分配剩余产能/)

  const autoSplitStart = source.indexOf('function withAutoWorkOrderSplits')
  const autoSplitEnd = source.indexOf('function openWorkOrderSplitDrawer', autoSplitStart)
  const autoSplitSource = source.slice(autoSplitStart, autoSplitEnd)
  for (const frozenOutputField of [
    'planned_output_g',
    'sales_spec_count',
    'inventory_qty_per_sales_unit',
    'inventory_unit',
    'planned_inventory_qty',
  ]) {
    assert.match(autoSplitSource, new RegExp(frozenOutputField))
  }
})

test('work order typed output and upstream blockers are readable for material manufacturing', () => {
  const row = {
    output_type: 'material', output_material_id: 27, output_name: '烘焙熟豆', output_qty: 12.7, output_unit: 'kg',
    upstream_blockers: [{ work_order_no: 'WO-000121', output_name: '咖啡生豆', status: 'running' }],
  }
  assert.deepEqual(workOrders.workOrderOutputIdentity(row), {
    type: 'material', id: 27, name: '烘焙熟豆', qty: 12.7, unit: 'kg',
  })
  assert.equal(workOrders.formatWorkOrderTypedOutput(row), '物料 · 烘焙熟豆 · 12.7 kg')
  assert.equal(workOrders.workOrderHasUpstreamBlocker(row), true)
  assert.equal(workOrders.workOrderUpstreamBlockerLabel(row), '等待 WO-000121 · 咖啡生豆')
})

test('work order list shows typed outputs and upstream dependency blockers', () => {
  const source = fs.readFileSync(new URL('../views/WorkOrdersView.vue', import.meta.url), 'utf8')
  assert.match(source, /<th>产品 \/ 工单<\/th>/)
  assert.match(source, /formatWorkOrderTypedOutput\(row\)/)
  assert.match(source, /<th>当前待办<\/th>/)
  assert.match(source, /workOrderTodo\(row\)/)
  assert.match(source, /workOrderUpstreamBlockerLabel\(row\)/)
  assert.match(source, /workOrderHasUpstreamBlocker\(row\)/)
})

test('roast shortfalls allow positive quantities for all tasks, including older snapshots', () => {
  const row = {id:41,status:'released'}
  const shortage = {required:1000, delivered:980, unit:'g', planned:100, suggested:98, output_unit:'袋'}
  const snapshot = (s)=>({...row,sales_spec_snapshot_json:JSON.stringify({roast_shortfall:s})})
  assert.equal(workOrders.roastShortfall(row),null)
  assert.equal(workOrders.roastShortfall({...row,sales_spec_snapshot_json:'not-json'}),null)
  assert.equal(workOrders.roastShortfall({...snapshot(shortage),status:'running'}),null)
  assert.equal(workOrders.roastShortfall(snapshot(shortage)).canConfirm,true)
  assert.equal(workOrders.roastShortfall(snapshot({...shortage,minimum:100})).canConfirm,true)
  assert.equal(workOrders.roastShortfall(snapshot({...shortage,suggested:0})).canConfirm,false)
  const child = {name:'挂耳装盒',planned:10,suggested:9,minimum:10,output_unit:'盒'}
  const review = workOrders.roastShortfall(snapshot({...shortage,downstream:[child]}))
  assert.equal(review.canConfirm,true)
  assert.equal(workOrders.roastShortfall(snapshot({...shortage,downstream:[{...child,suggested:0}]})).canConfirm,false)
  assert.equal(review.downstream[0].name,'挂耳装盒')
  assert.match(review.detail,/缺 20 g/)
})
