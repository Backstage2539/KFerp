<template>
  <section class="editor">
    <h4>工序备注</h4>
    <div v-if="error" role="alert">{{ error }} <button type="button" :disabled="busy" @click="load">重新载入</button></div>
    <label>工序
      <select v-model="selected" :disabled="busy" @change="reset">
        <option value="">选择工序</option>
        <option v-for="op in options" :key="op.id" :value="op.id">{{ optionLabel(op) }}</option>
      </select>
    </label>
    <fieldset v-if="operation" :disabled="busy">
      <div v-for="(entry, index) in draft.entries" :key="entry.key" class="entry">
        <div class="entry-heading">
          <strong>备注 {{ index + 1 }}</strong>
          <button type="button" @click="removeEntry(index)">移除备注</button>
        </div>
        <label>文字备注
          <textarea v-model="entry.text" rows="3" :disabled="!operation.active" />
        </label>
        <div v-if="entry.image_ids.length || entry.files.length" class="pictures">
          <div v-for="(id, imageIndex) in entry.image_ids" :key="id">
            <OperationNoteImage :url="`${base}/${selected}/images/${id}`" :label="'参考图 ' + (imageIndex + 1)" />
            <button type="button" @click="entry.image_ids.splice(imageIndex, 1)">移除图片</button>
          </div>
          <div v-for="(item, fileIndex) in entry.files" :key="item.url">
            <OperationNoteImage :local="item.url" :label="item.file.name" />
            <button type="button" @click="removeFile(entry, fileIndex)">移除图片</button>
          </div>
        </div>
        <label v-if="operation.active">添加图片
          <input type="file" multiple accept="image/jpeg,image/png,image/webp" @change="addFiles(entry, $event)">
        </label>
      </div>
      <small v-if="operation.active && draft.entries.length">支持 JPG、PNG、WebP，单张最多 8 MiB。</small>
      <div class="actions">
        <button v-if="operation.active" type="button" @click="addEntry()">新增备注</button>
        <button type="button" class="primary" @click="save">保存工序备注</button>
      </div>
    </fieldset>
    <span role="status">{{ status }}</span>
  </section>
</template>

<script setup>
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { apiGet, apiSend } from '../api/client'
import { noteFormData, operationNoteEntries } from '../lib/customer-operation-note'
import OperationNoteImage from './OperationNoteImage.vue'

const props = defineProps({ customerId: { type: Number, required: true } })
const base = computed(() => `/api/customers/${props.customerId}/operation-notes`)
const options = ref([])
const selected = ref('')
const busy = ref(false)
const draft = ref({ revision: 0, entries: [] })
const error = ref('')
const status = ref('')
const operation = computed(() => options.value.find(op => op.id === selected.value))
let nextKey = 0

function optionLabel(op) {
  const count = operationNoteEntries(op).length
  return op.name + (op.active ? '' : '（已停用）') + (count ? ` · ${count} 条备注` : '')
}

function removeFile(entry, index) {
  URL.revokeObjectURL(entry.files[index].url)
  entry.files.splice(index, 1)
}

function clearFiles(entry) {
  for (const item of entry.files) URL.revokeObjectURL(item.url)
}

function removeEntry(index) {
  clearFiles(draft.value.entries[index])
  draft.value.entries.splice(index, 1)
  status.value = ''
}

function addEntry(entry = {}) {
  draft.value.entries.push({ key: ++nextKey, text: entry.text || '', image_ids: [...(entry.image_ids || [])], files: [] })
  status.value = ''
}

function reset() {
  draft.value.entries.forEach(clearFiles)
  draft.value = { revision: operation.value?.revision || 0, entries: [] }
  for (const entry of operationNoteEntries(operation.value)) addEntry(entry)
  if (!draft.value.entries.length && operation.value?.active) addEntry()
  status.value = ''
  error.value = ''
}

async function load() {
  busy.value = true
  try {
    options.value = await apiGet(base.value)
    if (!operation.value) selected.value = options.value.find(op => operationNoteEntries(op).length)?.id || ''
    reset()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function addFiles(entry, event) {
  const added = Array.from(event.target.files || [])
  event.target.value = ''
  if (added.some(file => file.size > 8 * 1024 * 1024)) {
    error.value = '单张参考图片最多 8 MiB'
    return
  }
  for (const file of added) entry.files.push({ file, url: URL.createObjectURL(file) })
  error.value = ''
  status.value = ''
}

async function save() {
  busy.value = true
  error.value = ''
  status.value = '保存中…'
  try {
    const saved = await apiSend(base.value + '/' + selected.value, { method: 'PUT', body: noteFormData(draft.value) })
    Object.assign(operation.value, saved, { entries: operationNoteEntries(saved) })
    reset()
    status.value = '工序备注已保存'
  } catch (e) {
    error.value = e.message
    status.value = ''
  } finally {
    busy.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => draft.value.entries.forEach(clearFiles))
</script>

<style scoped>
.editor{border:1px solid #d8e2da;background:white;padding:16px;border-radius:9px;margin:12px 0}
.editor h4{margin:0 0 12px}
.editor label,fieldset,.entry{display:grid;gap:8px}
fieldset{border:0;margin:12px 0 0;padding:0;min-width:0}
.entry{padding:12px;border:1px solid #e1e8e3;border-radius:7px}
.entry-heading,.actions,.pictures{display:flex;align-items:center;flex-wrap:wrap;gap:10px}
.entry-heading{justify-content:space-between}
.pictures>div{display:grid;gap:3px}
.editor textarea,.editor select{box-sizing:border-box;width:100%;padding:7px;font:inherit}
.editor button{justify-self:start}
.editor [role=alert]{color:#9a3728}
.editor small{color:#56695c}
</style>
