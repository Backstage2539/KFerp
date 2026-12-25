<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref } from 'vue'
import { onHide, onReachBottom, onShow } from '@dcloudio/uni-app'
import { fetchMe,logoutEmployee } from '../api/customerPortal'
import { isUnauthorizedRequestError } from '../api/client'
import { useSessionStore } from '../stores/session'
import { localTime, cardStyle, cardFields, detailPath, type Batch, type Config } from '../utils/greenBatch'
import LedgerFilter from './LedgerFilter.vue'
import { scanRack } from './rackScan'
import BatchValue from './BatchValue.vue'
import MilestoneTrack from './MilestoneTrack.vue'
import { milestoneTracks } from './milestones'
import { deleteBatch, errorText, queryBatches, exportBatches, getConfig } from './api'
const session = useSessionStore()
const canConfigure = computed(() => session.permissions.includes('green_batches.configure'))
const external=computed(()=>session.accountType==='green_external' || session.token?.startsWith('gx_'))
async function signOut(){try{await logoutEmployee(session.token)}catch(e){if(!isUnauthorizedRequestError(e)){error.value=errorText(e);return}}session.logout();uni.reLaunch({url:'/pages/login/login'})}
const config = ref<Config>()
const rows = ref<Batch[]>([])
const tracks = computed(() => config.value ? milestoneTracks(config.value, rows.value) : [])
const query = ref('')
let applied = ''
let generation = 0
let cursor = ''
const sortIndex=ref(0)
const sorts=['添加日期 · 最新优先','添加日期 · 最早优先','更新日期 · 最新优先','更新日期 · 最早优先']
const filters=ref<Record<string,string>>({})
const showFilters=ref(false)
const showExport=ref(false),photos=ref(false),exporting=ref(false)
function setFilter(id:string,name:string){const next={...filters.value};if(name)next[id]=name;else delete next[id];filters.value=next;void load()}
function setPhotos(event:unknown){photos.value=(event as {detail:{value:boolean}}).detail.value}
async function doExport(){if(exporting.value)return;exporting.value=true;try{await exportBatches(photos.value);showExport.value=false}catch(e){error.value=errorText(e)}finally{exporting.value=false}}

const scanning = ref(false)
let cameraSession: string | undefined
let returningFromCamera = false

async function scanFilter() {
  if (scanning.value) return
  scanning.value = true
  const token = session.token
  cameraSession = token
  try {
    const rack = await scanRack()
    if (rack === undefined || session.token !== token) return
    filters.value = {...filters.value, rack}
    await load(true, true)
  } catch (e) {
    if (session.token === token) uni.showToast({title:errorText(e),icon:'none'})
  } finally {
    scanning.value = false
  }
}

const more = ref(false)
const loading = ref(false)
const error = ref('')
const openNo = ref('')
const dragging = ref('')
const offset = ref(0)
const actionWidth = 144
const removing = ref(false)
type Point = { clientX: number; clientY: number }
type Action = 'copy' | 'delete'
type TargetEvent = { target: EventTarget | { dataset: { action?: string; table?: string } } | null }
type Press = { no: string; action?: Action }
type Gesture = Press & { start: Point; axis?: 'horizontal' | 'vertical' }
let gesture: Gesture | undefined
let completedTap: Press | undefined

