<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useSessionStore } from '../stores/session'
import { hasValue, type Batch, type Config } from '../utils/greenBatch'
import { errorText, previewNumber, renumberBatch, type RenumberCommand } from './api'

const props = defineProps<{batch: Batch; config: Config}>()
const emit = defineEmits<{close: []; changed: [record: Batch]; refresh: []}>()
const session = useSessionStore()
const owner = session.token
const regenerate = ref(false)
const number = ref(props.batch.no)
const error = ref('')
const busy = ref(false)
const preview = ref('')
const previewError = ref('')
const retry = ref(0)
let disposed = false
onUnmounted(() => { disposed = true })

const rule = props.config.rule || []
const textParts = rule.filter(part => part.kind === 'text')
const inputs = ref<Record<string,string>>(Object.fromEntries(textParts.map(part => {
  const original = props.batch.issued?.find(item => item.kind === 'text' && item.field === part.field)
  return [part.field, original?.value || '']
})))
const textValues = computed(() => Object.fromEntries(textParts.map(part => [part.field, inputs.value[part.field].trim()])))
const dimensions = rule.filter(part => part.kind !== 'text' && hasValue(props.batch.values[part.field]))
const values = Object.fromEntries(dimensions.map(part => [part.field, props.batch.values[part.field]]))
const summary = dimensions.map(part => {
  const field = props.config.fields.find(item => item.id === part.field)
  const value = values[part.field]
  return (field?.name || part.field) + ' ' + (Array.isArray(value) ? value.join('、') : value)
}).join(' · ')

const manual = computed(() => number.value.trim())
const manualError = computed(() => {
  if (!manual.value) return '请输入新批次号'
  if (!/^[\p{Script=Han}A-Za-z0-9_.+\-]{1,100}$/u.test(manual.value) || !/[\p{Script=Han}A-Za-z0-9]/u.test(manual.value)) {
    return '限 1 至 100 个字，至少包含一个汉字、字母或数字，可用 . _ + -'
  }
  return ''
})
const ready = computed(() => regenerate.value
  ? !rule.length || !!preview.value
  : !manualError.value && manual.value !== props.batch.no)

watch([regenerate, textValues, retry], ([byRule, texts], _, invalidate) => {
  preview.value = ''
  previewError.value = ''
  if (!byRule || !rule.length) return
  let active = true
  const timer = setTimeout(async () => {
    if (session.token !== owner) return emit('refresh')
    try {
      const result = await previewNumber(props.config.version, values, texts)
      if (active && session.token === owner) preview.value = result.no
    } catch (e) {
      if (active) previewError.value = errorText(e)
    }
  }, 150)
  invalidate(() => { active = false; clearTimeout(timer) })
})

