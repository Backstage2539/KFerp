import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const designer = readFileSync(new URL('../views/ProductCreatorView.vue', import.meta.url), 'utf8')
const runtime = readFileSync(new URL('../views/ProductCreatorRunView.vue', import.meta.url), 'utf8')

test('V7 designer removes material presets while historical V6 runtime retains them', () => {
  assert.doesNotMatch(designer, /默认物料行|addDefaultMaterialRow|selectedDefaultMaterialRows/)
  assert.match(designer, /changeMaterialSupplyMode\(selectedNode.id, \$event.target.value\)/)
  assert.match(runtime, /workflowVersion.value === 6 \? node.config\?\.default_rows/)
  assert.match(runtime, /action: workflowVersion.value === 6 \? 'create' : 'reuse'/)
})

test('V6 run rows apply material name variables and estimate purchased cost without mutating reused objects', () => {
  assert.match(runtime, /generatedMaterialRowName\(node, row\)/)
  assert.match(runtime, /恢复模板命名/)
  assert.match(runtime, /仅修改本次运行/)
  assert.match(runtime, /row\.supply_mode === 'purchase'[\s\S]*暂估采购单价/)
  assert.match(runtime, /row\.action === 'reuse'[\s\S]*已选择：\{\{ selectedMaterialLabel\(row\) \}\}/)
  assert.match(runtime, /archiveClassificationLabel\(row, 'material_catalog'/)
})

test('V6 classification drawer scopes active choices to the object type and route/source wording is explicit', () => {
  const picker = readFileSync(new URL('../components/BusinessGroupClassificationPicker.vue', import.meta.url), 'utf8')
  assert.match(picker, /搜索分类名称或完整路径/)
  assert.match(runtime, /BusinessGroupClassificationPicker[^\n]+:groups="classificationPickerGroups"/)
  assert.match(runtime, /availableClassificationGroups\(usage, otherUsage, classificationScopeOwner.value\)/)
  assert.match(picker, /usageKey: props.usageKey/)
  assert.match(runtime, /classification_group_id: groupID/)
  assert.match(runtime, /classification_customer_node_id: customerNodeID/)
  assert.match(runtime, /使用连线工艺/)
  assert.match(runtime, /使用模板预设工艺/)
  assert.match(runtime, /使用规格与包材模板工艺/)
  assert.match(runtime, /来源配方对象 \*/)
})

test('creator shows customer material source and defaults customer owned new inputs', async () => {
  const { readFile } = await import('node:fs/promises')
  const source = await readFile(new URL('../views/ProductCreatorRunView.vue', import.meta.url), 'utf8')
  assert.match(source, /value="customer_supplied">客户物料/)
  assert.match(source, /customerID > 0 && \(!values\.supply_mode \|\| values\.supply_mode === 'purchase'\).*customer_supplied/)
})

test('模板和运行默认归属共用可搜索选择，保留模板字段锁定及运行档案继承', () => {
  const templateOwner = designer.slice(designer.indexOf('默认归属'), designer.indexOf('商品规格与默认规格'))
  const runOwner = runtime.slice(runtime.indexOf('本次建品归属'), runtime.indexOf('</section>', runtime.indexOf('本次建品归属')))
  for (const section of [templateOwner, runOwner]) {
    assert.match(section, /<ProductCreatorCustomerPicker/)
    assert.doesNotMatch(section, /<select\b/)
    assert.match(section, /@owner-change=/)
  }
  assert.match(templateOwner, /allow-deferred/)
  assert.match(templateOwner, /isFieldFixed\('owner'\)/)
  assert.match(templateOwner, /isFieldFixed\('customer_id'\)/)
  assert.doesNotMatch(runOwner, /allow-deferred/)
  assert.match(runtime, /values.action !== 'reuse' && !values.owner_override/)
})
