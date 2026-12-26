// Both clients use the same ordered draft. Only a current server trial can
// supply yields, remaining quantities, prices and the submission revision.
const byType = (batch, id) => batch?.options?.find(option => option.work_order_type_id === id)
const label = option => [option?.product_name, option?.spec_name].filter(Boolean).join(' ') || '未记录规格'
export const roastWeight = grams => Number.isFinite(grams) ? grams / 1000 + ' kg' : '—'
// Keep the individual selections when a saved order is opened. Older orders
// only recorded input_g, which was always a single workstation preset.
function selectedPresets(batch) {
  if (batch?.preset_g?.length) return [...batch.preset_g].sort((a,b)=>a-b)
  return batch?.input_g && !batch.custom_g ? [batch.input_g] : []
}

export function roastComposition(batch) {
  const parts=selectedPresets(batch).map(roastWeight)
  if (batch?.custom_g) parts.push('自定义 '+roastWeight(batch.custom_g))
  return parts.length>1 || batch?.custom_g ? parts.join(' + ') : ''
}

function kilogramsToGrams(value) {
  if (!/^\d+(?:\.\d{1,3})?$/.test(value)) return NaN
  const [kg, fraction='']=value.split('.')
  return Number(kg + fraction.padEnd(3,'0'))
}

const fillLine = id => ({work_order_type_id:id, qty:0, fill:true})
const colors = ['#27835b','#4380a5','#c28942','#9169a7']
const key = () => 'roast-' + Date.now() + '-' + Math.random().toString(36).slice(2, 11)
const quantityError = (line, index) => !line.fill && (!/^\d+$/.test(String(line.qty)) ||
  !Number.isSafeInteger(Number(line.qty)) || (index > 0 && !Number(line.qty)))
  ? (index ? '请填写正整数袋数，或移除此项。' : '请填写非负整数袋数。') : ''

export function roastResults(batch) {
  return (batch?.lines || []).filter(line => line.qty > 0).map(line => {
    const title = label(byType(batch, line.work_order_type_id))
    const packed = line.box_type_id > 0
    const box = packed ? byType(batch, line.box_type_id) : null
    const amount = packed ? (line.box_qty || 0) + ' 盒 · 散袋 ' + (line.loose_qty || 0) + ' 袋' : line.qty + ' 袋'
    const detail = packed ? '制袋 ' + line.qty + ' 袋 · ' + (box?.spec_name || (box?.bags_per_box ? box.bags_per_box + ' 袋/盒' : '装盒')) + ' · ' + amount : amount
    const actual = [
      line.actual_qty != null ? (packed ? '制袋 ' : '') + line.actual_qty + ' 袋' : '',
      line.actual_box_qty != null ? line.actual_box_qty + ' 盒' : '',
      line.actual_loose_qty != null ? '散袋 ' + line.actual_loose_qty + ' 袋' : '',
    ].filter(Boolean).join(' · ')
    const fillReview = line.fill ? line.fill_review?.message : ''
    return { title, amount, detail, actual, fill:line.fill, fillReview, error:line.error || '' }
  })
}

export function roastSummary(batch) {
  return roastResults(batch).map(row => row.title + ' × ' + row.amount).join('、')
}

// A saved spec can only be replayed against the same customer's published SKU.
export function replacementProducts(batch, catalog) {
  const first = batch?.lines?.[0]?.work_order_type_id
  const frozen = byType(batch, first)
  const eligible = catalog.filter(p=>p.roast_required && !p.roast_downstream)
  const selected = eligible.find(p=>p.id === first && p.product_id === frozen?.product_id && p.bom_spec_id === frozen?.bom_spec_id)
  if (!selected) throw new Error('原工单规格已变更，请联系工厂核对后再调整。')
  return [selected, ...eligible.filter(p=>p.product_id === selected.product_id && p.id !== first)]
}

function compatibleBoxes(options, id, quantity, selected) {
  return options.filter(o => o.kind === 'carton' && o.parent_type_id === id && o.bags_per_box > 0)
    .map(o => {
      const fits = o.minimum_qty > 0 && quantity >= o.bags_per_box * o.minimum_qty
      return {
        id:o.work_order_type_id, label:o.spec_name || o.bags_per_box + ' 袋/盒', fits,
        selected:o.work_order_type_id === selected,
        hint:fits ? '' : o.minimum_qty > 0 ? '最低 ' + o.minimum_qty + ' 盒，需 ' + o.bags_per_box * o.minimum_qty + ' 袋' : '暂不可生产',
      }
    })
}

export class RoastOrder {
  constructor(quote) {
    this.quote = quote
    this.product = null
    this.draft = []
    this.presets = []
    this.customKg = ''
    this.catalog = null
    this.preview = null
    this.error = ''
    this.pending = false
    this.sequence = 0
    this.retryKey = ''
    this.timer = null
  }

