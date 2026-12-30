import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const listSource = readFileSync(resolve('src/pages/employee-orders/employee-orders.vue'), 'utf8')
const detailSource = readFileSync(resolve('src/pages/employee-order-detail/employee-order-detail.vue'), 'utf8')
const entrySource = readFileSync(resolve('src/components/EmployeeOrderForm.vue'), 'utf8')
const pagesSource = readFileSync(resolve('src/pages.json'), 'utf8')

describe('employee order detail miniapp page contract', () => {
  it('opens valid summary cards and keeps malformed rows visible without an empty navigator url', () => {
    expect(listSource).toMatch(
      /<navigator\b(?=[^>]*:url="row\.detail_url")[^>]*>/,
    )
    expect(listSource).toContain('<view v-if="row.detail_url" class="card">')
    expect(listSource).toContain('<template v-for="row in rows"')
    expect(listSource).toContain('<view v-else class="card card-disabled">')
    expect(listSource).toContain('订单编号异常，无法查看')
    expect(listSource).toContain('employeeOrderNavigationRows')
    expect(listSource).toContain('const incoming = employeeOrderNavigationRows(response.rows)')
    expect(listSource).not.toContain(':url="employeeOrderDetailPagePath(row.id)"')
    expect(listSource).not.toContain('@tap="openOrderDetail(row)"')
    expect(listSource).toContain('rememberEmployeeOrderListQuery(query, session.employeeID)')
    expect(listSource).toContain('employeeOrderListQuery(session.employeeID)')
  })

  it('registers the detail page and renders the web-order information groups', () => {
    expect(pagesSource).toContain('pages/employee-order-detail/employee-order-detail')
    for (const label of ['订单日期', '单据日期', '收件信息', '物流信息', '订单状态', '费用明细', '商品明细', '报价来源', '生产来源', '订单信息']) {
      expect(detailSource).toContain(label)
    }
    for (const field of ['收款', '发货', '生产', '开票', '寄件人', '负责人', '录入人', '备注', '价格表版本', '小计']) {
      expect(detailSource).toContain(field)
    }
    expect(detailSource).toContain('order.sender_label')
  })

  it('offers real PDF and image sharing for sales orders and delivery notes', () => {
    expect(detailSource).toContain('fetchEmployeeOrderDetail')
    expect(detailSource).toContain('generateEmployeeOrderDocument')
    expect(detailSource).toContain('shareMiniappFileOutput')
    expect(detailSource).toContain('fetchEmployeeShareSettings')
    expect(detailSource).toContain('needShowEntrance: imageNeedShowEntrance')
    expect(detailSource).toContain("format === 'png'")
    expect(detailSource).toContain('await showShareSettingsFallbackNotice()')
    expect(detailSource).toContain('本次将按安全方式继续，图片不会携带小程序入口。')
    expect(detailSource).toContain('asset?.filename')
    expect(detailSource).toContain('asset?.version_no')
    for (const label of ['销售单 PDF', '销售单图片', '发货单 PDF', '发货单图片']) {
      expect(detailSource).toContain(label)
    }
  })

  it('places export and WeChat sharing before the order summary and detail sections', () => {
    const documentSection = detailSource.indexOf('class="section document-section"')
    const heroSection = detailSource.indexOf('<view class="hero-card">')
    expect(documentSection).toBeGreaterThan(-1)
    expect(heroSection).toBeGreaterThan(-1)
    expect(documentSection).toBeLessThan(heroSection)
    expect(detailSource.match(/class="section document-section"/g)).toHaveLength(1)
  })

  it('places editable order status first and keeps status permission independent of whole-order editing', () => {
    const statusSection = detailSource.indexOf('<view class="section status-section">')
    const documentSection = detailSource.indexOf('class="section document-section"')
    expect(statusSection).toBeGreaterThan(-1)
    expect(statusSection).toBeLessThan(documentSection)
    expect(detailSource.match(/>订单状态<\/text>/g)).toHaveLength(1)
    expect(detailSource).toContain('response.can_update_status')
    expect(detailSource).toContain('response.can_update_ship_status')
    expect(detailSource).toContain('v-if="canUpdateStatus && !statusEditing"')
    expect(detailSource).toContain('@tap="startStatusEdit"')
    expect(detailSource).toContain(':disabled="statusSaving"')
    expect(detailSource).toContain('updateEmployeeOrderStatus(session.token, orderID.value, payload)')
  })

  it('refreshes on show and exposes a valid edit action only when the backend allows it', () => {
    expect(detailSource).toMatch(/import \{[^}]*onLoad[^}]*onShow[^}]*\} from '@dcloudio\/uni-app'/)
    expect(detailSource).toContain('onShow(() => void loadDetail())')
    expect(detailSource).toContain('response.can_edit ?? response.order.can_edit')
    expect(detailSource).toContain('v-if="canEdit"')
    expect(detailSource).toContain('@tap="openEditor"')
    expect(detailSource).toContain('editBlockReason')
    expect(detailSource).toContain('`/pages/employee-order-entry/employee-order-entry?edit_id=${orderID.value}`')
    expect(detailSource).not.toMatch(/<navigator[^>]*edit_id/)
  })

  it('labels customer history with the original owner and omits voucher, copy and document actions', () => {
    expect(listSource).toMatch(/v-if="row\.customer_history_only"[^>]*>[^<]*仅可查看[^<]*row\.responsible_name/)
    expect(listSource).toContain('v-if="!row.customer_history_only && row.has_payment_voucher"')
    expect(listSource).toContain('v-if="!row.customer_history_only" class="card-actions"')
    expect(detailSource).toMatch(/v-if="order\.customer_history_only"[^>]*>[^<]*仅可查看[^<]*order\.responsible_name/)
    expect(detailSource).toContain('v-if="!order.customer_history_only" class="section document-section"')
    expect(detailSource).toContain('v-if="!order.customer_history_only" class="hero-actions"')
    expect(detailSource).toMatch(/<EmployeeVoucherPreview[^>]*v-if="!order\.customer_history_only &&/)
  })

  it('offers copying regular orders into a new entry form', () => {
    expect(detailSource).toContain('function openCopy()')
    expect(detailSource).toContain('copy_id=${orderID.value}')
    expect(detailSource).toContain('复制订单')
    expect(detailSource).toContain('class="copy-order-button"')
  })

  it('renders exactly one add-product action after the final item row', () => {
    const itemLoop = entrySource.indexOf('v-for="(item, index) in form.items"')
    const addButton = entrySource.indexOf('@tap="addItem"')
    expect(itemLoop).toBeGreaterThan(-1)
    expect(addButton).toBeGreaterThan(itemLoop)
    expect(entrySource.match(/@tap="addItem"/g)).toHaveLength(1)
    const sectionHead = entrySource.slice(entrySource.indexOf('<view class="section-head">'), itemLoop)
    expect(sectionHead).not.toContain('@tap="addItem"')
  })
})

