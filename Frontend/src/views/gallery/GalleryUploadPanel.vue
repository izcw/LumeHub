<template>
  <div v-if="siteFileDragActive && visible" class="site-upload-drop-mask" aria-hidden="true">
    <div>
      <img src="@/assets/icon/upload.svg" alt="" width="24" height="24" />
      松开鼠标，上传到当前画廊
    </div>
  </div>
  <section v-if="visible" class="upload-float-panel" :class="{ 'is-collapsed': collapsed, 'is-dragging': dragging }"
    :style="panelStyle" aria-label="文件上传">
    <button v-if="collapsed" type="button" class="upload-float-panel__bubble" aria-label="展开上传面板"
      @pointerdown="$emit('panel-drag-start', $event)" @click="$emit('bubble-click', $event)">
      <img src="@/assets/icon/upload.svg" alt="" width="20" height="20" draggable="false" />
      <span v-if="summary.pending || summary.errors" class="upload-count" :class="{ warning: summary.errors }">
        {{ summary.pending || summary.errors }}
      </span>
    </button>
    <template v-else>
      <div class="upload-header">
        <div class="upload-drag" @pointerdown="$emit('panel-drag-start', $event)">
          <img src="@/assets/icon/drag.svg" alt="" width="14" height="14" />
          <strong>{{ tasks.length ? '上传任务' : '上传文件' }}</strong>
          <span v-if="tasks.length">{{ summary.done }} / {{ tasks.length }}</span>
        </div>
        <button class="upload-collapse" type="button" aria-label="缩小上传面板" @click="$emit('toggle-panel')">
          <img :src="reduceIcon" alt="" width="14" height="14" />
        </button>
      </div>
      <div v-if="!tasks.length" class="upload-hint">拖入或选择多个文件<br />同名的图片和 MOV 会合并为实况照片</div>
      <template v-else>
        <div class="upload-controls">
          <button v-if="summary.running" type="button" @click="queue.pause()">全部暂停</button>
          <button v-if="summary.resumable" type="button" @click="queue.resume()">
            {{ summary.errors && !summary.paused ? '重试失败项' : '全部继续' }}
          </button>
          <span v-if="!summary.running && !summary.resumable">{{ summary.label }}</span>
          <button v-if="summary.finished" type="button" class="clear" @click="queue.clearFinished()">清除已结束</button>
        </div>
        <div ref="list" class="upload-float-panel__tasks" @scroll="onScroll">
          <div :style="{ height: tasks.length * rowHeight + 'px', position: 'relative' }">
            <div class="upload-window" :style="{ transform: 'translateY(' + start * rowHeight + 'px)' }">
              <div v-for="task in visibleTasks" :key="task.id" class="upload-float-panel__task" :data-status="task.status">
                <div class="task-line">
                  <span class="task-name" :title="task.name">{{ task.name }}</span>
                  <div class="task-actions">
                    <button v-if="canPause(task)" type="button" @click="queue.pause(task.id)">暂停</button>
                    <button v-if="task.status === 'paused' || task.status === 'error'" type="button" @click="queue.resume(task.id)">
                      {{ task.status === 'error' ? '重试' : '继续上传' }}
                    </button>
                    <button v-if="task.status === 'waiting'" type="button" @click="choose(task.id)">重选文件</button>
                    <button v-if="!['saving', 'success', 'canceled'].includes(task.status)" type="button"
                      @click="queue.cancel(task.id)">取消</button>
                  </div>
                </div>
                <UploadTaskProgress :task="task" />
                <div class="task-time">
                  {{ task.uploadedAt ? '上传时间' : '添加时间' }}
                  <time>{{ formatTime(task.uploadedAt ?? task.queuedAt) }}</time>
                </div>
              </div>
            </div>
          </div>
        </div>
      </template>
      <div class="upload-bottom">
        <button class="upload-float-panel__upload-btn" type="button" @click="choose()">
          <img src="@/assets/icon/upload.svg" alt="" width="17" height="17" />
          {{ tasks.length ? '添加文件' : '选择文件' }}
        </button>
      </div>
      <input ref="input" type="file" hidden multiple @change="onFileSelected" />
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { canPause, useUploadQueue } from '@/stores/uploadQueue'
import UploadTaskProgress from '@/components/gallery/UploadTaskProgress.vue'
import { UPLOAD_TASK_HEIGHT as rowHeight } from './composables/useGalleryUploadPanel'

