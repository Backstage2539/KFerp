import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { menuGroups, menuMap } from './menu-ia.js'
test('production only exposes processing rates and product creator supports the processing publication choice', () => {
  assert.ok(
    menuGroups
      .find((g) => g.id === 'production')
      .items.some((x) => x.key === 'processingManagement' && x.label === '代加工费用模板'),
  )
  assert.ok(menuMap.outsourceSettings)
  const shell = readFileSync(new URL('../App.vue', import.meta.url), 'utf8')
  const run = readFileSync(new URL('../views/ProductCreatorRunView.vue', import.meta.url), 'utf8')
  assert.match(shell, /processingManagement:\s*OutsourceSettingsView/)
  assert.match(run, /ProductCreatorCustomerPicker/)
  assert.match(run, /用于代加工/)
})
