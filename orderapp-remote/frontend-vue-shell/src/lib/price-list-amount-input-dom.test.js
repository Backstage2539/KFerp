import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { compile } from '@vue/compiler-dom'
import { compileScript, parse } from '@vue/compiler-sfc'
import { JSDOM } from 'jsdom'

const dom = new JSDOM('<div id="app"></div>')
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'KeyboardEvent']) globalThis[key] = dom.window[key]
const Vue = await import('vue')
const view = readFileSync(new URL('../views/CostingView.vue', import.meta.url), 'utf8')
const components = {}
if (view.includes('<PriceListAmountInput')) {
  const file = new URL('../components/PriceListAmountInput.vue', import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file.pathname })
  const script = compileScript(descriptor, { id: 'price-input', inlineTemplate: true })
  const code = script.content.replace(/from ['"]vue['"]/g, 'from "' + import.meta.resolve('vue') + '"')
  components.PriceListAmountInput = (await import('data:text/javascript;base64,' + Buffer.from(code).toString('base64'))).default
}

for (const setter of ['setPriceListProductFixedPrice', 'setPriceListProductTierFixedPrice', 'setPriceListFlatRowPrice', 'setGreenBeanTierPrice']) {
  test(setter + ' updates the table once per edit and commits before publishing', async () => {
    const index = view.indexOf('="' + setter + '(')
    assert.ok(index > 0)
    const field = view.slice(view.lastIndexOf('<', index), view.indexOf('/>', index) + 2)
    const render = new Function('Vue', compile(field + '<button @click="publish">发布</button>', {
      mode: 'function', prefixIdentifiers: true,
    }).code)(Vue)
    const row = Vue.reactive({ final_unit_price: 10 })
    const getPrice = () => row.final_unit_price
    const commits = []
    let published
    const app = Vue.createApp({ components, render, setup: () => ({
      row, spec: {}, tier: {}, priceListSkuID: () => 8, priceListFlatRowHasLegacyUnitMismatch: () => false,
      priceListProductFixedPrice: getPrice, priceListProductTierFixedPrice: getPrice, greenTierPriceValue: getPrice,
      [setter](...args) { commits.push(args.at(-1)); row.final_unit_price = Number(args.at(-1)) },
      publish() { published = getPrice() },
    }) })
    try {
      app.mount('#app')
      const input = document.querySelector('input')
      const type = value => {
        input.value = value
        input.dispatchEvent(new Event('input', { bubbles: true }))
      }
      input.focus()
      for (const value of ['1', '12', '123', '123.4', '123.45']) {
        type(value)
        await Vue.nextTick()
      }
      assert.deepEqual(commits, [])
      row.final_unit_price = 11 // an earlier price trial resolves while editing
      await Vue.nextTick()
      assert.equal(input.value, '123.45')
      const button = document.querySelector('button')
      button.focus()
      button.click()
      assert.equal(published, 123.45)
      assert.deepEqual(commits, ['123.45'])
      await Vue.nextTick()

      input.focus()
      type('98')
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      input.dispatchEvent(new Event('change', { bubbles: true }))
      input.blur()
      assert.deepEqual(commits, ['123.45', '98'])
      await Vue.nextTick()

      input.focus()
      type('')
      input.dispatchEvent(new Event('change', { bubbles: true }))
      assert.deepEqual(commits, ['123.45', '98', ''])
      input.blur()
      await Vue.nextTick()
      assert.equal(input.value, '0')
      assert.equal(commits.length, 3)
    } finally { app.unmount() }
  })
}
