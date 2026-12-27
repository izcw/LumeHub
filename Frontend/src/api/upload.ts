import axios from 'axios'
import { http } from './http'
import type { ApiCategoryItem } from './types'
import { completeUploadThumbnail, editRequest, saveResourceEdit, type EditTarget, type EditFields } from './gallery'
import { readableFile, type UploadBatch, type UploadFile } from '@/utils/uploadSource'

export const CHUNK_THRESHOLD = 4 * 1024 * 1024
export type TransferStage = 'checking' | 'uploading' | 'retrying' | 'saving'
export type TransferProgress = { loaded: number; stage: TransferStage; confirmed?: number; verified?: number }
export type FileReplacement = {
  target: EditTarget
  saveMode: 'edit' | 'replace'
  fields: EditFields
}
type UploadOptions = {
  replacement?: FileReplacement
  folder: string
  key: string
  sessionId?: string
  batch: UploadBatch
  signal: AbortSignal
  parallel: number
  onSession: (id: string) => void
  onProgress: (progress: TransferProgress) => void
}

type Session = {
  target?: { itemId: string; expectedUpdatedAt: string; saveMode: FileReplacement['saveMode'] }
  filename: string
  size: number
  motion?: string
  motionSize?: number
  totalChunks: number
  chunkSize: number
  received: number[]
  hashes?: Record<number, string>
  canVerifyParts?: boolean
  finalizing?: boolean
  verifiedBytes?: number
  completed?: ApiCategoryItem
}

function check(signal: AbortSignal) {
  if (signal.aborted) throw new DOMException('Aborted', 'AbortError')
}

function wait(ms: number, signal: AbortSignal) {
  check(signal)
  return new Promise<void>((resolve, reject) => {
    const cancel = () => {
      clearTimeout(timer)
      reject(new DOMException('Aborted', 'AbortError'))
    }
    const timer = window.setTimeout(() => {
      signal.removeEventListener('abort', cancel)
      resolve()
    }, ms)
    signal.addEventListener('abort', cancel, { once: true })
  })
}

async function retry<T>(signal: AbortSignal, request: () => Promise<T>, onRetry?: () => void): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    check(signal)
    try {
      return await request()
    } catch (error) {
      check(signal)
      if (!axios.isAxiosError(error) || axios.isCancel(error) || attempt >= 3) throw error
      const status = error.response?.status
      if (status === 507 || (status === 409 && !isFinalizing(error))) throw error
      if (status && status < 500 && ![408, 409, 422, 429].includes(status)) throw error
      onRetry?.()
      const after = Number(error.response?.headers['retry-after']) * 1000
      await wait(after > 0 ? after : 500 * 2 ** attempt + Math.random() * 230, signal)
    }
  }
}

function base(folder: string) {
  return '/api/category/' + encodeURIComponent(folder) + '/upload'
}

function isFinalizing(error: unknown) {
  return axios.isAxiosError(error) && error.response?.status === 409 &&
    ['upload finalizing', 'upload in progress'].includes(String(error.response.data).trim())
}

// Keep the editor's gallery credentials in the request only, never in a
// resume record. Both destinations use exactly the same transfer protocol.
function sessionRoute(folder: string, target?: EditTarget) {
  const edit = target && editRequest(target)
  const root = edit ? edit.url + '/upload/session' : base(folder) + '/session'
  const query = edit?.params.toString()
  return (suffix = '') => root + suffix + (query ? '?' + query : '')
}

function destination(replacement?: FileReplacement) {
  if (!replacement) return undefined
  return { saveMode: replacement.saveMode, expectedUpdatedAt: replacement.target.updatedAt ?? '' }
}

export async function discardUpload(folder: string, id: string, target?: EditTarget) {
  const signal = new AbortController().signal
  const url = sessionRoute(folder, target)('/' + encodeURIComponent(id))
  try {
    await retry(signal, () => http.delete(url, { timeout: 12_000 }))
  } catch (err) {
    if (axios.isAxiosError(err) && err.response?.status === 404) return
    throw err
  }
}

