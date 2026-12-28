<template>
  <Dialog
    open
    width="1040px"
    height="min(860px, 92dvh)"
    fullscreen-on-mobile
    :z-index="VIEWER_Z.root"
    :body-padded="false"
    :show-actions="false"
    @close="emit('close')"
  >
    <template #title>
      <div class="preview-title">
        <strong>文件预览</strong><span :title="name">{{ name }}</span>
      </div>
    </template>
    <template #headerTools>
      <Button
        v-if="canEdit"
        class="preview-edit"
        size="small"
        type="info"
        :icon-src="iconEdit"
        @click="emit('edit')"
        >编辑</Button
      >
    </template>
    <div class="preview-layout">
      <section
        ref="surface"
        @touchstart.passive="startSwipe"
        @touchend.passive="endSwipe"
        @touchcancel="swipe = null"
        class="document-preview"
        tabindex="-1"
        aria-label="文件内容"
      >
        <div v-if="!kind" class="notice">此格式暂不支持在线预览，可在右下角下载文件。</div>
        <PdfViewer v-else-if="kind === 'pdf'" :payload="{ fullSrc: src }" read-only />
        <audio
          v-else-if="kind === 'audio' && !error"
          :src="src"
          controls
          preload="metadata"
          @error="error = true"
        />
        <div v-else-if="error" class="notice" role="status">
          暂时无法预览，请检查文件格式或下载后查看。
          <Button type="info" @click="load">重试</Button>
        </div>
        <div v-else-if="loading" class="notice" role="status">正在载入预览…</div>
        <div v-else-if="!content && !html" class="notice">没有可预览的内容</div>
        <template v-else>
          <div v-if="note" class="note">{{ note }}</div>
          <div class="scroll" tabindex="0">
            <article v-if="html" class="paper" v-html="html"></article>
            <pre v-else class="paper">{{ content }}</pre>
            <Button v-if="more" class="read-more" type="info" :disabled="reading" @click="readMore">
              {{ reading ? '正在读取…' : '继续阅读' }}
            </Button>
          </div>
        </template>
      </section>
      <footer class="preview-footer">
        <div class="preview-times">
          <span>上传时间 {{ formatDate(uploadedAt) }}</span>
          <span>更新时间 {{ formatDate(updatedAt) }}</span>
        </div>
      </footer>
    </div>
  </Dialog>
  <Teleport to="body">
    <div ref="toolbarLayer" class="preview-toolbar-layer">
      <ViewerChrome
        :show-close="false"
        :show-prev="current > 1 && !suspended"
        :show-next="current < total && !suspended"
        :show-prev-highlight="showPrevNav"
        :show-next-highlight="showNextNav"
        @prev="emit('navigate', 'prev')"
        @next="emit('navigate', 'next')"
        :current="current"
        :total="total"
      >
        <template v-if="$slots.toolbar" #toolbar><slot name="toolbar" /></template>
      </ViewerChrome>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref } from 'vue'
import iconEdit from '@/assets/icon/edit.svg?url'
import { useViewerEdgeNav } from './shared/useViewerEdgeNav'
import ViewerChrome from './shared/ViewerChrome.vue'
import { VIEWER_Z } from './shared/viewerLayers'
import Dialog from '@/components/shared-ui/Dialog.vue'
import Button from '@/components/shared-ui/Button.vue'
import { galleryExtFromUrl } from '@/utils/galleryMedia'
import { previewKind } from './previewKind'
import '../gallery/editor/tools.scss'

const PdfViewer = defineAsyncComponent(() => import('../gallery/editor/PdfEditor.vue'))
const props = defineProps<{
  src: string
  name: string
  canEdit?: boolean
  suspended?: boolean
  uploadedAt?: string
  updatedAt?: string
  current: number
  total: number
}>()
const emit = defineEmits<{ close: []; edit: []; navigate: [direction: 'prev' | 'next'] }>()
function formatDate(value?: string) {
  const date = Date.parse(value || '')
  return Number.isNaN(date) ? '—' : new Date(date).toLocaleString('zh-CN', { hour12: false })
}
const ext = galleryExtFromUrl(props.src)
const kind = previewKind(props.src)
const loading = ref(true),
  error = ref(false),
  content = ref(''),
  html = ref('')
