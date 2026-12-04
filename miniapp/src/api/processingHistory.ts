import {miniRequest} from './client'
import type { CustomerBillDetail } from './customerPortal'

export function processingBillLines(bill: { work_orders: CustomerBillDetail['work_orders'] | null; lines: CustomerBillDetail['lines'] | null }) {
  const numbers = new Map((bill.work_orders ?? []).map(order => [order.work_order_id, order.work_order_no]))
  return (bill.lines ?? []).map(line => ({ ...line, work_order_no: numbers.get(line.work_order_id) || '未记录' }))
}
export type HistoryFilters = {date_from?:string;date_to?:string;product?:string;document?:string;status?:string;request_no?:string}
export type HistoryPage = {columns:string[];rows:{cells:(string|number|null)[];bill_id?:number}[];sections:string[];total:number}
export const historyNames:Record<string,string> = {inventory:'库存收发存',movements:'库存流水',production:'生产工单',operations:'工序',expected:'预计占用',shipping:'发货包裹',fees:'费用明细',bills:'加工账单'}
export function historyPath(section:string,filters:HistoryFilters={},page=1) {
 const pairs=Object.entries(filters).filter(([,v])=>v).map(([k,v])=>encodeURIComponent(k)+'='+encodeURIComponent(v))
 if(!section.startsWith('bill/') && section!=='report.xlsx' && section!=='charges')pairs.push('page='+page,'limit=20')
 return '/api/mini/processing-history/'+section+(pairs.length?'?'+pairs.join('&'):'')
}
export const getProcessingHistory=(token:string,section:string,filters:HistoryFilters,page:number)=>miniRequest<HistoryPage>(historyPath(section,filters,page),{token})

export type ProcessingCharges = {
 net_cents:number; received_cents:number; direct_ship_cents:number; freight_cents:number;
 bills:{id:number;number:string;status:string;amount_cents:number;lines:{work_order:string;service:string;quantity:number;unit:string;unit_price:number;tier_min_quantity?:number;amount_cents:number}[]}[]
}
export function getProcessingCharges(token:string,requestNo?:string) {
 return miniRequest<ProcessingCharges>(historyPath('charges',{request_no:requestNo}),{token})
}
