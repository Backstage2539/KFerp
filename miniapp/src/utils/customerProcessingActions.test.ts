import { beforeAll, beforeEach, afterEach, expect, it, vi } from 'vitest'
import { h, ssrContextKey, type Component } from 'vue'
import { createPinia } from 'pinia'
import DirectShip from '../components/CustomerDirectShipPanel.vue'
import Detail from '../pages/processing-request-detail/processing-request-detail.vue'
import Address from '../pages/customer-addresses/customer-addresses.vue'
import History from '../components/ProcessingHistoryPanel.vue'
import { useCustomerOrderDraftStore } from '../stores/customerOrderDraft'
import { useSessionStore } from '../stores/session'
import { acceptRecipientConsent } from './recipientConsent'
import { createDirectShipDraftLine } from './directShipDraft'
import { renderer, text, find, settle, clientRender, type Node } from './pageRuntimeTestSupport'

const hooks = vi.hoisted(() => ({ load: (_: Record<string,string>) => {}, show: () => {} }))
const api = vi.hoisted(() => ({
  previewDirectShipRequest: vi.fn(), fetchProcessingRequestDetail: vi.fn(), fetchDirectShipCatalog: vi.fn(),
  fetchRecipientAddresses: vi.fn(), updateRecipientAddress: vi.fn(), createRecipientAddress: vi.fn(),
}))
const history = vi.hoisted(() => vi.fn())
const output = vi.hoisted(() => vi.fn())
vi.mock('../api/customerPortal', async original => ({ ...await original<typeof import('../api/customerPortal')>(), ...api }))
vi.mock('../api/processingHistory', async original => ({ ...await original<typeof import('../api/processingHistory')>(), getProcessingHistory: history }))
vi.mock('./fileOutput', () => ({ openMiniappFileOutput: output }))
vi.mock('@dcloudio/uni-app', () => ({
  onLoad: (fn: typeof hooks.load) => { hooks.load = fn },
  onShow: (fn: typeof hooks.show) => { hooks.show = fn },
  onHide: vi.fn(), onUnload: vi.fn(), onShareAppMessage: vi.fn(), onShareTimeline: vi.fn(),
}))
vi.mock('./miniappShare', () => ({ defaultMiniappShare: vi.fn(), defaultMiniappTimelineShare: vi.fn(), refreshMiniappShareMenu: vi.fn() }))
vi.mock('../components/EnvironmentBadge.vue', () => ({ default: () => null }))
vi.mock('../components/PullUpBrandFooter.vue', () => ({ default: () => null }))
vi.mock('../components/ProductFamilyPickerSheet.vue', () => ({ default: () => null }))
vi.mock('../components/RecipientConsent.vue', () => ({ default: () => null }))

