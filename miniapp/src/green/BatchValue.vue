<script setup lang="ts">
import { ref, watch } from 'vue'
import { useSessionStore } from '../stores/session'
import { detailPath, type Field, type Value } from '../utils/greenBatch'
import { downloadPhoto } from './api'
const props = defineProps<{ field: Field; value: Value }>()
const session = useSessionStore()
const photo = ref('')
const failed = ref(false)
const attempt = ref(0)
watch(() => [session.token, props.value, props.field.kind, attempt.value], async (_, __, cleanup) => {
  let active = true
  cleanup(() => { active = false })
  photo.value = ''; failed.value = false
  if (props.field.kind !== 'image' || !props.value || !session.token) return
  try {
    const path = await downloadPhoto(String(props.value), session.token)
    if (active) photo.value = path
  } catch { if (active) failed.value = true }
}, { immediate: true })
function open(no: string) { uni.navigateTo({ url: detailPath(no) }) }
function preview() { if (photo.value) uni.previewImage({ urls: [photo.value] }) }
</script>
<template>
  <view v-if="field.kind === 'image'" @tap.stop="failed ? attempt++ : preview()">
    <image v-if="photo" class="thumbnail" :src="photo" mode="aspectFill" />
    <text v-else class="muted">{{ failed ? '重试读取照片' : '读取照片中…' }}</text>
  </view>
  <view v-else-if="field.kind === 'link'"><text v-for="no in (value as string[])" :key="no" class="batch-link" @tap.stop="open(no)">{{ no }} ›</text></view>
  <text v-else>{{ value }}{{ field.id === 'quantity' ? ' kg' : '' }}</text>
</template>
<style src="./green.css"></style>
