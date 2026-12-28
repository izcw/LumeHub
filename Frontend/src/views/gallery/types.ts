import type { TransferStage } from '@/api/upload'
import type { GalleryDisplayItem } from '@/components/gallery/types'

export type GalleryListItem = GalleryDisplayItem

export type LoadPageOpts = { scrollToWaterfall?: boolean; silent?: boolean }


export type UploadTaskStatus = TransferStage | 'queued' | 'paused' | 'offline' | 'restoring' | 'waiting' | 'success' | 'error' | 'canceled'
export type UploadTask = {
  id: string
  queuedAt?: number
  uploadedAt?: number
  folder: string
  name: string
  loaded: number
  total: number
  confirmed: number
  verified?: number
  progress: number
  status: UploadTaskStatus
  errorText: string
  stale?: boolean
  draftStorage?: 'local' | 'memory'
  sourceStorage?: 'saving' | 'local' | 'memory'
}
