import test from 'node:test'
import assert from 'node:assert/strict'
import * as plan from './produce-plan.js'

const item = { id: 11, planned_g: 103797, spec_g: 1000, sales_spec_count: 103.797 }
const op = { seq: 1, operation_id: 9, operation: '烘焙' }
const cap = { id: 7, workstation_id: 2, workstation: '布勒', name: '20kg', batch_size_qty: 20, batch_size_unit: 'kg', standard_minutes: 25, hourly_rate: 102, applicable_operation_ids: [9], status: 'active' }
const row = { production_plan_item_id: 11, operation_seq: 1, operation_id: 9, workstation_capacity_id: 7, ...cap, planned_qty: 100, planned_batch_count: 5 }

test('integer batches drive quantities, time, cost and count-only wire payload', () => {
  const changed = plan.withCapacityBatchCount(row, 6)
  const metrics = plan.plannedCapacitySplitMetrics(changed)
  assert.equal(metrics.planned_qty, 120)
  assert.equal(metrics.planned_batch_count, 6)
  assert.equal(metrics.planned_minutes, 150)
  assert.equal(metrics.planned_operation_cost, 255)
  const payload = plan.buildProductionPlanOperationSplitPayload([changed]).items[0]
  assert.equal(payload.planned_batch_count, 6)
  assert.equal(Object.hasOwn(payload, 'planned_qty'), false)
  assert.ok(plan.productionPlanSplitBatchCards(changed).every(batch => batch.planned_qty === 20 && !batch.underfilled))
})

test('invalid batch input stays invalid and is never silently rounded or removed', () => {
  for (const input of ['', 0, -1, 1.5, 'abc', Infinity]) {
    const changed = plan.withCapacityBatchCount(row, input)
    assert.match(plan.capacitySplitInputError(changed), /正整数/)
    assert.throws(() => plan.buildProductionPlanOperationSplitPayload([changed]), /正整数/)
  }
})

test('take all rounds up in weight/count units and replaces only the same task and operation', () => {
  for (const [target, capacity, count, qty] of [
    [item, cap, 6, 120],
    [{ ...item, planned_g: 100000 }, cap, 5, 100],
    [{ ...item, planned_g: 400 }, { ...cap, batch_size_qty: 200, batch_size_unit: 'g' }, 2, 400],
    [{ ...item, sales_spec_count: 103 }, { ...cap, batch_size_qty: 20, batch_size_unit: '件', cost_method: 'piece', piece_rate: 0.2 }, 6, 120],
  ]) {
    const selected = { ...row, ...capacity, workstation_capacity_id: capacity.id }
    const otherTask = { ...row, production_plan_item_id: 12 }
    const otherOp = { ...row, operation_seq: 2 }
    const rows = plan.takeAllCapacityBatches([selected, { ...row, workstation_capacity_id: 8 }, otherTask, otherOp], selected, target)
    assert.equal(rows.length, 3)
    assert.ok(rows.includes(otherTask) && rows.includes(otherOp))
    const result = rows.find(split => split.production_plan_item_id === 11 && split.operation_seq === 1)
    assert.equal(result.planned_batch_count, count)
    assert.equal(result.planned_qty, qty)
  }
})

test('automatic integer splitting chooses a single profile with the smallest excess', () => {
  const rows = plan.buildOperationCapacityAutoSplits(item, op, [cap, { ...cap, id: 8, batch_size_qty: 3 }, { ...cap, id: 9, batch_size_qty: 2 }], { wholeBatches: true })
  assert.deepEqual(rows.map(r => [r.workstation_capacity_id, r.planned_qty, r.planned_batch_count]), [[9,104,52]])
})

test('legacy partial rows stay unchanged until edited; capacity changes preserve batch count', () => {
  const legacy = { ...row, planned_qty: 3.797, planned_batch_count: 1 }
  assert.equal(plan.isLegacyPartialCapacitySplit(legacy), true)
  assert.equal(plan.buildProductionPlanOperationSplitPayload([legacy]).items[0].planned_qty, 3.797)
  assert.equal(plan.applyCapacityBatchSnapshot(legacy, { ...cap, name: '新名称', hourly_rate: 110 }, true).planned_qty, 3.797)
  const resized = plan.applyCapacityBatchSnapshot(legacy, { ...cap, batch_size_qty: 12 }, true)
  assert.equal(resized.planned_qty, 12)
  const switched = plan.applyCapacityBatchSnapshot(row, { ...cap, batch_size_qty: 12 })
  assert.equal(switched.planned_qty, 60)
  assert.equal(switched.planned_batch_count, 5)
})

