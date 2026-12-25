<template>
  <details v-for="group in groups" :key="group.key" class="minimums">
    <summary>
      <strong>{{ operation.name }}</strong>
      <span>{{ group.value ? `最低 ${group.value} ${group.spec.unit}` : `未设工序默认量（${group.spec.unit}）` }}</span>
      <span class="expand">按规格调整</span>
    </summary>
    <p>每个工位单次生产须达到最低量。清空单独设置后沿用上一级。未设置最低量的规格不参与代加工排产。</p>
    <div class="minimum-grid heading"><span>加工规格</span><span>最低生产量</span><span>单位</span><span>来源</span></div>
    <div class="minimum-grid">
      <strong>{{ group.label }}</strong>
      <input type="number" min="1" max="999999999" step="1" placeholder="未设置" :aria-label="label(group)" :value="group.value" @input="change(group, $event)" />
      <span>{{ group.spec.unit }}</span><span>{{ group.value === '' ? '未设置' : '本工序' }}</span>
    </div>
    <template v-for="row in group.specs" :key="row.key">
      <div class="minimum-grid">
        <span>{{ row.label }}</span>
        <input type="number" min="1" max="999999999" step="1" :aria-label="label(row)" :value="row.value" :placeholder="String(group.value || '未设置')" @input="change(row, $event)" />
        <span>{{ row.spec.unit }}</span>
        <span>{{ row.value !== '' ? '单独设置' : group.value ? '沿用本工序' : '未设置' }}</span>
      </div>
      <details v-if="row.products.length" class="products">
        <summary>按商品单独设置（{{ row.products.filter(product => product.value !== '').length }}/{{ row.products.length }}）</summary>
        <div v-for="product in row.products" :key="product.key" class="minimum-grid">
          <span>{{ product.label }} #{{ product.spec.bom_spec_id }}</span>
          <input type="number" min="1" max="999999999" step="1" :aria-label="label(product)" :value="product.value" :placeholder="String(row.value || group.value || '未设置')" @input="change(product, $event)" />
          <span>{{ product.spec.unit }}</span>
          <span>{{ product.value !== '' ? '单独设置' : row.value ? '沿用规格' : group.value ? '沿用本工序' : '未设置' }}</span>
        </div>
      </details>
    </template>
  </details>
</template>

<script setup>
import { computed } from 'vue'
import { minimumGroups, updateMinimumRule } from '../lib/workstation-minimums.js'

const props = defineProps({ operation: Object, catalog: Array, modelValue: Array })
const emit = defineEmits(['update:modelValue'])
const groups = computed(() => minimumGroups(Number(props.operation.id), props.catalog, props.modelValue))
const label = field => `${props.operation.name} ${field.label} 最低生产量（${field.spec.unit}）`
function change(field, event) {
  emit('update:modelValue', updateMinimumRule(props.modelValue, field.spec, event.target.value))
}
</script>

<style scoped>
.minimums { margin-top: 8px; border: 1px solid #ddd7ce; border-radius: 6px; padding: 8px 10px; font-size: 13px; }
summary { cursor: pointer; color: #1f4f82; }
summary strong, summary span { margin-right: 12px; color: #171717; }
summary .expand { color: #1f4f82; }
p { color: #666; font-size: 12px; margin: 8px 0; }
.minimum-grid { display: grid; grid-template-columns: minmax(60px, 1fr) minmax(72px, 105px) 32px 68px; align-items: center; gap: 6px; padding: 6px 4px; border-top: 1px solid #eee8df; overflow-wrap: anywhere; }
.heading { background: #fbfaf8; color: #555; }
input { width: 100%; box-sizing: border-box; border: 1px solid #cfc8bf; border-radius: 5px; padding: 6px; font: inherit; }
.products { font-size: 12px; padding: 0 0 6px 4px; }
.products summary { margin-bottom: 4px; }
</style>
