<template>
  <section v-if="note" class="instructions" aria-label="客户工序备注">
    <strong>客户工序备注<span v-if="customerName"> · {{ customerName }}</span></strong>
    <div v-for="(entry, entryIndex) in operationNoteEntries(note)" :key="entryIndex" class="note-entry">
      <p v-if="entry.text">{{ entry.text }}</p>
      <div v-if="entry.image_ids?.length" class="pictures">
        <OperationNoteImage v-for="(id,index) in entry.image_ids" :key="id" :label="'参考图 '+(index+1)" :url="`/api/production/workstation/tasks/${cardId}/note-images/${id}`"/>
      </div>
    </div>
  </section>
</template>
<script setup>
import { operationNoteEntries } from '../lib/customer-operation-note'
import OperationNoteImage from './OperationNoteImage.vue'
defineProps({note:Object,cardId:Number,customerName:String})
</script>
<style scoped>
.instructions{margin:7px 0;padding:9px 12px;background:#f4f8f5;border-radius:7px;color:#264a34}.note-entry + .note-entry{margin-top:9px;padding-top:7px;border-top:1px solid #d8e2da}.instructions p{white-space:pre-wrap;overflow-wrap:anywhere;margin:5px 0}.pictures{display:flex;flex-wrap:wrap;gap:6px;margin-top:6px}
</style>
