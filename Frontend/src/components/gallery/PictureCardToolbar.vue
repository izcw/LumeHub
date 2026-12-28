<template>
  <div
    class="card-toolbar"
    :class="[`card-toolbar--${layout}`, `card-toolbar--${surface}`]"
    @click.stop
    @mouseenter.stop
  >
    <div v-if="hasMetaStack" class="card-meta-stack">
      <span v-if="metaSizeText" class="card-meta-line">{{ metaSizeText }}</span>
      <span v-if="metaFormatText" class="card-meta-line">{{ metaFormatText }}</span>
    </div>
    <div class="card-toolbar-actions">
      <Tooltip v-if="showRestore" text="恢复">
        <div
          class="card-action"
          role="button"
          tabindex="0"
          aria-label="恢复"
          @click.stop="emit('restore')"
        >
          <img :src="iconRecover" alt="" draggable="false" />
        </div>
      </Tooltip>
      <Tooltip v-if="!deleteOnly" text="下载">
        <div
          class="card-action"
          role="button"
          tabindex="0"
          aria-label="下载"
          @click="emit('download')"
        >
          <img :src="iconDownload" alt="" draggable="false" />
        </div>
      </Tooltip>
      <Tooltip v-if="!deleteOnly" text="分享">
        <button type="button" class="card-action" aria-label="分享" @click="emit('share')">
          <img :src="iconShare" alt="" draggable="false" />
        </button>
      </Tooltip>
      <Tooltip v-if="!deleteOnly" text="复制链接">
        <button type="button" class="card-action" aria-label="复制链接" @click="emit('copy-link')">
          <img :src="iconCopy" alt="" draggable="false" />
        </button>
      </Tooltip>
      <Popconfirm
        v-if="showAdminActions || (!deleteOnly && viewHref)"
        v-model:open="deleteConfirmOpen"
        :title="deleteConfirmTitle"
        confirm-text="删除"
        @confirm="showAdminActions && emit('delete')"
      >
        <template #trigger>
          <Tooltip v-if="deleteOnly" text="删除">
            <button type="button" class="card-action" aria-label="删除">
              <img :src="iconDelete" alt="" draggable="false" />
            </button>
          </Tooltip>
          <button
            v-else
            ref="trigger"
            type="button"
            class="card-action card-more"
            aria-label="更多"
            :aria-expanded="moreOpen"
            :aria-controls="moreOpen ? panelId : undefined"
            @click.stop="toggleMore"
          >
            <img :src="iconMore" alt="" draggable="false" />
          </button>
        </template>
      </Popconfirm>
      <Teleport to="body">
        <div
          v-if="moreOpen"
          :id="panelId"
          ref="panel"
          class="card-more-panel"
          role="group"
          aria-label="更多操作"
          :style="{ zIndex: floatingZIndex ?? 9000 }"
          @click.stop
          @pointerdown.stop
          @keydown.esc.stop.prevent="closeMore(true)"
          @keydown.up.stop.prevent="moveFocus(-1)"
          @keydown.down.stop.prevent="moveFocus(1)"
        >
          <button v-if="previewKind(viewHref)" type="button" @click="closeMore(); emit('view')">
            <img :src="iconEye" alt="" draggable="false" />查看
          </button>
          <a v-else-if="viewHref" :href="viewHref" target="_blank" rel="noopener noreferrer" @click="closeMore()">
            <img :src="iconEye" alt="" draggable="false" />查看
          </a>
          <template v-if="showAdminActions">
            <button type="button" @click="edit">
              <img :src="iconEdit" alt="" draggable="false" />编辑
            </button>
            <button type="button" class="danger" @click="confirmDelete">
              <img :src="iconDelete" alt="" draggable="false" />删除
            </button>
          </template>
        </div>
      </Teleport>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, provide, ref, toRef, useId, watch } from 'vue'
