import { onScopeDispose, ref, shallowReactive } from 'vue'

type Frame = { src: string; bytes?: number }

// Per viewer, in memory only. The active image can exceed the cache budget.
const MAX_FRAMES = 6
const MAX_BYTES = 160 * 1024 * 1024

// Native progress events avoid Axios' throttling on short downloads. Keep the
// response as a Blob so large photos don't have to be assembled in JS memory.
function downloadOriginal(
  url: string,
  signal: AbortSignal,
  fileSize: number | undefined,
  report: (percent: number) => void,
) {
  return new Promise<Blob>((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open('GET', url)
    request.responseType = 'blob'
    const abort = () => request.abort()
    signal.addEventListener('abort', abort, { once: true })
    request.onloadend = () => signal.removeEventListener('abort', abort)
    request.onabort = () => reject(new DOMException('Aborted', 'AbortError'))
    request.onerror = () => reject(new Error('Image download failed'))
    request.onprogress = event => {
      if (signal.aborted || request.status !== 200) return
      // Proxies can stream a response without Content-Length. The gallery
      // already includes the byte size of the displayed version of this photo.
      const total = event.lengthComputable && event.total > 0 ? event.total : fileSize
      if (total && total > 0) report(Math.min(99, Math.floor(event.loaded * 100 / total)))
    }
    request.onload = () => {
      if (request.status === 200 && request.response?.size) resolve(request.response)
      else reject(new Error('Image download failed'))
    }
    request.send()
  })
}

// Keep the preview on screen until the original can be painted. The object
// URL is shared by the opening animation, the slide track and the exit frame.
function decode(src: string, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const image = new Image()
    image.decoding = 'async'
    const abort = () => {
      image.removeAttribute('src')
      reject(new DOMException('Aborted', 'AbortError'))
    }
    signal.addEventListener('abort', abort, { once: true })
    image.onerror = () => reject(new Error('Image could not be loaded'))
    image.onload = async () => {
      try {
        await image.decode?.()
      } catch {
        // Some browsers reject decode() for an otherwise renderable SVG.
        if (!image.naturalWidth) return reject(new Error('Image could not be decoded'))
      }
      signal.removeEventListener('abort', abort)
      resolve()
    }
    image.src = src
  })
}

export function useOriginalImage() {
  const showProgress = ref(false)
  const failed = ref(false)
  const progress = ref(0)
  const frames = shallowReactive(new Map<string, Frame>())
  let selected = ''
  let outgoing = ''
  let controller: AbortController | undefined
  let revealTimer: ReturnType<typeof setTimeout> | undefined
  let finishTimer: ReturnType<typeof setTimeout> | undefined

  function cancel() {
    clearTimeout(revealTimer)
    revealTimer = undefined
    clearTimeout(finishTimer)
    controller?.abort()
    controller = undefined
    showProgress.value = false
    failed.value = false
    progress.value = 0
  }

  function remove(key: string, frame: Frame) {
    if (frame.bytes) URL.revokeObjectURL(frame.src)
    frames.delete(key)
  }

  function releaseOld() {
    outgoing = ''
    trim()
  }

  function trim() {
    let bytes = 0
    for (const frame of frames.values()) bytes += frame.bytes ?? 0
    // Map insertion order is recency order. Keep the outgoing image until
    // the slide animation finishes, then evict the least recently used.
    for (const [key, frame] of frames) {
      if (key === selected || key === outgoing) continue
      if (frame.bytes && frames.size <= MAX_FRAMES && bytes <= MAX_BYTES) continue
      bytes -= frame.bytes ?? 0
      remove(key, frame)
    }
  }

  function close() {
    cancel()
    selected = ''
    releaseOld()
  }

  function invalidate(items?: readonly { url: string }[]) {
    if (!selected && !frames.size) return
    const valid = items && new Set(items.map(item => item.url))
    if (!valid?.has(selected)) {
      cancel()
      selected = ''
    }
    for (const [key, frame] of frames) {
      if (!valid?.has(key)) remove(key, frame)
    }
  }

  async function load(src: string, preview?: string, fileSize?: number) {
    cancel()
    if (!src) return close()
    const hit = frames.get(src)
    if (hit?.bytes) frames.delete(src)
    releaseOld()
    outgoing = selected
    selected = src
    if (hit?.bytes) {
      frames.set(src, hit)
      progress.value = 100
      return
    }
    frames.set(src, { src: preview && preview !== src ? preview : '' })
    revealTimer = setTimeout(() => { showProgress.value = true }, 180)
    controller = new AbortController()
    const { signal } = controller
    let objectUrl = ''
    let bytes = 0
    try {
      const url = new URL(src, document.baseURI)
      // Third-party images may be displayable without enabling CORS.
      // Leave those (and existing blob/data URLs) to the native image loader.
      if (url.origin === location.origin && /^https?:$/.test(url.protocol)) {
        const data = await downloadOriginal(url.href, signal, fileSize, percent => {
          progress.value = Math.max(progress.value, percent)
        })
        if (signal.aborted) return
        clearTimeout(revealTimer)
        bytes = data.size
        objectUrl = URL.createObjectURL(data)
      }
      const display = objectUrl || src
      await decode(display, signal)
      if (signal.aborted) return
      frames.set(src, { src: display, bytes })
      objectUrl = ''
      trim()
      // Only report completion once the original is ready to replace the
      // thumbnail. Keep the last frame visible without delaying the image.
      progress.value = 100
      if (showProgress.value) finishTimer = setTimeout(() => { showProgress.value = false }, 280)
    } catch {
      if (!signal.aborted) {
        showProgress.value = false
        failed.value = true
      }
    } finally {
      if (objectUrl) URL.revokeObjectURL(objectUrl)
      if (!signal.aborted) {
        clearTimeout(revealTimer)
        controller = undefined
      }
    }
  }

  onScopeDispose(() => invalidate())
  return { showProgress, failed, progress, frames, load, cancel, releaseOld, close, invalidate }
}
