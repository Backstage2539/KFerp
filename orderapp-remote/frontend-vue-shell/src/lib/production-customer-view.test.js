import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse, compileScript } from '@vue/compiler-sfc'
import { JSDOM } from 'jsdom'
import { productionPlanSelectable } from './produce-plan.js'

const dom = new JSDOM('<html><body></body></html>', { url: 'http://127.0.0.1/' })
for (const key of ['window', 'document', 'HTMLElement', 'Element', 'SVGElement', 'Node', 'Event', 'CustomEvent', 'history', 'location', 'sessionStorage']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')

const requests = []
globalThis.productionCustomerMocks = {
  apiGet: async (url) => {
    requests.push(new URL(url, window.location.origin))
    return { rows: [], products: [], tasks: [] }
  },
  apiSend() { throw new Error('Unexpected write') },
  fetchCurrentActor: async () => null,
  fetchRunningProduction: async customerID => {
    requests.push(new URL('/api/produce/running' + (customerID ? '?customer_id=' + customerID : ''), window.location.origin))
    return { rows: [] }
  },
  fetchProductionWorkstationOverview: async params => {
    requests.push(new URL('/api/production/workstation-overview?' + new URLSearchParams(params), window.location.origin))
    return { tasks: [] }
  },
}

async function component(name) {
  const file = new URL('../views/' + name + 'View.vue', import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'))
  let code = compileScript(descriptor, { id: 'customer-scope', inlineTemplate: true }).content
  code = code.replace(/import (\w+) from ['"][^'"]+\.vue['"]/g, 'const $1 = { render: () => null }')
  code = code.replace(/import (\{[^}]*\}) from ['"]\.\.\/api\/[^'"]+['"]/g, 'const $1 = globalThis.productionCustomerMocks')
  code = code.replace(/from (['"])([^'"]+)\1/g, (_, q, path) => 'from ' + JSON.stringify(path.startsWith('.') ? new URL(/\.[a-z]+$/.test(path) ? path : path + '.js', file).href : import.meta.resolve(path)))
  return (await import('data:text/javascript;base64,' + Buffer.from(code).toString('base64'))).default
}

for (const [name, paths] of Object.entries({
  ProduceRunning: ['/api/produce/running', '/api/stock/warehouses'],
  ProducePlan: ['/api/production-plans', '/api/produce/unproduced', '/api/stock/warehouses'],
  WorkOrders: ['/api/produce/work-orders'],
  JobCards: ['/api/produce/job-cards'],
  QualityInspections: ['/api/produce/quality-inspections', '/api/produce/work-orders'],
  ProductionCosts: ['/api/produce/costs', '/api/production-trace/analytics'],
  ProductionLogs: ['/api/produce/logs'],
  Workstation: ['/api/production/workstation-overview'],
})) {
  test(name + ' reads scoped data for customer and unscoped data in factory view', async () => {
    const View = await component(name)
    for (const customerContextId of [51, 0]) {
      requests.length = 0
      window.history.replaceState({}, '', '/')
      const el = document.createElement('div')
      const app = createApp(View, { customerContextId, viewParams: customerContextId ? { customer_id: '52' } : {}, embedded: true })
      app.mount(el)
      try {
        await new Promise(resolve => setImmediate(resolve))
        await nextTick()
        for (const path of paths) {
          const req = requests.find(url => url.pathname === path)
          assert.ok(req, 'request missing ' + path)
          assert.equal(req.searchParams.get('customer_id'), customerContextId ? '51' : null, path)
        }
      } finally {
        app.unmount()
      }
    }
  })
}

test('mixed plans cannot be accidentally submitted across customers', () => {
  assert.equal(productionPlanSelectable({ id: 1, status: 'draft', partial_view: true }), false)
  assert.equal(productionPlanSelectable({ id: 1, status: 'draft' }), true)
})
