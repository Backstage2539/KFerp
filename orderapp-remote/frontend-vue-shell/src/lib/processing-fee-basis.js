export const basisOptions = [
  { value: 'actual_input_kg', label: '实际投入（kg）' },
  { value: 'actual_output_kg', label: '实际产出（kg）' },
  { value: 'actual_minutes', label: '实际工序分钟' },
  { value: 'actual_units', label: '实际成品件数' },
  { value: 'fixed_per_work_order', label: '每工单固定费' },
  { value: 'factory_material_actual_cost', label: '工厂物料实际成本（倍率）' },
  { value: 'factory_material_consumed', label: '厂供物料实际净用量' },
]

export function basisLabel(value) { return basisOptions.find((row) => row.value === value)?.label || value || '-' }
