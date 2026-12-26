<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref } from 'vue'
import { onHide, onReachBottom, onShow } from '@dcloudio/uni-app'
import { fetchMe,logoutEmployee } from '../api/customerPortal'
import { isUnauthorizedRequestError } from '../api/client'
import { useSessionStore } from '../stores/session'
import { isDateField, localTime, cardStyle, cardFields, detailPath, type Batch, type Config } from '../utils/greenBatch'
import { quickFilterIds, validFilters } from './quickFilters'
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
const applied = ref('')
let queryOwner = session.token
let generation = 0
let cursor = ''
const sortIndex = ref(0)
const sorts = [
  {label:'最新添加', key:'created', order:'desc'},
  {label:'最早添加', key:'created', order:'asc'},
  {label:'最近更新', key:'updated', order:'desc'},
  {label:'最早更新', key:'updated', order:'asc'},
]
type Panel = 'sort' | 'manage' | 'filter' | 'export' | ''
const panel = ref<Panel>('')
const quickId = ref('')
const filters = ref<Record<string,string>>({})
const photos = ref(false)
const exporting = ref(false)
const fieldById = computed(() => new Map(config.value?.fields.map(f => [f.id, f])))
const quick = computed(() => config.value ? quickFilterIds(config.value).map(id => fieldById.value.get(id)!) : [])
const chips = computed(() => Object.entries(filters.value).map(([id,value]) => ({
  id, value, name: fieldById.value.get(id)?.name || (id === 'rack' ? '晒架号' : id),
})))
const filtered = computed(() => !!applied.value || chips.value.length > 0)
const dirty = computed(() => query.value.trim() !== applied.value)

function openPanel(next: Panel, id = '') {
  resetSwipe()
  quickId.value = id
  if (next === 'export') photos.value = false
  panel.value = next
}
function closePanel() { panel.value = '' }
function openPage(url: string) {
  closePanel()
  go(url)
}
function typeSearch(event: unknown) { query.value = (event as {detail: {value: string}}).detail.value }
function submitSearch(value: string) {
  query.value = value.trim()
  if (query.value === applied.value) return
  applied.value = query.value
  return load()
}
function clearQuery() {
  query.value = applied.value = ''
  return applyFilters({})
}
function applyFilters(next: Record<string,string>) {
  closePanel()
  if (next.rack !== scannedRack) scannedRack = undefined
  filters.value = next
  return load()
}
function applyQuickDate(id: string, date: string) {
  if (date && date !== filters.value[id]) return applyFilters({ ...filters.value, [id]: date })
}
function removeFilter(id: string) {
  const next = { ...filters.value }
  delete next[id]
  return applyFilters(next)
}
function chooseSort(index: number) {
  closePanel()
  if (sortIndex.value === index) return
  sortIndex.value = index
  return load()
}
function setPhotos(event:unknown) { photos.value=(event as {detail:{value:boolean}}).detail.value }
async function doExport() {
  if (exporting.value) return
  exporting.value = true
  try {
    await exportBatches(photos.value)
    closePanel()
  } catch (e) { uni.showToast({title:errorText(e),icon:'none'}) }
  finally { exporting.value = false }
}

const scanning = ref(false)
let cameraSession: string | undefined
let scannedRack: string | undefined
let returningFromCamera = false

