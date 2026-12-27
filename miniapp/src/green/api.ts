import type { GreenCriteria } from './queryCriteria'
import { buildAPIURL, miniRequest, miniUpload, isUnauthorizedRequestError } from '../api/client'
import { useSessionStore } from '../stores/session'
import type { Batch, Config, Tag, Value } from '../utils/greenBatch'

import { cachedGreenPhoto, clearGreenPhotoFiles, persistGreenPhoto, photoCacheGeneration } from '../utils/greenPhotoFiles'
import { preparePhotoUpload } from './photoUpload'

const base = '/api/mini/employee/green'
export function request<T>(path: string, method: 'GET' | 'POST' | 'PUT' | 'DELETE' = 'GET', data?: object) {
  return miniRequest<T>(base + path, { method, token: useSessionStore().token, data })
}
export const findTags = (field: string, query: string, page: number) =>
  request<Tag[]>('/tags?field=' + encodeURIComponent(field) + '&q=' + encodeURIComponent(query) + '&page=' + page)
export const saveTag = (field: string, name: string, code: string, manage: boolean, previous: string) =>
  request<Tag>('/tags', manage ? 'PUT' : 'POST', { field, name, code, previous })
export const previewNumber = (config_version: number, values: Record<string, Value>, text_values: Record<string, string>) =>
  request<{no: string}>('/preview', 'POST', { config_version, values, text_values })
export const getConfig = () => request<Config>('/config').catch(error => {
  if (isUnauthorizedRequestError(error)) clearGreenPhotoFiles()
  throw error
})
export const getSettings = () => request<Config>('/settings')
export const changeConfig = (data: object) => request<Config>('/config', 'PUT', data)
export const findBatches = (q: string, page: number) => request<Batch[]>('/batches?q=' + encodeURIComponent(q) + '&page=' + page)
export const getBatch = (no: string) => request<Batch>('/batches/' + encodeURIComponent(no))
export const deleteBatch = (no: string, version: number) => request<{deleted: boolean}>('/batches/' + encodeURIComponent(no) + '?version=' + version, 'DELETE')
export const saveBatch = (no: string, data: object) => request<Batch>(no ? '/batches/' + encodeURIComponent(no) : '/batches', no ? 'PUT' : 'POST', data)
export type RenumberCommand = {version: number; config_version: number} & (
  | {mode: 'manual'; no: string}
  | {mode: 'regenerate'; inputs: Record<string, string>}
)
export const renumberBatch = (no: string, data: RenumberCommand) =>
  request<Batch>('/batches/' + encodeURIComponent(no) + '/renumber', 'POST', data)
export async function choosePhotos(count: number, uploaded: (photo: {id: string}) => void) {
  const session = useSessionStore()
  const token = session.token
  const owner = photoOwner()
  const generation = photoCacheGeneration
  const chosen = await uni.chooseImage({ count, sizeType: ['compressed'], sourceType: ['album', 'camera'] })
  const paths = Array.isArray(chosen.tempFilePaths) ? chosen.tempFilePaths : [chosen.tempFilePaths]
  if (!paths[0]) throw new Error('未选择照片')
  for (const path of paths) {
    const uploadPath = await preparePhotoUpload(path)
    if (session.token !== token) throw new Error('登录已切换，请重新选择照片')
    const photo = await miniUpload<{id: string}>(base + '/photos', uploadPath, token)
    if (session.token !== token || generation !== photoCacheGeneration) throw new Error('登录已切换，请重新选择照片')
    if (owner && owner === photoOwner()) persistGreenPhoto(owner, photo.id, uploadPath)
    uploaded(photo)
  }
}

export async function choosePhoto() {
  let selected: {id: string} | undefined
  await choosePhotos(1, photo => { selected = photo })
  if (!selected) throw new Error('未选择照片')
  return selected
}
function photoOwner() {
  const session = useSessionStore()
  return ['employee','green_external'].includes(session.accountType) && session.permissions.includes('green_batches.write') ? session.employeeID : 0
}

const pendingPhotos = new Map<string, Promise<string>>()
export async function downloadPhoto(id: string, token: string): Promise<string> {
  const session = useSessionStore()
  if (!token || token !== session.token) throw new Error('请重新登录')
  const owner = photoOwner()
  const cached = cachedGreenPhoto(owner, id)
  if (cached) return cached
  const generation = photoCacheGeneration
  const key = JSON.stringify([generation, token, owner, id])
  const pending = pendingPhotos.get(key)
  if (pending) return pending
  const work = new Promise<string>((resolve, reject) => uni.downloadFile({
    url: buildAPIURL(base + '/photos/' + encodeURIComponent(id) + '?view=compact'),
    header: { Authorization: 'Bearer ' + token },
    success: res => {
      if (res.statusCode === 200) resolve(res.tempFilePath)
      else {
        if (session.token === token && (res.statusCode === 401 || res.statusCode === 403)) clearGreenPhotoFiles()
        reject(new Error('照片读取失败'))
      }
    },
    fail: reject,
  })).then(path => {
    if (generation !== photoCacheGeneration || token !== session.token || owner !== photoOwner()) throw new Error('登录或权限已变更，请重新打开')
    return persistGreenPhoto(owner, id, path)
  }).finally(() => pendingPhotos.delete(key))
  pendingPhotos.set(key, work)
  return work
}
export function errorText(error: unknown) {
  return error instanceof Error ? error.message : '操作失败，请重试'
}

function batchParams(q: string, filters: Record<string, string>, criteria: GreenCriteria, extra: Record<string, string>) {
  const params: Record<string, string> = {q, filters: JSON.stringify(filters), ...extra}
  if (criteria.stage) params.stage = criteria.stage
  if (criteria.ranges && Object.keys(criteria.ranges).length) {
    params.date_ranges = JSON.stringify(criteria.ranges)
  }
  return Object.entries(params).map(([key, value]) => key + '=' + encodeURIComponent(value)).join('&')
}

export function queryBatches(q: string, sort: string, order: string, cursor: string,
  filters: Record<string, string>, criteria: GreenCriteria = {}) {
  const params = batchParams(q, filters, criteria, {sort, order, cursor})
  return request<{rows: Batch[]; next: string}>('/list?' + params)
}

export interface BatchSum {
  total: string
  filled: number
  matched: number
}

export function sumBatches(q: string, filters: Record<string, string>, criteria: GreenCriteria, field: string) {
  return request<BatchSum>('/sum?' + batchParams(q, filters, criteria, {field}))
}

export async function exportBatches(photos:boolean){
 const session=useSessionStore(),token=session.token
 const file=await uni.downloadFile({url:buildAPIURL(base+'/export?photos='+(photos?'1':'0')),header:{Authorization:'Bearer '+token}})
 if(session.token!==token)throw new Error('登录已切换，请重新导出')
 if(file.statusCode!==200)throw new Error('导出失败，请重试')
 await uni.openDocument({filePath:file.tempFilePath,fileType:'xlsx',showMenu:true})
}
