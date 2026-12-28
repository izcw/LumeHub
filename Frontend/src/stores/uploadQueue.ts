import axios from 'axios'
import { defineStore } from 'pinia'
import { onScopeDispose, reactive, shallowReactive, shallowRef, watch } from 'vue'
import { CHUNK_THRESHOLD, discardUpload, transferFile, type FileReplacement } from '@/api/upload'
import type { EditTarget } from '@/api/gallery'
import type { ApiCategoryItem } from '@/api/types'
import { buildLivePhotoUploadBatches, type LivePhotoUploadBatch } from '@/utils/livePhoto'
import {
  MissingUploadSource, pruneSources, removeSource, restoreSource, saveSource,
  type UploadBatch, type UploadFile,
} from '@/utils/uploadSource'
import { useAuthStore } from './auth'
import { useMessageStore } from './message'
import { useGalleryItemsSyncStore } from './galleryItemsSync'
import type { UploadTask, UploadTaskStatus } from '@/views/gallery/types'

const prefix = 'lumehub:resume-v2:'
// Older gallery clients must never restore a replacement as a new upload.
const replacementPrefix = 'lumehub:replace-v1:'
const expiry = 36 * 3600 * 1000
// Keep the editable alias as entered. Its extension is composed only when
// saving, and the full resource URL can contain a private gallery grant.
export type ReplacementDraft = {
  title: string
  linkStem: string
  tags: string[]
  pendingTag: string
}

type ResumeRecord = {
  id: string
  queuedAt?: number
  owner: string
  folder: string
  main: string
  size: number
  motion?: string
  motionSize?: number
  sessionId?: string
  replacement?: {
    itemId: string
    expectedUpdatedAt: string
    saveMode: FileReplacement['saveMode']
    draft?: ReplacementDraft
  }
  confirmed: number
  touched: number
}
type Entry = {
  task: UploadTask
  record: ResumeRecord
  batch?: UploadBatch
  sourceController?: AbortController
  metadataSaved?: boolean
  resumeOnRestore?: boolean
  draftTimer?: number
  // Never serialize the full target, credentials or File in a resume record.
  edit?: FileReplacement
  onSaved?: (item: ApiCategoryItem) => void
  controller?: AbortController
  lastWrite?: number
}

export const canPause = (task: UploadTask) =>
  ['queued', 'checking', 'uploading', 'retrying', 'offline'].includes(task.status)

function storageKey(record: ResumeRecord) {
  return (record.replacement ? replacementPrefix : prefix) + record.id
}

function sourceRef(record: ResumeRecord) {
  const { owner, folder, replacement, main, size, motion, motionSize } = record
  return {
    key: storageKey(record),
    preview: !!replacement,
    scope: JSON.stringify([owner, folder, replacement?.itemId, replacement?.expectedUpdatedAt,
      replacement?.saveMode, main, size, motion, motionSize]),
  }
}

function newKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
}

function fileKey(main: string, size: number, motion?: string, motionSize?: number) {
  return JSON.stringify([main, size, motion, motionSize])
}

// Old records and malformed drafts can still resume their verified parts.
function readDraft(value?: ReplacementDraft): ReplacementDraft | undefined {
  if (!value || typeof value.title !== 'string' || typeof value.linkStem !== 'string' ||
      !Array.isArray(value.tags) || !value.tags.every(tag => typeof tag === 'string') ||
      typeof value.pendingTag !== 'string') return
  return { title: value.title, linkStem: value.linkStem, tags: [...value.tags], pendingTag: value.pendingTag }
}

function readRecords(owner: string): ResumeRecord[] {
  const records: ResumeRecord[] = []
  try {
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const key = localStorage.key(i)
      if (!key?.startsWith(prefix) && !key?.startsWith(replacementPrefix)) continue
      try {
        const record: ResumeRecord = JSON.parse(localStorage.getItem(key) || 'null')
        if (!record?.id || !/^[0-9a-f]{32}$/.test(record.id) || key !== storageKey(record) ||
            (record.replacement && (!record.replacement.itemId || typeof record.replacement.expectedUpdatedAt !== 'string' ||
              !['edit', 'replace'].includes(record.replacement.saveMode) || record.motion)) ||
            !record.folder || !record.main || !(record.size > 0) ||
            !(record.touched + expiry > Date.now())) {
          localStorage.removeItem(key)
          continue
        }
        if (record.owner !== owner) continue
        if (record.replacement) record.replacement.draft = readDraft(record.replacement.draft)
        records.push(record)
      } catch { localStorage.removeItem(key) }
    }
  } catch { /* Storage is optional. Pausing still works in the open page. */ }
  return records.sort((a, b) => b.touched - a.touched)
}

