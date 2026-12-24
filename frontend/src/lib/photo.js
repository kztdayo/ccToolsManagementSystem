import { notify } from './notice'

// Shrinks a chosen picture and makes it a PNG data URL, which also applies the
// camera's rotation. Returns '' for no file or a file that cannot be read.
export async function toPNG(file) {
  if (!file) return ''
  try {
    const bitmap = await createImageBitmap(file)
    const scale = Math.min(1, 640 / Math.max(bitmap.width, bitmap.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(bitmap.width * scale)
    canvas.height = Math.round(bitmap.height * scale)
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#fff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png')
  } catch {
    notify('この写真は読み込めません。JPEG か PNG を選んでください', 'error')
    return ''
  }
}
