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
      <div class="share-field">
        <span>{{ originalLabel }}</span>
        <ShareLink :folder="payload.folderKey" :url="original" :label="originalLabel" />
        <QrcodeSvg v-if="qrUrl && qrUrl.length <= 2300" class="share-qr" role="img"
          :aria-label="originalLabel + '二维码'" :value="qrUrl" :size="164" :margin="4" level="M" />
        <p v-else class="share-hint">二维码暂不可用，请复制链接。</p>
        <p v-if="accessHint" class="share-hint">{{ accessHint }}</p>
      </div>
      <DetailsCollapse v-if="short || canEdit || hasReplacement" :summary="shortLabel">
        <ShareLink v-if="short" :folder="payload.folderKey" :url="short" :label="shortLabel" />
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
      </DetailsCollapse>
      <DetailsCollapse v-if="thumbnail" summary="缩略图链接">
        <ShareLink :folder="payload.folderKey" :url="thumbnail" label="缩略图链接" />
      </DetailsCollapse>
      <div v-if="edited && edited !== original" class="share-field">
        <span>编辑版链接</span>
        <ShareLink :folder="payload.folderKey" :url="edited" label="编辑版链接" />
      </div>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { ApiCategoryItem } from '@/api/types'
import { saveCategoryItemAlias } from '@/api/gallery'
import { QrcodeSvg } from 'qrcode.vue'
import DetailsCollapse from '@/components/shared-ui/DetailsCollapse.vue'
import ShareLink from './ShareLink.vue'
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
const { shareUrl, requiresKey } = useGalleryLinks()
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

const image = computed(() => !props.payload.mediaKind || props.payload.mediaKind === 'image')
const originalLabel = computed(() => image.value ? '原图链接' : '原文件链接')
const shortLabel = computed(() => image.value ? '原图短链接' : '原文件短链接')
const original = computed(() => resourceLinkForDisplay(props.payload.originalUrl || props.payload.fullSrc))
const qrUrl = computed(() => shareUrl(props.payload.folderKey, original.value))
const edited = computed(() => props.payload.useEdited && resourceLinkForDisplay(props.payload.editedUrl || props.payload.fullSrc))
const thumbnail = computed(() => resourceLinkForDisplay(props.payload.thumbSrc || ''))
// Only the saved alias is shareable. An ordinary alias follows the published edit.
const short = computed(() => {
  const raw = resourceLinkForDisplay(props.payload.shortUrl || '')
  if (!raw || !props.payload.useEdited) return raw
  const url = new URL(raw)
  url.searchParams.set('original', '1')
  return url.href
})
const accessHint = computed(() => {
  const folder = props.payload.folderKey
  const context = lookupGalleryFolder(nav.doc, folder)
  if (!context) return ''
  if (requiresKey(folder) && getGalleryViewGrant(folder))
    return '二维码和复制的链接包含临时查看授权，请仅分享给可信的人。'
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
  const controls = Array.from(panel?.querySelectorAll<HTMLElement>('summary, input:enabled, button:enabled') ?? [])
    .filter(el => el.getClientRects().length > 0)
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
  gap: 12px;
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
.share-edit {
  display: flex;
  align-items: center;
  gap: 10px;
}
.share-edit :deep(.ui-input-wrap) { min-width: 0; }
.share-edit :deep(.ui-input:focus) { border-color: #333; }
.share-qr { justify-self: center; max-width: 100%; height: auto; }
.share :deep(.ui-details) { margin: 0; }
.share :deep(.ui-details__summary) { font-size: 13px; padding: 13px; }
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
