import test from 'node:test'
import assert from 'node:assert/strict'
import { buildMaterialBatch } from './material-batch.js'

const defaults = { ownerType: 'customer', customerID: 17, supplyMode: 'customer_supplied', unit: 'kg', templateID: 3, groupKey: '11:6' }
const groups = [
  { key: '11:6', group_id: 11, group_item_id: 6, customer_catalog_node_id: 70 },
  { key: '11:8', group_id: 11, group_item_id: 8, customer_catalog_node_id: 99 },
]
const fields = [{ field_key: '产区' }]

test('batch rows inherit owner defaults and retain each overridden customer node, unit and industry value', () => {
  const body = buildMaterialBatch(defaults, [{ name: '豆 A', fields: { 产区: '云南' } }, { name: '袋 B', unit: '袋', groupKey: '11:8', supplyMode: 'purchase' }], groups, fields)
  assert.deepEqual(Object.keys(body).sort(), ['industry_field_template_id', 'owner_customer_id', 'owner_type', 'rows'])
  assert.equal(body.owner_customer_id, 17)
  assert.equal(body.rows[0].customer_catalog_node_id, 70)
  assert.equal(body.rows[0].unit, 'kg')
  assert.equal(body.rows[0].supply_mode, 'customer_supplied')
  assert.deepEqual(body.rows[0].industry_fields, [{ field_key: '产区', value_text: '云南' }])
  assert.equal(body.rows[1].customer_catalog_node_id, 99)
  assert.equal(body.rows[1].unit, '袋')
  assert.equal(body.rows[1].supply_mode, 'purchase')
  assert.equal('code' in body.rows[0], false)
})

test('batch rejects an unnamed row and an unavailable customer classification with its one-based index', () => {
  assert.throws(() => buildMaterialBatch(defaults, [{name:'豆 A'}, {batchNo:'LOT'}], groups, fields), /第 2 行.*名称/)
  assert.throws(() => buildMaterialBatch(defaults, [{name:'豆 A', groupKey:'99:9'}], groups, fields), /第 1 行.*分组/)
})
