import assert from 'node:assert/strict'
import test from 'node:test'
import { componentURL } from './test-component-url.js'
import { JSDOM } from 'jsdom'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/vue-shell/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement']) globalThis[key] = dom.window[key]
dom.window.HTMLDialogElement.prototype.showModal = function () { this.open = true }
dom.window.HTMLDialogElement.prototype.close = function () { this.open = false }
const { createApp, nextTick } = await import('vue')
const { default: View } = await import(componentURL('../views/OutsourceSettingsView.vue', {
  '../components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
}))

const rule = {
  id: 33, name: '烘焙费', fee_type: 'roasting', basis: 'actual_input_kg', operation_id: 8,
  operation_name: '烘焙', billing_unit: 'kg', tiers: [{ min_quantity: 0, unit_price: 9 }, { min_quantity: 20, unit_price: 7.1234 }],
}
const rows = [
  { id: 21, name: '常规加工', current_version_no: 3, is_default: true, roast_unit_price: 6, rules: [rule] },
  { id: 12, name: '旧包装', rules: [] },
]
const settle = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const find = selector => document.querySelector(selector)
const button = name => [...document.querySelectorAll('button')].find(btn => btn.textContent.trim() === name)
async function click(name) {
  assert.ok(button(name), '找不到按钮 ' + name)
  button(name).click()
  await settle()
}
async function fill(label, value) {
  const field = [...document.querySelectorAll('dialog[open] label')].find(el => el.textContent.trim().startsWith(label))?.querySelector('input,select')
  assert.ok(field, '找不到字段 ' + label)
  field.value = value
  field.dispatchEvent(new window.Event(field.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await nextTick()
}
const spec = { product_id: 51, bom_spec_id: 61, product_name: '拼配', spec_name: '十袋装', inventory_unit: '盒' }
const specInputs = () => [...document.querySelectorAll('.scope-fields [role=combobox]')]
async function searchSpecs(query, index = 0) {
  const input = specInputs()[index]
  assert.ok(input, '适用商品规格应支持输入搜索')
  input.focus()
  input.value = query
  input.dispatchEvent(new window.Event('input', { bubbles: true }))
  await nextTick()
  return [...input.closest('.scope-fields').querySelectorAll('[role=option]')]
}
async function chooseSpec(query, index = 0) {
  const matches = await searchSpecs(query, index)
  assert.equal(matches.length, 1, '预期精确匹配 ' + query)
  matches[0].dispatchEvent(new window.MouseEvent('mousedown', { bubbles: true }))
  await settle()
}
async function mount(t, initial = rows, status = 200, specs = [spec]) {
  const state = { rows: initial, status, requests: [], posts: [] }
  globalThis.fetch = async (url, options) => {
    state.requests.push(new URL(url).pathname)
    if (options.method === 'POST') {
      const body = JSON.parse(options.body)
      state.posts.push(body)
      if (state.error) return Response.json({ error: state.error }, { status: 400 })
      state.rows = [{ ...body, id: 54, current_version_no: 1 }]
      return Response.json({ ok: true })
    }
    return Response.json({
      rows: state.rows, operations: [{ id: 8, name: '烘焙' }, { id: 11, name: '装盒' }, { id: 12, name: '制袋' }],
      specs, materials: [{ id: 24, name: '包装袋', unit: '个' }, { id: 25, name: '生豆', unit: 'kg' }],
    }, { status: state.status })
  }
  const app = createApp(View)
  app.mount('#app')
  t.after(() => app.unmount())
  await settle()
  return state
}

test('首页直接浏览模板与当前版本，展开核对工序和每档价格，不显示表单', async t => {
  await mount(t)
  assert.equal(find('input'), null)
  assert.match(document.body.textContent, /常规加工.*默认.*V3.*烘焙费.*旧包装.*历史模板/s)
  const toggle = find('button[aria-expanded="false"]')
  toggle.click()
  await settle()
  assert.equal(toggle.getAttribute('aria-expanded'), 'true')
  assert.match(document.body.textContent, /实际投入.*烘焙.*20.*7\.1234/s)
  toggle.click()
  await settle()
  assert.doesNotMatch(document.body.textContent, /7\.1234/)
})

test('编辑取消不会改动已发布规则，新增重新初始化，重名时不发布', async t => {
  const state = await mount(t)
  await click('编辑')
  assert.match(find('dialog[open]').textContent, /编辑模板/)
  assert.equal(find('dialog input').value, '常规加工')
  await fill('费用名称', '临时')
  await fill('单价', '99')
  await click('取消')
  await click('常规加工')
  assert.equal(find('dialog input[type=number]:not(:disabled)').value, '9')
  await click('取消')
  await click('新增模板')
  assert.equal(find('dialog input').value, '')
  assert.equal(find('dialog input[type=checkbox]').checked, false)
  await fill('模板名称', ' 常规加工 ')
  await fill('费用名称', '包装费')
  await click('保存并发布新版本')
  assert.match(find('dialog[open]').textContent, /已存在/)
  assert.equal(state.posts.length, 0)
})

test('空列表新增，保存失败保留输入，重试成功后关闭并重新读取', async t => {
  const state = await mount(t, [])
  assert.match(document.body.textContent, /暂无模板/)
  await click('新增模板')
  await fill('模板名称', '新方案')
  await fill('费用名称', '加工费')
  await fill('单价', '2.3')
  await click('增加阶梯')
  state.error = '请检查阶梯'
  await click('保存并发布新版本')
  assert.match(find('dialog[open]').textContent, /请检查阶梯/)
  assert.equal(find('dialog input').value, '新方案')
  state.error = ''
  await click('保存并发布新版本')
  assert.equal(find('dialog[open]'), null)
  assert.match(document.body.textContent, /新方案.*V1/s)
  assert.deepEqual(state.requests, Array(4).fill('/app/api/outsource/templates'))
  assert.deepEqual(state.posts[1].rules[0].tiers, [{ min_quantity: 0, unit_price: 2.3 }, { min_quantity: 1, unit_price: 2.3 }])
})

test('厂供物料实际净用量只提交固定单价，旧价格与默认状态保留', async t => {
  const state = await mount(t)
  await click('编辑')
  await fill('计费来源', 'factory_material_consumed')
  assert.equal(button('增加阶梯'), undefined)
  await fill('工厂原料', '24')
  await fill('单价', '0.25')
  await click('保存并发布新版本')
  const body = state.posts[0]
  assert.equal(body.is_default, true)
  assert.equal(body.roast_unit_price, 6)
  assert.deepEqual(body.rules[0], {
    name: '烘焙费', fee_type: 'material', basis: 'factory_material_consumed', material_id: 24,
    unit_price: 0.25, operation_id: 0, billing_unit: '个', sort_order: 10,
  })
})

test('无权限时仅提供重新检查，恢复后可新增', async t => {
  const state = await mount(t, [], 403)
  assert.match(document.body.textContent, /没有代加工模板维护权限/)
  assert.equal(button('新增模板'), undefined)
  state.status = 200
  await click('重新检查')
  await click('新增模板')
  assert.ok(find('dialog[open]'))
})

test('切换到厂供净用量再切回，不丢失原工序、类型、单价和阶梯', async t => {
  const state = await mount(t)
  await click('编辑')
  await fill('计费来源', 'factory_material_consumed')
  await fill('工厂原料', '24')
  await fill('单价', '1.25')
  await fill('计费来源', rule.basis)
  await click('保存并发布新版本')
  const saved = state.posts[0].rules[0]
  assert.equal(saved.fee_type, rule.fee_type)
  assert.equal(saved.operation_id, rule.operation_id)
  assert.deepEqual(saved.tiers, rule.tiers)
  assert.equal(saved.material_id, undefined)
})

test('历史厂供物料保留按克计价，换料必须重新确认单价', async t => {
  const material = { id: 88, basis: 'factory_material_consumed', fee_type: 'material', name: '原料费', material_id: 25, billing_unit: '克', unit_price: 0.03 }
  const state = await mount(t, [{ ...rows[0], rules: [material] }])
  await click('编辑')
  assert.match(find('dialog[open]').textContent, /克/)
  await fill('工厂原料', '24')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /单价/)
  await click('取消')
  await click('编辑')
  await click('保存并发布新版本')
  assert.equal(state.posts[0].rules[0].billing_unit, '克')
  assert.equal(state.posts[0].rules[0].unit_price, 0.03)
})

test('组合价和单独装盒绑定具体工序及已发布规格，编辑后保留上游工序和规格身份', async t => {
  const combo = { id: 35, name: '制袋装盒', fee_type: 'processing', basis: 'actual_units', operation_id: 11,
    operation_name: '装盒', combined_operation_id: 12, combined_operation_name: '制袋', dynamic_processing: true,
    billing_unit: '盒', product_id: 51, bom_spec_id: 61, product_name: '拼配', spec_name: '十袋装', unit_price: 12 }
  const pure = { ...combo, id: 36, combined_operation_id: 0, name: '仅装盒', unit_price: 2 }
  const state = await mount(t, [{ ...rows[0],rules:[combo,pure] }])
  await click('编辑')
  assert.match(find('dialog[open]').textContent, /按下单量锁价/)
  assert.match(find('.selected-specs').textContent, /十袋装.*51\/61/)
  await click('保存并发布新版本')
  assert.equal(state.posts[0].rules[0].combined_operation_id, 12)
  assert.equal(state.posts[0].rules[0].product_id, 51)
  assert.equal(state.posts[0].rules[0].bom_spec_id, 61)
  assert.equal(state.posts[0].rules[0].dynamic_processing, true)
  assert.equal(state.posts[0].rules[1].combined_operation_id || 0, 0)
})

test('已下架规格和未配置单独装盒的组合价均不能发布', async t => {
  const base = { id: 50, name: '制袋装盒', fee_type: 'processing', basis: 'actual_units', operation_id: 11,
    combined_operation_id: 12, dynamic_processing: true, billing_unit: '盒', product_id: 51, bom_spec_id: 73, product_name: '旧拼配', spec_name: '旧盒装', unit_price: 12 }
  const state = await mount(t, [{ ...rows[0], rules: [base] }])
  await click('编辑')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /商品规格已变更/)
  assert.match(find('.scope-fields').textContent, /旧拼配.*旧盒装.*请重新选择/)
  await chooseSpec('拼配 十袋装')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('footer').textContent, /移除失效项/)
  find('.spec-chip.invalid .remove-spec').click()
  await settle()
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /请增加同一装盒工序/)
})

