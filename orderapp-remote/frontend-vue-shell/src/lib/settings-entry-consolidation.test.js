import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { menuMap, menuGroups, primaryMenuKeys } from './menu-ia.js'

test('production owns processing fee templates and finance owns billing', () => {
  const keys = primaryMenuKeys(menuGroups)

  assert.deepEqual(menuGroups.filter(group => group.items.some(row => row.key === 'processingManagement')).map(group => group.id), ['production'])
  assert.deepEqual(menuGroups.filter(group => group.items.some(row => row.key === 'processingBilling')).map(group => group.id), ['finance'])
  assert.equal(menuMap.outsourceSettings.title, '代加工费用模板')
  assert.equal(keys.includes('costingSettings'), false)
  assert.ok(menuMap.outsourceSettings)
  assert.equal(menuMap.costingSettings, undefined)
  assert.ok(keys.includes('companyProfile'))
  assert.ok(keys.includes('productPriceManagement'))
})

test('company settings embeds shared seal asset settings', () => {
  const source = readFileSync(new URL('../views/CompanyProfileView.vue', import.meta.url), 'utf8')

  assert.match(source, /import CompanySealSettingsView from '.\/CompanySealSettingsView\.vue'/)
  assert.match(source, /<CompanySealSettingsView\s+embedded\s+:closable="false"/)
  assert.match(source, /公司资料与公章/)
})

test('product price management does not embed obsolete costing parameters', () => {
  const source = readFileSync(new URL('../views/ProductSettingsView.vue', import.meta.url), 'utf8')
  const priceManagement = source.match(/<div v-show="showProductPriceManagementPane"[\s\S]*?<div v-if="productDrawerOpen"/)?.[0] || ''

  assert.doesNotMatch(source, /CostingSettingsPanel/)
  assert.doesNotMatch(priceManagement, /成本参数设置|cost-parameters/)
})

test('outsource compatibility remains while obsolete costing route is removed', () => {
  const source = readFileSync(new URL('../App.vue', import.meta.url), 'utf8')

  assert.doesNotMatch(source, /CostingSettingsView|costingSettings:/)
  assert.match(source, /outsourceSettings:\s*OutsourceSettingsView/)
})
