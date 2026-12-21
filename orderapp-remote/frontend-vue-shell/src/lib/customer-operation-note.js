export function operationNoteEntries(note) {
  if (Array.isArray(note?.entries)) return note.entries
  if (note?.text || note?.image_ids?.length) return [{ text: note.text || '', image_ids: note.image_ids || [] }]
  return []
}

export function noteFormData(note, files = []) {
  const data = new FormData()
  data.set('revision', String(note.revision))
  if (note.entries) {
    const entries = note.entries.map(entry => ({
      text: entry.text,
      image_ids: entry.image_ids,
      new_image_count: entry.files.length,
    }))
    data.set('entries', JSON.stringify(entries))
    for (const entry of note.entries) {
      for (const { file } of entry.files) data.append('images', file)
    }
    return data
  }
  data.set('text', note.text)
  data.set('keep', JSON.stringify(note.image_ids))
  for (const file of files) data.append('images', file)
  return data
}

export function seenNoteRevisions(task) {
  return [...new Set((task.related_orders || []).map(order => order.customer_operation_note?.revision).filter(Boolean))].sort((a,b) => a-b)
}
