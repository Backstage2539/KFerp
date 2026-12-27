export type Kind = 'text' | 'date' | 'number' | 'image' | 'link' | 'range' | 'table'
export interface Field { scan_qr?: boolean; multiple?:boolean; value_mode?: 'tag' | 'value'; legacy_kind?: Kind; id: string; name: string; kind: Kind; group: string; code?: string; color?: string; min?: number; max?: number; active: boolean }
export interface Tag { id: number; name: string; code: string }
export interface RulePart {
  field: string
  kind?: '' | 'tag' | 'date' | 'text' | 'range' | 'number'
  code?: string
  name?: string
  format?: string
}
export interface IssuedPart extends RulePart {
  field_name: string
  tag?: Tag | null
  value?: string
  segment?: string
}
export interface Correction { field: string; name: string; before: string; after: string; actor: string; at: string }
export interface Config { quick_filters?: string[]; quick_filters_version?: number; groups?: string[]; group_displays?: Record<string, string[]>; version: number; fields: Field[]; defaults: string[]; tag_fields?: string[]; rule?: RulePart[] }
export type Value = string | number | string[]
export function photoIDs(value?: Value): string[] {
  if (Array.isArray(value)) return value
  return typeof value === 'string' && value ? [value] : []
}
export interface Batch { updated_at?: string; note?: string; table_fields?:string[]; filled_table_fields?:string[]; no: string; version: number; values: Record<string, Value>; display: string[] | null; issued?: IssuedPart[]; corrections?: Correction[] }

// Legacy ledgers may list a group only on its fields, including historical ones.
export function orderedGroups(config: Config): string[] {
  return [...new Set([...(config.groups ?? []), ...config.fields.map(field => field.group)])]
}

export function isDateField(field: Field | undefined): boolean {
  return field?.kind === 'date' || (field?.kind === 'text' && field.id === 'fruit_date')
}

export function usesFieldValue(field:Field) {
  return field.kind==='text' && (field.value_mode==='value' || (!field.value_mode && field.id==='yard'))
}

export function hasValue(value: Value | undefined) {
  if (Array.isArray(value)) return value.some(item => !!item?.trim())
  return typeof value === 'number' ? Number.isFinite(value) : !!value?.trim()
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

type MilestoneValues = Pick<Batch, 'values' | 'filled_table_fields'>

export function milestoneState(stages: ReturnType<typeof milestoneGroups>, batch: MilestoneValues) {
  const tables = new Set(batch.filled_table_fields)
  let current = -1
  const nodes = stages.map(([name, fields], index) => {
    const filled = fields.some(field => field.kind === 'table'
      ? tables.has(field.id)
      : hasValue(batch.values[field.id]))
    if (filled) current = index
    return { name, filled }
  })
  return { nodes, current }
}

export function groupDisplay(config: Config, name: string): string[] | undefined {
  const ids = config.group_displays?.[name]
  return Array.isArray(ids) ? ids : undefined
}

export function inheritedDisplay(config: Config, batch: MilestoneValues, track?: ReturnType<typeof milestoneState>) {
  if (!config.group_displays) return config.defaults
  const { nodes, current } = track ?? milestoneState(milestoneGroups(config), batch)
  return current < 0 ? config.defaults : groupDisplay(config, nodes[current].name) ?? config.defaults
}

export function cardFields(config: Config, batch: Batch, track?: ReturnType<typeof milestoneState>) {
  const selected = batch.display ?? inheritedDisplay(config, batch, track)
  return config.fields.filter(field => field.active && selected.includes(field.id) && (field.kind==='table' || hasValue(batch.values[field.id])))
}

export const maxDisplayFields = 10

export function toggleField(selected: string[], id: string) {
  if (selected.includes(id)) return selected.filter(value => value !== id)
  return selected.length < maxDisplayFields ? [...selected, id] : selected
}

export const kindLabels: Record<Kind, string> = { text: '文本', date: '时间', number: '数字', image: '图片', link: '链接', range:'数字区间', table:'表格' }
export function detailPath(no: string) { return '/green/batch?no=' + encodeURIComponent(no) }

export function matchingRangeValues(field: Field | undefined, query: string): string[] {
  if (field?.kind !== 'range') return []
  const values: string[] = []
  const search = query.trim()
  for (let n = field.min ?? 1; n <= (field.max ?? 100); n++) {
    if (String(n).includes(search)) values.push(String(n))
  }
  return values
}

export function regularChoice(field: Field, value: string) {
  const n = Number(value)
  return Number.isSafeInteger(n) && String(n) === value && n >= (field.min ?? 1) && n <= (field.max ?? 100)
}

export function cardStyle(field: Field) {
  const color = /^#[0-9a-f]{6}$/i.test(field.color || '') ? field.color! : '#DAECDC'
  const rgb = [1,3,5].map(start => parseInt(color.slice(start,start+2),16) / 255)
    .map(channel => channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4)
  const luminance = .2126*rgb[0] + .7152*rgb[1] + .0722*rgb[2]
  return {backgroundColor:color,color:luminance > .18 ? '#101610' : '#ffffff'}
}

export function employeeName(actor: string) {
  const match = /^mini-employee:(\d+)(?::(.+))?$/.exec(actor)
  return match ? match[2] || '员工 ' + match[1] : actor
}
export function localTime(iso: string) {
  const date = new Date(iso)
  const pad = (value: number) => String(value).padStart(2,'0')
  return date.getFullYear() + '-' + pad(date.getMonth()+1) + '-' + pad(date.getDate()) + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes())
}
