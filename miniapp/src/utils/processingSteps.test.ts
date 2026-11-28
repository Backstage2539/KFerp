import { expect, it } from 'vitest'
import { mergeProcessingTargetLines } from './customerFulfillment'

it('retains selected processing steps when specs match and quantities are combined',()=>{
 const base={product_id:2,bom_spec_id:7,bom_variant_id:9,spec_g:0,qty:1}
 const lines=[{...base,operation_step_ids:[8]},{...base,operation_step_ids:[9]},{...base,operation_step_ids:[8]}]
 const result=mergeProcessingTargetLines(lines)
 expect(result.map(r=>[r.operation_step_ids,r.qty])).toEqual([[[8],2],[[9],1]])
})