const recipient = { id: 77, customer_id: 7, recipient_name:'样例收件人', phone:'1234', detail_address:'测试地址', revision:5, is_default:true }
const draft = { order_date:'2026-11-02', recipient, note:'保留备注', lines:[{...createDirectShipDraftLine(),product_id:31,qty:3}], idempotency_key:'old' }
const spec = { product_id:9, sku_id:9, bom_spec_id:10, bom_variant_id:11, spec_label:'10g', inventory_unit:'袋', physical_available_qty:8, available_qty:8 }
const catalog = {current_customer_id:7, fulfillment_mode:'stock', product_families:[{name:'挂耳',specs:[spec]}]}
const navigate = vi.fn(), modal = vi.fn()
let cleanup: () => void
beforeAll(() => {
  clientRender(DirectShip, '../components/CustomerDirectShipPanel.vue')
  clientRender(Detail, '../pages/processing-request-detail/processing-request-detail.vue')
  clientRender(Address, '../pages/customer-addresses/customer-addresses.vue')
  clientRender(History, '../components/ProcessingHistoryPanel.vue')
})
beforeEach(() => {
  vi.clearAllMocks()
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'development')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://dev.qacoohee.com/app')
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
  vi.stubGlobal('uni', { $on:vi.fn(), $off:vi.fn(), getStorageSync:vi.fn(), setStorageSync:vi.fn(), showToast:vi.fn(), showModal:modal, navigateTo:navigate, navigateBack:vi.fn(), $emit:vi.fn() })
  api.fetchRecipientAddresses.mockResolvedValue({rows:[recipient]})
  api.createRecipientAddress.mockResolvedValue({...recipient, id:78})
  api.updateRecipientAddress.mockResolvedValue(recipient)
  api.fetchDirectShipCatalog.mockResolvedValue(catalog)
  api.previewDirectShipRequest.mockResolvedValue({can_submit:true,stock_ready:true,items:[]})
  api.fetchProcessingRequestDetail.mockResolvedValue({request:{id:3,request_no:'PJ-3',status:'pending',items:[
    {id:15, product_id:9,bom_spec_id:10,bom_variant_id:11,spec_name:'10g',product_name:'挂耳',inventory_unit:'bag',qty:30,
      target_warehouse:'virtual_test',target_warehouse_name:'成品仓',material_reserved_g:14200,
      material_reserved_units:1310,material_reserved_by_unit:{pic:1290,袋:20},
      supply_links:[{id:7,source_warehouse:'virtual_test',source_warehouse_name:'原料仓',consumer_request_no:'PJ-3',component_name:'熟豆',required:10,converted:0,unit:'kg'}],
      materials:[{material_name:'测试粉',material_id:36,is_semi_finished:true,owner_type:'customer',unit:'kg',required_g:1000}],
      production_steps:[{work_order_id:2,work_order_no:'WO-2',operation:'磨粉',status:'pending',sequence:1,actual_output_qty:2,output_unit:'pic'}]},
    {id:16,product_id:10,product_name:'豆',inventory_unit:'kg',qty:2,material_reserved_units:7,target_warehouse:'virtual_old'},
  ]}})
  history.mockResolvedValue({rows:[],columns:[],total:0})
})
afterEach(() => { cleanup?.(); vi.unstubAllGlobals(); vi.unstubAllEnvs() })

async function mount(component: Component, query: Record<string,string> = {}, withDraft = true) {
  const root:Node = {type:'root',children:[],props:{}}
  const props = component === History ? { token:'token', initialSection:'expected' } : {}
  const app = renderer.createApp({render:() => h(component,props)})
  cleanup = () => app.unmount()
  const pinia = createPinia()
  app.use(pinia)
  app.provide(ssrContextKey,{modules:new Set()})
  const session = useSessionStore(pinia)
  session.$patch({token:'token', currentCustomerID:7, miniUserID:9, accountType:'customer', fulfillmentModes:['stock'], capabilities:[{code:'processing',enabled:true},{code:'direct_ship',enabled:true}]})
  acceptRecipientConsent(session)
  const drafts = useCustomerOrderDraftStore(pinia)
  if(withDraft) drafts.saveDraft(7,'direct_ship',draft,'stock')
  drafts.saveDraft(7,'direct_ship',draft,'on_demand')
  drafts.saveDraft(8,'direct_ship',draft,'stock')
  app.mount(root)
  if (component !== History) { hooks.load(query); hooks.show() }
  await settle()
  const button = (name:string) => find(root,node => node.type==='button' && text(node).includes(name))[0]
  const tap = async (name:string) => { button(name).props.onTap(); await settle() }
  return { root, drafts, pinia, session, tap, button, stock: () => drafts.restoreDraft(7,'direct_ship','stock') }
}

it('renders independent weight and unit reservations, scoped warehouse names, step labels and order numbers', async () => {
  const {root,tap} = await mount(Detail,{id:'3'})
  for (const expected of ['14.2 kg','1290 个','20 袋','7 件','成品仓','原料仓','仓库名称未记录','磨粉','WO-2','30 袋']) expect(text(root)).toContain(expected)
  expect(text(root)).toContain('测试粉 · 加工半成品')
  expect(text(root)).not.toMatch(/virtual_|pending|pic|bag/)
  await tap('磨粉')
  expect(text(root)).toContain('磨粉 · 待处理')
  expect(text(root)).toContain('产出 2 个')
})

