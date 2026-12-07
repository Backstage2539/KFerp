import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { compileScript, parse } from '@vue/compiler-sfc'
import { createSSRApp, h } from 'vue'
import { renderToString } from '@vue/server-renderer'
const filename = new URL('../views/ProductCreatorRunView.vue', import.meta.url)
const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename: filename.pathname })
let code = compileScript(descriptor, { id: 'pc-runtime-render', inlineTemplate: true }).content
// The canvas is irrelevant to form rendering; keep the real form and helpers.
code = code.replace(/import \{ (Background|VueFlow) \} from '[^']+'/g, (_, name) => `const ${name} = {render: () => null}`)
code = code.replace(/import BusinessGroupClassificationPicker from '[^']+'/g, 'const BusinessGroupClassificationPicker = {render: () => null}')
code = code.replace(/import ProductCreatorNode from '[^']+'/g, 'const ProductCreatorNode = {render: () => null}')
code = code.replace(/import ProductCreatorCustomerPicker from '[^']+'/g, 'const ProductCreatorCustomerPicker = {render: () => null}')
code = code.replace(/from (['"])([^'"]+)\1/g, (match, quote, path) => `from ${JSON.stringify(path.startsWith('.') ? new URL(path, filename).href : import.meta.resolve(path))}`)
const { default: Run } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
for (const version of [6, 7]) {
 test(`V${version} runtime renders variable-named outputs and existing-material input without errors`, async () => {
  const workflow = {version, variables:[{id:'name',name:'商品名',default_value:'樱桃'}],nodes:[
   {id:'raw',kind:'material',name:'配方原料候选',config:{data_role:'input',supply_mode:'purchase'}},
   {id:'output',kind:'product',name:'产出商品',config:{data_role:'output',name_parts:[{type:'variable',variable_id:'name'},{type:'text',value:'-成品'}]}}
  ],edges:[]}
  const modules = ['material','product'].map(kind=>({kind,name:kind,workflow_version:version,inputs:[],outputs:[],fields:[]}))
  const app = createSSRApp({render:()=>h(Run,{run:{id:1,status:'draft',workflow,inputs:{}},modules})})
  const html = await renderToString(app)
  assert.match(html,/樱桃-成品/)
  assert.match(html,/商品名/)
  assert.ok(html.indexOf('本次变量') < html.indexOf('本次建品归属'))
  if(version===7) {
   assert.match(html, /搜索物料名称、编码或规格/)
   assert.doesNotMatch(html,/默认物料行/)
  }
 })
}

test('variables used by saved naming combinations remain editable at the top of the run', async () => {
 const variable={id:'shared-name', name:'商品名称'}
 const parts=[{type:'variable',variable_id:variable.id}]
 const workflow={version:8,variables:[variable],nodes:[
  {id:'raw',kind:'material',name:'原料',config:{data_role:'input',supply_mode:'purchase'}},
  {id:'output',kind:'product',name:'成品',config:{data_role:'output'}},
 ],edges:[]}
 const modules=['material','product'].map(kind=>({kind,name:kind,workflow_version:8,inputs:[],outputs:[],fields:[]}))
 const render = (inputs) => renderToString(createSSRApp({render:()=>h(Run,{run:{
  id:56,status:'draft',workflow,inputs,variable_values:{'shared-name':'验收烘焙豆'},
 },modules})}))
 const raw = await render({raw:{rows:[{row_id:'new-raw',action:'create',name_parts:parts,name_parts_overridden:true}]}})
 assert.match(raw,/本次变量[^]*placeholder="填写商品名称" value="验收烘焙豆"/)
 const output = await render({output:{name_parts:parts}})
 assert.match(output,/本次变量[^]*placeholder="填写商品名称" value="验收烘焙豆"/)
})

test('PR778 V2 offers the single output name at the top without template variables', async () => {
 const nodes=[
  {id:'raw',kind:'material',name:'客户寄存的生豆',config:{data_role:'input',supply_mode:'purchase'}},
  {id:'route',kind:'process',name:'预选工艺',config:{route_id:4}},
  {id:'bom',kind:'bom',name:'加工 BOM',config:{output_type:'product'}},
  {id:'output',kind:'product',name:'咖啡代烘焙产出',config:{data_role:'output'}},
 ]
 const edges=[
  {id:'raw-bom',source:'raw',source_handle:'material',target:'bom',target_handle:'components',kind:'data'},
  {id:'route-bom',source:'route',source_handle:'route',target:'bom',target_handle:'route',kind:'data'},
  {id:'bom-output',source:'bom',source_handle:'assembly',target:'output',target_handle:'from_bom',kind:'data'},
 ]
 const modules=nodes.map(({kind})=>({kind,name:kind,workflow_version:8,inputs:[],outputs:[],fields:[]}))
 const render=(inputs,workflowNodes=nodes)=>renderToString(createSSRApp({render:()=>h(Run,{
  run:{id:83,status:'draft',workflow:{version:8,nodes:workflowNodes,edges},inputs},modules,
 })}))
 const draft=await render({})
 assert.match(draft,/本次变量[^]*placeholder="填写商品名称"[^]*本次建品归属/)
 assert.equal((draft.match(/placeholder="填写商品名称"/g)||[]).length,1)
 const reopened=await render({output:{name:'验收商品名称',name_mode:'manual'}})
 assert.match(reopened,/placeholder="填写商品名称" value="验收商品名称"/)
 assert.match(reopened,/<output[^>]*>验收商品名称<\/output>/)
 assert.doesNotMatch(await render({output:{action:'reuse'}}),/本次变量/)
 const multiple=await render({},[...nodes,{...nodes[3],id:'second-output'}])
 assert.doesNotMatch(multiple,/本次变量/)
 assert.equal((multiple.match(/placeholder="输入成品名称"/g)||[]).length,2)
})

test('V8 reuse disables dedicated upstream forms and their variables, retaining the selection control', async () => {
 const workflow = {version:8,variables:[{id:'upstream',name:'仅上游名称'}],nodes:[
  {id:'raw',kind:'material',name:'生豆',config:{data_role:'input',supply_mode:'purchase'}},
  {id:'roast',kind:'bom',name:'烘焙 BOM',config:{output_type:'material',route_id:1}},
  {id:'semi',kind:'material',name:'烘焙半成品',config:{data_role:'output',supply_mode:'manufacture',name_parts:[{type:'variable',variable_id:'upstream'}]}}
 ],edges:[{id:'a',source:'raw',source_handle:'material',target:'roast',target_handle:'components',kind:'data'},{id:'b',source:'roast',source_handle:'assembly',target:'semi',target_handle:'from_bom',kind:'data'}]}
 const modules=['material','bom'].map(kind=>({kind,name:kind,workflow_version:8,inputs:[],outputs:[],fields:[]}))
 const html=await renderToString(createSSRApp({render:()=>h(Run,{run:{id:8,status:'draft',workflow,inputs:{semi:{action:'reuse'}}},modules})}))
 assert.match(html,/已使用现有烘焙半成品，本步骤本次不执行/)
 assert.match(html,/pc-run-step-body[^>]* disabled/)
 assert.match(html,/搜索已有物料/)
 assert.doesNotMatch(html,/仅上游名称/)
})

test('completed run separates reused archives from created results',async()=>{
 const workflow={version:8,nodes:[],edges:[]}
 const current_objects=[{type:'material',id:140,name:'卡蒂姆5T中深烘',origin:'reused'},{type:'product',id:957,name:'坚果浓香挂耳-盒装',origin:'created'}]
 const html=await renderToString(createSSRApp({render:()=>h(Run,{run:{id:16,status:'config_committed',workflow,inputs:{},current_objects},modules:[]})}))
 assert.match(html,/aria-label="本次新建"[^]*坚果浓香挂耳-盒装[^]*aria-label="引用已有（未新建）"[^]*卡蒂姆5T中深烘/)
 assert.doesNotMatch(html,/正式业务档案已创建/)
})

test('processing is chosen independently on each new customer output', async () => {
 const workflow={version:8,nodes:['A','B'].map(id=>({id,kind:'product',name:id,config:{data_role:'output'}})),edges:[]}
 const modules=[{kind:'product',name:'商品',workflow_version:8,inputs:[],outputs:[],fields:[]}]
 const inputs={__run_settings:{default_customer_id:41},A:{name:'A',owner:'customer',customer_id:41,enable_processing:true},B:{name:'B',owner:'customer',customer_id:41}}
 const render = (run, canEnableProcessing) => renderToString(createSSRApp({render:()=>h(Run,{run:{id:26,workflow,inputs,...run},modules,canEnableProcessing})}))
 const draft=await render({status:'draft',preview:{valid:true,steps:[
  {node_id:'A',name:'A',details:{processing:{enabled:true,spec_names:['250g','500g']}}},
  {node_id:'B',name:'B'},
 ],issues:[]}},true)
 assert.match(draft,/本次建品归属/)
 assert.equal((draft.match(/用于代加工/g) || []).length,2)
 assert.match(draft,/input type="checkbox" checked[^>]*> 用于代加工/)
 assert.match(draft,/input type="checkbox"[^>]*> 用于代加工/)
 assert.match(draft,/本次开放代加工[^]*A[^]*250g、500g/)
 assert.doesNotMatch(draft,/本次开放代加工[^]*>B<span/)
 assert.doesNotMatch(await render({status:'draft',preview:{valid:true}},false),/用于代加工/)
 const steps={bom:{publication:{default:true,specifications:[{type:'product',id:97,product_id:97,owner_customer_id:41,published:true,name:'A'}]}}}
 const published=await render({status:'completed',business_results:{steps}},true)
 assert.match(published,/查看客户商品档案/)
 assert.doesNotMatch(published,/用于代加工/)
})

test('paired stages show one category control each, with both old values on conflict', async () => {
 const nodes = [
  {id:'roast',kind:'bom',name:'烘焙',config:{output_type:'material'}},
  {id:'semi',kind:'material',name:'散装熟豆',config:{data_role:'output'}},
  {id:'pack',kind:'bom',name:'包装',config:{output_type:'product'}},
  {id:'sku',kind:'product',name:'成品',config:{data_role:'output'}},
 ]
 const modules=['bom','material','product'].map(kind=>({kind,name:kind,workflow_version:8,inputs:[],outputs:[],fields:[]}))
 const workflow={version:8,nodes,edges:[{id:'a',source:'roast',source_handle:'assembly',target:'semi',target_handle:'from_bom',kind:'data'},{id:'b',source:'pack',source_handle:'assembly',target:'sku',target_handle:'from_bom',kind:'data'}]}
 const inputs={roast:{classification_group_id:9},semi:{classification_group_id:10}}
 const html=await renderToString(createSSRApp({render:()=>h(Run,{run:{id:50,status:'draft',workflow,inputs},modules})}))
 assert.equal((html.match(/class="pc-classification-pick"/g)||[]).length, 2)
 assert.match(html,/烘焙半成品分类/)
 assert.match(html,/袋装成品分类/)
 assert.match(html,/旧 BOM 分类[^]*分类 #9[^]*旧产出分类[^]*分类 #10/)
})

test('客户商品档案按钮使用商品维护角色可访问的路由和同一商品 ID', () => {
 const creator=fs.readFileSync(new URL('../views/ProductCreatorView.vue', import.meta.url),'utf8')
 assert.match(creator,/function openCustomerProduct\(product\) \{[\s\S]*?key: 'productSettings',[\s\S]*?params: \{customer_id: product.customerID, open_product_config_id: product.id\},[\s\S]*?params:\{run_id:run.value.id\}/)
})
