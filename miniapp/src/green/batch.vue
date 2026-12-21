<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref, watch } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import { MiniRequestError } from '../api/client'
import { type Batch, type Config, type Field, type RulePart, type Value, hasValue } from '../utils/greenBatch'
import { choosePhoto, getConfig, getBatch, saveBatch, previewNumber, errorText } from './api'
import TagPicker from './TagPicker.vue'
import BatchValue from './BatchValue.vue'
import BatchLinks from './BatchLinks.vue'
import FieldSelection from './FieldSelection.vue'
const no = ref('')
const copyFrom = ref('')
const draftTitle = computed(() => copyFrom.value ? '复制批次' : '新建批次')
const cfg = ref<Config>()
const batch = ref<Batch>()
const values = ref<Record<string,Value>>({})
const textValues = ref<Record<string,string>>({})
const display = ref<string[] | null>(null)
const edit = ref(false)
const busy = ref(false)
const error = ref('')
const expanded = ref<string[]>(['鲜果信息'])
const showSelection = ref(false)
const requestID = Date.now().toString(36) + '-' + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2)
const preview = ref('')
const previewMessage = ref('')
const revision = ref(0)
const rule = computed(() => cfg.value?.rule || [])
const textParts = computed(() => rule.value.filter(part => part.kind === 'text'))
const dimensionParts = computed(() => rule.value.filter(part => part.kind !== 'text'))
const selectedValues = computed<Record<string,Value>>(() =>
  Object.fromEntries(dimensionParts.value.map(part => [part.field, values.value[part.field]])))
const issuedParts = computed(() => (batch.value?.issued || []).map(part => ({
  field: part.field, name: part.field_name, kind: part.kind,
  value: part.value ?? part.tag?.name ?? '',
  segment: part.segment ?? (part.code || '') + (part.tag?.code || ''),
})))
function partName(part: RulePart) {
  return part.name || cfg.value?.fields.find(field => field.id === part.field)?.name || part.field
}
const missing = computed(() => rule.value.filter(part => part.kind === 'text'
  ? !textValues.value[part.field]?.trim()
  : !hasValue(values.value[part.field])).map(partName))
