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

// The API explicitly identifies older work orders that belong to one finished
// product. Keep free outputs in this display/edit model only. Ordinary billing
// always uses processingWorks(), which contains only billable work orders.
export function processingCards(group) {
  const outputs = new Map((group.processing_outputs || []).map(row => [Number(row.work_order_id), row]))
  const works = processingWorks(group)
  for (const work of works) work.output = outputs.get(work.id)
  for (const [id, output] of outputs) {
    if (output.uncharged) works.push({ ...output, id, output, sourceNo: group.source_no, items: [], total: 0 })
  }
  const flows = new Map()
  for (const work of works) {
    const key = work.flow_work_order_id
    if (!Number.isSafeInteger(key) || key <= 0 || outputs.get(key)?.flow_work_order_id !== key ||
      work.items.some(line => line.processing.flow_work_order_id !== key) ||
      (work.output && work.output.flow_work_order_id !== key)) continue
    if (!flows.has(key)) flows.set(key, [])
    flows.get(key).push(work)
  }
  const linked = new Map()
  for (const [id, members] of flows) {
    const finished = members.find(work => work.id === id)
    if (!finished || members.length < 2 || !members.some(work => !work.uncharged)) continue
    const ordered = [...members.filter(work => work !== finished), finished]
    for (const work of members) linked.set(work, ordered)
  }
  const cards = []
  const seen = new Set()
  for (const work of works) {
    const members = linked.get(work) || [work]
    const finished = members.at(-1)
    if (seen.has(finished.id)) continue
    seen.add(finished.id)
    cards.push({
      id: finished.id, finished, works: members, isFlow: members.length > 1,
      billed: members.filter(row => !row.uncharged),
    })
  }
  return cards
}

export function finishedOutputs(group) {
  return (group.processing_outputs || []).filter(row => !row.flow_work_order_id || row.work_order_id === row.flow_work_order_id)
}

export function stageTrail(group) {
  const operations = processingCards(group).flatMap(card => card.works.flatMap(work => work.uncharged
    ? [work.operation_name]
    : work.items.map(line => line.processing.operation_name || line.description)))
  return [...new Set(operations.filter(Boolean))].join(' → ')
}

export function processingOutputLabel(output) {
  const name = output.product_name || '成品'
  const spec = output.spec_name || '规格未记录'
  const includesSpec = name === spec || name.endsWith('（' + spec + '）') || name.endsWith(' ' + spec)
  const product = includesSpec ? name : name + ' · ' + spec
  return output.quantity != null
    ? product + ' × ' + output.quantity + (output.unit || '（单位未记录）')
    : product + ' · 数量未记录'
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
