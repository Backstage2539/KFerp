<script setup lang="ts">
import { ref } from 'vue'
import type { Batch } from '../utils/greenBatch'
import { findBatches, errorText } from './api'
const props = defineProps<{ selected: string[]; current: string }>()
const emit = defineEmits<{ change: [links: string[]] }>()
const open = ref(false)
const q = ref('')
const results = ref<Batch[]>([])
const loading = ref(false)
const error = ref('')
const more = ref(false)
let version = 0, page = 0, filter = ''
async function search(reset = true) {
  if (!reset && loading.value) return
  if (reset) { page = 0; filter = q.value; results.value = []; more.value = false }
  const current = ++version
  loading.value = true; error.value = ''
  try {
    const rows = await findBatches(filter, page + 1)
    if (current !== version) return
    results.value.push(...rows.filter(b => b.no !== props.current)); page++; more.value = rows.length === 30
  } catch(e) { if (current === version) error.value = errorText(e) }
  finally { if (current === version) loading.value = false }
}
function toggle(no: string) {
  emit('change', props.selected.includes(no) ? props.selected.filter(n => n !== no) : [...props.selected,no])
}
function show() { open.value = !open.value; if (open.value) search() }
</script>
<template>
  <view>
    <view v-for="no in selected" :key="no" class="row"><text>{{ no }}</text><text class="action" @tap="toggle(no)">移除</text></view>
    <button size="mini" @tap="show">{{ open ? '完成选择' : '选择关联批次' }}</button>
    <view v-if="open">
      <view class="toolbar"><input v-model="q" placeholder="搜索已有批次" @confirm="search()" /><text @tap="search()">搜索</text></view>
      <text v-if="error" class="error">{{ error }}</text>
      <view v-for="b in results" :key="b.no" class="row" @tap="toggle(b.no)"><text>{{ b.no }}</text><checkbox :checked="selected.includes(b.no)" /></view>
      <text v-if="!results.length && !loading && !error" class="muted">没有可选批次</text>
      <button v-if="more" :loading="loading" @tap="search(false)">加载更多</button>
    </view>
  </view>
</template>
<style src="./green.css"></style>
