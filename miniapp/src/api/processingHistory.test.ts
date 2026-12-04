import { expect, it } from 'vitest'
import { processingBillLines } from './processingHistory'
import type { CustomerBillDetail } from './customerPortal'

it('shows the frozen work order number beside each billed service and marks missing legacy links', () => {
  const fee = { fee_type: 'roasting', fee_name: '烘焙', basis: 'actual_input_kg', base_quantity: '2', unit_price: '13', amount: '26' }
  const bill: Pick<CustomerBillDetail, 'work_orders' | 'lines'> = {
    work_orders: [
      { work_order_id: 3, work_order_no: 'WO-3', product_name: '熟豆' },
      { work_order_id: 7, work_order_no: 'WO-7', product_name: '熟豆' },
    ],
    lines: [7, 3, 0].map(work_order_id => ({ ...fee, work_order_id })),
  }
  expect(processingBillLines(bill).map(line => line.work_order_no)).toEqual(['WO-7', 'WO-3', '未记录'])
  expect(processingBillLines({ work_orders: null, lines: bill.lines })[0].work_order_no).toBe('未记录')
  expect(processingBillLines({ work_orders: null, lines: null })).toEqual([])
})

it('queries actual processing fees by request and never paginates a monetary total', async () => {
  const {historyPath} = await import('./processingHistory')
  expect(historyPath('charges',{request_no:'PJ-8'})).toBe('/api/mini/processing-history/charges?request_no=PJ-8')
  expect(historyPath('charges')).toBe('/api/mini/processing-history/charges')
})
