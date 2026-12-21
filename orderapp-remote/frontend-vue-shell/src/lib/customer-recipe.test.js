import test from 'node:test'
import assert from 'node:assert/strict'
import {recipeDifferences} from './customer-recipe.js'
import {isReusedOutput} from './product-creator-execution-plan.js'

test('客户引用配方时跳过工厂原配方的建档节点', () => {
  const node = {id:'powder', kind:'material',config:{data_role:'output'}}
  assert.equal(isReusedOutput({version:8},node,{powder:{action:'customer_recipe'}}),true)
})

test('烘焙出成率变化时列出原值与新值并保留相同研磨参数', () => {
  const roast = {id: 2, name: '熟豆', is_semi_finished: true, version_id: 1, material_loss_rate: 0.15}
  const powder = {id: 3, name: '咖啡粉', is_semi_finished: true, version_id: 2,
    special_attrs_json: '{"grind":"medium"}', inputs: [roast], items: [{consume_unit: 'ratio_pct', ratio_pct: 100}]}
  const current = {...powder, inputs: [{...roast, version_id: 3, material_loss_rate: 0.17}]}
  const changes = recipeDifferences({target: {previous: powder}, current})
  assert.ok(changes.some(line => line.includes('熟豆') && line.includes('85% → 83%')))
  assert.ok(changes.every(line => !line.includes('grind')))
})
