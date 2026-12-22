<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Tag } from '../utils/greenBatch'
import { errorText, findTags, saveTag, request as greenRequest } from './api'

const props = defineProps<{ field: string; value?: string; required?: boolean; manage?: boolean; range?: boolean; direct?:boolean }>()
const emit = defineEmits<{ select: [tag: Tag]; clear: []; updated: [] }>()
const open = ref(false)
const deleted=ref(false)
const query = ref('')
const page = ref(0)
const tags = ref<Tag[]>([])
const more = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const draft = ref<{name: string; previous: string} | null>(null)
const code = ref('')
const canAdd = computed(() => query.value.trim() && !tags.value.some(t => t.name === query.value.trim()))
let request = 0
async function search(next: number) {
  const token = ++request
  loading.value = true
  error.value = ''
  if (next === 1) tags.value = []
  try {
    const result = deleted.value ? await greenRequest<Tag[]>('/tags/deleted?field='+encodeURIComponent(props.field)+'&q='+encodeURIComponent(query.value)+'&page='+next) : await findTags(props.field, query.value, next)
    if (token !== request) return
    tags.value = next === 1 ? result : [...tags.value, ...result]
    page.value = next
    more.value = result.length === 50
  } catch (e) {
    if (token === request) error.value = errorText(e)
  } finally {
    if (token === request) loading.value = false
  }
}
watch([open, query, deleted, ()=>props.field], ([visible], _, invalidate) => {
  ++request
  if (!visible) return
  const timer = setTimeout(() => void search(1), query.value ? 150 : 0)
  loading.value = true
  invalidate(() => clearTimeout(timer))
})
function toggle() {
  if (saving.value) return
  query.value = ''
  draft.value = null
  error.value = ''
  open.value = !open.value
}
async function visibility(tag:Tag) {
  if(saving.value) return
  const archive=!deleted.value
  if(archive && !(await uni.showModal({title:'删除候选标签？',content:'「'+tag.name+'」从候选中移除，历史批次保留原值。',confirmText:'删除'})).confirm) return
  saving.value=true
  try {
    await greenRequest('/tags/visibility','PUT',{field:props.field,id:tag.id,deleted:archive})
    await search(1)
  } catch(e){error.value=errorText(e)} finally{saving.value=false}
}
function prepare(name: string, previous = '') {
  draft.value = {name, previous}
  code.value = previous
  error.value = ''
}
function select(tag: Tag) {
  if (props.required && !tag.code) { prepare(tag.name); return }
  emit('select', tag)
  open.value = false
}
async function persist() {
  if (!draft.value || saving.value) return
  const value = code.value.trim()
  if ((props.required || value) && !/^[a-z0-9]{1,16}$/i.test(value)) {
    error.value = '代表值请填写 1 至 16 位英文字母或数字'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const tag = await saveTag(props.field, draft.value.name, value, !!props.manage, draft.value.previous)
    emit('updated')
    emit('select', tag)
    open.value = false
  } catch (e) { error.value = errorText(e) }
  finally { saving.value = false }
}
</script>
<template>
  <view class="tag-picker">
    <view class="row">
      <text class="action" @tap="toggle">{{ value || (manage ? '选择或维护标签' : '选择标签') }} {{ open ? '⌃' : '⌄' }}</text>
      <text v-if="value && !required && !manage" class="action" @tap="emit('clear')">清除</text>
    </view>
    <view v-if="open" class="choices">
      <template v-if="draft">
        <text class="label">{{ draft.name }}</text>
        <input v-if="!direct && (required || manage)" v-model="code" placeholder="标签代表值，如 W" maxlength="16" />
        <button size="mini" class="primary" :disabled="saving" @tap="persist">保存并选用</button>
        <button size="mini" :disabled="saving" @tap="draft=null">返回候选</button>
      </template>
      <template v-else>
        <text v-if="manage" class="action" @tap="deleted=!deleted">{{ deleted ? '返回可用标签' : '查看已删除标签' }}</text>
        <input v-model="query" placeholder="搜索或输入新标签" maxlength="4000" />
        <view v-for="tag in tags" :key="tag.id" class="row">
          <text class="pick-label" @tap="!deleted && !range && select(tag)">{{ tag.name }} {{ direct ? '' : tag.code || (required ? '· 待补代表值' : '') }}</text>
          <text v-if="manage" class="action" @tap="visibility(tag)">{{ deleted ? '恢复' : '删除' }}</text>
          <text v-if="manage && !range && !direct && !deleted" class="action" @tap="prepare(tag.name,tag.code)">改代表值</text>
        </view>
        <text v-if="loading" class="muted">读取中…</text>
        <text v-else-if="!tags.length && !error" class="muted">暂无匹配标签</text>
        <button v-if="!loading && more" size="mini" @tap="search(page+1)">更多标签</button>
        <button v-if="!range && !deleted && canAdd && !loading" size="mini" @tap="prepare(query.trim())">新增「{{ query.trim() }}」</button>
      </template>
      <view v-if="error" class="error">{{ error }} <text v-if="!draft" @tap="search(1)">重试</text></view>
    </view>
  </view>
</template>
<style scoped>
@import "./green.css";

.choices { padding: 16rpx; border-radius: 12rpx; background: #f4f7f5; }
.pick-label { flex: 1; padding: 12rpx 0; }
</style>
