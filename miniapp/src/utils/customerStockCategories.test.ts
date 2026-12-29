import { h, ssrContextKey } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { type EmployeeOrderProductFamily } from '../api/customerPortal'
import ProductPicker from '../components/ProductFamilyPickerSheet.vue'
import { customerUnit } from './customerInventory'
import { clientRender, find, hasClass, labels, renderer, settle, text, type Node } from './pageRuntimeTestSupport'

clientRender(ProductPicker, '../components/ProductFamilyPickerSheet.vue')
beforeEach(() => {
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
})
afterEach(() => { vi.unstubAllGlobals() })

const families: EmployeeOrderProductFamily[] = [
  { parent_product_id: 11, name: '10g 手包挂耳', product_kind: 'drip_bag', product_type_name: '默认熟豆',
    specs: [{ product_id: 11, bom_spec_id: 31, bom_variant_id: 41, spec_label: '10g挂耳', inventory_unit: '袋', physical_available_qty: 0, pending_inbound_qty: 645, pending_reserved_qty: 15 }] },
  { parent_product_id: 12, name: '卡蒂姆中深烘', product_kind: 'generic',
    specs: [{ product_id: 12, bom_spec_id: 32, bom_variant_id: 42, spec_label: '227g袋装', inventory_unit: '袋', physical_available_qty: 2, pending_inbound_qty: 7, pending_reserved_qty: 10 },
      { product_id: 12, bom_spec_id: 33, bom_variant_id: 43, spec_label: '454g袋装', inventory_unit: '袋', physical_available_qty: 3, pending_inbound_qty: 20, pending_reserved_qty: 2 }] },
  { parent_product_id: 13, name: '生豆', product_kind: 'green_bean', product_type_name: '默认生豆',
    specs: [{ product_id: 13, spec_label: '1KG', inventory_unit: 'kg', physical_available_qty: 0, pending_inbound_qty: 0 }] },
  { parent_product_id: 14, name: '糖浆', product_type_name: '辅料', specs: [{ product_id: 14, inventory_unit: '瓶', spec_label: '200ml' }] },
  { parent_product_id: 15, customer_id: 999, name: '其他客户', product_kind: 'instant_coffee', specs: [] },
]

function mountPicker(browseOnly: boolean, stockScenario = true, rows = families) {
  const root: Node = { type: 'root', children: [], props: {} }
  const select = vi.fn()
  const app = renderer.createApp({ setup: () => () => h(ProductPicker, {
    visible: true, families: rows, customerId: 88, customerFacingNames: true, browseOnly, stockScenario, onSelect: select,
  }) })
  app.provide(ssrContextKey, { modules: new Set() })
  app.mount(root)
  return { app, root, select }
}

it('shows count units to the customer without changing API unit codes', () => {
  expect(['pic', 'PIC', 'bag', 'kg', '', undefined].map(customerUnit)).toEqual(['个', '个', '袋', 'kg', '件', '件'])
})

it.each([false, true])('stock picker filters categories and separates existing from reservable stock, browseOnly=%s', async browseOnly => {
  const { app, root, select } = mountPicker(browseOnly)
  try {
    const categories = labels(root, 'category-button')
    expect(categories).toEqual(['全部', '挂耳', '熟豆', '生豆', '辅料'])
    const filter = async (label: string) => {
      find(root, n => hasClass(n, 'category-button') && text(n) === label)[0].props.onTap()
      await settle()
      return labels(root, 'product-row')
    }
    expect(await filter('挂耳')).toEqual([expect.stringContaining('现货 0袋 · 可预订 630袋')])
    const rows = await filter('熟豆')
    expect(rows).toEqual([expect.stringContaining('卡蒂姆中深烘')])
    expect(rows[0]).toContain('现货 2袋 · 可预订 0袋')
    expect(rows[0]).toContain('现货 3袋 · 可预订 18袋')
    find(root, n => hasClass(n, 'product-row'))[0].props.onTap()
    if (browseOnly) expect(select).not.toHaveBeenCalled()
    else expect(select.mock.calls[0][0]).toEqual(families[1])
    expect(await filter('生豆')).toEqual([expect.stringContaining('现货 0kg · 可预订 0kg')])
    expect(await filter('辅料')).toEqual([expect.stringContaining('糖浆')])
    expect(text(root)).not.toContain('未分类')
  } finally { app.unmount() }
})

it('keeps legacy ordering and published price classifications independent from the stock picker', () => {
  const { app, root } = mountPicker(false, false, [
    { ...families[1], price_table_categories: [{ key: 'classification:45', label: '本期精选', publication_id: 50 }] },
  ])
  try {
    expect(labels(root, 'category-button')).toEqual(['全部', '本期精选'])
    expect(text(root)).not.toContain('可预订')
  } finally { app.unmount() }
})

it.each(['generic', 'coffee', 'roasted'])('corrects a generic default roasted category when the actual stock spec is drip (%s)', async kind => {
  const { app, root } = mountPicker(true, true, [
    { ...families[0], name: '挂耳-手包挂耳-10g袋装', product_kind: kind, product_type_name: '默认熟豆' },
    { ...families[1], name: '卡蒂姆中深烘', product_kind: 'coffee' },
    { ...families[2], name: '库存三号', product_kind: 'generic', product_type_name: '生豆' },
  ])
  try {
    expect(labels(root, 'category-button')).toEqual(['全部', '挂耳', '熟豆', '生豆'])
    find(root, n => hasClass(n, 'category-button') && text(n) === '挂耳')[0].props.onTap()
    await settle()
    expect(labels(root, 'option-name')).toEqual(['挂耳-手包挂耳-10g袋装'])
  } finally { app.unmount() }
})

it('respects assigned stock categories and the net orderable quantity for the exact spec', () => {
  const { app, root } = mountPicker(false, true, [{
    ...families[0], product_type_name: '客户礼盒',
    specs: [{ ...families[0].specs[0], physical_available_qty: 2, available_qty: 20 }],
  }])
  try {
    expect(labels(root, 'category-button')).toEqual(['全部', '客户礼盒'])
    expect(text(root)).toContain('现货 2袋 · 可预订 18袋')
  } finally { app.unmount() }
})

it('keeps all matching stock products selectable beyond the first page', async () => {
  const rows = Array.from({ length: 31 }, (_, i) => ({ ...families[1], parent_product_id: i + 1, name: `熟豆 ${i + 1}` }))
  const { app, root, select } = mountPicker(false, true, rows)
  try {
    find(root, n => hasClass(n, 'category-button') && text(n) === '熟豆')[0].props.onTap()
    await settle()
    expect(labels(root, 'product-row')).toHaveLength(30)
    expect(labels(root, 'more')).toHaveLength(1)
    find(root, n => hasClass(n, 'more'))[0].props.onTap()
    await settle()
    find(root, n => hasClass(n, 'product-row'))[30].props.onTap()
    expect(select.mock.calls[0][0]).toEqual(rows[30])
  } finally { app.unmount() }
})
