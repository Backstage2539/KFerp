import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
const source = name => fs.readFileSync(new URL(name, import.meta.url), 'utf8')
test('购豆磨粉的备料和草稿重算入口', () => {
 const workspace = source('../components/ProductionPlanDetailWorkspace.vue')
 const preparation = source('../components/ProductionPreparation.vue')
 assert.ok(workspace.includes('重算物料供应'))
 assert.ok(preparation.includes('等待前道烘焙'))
})

import { isPurchasedGrindingTask } from './produce-plan.js'
test('只有按销售行独立研磨的物料展示熟豆投料', () => {
 const sale = { purchase_source_item_id: 19 }
 assert.equal(isPurchasedGrindingTask({ output_type:'material', sales_spec_snapshot_json:JSON.stringify(sale) }),true)
 assert.equal(isPurchasedGrindingTask({ output_type:'product', sales_spec_snapshot_json:sale }),false)
 assert.equal(isPurchasedGrindingTask({ output_type:'material', sales_spec_snapshot_json:'{}' }),false)
})
