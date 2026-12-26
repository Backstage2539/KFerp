import { isDateField, type Config, type Field } from '../utils/greenBatch'

export function eligibleFields(config: Config): Field[] {
  return config.fields.filter(f => f.active && (isDateField(f) || f.kind === 'range' || (f.kind === 'text' && config.tag_fields?.includes(f.id))))
}

function availableIds(config: Config, ids: string[]) {
  const allowed = new Set(eligibleFields(config).map(f => f.id))
  return [...new Set(ids)].filter(id => allowed.has(id)).slice(0, 3)
}

export function defaultQuickFilters(config: Config) {
  return availableIds(config, ['variety', 'process', 'rack'])
}

export function quickFilterIds(config: Config) {
  return config.quick_filters == null ? defaultQuickFilters(config) : availableIds(config, config.quick_filters)
}

// Eligibility depends on the ledger, not on which shortcuts are pinned.
export function validFilters(config: Config, filters: Record<string, string>) {
  const allowed = new Set(eligibleFields(config).map(f => f.id))
  return Object.fromEntries(Object.entries(filters).filter(([id, value]) => allowed.has(id) && value))
}
