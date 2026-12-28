<template>
  <Dialog
    open
    width="1040px"
    height="min(860px, 92dvh)"
    fullscreen-on-mobile
    :z-index="10150"
    :body-padded="false"
    :show-actions="false"
    @close="emit('close')"
  >
    <template #title>
      <div class="preview-title">
        <strong>文件预览</strong><span :title="name">{{ name }}</span>
      </div>
    </template>
    <template #headerTools><span class="preview-tag">只读</span></template>
    <section ref="surface" class="document-preview" tabindex="-1" aria-label="文件内容">
      <PdfViewer v-if="kind === 'pdf'" :payload="{ fullSrc: src }" read-only />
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
  </Dialog>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref } from 'vue'
import Dialog from '@/components/shared-ui/Dialog.vue'
import Button from '@/components/shared-ui/Button.vue'
import { galleryExtFromUrl } from '@/utils/galleryMedia'
import { previewKind } from './previewKind'
import '../gallery/editor/tools.scss'

const PdfViewer = defineAsyncComponent(() => import('../gallery/editor/PdfEditor.vue'))
const props = defineProps<{ src: string; name: string }>()
const emit = defineEmits<{ close: [] }>()
const ext = galleryExtFromUrl(props.src)
const kind = previewKind(props.src)
const loading = ref(true),
  error = ref(false),
  content = ref(''),
  html = ref('')
const surface = ref<HTMLElement>()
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
  if (kind === 'pdf' || kind === 'audio') return
  try {
    if (kind === 'package') {
      const { packagePreview } = await import('./packagePreview')
      content.value = await packagePreview(props.src, ext, signal)
      return
    }
    if (!kind) throw Error()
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
function keydown(event: KeyboardEvent) {
  if (event.key === 'Tab') {
    const panel = surface.value?.closest('[role="dialog"]')
    const controls = panel?.querySelectorAll<HTMLElement>(
      'button:not(:disabled), audio, [tabindex="0"]',
    )
    if (!controls?.length) return
    const first = controls[0]!
    const last = controls[controls.length - 1]!
    if (
      document.activeElement === surface.value ||
      document.activeElement === (event.shiftKey ? first : last)
    ) {
      event.preventDefault()
      ;(event.shiftKey ? last : first).focus()
    }
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('close')
  }
}
onMounted(() => {
  surface.value?.focus({ preventScroll: true })
  window.addEventListener('keydown', keydown, true)
  void load()
})
onBeforeUnmount(() => {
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
.preview-tag {
  flex: none;
  margin-left: auto;
  padding: 4px 8px;
  font-size: 12px;
  color: #555;
  background: #f5f5f7;
  border-radius: 5px;
}
.document-preview {
  height: 100%;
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
