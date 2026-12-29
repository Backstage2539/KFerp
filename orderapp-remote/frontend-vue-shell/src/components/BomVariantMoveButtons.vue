<script setup>
defineProps({
  index: { type: Number, required: true },
  count: { type: Number, required: true },
  name: { type: String, default: '' },
  disabled: Boolean,
})
defineEmits(['move'])
</script>

<template>
  <div class="bom-variant-moves">
    <button type="button" :aria-label="`上移规格 ${name || index + 1}`" :disabled="disabled || index === 0" @click="$emit('move', -1)">上移</button>
    <button type="button" :aria-label="`下移规格 ${name || index + 1}`" :disabled="disabled || index === count - 1" @click="$emit('move', 1)">下移</button>
  </div>
</template>

<style scoped>
.bom-variant-moves { display: inline-flex; flex: none; gap: 4px; align-items: center; }
button { height: 38px; padding: 0 10px; border: 1px solid #cfc8bf; border-radius: 6px; background: #fff; color: #1f1f1f; font: inherit; font-size: 14px; white-space: nowrap; cursor: pointer; }
button:enabled:is(:hover, :focus-visible) { border-color: #1f4f82; background: #eef6ff; color: #1f4f82; }
button:disabled { color: #817b74; border-color: #e6e0d8; background: #f5f3f0; cursor: not-allowed; }
</style>
