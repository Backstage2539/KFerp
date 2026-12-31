import { afterEach, expect, it, vi } from 'vitest'
import * as Vue from 'vue'
import { createRenderer, h, nextTick, ssrContextKey } from 'vue'
import { readFileSync } from 'node:fs'
import { parse, compileScript, compileTemplate } from '@vue/compiler-sfc'
import Bills from '../components/CustomerBillsPanel.vue'

const api = vi.hoisted(() => ({ fetch: vi.fn(), detail: vi.fn(), output: vi.fn() }))
vi.mock('../api/customerPortal', async (original) => ({ ...await original<typeof import('../api/customerPortal')>(), fetchCustomerIssuedBills: api.fetch, fetchCustomerIssuedBill: api.detail }))
vi.mock('./fileOutput', () => ({ openMiniappFileOutput: api.output }))
type Node = { type: string; children: Node[]; parent?: Node; props: Record<string, any>; text?: string }
const textOf = (node: Node): string => [node.text || '', ...node.children.map(textOf)].join(' ')
const findButton = (node: Node, label: string): Node | undefined => (node.type === 'button' && textOf(node).includes(label)) ? node : node.children.map(child => findButton(child, label)).find(Boolean)
const findTapped = (node: Node, label: string): Node | undefined => node.children.map(child => findTapped(child, label)).find(Boolean) || (node.props.onTap && textOf(node).includes(label) ? node : undefined)
const renderer = createRenderer<Node, Node>({ createElement: type => ({ type, children: [], props: {} }), createText: text => ({ type: '#text', text, children: [], props: {} }), createComment: text => ({ type: '#comment', text, children: [], props: {} }), setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text; node.children = [] }, patchProp: (node, key, _old, value) => { node.props[key] = value }, insert: (node, parent, anchor) => { if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node); node.parent = parent; const index = anchor ? parent.children.indexOf(anchor) : -1; if (index < 0) parent.children.push(node); else parent.children.splice(index, 0, node) }, remove: node => { if (node?.parent) node.parent.children = node.parent.children.filter(child => child !== node) }, parentNode: node => node?.parent || null, nextSibling: node => { const siblings = node?.parent?.children; return siblings ? siblings[siblings.indexOf(node) + 1] || null : null } })
const source = readFileSync(new URL('../components/CustomerBillsPanel.vue', import.meta.url), 'utf8')
const { descriptor } = parse(source), script = compileScript(descriptor, { id: 'customer-bills-runtime' })
const template = compileTemplate({ id: 'customer-bills-runtime', filename: 'CustomerBillsPanel.vue', source: descriptor.template!.content, compilerOptions: { bindingMetadata: script.bindings, isCustomElement: tag => ['view', 'text', 'picker'].includes(tag) } })
const renderCode = template.code.replace(/import \{([^}]+)\} from "vue"/g, (_all, bindings: string) => `const {${bindings.replace(/ as /g, ':')}}=Vue`).replace('export function render', 'function render')
;(Bills as any).render = new Function('Vue', renderCode + ';return render')(Vue)
const settle = async () => { await Promise.resolve(); await Promise.resolve(); await nextTick() }
afterEach(() => { vi.useRealTimers(); vi.clearAllMocks() })

it('defaults to all issued bills, filters unpaid and exports a selected bill', async () => {
  api.fetch.mockResolvedValue({rows:[{batch_id:4,settlement_no:'CB-74-4',issued_at:'2026-11-08',period_from:'2026-09-01',period_to:'2026-10-30',total_amount_cents:225600,current_received_cents:0,current_due_amount_cents:225600,adjustment_cents:0}],total:1,page:1,limit:20,summary:{count:1,unpaid_count:1,total_amount_cents:225600,received_cents:0,due_amount_cents:225600,adjustment_cents:0}})
  api.detail.mockResolvedValue({batch_id:4,lines:[{id:1,description:'商品货款',amount_cents:9400,detail:{order_no:'SO-001',receiver_address:'咖啡路 8 号',items:[{item_name:'曜石2.0',spec:'454g',qty:'2',unit:'袋',unit_price:'47.00',line_total:'94.00'}],shipments:[{tracking_no:'SF123',shipped_at:'2026-11-09 10:00'}]}}]})
  api.output.mockResolvedValue(undefined)
  const root: Node = { type:'root',children:[],props:{} }, app = renderer.createApp({ render: () => h(Bills, { token:'test' }) }); app.provide(ssrContextKey, { modules:new Set() }); app.mount(root)
  try {
    await settle(); expect(api.fetch.mock.calls[0][1]).toMatchObject({date_from:'',date_to:'',status:'',page:1})
    findButton(root,'未付')!.props.onTap(); await settle(); expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({status:'unpaid',page:1})
    expect(textOf(root)).toContain('CB-74-4')
    findTapped(root,'CB-74-4')!.props.onTap(); await settle()
    expect(api.detail).toHaveBeenCalledWith('test',4)
    for (const value of ['SO-001','咖啡路 8 号','曜石2.0','454g','2袋','单价 ¥47.00','金额 ¥94.00','SF123','2026-11-09 10:00']) expect(textOf(root)).toContain(value)
    findButton(root,'下载 Excel')!.props.onTap(); await settle(); expect(api.output).toHaveBeenCalledWith(expect.objectContaining({path:'/api/mini/customer-issued-bills/4.xlsx',token:'test',kind:'xlsx'}))
  } finally { app.unmount() }
})