  get capacities() {
    return [...new Set((this.catalog?.capacity_g || []).filter(n => n > 0))].sort((a,b)=>a-b)
  }
  get customError() {
    if (!this.customKg) return ''
    const g = kilogramsToGrams(this.customKg)
    if (!Number.isSafeInteger(g)) return '请按 kg 输入自定义数量，最多 3 位小数。'
    const minimum = this.capacities[0]
    if (!minimum) return '暂无可用的烘焙档，请联系工厂。'
    if (g <= minimum) return '自定义烘焙数量必须大于最低产能 '+roastWeight(minimum)+'。'
    if (!Number.isSafeInteger(g + this.presetTotal)) return '请核对烘焙总量。'
    return ''
  }
  get presetTotal() { return this.presets.reduce((sum,g)=>sum+g,0) }
  get input() {
    if (this.customError) return 0
    return this.presetTotal + (this.customKg ? kilogramsToGrams(this.customKg) : 0)
  }
  get plan() { return this.input > 0 ? this.preview?.roast_batch : null }
  get summary() { return roastSummary(this.plan) }
  get problem() {
    if (this.customError) return ''
    if (this.error || this.pending) return this.error
    const reason = this.preview?.roast_batch?.error
    if (reason) return this.plan?.lines?.some(line=>line.error===reason) ? '' : reason
    if (this.catalog && !this.capacities.length) return '暂无可用的烘焙档，请联系工厂。'
    if (!this.input || this.draft.some(quantityError) || this.plan?.lines?.some(line=>line.error)) return ''
    if (!this.plan?.lines?.some(line=>line.qty > 0)) return '请至少分配一种成品。'
    if (!this.ready) return '暂不可提交，请核对用料、加工规格和生产量。'
    return ''
  }
  get ready() {
    const plan = this.plan
    const confirmed = selectedPresets(plan)
    return Boolean(!this.pending && !this.error && this.preview?.can_submit &&
      plan?.revision && !plan.error && !this.customError &&
      (plan.custom_g || 0) === (this.customKg ? kilogramsToGrams(this.customKg) : 0) &&
      confirmed.length === this.presets.length &&
      this.presets.every((g,i)=>confirmed[i] === g && this.capacities.includes(g)) &&
      plan.input_g === this.input && plan.lines?.some(line=>line.qty > 0) &&
      plan.lines.length === this.draft.length && plan.lines.every((line,i) => {
        const entered = this.draft[i]
        return !line.error && line.work_order_type_id === entered.work_order_type_id &&
          (line.box_type_id || 0) === (entered.box_type_id || 0) && !!line.fill === entered.fill &&
          (entered.fill || Number(entered.qty) === line.qty)
      }))
  }

  get rows() {
    if (!this.input) return []
    const options = this.catalog?.options || []
    return this.draft.map((line,index)=>{
      const id = line.work_order_type_id
      const spec = byType(this.catalog,id)
      const result = this.plan?.lines?.[index]
      const amount = line.fill ? result?.qty ?? '' : line.qty
      const boxes = spec?.kind === 'filter' ? compatibleBoxes(options,id,Number(amount),line.box_type_id) : []
      const variants = index && spec?.kind === 'filter'
        ? options.filter(o=>o.kind === 'filter' && o.work_order_type_id !== id && o.minimum_qty > 0 && !this.chosen(o))
          .map(o=>({id:o.work_order_type_id,label:label(o)})) : []
      const used = result?.used_g || 0
      const share = this.plan?.output_g > 0 ? Math.min(100, used / this.plan.output_g * 100) : 0
      return { id, index, label:label(spec || (index === 0 && this.product)), amount, fill:line.fill,
        minimum:spec?.minimum_qty, maximum:result?.maximum_qty, used, share:share+'%', color:colors[index%colors.length],
        error:quantityError(line,index) || result?.error || '', variants, boxes, box:line.box_type_id,
        packing:result && line.box_type_id ? (result.box_qty || 0)+' 盒 · 散袋 '+(result.loose_qty || 0)+' 袋' : '',
      }
    })
  }
  chosen(option) { return this.draft.some(row=>row.work_order_type_id === option.work_order_type_id) }
  get candidates() {
    if (this.plan?.lines?.some(line=>line.error)) return []
    return (this.plan?.options || []).filter(o=> (o.kind==='bean'||o.kind==='filter') &&
      !this.chosen(o) && o.maximum_qty > 0 && o.minimum_qty > 0)
  }
  get offers() {
    return this.candidates.filter(o=>o.maximum_qty >= o.minimum_qty)
      .map(o=>({id:o.work_order_type_id,label:label(o),maximum:o.maximum_qty,minimum:o.minimum_qty}))
  }
  get notices() {
    if (!this.offers.length) return []
    return this.candidates.filter(o=>o.maximum_qty < o.minimum_qty).map(o=>{
      const missing = Math.ceil(o.minimum_qty * (o.consumption_g || o.weight_g) - this.plan.remaining_g - 1e-8)
      return label(o)+' 最多 '+o.maximum_qty+' 袋，最低 '+o.minimum_qty+' 袋，还差 '+(o.minimum_qty-o.maximum_qty)+' 袋'+(missing>0?'（'+missing+' g 熟豆）':'')+'。'
    })
  }