function switchMode(byRule: boolean) {
  if (busy.value) return
  regenerate.value = byRule
  error.value = ''
}
function input(event: unknown, field?: string) {
  if (busy.value) return
  const value = (event as {detail: {value: string}}).detail.value
  if (field) inputs.value[field] = value
  else number.value = value
  error.value = ''
}
function close() {
  if (!busy.value) emit('close')
}
async function submit() {
  if (busy.value || !ready.value) return
  if (session.token !== owner) return emit('refresh')
  const original = props.batch.no
  const versions = {version: props.batch.version, config_version: props.config.version}
  const command: RenumberCommand = regenerate.value
    ? {...versions,mode:'regenerate',inputs:textValues.value}
    : {...versions,mode:'manual',no:manual.value}
  const target = regenerate.value ? '预计新号　' + (preview.value || 'GB + 当天日期 + 流水号') : '新批次号　' + manual.value
  busy.value = true
  error.value = ''
  try {
    const decision = await uni.showModal({
      title: regenerate.value ? '确认重新生成批次号？' : '确认修改批次号？',
      content: '原批次号　' + original + '\n' + target + '\n\n原号保留在更正记录中，不能再次使用。',
      confirmText: regenerate.value ? '重新生成' : '确认修改',
    })
    if (disposed || !decision.confirm) return
    if (session.token !== owner) return emit('refresh')
    const record = await renumberBatch(original, command)
    if (disposed) return
    if (session.token !== owner) return emit('refresh')
    emit('changed', record)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <view class="renumber-overlay">
    <view class="renumber-mask" @tap="close" @touchmove.stop.prevent />
    <view class="renumber-sheet">
      <view class="renumber-heading">
        <text class="renumber-title">修改批次号</text>
        <button class="rn-btn rn-close" aria-label="关闭" :disabled="busy" @tap="close">×</button>
      </view>
      <scroll-view class="renumber-body" scroll-y>
        <view class="renumber-fields">
          <text class="rn-label">当前批次号</text>
          <text class="rn-current">{{ batch.no }}</text>
          <view class="rn-switch">
            <button class="rn-btn" :class="{'rn-active': !regenerate}" :disabled="busy" @tap="switchMode(false)">手动修改</button>
            <button class="rn-btn" :class="{'rn-active': regenerate}" :disabled="busy" @tap="switchMode(true)">按规则重新生成</button>
          </view>
          <template v-if="!regenerate">
            <text class="rn-label">新批次号</text>
            <input class="rn-input" :disabled="busy" :value="number" placeholder="输入新批次号" :maxlength="-1" @input="input($event)" />
            <text v-if="manualError" class="rn-warning">{{ manualError }}</text>
            <text v-else class="rn-tip">可用中文、英文字母、数字和 . _ + -，最多 100 个字。</text>
          </template>
          <template v-else>
            <template v-if="rule.length">
              <text v-if="summary" class="rn-summary">{{ summary }}</text>
              <view v-for="part in textParts" :key="part.field" class="rn-part">
                <text class="rn-label">{{ part.name }}</text>
                <input class="rn-input" :disabled="busy" :value="inputs[part.field]" placeholder="选填，留空跳过" maxlength="60" @input="input($event,part.field)" />
              </view>
              <view v-if="!previewError" class="rn-preview">
                <text class="rn-label">预计批次号</text>
                <text class="rn-current">{{ preview || '正在计算…' }}</text>
              </view>
              <text class="rn-tip">按已保存的数据和当前规则生成，流水号以保存结果为准。</text>
            </template>
            <text v-else class="rn-tip">暂未设置编号规则，将按 GB + 当天日期 + 当天流水号生成新号。</text>
          </template>
          <view v-if="error || previewError" class="rn-warning">
            <text>{{ error || previewError }}</text>
            <text v-if="previewError" class="rn-link" @tap="retry++">重试</text>
            <text class="rn-link" @tap="emit('refresh')">重新读取</text>
          </view>
        </view>
      </scroll-view>
      <view class="rn-footer">
        <button class="rn-btn rn-cancel" :disabled="busy" @tap="close">取消</button>
        <button class="rn-btn rn-save" :disabled="busy || !ready" :loading="busy" @tap="submit">{{ regenerate ? '确认生成' : '确认修改' }}</button>
      </view>
    </view>
  </view>
</template>

<style>
.renumber-overlay,.renumber-mask {position:fixed;inset:0}
.renumber-overlay {display:flex;align-items:flex-end;z-index:100}
.renumber-mask {background:rgba(10,28,20,.36)}
.renumber-sheet {position:relative;width:100%;background:white;color:#193126;border-radius:36rpx 36rpx 0 0;padding-bottom:env(safe-area-inset-bottom);font-size:28rpx;word-break:break-all}
.renumber-heading,.rn-footer,.rn-switch {display:flex;align-items:center;gap:16rpx}
.renumber-heading {padding:0 18rpx 0 32rpx;justify-content:space-between;min-height:108rpx;border-bottom:1rpx solid #edf1ee}
.renumber-title,.rn-current {display:block;font-size:34rpx;font-weight:650}
.renumber-sheet .rn-btn {display:flex;justify-content:center;align-items:center;min-width:0;min-height:84rpx;box-sizing:border-box;line-height:1.4;color:inherit;font-size:28rpx;background:transparent;padding:0;margin:0;border-radius:14rpx;flex:1}
.renumber-sheet .rn-btn::after {border:0}
.renumber-sheet .rn-close {flex:none;width:84rpx;font-size:42rpx;color:#64746d}
.renumber-body {max-height:55vh}
.renumber-fields {padding:28rpx 32rpx}
.rn-label,.rn-summary,.rn-tip,.rn-warning {display:block;line-height:1.55;font-size:26rpx;color:#53675b}
.rn-current {margin-top:6rpx}
.rn-switch {background:#f0f4f2;gap:6rpx;padding:6rpx;margin:28rpx 0;border-radius:18rpx}
.renumber-sheet .rn-switch .rn-btn {min-height:76rpx}
.renumber-sheet .rn-active {background:white;color:#206349;font-weight:600;box-shadow:0 2rpx 8rpx rgba(0,0,0,.06)}
.rn-input {margin-top:8rpx;border-radius:14rpx;background:#f4f7f5;height:90rpx;box-sizing:border-box;padding:0 20rpx;color:#192b24;font-size:30rpx}
.rn-part,.rn-preview {margin-top:20rpx}
.rn-preview {background:#eff7f3;padding:18rpx;border-radius:14rpx;color:#206349}
.rn-tip,.rn-warning {margin-top:12rpx}
.rn-warning {color:#9c2c26}
.rn-link {color:#206349;margin-left:20rpx;text-decoration:underline}
.rn-footer {padding:16rpx 32rpx 24rpx;border-top:1rpx solid #edf1ee}
.renumber-sheet .rn-cancel {background:#eff3f1}
.renumber-sheet .rn-save {background:#206349;color:white;flex:2}
.renumber-sheet .rn-save[disabled] {background:#dce6df;color:#587163}
</style>
