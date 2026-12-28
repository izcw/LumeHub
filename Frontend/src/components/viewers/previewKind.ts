import { galleryExtFromUrl } from '@/utils/galleryMedia'
import { resourceTool } from '@/components/gallery/editor/resourceTools'

const extraText = new Set(
  'mjs cjs jsx tsx vue java c cpp h hpp cs php rb rs kt swift sh bat ps1 lua r sass scss less conf cfg properties env rst tex diff patch graphql ndjson jsonl toml tsv ass lrc'.split(
    ' ',
  ),
)
const packages = new Set(
  'docx docm dotx pptx pptm ppsx xlsx xlsm odt odp ods zip jar epub'.split(' '),
)
const audio = new Set('mp3 aac m4a wav flac oga ogg opus weba'.split(' '))

export function previewKind(url: string) {
  const ext = galleryExtFromUrl(url)
  if (ext === 'pdf') return 'pdf'
  if (ext === 'md' || ext === 'markdown') return 'markdown'
  if (ext === 'doc') return 'doc'
  if (packages.has(ext)) return 'package'
  if (audio.has(ext)) return 'audio'
  if (resourceTool(ext, '') === 'text' || extraText.has(ext)) return 'text'
  return null
}
