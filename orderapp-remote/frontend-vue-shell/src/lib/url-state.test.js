import test from 'node:test'
import assert from 'node:assert/strict'

import { relativeURLForHistory, viewNavigationURL } from './url-state.js'

test('relativeURLForHistory strips origin and credentials before replaceState', () => {
  const url = new URL('https://order:secret@erp.qacoohee.com/vue-shell?view=reqReview&page=1')
  assert.equal(relativeURLForHistory(url), '/vue-shell?view=reqReview&page=1')
})

test('relativeURLForHistory preserves hash fragments', () => {
  const url = new URL('http://127.0.0.1:18082/vue-shell?view=materials#detail')
  assert.equal(relativeURLForHistory(url), '/vue-shell?view=materials#detail')
})

test('PR878 离开订单列表时不把代加工筛选带到其他页面', () => {
  const url = new URL('https://example.test/vue-shell?view=orders&order_kind=processing&scope=mine')
  assert.equal(viewNavigationURL(url, 'order').search, '?view=order')
})

test('viewNavigationURL clears stale view params when opening a new entry view', () => {
  const url = new URL('https://erp.qacoohee.com/vue-shell?view=customers&edit_id=153&q=%E4%B8%89%E5%BE%84&scope=orders&highlight_order_id=152&shipping_return_batch_id=18')

  const next = viewNavigationURL(url, 'order')

  assert.equal(next.searchParams.get('view'), 'order')
  assert.equal(next.searchParams.has('edit_id'), false)
  assert.equal(next.searchParams.has('q'), false)
  assert.equal(next.searchParams.has('scope'), false)
  assert.equal(next.searchParams.has('highlight_order_id'), false)
  assert.equal(next.searchParams.has('shipping_return_batch_id'), false)
})

test('leaving amendment entry clears its source and amendment identifiers',()=>{
 const url=new URL('http://localhost/app/vue-shell?view=order&copy_id=7&amendment_id=8')
 const next=viewNavigationURL(url,'orders');assert.equal(next.searchParams.has('copy_id'),false);assert.equal(next.searchParams.has('amendment_id'),false)
 const entry=viewNavigationURL(next,'order',{copy_id:7,amendment_id:8});assert.equal(entry.searchParams.get('amendment_id'),'8')
})

test('商品创建器往返只保留当前页面的客户和记录，刷新不重复发起新建', () => {
  const from = new URL('http://localhost/app/vue-shell?view=productCreator&run_id=100')
  const templates = viewNavigationURL(from, 'productSpecTemplates', {ownerCustomerId: 42, createSpecTemplate: true})
  assert.equal(templates.search, '?view=productSpecTemplates&ownerCustomerId=42')
  const back = viewNavigationURL(templates, 'productCreator', {run_id: 100})
  assert.equal(back.search, '?view=productCreator&run_id=100')
  assert.equal(viewNavigationURL(back, 'orders').search, '?view=orders')
})
