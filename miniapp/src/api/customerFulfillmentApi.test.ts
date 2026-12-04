import { beforeEach, describe, expect, it, vi } from 'vitest'
import { miniRequest } from './client'
import {
  buildCustomerBillDetailPath,
  buildCustomerBillsPath,
  buildCustomerAccountDocumentPath,
  buildCustomerAccountPath,
  buildCustomerStatementConfirmPath,
  buildCustomerStatementDisputePath,
  buildCustomerInventoryBatchesPath,
  buildCustomerInventoryPath,
  buildDirectShipCatalogPath,
  buildDirectShipRequestDetailPath,
  buildDirectShipRequestsPath,
  buildProcessingRequestDetailPath,
  buildProcessingRequestsPath,
  buildProcessingCatalogPath,
  cancelDirectShipRequest,
  createDirectShipRequest,
  confirmCustomerStatement,
  createCustomerStatementDispute,
  createProcessingRequest,
  fetchCustomerBillDetail,
  fetchCustomerBills,
  fetchOrderShippingPackages,
  fetchCustomerAccount,
  fetchCustomerInventory,
  fetchCustomerInventoryBatches,
  fetchDirectShipCatalog,
  fetchDirectShipRequestDetail,
  fetchDirectShipRequests,
  fetchProcessingRequestDetail,
  fetchProcessingRequests,
  fetchProcessingCatalog,
  previewDirectShipRequest,
  previewProcessingRequest,
} from './customerPortal'

vi.mock('./client', () => ({ miniRequest: vi.fn() }))

beforeEach(() => vi.mocked(miniRequest).mockReset())