  start(product, previous) {
    this.product = product
    this.presets = selectedPresets(previous)
    this.customKg = previous?.custom_g ? String(previous.custom_g / 1000) : ''
    this.draft = previous?.lines?.map(l=>({
      work_order_type_id:l.work_order_type_id, qty:l.fill ? 0 : l.qty, fill:!!l.fill,
      ...(l.box_type_id ? {box_type_id:l.box_type_id} : {}),
    })) || [fillLine(product.id)]
    this.catalog = previous || null
    return this.changed()
  }
  switchProduct(product) {
    if (product.id === this.product?.id) return
    if (product.product_id !== this.product?.product_id || !this.input) return this.start(product)
    const match = this.draft.findIndex(l=>l.work_order_type_id === product.id)
    this.product = product
    if (match > 0) [this.draft[0], this.draft[match]] = [this.draft[match], this.draft[0]]
    else if (match < 0) {
      this.draft[0].work_order_type_id = product.id
      delete this.draft[0].box_type_id
    }
    return this.changed()
  }
  chooseBatch(grams) {
    if (!this.capacities.includes(grams)) return
    this.presets = this.presets.includes(grams)
      ? this.presets.filter(g=>g!==grams)
      : [...this.presets,grams].sort((a,b)=>a-b)
    return this.changed()
  }
  setCustomKg(value,debounce=false) {
    this.customKg = String(value ?? '').trim()
    return this.changed(debounce)
  }
  setQuantity(index,qty,debounce=false) {
    const line = this.draft[index]
    line.fill = qty === null
    line.qty = qty ?? 0
    return this.changed(debounce)
  }
  adjust(index,delta) {
    const current = this.rows[index].amount
    if (current !== '') return this.setQuantity(index,Math.max(0,Number(current)+delta))
  }
  add(id) {
    if (!this.offers.some(o=>o.id === id)) return
    this.draft.push(fillLine(id))
    return this.changed()
  }
  remove(index) {
    if (index <= 0) return
    this.draft.splice(index,1)
    return this.changed()
  }
  replace(index,id) {
    if (!this.rows[index].variants.some(v=>v.id === id)) return
    const line = this.draft[index]
    line.work_order_type_id = id
    delete line.box_type_id
    return this.changed()
  }
  pack(index,id) {
    if (id && !this.rows[index].boxes.some(o=>o.id === id && o.fits)) return
    if (id) this.draft[index].box_type_id = id
    else delete this.draft[index].box_type_id
    return this.changed()
  }

  payload() {
    const p = this.product
    const roast_batch = this.input ? {
      input_g:this.input,
      ...(this.presets.length > 1 || (this.presets.length && this.customKg) ? {preset_g:[...this.presets]} : {}),
      ...(this.customKg ? {custom_g:kilogramsToGrams(this.customKg)} : {}),
      lines:this.draft.map(l=>({...l,qty:Number(l.qty)})),
      ...(this.ready ? {revision:this.plan.revision} : {}),
    } : {}
    return {work_order_type_id:p.id,type_version_id:p.version_id,product_id:p.product_id,bom_spec_id:p.bom_spec_id,
      qty:1,roast_batch,idempotency_key:this.retryKey}
  }
  dispose() {
    clearTimeout(this.timer)
    this.sequence++
    this.preview = null
    this.pending = false
  }
  failed(message) {
    this.dispose()
    this.error = message
  }
  changed(debounce=false) {
    this.dispose()
    this.retryKey = key()
    this.error = ''
    if (this.customError || this.draft.some(quantityError)) return
    if (!this.input && this.catalog) return
    if (!debounce) return this.refresh()
    this.pending = true
    this.timer = setTimeout(()=>this.refresh(),220)
  }
  async refresh() {
    this.dispose()
    if (this.customError) return
    const mine = this.sequence
    this.error = ''
    this.pending = true
    try {
      const result = await this.quote(this.payload())
      if (mine !== this.sequence) return
      if (!result?.roast_batch) throw new Error('无法读取烘焙档，请重新试算。')
      this.catalog = result.roast_batch
      this.preview = result
    } catch (e) {
      if (mine !== this.sequence) return
      this.error = e?.message || '试算失败，请重试。'
      // A selected capacity may disappear before submit. Requery the menu
      // independently, never replacing an operator's choice with the first slot.
      if (this.input && (e?.status === 400 || e?.statusCode === 400 || /烘焙档|最低产能/.test(this.error))) {
        try {
          const menu = await this.quote({...this.payload(),roast_batch:{}})
          if (mine !== this.sequence || !menu?.roast_batch) return
          this.catalog = menu.roast_batch
          this.presets = this.presets.filter(g=>this.capacities.includes(g))
          if (!this.capacities.length) this.customKg = ''
        } catch {
          // Keep the original rejection and offer a manual retry.
        }
      }
    } finally {
      if (mine === this.sequence) this.pending = false
    }
  }
}
