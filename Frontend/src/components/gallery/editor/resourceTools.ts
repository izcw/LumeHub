import { isAxiosError } from 'axios'
import type { GalleryItemEditPayload } from '../GalleryItemEditDialog.vue'
import type { ResourceEdit } from '@/api/gallery'
import { galleryExtFromUrl } from '@/utils/galleryMedia'

export interface ToolProps {
  payload: GalleryItemEditPayload
  panel: HTMLElement
  active: boolean
}
export interface ResourceTool {
  dirty: boolean
  blocked?: boolean
  textLines?: number
  build: () => Promise<ResourceEdit> | ResourceEdit
}

const textTypes = new Set([
  'txt',
  'md',
  'markdown',
  'csv',
  'tsv',
  'json',
  'xml',
  'log',
  'ini',
  'yml',
  'yaml',
  'toml',
  'vtt',
  'srt',
  'js',
  'ts',
  'css',
  'html',
  'htm',
  'sql',
  'py',
  'go',
])

export function resourceTool(format: string, kind: string) {
  if (textTypes.has(format)) return 'text'
  if (format === 'zip') return 'archive'
  if (['docx', 'pptx', 'xlsx'].includes(format)) return 'office'
  if (format === 'pdf') return 'pages'
  if (kind === 'video' || kind === 'audio') return 'media'
  return null
}

export function resourceFormat(payload: GalleryItemEditPayload) {
  return galleryExtFromUrl(payload.fullSrc) || payload.format?.trim().toLowerCase() || ''
}

export function editError(e: unknown, fallback: string) {
  if (!isAxiosError(e)) return e instanceof Error ? e.message : fallback
  switch (e.response?.status) {
    case 400:
      return '无法应用这些修改，请检查输入内容'
    case 401:
      return '登录已过期，请重新登录'
    case 403:
      return '没有编辑权限或画廊访问凭证已失效'
    case 404:
      return '资源已被移走或删除'
    case 409:
      return '此短链接已被使用，请换一个别名'
    case 412:
      return '文件已被修改。请保留当前内容，重新打开后再编辑'
    case 413:
      return '当前服务无法接收这么大的文件'
    case 422:
      return fallback
    case 429:
      return '其他剪辑正在处理中，请稍后再试'
    case 501:
      return '当前服务器未安装 FFmpeg，无法剪辑'
    case 507:
      return '存储空间不足'
    default:
      return e.response ? fallback : '网络连接异常，请重试'
  }
}
