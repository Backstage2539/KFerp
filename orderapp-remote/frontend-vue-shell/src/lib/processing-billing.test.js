import fs from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import assert from 'node:assert/strict'

const view = fs.readFileSync(path.resolve('src/views/OutsourceSettingsView.vue'), 'utf8')
const billing = fs.readFileSync(path.resolve('src/views/ProcessingBillingView.vue'), 'utf8')
const basis = fs.readFileSync(path.resolve('src/lib/processing-fee-basis.js'), 'utf8')
const app = fs.readFileSync(path.resolve('src/App.vue'), 'utf8')
const menu = fs.readFileSync(path.resolve('src/lib/menu-ia.js'), 'utf8')

test('outsource settings edits immutable processing billing rules for all supported actual bases', () => {
  for (const marker of [
    'actual_input_kg',
    'actual_output_kg',
    'actual_minutes',
    'actual_units',
    'fixed_per_work_order',
    'factory_material_actual_cost',
    '保存并发布新版本',
    '当前发布版本',
  ]) {
    assert.match(view + basis, new RegExp(marker))
  }
})

test('outsource settings previews and confirms completed customer work order bills', () => {
  for (const marker of [
    '/api/finance/customer-processing-billing/candidates',
    '/api/finance/customer-processing-billing/preview',
    '/api/finance/customer-processing-billing/confirm',
    '选择客户',
    '选择已完工工单',
    '预览账单',
    '确认生成并推送账单',
  ]) {
    assert.match(billing, new RegExp(marker))
  }
  assert.match(view, /async function loadTemplates\(\)[\s\S]*apiGet\('\/api\/outsource\/templates'\)/)
  assert.match(billing, /async function loadBillingOptions\(\)[\s\S]*apiGet\('\/api\/finance\/customer-processing-billing\/options'\)/)
  assert.doesNotMatch(billing, /\/api\/customer-fulfillment\/customers/)
})

test('template maintenance and finance billing permissions fail independently', () => {
  assert.match(view, /当前账号没有代加工模板维护权限/)
  assert.doesNotMatch(view, /api\/finance\/customer-processing-billing/)
  assert.match(billing, /当前账号没有代加工账单查看权限/)
  assert.doesNotMatch(billing, /api\/outsource\/templates/)
  for (const source of [view, billing]) assert.match(source, /err.status === 403/)
})

test('finance users can reach processing billing without the settings-only view gate', () => {
  assert.match(app, /processingBilling:\s*ProcessingBillingView/)
  assert.match(menu, /key:\s*'processingBilling',\s*label:\s*'代加工账单'/)
})

test('outsource settings manages confirmed processing bill payment reversal and immutable adjustments', () => {
  for (const marker of [
    '/api/finance/customer-processing-billing/runs?',
    '/pay',
    '/reverse',
    '/adjustments',
    '账单生命周期',
    '登记付款',
    '冲销账单',
    '新增调整单',
    '原账单计算快照不会被修改',
    'roasting',
    'labor',
    'material',
  ]) {
    assert.match(billing, new RegExp(marker))
  }
})

test('新模板出账按工单分别对比本批预计和实际金额，历史工单不显示分批信息', async () => {
  const { processingBatchSummaries } = await import('./processing-batch-summary.js')
  const rows = processingBatchSummaries({
    work_orders: [
      { work_order_id: 5, dynamic_processing: true, estimated_amount: 87.04 },
      { work_order_id: 6, dynamic_processing: true, estimated_amount: 0.30 },
      { work_order_id: 7 },
    ],
    lines: [{ work_order_id: 5, amount: 70.5 }, { work_order_id: 7, amount: 100 },
      { work_order_id: 6, amount: 0.1 }, { work_order_id: 6, amount: 0.2 }, { work_order_id: 5, amount: 11.25 }],
  })
  assert.equal(rows.length, 2)
  assert.equal(rows[0].actual, 81.75)
  assert.equal(rows[0].difference, -5.29)
  assert.equal(rows[1].difference, 0)
  for (const word of ['原下单', '本批计划', '实际入库', '现货', '新制', '预估', '差额', '锁价']) assert.ok(billing.includes(word), word)
})
