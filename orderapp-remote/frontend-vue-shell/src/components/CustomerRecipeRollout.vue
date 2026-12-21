<template>
  <details @toggle="onToggle">
    <summary>已有客户商品 · 配方切换与升级</summary>
    <div v-if="opened" class="rollout">
      <CustomerRecipeMaterials :source-id="source" @source="selectSource" />
      <p v-if="message" role="status">{{message}}</p>
      <p v-if="!source && !loading">{{ rows.length ? '以下商品引用的工厂配方已有新版，请核对差异。' : '当前没有待核对的工厂配方更新。' }}</p>
      <p v-if="source && !loading && !rows.length">当前没有引用这款配方的客户商品。</p>
      <section v-for="row in rows" :key="row.key">
        <h4>{{row.customer_name}} · {{row.product_name}}</h4>
        <p v-if="row.conflict">当前有未发布草稿或客户已单独修改配方，请先核对。</p>
        <template v-else>
          <CustomerRecipeMaterials fixed-source :source-id="row.source_id" :customer-id="row.customer_id" :mapping="row.mapping" @mapping="v => changeMapping(row,v)" />
          <button type="button" :disabled="busy" @click="review(row)">预览用料与差异</button>
          <p v-if="row.error" role="alert">{{row.error}}</p>
          <template v-if="row.preview">
            <ul><li v-for="line in differences(row.preview)" :key="line">{{line}}</li></ul>
            <label v-if="row.preview.changed"><input type="checkbox" v-model="row.checked" :disabled="busy" /> 选中此商品发布</label>
            <span v-else>当前已使用此配方。</span>
          </template>
          <p v-if="row.result" role="status">{{row.result}}</p>
        </template>
      </section>
      <button v-if="rows.length" type="button" :disabled="busy || !rows.some(r => r.checked)" @click="publish">发布所选商品的新版本</button>
    </div>
  </details>
</template>
<script setup>
import {ref} from 'vue'
import CustomerRecipeMaterials from './CustomerRecipeMaterials.vue'
import { apiGet, apiSend } from '../api/client'
import {recipeDifferences as differences} from '../lib/customer-recipe'
const opened=ref(false),source=ref(0),rows=ref([]),message=ref(''),loading=ref(false),busy=ref(false)
function mapped(node, result={}) {
  if(node?.customer_material) result[node.id]=node.customer_material.id
  for(const child of node?.inputs || []) mapped(child,result)
  return result
}
function onToggle(event) {
  opened.value = event.target.open
  if (opened.value) selectSource(source.value)
}
async function selectSource(id) {
  source.value=id;rows.value=[];message.value=''
  loading.value=true
  try{
    const data=await apiGet('/api/product-creator/customer-recipes/targets?material_id='+id)
    if(source.value===id)rows.value=(data||[]).map(r=>({...r,key:r.product_id+'-'+r.material_id,mapping:mapped(r.previous),checked:false,preview:null}))
  }catch(e){if(source.value===id)message.value=e.message}
  finally{if(source.value===id)loading.value=false}
}
function changeMapping(row,v){row.mapping=v;row.checked=false;row.preview=null}
function payload(row){return {product_id:row.product_id,material_id:row.material_id,mappings:row.mapping}}
async function review(row){
  busy.value=true;row.error='';row.preview=null;row.checked=false
  const body=payload(row)
  try{const data=await apiSend('/api/product-creator/customer-recipes/preview',{body});if(body.mappings===row.mapping)row.preview=data}
  catch(e){row.error=e.message}finally{busy.value=false}
}
async function publish(){
  busy.value=true
  try{
    for(const row of rows.value.filter(r=>r.checked && r.preview)){
      const body={...payload(row),review_token:row.preview.review_token}
      try{
        const saved=await apiSend('/api/product-creator/customer-recipes/publish',{body})
        row.material_id=saved.material_id;row.result='已发布版本 #'+saved.version_id;row.preview=null
      }catch(e){row.error=e.message;row.preview=null}
      row.checked=false
    }
  }finally{busy.value=false}
}
</script>
<style scoped>
.rollout, .rollout section {display:grid;gap:.6rem;padding:.75rem}
.rollout section {border-top:1px solid #ddd}
.rollout button {justify-self:start}
</style>
