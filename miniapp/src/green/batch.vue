<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref, watch, reactive, onUnmounted } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import { MiniRequestError } from '../api/client'
import { type Batch, type Config, type Field, type Value, hasValue, inheritedDisplay, isDateField, orderedGroups, cardStyle, regularChoice, employeeName, localTime } from '../utils/greenBatch'
import { findTags, getConfig, getBatch, saveBatch, previewNumber, errorText } from './api'
import { registerTableDraft, type LocalTable, draftPayload } from './records'
import { useSessionStore } from '../stores/session'
import CardEditor from './CardEditor.vue'
import BatchValue from './BatchValue.vue'
import FieldSelection from './FieldSelection.vue'
import RenumberBatch from './RenumberBatch.vue'
const no = ref('')
const copyFrom = ref('')
const draftTitle = computed(() => copyFrom.value ? '复制批次' : '新建批次')
const cfg = ref<Config>()
const batch = ref<Batch>()
const note=ref('')
const values = ref<Record<string,Value>>({})
const textValues = ref<Record<string,string>>({})
const display = ref<string[] | null>(null)
const edit = ref(false)
const busy = ref(false)
const changingNumber = ref(false)
let readRevision = 0
const error = ref('')
const editingCard=ref('')
const legacyHints=ref<Record<string,string>>({})
const showSelection = ref(false)
const requestID = Date.now().toString(36) + '-' + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2)
const tableDrafts=reactive<Record<string,LocalTable>>({})
const session=useSessionStore()
const dispose=registerTableDraft(requestID,session.token,tableDrafts)
onUnmounted(dispose)
const preview = ref('')
const previewMessage = ref('')
const revision = ref(0)
const rule = computed(() => cfg.value?.rule || [])
const textParts = computed(() => rule.value.filter(part => part.kind === 'text'))
const dimensionParts = computed(() => rule.value.filter(part => part.kind !== 'text'))
const selectedValues = computed<Record<string,Value>>(() =>
  Object.fromEntries(dimensionParts.value.filter(part=>hasValue(values.value[part.field])).map(part => [part.field, values.value[part.field]])))