test('新增单独装盒需主动填写单价，关闭锁价不能悄悄丢掉已指定的规格', async t => {
  const state = await mount(t)
  await click('新增模板')
  await fill('模板名称', '新盒装')
  find('dialog[open] .lock-setting input').click()
  await settle()
  await fill('费用名称', '单独装盒')
  await fill('计费来源', 'actual_units')
  await fill('适用工序', '11')
  await fill('计价单位', '盒')
  await chooseSpec('拼配 十袋装')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /请填写完整的起计量和单价/)
  await fill('单价', '2')
  find('dialog[open] .lock-setting input').click()
  await settle()
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /清除商品规格/)
  find('dialog[open] .lock-setting input').click()
  await settle()
  await click('保存并发布新版本')
  assert.equal(state.posts[0].rules[0].unit_price, 2)
})

const scopedSpecs = [
  { ...spec, owner_customer_id: 3, owner_customer_name: '其他客户', processing_price_template_id: 90 },
  { ...spec, product_id: 52, bom_spec_id: 62, product_name: '共享拼配', owner_customer_id: 0 },
  { ...spec, product_id: 53, bom_spec_id: 63, owner_customer_id: 4, owner_customer_name: '达雅咖啡', processing_price_template_id: 21, spec_code: 'BOM-SPEC-000063' },
  { ...spec, product_id: 54, bom_spec_id: 64, product_name: '手封挂耳', owner_customer_id: 5, owner_customer_name: '同模板客户', processing_price_template_id: 21 },
  { ...spec, product_id: 53, bom_spec_id: 65, spec_name: '227G袋装', inventory_unit: '袋', owner_customer_id: 4, owner_customer_name: '达雅咖啡', processing_price_template_id: 21 },
]
const locked = { ...rule, dynamic_processing: true }
test('按模板 ID 优先列出所有关联客户，商品、客户、规格和编号可组合搜索，改名另存不沿用关联', async t => {
  const state = await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  const options = await searchSpecs('')
  assert.equal(options.length, 6)
  assert.match(options[0].textContent, /通用价/)
  for (const option of options.slice(1, 4)) assert.match(option.textContent, /关联客户/)
  assert.match(options[1].textContent, /达雅咖啡/)
  assert.match(options[2].textContent, /同模板客户/)
  assert.equal((await searchSpecs('达雅咖啡')).length, 2)
  assert.equal((await searchSpecs('拼配  十袋装')).length, 3)
  assert.equal((await searchSpecs('227g')).length, 1)
  assert.equal((await searchSpecs('bom-spec-000063')).length, 1)
  assert.equal((await searchSpecs('53/63')).length, 1)
  await fill('模板名称', '另存为新模板')
  for (const option of await searchSpecs('')) assert.doesNotMatch(option.textContent, /关联客户/)
  await chooseSpec('达雅 拼配 十袋装')
  assert.match(find('.scope-fields').textContent, /已选.*十袋装（盒）.*53\/63/)
  await click('保存并发布新版本')
  const saved = state.posts[0].rules[0]
  assert.equal(saved.product_id, 53)
  assert.equal(saved.bom_spec_id, 63)
  assert.equal(saved.owner_customer_id, undefined)
  assert.equal(saved.processing_price_template_id, undefined)
  assert.deepEqual(saved.tiers, rule.tiers)
})

