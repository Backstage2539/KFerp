import { buildAPIURL, miniRequest, miniUpload } from '../api/client'
import { useSessionStore } from '../stores/session'
import type { Batch, Config, Tag, Value } from '../utils/greenBatch'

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
export const getConfig = () => request<Config>('/config')
export const getSettings = () => request<Config>('/settings')
export const changeConfig = (data: object) => request<Config>('/config', 'PUT', data)
export const findBatches = (q: string, page: number) => request<Batch[]>('/batches?q=' + encodeURIComponent(q) + '&page=' + page)
export const getBatch = (no: string) => request<Batch>('/batches/' + encodeURIComponent(no))
export const deleteBatch = (no: string, version: number) => request<{deleted: boolean}>('/batches/' + encodeURIComponent(no) + '?version=' + version, 'DELETE')
export const saveBatch = (no: string, data: object) => request<Batch>(no ? '/batches/' + encodeURIComponent(no) : '/batches', no ? 'PUT' : 'POST', data)
export async function choosePhoto() {
  const chosen = await uni.chooseImage({ count: 1, sizeType: ['compressed'], sourceType: ['album', 'camera'] })
  const path = chosen.tempFilePaths[0]
  if (!path) throw new Error('未选择照片')
  return miniUpload<{id: string}>(base + '/photos', path, useSessionStore().token)
}
export function downloadPhoto(id: string, token: string): Promise<string> {
  return new Promise((resolve, reject) => uni.downloadFile({
    url: buildAPIURL(base + '/photos/' + encodeURIComponent(id)),
    header: { Authorization: 'Bearer ' + token },
    success: r => r.statusCode === 200 ? resolve(r.tempFilePath) : reject(new Error('照片读取失败')),
    fail: reject,
  }))
}
export function errorText(error: unknown) {
  return error instanceof Error ? error.message : '操作失败，请重试'
}
