<script setup lang="ts">
import { computed, getCurrentInstance, ref } from 'vue'
import { onLoad, onShow, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import type { Field } from '../utils/greenBatch'

onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })

const page = getCurrentInstance()?.proxy as {getOpenerEventChannel?: () => UniApp.EventChannel} | undefined
const fields = ref<Field[]>([])
const selected = ref<string[]>([])
const search = ref('')
let channel: UniApp.EventChannel | undefined
let returning = false
onLoad(() => {
  channel = page?.getOpenerEventChannel?.()
  channel?.once('choices', (data: {fields: Field[]; selected: string[]}) => {
    fields.value = data.fields
    selected.value = data.selected
  })
})
const groups = computed(() => {
  const query = search.value.trim().toLowerCase()
  const result = new Map<string,Field[]>()
  for (const field of fields.value) {
    if (query && !field.name.toLowerCase().includes(query) && !field.code?.toLowerCase().includes(query)) continue
    if (!result.has(field.group)) result.set(field.group, [])
    result.get(field.group)!.push(field)
  }
  return Array.from(result, ([name,items]) => ({name,items}))
})
function choose(id:string) {
  if (!channel || returning || selected.value.includes(id)) return
  returning = true
  channel.emit('selectField',id)
  selected.value = [...selected.value,id]
  uni.navigateBack({fail:() => {returning=false}})
}
</script>

<template>
  <view class="green-page">
    <view class="toolbar"><input v-model="search" placeholder="搜索维度名称或代号" /></view>
    <view v-for="group in groups" :key="group.name" class="section">
      <text class="label">{{ group.name }}</text>
      <button v-for="field in group.items" :key="field.id" class="field-option" :disabled="selected.includes(field.id)" @tap="choose(field.id)">
        <text>{{ field.name }}</text>
        <text class="muted">{{ field.code }}　{{ selected.includes(field.id) ? '已添加' : '＋' }}</text>
      </button>
    </view>
    <view v-if="!groups.length" class="blank">{{ search ? '没有匹配的维度' : '暂无可选编号维度' }}</view>
  </view>
</template>

<style scoped>
@import "./green.css";
.field-option {display:flex; justify-content:space-between; align-items:center; padding:18rpx 0; background:transparent; font-size:28rpx; text-align:left; border-radius:0; line-height:1.5}
.field-option::after {border:0}
.field-option + .field-option {border-top:1rpx solid #e1e8e3}
</style>
