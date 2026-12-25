<script setup lang="ts">
import { onPageScroll, onShareAppMessage, onShareTimeline, onShow } from '@dcloudio/uni-app'
import { isUnauthorizedRequestError, MiniRequestError } from '../api/client'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { ref } from 'vue'
import { useSessionStore } from '../stores/session'
import { type Config, type Field } from '../utils/greenBatch'
import { changeConfig, getSettings, errorText } from './api'
import NumberRule from './NumberRule.vue'
import DimensionSettings from './DimensionSettings.vue'
import FieldSelection from './FieldSelection.vue'
const cfg = ref<Config>()
const session = useSessionStore()
const selected = ref<string[]>([])
const busy = ref(false)
const error = ref('')
const dragging = ref(false)
const scrollTop = ref(0)
onPageScroll(e => { scrollTop.value = e.scrollTop })
function apply(next: Config) { cfg.value = next; selected.value = [...next.defaults] }
let owner = ''
let request = 0
async function reload(refresh=false) {
  const current = ++request
  if (owner !== session.token) { cfg.value = undefined; selected.value = [] }
  owner = session.token
  error.value = ''
  try {
    if (!session.permissions.includes('green_batches.configure')) throw new Error('需要生豆维度设置权限')
    const next = await getSettings()
    // Returning from the chooser must keep the unsaved rule and its order.
    if (current === request && owner === session.token && (refresh || !cfg.value || cfg.value.version < next.version)) apply(next)
  } catch (e) {
    if (current === request) { cfg.value = undefined; error.value = errorText(e) }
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
    if (token !== session.token) return
    if (!cfg.value || cfg.value.version <= next.version) apply(next)
    uni.showToast({title:'已保存'})
  } catch (e) {
    if (token !== session.token) return
    if (e instanceof MiniRequestError && e.statusCode === 409) {
      await reload()
      if (cfg.value && token === session.token) uni.showToast({title:'配置已刷新，请重新操作',icon:'none'})
    } else {
      if (isUnauthorizedRequestError(e)) cfg.value = undefined
      error.value = errorText(e)
      uni.showToast({title:error.value,icon:'none'})
    }
  }
  finally { busy.value = false }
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
    <template v-if="cfg">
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
<style src="./green.css"></style>
