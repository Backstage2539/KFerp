<script setup lang="ts">
import {computed,ref} from 'vue'
import {onLoad,onShow,onShareAppMessage,onShareTimeline} from '@dcloudio/uni-app'
import {defaultMiniappShare,defaultMiniappTimelineShare,refreshMiniappShareMenu} from '../utils/miniappShare'
import {getConfig,errorText} from './api'
import {listTables,bindTable,type RecordTable} from './records'
import type {Config} from '../utils/greenBatch'
const cfg=ref<Config>()
const tables=ref<RecordTable[]>([])
const fieldID=ref('')
const busy=ref(false)
const error=ref('')
const fields=computed(()=>cfg.value?.fields.filter(f=>f.active) || [])
const field=computed(()=>fields.value.find(f=>f.id===fieldID.value))
const numbered=computed(()=>cfg.value?.rule?.some(p=>p.field===fieldID.value))
async function load(){
 try{error.value='';[tables.value,cfg.value]=await Promise.all([listTables(),getConfig()])}
 catch(e){tables.value=[];cfg.value=undefined;error.value=errorText(e)}
}
async function bind(t:RecordTable){
 if(!field.value || !cfg.value || busy.value || numbered.value)return
 const id=field.value.id
 if(!(await uni.showModal({title:'关联记录表？',content:'「'+field.value.name+'」卡片将打开《'+t.name+'》。',confirmText:'关联'})).confirm)return
 busy.value=true
 try{cfg.value=await bindTable(id,t.id,cfg.value.version);fieldID.value='';error.value='';uni.showToast({title:'已关联'})}
 catch(e){error.value=errorText(e)}finally{busy.value=false}
}
function open(id=''){uni.navigateTo({url:'/green/table'+(id?'?id='+encodeURIComponent(id):'')})}
onLoad(o=>{fieldID.value=String(o?.field || '')})
onShow(load)
onShareAppMessage(defaultMiniappShare)
onShareTimeline(defaultMiniappTimelineShare)
onShow(()=>{void refreshMiniappShareMenu()})
</script>
<template>
 <view class="green-page">
  <view v-if="error" class="error">{{ error }}　<text @tap="load">重新读取</text></view>
  <template v-if="cfg">
   <view class="section">
    <view class="toolbar"><text class="title">记录表</text><button size="mini" class="primary" @tap="open()">＋ 建表</button></view>
    <picker :range="fields" range-key="name" @change="fieldID=fields[Number($event.detail.value)].id"><view class="action">{{ field ? '关联维度 · '+field.name : '为维度关联表格' }} ›</view></picker>
    <text v-if="field" class="action" @tap="fieldID=''">取消关联操作</text>
    <text v-if="numbered" class="muted">请先在批次号规则中移除此维度。</text>
   </view>
   <view class="section">
    <text v-if="!tables.length" class="muted">尚无记录表，点「建表」开始定义列。</text>
    <view v-for="t in tables" :key="t.id" class="row">
     <text class="action" @tap="open(t.id)">{{ t.name }} ›</text>
     <button v-if="field" size="mini" :disabled="numbered || busy || field.table_id===t.id" @tap="bind(t)">{{ field.table_id===t.id ? '已关联' : '关联此表' }}</button>
    </view>
   </view>
  </template>
 </view>
</template>
<style src="./green.css"></style>
