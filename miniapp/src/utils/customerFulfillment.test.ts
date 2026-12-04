import { describe, expect, it } from 'vitest'
import type { EmployeeOrderProductFamily } from '../api/customerPortal'
import {
  canShowFactoryProductLinks,
  directShipAvailabilityBreakdown,
  directShipAllocationSourceLabel,
  directShipPreviewSupplyRows,
  directShipStatusLabel,
  mergeProcessingTargetLines,
  processingPreviewErrorMessage,
  processingPreviewValidationError,
  processingRequestProgress,
  processingRequestTimeline,
  productionStatusLabel,
  productionSubmissionBlockReason,
  scopedFulfillmentProductFamilies,
} from './customerFulfillment'

it('labels prepaid sale output without a nonexistent processing request number', () => {
  expect(directShipAllocationSourceLabel({ processing_request_id: 0 })).toBe('购货留厂待入库')
  expect(directShipAllocationSourceLabel({ processing_request_id: 27 })).toBe('生产申请 #27')
})

const families: EmployeeOrderProductFamily[] = [
  {
    parent_product_id: 10,
    name: '萨其姆生豆',
    code: 'P-001',
    py: 'saqimu',
    product_type_name: '生豆',
    product_kind: 'green_bean',
    customer_id: 31,
    specs: [{ product_id: 911, sku_id: 911, sku_code: 'SKU-000911', sku_name: '萨其姆-生豆', spec_label: '60kg' }],
  },
  {
    parent_product_id: 20,
    name: '耶加雪菲熟豆',
    code: 'P-002',
    py: 'yegaxuefei',
    product_type_name: '熟豆',
    product_kind: 'roasted_bean',
    customer_id: 31,
    specs: [{ product_id: 912, sku_id: 912, sku_code: 'SKU-000912', sku_name: '耶加雪菲-454g', spec_label: '454g' }],
  },
]

