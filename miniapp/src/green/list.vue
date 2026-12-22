<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref } from 'vue'
import { onHide, onReachBottom, onShow } from '@dcloudio/uni-app'
import { useSessionStore } from '../stores/session'
import { cardStyle, cardFields, detailPath, type Batch, type Config } from '../utils/greenBatch'
import BatchValue from './BatchValue.vue'
import { deleteBatch, errorText, findBatches, getConfig } from './api'
const session = useSessionStore()
const canConfigure = computed(() => session.permissions.includes('green_batches.configure'))
const config = ref<Config>()
const rows = ref<Batch[]>([])
const query = ref('')
let applied = ''
let generation = 0
let page = 0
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
async function load(reset = true) {
  if (!reset && (loading.value || !more.value)) return
  const current = ++generation
  if (reset) { resetSwipe(); rows.value = []; page = 0; config.value = undefined; applied = query.value.trim(); more.value = false }
  loading.value = true; error.value = ''
  try {
    const [cfg, list] = await Promise.all([reset ? getConfig() : config.value!, findBatches(applied, page + 1)])
    if (current !== generation) return
    config.value = cfg; rows.value = [...rows.value, ...list]; page++; more.value = list.length === 30
  } catch (e) { if (current === generation) error.value = errorText(e) }
  finally { if (current === generation) loading.value = false }
}
function go(url: string) { uni.navigateTo({url}) }
onShow(() => load()); onReachBottom(() => load(false))
onHide(() => { resetSwipe(); generation++; rows.value = []; config.value = undefined })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <view class="green-page">
    <view class="toolbar"><input v-model="query" placeholder="搜索批次号" confirm-type="search" @confirm="load()" /><text class="action" @tap="load()">搜索</text><text v-if="config" class="action" @tap="go('/green/tables')">表格管理</text><text v-if="canConfigure && config" class="action" @tap="go('/green/settings')">列表与维度设置</text></view>
    <view v-if="error" class="error" @tap="load()">{{ error }} · 重试</view>
    <template v-if="config">
      <view v-for="batch in rows" :key="batch.no" class="swipe-row"
        @touchstart="touchStart(batch.no,$event)" @touchmove="track(batch.no,$event.touches[0])"
        @touchend="touchEnd(batch.no,$event)" @touchcancel="cancelTouch" @tap="tapRow(batch,$event)">
        <view v-if="openNo===batch.no || dragging===batch.no" class="swipe-actions" :style="{width: actionWidth+'px'}">
          <button class="copy" data-action="copy" :disabled="removing">复制</button>
          <button class="delete" data-action="delete" :disabled="removing">删除</button>
        </view>
        <view class="section swipe-card" :class="{dragging:dragging===batch.no}"
          :style="{transform:'translateX('+(dragging===batch.no ? offset : openNo===batch.no ? -actionWidth : 0)+'px)'}">
          <text class="title">{{ batch.no }} ›</text>
          <view class="dimension-grid"><view v-for="field in cardFields(config,batch)" :key="field.id" class="dimension-card" :style="cardStyle(field)" :data-table="field.kind==='table' ? field.id : undefined"><template v-if="field.kind==='table'"><text class="card-name" :data-table="field.kind==='table' ? field.id : undefined">{{ field.name }}</text><text class="batch-link" :data-table="field.kind==='table' ? field.id : undefined">打开表格 ›</text></template><template v-else><text class="card-name">{{ field.name }}</text><BatchValue :field="field" :value="batch.values[field.id]" /></template></view></view>
          <view v-if="openNo===batch.no" class="swipe-cover" />
        </view>
      </view>
      <view v-if="!rows.length && !loading" class="blank">{{ query ? '没有匹配的批次' : '暂无加工批次' }}</view>
      <button v-if="more" :loading="loading" @tap="load(false)">加载更多</button>
      <button class="primary" @tap="go('/green/batch')">＋ 新建批次</button>
    </template>
    <text v-if="loading" class="muted">正在读取批次…</text>
  </view>
</template>
<style scoped>
@import "./green.css";

.swipe-row { position:relative; overflow:hidden; margin-bottom:20rpx; border-radius:16rpx; touch-action:pan-y; }
.swipe-card { position:relative; margin:0; min-height:88rpx; box-sizing:border-box; transition:transform .18s ease-out; }
.swipe-card.dragging { transition:none; }
.swipe-cover { position:absolute; inset:0; }
.swipe-actions { position:absolute; top:0; right:0; bottom:0; display:flex; }
.swipe-actions button { flex:1; margin:0; display:flex; align-items:center; justify-content:center; border:0; border-radius:0; color:white; }
.swipe-actions .copy { background:#28624a; }
.swipe-actions .delete { background:#a63631; }
</style>
