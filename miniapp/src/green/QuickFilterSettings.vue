<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { orderedGroups, type Config } from '../utils/greenBatch'
import { defaultQuickFilters, eligibleFields, quickFilterIds } from './quickFilters'

const props = defineProps<{ config: Config; busy: boolean }>()
const emit = defineEmits<{ save: [fields: string[]]; cancel: [] }>()
const draft = ref<string[]>([])
const pickerIndex = ref(-1)
const available = computed(() => eligibleFields(props.config))
const groups = computed(() => orderedGroups(props.config)
  .map(name => ({ name, fields: available.value.filter(f => f.group === name) }))
  .filter(group => group.fields.length))
const slots = computed(() => draft.value.map(id => ({
  id, name: available.value.find(field => field.id === id)?.name || '',
})))
const canAdd = computed(() => slots.value.length < 3 && slots.value.length < available.value.length)

watch([() => props.config.version, () => props.config.quick_filters_version], () => {
  draft.value = quickFilterIds(props.config)
  pickerIndex.value = -1
}, { immediate: true })

function select(id: string) {
  const index = pickerIndex.value
  if (props.busy || index < 0 || index > draft.value.length || index >= 3) return
  if (!available.value.some(f => f.id === id)) return
  if (draft.value[index] !== id && draft.value.includes(id)) return
  draft.value.splice(index, 1, id)
  pickerIndex.value = -1
}
function move(index: number, delta: -1 | 1) {
  const next = index + delta
  if (props.busy || !draft.value[next]) return
  const [id] = draft.value.splice(index, 1)
  draft.value.splice(next, 0, id)
}
</script>

<template>
  <view class="quick-editor">
    <text class="quick-title">首页快捷筛选</text>
    <text class="quick-note">本台账所有员工共用，最多选择 3 个维度。</text>
    <view class="quick-heading">
      <text>快捷项 · {{ slots.length }}/3</text>
      <button class="quick-button" :disabled="busy" @tap="draft=defaultQuickFilters(config)">恢复默认</button>
    </view>
    <view class="quick-panel">
      <view v-for="(field,i) in slots" :key="field.id" class="quick-slot">
        <text class="quick-index">{{ i+1 }}</text>
        <button class="quick-button quick-name" :aria-label="'更换'+field.name" :disabled="busy" @tap="pickerIndex=i">
          <text class="quick-text">{{ field.name }}</text><view class="quick-caret" />
        </button>
        <button class="quick-button quick-action" :class="{'quick-disabled':i===0}" :aria-label="'上移'+field.name" :disabled="busy || i===0" @tap="move(i,-1)">↑</button>
        <button class="quick-button quick-action" :class="{'quick-disabled':i===slots.length-1}" :aria-label="'下移'+field.name" :disabled="busy || i===slots.length-1" @tap="move(i,1)">↓</button>
        <button class="quick-button quick-action quick-remove" :aria-label="'移除'+field.name" :disabled="busy" @tap="draft.splice(i,1)">×</button>
      </view>
      <button v-if="canAdd" class="quick-button quick-add" :disabled="busy" aria-label="添加快捷项" @tap="pickerIndex=slots.length">＋ 添加快捷项</button>
      <text v-if="!available.length" class="quick-none">暂无可选维度，请先在维度管理中启用标签或数字区间。</text>
    </view>
    <text v-if="slots.length" class="quick-note">点名称可更换维度，用箭头调整顺序。</text>
    <text class="quick-heading">首页预览</text>
    <view class="quick-preview">
      <view v-for="field in slots" :key="field.id" class="quick-chip">
        <text class="quick-text">{{ field.name }}</text><view class="quick-caret" />
      </view>
      <view class="quick-chip quick-all">筛选</view>
    </view>
    <view class="quick-footer">
      <button class="quick-button quick-cancel" :disabled="busy" @tap="emit('cancel')">取消</button>
      <button class="quick-button quick-save" :disabled="busy" :loading="busy" @tap="emit('save',draft.slice())">保存快捷筛选</button>
    </view>

    <view v-if="pickerIndex>=0" class="quick-overlay">
      <view class="quick-mask" @touchmove.stop.prevent @tap="pickerIndex=-1" />
      <view class="quick-sheet">
        <view class="quick-heading">
          <text class="quick-text">{{ pickerIndex === slots.length ? '添加快捷项' : '更换'+slots[pickerIndex].name }}</text>
          <button aria-label="关闭" class="quick-button quick-action quick-remove" @tap="pickerIndex=-1">×</button>
        </view>
        <scroll-view scroll-y class="quick-choices">
          <view v-for="group in groups" :key="group.name" class="quick-group">
            <text class="quick-note">{{ group.name }}</text>
            <view class="quick-options">
              <button v-for="f in group.fields" :key="f.id" class="quick-button quick-option"
                :aria-label="f.name" :class="{'quick-picked':draft[pickerIndex]===f.id, 'quick-disabled':draft[pickerIndex]!==f.id && draft.includes(f.id)}"
                :disabled="busy || (draft[pickerIndex]!==f.id && draft.includes(f.id))" @tap="select(f.id)">
                {{ draft[pickerIndex]===f.id ? '✓ ' : '' }}{{ f.name }}
              </button>
            </view>
          </view>
        </scroll-view>
      </view>
    </view>
  </view>
