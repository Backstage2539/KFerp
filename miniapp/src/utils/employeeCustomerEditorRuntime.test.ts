import { afterEach, expect, it, onTestFinished, vi } from 'vitest'
import { createPinia } from 'pinia'
import { h, nextTick, reactive, ssrContextKey } from 'vue'
import EmployeeCustomerEditor from '../components/EmployeeCustomerEditor.vue'
import { useSessionStore } from '../stores/session'
import { acceptRecipientConsent } from './recipientConsent'
import { clientRender, find, hasClass, renderer, settle, text, type Node } from './pageRuntimeTestSupport'

clientRender(EmployeeCustomerEditor, '../components/EmployeeCustomerEditor.vue')

const options = {
  rows: [], is_admin: true,
  customer_type_options: [{ value: 'retail', label: '零售客户' }, { value: 'wholesale', label: '批发客户' }],
  sources: [{ id: 3, name: '微信小店' }, { id: 8, name: '微信' }],
  order_types: [{ id: 9, name: '普通订单' }],
  employees: [{ id: 12, name: '其他员工' }, { id: 77, name: '当前员工' }],
}
const recipient = { recipient_name: '陈夏', phone: '021-12345678', address: '测试路 6 号' }
const existing = { id: 52, name: '老客户', contact: '原收件人', customer_type: 'retail',
  default_source_id: 3, default_order_type_id: 9, responsible_employee_id: 12 }

async function mount(context = options, customerId = 0) {
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'development')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://dev.qacoohee.com/app')
  vi.stubGlobal('Document', class Document {})
  vi.stubGlobal('ShadowRoot', class ShadowRoot {})
  const request = vi.fn(({ url, success }) => {
    success({ statusCode: 200, data: url.endsWith('/parse') ? recipient : { customer: existing } })
  })
  vi.stubGlobal('uni', { request, getStorageSync: vi.fn(), setStorageSync: vi.fn(), showToast: vi.fn() })
  const pinia = createPinia()
  const session = useSessionStore(pinia)
  session.$patch({ token: 'employee', employeeID: 77, accountType: 'employee' })
  acceptRecipientConsent(session)
  const root: Node = { type: 'root', props: {}, children: [] }
  const props = reactive({ visible: true, token: session.token, customerId, context })
  const app = renderer.createApp({ setup: () => () => h(EmployeeCustomerEditor, { ...props }) })
  app.use(pinia)
  app.provide(ssrContextKey, { modules: new Set() })
  app.mount(root)
  onTestFinished(() => app.unmount())
  await settle()
  const field = (placeholder: string) => find(root, n => n.props.placeholder?.startsWith(placeholder))[0]
  const input = (placeholder: string, value: string) => field(placeholder).props['onUpdate:modelValue'](value)
  const choose = (index: number, value: number) => find(root, n => n.type === 'picker')[index].props.onChange({ detail: { value } })
  const tap = (name: string) => find(root, n => hasClass(n, name))[0].props.onTap()
  async function parse() {
    input('例', '测试收件信息')
    await nextTick()
    await tap('parse-button')
    await nextTick()
  }
  return { request, props, field, input, choose, parse, save: () => tap('save'), root }
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

it('uses the parsed recipient, exact WeChat source and current admin in the create request', async () => {
  const page = await mount()
  await page.parse()
  expect(page.request).toHaveBeenCalledTimes(1)
  expect(page.request).toHaveBeenCalledWith(expect.objectContaining({ method: 'POST', url: expect.stringMatching(/customer-recipient\/parse$/) }))
  await page.save()
  expect(page.request).toHaveBeenLastCalledWith(expect.objectContaining({
    method: 'POST', url: expect.stringMatching(/mini\/employee\/customers$/),
    data: expect.objectContaining({ name: '陈夏', contact: '陈夏', address: recipient.address, phone: recipient.phone,
      customer_type: 'retail', default_source_id: 8, responsible_employee_id: 77, default_order_type_id: 9 }),
  }))
})

it('follows a typed recipient until renamed and keeps all manual choices through re-parsing', async () => {
  const page = await mount()
  page.input('联系人', '李')
  await nextTick()
  expect(page.field('客户名称').value).toBe('李')
  page.input('联系人', ' 李秋 ')
  await nextTick()
  expect(page.field('客户名称').value).toBe('李秋')
  await page.parse()
  expect(page.field('客户名称').value).toBe('陈夏')
  page.input('客户名称', '李家')
  page.choose(1, 0)
  page.choose(3, 0)
  page.choose(0, 1)
  await nextTick()
  page.choose(0, 0)
  page.input('联系人', '林南')
  await nextTick()
  await page.parse()
  await page.save()
  expect(page.request).toHaveBeenLastCalledWith(expect.objectContaining({ method: 'POST',
    data: expect.objectContaining({ name: '李家', contact: '陈夏', default_source_id: 3, responsible_employee_id: 12 }) }))
  page.props.visible = false
  await nextTick()
  page.props.visible = true
  await nextTick()
  expect(page.field('客户名称').value).toBe('')
  await page.parse()
  expect(page.field('客户名称').value).toBe('陈夏')
  expect(text(page.root)).toContain('当前员工')
})

it('respects corrections entered while parsing and uses the final contact when the name is automatic', async () => {
  const page = await mount()
  for (const name of ['', '陈夏门店']) {
    let finish!: () => void
    page.request.mockImplementationOnce(({ success }) => {
      finish = () => success({ statusCode: 200, data: recipient })
    })
    const parsing = page.parse()
    await nextTick()
    if (name) page.input('客户名称', name)
    const contact = name ? '王元' : '周春'
    page.input('联系人', contact)
    finish()
    await parsing
    expect(page.field('联系人').value).toBe(contact)
    expect(page.field('客户名称').value).toBe(name || contact)
  }
})

it('applies defaults when switching into retail and lets the server assign sales ownership', async () => {
  const page = await mount({ ...options, is_admin: false, employees: [] })
  page.choose(0, 1)
  await page.parse()
  expect(page.field('客户名称').value).toBe('')
  expect(text(page.root)).toContain('微信小店')
  page.choose(0, 0)
  await nextTick()
  await page.save()
  expect(page.request).toHaveBeenCalledTimes(2)
  const payload = page.request.mock.calls[1][0].data
  expect(payload).toMatchObject({ name: '陈夏', contact: '陈夏', default_source_id: 8 })
  expect(payload).not.toHaveProperty('responsible_employee_id')
})

it('does not assign a different employee or a similarly named source when defaults are unavailable', async () => {
  const page = await mount({ ...options, sources: options.sources.slice(0, 1), employees: options.employees.slice(0, 1) })
  expect(text(page.root)).toContain('请选择来源')
  expect(text(page.root)).toContain('请选择负责人')
  await page.parse()
  await page.save()
  expect(page.request).toHaveBeenCalledTimes(1)
})

it('does not rename or reassign an existing retail customer when parsing a new address', async () => {
  const page = await mount(options, existing.id)
  await page.parse()
  await page.save()
  expect(page.request).toHaveBeenLastCalledWith(expect.objectContaining({ method: 'PUT',
    data: expect.objectContaining({ name: '老客户', contact: '陈夏', default_source_id: 3, responsible_employee_id: 12 }) }))
})