test('多条规则的搜索互不影响，无匹配、清空关键词或取消搜索保留原有其他客户规格', async t => {
  const existing = { ...locked, ...spec }
  const state = await mount(t, [{ ...rows[0], rules: [existing, { ...locked, id: 44 }] }], 200, scopedSpecs)
  await click('编辑')
  assert.match(find('.selected-specs').textContent, /拼配.*51\/61/)
  assert.match(specInputs()[1].closest('.spec-picker').querySelector('.spec-summary').textContent, /通用价/)
  assert.equal((await searchSpecs('绝对没有')).length, 0)
  assert.match(find('.scope-fields').textContent, /没有匹配/)
  find('.scope-fields .select-clear').click()
  await settle()
  specInputs()[0].dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  await nextTick()
  assert.match(find('.selected-specs').textContent, /拼配.*51\/61/)
  await chooseSpec('共享', 1)
  await searchSpecs('达雅')
  await click('保存并发布新版本')
  assert.deepEqual(state.posts[0].rules.map(r => [r.product_id, r.bom_spec_id]), [[51, 61], [52, 62]])
})

test('所有规格都能找到，明确选通用价后才清除规格，兼容未带归属的旧接口', async t => {
  const many = Array.from({ length: 105 }, (_, n) => ({ ...spec, product_id: n + 100, product_name: '商品' + n }))
  const state = await mount(t, [{ ...rows[0], rules: [{ ...locked, ...spec }] }], 200, [spec, ...many])
  await click('编辑')
  assert.equal((await searchSpecs('')).length, 107)
  await chooseSpec('商品104')
  assert.match(find('.selected-specs').textContent, /商品104/)
  await chooseSpec('通用价')
  assert.equal(find('.selected-specs'), null)
  await click('保存并发布新版本')
  const saved = state.posts[0].rules[0]
  assert.equal(saved.product_id, undefined)
  assert.equal(saved.bom_spec_id, undefined)
  assert.equal(saved.dynamic_processing, true)
})

