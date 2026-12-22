function recipeFields(tree, path = '', out = new Map()) {
  if (!tree) return out
  const key = path + tree.name + ' (#' + tree.id + ')'
  if (tree.is_semi_finished) {
    out.set(key + ' 制造版本', '#' + tree.version_id)
    out.set(key + ' 工艺路线', '#' + tree.process_route_id)
    out.set(key + ' 标准产出', tree.output_qty + ' ' + tree.output_unit)
    out.set(key + ' 用料损耗', Number((100 * (tree.material_loss_rate || 0)).toFixed(4)) + '%')
    out.set(key + ' 预计出成率', Number((100 * (1 - (tree.material_loss_rate || 0))).toFixed(4)) + '%')
    if (tree.special_attrs_json) {
      const parameters = JSON.parse(tree.special_attrs_json)
      for (const [name, value] of Object.entries(parameters || {})) {
        out.set(key + ' · ' + name, typeof value === 'object' ? JSON.stringify(value) : String(value))
      }
    }
    const occurrences = new Map()
    for (const [i, input] of (tree.inputs || []).entries()) {
      const item = tree.items[i]
      const occurrence = (occurrences.get(input.id) || 0) + 1
      occurrences.set(input.id, occurrence)
      const prefix = key + ' / ' + occurrence + '·' + input.name
      out.set(prefix + ' 配比', item.consume_unit === 'ratio_pct' ? item.ratio_pct + '%' : item.qty_per_unit + ' ' + item.consume_unit)
      out.set(prefix + ' 损耗', Number((100 * (item.material_loss_rate || 0)).toFixed(4)) + '%')
      recipeFields(input, key + ' / ', out)
    }
  } else {
    out.set(key + ' 供料', tree.customer_material ? tree.customer_material.name + ' (#' + tree.customer_material.id + ') · 客户提供' : tree.name + ' · 工厂提供')
  }
  return out
}

export function confirmedRecipeLines(source) {
  return Array.from(recipeFields(source), ([label, value]) => label + ' · ' + value)
}

export function recipeDifferences(preview) {
  const previous = recipeFields(preview.target.previous)
  const current = recipeFields(preview.current)
  const rows = []
  for (const key of new Set([...previous.keys(), ...current.keys()])) {
    const old = previous.get(key), next = current.get(key)
    if (old !== next) rows.push(key + '：' + (old === undefined ? '' : old + ' → ') + (next ?? '已移除'))
  }
  return rows
}
