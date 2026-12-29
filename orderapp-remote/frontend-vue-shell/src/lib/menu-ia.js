import { customerWorkspacePages } from './customer-workspace.js'
export const menuGroups = [
  {
    id: 'customerManagement',
    name: '客户管理',
    items: [
      { key: 'customers', label: '客户档案', title: '客户档案' },
      { key: 'customerFulfillment', label: '履约运营台', title: '客户履约运营台' },
      // key: 'customerProcessingPortal', label: '客户履约工作台' 由门户配置页和外部客户固定视图打开，不放入内部主菜单。
      { key: 'customerPortalSettings', label: '客户门户配置', title: '客户门户配置' },
      { key: 'customerCapabilityTemplates', label: '客户门户能力模板', title: '客户门户能力模板设置' },
      { key: 'customerFulfillmentManual', label: '客户履约手册', title: '客户履约手册' },
    ],
  },
  {
    id: 'sales',
    name: '订单销售',
    items: [
      { key: 'order', label: '录单', title: '录单' },
      { key: 'orders', label: '订单列表', title: '订单列表' },
      { key: 'sampleRequests', label: '样品申请与回访', title: '样品申请与回访' },
      { key: 'sampleRequestsManual', label: '样品申请手册', title: '样品申请与回访手册' },
      { key: 'greenBatchManual', label: '鲜果加工批次手册', title: '生豆管理 · 鲜果加工批次' },
      { key: 'miniappEmployeeManual', label: '员工小程序手册', title: '员工小程序 ERP 手册' },
      { key: 'contracts', label: '合同盖章', title: '合同盖章' },
      { key: 'orderSalesManual', label: '订单销售手册', title: '订单销售手册' },
      { key: 'orderResolutionManual', label: '订单处理手册', title: '订单处理手册' },
    ],
  },
  {
    id: 'production',
    name: '生产管理',
    items: [
      { key: 'workstationView', label: '工位视图', title: '工位视图' },
      { key: 'processingManagement', label: '代加工费用模板', title: '代加工费用模板' },
      { key: 'productionConfig', label: '生产配置', title: '生产配置' },
      { key: 'productionFlow', label: '生产流程', title: '生产流程' },
      { key: 'productionSchedule', label: '生产排班', title: '生产排班' },
      { key: 'produceLogs', label: '生产日志', title: '生产日志' },
      { key: 'productionManual', label: '生产手册', title: '生产手册' },
    ],
  },
  {
    id: 'inventory',
    name: '库存管理',
    items: [
      { key: 'warehouseInventory', label: '仓库库存', title: '仓库库存' },
      { key: 'stockOperations', label: '库存作业', title: '库存作业' },
      { key: 'stockOutboundLogs', label: '出库日志', title: '出库日志' },
      { key: 'inventoryMaterialsManual', label: '库存物料手册', title: '库存物料手册' },
      { key: 'stockManual', label: '库存作业手册', title: '库存作业手册' },
      { key: 'purchase', label: '采购入库', title: '采购入库' },
      { key: 'materials', label: '物料档案', title: '物料档案' },
    ],
  },
  {
    id: 'product',
    name: '商品',
    items: [
      { key: 'productMaster', label: '商品档案', title: '商品档案' },
      { key: 'productCreator', label: '商品创建器', title: '商品创建器' },
      { key: 'productCreatorManual', label: '创建器手册', title: '商品创建器手册' },
      { key: 'productSpecTemplates', label: '规格与包材模板', title: '规格与包材模板' },
      { key: 'productPriceManagement', label: '商品价格管理', title: '商品价格管理' },
      { key: 'costing', label: '商品价格表', title: '商品价格表' },
      { key: 'costingManual', label: '成本核价手册', title: '成本核价手册' },
      { key: 'greenBeanSalesManual', label: '生豆销售手册', title: '生豆销售手册' },
    ],
  },
  {
    id: 'finance',
    name: '财务管理',
    items: [
      { key: 'financeDashboard', label: '财务首页', title: '财务首页' },
      { key: 'financeExpenses', label: '费用管理', title: '费用管理' },
      { key: 'processingBilling', label: '代加工账单', title: '代加工账单' },
      { key: 'financeClosing', label: '月度结账', title: '月度结账' },
      { key: 'financeReport', label: '经营报告', title: '月度经营报告' },
      { key: 'financeTaxLedger', label: '票税台账', title: '票税台账' },
      { key: 'financeSettings', label: '财务设置', title: '财务设置' },
      { key: 'financeManual', label: '财务手册', title: '财务月结手册' },
    ],
  },
  {
    id: 'settings',
    name: '设置',
    items: [
      { key: 'companyProfile', label: '公司设置', title: '公司设置' },
      { key: 'businessSettings', label: '业务设置', title: '业务设置' },
      { key: 'industryFieldTemplates', label: '行业设置', title: '行业字段模板' },
      { key: 'notificationManual', label: '通知手册', title: '通知配置手册' },
      { key: 'shippingReturnManual', label: '寄件列表回传手册', title: '寄件列表回传手册' },
      {key:'freightManual',label:'运费与实际出账手册',title:'运费与实际出账手册'},
      { key: 'settingsAuditManual', label: '设置审计手册', title: '设置审计手册' },
    ],
  },
  {
    id: 'system',
    name: '系统',
    items: [
      { key: 'uiSettings', label: '系统设置', title: '系统设置' },
      { key: 'departments', label: '部门维护', title: '部门维护' },
      { key: 'employees', label: '员工维护', title: '员工维护' },
      { key: 'productionSystemCheck', label: '生产系统检查', title: '生产系统检查' },
      { key: 'audit', label: '操作日志', title: '操作日志' },
    ],
  },
  {
    id: 'requirements',
    name: '需求管理',
    items: [
      { key: 'reqProduct', label: '产品需求表', title: '产品需求表' },
      { key: 'reqDev', label: '开发需求表', title: '开发需求表' },
      { key: 'reqUnit', label: '单元测试表', title: '单元测试表' },
      { key: 'reqApi', label: 'API 测试表', title: 'API 测试表' },
      { key: 'reqReview', label: '需求审核表', title: '需求审核表' },
      { key: 'requirementsManual', label: '需求管理手册', title: '需求管理手册' },
    ],
  },
]

