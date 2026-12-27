<template>
  <Dialog
    open
    title="分享资源"
    width="460px"
    height="auto"
    :fullscreen-on-mobile="false"
    :show-actions="false"
    :close-on-mask="!saving"
    :z-index="zIndex"
    @close="close"
  >
    <div ref="body" class="share" tabindex="-1">
      <div v-if="canEdit" class="share-field">
        <label for="resource-alias">短链接别名</label>
        <form class="share-edit" @submit.prevent="save">
          <Input
            id="resource-alias"
            v-model="alias"
            autocomplete="off"
            placeholder="例如 report_v2.final"
            :disabled="saving"
          />
          <Button native-type="submit" :disabled="!changed || !!validation || saving">
            {{ saving ? '保存中…' : editingDraft ? '应用' : '保存' }}
          </Button>
        </form>
        <p v-if="validation || error" class="share-error" role="alert">{{ validation || error }}</p>
        <p v-else-if="preview" class="share-hint">{{ editingDraft ? '应用编辑' : '保存' }}后生效 · {{ preview }}</p>
      </div>
      <p v-if="hasReplacement" class="share-hint">替换任务尚未完成。可在「编辑资源」的分享窗口修改别名，随文件一起保存。</p>
      <div v-for="row in links" :key="row.label" class="share-field">
        <span>{{ row.label }}</span>
        <div class="share-link">
          <span class="share-url" dir="ltr">{{ row.url }}</span>
          <Button
            type="info"
            size="small"
            :icon-src="iconCopy"
            :aria-label="'复制' + row.label"
            @click="copyLink(payload.folderKey, row.url)"
          >复制</Button>
        </div>
      </div>
      <p v-if="accessHint" class="share-hint">{{ accessHint }}</p>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { ApiCategoryItem } from '@/api/types'
import { saveCategoryItemAlias } from '@/api/gallery'
import iconCopy from '@/assets/icon/copy.svg?url'
import Dialog from '@/components/shared-ui/Dialog.vue'
import Button from '@/components/shared-ui/Button.vue'
import Input from '@/components/shared-ui/Input.vue'
import { useGalleryLinks } from '@/composables/useGalleryLinks'
import { useCategoryNavStore } from '@/stores/categoryNav'
import { useUploadQueue } from '@/stores/uploadQueue'
import { effectiveFolderAccessPolicy, folderAccessPolicyHint, lookupGalleryFolder } from '@/utils/galleryAccess'
import { getGalleryViewGrant } from '@/utils/galleryViewGrant'
import {
  buildShortLinkPreview,
  composeLinkName,
  resolveLinkStem,
  resourceLinkExtension,
  resourceLinkForDisplay,
  validateLinkAlias,
} from '@/utils/resourceUrl'
import type { GalleryItemEditPayload } from './GalleryItemEditDialog.vue'
import { editError } from './editor/resourceTools'

const props = defineProps<{
  payload: GalleryItemEditPayload
  editable: boolean
  draftAlias?: string
  zIndex?: number
}>()
const emit = defineEmits<{
  close: []
  apply: [alias: string]
  saved: [item: ApiCategoryItem, folder: string]
}>()
const { copyLink, requiresKey } = useGalleryLinks()
const nav = useCategoryNavStore()
const queue = useUploadQueue()
const body = ref<HTMLElement>()
const previousFocus = document.activeElement
const saving = ref(false)
const error = ref('')
const editingDraft = computed(() => props.draftAlias !== undefined)
// A standalone rename would invalidate a paused replacement's version.
const hasReplacement = computed(() =>
  props.editable && !editingDraft.value && !!queue.replacementFor(props.payload),
)
const canEdit = computed(() => props.editable && !hasReplacement.value)
const savedAlias = computed(() => resolveLinkStem(props.payload))
const initialAlias = computed(() => props.draftAlias ?? savedAlias.value)
const alias = ref(initialAlias.value)
const value = computed(() => alias.value.trim())
const changed = computed(() => value.value !== initialAlias.value)
const validation = computed(() => validateLinkAlias(value.value))
const preview = computed(() =>
  value.value !== savedAlias.value && !validation.value ? buildShortLinkPreview(value.value) : '',
)
watch(alias, () => { error.value = '' })

