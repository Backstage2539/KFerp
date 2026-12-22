<script setup lang="ts">
import {ref} from 'vue'
import {onLoad,onShow,onShareAppMessage,onShareTimeline} from '@dcloudio/uni-app'
import {defaultMiniappShare,defaultMiniappTimelineShare,refreshMiniappShareMenu} from '../utils/miniappShare'
import {errorText} from './api'
import {listTemplates,archives,type RecordTable} from './records'
const history=ref(false)
const tables=ref<RecordTable[]>()
const error=ref('')
async function load(){
 try{error.value='';tables.value=await (history.value?archives():listTemplates())}
 catch(e){tables.value=undefined;error.value=errorText(e)}
}
function open(id?:string){
 const key=history.value?'archive':'id'
 uni.navigateTo({url:'/green/table'+(id?'?'+key+'='+encodeURIComponent(id):'')})
}
onLoad(o=>{
 history.value=o?.history==='1'
 uni.setNavigationBarTitle({title:history.value?'历史共用表':'表格管理'})
})
onShow(load)
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(()=>{void refreshMiniappShareMenu()})
</script>
<template>
 <view class="green-page">
  <view v-if="error" class="error" @tap="load">{{ error }}　重试</view>
  <template v-if="tables">
   <view class="section">
    <view class="toolbar"><text class="title">{{ history?'历史共用表':'表格模板' }}</text><button v-if="!history" size="mini" class="primary" @tap="open()">＋ 新建模板</button></view>
    <text v-if="!tables.length" class="muted">{{ history?'暂无历史共用表':'还没有模板。新建模板后，员工可在批次卡片中选择。' }}</text>
    <view v-for="t in tables" :key="t.id" class="row" @tap="open(t.id)"><text>{{ t.name }}</text><text class="action">{{ t.columns.filter(c=>!c.deleted).length }} 列 ›</text></view>
   </view>
   <navigator v-if="!history" class="section batch-link" url="/green/tables?history=1">查看历史共用表 ›</navigator>
  </template>
 </view>
</template>
<style src="./green.css"></style>