function remember(entry: Entry, force = false) {
  const { record, task } = entry
  if (task.stale) return
  if (!force && Date.now() - (entry.lastWrite ?? 0) < 900) return
  clearTimeout(entry.draftTimer)
  entry.draftTimer = undefined
  entry.lastWrite = record.touched = Date.now()
  record.confirmed = task.confirmed
  try {
    localStorage.setItem(storageKey(record), JSON.stringify(record))
    entry.metadataSaved = true
    if (record.replacement?.draft) task.draftStorage = 'local'
  } catch {
    entry.metadataSaved = false
    if (record.replacement?.draft) task.draftStorage = 'memory'
  }
}

function errorText(error: unknown) {
  if (!axios.isAxiosError(error)) return error instanceof Error ? error.message : '上传失败'
  const status = error.response?.status
  if (status === 401 || status === 403) return '请检查登录状态与上传权限'
  if (status === 404) return '画廊或上传记录不存在'
  if (status === 409 && String(error.response?.data).trim() === 'link name already exists')
    return '此短链接已被使用，请换一个别名'
  if (status === 409) return '正在处理，稍后重试'
  if (status === 412) return '文件已被修改，请重新打开编辑器'
  if (status === 410) return '文件已被移走，请重新选择'
  if (status === 413) return '服务器拒绝了本次传输'
  if (status === 507) return '存储空间不足'
  if (status === 400 || status === 422) return '文件校验失败，请重试'
  if (!status) return '连接中断，请重试'
  return '上传失败，请重试'
}

function percent(loaded: number, total: number) {
  return Math.min(99, Math.max(0, Math.floor(loaded * 100 / total)))
}

function makeEntry(record: ResumeRecord, batch?: LivePhotoUploadBatch): Entry {
  // touched changes on every checkpoint. Keep the original enqueue time across retries.
  if (batch) record.queuedAt = record.touched
  const total = record.size + (record.motionSize ?? 0)
  const loaded = Math.min(record.confirmed || 0, total)
  const task = reactive<UploadTask>({
    id: record.id, folder: record.folder, queuedAt: record.queuedAt,
    name: record.motion ? record.main + ' + 实况' : record.main,
    total, loaded, confirmed: loaded, progress: percent(loaded, total),
    status: !batch ? 'restoring' : navigator.onLine ? 'queued' : 'offline',
    errorText: '',
    draftStorage: record.replacement?.draft ? 'local' : undefined,
  })
  return { task, record, batch }
}

