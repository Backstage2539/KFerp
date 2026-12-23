import { expect, it } from 'vitest'
import { cardFields, toggleField, type Field } from './greenBatch'

const field = (id: string, active = true): Field => ({ id, name: id, kind: 'number', group: '鲜果信息', active })
const config = { version: 1, fields: [field('a'), field('b'), field('c', false)], defaults: ['a', 'b'] }
const batch = { no: 'GB-1', version: 1, display: null, values: { a: 0, b: '', c: 3 } }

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