const surface = ref<HTMLElement>()
const toolbarLayer = ref<HTMLElement>()
const note = computed(() => {
  if (kind === 'package' && ['zip', 'jar', 'epub'].includes(ext)) return '文件清单'
  if (kind === 'doc' || kind === 'package') return '文字预览 · 不含原文档的图片和排版'
  return ''
})
const controller = new AbortController()
const { signal } = controller
async function wordText(data: ArrayBuffer) {
  const worker = new Worker(new URL('./wordPreview.worker.ts', import.meta.url), { type: 'module' })
  let timer: number | undefined
  try {
    return await new Promise<string>((resolve, reject) => {
      timer = window.setTimeout(() => reject(Error()), 15000)
      signal.addEventListener('abort', () => reject(Error()), { once: true })
      worker.onerror = () => reject(Error())
      worker.onmessage = (event) =>
        typeof event.data === 'string' ? resolve(event.data) : reject(Error())
      worker.postMessage(data, [data])
    })
  } finally {
    clearTimeout(timer)
    worker.terminate()
  }
}
// Decode in chunks so the initial preview of a long log doesn't render the entire file.
const more = ref(false)
const reading = ref(false)
let reader: ReadableStreamDefaultReader<Uint8Array> | undefined
let decoder: TextDecoder | undefined
async function readMore() {
  if (!reader || reading.value) return
  reading.value = true
  try {
    const chunks: Uint8Array[] = []
    let size = 0
    more.value = true
    while (size < 256 * 1024) {
      const { done, value } = await reader.read()
      if (done) {
        more.value = false
        break
      }
      chunks.push(value)
      size += value.byteLength
    }
    const bytes = new Uint8Array(size)
    let offset = 0
    for (const chunk of chunks) {
      bytes.set(chunk, offset)
      offset += chunk.length
    }
    if (!decoder) {
      const encoding =
        bytes[0] === 255 && bytes[1] === 254
          ? 'utf-16le'
          : bytes[0] === 254 && bytes[1] === 255
            ? 'utf-16be'
            : 'utf-8'
      try {
        new TextDecoder(encoding, { fatal: true }).decode(bytes, { stream: more.value })
        decoder = new TextDecoder(encoding)
      } catch {
        decoder = new TextDecoder('gb18030', { fatal: true })
      }
    }
    const text = decoder.decode(bytes, { stream: more.value })
    if (text.includes('\0')) throw Error()
    if (kind === 'markdown') {
      const { default: MarkdownIt } = await import('markdown-it')
      if (signal.aborted) return
      const md = new MarkdownIt({ html: false, linkify: false }).disable([
        'image',
        'link',
        'autolink',
      ])
      html.value += md.render(text)
    } else content.value += text
  } catch {
    if (!signal.aborted) error.value = true
    void reader.cancel().catch(() => {})
  } finally {
    reading.value = false
  }
}

async function load() {
  error.value = false
  loading.value = true
  if (!kind || kind === 'pdf' || kind === 'audio') return
  try {
    if (kind === 'package') {
      const { packagePreview } = await import('./packagePreview')
      content.value = await packagePreview(props.src, ext, signal)
      return
    }
    const response = await fetch(props.src, { signal })
    if (!response.ok) throw Error()
    if (kind === 'doc') {
      const bytes = await response.arrayBuffer()
      if (!signal.aborted) content.value = await wordText(bytes)
      return
    }
    content.value = html.value = ''
    decoder = undefined
    reader = response.body?.getReader()
    if (!reader) throw Error()
    await readMore()
  } catch {
    if (!signal.aborted) error.value = true
  } finally {
    loading.value = false
  }
}
const { showPrevNav, showNextNav, onViewerMouseMove, onViewerMouseLeave } = useViewerEdgeNav()
let swipe: { x: number; y: number } | null = null
function startSwipe(event: TouchEvent) {
  swipe = null
  const touch = event.touches[0]
  if (!touch || event.touches.length !== 1 || props.suspended || props.total < 2) return
  if (window.visualViewport && window.visualViewport.scale > 1) return
  // Let media controls, wide tables and code blocks handle their own gestures.
  let node = event.target instanceof HTMLElement ? event.target : null
  if (node?.closest('button, audio, input, a')) return
  while (node && node !== surface.value) {
    if (node.scrollWidth > node.clientWidth && /auto|scroll/.test(getComputedStyle(node).overflowX))
      return
    node = node.parentElement
  }
  swipe = { x: touch.clientX, y: touch.clientY }
}
function endSwipe(event: TouchEvent) {
  const start = swipe
  swipe = null
  const touch = event.changedTouches[0]
  if (
    !start ||
    !touch ||
    props.suspended ||
    event.touches.length ||
    window.getSelection()?.toString()
  )
    return
  const dx = touch.clientX - start.x
  const dy = touch.clientY - start.y
  if (Math.abs(dx) < Math.max(60, Math.abs(dy) * 2)) return
  if (dx < 0 && props.current < props.total) emit('navigate', 'next')
  if (dx > 0 && props.current > 1) emit('navigate', 'prev')
}

