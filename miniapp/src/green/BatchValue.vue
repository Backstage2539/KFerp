<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useSessionStore } from '../stores/session'
import { detailPath, photoIDs, type Field, type Value } from '../utils/greenBatch'
import { discardGreenPhoto } from '../utils/greenPhotoFiles'
import { downloadPhoto } from './api'

const props = defineProps<{ field: Field; value: Value; removable?: boolean }>()
const emit = defineEmits<{remove:[id:string]}>()
const session = useSessionStore()
const ids = computed(() => props.field.kind === 'image' ? photoIDs(props.value) : [])
const photos = ref<Record<string,{ path?: string; failed?: boolean }>>({})
let generation = 0
async function load(id: string, token: string, version: number) {
  photos.value[id] = {}
  try {
    const path = await downloadPhoto(id, token)
    if (version === generation) photos.value[id] = {path}
  } catch {
    if (version === generation) photos.value[id] = {failed:true}
  }
}
watch(() => [session.token, session.employeeID, session.accountType, session.permissions.includes('green_batches.write'), ids.value], async (_, __, cleanup) => {
  const version = ++generation
  cleanup(() => { generation++ })
  photos.value = {}
  if (!session.token || session.accountType === 'employee' && !session.permissions.includes('green_batches.write')) return
  for (const id of ids.value) {
    if (version !== generation) break
    await load(id, session.token, version)
  }
}, { immediate: true })
function imageFailed(id:string,event:Event) {
  const path = (event.currentTarget as {dataset?:{path?:string}} | null)?.dataset?.path
  if (!path || photos.value[id]?.path !== path) return
  discardGreenPhoto(path)
  photos.value[id] = {failed:true}
}
function openPhoto(id: string) {
  const photo = photos.value[id]
  if (photo?.failed) {void load(id,session.token,generation);return}
  if (!photo?.path) return
  const urls = ids.value.map(key=>photos.value[key]?.path).filter((path):path is string=>!!path)
  uni.previewImage({current:photo.path, urls})
}
function open(no: string) { uni.navigateTo({ url: detailPath(no) }) }
</script>
<template>
  <view v-if="field.kind === 'image'" class="photo-gallery">
    <view v-for="(id,index) in ids" :key="id" class="photo-item">
      <view @tap.stop="openPhoto(id)">
        <image v-if="photos[id]?.path" class="thumbnail" :data-path="photos[id].path" :src="photos[id].path" mode="aspectFill" @error="imageFailed(id,$event)" />
        <text v-else class="muted">{{ photos[id]?.failed ? '重试读取照片' : '读取照片中…' }}</text>
      </view>
      <button v-if="removable" size="mini" :aria-label="'移除第'+(index+1)+'张照片'" @tap.stop="emit('remove',id)">移除</button>
    </view>
  </view>
  <view v-else-if="field.kind === 'link'"><text v-for="no in (value as string[])" :key="no" class="batch-link" @tap.stop="open(no)">{{ no }} ›</text></view>
  <text v-else>{{ Array.isArray(value) ? value.join('、') : value }}{{ field.id === 'quantity' ? ' kg' : '' }}</text>
</template>
<style src="./green.css"></style>
<style scoped>
.photo-gallery {display:flex; flex-wrap:wrap; gap:12rpx}
.photo-item {display:flex; flex-direction:column; align-items:center}
</style>
