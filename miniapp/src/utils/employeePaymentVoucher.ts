import { buildEmployeeVoucherPath, uploadEmployeeOrderPaymentVoucher, type EmployeeOrderAsset } from '../api/customerPortal'
import { buildAPIURL } from '../api/client'
import { miniappDownloadStatusError, downloadFailureMessage } from './fileOutput'

export function employeePaymentNeedsVoucher(status: string) {
  return /已付款|已收款|已支付/.test(status)
}

export async function chooseEmployeePaymentVoucher(token: string, orderID: number): Promise<(EmployeeOrderAsset & { tempPath: string }) | undefined> {
  const path = await new Promise<string>((resolve, reject) => {
    uni.chooseImage({
      count: 1,
      sizeType: ['compressed'],
      sourceType: ['album', 'camera'],
      success: result => resolve(result.tempFilePaths[0] || ''),
      fail: error => {
        if (/cancel/i.test(error.errMsg || '')) resolve('')
        else reject(new Error('未能打开照片，请检查微信相册权限后重试'))
      },
    })
  })
  if (!path) return
  const { asset } = await uploadEmployeeOrderPaymentVoucher(token, orderID, path)
  if (!asset?.id) throw new Error('凭证上传未完成，请重试')
  return { ...asset, tempPath: path }
}

// The employee route resolves the order's saved voucher. Never send the bearer token to an asset URL.
function downloadVoucher(orderID: number, token: string) {
  return new Promise<{ path: string; contentType: string }>((resolve, reject) => {
    const url = buildAPIURL(buildEmployeeVoucherPath(orderID))
    let contentType = ''
    const task = uni.downloadFile({
      url, header: { Authorization: 'Bearer ' + token },
      success: result => {
        if (result.statusCode !== 200 || !result.tempFilePath) {
          reject(miniappDownloadStatusError(result.statusCode))
          return
        }
        resolve({ path: result.tempFilePath, contentType })
      },
      fail: error => reject(new Error(downloadFailureMessage(error.errMsg, url).title)),
    })
    task?.onHeadersReceived?.(({ header }) => {
      contentType = String(header?.['Content-Type'] || header?.['content-type'] || '').split(';')[0].trim().toLowerCase()
    })
  })
}

function isVoucherPDF(path: string, contentType: string) {
  if (contentType === 'application/pdf') return true
  if (contentType.startsWith('image/')) return false
  // Some WeChat versions expose no response headers and use extensionless temporary names.
  try {
    return uni.getFileSystemManager().readFileSync(path, 'ascii', 0, 5) === '%PDF-'
  } catch {
    return /\.pdf$/i.test(path)
  }
}

export async function previewEmployeePaymentVoucher(session: { token: string }, orderID: number, tempPath = '') {
  const token = session.token
  if (!token) throw new Error('登录已失效，请重新登录')
  if (!tempPath && !(Number.isSafeInteger(orderID) && orderID > 0)) throw new Error('请先保存订单')
  const { path, contentType } = tempPath
    ? { path: tempPath, contentType: 'image/local' }
    : await downloadVoucher(orderID, token)
  if (session.token !== token) throw new Error('登录已切换，请重新查看')
  if (isVoucherPDF(path, contentType)) {
    await uni.openDocument({ filePath: path, fileType: 'pdf', showMenu: false })
  } else {
    await uni.previewImage({ urls: [path], current: path, showmenu: false })
  }
}
