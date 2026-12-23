<script setup lang="ts">
import { computed } from 'vue'
import { maxDisplayFields, toggleField, type Field } from '../utils/greenBatch'
const props = defineProps<{ fields: Field[]; selected: string[] }>()
const emit = defineEmits<{ change: [ids: string[]] }>()
const fields = computed(() => props.fields.filter(f => f.active))
</script>
<template>
  <view class="section">
    <text class="label">展示字段 · 已选 {{ selected.length }}/{{ maxDisplayFields }}</text>
    <view v-for="f in fields" :key="f.id" class="row" @tap="emit('change', toggleField(selected, f.id))">
      <text>{{ f.name }}</text>
      <checkbox :checked="selected.includes(f.id)" :disabled="selected.length >= maxDisplayFields && !selected.includes(f.id)" color="#28624a" />
    </view>
    <text class="muted">批次号固定显示</text>
  </view>
</template>
<style src="./green.css"></style>
