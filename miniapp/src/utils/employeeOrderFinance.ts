import type { EmployeeOrderFinanceReview } from '../api/customerPortal'

export function employeeOrderFinance(review?: EmployeeOrderFinanceReview) {
  const awaiting = Number(review?.correction_id) > 0
  const adjusted = review?.adjusted === true
  const reviewed = review?.status === 'confirmed' || review?.status === 'closed'
  const actual = reviewed && review?.actual_cents != null && Number.isSafeInteger(review.actual_cents)
    ? (review.actual_cents / 100).toFixed(2) : ''
  const label = review?.status === 'closed' ? '已月结' : reviewed ? '财务已对账' : '财务待对账'
  return {
    label, actual, awaiting, adjusted, blocked: awaiting || adjusted,
    locked: reviewed || awaiting || adjusted,
    action: adjusted ? '已调整' : awaiting ? '已提交财务更正' : reviewed ? '提交财务更正' : '保存修改',
    hint: adjusted ? '本单已调整，请查看财务处理记录。' : awaiting ? '更正申请已提交，等待财务处理。'
      : reviewed ? '更正交由财务确认，确认前保留原单。'
        : '可直接保存修改。付款登记和凭证供财务核对。',
  }
}

// Keep the historical status selected on old orders, but don't create a receipt.
export function employeePaymentOptions<T extends { name: string; id: number }>(options: T[], currentID = 0) {
  return options.filter(status => status.id === currentID || !status.name.includes('已收款'))
}
