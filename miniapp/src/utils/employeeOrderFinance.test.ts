import { expect, it } from 'vitest'
import { employeeOrderFinance, employeePaymentOptions } from './employeeOrderFinance'
import { createEmployeeOrderItem, repriceEmployeeCustomerItems } from './employeeOrder'

it('never infers actual receipts from a payment registration or an unconfirmed amount', () => {
  expect(employeeOrderFinance().actual).toBe('')
  expect(employeeOrderFinance({ status: 'pending', actual_cents: 10600 })).toMatchObject({
    label: '财务待对账', actual: '', locked: false, action: '保存修改',
  })
  expect(employeeOrderFinance({ status: 'confirmed', actual_cents: 0 })).toMatchObject({
    label: '财务已对账', actual: '0.00', locked: true, action: '提交财务更正',
  })
  expect(employeeOrderFinance({ status: 'closed', actual_cents: null })).toMatchObject({
    label: '已月结', actual: '', locked: true, action: '提交财务更正',
  })
  expect(employeeOrderFinance({ status: 'closed', adjusted: true })).toMatchObject({
    adjusted: true, blocked: true, locked: true, action: '已调整',
  })
  expect(employeeOrderFinance({ status: 'confirmed', actual_cents: 10000, correction_id: 84 })).toMatchObject({
    actual: '100.00', awaiting: true, locked: true, action: '已提交财务更正',
  })
})

it('offers employee payment registration, retaining an existing historical receipt', () => {
  const options = ['未付款','已付款','已收款'].map((name, id) => ({ name, id }))
  expect(employeePaymentOptions(options, 0)).toEqual(options.slice(0, 2))
  expect(employeePaymentOptions(options, 2)).toEqual(options)
})

it('recompiles the target customer price for an exact SKU, never reuses the old alias, price or BOM conversion', () => {
  const item = { ...createEmployeeOrderItem('x'), item_id: 22, qty: 2, product_id: 551, product_family_id: 550,
    product_family_key: 'old', customer_product_alias_id: 11, unit_price: 53, price_override: true, bean_list_publication_id: 88 }
  const target = { customer_id: 9, parent_product_id: 550, customer_product_alias_id: 12, name: '新客户商品',
    specs: [{ product_id: 551, sku_id: 551, spec_label: '227g', tiers: [{ min_qty: 1, unit_price: 50, publication_id: 99 }] }] }
  expect(repriceEmployeeCustomerItems([item], [target], 9)[0]).toMatchObject({
    key: 'x', item_id: 22, qty: 2, unit_price: 50, customer_product_alias_id: 12, price_override: false,
    bean_list_publication_id: 99, validation_error: '',
  })
  for (const candidate of [
    [target, { ...target, customer_product_alias_id: 13 }], [{ ...target, customer_id: 8 }],
  ]) {
    expect(repriceEmployeeCustomerItems([item], candidate, 9)[0]).toMatchObject({
      item_id: 22, qty: 2, unit_price: 0, customer_product_alias_id: 0, validation_error: expect.stringContaining('重新选择'),
    })
  }
  const bom = { ...item, migration_state: 'cutover', product_id: 550, bom_spec_id: 8, bom_variant_id: 58 }
  const wrongVariant = { ...target, specs: [{ ...target.specs[0], migration_state: 'cutover', bom_spec_id: 8, bom_variant_id: 59 }] }
  expect(repriceEmployeeCustomerItems([bom], [wrongVariant], 9)[0].validation_error).toContain('重新选择')
})
