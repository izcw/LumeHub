<template>
  <Teleport :to="panel">
    <div class="resource-controls">
      <div class="search">
        <Input v-model="term" placeholder="查找原文" @keydown.enter.prevent="search" />
        <Button type="info" @click="search">查找</Button>
        <Button v-if="query" type="info" @click="resetSearch">清除</Button>
      </div>
      <div class="tool-metric">
        <span>已修改</span><strong>{{ changed }} 处</strong>
      </div>
      <div class="tool-actions">
        <Button type="info" :disabled="!dirty" @click="changes = {}">复原全部文字</Button>
      </div>
      <p class="tool-note">{{ hint }}</p>
    </div>
  </Teleport>
  <div class="tool-surface">
    <div class="tool-bar">
      <span
        >{{ format.toUpperCase() }}
        <span class="tool-muted">· {{ query ? '查找结果' : '文字预览' }}</span></span
      >
      <button type="button" @click="emit('select', !active)">
        {{ active ? '预览' : '编辑文字' }}
      </button>
    </div>
    <div v-if="error || loading" class="tool-state" role="status">
      {{ error || '正在读取文字…' }}
      <Button v-if="error" type="info" @click="load">重试</Button>
    </div>
    <div v-else-if="!runs.length" class="tool-state">
      {{ query ? '没有匹配的原文' : '没有可编辑的文字。可在「文件」中下载或替换文档。' }}
    </div>
    <div v-else class="office">
      <div class="office-paper">
        <template v-for="(run, i) in runs" :key="run.id">
          <h4 v-if="i === 0 || runs[i - 1]?.part !== run.part">{{ section(run.part) }}</h4>
          <div v-if="active" class="run" :class="{ changed: run.id in changes }">
            <label class="field" :data-text="changes[run.id] ?? run.text">
              <textarea
                :aria-label="section(run.part) + ' · 第 ' + (i + 1) + ' 段文字'"
                :value="changes[run.id] ?? run.text"
                :rows="1"
                spellcheck="false"
                @input="edit(run, $event)"
              />
            </label>
            <button v-if="run.id in changes" type="button" @click="delete changes[run.id]">
              复原
            </button>
          </div>
          <p v-else>{{ changes[run.id] ?? run.text }}</p>
        </template>
      </div>
    </div>
    <div v-if="history.length || next" class="tool-bar">
      <button type="button" :disabled="!history.length || loading" @click="turn(false)">
        上一组
      </button>
      <span>第 {{ history.length + 1 }} 组</span>
      <button type="button" :disabled="!next || loading" @click="turn(true)">下一组</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import Input from '@/components/shared-ui/Input.vue'
import Button from '@/components/shared-ui/Button.vue'
import { fetchResourceEditorInfo, type OfficeRun, type ResourceEdit } from '@/api/gallery'
import { resourceFormat, editError, type ToolProps } from './resourceTools'

const props = defineProps<ToolProps>()
const emit = defineEmits<{ select: [active: boolean] }>()
const format = resourceFormat(props.payload)
const hint =
  format === 'xlsx'
    ? '可编辑表格文字，公式和数值保持原样。修改共享文本会同步改变引用它的所有单元格。'
    : '按原有格式分段修改文字。页面布局、图片和样式保留在文件中，下载后可查看完整排版。'
const runs = shallowRef<OfficeRun[]>([])
const changes = ref<Record<string, string>>({})
const changed = computed(() => Object.keys(changes.value).length)
const dirty = computed(() => changed.value > 0)
const loading = ref(true)
const error = ref('')
const query = ref('')
const term = ref('')
const cursor = ref('')
const next = ref('')
const history = ref<string[]>([])
let request: AbortController | undefined

function section(part: string) {
  if (part === 'xl/sharedStrings.xml') return '共享文本'
  if (part === 'word/document.xml') return '文档正文'
  return (format === 'pptx' ? '幻灯片 ' : '工作表 ') + (part.match(/(\d+)\.xml$/)?.[1] ?? '')
}
async function load() {
  request?.abort()
  const controller = (request = new AbortController())
  loading.value = true
  error.value = ''
  try {
    const info = await fetchResourceEditorInfo(props.payload, controller.signal, {
      cursor: cursor.value,
      find: query.value,
    })
    if (controller.signal.aborted) return
    if (!info.office) throw new Error('服务未提供文档编辑功能')
    runs.value = info.office.runs
    next.value = info.office.next ?? ''
  } catch (e) {
    if (!controller.signal.aborted)
      error.value = editError(e, '此文档受保护或格式不支持，请下载原件查看')
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
function turn(forward: boolean) {
  if (forward) {
    history.value.push(cursor.value)
    cursor.value = next.value
  } else cursor.value = history.value.pop() ?? ''
  void load()
}
function search() {
  query.value = term.value.trim()
  cursor.value = next.value = ''
  history.value = []
  void load()
}
function resetSearch() {
  term.value = ''
  search()
}
function edit(run: OfficeRun, event: Event) {
  const value = (event.target as HTMLTextAreaElement).value
  if (value === run.text) delete changes.value[run.id]
  else changes.value[run.id] = value
}
function build(): ResourceEdit {
  return { office: { changes: { ...changes.value } } }
}
onMounted(load)
onBeforeUnmount(() => request?.abort())
defineExpose({ dirty, build })
</script>
<style scoped lang="scss">
.search {
  display: flex;
  gap: 8px;
  align-items: center;
  :deep(.ui-input-wrap) {
    min-width: 0;
    flex: 1;
  }
  :deep(button) {
    flex: none;
  }
}
.office {
  min-height: 0;
  flex: 1;
  overflow: auto;
  overscroll-behavior: contain;
  padding: clamp(12px, 3vw, 36px);
}
.office-paper {
  padding: clamp(14px, 3vw, 42px);
  border-radius: 6px;
  box-shadow: 0 2px 12px rgb(0 0 0 / 4%);
  background: white;
  max-width: 860px;
  margin: auto;
  h4 {
    font-size: 13px;
    color: #555;
    padding-bottom: 12px;
    border-bottom: 1px solid #eee;
    margin: 24px 0 12px;
    &:first-child {
      margin-top: 0;
    }
  }
  p {
    line-height: 1.8;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    margin: 0 0 8px;
    font-size: 15px;
  }
}
.run {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 6px;
  button {
    border: none;
    background: #f5f5f6;
    color: #242424;
    border-radius: 5px;
    cursor: pointer;
    flex: none;
    font-size: 12px;
    padding: 8px;
  }
  &.changed .field {
    border-color: #939393;
  }
}
.field {
  display: grid;
  flex: 1;
  min-width: 0;
  border: 1px solid #e8e8ea;
  border-radius: 6px;
  overflow: hidden;
  &:focus-within {
    border-color: #1d1d1f;
  }
  textarea,
  &::after {
    grid-area: 1/1;
    min-width: 0;
    width: 100%;
    font-family: inherit;
    font-size: 14px;
    line-height: 1.6;
    padding: 8px 10px;
    box-sizing: border-box;
    white-space: pre-wrap;
    word-break: break-word;
    overflow-wrap: anywhere;
  }
  textarea {
    resize: none;
    outline: none;
    border: none;
    color: #222;
    background: #fff;
  }
  &::after {
    content: attr(data-text) ' ';
    visibility: hidden;
  }
}
@media (max-width: 960px) {
  .office {
    padding: 0;
  }
  .office-paper {
    border-radius: 0;
  }
  .field textarea,
  .field::after {
    font-size: 16px;
  }
}
</style>
