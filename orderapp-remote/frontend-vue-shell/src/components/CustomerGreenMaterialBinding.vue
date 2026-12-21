<template>
  <details @toggle="opened = $event.target.open">
    <summary>留厂购豆对应客户原料</summary>
    <div v-if="opened" class="binding">
      <label>货主<ProductCreatorCustomerPicker v-model="customer" :disabled="saving" /></label>
      <template v-if="customer">
        <label>销售生豆<input v-model.trim="productSearch" placeholder="搜索生豆商品名称或编码" :disabled="saving" />
          <select v-model.number="product" :disabled="saving"><option :value="0">选择生豆商品</option><option v-for="p in products" :key="p.id" :value="p.id">{{ p.name }} · {{ p.code }}</option></select>
        </label>
        <p v-if="bound">收货物料 #{{ bound }} · 后续到货沿用此档案。</p>
        <template v-else-if="product">
          <label>本客户已有原料<input v-model.trim="materialSearch" placeholder="搜索原料名称或编码" :disabled="saving" />
            <select v-model.number="material" :disabled="saving"><option :value="0">选择同款生豆</option><option v-for="m in materials" :key="m.id" :value="m.id">{{ m.name }} · {{ m.code }}</option></select>
          </label>
          <button :disabled="!material || saving" type="button" @click="save">保存收货对应关系</button>
        </template>
      </template>
      <p v-if="message" role="status">{{ message }}</p>
    </div>
  </details>
</template>
<script setup>
import {computed, ref, watch} from 'vue'
import ProductCreatorCustomerPicker from './ProductCreatorCustomerPicker.vue'
import {apiGet,apiSend} from '../api/client'
const opened=ref(false), customer=ref(0), product=ref(0), material=ref(0)
const products=ref([]),materials=ref([]),productSearch=ref(''),materialSearch=ref('')
const message=ref(''),saving=ref(false)
const bound=computed(()=>products.value.find(p=>p.id===product.value)?.material_id)
watch(customer,()=>{product.value=0; material.value=0; message.value=''})
watch(product,()=>{material.value=0; message.value=''})
function choices(term,refList,field,selection) {
  watch([customer,term],async ([owner,q],_,cleanup)=>{
    let live=true
    cleanup(()=>{live=false})
    selection.value=0
    refList.value=[]
    if(!owner)return
    try{
      const data=await apiGet('/api/product-creator/customer-recipes/green-materials?'+new URLSearchParams({customer_id:String(owner),q}))
      if(live)refList.value=data[field] || []
    }catch(error){if(live)message.value=error.message}
  })
}
choices(productSearch,products,'products',product)
choices(materialSearch,materials,'materials',material)
async function save(){
  saving.value=true
  try{
    await apiSend('/api/product-creator/customer-recipes/green-materials',{body:{customer_id:customer.value,product_id:product.value,material_id:material.value}})
    products.value.find(p=>p.id===product.value).material_id=material.value
    message.value='已保存，购豆留厂和客供来料可入同一客户原料档案。'
  }catch(error){message.value=error.message}finally{saving.value=false}
}
</script>
<style scoped>
.binding,.binding label{display:grid;gap:.5rem}.binding{padding:.75rem}.binding button{justify-self:start}
</style>
