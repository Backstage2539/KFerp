<template>
  <section class="drawer-section">
    <strong>可提供加工服务</strong>
    <p v-if="loading">正在核对已发布配方…</p>
    <p v-else-if="error" role="alert">{{ error }}</p>
    <p v-else-if="!options.length">当前没有可用的挂耳加工规格。</p>
    <ul v-else>
      <li v-for="option in options" :key="option.key">
        {{ option.grams }}g 挂耳 · {{ option.product }} · {{ option.ambiguous ? '同一规格有多条生产路线，请核对配方' : '可用' }}
      </li>
    </ul>
  </section>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import { apiGet } from '../api/client'
const props = defineProps({ productId: { type: Number, required: true } })
const routes = ref([]), loading = ref(false), error = ref('')
const options = computed(() => {
  const byTarget = new Map()
  for (const route of routes.value) {
    const key = [route.bom_variant_id, route.grind_version_id, route.ambiguous].join('-')
    byTarget.set(key, { key, grams: route.drip_grams, product: route.product_name, ambiguous: route.ambiguous })
  }
  return [...byTarget.values()]
})
watch(() => props.productId, async (id, _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  routes.value = []
  error.value = ''
  loading.value = true
  try {
    const data = await apiGet(`/api/product-settings/products/${id}/processing-services`)
    if (current) routes.value = data.routes || []
  } catch (err) {
    if (current) error.value = err.message || '加工服务读取失败'
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })
</script>
