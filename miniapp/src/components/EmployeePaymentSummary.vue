<script setup lang="ts">
import { computed } from 'vue'
import type { EmployeeOrderFinanceReview, FreightSnapshot } from '../api/customerPortal'
import { employeeOrderFinance } from '../utils/employeeOrderFinance'
import { freightLabel } from '../utils/freight'

const props = defineProps<{ order: { finance_review?: EmployeeOrderFinanceReview; freight?: FreightSnapshot } }>()
const finance = computed(() => employeeOrderFinance(props.order.finance_review))
</script>

<template>
  <view class="employee-payment">
    <text v-if="order.freight" class="freight">{{ freightLabel(order.freight) }}</text>
    <text v-if="order.finance_review" class="badge" :class="{ reviewed: finance.locked }">{{ finance.label }}</text>
    <text v-if="finance.actual">财务确认实收 ¥{{ finance.actual }}</text>
    <text v-if="finance.adjusted" class="pending">已调整</text>
    <text v-else-if="finance.awaiting" class="pending">更正待处理</text>
  </view>
</template>
<style scoped>
.employee-payment { display: flex; flex-wrap: wrap; gap: 12rpx; align-items: center; color: #39594a; font-size: 25rpx; line-height: 1.6; }
.employee-payment:not(:empty) { margin-top: 14rpx; }
.freight { width: 100%; color: #62766b; }
.badge, .pending { padding: 5rpx 12rpx; border-radius: 8rpx; background: #fff3de; color: #895107; }
.reviewed { background: #e6f5ea; color: #166534; }
</style>
