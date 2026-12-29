<template>
  <input
    type="number"
    min="0"
    step="0.01"
    :value="draft ?? value"
    @input="draft = $event.target.value"
    @change="commit"
    @blur="commit"
    @keydown.enter.prevent="commit"
  />
</template>

<script setup>
import { ref } from 'vue'

defineProps({ value: [Number, String] })
const emit = defineEmits(['commit'])

// Keep partial amounts local even when another price trial updates the table.
// null means untouched. An empty string explicitly clears the price.
const draft = ref(null)
function commit(event) {
  if (draft.value === null || event.isComposing) return
  draft.value = null
  emit('commit', event)
}
</script>
