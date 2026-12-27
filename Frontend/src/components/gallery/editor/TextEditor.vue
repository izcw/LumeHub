<template>
  <Teleport :to="panel">
    <div v-if="!loading && !error" class="resource-controls">
      <div class="tool-metric">
        <span>正文</span
        ><strong>{{ lines }} 行 · {{ content.length.toLocaleString() }} 字符</strong>
      </div>
      <div class="tool-metric">
        <span>编码</span><strong>UTF-8{{ bom ? ' BOM' : '' }} · {{ crlf ? 'CRLF' : 'LF' }}</strong>
      </div>
      <div class="tool-options">
        <Checkbox v-if="markdown" v-model="rich">可视化编辑</Checkbox>
        <Checkbox v-if="!markdown || !rich" v-model="wrap">自动换行</Checkbox>
      </div>
      <div class="tool-actions">
        <Button type="info" :disabled="!dirty" @click="content = original">复原正文</Button>
        <Button v-if="format === 'json'" type="info" @click="checkJson">校验 JSON</Button>
      </div>
      <p v-if="validation" class="tool-note" role="status">{{ validation }}</p>
    </div>
    <p v-else class="tool-note">{{ error || '载入正文中…' }}</p>
  </Teleport>

  <div class="tool-surface text-tool">
    <div v-if="error || loading" class="tool-state" role="status">
      {{ error || '载入正文中…' }}
      <Button v-if="error" type="info" @click="load">重试</Button>
    </div>
    <template v-else>
      <div class="tool-bar">
        <span
          >{{ format.toUpperCase() }} <span class="tool-muted">· {{ lines }} 行</span></span
        >
        <button type="button" @click="emit('select', !active)">
          {{ active ? '预览' : '编辑正文' }}
        </button>
      </div>
      <div class="text-tool__page">
        <MarkdownEditor v-if="markdown && rich" v-model="content" :editing="active" />
        <textarea
          v-else
          v-model="content"
          :wrap="wrap ? 'soft' : 'off'"
          :readonly="!active"
          aria-label="文件正文"
          spellcheck="false"
          autocorrect="off"
          autocapitalize="off"
        />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Checkbox from '@/components/shared-ui/Checkbox.vue'
import Button from '@/components/shared-ui/Button.vue'
import { resourceFormat, type ToolProps } from './resourceTools'
const MarkdownEditor = defineAsyncComponent(() => import('../MarkdownEditor.vue'))
const props = defineProps<ToolProps>()
const emit = defineEmits<{ select: [active: boolean] }>()
const format = resourceFormat(props.payload)
const markdown = format === 'md' || format === 'markdown'
const rich = ref(markdown)
const wrap = ref(true)
const content = ref('')
const original = ref('')
const error = ref('')
const validation = ref('')
const loading = ref(true)
const crlf = ref(false)
const bom = ref(false)
const dirty = computed(() => original.value !== content.value)
const lines = computed(() => {
  let count = 1
  const value = content.value
  for (let i = 0; i < value.length; i++) if (value.charCodeAt(i) === 10) count++
  return count
})

let request: AbortController | undefined
async function load() {
  request?.abort()
  const controller = (request = new AbortController())
  loading.value = true
  error.value = ''
  try {
    const res = await fetch(props.payload.fullSrc, { signal: controller.signal })
    if (!res.ok) throw new Error('正文加载失败，请检查访问权限')
    const data = await res.arrayBuffer()
    if (controller.signal.aborted) return
    let text: string
    try {
      text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(data)
    } catch {
      throw new Error('无法按 UTF-8 解码，请下载原文件或替换为 UTF-8 文本')
    }
    if (text.includes('\0')) throw new Error('文件包含二进制内容，请下载查看')
    bom.value = text.startsWith('\uFEFF')
    crlf.value = text.includes('\r\n')
    original.value = content.value = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n')
  } catch (e) {
    if (controller.signal.aborted) return
    error.value =
      e instanceof TypeError
        ? '正文加载失败，请检查网络连接'
        : e instanceof Error
          ? e.message
          : '正文加载失败'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

function checkJson() {
  try {
    JSON.parse(content.value)
    validation.value = 'JSON 格式正确'
    return true
  } catch (e) {
    validation.value = e instanceof Error ? e.message : 'JSON 格式有误'
    return false
  }
}

function build() {
  if (!content.value.length) throw new Error('正文为空，请输入内容后保存')
  if (format === 'json' && !checkJson()) throw new Error('JSON 格式有误，请检查正文')
  const value =
    (bom.value ? '\uFEFF' : '') +
    (crlf.value ? content.value.replace(/\n/g, '\r\n') : content.value)
  return { file: new File([value], 'document.' + format, { type: 'text/plain;charset=utf-8' }) }
}
watch(content, () => {
  validation.value = ''
})
onMounted(load)
onBeforeUnmount(() => request?.abort())
defineExpose({ dirty, build })
</script>

<style scoped lang="scss">
.text-tool {
  background: #f5f5f6;
}
.text-tool__page {
  flex: 1;
  min-height: 0;
  margin: clamp(8px, 2vw, 28px);
  background: white;
  border-radius: 6px;
  overflow: hidden;
  box-shadow: 0 2px 10px rgb(0 0 0 / 5%);
}
textarea {
  display: block;
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  resize: none;
  border: none;
  padding: clamp(14px, 2.5vw, 36px);
  outline: none;
  font:
    14px/1.85 ui-monospace,
    Consolas,
    monospace;
  color: #242424;
  background: white;
  tab-size: 2;
  &:focus:not([readonly]) {
    box-shadow: inset 0 0 0 1px #999;
  }
}
@media (max-width: 960px) {
  textarea {
    font-size: 16px;
    padding: 12px;
  }
  .text-tool__page {
    margin: 0;
    border-radius: 0;
  }
  :deep(.markdown-editor__editor),
  :deep(.markdown-editor__viewer) {
    padding: 8px;
  }
}
</style>
