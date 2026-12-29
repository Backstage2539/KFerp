import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import { componentURL } from './test-component-url.js'

const dom = new JSDOM('<div id="app"></div>', { url: 'http://localhost/app/' })
for (const key of ['window', 'document', 'Node', 'Element', 'HTMLElement', 'SVGElement', 'Event', 'CustomEvent']) globalThis[key] = dom.window[key]
const { createApp, nextTick } = await import('vue')
const BomView = (await import(componentURL('../views/BomView.vue', {
  '../components/BomVariantMoveButtons.vue': componentURL('../components/BomVariantMoveButtons.vue'),
}))).default
const flush = async () => { await nextTick(); await new Promise(resolve => setImmediate(resolve)); await nextTick() }
const panel = () => document.querySelector('.bom-spec-group-panel')
const tabs = () => [...panel().querySelectorAll('.bom-variant-tabs .secondary')]
const removeButtons = () => [...panel().querySelectorAll('.bom-variant-tabs button[aria-label^="删除规格"]')]
const moves = direction => [...panel().querySelectorAll('button[aria-label^="' + direction + '移规格"]')]
const nameInput = () => panel().querySelector('.bom-spec-identity-form input:not([disabled])')
const button = label => [...document.querySelectorAll('button')].find(el => el.textContent.trim() === label)

async function mount(t, status = 'draft') {
  const writes = []
  const bom = { id: 11, name: '烘焙豆', output_type: 'product', output_product_id: 7, specification_mode: 'spec_group' }
  let variants = ['100g', '227g', '500g'].map((name, i) => ({
    name, inventory_unit: '袋', spec_key: 'spec-' + (i + 1), is_default: i === 0,
    bom_variant_id: 10 + i, bom_spec_id: 20 + i, barcode: 'BAR-' + i, sort_order: (i + 1) * 10,
    items: [{ component_type: 'material', material_id: 30 + i, consume_unit: 'kg', qty_per_unit: 1 }],
  }))
  const previous = globalThis.fetch
  globalThis.fetch = async (url, init) => {
    const path = new URL(url, window.location.href).pathname
    let data = []
    if (path.endsWith('/production-boms')) data = [bom]
    if (path.endsWith('/production-boms/11')) data = { ...bom, versions: [{ id: 103, status, version_no: 'V001' }], variants: structuredClone(variants) }
    if (init.method && init.method !== 'GET') {
      const body = JSON.parse(init.body)
      writes.push({ method: init.method, path, body })
      variants = structuredClone(body.variants).sort((a, b) => a.sort_order - b.sort_order)
        .map((row, index) => ({ ...row, bom_variant_id: 100 + index }))
      data = bom
    }
    return { ok: true, status: 200, json: async () => data }
  }
  const app = createApp(BomView, { viewParams: { production_bom_id: 11 } })
  t.after(() => { app.unmount(); globalThis.fetch = previous; window.localStorage.clear() })
  app.mount(document.querySelector('#app'))
  await flush()
  assert.equal(tabs().length, 3)
  return writes
}

test('删除未选中的默认规格时保留当前编辑，保存仅提交剩余规格及原条码、顺序和配方', async t => {
  const writes = await mount(t)
  tabs()[2].click()
  await flush()
  const input = nameInput()
  input.value = '500g 大袋'
  input.dispatchEvent(new Event('input'))
  await flush()
  assert.equal(removeButtons().length, 3)
  assert.match(removeButtons()[0].ariaLabel, /100g/)
  removeButtons()[0].click()
  await flush()
  assert.equal(tabs().length, 2)
  assert.match(tabs()[0].textContent, /227g.*默认/)
  assert.equal(nameInput().value, '500g 大袋')
  assert.deepEqual(writes, [])
  button('保存 BOM 草稿').click()
  await flush()
  assert.equal(writes.length, 1)
  const [{ method, path, body }] = writes
  assert.equal(method, 'PUT')
  assert.match(path, /\/production-boms\/11\/draft-workspace$/)
  assert.equal(body.version_id, 103)
  assert.deepEqual(body.variants.map(v => [v.bom_spec_id, v.name, v.is_default, v.barcode, v.sort_order, v.items[0].material_id]), [
    [21, '227g', true, 'BAR-1', 20, 31],
    [22, '500g 大袋', false, 'BAR-2', 30, 32],
  ])
})

