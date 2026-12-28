<template>
  <Teleport :to="panel">
    <div class="resource-controls">
      <div v-if="duration" class="tool-metric">
        <span>选中时长</span><strong>{{ time(end - start) }} / {{ time(duration) }}</strong>
      </div>
      <template v-if="available">
        <div class="time-entry">
          <div v-for="key in endpoints" :key="key">
            <label>
              <span>{{ key === 'start' ? '开始' : '结束' }}（秒）</span>
              <input
                type="number"
                :value="timeDraft[key] ?? (key === 'start' ? start : end)"
                :max="duration"
                min="0"
                step="0.01"
                inputmode="decimal"
                @input="draftTime(key, $event)"
                @blur="finishTime(key, $event)"
                @keydown.enter.prevent="($event.target as HTMLInputElement).blur()"
              />
            </label>
            <button type="button" @click="setPoint(key, player?.currentTime ?? 0)">
              {{ key === 'start' ? '设当前为起点' : '设当前为终点' }}
            </button>
          </div>
        </div>
        <div class="tool-actions">
          <Button type="info" @click="playSelection">{{
            playingSelection ? '暂停片段' : '播放片段'
          }}</Button>
          <Button type="info" :disabled="!trimmed && !mute" @click="reset">复原</Button>
        </div>
        <Checkbox v-if="video" v-model="mute">移除音轨</Checkbox>
        <p class="tool-note">剪辑后保存为 {{ output.toUpperCase() }} 编辑版，原文件保留。</p>
        <p v-if="playbackError" role="alert" class="tool-note">{{ playbackError }}</p>
      </template>
      <p v-else class="tool-note">{{ message || '正在准备剪辑工具…' }}</p>
      <div v-if="video && !broken" class="cover">
        <span>视频封面</span>
        <div v-if="coverUrl" class="cover-preview">
          <img :src="coverUrl" alt="待保存的封面" />
          <button type="button" @click="setCover()">移除</button>
        </div>
        <Button type="info" :disabled="!duration || capturing" @click="capture"
          >将当前帧设为封面</Button
        >
        <p v-if="captureError" role="alert" class="tool-note">{{ captureError }}</p>
      </div>
    </div>
  </Teleport>
  <div class="tool-surface">
    <div class="tool-bar">
      <span
        >{{ video ? '视频' : '音频' }}
        <span class="tool-muted">{{
          dimensions || resourceFormat(payload).toUpperCase()
        }}</span></span
      >
      <button v-if="!active" type="button" @click="emit('select', true)">剪辑</button>
      <span v-else class="time-value">{{ time(current) }}</span>
    </div>
    <div class="playback" :class="{ 'is-video': video && !broken }">
      <div v-if="broken" class="tool-state" role="status">
        当前浏览器无法播放此格式，可下载查看或在「文件」中替换
      </div>
      <template v-else>
        <div v-if="!video" class="audio-title">
          <img :src="audioIcon" alt="" />
          <strong>{{ payload.title || payload.linkName }}</strong>
        </div>
        <component
          :is="video ? 'video' : 'audio'"
          ref="player"
          :src="payload.fullSrc"
          :poster="
            video && payload.thumbSrc && payload.thumbSrc !== payload.fullSrc
              ? payload.thumbSrc
              : undefined
          "
          controls
          playsinline
          preload="metadata"
          :muted="mute"
          @loadedmetadata="metadata"
          @durationchange="metadata"
          @timeupdate="syncTime"
          @error="broken = true"
          @playing="playbackError = ''"
          @pause="player?.paused && onPause()"
        />
      </template>
    </div>
    <div v-if="active && available" class="timeline">
      <div class="time-value">
        {{ time(start) }} <span>{{ time(end) }}</span>
      </div>
      <div class="range">
        <div class="track"></div>
        <div
          class="segment"
          :style="{
            left: (start / duration) * 100 + '%',
            width: ((end - start) / duration) * 100 + '%',
          }"
        ></div>
        <i :style="{ left: Math.min(100, (current / duration) * 100) + '%' }"></i>
        <input
          v-for="key in endpoints"
          :key="key"
          type="range"
          min="0"
          :max="duration"
          step="0.01"
          :aria-label="key === 'start' ? '剪辑起点' : '剪辑终点'"
          :value="key === 'start' ? start : end"
          :class="key"
          @input="updateTime(key, $event)"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import Button from '@/components/shared-ui/Button.vue'
import Checkbox from '@/components/shared-ui/Checkbox.vue'
import audioIcon from '@/assets/icon/Audio.svg?url'
import { fetchResourceEditorInfo, type ResourceEdit } from '@/api/gallery'
import { editError, resourceFormat, type ToolProps } from './resourceTools'
import { galleryMediaKindFromUrl } from '@/utils/galleryMedia'
const props = defineProps<ToolProps>()
const emit = defineEmits<{ select: [active: boolean] }>()
const video =
  (props.payload.mediaKind || galleryMediaKindFromUrl(props.payload.fullSrc)) === 'video'
