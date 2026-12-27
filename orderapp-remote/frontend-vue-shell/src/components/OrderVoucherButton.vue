<template>
  <button type="button" class="voucher-link" :class="{summary}" @click.stop="open">
    <strong v-if="summary">{{ summary }}</strong>{{ label }}
  </button>
  <dialog v-if="visible" ref="dialog" class="voucher-dialog" :aria-label="label" @close="clear" @click.stop>
    <header>
      <strong>{{ context ? context + ' · ' : '' }}{{ label }}</strong>
      <button type="button" @click="dialog.close()">关闭</button>
    </header>
    <div v-if="error" role="alert">{{ error }} <button type="button" @click="load">重试</button></div>
    <p v-else-if="!previewURL" role="status">正在读取凭证…</p>
    <iframe v-else-if="isPDF" :src="previewURL" :title="label"></iframe>
    <img v-else :src="previewURL" :alt="label" @error="error='图片无法显示，请核对原文件'" />
  </dialog>
</template>

<script setup>
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { apiFetch, apiGet } from '../api/client.js'
import { voucherPath } from '../lib/order-finance-review.js'

const props = defineProps({
  label: { type: String, default: '查看付款凭证' },
  context: String,
  summary: String,
  asset: Object,
  path: String,
  orderId: Number,
})
const dialog = ref(null)
const visible = ref(false)
const error = ref('')
const previewURL = ref('')
const isPDF = ref(false)
let request

function reset() {
  request?.abort()
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
  error.value = ''
}
function clear() {
  visible.value = false
  reset()
}
async function open() {
  visible.value = true
  await nextTick()
  if (!dialog.value) return
  dialog.value.showModal()
  await load()
}
async function load() {
  reset()
  const {signal} = request = new AbortController()
  try {
    // List rows carry only a presence flag. Read details on demand, never per row at page load.
    let asset = props.asset
    if (props.orderId && !asset && !props.path) {
      const data = await apiGet(`/api/orders/${props.orderId}/detail`)
      if (signal.aborted) return
      asset = data?.edit_data?.payment_voucher
      if (!asset) throw new Error('订单凭证已变更，请刷新订单列表')
    }
    const path = asset?.object_key ? voucherPath('/assets/' + asset.object_key, true) : voucherPath(asset?.url || props.path)
    if (!path) throw new Error('凭证地址无效，请核对原文件')
    const response = await apiFetch(path,{signal, redirect:'error', cache:'no-store'})
    if (response.status === 401) throw new Error('登录已过期，请重新登录')
    if (response.status === 403) throw new Error('当前账号无权查看此凭证')
    if (response.status === 404) throw new Error('找不到凭证，请核对原文件')
    if (response.status === 415) throw new Error('不支持此凭证格式，请使用图片或 PDF')
    if (!response.ok) throw new Error('凭证读取失败')
    const blob = await response.blob()
    if (signal.aborted) return
    if (!blob.size || !/^(image\/(png|jpeg|webp|gif|avif|bmp)|application\/pdf)$/.test(blob.type)) {
      throw new Error('凭证为空或格式不支持，请核对原文件')
    }
    isPDF.value = blob.type === 'application/pdf'
    previewURL.value = URL.createObjectURL(blob)
  } catch (err) {
    if (!signal.aborted) error.value = err instanceof TypeError ? '无法读取凭证，请检查网络和登录状态' : err.message
  }
}
watch(() => [props.path, props.asset, props.orderId], clear)
onBeforeUnmount(reset)
</script>

<style scoped>
button.voucher-link { font: inherit; font-size: 13px; font-weight: 600; color: #1d6348; cursor: pointer; padding: 0; text-align: left; border: none; background: none; line-height: 1.6; height: auto; max-width: 100%; width: fit-content; }
button.voucher-link:hover { text-decoration: underline; }
button.voucher-link.summary { display: grid; gap: 2px; padding: 6px 10px; border: 1px solid #ccdcd2; border-radius: 6px; min-width: 0; width: 100%; }
.summary strong { color: #1d3326; text-overflow: ellipsis; white-space: nowrap; overflow: hidden; }
.voucher-dialog { color: #182e26; background: #fff; width: min(760px, calc(100vw - 24px)); max-height: 94dvh; overflow: auto; padding: 0 14px 14px; box-sizing: border-box; border: 1px solid #d5e1d8; border-radius: 14px; text-align: left; font-size: 14px; }
.voucher-dialog::backdrop { background: rgb(10 32 22 / 48%); }
header { position: sticky; top: 0; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 0; background: white; overflow-wrap: anywhere; white-space: normal; }
.voucher-dialog button { cursor: pointer; flex: none; background: white; color: #234238; border: 1px solid #c7d5cb; border-radius: 7px; font: inherit; padding: 6px 12px; }
.voucher-dialog img { display: block; max-width: 100%; margin: auto; }
.voucher-dialog iframe { width: 100%; height: 74dvh; border: none; }
[role=alert] { color: #913a27; padding: 12px 0; white-space: normal; }
</style>
