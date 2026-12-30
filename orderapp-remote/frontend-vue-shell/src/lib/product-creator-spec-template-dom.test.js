import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { JSDOM } from 'jsdom'
import { compileScript, parse } from '@vue/compiler-sfc'

const dom = new JSDOM('<div id="app"></div>', { url: 'https://example.test/app/' })
for (const key of ['window', 'document', 'Element', 'HTMLElement', 'SVGElement', 'Node', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick, h } = await import('vue')

// Exercise the real creator and run form. Stand in for unrelated canvas controls and customer search.
globalThis.CustomerStub = {
  emits: ['owner-change'],
  setup: (_, { emit }) => () => h('button', { class: 'change-customer', onClick: () => emit('owner-change', { owner: 'customer', customer_id: 42 }) }, '选客户乙'),
}
globalThis.FlowStub = {
  emits: ['node-click'],
  setup: (_, { emit }) => () => h('button', { class: 'select-bom', onClick: () => emit('node-click', { node: { id: 'bom' } }) }, '选择包装 BOM'),
}
globalThis.TemplateSelectStub = {
  props: ['options', 'optionLabel'],
  setup: props => () => h('div', { class: 'designer-choices' }, props.options.map(props.optionLabel)),
}
async function loadView(name) {
  const file = new URL('../views/' + name + '.vue', import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file.pathname })
  let code = compileScript(descriptor, { id: name, inlineTemplate: true }).content
  code = code.replace(/import \{ (\w+)(, useVueFlow)? \} from '@vue-flow\/[^']+'/g, (_, key, flow) =>
    'const ' + key + ' = ' + (flow ? 'globalThis.FlowStub, useVueFlow = () => ({fitView: () => {}})' : '{render: () => null}'))
  code = code.replace(/import (\w+) from '[^']+\.vue'/g, (_, key) =>
    'const ' + key + ' = ' + ({ ProductCreatorRunView: 'globalThis.RunStubHost', ProductCreatorCustomerPicker: 'globalThis.CustomerStub', SearchableSelect: 'globalThis.TemplateSelectStub' }[key] || '{render: () => null}'))
  code = code.replace(/from (['"])([^'"]+)\1/g, (_, q, path) => 'from ' + JSON.stringify(path.startsWith('.') ? new URL(path, file).href : import.meta.resolve(path)))
  return (await import('data:text/javascript;base64,' + Buffer.from(code).toString('base64'))).default
}
globalThis.RunStubHost = await loadView('ProductCreatorRunView')
const Creator = await loadView('ProductCreatorView')
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const change = async (el, value) => { el.value = String(value); el.dispatchEvent(new Event('change')); await flush() }
const select = () => document.querySelector('select[aria-label="规格与包材模板"]')
const add = () => [...document.querySelectorAll('button')].find(el => el.textContent.includes('新建') && el.textContent.includes('模板'))
const templates = [
  { id: 1, owner_customer_id: 0, name: '工厂挂耳', versions: [{ id: 11, status: 'published', version_no: 'V001' }] },
  { id: 2, owner_customer_id: 41, name: '甲挂耳', versions: [{ id: 21, status: 'published', version_no: 'V001' }, { id: 22, status: 'draft' }] },
  { id: 3, owner_customer_id: 42, name: '乙挂耳', versions: [{ id: 31, status: 'published', version_no: 'V001' }] },
]
async function mount(t, { fixed = 0, write = true, owner = 41, designer = false, extraNodes = [], intercept } = {}) {
  const nodes = [
    ...extraNodes,
    { id: 'bom', kind: 'bom', name: '包装 BOM', config: { output_type: 'product', spec_template_version_id: fixed } },
    { id: 'out', kind: 'product', name: '成品', config: { data_role: 'output' } },
  ]
  const workflow = { version: 8, nodes, edges: [{ id: 'result', source: 'bom', source_handle: 'assembly', target: 'out', target_handle: 'from_bom', kind: 'data' }] }
  const run = { id: 100, revision: 2, status: 'draft', workflow, inputs: { __run_settings: { default_customer_id: 41 }, out: { owner: owner ? 'customer' : 'factory', customer_id: owner, owner_override: !owner, name: '待保存的商品' } } }
  const calls = [], navigations = []
  const navigate = event => navigations.push(event.detail)
  window.addEventListener('kferp:navigate-view', navigate)
  const realFetch = globalThis.fetch
  globalThis.fetch = async (url, init = {}) => {
    const { pathname, search } = new URL(url)
    calls.push(pathname + search)
    const custom = intercept?.(pathname, init, search)
    if (custom) return custom
    if (pathname.endsWith('/product-creator/templates')) return Response.json({ rows: [{ id: 8, name: '挂耳', draft: workflow }] })
    if (pathname.endsWith('/modules')) return Response.json({ modules: nodes.map(({ kind }) => ({ kind, name: kind, workflow_version: 8, inputs: [], outputs: [], fields: [] })) })
    if (pathname.endsWith('/runs/100') || pathname.endsWith('/draft')) return Response.json(run)
    if (pathname.endsWith('/production-bom-spec-templates')) return Response.json(templates)
    if (pathname.endsWith('/production-bom-spec-templates/2')) return Response.json({ ...templates[1], variants: [{ spec_key: 'drip', name: '甲包装袋', inventory_unit: '个', items: [] }] })
    return Response.json({ rows: [] })
  }
  const app = createApp(Creator, { viewParams: designer ? { template_id: 8 } : { run_id: 100 }, actor: { permissions: write ? ['bom.read', 'bom.write'] : ['bom.read'] } })
  t.after(() => { app.unmount(); globalThis.fetch = realFetch; window.removeEventListener('kferp:navigate-view', navigate) })
  app.mount(document.querySelector('#app'))
  await flush()
  return { calls, navigations }
}

test('选择已有商品时，初始列表和搜索结果都排除失效商品', async t => {
  await mount(t, { intercept: (path, init, search) => {
    if (!path.endsWith('/products/options')) return
    const query = new URLSearchParams(search).get('q')
    return Response.json({ rows: [
      { id: query ? 12 : 11, name: query || '新商品', active: true },
      { id: 13, name: '甜香茶韵旧版', active: false },
    ] })
  } })
  await change(document.querySelector('option[value="reuse"]').parentElement, 'reuse')
  const input = document.querySelector('input[placeholder="输入商品名称或编码"]')
  const ids = () => [...input.closest('.pc-run-field-inline').querySelectorAll('option')].map(option => option.value)
  const initial = ids()
  input.value = '甜香茶韵'
  input.dispatchEvent(new Event('input'))
  await flush()
  assert.deepEqual({ initial, searched: ids() }, { initial: ['0', '11'], searched: ['0', '12'] })
})

test('已有物料搜索过滤失效档案，查看更多按原始结果数翻页', async t => {
  const offsets = []
  await mount(t, {
    extraNodes: [{ id: 'raw', kind: 'material', name: '配方原料', config: { data_role: 'input' } }],
    intercept: (path, init, search) => {
      if (!path.endsWith('/materials')) return
      const params = new URLSearchParams(search)
      offsets.push(params.get('offset'))
      const rows = offsets.length === 1
        ? Array.from({ length: 50 }, (_, i) => ({ id: i + 1, name: '原料' + i, deprecated_at: i ? '' : '2026-01-01' }))
        : [{ id: 51, name: '原料50' }]
      return Response.json({ rows })
    },
  })
  const input = document.querySelector('.pc-material-row input')
  input.value = '原料'
  input.dispatchEvent(new Event('input'))
  await new Promise(resolve => setTimeout(resolve, 300))
  await flush()
  const results = () => [...document.querySelectorAll('.pc-material-search-results strong')].map(el => el.textContent)
  assert.equal(results().length, 49)
  assert.ok(!results().includes('原料0'))
  document.querySelector('.pc-material-search-more').click()
  await flush()
  assert.deepEqual(offsets, ['0', '50'])
  assert.equal(results().at(-1), '原料50')
})

test('建品按产出客户查询并分组，切换后清空专属版本，阻止迟到的包材回填', async t => {
  let finish
  const { calls } = await mount(t, { intercept: path => path.endsWith('/production-bom-spec-templates/2') && new Promise(resolve => { finish = resolve }) })
  assert.ok(calls.includes('/app/api/production-bom-spec-templates?owner_customer_id=41&include_factory=true'))
  assert.ok(!calls.includes('/app/api/production-bom-spec-templates'))
  assert.deepEqual([...select().options].map(option => option.value), ['0', '21', '11'])
  assert.equal(select().querySelectorAll('optgroup').length, 2)
  await change(select(), 21)
  assert.ok(calls.includes('/app/api/production-bom-spec-templates/2?version_id=21&owner_customer_id=41'))
  document.querySelector('.change-customer').click()
  await flush()
  finish(Response.json({ ...templates[1], variants: [{ spec_key: 'a', name: '甲包装袋', items: [] }] }))
  await flush()
  assert.deepEqual([...select().options].map(option => option.value), ['0', '31', '11'])
  assert.equal(select().value, '0')
  assert.doesNotMatch(document.body.textContent, /甲挂耳|甲包装袋/)
})

test('客户建品中的本公司产出只提供工厂模板，按写权限展示新建', async t => {
  const { calls } = await mount(t, { owner: 0, write: false })
  assert.ok(calls.includes('/app/api/production-bom-spec-templates?owner_customer_id=0'))
  assert.deepEqual([...select().options].map(option => option.value), ['0', '11'])
  assert.equal(add(), undefined)
})

test('保存成功后携带商品归属和创建记录跳转，失败停留原页', async t => {
  let tries = 0, draft
  const { navigations } = await mount(t, { intercept: (path, init) => {
    if (!path.endsWith('/draft')) return
    draft = JSON.parse(init.body)
    if (++tries === 1) return Response.json({ error: '保存失败' }, { status: 400 })
  } })
  await change(select(), 21)
  assert.match(document.body.textContent, /甲包装袋/)
  add().click()
  await flush()
  assert.equal(navigations.length, 0)
  assert.match(document.body.textContent, /保存失败/)
  add().click()
  await flush()
  assert.equal(draft.inputs.out.name, '待保存的商品')
  assert.equal(draft.inputs.bom.spec_template_version_id, 21)
  assert.deepEqual(navigations[0].params, { ownerCustomerId: 41, createSpecTemplate: true })
  assert.equal(navigations[0].key, 'productSpecTemplates')
  assert.equal(navigations[0].returnNavigation.key, 'productCreator')
  assert.equal(navigations[0].returnNavigation.params.run_id, 100)
})

test('固定版本不属于当前客户时，不读取包材也不自动替换', async t => {
  const { calls } = await mount(t, { fixed: 31 })
  assert.equal(select(), null)
  assert.equal(add(), undefined)
  assert.ok(!calls.some(path => path.includes('spec-templates/3')))
  assert.match(document.body.textContent, /固定的规格与包材模板/)
})

test('固定版本已归档时提示核对版本，避免误报模板属于其他客户', async t => {
  await mount(t, { fixed: 99 })
  assert.match(document.body.textContent, /固定的规格与包材模板/)
  assert.doesNotMatch(document.body.textContent, /不适用于此商品的归属|属于其他客户/)
})

test('设计时按指定客户过滤，只返回已发布版本，明确保留原固定版本归属', async () => {
  const { publishedCreatorTemplateVersions } = await import('./product-creator-spec-templates.js')
  const all = [...templates, { ...templates[1], active: false, id: 4 }]
  assert.deepEqual(publishedCreatorTemplateVersions(all, 0).map(v => v.id), [11])
  assert.deepEqual(publishedCreatorTemplateVersions(all, 41).map(v => v.id), [21, 11])
  assert.deepEqual(publishedCreatorTemplateVersions(all, 42).map(v => v.id), [31, 11])
  const fixed = publishedCreatorTemplateVersions(all).find(v => v.id === 21)
  assert.equal(fixed.template_name, '甲挂耳')
  assert.equal(fixed.owner_customer_id, 41)
})

test('设计页打开旧流程时定位专属模板，切换筛选保留固定版本但隐藏其他客户的包材预览', async t => {
  const { calls } = await mount(t, { fixed: 21, designer: true })
  document.querySelector('.select-bom').click()
  await flush()
  const choices = () => document.querySelector('.designer-choices').textContent
  assert.match(choices(), /甲挂耳.*工厂挂耳/)
  assert.doesNotMatch(choices(), /乙挂耳/)
  assert.match(document.body.textContent, /甲包装袋/)
  document.querySelector('.change-customer').click()
  await flush()
  assert.match(choices(), /乙挂耳.*工厂挂耳/)
  assert.doesNotMatch(choices(), /甲挂耳/)
  assert.equal(calls.filter(url => url === '/app/api/production-bom-spec-templates').length, 1)
  assert.match(document.body.textContent, /已固定 甲挂耳/)
  assert.doesNotMatch(document.body.textContent, /甲包装袋/)
})

test('设计页无固定版本时按需查归属，晚返回的工厂请求不会覆盖客户候选', async t => {
  let finish
  const { calls } = await mount(t, { designer: true, intercept: (path, init, search) => {
    if (path.endsWith('/production-bom-spec-templates') && search === '?owner_customer_id=0') {
      return new Promise(resolve => { finish = resolve })
    }
  } })
  document.querySelector('.select-bom').click()
  await flush()
  document.querySelector('.change-customer').click()
  await flush()
  assert.deepEqual(calls.filter(url => url.includes('production-bom-spec-templates')), [
    '/app/api/production-bom-spec-templates?owner_customer_id=0',
    '/app/api/production-bom-spec-templates?owner_customer_id=42&include_factory=true',
  ])
  finish(Response.json([templates[0]]))
  await flush()
  assert.match(document.querySelector('.designer-choices').textContent, /乙挂耳.*工厂挂耳/)
  assert.doesNotMatch(document.body.textContent, /甲挂耳/)
})
