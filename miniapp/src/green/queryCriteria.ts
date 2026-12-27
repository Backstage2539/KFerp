import { isDateField, type Config } from '../utils/greenBatch'
import { milestoneGroups } from './milestones'

export interface DateRange {
  from: string
  to: string
}
export interface GreenCriteria {
  stage?: string
  ranges?: Record<string, DateRange>
}

export function stageNames(config: Config): string[] {
  return milestoneGroups(config).map(([name]) => name)
}

export function formatRange(range: DateRange): string {
  return range.from + ' 至 ' + range.to
}

export function validCriteria(config: Config, criteria: GreenCriteria): GreenCriteria {
  const result: GreenCriteria = {}
  if (criteria.stage && stageNames(config).includes(criteria.stage)) result.stage = criteria.stage
  if (criteria.ranges) {
    const enabled = new Set(config.fields.filter(f => f.active && isDateField(f)).map(f => f.id))
    const ranges = Object.entries(criteria.ranges).filter(([id]) => enabled.has(id))
    if (ranges.length) result.ranges = Object.fromEntries(ranges)
  }
  return result
}
