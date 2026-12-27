import axios from 'axios'
import { onScopeDispose, ref, shallowReactive } from 'vue'

type Frame = { src: string; owned?: boolean }

// Keep the preview on screen until the original can be painted. The object
// URL is shared by the opening animation, both slide cells and the exit frame.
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
  const loading = ref(false)
  const failed = ref(false)
  const progress = ref<number | null>(null)
  const frames = shallowReactive(new Map<string, Frame>())
  let selected = ''
  let controller: AbortController | undefined

  function cancel() {
    controller?.abort()
    controller = undefined
    loading.value = false
    failed.value = false
    progress.value = null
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

  async function load(src: string, preview?: string) {
    cancel()
    if (!src) return clear()
    // Keep just the outgoing frame alive during the slide transition.
    releaseOld()
    selected = src
    if (frames.get(src)?.owned) return
    frames.set(src, { src: preview && preview !== src ? preview : '' })
    loading.value = true
    controller = new AbortController()
    const { signal } = controller
    let objectUrl = ''
    try {
      const url = new URL(src, document.baseURI)
      // Third-party images may be displayable without enabling CORS.
      // Leave those (and existing blob/data URLs) to the native image loader.
      if (url.origin === location.origin && /^https?:$/.test(url.protocol)) {
        const { data } = await axios.get<Blob>(url.href, {
          responseType: 'blob',
          signal,
          timeout: 0,
          onDownloadProgress: ({ loaded, total }) => {
            if (controller?.signal !== signal || !total) return
            progress.value = Math.min(1, loaded / total)
          },
        })
        if (signal.aborted) return
        progress.value = 1
        objectUrl = URL.createObjectURL(data)
      }
      const display = objectUrl || src
      await decode(display, signal)
      if (signal.aborted) return
      frames.set(src, { src: display, owned: !!objectUrl })
      objectUrl = ''
    } catch {
      if (!signal.aborted) failed.value = true
    } finally {
      if (objectUrl) URL.revokeObjectURL(objectUrl)
      if (!signal.aborted) {
        loading.value = false
        controller = undefined
      }
    }
  }

  onScopeDispose(clear)
  return { loading, failed, progress, frames, load, cancel, releaseOld, clear }
}
