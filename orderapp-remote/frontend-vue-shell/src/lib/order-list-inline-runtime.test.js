import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import {parse,compileScript} from '@vue/compiler-sfc'
import {createSSRApp,h} from 'vue'
import {renderToString} from '@vue/server-renderer'
const filename=new URL('../views/OrdersView.vue',import.meta.url)
const {descriptor}=parse(fs.readFileSync(filename,'utf8'),{filename:filename.pathname})
let code=compileScript(descriptor,{id:'order-list-inline-runtime'}).content
code=code.replace(/import (\w+) from ['"][^'"]+\.vue['"]/g,(_,name)=>`const ${name}={render:()=>null}`)
code=code.replace(/from (['"])([^'"]+)\1/g,(_,q,path)=>`from ${JSON.stringify(path.startsWith('.')?new URL(/\.[a-z]+$/.test(path)?path:`${path}.js`,filename).href:import.meta.resolve(path))}`)
const {default:View}=await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
test('real OrdersView integrates row toggle, retry, and invalidation without opening editor',async()=>{
 let view;await renderToString(createSSRApp({setup(){view=View.setup({viewParams:{},workspaceMode:'',customerContextId:0,customerContextLabel:''},{expose(){}});return()=>h('div')}}))
 const original=globalThis.fetch;const paths=[]
 globalThis.fetch=async url=>{paths.push(String(url));return {ok:true,json:async()=>String(url).includes('/detail')?{edit_data:{items:[{item_id:5,product_name_snapshot:'样品',bom_spec_name:'50g',qty:'1',unit:'袋',unit_price:0,line_total:0}],shipping_amount:0,grand_total:0,notes:'冻结备注'}}:{rows:[],summary:{},page:1,limit:20}}}
 try {
   const plain={target:{closest:()=>null}}
   await view.handleInlineRowClick({id:4},plain)
   assert.equal(view.inlineDetail.id,4);assert.equal(view.inlineDetail.detail.notes,'冻结备注');assert.equal(view.orderDetailDrawerOpen.value,false)
   await view.handleInlineRowClick({id:5},{target:{closest:()=>({})}});assert.equal(view.inlineDetail.id,4)
   await view.load();assert.equal(view.inlineDetail.id,0);assert.equal(view.inlineDetail.detail,null)
   await view.inlineOrders.toggle(4);assert.equal(paths.filter(p=>p.includes('/detail')).length,2)
   await view.handlePaginationChange({page:2,pageSize:20});assert.equal(view.inlineDetail.id,0)
 }finally{globalThis.fetch=original}
})

test('real OrdersView rematches only the persisted batch and keeps shipment confirmation separate',async()=>{
 let view;await renderToString(createSSRApp({setup(){view=View.setup({viewParams:{},workspaceMode:'',customerContextId:0,customerContextLabel:''},{expose(){}});return()=>h('div')}}))
 const original=globalThis.fetch;const writes=[]
 globalThis.fetch=async(url,opts={})=>{if(opts.method==='POST')writes.push({url:String(url),body:JSON.parse(opts.body)});return {ok:true,json:async()=>String(url).includes('shipping-return-rematch')?{batch_id:1,rematched:true,pending:2,rows:[{row_no:3,status:'pending'},{row_no:5,status:'pending'}]}:{rows:[],summary:{},page:1,limit:20}}}
 try {view.returnBatchID.value=1;await view.rematchShippingReturn();assert.deepEqual(writes,[{url:'/api/orders/shipping-return-rematch',body:{batch_id:1}}]);assert.equal(view.returnReport.value.length,2);assert.match(view.shippingMessage.value,/未执行发货/);assert.equal(view.trackingExcelLoading.value,false)
 globalThis.fetch=async()=>({ok:false,status:400,json:async()=>({error:'重新匹配失败'})});await view.rematchShippingReturn();assert.equal(view.returnReport.value.length,2);assert.equal(view.shippingError.value,'重新匹配失败')
 }finally{globalThis.fetch=original}
})

test('current return filter reads all matches from the server and reloads the batch after selection', async () => {
  let view
  await renderToString(createSSRApp({setup() {
    view = View.setup({viewParams:{}, customerContextId:0}, {expose(){}})
    return () => h('div')
  }}))
  const previousWindow = globalThis.window, previousFetch = globalThis.fetch
  const url = new URL('http://localhost/vue-shell/?view=orders&shipping_return_batch_id=8')
  globalThis.window = {location:url, history:{replaceState() {}}}
  const paths = []
  let applied = false
  globalThis.fetch = async (u, opts) => {
    assert.notEqual(opts.method, 'POST')
    const requested = new URL(u, url)
    paths.push(requested.pathname)
    let result = {}
    if (requested.pathname === '/api/orders') {
      assert.equal(requested.searchParams.get('shipping_return_batch_id'), '8')
      result = {rows:[{id:135,order_no:'SO-TEST'}],summary:{orders:1},total:1}
    }
    if (requested.pathname === '/api/orders/shipping-return-batches/8') {
      const candidates = applied ? [] : [{order_id:135, order_no:'SO-TEST', version:'v1'}]
      result = {batch_id:8, rows:[6,7].map(id => ({id,status:applied?'applied':'pending',order_id:applied?135:0,candidates}))}
    }
    return {ok:true,json:async()=>result}
  }
  try {
    view.applyUrlFilters()
    await view.load()
    assert.equal(view.error.value, '')
    assert.equal(view.rows.value.length, 1)
    assert.equal(view.batchMatches.value.orderCount, 1)
    assert.equal(view.batchMatches.value.pendingCount, 2)
    assert.deepEqual(view.selectedOrderIDs.value, [])
    const candidate = view.returnReport.value[0].candidates[0]
    view.openReturnPicker(candidate, true)
    assert.deepEqual(view.pickerRows.value.map(r=>r.id), [6,7])
    applied = true
    await view.returnSelectionSaved()
    assert.equal(view.returnPicker.value, null)
    assert.equal(view.batchMatches.value.pendingCount, 0)
    assert.equal(view.batchMatches.value.orderCount, 1)
    assert.deepEqual(view.returnReport.value.map(r=>r.status), ['applied','applied'])
    assert.equal(paths.includes('/api/orders/shipping-return-candidates'), false)
    assert.equal(paths.filter(path=>path==='/api/orders/shipping-return-batches/8').length, 2)
  } finally { globalThis.window = previousWindow; globalThis.fetch = previousFetch }
})

test('role administrators can confirm shipping returns without an explicit orders.write grant', async () => {
  for (const [actor, expected] of [
    [{ account_type: 'employee', roles: [{code: 'admin'}] }, true],
    [{ account_type: 'employee', permissions: ['orders.read'] }, false],
    [{ account_type: 'channel_customer', roles: [{code:'admin'}], permissions: ['orders.write'] }, false],
  ]) {
    let view
    await renderToString(createSSRApp({setup() {
      view = View.setup({viewParams:{}, actor}, {expose(){}})
      return () => h('div')
    }}))
    assert.equal(view.canManageShippingReturns.value, expected)
  }
})

test('a missing return batch clears stale context and reloads normal orders with the other filters', async () => {
  const oldWindow = globalThis.window, oldFetch = globalThis.fetch
  try {
    for (const cancelFilter of [false, true]) {
      let view
      await renderToString(createSSRApp({setup() {
        view = View.setup({viewParams:{}, customerContextId:0}, {expose(){}})
        return () => h('div')
      }}))
      const location = new URL('http://localhost/vue-shell/?view=orders&shipping_return_batch_id=19&q=demo&page=4')
      let historyURL = ''
      globalThis.window = {location, history:{replaceState(_, __, url) {historyURL = url}}}
      const requests = []
      globalThis.fetch = async url => {
        const u = new URL(url, location)
        requests.push(u)
        if (u.pathname.endsWith('/shipping-return-batches/19')) {
          return {ok:false, status:404, json:async()=>({error:'导入批次不存在'})}
        }
        if (u.pathname === '/api/orders' && u.searchParams.has('shipping_return_batch_id')) {
          return {ok:false, status:400, json:async()=>({error:'无效筛选'})}
        }
        return {ok:true,json:async()=>u.pathname === '/api/orders'
          ? {rows:[{id:91,order_no:'SO-恢复'}],summary:{orders:1},total:1}
          : {}}
      }
      view.applyUrlFilters()
      view.returnReport.value = [{id:5}]
      if (cancelFilter) view.onlyReturnMatches.value = false
      await view.load()
      assert.equal(view.error.value, '')
      assert.equal(view.onlyReturnMatches.value, false)
      assert.equal(view.returnBatchID.value, 0)
      assert.deepEqual(view.returnReport.value, [])
      assert.equal(view.rows.value[0].id,91)
      assert.match(view.shippingError.value,/批次.*不存在/)
      const last = requests.filter(u=>u.pathname==='/api/orders').at(-1)
      assert.equal(last.searchParams.get('q'), 'demo')
      assert.equal(last.searchParams.get('page'), '1')
      assert.equal(last.searchParams.has('shipping_return_batch_id'), false)
      assert.doesNotMatch(historyURL,/shipping_return_batch_id/)
      await view.load()
      assert.equal(requests.filter(u=>u.pathname.endsWith('/shipping-return-batches/19')).length,1)
    }
  } finally { globalThis.window = oldWindow; globalThis.fetch = oldFetch }
})

test('列表首屏不等待回传候选，辅助请求失败不丢订单', async () => {
  let view
  await renderToString(createSSRApp({setup() {
    view = View.setup({viewParams:{}, customerContextId:0}, {expose(){}})
    return () => h('div')
  }}))
  const previous = globalThis.fetch
  const oldWindow = globalThis.window
  globalThis.window = { location: new URL('http://localhost/vue-shell/?view=orders'), history:{replaceState(){}} }
  let finish
  const delayed = new Promise(resolve => { finish = resolve })
  globalThis.fetch = async url => {
    if (String(url).includes('shipping-return-candidates')) return delayed
    return { ok:true, json:async()=>({ rows:[{id:513}], templates:[{id:'sf'}] }) }
  }
  const loaded = view.load()
  try {
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(view.loading.value, false)
    assert.equal(view.rows.value[0].id, 513)
    finish({ok:false,status:500,json:async()=>({error:'候选暂不可用'})})
    await loaded
    assert.equal(view.error.value, '')
    assert.match(view.shippingError.value, /候选暂不可用/)
    assert.equal(view.returnTemplates.value.length, 1)
    assert.equal(view.rows.value[0].id, 513)
  } finally {
    finish({ok:true,json:async()=>({})})
    await loaded
    globalThis.window = oldWindow
    globalThis.fetch = previous
  }
})

test('行展开和抽屉均只请求轻量明细，切单后的旧响应不会覆盖新订单', async () => {
  let view
  await renderToString(createSSRApp({setup() {
    view = View.setup({viewParams:{}, customerContextId:0}, {expose(){}})
    return () => h('div')
  }}))
  const previous = globalThis.fetch, paths = []
  let release
  globalThis.fetch = async url => {
    paths.push(new URL(url,'https://example.test'))
    if (String(url).includes('/21/')) await new Promise(resolve => { release = resolve })
    return {ok:true,json:async()=>({edit_data:{receiver_name:'测试收件人',items:[]}})}
  }
  try {
    await view.inlineOrders.toggle(20)
    view.openOrderDetailDrawer({id:21})
    view.openOrderDetailDrawer({id:22})
    await new Promise(resolve => setImmediate(resolve))
    release()
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(view.activeOrderDetail.value.id,22)
    assert.equal(view.activeOrderDetail.value.receiver_name,'测试收件人')
    assert.equal(paths.length,3)
    assert.ok(paths.every(url => url.searchParams.get('lightweight') === '1'))
  } finally { release?.(); globalThis.fetch = previous }
})

test('template upload opens a separate batch review and must not send a shipment request', async t => {
  let vm
  await renderToString(createSSRApp({ setup() {
    vm = View.setup({viewParams:{},actor:{permissions:['orders.write']}},{expose(){}})
    return ()=>h('div')
  }}))
  const batch = {batch_id:9,rows:[{id:88,batch_id:9,status:'pending'}]}
  const writes = []
  t.mock.method(globalThis,'fetch',async (url,opts={})=>{
    if (opts.method==='POST') writes.push([url,opts.body.get('template_id')])
    return {ok:true,status:200,json:async()=>String(url).includes('shipping-')?batch:{rows:[],summary:{}}}
  })
  vm.trackingExcelFile.value=new Blob(['mock'])
  await vm.uploadTrackingExcel()
  assert.deepEqual(writes,[['/api/orders/shipping-tracking-excel','sf-recipient']])
  assert.equal(vm.returnReview.value.id,9)
  assert.equal(vm.returnReview.value.rows[0].id,88)
  assert.deepEqual(vm.selectedOrderIDs.value,[])
  assert.match(vm.shippingMessage.value,/本次未执行发货/)
  vm.returnReview.value=null
  await vm.refreshReturnReview()
  assert.equal(vm.returnReview.value.id,9)
  assert.equal(writes.length,1)
  vm.openReturnPicker({order_id:71,order_no:'SO-71'},true)
  assert.equal(vm.returnReview.value,null)
  assert.equal(vm.returnPicker.value.id,71)
})

async function returnListVM(t, respond) {
  let view
  await renderToString(createSSRApp({setup() {
    view=View.setup({viewParams:{},customerContextId:0,actor:{permissions:['orders.write']}},{expose(){}})
    return ()=>h('div')
  }}))
  const original=globalThis.window
  t.after(()=>{globalThis.window=original})
  const location=new URL('http://localhost/vue-shell/?view=orders')
  globalThis.window={location,history:{replaceState(_state,_title,url){location.href=new URL(url,location).href}}}
  t.mock.method(globalThis,'fetch',async (url,opts={})=>{
    const u=new URL(url,location)
    const data=await respond(u.pathname,opts,u)
    if(data instanceof Response) return data
    return Response.json(data ?? {rows:[{id:135}],total:1,page:1,limit:20,summary:{}})
  })
  return view
}

const currentTicket=(id,batch_id)=>({id,batch_id,order_id:135,tracking_no:'SF'+id,version:'v1',can_select:true})
const newReport=(id,rows)=>({batch_id:id,current_batch_id:id,rows})

test('订单未启用匹配筛选也只看本次候选，空回传不回退，更换文件清除旧选择',async t=>{
  let latest=7
  const view=await returnListVM(t, path=>{
    if(path.endsWith('/shipping-return-candidates')) return {current_batch_id:latest,rows:[currentTicket(9,9),currentTicket(7,7)]}
    if(path.endsWith('/shipping-tracking-excel')) return newReport(8,[])
    if(path.endsWith('/shipping-return-batches/8')) return newReport(8,[])
  })
  await view.load()
  view.openReturnPicker({id:135})
  assert.deepEqual(view.pickerRows.value.map(r=>r.id),[7])
  latest=8
  view.trackingExcelFile.value=new Blob(['new'])
  await view.uploadTrackingExcel()
  assert.equal(view.returnPicker.value,null)
  assert.equal(view.returnReview.value.id,8)
  assert.equal(view.visibleReturnCandidates.value.size,0)
  assert.equal(view.batchMatches.value.orderCount,0)
})

test('一次成功回传只展示当前单号，导入失败不覆盖，取消本次筛选也不叠加旧运单',async t=>{
  const report=newReport(7,[{...currentTicket(7,7),status:'pending',candidates:[currentTicket(7,7)]}])
  let failed=false
  const view=await returnListVM(t,path=>{
    if(path.endsWith('/shipping-return-candidates')) return {current_batch_id:7,rows:[currentTicket(9,9),currentTicket(7,7)]}
    if(path.endsWith('/shipping-tracking-excel') && failed) return Response.json({error:'上传失败'},{status:400})
    if(path.includes('/shipping-')) return report
  })
  view.trackingExcelFile.value=new Blob(['test'])
  await view.uploadTrackingExcel()
  view.returnReview.value=null
  view.onlyReturnMatches.value=true
  await view.load()
  view.onlyReturnMatches.value=false
  await view.load()
  assert.deepEqual(view.visibleReturnCandidates.value.get(135).map(r=>r.id),[7])
  failed=true
  view.trackingExcelFile.value=new Blob(['bad'])
  await view.uploadTrackingExcel()
  assert.equal(view.returnBatchID.value,7)
  assert.deepEqual(view.visibleReturnCandidates.value.get(135).map(r=>r.id),[7])
})

test('旧链接即使仍能读取历史明细也必须恢复到当前文件，清除过期复选及弹窗', async t=>{
  const view=await returnListVM(t,(path,opts,u)=>{
    if(path.endsWith('/shipping-return-batches/9'))return {batch_id:9,current_batch_id:7,rows:[{id:9,status:'applied',order_id:135}]}
    if(path==='/api/orders'&&u.searchParams.get('shipping_return_batch_id')==='9') return Response.json({error:'已切换',code:'shipping_return_batch_stale'},{status:409})
    if(path.endsWith('/shipping-return-candidates'))return {current_batch_id:7,rows:[]}
    if(path.endsWith('/shipping-return-batches/7'))return newReport(7,[])
  })
  window.location.search='?view=orders&shipping_return_batch_id=9&page=4'
  view.applyUrlFilters()
  view.returnPicker.value={id:135}
  view.returnReview.value={id:9,rows:[]}
  view.selectedOrderIDs.value=[135]
  await view.load()
  assert.equal(view.error.value,'')
  assert.equal(view.returnReview.value,null)
  assert.equal(view.returnPicker.value,null)
  assert.deepEqual(view.selectedOrderIDs.value,[])
  assert.notEqual(view.returnBatchID.value,9)
  assert.notEqual(window.location.searchParams.get('shipping_return_batch_id'),'9')
  assert.equal(view.batchMatches.value.orderCount,0)
})

test('寄件更正仅供内部可回填员工处理有效、已发货的单票代发，复制时仍可录入新单收件信息', async () => {
  const order = { id: 14, portal_service_code: 'direct_ship', fulfillment_mode: 'on_demand',
    ship_status: '已发货', confirmation_status: 'accepted', ship_tracking_no: 'SF-A', shipping_return_managed: true }
  for (const [actor, allowed] of [
    [{account_type:'employee', permissions:['orders.write']}, true],
    [{basic_auth_admin:true}, true],
    [{account_type:'employee', permissions:['orders.read']}, false],
    [{account_type:'channel_customer', permissions:['*']}, false],
    [{customer_account_mode:true, permissions:['*']}, false],
  ]) {
    let view
    await renderToString(createSSRApp({setup() {
      view = View.setup({ viewParams:{}, actor }, {expose(){}})
      return () => h('div')
    }}))
    view.activeOrderDetail.value = { ...order }
    assert.equal(view.canCorrectShipping.value, allowed)
    view.activeOrderDetail.value.ship_tracking_no = ''
    assert.equal(view.canCorrectShipping.value, allowed, '移除运单后仍可修改本单收件信息')
    for (const change of [
      {shipping_return_managed:false}, {is_void:true}, {ship_tracking_no:'SF-A\nSF-B'}, {delivery_mode:'customer_stock'}, {portal_service_code:'product_order'},
      {fulfillment_mode:''}, {confirmation_status:'pending'}, {ship_method:'pickup'}, {ship_status:'待发货'},
      {confirmation_required:true}, {fulfillment_paused:true}, {resolution_status:'closed'}, {ship_method:'self_pickup'},
    ]) {
      view.activeOrderDetail.value = {...order, ...change}
      assert.equal(view.canCorrectShipping.value, false, JSON.stringify(change))
    }
    view.copyOrder(order)
    assert.equal(view.canCorrectShipping.value, false)
    assert.equal(view.shippedDirectShip.value, false, '复制时不能隐藏新单的收件表单')
  }
})

test('单独改订单日期不依赖整单权限状态，客户、只读、复制及财务锁定时不可改', async () => {
  const row = { id: 9, order_date: '2026-10-01', edit_revision: 'r1', can_edit: false, ship_status: '已发货',
    confirmation_status: 'accepted', fulfillment_mode: 'stock', portal_service_code: 'direct_ship' }
  for (const [actor, allowed] of [
    [{permissions:['orders.write']}, true], [{basic_auth_admin:true}, true], [{permissions:['orders.read']}, false],
    [{account_type:'channel_customer', permissions:['*']}, false], [{customer_account_mode:true,permissions:['*']},false],
  ]) {
    let v
    await renderToString(createSSRApp({setup() {
      v=View.setup({actor,viewParams:{}},{expose(){}})
      return ()=>h('div')
    }}))
    v.activeOrderDetail.value={...row}
    assert.equal(v.canEditDate.value,allowed)
    assert.equal(v.canOpenEditor.value,false)
    for (const change of [{is_void:true},{confirmation_required:true},{confirmation_status:'pending'},
        {finance_review:{status:'confirmed'}},{finance_review:{status:'closed'}},{finance_review:{correction_id:7}},
        {fulfillment_paused:true},{resolution_status:'closed'},{edit_revision:''}]) {
      v.activeOrderDetail.value={...row,...change}
      assert.equal(v.canEditDate.value,false,JSON.stringify(change))
    }
    v.activeOrderDetail.value={...row,shipping_return_managed:false,can_edit:true}
    assert.equal(v.canOpenEditor.value,false)
    assert.equal(v.showTrackingFill.value,allowed)
    v.copyOrder(row)
    assert.equal(v.canEditDate.value,false)
    assert.equal(v.editorOpen.value,true)
    assert.equal(v.showTrackingFill.value,false)
  }
})
