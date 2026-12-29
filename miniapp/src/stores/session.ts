import { clearGreenPhotoFiles } from '../utils/greenPhotoFiles'
import { clearHomeOrderEntry } from '../utils/homeOrderHandoff'
import { employeeEntryCache } from '../utils/employeeEntryCache'
import { currentLoginConsent, loginAccount, loginPolicyVersion, type LoginConsent } from '../utils/loginConsent'
import type { RegistrationProfile } from '../api/registration'
import { markPreviewToken, unmarkPreviewToken } from '../api/client'
import { defineStore } from 'pinia'
import { useCustomerOrderDraftStore } from './customerOrderDraft'
import { useInventoryShipPrefillStore } from './inventoryShipPrefill'
import { useProcessingProductStartStore } from './processingProductStart'
import type { CustomerBinding, MiniappEntryMode, MeResponse, LoginResponse } from '../api/customerPortal'
import {
  configuredMiniappEnvironment,
  miniappStorageKey,
  type MiniappBuildEnvironment,
} from '../config/environment'
import type { Capability } from '../utils/capabilities'
import { defaultMiniappThemeKey, normalizeMiniappThemeKey, type MiniappThemeKey } from '../utils/themes'

function clearDelegatedWork() {
  useCustomerOrderDraftStore().$reset()
  useInventoryShipPrefillStore().clear()
  useProcessingProductStartStore().clear()
}

const legacyTokenKey = 'kferp.mini.token'

export function miniappTokenStorageKey(environment?: MiniappBuildEnvironment): string {
  if (environment) return `kferp.mini.${environment}.token`
  return miniappStorageKey('token', configuredMiniappEnvironment())
}

export function storedLoginSession(): { token: string; consent: LoginConsent | null } {
  const record = uni.getStorageSync(miniappTokenStorageKey())
  if (uni.getStorageSync(legacyTokenKey)) uni.removeStorageSync(legacyTokenKey)
  if (currentLoginConsent(record?.consent) && typeof record.token === 'string') {
    return { token: record.token, consent: record.consent }
  }
  if (record) uni.removeStorageSync(miniappTokenStorageKey())
  return { token: '', consent: null }
}

