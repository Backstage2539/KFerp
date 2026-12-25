import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const dom = new JSDOM('<!doctype html><div id="app"></div>', { url: 'http://localhost/app/vue-shell' })
for (const name of ['window','document','Node','Element','HTMLElement','SVGElement','MutationObserver','Event']) globalThis[name] = dom.window[name]
const Vue = await import('vue')

async function component(file, stubs) {
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
  const compiled = compileScript(descriptor, { id: 'station-minimums', inlineTemplate: true })
  const bindings = {}
  for (const [, imports] of compiled.content.matchAll(/import\s+\{([^}]+)\}\s+from\s+"vue"/g)) {
    for (const part of imports.split(',')) {
      const [imported, local] = part.trim().split(/\s+as\s+/)
      bindings[local || imported] = Vue[imported]
    }
  }
  for (const binding of Object.values(compiled.imports)) {
    if (binding.local in stubs) bindings[binding.local] = stubs[binding.local]
    else if (binding.source.endsWith('.vue')) bindings[binding.local] = await component(new URL(binding.source, file), stubs)
    else {
      const mod = binding.source === 'vue' ? Vue : await import(new URL(binding.source.endsWith('.js') ? binding.source : binding.source+'.js', file))
      bindings[binding.local] = mod[binding.imported]
    }
  }
  return new Function(...Object.keys(bindings), compiled.content.replace(/^import\s+[\s\S]*?\s+from\s+(['"])[^'"]+\1;?\s*$/gm, '').replace('export default', 'return'))(...Object.values(bindings))
}

async function settle() {
  await new Promise(resolve => setImmediate(resolve))
  await Vue.nextTick()
}

test('工位设置共用工位保存，保留版本、校验、继承和权限', async () => {
  let station = { id: 5, name: '制袋台', primary_employee_id: 7, applicable_operation_ids: [8,9], workstation_revision: 4,
    minimum_rules: [{ operation_id: 8, unit: '袋', minimum_qty: 100 }] }
  const posts = []
  let writable = true
  const editor = await component(new URL('../components/ManufacturingWorkstationEditor.vue', import.meta.url), {
    fetchCurrentActor: async () => ({ permissions: writable ? ['bom.write'] : ['bom.read'] }),
    actorHasFullViewAccess: () => false,
    apiGet: async path => ({ rows: {
      '/api/manufacturing-workstations': [station],
      '/api/manufacturing-operations': [{ id: 8, name: '挂耳制袋' }, { id: 9, name: '烘焙' }],
      '/api/company/employees': [{ id: 7, name: '甲' }],
      '/api/manufacturing-workstations/processing-specs': [{ operation_id: 8, unit: '袋', kind: 'filter', weight_g: 12, bom_spec_id: 17, label: '普咖一号' }],
    }[path] || [] }),
    apiSend: async (path, { body }) => {
      posts.push({ path, body })
      station = { ...body, workstation_revision: body.workstation_revision + 1 }
      return station
    },
  })
  const mount = () => Vue.createApp(editor, { embedded: true, workstationId: 5 })
  const app = mount()
  const view = app.mount('#app')
  await settle()
  assert.equal(document.querySelectorAll('details.minimums').length, 1)
  const panel = document.querySelector('.minimums')
  assert.match(panel.textContent, /最低 100 袋/)
  panel.open = true
  const input = () => document.querySelector('input[aria-label*="12 g"]')
  const save = () => [...document.querySelectorAll('button')].find(row => row.textContent === '保存工位/设备').click()
  const type = async value => {
    input().value = value
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await settle()
  }
  assert.equal(input().placeholder, '100')
  assert.equal(view.hasUnsavedChanges, false)
  await type('0')
  save()
  await settle()
  assert.match(document.querySelector('.error').textContent, /正整数/)
  assert.equal(posts.length, 0)
  await type('150')
  assert.equal(view.hasUnsavedChanges, true)
  save()
  await settle()
  assert.equal(posts[0].path, '/api/manufacturing-workstations')
  assert.equal(posts[0].body.workstation_revision, 4)
  assert.deepEqual(posts[0].body.minimum_rules[1], { operation_id:8, kind:'filter', unit:'袋', weight_g:12, minimum_qty:150 })
  assert.equal(view.hasUnsavedChanges, false)
  await type('')
  save()
  await settle()
  assert.equal(posts[1].body.minimum_rules.length, 1)
  assert.equal(posts[1].body.workstation_revision, 5)
  assert.equal(input().placeholder, '100')
  app.unmount()
  writable = false
  const reader = mount()
  reader.mount('#app')
  await settle()
  assert.equal(input().matches(':disabled'), true)
  reader.unmount()
})