</template>

<style scoped>
.quick-editor { padding:4rpx 4rpx calc(130rpx + env(safe-area-inset-bottom)); color:#193126 }
.quick-editor .quick-button {
  box-sizing:border-box; min-width:0; width:auto; white-space:normal;
  display:flex; align-items:center; justify-content:center; margin:0; padding:0;
  min-height:88rpx; background:transparent; color:#206349; line-height:1.4;
  border-radius:14rpx; font-size:28rpx; font-weight:500;
}
.quick-button::after { border:0 }
.quick-disabled { opacity:.35 }
.quick-title { display:block; margin-bottom:10rpx; font-size:36rpx; font-weight:600 }
.quick-note,.quick-none { display:block; color:#607569; font-size:26rpx; line-height:1.5; overflow-wrap:anywhere }
.quick-heading { display:flex; justify-content:space-between; align-items:center; margin-top:18rpx; min-height:80rpx; font-size:30rpx; font-weight:600 }
.quick-panel,.quick-preview { background:white; border-radius:24rpx; padding:4rpx 16rpx; margin:6rpx 0 22rpx }
.quick-slot { display:flex; align-items:center; gap:4rpx; padding:12rpx 0 }
.quick-slot + .quick-slot,.quick-slot + .quick-add { border-top:1rpx solid #e2e9e5 }
.quick-index { color:#64746d; width:50rpx; text-align:center; font-size:26rpx }
.quick-editor .quick-name { justify-content:flex-start; gap:16rpx; flex:1; min-width:0; text-align:left; color:#193126; font-size:30rpx }
.quick-text { min-width:0; overflow-wrap:anywhere; word-break:break-all }
.quick-editor .quick-action { width:88rpx; flex-shrink:0; font-size:40rpx; font-weight:400 }
.quick-editor .quick-remove { color:#64746d }
.quick-editor .quick-add { width:100%; min-height:96rpx; font-weight:600 }
.quick-none { padding:24rpx 12rpx }
.quick-caret { flex-shrink:0; width:11rpx; height:11rpx; margin-bottom:6rpx; border:solid #607569; border-width:0 3rpx 3rpx 0; transform:rotate(45deg) }
.quick-preview { display:flex; justify-content:flex-end; align-items:stretch; gap:10rpx; padding:24rpx 18rpx }
.quick-chip { display:flex; flex:1; min-width:0; align-items:center; justify-content:center; min-height:76rpx; gap:7rpx; border-radius:16rpx; text-align:center; font-size:26rpx; background:#f1f4f2; padding:0 6rpx }
.quick-chip .quick-text {display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden}
.quick-all { flex:0 0 120rpx; border:1rpx solid #dce5df; background:white }
.quick-footer { position:fixed; bottom:0; left:0; right:0; display:flex; gap:24rpx; padding:24rpx 28rpx calc(24rpx + env(safe-area-inset-bottom)); border-top:1rpx solid #e2e9e5; background:white }
.quick-footer .quick-cancel { color:#193126; width:126rpx }
.quick-footer .quick-save { flex:1; background:#206349; color:white; font-weight:600 }
.quick-overlay,.quick-mask { position:fixed; inset:0; z-index:10 }
.quick-mask { background:rgba(10,28,20,.32) }
.quick-sheet { position:absolute; z-index:11; left:0; bottom:0; right:0; padding:0 28rpx calc(12rpx + env(safe-area-inset-bottom)); border-radius:36rpx 36rpx 0 0; background:white }
.quick-sheet .quick-heading { margin:0; padding:8rpx 0; border-bottom:1rpx solid #e2e9e5; font-size:32rpx }
.quick-choices { height:54vh }
.quick-group { margin:24rpx 0 }
.quick-options { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:12rpx; margin-top:10rpx }
.quick-editor .quick-option { background:#f1f4f2; color:#193126; word-break:break-all; width:100%; min-width:0; padding:8rpx 12rpx }
.quick-editor .quick-picked { background:#e4f3eb; color:#19654a; font-weight:600 }
</style>
