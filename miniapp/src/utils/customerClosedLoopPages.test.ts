import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { customerInventoryTypeOptions } from './customerInventory'

function source(path: string): string {
  return readFileSync(resolve(path), 'utf8')
}

describe('customer closed-loop miniapp pages', () => {
  it('keeps direct ship in one employee-style order flow with independent recipient maintenance', () => {
    const page = source('src/components/CustomerDirectShipPanel.vue')

    expect(page).not.toContain('累计已购买')
    expect(page).not.toContain('累计已入库')
    expect(page).toContain('还需购货')
    expect(page).toContain('@tap="startTopup">商品下单</button>')
    expect(page).toContain('useCustomerOrderDraftStore')
    expect(page).toContain('选择收件客户')
    expect(page).toContain('createDirectShipRequest')
    expect(page).toContain('idempotency_key')
    expect(page).toContain('ProductFamilyPickerSheet')
    expect(page).not.toContain('ProductSpecPickerSheet')
    expect(page).toContain('class="spec-choice-list"')
    expect(page).toContain('@tap="chooseInlineSpec(line, spec)"')
    expect(page).toContain('createDirectShipDraftLine')
    expect(page).toContain('buildDirectShipDraftItems')
    expect(page).toContain('v-if="!showCreate"')
    expect(page).toContain('product_name ||')
    expect(page).toContain('pkg.events')
    expect(page).toContain('发货时间')
    expect(page).toContain('directShipStatusLabel')
    expect(page).toContain('line.bom_spec_id')
    expect(page).toContain('item.bom_spec_id')
    expect(page).toContain('inventory_unit')
    expect(page).toContain('price_tables')
    expect(page).toContain('商品估算合计')
    expect(page).toContain('成品库存优先')
    expect(page).toContain('在制产出')
    expect(page).toContain('代加工商品可履约数量不足，整单不能提交')
    expect(page).toContain('暂未获取物流轨迹')
    expect(page).not.toContain('新建代发批次')
    expect(page).not.toContain('导入代发地址')
    expect(page).not.toContain('现货商品')
    expect(page).not.toContain('v-model="pastedRecipient"')
  })

  it('keeps the work order list for history and starts production from the customer catalogue only', () => {
    const list = source('src/components/CustomerProcessingPanel.vue')
    const create = source('src/pages/processing-request-create/processing-request-create.vue')
    const form = source('src/components/CustomerWorkOrderForm.vue')

    expect(list).toContain('工单记录')
    expect(list).toContain('processing-request-detail')
    expect(list).not.toContain('新建工单')
    expect(list).not.toContain('previewProcessingRequest')
    expect(list).not.toContain('按原规格再做一批')
    expect(create).toContain('start.consume')
    expect(create).toContain('sameWorkOrderProduct')
    expect(form).toContain('makeCatalogWorkOrderPayload')
    expect(form).toContain('CustomerWorkOrderReceipt')
    expect(form).not.toContain('<picker')
  })

  it('shows the pre-order supply split and a real processing timeline on standalone pages', () => {
    const directShip = source('src/components/CustomerDirectShipPanel.vue')
    const create = source('src/pages/processing-request-create/processing-request-create.vue')
    const detail = source('src/pages/processing-request-detail/processing-request-detail.vue')
    const fulfillment = source('src/utils/customerFulfillment.ts')
    const pages = source('src/pages.json')

    for (const label of ['现货可用', '工单可预订', '本次可下单', '本单拟占用现货', '本单拟占用在制', '提交后剩余', '价格来源']) {
      expect(directShip).toContain(label)
    }
    expect(create).toContain('CustomerWorkOrderForm')
    for (const label of ['待接单', '已接单', '开始生产', '生产完成']) {
      expect(fulfillment).toContain(label)
    }
    for (const label of ['申请数量', '累计入库', '有效预订', '剩余可预订', '当前工序', '使用现货或在制产出继续下单']) {
      expect(detail).toContain(label)
    }
    expect(detail).toContain('processingRequestTimeline')
    expect(pages).toContain('pages/processing-request-create/processing-request-create')
    expect(pages).toContain('pages/processing-request-detail/processing-request-detail')
  })

  it('shows owned finished, green, packaging and semi-finished assets with batches and ledger', () => {
    const list = source('src/components/CustomerInventoryPanel.vue')
    const detail = source('src/pages/customer-inventory-detail/customer-inventory-detail.vue')

    expect(list).toContain('fetchCustomerAssetInventory')
    expect(list).toContain('customerInventoryDetailPath')
    expect(detail).toContain('fetchCustomerInventoryBatches')
    expect(list).toContain('customerInventoryTypeOptions')
    expect(customerInventoryTypeOptions(['finished_product', 'green_bean', 'packaging', 'semi_finished']).map(row => row.key)).toEqual(['', 'finished_product', 'green_bean', 'packaging', 'semi_finished'])
    expect(list).toContain('可用')
    expect(list).toContain('占用')
    expect(list).toContain('生产中')
    expect(detail).toContain('库存批次')
    expect(detail).toContain('入库时间')
    expect(list).not.toContain('processingPrefill.stage')
  })

  it('shows issued bills and exports the selected bill', () => {
    const page = source('src/components/CustomerBillsPanel.vue')
    for (const text of ['fetchCustomerIssuedBills', 'fetchCustomerIssuedBill', 'customerIssuedBillDocumentPath', '所有', '按月', '按周', '起止日期', '已出账账单', '下载 PDF', '下载 Excel']) expect(page).toContain(text)
    expect(page).not.toContain('confirmCustomerStatement')
    expect(page).not.toContain('createCustomerStatementDispute')
  })

  it('keeps fulfillment services available while routing customers to one order list', () => {
    const service = source('src/pages/service/service.vue')

    expect(service).toContain('CustomerDirectShipPanel')
    expect(service).toContain('CustomerProcessingPanel')
    expect(service).toContain('CustomerInventoryPanel')
    expect(service).toContain('CustomerBillsPanel')
    expect(service).toContain('inventory:${session.currentCustomerID}')
    expect(service).toContain('orderKind')
    expect(service).toContain('orderProgress')
    expect(service).not.toContain('customerDestinations.processingShipments.label')
    expect(service).not.toContain('fulfillment-center:${session.currentCustomerID}')
  })

  it('shows the current customer, ERP business contact, shared recipient address book and service explanation', () => {
    const page = source('src/pages/profile/profile.vue')
    const addresses = source('src/pages/customer-addresses/customer-addresses.vue')

    expect(page).toContain('客户资料')
    expect(page).toContain('business_contact_name')
    expect(page).toContain('openRecipientAddresses')
    expect(page).toContain('收件地址')
    expect(addresses).toContain('fetchRecipientAddresses')
    expect(addresses).toContain('createRecipientAddress')
    expect(addresses).toContain('updateRecipientAddress')
    expect(addresses).toContain('deleteRecipientAddress')
    expect(addresses).toContain('当前客户的所有账号共用')
    expect(page).toContain('服务说明')
    expect(page).toContain('库存代发可直接寄出现货，也可预订待入库商品')
    expect(page).toContain('无库存代发按指定价格表下单')
    expect(page).not.toContain('缺货订单自动进入现有生产流程')
  })
})
