<template>
  <div class="index-box">
    <Header />
    <div class="container-mini">
      <!-- <header v-if="isGlobalSearchView" class="gallery-search-results-head">
        <h2 class="gallery-search-results-head__title">搜索结果</h2>
        <p v-if="hasActiveFilter" class="gallery-search-results-head__meta">
          共 {{ orderedFilteredRows.length }} 项
        </p>
      </header> -->

      <GalleryEmptyStates
        v-if="!showGalleryContent"
        :loading="pageLoading"
        :is-global-search-view="isGlobalSearchView"
        :search-needs-criteria="searchNeedsCriteria"
        :access-blocked="accessBlocked"
        :access-blocked-mode="accessBlockedMode"
        :access-blocked-message="accessBlockedMessage"
        :access-blocked-action-text="accessBlockedActionText"
        :password-input="passwordDialogInput"
        :password-error="passwordDialogError"
        :show-add-gallery-empty="showAddGalleryEmpty"
        :load-error="loadError"
        :nav-load-error="navLoadError"
        :search-scope="searchScope"
        :global-pool-loading="globalPoolLoading"
        :search-source-rows-empty="searchSourceRows.length === 0"
        :filtered-rows-empty="filteredRows.length === 0"
        @blocked-action="onBlockedActionClick"
        @add-gallery="onAddGalleryClick"
        @update:password-input="passwordDialogInput = $event"
        @password-submit="submitFolderPassword"
      />

      <GalleryStage
        v-else
        ref="galleryStageRef"
        :waterfall-stage-visible="waterfallStageVisible"
        :dragging-cards="draggingCards"
        :display-list="displayList"
        :can-drag-sort="canDragSort"
        :effective-item-sort="effectiveItemSort"
        :show-gallery-admin-actions="showGalleryAdminActions"
        :gallery-folder-key="folderKey"
        :get-item-style="getItemStyle"
        :show-pagination="showPagination"
        :order-persisting="orderPersisting"
        :order-persist-hint="orderPersistHint"
        :drag-sort-edit-enabled="dragSortEditEnabled"
        :page-size-menu-open="pageSizeMenuOpen"
        :page-size-select-value="pageSizeSelectValue"
        :page-size="pageSize"
        :page-size-select-options="pageSizeSelectOptions"
        :current-page="currentPage"
        :total-pages="totalPages"
        :ordered-filtered-count="orderedFilteredRows.length"
        @update:display-list="displayList = $event"
        @layout="handleGalleryLayout"
        @reorder="handleMasonryReorder"
        @drag-start="handleDragStart"
        @drag-end="onStageDragEnd"
        @card-click="handleCardClick"
        @delete="handleItemDelete"
        @transfer="openItemTransfer"
        @edit="openItemEdit"
        @view="handleCardView"
        @download="handleItemDownload"
        @share="openItemShare"
        @copy-link="handleItemCopyLink"
        @aspect-hw="updateItemMasonryAspectHW"
        @toggle="togglePageSizeMenu"
        @select="selectPageSize"
        @prev="goPrevPage"
        @next="goNextPage"
      />
    </div>

    <Footer />

    <BackToTop v-if="!showUploadFloatingPanel || uploadPanelCollapsed"
      :class="{ 'above-upload': showUploadFloatingPanel }" />

    <GalleryUploadPanel
      :site-file-drag-active="siteFileDragActive"
      :visible="showUploadFloatingPanel"
      :collapsed="uploadPanelCollapsed"
      :dragging="uploadPanelDragging"
      :panel-style="uploadPanelStyle"
      :reduce-icon="reduceIcon"
      @panel-drag-start="onUploadPanelDragStart"
      @bubble-click="onUploadBubbleClick"
      @toggle-panel="toggleUploadPanel"
      @file-selected="onUploadFilesPicked"
    />

    <ImageViewer
      v-model:visible="viewerVisible"
      :key="JSON.stringify([folderKey, auth.currentUser?.id, auth.canEditGallery])"
      :cache-items="searchSourceRows"
      :images="viewerImages"
      :preview-src="viewerToolbarItem?.src"
      :file-size="viewerToolbarItem?.fileSize"
      :live-video-urls="viewerLiveVideoUrls"
      :item-ids="viewerImageItemIds"
      :initial-index="viewerInitialIndex"
      :from-rect="startRect"
      :nav-current="viewerNavCurrent"
      :nav-total="viewerNavTotal"
      :slide-direction="viewerSlideDirection"
      :skip-exit-animation="viewerSkipExit"
      :toolbar-pinned="viewerToolbarPinned"
      :adjacent-prev="viewerAdjacentPrev"
      :adjacent-next="viewerAdjacentNext"
      @edge-navigate="handleViewerNavigate"
      @close="handleViewerClose"
    >
      <template v-if="viewerToolbarItem" #toolbar>
        <GalleryViewerToolbar
          :item="viewerToolbarItem"
          :show-admin-actions="showGalleryAdminActions"
          :show-transfer="canTransferGalleryItem(viewerToolbarItem)"
          @delete="handleItemDelete(viewerToolbarItem)"
          @transfer="openItemTransfer(viewerToolbarItem)"
          @edit="openItemEdit(viewerToolbarItem)"
          @download="handleItemDownload(viewerToolbarItem)"
          @share="openItemShare(viewerToolbarItem)"
          @copy-link="handleItemCopyLink(viewerToolbarItem)"
          @pin-change="viewerToolbarPinned = $event"
        />
      </template>
    </ImageViewer>

    <VideoViewer
      v-model:visible="videoViewerVisible"
      :suspended="editDialogOpen || !!sharePayload"
      :videos="videoViewerUrls"
      :item-ids="videoViewerItemIds"
      :initial-index="videoViewerInitialIndex"
      :from-rect="startRect"
      :nav-current="viewerNavCurrent"
      :nav-total="viewerNavTotal"
      :skip-exit-animation="viewerSkipExit"
      :toolbar-pinned="viewerToolbarPinned"
      @edge-navigate="handleViewerNavigate"
      @close="handleVideoViewerClose"
    >
      <template v-if="viewerToolbarItem" #toolbar>
        <GalleryViewerToolbar
          :item="viewerToolbarItem"
          :show-admin-actions="showGalleryAdminActions"
          :show-transfer="canTransferGalleryItem(viewerToolbarItem)"
          @delete="handleItemDelete(viewerToolbarItem)"
          @transfer="openItemTransfer(viewerToolbarItem)"
          @edit="openItemEdit(viewerToolbarItem)"
          @download="handleItemDownload(viewerToolbarItem)"
          @share="openItemShare(viewerToolbarItem)"
          @copy-link="handleItemCopyLink(viewerToolbarItem)"
          @pin-change="viewerToolbarPinned = $event"
        />
      </template>
    </VideoViewer>

    <FileDetailViewer
      :open="fileDetailOpen"
      v-model:preview="filePreviewOpen"
      :suspended="editDialogOpen || !!sharePayload"
      :payload="fileDetailPayload"
      :can-edit="showGalleryAdminActions && !!viewerToolbarItem"
      :nav-current="viewerNavCurrent"
      :nav-total="viewerNavTotal"
      :toolbar-pinned="viewerToolbarPinned"
      @close="closeFileDetail"
      @edit="viewerToolbarItem && openItemEdit(viewerToolbarItem)"
      @download="handleFileDetailDownload"
      @share="viewerToolbarItem && openItemShare(viewerToolbarItem)"
      @copy-link="handleFileDetailCopyLink"
      @navigate="handleViewerNavigate"
    >
      <template v-if="viewerToolbarItem" #toolbar>
        <GalleryViewerToolbar
          :item="viewerToolbarItem"
          :show-admin-actions="showGalleryAdminActions"
          :show-transfer="canTransferGalleryItem(viewerToolbarItem)"
          @view="filePreviewOpen = true"
          @delete="handleItemDelete(viewerToolbarItem)"
          @transfer="openItemTransfer(viewerToolbarItem)"
          @edit="openItemEdit(viewerToolbarItem)"
          @download="handleItemDownload(viewerToolbarItem)"
          @share="openItemShare(viewerToolbarItem)"
          @copy-link="handleItemCopyLink(viewerToolbarItem)"
          @pin-change="viewerToolbarPinned = $event"
        />
      </template>
    </FileDetailViewer>

    <GalleryShareDialog
      v-if="sharePayload"
      :payload="sharePayload"
      :editable="showGalleryAdminActions"
      :z-index="galleryDialogZIndex"
      @saved="handleAliasSaved"
      @close="closeItemShare"
    />

    <GalleryItemEditDialog
      v-if="editDialogOpen"
      :open="editDialogOpen"
      :payload="editPayload"
      :transfer-options="editTransferOptions"
      :transfer-submitting="transferSubmitting"
      :z-index="galleryDialogZIndex"
      @close="closeItemEdit"
      @saved="handleItemEditSaved"
      @transfer="handleItemTransferFromEdit"
    />

  </div>