export const useUploadQueue = defineStore('uploadQueue', () => {
  const auth = useAuthStore()
  const sync = useGalleryItemsSyncStore()
  const messages = useMessageStore()
  // Only display state is reactive. Avoid cloning the entire list on every
  // progress event, and drop File references as soon as work is finished.
  const tasks = shallowRef<UploadTask[]>([])
  const entries = new Map<string, Entry>()
  // Share scheduling and retries, but only the matching editor can resume
  // a replacement. It must not take part in gallery-wide batch actions.
  const replacements = shallowReactive(new Map<string, Entry>())
  const active = new Set<Entry>()
  const pending = new Set<Entry>()
  let owner = ''
  let connected = navigator.onLine
  const connection = (navigator as Navigator & {
    connection?: { saveData?: boolean; effectiveType?: string }
  }).connection
  const slow = () => !!connection?.saveData || /2g/.test(connection?.effectiveType ?? '')
  const compact = window.matchMedia('(pointer: coarse)').matches ||
    ((navigator as Navigator & { deviceMemory?: number }).deviceMemory ?? 8) <= 4

  // Local disk work has its own bounded queue. Uploads need not wait for a
  // copy to finish, and resuming a task never writes its source a second time.
  const sources = new Map<Entry, LivePhotoUploadBatch | undefined>()
  let reading = 0

  function releaseSource(entry: Entry) {
    sources.delete(entry)
    entry.sourceController?.abort()
    entry.batch = undefined
    entry.task.sourceStorage = undefined
  }

  function forget(entry: Entry) {
    releaseSource(entry)
    const key = storageKey(entry.record)
    try { localStorage.removeItem(key) } catch { /* memory only */ }
    void removeSource(key)
  }

  async function processSource(entry: Entry, source?: LivePhotoUploadBatch) {
    const { task, record } = entry
    const ref = sourceRef(record)
    const controller = entry.sourceController = new AbortController()
    const current = () => !controller.signal.aborted && entries.get(task.id) === entry
    try {
      if (source) {
        await saveSource(ref, source, controller.signal)
        if (current()) task.sourceStorage = 'local'
      } else {
        const batch = await restoreSource(ref)
        if (!current()) return
        if (batch && batch.main.name === record.main && batch.main.size === record.size &&
            batch.motion?.name === record.motion && batch.motion?.size === record.motionSize) {
          entry.batch = batch
          task.sourceStorage = 'local'
          task.status = 'paused'
          if (entry.resumeOnRestore && !record.replacement) {
            queue(entry)
            pump()
          }
        } else task.status = 'waiting'
      }
    } catch {
      if (!current()) return
      if (source) {
        task.sourceStorage = 'memory'
        void removeSource(ref.key)
      } else task.status = 'waiting'
    } finally {
      if (entry.sourceController === controller) {
        entry.sourceController = undefined
        entry.resumeOnRestore = false
      }
    }
  }

  function pumpSources() {
    while (reading < (compact ? 1 : 2)) {
      const next = sources.entries().next().value
      if (!next) return
      const [entry, source] = next
      sources.delete(entry)
      reading++
      void processSource(entry, source).finally(() => {
        reading--
        pumpSources()
      })
    }
  }

  function retainSource(entry: Entry, source: LivePhotoUploadBatch) {
    entry.batch = source
    remember(entry, true)
    if (!entry.metadataSaved) {
      entry.task.sourceStorage = 'memory'
      return
    }
    entry.task.sourceStorage = 'saving'
    sources.set(entry, source)
    pumpSources()
  }

  function pump() {
    if (!connected || !auth.canEditGallery || auth.currentUser?.id !== owner) return
    while (pending.size > 0 && active.size < (slow() ? 1 : compact ? 2 : 3)) {
      const entry = pending.values().next().value
      if (!entry) break
      pending.delete(entry)
      if (entry.task.status !== 'queued' || !entry.batch || active.has(entry)) continue
      if (entry.record.replacement && !entry.edit) continue
      void run(entry, entry.batch)
    }
  }

  async function run(entry: Entry, batch: UploadBatch) {
    const { task, record, edit } = entry
    const controller = new AbortController()
    entry.controller = controller
    active.add(entry)
    task.status = task.total > CHUNK_THRESHOLD ? 'checking' : 'uploading'
    task.errorText = ''
    remember(entry)
    try {
      const item = await transferFile({
        folder: task.folder, key: task.id, sessionId: record.sessionId, batch, replacement: edit,
        signal: controller.signal,
        parallel: slow() ? 1 : (active.size > 1 || pending.size > 0 ? (compact ? 1 : 2) : (compact ? 2 : 3)),
        onSession: id => {
          if (controller.signal.aborted) return
          record.sessionId = id
          remember(entry, true)
        },
        onProgress: ({ loaded, stage, confirmed, verified }) => {
          if (controller.signal.aborted) return
          task.loaded = loaded
          task.status = stage
          task.verified = verified
          task.progress = percent(loaded, task.total)
          if (confirmed != null) {
            task.confirmed = confirmed
            remember(entry)
          }
        },
      })
      if (entries.get(task.id) !== entry) return
      const uploadedAt = Date.parse(item.uploadedAt ?? '')
      task.uploadedAt = Number.isFinite(uploadedAt) ? uploadedAt : Date.now()
      task.status = 'success'
      task.progress = 100
      task.loaded = task.confirmed = task.total
      forget(entry)
      if (record.replacement) {
        removeReplacement(entry)
        if (entry.onSaved) entry.onSaved(item)
        else sync.publish({ kind: 'upsert', folder: task.folder, item })
      } else {
        sync.publish({ kind: 'upsert', folder: task.folder, item, created: true })
      }
    } catch (error) {
      if (controller.signal.aborted || entries.get(task.id) !== entry) return
      if (error instanceof MissingUploadSource ||
          (error instanceof DOMException && ['NotReadableError', 'NotFoundError'].includes(error.name))) {
        releaseSource(entry)
        void removeSource(storageKey(record))
        task.status = 'waiting'
        task.errorText = '文件不可用，请重选原文件'
        remember(entry, true)
        return
      }
      task.status = connected ? 'error' : 'offline'
      task.errorText = errorText(error)
      const status = axios.isAxiosError(error) ? error.response?.status : undefined
      if (edit && (status === 404 || status === 410 || status === 412)) {
        sync.markCategoryItemsChanged(task.folder)
        if (status === 410 || status === 412) {
          // An old version can never safely be resumed against a new one.
          task.stale = true
          task.status = 'error'
          forget(entry)
          if (record.sessionId) {
            // Unreachable sessions also expire server-side.
            void discardUpload(task.folder, record.sessionId, edit.target).catch(() => {})
            record.sessionId = undefined
          }
        }
      }
      task.loaded = task.confirmed
      task.progress = percent(task.confirmed, task.total)
      remember(entry, true)
      if (edit && !entry.onSaved) detachReplacement(edit.target)
    } finally {
      entry.controller = undefined
      active.delete(entry)
      // The user can resume while the previous request is still aborting.
      if (entry.task.status === 'queued' && entries.get(task.id) === entry) pending.add(entry)
      pump()
    }
  }

  function enqueue(folder: string, files: readonly File[], selectedId?: string) {
    if (!folder || !auth.canEditGallery || !owner) return
    const valid = files.filter(file => file.size > 0)
    if (valid.length < files.length) messages.show('已跳过空文件', 'error')
    const batches = buildLivePhotoUploadBatches(valid)
    const added: UploadTask[] = []
    // A second large selection after a reload should match pending records
    // in linear time, including duplicate names and live-photo companions.
    const waiting = new Map<string, Entry[]>()
    for (const entry of entries.values()) {
      if (entry.record.replacement || entry.task.status !== 'waiting' || entry.record.folder !== folder || (selectedId && selectedId !== entry.task.id)) continue
      const { main, size, motion, motionSize } = entry.record
      const key = fileKey(main, size, motion, motionSize)
      const matches = waiting.get(key) ?? []
      matches.push(entry)
      waiting.set(key, matches)
    }
    if (selectedId && batches.length !== 1) {
      messages.show('请选择原文件，实况照片请同时选择图片和视频', 'error')
      return
    }
    for (const batch of batches) {
      const key = fileKey(batch.main.name, batch.main.size, batch.motion?.name, batch.motion?.size)
      const restored = waiting.get(key)?.pop()
      if (selectedId && !restored) {
        messages.show('请选择原文件，实况照片请同时选择图片和视频', 'error')
        return
      }
      if (restored) {
        retainSource(restored, batch)
        queue(restored)
        continue
      }
      const entry = makeEntry({
        id: newKey(), owner, folder, main: batch.main.name, size: batch.main.size,
        motion: batch.motion?.name, motionSize: batch.motion?.size, confirmed: 0, touched: Date.now(),
      }, batch)
      entries.set(entry.task.id, entry)
      retainSource(entry, batch)
      added.push(entry.task)
      if (connected) pending.add(entry)
    }
    if (added.length) tasks.value = [...added, ...tasks.value]
    pump()
  }

  function findReplacement(target: EditTarget) {
    for (const entry of replacements.values()) {
      const { folder, replacement } = entry.record
      if (folder === target.folderKey && replacement?.itemId === target.itemId &&
          replacement.expectedUpdatedAt === (target.updatedAt ?? '')) return entry
    }
  }

  function replacementFor(target: EditTarget) {
    const entry = findReplacement(target)
    const targetRecord = entry?.record.replacement
    if (entry && targetRecord) return {
      task: entry.task,
      overwrite: targetRecord.saveMode === 'replace',
      draft: targetRecord.draft,
      file: entry.task.status === 'paused' || entry.task.status === 'error' ? entry.batch?.main : undefined,
    }
  }

  // A missing source can be reselected and closed again before submission.
  // Bind it now so the next editor opening needs no second selection.
  function reattachReplacement(id: string, file: File) {
    const entry = replacements.get(id)
    if (!entry || entry.task.status !== 'waiting' ||
        entry.record.main !== file.name || entry.record.size !== file.size) return
    retainSource(entry, { main: file, label: file.name })
    entry.task.status = 'paused'
    entry.task.errorText = ''
  }

  function updateReplacementDraft(id: string, draft: ReplacementDraft) {
    const entry = replacements.get(id)
    if (!entry?.record.replacement || entry.task.stale ||
        !['restoring', 'waiting', 'paused', 'error'].includes(entry.task.status)) return
    entry.record.replacement.draft = draft
    // Coalesce typing. Closing the editor or page flushes the latest input.
    entry.draftTimer ??= window.setTimeout(() => remember(entry, true), 180)
  }

  function removeReplacement(entry: Entry) {
    clearTimeout(entry.draftTimer)
    replacements.delete(entry.task.id)
    entries.delete(entry.task.id)
  }

  function saveReplacement(
    file: UploadFile,
    edit: FileReplacement,
    draft: ReplacementDraft,
    onSaved: (item: ApiCategoryItem) => void,
  ) {
    if (!auth.canEditGallery || !owner || auth.currentUser?.id !== owner)
      throw new Error('请检查登录状态与编辑权限')
    const { target, saveMode } = edit
    let entry = findReplacement(target)
    if (entry) {
      if (entry.task.stale || !['waiting', 'error', 'paused'].includes(entry.task.status)) return
      if (file.name !== entry.record.main || file.size !== entry.record.size ||
          saveMode !== entry.record.replacement?.saveMode)
        throw new Error('请选择上次替换的文件，或先取消替换')
    } else {
      entry = makeEntry({
        id: newKey(), owner, folder: target.folderKey, main: file.name, size: file.size,
        replacement: { itemId: target.itemId, expectedUpdatedAt: target.updatedAt ?? '', saveMode },
        confirmed: 0, touched: Date.now(),
      })
      entries.set(entry.task.id, entry)
      replacements.set(entry.task.id, entry)
    }
    if (entry.record.replacement) entry.record.replacement.draft = draft
    if (entry.batch?.main !== file) {
      if (!(file instanceof File)) throw new MissingUploadSource()
      retainSource(entry, { main: file, label: file.name })
    }
    entry.edit = edit
    entry.onSaved = onSaved
    queue(entry)
    // A reattached draft may have changed immediately before resuming.
    if (entry.task.sourceStorage !== 'saving' || entry.draftTimer != null) remember(entry, true)
    pump()
  }

  function detachReplacement(target: EditTarget) {
    const entry = findReplacement(target)
    if (!entry) return
    entry.onSaved = undefined
    if (entry.task.stale) return removeReplacement(entry)
    // A commit already sent may finish. Publish it even after navigation.
    if (entry.task.status === 'saving') return
    suspend(entry, 'paused')
    if (entry.draftTimer != null) remember(entry, true)
    // Keep the source for reopening, even when persistent storage is blocked.
    // Rebind the target and its current gallery grant only on explicit resume.
    entry.edit = undefined
    if (entry.batch) entry.task.status = 'paused'
    entry.task.errorText = ''
  }

  function queue(entry: Entry) {
    if (!entry.batch) return
    entry.task.status = connected ? 'queued' : 'offline'
    entry.task.errorText = ''
    if (connected && !active.has(entry)) pending.add(entry)
  }

  function suspend(entry: Entry, status: UploadTaskStatus) {
    const task = entry.task
    entry.resumeOnRestore = false
    if (!canPause(task)) return
    pending.delete(entry)
    task.status = status
    entry.controller?.abort()
    task.loaded = task.confirmed
    task.progress = percent(task.loaded, task.total)
    remember(entry, true)
  }

  function pause(id?: string) {
    if (id) {
      const e = entries.get(id)
      if (e) suspend(e, 'paused')
    } else for (const e of entries.values()) if (!e.record.replacement) suspend(e, 'paused')
  }

  function resume(id?: string) {
    for (const entry of entries.values()) {
      if (entry.record.replacement || (id && entry.task.id !== id)) continue
      if (entry.task.status === 'restoring') entry.resumeOnRestore = true
      else if (['error', 'paused', 'offline'].includes(entry.task.status)) queue(entry)
    }
    pump()
  }

  async function cancel(id: string, target?: EditTarget) {
    const entry = entries.get(id)
    if (!entry || ['success', 'saving', 'canceled'].includes(entry.task.status)) return
    if (entry.record.replacement && (!target || findReplacement(target) !== entry)) return
    pending.delete(entry)
    entry.task.status = 'canceled'
    entry.controller?.abort()
    forget(entry)
    if (entry.record.replacement) removeReplacement(entry)
    if (entry.record.sessionId) {
      try { await discardUpload(entry.record.folder, entry.record.sessionId, target) }
      catch {
        // Completion and cancellation may race. Re-read the real gallery
        // instead of guessing that the upload was committed or deleting it.
        sync.markCategoryItemsChanged(entry.record.folder)
        messages.show('取消结果待确认，已刷新画廊', 'error')
      }
    }
  }

  function clearFinished() {
    tasks.value = tasks.value.filter(task => {
      if (task.status !== 'canceled' && task.status !== 'success') return true
      entries.delete(task.id)
      return false
    })
  }

  function offline() {
    connected = false
    for (const entry of entries.values()) suspend(entry, 'offline')
  }
  function online() {
    connected = true
    for (const entry of entries.values()) if (entry.task.status === 'offline') queue(entry)
    pump()
  }
  // A tab opened while another is uploading may have restored an unfinished
  // record. Remove only that placeholder when its owner finishes or cancels.
  function onStorage(event: StorageEvent) {
    const key = event.key
    if (!key?.startsWith(prefix) && !key?.startsWith(replacementPrefix)) return
    const id = key.slice(key.lastIndexOf(':') + 1)
    const entry = entries.get(id)
    if (!entry || !['restoring', 'waiting', 'paused', 'error'].includes(entry.task.status) ||
        key !== storageKey(entry.record)) return
    if (!event.newValue) {
      releaseSource(entry)
      if (entry.record.replacement) return removeReplacement(entry)
      entries.delete(id)
      tasks.value = tasks.value.filter(task => task.id !== id)
      return
    }
    try {
      const record: ResumeRecord = JSON.parse(event.newValue)
      if (record.id !== id || record.owner !== owner || record.folder !== entry.record.folder) return
      const target = entry.record.replacement
      if (target) {
        const next = record.replacement
        if (next?.itemId !== target.itemId || next.expectedUpdatedAt !== target.expectedUpdatedAt ||
            next.saveMode !== target.saveMode) return
        if (entry.draftTimer == null) {
          target.draft = readDraft(next.draft)
          entry.task.draftStorage = target.draft ? 'local' : undefined
        }
      }
      entry.record.sessionId = record.sessionId
      entry.task.confirmed = Math.min(entry.task.total, record.confirmed || 0)
      entry.task.progress = percent(entry.task.confirmed, entry.task.total)
    } catch { /* Ignore unrelated data. */ }
  }
  // Mobile browsers can suspend the tab without firing pagehide.
  function flushHiddenDrafts() {
    if (!document.hidden) return
    for (const entry of replacements.values()) if (entry.draftTimer != null) remember(entry, true)
  }
  const savePending = () => {
    for (const e of entries.values()) {
      if (e.draftTimer != null || canPause(e.task) || e.task.status === 'saving') remember(e, true)
    }
  }
  function clearSession() {
    savePending()
    for (const e of active) e.controller?.abort()
    pending.clear()
    sources.clear()
    for (const e of entries.values()) e.sourceController?.abort()
    entries.clear()
    replacements.clear()
    tasks.value = []
  }
  watch(() => [auth.currentUser?.id, auth.canEditGallery, auth.authStatusLoaded] as const, ([id, allowed, ready]) => {
    if (!ready) return
    const next = allowed && id ? id : ''
    if (owner !== next) {
      clearSession()
      owner = next
      if (owner) {
        const restored = readRecords(owner).map(record => makeEntry(record))
        for (const e of restored) {
          entries.set(e.task.id, e)
          sources.set(e, undefined)
          if (e.record.replacement) replacements.set(e.task.id, e)
        }
        tasks.value = restored.filter(e => !e.record.replacement).map(e => e.task)
        void pruneSources()
        pumpSources()
      }
    }
    pump()
  }, { immediate: true })
  window.addEventListener('offline', offline)
  window.addEventListener('online', online)
  document.addEventListener('visibilitychange', flushHiddenDrafts)
  window.addEventListener('pagehide', savePending)
  window.addEventListener('storage', onStorage)
  onScopeDispose(() => {
    window.removeEventListener('offline', offline)
    window.removeEventListener('online', online)
    document.removeEventListener('visibilitychange', flushHiddenDrafts)
    window.removeEventListener('pagehide', savePending)
    window.removeEventListener('storage', onStorage)
    clearSession()
  })
  return {
    tasks, enqueue, pause, resume, cancel, clearFinished,
    replacementFor, reattachReplacement, saveReplacement, updateReplacementDraft, detachReplacement,
  }
})
