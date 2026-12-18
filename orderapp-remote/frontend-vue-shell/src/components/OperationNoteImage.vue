<template>
  <button v-if="!failed" type="button" class="thumbnail" :aria-label="'放大' + label" @click="open">
    <img v-if="thumbnail" :src="thumbnail" :alt="label"><span v-else>加载中</span>
  </button>
  <button v-else class="thumbnail" type="button" @click="retry++">图片加载失败，重试</button>
  <dialog ref="dialog" @close="close" @click.self="dialog.close()">
    <div><strong>{{ label }}</strong><button type="button" @click="dialog.close()">关闭</button></div>
    <img v-if="full" :src="full" :alt="label"><p v-else>{{ message }}</p>
  </dialog>
</template>
<script setup>
import { ref, watch, onBeforeUnmount } from 'vue'
import { apiFetch } from '../api/client'
const props = defineProps({ url: String, local: String, label: { type: String, default: '参考图片' } })
const dialog=ref(null), thumbnail=ref(''), full=ref(''), failed=ref(false), retry=ref(0), message=ref('')
let originalRequest
async function read(url, signal) {
  const result=await apiFetch(url, {signal})
  if (!result.ok) throw new Error('图片读取失败，请关闭后重试')
  return URL.createObjectURL(await result.blob())
}
function close() {
  originalRequest?.abort()
  if (full.value && full.value!==props.local) URL.revokeObjectURL(full.value)
  full.value=''
}
async function open() {
  close()
  dialog.value.showModal()
  if (props.local) { full.value=props.local; return }
  const request=new AbortController()
  originalRequest=request
  message.value='读取原图…'
  try {
    const url=await read(props.url,request.signal)
    if(request.signal.aborted) URL.revokeObjectURL(url)
    else full.value=url
  } catch(error) { if(!request.signal.aborted) message.value=error.message }
}
watch(()=>[props.url,props.local,retry.value], async (_,__,onCleanup)=>{
  const request=new AbortController()
  let owned=''
  failed.value=false; thumbnail.value=props.local||''
  onCleanup(()=>{request.abort(); if(owned) URL.revokeObjectURL(owned); close()})
  if(props.local) return
  try {
    owned=await read(props.url+'?size=thumb',request.signal)
    if(request.signal.aborted) URL.revokeObjectURL(owned)
    else thumbnail.value=owned
  } catch {if(!request.signal.aborted) failed.value=true}
},{immediate:true})
onBeforeUnmount(close)
</script>
<style scoped>
.thumbnail{width:104px;height:76px;display:inline-grid;place-items:center;background:#fff;border:1px solid #d0dcd4;border-radius:6px;padding:2px;color:#375b46;cursor:zoom-in;overflow:hidden}.thumbnail img{width:100%;height:100%;min-height:0;object-fit:contain}dialog{border:0;border-radius:12px;padding:14px;max-width:96vw;max-height:94vh}dialog::backdrop{background:#17291fc9}dialog div{display:flex;align-items:center;justify-content:space-between;gap:20px;margin-bottom:8px}dialog img{display:block;max-width:88vw;max-height:78vh;object-fit:contain}
</style>
