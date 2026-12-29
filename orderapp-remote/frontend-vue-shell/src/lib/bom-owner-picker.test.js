import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')

const bom = componentURL('../views/BomView.vue', {
  '../components/BusinessGroupInlineWorkspace.vue': 'data:text/javascript,' + encodeURIComponent('export default {inheritAttrs:false,render(){return this.$slots["toolbar-extra"]?.()}}'),
  '../components/BomVariantMoveButtons.vue': componentURL('../components/BomVariantMoveButtons.vue'),
  '../components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
})
const Settings = (await import(componentURL('../views/ProductionSettingsView.vue', { './BomView.vue': bom }))).default
const Templates = (await import(componentURL('../views/SpecTemplatesView.vue', { './BomView.vue': bom }))).default
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const workspace = { workspaceMode: 'customer', customerContextId: 42, customerContextLabel: '乙店' }

async function mount(t, component, props, writes = []) {
  const requests = []
  const templates = [{ id: 1, name: '公共模板', owner_customer_id: 0 }, { id: 2, name: '甲店模板', owner_customer_id: 41 }, { id: 3, name: '乙店模板', owner_customer_id: 42 }]
  for (const row of templates) {
    row.versions = [{ id: row.id * 10, version_no: 'V001', status: 'published' }, { id: row.id * 10 + 1, version_no: 'V002', status: 'draft' }]
    row.variants = [{ name: '挂耳', items: [{ component_type: 'material', material_id: 0 }] }]
  }
  const previous = globalThis.fetch
  globalThis.fetch = async (url, init) => {
    const path = String(url)
    requests.push(path)
    let data = []
    if (path.includes('/api/customers?')) data = { rows: [
      { id: 41, name: '甲店', active: true }, { id: 42, name: '乙店', contact: '小乙', phone: '13300002222' },
      { id: 43, name: '停用', active: false }, { id: 44, name: '工厂自营' },
    ] }
    if (path.includes('/api/bom/products')) data = [
      { id: 201, name: '甲店挂耳', customer_id: 41 }, { id: 202, name: '乙店挂耳', customer_id: 42 },
    ]
    if (path.includes('/api/bom/materials')) data = [
      { id: 301, name: '工厂滤袋', owner_customer_id: 0 }, { id: 302, name: '乙店外袋', owner_customer_id: 42 }, { id: 303, name: '甲店外袋', owner_customer_id: 41 },
    ]
    if (path.includes('/production-bom-spec-templates') && init.method === 'POST') {
      const payload = JSON.parse(init.body)
      writes.push(payload)
      data = { id: 4, ...payload, versions: [{ id: 41, status: 'draft', version_no: 'V001' }] }
      templates.push(data)
    } else if (path.includes('/production-bom-spec-templates')) {
      const match = path.match(/templates\/(\d+)/)
      data = match ? templates.find(row => row.id === Number(match[1])) : templates
    }
    return { ok: true, status: 200, json: async () => data }
  }
  const app = createApp(component, props)
  t.after(() => { app.unmount(); globalThis.fetch = previous; window.localStorage.clear() })
  app.mount(document.querySelector('#app'))
  await flush()
  return requests
}

test('BOM 归属可直接搜索客户，切换仅工厂、全部时请求分别使用 0、无参数', async (t) => {
  const requests = await mount(t, Settings, { viewParams: { tab: 'bom' } })
  const input = document.querySelector('.bom-owner-filters input[role=combobox]')
  assert.ok(input, 'BOM 归属应直接展开可搜索候选项')
  const options = () => [...document.querySelectorAll('.bom-owner-filters [role=option]')]
  const choose = async (index) => { options()[index].dispatchEvent(new MouseEvent('mousedown')); await flush() }
  const lastRequest = () => requests.filter(path => path.includes('/production-boms?')).at(-1)
  input.focus()
  await flush()
  assert.deepEqual(options().map(item => item.textContent.trim()), ['全部', '仅工厂', '甲店', '乙店'])
  input.value = '小乙 2222'
  input.dispatchEvent(new Event('input'))
  await flush()
  assert.deepEqual(options().map(item => item.textContent.trim()), ['乙店'])
  await choose(0)
  assert.match(lastRequest(), /owner_customer_id=42$/)
  const toggle = document.querySelector('.bom-owner-filters .select-toggle')
  toggle.click()
  await flush()
  await choose(1)
  assert.match(lastRequest(), /owner_customer_id=0$/)
  toggle.click()
  await flush()
  await choose(0)
  assert.doesNotMatch(lastRequest(), /owner_customer_id/)
})

test('客户视图生产配置只打开归属当前客户的 BOM，不接受残留的工厂页签和客户参数', async (t) => {
  const requests = await mount(t, Settings, { ...workspace, viewParams: { tab: 'operations', owner_customer_id: 41 } })
  assert.deepEqual([...document.querySelectorAll('[role=tab]')].map(item => item.textContent.trim()), ['生产 BOM'])
  assert.match(document.querySelector('.bom-owner-filters').textContent, /乙店/)
  assert.equal(document.querySelector('.bom-owner-filters input'), null)
  assert.ok(requests.some(path => path.includes('/production-boms?status=all&owner_customer_id=42')))
  assert.ok(!requests.some(path => path.includes('/customers?')))
})

