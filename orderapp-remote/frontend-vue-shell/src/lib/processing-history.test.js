import test from 'node:test'
import assert from 'node:assert/strict'
import { historyPath } from './processing-history.js'
test('customer URLs keep identity in session and export uses the full selection',()=>{
 const f={product:'拼配 & 包装',document:'WO-1',status:'已完成',date_from:'2026-11-01',page:5,limit:25}
 const path=historyPath(88,true,'report.xlsx',f)
 const url=new URL(path,'https://example.test')
 assert.equal(url.pathname,'/api/customer-processing/portal/history/report.xlsx')
 assert.equal(url.searchParams.get('product'),'拼配 & 包装')
 assert.equal(url.searchParams.has('page'),false)
 assert.equal(url.searchParams.has('customer_id'),false)
 assert.match(historyPath(88,false,'production',f),/^\/api\/customer-fulfillment\/88\/processing-history\/production\?/)
})
