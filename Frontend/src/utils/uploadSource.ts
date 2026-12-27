import type { LivePhotoUploadBatch } from './livePhoto'
import { makeUploadThumbnail } from './thumbnail'

// Keep resume metadata in localStorage, never binary data. Some browsers can
// persist File objects directly. Others need independent, bounded byte ranges.
export type UploadFile = File | {
  name: string
  type: string
  size: number
  poster?: Blob
  slice: (start: number, end: number) => Promise<Blob>
}
export type UploadBatch = LivePhotoUploadBatch<UploadFile>
export type SourceRef = { key: string; scope: string; preview: boolean }
type Descriptor = Pick<File, 'name' | 'size' | 'type'>
type Snapshot = {
  scope: string
  main: Descriptor
  motion?: Descriptor
  poster?: ArrayBuffer
  kind: 'native' | 'copying' | 'blocks'
}

const blockSize = 4 * 1024 * 1024
let connection: Promise<IDBDatabase> | undefined
let nativeFiles = true

function openDatabase() {
  return connection ??= new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('lumehub-upload-sources', 1)
    request.onupgradeneeded = () => {
      request.result.createObjectStore('files')
      request.result.createObjectStore('blocks')
    }
    request.onblocked = request.onerror = () => reject(new Error('无法打开本地上传缓存'))
    request.onsuccess = () => {
      const db = request.result
      db.onclose = db.onversionchange = () => {
        db.close()
        connection = undefined
      }
      resolve(db)
    }
  }).catch(error => {
    connection = undefined
    throw error
  })
}

// Wait for the transaction, not just the put request. Quota errors can be
// reported only at commit. Do not keep a transaction open during file I/O.
async function access<T>(
  mode: IDBTransactionMode,
  run: (tx: IDBTransaction) => IDBRequest<T>,
  signal?: AbortSignal,
): Promise<T> {
  const db = await openDatabase()
  if (signal?.aborted) throw signal.reason
  return new Promise((resolve, reject) => {
    const tx = db.transaction(['files', 'blocks'], mode)
    const request = run(tx)
    request.onerror = () => reject(request.error)
    tx.oncomplete = () => resolve(request.result)
    tx.onabort = () => reject(tx.error ?? new Error('本地上传缓存不可用'))
  })
}

const blockKeys = (key: string) => IDBKeyRange.bound([key, 0], [key, Number.MAX_SAFE_INTEGER])

export async function removeSource(key: string) {
  try {
    await access('readwrite', tx => {
      tx.objectStore('blocks').delete(blockKeys(key))
      return tx.objectStore('files').delete(key)
    })
  } catch { /* Retry orphan cleanup on the next visit. */ }
}

// The lightweight resume records govern expiry for all accounts. Only scan
// keys, so opening the gallery doesn't deserialize every pending upload.
export async function pruneSources() {
  try {
    const keys = await access('readonly', tx => tx.objectStore('files').getAllKeys())
    for (const key of keys) {
      if (typeof key === 'string' && !localStorage.getItem(key)) await removeSource(key)
    }
  } catch { /* The page can still pause and resume without browser storage. */ }
}

function describe({ name, size, type }: File): Descriptor {
  return { name, size, type }
}

export async function saveSource(
  ref: SourceRef,
  batch: LivePhotoUploadBatch,
  signal: AbortSignal,
) {
  const { key, scope } = ref
  const { main, motion } = batch
  const put = (value: Snapshot) => access('readwrite', tx => {
    // WebKit may never abort a failed File put if another request was
    // issued before it in the same transaction. Keep that probe standalone.
    if (value.kind === 'copying') tx.objectStore('blocks').delete(blockKeys(key))
    return tx.objectStore('files').put(value, key)
  }, signal)
  if (nativeFiles) {
    try {
      await put({ scope, main, motion, kind: 'native' })
      return
    } catch (error) {
      if (signal.aborted || !(error instanceof DOMException) ||
          !['UnknownError', 'DataCloneError', 'DataError', 'NotSupportedError'].includes(error.name)) throw error
      nativeFiles = false
    }
  }

  // Include both parts of a Live Photo in a single snapshot. The manifest is
  // marked ready only once the last block has committed.
  const files = { scope, main: describe(main), motion: motion && describe(motion) }
  await put({ ...files, kind: 'copying' })
  const blob = motion ? new Blob([main, motion]) : main
  for (let offset = 0; offset < blob.size; offset += blockSize) {
    if (signal.aborted) throw signal.reason
    const bytes = await blob.slice(offset, offset + blockSize).arrayBuffer()
    await access('readwrite', tx => tx.objectStore('blocks').put(bytes, [key, offset / blockSize]), signal)
  }
  // Allow a reopened image editor to show the pending file without
  // materializing every block of a full-resolution image on the main thread.
  // A thumbnail is optional. Never discard a completed copy for its sake.
  if (ref.preview && main.type.startsWith('image/') && !signal.aborted) {
    try {
      const thumb = await makeUploadThumbnail(main, signal)
      if (thumb) {
        await put({ ...files, kind: 'blocks', poster: await thumb.arrayBuffer() })
        return
      }
    } catch { /* The source still works without a preview. */ }
  }
  await put({ ...files, kind: 'blocks' })
}

export class MissingUploadSource extends Error {
  constructor() { super('本地文件已不可用，请重新选择原文件') }
}

// Read only the requested upload range, even if the server's chunk size
// changes. Never concatenate an entire restored video into a JS buffer.
function blockFile(key: string, file: Descriptor, base: number, poster?: ArrayBuffer): UploadFile {
  return {
    ...file,
    poster: poster && new Blob([poster], { type: 'image/jpeg' }),
    async slice(start: number, end: number) {
      const buffers: ArrayBuffer[] = []
      for (let pos = base + start; pos < base + end;) {
        const index = Math.floor(pos / blockSize)
        const offset = pos % blockSize
        const length = Math.min(blockSize - offset, base + end - pos)
        const bytes = await access('readonly', tx =>
          tx.objectStore('blocks').get([key, index])).catch(() => undefined)
        if (!(bytes instanceof ArrayBuffer) || bytes.byteLength < offset + length)
          throw new MissingUploadSource()
        buffers.push(offset === 0 && length === bytes.byteLength ? bytes : bytes.slice(offset, offset + length))
        pos += length
      }
      return new Blob(buffers)
    },
  }
}

export async function restoreSource({ key, scope }: SourceRef): Promise<UploadBatch | undefined> {
  const data: Snapshot | undefined = await access('readonly', tx => tx.objectStore('files').get(key))
  if (!data || data.scope !== scope || data.kind === 'copying') return
  if (data.kind === 'blocks') {
    const size = data.main.size + (data.motion?.size ?? 0)
    const count = await access('readonly', tx => tx.objectStore('blocks').count(blockKeys(key)))
    if (count !== Math.ceil(size / blockSize)) return
    return {
      main: blockFile(key, data.main, 0, data.poster),
      motion: data.motion ? blockFile(key, data.motion, data.main.size) : undefined,
      label: data.main.name,
    }
  }
  const main = await readableFile(data.main)
  const motion = data.motion ? await readableFile(data.motion) : undefined
  return { main, motion, label: main.name }
}

// File-backed references can become unreadable after a page is restored.
// Check before FormData too. XHR reports a changed file as a network error.
export async function readableFile(file: Descriptor): Promise<File> {
  if (file instanceof File) {
    const byte = await file.slice(0, 1).arrayBuffer().catch(() => undefined)
    if (byte?.byteLength === 1) return file
  }
  throw new MissingUploadSource()
}
