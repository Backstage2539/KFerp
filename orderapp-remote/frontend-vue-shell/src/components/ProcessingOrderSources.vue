<script setup>
import { ref, watch } from 'vue'
import { apiGet } from '../api/client'
const props = defineProps({ customerId: Number, orderId: Number, customerPortal: Boolean })
const emit = defineEmits(['open-request'])
const sources = ref([]),
  sourceError = ref('')
watch(
  () => [props.customerId, props.orderId, props.customerPortal],
  async ([customer, order, portal], _, onCleanup) => {
    let current = true
    onCleanup(() => {
      current = false
    })
    sources.value = []
    sourceError.value = ''
    if (!customer || !order) return
    const base = portal ? '/api/customer-processing/portal' : '/api/customer-processing/internal/' + customer
    try {
      const result = await apiGet(base + '/processing-requests?order_id=' + order)
      if (current) sources.value = result.rows || []
    } catch (e) {
      if (current) sourceError.value = e.message
    }
  },
  { immediate: true },
)
</script>
<template>
  <div v-if="sources.length">
    来源加工订单
    <button v-for="row in sources" :key="row.id" @click="emit('open-request', row.id)">
      {{ row.request_no }}
    </button>
  </div>
  <p v-if="sourceError" role="alert">读取来源加工订单失败，{{ sourceError }}</p>
</template>
