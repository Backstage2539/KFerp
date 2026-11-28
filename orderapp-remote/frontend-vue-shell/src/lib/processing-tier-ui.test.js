import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
const view = (name) => readFileSync(new URL('../views/' + name + '.vue',import.meta.url),'utf8')
test('加工模板维护工序、计价单位与各档起点和单价',()=>{
 const src=view('OutsourceSettingsView')
 for(const field of ['rule.operation_id','rule.billing_unit','tier.min_quantity','tier.unit_price','rule.tiers']) assert.ok(src.includes(field),field)
})
test('客户配置读取并保存代加工价目绑定',()=>{
 const src=view('CustomerPortalSettingsView')
 for(const field of ['row.form.processing_price_template_id','processing_price_templates','代加工价目模板'])assert.ok(src.includes(field),field)
})
