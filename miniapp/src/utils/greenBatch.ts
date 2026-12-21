export type Kind = 'text' | 'number' | 'image' | 'link'
export interface Field { id: string; name: string; kind: Kind; group: string; active: boolean }
export interface Tag { id: number; name: string; code: string }
export interface RulePart {
  field: string
  kind?: '' | 'tag' | 'date' | 'text'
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
export interface Config { version: number; fields: Field[]; defaults: string[]; tag_fields?: string[]; rule?: RulePart[] }
export type Value = string | number | string[]
export interface Batch { no: string; version: number; values: Record<string, Value>; display: string[] | null; issued?: IssuedPart[]; corrections?: Correction[] }

export function hasValue(value: Value | undefined) {
  if (Array.isArray(value)) return value.length > 0
  return value !== '' && value !== undefined && value !== null
}

export function cardFields(config: Config, batch: Batch) {
  const selected = batch.display ?? config.defaults
  return config.fields.filter(field => field.active && selected.includes(field.id) && hasValue(batch.values[field.id]))
}

export function toggleField(selected: string[], id: string) {
  if (selected.includes(id)) return selected.filter(value => value !== id)
  return selected.length < 5 ? [...selected, id] : selected
}

export const kindLabels: Record<Kind, string> = { text: '文本', number: '数字', image: '图片', link: '链接' }
export function detailPath(no: string) { return '/green/batch?no=' + encodeURIComponent(no) }