it('keeps each charge in two readable rows with order, address and paired delivery details', async () => {
  api.fetch.mockResolvedValue({ rows: [{ batch_id: 11, settlement_no: 'CB-11' }], total: 1, limit: 20, summary: {} })
  api.detail.mockResolvedValue({ batch_id: 11, lines: [
    { id: 1, description: '运费', amount_cents: 800, occurred_at: '2026-12-08', detail: {
      order_no: 'SO-012', receiver_address: '云南省昆明市咖啡路 8 号', receiver_address_source: '出账时订单收货地址',
      shipments: [
        { tracking_no: 'SF001', shipped_at: '2026-12-09 10:00', settlement_weight_kg: '1.2' },
        { tracking_no: 'SF002', shipped_at: '2026-12-10 12:00', settlement_weight_kg: '2.3' },
      ],
    } },
    { id: 2, description: '商品货款', amount_cents: 5000, detail: { order_no: 'SO-013', delivery_mode: 'customer_stock', receiver_address: '留厂库存', other_fee_cents: 200, other_fee_note: '包装' } },
    { id: 3, description: '商品货款', amount_cents: 1000, detail: { order_no: 'SO-014' } },
  ] })
  const root: Node = { type: 'root', children: [], props: {} }, app = renderer.createApp({ render: () => h(Bills, { token: 'test' }) })
  app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  const lines = (node: Node): Node[] => node.props.class === 'line' ? [node] : node.children.flatMap(lines)
  try {
    await settle()
    findTapped(root, 'CB-11')!.props.onTap(); await settle()
    const charges = lines(root)
    expect(charges).toHaveLength(3)
    for (const charge of charges) expect(charge.children.filter(child => child.type === 'view')).toHaveLength(2)
    const [heading, details] = charges[0].children.filter(child => child.type === 'view')
    for (const value of ['运费', '2026-12-08', '¥8.00']) expect(textOf(heading)).toContain(value)
    expect(textOf(details)).toMatch(/订单\s*SO-012.*收货地址\s*云南省昆明市咖啡路 8 号/)
    expect(textOf(details)).toMatch(/发货时间\s*2026-12-09 10:00.*SF001.*1.2 kg.*发货时间\s*2026-12-10 12:00.*SF002.*2.3 kg/)
    expect(textOf(details)).not.toContain('出账时订单收货地址')
    expect(textOf(charges[1])).toMatch(/收货地址\s*留厂库存.*发货时间\s*—.*其他费用.*¥2.00.*包装/)
    expect(textOf(charges[2])).toMatch(/收货地址\s*未记录.*发货时间\s*未记录/)
  } finally { app.unmount() }
})

it('keeps valid date ranges while switching all, month, week and custom', async () => {
  vi.useFakeTimers(); vi.setSystemTime(new Date(2026,10,9,12))
  api.fetch.mockResolvedValue({rows:[],total:0,page:1,limit:20,summary:{count:0,unpaid_count:0,total_amount_cents:0,received_cents:0,due_amount_cents:0,adjustment_cents:0}})
  const root: Node = { type:'root',children:[],props:{} }, app = renderer.createApp({ render: () => h(Bills, { token:'test' }) }); app.provide(ssrContextKey, { modules:new Set() }); app.mount(root)
  const pickers = (node: Node): Node[] => [...(node.type === 'picker' ? [node] : []), ...node.children.flatMap(pickers)]
  try {
    await settle(); expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'',date_to:''})
    findButton(root,'按月')!.props.onTap(); await settle()
    expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'2026-11-01',date_to:'2026-11-30'})
    pickers(root)[0].props.onChange({detail:{value:'2026-10'}}); await settle()
    expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'2026-10-01',date_to:'2026-10-31'})
    findButton(root,'按周')!.props.onTap(); await settle()
    expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'2026-09-28',date_to:'2026-10-04'})
    findButton(root,'起止日期')!.props.onTap(); await settle()
    expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'2026-11-09',date_to:'2026-11-09'})
    pickers(root)[0].props.onChange({detail:{value:'2026-10-25'}}); await settle()
    pickers(root)[1].props.onChange({detail:{value:'2026-11-10'}}); await settle()
    expect(api.fetch.mock.calls.at(-1)![1]).toMatchObject({date_from:'2026-10-25',date_to:'2026-11-10'})
  } finally { app.unmount() }
})

it('passes the scoped administrator preview token to the actual bills panel', async () => {
  api.fetch.mockResolvedValue({rows:[{batch_id:9,settlement_no:'CUSTOMER-74-BILL',issued_at:'2026-11-08',total_amount_cents:225600,current_received_cents:0,current_due_amount_cents:225600,adjustment_cents:0}],total:1,page:1,limit:20,summary:{count:1,unpaid_count:1,total_amount_cents:225600,received_cents:0,due_amount_cents:225600,adjustment_cents:0}})
  const root: Node = { type:'root',children:[],props:{} }, app = renderer.createApp({ render: () => h(Bills, { token:'preview-token' }) }); app.provide(ssrContextKey, { modules:new Set() }); app.mount(root)
  try { await settle(); expect(api.fetch).toHaveBeenCalledWith('preview-token', expect.anything()); expect(textOf(root)).toContain('CUSTOMER-74-BILL') } finally { app.unmount() }
})

