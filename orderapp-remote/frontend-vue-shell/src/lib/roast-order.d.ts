type Product = { id:number, product_id:number, bom_spec_id:number, version_id:number }
type Line = { work_order_type_id:number, qty:number, fill:boolean, box_type_id?:number }
type Option = {
  work_order_type_id:number, product_id:number, bom_spec_id:number, product_name:string, spec_name:string, minimum_qty:number,
  weight_g?:number, consumption_g?:number, maximum_qty:number, kind:'bean'|'filter'|'carton', parent_type_id?:number, bags_per_box?:number
}
export type RoastBatch = {
  capacity_g:number[], input_g:number, preset_g?:number[], custom_g?:number, output_g:number, remaining_g:number,
  actual_output_g?:number, actual_remaining_g?:number, revision:string, error?:string,
  options:Option[], lines:Array<Line & {used_g:number,maximum_qty:number,box_qty?:number,loose_qty?:number,actual_qty?:number,actual_box_qty?:number,actual_loose_qty?:number,fill_review?:{message:string},error?:string}>
}
export type RoastPayload = {
  work_order_type_id:number, type_version_id:number, product_id:number, bom_spec_id:number,
  qty:number, idempotency_key:string, roast_batch:{input_g?:number,preset_g?:number[],custom_g?:number,lines?:Line[],revision?:string}
}
type Choice = {id:number,label:string}
export function replacementProducts<T extends Product>(batch:RoastBatch, catalog:T[]):T[]
export function roastWeight(g:number):string
export function roastComposition(batch?:RoastBatch):string
export function roastSummary(batch?:RoastBatch):string
export function roastResults(batch?:RoastBatch):Array<{title:string,amount:string,detail:string,actual:string,fill:boolean,fillReview?:string,error:string}>
export class RoastOrder<T extends {roast_batch?:RoastBatch}> {
  constructor(quote:(payload:RoastPayload)=>Promise<T>)
  product:Product|null
  readonly input:number
  presets:number[]
  customKg:string
  readonly customError:string
  setCustomKg(value:string,debounce?:boolean):void
  preview:T|null
  plan:RoastBatch|null
  error:string
  problem:string
  summary:string
  pending:boolean
  ready:boolean
  capacities:number[]
  offers:Array<Choice & {minimum:number, maximum:number}>
  notices:string[]
  rows:Array<Choice & {
    index:number,amount:number|string,fill:boolean,minimum:number,maximum:number,used:number,
    share:string,color:string,error:string,variants:Choice[],box?:number,packing:string,
    boxes:Array<Choice & {selected:boolean, fits:boolean, hint:string}>
  }>
  start(product:Product, previous?:RoastBatch):void
  switchProduct(product:Product):void
  chooseBatch(grams:number):void
  adjust(index:number,delta:number):void
  setQuantity(index:number,qty:string|number|null,debounce?:boolean):void
  add(id:number):void
  pack(index:number,id:number):void
  replace(index:number,id:number):void
  remove(index:number):void
  failed(message:string):void
  dispose():void
  refresh():void
  payload():RoastPayload
}
