import { describe, expect, it } from 'vitest'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  addMallCartItem,
  buildMallOrderPayload,
  mallCartTotal,
  mallProductKindLabel,
  mallProductForSalesUnit,
  mallProductUnitLabel,
  normalizeMallProduct,
  updateMallCartQty,
  visibleMallProducts,
} from './mall'

const currentDir = path.dirname(fileURLToPath(import.meta.url))

describe('mini mall helpers', () => {
  it('normalizes product cards for display and cart calculations', () => {
    const product = normalizeMallProduct({
      id: 11,
      product_id: 7,
      title: '',
      subtitle: '柑橘莓果',
      spec_g: 0,
      unit_price: '68.5',
      template_key: 'wide',
      status: 'published',
    })

    expect(product.id).toBe(11)
    expect(product.title).toBe('商品')
    expect(product.spec_g).toBe(454)
    expect(product.unit_price).toBe(68.5)
    expect(product.template_key).toBe('wide')
  })

  it('normalizes green bean product kind for mall cards and cart rows', () => {
    const product = normalizeMallProduct({ id: 12, title: '巴拿马生豆', product_kind: 'green_bean', unit_price: 168 })

    expect(product.product_kind).toBe('green_bean')
    expect(mallProductKindLabel(product)).toBe('生豆')
    expect(addMallCartItem([], product, 1)[0]).toMatchObject({ product_kind: 'green_bean' })
  })

  it('merges cart lines and keeps only positive quantities', () => {
    const product = normalizeMallProduct({ id: 11, title: '乌拉嘎', unit_price: 68 })
    const cart = addMallCartItem(addMallCartItem([], product, 1), product, 2)
    expect(cart).toEqual([{ mall_product_id: 11, title: '乌拉嘎', product_kind: 'roasted', unit_price: 68, qty: 3 }])
    expect(updateMallCartQty(cart, 11, 0)).toEqual([])
    expect(mallCartTotal(cart)).toBe(204)
  })

  it('builds the backend order payload from recipient form and cart lines', () => {
    const payload = buildMallOrderPayload(
      { name: '张三', phone: '13800138000', address: '上海市', note: '周末前发' },
      [{ mall_product_id: 11, title: '乌拉嘎', unit_price: 68, qty: 2 }],
    )

    expect(payload).toEqual({
      recipient_name: '张三',
      recipient_phone: '13800138000',
      recipient_address: '上海市',
      note: '周末前发',
      items: [{ mall_product_id: 11, qty: 2 }],
    })
  })

  it('uses a cutover mall BOM specification as the one-to-one price, cart and order identity', () => {
    const product = normalizeMallProduct({
      id: 31,
      product_id: 550,
      bom_spec_id: 91,
      bom_variant_id: 191,
      spec_name: '227g袋',
      inventory_unit: '袋',
      title: '乌拉嘎',
      product_kind: 'drip_bag',
      sales_units: ['bag', 'box'],
      spec_g: 227,
      unit_price: 68,
      mall_price: 68,
    })

    expect(product).toMatchObject({
      product_id: 550,
      bom_spec_id: 91,
      bom_variant_id: 191,
      spec_name: '227g袋',
      inventory_unit: '袋',
      spec_g: 0,
      unit_price: 68,
      sales_units: [],
    })
    expect(mallProductUnitLabel(product)).toBe('227g袋 · 袋')
    expect(mallProductForSalesUnit(product, 'box')).toEqual(product)

    const cart = addMallCartItem([], product, 2)
    expect(mallCartTotal(cart)).toBe(136)
    expect(buildMallOrderPayload(
      { name: '张三', phone: '13800138000', address: '上海市' },
      cart,
    ).items).toEqual([{
      mall_product_id: 31,
      product_id: 550,
      bom_spec_id: 91,
      bom_variant_id: 191,
      qty: 2,
    }])
  })

  it('hides drip mall products without mall price and never exposes supply price', () => {
    const row = {
      id: 21,
      product_id: 18,
      title: '花魁挂耳',
      product_kind: 'drip_bag',
      sales_units: ['bag', 'box'],
      drip_bag_grams: 10,
      drip_box_bag_count: 10,
      unit_price: 2.1,
      supply_price: 2.1,
    }

    expect(visibleMallProducts([row]).map((item) => item.id)).toEqual([])
    const product = normalizeMallProduct(row)
    expect(product.unit_price).toBe(0)
    expect('supply_price' in product).toBe(false)
  })

  it('submits drip mall orders with selected sales unit and quantity', () => {
    const product = normalizeMallProduct({
      id: 22,
      product_id: 19,
      title: '耶加雪菲挂耳',
      product_kind: 'drip_bag',
      sales_units: ['box'],
      drip_bag_grams: 10,
      drip_box_bag_count: 10,
      unit_price: 2.1,
      mall_price: 32.5,
    })

    expect(product.unit_price).toBe(32.5)
    expect(mallProductUnitLabel(product)).toBe('盒(10袋)')

    const payload = buildMallOrderPayload(
      { name: '张三', phone: '13800138000', address: '上海市' },
      addMallCartItem([], product, 2),
    )

    expect(payload.items).toEqual([
      { mall_product_id: 22, qty: 2, sales_unit: 'box', unit_bag_count: 10, unit_bean_g: 10 },
    ])
  })

  it('switches drip mall products from bag quote to box bulk order price', () => {
    const product = normalizeMallProduct({
      id: 23,
      product_id: 20,
      title: '花魁挂耳',
      product_kind: 'drip_bag',
      sales_units: ['bag', 'box'],
      drip_bag_grams: 10,
      drip_box_bag_count: 12,
      mall_price: 3.5,
    })

    const bag = mallProductForSalesUnit(product, 'bag')
    const box = mallProductForSalesUnit(product, 'box')

    expect(bag.unit_price).toBe(3.5)
    expect(bag.unit_label).toBe('袋(10g)')
    expect(box.unit_price).toBe(42)
    expect(box.unit_label).toBe('盒(12袋)')

    const cart = addMallCartItem(addMallCartItem([], bag, 2), box, 1)
    expect(cart).toEqual([
      { mall_product_id: 23, title: '花魁挂耳', unit_price: 3.5, qty: 2, sales_unit: 'bag', unit_label: '袋(10g)', unit_bag_count: 1, unit_bean_g: 10 },
      { mall_product_id: 23, title: '花魁挂耳', unit_price: 42, qty: 1, sales_unit: 'box', unit_label: '盒(12袋)', unit_bag_count: 12, unit_bean_g: 10 },
    ])
    expect(updateMallCartQty(cart, 23, 0, 'bag')).toEqual([
      { mall_product_id: 23, title: '花魁挂耳', unit_price: 42, qty: 1, sales_unit: 'box', unit_label: '盒(12袋)', unit_bag_count: 12, unit_bean_g: 10 },
    ])
    expect(mallCartTotal(cart)).toBe(49)
  })

  it('registers the mall page and keeps customers on the home main tab', () => {
    const pages = fs.readFileSync(path.join(currentDir, '..', 'pages.json'), 'utf8')
    const home = fs.readFileSync(path.join(currentDir, '..', 'pages', 'home', 'home.vue'), 'utf8')
    expect(pages).toContain('"path": "pages/mall/mall"')
    expect(home).toContain('MainTabBar')
    expect(home).toContain('current="home"')
    expect(home).not.toContain("session.entryMode === 'mall'")
    expect(home).not.toContain("uni.redirectTo({ url: '/pages/mall/mall' })")
  })

  it('keeps order history reachable from the bottom order entry', () => {
    const tabBar = fs.readFileSync(path.join(currentDir, '..', 'components', 'MainTabBar.vue'), 'utf8') + fs.readFileSync(path.join(currentDir, 'beanCenter.ts'), 'utf8') + fs.readFileSync(path.join(currentDir, 'customerNavigation.ts'), 'utf8')
    expect(tabBar).toContain('/pages/service/service?key=orders')
    expect(tabBar).toContain('订单')
    expect(tabBar).toContain('uni.reLaunch')
  })

  it('renders canonical mall specification labels without rebuilding a gram specification', () => {
    const mallPage = fs.readFileSync(path.join(currentDir, '..', 'pages', 'mall', 'mall.vue'), 'utf8')
    expect(mallPage).toContain('product.subtitle || mallProductUnitLabel(product)')
    expect(mallPage).not.toContain('product.subtitle || `${product.spec_g}g`')
  })

  it('preserves mall entry mode when mall customers open service pages', () => {
    const servicePage = fs.readFileSync(path.join(currentDir, '..', 'pages', 'service', 'service.vue'), 'utf8')
    const api = fs.readFileSync(path.join(currentDir, '..', 'api', 'customerPortal.ts'), 'utf8')
    expect(api).toContain('miniapp_entry_mode?: MiniappEntryMode | string')
    expect(servicePage).toContain('miniapp_entry_mode: page.value.miniapp_entry_mode || session.entryMode')
  })

  it('replaces the mini-program batch form with the single-write direct shipment panel', () => {
    const servicePage = fs.readFileSync(path.join(currentDir, '..', 'pages', 'service', 'service.vue'), 'utf8')
    const directShipPanel = fs.readFileSync(path.join(currentDir, '..', 'components', 'CustomerDirectShipPanel.vue'), 'utf8')
    expect(servicePage).toContain('CustomerDirectShipPanel')
    expect(servicePage).not.toContain('directShipForm')
    expect(directShipPanel).toContain('idempotency_key')
    expect(directShipPanel).not.toContain('代发批次')
    expect(directShipPanel).not.toContain('导入代发地址')
  })

  it('uses customer-facing pickers instead of raw system ID fields for service order forms', () => {
    const servicePage = fs.readFileSync(path.join(currentDir, '..', 'pages', 'service', 'service.vue'), 'utf8')
    const orderingPanel = fs.readFileSync(path.join(currentDir, '..', 'components', 'CustomerDirectShipPanel.vue'), 'utf8')
    const productSelector = fs.readFileSync(path.join(currentDir, '..', 'components', 'CustomerProductSelector.vue'), 'utf8')
    const processingPanel = fs.readFileSync(path.join(currentDir, '..', 'components', 'CustomerProcessingPanel.vue'), 'utf8')
    const api = fs.readFileSync(path.join(currentDir, '..', 'api', 'customerPortal.ts'), 'utf8')
    expect(api).toContain('product_kind?:')
    expect(servicePage).toContain('order-mode="product_order"')
    expect(orderingPanel).toContain('openProductSelector')
    expect(orderingPanel).toContain('选择收件客户')
    expect(orderingPanel).toContain('价格由 ERP 自动计算')
    expect(productSelector).toContain('employeeOrderProductCategories')
    expect(productSelector).toContain('搜索商品名、拼音、编码或 SKU')
    expect(processingPanel).not.toContain('CustomerWorkOrderForm')
    expect(processingPanel).not.toContain('投入物料')
    expect(servicePage).not.toContain('placeholder="生豆物料ID"')
    expect(servicePage).not.toContain('placeholder="目标产品ID"')
    expect(servicePage).not.toContain('placeholder="产品ID"')
  })

  it('keeps fulfillment order prices server-authoritative', () => {
    const servicePage = fs.readFileSync(path.join(currentDir, '..', 'pages', 'service', 'service.vue'), 'utf8')
    const api = fs.readFileSync(path.join(currentDir, '..', 'api', 'customerPortal.ts'), 'utf8')
    expect(servicePage).not.toContain('placeholder="单价，可不填"')
    expect(servicePage).not.toContain('placeholder="运费，可不填"')
    expect(servicePage).not.toContain('默认 ¥')
    expect(servicePage).toContain('已发布价格表')
    expect(servicePage).not.toContain('shipping_amount: Number(fulfillmentForm.value.shipping_amount)')
    expect(servicePage).not.toContain('unit_price: Number(fulfillmentForm.value.unit_price)')
    const fulfillmentPayload = api.slice(
      api.indexOf('export type CreateFulfillmentOrderPayload'),
      api.indexOf('export type CreateProcessingRequestPayload'),
    )
    expect(fulfillmentPayload).not.toContain('shipping_amount?: number')
    expect(fulfillmentPayload).not.toContain('unit_price?: number')
  })
})
