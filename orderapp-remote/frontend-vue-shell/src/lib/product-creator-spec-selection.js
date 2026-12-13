export function updateSpecSelection(variants, selectedKeys, defaultKey) {
  const selected = new Set(selectedKeys.map(String))
  const rows = variants.filter(variant => selected.has(String(variant.spec_key)))
  const keys = rows.map(variant => String(variant.spec_key))
  const fallback = rows.find(variant => variant.is_default) || rows[0]
  return {
    selected_spec_keys: keys,
    default_spec_key: keys.includes(String(defaultKey)) ? String(defaultKey) : String(fallback?.spec_key || ''),
  }
}

export function initialSpecSelection(variants, values) {
  if (Array.isArray(values.selected_spec_keys)) {
    return { selected_spec_keys: values.selected_spec_keys, default_spec_key: values.default_spec_key || '' }
  }
  const keys = values.spec_selection_pending ? (variants.length === 1 ? [variants[0].spec_key] : []) : variants.map(variant => variant.spec_key)
  return updateSpecSelection(variants, keys, '')
}

export function restoreTemplateSpecSelection(variants, bomRows, sameTemplate) {
  const rows = sameTemplate ? bomRows : []
  const keys = rows.map(row => String(row.source_spec_template_key || row.spec_key || ''))
  const defaultRow = rows.find(row => row.is_default)
  return updateSpecSelection(variants, keys, defaultRow?.source_spec_template_key || defaultRow?.spec_key || '')
}

export function historicalSpecTemplateDetail(run, nodeID) {
  if (!run || run.status === 'draft') return null
  const snapshot = run.preview?.steps?.find(step => step.node_id === nodeID)?.details?.specification_template
  if (!snapshot || !Array.isArray(snapshot.variants)) return null
  return { ...snapshot, selected_version: { version_no: snapshot.version_no || '' } }
}
