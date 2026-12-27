import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { previewEmployeePaymentVoucher } from './employeePaymentVoucher'

const downloadFile = vi.fn()
const previewImage = vi.fn()
const openDocument = vi.fn()
function download(contentType: string, statusCode = 200) {
  downloadFile.mockImplementationOnce(options => ({
    onHeadersReceived(callback: (response: object) => void) {
      callback({ header: { 'Content-Type': contentType } })
      options.success({ tempFilePath: 'wxfile://tmp/asset', statusCode })
    },
  }))
}
beforeEach(() => {
  vi.resetAllMocks()
  vi.stubEnv('VITE_KFERP_ENVIRONMENT','development')
  vi.stubEnv('VITE_KFERP_API_BASE','https://dev.qacoohee.com/app')
  vi.stubGlobal('uni', { downloadFile, openDocument, previewImage })
})
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs() })

it('downloads only an order-bound voucher with employee authorization and opens the local image', async () => {
  download('image/jpeg')
  await previewEmployeePaymentVoucher({ token: 'employee' }, 42)
  expect(downloadFile).toHaveBeenCalledWith(expect.objectContaining({
    url: 'https://dev.qacoohee.com/app/api/mini/employee/orders/42/payment-voucher',
    header: { Authorization: 'Bearer employee' },
  }))
  expect(previewImage).toHaveBeenCalledWith(expect.objectContaining({ urls: ['wxfile://tmp/asset'] }))
  expect(openDocument).not.toHaveBeenCalled()
})

it('uses the native PDF viewer and shows a just-picked replacement without fetching the saved voucher', async () => {
  download('application/pdf; charset=binary')
  await previewEmployeePaymentVoucher({ token: 'employee' }, 42)
  expect(openDocument).toHaveBeenCalledWith(expect.objectContaining({ filePath: 'wxfile://tmp/asset', fileType: 'pdf', showMenu: false }))
  await previewEmployeePaymentVoucher({ token: 'employee' }, 42, 'wxfile://tmp/replacement.png')
  expect(previewImage).toHaveBeenCalledWith(expect.objectContaining({ urls: ['wxfile://tmp/replacement.png'] }))
  expect(downloadFile).toHaveBeenCalledTimes(1)
})

it.each([401, 403, 404, 500])('never opens an HTTP %s error as proof', async status => {
  download('image/png', status)
  await expect(previewEmployeePaymentVoucher({ token: 'employee' }, 42)).rejects.toMatchObject({ statusCode: status })
  expect(previewImage).not.toHaveBeenCalled()
  expect(openDocument).not.toHaveBeenCalled()
})

it('drops an in-flight voucher on a session change', async () => {
  download('image/jpeg')
  const session = { token: 'employee' }
  const pending = previewEmployeePaymentVoucher(session, 42)
  session.token = 'another'
  await expect(pending).rejects.toThrow(/登录/)
  expect(previewImage).not.toHaveBeenCalled()
})
