import { test } from 'node:test'
import assert from 'node:assert/strict'
import { updateSpecSelection, initialSpecSelection, restoreTemplateSpecSelection, historicalSpecTemplateDetail } from './product-creator-spec-selection.js'

const variants = [
  { spec_key: '250', is_default: true },
  { spec_key: '500' },
  { spec_key: '1000' },
]

test('choosing and removing specifications keeps a valid default', () => {
  assert.deepEqual(updateSpecSelection(variants, ['500'], ''), { selected_spec_keys: ['500'], default_spec_key: '500' })
  assert.deepEqual(updateSpecSelection(variants, ['500', '250'], ''), { selected_spec_keys: ['250', '500'], default_spec_key: '250' })
  assert.deepEqual(updateSpecSelection(variants, ['500', '1000'], '1000'), { selected_spec_keys: ['500', '1000'], default_spec_key: '1000' })
  assert.deepEqual(updateSpecSelection(variants, [], '500'), { selected_spec_keys: [], default_spec_key: '' })
})

test('legacy drafts recover all specs while new drafts start empty', () => {
  assert.deepEqual(initialSpecSelection(variants, {}), { selected_spec_keys: ['250', '500', '1000'], default_spec_key: '250' })
  assert.deepEqual(initialSpecSelection(variants, { spec_selection_pending: true }), { selected_spec_keys: [], default_spec_key: '' })
  assert.deepEqual(initialSpecSelection([variants[1]], { spec_selection_pending: true }), { selected_spec_keys: ['500'], default_spec_key: '500' })
  assert.deepEqual(initialSpecSelection([variants[1]], { selected_spec_keys: [], default_spec_key: '' }), { selected_spec_keys: [], default_spec_key: '' })
  assert.deepEqual(initialSpecSelection(variants, { selected_spec_keys: ['500'], default_spec_key: '500' }), { selected_spec_keys: ['500'], default_spec_key: '500' })
})

test('restore template specs using source keys only within the same template', () => {
  const bomRows = [{ spec_key: 'bom-a', source_spec_template_key: '500', is_default: true }, { spec_key: '250' }]
  assert.deepEqual(restoreTemplateSpecSelection(variants, bomRows, true), { selected_spec_keys: ['250', '500'], default_spec_key: '500' })
  assert.deepEqual(restoreTemplateSpecSelection(variants, bomRows, false), { selected_spec_keys: [], default_spec_key: '' })
})

test('completed runs use saved specification snapshot without current template', () => {
  const saved = { version_no: 'V001', name: '原包装', variants: [{ spec_key: '250', is_default: true, items: [{ material_id: 123 }] }] }
  const run = { status: 'config_committed', preview: { steps: [{ node_id: 'bom', details: { specification_template: saved } }] } }
  assert.deepEqual(historicalSpecTemplateDetail(run, 'bom'), { ...saved, selected_version: { version_no: 'V001' } })
  assert.equal(historicalSpecTemplateDetail({ ...run, status: 'draft' }, 'bom'), null)
  assert.equal(historicalSpecTemplateDetail({ status: 'config_committed' }, 'bom'), null)
})
