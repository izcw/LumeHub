<template>
  <Teleport v-if="panel && !readOnly" :to="panel">
    <div class="resource-controls" v-if="selected">
      <div class="tool-metric">
        <span>当前页</span><strong>{{ index + 1 }} / {{ pages.length }}</strong>
      </div>
      <div class="tool-actions">
        <Button type="info" @click="rotate(-90)">向左旋转</Button>
        <Button type="info" @click="rotate(90)">向右旋转</Button>
      </div>
      <div class="tool-actions">
        <Button type="info" :disabled="!index" @click="move(-1)">前移</Button>
        <Button type="info" :disabled="index >= pages.length - 1" @click="move(1)">后移</Button>
        <Button type="info" :disabled="pages.length === 1" @click="remove">移除此页</Button>
      </div>
      <div><Button type="info" :disabled="!dirty" @click="reset">复原所有页面</Button></div>
      <p class="tool-note">调整页序、方向或移除页面后，保存为 PDF 编辑版。原文件保留。</p>
    </div>
    <p v-else class="tool-note">{{ error || '正在读取页面…' }}</p>
  </Teleport>
  <div class="tool-surface pdf-tool">
    <div v-if="selected" class="tool-bar">
      <div class="tool-actions">
        <button type="button" :disabled="index <= 0" @click="index--">上一页</button>
        <span>{{ index + 1 }} / {{ pages.length }}</span>
        <button type="button" :disabled="index + 1 >= pages.length" @click="index++">下一页</button>
      </div>
      <button v-if="!readOnly && !active" type="button" @click="emit('select', true)">整理页面</button>
      <span v-else-if="!readOnly" class="tool-muted">原第 {{ selected.id }} 页</span>
    </div>
    <div ref="stage" class="pdf-stage" :aria-busy="busy">
      <canvas v-show="selected && !error" ref="canvas" aria-label="PDF 页面预览" />
      <div v-if="error || !selected" class="tool-state" role="status">
        {{ error || '正在载入 PDF…' }}
        <Button v-if="error" type="info" @click="selected ? draw() : load()">重试</Button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { PDFDocumentLoadingTask, PDFDocumentProxy, RenderTask } from 'pdfjs-dist'
import workerUrl from 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'
import Button from '@/components/shared-ui/Button.vue'


const props = defineProps<{ payload: { fullSrc: string }; panel?: HTMLElement; active?: boolean; readOnly?: boolean }>()
const emit = defineEmits<{ select: [active: boolean] }>()
const stage = ref<HTMLElement>()
const canvas = ref<HTMLCanvasElement>()
const index = ref(0)
const pages = ref<{ id: number; angle: number }[]>([])
const selected = computed(() => pages.value[index.value])
const error = ref('')
const busy = ref(false)
const dirty = computed(
  () =>
    pages.value.length > 0 &&
    (pages.value.length !== pdf?.numPages ||
      pages.value.some((p, i) => p.id !== i + 1 || p.angle !== 0)),
)
let pdf: PDFDocumentProxy | undefined
let loading: PDFDocumentLoadingTask | undefined
let rendering: RenderTask | undefined
let observer: ResizeObserver | undefined
let sequence = 0
let unmounted = false
let frame = 0

function rotate(angle: number) {
  if (selected.value) selected.value.angle = (selected.value.angle + angle + 360) % 360
}
function move(step: number) {
  const next = index.value + step
  if (next < 0 || next >= pages.value.length) return
  const [it] = pages.value.splice(index.value, 1)
  if (it) pages.value.splice(next, 0, it)
  index.value = next
}
function remove() {
  if (pages.value.length < 2) return
  pages.value.splice(index.value, 1)
  index.value = Math.min(index.value, pages.value.length - 1)
}
function reset() {
  index.value = 0
  pages.value = Array.from({ length: pdf?.numPages ?? 0 }, (_, i) => ({ id: i + 1, angle: 0 }))
}
async function draw() {
  const current = selected.value
  const surface = stage.value
  const target = canvas.value
  if (!pdf || !current || !surface || !target || unmounted) return
  const seq = ++sequence
  rendering?.cancel()
  busy.value = true
  error.value = ''
  try {
    const page = await pdf.getPage(current.id)
    if (seq !== sequence) return
    const rotation = (page.rotate + current.angle) % 360
    const view = page.getViewport({ scale: 1, rotation })
    const scale = Math.min(
      (surface.clientWidth - 24) / view.width,
      (surface.clientHeight - 24) / view.height,
    )
    if (scale <= 0) return
    const viewport = page.getViewport({
      scale: scale * Math.min(window.devicePixelRatio || 1, 2),
      rotation,
    })
    target.width = Math.round(viewport.width)
    target.height = Math.round(viewport.height)
    target.style.width = Math.round(scale * view.width) + 'px'
    target.style.height = Math.round(scale * view.height) + 'px'
    rendering = page.render({ canvas: target, viewport })
    await rendering.promise
    page.cleanup()
  } catch {
    if (seq === sequence) error.value = '此页无法预览，请下载原文件查看'
  } finally {
    if (seq === sequence) busy.value = false
  }
}
function scheduleDraw() {
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(draw)
}
async function load() {
  error.value = ''
  try {
    await loading?.destroy()
    const lib = await import('pdfjs-dist/legacy/build/pdf.mjs')
    if (unmounted) return
    lib.GlobalWorkerOptions.workerSrc = workerUrl
    loading = lib.getDocument({
      url: props.payload.fullSrc,
      disableAutoFetch: true,
      disableStream: true,
      useSystemFonts: true,
    })
    pdf = await loading.promise
    if (unmounted) return
    reset()
    await nextTick()
    scheduleDraw()
  } catch (e) {
    if (unmounted) return
    error.value =
      e instanceof Error && e.name === 'PasswordException'
        ? '受密码保护的 PDF 请下载后查看'
        : '无法打开 PDF，请检查文件或访问权限'
  }
}
async function build() {
  if (!pdf || !pages.value.length) throw new Error('PDF 尚未准备好')
  const [{ PDFDocument, degrees }, bytes] = await Promise.all([import('pdf-lib'), pdf.getData()])
  const doc = await PDFDocument.load(bytes)
  const source = doc.getPages()
  for (let i = source.length - 1; i >= 0; i--) doc.removePage(i)
  for (const p of pages.value) {
    const page = source[p.id - 1]!
    page.setRotation(degrees((page.getRotation().angle + p.angle) % 360))
    doc.addPage(page)
  }
  const result = await doc.save()
  return { file: new File([new Uint8Array(result)], 'edited.pdf', { type: 'application/pdf' }) }
}
watch(() => [selected.value?.id, selected.value?.angle], scheduleDraw)
onMounted(() => {
  observer = new ResizeObserver(scheduleDraw)
  if (stage.value) observer.observe(stage.value)
  void load()
})
onBeforeUnmount(() => {
  unmounted = true
  sequence++
  observer?.disconnect()
  cancelAnimationFrame(frame)
  rendering?.cancel()
  void loading?.destroy()
})
defineExpose({ dirty, build })
</script>

<style scoped>
.pdf-stage {
  display: grid;
  position: relative;
  place-items: center;
  flex: 1;
  overflow: hidden;
  min-height: 0;
  background: #eaeaec;
}
.pdf-stage canvas {
  display: block;
  box-shadow: 0 3px 12px rgb(0 0 0 / 12%);
}
</style>