test('中文输入法确认不选中候选，Esc 只收起列表，Tab 离开恢复原选择', async t => {
  await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  await searchSpecs('达雅')
  const input = specInputs()[0]
  const key = (key, isComposing = false) => input.dispatchEvent(new window.KeyboardEvent('keydown', { key, isComposing, bubbles: true, cancelable: true }))
  assert.equal(find('.scope-fields .select-clear').getAttribute('aria-label'), '清空搜索')
  key('Enter', true)
  await nextTick()
  assert.equal(input.getAttribute('aria-expanded'), 'true')
  assert.equal(key('Escape'), false)
  await nextTick()
  assert.equal(input.value, '')
  assert.equal(find('.spec-summary').textContent, '通用价')
  assert.equal(input.getAttribute('aria-expanded'), 'false')
  await searchSpecs('挂耳')
  key('Tab')
  await nextTick()
  assert.equal(input.value, '')
  assert.equal(find('.spec-summary').textContent, '通用价')
  assert.equal(input.getAttribute('aria-expanded'), 'false')
})

test('点展开箭头把焦点从单价转到搜索框，方向键使高亮规格保持可见', async t => {
  await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  find('dialog input[type=number]:not(:disabled)').focus()
  find('.scope-fields .select-toggle').click()
  await nextTick()
  const input = specInputs()[0]
  assert.equal(document.activeElement, input, '点箭头后直接输入应进入搜索框')
  const target = find('.scope-fields [role=option]:nth-child(2)')
  let scrolled = false
  target.scrollIntoView = () => { scrolled = true }
  input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
  await settle()
  assert.equal(target.classList.contains('active'), true)
  assert.equal(scrolled, true)
})