it('keeps the stock draft on cancel and appends only after explicit confirmation', async () => {
  const {tap,stock} = await mount(Detail,{id:'3'})
  modal.mockResolvedValueOnce({confirm:false}).mockResolvedValueOnce({confirm:true})
  await tap('继续下单')
  expect(stock()).toEqual(draft)
  expect(navigate).not.toHaveBeenCalled()
  await tap('继续下单')
  expect(modal).toHaveBeenCalledWith(expect.objectContaining({cancelText:'保留草稿',confirmText:'追加商品'}))
  expect(stock()).toMatchObject({...draft,lines:[draft.lines[0],{product_id:9,bom_spec_id:10}],idempotency_key:expect.not.stringMatching(/^old$/)})
  expect(navigate).toHaveBeenCalledTimes(1)
})

it('preserves an intentionally empty note when appending to an existing draft', async () => {
  const {drafts,tap,stock} = await mount(Detail,{id:'3'})
  drafts.saveDraft(7,'direct_ship',{...draft,note:''},'stock')
  modal.mockResolvedValueOnce({confirm:true})
  await tap('继续下单')
  expect(stock()?.lines).toHaveLength(2)
  expect(stock()?.note).toBe('')
})

it('does not touch another customer or fulfillment mode and skips an unnecessary prompt', async () => {
  const {drafts,tap,stock} = await mount(Detail,{id:'3'},false)
  await tap('继续下单')
  expect(modal).not.toHaveBeenCalled()
  expect(stock()?.lines[0].product_id).toBe(9)
  expect(drafts.restoreDraft(8,'direct_ship','stock')).toEqual(draft)
  expect(drafts.restoreDraft(7,'direct_ship','on_demand')).toEqual(draft)
})

it('ignores a stale confirmation after switching customer', async () => {
  const {session,tap,stock,drafts} = await mount(Detail,{id:'3'})
  modal.mockImplementationOnce(async () => { session.currentCustomerID = 8; return {confirm:true} })
  await tap('继续下单')
  expect(stock()).toEqual(draft)
  expect(drafts.restoreDraft(8,'direct_ship','stock')).toEqual(draft)
  expect(navigate).not.toHaveBeenCalled()
})

it('creates a fresh address even when the stock draft had a default recipient', async () => {
  const {root,tap,drafts} = await mount(Address,{order_mode:'direct_ship',fulfillment_mode:'stock'})
  for (const [name,value] of [['收件人','新收件人'],['联系电话','5678'],['详细地址','新地址']]) {
    find(root,node => node.props.placeholder===name)[0].props['onUpdate:modelValue'](value)
  }
  await tap('保存并使用')
  expect(api.updateRecipientAddress).not.toHaveBeenCalled()
  expect(api.createRecipientAddress).toHaveBeenCalledWith('token',expect.objectContaining({recipient_name:'新收件人',expected_revision:0,is_default:false}))
  expect(drafts.consumeRecipient(7,'direct_ship','stock')?.id).toBe(78)
})

it('edits only the explicitly selected address with its revision', async () => {
  const {tap} = await mount(Address,{order_mode:'direct_ship',address_id:'77'})
  await tap('保存并使用')
  expect(api.updateRecipientAddress).toHaveBeenCalledWith('token',77,expect.objectContaining({expected_revision:5}))
  expect(api.createRecipientAddress).not.toHaveBeenCalled()
})

it('does not substitute a draft address for an unavailable edit target', async () => {
  const {root,button} = await mount(Address,{order_mode:'direct_ship',fulfillment_mode:'stock',address_id:'99'})
  expect(Boolean(button('保存并使用'))).toBe(false)
  expect(text(root)).toContain('地址不存在')
})

