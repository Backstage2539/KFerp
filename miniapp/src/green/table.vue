<script setup lang="ts">
import {ref} from 'vue'
import {onLoad,onShow,onShareAppMessage,onShareTimeline} from '@dcloudio/uni-app'
import {defaultMiniappShare,defaultMiniappTimelineShare,refreshMiniappShareMenu} from '../utils/miniappShare'
import {getConfig,errorText} from './api'
import {newID,getTemplate,archiveTable,archiveRows,saveSchema,type RecordTable,type TableRow} from './records'
import {MiniRequestError} from '../api/client'
import TableSchema from './TableSchema.vue'
import RecordGrid from './RecordGrid.vue'
import ArchiveHistory from './ArchiveHistory.vue'
const historyRow=ref('')
const id=ref('')
const archive=ref(false)
const table=ref<RecordTable>()
const records=ref<TableRow[]>([])
const page=ref(1)
const more=ref(false)
const busy=ref(false)
const error=ref('')
function fail(e:unknown){
 error.value=errorText(e)
 if(e instanceof MiniRequestError && [401,403].includes(e.statusCode)){table.value=undefined;records.value=[]}
}
async function load(){
 busy.value=true;error.value=''
 try{
  if(archive.value){
   const [schema,rows]=await Promise.all([archiveTable(id.value),archiveRows(id.value,1)])
   table.value=schema;records.value=rows;page.value=1;more.value=rows.length===50
  }else if(id.value){table.value=await getTemplate(id.value)}
  else{await getConfig();table.value={id:newID(),version:0,name:'',columns:[{id:newID(),name:'',kind:'text'}]}}
 }catch(e){fail(e)}finally{busy.value=false}
}
async function reload(){
 if(table.value && !archive.value && !(await uni.showModal({title:'重新读取模板？',content:'当前未保存的列修改将被清除。'})).confirm)return
 table.value=undefined;await load()
}
async function next(){
 if(busy.value || !more.value)return
 busy.value=true
 try{const r=await archiveRows(id.value,page.value+1);records.value.push(...r);page.value++;more.value=r.length===50}
 catch(e){fail(e)}finally{busy.value=false}
}
async function save(t:RecordTable){
 if(busy.value)return
 busy.value=true;error.value=''
 try{await saveSchema(t);uni.showToast({title:'已保存模板'});back()}
 catch(e){fail(e)}finally{busy.value=false}
}
function back(){uni.navigateBack()}
onLoad(o=>{
 archive.value=!!o?.archive;id.value=String(o?.archive || o?.id || '')
 uni.setNavigationBarTitle({title:archive.value?'历史共用表':id.value?'编辑模板':'新建模板'})
})
onShow(async()=>{
 if(table.value && !archive.value){try{await getConfig()}catch(e){fail(e)};return}
 await load()
})
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(()=>{void refreshMiniappShareMenu()})
</script>
<template>
 <view class="green-page">
  <view v-if="error" class="error">{{ error }}　<text @tap="reload">重新读取</text></view>
  <template v-if="table">
   <TableSchema v-if="!archive" :key="table.version" :table="table" :busy="busy" @save="save" @cancel="back" />
   <template v-else><view class="section"><text class="title">{{ table.name }}</text><text class="muted">历史共用记录 · 只读</text></view>
    <ArchiveHistory v-if="historyRow" :key="historyRow" :table="table" :row="historyRow" @back="historyRow=''" />
    <template v-else><RecordGrid :rows="records" :columns="table.columns" history @audit="historyRow=$event.id" /><button v-if="more" :disabled="busy" @tap="next">更多记录</button></template>
   </template>
  </template>
 </view>
</template>
<style src="./green.css"></style>
