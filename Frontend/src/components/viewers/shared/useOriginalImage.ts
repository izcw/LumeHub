import { onScopeDispose, ref, shallowReactive } from 'vue'

type Frame = { src: string; owned?: boolean }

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
  // Keep only versioned URL identities, never the decoded pixels or blobs.
  const completed = new Set<string>()
  let selected = ''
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

  function releaseOld() {
    for (const [key, frame] of frames) {
      if (key === selected) continue
      if (frame.owned) URL.revokeObjectURL(frame.src)
      frames.delete(key)
    }
  }

  function clear() {
    cancel()
    selected = ''
    releaseOld()
  }

  async function load(src: string, preview?: string, fileSize?: number) {
    cancel()
    if (!src) return clear()
    // Keep just the outgoing frame alive during the slide transition.
    releaseOld()
    selected = src
    if (frames.get(src)?.owned) return
    frames.set(src, { src: preview && preview !== src ? preview : '' })
    // Avoid flashing a bar for memory hits, revalidated files and fast downloads.
    const reveal = () => { showProgress.value = true }
    const previouslyLoaded = completed.has(src)
    if (!previouslyLoaded) revealTimer = setTimeout(reveal, 180)
    controller = new AbortController()
    const { signal } = controller
    let objectUrl = ''
    try {
      const url = new URL(src, document.baseURI)
      // Third-party images may be displayable without enabling CORS.
      // Leave those (and existing blob/data URLs) to the native image loader.
      if (url.origin === location.origin && /^https?:$/.test(url.protocol)) {
        const data = await downloadOriginal(url.href, signal, fileSize, percent => {
          // Revalidation can be slow even when the file is cached. Only show
          // progress again if an actual partial transfer continues long enough.
          if (previouslyLoaded && !revealTimer && percent < 99)
            revealTimer = setTimeout(reveal, 180)
          progress.value = Math.max(progress.value, percent)
        })
        if (signal.aborted) return
        clearTimeout(revealTimer)
        objectUrl = URL.createObjectURL(data)
      }
      const display = objectUrl || src
      await decode(display, signal)
      if (signal.aborted) return
      completed.add(src)
      frames.set(src, { src: display, owned: !!objectUrl })
      objectUrl = ''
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

  onScopeDispose(clear)
  return { showProgress, failed, progress, frames, load, cancel, releaseOld, clear }
}
