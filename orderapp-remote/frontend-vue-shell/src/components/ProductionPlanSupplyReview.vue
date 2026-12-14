<template>
  <section class="supply-review">
    <button type="button" class="secondary" :disabled="disabled || busy" @click="request(true)">重算物料供应</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <div v-if="preview" class="review-body">
      <strong>{{ preview.changed ? '物料供应重算预览' : preview.summary }}</strong>
      <table v-if="preview.changes?.length">
        <thead><tr><th>项目</th><th>物料</th><th>供应订单</th><th>当前</th><th>重算后</th></tr></thead>
        <tbody><tr v-for="(row, index) in preview.changes" :key="index">
          <td>{{ row.kind }}</td><td>{{ row.name }}</td><td>{{ row.order_nos || '—' }}</td>
          <td>{{ quantity(row.before, row.unit) }}</td><td>{{ quantity(row.after, row.unit) }}</td>
        </tr></tbody>
      </table>
      <p v-else-if="preview.changed">{{ preview.summary }}</p>
      <button v-if="preview.preview_token" type="button" class="primary" :disabled="disabled || busy" @click="request(false)">确认更新草稿</button>
      <button type="button" class="secondary" :disabled="busy" @click="preview = null">关闭</button>
    </div>
  </section>
</template>
<script setup>
import { ref, watch } from 'vue'
import { apiSend } from '../api/client'
const props = defineProps({ detail: { type: Object, required: true }, disabled: Boolean })
const emit = defineEmits(['updated'])
const preview = ref(null)
const busy = ref(false)
const error = ref('')

function quantity(value, unit) {
  const formatted = Number(value).toLocaleString('zh-CN', {
    minimumFractionDigits: unit === 'kg' ? 3 : 0,
    maximumFractionDigits: 6
  })
  return formatted + ' ' + unit
}

watch(() => [props.detail.id, props.detail.draft_token], () => {
  preview.value = null
  error.value = ''
})

async function request(checkOnly) {
  if (busy.value || props.disabled) return
  const { id, draft_token } = props.detail
  const previewToken = preview.value?.preview_token
  busy.value = true
  error.value = ''
  try {
    const result = await apiSend(`/api/production-plans/${id}/refresh-supply`, {
      body: {
        review_materials: true,
        check_only: checkOnly,
        draft_token,
        preview_token: checkOnly ? '' : previewToken
      }
    })
    if (props.detail.id !== id || props.detail.draft_token !== draft_token) return
    if (checkOnly) {
      preview.value = result
    } else {
      preview.value = null
      emit('updated', result.plan)
    }
  } catch (err) {
    if (props.detail.id === id) {
      error.value = err.message || '重算失败，请重新预览'
      preview.value = null
    }
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.supply-review { margin: 12px 0; }
.review-body { padding: 14px 0; overflow-x: auto; }
.review-body table { border-collapse: collapse; width: 100%; margin: 10px 0; }
.review-body th, .review-body td { text-align: left; padding: 8px; border-bottom: 1px solid #dce6e1; }
.review-body button + button { margin-left: 8px; }
</style>