test('删除当前规格后选择相邻项，删除临时规格只影响对应标签，最后一个规格不可删除', async t => {
  const writes = await mount(t)
  tabs()[2].click()
  await flush()
  removeButtons()[2].click()
  await flush()
  assert.equal(nameInput().value, '227g')
  for (const name of ['小袋', '大袋']) {
    button('添加规格').click()
    await flush()
    nameInput().value = name
    nameInput().dispatchEvent(new Event('input'))
    await flush()
  }
  removeButtons()[2].click()
  await flush()
  assert.equal(nameInput().value, '大袋')
  assert.equal(tabs().length, 3)
  removeButtons()[2].click()
  await flush()
  removeButtons()[1].click()
  await flush()
  assert.equal(tabs().length, 1)
  assert.match(tabs()[0].textContent, /100g.*默认/)
  assert.equal(removeButtons()[0].disabled, true)
  assert.equal(moves('上')[0].disabled, true)
  assert.equal(moves('下')[0].disabled, true)
  assert.deepEqual(writes, [])
})

test('移除末尾规格后再添加，保存时不复用刚移除的规格键，新规格排在已有规格之后', async t => {
  const writes = await mount(t)
  removeButtons()[2].click()
  await flush()
  button('添加规格').click()
  await flush()
  nameInput().value = '一公斤'
  nameInput().dispatchEvent(new Event('input'))
  await flush()
  button('保存 BOM 草稿').click()
  await flush()
  const { variants } = writes[0].body
  assert.deepEqual(variants.map(v => v.spec_key), ['spec-1', 'spec-2', 'spec-4'])
  assert.deepEqual(variants.map(v => v.sort_order), [10, 20, 21])
})

test('已发布 BOM 只允许查看和切换规格', async t => {
  await mount(t, 'published')
  assert.equal(removeButtons().length, 0)
  assert.equal(moves('上').length + moves('下').length, 0)
  assert.doesNotMatch(panel().textContent, /删除该规格|新条码|排序/)
  tabs()[1].click()
  await flush()
  assert.ok(tabs()[1].classList.contains('active'))
})

test('草稿移动当前项或其他项不切换编辑对象，保存一次按新顺序提交全部规格', async t => {
  const writes = await mount(t)
  assert.equal(moves('上').length, 3)
  assert.equal(moves('下').length, 3)
  assert.equal(moves('上')[0].disabled, true)
  assert.equal(moves('下')[2].disabled, true)
  assert.doesNotMatch(panel().querySelector('.bom-spec-identity-form').textContent, /排序/)
  tabs()[1].click()
  await flush()
  nameInput().value = '中袋'
  nameInput().dispatchEvent(new Event('input'))
  await flush()
  moves('下')[0].click()
  await flush()
  assert.equal(nameInput().value, '中袋')
  assert.ok(tabs()[0].classList.contains('active'))
  moves('上')[2].click()
  await flush()
  assert.match(tabs()[1].textContent, /500g/)
  assert.equal(moves('下')[2].disabled, true)
  assert.equal(writes.length, 0)
  assert.match(panel().textContent, /保存 BOM 草稿/)
  button('保存 BOM 草稿').click()
  await flush()
  assert.equal(writes.length, 1)
  assert.equal(writes[0].method, 'PUT')
  assert.match(writes[0].path, /\/production-boms\/11\/draft-workspace$/)
  assert.deepEqual(writes[0].body.variants.map(v => [v.bom_spec_id, v.name, v.is_default, v.barcode, v.sort_order, v.items[0].material_id]), [
    [21, '中袋', false, 'BAR-1', 10, 31], [22, '500g', false, 'BAR-2', 20, 32], [20, '100g', true, 'BAR-0', 30, 30],
  ])
  assert.match(tabs()[2].textContent, /100g.*默认/)
  assert.equal(nameInput().value, '中袋')
})

test('移动新增规格后可准确删除相邻规格，保存时保留选中的新规格', async t => {
  const writes = await mount(t)
  button('添加规格').click()
  await flush()
  nameInput().value = '大袋'
  nameInput().dispatchEvent(new Event('input'))
  await flush()
  moves('上')[3].click()
  await flush()
  removeButtons()[3].click()
  await flush()
  assert.equal(nameInput().value, '大袋')
  assert.equal(writes.length, 0)
  button('保存 BOM 草稿').click()
  await flush()
  assert.deepEqual(writes[0].body.variants.map(v => [v.spec_key, v.sort_order]), [['spec-1', 10], ['spec-2', 20], ['spec-4', 30]])
  assert.equal(nameInput().value, '大袋')
})
