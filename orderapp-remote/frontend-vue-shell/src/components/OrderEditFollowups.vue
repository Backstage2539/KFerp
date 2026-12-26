<script setup>
import { computed, reactive, ref } from 'vue'
import { apiSend } from '../api/client.js'

const props = defineProps({ order:{ type:Object, required:true }, canWrite:Boolean })
const emit = defineEmits(['updated'])
const results = reactive({})
const done = ref([])
const pending = computed(() => (props.order.edit_followups || []).filter(item => !done.value.includes(item.id)))
const saving = ref(false)
const error = ref('')

async function resolve(item) {
  const resolution = results[item.id]?.trim()
  if (!props.canWrite || !resolution || saving.value) return
  saving.value = true
  error.value = ''
  try {
    const data = await apiSend(`/api/orders/${props.order.id}/edit-followups/${item.id}`, {method:'PUT', body:{resolution}})
    if (!data?.ok) throw new Error('请刷新后核对待办状态')
    done.value.push(item.id)
    emit('updated')
  } catch (err) {
    error.value = err.message || '处理待办失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <section v-if="pending.length" class="followups" aria-label="订单变更待办">
    <h4>订单变更待办 · {{ pending.length }} 项</h4>
    <p>已发生的生产、库存和交付记录保留。请核实实际情况，处理后记录结果。</p>
    <div v-for="item in pending" :key="item.id">
      <strong>{{ item.summary }}</strong>
      <small>{{ item.actor }}　{{ item.created_at }}</small>
      <form v-if="canWrite" @submit.prevent="resolve(item)">
        <input v-model.trim="results[item.id]" :aria-label="'待办 '+item.id+' 核对结果'" :disabled="saving" placeholder="填写核对结果或处理单号" maxlength="1000" />
        <button type="submit" :disabled="saving || !results[item.id]">完成核对</button>
      </form>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
<style scoped>
.followups {padding:14px;border-radius:10px;border:1px solid #eddcc2;background:#fffaf2;color:#674622;font-size:14px}
h4,p {margin:0 0 6px}
.followups div {margin-top:12px;padding-top:10px;border-top:1px solid #eddcc2;overflow-wrap:anywhere}
small {display:block;margin:5px 0;color:#765d42}
form {display:flex;gap:8px;flex-wrap:wrap}
input,button {font:inherit;border:1px solid #dcc7ab;border-radius:6px;padding:8px 12px}
input {flex:1;min-width:130px}
button {background:#73532a;color:white;cursor:pointer}
button:disabled {opacity:.55;cursor:default}
p[role=alert] {color:#ab251e}
</style>
