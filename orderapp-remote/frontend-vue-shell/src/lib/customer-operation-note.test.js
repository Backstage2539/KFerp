import test from 'node:test'
import assert from 'node:assert/strict'
import { noteFormData, operationNoteEntries, seenNoteRevisions } from './customer-operation-note.js'

test('保存顺序保留旧图后追加新图，清空发送明确的空列表', () => {
 const file=new File(['a'],'label.png',{type:'image/png'})
 const data=noteFormData({revision:9,text:'背标',image_ids:[7,3]},[file])
 assert.equal(data.get('revision'),'9')
 assert.equal(data.get('keep'),'[7,3]')
 assert.equal(data.getAll('images')[0].name,'label.png')
 assert.equal(noteFormData({revision:9,text:'',image_ids:[]},[]).get('keep'),'[]')
})

test('合并任务的同一客户版本只核对一次，未配置客户不产生版本', () => {
  const order = revision => ({ customer_operation_note: { revision } })
  assert.deepEqual(seenNoteRevisions({ related_orders: [order(12), {}, order(7), order(12)] }), [7,12])
})

test('按备注顺序提交组内旧图和各组的新图，仍可读到历史单条备注', () => {
  const first = new File(['one'], 'one.png', { type: 'image/png' })
  const second = new File(['two'], 'two.png', { type: 'image/png' })
  const data = noteFormData({
    revision: 10,
    entries: [
      { text: '正标', image_ids: [4], files: [{ file: first }] },
      { text: '背标', image_ids: [3, 2], files: [{ file: second }] },
    ],
  })
  assert.equal(data.get('revision'), '10')
  assert.deepEqual(JSON.parse(data.get('entries')), [
    { text: '正标', image_ids: [4], new_image_count: 1 },
    { text: '背标', image_ids: [3, 2], new_image_count: 1 },
  ])
  assert.deepEqual(data.getAll('images').map(file => file.name), ['one.png', 'two.png'])
  assert.equal(noteFormData({ revision: 10, entries: [] }).get('entries'), '[]')
  const legacy = { text: '历史备注', image_ids: [6] }
  assert.deepEqual(operationNoteEntries(legacy), [legacy])
  assert.deepEqual(operationNoteEntries({ entries: [], ...legacy }), [])
})
