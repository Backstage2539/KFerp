import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import { parse, compileScript } from '@vue/compiler-sfc'

const { window } = new JSDOM('<div id="app"></div>', { url: 'https://example.test/app/vue-shell?view=productionFlow' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event']) globalThis[key] = window[key]
window.HTMLDialogElement.prototype.showModal = function () { this.open = true }
const { createApp, nextTick } = await import('vue')

async function loadComponent(name) {
  const file = new URL('../components/' + name + '.vue', import.meta.url)
  const { descriptor } = parse(fs.readFileSync(file, 'utf8'), { filename: file.pathname })
  let source = compileScript(descriptor, { id: name, inlineTemplate: true }).content
  for (const [statement, path] of source.matchAll(/from ['"]([^'"]+)['"]/g)) {
    const url = path.endsWith('.vue') ? await loadComponent(path.split('/').at(-1).slice(0, -4)) :
      path.startsWith('.') ? new URL(path.endsWith('.js') ? path : path + '.js', file).href : import.meta.resolve(path)
    source = source.replace(statement, 'from ' + JSON.stringify(url))
  }
  return 'data:text/javascript;base64,' + Buffer.from(source).toString('base64')
}
const request = { request_id: 3, request_no: 'PJ-3', customer_id: 251, customer_name: '达雅', product_name: '盒装挂耳', unit: '盒', pending_qty: 200 }
const response = (body, status = 200) => ({ ok: status === 200, status, json: async () => body })
const button = text => [...document.querySelectorAll('button')].find(el => el.textContent.trim() === text)
async function flush() { await new Promise(resolve => setImmediate(resolve)); await nextTick() }

async function mount(t, handler) {
  const component = (await import(await loadComponent('ProductionProcessingReview'))).default
  const calls = [], arranged = []
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const { pathname, search } = new URL(url)
    calls.push({ path: pathname + search, method: options.method, body: JSON.parse(options.body) })
    return handler(pathname, calls.length)
  })
  const app = createApp(component, { request, customerContextId: 251, onArranged: row => arranged.push(row) })
  app.mount('#app')
  t.after(() => app.unmount())
  await flush()
  return { calls, arranged }
}

test('shortage shows current BOM without arranging and partial recheck enforces quantity and idempotency', async t => {
  const { calls, arranged } = await mount(t, (path, attempt) => {
    if (path.endsWith('/preview')) return response({ can_submit: true, processing_plan: {
      revision: 'r' + attempt, unit: '盒', target_qty: attempt === 1 ? 200 : 150, ready_qty: attempt === 1 ? 0 : 80,
      nodes: [{ name: '挂耳盒', shortage: attempt === 1 ? 200 : 70, unit: '盒' }],
    } })
    if (attempt === 3) throw new Error('连接中断')
    return response({ id: 3, request_no: 'PJ-3' })
  })
  assert.deepEqual(calls, [{ path: '/app/api/production/processing-requests/3/preview?customer_id=251', method: 'POST', body: {} }])
  assert.match(document.body.textContent, /PJ-3.*挂耳盒.*缺 200 盒.*暂不能安排/s)
  assert.equal(button('确认安排'), undefined)
  assert.match(document.querySelector('.review-shortages').textContent, /挂耳盒.*缺 200 盒/)
  button('重新核料').click()
  await flush()
  const input = document.querySelector('input[type=number]')
  assert.match(document.querySelector('dialog header').textContent, /待安排 150 盒/)
  assert.equal(input.value, '80')
  for (const qty of ['81', '0', '1.5', '42']) {
    input.value = qty
    input.dispatchEvent(new Event('input'))
    await nextTick()
    assert.equal(button('确认安排').disabled, qty !== '42')
  }
  button('确认安排').click()
  button('确认安排').click()
  await flush()
  assert.equal(calls.length, 3)
  assert.equal(calls[2].path, '/app/api/production/processing-requests/3/arrange?customer_id=251')
  assert.ok(calls[2].body.idempotency_key)
  assert.deepEqual(calls[2].body, { qty: 42, plan_revision: 'r2', idempotency_key: calls[2].body.idempotency_key })
  assert.equal(arranged.length, 0)
  button('确认安排').click()
  await flush()
  assert.deepEqual(calls[3], calls[2])
  assert.deepEqual(arranged, [{ id: 3, request_no: 'PJ-3' }])
})

test('fixed orders list all lines, use the full batch and invalidate stale previews on conflict', async t => {
  const { calls, arranged } = await mount(t, path => path.endsWith('/preview') ? response({
    processing_plan: { revision: 'fixed', unit: '批', target_qty: 1, ready_qty: 1, fixed_batch: true },
    items: [{ product_name: '烘焙豆', qty: 10, inventory_unit: 'kg' }, { product_name: '咖啡粉', qty: 3, inventory_unit: 'kg' }],
    can_submit: true,
  }) : response({ error: '物料已变化' }, 409))
  assert.match(document.querySelector('dialog header').textContent, /待安排 1 批/)
  assert.match(document.body.textContent, /烘焙豆.*10 kg.*咖啡粉.*3 kg/s)
  assert.equal(document.querySelector('input[type=number]'), null)
  button('确认安排').click()
  await flush()
  assert.equal(calls[1].body.qty, 1)
  assert.equal(arranged.length, 0)
  assert.match(document.body.textContent, /物料已变化/)
  assert.equal(button('确认安排'), undefined)
  assert.ok(button('重新核料'))
})
