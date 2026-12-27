import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { compileScript, parse } from '@vue/compiler-sfc'

const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost/app/vue-shell/'})
for (const key of ['window','document','navigator','Element','HTMLElement','SVGElement','Node','CustomEvent']) Object.defineProperty(globalThis,key,{value:dom.window[key], configurable:true})
dom.window.HTMLDialogElement.prototype.showModal = function(){this.open=true}
dom.window.HTMLDialogElement.prototype.close = function(){this.open=false}
const {createApp,nextTick} = await import('vue')
function compile(path,imports={}) {
  const file=new URL(path,import.meta.url)
  const {descriptor}=parse(fs.readFileSync(file,'utf8'),{filename:file.pathname})
  const code=compileScript(descriptor,{id:'reviews',inlineTemplate:true}).content
    .replace(/from (['"])([^'"]+)\1/g,(_,q,p)=>'from '+JSON.stringify(imports[p] || (p.startsWith('.')?new URL(p.endsWith('.js')?p:p+'.js',file).href:import.meta.resolve(p))))
  return 'data:text/javascript;base64,'+Buffer.from(code).toString('base64')
}
const panelUrl = compile('../views/FinanceOrderReviews.vue',{
  '../components/PaginationControls.vue':compile('../components/PaginationControls.vue'),
  '../components/OrderVoucherButton.vue':compile('../components/OrderVoucherButton.vue'),
})
const Panel=(await import(panelUrl)).default
const settle=async()=>{for(let n=0;n<3;n++){await new Promise(r=>setImmediate(r));await nextTick()}}
const element=selector=>document.querySelector(selector)
const button=label=>[...document.querySelectorAll('button')].find(el=>el.textContent.trim()===label)
const input=(selector,value)=>{const field=element(selector);field.value=value;field.dispatchEvent(new dom.window.Event('input',{bubbles:true}))}
const pending=id=>({order_id:id,order_no:'SO-'+id,customer:'测试店',edit_revision:'r'+id,receivable_cents:10600,pay_status:'已付款',receipt_cents:10000,receipt_count:1,finance_review:{status:'pending'}})
async function mount(t,data,conflict=false){
  const writes=[],reads=[]
  globalThis.fetch=async(url,opts={})=>{
    const request=new URL(url)
    assert.equal(request.pathname,'/app/api/finance/order-reviews')
    if(opts.method==='POST'){
      writes.push(JSON.parse(opts.body))
      if(conflict)return new Response(JSON.stringify({error:'订单版本已更新'}),{status:409})
      return new Response(JSON.stringify({ok:true,count:1}))
    }
    reads.push(request.searchParams)
    return new Response(JSON.stringify({total:data.items.length,page:1,pending_count:1,can_write:true,...data}))
  }
  const app=createApp(Panel,{month:'2026-12'})
  app.mount('#root')
  t.after(()=>{app.unmount();delete globalThis.fetch})
  await settle()
  return {reads,writes}
}
test('财务按流水逐单输入，批量提交，不从登记、凭证或应收推算',async t=>{
  const {writes,reads}=await mount(t,{items:[pending(1),pending(2)]})
  assert.equal(reads[0].get('month'),'2026-12')
  assert.equal(element('[aria-label="SO-1 核实到账"]').value,'')
  element('[aria-label="选择本页待对账订单"]').click();await settle()
  button('批量确认 2 笔').click();await settle();assert.equal(writes.length,0)
  input('[aria-label="SO-1 核实到账"]','100');input('[aria-label="SO-2 核实到账"]','0')
  await settle();button('批量确认 2 笔').click();await settle();button('确认提交').click();await settle()
  assert.deepEqual(writes[0],{action:'confirm',items:[{order_id:1,edit_revision:'r1',actual_cents:10000,note:''},{order_id:2,edit_revision:'r2',actual_cents:0,note:''}]})
})
test('员工先保存时财务不能重放旧版本',async t=>{
  const {writes}=await mount(t,{items:[pending(1)]},true)
  input('[aria-label="SO-1 核实到账"]','100');await settle()
  button('确认对账').click();await settle();button('确认提交').click();await settle()
  assert.equal(writes.length,1)
  assert.match(document.body.textContent,/订单版本已更新/)
  assert.equal(element('[aria-label="SO-1 核实到账"]')?.value || '','')
})
test('财务更正要展示变更内容，旧确认金额不自动带入新确认',async t=>{
  const row={...pending(7),finance_review:{status:'confirmed',actual_cents:10600,correction_id:45},correction:{id:45,changes:[{label:'运费',before:'6元',after:'0元'}],proposed_cents:10000}}
  const {writes}=await mount(t,{items:[row]})
  assert.match(document.body.textContent,/6元.*0元/)
  assert.equal(element('[aria-label="SO-7 核实到账"]').value,'')
  input('[aria-label="SO-7 核实到账"]','100')
  await settle();button('确认更正并对账').click();await settle();button('确认提交').click();await settle()
  assert.deepEqual(writes[0],{action:'approve',items:[{order_id:7,edit_revision:'r7',actual_cents:10000,correction_id:45,note:''}]})
})
test('只读账号不能确认对账', async t=>{
  await mount(t,{items:[pending(1)],can_write:false})
  assert.equal(element('[aria-label="SO-1 核实到账"]'),null)
  assert.equal(button('确认对账'),undefined)
})
const Closing=(await import(compile('../views/FinanceClosingView.vue',{'./FinanceOrderReviews.vue':panelUrl}))).default
test('月结前按月检查待对账数，提供直达入口，核对后方可结账',async t=>{
  const reads=[]
  let count=1
  globalThis.fetch=async (url,opts={})=>{
    const request=new URL(url)
    const json=data=>new Response(JSON.stringify(data))
    if(!request.pathname.endsWith('order-reviews')) return json({status:'draft'})
    if(opts.method==='POST'){count=0;return json({ok:true,count:1})}
    reads.push(request.searchParams)
    return json({items:count?[pending(1)]:[],total:count,pending_count:count,can_write:true})
  }
  const app=createApp(Closing)
  app.mount('#root')
  t.after(()=>{app.unmount();delete globalThis.fetch})
  await settle()
  assert.equal(button('结账').disabled,true)
  assert.equal(reads[0].get('month'),element('input[type="month"]').value)
  assert.equal(reads[0].get('page_size'),'1')
  button('订单对账').click();await settle()
  assert.equal(reads[1].get('status'),'pending')
  input('[aria-label="SO-1 核实到账"]','100');await settle()
  button('确认对账').click();await settle();button('确认提交').click();await settle()
  assert.equal(button('结账').disabled,false)
})
test('客户看不到内部对账入口，按客户查询时不请求订单对账',async t=>{
  const reads=[]
  globalThis.fetch=async(url)=>{reads.push(url);return new Response('{}')}
  const app=createApp(Closing,{customerAccountActor:true})
  app.mount('#root')
  t.after(()=>{app.unmount();delete globalThis.fetch})
  await settle()
  assert.equal(button('订单对账'),undefined)
  assert.equal(button('结账'),undefined)
  assert.ok(!reads.some(url=>String(url).includes('order-reviews')))
})
test('展示逐笔流水与更正后的凭证，已结账的订单只能由月结权限人员登记收入调整', async t=>{
  const row={...pending(8),receipts:[{id:7,receipt_no:'CR-7',receipt_date:'2026-12-01',payment_method:'现金',amount_cents:10000}],finance_review:{status:'closed',actual_cents:10600,correction_id:46},correction:{id:46,changes:[],proposed_cents:10000,proposed_voucher_url:'/assets/proposed.png'}}
  const {writes}=await mount(t,{items:[row],can_adjust:true})
  assert.match(document.body.textContent,/CR-7/)
  assert.ok(button('查看更正凭证'))
  assert.equal(button('确认更正并对账'),undefined)
  button('登记结账后调整').click();await settle()
  assert.match(document.body.textContent,/请填写结账后调整说明/)
  input('[aria-label="SO-8 核对说明"]','包邮差额')
  await settle();button('登记结账后调整').click();await settle();button('确认提交').click();await settle()
  assert.deepEqual(writes[0],{action:'adjust',items:[{order_id:8,edit_revision:'r8',correction_id:46,note:'包邮差额'}]})
})
test('已发生履约时订单待办要求填写核实说明，按单和待办 ID 提交',async t=>{
  const Followups=(await import(compile('../components/OrderEditFollowups.vue'))).default
  const writes=[]
  globalThis.fetch=async(url,options)=>{writes.push({path:new URL(url).pathname,method:options.method,body:JSON.parse(options.body)});return new Response(JSON.stringify({ok:true}))}
  const app=createApp(Followups,{order:{id:5,edit_followups:[{id:7,summary:'客户变更，核对仓库',actor:'张三'}]},canWrite:true})
  app.mount('#root')
  t.after(()=>{app.unmount();delete globalThis.fetch})
  await settle()
  assert.match(document.body.textContent,/客户变更，核对仓库/)
  assert.equal(button('完成核对').disabled,true)
  input('[aria-label="待办 7 核对结果"]','已核对实际库存');await settle()
  button('完成核对').click();await settle()
  assert.deepEqual(writes,[{path:'/app/api/orders/5/edit-followups/7',method:'PUT',body:{resolution:'已核对实际库存'}}])
  assert.equal(button('完成核对'),undefined)
})
test('财务录入后员工先保存时，突出显示原应收和新应收，旧金额不再提交',async t=>{
  const data={items:[pending(1)]}
  await mount(t,data,true)
  input('[aria-label="SO-1 核实到账"]','106');await settle()
  button('确认对账').click();await settle()
  data.items=[{...pending(1),edit_revision:'r2',receivable_cents:10000,notes:'包邮'}]
  button('确认提交').click();await settle()
  assert.match(document.body.textContent,/订单已更新.*订单应收.*¥106.00.*¥100.00/s)
  assert.equal(element('[aria-label="SO-1 核实到账"]').value,'')
})

test('订单对账支持搜索收件信息与付款金额，保留筛选，单独查看流水凭证', async t => {
  const row={...pending(4),receipts:[{id:42,receipt_no:'CR-42',payment_voucher_url:'/assets/sales_order_assets/payment_voucher/流水 1#.pdf'}]}
  const {reads,writes}=await mount(t,{items:[row]})
  const query=element('input[type="search"]')
  for(const term of ['收件人','收件地址','付款金额']) assert.ok(query.placeholder.includes(term),term)
  input('input[type="search"]',' 100.01 ')
  element('form.filters').dispatchEvent(new window.Event('submit',{cancelable:true}));await settle()
  assert.equal(reads.at(-1).get('q'),'100.01')
  assert.equal(reads.at(-1).get('month'),'2026-12')
  assert.equal(reads.at(-1).get('page'),'1')
  assert.equal(button('查看付款凭证'),undefined)
  const urls=[]
  globalThis.fetch=async(url,options)=>{
    urls.push([url,options])
    return new Response('%PDF-1.7',{headers:{'Content-Type':'application/pdf'}})
  }
  button('查看收款凭证').click();await settle()
  assert.equal(new URL(urls[0][0]).pathname,'/app/assets/sales_order_assets/payment_voucher/'+encodeURIComponent('流水 1#.pdf'))
  assert.match(element('dialog[open] iframe').getAttribute('src'),/^blob:/)
  assert.equal(element('[aria-label="SO-4 核实到账"]').value,'')
  assert.equal(writes.length,0)
})

test('已上传的凭证按需预览，失败提示拒绝权限，拒绝把 HTML 页面当作凭证',async t=>{
  const {writes}=await mount(t,{items:[{...pending(8),voucher_url:'/assets/sales_order_assets/payment_voucher/收款 1#.jpg'}]})
  let status=403
  globalThis.fetch=async()=>new Response('<html>登录页</html>',{status,headers:{'Content-Type':'text/html'}})
  button('查看付款凭证').click();await settle()
  assert.match(element('dialog[open] [role="alert"]').textContent,/无权/)
  assert.equal(element('dialog[open] img,dialog[open] iframe'),null)
  status=200
  button('重试').click();await settle()
  assert.match(element('dialog[open] [role="alert"]').textContent,/格式/)
  assert.equal(element('dialog[open] img,dialog[open] iframe'),null)
  assert.equal(writes.length,0)
})
