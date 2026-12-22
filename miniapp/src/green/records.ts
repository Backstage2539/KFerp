import { request } from './api'
import type { Config } from '../utils/greenBatch'

export const types = {text:'文本',number:'数字',datetime:'日期时间',select:'单选',image:'图片'}
export type ColumnKind = keyof typeof types
export type Cell = string | number
export interface Column { id:string; name:string; kind:ColumnKind; options?:string[]; deleted?:boolean }
export interface RecordTable { id:string; name:string; columns:Column[]; version:number }
export interface TableRow { id:string; values:Record<string,Cell>; version:number; actor?:string; updated_at?:string }
export function newID() {return Date.now().toString(36)+'-'+Math.random().toString(36).slice(2)+'-'+Math.random().toString(36).slice(2)}
export const listTables=()=>request<RecordTable[]>('/tables')
export const getTable=(id:string)=>request<RecordTable>('/tables/'+encodeURIComponent(id))
export const rows=(id:string,page:number)=>request<TableRow[]>('/tables/'+encodeURIComponent(id)+'/rows?page='+page)
export const saveSchema=(t:RecordTable)=>request<RecordTable>(t.version?'/tables/'+encodeURIComponent(t.id):'/tables',t.version?'PUT':'POST',t)
export const bindTable=(field:string,table_id:string,version:number)=>request<Config>('/dimensions/'+encodeURIComponent(field)+'/table','PUT',{version,table_id})
export function saveRow(table:RecordTable,row:TableRow) {
 const path='/tables/'+encodeURIComponent(table.id)+'/rows'
 return request<TableRow>(row.version?path+'/'+encodeURIComponent(row.id):path,row.version?'PUT':'POST',{...row,schema_version:table.version})
}