const removeButtons = () => [...document.querySelectorAll('.spec-picker .remove-spec')]
test('一条规则连续勾选多个商品及同商品不同规格，清空搜索不丢选，发布再编辑仍为一条', async t => {
  const state = await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  const choices = await searchSpecs('达雅')
  for (const option of choices) {
    option.dispatchEvent(new window.MouseEvent('mousedown', { bubbles: true }))
    await settle()
    assert.equal(option.getAttribute('aria-selected'), 'true')
    assert.equal(specInputs()[0].value, '达雅')
  }
  assert.equal(find('[role=listbox]').getAttribute('aria-multiselectable'), 'true')
  find('.scope-fields .select-clear').click()
  await settle()
  assert.equal(document.querySelectorAll('[role=option][aria-selected=true]').length, 2)
  await chooseSpec('共享')
  specInputs()[0].dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  await settle()
  assert.equal(removeButtons().length, 3)
  await click('保存并发布新版本')
  const saved = state.posts[0].rules
  assert.deepEqual(saved.map(r => [r.product_id, r.bom_spec_id, r.spec_group, r.sort_order]),
    [[53,63,1,10], [53,65,1,20], [52,62,1,30]])
  for (const item of saved) assert.deepEqual(item.tiers, rule.tiers)
  assert.equal(find('.count').textContent, '1 条')
  find('button.preview').click()
  await settle()
  assert.equal(document.querySelectorAll('.breakdown .scope-name').length, 3)
  await click('编辑')
  assert.equal(specInputs().length, 1)
  assert.equal(removeButtons().length, 3)
  removeButtons()[1].click()
  await settle()
  await chooseSpec('共享')
  await click('保存并发布新版本')
  assert.deepEqual(state.posts[1].rules.map(r => [r.product_id, r.bom_spec_id, r.spec_group]), [[53,63,undefined]])
})

test('移除最后一项需显式选择通用价或其他规格，键盘连续勾选不关闭列表', async t => {
  const state = await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  await searchSpecs('达雅')
  for (const key of ['Enter', 'ArrowDown', 'Enter']) {
    specInputs()[0].dispatchEvent(new window.KeyboardEvent('keydown', { key, bubbles: true }))
    await nextTick()
  }
  assert.equal(removeButtons().length, 2)
  removeButtons()[0].dispatchEvent(new window.Event('pointerdown', { bubbles: true }))
  await nextTick()
  assert.equal(specInputs()[0].getAttribute('aria-expanded'), 'true', '按下移除按钮时不能因列表收起而移动目标')
  for (const button of removeButtons()) { button.click(); await settle() }
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('footer').textContent, /通用价/)
  await chooseSpec('通用价')
  await click('保存并发布新版本')
  assert.equal(state.posts[0].rules.length, 1)
  assert.equal(state.posts[0].rules[0].product_id, undefined)
})

