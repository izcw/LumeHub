import { http } from '@/api/http'
import type { ApiCategoriesDoc, ApiCategoryDetail, ApiCategoryItem, ApiLayout } from '@/api/types'
import { getDeviceId } from '@/utils/deviceId'
import { captureVideoPosterBlob, isVideoUploadFile } from '@/utils/videoPoster'
import { makeUploadThumbnail } from '@/utils/thumbnail'
import type { UploadFile } from '@/utils/uploadSource'

export type MasonryPlacementMap = Record<string, { col: number; row: number }>

export async function fetchCategories(): Promise<ApiCategoriesDoc> {
  const { data } = await http.get<ApiCategoriesDoc>('/api/categories')
  return data
}

export async function fetchCategoryDetail(
  folderKey: string,
  opts?: { grant?: string; viewPassword?: string; signal?: AbortSignal },
): Promise<ApiCategoryDetail> {
  const url = `/api/category/${encodeURIComponent(folderKey)}`
  const params: Record<string, string> = {}
  const grant = opts?.grant?.trim()
  const viewPassword = opts?.viewPassword?.trim()
  if (grant) {
    params.vg = grant
  } else if (viewPassword) {
    params.vp = viewPassword
  }
  const { data } = await http.get<ApiCategoryDetail>(url, {
    params: Object.keys(params).length > 0 ? params : undefined,
    signal: opts?.signal,
  })
  return data
}

export async function postCategoryViewUnlock(folderKey: string, password: string) {
  const { data } = await http.post<{ grant?: string; expiresAt?: string; error?: string }>(
    `/api/category/${encodeURIComponent(folderKey)}/view-unlock`,
    { password, deviceId: getDeviceId() },
  )
  return data
}

export async function patchCategoryLayout(folderKey: string, layout: ApiLayout): Promise<void> {
  await http.patch(`/api/category/${encodeURIComponent(folderKey)}/layout`, { layout })
}

export async function patchCategoryItemOrder(
  folderKey: string,
  orderedItemIds: readonly string[],
  masonryPlacement?: MasonryPlacementMap,
): Promise<void> {
  await http.patch(`/api/category/${encodeURIComponent(folderKey)}/item-order`, {
    orderedItemIds: [...orderedItemIds],
    masonryPlacement,
  })
}

export async function completeUploadThumbnail(
  folderKey: string,
  item: ApiCategoryItem,
  file: UploadFile,
  signal?: AbortSignal,
): Promise<ApiCategoryItem> {
  if (!item.id || signal?.aborted) return item
  const missing = !item.thumbnailUrl || item.thumbnailUrl.includes('/thumb/preview/')
  if (!missing) return item
  let poster: Blob | null | undefined
  if (!(file instanceof File)) poster = file.poster
  else if (isVideoUploadFile(file)) poster = await captureVideoPosterBlob(file)
  else if (item.mediaKind === 'image') poster = await makeUploadThumbnail(file, signal)
  if (!poster || signal?.aborted) return item
  const itemId = item.id
  const fd = new FormData()
  fd.set('expectedUpdatedAt', item.updatedAt ?? '')
  fd.append('poster', poster, 'poster.jpg')
  try {
    const { data } = await http.post<ApiCategoryItem>(
      `/api/category/${encodeURIComponent(folderKey)}/items/${encodeURIComponent(itemId)}/thumbnail`,
      fd,
      {
        signal,
        timeout: 120_000,
        maxBodyLength: Infinity,
        maxContentLength: Infinity,
      },
    )
    return data
  } catch {
    // 原文件已上传。补图失败时仍可请求服务端预览。
    return item
  }
}

type PatchCategoryItemBody = EditFields | { revertEdited: true }

export async function deleteCategoryItem(folderKey: string, itemId: string): Promise<void> {
  await http.delete(
    `/api/category/${encodeURIComponent(folderKey)}/items/${encodeURIComponent(itemId)}`,
  )
}

export async function transferCategoryItem(
  folderKey: string,
  itemId: string,
  targetFolderKey: string,
): Promise<void> {
  await http.post(
    `/api/category/${encodeURIComponent(folderKey)}/items/${encodeURIComponent(itemId)}/transfer`,
    { targetFolderKey },
  )
}