it('clearing dates applies immediately and exports only the visible remaining filters', async () => {
  history.mockResolvedValue({rows:[],columns:[],total:41})
  const {root,tap,button} = await mount(History)
  await tap('代加工历史')
  find(root,n => n.type==='picker')[0].props.onChange({detail:{value:'2026-11-01'}})
  find(root,n => n.type==='input')[0].props['onUpdate:modelValue']('挂耳')
  await settle()
  expect(button('下载综合').props.disabled).toBe(true)
  await tap('下载综合')
  expect(output).not.toHaveBeenCalled()
  await tap('查询')
  await tap('下一页')
  expect(text(root)).toContain('将导出 2026-11-01 起的数据')
  await tap('下载综合')
  expect(output.mock.calls[0][0].path).toContain('date_from=2026-11-01')
  await tap('全部日期')
  await tap('下载综合')
  expect(text(root)).toContain('将导出全部日期的数据')
  expect(history).toHaveBeenCalledTimes(4)
  expect(history).toHaveBeenLastCalledWith('token','expected',{product:'挂耳',date_from:'',date_to:''},1)
  expect(decodeURIComponent(output.mock.calls[1][0].path)).toBe('/api/mini/processing-history/report.xlsx?product=挂耳')
})

it('leaves a draft edited during the prompt intact', async () => {
  const {drafts,tap,stock} = await mount(Detail,{id:'3'})
  const changed = {...draft, note:'刚修改的备注'}
  modal.mockImplementationOnce(async () => { drafts.saveDraft(7,'direct_ship',changed,'stock'); return {confirm:true} })
  await tap('继续下单')
  expect(stock()).toEqual(changed)
  expect(navigate).not.toHaveBeenCalled()
})

it('rolls back the append if navigation to the draft fails', async () => {
  const {tap,stock} = await mount(Detail,{id:'3'})
  modal.mockResolvedValueOnce({confirm:true})
  navigate.mockRejectedValueOnce(new Error('navigation failed'))
  await tap('继续下单')
  expect(stock()).toEqual(draft)
})

it.each([
  {...catalog,current_customer_id:8},
  {...catalog,fulfillment_mode:'on_demand'},
  {...catalog,product_families:[{name:'挂耳',specs:[{...spec,bom_variant_id:12}]}]},
  {...catalog,product_families:[{name:'挂耳',specs:[{...spec,bom_variant_id:0}]}]},
])('excludes other customers, fulfillment modes and BOM variants from continue-order', async invalid => {
  api.fetchDirectShipCatalog.mockResolvedValueOnce(invalid)
  const {root} = await mount(Detail,{id:'3'})
  expect(text(root)).not.toContain('继续下单')
})

it('restores a repeated exact variant as a single line and quotes the merged quantity with the original recipient and note', async () => {
  const {drafts,pinia,tap} = await mount(Detail,{id:'3'})
  const existing = {...createDirectShipDraftLine(),product_id:9,bom_spec_id:10,bom_variant_id:11,product_name:'挂耳',spec_label:'10g',inventory_unit:'袋',qty:6}
  drafts.saveDraft(7,'direct_ship',{...draft,lines:[existing]},'stock')
  modal.mockResolvedValueOnce({confirm:true})
  await tap('继续下单')
  expect(navigate).toHaveBeenCalledWith(expect.objectContaining({url:'/pages/service/service?key=directShip&fulfillment_mode=stock'}))
  const root:Node = {type:'root',children:[],props:{}}
  const app = renderer.createApp({render:()=>h(DirectShip,{token:'token',customerId:7,entryMode:'stock',recipientAccess:true})})
  app.use(pinia)
  app.provide(ssrContextKey,{modules:new Set()})
  app.mount(root)
  try {
    await settle()
    expect(text(root)).toContain('挂耳 10g × 7')
    expect(text(root)).toContain('样例收件人')
    expect(api.previewDirectShipRequest).toHaveBeenCalledWith('token',expect.objectContaining({
      recipient_name:'样例收件人',note:'保留备注',fulfillment_mode:'stock',
      items:[expect.objectContaining({product_id:9,bom_spec_id:10,bom_variant_id:11,qty:7})],
    }))
  } finally { app.unmount() }
})
