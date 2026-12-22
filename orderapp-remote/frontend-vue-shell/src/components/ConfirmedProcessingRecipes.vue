<template>
  <details @toggle="load">
    <summary>确认时的半成品配方</summary>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="pending">正在读取配方…</p>
    <p v-else-if="recipes && !recipes.length">这张工单没有引用客户半成品配方。</p>
    <section v-for="row in recipes" :key="row.version_id">
      <strong>{{ row.name }} · 制造版本 #{{ row.version_id }}</strong>
      <ul><li v-for="line in confirmedRecipeLines(row.source)" :key="line">{{ line }}</li></ul>
    </section>
  </details>
</template>

<script setup>
import { ref } from 'vue'
import { apiGet } from '../api/client'
import { confirmedRecipeLines } from '../lib/customer-recipe'

const props = defineProps({ requestId: { type: Number, required: true } })
const recipes = ref(null)
const error = ref('')
const pending = ref(false)

async function load(event) {
  if (!event.target.open || recipes.value || pending.value) return
  pending.value = true
  error.value = ''
  try {
    recipes.value = await apiGet('/api/product-creator/customer-recipes/confirmed?request_id=' + props.requestId)
  } catch (e) {
    error.value = e.message
  } finally {
    pending.value = false
  }
}
</script>
