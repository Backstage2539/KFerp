<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { isDateField, orderedGroups, type Config, type RulePart } from '../utils/greenBatch'

const props = defineProps<{ config: Config; busy: boolean }>()
const emit = defineEmits<{ save: [parts: RulePart[]] }>()
const parts = ref<RulePart[]>([])
const dateUnits = [{ code: 'Y', label: '年' }, { code: 'M', label: '月' }, { code: 'D', label: '日' }]
const dateSample: Record<string, string> = { Y: '26', M: '03', D: '07' }
watch(() => props.config.rule, rule => {
  parts.value = (rule || []).map(part => ({ ...part }))
}, { immediate: true })

const eligible = computed(() => props.config.fields.filter(field => field.active && (
  isDateField(field) || field.kind === 'range' || field.kind === 'number' ||
  field.kind === 'text' && props.config.tag_fields?.includes(field.id)
)))
const canSave = computed(() => (parts.value.length > 0 || !!props.config.rule?.length) && parts.value.every(part => {
  if (part.kind === 'date') return !!part.format
  if (part.kind === 'text') return !!part.name?.trim()
  return !!part.code?.trim()
}))
function addField(id: string) {
  const field = eligible.value.find(f => f.id === id)
  if (!field || parts.value.some(part => part.field === id)) return
  if (isDateField(field)) {
    parts.value.push({kind:'date',field:id,format:'YMD'})
  } else {
    parts.value.push({field:id,code:field.code,...(field.kind==='range'||field.kind==='number'?{kind:field.kind}:{})})
  }
}
function chooseField() {
  uni.navigateTo({
    url:'/green/rule-fields',
    events:{selectField:addField},
    success:({eventChannel}) => eventChannel.emit('choices',{
      fields:orderedGroups(props.config).flatMap(group => eligible.value.filter(field => field.group === group)),
      selected:parts.value.map(part => part.field),
    }),
    fail:() => uni.showToast({title:'无法打开维度选择页，请重试',icon:'none'}),
  })
}
function addText() {
  const id = 'text_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2, 10)
  parts.value.push({ kind: 'text', field: id, name: '' })
}
function setDateFormat(part: RulePart, selected: string[]) {
  part.format = dateUnits.filter(unit => selected.includes(unit.code)).map(unit => unit.code).join('')
}
function sampleDate(format = '') {
  return Array.from(format, unit => dateSample[unit]).join('')
}
function move(index: number, delta: number) {
  const [part] = parts.value.splice(index, 1)
  parts.value.splice(index + delta, 0, part)
}
function fieldName(id: string) { return props.config.fields.find(field => field.id === id)?.name }
</script>

<template>
  <view class="section">
    <text class="label">工厂默认批次号</text>
    <text class="muted">按编号顺序添加组成项。留空的项会跳过，全部留空时使用建批日期和当天流水号。</text>
    <text v-if="!config.rule?.length" class="muted">当前使用 GB-日期-流水号。保存规则后对新批次生效。</text>
    <view v-for="(part,index) in parts" :key="part.field" class="rule-part">
      <view class="row">
        <text class="label">{{ index + 1 }} · {{ part.kind === 'text' ? '自定义文本' : fieldName(part.field) }}</text>
        <view class="actions">
          <text v-if="index>0" class="action" @tap="move(index,-1)">上移</text>
          <text v-if="index<parts.length-1" class="action" @tap="move(index,1)">下移</text>
          <text class="action" @tap="parts.splice(index,1)">移除</text>
        </view>
      </view>
      <template v-if="part.kind === 'date'">
        <checkbox-group class="date-units" @change="setDateFormat(part,$event.detail.value)">
          <label v-for="unit in dateUnits" :key="unit.code">
            <checkbox :value="unit.code" :checked="!!part.format?.includes(unit.code)" color="#28624a" />{{ unit.label }}
          </label>
        </checkbox-group>
        <text class="muted">{{ part.format ? '2026-03-07 入号为 ' + (config.fields.find(f=>f.id===part.field)?.code || '') + sampleDate(part.format) : '请选择至少一个日期部分' }}</text>
      </template>
      <template v-else-if="part.kind === 'text'">
        <input v-model="part.name" placeholder="名称，如 编号" maxlength="60" />
        <text class="muted">员工逐批填写，原文写入批次号。</text>
      </template>
      <text v-else class="muted">维度代号　{{ part.code }}</text>
    </view>
    <text v-if="config.rule?.length && !parts.length" class="muted">保存后，新批次将恢复使用 GB-日期-流水号。</text>
    <view class="add-parts">
      <button size="mini" :disabled="busy" @tap="chooseField">＋ 选择编号维度</button>
      <text class="action" @tap="addText">＋ 添加自定义文本</text>
    </view>
    <button class="primary" :disabled="busy || !canSave" @tap="emit('save',parts)">保存默认规则</button>
  </view>
</template>
<style scoped>
@import "./green.css";

.rule-part { padding: 12rpx 0; border-bottom: 1rpx solid #dce5df; }
.actions, .date-units, .add-parts { display: flex; flex-wrap: wrap; gap: 20rpx; }
.date-units, .add-parts { padding: 12rpx 0; }
</style>