import { previewKind } from '@/components/viewers/previewKind'
import { galleryExtFromUrl } from '@/utils/galleryMedia'
import { formatFileSize } from '@/utils/formatFileSize'
import { FLOATING_UI_Z_INDEX_KEY } from '@/components/viewers/shared/viewerLayers'
import iconMore from '@/assets/icon/more.svg?url'
import iconDelete from '@/assets/icon/delete.svg?url'
import iconRecover from '@/assets/icon/recover.svg?url'
import iconEdit from '@/assets/icon/edit.svg?url'
import iconEye from '@/assets/icon/eye.svg?url'
import iconDownload from '@/assets/icon/download.svg?url'
import iconShare from '@/assets/icon/share.svg?url'
import iconCopy from '@/assets/icon/copy.svg?url'
import Popconfirm from '@/components/shared-ui/Popconfirm.vue'
import Tooltip from '@/components/shared-ui/Tooltip.vue'

const props = withDefaults(
  defineProps<{
    src: string
    viewerFullSrc?: string
    fileSize?: number
    format?: string
    showAdminActions?: boolean
    deleteOnly?: boolean
    showRestore?: boolean
    deleteConfirmTitle?: string
    viewHref?: string
    layout?: 'card' | 'inline'
    surface?: 'dark' | 'light'
    /** 查看器内使用时，提升 tooltip / popconfirm 层级 */
    floatingZIndex?: number
  }>(),
  {
    layout: 'card',
    surface: 'dark',
    deleteConfirmTitle: '确定删除该文件吗？',
  },
)

const emit = defineEmits<{
  restore: []
  view: []
  delete: []
  edit: []
  download: []
  share: []
  'copy-link': []
  'pin-change': [pinned: boolean]
}>()

provide(FLOATING_UI_Z_INDEX_KEY, toRef(props, 'floatingZIndex'))

const deleteConfirmOpen = ref(false)

const moreOpen = ref(false)
const panelId = useId()
const trigger = ref<HTMLButtonElement>()
const panel = ref<HTMLElement>()

watch(() => moreOpen.value || deleteConfirmOpen.value, pinned => emit('pin-change', pinned))
watch(() => [props.src, props.viewHref, props.showAdminActions], () => {
  moreOpen.value = deleteConfirmOpen.value = false
})

function closeMore(restoreFocus = false) {
  moreOpen.value = false
  if (restoreFocus) trigger.value?.focus({ preventScroll: true })
}

function edit() {
  closeMore()
  emit('edit')
}

function confirmDelete() {
  closeMore(true)
  deleteConfirmOpen.value = true
}

function toggleMore() {
  deleteConfirmOpen.value = false
  moreOpen.value = !moreOpen.value
}

function moveFocus(step: number) {
  const items = Array.from(panel.value?.querySelectorAll<HTMLElement>('a, button') ?? [])
  const index = items.findIndex(item => item === document.activeElement)
  items[(index + step + items.length) % items.length]?.focus({ preventScroll: true })
}

function positionPanel() {
  if (!trigger.value || !panel.value) return
  const { top, bottom, right } = trigger.value.getBoundingClientRect()
  const { offsetHeight: height, offsetWidth: width } = panel.value
  const y = top >= height + 16 ? top - height - 8 : bottom + 8
  panel.value.style.top = Math.max(8, Math.min(y, innerHeight - height - 8)) + 'px'
  panel.value.style.left = Math.max(8, Math.min(right - width, innerWidth - width - 8)) + 'px'
}

watch(moreOpen, async (open, _, onCleanup) => {
  if (!open) return
  await nextTick()
  if (!moreOpen.value || !panel.value) return
  positionPanel()
  moveFocus(1)
  const outside = (event: Event) => {
    const node = event.target as Node
    if (!trigger.value?.contains(node) && !panel.value?.contains(node)) closeMore()
  }
  const blur = () => closeMore()
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('focusin', outside)
  window.addEventListener('blur', blur)
  window.addEventListener('resize', positionPanel)
  window.addEventListener('scroll', positionPanel, true)
  onCleanup(() => {
    document.removeEventListener('pointerdown', outside, true)
    document.removeEventListener('focusin', outside)
    window.removeEventListener('blur', blur)
    window.removeEventListener('resize', positionPanel)
    window.removeEventListener('scroll', positionPanel, true)
  })
})

const deleteOnly = computed(() => props.deleteOnly === true)
const showRestore = computed(() => props.showRestore === true)
const showAdminActions = computed(() => props.showAdminActions === true)
const viewHref = computed(() => (props.viewHref ?? '').trim())

