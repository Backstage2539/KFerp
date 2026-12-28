import test from 'node:test'
import assert from 'node:assert/strict'
import { RoastOrder, roastSummary } from './roast-order.js'

const product = { id: 41, version_id: 14, product_id: 88, bom_spec_id: 19, spec_name: '500 g', roast_required: true }
const bean = { work_order_type_id: 41, product_name: '豆', spec_name: '500 g', kind: 'bean', maximum_qty: 1 }
const filter = { ...bean, work_order_type_id: 54, product_name: '挂耳', spec_name: '10 g', kind: 'filter', maximum_qty: 90 }
const carton = { ...bean, kind: 'carton', work_order_type_id: 55, parent_type_id: 54, spec_name: '10 袋', bags_per_box: 10 }
const options = [bean, filter, carton, {...carton, work_order_type_id: 56, parent_type_id: 57}, {...filter, work_order_type_id: 57, spec_name: '12 g', maximum_qty: 0}]
const batch = { capacity_g: [4000, 3000, 3000], options, revision:'r1' }
const quote = (input, overrides={}) => ({ can_submit: true, roast_batch: { ...batch, input_g: input.input_g, output_g: 2400, remaining_g: 900, lines: input.lines?.map(line=>({...line,qty:line.fill ? 4 : line.qty, maximum_qty: 4})), ...overrides } })

test('one batch uses server choices and preserves an explicit zero, automatic fill and unit distinctions', async () => {
  const seen = []
  const order = new RoastOrder(async payload => {
    seen.push(payload)
    return quote(payload.roast_batch)
  })
  await order.start(product)
  assert.deepEqual(seen[0].roast_batch, {})
  assert.equal(order.ready, false)
  assert.deepEqual(order.capacities, [3000,4000])
  await order.chooseBatch(3000)
  assert.equal(order.rows[0].amount, 4)
  assert.deepEqual(seen.at(-1).roast_batch.lines,[{work_order_type_id:41,fill:true,qty:0}])
  await order.setQuantity(0,'3')
  assert.deepEqual(order.offers, [{id:54,label:'挂耳 10 g',maximum:90}])
  assert.ok(!('minimum' in order.rows[0]))
  assert.equal(order.ready, true)
  assert.equal(order.payload().roast_batch.revision,'r1')
  await order.setQuantity(0,'0')
  assert.equal(order.ready,false)
  assert.equal(seen.at(-1).roast_batch.lines[0].qty,0)
  assert.equal(seen.at(-1).roast_batch.lines[0].fill,false)
  await order.setQuantity(0,'')
  assert.equal(order.ready,false)
  assert.match(order.rows[0].error,/整数/)
})

test('switching a filter clears its carton and retains explicit quantities; boxes cannot use another SKU', async () => {
  const available = options.map(o=>({...o, maximum_qty:240}))
  const order = new RoastOrder(async ({roast_batch:b})=>quote(b,{options:available,lines:b.lines?.map((l,i)=>({...l, qty:l.fill ? 173 : l.qty, maximum_qty:173,box_qty:l.box_type_id?17:0,loose_qty:l.box_type_id?3:0}))}))
  await order.start(product)
  await order.chooseBatch(4000)
  await order.setQuantity(0,'2')
  assert.deepEqual(order.offers.map(o=>o.id),[54,57])
  await order.add(54)
  assert.deepEqual(order.rows[1].boxes.map(o=>o.id),[55])
  await order.pack(1,55)
  assert.match(order.summary,/17 盒.*3 袋/)
  await order.setQuantity(1,'161')
  await order.replace(1,57)
  assert.deepEqual(order.payload().roast_batch.lines,[{work_order_type_id:41,fill:false,qty:2},{work_order_type_id:57,fill:false,qty:161}])
  await order.remove(1)
  assert.equal(order.rows.length,1)
})

test('stale and failed trials cannot authorize submission; retries reuse one key', async () => {
  let replay
  const order = new RoastOrder(async ({roast_batch:b}) => b.input_g === 4000
    ? new Promise(resolve=>{replay=()=>resolve(quote(b))}) : quote(b))
  await order.start(product)
  await order.chooseBatch(3000)
  const slow = order.chooseBatch(4000)
  assert.equal(order.ready,false)
  assert.equal(order.summary,'')
  await order.chooseBatch(3000)
  replay()
  await slow
  assert.equal(order.plan.input_g,3000)
  const first = order.payload()
  assert.ok(first.idempotency_key)
  assert.deepEqual(order.payload(),first)
  order.failed('配置有变化')
  assert.equal(order.ready,false)
  await order.refresh()
  assert.equal(order.payload().idempotency_key,first.idempotency_key)
  order.dispose()
  assert.equal(order.ready,false)
})

test('past requests show frozen output and avoid summing boxes and single bags', () => {
  assert.equal(roastSummary(null),'')
  assert.match(roastSummary({...batch,lines:[{work_order_type_id:54,qty:173,box_type_id:55,box_qty:17,loose_qty:3}]}),/挂耳.*17 盒.*3 袋/)
})

test('available balance and unfinished output remain separate from actual production', async () => {
  const { roastResults } = await import('./roast-order.js')
  const result = roastResults({...batch,lines:[{work_order_type_id:54,qty:173,box_type_id:55,box_qty:17,loose_qty:3,actual_box_qty:16,actual_qty:168}]})[0]
  assert.match(result.detail,/173 袋.*17 盒.*3 袋/)
  assert.match(result.actual,/16 盒/)
  assert.doesNotMatch(result.actual,/散袋 3/)
  const order = new RoastOrder(async ({roast_batch:b})=>quote(b,{options:[bean,{...bean,work_order_type_id:42,spec_name:'227 g',maximum_qty:3},{...filter,consumption_g:10}]}))
  await order.start(product)
  await order.chooseBatch(3000)
  assert.deepEqual(order.offers.map(o=>o.id),[42,54])
})

