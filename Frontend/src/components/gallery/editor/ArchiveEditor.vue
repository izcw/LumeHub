<template>
  <Teleport :to="panel">
    <div v-if="!error && !loading" class="resource-controls">
      <div class="tool-metric">
        <span>包内文件</span><strong>{{ kept }} 个</strong>
      </div>
      <div class="tool-metric">
        <span>解压后大小</span><strong>{{ formatFileSize(totalSize) }}</strong>
      </div>
      <input ref="picker" type="file" hidden multiple @change="onPick" />
      <div class="tool-actions">
        <Button type="info" :icon-src="iconAdd" @click="picker?.click()">添加文件</Button>
        <Button type="info" :disabled="!dirty" @click="reset">复原</Button>
      </div>
      <p v-if="dirty" class="tool-note">
        新增 {{ added.length }} 个，改名 {{ renamed }} 个，移除 {{ removed }} 个
      </p>
      <p v-if="problem" class="archive-error" role="alert">{{ problem }}</p>
      <p class="tool-note">
        文件名可包含文件夹路径，例如 images/cover.jpg。保存为新的 ZIP 编辑版，原包保留。
      </p>
    </div>
    <p v-else class="tool-note">{{ error || '正在读取目录…' }}</p>
  </Teleport>
  <div
    class="tool-surface archive"
    @dragenter.stop.prevent
    @dragover.stop.prevent
    @drop.stop.prevent="drop"
  >
    <div v-if="loading || error" class="tool-state" role="status">
      {{ error || '正在读取目录…' }}
      <Button v-if="error" type="info" @click="load">重试</Button>
    </div>
    <template v-else>
      <div class="tool-bar">
        <Input v-model="query" placeholder="搜索包内文件" />
        <button v-if="!active" type="button" @click="emit('select', true)">管理文件</button>
        <span v-else class="tool-muted">{{ filtered.length }} 项</span>
      </div>
      <div ref="scroller" class="archive-list">
        <div v-if="!filtered.length" class="tool-state">
          {{ query ? '未找到匹配的文件' : '压缩包为空' }}
        </div>
        <div
          v-for="row in visible"
          :key="row.index"
          class="archive-row"
          :class="{ removed: row.removed }"
        >
          <img :src="iconFile" alt="" width="19" height="19" />
          <div class="archive-file">
            <input
              v-if="editing === row.index && active"
              v-model="row.name"
              aria-label="包内文件名"
              class="archive-name"
              @keydown.enter.prevent="finish"
              @keydown.esc.stop="cancelName(row)"
              @blur="finish"
            />
            <strong v-else :title="row.name">{{ row.name || '请输入文件名' }}</strong>
            <small
              >{{ formatFileSize(row.size) }}<span v-if="row.file"> · 新增</span
              ><span v-else-if="row.name !== row.source"> · 已改名</span></small
            >
          </div>
          <div class="archive-buttons" v-if="active">
            <button v-if="!row.removed" type="button" @click="startRename(row)">改名</button>
            <button type="button" @click="toggleFile(row)">
              {{ row.removed ? '恢复' : '移除' }}
            </button>
          </div>
        </div>
      </div>
      <div v-if="pageCount > 1" class="tool-bar">
        <button type="button" :disabled="page === 1" @click="page--">上一页</button>
        <span>{{ page }} / {{ pageCount }}</span>
        <button type="button" :disabled="page === pageCount" @click="page++">下一页</button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { fetchResourceEditorInfo, type ArchiveEntry, type ResourceEdit } from '@/api/gallery'
import Button from '@/components/shared-ui/Button.vue'
import Input from '@/components/shared-ui/Input.vue'
import iconFile from '@/assets/icon/File.svg?url'
import iconAdd from '@/assets/icon/add.svg?url'
import { formatFileSize } from '@/utils/formatFileSize'
import { editError, type ToolProps } from './resourceTools'

