import { regularChoice, type Field } from '../utils/greenBatch'

export async function scanRack(field?: Field): Promise<string | undefined> {
  let result: UniApp.ScanCodeSuccessRes
  try {
    result = await uni.scanCode({ onlyFromCamera: true, scanType: ['qrCode'] })
  } catch (error) {
    const message = String((error as { errMsg?: string })?.errMsg || '')
    if (/cancel/i.test(message)) return
    if (/auth|permission|deny|denied/i.test(message)) throw new Error('请允许使用相机后再扫码')
    throw new Error('扫码失败，请重试')
  }

  const raw = result.result
  if (typeof raw !== 'string' || !raw || raw.trim() !== raw ||
      !(/^[\p{Script=Han}A-Za-z0-9_]{1,60}$/u.test(raw) || /^-[1-9]\d{0,9}$/.test(raw))) {
    throw new Error('二维码内容不是有效的晒架号')
  }
  // Canonical integers follow the configured range. Padded rack IDs are literal strings.
  if (field && /^-?(0|[1-9]\d*)$/.test(raw) && Number.isSafeInteger(Number(raw)) &&
      String(Number(raw)) === raw && !regularChoice(field, raw)) {
    throw new Error('晒架号超出已设置的数字区间')
  }
  return raw
}