const metaFormatText = computed(
  () => (props.format || galleryExtFromUrl(props.viewerFullSrc || props.src)).toUpperCase(),
)
const metaSizeText = computed(() => {
  const size = formatFileSize(props.fileSize)
  return size === '—' ? '' : size
})
const hasMetaStack = computed(() => Boolean(metaSizeText.value || metaFormatText.value))
</script>

<style scoped lang="scss">
@mixin card-chip-surface-dark {
  color: rgba(255, 255, 255, 0.92);
  background: rgba(0, 0, 0, 0.48);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

@mixin card-chip-surface-light {
  color: rgba(28, 32, 40, 0.88);
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(0, 0, 0, 0.06);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

.card-toolbar {
  display: inline-flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 10px;
  max-width: calc(100% - 8px);
  padding: 5px 10px 5px 12px;
  border-radius: 999px;
  box-sizing: border-box;
  z-index: 2;

  &--card {
    position: absolute;
    left: 50%;
    bottom: 0;
    transform: translateX(-50%);
  }

  &--inline {
    position: static;
    transform: none;
    max-width: min(100%, calc(100vw - 120px));
  }

  &--dark {
    @include card-chip-surface-dark;
  }

  &--light {
    @include card-chip-surface-light;

    .card-meta-stack {
      border-right-color: rgba(0, 0, 0, 0.08);
    }

    .card-action img {
      filter: none;
      opacity: 0.82;
    }

    .card-action:hover {
      background: rgba(0, 0, 0, 0.06);
    }
  }
}

.card-meta-stack {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 1px;
  padding-right: 8px;
  margin-right: 0;
  border-right: 1px solid rgba(255, 255, 255, 0.14);
  flex-shrink: 0;
  text-align: center;
}

.card-meta-line {
  display: block;
  width: 100%;
  font-size: 9px;
  line-height: 1.2;
  font-weight: 600;
  letter-spacing: 0.2px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  white-space: nowrap;
  text-align: center;
}

.card-toolbar-actions {
  display: inline-flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;

  :deep(.ui-popconfirm) {
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  :deep(.ui-tooltip) {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
}

.card-action {
  background: none;
  border: 0;
  padding: 0;
  width: 26px;
  height: 26px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  color: rgba(255, 255, 255, 0.92);
  flex: 0 0 auto;
  transition:
    background 0.18s ease,
    transform 0.18s ease;

  img {
    width: 13px;
    height: 13px;
    display: block;
    filter: brightness(0) invert(1);
    opacity: 0.92;
  }

  &:hover {
    background: rgba(255, 255, 255, 0.16);
    transform: translateY(-1px);
  }
}

@media (max-width: 380px) {
  .card-toolbar--inline {
    gap: 5px;
    padding-inline: 6px;
    max-width: 100%;

    .card-meta-stack { padding-right: 5px; }
    .card-toolbar-actions { gap: 0; }
  }
}

@media (max-width: 350px) {
  .card-toolbar--inline .card-meta-stack { display: none; }
}

.card-more img { width: 16px; height: 16px; }
.card-more[aria-expanded="true"] { background: rgba(255, 255, 255, 0.18); }
.card-toolbar--light .card-more[aria-expanded="true"] { background: rgba(0, 0, 0, 0.08); }

.card-more-panel {
  position: fixed;
  width: 132px;
  max-height: calc(100dvh - 16px);
  overflow: auto;
  padding: 5px;
  border: 1px solid rgba(0, 0, 0, 0.07);
  border-radius: 12px;
  background: #fff;
  box-shadow: 0 6px 26px rgba(0, 0, 0, 0.14);
  pointer-events: auto;

  a, button {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    box-sizing: border-box;
    padding: 0 12px;
    height: 35px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: #222;
    text-decoration: none;
    font: inherit;
    font-size: 14px;
    cursor: pointer;

    &:hover, &:focus-visible { background: #f3f3f3; outline: none; }
    @media (pointer: coarse) { height: 44px; }
  }

  img { width: 15px; height: 15px; }
  .danger {
    color: #ce3030;
    img { filter: brightness(0) saturate(100%) invert(27%) sepia(72%) saturate(2453%) hue-rotate(342deg); }
    &:hover, &:focus-visible { background: #fff1f1; }
  }
}
</style>