const request = new AbortController()
const player = ref<HTMLMediaElement>()
const broken = ref(false)
const dimensions = ref('')
const output = ref('')
const status = ref('')
const playbackError = ref('')
const duration = ref(0)
const start = ref(0)
const end = ref(0)
const current = ref(0)
const mute = ref(false)
const cover = shallowRef<Blob>()
const coverUrl = ref('')
const capturing = ref(false)
const captureError = ref('')
const playingSelection = ref(false)
const endpoints = ['start', 'end'] as const
type Endpoint = (typeof endpoints)[number]
const timeDraft = ref<Partial<Record<Endpoint, string>>>({})
let raf = 0
const available = computed(() => !!output.value && duration.value > 0 && !broken.value)
const message = computed(() => {
  if (broken.value) return '无法解码此文件，仍可修改基本信息或替换文件'
  if (output.value && !duration.value) return '正在读取时长，若等待较久请轻触播放器开始播放。'
  return status.value
})
const trimmed = computed(() => start.value > 0 || end.value < duration.value)
const dirty = computed(() => trimmed.value || mute.value || !!cover.value)
const round = (seconds: number) => Math.round(seconds * 100) / 100
function time(seconds: number) {
  const centis = Math.round(Math.max(0, seconds) * 100)
  const pad = (v: number) => String(v).padStart(2, '0')
  return (
    pad(Math.floor(centis / 6000)) +
    ':' +
    pad(Math.floor(centis / 100) % 60) +
    '.' +
    pad(centis % 100)
  )
}
function metadata() {
  const el = player.value
  if (!el || !Number.isFinite(el.duration) || el.duration <= 0) return
  const followingEnd = end.value === duration.value
  duration.value = round(el.duration)
  if (followingEnd || end.value > duration.value) end.value = duration.value
  if (el instanceof HTMLVideoElement && el.videoWidth)
    dimensions.value = el.videoWidth + ' × ' + el.videoHeight
}
function syncTime() {
  const el = player.value
  if (!el) return
  current.value = el.currentTime
  if (playingSelection.value && current.value >= end.value) {
    el.pause()
    el.currentTime = end.value
    onPause()
  }
}
function onPause() {
  playingSelection.value = false
  cancelAnimationFrame(raf)
}
// A timeupdate event can re-render the player while the user is typing.
function draftTime(key: Endpoint, e: Event) {
  const input = e.target as HTMLInputElement
  timeDraft.value[key] = input.value
  if (Number.isFinite(input.valueAsNumber)) setPoint(key, input.valueAsNumber)
}
function finishTime(key: Endpoint, e: Event) {
  delete timeDraft.value[key]
  updateTime(key, e)
}
function updateTime(key: Endpoint, e: Event) {
  const target = e.target as HTMLInputElement
  if (Number.isFinite(target.valueAsNumber)) setPoint(key, target.valueAsNumber)
  target.value = String(key === 'start' ? start.value : end.value)
}
function setPoint(key: Endpoint, value: number) {
  const el = player.value
  if (!el) return
  el.pause()
  onPause()
  const span = Math.min(0.05, duration.value)
  if (key === 'start') {
    start.value = round(Math.max(0, Math.min(value, end.value - span)))
    el.currentTime = start.value
  } else {
    end.value = round(Math.min(duration.value, Math.max(start.value + span, value)))
    el.currentTime = end.value
  }
}
function reset() {
  start.value = 0
  end.value = duration.value
  mute.value = false
  if (player.value) {
    player.value.pause()
    player.value.currentTime = 0
  }
}
async function playSelection() {
  const el = player.value
  if (!el) return
  if (playingSelection.value) {
    el.pause()
    onPause()
    return
  }
  el.currentTime = start.value
  playingSelection.value = true
  try {
    await el.play()
    if (request.signal.aborted || el.paused || !playingSelection.value) return
    cancelAnimationFrame(raf)
    const tick = () => {
      syncTime()
      if (playingSelection.value) raf = requestAnimationFrame(tick)
    }
    tick()
  } catch (e) {
    onPause()
    if (!request.signal.aborted && !(e instanceof DOMException && e.name === 'AbortError')) {
      playbackError.value = '播放失败，请使用播放器重试'
      if (el.error) broken.value = true
    }
  }
}
function setCover(blob?: Blob) {
  if (coverUrl.value) URL.revokeObjectURL(coverUrl.value)
  cover.value = blob
  coverUrl.value = blob ? URL.createObjectURL(blob) : ''
}
async function capture() {
  const el = player.value
  if (!(el instanceof HTMLVideoElement)) return
  el.pause()
  capturing.value = true
  captureError.value = ''
  try {
    if (el.readyState < 2 || el.seeking) {
      await new Promise<void>((resolve, reject) => {
        const timer = window.setTimeout(reject, 6000)
        el.addEventListener(
          el.seeking ? 'seeked' : 'loadeddata',
          () => {
            clearTimeout(timer)
            resolve()
          },
          { once: true, signal: request.signal },
        )
        el.currentTime = el.currentTime
      })
    }
    const canvas = document.createElement('canvas')
    const scale = Math.min(1, 1280 / Math.max(el.videoWidth, el.videoHeight))
    canvas.width = Math.round(el.videoWidth * scale)
    canvas.height = Math.round(el.videoHeight * scale)
    canvas.getContext('2d')!.drawImage(el, 0, 0, canvas.width, canvas.height)
    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, 'image/jpeg', 0.92),
    )
    if (!blob) throw new Error()
    if (!request.signal.aborted) setCover(blob)
  } catch {
    captureError.value = '截帧失败，请播放视频后再试'
  } finally {
    capturing.value = false
  }
}
function build(): ResourceEdit {
  const edit: ResourceEdit = { poster: cover.value }
  if (trimmed.value || mute.value) {
    if (!available.value || start.value >= end.value) throw new Error('请重新选择有效的剪辑范围')
    edit.clip = { start: start.value, end: end.value, mute: mute.value }
  }
  return edit
}
onMounted(async () => {
  metadata()
  try {
    const info = await fetchResourceEditorInfo(props.payload, request.signal)
    output.value = info.mediaOutput ?? ''
    if (!output.value) status.value = info.mediaUnsupported
      ? '当前格式暂不支持剪辑'
      : '服务器无法运行 FFmpeg，请检查安装路径和执行权限'
  } catch (e) {
    if (!request.signal.aborted) status.value = editError(e, '暂时无法加载剪辑工具')
  }
})
onBeforeUnmount(() => {
  request.abort()
  onPause()
  setCover()
  const el = player.value
  if (el) {
    el.pause()
    el.removeAttribute('src')
    el.load()
  }
})
defineExpose({ dirty, build, blocked: capturing })
</script>

