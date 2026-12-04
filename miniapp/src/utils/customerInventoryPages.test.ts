import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

function source(path: string): string {
  return readFileSync(resolve(path), 'utf8')
}

describe('customer inventory miniapp pages', () => {
  it('renders authorized per-stock actions and keeps warehouse, batch and movement detail accessible', () => {
    const panel = source('src/components/CustomerInventoryPanel.vue')

    expect(panel).toContain('fetchCustomerAssetInventory(props.token, activeType.value, query.value)')
    expect(panel).toContain('搜索名称、编码或规格')
    expect(panel).toContain('item.stock_actions')
    expect(panel).toContain('inventoryShipPrefill.stage')
    expect(panel).toContain('processingPrefill.stageSource')
    expect(panel).toContain('processingPrefill.stage')
    expect(panel).toContain("inventory_dispatch=1")
    expect(panel).toContain('fetchCustomerAssetInventoryLedger')
    expect(panel).toContain('@tap="openInventoryDetail(item)"')
    expect(panel).not.toContain('selectedByKey')
    expect(panel).not.toContain('带入生产工单')
    expect(panel).not.toContain('<checkbox')
  })

  it('sets both foreground and background on the compact dispatch submit button', () => {
    const panel = source('src/components/CustomerDirectShipPanel.vue')
    const enabled = panel.match(/\.inventory-ship-submit \.primary\s*\{([^}]+)\}/)?.[1]
    const disabled = panel.match(/\.inventory-ship-submit \.primary\[disabled\]\s*\{([^}]+)\}/)?.[1]

    expect(enabled).toMatch(/background:\s*#4a2819/)
    expect(enabled).toMatch(/color:\s*#fff(?:;|\s|$)/)
    expect(disabled).toMatch(/background:\s*#decfc5/)
    expect(disabled).toMatch(/color:\s*#56473e/)
  })

  it('registers a separate inventory detail page with native stack navigation', () => {
    const pages = source('src/pages.json')
    const detail = source('src/pages/customer-inventory-detail/customer-inventory-detail.vue')

    expect(pages).toContain('pages/customer-inventory-detail/customer-inventory-detail')
    expect(detail).toContain('EnvironmentBadge')
    expect(detail).toContain('fetchCustomerInventory')
    expect(detail).toContain('fetchCustomerInventoryBatches')
    expect(detail).toContain('历史库存，暂无生产日期')
    expect(detail).toContain('分装成袋')
    expect(detail).toContain('寄给收件人')
    expect(detail).toContain('fulfillment_mode=stock&inventory_dispatch=1')
    expect(detail).toContain('订单占用')
    expect(detail).toContain('实物可用')
    expect(detail).toContain('购货待入库')
    expect(detail).toContain('待入库已预订')
    expect(detail).toContain('未入库可预订')
    expect(detail).toContain('sourceRequestLines')
    expect(detail).toContain('本规格申请')
    expect(detail).toContain('source_stock_entry_no')
    expect(detail).toContain('source_work_order_no')
    expect(detail).toContain('related_orders')
    expect(detail).toContain('processingPrefill.stage')
    expect(detail).toContain('if (navigating.value) return')
    expect(detail).toContain('let loadVersion = 0')
    expect(detail).toContain('version !== loadVersion')
    expect(detail).toContain('customerID !== session.currentCustomerID')
    expect(detail).toContain('当前库存已变化，请返回库存列表刷新')
    expect(detail).toContain('batches.value = []')
    expect(detail).toContain('v-if="asset?.stock_actions?.length"')
    expect(detail).toContain("query?.bom_spec_id")
    expect(detail).toContain("query?.bom_variant_id")
    expect(detail).toContain('bom_spec_id: bomSpecID.value')
    expect(detail).toContain('bom_variant_id: bomVariantID.value')
    expect(detail).toContain('inventory_unit: item.unit')
    expect(detail).toContain("uni.navigateTo({")
    expect(detail).not.toContain('uni.redirectTo')
    expect(detail).not.toContain('uni.reLaunch')
  })

  it('consumes multi-spec prefills once and preserves both canonical and legacy single-item queries', () => {
    const service = source('src/pages/service/service.vue')
    const processing = source('src/components/CustomerProcessingPanel.vue')

    expect(service).toContain('processingPrefill.consume')
    expect(service).toContain("query?.product_id")
    expect(service).toContain("query?.spec_g")
    expect(service).toContain("query?.bom_spec_id")
    expect(service).toContain("query?.bom_variant_id")
    expect(service).toContain(':prefill-bom-spec-id="prefillBomSpecID"')
    expect(service).toContain(':prefill-bom-variant-id="prefillBomVariantID"')
    expect(service).toContain(':prefill-items="processingPrefillItems"')
    expect(service).toContain('@prefill-consumed="clearProcessingPrefill"')
    expect(processing).toContain('resolveProcessingPrefillLines')
    expect(processing).toContain('prefillApplied')
    expect(processing).toContain("emit('prefillConsumed')")
    expect(processing).toContain('未配置有效 BOM')
  })
})
