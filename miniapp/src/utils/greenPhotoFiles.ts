import { configuredMiniappEnvironment } from '../config/environment'

declare const wx: { env: { USER_DATA_PATH: string }; getFileSystemManager: typeof uni.getFileSystemManager }

export const greenPhotoLimit = 300_000
export let photoCacheGeneration = 0
const maxFiles = 64
const validID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i

function root() {
  return wx.env.USER_DATA_PATH + '/green-photos-v1-' + configuredMiniappEnvironment().environment
}

function sizeOf(fs: UniNamespace.FileSystemManager, path: string) {
  const stat = fs.statSync(path) as UniNamespace.Stats
  return stat.size
}

export function photoFileSize(path: string) {
  try { return sizeOf(wx.getFileSystemManager(), path) } catch { return 0 }
}

export function cachedGreenPhoto(employee: number, id: string): string {
  if (!employee || !validID.test(id)) return ''
  for (const ext of ['jpg', 'png']) {
    try {
      const path = root() + '/' + employee + '-' + id + '.' + ext
      const size = sizeOf(wx.getFileSystemManager(), path)
      if (size > 0 && size < greenPhotoLimit) return path
    } catch { /* A missing or evicted file is a cache miss. */ }
  }
  return ''
}

export function persistGreenPhoto(employee: number, id: string, temp: string): string {
  if (!employee || !validID.test(id)) return temp
  try {
    const fs = wx.getFileSystemManager()
    const size = sizeOf(fs, temp)
    if (size <= 0 || size >= greenPhotoLimit) return temp
    const magic = String(fs.readFileSync(temp, 'hex', 0, 3)).slice(0, 6).toLowerCase()
    const ext = magic === 'ffd8ff' ? 'jpg' : magic === '89504e' ? 'png' : ''
    if (!ext) return temp
    const dir = root()
    try { fs.accessSync(dir) } catch { fs.mkdirSync(dir, true) }
    const files = fs.readdirSync(dir).filter(name => /\.(jpg|png)$/.test(name))
    if (files.length >= maxFiles) {
      const byAge = files.map(name => ({
        name, age: (fs.statSync(dir + '/' + name) as UniNamespace.Stats).lastModifiedTime,
      })).sort((a, b) => a.age - b.age)
      for (const entry of byAge.slice(0, files.length - maxFiles + 1)) fs.unlinkSync(dir + '/' + entry.name)
    }
    const path = dir + '/' + employee + '-' + id + '.' + ext
    // Never expose a partial copy as a hit. Synchronous writes serialize this small staging file.
    const staging = dir + '/incoming.part'
    fs.copyFileSync(temp, staging)
    fs.renameSync(staging, path)
    return path
  } catch {
    // Full or unavailable local storage must not prevent viewing a downloaded image.
    return temp
  }
}

export function discardGreenPhoto(path: string) {
  try {
    if (path.startsWith(root() + '/')) wx.getFileSystemManager().unlinkSync(path)
  } catch { /* The file may already have been evicted. */ }
}

export function clearGreenPhotoFiles() {
  photoCacheGeneration++
  try { wx.getFileSystemManager().rmdirSync(root(), true) } catch { /* No cache on this device yet. */ }
}