// JSON edits replace the entire metadata set. The form endpoint only
// changes fields present in the request, so renaming cannot erase title/tags.
export async function saveCategoryItemAlias(target: EditTarget, linkName: string) {
  const { url, params } = editRequest(target)
  const form = new FormData()
  form.set('expectedUpdatedAt', target.updatedAt ?? '')
  form.set('linkName', linkName)
  const { data } = await http.patch<ApiCategoryItem>(url, form, { params })
  return data
}

async function patchCategoryItem(target: EditTarget, body: PatchCategoryItemBody) {
  const { url, params } = editRequest(target)
  const { data } = await http.patch<ApiCategoryItem>(
    url,
    { ...body, expectedUpdatedAt: target.updatedAt ?? '' },
    { params },
  )
  return data
}

export interface ArchiveEntry {
  index: number
  name: string
  size: number
}
export type OfficeRun = { id: string; part: string; text: string }
export interface ResourceEditorInfo {
  office?: { runs: OfficeRun[]; next?: string }
  updatedAt: string
  mediaOutput?: string
  mediaUnsupported?: boolean
  entries?: ArchiveEntry[]
}
export interface ResourceEdit {
  file?: File
  replace?: boolean
  poster?: Blob
  clip?: { start: number; end: number; mute: boolean }
  archive?: { changes: Record<number, string>; add: string[] }
  additions?: File[]
  office?: { changes: Record<string, string> }
}

export type EditFields = { linkName?: string; title: string; tags: string[] }
export type EditTarget = { folderKey: string; itemId: string; fullSrc: string; updatedAt?: string }

export function editRequest(target: EditTarget) {
  const url =
    '/api/category/' +
    encodeURIComponent(target.folderKey) +
    '/items/' +
    encodeURIComponent(target.itemId)
  const source = new URL(target.fullSrc, location.origin).searchParams
  const params = new URLSearchParams()
  for (const key of ['k', 'vp', 'vg']) {
    const value = source.get(key)
    if (value) params.set(key, value)
  }
  return { url, params }
}

export async function fetchResourceEditorInfo(
  target: EditTarget,
  signal: AbortSignal,
  page?: { cursor: string; find: string },
) {
  const { url, params } = editRequest(target)
  if (page?.cursor) params.set('cursor', page.cursor)
  if (page?.find) params.set('find', page.find)
  const { data } = await http.get<ResourceEditorInfo>(url + '/editor', { params, signal })
  if (data.updatedAt !== (target.updatedAt ?? '')) throw new Error('文件已更新，请重新打开编辑器')
  return data
}

export async function saveResourceEdit(
  target: EditTarget,
  fields: EditFields,
  edit?: ResourceEdit,
  onProgress?: (percentage: number) => void,
  signal?: AbortSignal,
) {
  if (!edit) {
    return patchCategoryItem(target, fields)
  }
  const { url, params } = editRequest(target)
  const fd = new FormData()
  fd.set('expectedUpdatedAt', target.updatedAt ?? '')
  if (fields.linkName) fd.set('linkName', fields.linkName)
  fd.set('title', fields.title)
  fd.set('tagsJSON', JSON.stringify(fields.tags))
  fd.set('saveMode', edit.replace ? 'replace' : 'edit')
  if (edit.file) fd.set('file', edit.file)
  if (edit.poster) fd.set('poster', edit.poster, 'cover.jpg')
  if (edit.archive || edit.clip || edit.office)
    fd.set(
      'action',
      JSON.stringify({ archive: edit.archive, clip: edit.clip, office: edit.office }),
    )
  for (const f of edit.additions ?? []) fd.append('addition', f)
  const { data } = await http.patch<ApiCategoryItem>(url, fd, {
    params,
    signal,
    timeout: 0,
    maxBodyLength: Infinity,
    maxContentLength: Infinity,
    onUploadProgress: (event) => {
      if (event.total) onProgress?.(Math.round((event.loaded * 100) / event.total))
    },
  })
  if (
    edit.file &&
    !edit.poster &&
    (!data.thumbnailUrl || data.thumbnailUrl.includes('/thumb/preview/'))
  ) {
    return completeUploadThumbnail(target.folderKey, data, edit.file, signal)
  }
  return data
}

export function revertCategoryItemEdit(target: EditTarget) {
  return patchCategoryItem(target, { revertEdited: true })
}
