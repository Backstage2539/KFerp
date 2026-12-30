import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  manualDocNameForView,
  operationManualsByView,
  parseManualMarkdown,
} from './operation-manuals.js'

test('operation manual view keys map to deployed OP_MANUAL docs', () => {
  assert.deepEqual(
    Object.fromEntries(Object.entries(operationManualsByView).map(([key, item]) => [key, item.doc])),
    {
      specConversionManual: 'OP_MANUAL_SPEC_CONVERSION.md',
      bomOrderPricingManual: 'OP_MANUAL_BOM_ORDER_PRICING.md',
      sampleRequestsManual: 'OP_MANUAL_SAMPLES.md',
      greenBatchManual: 'OP_MANUAL_GREEN_BATCHES.md',
      miniappEmployeeManual: 'OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md',
      orderSalesManual: 'OP_MANUAL_ORDER_SALES.md',
      orderResolutionManual: 'OP_MANUAL_ORDER_RESOLUTION.md',
      productionManual: 'OP_MANUAL_PRODUCTION.md',
      inventoryMaterialsManual: 'OP_MANUAL_INVENTORY_MATERIALS.md',
      productCreatorManual: 'OP_MANUAL_PRODUCT_CREATOR.md',
      stockManual: 'OP_MANUAL_STOCK.md',
      costingManual: 'OP_MANUAL_COSTING.md',
      greenBeanSalesManual: 'OP_MANUAL_GREEN_BEAN_SALES.md',
      financeManual: 'OP_MANUAL_FINANCE.md',
      settingsAuditManual: 'OP_MANUAL_SETTINGS_AUDIT.md',
      freightManual:'OP_MANUAL_FREIGHT.md',
      shippingReturnManual:'OP_MANUAL_SHIPPING_RETURN.md',
      notificationManual: 'OP_MANUAL_NOTIFICATIONS.md',
      workspaceModeManual: 'OP_MANUAL_CUSTOMER_FULFILLMENT.md',
      customerPortalManual: 'OP_MANUAL_CUSTOMER_FULFILLMENT.md',
      customerFulfillmentManual: 'OP_MANUAL_CUSTOMER_FULFILLMENT.md',
      wechatOfficialManual: 'OP_MANUAL_WECHAT_OFFICIAL.md',
      beanListCenterManual: 'OP_MANUAL_BEAN_LIST_CENTER.md',
      pageEntryManual: 'OP_MANUAL_PAGE_ENTRIES.md',
      requirementsManual: 'OP_MANUAL_REQUIREMENTS.md',
    },
  )
  assert.equal(operationManualsByView.workspaceModeManual.title, '客户履约手册')
  assert.equal(operationManualsByView.customerPortalManual.title, '客户履约手册')
  assert.equal(operationManualsByView.productCreatorManual.title, '商品创建器手册')
  assert.equal(manualDocNameForView('orderSalesManual'), 'OP_MANUAL_ORDER_SALES.md')
  assert.equal(manualDocNameForView('orders'), '')
})

test('manual markdown parser keeps headings, lists and quoted notes readable', () => {
  const blocks = parseManualMarkdown(`# 标题

> 重要说明

## 入口
- 录单
- 订单列表

## 标准操作
1. 选择客户
2. 保存订单

普通说明。`)

  assert.deepEqual(blocks, [
    { type: 'h1', text: '标题' },
    { type: 'quote', text: '重要说明' },
    { type: 'h2', text: '入口' },
    { type: 'ul', items: ['录单', '订单列表'] },
    { type: 'h2', text: '标准操作' },
    { type: 'ol', items: ['选择客户', '保存订单'] },
    { type: 'p', text: '普通说明。' },
  ])
})

test('manual markdown parser converts mermaid flowcharts into flowchart blocks', () => {
  const blocks = parseManualMarkdown(`## 流程图

\`\`\`mermaid
flowchart TD
  A["接收订单"] --> B["检查库存"]
  B{"库存是否足够"} -->|是| C["直接发货"]
  B -->|否| D["进入生产计划"]
\`\`\`

后续说明。`)

  assert.deepEqual(blocks, [
    { type: 'h2', text: '流程图' },
    {
      type: 'flowchart',
      direction: 'TD',
      source: 'flowchart TD\n  A["接收订单"] --> B["检查库存"]\n  B{"库存是否足够"} -->|是| C["直接发货"]\n  B -->|否| D["进入生产计划"]',
      nodes: {
        A: { id: 'A', label: '接收订单', shape: 'step' },
        B: { id: 'B', label: '库存是否足够', shape: 'decision' },
        C: { id: 'C', label: '直接发货', shape: 'step' },
        D: { id: 'D', label: '进入生产计划', shape: 'step' },
      },
      edges: [
        { from: 'A', to: 'B', label: '' },
        { from: 'B', to: 'C', label: '是' },
        { from: 'B', to: 'D', label: '否' },
      ],
    },
    { type: 'p', text: '后续说明。' },
  ])
})

test('employee and fulfillment manuals explain customer delegation and price recovery', async () => {
  const { readFile } = await import('node:fs/promises')
  for (const view of ['miniappEmployeeManual', 'customerFulfillmentManual']) {
    const markdown = await readFile(new URL(`../../../docs/${manualDocNameForView(view)}`, import.meta.url), 'utf8')
    const blocks = parseManualMarkdown(markdown)
    assert.ok(blocks.some(block => block.type === 'h2' && block.text.includes('代客操作')), view)
    for (const term of ['管理员可为所有', '未分配负责人', '普通员工只能', '返回员工工作台', '操作日志', '可用商品及规格']) {
      assert.ok(markdown.includes(term), `${view} missing ${term}`)
    }
  }
})

test('履约运营台手册区分代发服务费的现行规则和正式账单', async () => {
  const { readFile } = await import('node:fs/promises')
  const file = manualDocNameForView('customerFulfillmentManual')
  const markdown = await readFile(new URL(`../../../docs/${file}`, import.meta.url), 'utf8')
  const text = JSON.stringify(parseManualMarkdown(markdown))
  assert.match(text, /未出账.*现行履约设置.*确认出账/)
  assert.match(text, /人工调整.*已出账/)
  assert.match(text, /0 元.*不计入应收/)
  assert.doesNotMatch(text, /默认变更仅用于后续新订单|历史订单沿用原费用快照/)
})

test('履约手册覆盖补单后的合并、原账单、新账单与收款', async () => {
  const { readFile } = await import('node:fs/promises')
  const file = manualDocNameForView('customerFulfillmentManual')
  const markdown = await readFile(new URL(`../../../docs/${file}`, import.meta.url), 'utf8')
  const section = markdown.split('### 补单后合并账单')[1]?.split('###')[0] || ''
  assert.match(section, /已出账.*合并账单/)
  assert.match(section, /确认合并.*新账单/)
  assert.match(section, /已合并原单.*收款/)
})
