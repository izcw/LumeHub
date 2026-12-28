import { computed, nextTick, ref, watch } from 'vue'
import { useUploadQueue } from '@/stores/uploadQueue'

const UPLOAD_PANEL_COLLAPSED_SIZE = 44
const UPLOAD_PANEL_GAP = 16
export const UPLOAD_TASK_HEIGHT = 94

export function useGalleryUploadPanel(options: {
  folderKey: () => string
  enabled: () => boolean
}) {
  const queue = useUploadQueue()
  const uploadPanelCollapsed = ref(true)
  const uploadPanelDragging = ref(false)
  const uploadPanelEdge = ref({ right: UPLOAD_PANEL_GAP, bottom: UPLOAD_PANEL_GAP })
  const uploadPanelPositionInitialized = ref(false)
  const uploadPanelDragOffset = ref({ x: 0, y: 0 })
  const uploadPanelDragStartPoint = ref({ x: 0, y: 0 })
  const uploadPanelDragMoved = ref(false)
  const siteFileDragActive = ref(false)
  let siteFileDragDepth = 0
  let suppressUploadBubbleClickUntil = 0
  let uploadPanelDragPointerId: number | null = null
  let stopEnabledWatch: (() => void) | null = null

  const viewport = ref(uploadPanelViewportSize())
  function uploadPanelCurrentWidth() {
    if (uploadPanelCollapsed.value) return UPLOAD_PANEL_COLLAPSED_SIZE
    return Math.min(queue.tasks.length ? 364 : 288, Math.max(160, viewport.value.w - 2 * UPLOAD_PANEL_GAP))
  }
  function uploadPanelCurrentHeight() {
    if (uploadPanelCollapsed.value) return UPLOAD_PANEL_COLLAPSED_SIZE
    const ideal = queue.tasks.length ? 156 + Math.min(queue.tasks.length, 5) * UPLOAD_TASK_HEIGHT : 164
    return Math.min(ideal, Math.max(140, viewport.value.h - 2 * UPLOAD_PANEL_GAP - 20))
  }

  const uploadPanelStyle = computed(() => ({
    '--panel-width': `${uploadPanelCurrentWidth()}px`,
    '--panel-height': `${uploadPanelCurrentHeight()}px`,
    '--panel-right': `${uploadPanelEdge.value.right}px`,
    '--panel-bottom': `${uploadPanelEdge.value.bottom}px`,
  }))

  function uploadPanelViewportSize() {
    const vv = window.visualViewport
    if (vv) {
      return { w: vv.width, h: vv.height }
    }
    return { w: window.innerWidth, h: window.innerHeight }
  }

  function clampUploadPanelEdge(rawRight: number, rawBottom: number) {
    const { w: vw, h: vh } = uploadPanelViewportSize()
    const width = uploadPanelCurrentWidth()
    const height = uploadPanelCurrentHeight()
    const minRight = UPLOAD_PANEL_GAP
    const minBottom = UPLOAD_PANEL_GAP
    const maxRight = Math.max(minRight, vw - width - UPLOAD_PANEL_GAP)
    const maxBottom = Math.max(minBottom, vh - height - UPLOAD_PANEL_GAP)
    return {
      right: Math.min(Math.max(minRight, rawRight), maxRight),
      bottom: Math.min(Math.max(minBottom, rawBottom), maxBottom),
    }
  }

  function resetUploadPanelToBottomRight() {
    uploadPanelEdge.value = clampUploadPanelEdge(UPLOAD_PANEL_GAP, UPLOAD_PANEL_GAP)
    uploadPanelPositionInitialized.value = true
  }

  function syncUploadPanelInViewport() {
    viewport.value = uploadPanelViewportSize()
    if (!uploadPanelPositionInitialized.value) {
      resetUploadPanelToBottomRight()
      return
    }
    uploadPanelEdge.value = clampUploadPanelEdge(
      uploadPanelEdge.value.right,
      uploadPanelEdge.value.bottom,
    )
  }

  watch(() => queue.tasks.length, syncUploadPanelInViewport)

  function setUploadPanelCollapsedWithBottomRightAnchor(nextCollapsed: boolean) {
    if (uploadPanelCollapsed.value === nextCollapsed) return
    if (!uploadPanelPositionInitialized.value) {
      uploadPanelCollapsed.value = nextCollapsed
      syncUploadPanelInViewport()
      return
    }
    uploadPanelCollapsed.value = nextCollapsed
    uploadPanelEdge.value = clampUploadPanelEdge(
      uploadPanelEdge.value.right,
      uploadPanelEdge.value.bottom,
    )
  }

  function onUploadFilesPicked(files: FileList | File[] | null, selectedId?: string) {
    if (!files?.length || !options.enabled()) return
    setUploadPanelCollapsedWithBottomRightAnchor(false)
    const folder = selectedId ? queue.tasks.find(t => t.id === selectedId)?.folder : options.folderKey()
    if (folder) queue.enqueue(folder, Array.from(files), selectedId)
  }

  function dragEventHasFiles(event: DragEvent): boolean {
    if (event.defaultPrevented || document.querySelector('.item-edit')) return false
    const types = event.dataTransfer?.types
    if (!types) return false
    for (const t of types) {
      if (t === 'Files') return true
    }
    return false
  }

  function clearSiteFileDragState() {
    siteFileDragDepth = 0
    siteFileDragActive.value = false
  }

  function onWindowDragEnter(event: DragEvent) {
    if (!dragEventHasFiles(event)) return
    event.preventDefault()
    siteFileDragDepth += 1
    if (!options.enabled()) return
    siteFileDragActive.value = true
  }

  function onWindowDragOver(event: DragEvent) {
    if (!dragEventHasFiles(event)) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
    if (!options.enabled()) return
    siteFileDragActive.value = true
  }

  function onWindowDragLeave(event: DragEvent) {
    if (!dragEventHasFiles(event)) return
    event.preventDefault()
    siteFileDragDepth = Math.max(0, siteFileDragDepth - 1)
    if (siteFileDragDepth === 0) {
      siteFileDragActive.value = false
    }
  }

  function onWindowDrop(event: DragEvent) {
    if (!dragEventHasFiles(event)) return
    event.preventDefault()
    const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []
    clearSiteFileDragState()
    if (!options.enabled() || files.length === 0) return
    onUploadFilesPicked(files)
  }

  function toggleUploadPanel() {
    setUploadPanelCollapsedWithBottomRightAnchor(!uploadPanelCollapsed.value)
  }

  function onUploadPanelDragMove(event: PointerEvent) {
    if (!uploadPanelDragging.value) return
    if (uploadPanelDragPointerId !== null && event.pointerId !== uploadPanelDragPointerId) return
    if (
      !uploadPanelDragMoved.value &&
      (Math.abs(event.clientX - uploadPanelDragStartPoint.value.x) > 3 ||
        Math.abs(event.clientY - uploadPanelDragStartPoint.value.y) > 3)
    ) {
      uploadPanelDragMoved.value = true
    }
    const { w: vw, h: vh } = uploadPanelViewportSize()
    const width = uploadPanelCurrentWidth()
    const height = uploadPanelCurrentHeight()
    const left = event.clientX - uploadPanelDragOffset.value.x
    const top = event.clientY - uploadPanelDragOffset.value.y
    const right = vw - left - width
    const bottom = vh - top - height
    uploadPanelEdge.value = clampUploadPanelEdge(right, bottom)
  }

  function endUploadPanelDrag(event?: PointerEvent) {
    if (event && event.pointerId !== uploadPanelDragPointerId) return
    if (uploadPanelDragMoved.value) {
      suppressUploadBubbleClickUntil = Date.now() + 180
    }
    uploadPanelDragging.value = false
    uploadPanelDragMoved.value = false
    uploadPanelDragPointerId = null
    window.removeEventListener('pointermove', onUploadPanelDragMove)
    window.removeEventListener('pointerup', endUploadPanelDrag)
    window.removeEventListener('pointercancel', endUploadPanelDrag)
  }

  function onUploadPanelDragStart(event: PointerEvent) {
    if (!options.enabled() || !event.isPrimary || event.button !== 0) return
    const target = event.currentTarget
    if (!(target instanceof HTMLElement)) return
    const panel = target.closest('.upload-float-panel')
    if (!(panel instanceof HTMLElement)) return
    // touch-action handles dragging. Canceling touch pointerdown suppresses
    // the follow-up tap on WebKit, so leave native button activation intact.
    if (event.pointerType === 'mouse') event.preventDefault()
    const rect = panel.getBoundingClientRect()
    uploadPanelDragStartPoint.value = { x: event.clientX, y: event.clientY }
    uploadPanelDragOffset.value = {
      x: event.clientX - rect.left,
      y: event.clientY - rect.top,
    }
    uploadPanelDragMoved.value = false
    uploadPanelDragging.value = true
    uploadPanelDragPointerId = event.pointerId
    window.addEventListener('pointermove', onUploadPanelDragMove)
    window.addEventListener('pointerup', endUploadPanelDrag)
    window.addEventListener('pointercancel', endUploadPanelDrag)
  }

  function onUploadBubbleClick() {
    if (Date.now() < suppressUploadBubbleClickUntil) return
    setUploadPanelCollapsedWithBottomRightAnchor(false)
  }

  function onUploadPanelPointerDown(event: PointerEvent) {
    if (uploadPanelCollapsed.value) return
    const target = event.target as Element | null
    if (target?.closest('.upload-float-panel')) return
    setUploadPanelCollapsedWithBottomRightAnchor(true)
  }

  function setup() {
    stopEnabledWatch = watch(
      () => options.enabled(),
      (visible) => {
        if (!visible) {
          endUploadPanelDrag()
          clearSiteFileDragState()
          return
        }
        nextTick(() => {
          syncUploadPanelInViewport()
        })
      },
    )

    window.addEventListener('resize', syncUploadPanelInViewport)
    window.visualViewport?.addEventListener('resize', syncUploadPanelInViewport)
    window.visualViewport?.addEventListener('scroll', syncUploadPanelInViewport)
    window.addEventListener('dragenter', onWindowDragEnter)
    window.addEventListener('dragover', onWindowDragOver)
    window.addEventListener('dragleave', onWindowDragLeave)
    window.addEventListener('drop', onWindowDrop)
    window.addEventListener('pointerdown', onUploadPanelPointerDown)

    if (options.enabled()) {
      resetUploadPanelToBottomRight()
    }
  }

  function teardown() {
    stopEnabledWatch?.()
    stopEnabledWatch = null

    window.removeEventListener('resize', syncUploadPanelInViewport)
    window.visualViewport?.removeEventListener('resize', syncUploadPanelInViewport)
    window.visualViewport?.removeEventListener('scroll', syncUploadPanelInViewport)
    window.removeEventListener('dragenter', onWindowDragEnter)
    window.removeEventListener('dragover', onWindowDragOver)
    window.removeEventListener('dragleave', onWindowDragLeave)
    window.removeEventListener('drop', onWindowDrop)
    window.removeEventListener('pointerdown', onUploadPanelPointerDown)

    endUploadPanelDrag()
    clearSiteFileDragState()
  }

  return {
    siteFileDragActive,
    uploadPanelCollapsed,
    uploadPanelDragging,
    uploadPanelStyle,
    onUploadFilesPicked,
    onUploadPanelDragStart,
    onUploadBubbleClick,
    toggleUploadPanel,
    setup,
    teardown,
  }
}
