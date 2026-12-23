<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { errorText, findTags } from './api'
import { matchingRangeValues, type Config, type Tag } from '../utils/greenBatch'

const props = defineProps<{ config: Config; filters: Record<string, string> }>()
const emit = defineEmits<{ change: [id: string, value: string] }>()
const fields = computed(() => props.config.fields.filter(f =>
  f.active && (f.kind === 'range' || props.config.tag_fields?.includes(f.id))))
const fieldID = ref('')
const query = ref('')
const tags = ref<Tag[]>([])
const page = ref(0)
const more = ref(false)
const busy = ref(false)
const error = ref('')
const limit = ref(100)
const current = computed(() => fields.value.find(f => f.id === fieldID.value))
const numbers = computed(() => matchingRangeValues(current.value, query.value))
let revision = 0

async function load(next: number, request: number) {
  if (!fieldID.value) return
  busy.value = true
  error.value = ''
  try {
    const items = await findTags(fieldID.value, query.value.trim(), next)
    if (request !== revision) return
    tags.value = next === 1 ? items : [...tags.value, ...items]
    page.value = next
    more.value = items.length === 50
  } catch (e) {
    if (request === revision) error.value = errorText(e)
  } finally {
    if (request === revision) busy.value = false
  }
}

watch([fieldID, query], (_, __, cancel) => {
  const request = ++revision
  tags.value = []
  limit.value = 100
  more.value = false
  const timer = setTimeout(() => void load(1, request), 100)
  cancel(() => clearTimeout(timer))
})

function select(name: string) {
  emit('change', fieldID.value, name)
  fieldID.value = ''
  query.value = ''
}
</script>

<template>
  <view class="section">
    <view class="dimension-grid">
      <text v-for="f in fields" :key="f.id" class="action" @tap="fieldID=f.id;query=''">
        {{ f.name }}{{ filters[f.id] ? ' · '+filters[f.id] : '' }}
      </text>
    </view>
    <view v-if="current">
      <input v-model="query" :placeholder="'查找'+current.name" />
      <view class="dimension-grid">
        <text v-if="filters[fieldID]" class="action" @tap="select('')">清除此条件</text>
        <text v-for="name in numbers.slice(0,limit)" :key="name" class="action" @tap="select(name)">{{ name }}</text>
        <text v-for="tag in tags" :key="tag.id" class="action" @tap="select(tag.name)">{{ tag.name }}</text>
      </view>
      <text v-if="limit < numbers.length" class="action" @tap="limit+=100">更多数字</text>
      <text v-if="more" class="action" @tap="!busy && load(page+1,revision)">更多标签</text>
    </view>
    <text v-if="error" class="error">{{ error }}</text>
  </view>
</template>
<style src="./green.css"></style>
