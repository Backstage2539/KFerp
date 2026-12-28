import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse, compileScript } from '@vue/compiler-sfc'
import { createSSRApp, h } from 'vue'
import { renderToString } from '@vue/server-renderer'
import { shippingReturnUploadMessage } from './shipping-return-upload.js'

const row = id => ({
  batch_id: 8, id, row_no: id + 1, tracking_no: 'SF-' + id, status: 'pending', actual_cents: id, bulk_eligible: true,
  receiver: '林**', phone: '130****4567', time: '2026-11-24 09:00:00',
  candidates: [{ order_id: id + 700, order_no: 'SO-' + id, order_date: '2026-11-23', version: 'v' + id,
    order_receiver: '林晓安', order_phone: '13000004567', can_select: true }],
})
const range = n => Array.from({ length: n }, (_, i) => row(i + 1))

test('uploading a courier template explicitly announces a preview', () => {
  assert.match(shippingReturnUploadMessage({batch_id:8,updated:0,pending:3}), /未执行发货/)
  assert.match(shippingReturnUploadMessage({updated:2}), /已回填 2 条/)
})

test('review uses the actual order and waybill contacts, never sender or account details', async () => {
  const { reviewRows } = await import('./shipping-return-review.js')
  const r = row(1)
  r.customer_name = '无关客户'
  r.sender_phone = '12000000000'
  r.actual_cents = 0
  const [entry] = reviewRows([r], 8)
  assert.equal(entry.group, 'ready')
  assert.equal(entry.order.order_receiver, '林晓安')
  assert.equal(entry.order.order_phone, '13000004567')
  assert.equal(entry.row.receiver, '林**')
  assert.equal(entry.tail, '4567')
  for (const overrides of [
    { receiver:'赵*' }, { receiver:'**' }, { phone:'' }, { phone:'130****1234' }, { phone:'131****4567' },
    { phone:'13055554567' }, { bulk_eligible:false }, { actual_cents:null },
    { status:'applied' }, { status:'skipped' }, { candidates:[] },
    ...[{batch_id:7},{id:88},{order_phone:''},{order_receiver:''},{version:''},{can_select:false}].map(x=>({ candidates:[{...r.candidates[0], ...x}] })),
  ]) assert.notEqual(reviewRows([{ ...r, ...overrides }], 8)[0].group, 'ready')
  const pair = range(2)
  pair[1].candidates.push(pair[0].candidates[0])
  assert.ok(reviewRows(pair, 8).every(e => e.group !== 'ready'))
  assert.ok(reviewRows([r, {...row(2),tracking_no:r.tracking_no.toLowerCase()}], 8).every(e => e.group !== 'ready'))
})

async function makeReview(rows, canWrite = true) {
  const file = new URL('../components/ShippingReturnReview.vue', import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'), { filename:file.pathname })
  const script = compileScript(descriptor, { id:'sf-review', inlineTemplate:true })
  const source = script.content.replace(/from (['"])([^'"]+)\1/g, (_, q, path) =>
    'from ' + JSON.stringify(path.startsWith('.') ? new URL(path,file).href : import.meta.resolve(path)))
  const { default:component } = await import('data:text/javascript;base64,'+Buffer.from(source).toString('base64'))
  const props = { rows, canWrite, batchId:8 }
  const html = {}
  await renderToString(createSSRApp({ render:()=>h(component,props) }), html)
  const setup = compileScript(descriptor, {id:'sf-review'}).content.replace(/from (['"])([^'"]+)\1/g, (_, q, path) =>
    'from ' + JSON.stringify(path.startsWith('.') ? new URL(path,file).href : import.meta.resolve(path)))
  const { default:main } = await import('data:text/javascript;base64,'+Buffer.from(setup).toString('base64'))
  let vm
  await renderToString(createSSRApp({setup(){
    vm = main.setup(props, { expose(){}, emit(){} })
    return ()=>h('div')
  }}))
  return {vm, html:html.teleports.body}
}

test('cross-page selection, search scope, snapshot and per-order outcomes survive chunking', async t => {
  const {vm, html} = await makeReview(range(120))
  for (const marker of ['订单收件人','订单电话','快递收件人','电话尾号','运单号','林晓安','1300000','林**','4567','SF-1']) assert.ok(html.includes(marker),marker)
  assert.equal(vm.chosen.value.length,120)
  vm.page.value=2
  const removed = vm.visible.value[0]
  vm.toggle(removed,false)
  assert.equal(vm.chosen.value.length,119)
  vm.query.value='SO-120'
  assert.deepEqual(vm.chosen.value.map(x=>x.row.id),[120])
  vm.toggleAll(false)
  vm.query.value=''
  assert.equal(vm.chosen.value.length,118)
  const requests = []
  t.mock.method(globalThis,'fetch',async (url,opts)=>{
    assert.equal(url,'/api/orders/shipping-return-batches/8/confirm')
    const {items}=JSON.parse(opts.body)
    requests.push(items)
    return {ok:true,status:200,json:async()=>({results:items.map(item=>({
      ...item,success:item.row_id!==1,error:item.row_id===1?'版本变化':'',
    })).reverse()})}
  })
  await Promise.all([vm.submit(),vm.submit()])
  assert.deepEqual(requests.map(x=>x.length),[50,50,18])
  assert.deepEqual(requests[0][0],{row_id:1,order_id:701,tracking_no:'SF-1',version:'v1',actual_cents:1})
  assert.ok(!requests.flat().some(i=>i.row_id===removed.row.id||i.row_id===120))
  assert.equal(vm.results.value[0].error,'版本变化')
  assert.equal(vm.results.value[1].success,true)
  assert.equal(vm.results.value[1].order.order_receiver,'林晓安')
  await vm.submit()
  assert.equal(requests.length,3)
})

test('permission, malformed response and network uncertainty prevent unsafe retry', async t=>{
  const fetch = t.mock.method(globalThis,'fetch', async ()=>{ throw new Error('offline') })
  const {vm:readOnly}=await makeReview([row(1)],false)
  await readOnly.submit()
  assert.equal(fetch.mock.callCount(),0)
  for (const malformed of [false,true]) {
    if(malformed)fetch.mock.mockImplementation(async()=>({ok:true,status:200,json:async()=>({results:[{row_id:1,order_id:777,success:true}]})}))
    const {vm}=await makeReview(range(80))
    await vm.submit()
    assert.equal(vm.results.value.length,80)
    assert.match(vm.results.value[0].error,/待核实/)
    assert.match(vm.results.value[79].error,/未提交/)
    await vm.submit()
  }
  assert.equal(fetch.mock.callCount(),2)
})

test('旧回传的行和候选不进入本次批量核对，也不制造重复冲突', async () => {
  const { reviewRows } = await import('./shipping-return-review.js')
  const current = row(31)
  const old = {...row(31), batch_id:9}
  current.candidates.push({...current.candidates[0], batch_id:9})
  const entries = reviewRows([old, current], 8)
  assert.equal(entries.length,1)
  assert.equal(entries[0].group,'ready')
})
