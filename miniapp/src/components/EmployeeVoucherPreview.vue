<script setup lang="ts">
import { ref } from 'vue'
import { useSessionStore } from '../stores/session'
import { previewEmployeePaymentVoucher } from '../utils/employeePaymentVoucher'

const props = defineProps<{ orderId: number; tempPath?: string }>()
const session = useSessionStore()
const opening = ref(false)

async function preview() {
  if (opening.value) return
  opening.value = true
  try {
    await previewEmployeePaymentVoucher(session, props.orderId, props.tempPath)
  } catch (cause) {
    uni.showToast({ title: cause instanceof Error ? cause.message : '凭证打开失败，请重试', icon: 'none' })
  } finally {
    opening.value = false
  }
}
</script>

<template>
  <button class="preview" :disabled="opening" @tap.stop="preview">{{ opening ? '加载凭证中…' : '查看付款凭证' }}</button>
</template>

<style scoped>
.preview { display: inline-flex; align-items: center; min-height: 64rpx; margin: 0; padding: 0 16rpx; border-radius: 12rpx; background: #eaf4ee; color: #205c40; font-size: 25rpx; line-height: 1.4; font-weight: 600; white-space: nowrap; }
.preview::after { border: 0; }
</style>
