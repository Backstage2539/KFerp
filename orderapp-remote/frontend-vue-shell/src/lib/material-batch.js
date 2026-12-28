export function buildMaterialBatch(defaults, rows, groups = [], fields = []) {
  if (!['customer', 'factory'].includes(defaults.ownerType)) throw new Error('请选择物料归属')
  if (defaults.ownerType === 'customer' && !(defaults.customerID > 0)) throw new Error('请选择归属客户')
  if (!rows.length) throw new Error('请至少添加一种物料')

  function classification(key, prefix) {
    const target = groups.find(option => option.key === key)
    if (key && key !== 'unclassified' && !target) throw new Error(prefix + '请重新选择当前归属的分组')
    const useDefault = defaults.ownerType === 'customer' && target?.use_default_material_group
    if (target && defaults.ownerType === 'customer' && !useDefault && !target.customer_catalog_node_id) throw new Error(prefix + '请重新选择客户分组')
    return {
      ...(useDefault ? { use_default_material_group: true } : {}),
      group_id: Number(target?.group_id || 0),
      group_item_id: Number(target?.group_item_id || 0),
      customer_catalog_node_id: Number(target?.customer_catalog_node_id || 0),
    }
  }
  return {
    owner_type: defaults.ownerType,
    owner_customer_id: defaults.ownerType === 'customer' ? Number(defaults.customerID) : 0,
    industry_field_template_id: Number(defaults.templateID || 0),
    rows: rows.map((row, index) => {
      const prefix = '第 ' + (index + 1) + ' 行：'
      const name = String(row.name || '').trim()
      if (!name) throw new Error(prefix + '请填写物料名称')
      const minLevel = Number(row.minLevel || 0)
      if (!Number.isFinite(minLevel) || minLevel < 0) throw new Error(prefix + '警戒线应为非负数')
      return {
        name, unit: row.unit || defaults.unit,
        batch_no: String(row.batchNo || '').trim(),
        min_level_qty: minLevel,
        supply_mode: row.supplyMode || defaults.supplyMode,
        ...classification(row.groupKey || defaults.groupKey, prefix),
        industry_fields: fields.map(field => ({ field_key: field.field_key, value_text: String(row.fields?.[field.field_key] || '') })),
      }
    }),
  }
}
