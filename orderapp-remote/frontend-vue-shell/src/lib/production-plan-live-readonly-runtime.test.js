import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { parse, compileScript } from '@vue/compiler-sfc'
import * as Vue from 'vue'

const file = new URL('../views/ProducePlanView.vue', import.meta.url)
const original = {
  id: 113, plan_no: 'PP-TEST', status: 'draft', draft_token: 'v1',
  items: [{ id: 12, target_warehouse: 'finished_goods' }], operation_splits: [],
  component_sources: [{ id: 7, production_plan_item_id: 12, component_type: 'material', component_id: 8, component_bom_spec_id: 0, component_spec_g: 0, required_g: 1000, demand_g: 1000, wip_covered_g: 0, allocation_mode: 'auto', manual_allocations: [], picking_version: 1 }],
  material_transfer_documents: [{ id: 50, source_id: 7, status: 'draft' }],
  readiness: { can_submit: false, blocking_count: 0, issues: [] },
}

async function setup(fresh, { demandData, actor, embedded = true, customerContextId = 0 } = {}) {
  const previousWindow = globalThis.window, previousDocument = globalThis.document
  globalThis.window = { location: { href: 'https://example.test/app/vue-shell?view=productionFlow', origin: 'https://example.test' }, confirm: () => true, alert() {}, dispatchEvent() {}, sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} }, addEventListener() {}, removeEventListener() {}, history: { state: {}, replaceState() {}, pushState() {} } }
  globalThis.document = { visibilityState: 'hidden', addEventListener() {}, removeEventListener() {}, querySelector: () => null, getElementById: () => null }
  const calls = []
  const api = { apiGet: async () => structuredClone(demandData || original), apiSend: async (url, options) => { calls.push([url, options]); return { plan: structuredClone(fresh), changed: false } } }
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'))
  const compiled = compileScript(descriptor, { id: 'plan-live-readonly' })
  const bindings = {}, modules = new Map()
  for (const [name, binding] of Object.entries(compiled.imports)) {
    if (!modules.has(binding.source)) modules.set(binding.source, binding.source === 'vue' ? { ...Vue, onMounted() {}, onBeforeUnmount() {}, onActivated() {}, onDeactivated() {} } : binding.source === '../api/client' ? api : binding.source.endsWith('.vue') ? { default: {} } : await import(binding.source.startsWith('.') ? new URL(binding.source.endsWith('.js') ? binding.source : `${binding.source}.js`, file) : binding.source))
    bindings[name] = modules.get(binding.source)[binding.imported]
  }
  const code = compiled.content.replace(/^import\s+[\s\S]*?\s+from\s+(['"])[^'"]+\1;?\n/gm, '').replace('export default', 'return')
  const component = new Function(...Object.keys(bindings), code)(...Object.values(bindings))
  const scope = Vue.effectScope()
  const state = scope.run(() => component.setup({ embedded, viewParams: {}, customerContextId, actor }, { expose() {} }))
  if (demandData) await state.restorePlanningLocation()
  else await state.openProductionPlanDetail(original)
  return { state, calls, close() { scope.stop(); globalThis.window = previousWindow; globalThis.document = previousDocument } }
}

test('dirty material inputs retain edits while WIP and linked transfer status refresh', async () => {
  const fresh = structuredClone(original)
  fresh.component_sources[0].wip_covered_g = 1000
  fresh.material_transfer_documents[0].status = 'submitted'
  const app = await setup(fresh)
  try {
    app.state.productionPlanDetail.value.items[0].target_warehouse = 'wip'
    app.state.productionPlanDetail.value.component_sources[0].allocation_mode = 'manual'
    app.state.productionPlanDetail.value.component_sources[0].manual_allocations = [{ warehouse: 'raw_materials', qty_g: 1000 }]
    await Vue.nextTick()
    globalThis.document.visibilityState = 'visible'
    await app.state.syncProductionPlanSupply()
    const plan = app.state.productionPlanDetail.value
    assert.equal(app.calls[0][1].body.check_only, true)
    assert.equal(plan.items[0].target_warehouse, 'wip')
    assert.equal(plan.component_sources[0].allocation_mode, 'manual')
    assert.equal(plan.component_sources[0].manual_allocations[0].qty_g, 1000)
    assert.equal(plan.component_sources[0].wip_covered_g, 1000)
    assert.equal(plan.material_transfer_documents[0].status, 'submitted')
    assert.equal(app.state.productionPlanDetailDirty.value, true)
  } finally { app.close() }
})

test('capacity edits remain intact while readonly WIP refreshes in both visible views', async () => {
  const fresh = structuredClone(original)
  fresh.component_sources[0].wip_covered_g = 600
  const app = await setup(fresh)
  try {
    app.state.productionPlanSplitDrawer.value = structuredClone(original)
    app.state.productionPlanSplitRows.value = [{ production_plan_item_id: 12, planned_qty: 5 }]
    app.state.productionPlanSplitSavedFingerprint.value = 'old-value'
    globalThis.document.visibilityState = 'visible'
    await app.state.syncProductionPlanSupply()
    assert.equal(app.state.productionPlanDetail.value.component_sources[0].wip_covered_g, 600)
    assert.equal(app.state.productionPlanSplitDrawer.value.component_sources[0].wip_covered_g, 600)
    assert.equal(app.state.productionPlanSplitRows.value[0].planned_qty, 5)
  } finally { app.close() }
})

test('mismatched material identity is not replaced during editing', async () => {
  const fresh = structuredClone(original)
  fresh.component_sources[0].component_id = 99
  fresh.component_sources[0].wip_covered_g = 999
  const app = await setup(fresh)
  try {
    app.state.productionPlanDetail.value.items[0].target_warehouse = 'wip'
    globalThis.document.visibilityState = 'visible'
    await app.state.syncProductionPlanSupply()
    assert.equal(app.state.productionPlanDetail.value.component_sources[0].component_id, 8)
    assert.equal(app.state.productionPlanDetail.value.component_sources[0].wip_covered_g, 0)
  } finally { app.close() }
})

const pendingRequest = {
  request_id: 3, request_no: 'PJ-0000000003', customer_id: 251, customer_name: '达雅咖啡',
  product_name: '盒装挂耳', pending_qty: 200, unit: '盒', created_at: '2026-12-29 17:23',
  shortages: [{ name: '挂耳盒', shortage: 200, unit: '盒' }],
}

test('pending processing requests are searchable without selectable production demand', async () => {
  const demandData = { rows: [], pending_processing_requests: [pendingRequest, { ...pendingRequest, request_id: 4, pending_qty: 0 }] }
  const app = await setup(null, { demandData })
  try {
    const s = app.state
    for (const keyword of ['', 'pj-0000000003', '达雅', '盒装挂耳']) {
      s.demandKeyword.value = keyword
      assert.deepEqual(s.visiblePendingRequests.value, [pendingRequest])
    }
    s.demandKeyword.value = '无关商品'
    assert.equal(s.visiblePendingRequests.value.length, 0)
    s.demandKeyword.value = ''
    s.demandSourceFilter.value = 'sales_order'
    assert.equal(s.visiblePendingRequests.value.length, 0)
    s.demandSourceFilter.value = 'customer_processing'
    s.filters.demand_status = 'in_production'
    assert.equal(s.visiblePendingRequests.value.length, 0)
    s.filters.demand_status = 'completed'
    assert.equal(s.visiblePendingRequests.value.length, 0)
    s.filters.demand_status = ''
    assert.deepEqual(s.visiblePendingRequests.value, [pendingRequest])
    s.toggleAllInsufficient(true)
    assert.equal(s.insufficientSelection.value.total, 0)
    assert.deepEqual(s.selectedKeys(), [])
    assert.equal(s.demandGroups.value.length, 0)
    assert.equal(s.canOpenPendingRequest.value, false)
    s.applyUnproducedData({ rows: [] }, false)
    assert.equal(s.visiblePendingRequests.value.length, 0)
    assert.deepEqual(app.calls, [])
  } finally { app.close() }
})

for (const embedded of [true, false]) test('pending request opens its original customer order with a return to ' + (embedded ? 'production flow' : 'the plan'), async () => {
  const demandData = { rows: [], pending_processing_requests: [pendingRequest, { ...pendingRequest, request_id: 4, customer_id: 250 }] }
  const app = await setup(null, { demandData, actor: { allowed_views: ['customerFulfillment'] }, embedded, customerContextId: 251 })
  try {
    const s = app.state
    assert.deepEqual(s.visiblePendingRequests.value, [pendingRequest])
    let event
    window.dispatchEvent = e => { event = e }
    s.openPendingRequest(pendingRequest)
    assert.equal(event.type, 'kferp:navigate-view')
    assert.equal(event.detail.key, 'customerFulfillment')
    assert.deepEqual(event.detail.params, { customer_id: 251, tab: 'workOrders', processing_request_id: 3 })
    assert.equal(event.detail.returnNavigation.key, embedded ? 'productionFlow' : 'producePlan')
    if (embedded) assert.equal(event.detail.returnNavigation.params.tab, 'plan')
    assert.deepEqual(app.calls, [])
  } finally { app.close() }
})

test('explicit all-demand links and draft cancellation keep pending customer orders visible', async () => {
  const demandData = { rows: [], pending_processing_requests: [pendingRequest] }
  const app = await setup(null, { demandData, actor: { allowed_views: ['productionFlow'] } })
  try {
    const s = app.state
    for (const status of ['all', '']) {
      window.location.href = 'https://example.test/app/vue-shell?view=productionFlow&demand_status=' + status
      await s.restorePlanningLocation()
      assert.equal(s.demandStatusFilter.value, '')
      assert.deepEqual(s.visiblePendingRequests.value, [pendingRequest])
    }
    s.applyUnproducedData({ rows: [] }, false)
    await s.refreshProductionDemandAfterDraftCancel(true)
    assert.deepEqual(s.visiblePendingRequests.value, [pendingRequest])
    assert.equal(s.canOpenPendingRequest.value, false)
    assert.deepEqual(app.calls, [])
  } finally { app.close() }
})

test('production permission gates material review independently of order access', async () => {
  const demandData = { rows: [], pending_processing_requests: [pendingRequest] }
  for (const [actor, allowed] of [
    [{ allowed_views: ['customerFulfillment'] }, false],
    [{ permissions: ['production.run'] }, true],
    [{ permissions: ['*'] }, true],
    [{ basic_auth_admin: true }, true],
    [{ account_type: 'channel_customer', permissions: ['production.run'] }, false],
  ]) {
    const app = await setup(null, { demandData, actor })
    try {
      assert.equal(app.state.canArrangePendingRequest.value, allowed)
      assert.deepEqual(app.calls, [])
    } finally { app.close() }
  }
})

test('arranged customer batches refresh the order queue and preserve the active search', async () => {
  const demandData = { rows: [], pending_processing_requests: [pendingRequest] }
  const app = await setup(null, { demandData, actor: { permissions: ['production.run'] } })
  try {
    const s = app.state
    s.demandKeyword.value = 'PJ-0000000003'
    s.pendingReview.value = pendingRequest
    demandData.pending_processing_requests = [{ ...pendingRequest, pending_qty: 120 }]
    await s.onProcessingArranged({ id: 3, request_no: pendingRequest.request_no, processing_plan: { batches: [{ id: 9, request_no: 'PJ-9', status: 'awaiting_schedule' }] } })
    assert.equal(s.pendingReview.value, null)
    assert.equal(s.visiblePendingRequests.value[0].pending_qty, 120)
    assert.equal(s.demandKeyword.value, 'PJ-0000000003')
    assert.match(s.notice.value, /PJ-9.*待计划/)
    demandData.pending_processing_requests = []
    await s.onProcessingArranged({ id: 3, request_no: pendingRequest.request_no, status: 'awaiting_schedule' })
    assert.equal(s.visiblePendingRequests.value.length, 0)
    assert.match(s.notice.value, /PJ-0000000003.*待计划/)
  } finally { app.close() }
})