test('客户规格与包材模板列表、详情和打开参数均限定当前客户，不能打开上次其他客户模板', async (t) => {
  const requests = await mount(t, Templates, { ...workspace, viewParams: { spec_template_id: 2, spec_template_version_id: 11 } })
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=42')))
  assert.ok(!requests.some(path => /production-bom-spec-templates\/[12]/.test(path)))
  assert.match(document.body.textContent, /乙店模板/)
  assert.doesNotMatch(document.body.textContent, /甲店模板|公共模板/)
  assert.equal(document.querySelector('.spec-template-detail'), null, '指定模板不可用时不能自动代选别的模板')
  assert.match(document.body.textContent, /当前客户.*指定的规格与包材模板/)
})

test('从规格与包材模板返回生产 BOM 时保留工厂筛选，不混淆全部与仅工厂', async t => {
  await mount(t, Settings, { viewParams: { tab: 'bom', owner_customer_id: 0 } })
  let detail
  window.addEventListener('kferp:navigate-view', event => { detail = event.detail }, { once: true })
  const open = () => [...document.querySelectorAll('button')].find(button => button.textContent.trim() === '规格与包材模板').click()
  open()
  assert.deepEqual(detail.returnNavigation.params, { tab: 'bom', owner_customer_id: 0 })
  document.querySelector('.bom-owner-filters .select-clear').click()
  await flush()
  window.addEventListener('kferp:navigate-view', event => { detail = event.detail }, { once: true })
  open()
  assert.deepEqual(detail.returnNavigation.params, { tab: 'bom' })
})

test('重名客户显示公司和编号，归属值仍是唯一客户 ID', async () => {
  const { ownershipFilterOptions } = await import('./ownership-filter.js')
  const options = ownershipFilterOptions([
    { id: 41, name: '同名', company_name: '甲公司' }, { id: 42, name: '同名', company_name: '乙公司' },
  ], { includeAll: false })
  assert.deepEqual(options.slice(1).map(row => [row.label, row.value]), [
    ['同名 · 甲公司 #41', 'customer:41'], ['同名 · 乙公司 #42', 'customer:42'],
  ])
})

test('重新点已选归属可直接换客户，输入搜索词才过滤候选', async t => {
  await mount(t, Settings, { viewParams: { tab: 'bom', owner_customer_id: 42 } })
  const input = document.querySelector('.bom-owner-filters input[role=combobox]')
  assert.equal(input.value, '乙店')
  input.focus()
  await flush()
  assert.equal(document.querySelectorAll('.bom-owner-filters [role=option]').length, 4)
})

async function selectByName(selector, name) {
  const root = document.querySelector(selector)
  root.querySelector('input[role=combobox]').click()
  await flush()
  const option = [...root.querySelectorAll('[role=option]')].find(row => row.textContent.includes(name))
  assert.ok(option, '未找到选项 ' + name)
  option.dispatchEvent(new MouseEvent('mousedown'))
  await flush()
}

test('规格与包材模板默认仅工厂，指定客户后只列本客户模板，包材允许工厂通用', async t => {
  const requests = await mount(t, Templates, {})
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=0')))
  assert.match(document.body.textContent, /公共模板/)
  assert.doesNotMatch(document.body.textContent, /甲店模板|乙店模板/)
  await selectByName('.spec-template-owner', '乙店')
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=42')))
  assert.match(document.querySelector('.spec-template-detail').textContent, /乙店模板/)
  assert.doesNotMatch(document.body.textContent, /甲店模板|公共模板/)
  document.querySelector('.spec-component-row .spec-material-picker input[role=combobox]').focus()
  await flush()
  const options = document.querySelector('.spec-component-row [role=listbox]').textContent
  assert.match(options, /工厂滤袋/)
  assert.match(options, /乙店外袋/)
  assert.doesNotMatch(options, /甲店外袋/)
  document.querySelector('.spec-template-owner .select-clear').click()
  await flush()
  assert.equal(document.querySelector('.spec-template-detail'), null)
  assert.equal(document.querySelector('.spec-template-create button').disabled, true)
  assert.ok(!requests.some(path => path.endsWith('/production-bom-spec-templates')))
})

