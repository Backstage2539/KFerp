import { expect, it } from 'vitest'
import { cardFields, hasValue, orderedGroups, toggleField, type Field } from './greenBatch'

const field = (id: string, active = true): Field => ({ id, name: id, kind: 'number', group: '鲜果信息', active })
const config = { version: 1, fields: [field('a'), field('b'), field('c', false)], defaults: ['a', 'b'] }
const batch = { no: 'GB-1', version: 1, display: null, values: { a: 0, b: '', c: 3 } }

it('keeps empty groups and appends legacy groups in first-seen order without changing fields', () => {
 const fields = [field('a'), {...field('rack'),group:'干燥'},field('b'),{...field('old',false),group:'旧分类'}]
 expect(orderedGroups({...config,fields,groups:['干燥','发酵','鲜果信息']})).toEqual(['干燥','发酵','鲜果信息','旧分类'])
 expect(orderedGroups({...config,fields})).toEqual(['鲜果信息','干燥','旧分类'])
})

it('treats whitespace-only values as empty, keeping zero and nonblank selections', () => {
 for (const empty of [undefined, '', '　 ', [], [' ', '\n']]) expect(hasValue(empty)).toBe(false)
 for (const value of [0, '0', ['','0001']]) expect(hasValue(value)).toBe(true)
})

it('inherits current defaults, retains zero, and respects empty overrides and retired fields', () => {
 expect(cardFields(config, batch).map(f => f.id)).toEqual(['a'])
 expect(cardFields(config, {...batch, display: []})).toEqual([])
 expect(cardFields(config, {...batch, display: ['b', 'c']})).toEqual([])
 expect(cardFields({...config, defaults: []}, {...batch, display: ['a']})).toHaveLength(1)
})
it('allows deselecting at the limit', () => {
 const selected = Array.from({length:10}, (_,i)=>String(i))
 expect(toggleField(selected.slice(0,9), '9')).toEqual(selected)
 expect(toggleField(selected, '10')).toEqual(selected)
 expect(toggleField(selected, '0')).toEqual(selected.slice(1))
})
