<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { onLoad, onShow, onShareAppMessage, onShareTimeline } from '@dcloudio/uni-app'
import EmployeeOrderForm from '../../components/EmployeeOrderForm.vue'
import EnvironmentBadge from '../../components/EnvironmentBadge.vue'
import { defaultMiniappShare, defaultMiniappTimelineShare, refreshMiniappShareMenu } from '../../utils/miniappShare'

const options = shallowRef<{ edit_id?: string; copy_id?: string; home_entry?: string }>()
const resumeVersion = ref(0)
let shown = false

onLoad((query) => {
  options.value = { edit_id: query?.edit_id, copy_id: query?.copy_id, home_entry: query?.home_entry }
  if (Number(options.value.edit_id) > 0) uni.setNavigationBarTitle({ title: '编辑销售订单' })
  else if (Number(options.value.copy_id) > 0) uni.setNavigationBarTitle({ title: '复制销售订单' })
})
onShow(() => {
  if (shown) resumeVersion.value++
  shown = true
  void refreshMiniappShareMenu()
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
</script>

<template>
  <EnvironmentBadge />
  <EmployeeOrderForm v-if="options" :options="options" :resume-version="resumeVersion" />
</template>

<style>
page { background: #f5f7f6; }
</style>
