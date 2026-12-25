import test from 'node:test'
import assert from 'node:assert/strict'
import { applicableOperationCapacities, buildOperationCapacityAutoSplits } from './produce-plan.js'
test('processing 120 bags fits station A only; normal orders keep original candidates',()=>{
 const operation={operation_id:77,seq:1,operation:'制袋'}
 const item={id:135,planned_g:1200,sales_spec_count:120,processing_minimums:[{operation_id:77,workstation_id:9,minimum_qty:100,unit:'袋'},{operation_id:77,workstation_id:1,minimum_qty:150,unit:'袋'}]}
 const caps=[1,9].map(id=>({id,workstation_id:id,applicable_operation_ids:[77],scheduling_mode:'quantity',batch_size_qty:1,batch_size_unit:'件'}))
 assert.deepEqual(applicableOperationCapacities(operation,caps,item).map(x=>x.id),[9])
 assert.equal(buildOperationCapacityAutoSplits(item,operation,caps)[0].workstation_id,9)
 assert.equal(applicableOperationCapacities(operation,caps).length,2)
})

import { capacitySplitAvailabilityError } from './produce-plan.js'
import { minimumGroups, updateMinimumRule } from './workstation-minimums.js'

test('minimum editor groups by operation, unit and structural spec; cleared overrides inherit', () => {
  const bag = { operation_id: 5, kind: 'filter', weight_g: 10, unit: '袋' }
  const several = [{ ...bag, bom_spec_id: 2 }, { ...bag, bom_spec_id: 3 }, { ...bag, operation_id: 6 },
    ...[5, 10].map(bags_per_box => ({ ...bag, unit: '盒', kind: 'carton', bags_per_box }))]
  let rows = updateMinimumRule([], { operation_id: 5, unit: '袋' }, '100')
  const groups = () => minimumGroups(5, several, rows)
  assert.equal(groups().length, 2)
  assert.equal(groups()[0].specs.length, 1)
  assert.equal(groups()[0].specs[0].products.length, 2)
  assert.equal(groups()[1].specs.length, 2)
  assert.equal(groups()[1].value, '')
  rows = updateMinimumRule(rows, bag, '150')
  assert.equal(groups()[0].specs[0].value, 150)
  rows = updateMinimumRule(rows, bag, '')
  assert.equal(groups()[0].specs[0].value, '')
  assert.equal(groups()[0].value, 100)
})

test('roast preset excludes custom quantities and different batch sizes', () => {
  const op = { operation_id: 10, seq: 1 }
  const item = { planned_g: 3200, sales_spec_snapshot_json: '{"roast_input_g":4000,"roast_operation_id":10}' }
  const caps = [2,4,5].map(id => ({ id, workstation_id:id, applicable_operation_ids:[10], scheduling_mode:'batch', batch_size_qty:id, batch_size_unit:'kg', status:'active' }))
  assert.deepEqual(applicableOperationCapacities(op,caps,item).map(c=>c.id),[4])
  const [row] = buildOperationCapacityAutoSplits(item,op,caps)
  assert.equal(row.planned_qty,4)
  assert.equal(row.planned_batch_count,1)
  assert.equal(capacitySplitAvailabilityError(row,item,op,caps),'')
  assert.match(capacitySplitAvailabilityError({...row,custom_batch_size_qty:4},item,op,caps),/整批/)
})

test('quantity capacity without batch size still checks minimum on each split', () => {
  const op={operation_id:7,seq:1}
  const item={sales_spec_count:120,processing_minimums:[{operation_id:7,workstation_id:5,minimum_qty:100,unit:'袋'}]}
  const caps=[{id:2,workstation_id:5,applicable_operation_ids:[7],scheduling_mode:'quantity',batch_size_qty:0,batch_size_unit:'袋',status:'active'}]
  const [row]=buildOperationCapacityAutoSplits(item,op,caps)
  assert.equal(row.planned_qty,120)
  assert.match(capacitySplitAvailabilityError({...row,planned_qty:60},item,op,caps),/最低生产量为 100 袋/)
})