<style scoped lang="scss">
.playback {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  gap: clamp(10px, 3vh, 32px);
  &.is-video {
    background: #18181a;
  }
}
video {
  width: 100%;
  height: 100%;
  object-fit: contain;
  min-height: 0;
}
audio {
  width: min(88%, 500px);
  flex: none;
}
.audio-title {
  min-height: 0;
  max-width: 82%;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
  img {
    min-height: 0;
    width: clamp(50px, 10vw, 100px);
    opacity: 0.72;
  }
  strong {
    max-width: 100%;
    white-space: nowrap;
    text-overflow: ellipsis;
    overflow: hidden;
    font-size: 17px;
  }
}
.time-entry {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.time-entry label,
.cover {
  display: grid;
  gap: 8px;
  font-size: 12px;
  font-weight: 600;
}
.time-entry input {
  width: 100%;
  min-width: 0;
  border: 1px solid #d8d8d8;
  background: #fff;
  border-radius: 6px;
  padding: 9px 10px;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.time-entry button,
.cover-preview button {
  padding: 8px 0;
  font-size: 12px;
  color: #555;
  background: transparent;
  border: 0;
  cursor: pointer;
  &:hover {
    color: #000;
    text-decoration: underline;
  }
}
.cover {
  border-top: 1px solid #eee;
  padding-top: 16px;
  gap: 12px;
}
.cover-preview {
  display: flex;
  align-items: center;
  gap: 12px;
}
.cover-preview img {
  width: 112px;
  max-height: 100px;
  object-fit: contain;
  background: #eee;
  border-radius: 5px;
}
.timeline {
  flex: none;
  padding: 12px 20px;
  background: white;
  border-top: 1px solid #eee;
}
.time-value {
  display: flex;
  justify-content: space-between;
  font:
    12px/1.5 ui-monospace,
    Consolas,
    monospace;
}
.range {
  position: relative;
  height: 36px;
  margin: 0 8px;
  display: flex;
  align-items: center;
  .track,
  .segment {
    position: absolute;
    inset-inline: 0;
    height: 14px;
    border-radius: 3px;
    background: #e8e8ea;
  }
  .segment {
    background: #303032;
  }
  i {
    position: absolute;
    width: 2px;
    background: #95959b;
    height: 23px;
  }
  input {
    appearance: none;
    position: absolute;
    width: calc(100% + 18px);
    left: -9px;
    height: 36px;
    margin: 0;
    pointer-events: none;
    background: transparent;
    &::-webkit-slider-thumb {
      appearance: none;
      width: 18px;
      height: 28px;
      background: #111;
      border: 2px solid white;
      border-radius: 6px;
      cursor: ew-resize;
      pointer-events: auto;
    }
    &::-moz-range-thumb {
      width: 15px;
      height: 24px;
      background: #111;
      border: 2px solid white;
      border-radius: 6px;
      cursor: ew-resize;
      pointer-events: auto;
    }
    &:focus-visible {
      outline: 1px solid #aaa;
    }
  }
}
@media (max-width: 960px) {
  .time-entry input {
    font-size: 16px;
  }
  .timeline {
    padding: 6px 12px;
  }
  .audio-title {
    gap: 6px;
    strong {
      font-size: 14px;
    }
  }
}
</style>
