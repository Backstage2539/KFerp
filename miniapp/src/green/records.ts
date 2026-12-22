import { request } from './api'
import { localTime } from '../utils/greenBatch'

export const types = {text:'文本',number:'数字',datetime:'日期时间',select:'单选',image:'图片'}
export type ColumnKind = keyof typeof types
export type Cell = string | number
export interface Column { id:string; name:string; kind:ColumnKind; options?:string[]; deleted?:boolean }
export interface RecordTable { column_order?:string[]; id:string; name:string; columns:Column[]; version:number }
export interface TableRow { id:string; values:Record<string,Cell>; version:number; row_no?:number; created_at?:string; created_by?:string; actor?:string; updated_at?:string }
export function creationTime(row:TableRow,draft?:boolean){
 if(row.created_at)return localTime(row.created_at)
 if(draft)return '随批次保存'
 return row.version?'历史未记录':'保存时生成'
}
export function recordColumnName(column:Column){
 return ['序号','时间','操作人'].includes(column.name)?column.name+'（自定义）':column.name
}
export interface SheetColumn { id:string; label:string; field?:Column }
export function sheetColumns(columns:Column[], order?:string[]):SheetColumn[] {
 const fields=columns.map(field=>({id:field.id,label:(recordColumnName(field)||'未命名列')+(field.deleted?'（已删除）':''),field}))
 const defaults:SheetColumn[]=[{id:':row',label:'序号'},...fields,{id:':time',label:'时间'},{id:':actor',label:'操作人'}]
 if(!order?.length)return defaults
 const remaining=new Map(defaults.map(c=>[c.id,c]))
 const result:SheetColumn[]=[]
 for(const id of order){
  const col=remaining.get(id)
  if(col){result.push(col);remaining.delete(id)}
 }
 const extra=[...remaining.values()]
 const tail=result.findIndex(col=>col.id===':time'||col.id===':actor')
 result.splice(tail<0?result.length:tail,0,...extra)
 return result
}
export function movedColumns(columns:SheetColumn[],from:string,to:string){
 const ids=columns.map(c=>c.id)
 const origin=ids.indexOf(from),dest=ids.indexOf(to)
 if(origin>=0 && dest>=0)ids.splice(dest,0,ids.splice(origin,1)[0])
 return ids
}
export function newID() {return Date.now().toString(36)+'-'+Math.random().toString(36).slice(2)+'-'+Math.random().toString(36).slice(2)}
export const listTemplates=()=>request<RecordTable[]>('/templates')
export const getTemplate=(id:string)=>request<RecordTable>('/templates/'+encodeURIComponent(id))
export const saveSchema=(t:RecordTable)=>request<RecordTable>(t.version?'/templates/'+encodeURIComponent(t.id):'/templates',t.version?'PUT':'POST',t)
export const archives=()=>request<RecordTable[]>('/tables')
export const archiveTable=(id:string)=>request<RecordTable>('/tables/'+encodeURIComponent(id))
export const archiveRows=(id:string,page:number)=>request<TableRow[]>('/tables/'+encodeURIComponent(id)+'/rows?page='+page)

export interface RowCorrection {actor:string;at:string;before:TableRow['values'];after:TableRow['values']}
export const archiveCorrections=(id:string,row:string,page:number)=>request<RowCorrection[]>('/tables/'+encodeURIComponent(id)+'/rows/'+encodeURIComponent(row)+'/corrections?page='+page)

export interface LocalTable {template:RecordTable;rows:TableRow[]}
interface BatchTableDraft {token:string;tables:Record<string,LocalTable>}
const sessions=new Map<string,BatchTableDraft>()
export function registerTableDraft(key:string,token:string,tables:Record<string,LocalTable>){
 sessions.set(key,{token,tables})
 return ()=>{sessions.delete(key)}
}
export function lookupTableDraft(key:string,token:string){
 const draft=sessions.get(key)
 if(!draft || draft.token!==token) throw new Error('批次草稿已关闭，请返回批次重新打开')
 return draft.tables
}
export function draftPayload(tables:Record<string,LocalTable>){
 return Object.fromEntries(Object.entries(tables).map(([field,{template,rows}])=>[field,{
  template_id:template.id,template_version:template.version,...(template.column_order?.length?{column_order:template.column_order}:{}),rows:rows.map(({id,values})=>({id,values}))
 }]))
}
export interface Instance {field_name:string;active:boolean;table?:RecordTable;template_id?:string;revision:number;count:number;rows:TableRow[]}
const slot=(batch:string,field:string)=>'/batches/'+encodeURIComponent(batch)+'/tables/'+encodeURIComponent(field)
export const instance=(batch:string,field:string,page=1)=>request<Instance>(slot(batch,field)+'?order=position&page='+page)
export const saveColumnOrder=(batch:string,field:string,column_order:string[],revision:number)=>
 request<{revision:number}>(slot(batch,field)+'/column-order','PUT',{column_order,revision})
export const moveReading=(batch:string,field:string,row:string,target:string,revision:number)=>
 request<{revision:number}>(slot(batch,field)+'/rows/'+encodeURIComponent(row)+'/position','PUT',{target_id:target,revision})
export const pickTemplate=(batch:string,field:string,t:RecordTable,revision:number,clear:boolean)=>
 request(slot(batch,field),'PUT',{template_id:t.id,template_version:t.version,revision,clear})
export function saveReading(batch:string,field:string,table:RecordTable,r:TableRow){
 const path=slot(batch,field)+'/rows'
 return request<TableRow>(r.version?path+'/'+encodeURIComponent(r.id):path,r.version?'PUT':'POST',{id:r.id,version:r.version,values:r.values,schema_version:table.version})
}