// Copy only published URLs. In particular an unsaved alias can still belong
// to a different resource, and a short link can point to an edited version.
const links = computed(() => {
  const p = props.payload
  const rows = [
    { label: '短链接', url: p.shortUrl },
    { label: '长链接', url: p.originalUrl || p.fullSrc },
    { label: '编辑版链接', url: p.useEdited ? p.editedUrl || p.fullSrc : undefined },
    { label: '缩略图链接', url: p.thumbSrc },
  ]
  const seen = new Set<string>()
  return rows.flatMap(row => {
    if (!row.url) return []
    const url = resourceLinkForDisplay(row.url)
    if (!url || seen.has(url)) return []
    seen.add(url)
    return [{ label: row.label, url }]
  })
})
const accessHint = computed(() => {
  const folder = props.payload.folderKey
  const context = lookupGalleryFolder(nav.doc, folder)
  if (!context) return ''
  if (requiresKey(folder) && getGalleryViewGrant(folder))
    return '复制的链接包含临时查看授权，请仅分享给可信的人。'
  return folderAccessPolicyHint(effectiveFolderAccessPolicy(context.major, context.sub))
})

function close() {
  if (!saving.value) emit('close')
}

async function save() {
  if (!canEdit.value || !changed.value || validation.value || saving.value) return
  if (editingDraft.value) {
    emit('apply', value.value)
    close()
    return
  }
  const target = props.payload
  saving.value = true
  error.value = ''
  try {
    const item = await saveCategoryItemAlias(
      target,
      composeLinkName(value.value, resourceLinkExtension(target)),
    )
    alias.value = resolveLinkStem(item)
    emit('saved', item, target.folderKey)
  } catch (e) {
    error.value = editError(e, '保存失败，请重试')
  } finally {
    saving.value = false
  }
}

function onKeydown(e: KeyboardEvent) {
  // The viewer underneath also handles Escape and the arrow keys.
  if (['ArrowLeft', 'ArrowRight', 'Escape'].includes(e.key)) e.stopPropagation()
  if (e.isComposing) return
  if (e.key === 'Escape') {
    e.preventDefault()
    close()
  }
  if (e.key !== 'Tab') return
  const panel = body.value?.closest('[role="dialog"]')
  const controls = panel?.querySelectorAll<HTMLElement>('input:enabled, button:enabled')
  if (!panel || !controls?.length) return
  const first = controls[0]!
  const last = controls[controls.length - 1]!
  if (!panel.contains(document.activeElement) || document.activeElement === (e.shiftKey ? first : last)) {
    e.preventDefault()
    const next = e.shiftKey ? last : first
    next.focus()
  }
}

onMounted(() => {
  body.value?.focus({ preventScroll: true })
  document.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  if (previousFocus instanceof HTMLElement && previousFocus.isConnected)
    previousFocus.focus({ preventScroll: true })
})
</script>

<style scoped lang="scss">
.share {
  display: grid;
  gap: 18px;
  padding: 4px 0 24px;
  outline: none;
  grid-template-columns: minmax(0, 1fr);
  font-size: 13px;
  color: #171717;
}
.share-field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  > span, label { font-weight: 600; }
}
.share-edit, .share-link {
  display: flex;
  align-items: center;
  gap: 10px;
}
.share-edit :deep(.ui-input-wrap) { min-width: 0; }
.share-edit :deep(.ui-input:focus) { border-color: #333; }
.share-link {
  padding: 6px 7px 6px 12px;
  border-radius: 6px;
  background: #f5f5f7;
  :deep(.ui-button) {
    background: white;
    border: 1px solid #e8e8ea;
    &:hover { background: #fafafa; }
  }
  :deep(.ui-button__icon) { width: 13px; height: 13px; }
}
.share-url {
  min-width: 0;
  flex: 1;
  font: 12px/1.55 ui-monospace, Consolas, monospace;
  overflow-wrap: anywhere;
  user-select: all;
}
.share-hint, .share-error {
  margin: 0;
  color: #707075;
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.share-error { color: #b42318; }
@media (max-width: 640px) {
  .share { gap: 15px; padding-bottom: 20px; }
  .share-edit :deep(.ui-input) { font-size: 16px; height: 40px; }
  .share :deep(.ui-button) { min-height: 36px; }
}
</style>