// Reset the watchdog with every progress event. A slow transfer is fine,
// but a dead socket must not occupy a queue slot indefinitely.
async function withProgress<T>(
  signal: AbortSignal,
  send: (request: AbortSignal, tick: () => void) => Promise<T>,
) {
  check(signal)
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  let timer: number | undefined
  const tick = () => {
    clearTimeout(timer)
    timer = window.setTimeout(abort, 120_000)
  }
  tick()
  try {
    return await send(controller.signal, tick)
  } catch (error) {
    if (!signal.aborted && controller.signal.aborted) throw new axios.AxiosError('网络长时间无响应', 'ETIMEDOUT')
    throw error
  } finally {
    controller.abort()
    clearTimeout(timer)
    signal.removeEventListener('abort', abort)
  }
}

async function withHasher<T>(work: (fallback?: Worker) => Promise<T>) {
  if (globalThis.crypto?.subtle) return work()
  const worker = new Worker(new URL('./uploadHash.worker.ts', import.meta.url), { type: 'module' })
  try {
    return await work(worker)
  } finally {
    worker.terminate()
  }
}

type HashedPart = { bytes: ArrayBuffer; hash: string }

async function digest(blob: Blob, fallback: Worker | undefined): Promise<HashedPart> {
  // Send the very bytes we hashed. Some WebKit versions lose a file slice's
  // offset when it is used as an XHR body. Only active chunks stay in memory.
  if (fallback) {
    return new Promise<HashedPart>((resolve, reject) => {
      const fail = () => reject(new Error('无法校验文件分片，请重新选择原文件'))
      fallback.onmessage = (e: MessageEvent<HashedPart | null>) => e.data ? resolve(e.data) : fail()
      fallback.onerror = fail
      fallback.onmessageerror = fail
      fallback.postMessage(blob)
    })
  }
  const bytes = await blob.arrayBuffer()
  const sum = await crypto.subtle.digest('SHA-256', bytes)
  const hash = Array.from(new Uint8Array(sum), n => n.toString(16).padStart(2, '0')).join('')
  return { bytes, hash }
}

async function directUpload(opts: UploadOptions, total: number) {
  const { folder, batch, signal, key, onProgress, replacement } = opts
  // Only the existing one-request path (at most 4 MiB in total) requires
  // a whole File in FormData. Larger uploads always read bounded ranges.
  const asFile = async (source: UploadFile) => source instanceof File ? readableFile(source)
    : new File([await source.slice(0, source.size)], source.name, { type: source.type })
  const main = await asFile(batch.main)
  if (replacement) {
    return withProgress(signal, (request, tick) =>
      saveResourceEdit(replacement.target, replacement.fields,
        { file: main, replace: replacement.saveMode === 'replace' }, percent => {
          if (request.aborted) return
          tick()
          onProgress({ loaded: Math.floor(total * percent / 100), stage: percent >= 100 ? 'saving' : 'uploading' })
        }, request))
  }
  const fd = new FormData()
  fd.set('deliveryKey', key)
  fd.set('file', main)
  if (batch.motion) fd.set('rawFile', await asFile(batch.motion))
  let loaded = 0
  const response = await retry(signal, () => withProgress(signal, (request, tick) =>
    http.post<ApiCategoryItem>(base(folder), fd, {
      signal: request,
      timeout: 0,
      onUploadProgress: (event) => {
        if (request.aborted) return
        tick()
        loaded = event.total ? Math.floor(event.loaded / event.total * total) : Math.min(event.loaded, total)
        onProgress({ loaded, stage: loaded >= total ? 'saving' : 'uploading' })
      },
    })), () => onProgress({ loaded, stage: 'retrying' }))
  return completeUploadThumbnail(folder, response.data, main, signal)
}

