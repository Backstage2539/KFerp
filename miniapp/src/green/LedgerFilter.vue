<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { errorText, findTags } from './api'
import { eligibleFields } from './quickFilters'
import { isDateField, matchingRangeValues, orderedGroups, type Config } from '../utils/greenBatch'

const props = defineProps<{ config: Config; filters: Record<string, string>; quickId: string }>()
const emit = defineEmits<{ apply: [filters: Record<string, string>]; close: [] }>()

const fields = computed(() => eligibleFields(props.config))
const groups = computed(() => orderedGroups(props.config)
  .map(name => ({ name, fields: fields.value.filter(f => f.group === name) }))
  .filter(group => group.fields.length))
const draft = ref<Record<string, string>>({})
// Scanning can supply a rack filter even when the manual field is hidden.
const selected = computed(() => Object.keys(draft.value).map(id => ({
  id, name: props.config.fields.find(f => f.id === id)?.name || (id === 'rack' ? '晒架号' : id),
})))
const fieldId = ref('')
const current = computed(() => fields.value.find(f => f.id === fieldId.value))
const query = ref('')
const keyword = computed(() => query.value.trim())
const numbers = computed(() => matchingRangeValues(current.value, keyword.value))
const limit = ref(100)
const tags = ref<string[]>([])
const page = ref(0)
const more = ref(false)
const busy = ref(false)
const error = ref('')
const scrollTarget = ref(0)
let lastScroll = 0
let finished = false
let revision = 0

const choices = computed(() => {
  // Pin the exact scan result so a delayed tag response cannot move it under a tap.
  const rack = props.filters.rack
  const pinned = fieldId.value === 'rack' && rack && !keyword.value ? [rack] : []
  return [...new Set([...pinned, ...numbers.value.slice(0, limit.value), ...tags.value])]
})

function openField(id: string) {
  fieldId.value = id
  query.value = ''
}

watch(() => props.quickId, id => {
  finished = false
  draft.value = { ...props.filters }
  openField(id || groups.value[0]?.fields[0].id || '')
}, { immediate: true })

async function load(next: number, request: number) {
  if (!current.value) return
  busy.value = true
  error.value = ''
  try {
    const items = await findTags(current.value.id, keyword.value, next)
    if (request !== revision) return
    tags.value.push(...items.map(item => item.name))
    page.value = next
    more.value = items.length === 50
  } catch (e) {
    if (request === revision) error.value = errorText(e)
  } finally {
    if (request === revision) busy.value = false
  }
}

watch([current, keyword], ([field, term], _, cancel) => {
  const request = ++revision
  // A WeChat scroll-view retains its offset when the choices are replaced.
  if (lastScroll) {
    scrollTarget.value = lastScroll
    void nextTick(() => { scrollTarget.value = 0 })
  }
  tags.value = []
  page.value = 0
  limit.value = 100
  more.value = false
  error.value = ''
  busy.value = !!field && !isDateField(field)
  if (!busy.value) return
  const timer = setTimeout(() => void load(1, request), term ? 150 : 0)
  cancel(() => {
    clearTimeout(timer)
    ++revision
  })
}, { immediate: true })

function loadMore() {
  if (!busy.value) void load(page.value + 1, revision)
}
function apply() {
  if (finished) return
  finished = true
  emit('apply', { ...draft.value })
}
function close() {
  if (finished) return
  finished = true
  emit('close')
}
function choose(value: string) {
  if (!current.value || finished) return
  const id = current.value.id
  if (!value || value === draft.value[id]) delete draft.value[id]
  else draft.value[id] = value
  if (props.quickId) apply()
}
function reset() {
  draft.value = {}
  openField(groups.value[0]?.fields[0].id || '')
}
function search(event: unknown) {
  query.value = (event as { detail: { value: string } }).detail.value
}
function rememberScroll(event: { detail: { scrollTop: number } }) {
  lastScroll = event.detail.scrollTop
}
</script>

