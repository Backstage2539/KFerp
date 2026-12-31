<template>
  <div ref="root" class="searchable-select" :class="{ open, disabled }">
    <div class="select-control">
      <input
        ref="inputEl"
        :id="inputId"
        :value="query"
        :placeholder="placeholder"
        :disabled="disabled"
        type="text"
        autocomplete="off"
        role="combobox"
        :aria-expanded="open"
        :aria-controls="listboxId"
        :aria-activedescendant="open && filteredOptions[activeIndex] ? listboxId + '-' + activeIndex : undefined"
        @focus="openMenu"
        @click="!open && openMenu($event)"
        @input="handleInput"
        @keydown="handleKeydown"
      />
      <button
        v-if="showClear"
        class="select-clear"
        type="button"
        :disabled="disabled"
        :aria-label="requireExplicitSelection ? '清空搜索' : '清除选择'"
        @mousedown.prevent
        @click="clearSelection"
      >×</button>
      <button
        class="select-toggle"
        type="button"
        :disabled="disabled"
        aria-label="展开候选项"
        @mousedown.prevent
        @click="toggleMenu"
      >v</button>
    </div>
    <div v-if="open" :id="listboxId" class="select-menu" role="listbox" :aria-multiselectable="selectedValues ? true : undefined">
      <slot name="menu-header" />
      <button
        v-for="(option, index) in filteredOptions"
        :key="optionKey(option)"
        :id="listboxId + '-' + index"
        class="select-option"
        :class="{ selected: isSelected(option), active: index === activeIndex }"
        type="button"
        role="option"
        :aria-selected="isSelected(option)"
        :tabindex="selectedValues ? -1 : undefined"
        @mousedown.left.prevent="choose(option, index)"
        @click="$event.detail === 0 && selectedValues && choose(option, index)"
      >
        <slot name="option" :option="option" :label="labelOf(option)" :meta="metaOf(option)">
          <strong>{{ labelOf(option) }}</strong>
          <small v-if="metaOf(option)">{{ metaOf(option) }}</small>
        </slot>
      </button>
      <div v-if="!filteredOptions.length" class="select-empty">{{ emptyText }}</div>
      <slot name="menu-footer" />
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { defaultOptionLabel, filterSearchableOptions } from '../lib/searchable-select'

const props = defineProps({
  inputId: String,
  modelValue: { type: [Number, String], default: 0 },
  // Controlled multi-select. The parent handles toggles (including exclusive choices).
  selectedValues: Array,
  options: { type: Array, default: () => [] },
  optionLabel: { type: Function, default: defaultOptionLabel },
  optionMeta: { type: Function, default: () => '' },
  optionValue: { type: [Function, String], default: 'id' },
  placeholder: { type: String, default: '请选择' },
  emptyText: { type: String, default: '没有匹配项' },
  emptyValue: { type: [Number, String], default: 0 },
  maxOptions: { type: Number, default: 80 },
  remote: { type: Boolean, default: false },
  preserveSelectionOnSearch: { type: Boolean, default: false },
  // When a blank value would change business scope, only choosing an option may change it.
  requireExplicitSelection: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'select', 'input', 'focus', 'open', 'load-more'])
const root = ref(null)
const inputEl = ref(null)
const open = ref(false)
const query = ref('')
const activeIndex = ref(0)
const listboxId = `searchable-select-${Math.random().toString(36).slice(2)}`
const checked = computed(() => props.selectedValues && new Set(props.selectedValues.map(String)))

const selectedOption = computed(() => {
  const current = String(props.modelValue ?? '')
  if (current === '' || current === String(props.emptyValue)) return null
  return (props.options || []).find((option) => String(valueOf(option)) === current) || null
})

const filteredOptions = computed(() => {
  // A selected label is not a typed search. Reopening should offer the other choices too.
  const typed = selectedOption.value && query.value === labelOf(selectedOption.value) ? '' : query.value
  return (props.remote ? (props.options || []) : filterSearchableOptions(props.options, typed, labelOf)).slice(0, props.maxOptions)
})

const showClear = computed(() => !props.disabled && String(query.value || '').length > 0)

function labelOf(option) {
  return String(props.optionLabel(option) || '').trim()
}

function metaOf(option) {
  return String(props.optionMeta(option) || '').trim()
}

function valueOf(option) {
  if (typeof props.optionValue === 'function') return props.optionValue(option)
  return option?.[props.optionValue]
}

function optionKey(option) {
  return String(valueOf(option) ?? labelOf(option))
}

function isSelected(option) {
  if (checked.value) return checked.value.has(String(valueOf(option)))
  return String(valueOf(option)) === String(props.modelValue)
}

function syncQueryToSelection() {
  query.value = selectedOption.value ? labelOf(selectedOption.value) : ''
}

function resetHighlight() {
  const first = filteredOptions.value[0]
  // Opening the unfiltered list must not arm an unselected, exclusive first option.
  activeIndex.value = !first || (props.selectedValues && !query.value.trim() && !isSelected(first)) ? -1 : 0
}

