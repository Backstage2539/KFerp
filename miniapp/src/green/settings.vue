<script setup lang="ts">
import { onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../utils/miniappShare'
import { ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import { useSessionStore } from '../stores/session'
import { kindLabels, type Kind, type Config, type Field } from '../utils/greenBatch'
import { changeConfig, getSettings, errorText } from './api'
import NumberRule from './NumberRule.vue'
import TagPicker from './TagPicker.vue'
import FieldSelection from './FieldSelection.vue'
const cfg = ref<Config>()
const session = useSessionStore()
const selected = ref<string[]>([])
const name = ref('')
const kinds = Object.keys(kindLabels) as Kind[]
const labels = kinds.map(k => kindLabels[k])
const kind = ref<Kind>('text')
const busy = ref(false)
const error = ref('')
function apply(next: Config) { cfg.value = next; selected.value = [...next.defaults] }
async function reload() {
  cfg.value = undefined; error.value = ''
  try {
    if (!session.permissions.includes('green_batches.configure')) throw new Error('需要生豆维度设置权限')
    apply(await getSettings())
  } catch (e) { error.value = errorText(e) }
}
onShow(reload)
async function refreshCodes() {
  try { cfg.value = await getSettings() }
  catch (e) { error.value = errorText(e) }
}
function numbered(id: string) { return cfg.value?.rule?.some(p => p.field === id) || false }
async function change(data: object) {
  if (!cfg.value || busy.value) return
  busy.value = true; error.value = ''
  try { apply(await changeConfig({ ...data, version: cfg.value.version })); name.value = ''; uni.showToast({title:'已保存'}) }
  catch (e) { error.value = errorText(e) }
  finally { busy.value = false }
}
async function toggleTags(id: string, event: unknown) {
  await change({action:'tagging', id, enabled:(event as {detail:{value:boolean}}).detail.value})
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
      <NumberRule v-else-if="tab==='批次号管理'" :config="cfg" :busy="busy" @save="change({action:'rule',rule:$event})" @updated="refreshCodes" />
      <template v-else>
        <view class="section">
          <text class="label">新增维度</text>
          <input v-model="name" placeholder="维度名称" maxlength="60" />
          <picker :range="labels" @change="kind=kinds[Number($event.detail.value)]"><view class="row">数据类型　{{ kindLabels[kind] }} ›</view></picker>
          <button class="primary" :disabled="busy || !name.trim()" @tap="change({action:'add',name,kind})">添加维度</button>
        </view>
        <template v-for="f in cfg.fields" :key="f.id">
          <view v-if="f.active" class="section">
            <view class="row"><text class="label">{{ f.name }} · {{ kindLabels[f.kind] }}</text><text v-if="!numbered(f.id)" class="action" @tap="remove(f)">移除</text></view>
            <template v-if="f.kind==='text' && f.id!=='fruit_date'">
              <view class="row"><text>{{ numbered(f.id) ? '标签录入 · 编号必填' : '标签录入' }}</text>
                <switch :checked="!!cfg.tag_fields?.includes(f.id)" :disabled="busy || numbered(f.id)" @change="toggleTags(f.id,$event)" />
              </view>
              <TagPicker v-if="cfg.tag_fields?.includes(f.id)" :field="f.id" :required="numbered(f.id)" manage @updated="refreshCodes" />
            </template>
          </view>
        </template>
      </template>
    </template>
  </view>
</template>
<style src="./green.css"></style>
