import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import vm from 'node:vm'
import { ref } from 'vue'
import { productionBomSpecTemplateReapplyStrategy, productionBomOutputIdentity, productionBomOutputPayload } from './bom.js'

test('changed output and template create a replacement from the selected draft', () => {
  assert.deepEqual(productionBomSpecTemplateReapplyStrategy('spec_group', [{ id: 10, status: 'published' }, { id: 11, status: 'draft' }], { outputChanged: true, sourceVersionID: 11 }), { mode: 'replacement', sourceVersionID: 11 })
  assert.deepEqual(productionBomSpecTemplateReapplyStrategy('spec_group', [{ id: 11, status: 'draft' }], { outputChanged: true, sourceVersionID: 11 }), { mode: 'convert', sourceVersionID: 0 })
})

const source = fs.readFileSync(new URL('../views/BomView.vue', import.meta.url), 'utf8')

function saveSetup(mode = 'create') {
  const calls = [], prompts = []
  const row = { id: 88, name: '袋装', output_type: 'product', output_id: 2 }
  const state = {
    bomForm: { ...row, mode, id: 0, source_id: 7 }, bomDrawerOpen: ref(true),
    bomWorkspaceDirty: ref(true), bomWorkspaceSaveFailed: ref(false), window: { confirm: msg => { prompts.push(msg); return false } },
    loading: ref(false), ok: ref(''), error: ref(''), scopeRevision: 0, ownerScope: ref(0),
    pendingProductionBomID: ref(0), currentProductionBomID: ref(0), mainInputProductBomSpecOptions: ref([]),
    selectedProductionBomDraftVersion: ref({ id: 11 }), selectedProductionBomVersion: ref({ output_unit: '袋' }),
    selectedBomVariant: ref(null), currentRecipeTarget: ref(null), selectedVersionMaterialLossRate: ref(0), outputUnitCode: ref('袋'),
    productionBomOutputPayload, validatedProductionBomDraftVariantPayloads: () => [{ name: '227g', inventory_unit: '袋', is_default: true }],
    clearSelectedProductionBom() {}, bomRecordFromRow: item => item, selectUnboundProductionBom: async item => { state.currentProductionBomID.value = item.id },
    products: ref([]), materials: ref([]), productUnitDefinitions: ref([]), processRoutes: ref([]), productionBomBusinessGroups: ref([]),
    productionBomGroupFeatureSelectionTemplateIDs: ref([]), productionBomGroupFeatureSelectionDraft: ref([]), productionBoms: ref([]), productionBomSpecTemplates: ref([]),
    scopedBomURL: url => url, loadProductUnitDefinitions: async () => [], loadProductionBomSpecTemplates: async () => [],
    businessGroupFeatureSelectionIDs: () => [], normalizeBomProduct: item => item, normalizeBomMaterial: item => item, normalizeProductionBomRecord: item => item,
    apiGet: async url => url.includes('/production-boms?') ? [row] : [],
    apiSend: async (url, { method = 'POST' }) => { calls.push([method, url]); return row },
  }
  const context = vm.createContext(state)
  for (const name of ['saveProductionBomRecord', 'mutate', 'normalizeSpecificationMode', 'resetBomForm', 'confirmDiscardBomWorkspaceChanges', 'closeBomDrawer', 'loadAll', 'openEditProductionBomRecord']) {
    const fn = source.match(new RegExp('(?:async )?function ' + name + '\\([\\s\\S]*?\\n\\}'))[0]
    vm.runInContext(fn, context)
  }
  return { state, calls, prompts, save: context.saveProductionBomRecord, close: context.closeBomDrawer }
}

test('cancelling a manual close still protects unsaved BOM fields', () => {
  const { state, prompts, close } = saveSetup()
  close()
  assert.equal(prompts.length, 1)
  assert.equal(state.bomDrawerOpen.value, true)
  assert.equal(state.bomForm.name, '袋装')
})

for (const mode of ['create', 'copy']) {
  test('BOM ' + mode + ' reopens the saved record without discard prompts and saves subsequent edits via PUT', async () => {
    const { state, calls, prompts, save } = saveSetup(mode)
    await save()
    assert.deepEqual(prompts, [])
    assert.equal(state.bomDrawerOpen.value, true)
    assert.equal(state.bomForm.mode, 'edit')
    assert.equal(state.bomForm.id, 88)
    assert.equal(state.bomWorkspaceDirty.value, false)
    assert.match(state.ok.value, mode === 'copy' ? /已复制/ : /已新建/)
    state.bomWorkspaceDirty.value = true
    await save()
    assert.equal(state.error.value, '')
    assert.deepEqual(calls, [
      ['POST', mode === 'copy' ? '/api/production-boms/7/copy' : '/api/production-boms'],
      ['PUT', '/api/production-boms/88/draft-workspace'],
    ])
  })
}

test('simultaneous BOM submissions send one create request', async () => {
  const { calls, save } = saveSetup()
  await Promise.all([save(), save()])
  assert.deepEqual(calls, [['POST', '/api/production-boms']])
})

test('rejected BOM creation keeps the unsaved form open', async () => {
  const { state, save } = saveSetup()
  state.apiSend = async () => { throw new Error('规格无效') }
  await save()
  assert.equal(state.error.value, '规格无效')
  assert.equal(state.ok.value, '')
  assert.equal(state.bomDrawerOpen.value, true)
  assert.equal(state.bomForm.name, '袋装')
  assert.equal(state.bomWorkspaceDirty.value, true)
})

