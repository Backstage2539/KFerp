import {miniRequest} from './client'
import type { CustomerBillDetail } from './customerPortal'

export function processingBillLines(bill: { work_orders: CustomerBillDetail['work_orders'] | null; lines: CustomerBillDetail['lines'] | null }) {
  const numbers = new Map((bill.work_orders ?? []).map(order => [order.work_order_id, order.work_order_no]))
  return (bill.lines ?? []).map(line => ({ ...line, work_order_no: numbers.get(line.work_order_id) || '未记录' }))
}
export type HistoryFilters = {date_from?:string;date_to?:string;product?:string;document?:string;status?:string}
export type HistoryPage = {columns:string[];rows:{cells:(string|number|null)[];bill_id?:number}[];sections:string[];total:number}
export const historyNames:Record<string,string> = {inventory:'库存收发存',movements:'库存流水',production:'生产工单',operations:'工序',expected:'预计占用',shipping:'发货包裹',fees:'费用明细',bills:'加工账单'}
export function historyPath(section:string,filters:HistoryFilters={},page=1) {
 const pairs=Object.entries(filters).filter(([,v])=>v).map(([k,v])=>encodeURIComponent(k)+'='+encodeURIComponent(v))
 if(!section.startsWith('bill/') && section!=='report.xlsx')pairs.push('page='+page,'limit=20')
 return '/api/mini/processing-history/'+section+(pairs.length?'?'+pairs.join('&'):'')
}
export const getProcessingHistory=(token:string,section:string,filters:HistoryFilters,page:number)=>miniRequest<HistoryPage>(historyPath(section,filters,page),{token})
