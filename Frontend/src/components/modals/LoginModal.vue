<template>
  <Dialog
    :open="auth.loginModalOpen"
    width="380px"
    height="420px"
    :show-close="true"
    :show-actions="false"
    :body-padded="true"
    @close="auth.closeLoginModal"
  >
    <template #title>
      <span class="login-title">
        <img :src="logo" alt="LumeHub" class="login-logo" />
        <span class="login-title-text">登录</span>
      </span>
    </template>
    <div class="login-content">
      <GalleryCardSwitchingLayout
        v-if="auth.loginModalOpen && previewItems.length"
        :items="previewItems"
        preview
      />
      <div class="login-actions">
        <p v-if="error || auth.loginModalMessage" class="login-error" role="alert">
          {{ error || auth.loginModalMessage }}
        </p>
        <Button class="login-button" native-type="button" :disabled="submitting" @click="login">
          {{ submitting ? '正在跳转…' : '使用多鱼账号登录' }}
        </Button>
      </div>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { useGalleryItemsSyncStore } from '@/stores/galleryItemsSync'
import logo from '@/assets/images/logo3-text.png'
import Button from '@/components/shared-ui/Button.vue'
import Dialog from '@/components/shared-ui/Dialog.vue'
import GalleryCardSwitchingLayout from '@/components/gallery/GalleryCardSwitchingLayout.vue'
import type { GalleryDisplayItem } from '@/components/gallery/types'
import { fetchCategoryDetail } from '@/api/gallery'
import { useCategoryNavStore } from '@/stores/categoryNav'
import { folderAccessPolicyFrom } from '@/utils/galleryAccess'
import { galleryPageSize } from '@/utils/gridPagination'
import { sortGalleryRows } from '@/utils/galleryItemOrder'
import { useGalleryItemSortStore } from '@/stores/galleryItemSort'
import { galleryCardSrc, isGalleryImageItem } from '@/utils/galleryMedia'
import { startDuoYuLogin } from '@/api/authApi'
import { useAuthStore } from '@/stores/auth'
import { parseApiErrorMessage } from '@/utils/apiError'

const auth = useAuthStore()
const nav = useCategoryNavStore()
const itemSort = useGalleryItemSortStore()
const previewItems = ref<GalleryDisplayItem[]>([])
const error = ref('')
const submitting = ref(false)
const previewRevision = ref(0)
const stopSync = useGalleryItemsSyncStore().subscribe(event => {
  if (event.folder === 'kasumi' && auth.loginModalOpen) previewRevision.value++
})
onUnmounted(stopSync)

watch(() => auth.loginModalOpen, () => { error.value = '' })

watch([() => auth.loginModalOpen, () => nav.doc, previewRevision], async ([open, doc], _, onCleanup) => {
  previewItems.value = []
  if (!open || !doc) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  const folder = doc.categories
    .filter(group => folderAccessPolicyFrom(group) === 'open')
    .flatMap(group => group.subcategories ?? [])
    .find(sub => sub.folderKey === 'kasumi' && folderAccessPolicyFrom(sub) === 'open')
  if (!folder) return
  try {
    const detail = await fetchCategoryDetail(folder.folderKey, { signal: controller.signal })
    if (controller.signal.aborted) return
    itemSort.setServerDefault(folder.folderKey, detail.itemSortBy)
    previewItems.value = sortGalleryRows(detail.items, itemSort.effectiveMode(folder.folderKey))
      .slice(0, galleryPageSize(detail.layout?.pageSize))
      .filter(item => galleryCardSrc(item) && isGalleryImageItem({ fullSrc: item.url, mediaKind: item.mediaKind }))
      .map(item => ({
        id: item.id,
        src: item.updatedAt ? galleryCardSrc(item) + '?_t=' + encodeURIComponent(item.updatedAt) : galleryCardSrc(item),
        fullSrc: item.url,
      }))
  } catch {
    // Login stays available if the gallery was removed or made private.
  }
}, { immediate: true })

async function login() {
  if (submitting.value) return
  submitting.value = true
  error.value = ''
  try {
    const { pathname, search, hash } = window.location
    const url = await startDuoYuLogin(pathname + search + hash)
    if (auth.loginModalOpen) window.location.assign(url)
  } catch (e) {
    error.value = parseApiErrorMessage(e, '暂时无法连接多鱼账号，请重试。')
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped lang="scss">
.login-title {
  display: inline-flex;
  align-items: center;
  gap: 14px;
  min-height: 34px;
  vertical-align: middle;
}

.login-logo {
  display: block;
  width: 110px;
  height: auto;
}

.login-title-text {
  padding-left: 14px;
  border-left: 1px solid #ddd;
  color: #525252;
  font-size: 14px;
  font-weight: 500;
  line-height: 20px;
}

.login-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  row-gap: 34px;
  align-content: center;
  min-height: 100%;
  box-sizing: border-box;
  padding: 0 30px 30px;
}

.login-actions {
  display: grid;
  justify-items: center;
  gap: 12px;
}

.login-content .login-button {
  position: relative;
  justify-self: center;
  width: min(200px, 100%);
  height: 42px;
  font-size: 14px;

  &::after {
    content: '';
    position: absolute;
    top: 50%;
    right: 18px;
    width: 6px;
    height: 6px;
    border-top: 1.5px solid currentColor;
    border-right: 1.5px solid currentColor;
    transform: translateY(-50%) rotate(45deg);
  }
}

.login-error {
  margin: 0;
  text-align: center;
  overflow-wrap: anywhere;
  color: #555;
  font-size: 13px;
  line-height: 1.5;
}

@media (max-width: 719px) {
  .login-content {
    --preview-deck-scale: 0.46;
    row-gap: 42px;
    padding-inline: 0;
  }

  .login-content .login-button {
    width: min(240px, 100%);
    height: 50px;
    font-size: 16px;
  }
}

@media (max-width: 719px) and (max-height: 540px) {
  .login-content {
    --preview-deck-scale: 0.34;
    row-gap: 30px;
    padding-bottom: 12px;
  }
}
</style>
