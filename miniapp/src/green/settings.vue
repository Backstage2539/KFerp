<script setup lang="ts">
import { onPageScroll, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { isUnauthorizedRequestError, MiniRequestError } from '../api/client'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useSessionStore } from '../stores/session'
import { type Config, type Field } from '../utils/greenBatch'
import { changeConfig, getSettings, errorText } from './api'
import NumberRule from './NumberRule.vue'
import DimensionSettings from './DimensionSettings.vue'
import FieldSelection from './FieldSelection.vue'
import QuickFilterSettings from './QuickFilterSettings.vue'
import { quickFilterIds } from './quickFilters'
const cfg = ref<Config>()
const session = useSessionStore()
const selected = ref<string[]>([])
const editingQuick = ref(false)
const quickNames = computed(() => {
  const config = cfg.value
  if (!config) return ''
  return quickFilterIds(config).map(id => config.fields.find(f => f.id === id)?.name).join('、')
})
const busy = ref(false)
const error = ref('')
const dragging = ref(false)
const scrollTop = ref(0)
onPageScroll(e => { scrollTop.value = e.scrollTop })
function apply(next: Config, refresh = false) {
  const current = cfg.value
  if (!current || next.version > current.version || refresh) {
    cfg.value = next
    selected.value = [...next.defaults]
  } else if (next.version === current.version && (next.quick_filters_version ?? 0) > (current.quick_filters_version ?? 0)) {
    // A shortcut-only update must not reset open display or numbering drafts.
    cfg.value = { ...current, quick_filters: next.quick_filters, quick_filters_version: next.quick_filters_version }
  }
}
let owner = ''
let request = 0
onBeforeUnmount(() => { ++request; owner = '' })
async function reload(refresh=false) {
  const current = ++request
  if (owner !== session.token) { cfg.value = undefined; selected.value = []; editingQuick.value = false }
  owner = session.token
  error.value = ''
  try {
    if (!session.permissions.includes('green_batches.configure')) throw new Error('需要生豆维度设置权限')
    const next = await getSettings()
    if (current === request && owner === session.token) apply(next, refresh)
  } catch (e) {
    if (current === request) { cfg.value = undefined; editingQuick.value = false; error.value = errorText(e) }
  }
}
onShow(()=>reload())
async function change(data: object) {
  if (!cfg.value || busy.value) return
  if (owner !== session.token || !session.permissions.includes('green_batches.configure')) return reload()
  const token = owner
  ++request
  busy.value = true; error.value = ''
  try {
    const next = await changeConfig({ ...data, version: cfg.value.version })
    if (token !== session.token || owner !== token) return
    if (!session.permissions.includes('green_batches.configure')) return reload()
    apply(next)
    uni.showToast({title:'已保存'})
    return true
  } catch (e) {
    if (token !== session.token || owner !== token) return
    if (e instanceof MiniRequestError && e.statusCode === 409) {
      await reload()
      if (cfg.value && token === session.token) uni.showToast({title:'配置已刷新，请重新操作',icon:'none'})
    } else {
      if (isUnauthorizedRequestError(e)) { cfg.value = undefined; editingQuick.value = false }
      error.value = errorText(e)
      uni.showToast({title:error.value,icon:'none'})
    }
  }
  finally { busy.value = false }
}
async function saveQuick(fields: string[]) {
  const config = cfg.value
  if (!config || !editingQuick.value) return
  const hasDisplayDraft = selected.value.length !== config.defaults.length ||
    selected.value.some((id, index) => id !== config.defaults[index])
  const saved = await change({
    action: 'quick_filters', fields, quick_filters_version: config.quick_filters_version ?? 1,
  })
  if (saved) {
    editingQuick.value = false
    if (!hasDisplayDraft) uni.navigateBack()
  }
}
async function remove(field: Field) {
  const decision = await uni.showModal({ title: '移除' + field.name + '？', content:'以后录入时隐藏此维度，已填写的历史值保留。' })
  if (decision.confirm) await change({action:'remove', id:field.id})
}
const tab = ref('默认展示')
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <page-meta :page-style="dragging ? 'overflow:hidden' : ''" />
  <view class="green-page">
    <view v-if="error" class="error" @tap="reload()">{{ error }} · 重新读取</view>
    <QuickFilterSettings v-if="cfg && editingQuick" :config="cfg" :busy="busy" @cancel="editingQuick=false" @save="saveQuick" />
    <template v-else-if="cfg">
      <button v-if="tab==='默认展示'" class="quick-entry" aria-label="首页快捷筛选" :disabled="busy" @tap="editingQuick=true">
        <view class="quick-caption">
          <text>首页快捷筛选</text>
          <text class="quick-summary">{{ quickNames || '仅保留筛选入口' }}</text>
        </view>
        <text class="quick-chevron">›</text>
      </button>
      <view class="toolbar"><button v-for="t in ['默认展示','维度管理','批次号管理']" :key="t" :class="{primary:tab===t}" @tap="tab=t">{{ t }}</button></view>
      <template v-if="tab==='默认展示'">
        <FieldSelection :fields="cfg.fields" :selected="selected" @change="selected=$event" />
        <button class="primary" :disabled="busy" @tap="change({action:'defaults',fields:selected})">保存默认展示字段</button>
      </template>
      <NumberRule v-else-if="tab==='批次号管理'" :config="cfg" :busy="busy" @save="change({action:'rule',rule:$event})" />
      <DimensionSettings v-else :config="cfg" :busy="busy" :scroll-top="scrollTop" @dragging="dragging=$event" @change="change" @remove="remove" @refresh="reload(true)" />
    </template>
  </view>
</template>
<style scoped>
@import "./green.css";
.green-page .quick-entry {
  width:100%; box-sizing:border-box; white-space:normal;
  margin:0 0 20rpx; display:flex; align-items:center; gap:20rpx;
  padding:22rpx 28rpx; text-align:left; line-height:1.45; background:#fff;
  border:1rpx solid #dce5df; border-radius:18rpx; color:#193126; font-weight:600;
}
.quick-entry::after {border:0}
.quick-caption {flex:1; min-width:0}
.quick-summary {display:block; color:#617267; font-size:25rpx; margin-top:4rpx; font-weight:400; overflow-wrap:anywhere}
.quick-chevron {font-size:40rpx; color:#28624a}
</style>