// On a large upload the last byte sent is not the last byte verified.
// An idempotent completion receipt also covers a lost response or HTTP 409.
async function commitUpload(root: (suffix?: string) => string, opts: UploadOptions, total: number, partsSha256?: string) {
  return retry(opts.signal, () => withProgress(opts.signal, async (signal, tick) => {
    let conflict: unknown
    const monitor = async (): Promise<ApiCategoryItem> => {
      for (;;) {
        await wait(2200, signal)
        let state: Session
        try {
          const response = await http.get<Session>(root(), { signal, timeout: 15_000 })
          state = response.data
        } catch {
          check(signal)
          // A failed progress query must not cancel a healthy POST.
          continue
        }
        check(signal)
        if (state.completed) return state.completed
        if (state.finalizing) {
          tick()
          opts.onProgress({ loaded: total, stage: 'saving', verified: state.verifiedBytes })
        } else if (conflict) {
          throw conflict
        }
      }
    }
    const receipt = monitor()
    const save = http.post<ApiCategoryItem>(root('/complete'), {
      partsSha256, ...destination(opts.replacement), fields: opts.replacement?.fields,
    }, { signal, timeout: 0 })
      .then(response => response.data)
      .catch(error => {
        if (!isFinalizing(error)) throw error
        conflict = error
        return receipt
      })
    return Promise.race([save, receipt])
  }))
}

