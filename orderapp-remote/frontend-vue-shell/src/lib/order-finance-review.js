import { parseCombinedMoneyCents } from './combined-order-payment.js'

export function yuan(cents) {
  if (!Number.isSafeInteger(cents)) return '—'
  return '¥' + (cents / 100).toFixed(2)
}

export function reviewDifference(value, receivable) {
  if (!Number.isSafeInteger(receivable)) return ''
  let actual
  try { actual = parseCombinedMoneyCents(value) } catch { return '' }
  const difference = actual - receivable
  if (!difference) return '已结清'
  return (difference > 0 ? '多收 ' : '待收 ') + yuan(Math.abs(difference))
}

export function paymentReview(order) {
  const review = order?.finance_review
  const closed = review?.status === 'closed'
  const checked = closed || review?.status === 'confirmed'
  const actual = checked && Number.isSafeInteger(review.actual_cents) ? review.actual_cents : null
  let receivable = order?.receivable_cents
  if (!Number.isSafeInteger(receivable)) {
    try { receivable = parseCombinedMoneyCents(order?.grand_total) } catch { receivable = null }
  }
  return {
    checked, closed, actual,
    pendingCorrection: Number(review?.correction_id || 0) > 0,
    label: closed ? '已月结' : checked ? '已对账' : '待对账',
    balance: actual == null ? '' : reviewDifference((actual / 100).toFixed(2), receivable),
  }
}

export function reviewRequest(action, rows, drafts) {
  if (!rows.length || (action !== 'confirm' && rows.length !== 1)) throw new Error('请先选择要核对的订单')
  const ids = new Set()
  const items = rows.map(row => {
    const { checked, closed, pendingCorrection } = paymentReview(row)
    const id = row.order_id
    if (ids.has(id) || !Number.isSafeInteger(id) || id < 1 || !row.edit_revision?.trim()) throw new Error('订单信息不完整或存在重复，请刷新')
    ids.add(id)
    const draft = drafts[id] || {}
    const item = { order_id:id, edit_revision:row.edit_revision, note:String(draft.note || '').trim() }
    if (action === 'confirm') {
      if (checked || pendingCorrection || row.finance_review?.status !== 'pending') throw new Error('对账状态已变化，请刷新')
    } else {
      if (!['approve', 'adjust', 'reject'].includes(action) || !checked || !pendingCorrection || row.correction?.id !== row.finance_review.correction_id ||
        (action === 'approve' && closed) || (action === 'adjust' && !closed)) throw new Error('更正状态已变化，请刷新')
      if (action === 'adjust' && !Number.isSafeInteger(row.correction?.proposed_cents)) throw new Error('尚未取得更正后应收，请刷新重试')
      if (action !== 'approve' && !item.note) throw new Error(action === 'reject' ? '请填写退回原因' : '请填写结账后调整说明')
      item.correction_id = row.correction.id
    }
    if (action === 'confirm' || action === 'approve') {
      try { item.actual_cents = parseCombinedMoneyCents(draft.amount) }
      catch { throw new Error(`${row.order_no} 请按实际到账填写非负金额，最多两位小数`) }
    }
    return item
  })
  return { action, items }
}

// Historical URLs contain the original filename (possibly #, ?, %), while
// some links are already escaped. Object keys always contain the literal name.
export function voucherPath(value, rawKey = false) {
  if (typeof value !== 'string' || !/^\/(?:app\/)?assets\/.+/.test(value)) return ''
  try {
    return value.split('/').map(part => {
      let name = part
      if (!rawKey) {
        try { name = decodeURIComponent(part.replace(/%(?![0-9a-f]{2})/gi, '%25')) }
        catch { /* A literal percent followed by non-UTF8 hex in the filename. */ }
      }
      if (name === '.' || name === '..' || /[/\\\x00-\x1f]/.test(name)) throw new Error('凭证路径无效')
      return encodeURIComponent(name)
    }).join('/')
  } catch { return '' }
}

// A previously displayed version is only for explaining a conflict. All new
// decisions must use the latest revision and explicitly entered amounts.
export function changedReviewFields(previous, current) {
  if (!previous || previous.edit_revision === current.edit_revision) return []
  const fields = row => ({
    客户: row.customer,
    订单日期: row.order_date,
    订单应收: yuan(row.receivable_cents),
    付款登记: [row.pay_status, row.payment_method].filter(Boolean).join(' · '),
    流水: (row.receipts || []).map(r => [r.receipt_no, r.receipt_date, r.payment_method, yuan(r.amount_cents)].join(' ')).join('，'),
    商品: (row.items || []).map(r => [r.name, r.spec, '×', r.qty, r.unit, yuan(r.unit_price_cents)].join(' ')).join('，'),
    运费: yuan(row.shipping_cents),
    优惠: yuan(row.discount_cents),
    其他费用: yuan(row.other_fee_cents),
    订单备注: row.notes,
    财务状态: paymentReview(row).label,
    核实实收: yuan(row.finance_review?.actual_cents),
  })
  const before = fields(previous)
  const after = fields(current)
  const changes = Object.keys(before).filter(key => before[key] !== after[key])
    .map(label => ({label, before:before[label] || '—', after:after[label] || '—'}))
  if (previous.voucher_url !== current.voucher_url) {
    changes.push({label:'付款凭证',before:previous.voucher_url ? '原凭证':'无',after:current.voucher_url ? '新凭证':'无'})
  }
  return changes
}
