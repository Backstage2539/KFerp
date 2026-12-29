import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import { JSDOM } from 'jsdom'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/vue-shell/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement']) globalThis[key] = dom.window[key]
dom.window.HTMLDialogElement.prototype.showModal = function () { this.open = true }
dom.window.HTMLDialogElement.prototype.close = function () { this.open = false }
const { createApp, nextTick } = await import('vue')
const file = new URL('../views/OutsourceSettingsView.vue', import.meta.url)
const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file.pathname })
const code = compileScript(descriptor, { id: 'template-list', inlineTemplate: true }).content
  .replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => 'from ' + JSON.stringify(
    path.startsWith('.') ? new URL(path.endsWith('.js') ? path : path + '.js', file).href : import.meta.resolve(path)))
const { default: View } = await import('data:text/javascript;base64,' + Buffer.from(code).toString('base64'))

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
async function mount(t, initial = rows, status = 200) {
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
      specs: [{ product_id: 51, bom_spec_id: 61, product_name: '拼配', spec_name: '十袋装', inventory_unit: '盒' }], materials: [{ id: 24, name: '包装袋', unit: '个' }, { id: 25, name: '生豆', unit: 'kg' }],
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
  assert.match(find('dialog[open]').textContent, /十袋装/)
  await click('保存并发布新版本')
  assert.equal(state.posts[0].rules[0].combined_operation_id, 12)
  assert.equal(state.posts[0].rules[0].product_id, 51)
  assert.equal(state.posts[0].rules[0].bom_spec_id, 61)
  assert.equal(state.posts[0].rules[0].dynamic_processing, true)
  assert.equal(state.posts[0].rules[1].combined_operation_id || 0, 0)
})

test('已下架规格和未配置单独装盒的组合价均不能发布', async t => {
  const base = { id: 50, name: '制袋装盒', fee_type: 'processing', basis: 'actual_units', operation_id: 11,
    combined_operation_id: 12, dynamic_processing: true, billing_unit: '盒', product_id: 51, bom_spec_id: 73, unit_price: 12 }
  const state = await mount(t, [{ ...rows[0], rules: [base] }])
  await click('编辑')
  await click('保存并发布新版本')
  assert.equal(state.posts.length, 0)
  assert.match(find('dialog[open]').textContent, /商品规格已变更/)
  await fill('适用商品规格', '51/61')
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
  await fill('适用商品规格', '51/61')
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