it('keeps detail actions in two columns and opens the full form without an extra edit button', () => {
  const copySource = readFileSync(resolve('src/components/OrderDetailsCopyButton.vue'), 'utf8')
  expect(entrySource.includes('编辑商品和价格表')).toBe(false)
  expect(detailSource).toMatch(/\.hero-actions\s*\{[^}]*grid-template-columns:\s*repeat\(2, minmax\(0, 1fr\)\)/)
  expect(detailSource).toMatch(/\.hero-actions button\s*\{[^}]*white-space:\s*nowrap/)
  expect(copySource).toMatch(/\.order-details-copy\.in-grid\s*\{[^}]*white-space:\s*nowrap/)
})

it('offers voucher preview without editing the order and never references a web asset URL', () => {
  const statusSource = readFileSync(resolve('src/components/EmployeeOrderListStatus.vue'), 'utf8')
  expect(listSource).toContain('收件人')
  expect(listSource).toContain('收件地址')
  expect(listSource).toContain('付款金额')
  expect(listSource).toContain('resetSearch')
  expect(listSource).toContain('row.has_payment_voucher')
  expect(detailSource.slice(detailSource.indexOf('<EmployeePaymentSummary'), detailSource.indexOf('class="status-grid"'))).toContain('<EmployeeVoucherPreview')
  for (const source of [detailSource, listSource, entrySource, statusSource]) {
    expect(source).toContain('<EmployeeVoucherPreview')
    expect(source).not.toContain('payment_voucher.url')
  }
})
