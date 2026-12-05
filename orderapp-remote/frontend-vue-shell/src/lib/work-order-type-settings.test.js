import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { menuGroups, menuMap } from './menu-ia.js'
import { newWorkOrderType, previewInputGrams, publicationPayload } from './work-order-type-settings.js'
test('production menu groups type configuration with independent price maintenance', () => {
  assert.ok(
    menuGroups
      .find((g) => g.id === 'production')
      .items.some((x) => x.key === 'processingManagement' && x.label === '代加工管理'),
  )
  assert.ok(menuMap.outsourceSettings)
  const view = readFileSync(new URL('../views/ProcessingManagementView.vue', import.meta.url), 'utf8')
  assert.match(view, /代加工配置/)
  assert.match(view, /代加工费用模板/)
  assert.match(view, /productCreator/)
  assert.match(view, /returnNavigation/)
})
test('type preview rounds up to the gram and publication preserves exact scope and route identity', () => {
  const p = newWorkOrderType()
  assert.equal(previewInputGrams(p, 10), 11765)
  const data = publicationPayload(
    { ...p, name: '新配方', operation_step_id: 14, all_customers: false, customer_ids: [8], revision: 4 },
    [{ id: 14, parent_id: 11 }],
  )
  assert.equal(data.route_id, 11)
  assert.deepEqual(data.customer_ids, [8])
  assert.equal(data.revision, 4)
  assert.equal(data.yield_rate, 0.85)
})