test('repeated use of the same operation is isolated by frozen sequence', () => {
 assert.equal(plan.capacitySplitMatchesOperation({ operation_seq: 2, operation_id: 9 }, { seq: 1, operation_id: 9 }), false)
 assert.equal(plan.capacitySplitMatchesOperation({ operation_seq: 1, operation_id: 9 }, { seq: 1, operation_id: 9 }), true)
})

test('explicit edits use current capacity even when an old draft carries a frozen size', () => {
 const current = { ...cap, batch_size_qty: 12 }
 const edited = plan.withCapacityBatchCount(row, 6, current)
 assert.equal(edited.planned_qty, 72)
 const rows = plan.takeAllCapacityBatches([row], row, item, current)
 assert.equal(rows[0].planned_batch_count, 9)
 assert.equal(rows[0].planned_qty, 108)
 assert.equal(row.planned_qty, 100)
})

test('saved rows without operation id validate against the frozen task sequence', () => {
 const target = { ...item, process_snapshot_json: JSON.stringify({ operations: [op] }) }
 const saved = { ...row, operation_id: 0, operation: op.operation }
 assert.equal(plan.capacitySplitAvailabilityError(saved, target, { ...saved, seq: 1 }, [cap]), '')
})

test('24 and 20 kg use four full 6 kg batches, exact ties prefer fewer batches', () => {
  const capacities = [15, 6, 3].map((size, i) => ({ ...cap, id: 70+i, workstation_id: i+2, batch_size_qty: size }))
  for (const [kg, choices] of [[24, capacities], [20, capacities.slice(0, 2)]]) {
    const rows = plan.buildOperationCapacityAutoSplits({ id: 1, planned_g: kg*1000 }, op, choices, { wholeBatches: true })
    assert.deepEqual(rows.map(r => [r.workstation_capacity_id, r.planned_qty, r.planned_batch_count]), [[71,24,4]])
  }
})

test('capacity navigation waits for supplier routes and preserves repeated operations', () => {
  const item = (id, names) => ({ id, process_snapshot_json: JSON.stringify({ operations: names.map((operation, i) => ({ seq: i+1, operation })) }) })
  const detail = { items: [item(1,['包装']),item(2,['包装']),item(3,['烘焙','色选'])], manufacturing_plan: {edges:[{ supplier_plan_item_id:3, consumer_plan_item_id:2 }]}}
  const groups = plan.buildProductionPlanCapacityGroups(detail)
  assert.deepEqual(groups.map(g => g.operation),['烘焙','色选','包装'])
  assert.equal(groups[2].tasks.length, 2)
  const repeated = plan.buildProductionPlanCapacityGroups({ items: [item(4,['色选','研磨','色选'])] })
  assert.deepEqual(repeated.map(g => g.operation), ['色选','研磨','色选'])
  assert.equal(new Set(repeated.map(g => g.key)).size, 3)
})

test('quantity-mode split keeps the exact incoming weight and deterministic tied choices', () => {
  const quantity = { ...cap, scheduling_mode:'quantity', batch_size_qty:1, throughput_per_hour:80 }
  const rows = plan.buildOperationCapacityAutoSplits({ id:1, planned_g:20375 }, op, [
    { ...quantity, workstation_id:8, id:4 }, { ...quantity, workstation_id:2, id:6 },
  ])
  assert.deepEqual(rows.map(row => [row.workstation_capacity_id,row.planned_qty,row.throughput_per_hour]), [[6,20.375,80]])
  assert.equal(rows[0].batch_input,undefined)
})