async function uploadParts(opts: UploadOptions, total: number, repair = true): Promise<ApiCategoryItem> {
  const { folder, batch, key, signal, onSession, onProgress } = opts
  const { main, motion } = batch
  const route = sessionRoute(folder, opts.replacement?.target)
  const target = destination(opts.replacement)
  const create = async () => {
    const { data } = await retry(signal, () =>
      http.post<{ uploadId: string }>(route(), {
        ...target, filename: main.name, size: total, key,
        motion: motion?.name, motionSize: motion?.size,
      }, { signal }))
    if (!data.uploadId) throw new Error('无法建立上传会话')
    onSession(data.uploadId)
    return data.uploadId
  }
  const read = async (id: string): Promise<Session> => {
    const { data } = await retry(signal, () => http.get<Session>(route('/' + encodeURIComponent(id)), { signal }))
    return data
  }
  let id = opts.sessionId ?? ''
  let session: Session | undefined
  if (id) {
    try { session = await read(id) }
    catch (error) {
      if (!axios.isAxiosError(error) || error.response?.status !== 404) throw error
      // Expired on the server. The local source can start a fresh session.
      onSession('')
    }
  }
  if (!session) {
    id = await create()
    session = await read(id)
  }
  while (session.finalizing && !session.completed) {
    onProgress({ loaded: total, stage: 'saving', verified: session.verifiedBytes })
    await wait(2200, signal)
    session = await read(id)
  }
  if (session.completed) return session.completed
  const { chunkSize, totalChunks, received, hashes } = session
  if (session.target?.itemId !== opts.replacement?.target.itemId ||
      session.target?.expectedUpdatedAt !== target?.expectedUpdatedAt || session.target?.saveMode !== target?.saveMode ||
      session.size !== total || session.filename !== main.name.trim() ||
      (session.motion ?? '') !== (motion?.name ?? '') || (session.motionSize ?? 0) !== (motion?.size ?? 0) ||
      chunkSize <= 0 || totalChunks !== Math.ceil(total / chunkSize)) {
    throw new Error('上传记录与所选文件不一致')
  }

  const root = (suffix = '') => route('/' + encodeURIComponent(id) + suffix)
  const parts = new Set(received)
  const partHashes: string[] | undefined = session.canVerifyParts ? [] : undefined
  const length = (i: number) => Math.min(chunkSize, total - i * chunkSize)
  const slice = async (i: number) => {
    const start = i * chunkSize
    const end = start + length(i)
    if (end <= main.size || !motion) return main.slice(start, end)
    if (start >= main.size) return motion.slice(start - main.size, end - main.size)
    return new Blob([await main.slice(start, main.size), await motion.slice(0, end - main.size)])
  }
  const inFlight = new Map<number, number>()
  let confirmed = 0
  for (const i of parts) confirmed += length(i)
  const report = (stage: TransferStage, committed = false) => {
    const loaded = Array.from(inFlight.values()).reduce((a, b) => a + b, confirmed)
    onProgress({ loaded: Math.min(total, loaded), stage, confirmed: committed ? confirmed : undefined })
  }
  report(parts.size ? 'checking' : 'uploading', true)
  let cursor = 0
  let failing = false
  let failure: unknown
  const controller = new AbortController()
  const cancel = () => controller.abort()
  signal.addEventListener('abort', cancel, { once: true })
  const local = controller.signal
  const worker = async (fallback?: Worker) => {
    while (!failing && cursor < totalChunks) {
      check(local)
      const i = cursor++
      const part = await slice(i)
      check(local)
      const { hash, bytes } = await digest(part, fallback)
      check(local)
      if (partHashes) partHashes[i] = hash
      if (parts.has(i)) {
        // A reselected file can have the same name, timestamp and size but
        // different contents. Skip only parts whose bytes actually match.
        if (hashes?.[i] === hash) continue
        confirmed -= part.size
      }
      const headers = { 'Content-Type': 'application/octet-stream', 'X-Chunk-SHA256': hash }
      await retry(local, async () => {
        inFlight.set(i, 0)
        await withProgress(local, (request, tick) => http.put(root('/chunk/' + i), new Uint8Array(bytes), {
          // Preserve the view for WebKit; Axios normally unwraps it.
          transformRequest: data => data,
          signal: request, timeout: 0, headers,
          onUploadProgress: event => {
            if (!inFlight.has(i) || request.aborted) return
            tick()
            inFlight.set(i, Math.min(event.loaded, part.size))
            report('uploading')
          },
        }))
      }, () => report('retrying'))
      inFlight.delete(i)
      confirmed += part.size
      report('uploading', true)
    }
  }
  try {
    check(signal)
    await Promise.all(Array.from({ length: Math.min(totalChunks, opts.parallel) }, async () => {
      try {
        await withHasher(worker)
      } catch (error) {
        if (!failing) {
          failure = error
          failing = true
          cancel()
        }
      }
    }))
    if (failing) throw failure
    check(signal)
  } finally {
    signal.removeEventListener('abort', cancel)
  }
  // Only the lowercase hex digests are combined, in file order, including
  // ranges that were skipped on resume. Never allocate a whole-file buffer.
  const partsSha256 = partHashes
    ? (await withHasher(fallback => digest(new Blob([partHashes.join('')]), fallback))).hash
    : undefined
  check(signal)
  report('saving', true)
  try {
    return await commitUpload(root, opts, total, partsSha256)
  } catch (error) {
    // The server drops only corrupt ranges. Refresh the receipt list and
    // resend any gaps once before asking the user to take action.
    if (repair && axios.isAxiosError(error) && error.response?.status === 400 &&
        /^(invalid chunk|sha256 mismatch)/.test(String(error.response.data))) {
      return uploadParts({ ...opts, sessionId: id }, total, false)
    }
    throw error
  }
}

export async function transferFile(opts: UploadOptions) {
  const { main, motion } = opts.batch
  const total = main.size + (motion?.size ?? 0)
  if (opts.replacement && (opts.replacement.target.folderKey !== opts.folder || !opts.replacement.target.itemId || motion))
    throw new Error('替换目标不正确')
  const item = total > CHUNK_THRESHOLD ? await uploadParts(opts, total) : await directUpload(opts, total)
  if (opts.replacement && item?.id !== opts.replacement.target.itemId) throw new Error('替换目标不一致')
  if (!item?.id) throw new Error('服务器未返回文件信息')
  opts.onProgress({ stage: 'saving', loaded: total, confirmed: total })
  return total > CHUNK_THRESHOLD ? completeUploadThumbnail(opts.folder, item, main, opts.signal) : item
}
