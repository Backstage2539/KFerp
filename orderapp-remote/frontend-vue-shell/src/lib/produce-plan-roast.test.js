import test from 'node:test'
import assert from 'node:assert/strict'
import { applicableOperationCapacities, buildOperationCapacityAutoSplits, capacitySplitAvailabilityError } from './produce-plan.js'

test('customer packing can use any matching active station regardless of old per-station settings', () => {
  const operation = {operation_id:77,seq:1,operation:'制袋'}
  const item = {id:135,planned_g:1200,sales_spec_count:120,inventory_unit:'袋',output_type:'product',
    process_snapshot_json:JSON.stringify({operations:[operation]}),sales_spec_snapshot_json:'{"roast_request_id":71}',
    processing_minimums:[{operation_id:77,workstation_id:9,minimum_qty:100,unit:'袋'}]}
  const caps = [1,9].map(id=>({id,workstation_id:id,status:'active',applicable_operation_ids:[77],scheduling_mode:'quantity',batch_size_qty:0,batch_size_unit:'件'}))
  assert.deepEqual(applicableOperationCapacities(operation,caps,item).map(x=>x.id),[1,9])
  assert.equal(buildOperationCapacityAutoSplits(item,operation,caps)[0].workstation_id,1)
  assert.equal(applicableOperationCapacities(operation,caps).length,2)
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

test('each split must fit the confirmed item and the last operation uses compatible piece capacity', () => {
  const op={operation_id:7,seq:2}
  const first={operation_id:6,seq:1}
  const item={sales_spec_count:120,planned_g:1200,inventory_unit:'袋',output_type:'product',
    process_snapshot_json:JSON.stringify({operations:[op,first]}),sales_spec_snapshot_json:'{"roast_request_id":71}'}
  const caps=['袋','盒','kg','件'].map((unit,id)=>({id:id+1,workstation_id:5,applicable_operation_ids:[6,7],scheduling_mode:unit==='kg'?'batch':'quantity',batch_size_qty:unit==='kg'?1:0,batch_size_unit:unit,status:'active'}))
  assert.deepEqual(applicableOperationCapacities(op,caps,item).map(c=>c.batch_size_unit),['袋','件'])
  assert.ok(applicableOperationCapacities(first,caps,item).some(c=>c.batch_size_unit==='kg'))
  const material={...item,output_type:'material',inventory_unit:'kg'}
  assert.ok(applicableOperationCapacities(op,caps,material).some(c=>c.batch_size_unit==='kg'))
  const [row]=buildOperationCapacityAutoSplits(item,op,caps)
  assert.equal(row.planned_qty,120)
  assert.equal(capacitySplitAvailabilityError({...row,planned_qty:1},item,op,caps),'')
  assert.match(capacitySplitAvailabilityError({...row,planned_qty:1.5},item,op,caps),/整/)
  assert.match(capacitySplitAvailabilityError({...row,planned_qty:121},item,op,caps),/120/)
})