const props = defineProps<ToolProps>()
const emit = defineEmits<{ select: [active: boolean] }>()
interface Row extends ArchiveEntry {
  source: string
  removed: boolean
  file?: File
}
const rows = ref<Row[]>([])
const error = ref('')
const loading = ref(true)
const picker = ref<HTMLInputElement>()
const scroller = ref<HTMLElement>()
const editing = ref<number>()
const query = ref('')
const page = ref(1)
let before = ''
let nextIndex = -1
const pageSize = 60
const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q
    ? rows.value.filter((row) => row.index === editing.value || row.name.toLowerCase().includes(q))
    : rows.value
})
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)))
const visible = computed(() =>
  filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize),
)
const added = computed(() => rows.value.filter((row) => row.file))
const removed = computed(() => rows.value.filter((row) => row.removed).length)
const renamed = computed(
  () => rows.value.filter((row) => !row.file && !row.removed && row.name !== row.source).length,
)
const dirty = computed(() => added.value.length + removed.value + renamed.value > 0)
const kept = computed(() => rows.value.length - removed.value)
const totalSize = computed(() => rows.value.reduce((sum, r) => (r.removed ? sum : sum + r.size), 0))
const problem = computed(() => {
  if (!dirty.value) return ''
  if (!kept.value) return '请至少保留一个文件'
  const names = new Set<string>()
  const directories = new Set<string>()
  for (const row of rows.value) {
    if (row.removed) continue
    const name = row.name.toLowerCase()
    if (
      !name.trim() ||
      /[\\:\u0000-\u001f]/.test(name) ||
      name.split('/').some((p) => !p || p === '.' || p === '..')
    )
      return '请检查文件名和路径'
    if (names.has(name)) return '存在重名文件，请先改名'
    if (directories.has(name)) return '文件与文件夹同名，请先改名'
    for (let pos = name.indexOf('/'); pos !== -1; pos = name.indexOf('/', pos + 1)) {
      const folder = name.slice(0, pos)
      if (names.has(folder)) return '文件与文件夹同名，请先改名'
      directories.add(folder)
    }
    names.add(name)
  }
  return ''
})
let request: AbortController | undefined
async function load() {
  request?.abort()
  const c = (request = new AbortController())
  loading.value = true
  error.value = ''
  try {
    const info = await fetchResourceEditorInfo(props.payload, c.signal)
    if (!c.signal.aborted)
      rows.value = (info.entries ?? []).map((e) => ({ ...e, source: e.name, removed: false }))
  } catch (e) {
    if (!c.signal.aborted)
      error.value = editError(e, '无法读取此 ZIP，文件可能已加密、损坏或包含不支持的路径')
  } finally {
    if (!c.signal.aborted) loading.value = false
  }
}
function finish() {
  editing.value = undefined
}
async function startRename(row: Row) {
  editing.value = row.index
  before = row.name
  await nextTick()
  scroller.value?.querySelector<HTMLInputElement>('.archive-name')?.select()
}
function cancelName(row: Row) {
  row.name = before
  finish()
}
function toggleFile(row: Row) {
  if (row.file) rows.value = rows.value.filter((r) => r.index !== row.index)
  else row.removed = !row.removed
}
function add(files: FileList) {
  if (!files.length || loading.value || error.value) return
  emit('select', true)
  query.value = ''
  page.value = 1
  rows.value.unshift(
    ...Array.from(files, (file) => ({
      name: file.name,
      source: file.name,
      size: file.size,
      file,
      removed: false,
      index: nextIndex--,
    })),
  )
  scroller.value?.scrollTo(0, 0)
}
function drop(e: DragEvent) {
  if (e.dataTransfer) add(e.dataTransfer.files)
}
function onPick(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files) add(input.files)
  input.value = ''
}
function reset() {
  finish()
  query.value = ''
  rows.value = rows.value
    .filter((r) => !r.file)
    .map((r) => ({ ...r, removed: false, name: r.source }))
}
function build(): ResourceEdit {
  if (problem.value) throw new Error(problem.value)
  const changes: Record<number, string> = {}
  for (const r of rows.value)
    if (!r.file && (r.removed || r.name !== r.source)) changes[r.index] = r.removed ? '' : r.name
  return {
    archive: { changes, add: added.value.map((r) => r.name) },
    additions: added.value.map((r) => r.file!),
  }
}
watch(pageCount, (n) => {
  if (page.value > n) page.value = n
})
watch(query, () => {
  page.value = 1
})
watch([page, query], () => scroller.value?.scrollTo(0, 0))
onMounted(load)
onBeforeUnmount(() => request?.abort())
defineExpose({ dirty, build, blocked: computed(() => !!problem.value) })
</script>

<style scoped lang="scss">
.archive-error {
  font-size: 12px;
  color: #ac2922;
  margin: 0;
}
.archive .tool-bar :deep(.ui-input-wrap) {
  width: min(60%, 340px);
}
.archive-list {
  margin: 12px;
  background: white;
  border-radius: 8px;
  min-height: 0;
  overflow: auto;
  padding: 0 14px;
  overscroll-behavior: contain;
}
.archive-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 13px 4px;
  & + & {
    border-top: 1px solid #eee;
  }
  > img {
    opacity: 0.55;
    flex: none;
  }
  &.removed strong {
    text-decoration: line-through;
    color: #999;
  }
}
.archive-file {
  min-width: 0;
  flex: 1;
  display: grid;
  gap: 4px;
  strong {
    font-size: 13px;
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  small {
    color: #767676;
    font-size: 11px;
  }
  input {
    min-width: 0;
    width: 100%;
    border: 1px solid #ccc;
    border-radius: 5px;
    padding: 6px;
    font-size: 14px;
  }
}
.archive-buttons {
  display: flex;
  flex-shrink: 0;
  button {
    background: transparent;
    border: 0;
    color: #444;
    font-size: 12px;
    cursor: pointer;
    padding: 10px;
    border-radius: 5px;
    &:hover {
      background: #f4f4f4;
    }
  }
}
@media (max-width: 960px) {
  .archive-list {
    margin: 0;
    padding: 0 10px;
    border-radius: 0;
  }
  .archive-row {
    padding: 8px 0;
    gap: 6px;
  }
  .archive-file input {
    font-size: 16px;
  }
}
</style>
