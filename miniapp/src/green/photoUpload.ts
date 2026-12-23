import { greenPhotoLimit, photoFileSize } from '../utils/greenPhotoFiles'

// Some camera clients ignore the requested output width or JPEG quality.
// Measure the actual file and let the server enforce the same limit on upload.
export async function preparePhotoUpload(path: string) {
  let best = path
  let size = photoFileSize(path)
  if (!size || size < greenPhotoLimit) return path
  try {
    const info = await uni.getImageInfo({ src: path })
    const longest = Math.max(info.width, info.height)
    for (const [edge, quality] of [[1920, 82], [1280, 72], [960, 65]]) {
      const width = Math.max(1, Math.round(info.width * Math.min(1, edge / longest)))
      const output = await new Promise<string>((resolve, reject) => uni.compressImage({
        src: path, quality, compressedWidth: width,
        success: res => resolve(res.tempFilePath), fail: reject,
      }))
      const bytes = photoFileSize(output)
      if (bytes > 0 && bytes < size) {
        best = output
        size = bytes
        if (bytes < greenPhotoLimit) break
      }
    }
  } catch { /* Older clients can upload the smallest available candidate. */ }
  return best
}