async function scanFilter() {
  if (scanning.value || panel.value) return
  scanning.value = true
  const token = session.token
  cameraSession = token
  try {
    const rack = await scanRack()
    if (rack === undefined || session.token !== token) return
    scannedRack = rack
    filters.value = {...filters.value, rack}
    await load()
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
async function load(reset = true, refreshConfig = false) {
  if (!reset && (loading.value || !more.value || panel.value)) return
  const token = session.token
  if (queryOwner !== token) {
    queryOwner = token
    config.value = undefined
    query.value = applied.value = ''
    filters.value = {}
    scannedRack = undefined
    sortIndex.value = 0
    closePanel()
    reset = true
  }
  const current = ++generation
  const stale = () => current !== generation || token !== session.token
  if (reset) {
    resetSwipe()
    rows.value = []
    cursor = ''
    more.value = false
  }
  loading.value = true
  error.value = ''
  try {
    if (reset && external.value) {
      const me = await fetchMe(token)
      if (stale()) return
      session.applyContext(me)
    }
    const sort = sorts[sortIndex.value]
    const fetchList = () => queryBatches(applied.value, sort.key, sort.order, cursor, filters.value)
    // When returning from settings, discard retired criteria before querying.
    // An unfiltered first page still loads alongside configuration.
    const refresh = refreshConfig || !config.value
    const checkFilters = refresh && Object.keys(filters.value).length > 0
    const [cfg, first] = await Promise.all([
      refresh ? getConfig() : config.value!,
      checkFilters ? undefined : fetchList(),
    ])
    if (stale()) return
    if (checkFilters) {
      const valid = validFilters(cfg, filters.value)
      // A scanned rack can still be queried independently of the manual picker.
      if (scannedRack && filters.value.rack === scannedRack) valid.rack = scannedRack
      filters.value = valid
    }
    config.value = cfg
    const list = first ?? await fetchList()
    if (stale()) return
    const seen = new Set(rows.value.map(row => row.no))
    rows.value = [...rows.value, ...list.rows.filter(row => !seen.has(row.no))]
    cursor = list.next
    more.value = !!cursor
  } catch (e) {
    if (stale()) return
    error.value = errorText(e)
    if (external.value && isUnauthorizedRequestError(e)) {
      session.clearSession(true)
      uni.reLaunch({url:'/pages/login/login'})
    }
  } finally { if (current === generation) loading.value = false }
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
  await load(true, true)
})
onReachBottom(() => load(false))
onHide(() => {
  if (scanning.value && cameraSession === session.token) { returningFromCamera = true; return }
  closePanel(); resetSwipe(); generation++; rows.value = []; config.value = undefined
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <page-meta :page-style="panel ? 'overflow:hidden' : ''" />
  <view class="green-page batch-list">
    <template v-if="config">
      <view class="query-head">
        <view class="query-row">
          <view class="batch-search">
            <view class="search-icon" aria-hidden="true" />
            <input :value="query" placeholder="搜批次、标签或文本" placeholder-class="search-hint" confirm-type="search"
              @input="typeSearch" @confirm="submitSearch($event.detail.value)" />
            <button v-if="query" class="tool-button search-clear" aria-label="清除搜索" @tap="submitSearch('')">×</button>
            <button v-if="dirty" class="tool-button search-submit" @tap="submitSearch(query)">搜索</button>
            <button v-else class="tool-button scan-button" aria-label="扫一扫" :disabled="scanning" @tap="scanFilter">
              <view class="scan-icon" aria-hidden="true"><view class="scan-line" /></view>
            </button>
          </view>
          <button class="tool-button primary create-batch" @tap="go('/green/batch')"><text class="plus">＋</text>新建批次</button>
        </view>
        <view v-if="quick.length" class="quick-strip">
          <template v-for="item in quick" :key="item.id">
            <picker v-if="isDateField(item)" class="quick-date" mode="date" :value="filters[item.id]" :aria-label="item.name"
              @change="applyQuickDate(item.id, $event.detail.value)">
              <view class="tool-button quick-item" :class="{ 'is-active': filters[item.id] }">
                <text class="quick-name">{{ item.name }}</text><view class="down-arrow" />
              </view>
            </picker>
            <button v-else class="tool-button quick-item" :aria-label="item.name"
              :class="{ 'is-active': filters[item.id] }" @tap="openPanel('filter', item.id)">
              <text class="quick-name">{{ item.name }}</text><view class="down-arrow" />
            </button>
          </template>
          <button class="tool-button all-filters" :class="{ 'is-active': chips.length }" aria-label="全部筛选" @tap="openPanel('filter')">
            <view class="funnel-icon" />筛选<text v-if="chips.length">{{ chips.length }}</text>
          </button>
        </view>
      </view>
      <view class="query-tools">
        <button class="tool-button sort-button" @tap="openPanel('sort')">
          <view class="sort-icon" :class="{ascending:sortIndex % 2 === 1}" />{{ sorts[sortIndex].label }}<view class="down-arrow" />
        </button>
        <button v-if="!quick.length" class="tool-button all-filters" :class="{ 'is-active': chips.length }" aria-label="全部筛选" @tap="openPanel('filter')">
          <view class="funnel-icon" />筛选<text v-if="chips.length">{{ chips.length }}</text>
        </button>
        <button class="tool-button manage-button" @tap="openPanel('manage')"><view class="manage-icon" />管理</button>
      </view>
      <view v-if="chips.length || (dirty && applied)" class="query-chips">
        <button v-if="dirty && applied" class="tool-button query-chip" @tap="submitSearch('')">搜索 {{ applied }} ×</button>
        <button v-for="chip in chips" :key="chip.id" class="tool-button query-chip"
          :aria-label="'移除'+chip.name+'筛选'" @tap="removeFilter(chip.id)">
          <text class="chip-name">{{ chip.name }} {{ chip.value }}</text><text>×</text>
        </button>
        <button v-if="chips.length > 1" class="tool-button clear-filters" @tap="applyFilters({})">清空筛选</button>
      </view>
    </template>
    <LedgerFilter v-if="panel==='filter' && config" :config="config" :filters="filters"
      :quick-id="quickId" @apply="applyFilters" @close="closePanel" />
    <view v-if="panel && panel!=='filter'" class="query-mask" @tap="closePanel" @touchmove.stop.prevent>
      <view class="query-sheet" @tap.stop>
        <view class="sheet-title">
          <text>{{ panel==='sort' ? '排序方式' : panel==='export' ? '全量导出 Excel' : '管理' }}</text>
          <button class="tool-button close-sheet" aria-label="关闭" @tap="closePanel">×</button>
        </view>
        <template v-if="panel==='sort'">
          <button v-for="(item,index) in sorts" :key="item.label" class="tool-button sheet-item sort-option"
            :class="{'is-active': index===sortIndex}" @tap="chooseSort(index)">
            <text>{{ item.label }}</text><text v-if="index===sortIndex">✓</text>
          </button>
        </template>
        <template v-else-if="panel==='manage'">
          <button class="tool-button sheet-item" @tap="openPage('/green/tables')">表格管理<view class="next-arrow" /></button>
          <button v-if="canConfigure" class="tool-button sheet-item" @tap="openPage('/green/settings')">列表与维度设置<view class="next-arrow" /></button>
          <button class="tool-button sheet-item" @tap="openPanel('export')">全量导出 Excel<view class="next-arrow" /></button>
        </template>
        <template v-else-if="panel==='export'">
          <text class="export-tip">导出本台账全部在册批次，包含筛选范围以外的批次。</text>
          <label class="row export-photos">包含照片<switch color="#28624a" :checked="photos" @change="setPhotos"/></label>
          <button class="primary export-button" :loading="exporting" :disabled="exporting" @tap="doExport">导出 Excel</button>
        </template>
      </view>
    </view>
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
      <view v-if="!rows.length && !loading && !error" class="blank">
        <text>{{ filtered ? '没有匹配的批次' : '暂无加工批次' }}</text>
        <button v-if="filtered" class="tool-button clear-filters" @tap="clearQuery">清除全部查询条件</button>
      </view>
      <button v-if="more" :loading="loading" @tap="load(false)">加载更多</button>

    </template>
    <text v-if="loading" class="muted">正在读取批次…</text><button v-if="external" @tap="signOut">退出登录</button>
  </view>
</template>
<style scoped>
@import "./green.css";

.batch-list {padding-top:0;background:#f3f6f4}
.query-head {background:white;margin:0 -24rpx;padding:16rpx 24rpx 20rpx}
.query-row,.query-tools,.quick-strip,.batch-search,.sheet-title,.query-chips {display:flex;align-items:center}
.query-row {gap:16rpx}
.batch-list .tool-button {display:flex;align-items:center;justify-content:center;gap:10rpx;margin:0;padding:0;line-height:1.35;min-height:44px;border:0;border-radius:16rpx;min-width:0;color:#1c3429;font-size:28rpx;background:transparent}
.batch-list .tool-button::after {border:0}
.batch-list .tool-button.button-hover {opacity:.65}
.batch-list .create-batch {flex:none;padding:0 22rpx;background:#206349;color:#fff;font-weight:600;gap:6rpx}
.plus {font-size:32rpx}
.batch-search {min-width:0;flex:1;background:#f1f4f2;border-radius:18rpx;padding-left:24rpx}
.batch-search input {height:44px;background:transparent;padding:0 6rpx 0 16rpx;font-size:30rpx;width:0}
.search-hint {font-size:27rpx;color:#62736b}
.search-icon {width:23rpx;height:23rpx;box-sizing:border-box;border:3rpx solid #697b70;border-radius:50%;position:relative;margin-right:6rpx}
.search-icon::after {content:'';position:absolute;width:12rpx;height:3rpx;right:-10rpx;bottom:-5rpx;background:#697b70;transform:rotate(45deg)}
.batch-list .search-clear {min-width:68rpx;color:#64746d;font-size:35rpx}
.batch-list .search-submit {min-width:88rpx;color:#19654a;font-weight:600}
.batch-list .scan-button {width:44px;color:#19654a}
.scan-icon {position:relative;width:32rpx;height:32rpx;border:3rpx solid currentColor;border-radius:8rpx;box-sizing:border-box}
.scan-icon::before,.scan-icon::after {content:'';position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);background:#f1f4f2}
.scan-icon::before {width:42rpx;height:10rpx}
.scan-icon::after {width:11rpx;height:42rpx}
.scan-line {position:absolute;top:50%;left:-4rpx;width:34rpx;height:3rpx;background:currentColor;transform:translateY(-50%);z-index:1}
.quick-strip {align-items:stretch;gap:10rpx;margin-top:14rpx}
.batch-list .quick-item,.batch-list .all-filters {background:#f1f4f2;flex:1;gap:9rpx;font-size:26rpx;min-height:42px;padding:6rpx 5rpx;box-sizing:border-box}
.quick-date {flex:1;min-width:0}
.quick-date .quick-item {height:100%}
.quick-name {min-width:0;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;word-break:break-all}
.batch-list .all-filters {background:white;box-shadow:inset 0 0 0 1px #dce5df;flex:none;min-width:145rpx;padding-inline:12rpx}
.down-arrow,.next-arrow {width:11rpx;height:11rpx;border-right:3rpx solid currentColor;border-bottom:3rpx solid currentColor;transform:rotate(45deg);margin:-6rpx 4rpx 0 2rpx;flex-shrink:0}
.next-arrow {transform:rotate(-45deg);margin-top:0;color:#77867f}
.funnel-icon {width:21rpx;height:0;border-top:18rpx solid currentColor;border-left:9rpx solid transparent;border-right:9rpx solid transparent;box-sizing:border-box;position:relative;margin:0 4rpx 7rpx}
.funnel-icon::after {content:'';position:absolute;width:5rpx;height:11rpx;background:currentColor;left:-1rpx;bottom:-8rpx}
.query-tools {justify-content:space-between;padding:4rpx 3rpx}
.batch-list .query-tools .tool-button {font-size:26rpx}
.batch-list .query-tools .all-filters {min-height:38px}
.batch-list .manage-button {color:#50665b}
.manage-icon {width:11rpx;height:11rpx;margin:0 24rpx 17rpx 0;box-sizing:border-box;border-radius:2rpx;background:currentColor;box-shadow:16rpx 0 currentColor,0 16rpx currentColor,16rpx 16rpx currentColor}
.sort-icon {position:relative;width:23rpx;height:3rpx;background:currentColor;margin-right:11rpx;transform:translateY(-9rpx);border-radius:6rpx}
.sort-icon::before {content:'';position:absolute;left:0;top:9rpx;width:16rpx;height:3rpx;background:currentColor;box-shadow:0 9rpx currentColor}
.sort-icon::after {content:'↓';position:absolute;top:-6rpx;left:17rpx;font-size:25rpx;line-height:1.3}
.sort-icon.ascending::after {content:'↑'}
.query-chips {gap:8rpx;flex-wrap:wrap;margin-bottom:14rpx}
.batch-list .query-chip,.batch-list .tool-button.is-active {color:#19654a;background:#e2f2e9;font-weight:600}
.batch-list .query-chip,.batch-list .clear-filters {min-height:38px;font-size:25rpx;padding:10rpx 15rpx;border-radius:13rpx;max-width:100%;word-break:break-all}
.chip-name {min-width:0;text-align:left}
.batch-list .clear-filters {color:#28624a}
.query-mask {position:fixed;inset:0;top:0;right:0;bottom:0;left:0;z-index:60;background:rgba(10,28,20,.34);display:flex;align-items:flex-end}
.query-sheet {width:100%;background:white;border-radius:36rpx 36rpx 0 0;box-sizing:border-box;padding:10rpx 28rpx calc(32rpx + env(safe-area-inset-bottom))}
.sheet-title {justify-content:space-between;font-weight:600;font-size:33rpx;margin-bottom:18rpx;padding:4rpx 0 10rpx 8rpx;border-bottom:1px solid #edf1ee}
.batch-list .close-sheet {width:44px;color:#61736a;font-size:44rpx;font-weight:400}
.batch-list .sheet-item {justify-content:space-between;padding:0 24rpx;min-height:50px;font-size:30rpx;margin-top:3rpx}
.export-tip {display:block;line-height:1.6;color:#50665b;margin:26rpx 0}
.export-photos {margin-bottom:26rpx}
.batch-list .export-button {margin:0}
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