function actionOn({ target }: TargetEvent): Action | undefined {
  const action = target && 'dataset' in target && target.dataset.action
  return action === 'copy' || action === 'delete' ? action : undefined
}
function cancelTouch() {
  gesture = undefined
  completedTap = undefined
  dragging.value = ''
}
function resetSwipe() {
  cancelTouch()
  openNo.value = ''
}
function touchStart(no: string, event: TargetEvent & { touches: ArrayLike<Point> }) {
  cancelTouch()
  if (openNo.value !== no) openNo.value = ''
  if (event.touches.length !== 1) return
  const action = actionOn(event)
  if (action && openNo.value !== no) return
  const { clientX, clientY } = event.touches[0]
  gesture = { no, action, start: { clientX, clientY } }
}
function track(no: string, point?: Point) {
  if (gesture?.no !== no || !point) return 0
  const dx = point.clientX - gesture.start.clientX
  const dy = point.clientY - gesture.start.clientY
  if (!gesture.axis && Math.max(Math.abs(dx), Math.abs(dy)) > 8) {
    gesture.axis = Math.abs(dx) > Math.abs(dy) ? 'horizontal' : 'vertical'
  }
  if (gesture.axis === 'horizontal') {
    dragging.value = no
    offset.value = Math.max(-actionWidth, Math.min(0, dx - (openNo.value === no ? actionWidth : 0)))
  }
  return dx
}
function touchEnd(no: string, event: TargetEvent & { changedTouches: ArrayLike<Point> }) {
  if (gesture?.no !== no || !event.changedTouches.length) { cancelTouch(); return }
  const dx = track(no, event.changedTouches[0])
  if (gesture.axis === 'horizontal') {
    if (dx < -30) openNo.value = no
    if (dx > 30) openNo.value = ''
  } else if (!gesture.axis && gesture.action === actionOn(event)) {
    completedTap = { no, action: gesture.action }
  }
  gesture = undefined
  dragging.value = ''
}
// Keep event bindings on the stationary row. Conditional button handlers can reuse
// an in-flight touchmove binding in mp-weixin when the actions are first rendered.
function tapRow(batch: Batch, event: TargetEvent) {
  const press = completedTap
  completedTap = undefined
  const action = actionOn(event)
  if (press?.no !== batch.no || press.action !== action) return
  if (action && openNo.value !== batch.no) return
  if (action === 'delete') return remove(batch)
  if (action === 'copy') {
    resetSwipe()
    go('/green/batch?copy_from=' + encodeURIComponent(batch.no))
  } else if (openNo.value) {
    resetSwipe()
  } else {
    const table = event.target && 'dataset' in event.target && event.target.dataset.table
    go(table ? '/green/instance?batch=' + encodeURIComponent(batch.no) + '&field=' + encodeURIComponent(table) : detailPath(batch.no))
  }
}
async function remove(batch: Batch) {
  if (removing.value) return
  removing.value = true
  resetSwipe()
  try {
    const result = await uni.showModal({
      title: '删除批次？', content: '确认删除批次 ' + batch.no + '？删除后原批次号会保留占用。',
      confirmText: '删除', confirmColor: '#a63631',
    })
    if (!result.confirm) return
    await deleteBatch(batch.no, batch.version)
    uni.showToast({title:'已删除'})
    await load()
  } catch (e) { error.value = errorText(e) }
  finally { removing.value = false }
}
async function load(reset = true, keepSearch = false) {
  if (!reset && (loading.value || !more.value)) return
  const current = ++generation
  if (reset) { resetSwipe(); rows.value = []; cursor = ''; if (!keepSearch) applied = query.value.trim(); more.value = false }
  loading.value = true; error.value = ''
  try {
    if(reset && external.value){
      const token=session.token, me=await fetchMe(token)
      if(current!==generation || session.token!==token)return
      session.applyContext(me)
    }
    const [cfg, list] = await Promise.all([reset ? getConfig() : config.value!, queryBatches(applied,sortIndex.value<2?'created':'updated',sortIndex.value%2?'asc':'desc',cursor,filters.value)])
    if (current !== generation) return
    config.value = cfg; const seen=new Set(rows.value.map(row=>row.no)); rows.value = [...rows.value, ...list.rows.filter(row=>!seen.has(row.no))]; cursor=list.next; more.value=!!cursor
  } catch (e) { if (current === generation) {
    error.value=errorText(e)
    if(external.value && isUnauthorizedRequestError(e)){session.clearSession(true);uni.reLaunch({url:'/pages/login/login'})}
  } }
  finally { if (current === generation) loading.value = false }
}
function go(url: string) { uni.navigateTo({url}) }
onShow(async () => {
  if (returningFromCamera && cameraSession === session.token) {
    returningFromCamera = false
    try { await getConfig() }
    catch (e) { if (isUnauthorizedRequestError(e)) await load() }
    return
  }
  returningFromCamera = false
  await load()
})
onReachBottom(() => load(false))
onHide(() => {
  if (scanning.value && cameraSession === session.token) { returningFromCamera = true; return }
  resetSwipe(); generation++; rows.value = []; config.value = undefined
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <view class="green-page">
    <view v-if="config" class="list-actions">
      <button class="primary" @tap="go('/green/batch')">＋ 新建批次</button>
      <button class="scan-button" :disabled="scanning" @tap="scanFilter">扫一扫</button>
    </view>
    <view v-if="filters.rack && config" class="rack-filter">
      <text>{{ config.fields.find(f=>f.id==='rack')?.name || '晒架号' }} · {{ filters.rack }}</text>
      <text class="action" @tap="setFilter('rack','')">清除</text>
    </view>
    <view class="toolbar"><input v-model="query" placeholder="搜索批次号、标签或文本" confirm-type="search" @confirm="load()" /><text class="action" @tap="load()">搜索</text><text v-if="config" class="action" @tap="go('/green/tables')">表格管理</text><text v-if="canConfigure && config" class="action" @tap="go('/green/settings')">列表与维度设置</text></view>
    <view v-if="config" class="toolbar">
      <picker :value="sortIndex" :range="sorts" @change="sortIndex=Number($event.detail.value);load()"><text class="action">{{ sorts[sortIndex] }} ▾</text></picker>
      <text class="action" @tap="showFilters=!showFilters">筛选{{ Object.keys(filters).length || '' }}</text>
      <text class="action" @tap="showExport=!showExport">导出 Excel</text>
    </view>
    <LedgerFilter v-if="config && showFilters" :config="config" :filters="filters" @change="setFilter" />
    <view v-if="showExport" class="section"><text class="label">导出全部在册批次</text><label class="row">包含照片<switch :checked="photos" @change="setPhotos"/></label><button :loading="exporting" :disabled="exporting" @tap="doExport">导出 Excel</button></view>
    <view v-if="error" class="error" @tap="load()">{{ error }} · 重试</view>
    <template v-if="config">
      <view v-for="(batch, index) in rows" :key="batch.no" class="swipe-row"
        @touchstart="touchStart(batch.no,$event)" @touchmove="track(batch.no,$event.touches[0])"
        @touchend="touchEnd(batch.no,$event)" @touchcancel="cancelTouch" @tap="tapRow(batch,$event)">
        <view v-if="openNo===batch.no || dragging===batch.no" class="swipe-actions" :style="{width: actionWidth+'px'}">
          <button class="copy" data-action="copy" :disabled="removing">复制</button>
          <button class="delete" data-action="delete" :disabled="removing">删除</button>
        </view>
        <view class="section swipe-card" :class="{dragging:dragging===batch.no}"
          :style="{transform:'translateX('+(dragging===batch.no ? offset : openNo===batch.no ? -actionWidth : 0)+'px)'}">
          <text class="title">{{ batch.no }} ›</text>
          <text class="muted batch-updated">最后更新　{{ batch.updated_at ? localTime(batch.updated_at) : '时间未记录' }}</text>
          <MilestoneTrack :track="tracks[index]" />
          <view class="dimension-grid"><view v-for="field in cardFields(config,batch)" :key="field.id" class="dimension-card" :style="cardStyle(field)" :data-table="field.kind==='table' ? field.id : undefined"><template v-if="field.kind==='table'"><text class="card-name" :data-table="field.kind==='table' ? field.id : undefined">{{ field.name }}</text><text class="batch-link" :data-table="field.kind==='table' ? field.id : undefined">打开表格 ›</text></template><template v-else><text class="card-name">{{ field.name }}</text><BatchValue :field="field" :value="batch.values[field.id]" /></template></view></view>
          <view v-if="openNo===batch.no" class="swipe-cover" />
        </view>
      </view>
      <view v-if="!rows.length && !loading" class="blank">{{ query ? '没有匹配的批次' : '暂无加工批次' }}</view>
      <button v-if="more" :loading="loading" @tap="load(false)">加载更多</button>

    </template>
    <text v-if="loading" class="muted">正在读取批次…</text><button v-if="external" @tap="signOut">退出登录</button>
  </view>
</template>
<style scoped>
@import "./green.css";

.list-actions {display:flex; align-items:stretch; gap:16rpx; margin-bottom:16rpx}
.list-actions button {margin:0}
.list-actions .primary {flex:1}
.scan-button {color:#28624a; background:white}
.rack-filter {display:flex; align-items:center; gap:16rpx; margin:12rpx 0; overflow-wrap:anywhere}
.swipe-row { position:relative; overflow:hidden; margin-bottom:20rpx; border-radius:16rpx; touch-action:pan-y; }
.swipe-card { position:relative; margin:0; min-height:88rpx; box-sizing:border-box; transition:transform .18s ease-out; }
.swipe-card.dragging { transition:none; }
.swipe-cover { position:absolute; inset:0; }
.swipe-actions { position:absolute; top:0; right:0; bottom:0; display:flex; }
.swipe-actions button { flex:1; margin:0; display:flex; align-items:center; justify-content:center; border:0; border-radius:0; color:white; }
.swipe-actions .copy { background:#28624a; }
.swipe-actions .delete { background:#a63631; }
.batch-updated {display:block; margin:4rpx 0 10rpx}
</style>
