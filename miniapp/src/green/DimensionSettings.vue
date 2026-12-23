<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {cardStyle,usesFieldValue,kindLabels,type Config,type Field,type Kind} from '../utils/greenBatch'
import TagPicker from './TagPicker.vue'
const props=defineProps<{config:Config;busy:boolean}>()
const emit=defineEmits<{change:[command:object];remove:[field:Field];refresh:[]}>()
const groups=computed(()=>props.config.groups || [...new Set(props.config.fields.map(f=>f.group))])
const groupEdit=ref('')
const groupName=ref('')
const edit=ref('')
const name=ref('')
const group=ref('')
const kind=ref<Kind>('text')
const direct=ref(false)
const multiple=ref(false)
const scanQR=ref(false)
const code=ref('')
const color=ref('')
const min=ref('1')
const max=ref('100')
const kinds=Object.keys(kindLabels) as Kind[]
const labels=kinds.map(k=>kindLabels[k])
const colors=['#DAECDC','#F3E5CB','#ECDFF3','#DCEAF7','#F8DFD1','#F4EABF','#CFE9E6','#F5DCE4','#E0E2F6','#F4E4D6','#DBE5C5','#D6E5ED','#E8DDCF','#E8DFEA']
const current=computed(()=>props.config.fields.find(f=>f.id===edit.value))
const canSave=computed(()=>!!name.value.trim() && /^[a-z0-9]{1,16}$/i.test(code.value.trim()) && /^#[0-9a-f]{6}$/i.test(color.value) &&
 (kind.value!=='range' || (/^-?\d+$/.test(min.value) && /^-?\d+$/.test(max.value) && Number(max.value)>=Number(min.value))))
watch(()=>props.config.version,()=>{edit.value='';groupEdit.value=''})
function begin(g:string,f?:Field){
 groupEdit.value='';edit.value=f?.id || '+';group.value=g;name.value=f?.name || '';kind.value=f?.kind || 'text'
 scanQR.value=f?.scan_qr ?? false
 multiple.value=f?.multiple ?? false
 direct.value=f ? usesFieldValue(f) : false
 code.value=f?.code || '';color.value=f?.color || colors[props.config.fields.length%colors.length]
 min.value=String(f?.min ?? 1);max.value=String(f?.max ?? 100)
}
function startGroup(g=''){edit.value='';groupEdit.value=g ? 'rename' : 'add';group.value=g;groupName.value=g}
function saveGroup(){
 emit('change',{action:groupEdit.value==='rename'?'rename_group':'add_group',id:group.value,name:groupName.value.trim()})
}
function setScanQR(event:unknown){scanQR.value=(event as {detail:{value:boolean}}).detail.value}
function setMultiple(event:unknown){multiple.value=(event as {detail:{value:boolean}}).detail.value}
function setDirect(event:unknown){direct.value=(event as {detail:{value:boolean}}).detail.value}
function toggleTags(id:string,event:unknown){emit('change',{action:'tagging',id,enabled:(event as {detail:{value:boolean}}).detail.value})}
function save(){
 if(!canSave.value)return
 emit('change',{action:edit.value==='+'?'add':'field',id:current.value?.id,...(current.value?.id==='rack' && kind.value==='range' ? {scan_qr:scanQR.value} : {}),multiple:multiple.value && (kind.value==="image" || kind.value==="range" || kind.value==="text" && current.value?.id!=="fruit_date"),name:name.value,group:group.value,kind:kind.value,code:code.value,color:color.value,...(kind.value==='text' && current.value?.id!=='fruit_date'?{value_mode:direct.value?'value':'tag'}:{}),...(kind.value==='range'?{min:Number(min.value),max:Number(max.value)}:{})})
}
</script>
<template>
 <view v-if="groupEdit" class="section">
  <text class="label">{{ groupEdit==='rename'?'重命名分类':'新增分类' }}</text>
  <input v-model="groupName" placeholder="分类名称" maxlength="60" focus />
  <view class="toolbar"><button @tap="groupEdit=''">取消</button><button class="primary" :disabled="busy || !groupName.trim()" @tap="saveGroup">保存分类</button></view>
 </view>
 <view v-else-if="edit" class="section">
  <text class="label">{{ current?'编辑维度':'新增维度' }}</text>
  <input v-model="name" placeholder="维度名称" maxlength="60" />
  <picker :range="groups" @change="group=groups[Number($event.detail.value)]"><view class="row">所属分类　{{ group }} ›</view></picker>
  <picker v-if="!current" :range="labels" @change="kind=kinds[Number($event.detail.value)]"><view class="row">数据类型　{{ kindLabels[kind] }} ›</view></picker>
  <text class="muted">维度代号</text><input v-model="code" placeholder="字母或数字，如 B" maxlength="16" />
  <view v-if="kind==='range'" class="row"><input v-model="min" placeholder="最小整数" /><text>至</text><input v-model="max" placeholder="最大整数" /></view>
  <label v-if="kind==='text' && current?.id!=='fruit_date'" class="row">用录入值直接编号<switch :checked="direct" @change="setDirect" /></label>
  <label v-if="kind==='image' || kind==='range' || kind==='text' && current?.id!=='fruit_date'" class="row">允许多选<switch :checked="multiple" @change="setMultiple" /></label>
  <label v-if="current?.id==='rack' && kind==='range'" class="row">支持扫描二维码<switch :checked="scanQR" @change="setScanQR" /></label>
  <text class="muted">卡片颜色</text>
  <view class="dimension-grid"><text v-for="c in colors" :key="c" class="swatch" :style="{backgroundColor:c}" @tap="color=c">{{ color.toUpperCase()===c?'✓':'' }}</text></view>
  <input v-model="color" placeholder="#DAECDC" maxlength="7" />
  <view class="toolbar"><button @tap="edit=''">取消</button><button class="primary" :disabled="busy || !canSave" @tap="save">保存维度</button></view>
  <text v-if="current" class="muted">数据类型 · {{ kindLabels[current.kind] }}</text>
  <TagPicker v-if="current && current.kind==='range'" :field="current.id" manage range />
  <template v-if="current && current.kind==='text' && current.id!=='fruit_date'">
   <view class="row"><text>标签录入</text><switch :checked="config.tag_fields?.includes(current.id)" :disabled="busy || config.rule?.some(p=>p.field===current?.id)" @change="toggleTags(current.id,$event)" /></view>
   <TagPicker v-if="config.tag_fields?.includes(current.id)" :field="current.id" :required="!usesFieldValue(current)" :direct="usesFieldValue(current)" manage @updated="emit('refresh')" />
  </template>
  <button v-if="current && !config.rule?.some(p=>p.field===current?.id)" :disabled="busy" @tap="emit('remove',current)">移除维度</button>
 </view>
 <template v-else>
  <view v-for="g in groups" :key="g" class="section">
   <view class="row"><text class="label">{{ g }}</text><text class="action" @tap="startGroup(g)">重命名</text></view>
   <view class="dimension-grid"><view v-for="f in config.fields.filter(f=>f.active && f.group===g)" :key="f.id" class="dimension-card" :style="cardStyle(f)" @tap="begin(g,f)">{{ f.name }} · {{ f.code }}</view></view>
   <text class="action add-field" @tap="begin(g)">＋ 添加维度</text>
  </view>
  <button @tap="startGroup()">＋ 新增分类</button>
 </template>
</template>
<style scoped>
@import "./green.css";
.swatch {width:48rpx;height:48rpx;line-height:48rpx;text-align:center;border-radius:10rpx;color:#19291c}
.dimension-grid {margin:16rpx 0}
.add-field {display:inline-block}
</style>
