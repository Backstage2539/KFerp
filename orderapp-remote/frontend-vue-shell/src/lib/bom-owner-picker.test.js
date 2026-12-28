import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')

const bom = componentURL('../views/BomView.vue', {
  '../components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
})
const Settings = (await import(componentURL('../views/ProductionSettingsView.vue', { './BomView.vue': bom }))).default
const Templates = (await import(componentURL('../views/SpecTemplatesView.vue', { './BomView.vue': bom }))).default
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const workspace = { workspaceMode: 'customer', customerContextId: 42, customerContextLabel: '乙店' }

async function mount(t, component, props) {
  const requests = []
  const templates = [{ id: 1, name: '公共模板', owner_customer_id: 0 }, { id: 2, name: '甲店模板', owner_customer_id: 41 }, { id: 3, name: '乙店模板', owner_customer_id: 42 }]
  const previous = globalThis.fetch
  globalThis.fetch = async (url) => {
    const path = String(url)
    requests.push(path)
    let data = []
    if (path.includes('/api/customers?')) data = { rows: [
      { id: 41, name: '甲店', active: true }, { id: 42, name: '乙店', contact: '小乙', phone: '13300002222' },
      { id: 43, name: '停用', active: false }, { id: 44, name: '工厂自营' },
    ] }
    if (path.includes('/production-bom-spec-templates')) {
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

test('客户规格模板列表、详情和打开参数均限定当前客户，不能打开上次其他客户模板', async (t) => {
  const requests = await mount(t, Templates, { ...workspace, viewParams: { spec_template_id: 2, spec_template_version_id: 11 } })
  assert.ok(requests.some(path => path.endsWith('/production-bom-spec-templates?owner_customer_id=42')))
  assert.ok(!requests.some(path => /production-bom-spec-templates\/[12]/.test(path)))
  assert.match(document.body.textContent, /乙店模板/)
  assert.doesNotMatch(document.body.textContent, /甲店模板|公共模板/)
  assert.equal(document.querySelector('.spec-template-detail'), null, '指定模板不可用时不能自动代选别的模板')
  assert.match(document.body.textContent, /当前客户.*指定的规格模板/)
})

test('从规格模板返回生产 BOM 时保留工厂筛选，不混淆全部与仅工厂', async t => {
  await mount(t, Settings, { viewParams: { tab: 'bom', owner_customer_id: 0 } })
  let detail
  window.addEventListener('kferp:navigate-view', event => { detail = event.detail }, { once: true })
  const open = () => [...document.querySelectorAll('button')].find(button => button.textContent.trim() === 'BOM 规格模板').click()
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