const needsPreview = computed(() => !no.value && !!rule.value.length)
function required(id: string) {
  return no.value ? !!batch.value?.issued?.some(p => p.field === id) : dimensionParts.value.some(p => p.field === id)
}
watch(() => JSON.stringify([needsPreview.value, cfg.value?.version, revision.value, selectedValues.value, textValues.value]), (_, __, invalidate) => {
  preview.value = ''
  previewMessage.value = ''
  if (!needsPreview.value || missing.value.length || !cfg.value) return
  let current = true
  const configVersion = cfg.value.version
  const selected = selectedValues.value
  const texts = {...textValues.value}
  const timer = setTimeout(async () => {
    try {
      const result = await previewNumber(configVersion, selected, texts)
      if (current) preview.value = result.no
    } catch (e) { if (current) previewMessage.value = errorText(e) }
  }, 100)
  invalidate(() => { current = false; clearTimeout(timer) })
})
function employeeName(actor: string) {
  const match = /^mini-employee:(\d+)(?::(.+))?$/.exec(actor)
  return match ? match[2] || '员工 ' + match[1] : actor
}
function localTime(iso: string) {
  const date = new Date(iso)
  const pad = (value: number) => String(value).padStart(2,'0')
  return date.getFullYear() + '-' + pad(date.getMonth()+1) + '-' + pad(date.getDate()) + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes())
}
const groups = computed(() => [...new Set((cfg.value?.fields || []).filter(visible).map(f => f.group))])
function visible(f: Field) { return edit.value ? f.active : hasValue(batch.value?.values[f.id]) }
function fieldsIn(group: string) { return cfg.value?.fields.filter(f => f.group === group && visible(f)) || [] }
function flip(group: string) { expanded.value = expanded.value.includes(group) ? expanded.value.filter(g => g !== group) : [...expanded.value,group] }
function startDraft(source?: Batch) {
  values.value = {...source?.values}
  textValues.value = {}
  if (!no.value && source) {
    for (const part of textParts.value) {
      const old = source.issued?.find(issued => issued.kind === 'text' && issued.field === part.field)
      if (old?.value !== undefined) textValues.value[part.field] = old.value
    }
  }
  display.value = source?.display?.filter(id => cfg.value?.fields.some(f => f.id === id && f.active)) ?? null
  edit.value = true; showSelection.value = false; error.value = ''
  uni.setNavigationBarTitle({title:no.value ? '编辑批次' : draftTitle.value})
}
async function reload() {
  error.value = ''
  try {
    const lookup = no.value || copyFrom.value
    const [config,record] = await Promise.all([getConfig(),lookup ? getBatch(lookup) : Promise.resolve(undefined)])
    cfg.value = config; batch.value = no.value ? record : undefined
    if (!no.value) startDraft(record)
    else { edit.value = false; uni.setNavigationBarTitle({title:'批次详情'}) }
  } catch (e) { cfg.value = undefined; batch.value = undefined; error.value = errorText(e) }
}
function routeBatchNo(value: unknown) {
  const raw = String(value || '')
  try { return decodeURIComponent(raw) } catch { return raw }
}
onLoad((options) => {
  no.value = routeBatchNo(options?.no)
  copyFrom.value = no.value ? '' : routeBatchNo(options?.copy_from)
})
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
function inputValue(event: unknown) {
  return (event as {detail: {value: string}}).detail.value
}
function linked(id: string) { const value = values.value[id]; return Array.isArray(value) ? value : [] }
async function save() {
  if (!cfg.value || busy.value || (needsPreview.value && !preview.value)) return
  error.value = ''; busy.value = true
  try {
    const active: Record<string,Value> = {}
    for (const field of cfg.value.fields) {
      const v = values.value[field.id]
      if (!field.active || !hasValue(v)) continue
      if (field.kind === 'number' && (String(v).trim() === '' || !Number.isFinite(Number(v)))) throw new Error('请填写有效数字：' + field.name)
      active[field.id] = field.kind === 'number' ? Number(v) : v
    }
    batch.value = await saveBatch(no.value,{ version:batch.value?.version || 0, config_version:cfg.value.version, copy_from:copyFrom.value || undefined, request_id:requestID, values:active, ...(!no.value && textParts.value.length ? {text_values:{...textValues.value}} : {}), display:display.value })
    no.value = batch.value.no; copyFrom.value = ''; edit.value = false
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
      <view class="section"><text class="title">{{ no || draftTitle }}</text><text v-if="copyFrom" class="muted">复制自 {{ copyFrom }}</text><template v-if="needsPreview">
        <text v-if="missing.length" class="muted">编号必填：{{ missing.join('、') }}</text>
        <view v-else-if="previewMessage" class="error">{{ previewMessage }} <text @tap="revision++">重试</text>　<text @tap="refresh">重新读取</text></view>
        <text v-else class="label">{{ preview ? '预计批次号　'+preview : '读取预计批次号…' }}</text>
        <text v-if="preview" class="muted">请按保存成功后的正式批次号写袋。</text>
      </template><text v-else-if="!no" class="muted">批次号将在保存后生成</text></view>
      <view v-if="edit && !no && textParts.length" class="section">
        <text class="label">批次号自定义文本</text>
        <view v-for="part in textParts" :key="part.field">
          <text class="muted">{{ part.name }} · 编号必填</text>
          <input :value="textValues[part.field] || ''" :placeholder="'填写'+part.name" maxlength="60" @input="textValues[part.field]=inputValue($event)" />
        </view>
      </view>
      <view v-for="group in groups" :key="group" class="section">
        <text class="label" @tap="flip(group)">{{ group }} {{ edit ? (expanded.includes(group) ? '⌃' : '⌄') : '' }}</text>
        <template v-if="!edit || expanded.includes(group)">
          <view v-for="f in fieldsIn(group)" :key="f.id">
            <view v-if="!edit && batch" class="row"><text class="field-name">{{ f.name }}{{ f.active ? '' : '（历史）' }}</text><BatchValue :field="f" :value="batch.values[f.id]" /></view>
            <template v-else>
              <text class="muted">{{ f.name }}{{ f.id==='quantity' ? '（kg）' : '' }}{{ required(f.id) ? ' · 编号必填' : '' }}</text>
              <view v-if="f.id==='fruit_date'" class="row"><picker mode="date" @change="values[f.id]=$event.detail.value">{{ values[f.id] || '选择日期' }} ›</picker><text v-if="values[f.id]" @tap="delete values[f.id]">清除</text></view>
              <view v-else-if="f.kind==='image'"><BatchValue v-if="values[f.id]" :field="f" :value="values[f.id]" /><button size="mini" :disabled="busy" @tap="photo(f)">选择照片</button><text v-if="values[f.id]" class="action" @tap="delete values[f.id]">移除照片</text></view>
              <BatchLinks v-else-if="f.kind==='link'" :current="no" :selected="linked(f.id)" @change="values[f.id]=$event" />
              <TagPicker v-else-if="cfg.tag_fields?.includes(f.id)" :field="f.id" :value="String(values[f.id] ?? '')" :required="required(f.id)" @select="values[f.id]=$event.name" @updated="revision++" @clear="delete values[f.id]" />
              <view v-else><input :value="String(values[f.id] ?? '')" :type="f.id==='quantity' ? 'digit' : 'text'" :placeholder="'填写'+f.name" maxlength="4000" @input="values[f.id]=inputValue($event)" /></view>
            </template>
          </view>
        </template>
      </view>
      <view v-if="issuedParts.length" class="section">
        <text class="label">发号时的编号明细</text>
        <view v-for="part in issuedParts" :key="part.field" class="row">
          <text>{{ part.name }} · {{ part.value }}</text>
          <text v-if="part.segment !== part.value">{{ part.segment }}</text>
        </view>
      </view>
      <template v-if="edit">
        <view class="section">
          <text class="label" @tap="showSelection=!showSelection">本批次展示字段 · {{ display===null ? '跟随默认' : '自定义' }} ›</text>
          <template v-if="showSelection"><view class="toolbar"><button :class="{primary:display===null}" @tap="setMode(false)">跟随默认</button><button :class="{primary:display!==null}" @tap="setMode(true)">自定义</button></view>
            <FieldSelection v-if="display!==null" :fields="cfg.fields" :selected="display" @change="display=$event" />
          </template>
        </view>
        <button class="primary" :loading="busy" :disabled="busy || (needsPreview && !preview)" @tap="save">保存批次</button>
      </template>
      <template v-else>
        <view v-if="batch?.corrections?.length" class="section">
          <text class="label">更正记录</text>
          <view v-for="(change,index) in batch.corrections" :key="index">
            <text>{{ change.name }}　{{ change.before }} → {{ change.after }}</text>
            <text class="muted">{{ employeeName(change.actor) }}　{{ localTime(change.at) }}</text>
          </view>
        </view>
        <button class="primary" @tap="startDraft(batch)">编辑批次</button>
      </template>
    </template>
  </view>
</template>
<style src="./green.css"></style>
