import assert from 'node:assert/strict'
import test from 'node:test'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'
import { parseRecentCustomerIDs, recentCustomerKey } from './workspace-mode.js'

test('最近选择只保留有效客户 ID，管理员、员工和外部账号互不共用', () => {
  assert.deepEqual(parseRecentCustomerIDs('{'), [])
  assert.deepEqual(parseRecentCustomerIDs('{}'), [])
  assert.deepEqual(parseRecentCustomerIDs('[4, 2, 4, -2, 0, null, 1.5, "5"]'), [4, 2])
  assert.notEqual(recentCustomerKey({ basic_auth_admin: true }), recentCustomerKey({ employee_id: 10 }))
  assert.equal(recentCustomerKey({ employee_id: 10, account_type: 'channel_customer' }), '')
  assert.equal(recentCustomerKey({}), '')
})

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/vue-shell?view_context=customer' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'MouseEvent', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const { default: Shell } = await import(componentURL('../App.vue', {
  './components/SearchableSelect.vue': componentURL('../components/SearchableSelect.vue'),
  './api/message-center.js': 'data:text/javascript,export const fetchERPNotifications=null,fetchScopedERPNotifications=null,markNotificationRead=null',
  './lib/table-auto-pagination.js': 'data:text/javascript,export function installTableAutoPagination() {}',
}))
const flush = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const options = () => [...document.querySelectorAll('.workspace-customer [role=option]')]
const names = () => options().map(option => option.textContent)
async function openList() {
  document.querySelector('.workspace-customer .select-toggle').click()
  await flush()
}
async function search(query) {
  const input = document.querySelector('.workspace-customer input')
  input.value = query
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}
async function choose(index) {
  options()[index].dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await nextTick()
}

test('顶部选择客户按当前员工最近确认的选择排序，先排全部分页再搜索和截取', async t => {
  let employee = 10
  let enabled = true
  const rows = Array.from({ length: 200 }, (_, i) => ({ id: i + 1, name: '客户' + (i + 1) }))
  const sameName = [{ id: 201, name: '同名', contact: '甲' }, { id: 202, name: '同名', contact: '乙' }]
  window.localStorage.setItem('auth_token', 'test')
  window.fetch = t.mock.method(globalThis, 'fetch', async url => {
    const { pathname, searchParams } = new URL(url)
    if (pathname.endsWith('/auth/me')) return Response.json({ employee_id: employee, name: '员工' })
    if (pathname.endsWith('/customers')) return Response.json(searchParams.get('offset') === '0'
      ? { rows, has_next: true }
      : { rows: [sameName[0], { ...sameName[1], active: enabled }] })
    return Response.json({})
  })
  let app
  async function mount() {
    app?.unmount()
    app = createApp(Shell)
    app.mount('#app')
    await flush()
    await openList()
  }
  t.after(() => { app?.unmount(); dom.window.close() })
  await mount()
  assert.equal(options().length, 80)
  await search('同')
  assert.deepEqual(names(), ['同名甲', '同名乙'])
  await choose(1)
  await openList()
  assert.deepEqual(names().slice(0, 3), ['同名乙', '客户1', '客户2'])
  await search('甲')
  await choose(0)
  await openList()
  await search('同')
  assert.deepEqual(names(), ['同名甲', '同名乙'])
  await choose(1)
  await openList()
  assert.deepEqual(names().slice(0, 4), ['同名乙', '同名甲', '客户1', '客户2'])
  window.addEventListener('kferp:before-navigate', event => event.preventDefault(), { once: true })
  await choose(3)
  await mount()
  assert.deepEqual(names().slice(0, 4), ['同名乙', '同名甲', '客户1', '客户2'])
  const key = recentCustomerKey({ employee_id: employee })
  assert.equal(window.localStorage.getItem(key), '[202,201]')
  window.localStorage.setItem(key, '[201,202]')
  window.dispatchEvent(new window.StorageEvent('storage', { key, newValue: '[201,202]' }))
  await nextTick()
  assert.deepEqual(names().slice(0, 2), ['同名甲', '同名乙'])
  employee = 11
  await mount()
  assert.deepEqual(names().slice(0, 2), ['客户1', '客户2'])
  employee = 10
  enabled = false
  await mount()
  assert.deepEqual(names().slice(0, 3), ['同名甲', '客户1', '客户2'])
  await search('同')
  assert.deepEqual(names(), ['同名甲'])
})