</template>

<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { defineAsyncComponent, ref, toRef, watch, computed } from 'vue'
import BackToTop from '@/components/gallery/BackToTop.vue'
import Header from '@/layout/header.vue'
import Footer from '@/layout/footer.vue'
import GalleryEmptyStates from '@/views/gallery/GalleryEmptyStates.vue'
import GalleryStage from '@/views/gallery/GalleryStage.vue'
import GalleryUploadPanel from '@/views/gallery/GalleryUploadPanel.vue'
import { FileDetailViewer } from '@/components/viewers'
import GalleryViewerToolbar from '@/views/gallery/GalleryViewerToolbar.vue'
import { VIEWER_Z } from '@/components/viewers/shared/viewerLayers'
import { useGalleryViewState } from '@/views/gallery/composables'
import reduceIcon from '@/assets/icon/reduce.svg'

const GalleryShareDialog = defineAsyncComponent(() => import('@/components/gallery/GalleryShareDialog.vue'))
const GalleryItemEditDialog = defineAsyncComponent(() => import('@/components/gallery/GalleryItemEditDialog.vue'))
const ImageViewer = defineAsyncComponent(() => import('@/components/viewers/ImageViewer.vue'))
const VideoViewer = defineAsyncComponent(() => import('@/components/viewers/VideoViewer.vue'))