function keydown(event: KeyboardEvent) {
  if (props.suspended || event.defaultPrevented) return
  if (
    event.target instanceof HTMLElement &&
    !event.target.closest('audio,button,input,textarea') &&
    !event.altKey &&
    !event.ctrlKey &&
    !event.metaKey
  ) {
    if (event.key === 'ArrowLeft' && props.current > 1) emit('navigate', 'prev')
    if (event.key === 'ArrowRight' && props.current < props.total) emit('navigate', 'next')
  }
  if (event.key === 'Tab') {
    const panel = surface.value?.closest('[role="dialog"]')
    const selector = 'button:not(:disabled), audio, [tabindex="0"]'
    const controls = [panel, toolbarLayer.value].flatMap((root) =>
      Array.from(root?.querySelectorAll<HTMLElement>(selector) ?? []).filter(
        (el) => !el.classList.contains('viewer-nav'),
      ),
    )
    if (!controls.length) return
    const index = controls.findIndex((control) => control === document.activeElement)
    const step = event.shiftKey ? -1 : 1
    const next =
      index < 0
        ? event.shiftKey
          ? controls.length - 1
          : 0
        : (index + step + controls.length) % controls.length
    event.preventDefault()
    controls[next]?.focus()
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('close')
  }
}
onMounted(() => {
  surface.value?.focus({ preventScroll: true })
  // The floating layer passes pointer events through to the dialog and backdrop.
  document.documentElement.addEventListener('mousemove', onViewerMouseMove, true)
  document.documentElement.addEventListener('mouseleave', onViewerMouseLeave)
  window.addEventListener('blur', onViewerMouseLeave)
  window.addEventListener('keydown', keydown, true)
  void load()
})
onBeforeUnmount(() => {
  document.documentElement.removeEventListener('mousemove', onViewerMouseMove, true)
  document.documentElement.removeEventListener('mouseleave', onViewerMouseLeave)
  window.removeEventListener('blur', onViewerMouseLeave)
  window.removeEventListener('keydown', keydown, true)
  controller.abort()
})
</script>

<style scoped lang="scss">
.preview-title {
  display: flex;
  gap: 14px;
  align-items: center;
  min-width: 0;
  strong {
    flex: none;
    font-size: 17px;
  }
  span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 13px;
    font-weight: 400;
    color: #666;
  }
}
.preview-edit {
  margin-left: auto;
  flex: none;
}
.preview-layout {
  height: 100%;
  display: flex;
  flex-direction: column;
}
.preview-toolbar-layer {
  position: fixed;
  inset: 0;
  @media (max-width: 768px) {
    bottom: max(0px, env(safe-area-inset-bottom) - 24px);
  }
  pointer-events: none;
  z-index: v-bind('VIEWER_Z.chrome');
}
.preview-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 20px max(12px, env(safe-area-inset-bottom));
  border-top: 1px solid #eee;
  font-size: 12px;
  color: #767676;
  font-variant-numeric: tabular-nums;
  .preview-times {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 18px;
    line-height: 1.5;
  }
  // Leave room for the floating bar where the dialog extends beneath it.
  @media (max-height: 1020px) and (max-width: 1640px) {
    padding-right: clamp(20px, calc(850px - 50vw), 318px);
    min-height: 58px;
    box-sizing: border-box;
  }
  @media (max-width: 768px) {
    padding: 10px 12px max(68px, calc(44px + env(safe-area-inset-bottom)));
    gap: 6px;
    .preview-times {
      font-size: 11px;
      gap: 2px 8px;
    }
  }
}
.document-preview {
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  background: #f5f5f7;
  border-top: 1px solid #eee;
  outline: none;
  box-sizing: border-box;
  audio {
    margin: auto;
    width: min(90%, 500px);
  }
  .read-more {
    display: flex;
    margin: 16px auto 0;
  }
  .notice {
    margin: auto;
    display: grid;
    justify-items: center;
    gap: 12px;
    font-size: 14px;
    color: #666;
    padding: 18px;
  }
  .note {
    font-size: 12px;
    text-align: center;
    color: #727272;
    padding-top: 12px;
  }
  .scroll {
    overflow: auto;
    overscroll-behavior: contain;
    min-height: 0;
    flex: 1;
    padding: clamp(10px, 2vw, 26px);
  }
  .paper {
    background: white;
    box-sizing: border-box;
    min-height: 100%;
    max-width: 900px;
    margin: 0 auto;
    padding: clamp(16px, 4vw, 48px);
    color: #222;
    line-height: 1.8;
    font-size: 15px;
    border-radius: 6px;
    box-shadow: 0 2px 10px #0000000a;
    overflow-wrap: anywhere;
  }
  pre.paper {
    white-space: pre-wrap;
    font-family: ui-monospace, monospace;
    tab-size: 4;
    font-size: 14px;
  }
  :deep(pre:not(.paper)) {
    overflow: auto;
    background: #f5f5f7;
    padding: 12px;
    border-radius: 6px;
  }
  :deep(table) {
    display: block;
    overflow-x: auto;
    border-collapse: collapse;
  }
  :deep(th),
  :deep(td) {
    border: 1px solid #ddd;
    padding: 5px 10px;
  }
  :deep(article > :first-child) {
    margin-top: 0;
  }
}
</style>
