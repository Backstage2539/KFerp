export function noteFormData(note, files) {
  const data = new FormData()
  data.set('revision', String(note.revision))
  data.set('text', note.text)
  data.set('keep', JSON.stringify(note.image_ids))
  for (const file of files) data.append('images', file)
  return data
}

export function seenNoteRevisions(task) {
  return [...new Set((task.related_orders || []).map(order => order.customer_operation_note?.revision).filter(Boolean))].sort((a,b) => a-b)
}
