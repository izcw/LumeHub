export const commonCropRatios = ['1:1', '4:3', '3:2', '16:9', '3:4', '2:3', '9:16']

const storageKey = 'lumehub-custom-crop-ratios'

export function parseCropRatio(text: string): number {
  const match = /^(\d+(?:\.\d+)?)\s*[:：]\s*(\d+(?:\.\d+)?)$/.exec(text.trim())
  return match ? Number(match[1]) / Number(match[2]) : NaN
}

export function loadCropRatios(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) || '[]')
    return Array.isArray(saved) ? saved.filter((r) =>
      typeof r === 'string' && Number.isFinite(parseCropRatio(r)) && parseCropRatio(r) > 0) : []
  } catch {
    return []
  }
}

export function saveCropRatios(ratios: string[]) {
  localStorage.setItem(storageKey, JSON.stringify(ratios))
}
