<script setup lang="ts">
import { onPageScroll, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { isUnauthorizedRequestError, MiniRequestError } from '../api/client'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useSessionStore } from '../stores/session'
import { groupDisplay, orderedGroups, type Config, type Field } from '../utils/greenBatch'
import { changeConfig, getSettings, errorText } from './api'
import NumberRule from './NumberRule.vue'
import DimensionSettings from './DimensionSettings.vue'
import FieldSelection from './FieldSelection.vue'
import QuickFilterSettings from './QuickFilterSettings.vue'
import { quickFilterIds } from './quickFilters'
const cfg = ref<Config>()
const session = useSessionStore()
// The empty key edits the ledger default. Switching categories keeps each
// draft separate, and a new category starts with the last saved default.
const displayGroup = ref('')
const drafts = ref(new Map<string, string[]>())
const displayGroups = computed(() => {
  const config = cfg.value
  if (!config) return []
  return orderedGroups(config).map(name => ({
    name,
    status: drafts.value.has(name) ? '未保存' : groupDisplay(config, name) ? '已设置' : '',
  }))
})
const groupOverride = computed(() => cfg.value && displayGroup.value ? groupDisplay(cfg.value, displayGroup.value) : undefined)
const savedDisplay = computed(() => groupOverride.value ?? cfg.value?.defaults ?? [])
const selected = computed(() => drafts.value.get(displayGroup.value) ?? savedDisplay.value)
function editDisplay(ids: string[]) {
  if (busy.value) return
  const saved = savedDisplay.value
  if (ids.length === saved.length && ids.every(id => saved.includes(id))) drafts.value.delete(displayGroup.value)
  else drafts.value.set(displayGroup.value, ids)
}
function saveDisplay(reset = false) {
  const id = displayGroup.value
  if (!id) return change({ action:'defaults', fields:selected.value }, id)
  return change(reset ? { action:'reset_group_display', id } : { action:'group_display', id, fields:selected.value }, id)
}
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
function apply(next: Config, refresh = false, savedGroup?: string) {
  const current = cfg.value
  if (!current || next.version > current.version || refresh) {
    cfg.value = next
    if (savedGroup !== undefined && current && next.version === current.version + 1) {
      drafts.value.delete(savedGroup)
    } else {
      displayGroup.value = ''
      drafts.value.clear()
    }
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
  if (owner !== session.token) { cfg.value = undefined; displayGroup.value = ''; drafts.value.clear(); editingQuick.value = false }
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
async function change(data: object, savedGroup?: string) {
  if (!cfg.value || busy.value) return
  if (owner !== session.token || !session.permissions.includes('green_batches.configure')) return reload()
  const token = owner
  ++request
  busy.value = true; error.value = ''
  try {
    const next = await changeConfig({ ...data, version: cfg.value.version })
    if (token !== session.token || owner !== token) return
    if (!session.permissions.includes('green_batches.configure')) return reload()
    apply(next, false, savedGroup)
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
  const hasDisplayDraft = drafts.value.size > 0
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
const tab = ref('展示策略')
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
      <button v-if="tab==='展示策略'" class="quick-entry" aria-label="首页快捷筛选" :disabled="busy" @tap="editingQuick=true">
        <view class="quick-caption">
          <text>首页快捷筛选</text>
          <text class="quick-summary">{{ quickNames || '仅保留筛选入口' }}</text>
        </view>
        <text class="quick-chevron">›</text>
      </button>
      <view class="toolbar"><button v-for="t in ['展示策略','维度管理','批次号管理']" :key="t" :class="{primary:tab===t}" @tap="tab=t">{{ t }}</button></view>
      <template v-if="tab==='展示策略'">
        <view class="section display-policy">
          <text class="display-priority">展示优先级　批次 ＞ 当前分类 ＞ 默认展示</text>
          <view class="display-scopes">
            <button class="display-scope" :class="{chosen:!displayGroup}" aria-label="默认展示"
              :disabled="busy" @tap="displayGroup=''">默认展示<text v-if="drafts.has('')" class="scope-status">未保存</text></button>
            <button v-for="group in displayGroups" :key="group.name" class="display-scope"
              :class="{chosen:displayGroup===group.name}" :aria-label="'设置'+group.name+'展示'"
              :disabled="busy" @tap="displayGroup=group.name">
              {{ group.name }}<text v-if="group.status" class="scope-status">{{ group.status }}</text>
            </button>
          </view>
          <view class="display-info">
            <text v-if="!displayGroup">批次和当前分类都未单独设置时使用。</text>
            <text v-else-if="groupOverride">当前进度到「{{ displayGroup }}」时使用。</text>
            <text v-else>跟随默认展示。保存后「{{ displayGroup }}」单独生效。</text>
            <button v-if="groupOverride" class="display-reset" :disabled="busy" @tap="saveDisplay(true)">恢复默认展示</button>
          </view>
        </view>
        <FieldSelection :fields="cfg.fields" :selected="selected" @change="editDisplay" />
        <view class="display-save">
          <text v-if="!selected.length" class="display-empty">未选字段，列表不展示维度卡片</text>
          <button class="primary" :disabled="busy" @tap="saveDisplay()">{{ displayGroup ? '保存分类展示' : '保存默认展示字段' }}</button>
        </view>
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
.display-priority {display:block;font-size:26rpx;font-weight:600;color:#315441}
.display-scopes {display:flex;flex-wrap:wrap;gap:12rpx;margin-top:22rpx}
.green-page .display-scope {margin:0;padding:14rpx 18rpx;line-height:1.45;max-width:100%;overflow-wrap:anywhere;min-height:72rpx;background:#f1f5f2;color:#274533;border-radius:14rpx;font-size:26rpx}
.display-scope::after,.display-reset::after {border:0}
.green-page .display-scope.chosen {background:#28624a;color:white;font-weight:600}
.scope-status {font-size:22rpx;margin-left:10rpx}
.display-info {display:flex;align-items:center;gap:12rpx;justify-content:space-between;margin-top:20rpx;color:#586d60;font-size:25rpx;line-height:1.5;overflow-wrap:anywhere}
.green-page .display-reset {margin:0;flex:none;padding:8rpx 0 8rpx 12rpx;line-height:1.6;background:none;color:#28624a;font-size:25rpx}
.display-save {position:sticky;bottom:0;padding:12rpx 0 calc(12rpx + env(safe-area-inset-bottom));background:#f5f7f6;z-index:2}
.display-empty {display:block;text-align:center;color:#65796d;font-size:25rpx}
</style>