const issuedParts = computed(() => (batch.value?.issued || []).map(part => ({
  field: part.field, name: part.field_name, kind: part.kind,
  value: part.value ?? part.tag?.name ?? '',
  segment: part.segment ?? (part.code || '') + (part.tag?.code || ''),
})))
const needsPreview = computed(() => !no.value && !!rule.value.length)
watch(() => JSON.stringify([needsPreview.value, cfg.value?.version, revision.value, selectedValues.value, textValues.value]), (_, __, invalidate) => {
  preview.value = ''
  previewMessage.value = ''
  if (!needsPreview.value || !cfg.value) return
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
const groups = computed(() => {
  if (!cfg.value) return []
  const visibleGroups = new Set(cfg.value.fields.filter(visible).map(f => f.group))
  return orderedGroups(cfg.value).filter(group => visibleGroups.has(group))
})
function cardText(f:Field){
 const value=values.value[f.id]
 if(f.kind==='image')return (Array.isArray(value)?value.length:1)+' 张照片'
 if(Array.isArray(value))return f.kind==='link'?value.length+' 个批次':value.join('、')
 return f.id==='quantity'?value+' kg':value
}
function visible(f: Field) { return edit.value ? f.active : (f.kind==='table' && (f.active || !!batch.value?.table_fields?.includes(f.id))) || hasValue(batch.value?.values[f.id]) }
function fieldsIn(group: string) { return cfg.value?.fields.filter(f => f.group === group && visible(f)) || [] }
function openTable(field:string){
 const context=no.value?'batch='+encodeURIComponent(no.value):'draft='+encodeURIComponent(requestID)
 uni.navigateTo({url:'/green/instance?'+context+'&field='+encodeURIComponent(field)})
}
async function openCard(id:string) {
 const previous=cfg.value?.fields.find(f=>f.id===editingCard.value)
 if(editingCard.value && editingCard.value!==id && (!previous?.multiple || previous.kind==='image') && !(await uni.showModal({title:'切换维度？',content:'当前卡片的修改尚未保存。',confirmText:'切换'})).confirm) return
 editingCard.value=id
}
function updateCard(id:string,value?:Value) {
 if(value===undefined) delete values.value[id]
 else values.value[id]=value
 delete legacyHints.value[id]
}
function commitCard(id:string,value?:Value){
 updateCard(id,value)
 editingCard.value=''
}
async function startDraft(source?: Batch) {
  legacyHints.value={};editingCard.value=''
  for(const key of Object.keys(tableDrafts)) delete tableDrafts[key]
  note.value = source?.note ?? ''
  values.value = {...source?.values}
  textValues.value = {}
  if (!no.value && source) {
    for(const field of cfg.value?.fields || []) {
      if(field.kind==='table'){delete values.value[field.id];continue}
      if(!field.active || (field.kind!=='range' && !cfg.value?.tag_fields?.includes(field.id)) || !hasValue(values.value[field.id])) continue
      const original=values.value[field.id]
      const names=Array.isArray(original)?original:[String(original)]
      const kept:string[]=[],missing:string[]=[]
      for(const name of names){
        if(field.kind==='range' && regularChoice(field,name)){kept.push(name);continue}
        const tags=await findTags(field.id,name.trim(),1)
        if(tags.some(t=>t.name===name.trim()))kept.push(name)
        else missing.push(name)
      }
      if(missing.length)legacyHints.value[field.id]=missing.join('、')
      if(!kept.length)delete values.value[field.id]
      else values.value[field.id]=field.multiple?kept:kept[0]
    }
    for (const part of textParts.value) {
      const old = source.issued?.find(issued => issued.kind === 'text' && issued.field === part.field)
      if (old?.value !== undefined) textValues.value[part.field] = old.value
    }
  }
  display.value = source?.display?.filter(id => cfg.value?.fields.some(f => f.id === id && f.active)) ?? null
  edit.value = true; showSelection.value = false; error.value = ''
  uni.setNavigationBarTitle({title:no.value ? '编辑批次' : draftTitle.value})
}
function acceptNumber(record: Batch) {
  ++readRevision
  no.value = record.no
  batch.value = record
  changingNumber.value = false
  error.value = ''
  uni.showToast({title:'批次号已更新'})
}
async function reload() {
  const read = ++readRevision
  changingNumber.value = false
  error.value = ''
  try {
    const lookup = no.value || copyFrom.value
    const [config,record] = await Promise.all([getConfig(),lookup ? getBatch(lookup) : Promise.resolve(undefined)])
    if (read !== readRevision) return
    cfg.value = config; batch.value = no.value ? record : undefined
    if (!no.value) await startDraft(record)
    else { edit.value = false; uni.setNavigationBarTitle({title:'批次详情'}) }
  } catch (e) {
    if (read !== readRevision) return
    cfg.value = undefined; batch.value = undefined; error.value = errorText(e)
  }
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
  if (changingNumber.value) return
  if (!edit.value || !cfg.value) { await reload(); return }
  // Returning from the camera or photo preview must preserve the current draft.
  try { await getConfig() } catch (e) { error.value = errorText(e); if (e instanceof MiniRequestError && [401,403].includes(e.statusCode)) cfg.value = undefined }
})
function setMode(custom: boolean) {
  if (!custom) display.value = null
  else if (!display.value && cfg.value) {
    display.value = [...inheritedDisplay(cfg.value, {values: values.value, filled_table_fields: batch.value?.filled_table_fields})]
  }
}
function inputValue(event: unknown) {
  return (event as {detail: {value: string}}).detail.value
}
async function save() {
  if (!cfg.value || busy.value || (needsPreview.value && !preview.value)) return
  const openField=cfg.value.fields.find(f=>f.id===editingCard.value)
  if(editingCard.value && !(openField?.id==='rack' && openField.scan_qr && openField.multiple)) {error.value='请先保存或取消正在编辑的卡片';return}
  error.value = ''; busy.value = true
  try {
    const active: Record<string,Value> = {}
    for (const field of cfg.value.fields) {
      const v = values.value[field.id]
      if (!field.active || field.kind==='table' || !hasValue(v)) continue
      if (field.kind === 'number' && (String(v).trim() === '' || !Number.isFinite(Number(v)))) throw new Error('请填写有效数字：' + field.name)
      active[field.id] = field.kind === 'number' ? Number(v) : v
    }
    batch.value = await saveBatch(no.value,{ note:note.value, version:batch.value?.version || 0, config_version:cfg.value.version, copy_from:copyFrom.value || undefined, request_id:requestID, ...(!no.value ? {tables:draftPayload(tableDrafts)} : {}), values:active, ...(!no.value && textParts.value.length ? {text_values:{...textValues.value}} : {}), display:display.value })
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
    <view v-if="cfg || error" class="batch-header">
      <template v-if="cfg">
        <view class="batch-heading">
          <view class="batch-identity">
            <text v-if="no" class="title">{{ no }}</text>
            <text v-else-if="!needsPreview" class="label">批次号将在保存后生成</text>
            <text v-else class="label">{{ preview ? '预计批次号　'+preview : previewMessage ? '批次号预览失败' : '读取预计批次号…' }}</text>
            <button v-if="!edit && batch" class="renumber-open" @tap="changingNumber=true">修改批次号</button>
          </view>
          <button v-if="edit" class="primary batch-action" :loading="busy" :disabled="busy || (needsPreview && !preview)" @tap="save">保存批次</button>
          <button v-else-if="batch" class="primary batch-action" @tap="startDraft(batch)">编辑批次</button>
        </view>
        <text v-if="copyFrom" class="muted">复制自 {{ copyFrom }}</text>
        <view v-if="needsPreview && previewMessage" class="error">{{ previewMessage }} <text @tap="revision++">重试</text>　<text @tap="refresh">重新读取</text></view>
        <text v-else-if="needsPreview" class="muted">请按保存成功后的正式批次号写袋。</text>
      </template>
      <view v-if="error" class="error">{{ error }}　<text @tap="refresh">重新读取</text></view>
    </view>
    <template v-if="cfg">
      <RenumberBatch v-if="changingNumber && batch" :config="cfg" :batch="batch"
        @close="changingNumber=false" @changed="acceptNumber" @refresh="reload" />
      <view v-for="group in groups" :key="group" class="section">
        <text class="label">{{ group }}</text>
        <view class="dimension-grid">
          <view v-for="f in fieldsIn(group)" :key="f.id" class="dimension-card" :class="{editing:editingCard===f.id}" :style="cardStyle(f)">
            <view v-if="f.kind==='table' && (f.active || batch?.table_fields?.includes(f.id))" class="card-heading" @tap.stop="openTable(f.id)"><text class="card-name">{{ f.name }}</text><text class="batch-link">{{ !no && tableDrafts[f.id] ? tableDrafts[f.id].template.name+' · '+tableDrafts[f.id].rows.length+' 行' : '打开表格' }} ›</text></view>
            <template v-else-if="edit && isDateField(f)">
              <picker mode="date" fields="day" :value="String(values[f.id] ?? '')" @change="updateCard(f.id,$event.detail.value)">
                <view class="card-heading"><text class="card-name">{{ f.name }}</text><text class="card-content">{{ values[f.id] || '选择日期' }} ›</text></view>
              </picker>
              <button v-if="hasValue(values[f.id])" class="clear-date" :aria-label="'清除'+f.name" @tap="updateCard(f.id)">清除</button>
            </template>
            <view v-else-if="edit" class="card-heading" @tap="openCard(f.id)">
              <text class="card-name">{{ f.name }}</text>
              <text v-if="hasValue(values[f.id])" class="card-content">{{ cardText(f) }}</text>
              <text v-if="legacyHints[f.id]" class="card-content">原值：{{ legacyHints[f.id] }} · 待选择</text>
            </view>
            <CardEditor v-if="edit && editingCard===f.id" :field="f" :value="values[f.id]" :hint="legacyHints[f.id]" :tagged="!!cfg.tag_fields?.includes(f.id)" :current="no" @update="updateCard(f.id,$event)" @commit="commitCard(f.id,$event)" @cancel="editingCard=''" />
            <template v-if="!edit && batch && hasValue(batch.values[f.id])"><text class="card-name">{{ f.legacy_kind ? '历史值 · ' : '' }}{{ f.name }}{{ f.active ? '' : '（历史）' }}</text><BatchValue :field="f.legacy_kind ? {...f,kind:f.legacy_kind} : f" :value="batch.values[f.id]" /></template>
          </view>
        </view>
      </view>
      <view v-if="edit || batch?.note" class="section">
        <text class="label">批次备注</text>
        <textarea v-if="edit" class="batch-note-input" :value="note" :maxlength="-1" auto-height placeholder="填写备注（选填）" @input="note=inputValue($event)" />
        <text v-else class="batch-note-text">{{ batch?.note }}</text>
      </view>
      <view v-if="issuedParts.length" class="section">
        <text class="label">上次自动发号时的编号明细</text>
        <view v-for="part in issuedParts" :key="part.field" class="row">
          <text>{{ part.name }} · {{ part.value }}</text>
          <text v-if="part.segment !== part.value">{{ part.segment }}</text>
        </view>
      </view>
      <template v-if="edit">
        <view class="section">
          <text class="label" @tap="showSelection=!showSelection">本批次展示字段 · {{ display===null ? '跟随策略' : '自定义' }} ›</text>
          <template v-if="showSelection">
            <text class="muted">本批次自定义优先。跟随策略时，优先跟随当前分类，未设置时用默认展示。</text>
            <view class="toolbar"><button :class="{primary:display===null}" @tap="setMode(false)">跟随策略</button><button :class="{primary:display!==null}" @tap="setMode(true)">自定义</button></view>
            <FieldSelection v-if="display!==null" :fields="cfg.fields" :selected="display" @change="display=$event" />
          </template>
        </view>
        <view v-if="!no && textParts.length" class="section">
          <text class="label">批次号自定义文本</text>
          <view v-for="part in textParts" :key="part.field">
            <text class="muted">{{ part.name }}</text>
            <input :value="textValues[part.field] || ''" :placeholder="'填写'+part.name" maxlength="60" @input="textValues[part.field]=inputValue($event)" />
          </view>
        </view>
      </template>
      <template v-else>
        <view v-if="batch?.corrections?.length" class="section">
          <text class="label">更正记录</text>
          <view v-for="(change,index) in batch.corrections" :key="index">
            <text>{{ change.name }}　{{ change.before }} → {{ change.after }}</text>
            <text class="muted">{{ employeeName(change.actor) }}　{{ localTime(change.at) }}</text>
          </view>
        </view>
      </template>
    </template>
  </view>
</template>
<style>
@import "./green.css";
.batch-header {position:sticky;top:0;z-index:10;margin:-24rpx -24rpx 20rpx;padding:20rpx 28rpx;background:white;border-bottom:1rpx solid #dce5df}
.batch-heading {display:flex;align-items:flex-start;justify-content:space-between;gap:16rpx}
.batch-identity {min-width:0;padding-top:14rpx}
.batch-identity .title,.batch-identity .label {margin:0;line-height:48rpx;max-height:144rpx;overflow-y:auto;word-break:break-all}
.batch-header .muted {margin:6rpx 0 0;max-height:72rpx;line-height:36rpx;overflow-y:auto;word-break:break-all}
.green-page .batch-action {flex:none;margin:0;padding:0 28rpx;line-height:80rpx;border-radius:14rpx;white-space:nowrap;font-weight:600}
.green-page .batch-action[disabled] {opacity:.55}
.green-page .renumber-open {margin:0;padding:0;background:transparent;color:#206349;font-size:26rpx;line-height:64rpx;text-align:left;width:fit-content}
.batch-action::after,.renumber-open::after {border:0}
.dimension-card .clear-date {margin:0;padding:8rpx 0;background:transparent;color:inherit;text-align:left;line-height:1.5;font-size:24rpx}
.clear-date::after {border:none}
.batch-note-input {width:100%;min-height:80rpx;box-sizing:border-box}
.batch-note-text {white-space:pre-wrap;overflow-wrap:anywhere}
</style>
