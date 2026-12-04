import assert from 'node:assert/strict'
import test from 'node:test'
import { customerWarehouseDestination, warehouseDirectory } from './customer-warehouse-directory.js'

const meng = { id: 453, name: '孟也咖啡' }
const rows = [
  { code: 'C453_RAW', name: '客户原料仓', is_virtual: true, customer_id: 453, customer_name: meng.name },
  { code: 'C453_PACK', name: '客户包材仓', is_virtual: true, customer_id: 453, customer_name: meng.name },
  { code: 'C453_FIN', name: '客户成品仓', is_virtual: true, customer_id: 453, customer_name: meng.name },
  { code: 'C454_FIN', name: '客户成品仓', is_virtual: true, customer_id: 454, customer_name: '另一客户' },
  { code: 'physical', name: '工厂仓', is_virtual: false },
  { code: 'unassigned', name: '备用仓', is_virtual: true },
]
test('客户名列出该客户三个仓，包括空仓；编码和名称分别可精确定位', () => {
  assert.deepEqual(warehouseDirectory(rows, '孟也').groups.map(g => [g.name, g.rows.map(r => r.code)]), [[meng.name, ['C453_RAW', 'C453_PACK', 'C453_FIN']]])
  assert.deepEqual(warehouseDirectory(rows, ' c453_pack ').groups[0].rows.map(r=>r.code), ['C453_PACK'])
  assert.equal(warehouseDirectory(rows, '客户成品仓').groups.length, 2)
  assert.deepEqual(warehouseDirectory(rows, '工厂仓').physical, [rows[4]])
  assert.equal(warehouseDirectory(rows, '').groups.find(g=>g.id===0).name, '未绑定客户')
})
test('门户从当前行打开同客户的具体仓并保留返回入口', () => {
  const target=customerWarehouseDestination(meng, rows[0])
  assert.equal(target.key, 'warehouseInventory')
  assert.equal(target.params.warehouse, 'C453_RAW')
  assert.deepEqual(target.viewContext,{type:'customer',customerID:453,customerName:'孟也咖啡'})
  assert.equal(target.returnNavigation.key,'customerPortalSettings')
  assert.equal(customerWarehouseDestination(meng, rows[3]), null)
})

test('已开通的客户仓按启用状态和种类判断', async () => {
  const { hasCustomerWarehouse } = await import('./customer-warehouse-directory.js')
  const attached = { ...meng, warehouses: [{kind:'raw',active:true}, {kind:'finished',active:false}] }
  assert.equal(hasCustomerWarehouse(attached, 'raw'), true)
  assert.equal(hasCustomerWarehouse(attached, 'finished'), false)
  assert.equal(hasCustomerWarehouse(attached, 'packaging'), false)
})