describe('customer fulfillment API', () => {
  it('loads the selected order parcels under the current customer session', async () => {
    const parcels = [300, 200].map((qty, i) => ({ id: i + 1, shipped_items: [{ qty, unit: '袋' }] }))
    vi.mocked(miniRequest).mockResolvedValue({ packages: parcels })
    expect(await fetchOrderShippingPackages('customer-session', 1642)).toEqual({ packages: parcels })
    expect(miniRequest).toHaveBeenCalledWith('/api/mini/orders/1642/packages', { token: 'customer-session' })
  })
  it('uses customer-safe catalog, inventory and detail routes', () => {
    expect(buildDirectShipCatalogPath()).toBe('/api/mini/direct-ship/catalog')
    expect(buildDirectShipRequestsPath()).toBe('/api/mini/direct-ship/requests')
    expect(buildDirectShipRequestsPath({
      q: ' 9.9 COFFEE 昆明 ',
      shipped_from: '2026-08-01',
      shipped_to: '2026-08-07',
      page: 2,
      limit: 20,
    })).toBe('/api/mini/direct-ship/requests?q=9.9%20COFFEE%20%E6%98%86%E6%98%8E&shipped_from=2026-08-01&shipped_to=2026-08-07&page=2&limit=20')
    expect(buildDirectShipRequestDetailPath(17)).toBe('/api/mini/direct-ship/requests/17')
    expect(buildProcessingRequestsPath()).toBe('/api/mini/processing-requests')
    expect(buildProcessingCatalogPath()).toBe('/api/mini/processing/catalog')
    expect(buildProcessingRequestDetailPath(18)).toBe('/api/mini/processing-requests/18')
    expect(buildCustomerInventoryPath()).toBe('/api/mini/customer-inventory')
    expect(buildCustomerInventoryPath({ q: ' 乌拉嘎 ', page: 2, limit: 20 })).toBe(
      '/api/mini/customer-inventory?q=%E4%B9%8C%E6%8B%89%E5%98%8E&page=2&limit=20',
    )
    expect(buildCustomerInventoryBatchesPath(911, 60000)).toBe('/api/mini/customer-inventory/911/batches?spec_g=60000')
    expect(buildCustomerBillsPath()).toBe('/api/mini/customer-bills')
    expect(buildCustomerBillDetailPath(19)).toBe('/api/mini/customer-bills/19')
    expect(buildCustomerAccountPath({ period: 'month', anchor: '2026-09-14', page: 2 })).toBe('/api/mini/customer-account?period=month&anchor=2026-09-14&page=2')
    expect(buildCustomerAccountPath({ view: 'order_fees', charge_type: 'shipping', period: 'week', anchor: '2026-09-14', page: 2 })).toBe('/api/mini/customer-account?view=order_fees&charge_type=shipping&period=week&anchor=2026-09-14&page=2')
    expect(buildCustomerAccountDocumentPath('pdf', { period: 'month', charge_type: 'shipping', page: 7 })).toBe('/api/mini/customer-account/statements.pdf?view=order_fees&period=month')
    expect(buildCustomerAccountDocumentPath('xlsx', { view: 'order_fees', charge_type: 'shipping', period: 'month', anchor: '2026-10-27', page: 4 })).toBe('/api/mini/customer-account/statements.xlsx?view=order_fees&period=month&anchor=2026-10-27')
    expect(buildCustomerAccountDocumentPath('xlsx', { date_from: '2026-09-01', date_to: '2026-09-30' })).toBe('/api/mini/customer-account/statements.xlsx?view=order_fees&date_from=2026-09-01&date_to=2026-09-30')
    expect(buildCustomerStatementConfirmPath(19)).toBe('/api/mini/customer-account/settlements/19/confirm')
    expect(buildCustomerStatementDisputePath(19)).toBe('/api/mini/customer-account/settlements/19/disputes')
  })

  it('submits one idempotent multi-item direct-ship request and can cancel it', async () => {
    const payload = {
      idempotency_key: 'mini-ds-001',
      recipient_name: '张三',
      recipient_phone: '13800138000',
      province: '云南省',
      city: '普洱市',
      district: '思茅区',
      detail_address: '咖啡路 88 号',
      items: [{ product_id: 911, spec_g: 60000, qty: 2 }],
      note: '',
    }
    vi.mocked(miniRequest).mockResolvedValue({ id: 17, request_no: 'DS-17' })

    await previewDirectShipRequest('token', payload)
    expect(miniRequest).toHaveBeenLastCalledWith('/api/mini/direct-ship/preview', {
      method: 'POST', token: 'token', data: payload,
    })
    await createDirectShipRequest('token', payload)
    expect(miniRequest).toHaveBeenLastCalledWith('/api/mini/direct-ship/requests', {
      method: 'POST', token: 'token', data: payload,
    })
    await cancelDirectShipRequest('token', 17)
    expect(miniRequest).toHaveBeenLastCalledWith('/api/mini/direct-ship/requests/17/cancel', {
      method: 'POST', token: 'token',
    })
  })

  it('uses multi-item BOM preview and submit without client-selected input materials', async () => {
    const payload = { idempotency_key: 'processing-once', items: [{ product_id: 911, spec_g: 60000, qty: 2 }], note: '客户生产' }
    vi.mocked(miniRequest).mockResolvedValue({ can_submit: true, items: [], materials: [] })

    await previewProcessingRequest('token', payload)
    expect(miniRequest).toHaveBeenLastCalledWith('/api/mini/processing-requests/preview', {
      method: 'POST', token: 'token', data: payload,
    })
    await createProcessingRequest('token', payload)
    expect(miniRequest).toHaveBeenLastCalledWith('/api/mini/processing-requests', {
      method: 'POST', token: 'token', data: payload,
    })
    expect(payload).not.toHaveProperty('input_material_id')
  })

  it('reads shipment, production, inventory and pushed-bill details', async () => {
    vi.mocked(miniRequest).mockResolvedValue({ rows: [] })

    await fetchDirectShipCatalog('token')
    await fetchDirectShipRequests('token', {
      q: '张三 13800138000',
      shipped_from: '2026-08-05',
      shipped_to: '2026-08-07',
      page: 3,
      limit: 10,
    })
    await fetchDirectShipRequestDetail('token', 17)
    await fetchProcessingRequests('token')
    await fetchProcessingCatalog('token')
    await fetchProcessingRequestDetail('token', 18)
    await fetchCustomerInventory('token', { q: '乌拉嘎', page: 2, limit: 20 })
    await fetchCustomerInventoryBatches('token', 911, 60000)
    await fetchCustomerBills('token')
    await fetchCustomerBillDetail('token', 19)

    expect(vi.mocked(miniRequest).mock.calls.map(([path]) => path)).toEqual([
      '/api/mini/direct-ship/catalog',
      '/api/mini/direct-ship/requests?q=%E5%BC%A0%E4%B8%89%2013800138000&shipped_from=2026-08-05&shipped_to=2026-08-07&page=3&limit=10',
      '/api/mini/direct-ship/requests/17',
      '/api/mini/processing-requests',
      '/api/mini/processing/catalog',
      '/api/mini/processing-requests/18',
      '/api/mini/customer-inventory?q=%E4%B9%8C%E6%8B%89%E5%98%8E&page=2&limit=20',
      '/api/mini/customer-inventory/911/batches?spec_g=60000',
      '/api/mini/customer-bills',
      '/api/mini/customer-bills/19',
    ])
  })

  it('reads unified ERP accounts and submits version-bound reconciliation actions', async () => {
    vi.mocked(miniRequest).mockResolvedValue({ rows: [], fees: [], settlements: [] })
    await fetchCustomerAccount('token', { period: 'month', anchor: '2026-09-14' })
    await confirmCustomerStatement('token', 19, 'revision-1')
    await createCustomerStatementDispute('token', 19, { statement_revision: 'revision-1', fee_item_id: 7, reason: '运费不符' })
    expect(vi.mocked(miniRequest).mock.calls).toEqual([
      ['/api/mini/customer-account?period=month&anchor=2026-09-14', { token: 'token' }],
      ['/api/mini/customer-account/settlements/19/confirm', { method: 'POST', token: 'token', data: { statement_revision: 'revision-1' } }],
      ['/api/mini/customer-account/settlements/19/disputes', { method: 'POST', token: 'token', data: { statement_revision: 'revision-1', fee_item_id: 7, reason: '运费不符' } }],
    ])
  })
})
