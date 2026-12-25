function ruleKey(row) {
  return [row.operation_id, row.unit, row.kind || '', row.weight_g || 0, row.bags_per_box || 0, row.bom_spec_id || 0].join('/')
}

export function updateMinimumRule(rows, spec, input) {
  const rest = rows.filter(row => ruleKey(row) !== ruleKey(spec))
  if (input !== '') rest.push({ ...spec, minimum_qty: Number(input) })
  return rest
}

function specLabel(row) {
  const size = `${row.weight_g} g`
  if (row.kind === 'carton') return `挂耳 ${size} × ${row.bags_per_box} 袋`
  return `${row.kind === 'filter' ? '挂耳' : '咖啡豆'} ${size}`
}

// Keep previously saved overrides visible even if a product is later retired.
export function minimumGroups(operationID, catalog, rules) {
  const groups = new Map()
  const values = new Map(rules.map(row => [ruleKey(row), row.minimum_qty]))
  function field(spec, label) {
    const key = ruleKey(spec)
    return { key, spec, label, value: values.get(key) ?? '' }
  }
  for (const row of [...catalog, ...rules]) {
    if (row.operation_id !== operationID) continue
    const base = { operation_id: operationID, unit: row.unit }
    if (!groups.has(row.unit)) groups.set(row.unit, { ...field(base, '工序默认'), specs: new Map() })
    if (!row.kind) continue
    const { specs } = groups.get(row.unit)
    const structural = { ...base, kind: row.kind, weight_g: row.weight_g }
    if (row.bags_per_box) structural.bags_per_box = row.bags_per_box
    const key = ruleKey(structural)
    if (!specs.has(key)) specs.set(key, { ...field(structural, specLabel(row)), products: new Map() })
    if (row.bom_spec_id) {
      const products = specs.get(key).products
      if (!products.has(row.bom_spec_id)) {
        products.set(row.bom_spec_id, field({ ...structural, bom_spec_id: row.bom_spec_id }, row.label || `历史规格 #${row.bom_spec_id}`))
      }
    }
  }
  return [...groups.values()].map(group => ({
    ...group,
    specs: [...group.specs.values()].map(row => ({ ...row, products: [...row.products.values()] })),
  }))
}