test('even one bag fits when enough beans remain, unavailable stations and zero output do not qualify',async()=>{
  const order=new RoastOrder(async ({roast_batch:b})=>{
    const low=b.input_g===4000
    return quote(b,{remaining_g:low ? 16 : 900,options:[bean,{...bean,work_order_type_id:42,spec_name:'227 g',maximum_qty:low ? 0 : 3},
      {...filter,weight_g:10,minimum_qty:100,maximum_qty:low ? 1 : 90}, {...filter,work_order_type_id:58,unavailable:true}]})
  })
  await order.start(product)
  await order.chooseBatch(4000)
  assert.deepEqual(order.offers.map(o=>o.id),[54])
  assert.equal(order.offers[0].maximum,1)
  await order.chooseBatch(3000)
  assert.deepEqual(order.offers.map(o=>o.id),[42,54])
  await order.add(54)
  assert.deepEqual(order.rows[1].variants,[])
})

test('boxing requires one complete box and an available station', async () => {
  const order=new RoastOrder(async ({roast_batch:b})=>quote(b,{options:[bean,filter,carton,
    {...carton,work_order_type_id:56,unavailable:true}]}))
  await order.start(product)
  await order.chooseBatch(3000)
  await order.add(54)
  await order.setQuantity(1,'9')
  assert.equal(order.rows[1].boxes[0].fits,false)
  assert.match(order.rows[1].boxes[0].hint,/10 袋/)
  await order.setQuantity(1,'10')
  assert.equal(order.rows[1].boxes[0].fits,true)
  assert.equal(order.rows[1].boxes[1].fits,false)
})

test('a retired batch refreshes capacity choices and preserves the entered rows without substituting a machine',async()=>{
  let retired=false
  const order = new RoastOrder(async ({roast_batch:b})=>{
    if (retired && b.input_g===4000) throw new Error('烘焙档位已变更，请重新选择')
    return quote(b,{capacity_g: retired ? [3000,5000] : [4000]})
  })
  await order.start(product)
  await order.chooseBatch(4000)
  retired=true
  await order.setQuantity(0,'2')
  assert.equal(order.ready,false)
  assert.deepEqual(order.capacities,[3000,5000])
  assert.equal(order.input,0)
  await order.chooseBatch(5000)
  assert.equal(order.payload().roast_batch.lines[0].qty,2)
})

test('a catalog handoff with an updated SKU may not be silently substituted during replacement', async () => {
  const {replacementProducts} = await import('./roast-order.js')
  const batch = {options:[{...bean,product_id:88,bom_spec_id:19}],lines:[{work_order_type_id:41}]}
  assert.throws(()=>replacementProducts(batch,[{...product,bom_spec_id:20}]),/原工单规格/)
  assert.throws(()=>replacementProducts(batch,[{...product,roast_downstream:true}]),/原工单规格/)
  assert.deepEqual(replacementProducts(batch,[{...product,product_id:99},product]),[product])
})

test('select one preset or enter one custom kg amount, never add them',async()=>{
  const order=new RoastOrder(async({roast_batch:b})=>quote(b,{custom:b.custom}))
  await order.start(product)
  await order.chooseBatch(4000)
  await order.chooseBatch(3000)
  assert.equal(order.input,3000)
  await order.chooseBatch(3000)
  assert.equal(order.input,3000)
  await order.setQuantity(0,'2')
  await order.setCustomKg('3.501')
  assert.equal(order.input,3501)
  assert.equal(order.ready,true)
  const saved=order.plan
  assert.equal(order.payload().roast_batch.custom,true)
  await order.start(product,saved)
  assert.equal(order.customKg,'3.501')
  assert.equal(order.rows[0].amount,2)
  await order.setCustomKg('4')
  assert.equal(order.input,4000)
  assert.equal(order.ready,true)
  await order.chooseBatch(4000)
  assert.equal(order.input,4000)
  assert.equal(order.customKg,'')
  assert.equal(order.payload().roast_batch.custom,undefined)
  await order.setCustomKg('3.5')
  await order.setCustomKg('')
  assert.equal(order.input,0)
  assert.equal(order.ready,false)
})

test('custom entry rejects the minimum even when it matches a preset, clears the old quote and checks the mode', async()=>{
  let count=0
  const order=new RoastOrder(async({roast_batch:b})=>{count++;return quote(b,{custom:b.custom})})
  await order.start(product)
  await order.chooseBatch(3000)
  assert.equal(order.ready,true)
  const base=count
  for(const qty of ['3','0','2.999','-4','3.0001','1e5','x']){
    await order.setCustomKg(qty)
    assert.equal(order.ready,false)
    assert.equal(order.plan,null)
    assert.equal(count,base)
    assert.ok(order.customError)
  }
  await order.setCustomKg('3.000')
  assert.match(order.customError,/大于.*3 kg/)
  await order.setCustomKg('3.001')
  assert.equal(order.input,3001)
  assert.equal(order.ready,true)
  order.plan.custom=false
  assert.equal(order.ready,false)
  await order.chooseBatch(3000)
  assert.equal(order.ready,true)
})
