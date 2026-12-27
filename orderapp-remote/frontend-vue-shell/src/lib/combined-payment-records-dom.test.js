import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/' })
for (const name of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event']) globalThis[name] = dom.window[name]
const { createApp, nextTick } = await import('vue')
function componentURL(file) {
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
  const source = compileScript(descriptor, { id: file.pathname, inlineTemplate: true }).content
    .replace(/from (['"])([^'"]+)\1/g, (_, quote, path) => {
      if (!path.startsWith('.')) return 'from ' + JSON.stringify(import.meta.resolve(path))
      const url = new URL(/\.[a-z]+$/.test(path) ? path : path + '.js', file)
      return 'from ' + JSON.stringify(path.endsWith('.vue') ? componentURL(url) : url.href)
    })
  return 'data:text/javascript;base64,' + Buffer.from(source).toString('base64')
}
const { default: Records } = await import(componentURL(new URL('../components/OrderCombinedPaymentRecords.vue', import.meta.url)))
const { default: Receipts } = await import(componentURL(new URL('../components/OrderReceipts.vue', import.meta.url)))
const response = (value, status = 200) => ({ ok: status < 400, status, json: async () => value })
async function flush() { for (let i = 0; i < 4; i++) { await nextTick(); await new Promise(resolve => setTimeout(resolve, 2)) } }
function openRecords() { document.querySelector('details').open = true }

test('订单打开记录后显示本单分配与整笔待分配金额', async () => {
  const original = globalThis.fetch, calls = []
  globalThis.fetch = async url => { calls.push(String(url)); return response({ payments: [{ batch_id: 17, created_at: '2026-10-30', payment_method: '微信', actor: '员工', actual_cents: 12000, due_cents: 10000, unallocated_cents: 2000, allocations: [{ order_id: 12, amount_cents: 4000 }] }] }) }
  const app = createApp(Records, { orderId: 12 })
  try {
    app.mount(document.querySelector('#app')); await flush(); assert.equal(calls.length, 0)
    openRecords(); await flush()
    assert.match(calls[0], /\/api\/orders\/12\/combined-payments$/)
    assert.match(document.body.textContent, /本次实际收款 ¥120\.00/)
    assert.match(document.body.textContent, /本订单分配 ¥40\.00.*超额待分配 ¥20\.00/)
    assert.match(document.body.textContent, /不自动抵扣其他订单/)
  } finally { app.unmount(); globalThis.fetch = original; document.body.innerHTML = '<div id="app"></div>' }
})

test('无权限的记录请求显示原因并可重试', async () => {
  const original = globalThis.fetch; let calls = 0
  globalThis.fetch = async () => ++calls === 1 ? response({ error: 'forbidden' }, 403) : response({ payments: [] })
  const app = createApp(Records, { orderId: 13 })
  try {
    app.mount(document.querySelector('#app')); openRecords(); await flush()
    assert.match(document.querySelector('[role="alert"]').textContent, /无权查看/)
    document.querySelector('button').click(); await flush()
    assert.match(document.body.textContent, /暂无合并收款记录/)
  } finally { app.unmount(); globalThis.fetch = original; document.body.innerHTML = '<div id="app"></div>' }
})

test('逐笔收款和合并收款分别打开本条记录的凭证，未关联时不显示查看入口', async t => {
  const original = globalThis.fetch
  t.after(() => { globalThis.fetch = original })
  window.HTMLDialogElement.prototype.showModal = function(){this.open=true}
  for (const [component, key] of [[Records, 'payments'], [Receipts, 'receipts']]) {
    const path = '/assets/sales_order_assets/payment_voucher/' + key + '.jpg'
    const calls = []
    globalThis.fetch = async url => {
      calls.push(new URL(url).pathname)
      if (calls.length === 1) return response({[key]: [
        {batch_id:1,receipt_id:1,payment_voucher_url:path},
        {batch_id:2,receipt_id:2},
      ]})
      return new Response('jpg',{headers:{'Content-Type':'image/jpeg'}})
    }
    const app = createApp(component, { orderId: 7 })
    try {
      app.mount('#app')
      openRecords()
      await flush()
      const buttons = document.querySelectorAll('article button')
      assert.equal(buttons.length,1)
      assert.equal(buttons[0].textContent,'查看收款凭证')
      assert.equal(calls.length,1)
      buttons[0].click()
      await flush()
      assert.equal(calls[1],path)
      assert.match(document.querySelector('dialog[open] img').src,/^blob:/)
    } finally { app.unmount() }
  }
})
