import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { miniappTokenStorageKey, useSessionStore } from './session'

const employee = { mini_user_id: 9, current_customer_id: 0, bindings: [], capabilities: [], account_type: 'employee', employee_id: 5, employee_name: '管理员', roles: ['admin'], permissions: ['orders.read'] }
const customer = { mini_user_id: 0, current_customer_id: 74, current_customer_name: '客户甲', bindings: [], capabilities: [], account_type: 'preview', employee_id: 5, roles: ['admin'], permissions: [] }
let storage: Map<string, unknown>
beforeEach(() => {
  vi.stubEnv('VITE_KFERP_ENVIRONMENT', 'development')
  vi.stubEnv('VITE_KFERP_API_BASE', 'https://dev.qacoohee.com/app')
  storage = new Map()
  vi.stubGlobal('uni', { getStorageSync: (key: string) => storage.get(key), setStorageSync: (key: string, value: unknown) => storage.set(key, value), removeStorageSync: (key: string) => storage.delete(key) })
  setActivePinia(createPinia())
})
describe('administrator customer preview', () => {
  it('keeps the employee credential in storage and restores it on exit', () => {
    const session = useSessionStore()
    session.acceptLogin({ ...employee, token: 'employee-token' })
    session.beginCustomerPreview('preview-token', customer)
    expect(session.token).toBe('preview-token')
    expect(session.isCustomerPreview).toBe(true)
    expect(storage.get(miniappTokenStorageKey())).toMatchObject({token:'employee-token',consent:{account:'employee-5'}})
    session.endCustomerPreview()
    expect(session.token).toBe('employee-token')
    expect(session.isCustomerPreview).toBe(false)
    expect(session.currentCustomerID).toBe(0)
    expect(storage.get(miniappTokenStorageKey())).toMatchObject({token:'employee-token',consent:{account:'employee-5'}})
  })
  it('restores the employee session after preview authentication expires', () => {
    const session = useSessionStore()
    session.acceptLogin({ ...employee, token: 'employee-token' })
    session.beginCustomerPreview('preview-token', customer)
    session.clearSession()
    expect(session.token).toBe('employee-token')
    expect(session.isCustomerPreview).toBe(false)
    expect(storage.get(miniappTokenStorageKey())).toMatchObject({token:'employee-token',consent:{account:'employee-5'}})
  })
  it('does not persist a preview across a full restart', () => {
    const session = useSessionStore()
    session.acceptLogin({ ...employee, token: 'employee-token' })
    session.beginCustomerPreview('preview-token', customer)
    setActivePinia(createPinia())
    const reopened = useSessionStore()
    expect(reopened.token).toBe('employee-token')
    expect(reopened.isCustomerPreview).toBe(false)
  })
  it('honors explicit logout even during preview', () => {
    const session = useSessionStore()
    session.acceptLogin({ ...employee, token: 'employee-token' })
    session.beginCustomerPreview('preview-token', customer)
    session.logout()
    expect(session.token).toBe('')
    expect(session.autoRestoreBlocked).toBe(true)
    expect(storage.get(miniappTokenStorageKey())).toBeUndefined()
  })
  it('refuses preview for non-admin or an invalid preview context', () => {
    const session = useSessionStore()
    session.setToken('employee-token')
    session.applyContext({ ...employee, roles: ['sales'] })
    expect(typeof session.beginCustomerPreview).toBe('function')
    expect(() => session.beginCustomerPreview('preview-token', customer)).toThrow()
    session.applyContext(employee)
    expect(() => session.beginCustomerPreview('preview-token', { ...customer, account_type: 'customer' })).toThrow()
    expect(session.token).toBe('employee-token')
  })
})

it('uses the acting employee and customer for consent, allows business writes, and clears temporary drafts on exit', async () => {
  const { useCustomerOrderDraftStore } = await import('./customerOrderDraft')
  const { consentScope } = await import('../utils/recipientConsent')
  const { miniRequest } = await import('../api/client')
  const drafts = useCustomerOrderDraftStore()
  const session = useSessionStore()
  session.acceptLogin({ ...employee, token: 'employee-token', roles: ['sales'] })
  const delegated = { ...customer, employee_id: 0, roles: [], can_act_for_customer: true, acting_employee_id: 5 }
  drafts.stageRecipient(74, 'direct_ship', { recipient_name: '前一位用户', phone: '1', detail_address: '测试' })
  session.beginCustomerPreview('delegated-token', delegated, true)
  expect(drafts.recipientHandoff).toBeNull()
  expect(session.isReadOnlyPreview).toBe(false)
  expect(consentScope(session)).toContain('preview.employee-5.74')
  expect(storage.get(miniappTokenStorageKey())).toMatchObject({ token: 'employee-token' })
  const request = vi.fn(options => options.success({ statusCode: 200, data: {} }))
  uni.request = request
  await miniRequest('/api/mini/recipient-addresses', { token: session.token, method: 'POST' })
  expect(request).toHaveBeenCalledWith(expect.objectContaining({ header: expect.objectContaining({ Authorization: 'Bearer delegated-token' }) }))
  drafts.stageRecipient(74, 'direct_ship', { recipient_name: '本次代客', phone: '2', detail_address: '测试' })
  session.endCustomerPreview()
  expect(session.token).toBe('employee-token')
  expect(session.actingEmployeeID).toBe(0)
  expect(drafts.recipientHandoff).toBeNull()
})

it('fails closed on unrequested delegation, actor mismatch, or customer change', () => {
  const session = useSessionStore()
  session.acceptLogin({ ...employee, token: 'employee-token' })
  const delegated = { ...customer, can_act_for_customer: true, acting_employee_id: 5 }
  expect(() => session.beginCustomerPreview('bad-token', delegated)).toThrow()
  expect(() => session.beginCustomerPreview('bad-token', { ...delegated, acting_employee_id: 7 }, true)).toThrow()
  expect(() => session.beginCustomerPreview('bad-token', customer, true)).toThrow()
  expect(session.token).toBe('employee-token')
  session.beginCustomerPreview('delegated-token', delegated, true)
  expect(() => session.applyContext({ ...delegated, current_customer_id: 75 })).toThrow()
  expect(session.currentCustomerID).not.toBe(75)
})

it('does not restore the old delegated context on a late response after exit', () => {
  const session = useSessionStore()
  session.acceptLogin({ ...employee, token: 'employee-token' })
  const delegated = { ...customer, can_act_for_customer: true, acting_employee_id: 5 }
  session.beginCustomerPreview('delegated-token', delegated, true)
  session.endCustomerPreview()
  session.applyContext(employee)
  expect(() => session.applyContext(delegated)).toThrow()
  expect(session.accountType).toBe('employee')
  expect(session.currentCustomerID).toBe(0)
})