test('failed list refresh after BOM creation preserves success and the pending record ID', async () => {
  const { state, save } = saveSetup()
  state.apiGet = async () => { throw new Error('刷新失败') }
  await save()
  assert.equal(state.error.value, '刷新失败')
  assert.match(state.ok.value, /已新建/)
  assert.equal(state.bomDrawerOpen.value, false)
  assert.equal(state.pendingProductionBomID.value, 88)
})

test('one in-flight copy selects and loads the returned draft', async () => {
  const calls = []; let complete
  const state = {
    canEditCurrentBomProduct: ref(true), selectedProductionBomVersion: ref({ id: 10 }),
    currentProductionBomID: ref(1), versionNote: ref(''), loading: ref(false), ok: ref(''),
    selectedProductionBomVersionID: ref(10),
    apiSend: async (url, options) => { calls.push({ url, ...options }); return new Promise(resolve => { complete = () => resolve({ id: 11 }) }) },
    loadProductionBomDetailForVersion: async (bom, version) => { calls.push({ bom, version }) },
  }
  state.mutate = async action => { state.loading.value = true; try { await action() } finally { state.loading.value = false } }
  const a = source.indexOf('async function copyVersionAsDraft(')
  const b = source.indexOf('\nasync function ', a + 1)
  const context = vm.createContext(state); vm.runInContext(source.slice(a, b), context)
  const first = context.copyVersionAsDraft(); context.copyVersionAsDraft()
  assert.equal(calls.length, 1)
  complete(); await first
  assert.equal(state.selectedProductionBomVersionID.value, 11)
  assert.deepEqual(calls.at(-1), { bom: 1, version: 11 })
  assert.match(state.ok.value, /已复制/)
})

function reapplySetup({ changedOutput = true, fail = false } = {}) {
  const calls = []
  const state = {
    loading: ref(false), canEditCurrentBomItems: ref(true), selectedProductionBomDraftVersion: ref({ id: 11 }),
    reapplySpecTemplateVersionID: ref(22), reapplyMainInputComponentType: ref('material'),
    reapplySelectedSpecKeys: ref(['500']), reapplyDefaultSpecKey: ref('500'),
    window: { confirm: () => true },
    reapplyMainInputMaterialID: ref(7), reapplyMainInputProductID: ref(0), reapplyMainInputBomSpecID: ref(0),
    reapplyMainInputReady: ref(true), error: ref(''), ok: ref(''),
    productionBomDetail: ref({ output_type: 'product', output_product_id: 1, specification_mode: 'spec_group' }),
    selectedProductionBomRecord: ref({ id: 1 }), currentProductionBomID: ref(1),
    versions: ref([{ id: 10, status: 'published' }, { id: 11, status: 'draft' }]),
    bomForm: { id: 1, name: 'Green BOM', output_type: 'product', output_id: changedOutput ? 2 : 1 },
    selectedProductionBomVersion: ref({ id: 11, output_qty: 1, output_unit: '袋' }), outputUnitCode: ref('袋'),
    selectedBomVariantID: ref(5), bomWorkspaceDirty: ref(true), bomWorkspaceSaveFailed: ref(false), productionBoms: ref([]), productionBomSpecTemplates: ref([]),
    productionBomSpecTemplateReapplyStrategy, productionBomOutputIdentity, productionBomOutputPayload,
    apiSend: async (url, options) => { calls.push({ url, body: options.body }); if (fail) throw new Error('published specification template version not found'); return { id: 88 } },
    loadAll: async () => {}, openEditProductionBomRecord: async row => calls.push({ opened: row.id }),
    loadProductionBomDetailForVersion: async (bom, version) => calls.push({ loaded: version }),
    loadProductionBomSpecTemplates: async () => [{ id: 2, versions: [{ id: 23, status: 'published' }] }],
  }
  state.mutate = async action => { state.loading.value = true; try { await action(); return true } catch (err) { state.error.value = err.message; return false } finally { state.loading.value = false } }
  const a = source.indexOf('async function reapplyProductionBomSpecTemplate(')
  const b = source.indexOf('\nfunction ', a + 1)
  const context = vm.createContext(state); vm.runInContext(source.slice(a, b), context)
  return { state, calls, run: () => context.reapplyProductionBomSpecTemplate() }
}

test('reapply submits the changed output, selected draft, template and material together', async () => {
  const ui = reapplySetup()
  await ui.run()
  assert.equal(ui.calls[0].url, '/api/production-boms/1/replacement-draft')
  assert.equal(ui.calls[0].body.source_version_id, 11)
  assert.equal(ui.calls[0].body.output_product_id, 2)
  assert.equal(ui.calls[0].body.spec_template_version_id, 22)
  assert.equal(ui.calls[0].body.main_input_material_id, 7)
  assert.deepEqual(ui.calls[0].body.selected_spec_keys, ['500'])
  assert.equal(ui.calls[0].body.default_spec_key, '500')
  assert.equal(ui.calls.at(-1).opened, 88)
})

test('an archived template refreshes options and clears the unavailable selection without switching versions', async () => {
  const ui = reapplySetup({ changedOutput: false, fail: true })
  await ui.run()
  assert.match(ui.state.error.value, /已归档.*重新选择/)
  assert.equal(ui.state.reapplySpecTemplateVersionID.value, 0)
  assert.equal(ui.state.productionBomSpecTemplates.value[0].versions[0].id, 23)
  assert.equal(ui.calls.length, 1)
})
