import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse } from '@vue/compiler-sfc'
import { compile } from '@vue/compiler-dom'
import * as Vue from 'vue'
import { renderToString } from 'vue/server-renderer'

test('登记包裹分别展示商品名称和所选规格', async () => {
  const source = readFileSync(new URL('../components/ProcessingParcelShipment.vue', import.meta.url), 'utf8')
  const { descriptor } = parse(source)
  const render = new Function('Vue', compile(descriptor.template.content, { prefixIdentifiers: true }).code)(Vue)
  const rows = [{ order_item_id: 5, name: '测试挂耳 A', spec: '挂耳 A', unit: '袋' }]
  const html = await renderToString(Vue.createSSRApp({
    render,
    setup: () => ({ order: {}, rows, qty: {}, carriers: [], carrier: 0, tracking: '', busy: false, valid: false, message: '', ship() {} })
  }))
  assert.match(html.replace(/<[^>]*>/g, ''), /测试挂耳 A\s*·\s*规格\s*挂耳 A\s*·\s*本次实发/)
})
