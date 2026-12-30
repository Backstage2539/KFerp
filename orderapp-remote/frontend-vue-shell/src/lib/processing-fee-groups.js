// A group can be filtered by one operation but is always billed by full work order.
export function processingWorks(group) {
  const map = new Map()
  for (const line of group.processing_items || []) {
    const id = Number(line.source_id)
    if (!id || !line.processing) continue
    if (!map.has(id)) map.set(id, { ...line.processing, id, sourceNo: group.source_no, items: [], total: 0 })
    const work = map.get(id)
    work.items.push(line)
    work.total += Number(line.display_amount_cents || 0)
  }
  return [...map.values()]
}

export function stageTrail(group) {
  return [...new Set((group.processing_items || []).map(line =>
    line.processing?.operation_name || line.description).filter(Boolean))].join(' → ')
}

export function productLabel(group) {
  const works = processingWorks(group)
  if (works.length !== 1) return works.length + ' 张工单'
  const work = works[0]
  return [work.product_name || group.description, work.product_quantity > 0
    ? work.product_quantity + ' ' + (work.product_unit || '') : ''].filter(Boolean).join(' · ')
}

export function amountCents(input) {
  const text = String(input ?? '').trim()
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(text)) return null
  const [whole, fraction = ''] = text.split('.')
  return Number(whole) * 100 + Number(fraction.padEnd(2,'0'))
}