defineProps<{
  siteFileDragActive: boolean
  visible: boolean
  collapsed: boolean
  dragging: boolean
  panelStyle: Record<string, string | number>
  reduceIcon: string
}>()

const emit = defineEmits<{
  'panel-drag-start': [event: PointerEvent]
  'bubble-click': [event: MouseEvent]
  'toggle-panel': []
  'file-selected': [files: File[], selectedId?: string]
}>()
const queue = useUploadQueue()
const { tasks } = storeToRefs(queue)
const input = ref<HTMLInputElement | null>(null)
const list = ref<HTMLElement | null>(null)
let selectedId: string | undefined

const summary = computed(() => {
  let done = 0, finished = 0, paused = 0, running = 0, errors = 0, waiting = 0, restoring = 0
  for (const task of tasks.value) {
    if (task.status === 'success') done++
    if (task.status === 'success' || task.status === 'canceled') finished++
    if (task.status === 'paused') paused++
    if (task.status === 'error') errors++
    if (task.status === 'waiting') waiting++
    if (task.status === 'restoring') restoring++
    if (canPause(task)) running++
  }
  const pending = tasks.value.length - finished - errors
  return { done, pending, running, errors, paused, finished, resumable: paused + errors,
    label: restoring ? '正在恢复本地文件' : waiting ? '请重选原文件' : pending ? '正在保存' : '上传已结束' }
})

// Only mount rows near the scroll position. The queue itself has no count limit.
const rowSize = rowHeight + 'px'
const formatter = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
})
function formatTime(value?: number) {
  return value && Number.isFinite(new Date(value).getTime()) ? formatter.format(value).replaceAll('/', '-') : '—'
}
const scrollTop = ref(0)
const start = computed(() => Math.max(0, Math.floor(scrollTop.value / rowHeight) - 2))
const visibleTasks = computed(() => tasks.value.slice(start.value, start.value + 10))
function onScroll() { scrollTop.value = list.value?.scrollTop ?? 0 }
watch([list, () => tasks.value.length], () => {
  scrollTop.value = 0
  if (list.value) list.value.scrollTop = 0
})
function choose(id?: string) {
  selectedId = id
  input.value?.click()
}
function onFileSelected(event: Event) {
  const target = event.target as HTMLInputElement
  const files = Array.from(target.files ?? [])
  target.value = ''
  emit('file-selected', files, selectedId)
  selectedId = undefined
}
</script>

