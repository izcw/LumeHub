import { defineStore } from 'pinia'
import { onScopeDispose } from 'vue'
import type { ApiCategoryItem } from '@/api/types'

export type GalleryChange =
  | { kind: 'remove'; folder: string; id: string }
  | { kind: 'upsert'; folder: string; item: ApiCategoryItem; created?: boolean; aliasFrom?: string }
  | { kind: 'reload'; folder: string; id?: string }

const topic = 'lumehub:gallery-v2'

export const useGalleryItemsSyncStore = defineStore('galleryItemsSync', () => {
  const listeners = new Set<(event: GalleryChange) => void>()
  const notify = (event: GalleryChange) => {
    for (const listener of listeners) listener(event)
  }
  function subscribe(listener: (event: GalleryChange) => void) {
    listeners.add(listener)
    return () => { listeners.delete(listener) }
  }

  // Only keys cross tabs. Each tab obtains fresh media URLs with its own access
  // grants. Never persist a password, an expiring viewing URL or a full DTO.
  const receive = (event: GalleryChange) => {
    if (typeof event?.folder !== 'string') return
    if (event.kind === 'reload' || event.kind === 'remove') notify(event)
  }
  const storage = (e: StorageEvent) => {
    if (e.key !== topic || !e.newValue) return
    try { receive(JSON.parse(e.newValue)) } catch { /* private browsing */ }
  }
  let channel: BroadcastChannel | undefined
  try { channel = new BroadcastChannel(topic) } catch { /* use storage notifications */ }
  if (channel) channel.onmessage = e => receive(e.data)
  else window.addEventListener('storage', storage)
  function send(remote: Exclude<GalleryChange, { kind: 'upsert' }>) {
    try {
      if (channel) channel.postMessage(remote)
      else {
        localStorage.setItem(topic, JSON.stringify(remote))
        localStorage.removeItem(topic)
      }
    } catch { /* same-tab update is already applied */ }
  }

  // Keep the uploading tab responsive, and combine bursts into a single
  // background reload per folder in other tabs. Edits and deletes bypass it.
  const changed = new Set<string>()
  let timer: number | undefined
  function flushUploads() {
    clearTimeout(timer)
    timer = undefined
    for (const folder of changed) send({ kind: 'reload', folder })
    changed.clear()
  }
  window.addEventListener('pagehide', flushUploads)
  onScopeDispose(() => {
    flushUploads()
    channel?.close()
    window.removeEventListener('pagehide', flushUploads)
    window.removeEventListener('storage', storage)
    listeners.clear()
  })

  function publish(event: GalleryChange) {
    notify(event)
    if (event.kind === 'upsert' && event.created) {
      changed.add(event.folder)
      timer ??= window.setTimeout(flushUploads, 550)
      return
    }
    send(event.kind === 'upsert'
      ? { kind: 'reload', folder: event.folder, id: event.item.id }
      : event)
  }
  function markCategoryItemsChanged(folderKey: string) {
    const folder = folderKey.trim()
    if (folder) publish({ kind: 'reload', folder })
  }
  return { publish, subscribe, markCategoryItemsChanged }
})
