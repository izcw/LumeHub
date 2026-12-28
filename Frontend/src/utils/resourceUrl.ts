/** shortUrl 含用户输入的完整别名，旧数据可从 linkName 去掉一层文件扩展名。 */
export function resolveLinkStem(payload: {
  linkName?: string
  shortUrl?: string
}): string {
  const short = payload.shortUrl?.trim()
  if (short) {
    const segment = short.split(/[?#]/, 1)[0]?.split('/').pop()
    if (segment) {
      try { return decodeURIComponent(segment) } catch { return segment }
    }
  }
  return linkNameStem(payload.linkName ?? '')
}

/** 转为完整绝对 URL */
export function toAbsoluteResourceUrl(url: string): string {
  const raw = url.trim()
  if (!raw) return ''
  if (raw.startsWith('http://') || raw.startsWith('https://')) return raw
  const path = raw.startsWith('/') ? raw : `/${raw}`
  return `${window.location.origin}${path}`
}

function fileBaseName(name: string): string {
  const raw = name.trim()
  if (!raw) return ''
  const segment = raw.split('/').pop() ?? raw
  return segment.split('?')[0]?.split('#')[0] ?? segment
}

/** 从 linkName 或文件名提取不含后缀的短链别名 */
export function linkNameStem(name: string): string {
  const base = name.trim().split('/').pop() ?? ''
  if (!base) return ''
  const dot = base.lastIndexOf('.')
  return dot > 0 ? base.slice(0, dot) : base
}

/** 从原版文件名提取后缀（含点） */
export function linkNameExtension(name: string): string {
  const base = fileBaseName(name)
  if (!base) return ''
  const dot = base.lastIndexOf('.')
  return dot >= 0 ? base.slice(dot).toLowerCase() : ''
}

/** 去掉本页的版本号和临时访问凭证，复制时再读取有效的查看授权。 */
export function resourceLinkForDisplay(raw: string): string {
  const absolute = toAbsoluteResourceUrl(raw)
  if (!absolute) return ''
  const url = new URL(absolute)
  for (const key of ['_t', 'vg', 'vp', 'k']) url.searchParams.delete(key)
  return url.href
}

export function validateLinkAlias(alias: string): string {
  const name = alias.trim()
  if (!name) return '请输入短链接别名'
  if (name === '.' || name === '..' || /[\/\\\u0000-\u001f\u007f-\u009f]/.test(name))
    return '别名不能包含路径或控制字符'
  return ''
}

export function resourceLinkExtension(item: { originalUrl?: string; fullSrc: string; linkName?: string }) {
  return linkNameExtension(item.originalUrl || item.fullSrc) || linkNameExtension(item.linkName || '')
}

/** 全局短链预览：http://host/resource/{stem} */
export function buildShortLinkPreview(stem: string): string {
  const alias = stem.trim()
  if (!alias) return ''
  return `${window.location.origin}/resource/${encodeURIComponent(alias)}`
}

/** 为资源 URL 附加加密查看参数 ?k= */
export function appendViewKeyParam(rawURL: string, viewKey: string): string {
  const url = rawURL.trim()
  const key = viewKey.trim()
  if (!url || !key) return url
  const target = new URL(resourceLinkForDisplay(url))
  target.searchParams.set('k', key)
  return target.href
}

/** 生成可分享的绝对资源链接（加密相册在已有 viewKey 时自动附带 ?k=） */
export function buildShareableResourceUrl(
  rawUrl: string,
  opts?: { requiresViewKey?: boolean; viewKey?: string },
): string {
  const abs = toAbsoluteResourceUrl(rawUrl)
  if (!abs) return ''
  if (!opts?.requiresViewKey) return abs
  const key = opts.viewKey?.trim()
  if (!key) return resourceLinkForDisplay(abs)
  return appendViewKeyParam(abs, key)
}

/** 组合完整 linkName（别名 + 固定后缀） */
export function composeLinkName(stem: string, ext: string): string {
  const s = stem.trim()
  if (!s) return ''
  const suffix = ext.startsWith('.') ? ext : ext ? `.${ext}` : ''
  return `${s}${suffix}`
}

/** 解析原始文件链接，供下载原图或显示原版链接使用。 */
export function resolveEditorOriginalUrl(payload: {
  originalUrl?: string
  fullSrc?: string
  editedUrl?: string
}): string {
  const orig = payload.originalUrl?.trim()
  if (orig && !orig.includes('/thumb/')) {
    return orig
  }

  const tryReplaceEdited = (url: string) => {
    if (url.includes('/edited/')) {
      return url.replace('/edited/', '/original/')
    }
    return url
  }

  const edited = payload.editedUrl?.trim()
  if (edited) {
    return tryReplaceEdited(edited)
  }

  const full = payload.fullSrc?.trim() ?? ''
  if (full.includes('/thumb/')) {
    return full.replace(/\/thumb\//, '/original/').replace(/-thumbnail(?=\.)/i, '')
  }
  return tryReplaceEdited(full)
}

/** 列表/预览用缩略图地址 */
export function resolveEditorThumbnailUrl(payload: {
  thumbSrc?: string
  originalUrl?: string
  fullSrc?: string
  editedUrl?: string
}): string {
  const thumb = payload.thumbSrc?.trim()
  if (thumb) return thumb

  const candidates = [
    payload.fullSrc?.trim(),
    payload.originalUrl?.trim(),
    payload.editedUrl?.trim(),
  ].filter((u): u is string => Boolean(u))

  for (const url of candidates) {
    if (url.includes('/thumb/')) return url
    if (url.includes('/original/')) return url.replace('/original/', '/thumb/')
    if (url.includes('/edited/')) return url.replace('/edited/', '/thumb/')
  }
  return ''
}