export const hiddenViewTitles = {
  outsourceSettings: '代加工费用模板',
  producePlan: '生产计划',
  workOrders: '生产工单',
  jobCards: '工序记录',
  qualityInspections: '生产质检',
  productionAcceptance: '生产工单',
  processTemplates: '工艺路线',
  manufacturingOperations: '工序',
  manufacturingWorkstations: '工位/设备',
  bom: '生产 BOM',
  productionCosts: '生产成本',
  machines: '设备产能配置',
  salesOrderSettings: '销售单设置',
  logisticsSettings: '物流设置',
  senderSettings: '发货人设置',
  groupTemplates: '分组模板',
  notificationSettings: '通知配置',
  deliveryNote: '出库单',
  orderInvoice: '发票',
  materialReceipts: '原料入库',
  materialBatches: '原料批次',
  wipMaterials: 'WIP在制仓',
  stockLedger: '库存流水',
  stockBatches: '批次追溯',
  stockAdjustments: '库存调整单',
  stockOutboundLogs: '出库日志',
  inventory: '成品库存',
  allocationLogs: '分配批次查看',
  products: '商品档案',
  productSettings: '商品档案',
  groupManagement: '分组模板',
  productCategoryManagement: '分组模板',
  productConfigTemplates: '商品配置模板',
  pricingGradientTemplates: '阶梯价模板',
  productUnitTemplates: '单位模板',
  mallSettings: '商城设置',
  salesOrder: '销售单',
  produceRunning: '生产中',
  contractPDF: '合同PDF',
  customerProcessingPortal: '客户履约工作台',
  workspaceModeManual: '客户履约手册',
  customerPortalManual: '客户履约手册',
  wechatOfficialManual: '公众号操作手册',
  beanListCenterManual: '价格表中心与登记用户手册',
  pageEntryManual: '页面入口管理手册',
}

export const menuMap = Object.fromEntries([
  ...menuGroups.flatMap((group) => group.items.map((item) => [item.key, { title: item.title }])),
  ...Object.entries(hiddenViewTitles).map(([key, title]) => [key, { title }]),
])

export function primaryMenuKeys(groups = menuGroups) {
  return groups.flatMap((group) => group.items.map((item) => item.key))
}

export function groupForView(groups, key) {
  return groups.find((group) => group.items.some((item) => item.key === key)) || null
}

export function defaultExpandedGroups(groups = menuGroups, currentKey = '') {
  const ids = groups.slice(0, 3).map((group) => group.id)
  const current = groupForView(groups, currentKey)
  if (current && !ids.includes(current.id)) ids.push(current.id)
  return ids
}

export function normalizeExpandedGroups(groups, values, currentKey = '') {
  const valid = new Set(groups.map((group) => group.id))
  const out = []
  for (const value of values || []) {
    if (valid.has(value) && !out.includes(value)) out.push(value)
  }
  const current = groupForView(groups, currentKey)
  if (current && !out.includes(current.id)) out.push(current.id)
  return out.length ? out : defaultExpandedGroups(groups, currentKey)
}

export function restoreExpandedGroups(groups, raw, currentKey = '') {
  try {
    const parsed = JSON.parse(raw || '[]')
    return normalizeExpandedGroups(groups, Array.isArray(parsed) ? parsed : [], currentKey)
  } catch {
    return defaultExpandedGroups(groups, currentKey)
  }
}

export function toggleExpandedGroup(values, id) {
  if ((values || []).includes(id)) {
    return values.filter((value) => value !== id)
  }
  return [...(values || []), id]
}

for (const [key,label] of [...customerWorkspacePages,['customerOrders','我的订单']]) menuMap[key]={key,label,title:label}
menuMap.customerProcessingPortal={...menuMap.customerProcessingPortal,title:'首页',label:'首页'}
