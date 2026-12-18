<template>
  <section class="editor">
    <h4>工序备注</h4>
    <div v-if="error" role="alert">{{ error }} <button type="button" :disabled="busy" @click="load">重新载入</button></div>
    <label>工序<select v-model="selected" :disabled="busy" @change="reset">
      <option value="">选择工序</option><option v-for="op in options" :key="op.id" :value="op.id">{{ op.name }}{{ op.active ? '' : '（已停用）' }}{{ op.text || op.image_ids?.length ? ' · 已配置' : '' }}</option>
    </select></label>
    <fieldset v-if="operation" :disabled="busy">
      <label>文字备注<textarea v-model="draft.text" rows="3" /></label>
      <strong>参考图片</strong>
      <div class="pictures">
        <div v-for="(id,index) in draft.image_ids" :key="id"><OperationNoteImage :url="`${base}/${selected}/images/${id}`" :label="'参考图 '+(index+1)"/><button type="button" @click="draft.image_ids.splice(index,1)">移除</button></div>
        <div v-for="(item,index) in files" :key="item.url"><OperationNoteImage :local="item.url" :label="item.file.name"/><button type="button" @click="removeFile(index)">移除</button></div>
      </div>
      <label>添加图片 <input type="file" multiple accept="image/jpeg,image/png,image/webp" @change="addFiles"></label>
      <small>支持 JPG、PNG、WebP，单张最多 8 MiB。</small>
      <button type="button" class="primary" @click="save">{{ busy ? '保存中…' : '保存工序备注' }}</button>
    </fieldset>
    <span role="status">{{ status }}</span>
  </section>
</template>
<script setup>
import {computed,ref,onMounted,onBeforeUnmount} from 'vue'
import {apiGet,apiSend} from '../api/client'
import {noteFormData} from '../lib/customer-operation-note'
import OperationNoteImage from './OperationNoteImage.vue'
const props=defineProps({customerId:{type:Number,required:true}})
const base=computed(()=>`/api/customers/${props.customerId}/operation-notes`)
const options=ref([]),selected=ref(''),busy=ref(false),draft=ref({}),files=ref([]),error=ref(''),status=ref('')
const operation=computed(()=>options.value.find(op=>op.id===selected.value))
function removeFile(index){URL.revokeObjectURL(files.value[index].url);files.value.splice(index,1)}
function clearFiles(){while(files.value.length)removeFile(files.value.length-1)}
function reset(){
 clearFiles();status.value='';error.value=''
 const op=operation.value
 draft.value={revision:op?.revision||0,text:op?.text||'',image_ids:[...(op?.image_ids||[])]}
}
async function load(){
 busy.value=true
 try{options.value=await apiGet(base.value);if(!operation.value)selected.value=options.value.find(op=>op.text||op.image_ids?.length)?.id||'';reset()}
 catch(e){error.value=e.message}finally{busy.value=false}
}
function addFiles(event){
 const added=Array.from(event.target.files||[]);event.target.value=''
 if(added.some(file=>file.size>8*1024*1024)){error.value='单张参考图片最多 8 MiB';return}
 for(const file of added)files.value.push({file,url:URL.createObjectURL(file)})
 error.value='';status.value=''
}
async function save(){
 busy.value=true;error.value='';status.value=''
 try{
 const saved=await apiSend(base.value+'/'+selected.value,{method:'PUT',body:noteFormData(draft.value,files.value.map(item=>item.file))})
 Object.assign(operation.value,saved);reset();status.value='工序备注已保存'
 }catch(e){error.value=e.message}finally{busy.value=false}
}
onMounted(load);onBeforeUnmount(clearFiles)
</script>
<style scoped>
.editor{border:1px solid #d8e2da;background:white;padding:16px;border-radius:9px;margin:12px 0}.editor h4{margin:0 0 12px}.editor label,fieldset{display:grid;gap:5px}fieldset{border:0;margin:12px 0 0;padding:0;gap:10px}.pictures{display:flex;flex-wrap:wrap;gap:10px}.pictures>div{display:grid;gap:3px}.editor textarea,.editor select{width:100%;padding:7px;font:inherit}.editor button{justify-self:start}.editor [role=alert]{color:#9a3728}.editor small{color:#56695c}
</style>
