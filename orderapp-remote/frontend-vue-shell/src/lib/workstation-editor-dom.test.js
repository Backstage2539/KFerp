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
  const compiled = compileScript(descriptor, { id: 'station-editor', inlineTemplate: true })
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

test('工位只维护适用工序，不请求加工规格或保存旧规则，保留版本和权限', async () => {
  let station = { id: 5, name: '制袋台', primary_employee_id: 7, applicable_operation_ids: [8,9], workstation_revision: 4,
    minimum_rules: [{ operation_id: 8, unit: '袋', minimum_qty: 100 }] }
  const posts = []
  const reads = []
  let writable = true
  const editor = await component(new URL('../components/ManufacturingWorkstationEditor.vue', import.meta.url), {
    fetchCurrentActor: async () => ({ permissions: writable ? ['bom.write'] : ['bom.read'] }),
    actorHasFullViewAccess: () => false,
    apiGet: async path => {
      reads.push(path)
      return {rows: {
        '/api/manufacturing-workstations': [station],
        '/api/manufacturing-operations': [{ id: 8, name: '挂耳制袋' }, { id: 9, name: '烘焙' }],
        '/api/company/employees': [{ id: 7, name: '甲' }],
      }[path] || [] }
    },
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
  assert.equal(reads.includes('/api/manufacturing-workstations/processing-specs'),false)
  assert.doesNotMatch(document.body.textContent, /最低生产量|按规格调整|工序默认/)
  assert.match(document.body.textContent,/挂耳制袋/)
  const input = () => document.querySelector('.operation-checkbox input')
  const save = () => [...document.querySelectorAll('button')].find(row => row.textContent === '保存工位/设备').click()
  assert.equal(view.hasUnsavedChanges, false)
  input().click()
  await settle()
  assert.equal(view.hasUnsavedChanges, true)
  save()
  await settle()
  assert.equal(posts[0].path, '/api/manufacturing-workstations')
  assert.equal(posts[0].body.workstation_revision, 4)
  assert.deepEqual(posts[0].body.applicable_operation_ids,[9])
  assert.equal('minimum_rules' in posts[0].body,false)
  assert.equal(view.hasUnsavedChanges, false)
  input().click()
  await settle()
  save()
  await settle()
  assert.equal(posts[1].body.workstation_revision, 5)
  app.unmount()
  writable = false
  const reader = mount()
  reader.mount('#app')
  await settle()
  assert.equal(input().matches(':disabled'), true)
  reader.unmount()
})
