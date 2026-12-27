import { hasValue, orderedGroups, type Batch, type Config, type Field } from '../utils/greenBatch'

export interface MilestoneTrackData {
  nodes: { name: string; filled: boolean }[]
  current: number
  compact: boolean
}

// Reuse the grouping across the whole page. A batch's list card selection only
// controls the value chips, never which stages or values contribute to progress.
export function milestoneGroups(config: Config) {
  const groups = new Map(orderedGroups(config).map(name => [name, [] as Field[]]))
  for (const field of config.fields) {
    if (field.active) groups.get(field.group)?.push(field)
  }
  return [...groups].filter(([, fields]) => fields.length > 0)
}

export function milestoneTracks(config: Config, rows: Batch[]): MilestoneTrackData[] {
  const stages = milestoneGroups(config)
  // Reserve enough space for each caption on a single line of the 650rpx card.
  const compact = stages.length > 5 || stages.some(([name]) => name.length * stages.length > 24)
  return rows.map(batch => {
    const tables = new Set(batch.filled_table_fields)
    let current = -1
    const nodes = stages.map(([name, fields], index) => {
      const filled = fields.some(field => field.kind === 'table'
        ? tables.has(field.id)
        : hasValue(batch.values[field.id]))
      if (filled) current = index
      return { name, filled }
    })
    return { nodes, current, compact }
  })
}
