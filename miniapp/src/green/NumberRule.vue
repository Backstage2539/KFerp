<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Config, RulePart, Tag } from '../utils/greenBatch'
import TagPicker from './TagPicker.vue'

const props = defineProps<{ config: Config; busy: boolean }>()
const emit = defineEmits<{ save: [parts: RulePart[]]; updated: [] }>()
const parts = ref<RulePart[]>([])
const examples = ref<Record<string, Tag>>({})
watch(() => JSON.stringify(props.config.rule || []), () => {
  parts.value = (props.config.rule || []).map(part => ({...part}))
}, {immediate: true})
const available = computed(() => props.config.fields.filter(f => f.active && props.config.tag_fields?.includes(f.id) && !parts.value.some(p => p.field === f.id)))
const names = computed(() => available.value.map(f => f.name))
const preview = computed(() => {
  if (!parts.value.length || parts.value.some(p => !p.code.trim() || !examples.value[p.field]?.code)) return ''
  return parts.value.map(p => p.code.trim().toUpperCase() + examples.value[p.field].code).join('-') + '-01'
})
function add(index: number) {
  const f = available.value[index]
  if (f) parts.value.push({field:f.id, code:''})
}
function move(index: number, delta: number) {
  const [p] = parts.value.splice(index, 1)
  parts.value.splice(index + delta, 0, p)
}
function fieldName(id: string) { return props.config.fields.find(f => f.id === id)?.name }
</script>
<template>
  <view class="section">
    <text class="label">工厂默认批次号</text>
    <text class="muted">{{ config.rule?.length ? '规则用于新建批次，每个标签组合跨天续号。' : '当前使用 GB-日期-流水号。保存默认规则后，新建批次开始使用短号。' }}</text>
    <view v-for="(part,index) in parts" :key="part.field" class="rule-part">
      <view class="row">
        <text class="label">{{ fieldName(part.field) }}</text>
        <view class="actions">
          <text v-if="index>0" class="action" @tap="move(index,-1)">上移</text>
          <text v-if="index<parts.length-1" class="action" @tap="move(index,1)">下移</text>
          <text class="action" @tap="parts.splice(index,1)">移除</text>
        </view>
      </view>
      <input v-model="part.code" placeholder="维度代表值，如 P" maxlength="16" />
      <TagPicker :field="part.field" :value="examples[part.field]?.name" required manage @select="examples[part.field]=$event" @updated="emit('updated')" />
    </view>
    <picker v-if="available.length" :range="names" @change="add(Number($event.detail.value))"><view class="action">＋ 选择编号维度</view></picker>
    <text v-if="preview" class="label">编号样例　{{ preview }}</text>
    <text v-else-if="parts.length" class="muted">填写维度代表值并选取有代表值的标签，可查看编号样例。</text>
    <button class="primary" :disabled="busy || !parts.length" @tap="emit('save',parts)">保存默认规则</button>
  </view>
</template>
<style src="./green.css"></style>
<style scoped>
.rule-part { padding: 12rpx 0; border-bottom: 1rpx solid #dce5df; }
.actions { display: flex; gap: 20rpx; }
</style>
