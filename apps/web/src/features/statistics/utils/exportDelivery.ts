import { notify, STATISTICS_EXPORT_NOTICE_ID } from '@/shared/notifications'

export function downloadTextFile(
  filename: string,
  content: string,
  mimeType: string,
  successMessage: string,
): void {
  const blob = new Blob([content], { type: mimeType })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  URL.revokeObjectURL(url)
  notify(successMessage, 'success', { id: STATISTICS_EXPORT_NOTICE_ID })
}

export async function copyTextToClipboard(text: string, successMessage: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
    notify(successMessage, 'success', { id: STATISTICS_EXPORT_NOTICE_ID })
  } catch {
    notify('复制失败，请检查浏览器剪贴板权限', 'error', { id: STATISTICS_EXPORT_NOTICE_ID })
  }
}
