<template>
  <div class="recipe-materials">
    <label v-if="!fixedSource">
      工厂半成品配方
      <input v-model.trim="search" placeholder="搜索工厂熟豆或咖啡粉" />
      <select :value="sourceId" @change="$emit('source', Number($event.target.value))">
        <option :value="0">选择工厂半成品</option>
        <option v-for="m in sources" :key="m.id" :value="m.id">{{ m.name }} · {{ m.code }}</option>
      </select>
    </label>
    <template v-if="tree && customerId">
      <div v-for="step in stages" :key="step.id"><strong>{{ step.name }}</strong> · BOM #{{ step.bom_id }} · 配方版本 #{{ step.version_id }} · 产出 {{ step.output_qty }} {{ step.output_unit }}</div>
      <label v-for="leaf in leaves" :key="leaf.id">
        {{ leaf.name }} · {{ leaf.unit }}
        <input v-model.trim="terms[leaf.id]" placeholder="搜索本客户对应物料" @input="findMaterials(leaf)" />
        <select :value="mapping?.[leaf.id] || 0" @change="updateMapping(leaf.id, $event.target.value)">
          <option :value="0">{{ packaging(leaf.kind) ? '工厂提供原包材' : '选择客户原料' }}</option>
          <option v-if="mapping?.[leaf.id] && !(choices[leaf.id] || []).some(m => m.id === mapping[leaf.id])" :value="mapping[leaf.id]">已选客户物料 #{{ mapping[leaf.id] }}</option>
          <option v-for="m in choices[leaf.id] || []" :key="m.id" :value="m.id">{{ m.name }} · {{ m.code }} · 客户提供</option>
        </select>
      </label>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </div>
</template>
<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { apiGet } from '../api/client'
const props = defineProps({ sourceId: Number, fixedSource: Boolean, customerId: Number, mapping: Object })
const emit = defineEmits(['source','mapping','loaded'])
const search = ref(''), sources = ref([]), tree = ref(null), error = ref('')
const terms = reactive({}), choices = reactive({}), revisions = {}
function packaging(kind) { return ['pack','packaging','packaging_material','package','packing','包材','包装材料'].includes(kind) }
function matchingKind(source,target) {
  if (packaging(source) || packaging(target)) return packaging(source) && packaging(target)
  return source === target || source === 'other' || target === 'other' || [source,target].every(kind => ['bean','green_bean'].includes(kind))
}
const nodes = computed(() => {
  const rows = new Map()
  function visit(node) {
    if (!node || rows.has(node.id)) return
    rows.set(node.id, node)
    for (const child of node.inputs || []) visit(child)
  }
  visit(tree.value)
  return [...rows.values()]
})
const leaves = computed(() => nodes.value.filter(n => !n.is_semi_finished))
const stages = computed(() => nodes.value.filter(n => n.is_semi_finished))
watch(search, async (q, _, cleanup) => {
  if (props.fixedSource) return
  let live = true; cleanup(() => { live = false })
  try {
    const res = await apiGet('/api/materials?' + new URLSearchParams({owner_type:'factory',q,limit:'100',is_semi_finished:'true'}))
    if (live) {
      const rows = (res.rows || []).filter(m => m.is_semi_finished && !Number(m.owner_customer_id))
      const selected = sources.value.find(m => Number(m.id) === props.sourceId)
      sources.value = selected && !rows.some(m => m.id === selected.id) ? [selected,...rows] : rows
    }
  } catch (e) { if (live) error.value = e.message }
}, {immediate:true})
async function findMaterials(leaf) {
  const owner = props.customerId
  const seq = revisions[leaf.id] = (revisions[leaf.id] || 0) + 1
  try {
    const res = await apiGet('/api/materials?' + new URLSearchParams({owner_type:'customer',owner_customer_id:String(owner),q:terms[leaf.id] || '',limit:'100'}))
    if (owner !== props.customerId || seq !== revisions[leaf.id]) return
    const rows = (res.rows || []).filter(m => Number(m.owner_customer_id) === owner && !m.is_semi_finished && m.unit === leaf.unit && matchingKind(leaf.kind,m.kind))
    const selected = (choices[leaf.id] || []).find(m => m.id === props.mapping?.[leaf.id])
    choices[leaf.id] = selected && !rows.some(m => m.id === selected.id) ? [selected,...rows] : rows
  } catch(e) { if (owner === props.customerId && seq === revisions[leaf.id]) error.value=e.message }
}
watch(() => [props.sourceId,props.customerId], async ([id],_,cleanup) => {
  let live = true; cleanup(() => {live=false})
  tree.value=null; error.value=''
  if (!id) return
  try {
    const res=await apiGet('/api/product-creator/customer-recipes/source?material_id='+id)
    if (!live) return
    tree.value=res; emit('loaded',res)
    if(props.customerId) await Promise.all(leaves.value.map(findMaterials))
  } catch(e) { if(live) error.value=e.message }
},{immediate:true})
function updateMapping(id, value) { emit('mapping',{...props.mapping,[id]:Number(value)}) }
</script>
<style scoped>
.recipe-materials { display:grid; gap:.6rem }
.recipe-materials label { display:grid; gap:.3rem }
</style>