it('shows the payable amount for a merged bill and only the original freight for a converted dispatch', async () => {
  const stock = { order_id: 17, order_no: 'SO-DISPATCH', fulfillment_mode: 'stock', receiver_address: '咖啡路 8 号' }
  const items = [{ item_name: '红岩', spec: '454g袋装', qty: '24', unit: '袋', unit_price: '43', line_total: '1032' }]
  const bill = { batch_id: 17, settlement_no: 'CBM-MERGED', total_amount_cents: 347130, adjustment_cents: 103200,
    current_received_cents: 0, current_due_amount_cents: 243930 }
  const goods = { id: 1, source_type: 'order', source_id: 17, charge_type: 'order_goods', description: '订单款项',
    amount_cents: 103200, adjustment_cents: 103200, receivable_cents: 0, received_cents: 0, due_cents: 0, detail: { ...stock, items } }
  api.fetch.mockResolvedValue({ rows: [bill], total: 1, limit: 20, summary: { total_amount_cents: 347130, received_cents: 0, due_amount_cents: 243930, adjustment_cents: 103200 } })
  api.detail.mockResolvedValue({ ...bill, lines: [
    goods,
    { id: 2, charge_type: 'shipping', description: '运费', amount_cents: 2710, received_cents: 0, due_cents: 2710,
      detail: { ...stock, cargo: [{ name: '红岩', spec: '454g袋装', quantity: '24', unit: '袋' }], shipments: [{ tracking_no: 'OLD-WAYBILL' }] } },
    { id: 3, charge_type: 'order_goods', description: '订单款项', amount_cents: 103200, received_cents: 0, due_cents: 103200,
      detail: { order_no: 'SO-PURCHASE', delivery_mode: 'customer_stock', receiver_address: '留厂库存', items } },
    { id: 4, charge_type: 'order_goods', description: '订单款项', amount_cents: 138020, received_cents: 0, due_cents: 138020, detail: { order_no: 'SO-OTHER' } },
  ] })
  const root: Node = { type: 'root', children: [], props: {} }, app = renderer.createApp({ render: () => h(Bills, { token: 'test' }) })
  app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    const header = textOf(root)
    expect(header).not.toMatch(/调整|冲减|3471\.30|1032\.00/)
    expect(header).toMatch(/应付总额\s*¥2439\.30/)
    expect(header).toMatch(/CBM-MERGED\s*¥2439\.30/)
    findTapped(root, 'CBM-MERGED')!.props.onTap(); await settle()
    const lines = (node: Node): Node[] => node.props.class === 'line' ? [node] : node.children.flatMap(lines)
    const charges = lines(root).map(textOf)
    expect(charges).toHaveLength(3)
    const delivery = charges.filter(s => s.includes('SO-DISPATCH'))
    expect(delivery).toHaveLength(1)
    expect(delivery[0]).toMatch(/运费\s*¥27\.10.*收货地址\s*咖啡路 8 号.*订单货物\s*红岩 454g袋装/)
    expect(delivery[0]).not.toMatch(/24袋|单价|金额|发货时间|OLD-WAYBILL|1032/)
    expect(charges[1]).toMatch(/订单款项\s*¥1032\.00.*SO-PURCHASE.*留厂库存.*单价 ¥43/)
    expect(textOf(root)).not.toMatch(/调整|冲减|3471\.30/)
  } finally { app.unmount() }
})

it('preserves payments and uses the filtered summary across pages for the net customer total', async () => {
  api.fetch.mockResolvedValue({ rows: [
    { batch_id: 1, settlement_no: 'CB-PART', total_amount_cents: 10500, adjustment_cents: 500, current_received_cents: 2500, current_due_amount_cents: 7500 },
    { batch_id: 2, settlement_no: 'CB-PAID', total_amount_cents: 6000, adjustment_cents: 0, current_received_cents: 6000, current_due_amount_cents: 0 },
  ], total: 3, limit: 2, summary: { total_amount_cents: 18500, adjustment_cents: 500, received_cents: 8500, due_amount_cents: 9500 } })
  const root: Node = { type: 'root', children: [], props: {} }, app = renderer.createApp({ render: () => h(Bills, { token: 'test' }) })
  app.provide(ssrContextKey, { modules: new Set() }); app.mount(root)
  try {
    await settle()
    expect(textOf(root)).toMatch(/应付总额\s*¥180\.00.*账后已付\s*¥85\.00.*当前未付\s*¥95\.00/)
    expect(textOf(root)).toMatch(/CB-PART\s*¥100\.00.*未付 ¥75\.00.*CB-PAID\s*¥60\.00.*已付/)
    expect(textOf(root)).not.toContain('调整')
  } finally { app.unmount() }
})
