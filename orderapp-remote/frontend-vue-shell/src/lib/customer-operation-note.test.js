import test from 'node:test'
import assert from 'node:assert/strict'
import { noteFormData, seenNoteRevisions } from './customer-operation-note.js'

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
