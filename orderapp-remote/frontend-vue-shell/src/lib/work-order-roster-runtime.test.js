import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse, compileScript } from '@vue/compiler-sfc'
import { createSSRApp, h, reactive } from 'vue'
import { renderToString } from '@vue/server-renderer'
import { buildWorkOrderOperationSplitPayload } from './work-orders.js'
const ops = [
  { id: 21, workstation_id: 1, workstation: '烘焙工位', operation: '烘焙', status: 'pending' },
  { id: 22, workstation_id: 4, workstation: '色选工位', operation: '色选', status: 'pending' },
]
const order = (id, items = ops, status = 'released') => ({ id, status, work_order_no: `WO-QA-${id}`, operation_summary_json: JSON.stringify(items) })
const roster = () => ({ date: '2026-10-23', roster_version: 1, assignments: [
  { workstation_id: 1, workstation: '烘焙工位', employee_id: 2, employee_name: '测试负责人', source: 'primary', unattended: false, handover_task_ids: [] },
  { workstation_id: 4, workstation: '色选工位', employee_id: 3, employee_name: '测试替补', source: 'backup', unattended: false, handover_task_ids: [] },
] })
let sequence = 0
async function setup(getRoster = async () => roster()) {
  const calls = [], sends = [], events = [], rows = [order(19), order(18, [ops[0]])], storage = new Map()
  globalThis.window = { location: { origin: 'https://example.test' }, dispatchEvent: event => events.push(event.detail), sessionStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) } }
  globalThis.CustomEvent = class { constructor(type, options) { this.type = type; this.detail = options.detail } }
  const key = `workOrderRosterTest${++sequence}`
  globalThis[key] = {
    apiGet: async value => {
      const path = new URL(value, window.location.origin).pathname
      calls.push(String(value))
      if (path === '/api/production-roster/today') return getRoster()
      if (path === '/api/produce/work-orders') return { rows }
      if (path === '/api/manufacturing-workstation-capacities') return { rows: [] }
      throw new Error(`Unexpected read: ${value}`)
    },
    apiSend: async (path, options = {}) => {
      sends.push({ path, body: structuredClone(options.body || {}) })
      if (path === '/api/production/legacy-review/preview') return { rows: [{ work_order_id: 64, version: 'v64', review_blocked_reason: '历史耗料流水不完整', receipt_blocked_reason: '' }] }
      if (path === '/api/produce/work-orders/64/receive-completed-output') return { completion: { message: '已直接入库', output_qty: 5.6, output_unit: 'kg', stock_entry_ids: [640], inventory_warning: '本次没有再次扣料' } }
      if (path === '/api/produce/work-orders/19/confirm-roast-shortfall') return {ok:true}
      throw new Error(`Unexpected business write: ${path}`)
    },
  }
  const file = new URL('../views/WorkOrdersView.vue', import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'))
  let code = compileScript(descriptor, { id: key }).content
  code = code.replace(/import \{ apiGet, apiSend \} from ['"][^'"]+['"]/, `const { apiGet, apiSend } = globalThis.${key}`)
  code = code.replace(/import (\w+) from ['"][^'"]+\.vue['"]/g, 'const $1 = {}')
  code = code.replace(/from (['"])([^'"]+)\1/g, (_, q, path) => `from ${JSON.stringify(path.startsWith('.') ? new URL(/\.[a-z]+$/.test(path) ? path : `${path}.js`, file).href : import.meta.resolve(path))}`)
  const Component = (await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)).default
  delete globalThis[key]
  let state
  await renderToString(createSSRApp({ setup() { state = Component.setup(reactive({ embedded: true, viewParams: {} }), { expose() {} }); return () => h('div') } }))
  await state.load()
  return { state, calls, sends, events, rows }
}

test('saved workstation roster resolves both reported orders without task assignment fields', async () => {
  const { state, calls, rows, events } = await setup()
  assert.ok(calls.includes('/api/production-roster/today?scope=all'))
  for (const row of rows) {
    assert.equal(state.workOrderTodo(row).title, '去烘焙')
    assert.match(state.workOrderTodo(row).detail, /测试负责人/)
    assert.equal(state.primaryActionLabel(row), '去烘焙')
  }
  state.openPrimaryAction(rows[0])
  assert.equal(events.at(-1).key, 'workstationView')
  assert.equal(events.at(-1).params.work_order_id, 19)
  assert.equal(events.at(-1).returnNavigation.key, 'workOrders')
})

test('unstarted work order editor preserves custom batch snapshots when reopening and saving', async () => {
  const { state } = await setup()
  const cap = { id: 7, workstation_id: 2, name: '15kg', batch_size_qty: 15, batch_size_unit: 'kg', standard_minutes: 18, hourly_rate: 102, status: 'active', applicable_operation_ids: [9] }
  state.workstationCapacities.value = [cap]
  const saved = { id: 84, sequence_no: 1, operation_id: 9, operation: '烘焙', workstation_capacity_id: 7, batch_size_qty: 18.7, custom_batch_size_qty: 18.7, batch_size_unit: 'kg', standard_minutes: 18, planned_input_qty: 37400, planned_batch_count: 2, scheduling_mode: 'batch' }
  state.openWorkOrderSplitDrawer({ ...order(11, [saved]), planned_g: 45113 })
  const split = state.workOrderSplitRows.value[0]
  assert.equal(split.custom_batch_size_qty, 18.7)
  assert.equal(split.planned_qty, 37.4)
  assert.equal(state.workOrderSplitInputError(split), '')
  const variance = state.workOrderVarianceLabel({ seq: 1, operation_id: 9 })
  assert.match(variance, /计划投入 45.113kg/)
  assert.match(variance, /已安排投入 37.4kg/)
  assert.match(variance, /少安排 7.713kg/)
  state.addWorkOrderCapacityPreset({ ...cap, id: 8, batch_size_qty: 18.7 })
  assert.equal(split.workstation_capacity_id, 7)
  const payload = buildWorkOrderOperationSplitPayload(state.workOrderSplitRows.value).items[0]
  assert.equal(payload.custom_batch_size_qty, 18.7)
  assert.equal(payload.planned_batch_count, 2)
  assert.equal(Object.hasOwn(payload, 'planned_qty'), false)
})

test('work order automatic splitting keeps existing arrangements when capacity units cannot convert', async () => {
  const { state } = await setup()
  state.workstationCapacities.value = [{ id: 7, workstation_id: 2, batch_size_qty: 15, batch_size_unit: '米', status: 'active', applicable_operation_ids: [9] }]
  const saved = { id: 84, sequence_no: 1, operation_id: 9, operation: '烘焙', workstation_capacity_id: 7, batch_size_qty: 18.7, custom_batch_size_qty: 18.7, batch_size_unit: 'kg', standard_minutes: 18, planned_input_qty: 37400, planned_batch_count: 2, scheduling_mode: 'batch' }
  state.openWorkOrderSplitDrawer({ ...order(11, [saved]), planned_g: 45113 })
  const before = JSON.stringify(state.workOrderSplitRows.value)
  state.autoSplitWorkOrderOperation({ seq: 1, operation_id: 9, operation: '烘焙' })
  assert.equal(JSON.stringify(state.workOrderSplitRows.value), before)
  assert.match(state.workOrderSplitError.value, /单位|换算/)
})

test('unattended or invalid overrides still open the required operation and explain roster setup', async () => {
  const data = roster(); data.assignments[0] = { ...data.assignments[0], employee_id: 0, unattended: true, reason: '主负责人休息，无替补' }
  data.assignments[1].override_invalid = true
  const { state, rows, events } = await setup(async () => data)
  assert.equal(state.workOrderTodo(rows[0]).title, '去烘焙')
  assert.match(state.workOrderTodo(rows[0]).detail, /主负责人休息/)
  assert.equal(state.primaryActionLabel(rows[0]), '去烘焙')
  state.openPrimaryAction(rows[0])
  assert.equal(events.at(-1).key, 'workstationView')
  assert.equal(events.at(-1).returnNavigation.params.work_order_id, 19)
})

test('unsaved week cannot use old assignment names as proof of current duty', async () => {
  const { state } = await setup(async () => ({ ...roster(), roster_version: 0 }))
  const row = order(1, [{ ...ops[0], assigned_to: '旧负责人' }])
  assert.equal(state.workOrderTodo(row).title, '去烘焙')
  assert.match(state.workOrderTodo(row).detail, /本周排班尚未保存/)
  assert.equal(state.primaryActionLabel(row), '去烘焙')
})

test('roster failure keeps orders visible and retry refreshes the actual roster', async () => {
  let fail = true
  const { state, rows } = await setup(async () => { if (fail) throw new Error('没有读取排班权限'); return roster() })
  assert.equal(state.rows.value.length, 2)
  assert.equal(state.workOrderTodo(rows[0]).title, '去烘焙')
  assert.match(state.workOrderTodo(rows[0]).detail, /没有读取排班权限/)
  assert.equal(state.primaryActionLabel(rows[0]), '去烘焙')
  state.openPrimaryAction(rows[0])
  assert.equal(state.workOrderTodo(rows[0]).title, '去烘焙')
  fail = false; await state.load()
})

test('closed tasks need no new staff and an empty order is not ready for receipt', async () => {
  const { state } = await setup()
  assert.equal(state.workOrderTodo(order(1, ops, 'completed')).title, '查看记录')
  assert.equal(state.workOrderTodo(order(1, ops, 'cancelled')).title, '已取消')
  assert.equal(state.workOrderTodo(order(1, ops.map(row => ({ ...row, status: 'completed' })))).title, '确认数量并入库')
  assert.equal(state.workOrderTodo(order(1, [])).title, '等待生成工序任务')
})

test('receipt button posts saved output directly without opening another form or navigating', async () => {
  const { state, sends, events } = await setup()
  const row = order(64, ops.map(item => ({ ...item, status: 'completed' })), 'partially_completed')
  await state.openPrimaryAction(row)
  assert.equal(state.executionHub.value.open, false)
  assert.equal(sends[0].path, '/api/production/legacy-review/preview')
  assert.equal(sends[1].path, '/api/produce/work-orders/64/receive-completed-output')
  assert.deepEqual(Object.keys(sends[1].body).sort(), ['expected_version', 'request_id'])
  assert.match(state.receiptMessage.value, /5\.6 kg/)
  assert.match(state.receiptMessage.value, /没有再次扣料/)
  assert.equal(events.length, 0)
})

test('running tasks retain execution state and handover matches only this task', async () => {
  const data = roster(); data.assignments[0].handover_task_ids = [99]
  const { state } = await setup(async () => data)
  const running = order(1, [{ ...ops[0], status: 'running' }], 'running')
  assert.equal(state.workOrderTodo(running).title, '继续烘焙')
  assert.equal(state.workOrderTodo(order(1, [{ ...ops[0], status: 'paused' }])).title, '继续烘焙')
  data.assignments[0].handover_task_ids = [21]; await state.load()
  assert.equal(state.workOrderTodo(running).title, '待工位交接')
  assert.equal(state.primaryActionLabel(running), '待工位交接')
})

test('legacy station names resolve only without ID; duplicate tasks count one station', async () => {
  const { state } = await setup()
  assert.equal(state.workOrderTodo(order(1, [{ ...ops[0], workstation_id: 0 }])).title, '去烘焙')
  assert.equal(state.workOrderTodo(order(1, [{ ...ops[0], workstation_id: 999 }])).title, '去烘焙')
  const data = roster(); data.assignments[0].employee_id = 0; data.assignments[0].unattended = true
  const other = await setup(async () => data)
  assert.equal(other.state.workOrderTodo(order(1, [ops[0], { ...ops[0], id: 23 }])).title, '去烘焙')
})

test('an older load cannot overwrite a newly saved roster', async () => {
  let resolveOld, count = 0
  const { state, rows } = await setup(async () => {
    count++
    if (count === 2) return new Promise(resolve => { resolveOld = resolve })
    return roster()
  })
  const oldLoad = state.load(); await state.load()
  resolveOld({ ...roster(), roster_version: 0 }); await oldLoad
  assert.equal(state.workOrderTodo(rows[0]).title, '去烘焙')
})

test('roast shortages take priority over opening a workstation and require a reason and production rights', async () => {
  const {state,rows,events,sends,calls} = await setup()
  const info = {required:1100, delivered:1010, unit:'g', planned:110, suggested:101, minimum:100, output_unit:'袋'}
  const row=rows[0]
  row.sales_spec_snapshot_json=JSON.stringify({roast_shortfall:info})
  assert.equal(state.primaryActionLabel(row),'核对少产差额')
  await state.openPrimaryAction(row)
  assert.equal(events.length,0)
  state.shortfallReview.value.note='按实收熟豆确认'
  await state.confirmShortfall()
  assert.equal(sends.length,0)
  state.actor.value={permissions:['production.run']}
  state.shortfallReview.value.note='  '
  await state.confirmShortfall()
  assert.equal(sends.length,0)
  state.shortfallReview.value.note='  按实收熟豆确认  '
  await Promise.all([state.confirmShortfall(),state.confirmShortfall()])
  assert.deepEqual(sends,[{path:'/api/produce/work-orders/19/confirm-roast-shortfall',body:{suggested:101,note:'按实收熟豆确认'}}])
  assert.equal(state.shortfallReview.value,null)
  assert.ok(calls.filter(url=>url.includes('/api/produce/work-orders')).length>=2)
  row.sales_spec_snapshot_json=JSON.stringify({roast_shortfall:{...info,suggested:98}})
  await state.openPrimaryAction(row)
  state.shortfallReview.value.note='确实低于最低量'
  await state.confirmShortfall()
  assert.equal(sends.length,1)
})

test('customer custom roast stays fixed after switching capacity units and reopening orders',async()=>{
  const {state}=await setup()
  const kg={id:501,workstation_id:100,name:'4kg',batch_size_qty:4,batch_size_unit:'kg',status:'active',applicable_operation_ids:[9]}
  const grams={...kg,id:502,workstation_id:101,name:'5000g',batch_size_qty:5000,batch_size_unit:'g'}
  state.workstationCapacities.value=[kg,grams]
  const operation={sequence_no:1,operation_id:9,operation:'烘焙'}
  const saved={...operation,workstation_capacity_id:501,batch_size_qty:3.625,custom_batch_size_qty:3.625,batch_size_unit:'kg',planned_input_qty:3625,planned_batch_count:1}
  const item={...order(18,[saved]),planned_g:3625,sales_spec_snapshot_json:JSON.stringify({roast_input_g:3625,roast_operation_id:9,roast_custom_g:3625})}
  state.openWorkOrderSplitDrawer(item)
  const split=state.workOrderSplitRows.value[0]
  split.workstation_capacity_id=502
  state.applyWorkOrderSplitCapacity(split)
  assert.equal(split.custom_batch_size_qty,3625)
  assert.equal(state.workOrderSplitInputError(split),'')
  assert.equal(buildWorkOrderOperationSplitPayload([split]).items[0].custom_batch_size_qty,3625)
  split.workstation_capacity_id=501
  state.applyWorkOrderSplitCapacity(split)
  assert.equal(split.custom_batch_size_qty,3.625)
})