test('从创建器带客户归属新建，焦点在新名称，提交归属正确且支持返回', async t => {
  const writes = []
  const navigation = { key: 'productCreatorRun', label: '返回商品创建器', params: { run_id: 99 } }
  await mount(t, Templates, { viewParams: { ownerCustomerId: 42, createSpecTemplate: true, return_navigation: navigation } }, writes)
  const input = document.querySelector('.spec-template-create input')
  assert.ok(input && document.activeElement === input)
  assert.equal(document.querySelector('.spec-template-owner input').value, '乙店')
  assert.equal(document.querySelector('.spec-template-detail'), null)
  input.value = '挂耳小包装'
  input.dispatchEvent(new Event('input'))
  await flush()
  document.querySelector('.spec-template-create button').click()
  await flush()
  assert.deepEqual(writes, [{ name: '挂耳小包装', owner_customer_id: 42 }])
  assert.match(document.querySelector('.spec-template-detail').textContent, /挂耳小包装/)
  assert.doesNotMatch(document.body.textContent, /甲店模板|公共模板/)
  let detail
  window.addEventListener('kferp:navigate-view', event => { detail = event.detail }, { once: true })
  document.querySelector('.bom-return-button').click()
  assert.deepEqual(detail, { key: navigation.key, params: navigation.params })
})

test('已有链接只带模板和版本时按实际归属定位，复制到另一客户后打开对应列表与草稿', async t => {
  const writes = []
  await mount(t, Templates, { viewParams: { spec_template_id: 2, spec_template_version_id: 20 } }, writes)
  assert.equal(document.querySelector('.spec-template-owner input')?.value, '甲店')
  assert.match(document.querySelector('.version-row-list .active').textContent, /V001/)
  document.querySelector('.spec-template-version-editor button').click()
  await flush()
  await selectByName('.spec-template-version-editor form', '乙店')
  document.querySelector('.spec-template-version-editor form [type=submit]').click()
  await flush()
  assert.deepEqual(writes, [{ name: '甲店模板 - 副本', owner_customer_id: 42, source_version_id: 20 }])
  assert.equal(document.querySelector('.spec-template-owner input').value, '乙店')
  assert.match(document.querySelector('.spec-template-detail').textContent, /甲店模板 - 副本/)
  assert.match(document.querySelector('.spec-template-list').textContent, /乙店模板/)
  assert.equal(document.querySelectorAll('.spec-template-list-row').length, 2)
})

test('BOM 不限归属时，按所选产出排列客户和工厂通用模板，换客户不保留原模板', async t => {
  const requests = await mount(t, Settings, { viewParams: { tab: 'bom' } })
  const create = [...document.querySelectorAll('button')].find(row => row.textContent.trim() === '新建生产 BOM')
  create.click()
  await flush()
  await selectByName('.bom-record-form', '乙店挂耳')
  assert.ok(!requests.some(path => path.endsWith('/production-bom-spec-templates')))
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=42&include_factory=true')))
  const select = document.querySelector('.bom-spec-template-field select')
  assert.deepEqual([...select.options].map(row => row.value), ['0', '30', '10'])
  assert.match(select.options[1].textContent, /乙店/)
  assert.match(select.options[2].textContent, /工厂/)
  select.value = '30'
  select.dispatchEvent(new Event('change'))
  await flush()
  await selectByName('.bom-record-form', '甲店挂耳')
  assert.deepEqual([...select.options].map(row => row.value), ['0', '20', '10'])
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=41&include_factory=true')))
  assert.equal(select.value, '0')
  assert.ok(document.querySelector('.bom-create-spec-row'))
})

test('客户视图锁定归属，即使创建器带另一客户参数也只能为当前客户新建模板', async t => {
  const writes = []
  const requests = await mount(t, Templates, { ...workspace, viewParams: { ownerCustomerId: 41, createSpecTemplate: true } }, writes)
  assert.equal(document.querySelector('.spec-template-owner'), null)
  const input = document.querySelector('.spec-template-create input')
  input.value = '乙店挂耳'
  input.dispatchEvent(new Event('input'))
  await flush()
  document.querySelector('.spec-template-create button').click()
  await flush()
  assert.deepEqual(writes, [{ name: '乙店挂耳', owner_customer_id: 42 }])
  assert.ok(!requests.some(path => path.includes('owner_customer_id=41')))
  assert.doesNotMatch(document.body.textContent, /甲店模板|公共模板/)
})

test('手动新建 BOM 可逐行移动，输入内容及默认项跟随规格，首尾按钮不可越界', async t => {
  await mount(t, Settings, { viewParams: { tab: 'bom' } })
  const button = name => [...document.querySelectorAll('button')].find(el => el.textContent.trim() === name)
  const rows = () => [...document.querySelectorAll('.bom-create-spec-row')]
  const up = row => row.querySelector('button[aria-label^="上移规格"]')
  const down = row => row.querySelector('button[aria-label^="下移规格"]')
  button('新建生产 BOM').click()
  await flush()
  await selectByName('.bom-record-form', '乙店挂耳')
  assert.equal(up(rows()[0])?.disabled, true)
  assert.equal(down(rows()[0])?.disabled, true)
  button('添加规格').click()
  await flush()
  const input = rows()[1].querySelector('input')
  input.value = '双份装'
  input.dispatchEvent(new Event('input'))
  await flush()
  up(rows()[1]).click()
  await flush()
  assert.equal(rows()[0].querySelector('input').value, '双份装')
  assert.equal(rows()[1].querySelector('input[type=radio]').checked, true)
  assert.equal(up(rows()[0]).disabled, true)
  assert.equal(down(rows()[1]).disabled, true)
})
