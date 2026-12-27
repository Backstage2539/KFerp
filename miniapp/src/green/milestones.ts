import { milestoneGroups, milestoneState, type Batch, type Config } from '../utils/greenBatch'

export { milestoneGroups }

export interface MilestoneTrackData {
  nodes: { name: string; filled: boolean }[]
  current: number
  compact: boolean
}

export function milestoneTracks(config: Config, rows: Batch[]): MilestoneTrackData[] {
  const stages = milestoneGroups(config)
  // Reserve enough space for each caption on a single line of the 650rpx card.
  const compact = stages.length > 5 || stages.some(([name]) => name.length * stages.length > 24)
  return rows.map(batch => ({ ...milestoneState(stages, batch), compact }))
}