test('历史独立规则同名同价也不合并，失效规格必须逐项处理，取消后原组保持', async t => {
  const old = { ...locked, product_id: 92, bom_spec_id: 732, product_name: '已下架咖啡', spec_name: '旧规格', spec_group: 1 }
  const rules = [old, { ...locked, ...spec, id: 34, spec_group: 1 }, { ...locked, ...scopedSpecs[2], id: 35 }, { ...locked, ...scopedSpecs[1], id: 36 }]
  const state = await mount(t, [{ ...rows[0], rules }], 200, scopedSpecs)
  await click('编辑')
  assert.equal(specInputs().length, 3)
  await chooseSpec('手封')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('.spec-picker').textContent, /已下架咖啡.*92\/732.*已失效/)
  removeButtons()[0].click()
  await settle()
  await click('取消')
  await click('编辑')
  assert.match(find('.spec-picker').textContent, /已下架咖啡/)
  assert.equal(removeButtons().length, 4)
})

test('多选组合价需每个规格都有单独装盒价，允许分规则覆盖', async t => {
  const base = { ...locked, fee_type: 'packaging', basis: 'actual_units', operation_id: 11, billing_unit: '盒' }
  const rules = [{ ...base, ...spec, combined_operation_id: 12 }, { ...base, ...spec, id: 6 }, { ...base, ...scopedSpecs[1], id: 7 }]
  const state = await mount(t, [{ ...rows[0], rules }], 200, scopedSpecs)
  await click('编辑')
  await chooseSpec('共享')
  await chooseSpec('手封')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('footer').textContent, /单独装盒/)
  await chooseSpec('手封', 1)
  await click('保存并发布新版本')
  assert.deepEqual(state.posts[0].rules.map(r => [r.bom_spec_id, r.spec_group]), [[61,1],[62,1],[64,1],[61,2],[64,2],[62,undefined]])
})

test('多选切换到厂供净用量只保存一条材料费，不带分组和规格', async t => {
  const state = await mount(t, [{ ...rows[0], rules: [{...locked,...spec}] }], 200, scopedSpecs)
  await click('编辑')
  await chooseSpec('手封')
  assert.equal(removeButtons().length, 2)
  await fill('计费来源', 'factory_material_consumed')
  await fill('工厂原料', '24')
  await fill('单价', '0.25')
  await click('保存并发布新版本')
  const saved = state.posts[0].rules
  assert.equal(saved.length, 1)
  assert.equal(saved[0].material_id, 24)
  assert.equal(saved[0].spec_group, undefined)
  assert.equal(saved[0].product_id, undefined)
})

test('多选用鼠标勾选后高亮跟随，清空搜索或重新打开后按回车不会误选通用价', async t => {
  const state = await mount(t, [{ ...rows[0], rules: [locked] }], 200, scopedSpecs)
  await click('编辑')
  const options = await searchSpecs('')
  const input = specInputs()[0]
  const key = async key => {
    input.dispatchEvent(new window.KeyboardEvent('keydown', { key, bubbles: true }))
    await settle()
  }
  options[3].dispatchEvent(new window.MouseEvent('mousedown', { button: 2, bubbles: true }))
  await settle()
  assert.equal(removeButtons().length, 0)
  for (const option of options.slice(1, 3)) {
    option.dispatchEvent(new window.MouseEvent('mousedown', { bubbles: true }))
    await settle()
    assert.equal(input.getAttribute('aria-activedescendant'), option.id)
  }
  await searchSpecs('达雅')
  find('.scope-fields .select-clear').click()
  await settle()
  await key('Enter')
  await key('Escape')
  input.click()
  await settle()
  await key('Enter')
  await click('保存并发布新版本')
  assert.deepEqual(state.posts[0].rules.map(r => r.bom_spec_id), [63,64])
})
