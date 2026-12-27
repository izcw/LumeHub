/** Read the original only from the upload File. Gallery cards must never fetch
 * the original image as a fallback, even if both thumbnail endpoints fail. */
export async function makeUploadThumbnail(file: File, signal?: AbortSignal): Promise<Blob | null> {
  const url = URL.createObjectURL(file)
  const image = new Image()
  const cancel = () => image.removeAttribute('src')
  signal?.addEventListener('abort', cancel, { once: true })
  try {
    image.src = url
    await image.decode()
    const width = image.naturalWidth
    const height = image.naturalHeight
    if (signal?.aborted || !width || !height) return null
    const scale = Math.min(1, 1280 / Math.max(width, height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(width * scale))
    canvas.height = Math.max(1, Math.round(height * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) return null
    ctx.fillStyle = '#fff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(image, 0, 0, canvas.width, canvas.height)
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.88))
  } catch {
    return null
  } finally {
    signal?.removeEventListener('abort', cancel)
    cancel()
    URL.revokeObjectURL(url)
  }
}

export function retryThumbnailUrl(src: string, id?: string): string {
  if (!src) return ''
  const url = new URL(src, window.location.href)
  const pos = url.pathname.indexOf('/thumb/')
  if (pos < 0 || !url.pathname.startsWith('/resource/')) return ''
  if (id && !id.includes('/') && !id.includes('\\')) {
    url.pathname = url.pathname.slice(0, pos) + '/thumb/preview/' + encodeURIComponent(id) + '.jpg'
  }
  url.searchParams.set('retry', Date.now().toString(36))
  return url.href
}