test('repeated operations use their own sequence coverage and saved route positions', () => {
  const item = { id:5, process_snapshot_json:JSON.stringify({ operations:[
    {seq:3,operation_id:1,operation:'分选'}, {seq:1,operation_id:1,operation:'分选'}, {seq:2,operation_id:3,operation:'研磨'},
  ]}) }
  const coverage = [1,3].map(seq => ({ production_plan_item_id:5, operation_id:1, operation_seq:seq, required_qty:seq*2 }))
  const groups = plan.buildProductionPlanCapacityGroups({items:[item]}, {operation_coverage:coverage})
  assert.deepEqual(groups.map(group=>[group.operation,group.tasks[0].required_qty]), [['分选',2],['研磨',0],['分选',6]])
})

const roastTask = (presets, custom = 0) => {
  const planned_g = presets.reduce((a,b)=> a+b, custom)
  return { id: 468, planned_g, planned_output_g: planned_g * .8,
    sales_spec_snapshot_json: JSON.stringify({roast_operation_id:9,roast_input_g:planned_g,roast_preset_g:presets,roast_custom_g:custom}) }
}
const roastCaps = [
  {...cap,id:31,batch_size_qty:3},
  {...cap,id:32,batch_size_qty:4000,batch_size_unit:'g'},
  {...cap,id:33,batch_size_qty:5},
  {...cap,id:34,batch_size_qty:3.75,status:'inactive'},
  {...cap,id:35,batch_size_qty:3.75,workstation_status:'inactive'},
  {...cap,id:36,batch_size_qty:3.75,scheduling_mode:'quantity'},
  {...cap,id:37,batch_size_qty:3.75,applicable_operation_ids:[5]},
  {...cap,id:38,batch_size_qty:3750,batch_size_unit:'袋'},
]
test('confirmed roast presets and a custom load remain separate single batches, even on one oven',()=>{
  const target = roastTask([3000,4000],3750)
  const rows = plan.buildOperationCapacityAutoSplits(target,op,roastCaps)
  assert.deepEqual(rows.map(r=>[r.workstation_capacity_id,r.planned_batch_count,r.planned_qty,r.custom_batch_size_qty]),
    [[31,1,3,undefined],[32,1,4000,undefined],[32,1,3750,3750]])
  assert.equal(rows.reduce((g,r)=>g+plan.plannedCapacitySplitMetrics(r).planned_qty_g,0),10750)
  for(const r of rows)assert.equal(plan.capacitySplitAvailabilityError(r,target,op,roastCaps),'')
  const payload=plan.buildProductionPlanOperationSplitPayload(rows)
  assert.deepEqual(payload.items.map(row=>row.custom_batch_size_qty),[undefined,undefined,3750])
  assert.deepEqual(plan.applicableOperationCapacities(op,roastCaps,target,rows[0]).map(c=>c.id),[31])
  assert.deepEqual(plan.applicableOperationCapacities(op,roastCaps,target,rows[2]).map(c=>c.id),[31,32,33])
  for(const changes of [{planned_batch_count:2},{planned_qty:3710},{custom_batch_size_qty:3710},{custom_batch_size_qty:null}]){
    assert.match(plan.capacitySplitAvailabilityError({...rows[2],...changes},target,op,roastCaps),/烘焙/)
  }
})

test('custom roast keeps exact grams even beyond presets, invalid or missing batches never generate a partial schedule',()=>{
  const target=roastTask([],12505)
  const [row]=plan.buildOperationCapacityAutoSplits(target,op,roastCaps)
  assert.equal(row?.planned_qty,12.505)
  assert.equal(row.custom_batch_size_qty,12.505)
  assert.equal(row.planned_batch_count,1)
  assert.equal(plan.capacitySplitAvailabilityError(row,target,op,roastCaps),'')
  const invalid=roastTask([4000,5000],3750)
  const lacking=roastCaps.filter(c=>c.id!==32)
  assert.deepEqual(plan.buildOperationCapacityAutoSplits(invalid,op,lacking),[])
  assert.match(plan.operationCapacityAutoSplitError(invalid,op,lacking),/4000 g/)
  const inconsistent={...target,sales_spec_snapshot_json:JSON.stringify({roast_operation_id:9,roast_input_g:12000,roast_preset_g:[3000],roast_custom_g:9500})}
  assert.deepEqual(plan.buildOperationCapacityAutoSplits(inconsistent,op,roastCaps),[])
})
