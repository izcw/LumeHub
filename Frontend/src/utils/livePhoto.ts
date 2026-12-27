const STILL_EXTS = new Set(['jpg', 'jpeg', 'heic', 'png', 'webp'])
const MOTION_EXTS = new Set(['mov', 'm4v'])

export type LivePhotoUploadBatch<T = File> = {
  main: T
  motion?: T
  label: string
}

export function fileExtLower(name: string): string {
  const base = name.replace(/\\/g, '/').split('/').pop() ?? name
  const i = base.lastIndexOf('.')
  return i > 0 ? base.slice(i + 1).toLowerCase() : ''
}

export function fileBaseStem(name: string): string {
  const base = name.replace(/\\/g, '/').split('/').pop() ?? name
  const i = base.lastIndexOf('.')
  return (i > 0 ? base.slice(0, i) : base).toLowerCase()
}

/** 将同主名的静图 + MOV 配对为实况图上传批次。 */
export function buildLivePhotoUploadBatches(files: readonly File[]): LivePhotoUploadBatch[] {
  // Keep every selection, including same-stem JPG/PNG and duplicate names.
  // Only pair files from the same folder, in their original selection order.
  const pairKey = (f: File) => {
    const path = f.webkitRelativePath || f.name
    return path.slice(0, path.lastIndexOf('/') + 1) + fileBaseStem(f.name)
  }
  const motions = new Map<string, number[]>()
  files.forEach((file, index) => {
    if (!MOTION_EXTS.has(fileExtLower(file.name))) return
    const key = pairKey(file)
    const matches = motions.get(key) ?? []
    matches.push(index)
    motions.set(key, matches)
  })
  for (const indices of motions.values()) indices.reverse()
  const pair = new Map<number, number>()
  const used = new Set<number>()
  files.forEach((file, index) => {
    if (!STILL_EXTS.has(fileExtLower(file.name))) return
    const match = motions.get(pairKey(file))?.pop()
    if (match === undefined) return
    pair.set(index, match)
    used.add(match)
  })
  const batches: LivePhotoUploadBatch[] = []
  files.forEach((main, index) => {
    if (used.has(index)) return
    const companion = pair.get(index)
    batches.push({ main, motion: companion === undefined ? undefined : files[companion], label: main.name })
  })
  return batches
}

export function isLivePhotoItem(item: {
  isLivePhoto?: boolean
  liveVideoUrl?: string
  tags?: readonly string[]
}): boolean {
  if (item.isLivePhoto) return true
  if (item.liveVideoUrl?.trim()) return true
  return item.tags?.some((t) => t.toLowerCase() === 'live') ?? false
}