const props = defineProps<{
  folderKey: string
}>()

const auth = useAuthStore()
const viewerToolbarPinned = ref(false)

const {
  galleryStageRef,
  showGalleryContent,
  pageLoading,
  navLoadError,
  loading,
  loadError,
  accessBlocked,
  accessBlockedMode,
  accessBlockedMessage,
  accessBlockedActionText,
  onBlockedActionClick,
  showAddGalleryEmpty,
  onAddGalleryClick,
  isGlobalSearchView,
  searchNeedsCriteria,
  searchScope,
  globalPoolLoading,
  hasActiveFilter,
  searchSourceRows,
  filteredRows,
  waterfallStageVisible,
  draggingCards,
  displayList,
  canDragSort,
  effectiveItemSort,
  showGalleryAdminActions,
  getItemStyle,
  handleGalleryLayout,
  handleMasonryReorder,
  handleDragStart,
  handleCardClick,
  handleItemDelete,
  openItemTransfer,
  openItemEdit,
  sharePayload,
  openItemShare,
  closeItemShare,
  handleAliasSaved,
  handleCardView,
  handleItemDownload,
  handleItemCopyLink,
  updateItemMasonryAspectHW,
  onStageDragEnd,
  showPagination,
  orderPersisting,
  orderPersistHint,
  dragSortEditEnabled,
  pageSizeMenuOpen,
  pageSizeSelectValue,
  pageSize,
  pageSizeSelectOptions,
  togglePageSizeMenu,
  selectPageSize,
  currentPage,
  totalPages,
  orderedFilteredRows,
  goPrevPage,
  goNextPage,
  showUploadFloatingPanel,
  siteFileDragActive,
  uploadPanelCollapsed,
  uploadPanelDragging,
  uploadPanelStyle,
  onUploadPanelDragStart,
  onUploadBubbleClick,
  toggleUploadPanel,
  onUploadFilesPicked,
  viewerVisible,
  viewerImages,
  viewerLiveVideoUrls,
  viewerImageItemIds,
  viewerInitialIndex,
  videoViewerVisible,
  videoViewerUrls,
  videoViewerItemIds,
  videoViewerInitialIndex,
  filePreviewOpen,
  fileDetailOpen,
  fileDetailPayload,
  viewerNavCurrent,
  viewerNavTotal,
  viewerToolbarItem,
  viewerAdjacentPrev,
  viewerAdjacentNext,
  canTransferGalleryItem,
  viewerSlideDirection,
  viewerSkipExit,
  startRect,
  handleViewerNavigate,
  handleViewerClose,
  handleVideoViewerClose,
  editDialogOpen,
  editPayload,
  closeItemEdit,
  handleItemEditSaved,
  editTransferOptions,
  handleItemTransferFromEdit,
  transferDialogOpen,
  transferPayload,
  transferDialogOptions,
  transferSubmitting,
  closeItemTransfer,
  handleItemTransferConfirm,
  closeFileDetail,
  handleFileDetailDownload,
  handleFileDetailCopyLink,
  passwordDialogInput,
  passwordDialogError,
  submitFolderPassword,
} = useGalleryViewState(toRef(props, 'folderKey'))

const galleryDialogZIndex = computed(() =>
  viewerVisible.value || videoViewerVisible.value || fileDetailOpen.value
    ? VIEWER_Z.dialog
    : undefined,
)

watch([viewerVisible, videoViewerVisible, fileDetailOpen], ([imageOpen, videoOpen, fileOpen]) => {
  if (!imageOpen && !videoOpen && !fileOpen) viewerToolbarPinned.value = false
})
</script>

<style scoped lang="scss">
.index-box {
  width: 100%;
  height: auto;
  --index-gallery-gap: clamp(4px, 1.85vw + 2px, 16px);
}

.gallery-search-results-head {
  padding: 8px 0 12px;
}

.gallery-search-results-head__title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
  color: #000;
  letter-spacing: 0.02em;
}

.gallery-search-results-head__meta {
  margin: 6px 0 0;
  font-size: 13px;
  color: #737373;
}
</style>
