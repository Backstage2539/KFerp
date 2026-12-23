<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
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
function apply(next: Config) { cfg.value = next; selected.value = [...next.defaults] }
let owner = ''
let request = 0
async function reload() {
  const current = ++request
  if (owner !== session.token) cfg.value = undefined
  owner = session.token
  error.value = ''
  try {
    if (!session.permissions.includes('green_batches.configure')) throw new Error('需要生豆维度设置权限')
    const next = await getSettings()
    // Returning from the chooser must keep the unsaved rule and its order.
    if (current === request && owner === session.token && cfg.value?.version !== next.version) apply(next)
  } catch (e) {
    if (current === request) { cfg.value = undefined; error.value = errorText(e) }
  }
}
onShow(reload)
async function refreshCodes() {
  try { cfg.value = await getSettings() }
  catch (e) { error.value = errorText(e) }
}
async function change(data: object) {
  if (!cfg.value || busy.value) return
  busy.value = true; error.value = ''
  try { apply(await changeConfig({ ...data, version: cfg.value.version })); uni.showToast({title:'已保存'}) }
  catch (e) { error.value = errorText(e) }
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
  <view class="green-page">
    <view v-if="error" class="error" @tap="reload">{{ error }} · 重新读取</view>
    <template v-if="cfg">
      <view class="toolbar"><button v-for="t in ['默认展示','维度管理','批次号管理']" :key="t" :class="{primary:tab===t}" @tap="tab=t">{{ t }}</button></view>
      <template v-if="tab==='默认展示'">
        <FieldSelection :fields="cfg.fields" :selected="selected" @change="selected=$event" />
        <button class="primary" :disabled="busy" @tap="change({action:'defaults',fields:selected})">保存默认展示字段</button>
      </template>
      <NumberRule v-else-if="tab==='批次号管理'" :config="cfg" :busy="busy" @save="change({action:'rule',rule:$event})" />
      <DimensionSettings v-else :config="cfg" :busy="busy" @change="change" @remove="remove" @refresh="refreshCodes" />
    </template>
  </view>
</template>
<style src="./green.css"></style>
