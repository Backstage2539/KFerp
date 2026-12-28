<template>
  <BomView
    spec-template-page
    :view-params="viewParams"
    :workspace-mode="workspaceMode"
    :customer-context-id="customerContextId"
    :customer-context-label="customerContextLabel" />
</template>

<script setup>
import BomView from './BomView.vue'
defineProps({
  viewParams: { type: Object, default: () => ({}) },
  workspaceMode: { type: String, default: '' },
  customerContextId: { type: [Number, String], default: 0 },
  customerContextLabel: { type: String, default: '' },
})
</script>