function openMenu(event) {
  if (props.disabled) return
  open.value = true
  if (props.selectedValues) resetHighlight()
  if (selectedOption.value) activeIndex.value = filteredOptions.value.findIndex(isSelected)
  emit('focus')
  emit('open')
  if (event?.target?.select) event.target.select()
}

function closeMenu() {
  open.value = false
  syncQueryToSelection()
}

function toggleMenu() {
  if (props.disabled) return
  if (open.value) {
    closeMenu()
    return
  }
  if (selectedOption.value && query.value === labelOf(selectedOption.value)) query.value = ''
  if (props.requireExplicitSelection && document.activeElement !== inputEl.value) {
    inputEl.value?.focus()
    return
  }
  if (props.selectedValues) resetHighlight()
  open.value = true
  emit('open')
}

function handleInput(event) {
  query.value = event.target.value
  open.value = true
  emit('input', query.value)
  const selectedLabel = selectedOption.value ? labelOf(selectedOption.value) : ''
  if (!props.requireExplicitSelection && !props.preserveSelectionOnSearch && selectedOption.value && query.value !== selectedLabel) {
    emit('update:modelValue', props.emptyValue)
  }
}

function choose(option, index = activeIndex.value) {
  if (props.disabled) return
  if (props.selectedValues) {
    activeIndex.value = index
    emit('select', option)
    return
  }
  const value = valueOf(option)
  query.value = labelOf(option)
  open.value = false
  emit('update:modelValue', value)
  emit('select', option)
}

function clearSelection() {
  query.value = ''
  resetHighlight()
  open.value = true
  if (!props.requireExplicitSelection && String(props.modelValue ?? '') !== String(props.emptyValue)) {
    emit('update:modelValue', props.emptyValue)
  }
  inputEl.value?.focus?.()
}

function handleKeydown(event) {
  if (props.requireExplicitSelection && (event.isComposing || event.keyCode === 229)) return
  if (props.requireExplicitSelection && event.key === 'Tab') {
    closeMenu()
    return
  }
  if (event.key === 'Escape') {
    if (props.requireExplicitSelection && open.value) event.preventDefault()
    closeMenu()
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    open.value = true
    activeIndex.value = Math.min(activeIndex.value + 1, Math.max(filteredOptions.value.length - 1, 0))
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    open.value = true
    activeIndex.value = Math.max(activeIndex.value - 1, 0)
    return
  }
  if (event.key === 'Enter' && open.value && filteredOptions.value[activeIndex.value]) {
    event.preventDefault()
    choose(filteredOptions.value[activeIndex.value])
  }
}

function handleOutsidePointer(event) {
  if (!root.value || root.value.contains(event.target)) return
  closeMenu()
}

watch(selectedOption, () => {
  if (!open.value) syncQueryToSelection()
}, { immediate: true })

watch(filteredOptions, resetHighlight)

watch([open, activeIndex], ([visible], [wasVisible]) => {
  if (!props.requireExplicitSelection || !visible) return
  if (!wasVisible) root.value?.scrollIntoView?.({ block: 'nearest' })
  root.value?.querySelector('.select-option.active')?.scrollIntoView?.({ block: 'nearest' })
}, { flush: 'post' })

onMounted(() => {
  document.addEventListener('pointerdown', handleOutsidePointer)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', handleOutsidePointer)
})
</script>

<style scoped>
.searchable-select, .searchable-select * { box-sizing: border-box; }
.searchable-select { position: relative; width: 100%; }
.select-control { position: relative; display: flex; align-items: stretch; width: 100%; height: 38px; min-height: 38px; }
.select-control input {
  width: 100%;
  height: 100%;
  min-height: 38px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  padding: 7px 70px 7px 9px;
  font: inherit;
  background: #fff;
}
.select-toggle,
.select-clear {
  position: absolute;
  top: 4px;
  width: 30px;
  height: 30px;
  min-height: 30px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: #374151;
  cursor: pointer;
  font: inherit;
  line-height: 1;
}
.select-toggle { right: 4px; }
.select-clear { right: 36px; }
.select-toggle:hover,
.select-clear:hover { background: #f3f4f6; }
.select-menu {
  position: absolute;
  z-index: 30;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  max-height: 280px;
  overflow: auto;
  border: 1px solid #d1d5db;
  border-radius: 8px;
  background: #fff;
  box-shadow: 0 14px 30px rgba(15, 23, 42, .16);
  padding: 6px;
}
.select-option {
  display: grid;
  gap: 2px;
  width: 100%;
  min-height: 38px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: #111827;
  padding: 8px;
  text-align: left;
  cursor: pointer;
  font: inherit;
}
.select-option small { color: #6b7280; font-size: 12px; }
.select-option:hover, .select-option.active { background: #f3f6fb; }
.select-option.selected { background: #eef5ff; color: #174ea6; }
.select-empty { padding: 12px; color: #6b7280; font-size: 13px; }
.disabled { opacity: .7; }
</style>
