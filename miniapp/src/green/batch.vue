<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import { MiniRequestError } from '../api/client'
import { type Batch, type Config, type Field, type Value, hasValue } from '../utils/greenBatch'
import { choosePhoto, getConfig, getBatch, saveBatch, errorText } from './api'
import BatchValue from './BatchValue.vue'
import BatchLinks from './BatchLinks.vue'
import FieldSelection from './FieldSelection.vue'
const no = ref('')
const cfg = ref<Config>()
const batch = ref<Batch>()
const values = ref<Record<string,Value>>({})
const display = ref<string[] | null>(null)
const edit = ref(false)
const busy = ref(false)
const error = ref('')
const expanded = ref<string[]>(['鲜果信息'])
const showSelection = ref(false)
const requestID = Date.now().toString(36) + '-' + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2)
const groups = computed(() => [...new Set((cfg.value?.fields || []).filter(visible).map(f => f.group))])
function visible(f: Field) { return edit.value ? f.active : hasValue(batch.value?.values[f.id]) }
function fieldsIn(group: string) { return cfg.value?.fields.filter(f => f.group === group && visible(f)) || [] }
function flip(group: string) { expanded.value = expanded.value.includes(group) ? expanded.value.filter(g => g !== group) : [...expanded.value,group] }
function editBatch() {
  values.value = {...batch.value?.values}
  display.value = batch.value?.display?.filter(id => cfg.value?.fields.some(f => f.id === id && f.active)) ?? null
  edit.value = true; showSelection.value = false; error.value = ''
  uni.setNavigationBarTitle({title:no.value ? '编辑批次' : '新建批次'})
}
async function reload() {
  error.value = ''
  try {
    const [config,record] = await Promise.all([getConfig(),no.value ? getBatch(no.value) : Promise.resolve(undefined)])
    cfg.value = config; batch.value = record
    if (!record) editBatch()
    else { edit.value = false; uni.setNavigationBarTitle({title:'批次详情'}) }
  } catch (e) { cfg.value = undefined; batch.value = undefined; error.value = errorText(e) }
}
onLoad((options) => { no.value = String(options?.no || '') })
onShow(async () => {
  if (!edit.value || !cfg.value) { await reload(); return }
  // Returning from the camera or photo preview must preserve the current draft.
  try { await getConfig() } catch (e) { error.value = errorText(e); if (e instanceof MiniRequestError && [401,403].includes(e.statusCode)) cfg.value = undefined }
})
async function photo(f: Field) {
  if (busy.value) return
  busy.value = true
  try { values.value[f.id] = (await choosePhoto()).id }
  catch(e) { if (!String((e as {errMsg?:string})?.errMsg).includes('cancel')) error.value = errorText(e) }
  finally { busy.value = false }
}
function setMode(custom: boolean) { display.value = custom ? display.value ?? [...(cfg.value?.defaults || [])] : null }
function updateInput(id: string, event: unknown) {
  values.value[id] = (event as {detail: {value: string}}).detail.value
}
function linked(id: string) { const value = values.value[id]; return Array.isArray(value) ? value : [] }
async function save() {
  if (!cfg.value || busy.value) return
  error.value = ''; busy.value = true
  try {
    const active: Record<string,Value> = {}
    for (const field of cfg.value.fields) {
      const v = values.value[field.id]
      if (!field.active || !hasValue(v)) continue
      if (field.kind === 'number' && (String(v).trim() === '' || !Number.isFinite(Number(v)))) throw new Error('请填写有效数字：' + field.name)
      active[field.id] = field.kind === 'number' ? Number(v) : v
    }
    batch.value = await saveBatch(no.value,{ version:batch.value?.version || 0, config_version:cfg.value.version, request_id:requestID, values:active, display:display.value })
    no.value = batch.value.no; edit.value = false
    uni.setNavigationBarTitle({title:'批次详情'}); uni.showToast({title:'已保存'})
  } catch(e) { error.value = errorText(e) }
  finally { busy.value = false }
}
async function refresh() {
  if (!edit.value || (await uni.showModal({title:'重新读取？',content:'当前未保存的录入会被清除。'})).confirm) await reload()
}
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <view class="green-page">
    <view v-if="error" class="error">{{ error }}　<text @tap="refresh">重新读取</text></view>
    <template v-if="cfg">
      <view class="section"><text class="title">{{ no || '新建批次' }}</text><text v-if="!no" class="muted">批次号将在保存后生成</text></view>
      <view v-for="group in groups" :key="group" class="section">
        <text class="label" @tap="flip(group)">{{ group }} {{ edit ? (expanded.includes(group) ? '⌃' : '⌄') : '' }}</text>
        <template v-if="!edit || expanded.includes(group)">
          <view v-for="f in fieldsIn(group)" :key="f.id">
            <view v-if="!edit && batch" class="row"><text class="field-name">{{ f.name }}{{ f.active ? '' : '（历史）' }}</text><BatchValue :field="f" :value="batch.values[f.id]" /></view>
            <template v-else>
              <text class="muted">{{ f.name }}{{ f.id==='quantity' ? '（kg）' : '' }}</text>
              <view v-if="f.id==='fruit_date'" class="row"><picker mode="date" @change="values[f.id]=$event.detail.value">{{ values[f.id] || '选择日期' }} ›</picker><text v-if="values[f.id]" @tap="delete values[f.id]">清除</text></view>
              <view v-else-if="f.kind==='image'"><BatchValue v-if="values[f.id]" :field="f" :value="values[f.id]" /><button size="mini" :disabled="busy" @tap="photo(f)">选择照片</button><text v-if="values[f.id]" class="action" @tap="delete values[f.id]">移除照片</text></view>
              <BatchLinks v-else-if="f.kind==='link'" :current="no" :selected="linked(f.id)" @change="values[f.id]=$event" />
              <view v-else><input :value="String(values[f.id] ?? '')" :type="f.id==='quantity' ? 'digit' : 'text'" :placeholder="'填写'+f.name" maxlength="4000" @input="updateInput(f.id,$event)" /></view>
            </template>
          </view>
        </template>
      </view>
      <template v-if="edit">
        <view class="section">
          <text class="label" @tap="showSelection=!showSelection">本批次展示字段 · {{ display===null ? '跟随默认' : '自定义' }} ›</text>
          <template v-if="showSelection"><view class="toolbar"><button :class="{primary:display===null}" @tap="setMode(false)">跟随默认</button><button :class="{primary:display!==null}" @tap="setMode(true)">自定义</button></view>
            <FieldSelection v-if="display!==null" :fields="cfg.fields" :selected="display" @change="display=$event" />
          </template>
        </view>
        <button class="primary" :loading="busy" :disabled="busy" @tap="save">保存批次</button>
      </template>
      <button v-else class="primary" @tap="editBatch">编辑批次</button>
    </template>
  </view>
</template>
<style src="./green.css"></style>