export const useSessionStore = defineStore('session', {
  state: () => ({
    ...storedLoginSession(),
    previewEmployeeToken: '',
    actingEmployeeID: 0,
    autoRestoreBlocked: !!uni.getStorageSync(miniappStorageKey('signed-out', configuredMiniappEnvironment())),
 registration: null as RegistrationProfile|null,
 registrationComplete:false,
 registrationKnown:!!uni.getStorageSync(miniappStorageKey('registered',configuredMiniappEnvironment())),
    miniUserID: 0,
    currentCustomerID: 0,
    currentCustomerName: '',
    themeKey: defaultMiniappThemeKey as MiniappThemeKey,
    entryMode: 'services' as MiniappEntryMode,
    bindings: [] as CustomerBinding[],
    capabilities: [] as Capability[],
    hasProcessingHistory: false,
    hasBoundPriceTable: undefined as boolean | undefined,
    fulfillmentModes: [] as ('stock' | 'on_demand')[],
    accountType: '' as string,
    employeeID: 0,
    employeeName: '',
    roles: [] as string[],
    permissions: [] as string[],
  }),
  getters: {
    isCustomerPreview: (state) => !!state.previewEmployeeToken,
    isReadOnlyPreview: (state) => !!state.previewEmployeeToken && !state.actingEmployeeID,
  },
  actions: {
    acceptLogin(response: LoginResponse) {
      const account = loginAccount(response)
      if (!account || !response.token) throw new Error('无法确认登录身份，请重新登录')
      const consent = { account, version: loginPolicyVersion, acceptedAt: Date.now() }
      this.setToken(response.token, consent)
      this.applyContext(response)
    },
    setToken(token: string, accepted?: LoginConsent) {
      if (token !== this.token) {
        employeeEntryCache.clear()
        clearHomeOrderEntry()
      }
      const consent = accepted ?? this.consent
      uni.setStorageSync(miniappTokenStorageKey(), { token, consent })
      this.consent = consent
      this.resetCustomerPreview()
      this.token = token
      this.autoRestoreBlocked = false
      uni.removeStorageSync(miniappStorageKey('signed-out', configuredMiniappEnvironment()))
    },
    resetCustomerPreview() {
      if (this.actingEmployeeID) clearDelegatedWork()
      if (this.previewEmployeeToken) unmarkPreviewToken(this.token)
      this.actingEmployeeID = 0
      this.previewEmployeeToken = ''
    },
    beginCustomerPreview(token: string, context: Omit<MeResponse, 'current_customer_name'> & {current_customer_name?: string}, actForCustomer = false) {
      const allowed = actForCustomer
        ? context.can_act_for_customer === true && this.employeeID > 0 && context.acting_employee_id === this.employeeID
        : !context.can_act_for_customer && this.roles.includes('admin')
      if (!allowed || this.accountType !== 'employee' || !this.token || !token || token === this.token || context.account_type !== 'preview' || !(context.current_customer_id > 0)) {
        throw new Error('无法确认代客权限，请重新选择客户')
      }
      employeeEntryCache.clear()
      clearHomeOrderEntry()
      this.registration = null
      this.registrationComplete = false
      this.previewEmployeeToken = this.token
      this.token = token
      if (actForCustomer) {
        clearDelegatedWork()
        this.actingEmployeeID = this.employeeID
      } else {
        markPreviewToken(token)
      }
      this.applyContext(context)
    },
    endCustomerPreview() {
      if (!this.previewEmployeeToken) return
      const employeeToken = this.previewEmployeeToken
      this.resetCustomerPreview()
      this.clearSession(true)
      this.setToken(employeeToken)
    },
    logout() {
      this.resetCustomerPreview()
      this.consent = null
      this.autoRestoreBlocked = true
      uni.setStorageSync(miniappStorageKey('signed-out', configuredMiniappEnvironment()), true)
      this.clearSession(true)
    },
    clearSession(preserveRegistrationHint = false) {
      clearGreenPhotoFiles()
      employeeEntryCache.clear()
      clearHomeOrderEntry()
      if (this.previewEmployeeToken) {
        this.endCustomerPreview()
        return
      }
      this.token = ''
      this.registration = null
      this.registrationComplete = false
      if (!preserveRegistrationHint) {
        this.registrationKnown = false
        uni.removeStorageSync(miniappStorageKey('registered', configuredMiniappEnvironment()))
      }
      this.miniUserID = 0
      this.currentCustomerID = 0
      this.currentCustomerName = ''
      this.themeKey = defaultMiniappThemeKey
      this.entryMode = 'services'
      this.bindings = []
      this.capabilities = []
      this.hasProcessingHistory = false
      this.hasBoundPriceTable = undefined
      this.fulfillmentModes = []
      this.accountType = ''
      this.employeeID = 0
      this.employeeName = ''
      this.roles = []
      this.permissions = []
      if (!preserveRegistrationHint) this.consent = null
      if (this.consent) uni.setStorageSync(miniappTokenStorageKey(), { token: '', consent: { ...this.consent } })
      else uni.removeStorageSync(miniappTokenStorageKey())
    },
    applyContext(context: {
 registration_complete?:boolean
 registration?:RegistrationProfile
      mini_user_id: number
      current_customer_id: number
      current_customer_name?: string
      theme_key?: string
      miniapp_entry_mode?: string
      bindings: CustomerBinding[]
      capabilities: Capability[]
      has_processing_history?: boolean
      has_bound_price_table?: boolean
      fulfillment_modes?: ('stock' | 'on_demand')[]
      account_type?: string
      can_act_for_customer?: boolean
      acting_employee_id?: number
      employee_id?: number
      employee_name?: string
      roles?: string[]
      permissions?: string[]
    }) {
      if (!this.isCustomerPreview && context.account_type === 'preview') {
        throw new Error('已退出当前客户，请重新选择客户')
      }
      if (this.isCustomerPreview && this.accountType === 'preview' && (
        context.account_type !== 'preview' || context.current_customer_id !== this.currentCustomerID ||
        (context.can_act_for_customer === true) !== !!this.actingEmployeeID ||
        (this.actingEmployeeID && context.acting_employee_id !== this.actingEmployeeID)
      )) {
        this.endCustomerPreview()
        throw new Error('客户或代客权限已变化，请重新选择客户')
      }
      if (this.employeeID && (this.employeeID !== context.employee_id || !context.permissions?.includes('green_batches.write'))) {
        clearGreenPhotoFiles()
      }
      if(!this.isCustomerPreview && context.registration_complete!==undefined){this.registrationComplete=context.registration_complete;this.registration=context.registration||null;this.registrationKnown=context.registration_complete;uni.setStorageSync(miniappStorageKey('registered',configuredMiniappEnvironment()),context.registration_complete)}
      // Partial service-page updates have no binding field. Never reuse another customer's hint.
      if (context.has_bound_price_table !== undefined || context.current_customer_id !== this.currentCustomerID) {
        this.hasBoundPriceTable = context.has_bound_price_table
      }
      if (context.fulfillment_modes !== undefined) this.fulfillmentModes = context.fulfillment_modes
      else if (this.currentCustomerID !== context.current_customer_id) this.fulfillmentModes = []
 this.miniUserID = context.mini_user_id
      this.currentCustomerID = context.current_customer_id
      this.currentCustomerName = context.current_customer_name || ''
      this.bindings = context.bindings || []
      this.capabilities = context.capabilities || []
      this.hasProcessingHistory = Boolean(context.has_processing_history)
      this.themeKey = normalizeMiniappThemeKey(context.theme_key)
      this.entryMode = context.miniapp_entry_mode === 'mall' ? 'mall' : 'services'
      this.accountType = context.account_type || 'customer'
      this.employeeID = context.employee_id || 0
      this.employeeName = context.employee_name || ''
      this.roles = context.roles || []
      this.permissions = context.permissions || []
    },
  },
})
