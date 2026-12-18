<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { computed, ref } from 'vue'
import { onHide, onReachBottom, onShow } from '@dcloudio/uni-app'
import { useSessionStore } from '../stores/session'
import { cardFields, detailPath, type Batch, type Config } from '../utils/greenBatch'
import BatchValue from './BatchValue.vue'
import { errorText, findBatches, getConfig } from './api'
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
async function load(reset = true) {
  if (!reset && (loading.value || !more.value)) return
  const current = ++generation
  if (reset) { rows.value = []; page = 0; config.value = undefined; applied = query.value.trim(); more.value = false }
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
onHide(() => { generation++; rows.value = []; config.value = undefined })
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(() => { void refreshMiniappShareMenu() })
</script>
<template>
  <view class="green-page">
    <view class="toolbar"><input v-model="query" placeholder="搜索批次号" confirm-type="search" @confirm="load()" /><text class="action" @tap="load()">搜索</text><text v-if="canConfigure && config" class="action" @tap="go('/green/settings')">列表与维度设置</text></view>
    <view v-if="error" class="error" @tap="load()">{{ error }} · 重试</view>
    <template v-if="config">
      <view v-for="batch in rows" :key="batch.no" class="section" @tap="go(detailPath(batch.no))">
        <text class="title">{{ batch.no }} ›</text>
        <view v-for="field in cardFields(config,batch)" :key="field.id" class="row"><text class="field-name">{{ field.name }}</text><BatchValue :field="field" :value="batch.values[field.id]" /></view>
      </view>
      <view v-if="!rows.length && !loading" class="blank">{{ query ? '没有匹配的批次' : '暂无加工批次' }}</view>
      <button v-if="more" :loading="loading" @tap="load(false)">加载更多</button>
      <button class="primary" @tap="go('/green/batch')">＋ 新建批次</button>
    </template>
    <text v-if="loading" class="muted">正在读取批次…</text>
  </view>
</template>
<style src="./green.css"></style>
