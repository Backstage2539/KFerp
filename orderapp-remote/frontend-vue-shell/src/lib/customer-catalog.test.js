import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {customerCatalogProjection,customerCatalogCopyPayload,customerCatalogCustomerID,customerCatalogProductRows} from './customer-catalog.js'
test('customer catalog projects source identities with independent names and full tree',()=>{
 const data={nodes:[{id:90,source_group_id:10,source_item_id:0,name:'客户豆单',sort_order:1},{id:91,source_group_id:10,source_item_id:11,parent_source_item_id:0,name:'客户精品',sort_order:1},{id:92,source_group_id:10,source_item_id:12,parent_source_item_id:11,name:'客户产地',sort_order:1}],assignments:[{object_id:1,group_id:10,group_item_id:12}]}
 const p=customerCatalogProjection(data);assert.equal(p.groups[0].id,10);assert.equal(p.groups[0].name,'客户豆单');assert.equal(p.groups[0].items[0].children[0].name,'客户产地');assert.deepEqual(p.assignments,data.assignments)
})
test('BOM and material archives use customer classification names for their scoped rows', () => {
  const materials = readFileSync(new URL('../views/MaterialsView.vue', import.meta.url), 'utf8')
  const boms = readFileSync(new URL('../views/BomView.vue', import.meta.url), 'utf8')
  assert.match(materials, /groupRowsByBusinessGroupTemplates\(filteredMaterialRows\.value[\s\S]*?templates: materialDisplayClassifications\.value/)
  assert.match(boms, /groupRowsByBusinessGroupTemplates\(productionBomRows\.value[\s\S]*?templates: productionBomDisplayClassifications\.value/)
  assert.match(materials, /fetchMaterialCustomerClassifications/)
  assert.match(boms, /fetchCustomerCatalogProjection/)
  for (const source of [materials, boms]) {
    assert.match(source, /customerClassificationCatalog\.customerID === /)
  }
})
test('all copy never uses loaded or selected products; selected copy deduplicates',()=>{
 assert.deepEqual(customerCatalogCopyPayload(42,'all',[1]),{customer_id:42,mode:'all',product_ids:[]})
 assert.deepEqual(customerCatalogCopyPayload(42,'selected',[1,1,2]),{customer_id:42,mode:'selected',product_ids:[1,2]})
 assert.throws(()=>customerCatalogCopyPayload(0,'all',[]));assert.throws(()=>customerCatalogCopyPayload(42,'selected',[]))
})
test('ownership filter resolves customer alias and never another customer name',()=>{
 assert.equal(customerCatalogCustomerID('customer:42',0),42)
 const refs=[{product_id:1,customer_id:42,customer_display_name:'客户名',active:true},{product_id:1,customer_id:43,customer_display_name:'其他名',active:true}]
 const rows=customerCatalogProductRows([{id:1,name:'原名'}],refs,42);assert.equal(rows[0].name,'客户名');assert.equal(rows[0].canonical_name,'原名')
})
test('three copy actions share the API and customer editing cannot write the product master',()=>{
 const s=readFileSync(new URL('../views/ProductSettingsView.vue',import.meta.url),'utf8')
 assert.ok(s.includes('复制全部商品到客户'));assert.ok(s.includes('复制所选商品到客户'))
 assert.ok(s.includes('/api/product-settings/customer-catalog/copy'));assert.ok(s.includes('openCustomerAwareProductName'))
 const customerProductClick = s.slice(s.indexOf('function openCustomerAwareProductName'), s.indexOf('function openCustomerCategoryNames'))
 assert.match(customerProductClick, /openProductProductionConfig\(row\)/)
 assert.doesNotMatch(customerProductClick, /openProductReferenceEditor/)
 const costing=readFileSync(new URL('../views/CostingView.vue',import.meta.url),'utf8');assert.ok(costing.includes('customerCatalogProjection'))
})
test('copy feedback remains visible in the product page and price ownership searches the complete customer directory',()=>{
 const product=readFileSync(new URL('../views/ProductSettingsView.vue',import.meta.url),'utf8')
 assert.match(product.slice(0,product.indexOf('<section class="settings-workbench">')),/role="status"/)
 const price=readFileSync(new URL('../views/CostingView.vue',import.meta.url),'utf8')
 assert.match(price,/<SearchableSelect[\s\S]*?v-model="versionListScope"/)
 assert.match(price,/await fetchAllCustomerOptions\(\)/)
})
import {buildProductCatalogTemplatePriceListTypeOptions,matchesProductCatalogPriceListType} from './product-price-list-types.js'
test('customer price picker keeps uncategorized copied products selectable',()=>{
 const items=[{product_id:1,name:'已分类'},{product_id:2,name:'未分类'}]
 const assignments=[{group_id:10,group_item_id:11,object_id:1,object_key:'product',usage_key:'product_catalog'}]
 const types=buildProductCatalogTemplatePriceListTypeOptions(items,{templates:[{id:10,name:'客户类',items:[{id:11,name:'子类'}]}],assignments,includeUnclassified:true})
 const unclassified=types.find(t=>t.productCatalogUnclassified)
 assert.ok(unclassified);assert.equal(unclassified.itemCount,1)
 assert.equal(matchesProductCatalogPriceListType(items[1],unclassified,{assignments}),true)
 assert.equal(matchesProductCatalogPriceListType(items[0],unclassified,{assignments}),false)
})
test('customer catalog uses remove binding and never master deactivation',()=>{
 const s=readFileSync(new URL('../views/ProductSettingsView.vue',import.meta.url),'utf8')
 assert.match(s,/catalogCustomerID[^\n]*removeCustomerCatalogProducts/)
 assert.match(s,/customer-catalog\/remove/)
})
test('copied customer price types equal source types and keep true unclassified products',()=>{
 const items=[{product_id:1},{product_id:2},{product_id:3}]
 const data={nodes:[{id:1,source_group_id:10,source_item_id:0,name:'咖啡豆'},{id:2,source_group_id:10,source_item_id:11,name:'客户意式'},{id:3,source_group_id:20,source_item_id:0,name:'生豆'},{id:4,source_group_id:20,source_item_id:21,name:'生豆分类'}],assignments:[{object_id:1,group_id:10,group_item_id:11,usage_key:'product_catalog',object_key:'product'},{object_id:2,group_id:20,group_item_id:21,usage_key:'product_catalog',object_key:'product'}]}
 const projected=customerCatalogProjection(data)
 const types=buildProductCatalogTemplatePriceListTypeOptions(items,{templates:projected.groups,assignments:projected.assignments,includeUnclassified:true})
 assert.deepEqual(types.map(t=>[t.label,t.itemCount]),[['咖啡豆',1],['生豆',1],['未分类',1]])
 assert.equal(projected.groups[0].items[0].name,'客户意式')
})

test('reopening an owned product uses the renamed archive even with an older customer alias', () => {
  const ref = {product_id:991, customer_id:92, customer_display_name:'原客户显示名', active:true}
  const [row] = customerCatalogProductRows([{id:991, customer_id:92, name:'已保存的新档案名'}], [ref], 92)
  assert.equal(row.name, '已保存的新档案名')
  assert.equal(row.customer_reference.customer_display_name, '原客户显示名')
})

test('material groups use the selected material templates even with existing customer product categories', async () => {
  const { materialClassificationGroups, materialClassificationReference } = await import('./customer-catalog.js')
  const templates = [{ id: 21, name: '生豆', items: [{ id: 31, name: '水洗' }] }]
  const catalog = { mode: 'default', groups: [{ id: 9, name: '烘焙豆', customer_catalog_node_id: 50 }] }
  assert.deepEqual(materialClassificationGroups(catalog, templates), templates)
  assert.deepEqual(materialClassificationGroups(catalog, []), [])
  assert.deepEqual(materialClassificationReference(catalog, 21, 31), { use_default_material_group: true })
  const custom = { ...catalog, mode: 'customer' }
  assert.deepEqual(materialClassificationGroups(custom, templates), custom.groups)
  assert.deepEqual(materialClassificationReference(custom, 9, 0), { customer_catalog_node_id: 50 })
  assert.throws(() => materialClassificationReference(custom, 21, 31), /客户分组/)
  assert.deepEqual(materialClassificationGroups(null, templates), [])
})

test('maintenance opens a customer-specific choice on the material page and does not change global template settings', () => {
  const page = readFileSync(new URL('../views/MaterialsView.vue', import.meta.url), 'utf8')
  assert.ok(page.includes('使用默认物料分组') && page.includes('使用客户目录分组'))
  assert.ok(!page.includes('open_customer_categories'))
  assert.ok(page.includes('saveMaterialCustomerClassificationMode'))
  assert.ok(page.includes('materialClassificationReference'))
})

test('the material source picker hides reserved groups and only saves the current customer', async (t) => {
  const { fetchMaterialCustomerClassifications, saveMaterialCustomerClassificationMode } = await import('./customer-catalog.js')
  const calls = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    calls.push([url, init.method || 'GET', init.body])
    return Response.json({ mode: 'default', configured: false, nodes: [
      {id: 1, source_group_id: 3, name: '仓库库存默认分组'},
      {id: 2, source_group_id: 10, name: '烘焙咖啡豆'},
    ] })
  })
  const data = await fetchMaterialCustomerClassifications(52)
  assert.equal(data.mode, 'default')
  assert.equal(data.configured, false)
  assert.deepEqual(data.groups.map(g => g.id), [10])
  await saveMaterialCustomerClassificationMode(52, 'customer')
  const url = '/api/materials/customer-classifications?customer_id=52'
  assert.deepEqual(calls, [[url, 'GET', undefined], [url, 'PUT', '{"mode":"customer"}']])
})