<template>
  <view class="ledger-overlay">
    <view class="ledger-mask" aria-label="关闭遮罩" @tap="close" @touchmove.stop.prevent />
    <view class="ledger-sheet">
      <view class="ledger-head">
        <text class="ledger-title">{{ quickId && current ? '选择' + current.name : '筛选批次' }}</text>
        <button class="ledger-action ledger-close" aria-label="关闭筛选" @tap="close">×</button>
      </view>
      <scroll-view v-if="!quickId && selected.length" scroll-x class="ledger-selected">
        <view class="ledger-chips">
          <button v-for="field in selected" :key="field.id" class="ledger-action ledger-chip"
            :aria-label="'移除' + field.name + draft[field.id]" @tap="delete draft[field.id]">
            <text class="ledger-chip-text">{{ field.name }} {{ draft[field.id] }}</text><text>×</text>
          </button>
        </view>
      </scroll-view>
      <view v-if="current" class="ledger-columns" :class="{ 'ledger-quick': quickId, 'ledger-short': quickId && current.kind === 'text' && choices.length <= 5 }">
        <scroll-view v-if="!quickId" class="ledger-fields" scroll-y>
          <view v-for="group in groups" :key="group.name" class="ledger-category">
            <text class="ledger-group">{{ group.name }}</text>
            <button v-for="field in group.fields" :key="field.id" :aria-label="field.name"
              class="ledger-action ledger-field" :class="{ 'ledger-current': fieldId === field.id }"
              @tap="openField(field.id)">
              <text>{{ field.name }}</text>
              <text v-if="draft[field.id]" class="ledger-check">✓</text>
            </button>
          </view>
        </scroll-view>
        <view v-if="isDateField(current)" class="ledger-values ledger-date">
          <picker mode="date" :value="draft[fieldId]" :aria-label="'选择' + current.name"
            @change="draft[fieldId] = $event.detail.value">
            <view class="ledger-date-value"><text>{{ draft[fieldId] || '选择日期' }}</text><text>›</text></view>
          </picker>
          <button class="ledger-action ledger-choice" :class="{ 'ledger-on': !draft[fieldId] }"
            aria-label="不限" @tap="choose('')">不限</button>
        </view>
        <view v-else class="ledger-values">
          <view class="ledger-search">
            <view class="ledger-lens" />
            <input class="ledger-input" :value="query" :placeholder="'搜索' + current.name"
              :aria-label="'搜索' + current.name" :cursor-spacing="120" confirm-type="search" @input="search" />
            <button v-if="query" class="ledger-action ledger-clear" aria-label="清空搜索" @tap="query = ''">×</button>
          </view>
          <scroll-view class="ledger-options" scroll-y :scroll-top="scrollTarget" @scroll="rememberScroll">
            <view class="ledger-choices">
              <button v-if="!keyword" class="ledger-action ledger-choice"
                :class="{ 'ledger-on': !draft[fieldId] }" aria-label="不限" @tap="choose('')">不限</button>
              <button v-for="name in choices" :key="name" class="ledger-action ledger-choice"
                :class="{ 'ledger-on': draft[fieldId] === name }" :aria-label="name"
                @tap="choose(name)">{{ name }}</button>
            </view>
            <button v-if="limit < numbers.length" class="ledger-action ledger-more" @tap="limit += 100">更多数字</button>
            <text v-if="busy" class="ledger-hint">加载中…</text>
            <view v-else-if="error" class="ledger-error">
              <text>{{ error }}</text><button class="ledger-action ledger-more" @tap="loadMore">重试</button>
            </view>
            <button v-else-if="more" class="ledger-action ledger-more" @tap="loadMore">更多标签</button>
            <text v-else-if="!choices.length" class="ledger-hint">{{ keyword ? '没有匹配的选项' : '暂无候选值' }}</text>
          </scroll-view>
        </view>
      </view>
      <text v-else class="ledger-hint">暂无可筛选的维度</text>
      <view v-if="!quickId" class="ledger-footer">
        <button class="ledger-action ledger-reset" @tap="reset">重置</button>
        <button class="ledger-action ledger-apply" @tap="apply">查看结果</button>
      </view>
    </view>
  </view>
</template>

<style src="./ledgerFilter.css"></style>