describe('customer fulfillment helpers', () => {
  it('reuses employee-order category and fuzzy search behavior for customer SKU selection', () => {
    expect(scopedFulfillmentProductFamilies(families, 31, 'SKU-000911', 'green_bean')).toEqual([families[0]])
    expect(scopedFulfillmentProductFamilies(families, 31, 'saqimu', 'all')).toEqual([families[0]])
    expect(scopedFulfillmentProductFamilies(families, 31, '耶加', 'roasted')).toEqual([families[1]])
  })

  it('merges duplicate target SKU and specification rows without sharing quantities across SKUs', () => {
    expect(mergeProcessingTargetLines([
      { product_id: 911, spec_g: 60000, qty: 1 },
      { product_id: 911, spec_g: 60000, qty: 2 },
      { product_id: 912, spec_g: 454, qty: 4 },
    ])).toEqual([
      { product_id: 911, spec_g: 60000, qty: 3 },
      { product_id: 912, spec_g: 454, qty: 4 },
    ])
  })

  it('merges cutover targets by parent product and complete BOM specification identity without deriving weight', () => {
    expect(mergeProcessingTargetLines([
      { product_id: 550, bom_spec_id: 91, bom_variant_id: 191, inventory_unit: '袋', spec_g: 227, qty: 1 },
      { product_id: 550, bom_spec_id: 91, bom_variant_id: 191, inventory_unit: '袋', spec_g: 454, qty: 2 },
      { product_id: 550, bom_spec_id: 92, bom_variant_id: 192, inventory_unit: '盒', spec_g: 0, qty: 1 },
    ])).toEqual([
      { product_id: 550, bom_spec_id: 91, bom_variant_id: 191, inventory_unit: '袋', spec_g: 0, qty: 3 },
      { product_id: 550, bom_spec_id: 92, bom_variant_id: 192, inventory_unit: '盒', spec_g: 0, qty: 1 },
    ])
  })

  it('blocks production submission when any aggregated BOM material has a shortage', () => {
    expect(productionSubmissionBlockReason({
      complete: true,
      materials: [{ material_id: 8, required_g: 1000, available_g: 900, shortage_g: 100 }],
    })).toBe('物料库存不足，无法提交生产工单')
    expect(productionSubmissionBlockReason({ complete: false, materials: [] })).toBe('当前目标商品没有可用 BOM 配置')
    expect(productionSubmissionBlockReason({ complete: true, canSubmit: false, materials: [] })).toBe('当前生产配置无法提交')
    expect(productionSubmissionBlockReason({ complete: true, materials: [] })).toBe('')
  })

  it('requires both spot-order and bean-list capabilities for factory product links', () => {
    expect(canShowFactoryProductLinks([
      { code: 'processing', enabled: true },
      { code: 'bean_list', enabled: true },
    ])).toBe(false)
    expect(canShowFactoryProductLinks([
      { code: 'product_order', enabled: true },
      { code: 'bean_list', enabled: true },
    ])).toBe(true)
  })

  it('shows customer-facing production and shipment status labels', () => {
    expect(productionStatusLabel('awaiting_schedule')).toBe('待接单')
    expect(productionStatusLabel('planned')).toBe('待接单')
    expect(productionStatusLabel('released')).toBe('已接单')
    expect(productionStatusLabel('running')).toBe('开始生产')
    expect(productionStatusLabel('partially_completed')).toBe('开始生产（部分入库）')
    expect(productionStatusLabel('completed')).toBe('生产完成')
    expect(directShipStatusLabel('reserved')).toBe('待发货')
    expect(directShipStatusLabel('partially_shipped')).toBe('部分发货')
  })

  it('derives production progress from actual inbound and active output reservations', () => {
    expect(processingRequestProgress({
      items: [
        { qty: 100, actual_inbound_qty: 10, output_reserved_qty: 20, output_converted_qty: 10 },
      ],
    })).toEqual({ requestedQty: 100, inboundQty: 10, activeReservedQty: 10, remainingReservableQty: 80 })

    expect(processingRequestProgress({
      items: [
        { qty: 100, actual_inbound_qty: 10, output_reserved_qty: 20, output_converted_qty: 10, output_released_qty: 5 },
      ],
    })).toEqual({ requestedQty: 100, inboundQty: 10, activeReservedQty: 5, remainingReservableQty: 85 })
  })

  it('builds a four-step timeline without inventing missing event times', () => {
    expect(processingRequestTimeline({
      status: 'running',
      created_at: '2026-09-16 09:00',
      accepted_at: '2026-09-16 10:00',
      started_at: '2026-09-16 11:00',
    })).toEqual([
      { key: 'submitted', label: '待接单', time: '2026-09-16 09:00', state: 'done' },
      { key: 'accepted', label: '已接单', time: '2026-09-16 10:00', state: 'done' },
      { key: 'running', label: '开始生产', time: '2026-09-16 11:00', state: 'current' },
      { key: 'completed', label: '生产完成', time: '暂无记录', state: 'pending' },
    ])
  })

  it('keeps spot and in-production supply separate in direct-ship preview', () => {
    expect(directShipAvailabilityBreakdown({
      qty: 20,
      stock_available_qty: 6,
      production_available_qty: 30,
      production_allocations: [{ processing_request_id: 667, qty: 14 }],
    })).toEqual({ stockQty: 6, productionQty: 14, orderableQty: 36, remainingProductionQty: 16 })
  })

  it('keeps the fulfillment breakdown when a preview has no shortage rows', () => {
    expect(directShipPreviewSupplyRows({
      lines: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 0, qty: 20, product_name: '代发产品-蜜瓜' }],
      specs: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 0, stock_available_qty: 10, production_available_qty: 90 }],
      preview: {
        shortages: [],
        warehouses: [{ warehouse: '客户成品仓', items: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 0, qty: 10 }] }],
        production_allocations: [{ processing_request_id: 5, processing_request_item_id: 18, product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 0, qty: 10 }],
      },
    })).toEqual([expect.objectContaining({
      product_id: 1089,
      stock_available_qty: 10,
      production_available_qty: 90,
      stockQty: 10,
      productionQty: 10,
      orderableQty: 100,
      remainingProductionQty: 80,
      allocations: [expect.objectContaining({ processing_request_id: 5, qty: 10 })],
    })])
  })

  it('matches canonical BOM specs even when the draft omits legacy spec grams', () => {
    expect(directShipPreviewSupplyRows({
      lines: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 0, qty: 20, product_name: '代发产品-蜜瓜' }],
      specs: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 454, stock_available_qty: 10, production_available_qty: 90 }],
      preview: {
        warehouses: [{ warehouse: '客户成品仓', items: [{ product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 454, qty: 10 }] }],
        production_allocations: [{ processing_request_id: 5, processing_request_item_id: 18, product_id: 1089, bom_spec_id: 408, bom_variant_id: 502, spec_g: 454, qty: 10 }],
      },
    })).toEqual([expect.objectContaining({
      stock_available_qty: 10,
      production_available_qty: 90,
      stockQty: 10,
      productionQty: 10,
      orderableQty: 100,
      remainingProductionQty: 80,
      allocations: [expect.objectContaining({ processing_request_id: 5, qty: 10 })],
    })])
  })

  it('waits for a complete production request before previewing and localizes invalid requests', () => {
    const validLines = [{ product_id: 911, spec_g: 60000, qty: 1 }]
    expect(processingPreviewValidationError([], '')).toBe('请选择至少一个目标商品规格')
    expect(processingPreviewValidationError(validLines, '')).toBe('请填写期望完成日期')
    expect(processingPreviewValidationError(validLines, '', { requireCompletionDate: false })).toBe('')
    expect(processingPreviewValidationError([], '', { requireCompletionDate: false })).toBe('请选择至少一个目标商品规格')
    expect(processingPreviewValidationError(validLines, '2026-09-30')).toBe('')
    expect(processingPreviewErrorMessage(new Error('invalid request'))).toBe('BOM 试算请求无效，请检查商品、数量和期望完成日期')
  })
})

it('keeps gram-precision targets and refuses partial bags or sub-gram quantities', () => {
  const line={product_id:4,bom_spec_id:5,bom_variant_id:6,spec_g:0,inventory_unit:'kg',qty:0.5}
  expect(processingPreviewValidationError([line],'2026-12-31')).toBe('')
  expect(processingPreviewValidationError([{...line,qty:0.0005}],'2026-12-31')).toContain('三位')
  expect(processingPreviewValidationError([{...line,inventory_unit:'袋'}],'2026-12-31')).toContain('整数')
})
