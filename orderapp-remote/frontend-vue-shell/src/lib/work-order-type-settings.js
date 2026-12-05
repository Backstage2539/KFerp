export function newWorkOrderType() {
  return {
    id: 0,
    revision: 0,
    name: '',
    status: 'draft',
    input_kind: 'green',
    output_kind: 'bulk_roasted',
    output_unit: 'kg',
    output_grams: 1000,
    yield_rate: 0.85,
    route_id: 0,
    operation_step_id: 0,
    grind_step_id: 0,
    grind_route_id: 0,
    grind_yield_rate: 0.98,
    spec_template_version_id: 0,
    spec_template_variant_id: 0,
    all_customers: false,
    customer_ids: [],
  }
}
export function previewInputGrams(form, qty, input = form.input_kind) {
  if (!(form.yield_rate > 0 && form.yield_rate <= 1 && qty > 0 && form.output_grams > 0)) return null
  const direct = Math.ceil((qty * form.output_grams) / form.yield_rate - 1e-9)
  if (form.output_kind === 'drip' && input === 'roasted') {
    if (!(form.grind_yield_rate > 0 && form.grind_yield_rate <= 1)) return null
    return Math.ceil(direct / form.grind_yield_rate - 1e-9)
  }
  return direct
}
export function publicationPayload(p, steps) {
  return {
    ...p,
    route_id: steps.find((s) => s.id === p.operation_step_id)?.parent_id || 0,
    grind_route_id: steps.find((s) => s.id === p.grind_step_id)?.parent_id || 0,
    customer_ids: p.all_customers ? [] : [...(p.customer_ids || [])],
  }
}