<style scoped lang="scss">
.site-upload-drop-mask {
  position: fixed; inset: 0; z-index: 2190; display: grid; place-items: center;
  background: rgb(0 0 0 / 12%); pointer-events: none;
  div {
    display: flex; align-items: center; gap: 12px; padding: 24px; border-radius: 12px;
    background: white; font-size: 14px; font-weight: 600; box-shadow: 0 8px 30px #0002;
  }
}
.upload-float-panel {
  // WebKit can dispatch resize before the visual viewport has its final
  // dimensions. The box and both drag offsets must still fit at that instant.
  --vw: 100vw;
  --vh: 100vh;
  @supports (height: 100dvh) {
    --vw: 100dvw;
    --vh: 100dvh;
  }
  --start: max(16px, env(safe-area-inset-left, 0px));
  --end: max(16px, env(safe-area-inset-right, 0px));
  --top: max(16px, env(safe-area-inset-top, 0px));
  --bottom: max(16px, env(safe-area-inset-bottom, 0px));
  --w: min(var(--panel-width), var(--vw) - var(--start) - var(--end));
  --h: min(var(--panel-height), var(--vh) - var(--top) - var(--bottom));
  width: var(--w);
  height: var(--h);
  right: clamp(var(--end), var(--panel-right), var(--vw) - var(--start) - var(--w));
  bottom: clamp(var(--bottom), var(--panel-bottom), var(--vh) - var(--top) - var(--h));
  position: fixed; z-index: 999; display: flex; flex-direction: column; box-sizing: border-box;
  background: white; border: 1px solid #e5e5e8; border-radius: 14px; color: #161618;
  box-shadow: 0 12px 44px rgb(0 0 0 / 12%), 0 2px 9px rgb(0 0 0 / 5%);
  user-select: none; font-size: 13px; line-height: 1.4;
  button {
    appearance: none; cursor: pointer; border: 0; background: transparent;
    font: inherit; color: inherit; padding: 0; border-radius: 6px;
    &:focus-visible { outline: 2px solid #5378eb; outline-offset: 2px; }
  }
  &.is-collapsed { border-radius: 50%; box-shadow: 0 4px 20px #4465d12b; border-color: #c7d1f5; }
  &.is-dragging { cursor: grabbing; }
  .upload-float-panel__bubble {
    width: 100%; height: 100%; display: grid; place-items: center;
    cursor: grab; touch-action: none; border-radius: 50%;
    > * { pointer-events: none; }
  }
}
.upload-count {
  position: absolute; right: -6px; top: -6px; min-width: 19px; padding: 0 5px; box-sizing: border-box;
  font: 600 11px/19px system-ui; background: #121214; color: white; border-radius: 12px;
  &.warning { background: #ae3226; }
}
.upload-header, .upload-drag, .upload-controls, .task-actions, .task-line { display: flex; align-items: center; }
.upload-header { flex: none; height: 44px; padding: 0 10px 0 16px; }
.upload-drag {
  flex: 1; gap: 8px; cursor: grab; touch-action: none; height: 100%;
  img { pointer-events: none; opacity: .54; }
  strong { font-size: 15px; }
  span { color: #777; font-variant-numeric: tabular-nums; font-size: 12px; }
}
.upload-collapse { width: 32px; height: 32px; display: grid; place-items: center; }
.upload-controls {
  flex: none; height: 36px; font-size: 12px; gap: 12px; color: #68686c; padding: 0 16px;
  button { height: 100%; }
  .clear { margin-left: auto; }
}
.upload-hint { flex: 1; text-align: center; font-size: 12px; color: #68686c; line-height: 1.75; align-content: center; }
.upload-float-panel__tasks { flex: 1; min-height: 0; overflow: auto; overscroll-behavior: contain; border-block: 1px solid #eee; }
.upload-window { position: absolute; inset: 0 0 auto; }
.upload-float-panel__task {
  padding: 6px 16px; height: v-bind(rowSize); box-sizing: border-box; border-bottom: 1px solid #f2f2f3;
  &[data-status='error'] { color: #ac3125; }
  &[data-status='canceled'] { opacity: .56; }
}
.task-line { justify-content: space-between; gap: 8px; height: 31px; }
.task-time {
  display: flex; gap: 6px; font-size: 11px; color: #75757b; line-height: 16px;
  font-variant-numeric: tabular-nums;
}
.task-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.task-name { font-weight: 500; }
.task-actions { gap: 4px; font-size: 12px; button { padding: 6px; min-height: 30px; } }
.upload-bottom { padding: 12px 16px 14px; }
.upload-float-panel .upload-float-panel__upload-btn {
  width: 100%; display: flex; align-items: center; justify-content: center; gap: 8px; height: 38px;
  color: #fff; background: #111; font-size: 13px; font-weight: 500;
  img { filter: brightness(0) invert(1); }
  &:hover { background: #333; }
}
@media (hover: hover) {
  .task-actions button:hover, .upload-collapse:hover { background: #f1f1f3; }
  .upload-controls button:hover { color: #000; }
}
@media (max-width: 600px) {
  .upload-float-panel__task { padding-inline: 12px; }
  .upload-controls { gap: 8px; padding-inline: 12px; }
  .task-actions button { min-height: 34px; }
}
</style>
