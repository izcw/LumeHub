import { computed, ref, shallowReactive, type Ref } from 'vue'

export type CropRect = { x: number; y: number; w: number; h: number }

export type WatermarkPosition =
  | 'bottom-right'
  | 'bottom-left'
  | 'top-right'
  | 'top-left'
  | 'center'
  | 'custom'
  | 'tile'

export type SizePreset = {
  id: string
  label: string
  width: number
  height: number
  desc: string
  custom?: boolean
}

export const IMAGE_PRESETS: SizePreset[] = [
  { id: '1inch', label: '一寸证件照', width: 295, height: 413, desc: '25×35mm' },
  { id: 'small1inch', label: '小一寸', width: 260, height: 378, desc: '22×32mm' },
  { id: '2inch', label: '二寸证件照', width: 413, height: 579, desc: '35×49mm' },
  { id: 'passport', label: '护照照片', width: 390, height: 567, desc: '33×48mm' },
  { id: '4x6', label: '四寸横版', width: 1200, height: 900, desc: '102×76mm' },
  { id: '3x4', label: '3:4 竖版', width: 900, height: 1200, desc: '3:4' },
  { id: '1080p', label: '1080P', width: 1920, height: 1080, desc: '16:9' },
  { id: 'square', label: '正方形', width: 1080, height: 1080, desc: '1:1' },
]

export type WatermarkPreset = {
  id: string
  label: string
  text: string
  opacity?: number
  rotation?: number
  position?: WatermarkPosition
  fontSize?: number
  /** 紧凑度百分比，100 为标准，越高越紧凑 */
  compactness?: number
  custom?: boolean
  customX?: number
  customY?: number
}

export const WATERMARK_PRESETS: WatermarkPreset[] = [
  { id: 'copyright', label: '版权', text: '© LumeHub', opacity: 45, position: 'bottom-right', fontSize: 22 },
  { id: 'sample', label: '样张', text: 'SAMPLE', opacity: 35, position: 'tile', rotation: -30, fontSize: 28 },
  { id: 'draft', label: '草稿', text: 'DRAFT', opacity: 50, position: 'center', fontSize: 48 },
  { id: 'confidential', label: '机密', text: 'CONFIDENTIAL', opacity: 40, position: 'tile', rotation: -24, fontSize: 24 },
]

export type ExportEncoding = 'png' | 'jpeg'

export type ExportQualityPreset = {
  id: string
  label: string
  percent: number
  /** 100% 使用原图 JPEG；其余预设默认 JPEG */
  encoding?: ExportEncoding
  desc?: string
  custom?: boolean
}

/** 原图 JPEG（100%）所用质量，与历史默认一致 */
export const DEFAULT_JPEG_QUALITY = 0.92

export const EXPORT_QUALITY_PRESETS: ExportQualityPreset[] = [
  { id: 'original', label: '高质量', percent: 100, encoding: 'jpeg', desc: 'JPEG' },
  { id: 'lossless', label: '无损', percent: 100, encoding: 'png', desc: 'PNG' },
  { id: 'high', label: '高清', percent: 90 },
  { id: 'balanced', label: '均衡', percent: 75 },
  { id: 'web', label: '网页分享', percent: 60 },
  { id: 'compact', label: '体积优先', percent: 45 },
]

export function usePngLosslessExport(encoding: ExportEncoding): boolean {
  return encoding === 'png'
}

export function exportMimeFromEncoding(encoding: ExportEncoding): 'image/png' | 'image/jpeg' {
  return usePngLosslessExport(encoding) ? 'image/png' : 'image/jpeg'
}

export function exportQualitySummary(percent: number, encoding: ExportEncoding): string {
  if (Math.round(percent) >= 100 && encoding === 'png') return '100% · 无损 · PNG'
  if (Math.round(percent) >= 100 && encoding === 'jpeg') return '100% · 高质量 · JPEG'
  return `${Math.round(percent)}% · JPEG`
}

export function jpegQualityFromPercent(percent: number): number {
  const p = Math.max(10, Math.min(100, Math.round(percent)))
  if (p >= 100) return DEFAULT_JPEG_QUALITY
  return Math.max(0.1, Math.min(DEFAULT_JPEG_QUALITY, p / 100))
}

export function resolveEditedExportFilename(filenameHint: string, encoding: ExportEncoding): string {
  const base = filenameHint.trim() || 'edited'
  const lower = base.toLowerCase()
  if (usePngLosslessExport(encoding)) {
    if (lower.endsWith('.png')) return base
    return `${base.replace(/\.[^.]+$/, '')}.png`
  }
  if (lower.endsWith('.jpg') || lower.endsWith('.jpeg')) return base
  return `${base.replace(/\.[^.]+$/, '')}.jpg`
}

export function isExportPresetActive(
  preset: ExportQualityPreset,
  percent: number,
  encoding: ExportEncoding,
): boolean {
  if (Math.round(percent) !== Math.round(preset.percent)) return false
  if (preset.encoding) return encoding === preset.encoding
  return encoding === 'jpeg'
}

export function useGalleryImageEditor(editingCrop: Readonly<Ref<boolean>>) {
  const sourceImg = ref<HTMLImageElement | null>(null)
  const cropReady = ref(false)
  const crop = ref<CropRect>({ x: 0, y: 0, w: 1, h: 1 })
  type FrameSize = { w: number; h: number }
  const presetFrame = ref<FrameSize | null>(null)
  const canvasZoomPercent = ref(100)
  const fittedDisplay = ref({ w: 0, h: 0, offsetX: 0, offsetY: 0 })
  const baseDisplay = computed(() => {
    const fit = fittedDisplay.value
    const scale = editingCrop.value ? canvasZoomPercent.value / 100 : 1
    const w = fit.w * scale
    const h = fit.h * scale
    return { w, h, offsetX: fit.offsetX + (fit.w - w) / 2, offsetY: fit.offsetY + (fit.h - h) / 2 }
  })

  const lockCropAspect = ref(true)
  const flipH = ref(false)
  const flipV = ref(false)
  const rotationQuarter = ref(0)
  const watermarkText = ref('')
  const watermarkOpacity = ref(55)
  const watermarkRotation = ref(-24)
  const watermarkPosition = ref<WatermarkPosition>('bottom-right')
  const watermarkCustomX = ref(50)
  const watermarkCustomY = ref(50)
  const watermarkFontSize = ref(0)
  /** 100 = 标准间距；50 更松散，150 更紧凑 */
  const watermarkCompactness = ref(100)
  const exportQualityPercent = ref(100)
  const exportEncoding = ref<ExportEncoding>('jpeg')
  const zoom = ref(1)
  const panX = ref(0)
  const panY = ref(0)
  const panning = ref(false)
  const layerInnerTransform = ref('')
  const transformAnimating = ref(false)

  const LAYER_TRANSFORM_MS = 280

  type CropDragMode = 'move' | 'nw' | 'ne' | 'sw' | 'se'

  let cropDrag:
    | {
        mode: CropDragMode
        startX: number
        startY: number
        base: CropRect
        recorded: boolean
      }
    | null = null

  let panDrag: {
    startX: number; startY: number; basePanX: number; basePanY: number
    canvas: boolean
    recorded: boolean
  } | null = null
  let lastCropWheel = -Infinity

  const stagePointers = shallowReactive(new Map<number, { x: number; y: number }>())
  let firstPointerOnCanvas = false
  let pinchSession: {
    canvas: boolean
    startDist: number
    startZoom: number
    anchorX: number
    anchorY: number
    recorded: boolean
  } | null = null

  let pendingCropTouch: {
    mode: CropDragMode
    startX: number
    startY: number
    base: CropRect
    pointerId: number
  } | null = null

  const CROP_TOUCH_MOVE_THRESHOLD = 8
  const PAN_SNAP_THRESHOLD_RELEASE = 40

  type EditorSnapshot = {
    crop: CropRect
    cropView?: { zoom: number; x: number; y: number }
    lockCropAspect: boolean
    presetFrame: FrameSize | null
    canvasZoomPercent: number
    flipH: boolean
    flipV: boolean
    rotationQuarter: number
    watermarkText: string
    watermarkOpacity: number
    watermarkRotation: number
    watermarkPosition: WatermarkPosition
    watermarkCustomX: number
    watermarkCustomY: number
    watermarkFontSize: number
    watermarkCompactness: number
  }

  const EDIT_HISTORY_LIMIT = 40
  const historyPast = ref<EditorSnapshot[]>([])
  const historyFuture = ref<EditorSnapshot[]>([])
  let applyingHistory = false

  function captureSnapshot(): EditorSnapshot {
    return {
      crop: { ...crop.value },
      cropView: editingCrop.value ? { zoom: zoom.value, x: panX.value, y: panY.value } : undefined,
      lockCropAspect: lockCropAspect.value,
      presetFrame: presetFrame.value,
      canvasZoomPercent: canvasZoomPercent.value,
      flipH: flipH.value,
      flipV: flipV.value,
      rotationQuarter: rotationQuarter.value,
      watermarkText: watermarkText.value,
      watermarkOpacity: watermarkOpacity.value,
      watermarkRotation: watermarkRotation.value,
      watermarkPosition: watermarkPosition.value,
      watermarkCustomX: watermarkCustomX.value,
      watermarkCustomY: watermarkCustomY.value,
      watermarkFontSize: watermarkFontSize.value,
      watermarkCompactness: watermarkCompactness.value,
    }
  }

  function applySnapshot(snapshot: EditorSnapshot) {
    applyingHistory = true
    crop.value = { ...snapshot.crop }
    if (editingCrop.value) {
      zoom.value = snapshot.cropView?.zoom ?? 1
      panX.value = snapshot.cropView?.x ?? 0
      panY.value = snapshot.cropView?.y ?? 0
    }
    lastCropWheel = -Infinity
    lockCropAspect.value = snapshot.lockCropAspect
    presetFrame.value = snapshot.presetFrame
    canvasZoomPercent.value = snapshot.canvasZoomPercent
    flipH.value = snapshot.flipH
    flipV.value = snapshot.flipV
    rotationQuarter.value = snapshot.rotationQuarter
    watermarkText.value = snapshot.watermarkText
    watermarkOpacity.value = snapshot.watermarkOpacity
    watermarkRotation.value = snapshot.watermarkRotation
    watermarkPosition.value = snapshot.watermarkPosition
    watermarkCustomX.value = snapshot.watermarkCustomX
    watermarkCustomY.value = snapshot.watermarkCustomY
    watermarkFontSize.value = snapshot.watermarkFontSize
    watermarkCompactness.value = snapshot.watermarkCompactness ?? 100
    layerInnerTransform.value = ''
    transformAnimating.value = false
    applyingHistory = false
    enforceMinZoom()
    clampPanToCoverCrop()
  }

  function clearEditHistory() {
    historyPast.value = []
    historyFuture.value = []
  }

  function recordEditHistory() {
    lastCropWheel = -Infinity
    if (applyingHistory) return
    historyPast.value.push(captureSnapshot())
    if (historyPast.value.length > EDIT_HISTORY_LIMIT) {
      historyPast.value.shift()
    }
    historyFuture.value = []
  }

  const canUndo = computed(() => historyPast.value.length > 0)
  const canRedo = computed(() => historyFuture.value.length > 0)

  function undoEdit() {
    if (historyPast.value.length === 0) return false
    historyFuture.value.push(captureSnapshot())
    const prev = historyPast.value.pop()
    if (!prev) return false
    applySnapshot(prev)
    return true
  }

  function redoEdit() {
    if (historyFuture.value.length === 0) return false
    historyPast.value.push(captureSnapshot())
    const next = historyFuture.value.pop()
    if (!next) return false
    applySnapshot(next)
    return true
  }

  /** 选框在图层内定位，与 canvas 同坐标系，随缩放/平移一致 */
  const cropBoxStyle = computed(() => {
    const c = crop.value
    return {
      left: `${c.x * 100}%`,
      top: `${c.y * 100}%`,
      width: `${c.w * 100}%`,
      height: `${c.h * 100}%`,
    }
  })

  const layerStyle = computed(() => {
    const d = baseDisplay.value
    return {
      left: `${d.offsetX + panX.value}px`,
      top: `${d.offsetY + panY.value}px`,
      width: `${d.w * zoom.value}px`,
      height: `${d.h * zoom.value}px`,
    }
  })

  const layerInnerStyle = computed(() => ({
    transform: layerInnerTransform.value || 'none',
  }))

  function prefersReducedMotion(): boolean {
    return (
      typeof window !== 'undefined' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    )
  }

  function delay(ms: number) {
    return new Promise<void>((resolve) => {
      window.setTimeout(resolve, ms)
    })
  }

  async function runLayerTransformAnimation(fromTf: string, toTf: string, commit: () => void) {
    if (prefersReducedMotion() || fromTf === toTf) {
      commit()
      return
    }
    transformAnimating.value = true
    layerInnerTransform.value = fromTf
    await delay(20)
    layerInnerTransform.value = toTf
    await delay(LAYER_TRANSFORM_MS)
    transformAnimating.value = false
    layerInnerTransform.value = ''
    commit()
  }

  /** 在画布保持当前镜像状态时，叠加 CSS 以达到目标镜像效果 */
  function overlayCssToReachTarget(
    curH: boolean,
    curV: boolean,
    tgtH: boolean,
    tgtV: boolean,
  ): string {
    const parts: string[] = []
    if (curH !== tgtH) parts.push('scaleX(-1)')
    if (curV !== tgtV) parts.push('scaleY(-1)')
    return parts.join(' ')
  }

  const isPanning = computed(() => panning.value)

  const isPinching = computed(() => stagePointers.size >= 2 || pinchSession !== null)

  const naturalSizeText = computed(() => {
    const img = sourceImg.value
    if (!img) return '—'
    const { w, h } = effectiveNaturalSize(img, rotationQuarter.value)
    return `${w} × ${h} px`
  })

  const sourcePixels = computed(() => {
    const img = sourceImg.value
    return img ? effectiveNaturalSize(img, rotationQuarter.value) : null
  })
  const cropPixels = computed(() => {
    if (!sourcePixels.value) return null
    if (presetFrame.value) return presetFrame.value
    const { w, h } = sourcePixels.value
    return {
      w: Math.max(1, Math.round(w * crop.value.w)),
      h: Math.max(1, Math.round(h * crop.value.h)),
    }
  })
  const cropSizeText = computed(() => cropPixels.value
    ? `${cropPixels.value.w} × ${cropPixels.value.h} px` : '—')

  function effectiveNaturalSize(img: HTMLImageElement, quarter: number) {
    if (quarter % 2 === 1) {
      return { w: img.naturalHeight, h: img.naturalWidth }
    }
    return { w: img.naturalWidth, h: img.naturalHeight }
  }

  function drawSourceWithTransforms(
    ctx: CanvasRenderingContext2D,
    img: HTMLImageElement,
    destW: number,
    destH: number,
    quarter: number,
    mirrorH: boolean,
    mirrorV: boolean,
  ) {
    const rq = ((quarter % 4) + 4) % 4
    ctx.save()
    ctx.translate(destW / 2, destH / 2)
    if (rq === 1) ctx.rotate(-Math.PI / 2)
    else if (rq === 2) ctx.rotate(-Math.PI)
    else if (rq === 3) ctx.rotate(-(3 * Math.PI) / 2)
    if (mirrorH) ctx.scale(-1, 1)
    if (mirrorV) ctx.scale(1, -1)
    const localW = rq % 2 === 0 ? destW : destH
    const localH = rq % 2 === 0 ? destH : destW
    ctx.drawImage(img, -localW / 2, -localH / 2, localW, localH)
    ctx.restore()
  }

  function resetTransformState() {
    sourceImg.value = null
    lockCropAspect.value = true
    lastCropWheel = -Infinity
    crop.value = { x: 0, y: 0, w: 1, h: 1 }
    presetFrame.value = null
    canvasZoomPercent.value = 100
    flipH.value = false
    flipV.value = false
    rotationQuarter.value = 0
    watermarkText.value = ''
    watermarkOpacity.value = 55
    watermarkRotation.value = -24
    watermarkPosition.value = 'bottom-right'
    watermarkCustomX.value = 50
    watermarkCustomY.value = 50
    watermarkFontSize.value = 0
    watermarkCompactness.value = 100
    exportQualityPercent.value = 100
    exportEncoding.value = 'jpeg'
    zoom.value = 1
    panX.value = 0
    panY.value = 0
    cropReady.value = false
    layerInnerTransform.value = ''
    transformAnimating.value = false
    clearEditHistory()
  }

  async function loadSourceImage(src: string, signal?: AbortSignal) {
    cropReady.value = false
    const img = new Image()
    img.crossOrigin = 'anonymous'
    img.decoding = 'async'
    const stop = () => img.removeAttribute('src')
    signal?.throwIfAborted()
    signal?.addEventListener('abort', stop, { once: true })
    try {
      img.src = src
      await img.decode()
      signal?.throwIfAborted()
      sourceImg.value = img
      cropReady.value = true
    } finally {
      signal?.removeEventListener('abort', stop)
    }
  }

  function clampCrop(next: CropRect): CropRect {
    const minSize = 0.04
    next.w = Math.max(minSize, Math.min(1, next.w))
    next.h = Math.max(minSize, Math.min(1, next.h))
    next.x = Math.max(0, Math.min(1 - next.w, next.x))
    next.y = Math.max(0, Math.min(1 - next.h, next.y))
    return next
  }

  function paintStage(canvas: HTMLCanvasElement | null, stage: HTMLElement | null) {
    const img = sourceImg.value
    const pixels = sourcePixels.value
    if (!canvas || !stage || !img || !pixels) return

    const pad = 16
    const maxW = Math.max(1, stage.clientWidth - pad)
    const maxH = Math.max(1, stage.clientHeight - pad)
    const fit = Math.min(maxW / pixels.w, maxH / pixels.h)
    const fitW = pixels.w * fit
    const fitH = pixels.h * fit
    fittedDisplay.value = {
      w: fitW,
      h: fitH,
      offsetX: (stage.clientWidth - fitW) / 2,
      offsetY: (stage.clientHeight - fitH) / 2,
    }
    enforceMinZoom()
    clampPanToCoverCrop()
    // Match the actual display density. Output rendering still reads the full source.
    const density = Math.max(1, window.devicePixelRatio || 1)
    const previewMax = Math.min(4096, Math.ceil(Math.max(fitW, fitH) * density * Math.max(1.5, zoom.value * canvasZoomPercent.value / 100)))
    let bufW = pixels.w
    let bufH = pixels.h
    if (bufW > previewMax || bufH > previewMax) {
      const scale = previewMax / Math.max(bufW, bufH)
      bufW = Math.max(1, Math.round(bufW * scale))
      bufH = Math.max(1, Math.round(bufH * scale))
    }
    if (canvas.width !== bufW) canvas.width = bufW
    if (canvas.height !== bufH) canvas.height = bufH
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    ctx.imageSmoothingEnabled = true
    ctx.imageSmoothingQuality = 'high'
    drawSourceWithTransforms(
      ctx,
      img,
      bufW,
      bufH,
      rotationQuarter.value,
      flipH.value,
      flipV.value,
    )
    const rect = crop.value
    const output = cropPixels.value
    if (output && watermarkText.value.trim()) {
      ctx.save()
      ctx.translate(rect.x * bufW, rect.y * bufH)
      ctx.scale(rect.w * bufW / output.w, rect.h * bufH / output.h)
      ctx.beginPath()
      ctx.rect(0, 0, output.w, output.h)
      ctx.clip()
      drawWatermark(ctx, output.w, output.h)
      ctx.restore()
    }
  }

  function stagePointFromClient(stage: HTMLElement, clientX: number, clientY: number) {
    const rect = stage.getBoundingClientRect()
    return { x: clientX - rect.left, y: clientY - rect.top }
  }

  // Keep the frame stationary on screen and map it back into the transformed image.
  function moveImageUnderCrop(requestedZoom: number, anchorX: number, anchorY: number,
    dx: number, dy: number, startHistory: boolean): boolean {
    const d = baseDisplay.value
    if (!cropReady.value || d.w <= 0 || d.h <= 0) return false
    const c = crop.value
    const oldZoom = zoom.value
    const z = Math.min(6, Math.max(requestedZoom, oldZoom * Math.max(c.w, c.h)))
    const scale = z / oldZoom
    const w = Math.min(1, c.w / scale)
    const h = Math.min(1, c.h / scale)
    const shiftX = dx + (anchorX - d.offsetX - panX.value) * (1 - scale)
    const shiftY = dy + (anchorY - d.offsetY - panY.value) * (1 - scale)
    const x = Math.max(0, Math.min(1 - w, c.x / scale - shiftX / (d.w * z)))
    const y = Math.max(0, Math.min(1 - h, c.y / scale - shiftY / (d.h * z)))
    if (x === c.x && y === c.y && z === oldZoom) return false
    if (startHistory) recordEditHistory()
    panX.value += d.w * (c.x * oldZoom - x * z)
    panY.value += d.h * (c.y * oldZoom - y * z)
    zoom.value = z
    crop.value = { x, y, w, h }
    return true
  }

  function applyZoomAtStagePoint(
    stage: HTMLElement,
    oldZoom: number,
    newZoom: number,
    mx: number,
    my: number,
  ) {
    const d = baseDisplay.value
    const layerX = mx - d.offsetX - panX.value
    const layerY = my - d.offsetY - panY.value
    const ratio = newZoom / oldZoom
    panX.value += layerX * (1 - ratio)
    panY.value += layerY * (1 - ratio)
  }

  function setStageZoom(stage: HTMLElement, newZoom: number, anchorX: number, anchorY: number) {
    const minZoom = getMinZoomToCoverCrop()
    const clamped = Math.min(6, Math.max(minZoom, newZoom))
    const oldZoom = zoom.value
    if (Math.abs(clamped - oldZoom) < 1e-6) return
    applyZoomAtStagePoint(stage, oldZoom, clamped, anchorX, anchorY)
    zoom.value = clamped
    clampPanToCoverCrop()
  }

  function pointerPairDistance(
    a: { x: number; y: number },
    b: { x: number; y: number },
  ): number {
    return Math.hypot(a.x - b.x, a.y - b.y)
  }

  function cancelCropDrag() {
    if (!cropDrag) return
    cropDrag = null
    window.removeEventListener('pointermove', onCropPointerMove)
  }

  function clearPendingCropTouch() {
    pendingCropTouch = null
    window.removeEventListener('pointermove', onPendingCropPointerMove)
    window.removeEventListener('pointerup', onPendingCropPointerUp)
  }

  function startCropDragFromPending() {
    if (!pendingCropTouch) return
    const pending = pendingCropTouch
    window.removeEventListener('pointermove', onPendingCropPointerMove)
    pendingCropTouch = null
    cropDrag = {
      mode: pending.mode,
      recorded: false,
      startX: pending.startX,
      startY: pending.startY,
      base: { ...pending.base },
    }
    window.addEventListener('pointermove', onCropPointerMove)
    window.addEventListener('pointerup', onCropPointerUp, { once: true })
  }

  function onPendingCropPointerMove(event: PointerEvent) {
    if (!pendingCropTouch || event.pointerId !== pendingCropTouch.pointerId) return
    if (stagePointers.size > 1 || pinchSession) {
      clearPendingCropTouch()
      return
    }
    const dx = event.clientX - pendingCropTouch.startX
    const dy = event.clientY - pendingCropTouch.startY
    if (Math.hypot(dx, dy) < CROP_TOUCH_MOVE_THRESHOLD) return
    startCropDragFromPending()
    onCropPointerMove(event)
  }

  function onPendingCropPointerUp(event: PointerEvent) {
    if (pendingCropTouch && event.pointerId === pendingCropTouch.pointerId) {
      clearPendingCropTouch()
    }
  }

  function isCanvasBackground(target: EventTarget | null) {
    return target instanceof Element && !target.closest('.item-edit__layer')
  }

  function beginPinchSession() {
    const pts = [...stagePointers.values()]
    const p0 = pts[0]
    const p1 = pts[1]
    if (p0 === undefined || p1 === undefined) return
    clearPendingCropTouch()
    cancelCropDrag()
    onStagePanPointerUp()
    const dist = Math.max(1, pointerPairDistance(p0, p1))
    pinchSession = {
      canvas: firstPointerOnCanvas,
      startDist: dist,
      startZoom: firstPointerOnCanvas ? canvasZoomPercent.value : zoom.value,
      anchorX: (p0.x + p1.x) / 2,
      anchorY: (p0.y + p1.y) / 2,
      recorded: false,
    }
  }

  function onStageWheel(event: WheelEvent, stage: HTMLElement | null) {
    event.preventDefault()
    if (!stage) return
    const factor = event.deltaY > 0 ? 0.92 : 1.08
    const { x: mx, y: my } = stagePointFromClient(stage, event.clientX, event.clientY)
    if (editingCrop.value) {
      if (isCanvasBackground(event.target)) {
        const step = Math.max(1, Math.round(canvasZoomPercent.value * 0.08))
        setCanvasZoom(canvasZoomPercent.value + (factor > 1 ? step : -step),
          mx - stage.clientWidth / 2, my - stage.clientHeight / 2)
        return
      }
      const now = performance.now()
      if (moveImageUnderCrop(zoom.value * factor, mx, my, 0, 0, now - lastCropWheel > 250)) lastCropWheel = now
      return
    }
    setStageZoom(stage, zoom.value * factor, mx, my)
  }

  function onStagePointerCaptureDown(event: PointerEvent, stage: HTMLElement | null) {
    if (!stage) return
    if (!stagePointers.size) firstPointerOnCanvas = editingCrop.value && isCanvasBackground(event.target)
    stagePointers.set(event.pointerId, stagePointFromClient(stage, event.clientX, event.clientY))
    try {
      stage.setPointerCapture(event.pointerId)
    } catch {
      /* ignore */
    }
    if (stagePointers.size === 2) {
      beginPinchSession()
      event.preventDefault()
      event.stopPropagation()
    }
  }

  function onStagePointerCaptureMove(event: PointerEvent, stage: HTMLElement | null) {
    if (!stage || !stagePointers.has(event.pointerId)) return
    stagePointers.set(event.pointerId, stagePointFromClient(stage, event.clientX, event.clientY))
    if (pinchSession) {
      cancelCropDrag()
    }
    if (stagePointers.size < 2 || !pinchSession) return
    const pts = [...stagePointers.values()]
    const p0 = pts[0]
    const p1 = pts[1]
    if (p0 === undefined || p1 === undefined) return
    const dist = pointerPairDistance(p0, p1)
    const scale = dist / pinchSession.startDist
    if (editingCrop.value) {
      const x = (p0.x + p1.x) / 2
      const y = (p0.y + p1.y) / 2
      if (pinchSession.canvas) {
        setCanvasZoom(pinchSession.startZoom * scale,
          pinchSession.anchorX - stage.clientWidth / 2, pinchSession.anchorY - stage.clientHeight / 2)
        panX.value += x - pinchSession.anchorX
        panY.value += y - pinchSession.anchorY
      } else if (moveImageUnderCrop(pinchSession.startZoom * scale, pinchSession.anchorX, pinchSession.anchorY,
        x - pinchSession.anchorX, y - pinchSession.anchorY, !pinchSession.recorded)) pinchSession.recorded = true
      pinchSession.anchorX = x
      pinchSession.anchorY = y
    } else {
      setStageZoom(stage, pinchSession.startZoom * scale, pinchSession.anchorX, pinchSession.anchorY)
    }
    event.preventDefault()
  }

  function onStagePointerCaptureEnd(event: PointerEvent, stage: HTMLElement | null) {
    stagePointers.delete(event.pointerId)
    if (stage) {
      try {
        stage.releasePointerCapture(event.pointerId)
      } catch {
        /* ignore */
      }
    }
    if (stagePointers.size < 2) {
      pinchSession = null
    }
    if (stagePointers.size === 0) {
      onStagePanPointerUp(event)
      if (event.type === 'pointercancel') {
        clearPendingCropTouch()
        cancelCropDrag()
      }
    }
  }

  function clearStageInteraction() {
    stagePointers.clear()
    pinchSession = null
    clearPendingCropTouch()
    cancelCropDrag()
    onStagePanPointerUp()
  }

  function setCanvasZoom(percent: number, anchorOffsetX = 0, anchorOffsetY = 0) {
    const next = Math.max(1, Math.min(400, Math.round(percent)))
    const ratio = next / canvasZoomPercent.value
    panX.value = panX.value * ratio + anchorOffsetX * (1 - ratio)
    panY.value = panY.value * ratio + anchorOffsetY * (1 - ratio)
    canvasZoomPercent.value = next
  }

  function resetZoom() {
    zoom.value = Math.max(1, getMinZoomToCoverCrop())
    panX.value = 0
    panY.value = 0
    clampPanToCoverCrop()
  }

  const isZoomed = computed(
    () =>
      Math.abs(zoom.value - 1) > 0.01 ||
      Math.abs(panX.value) > 0.5 ||
      Math.abs(panY.value) > 0.5,
  )

  /** 100 = 1× 间距；越大越紧凑（间距越小） */
  function watermarkSpacingMultiplier(): number {
    const c = Math.max(50, Math.min(150, watermarkCompactness.value))
    return 2 - c / 100
  }

  function drawWatermark(ctx: CanvasRenderingContext2D, w: number, h: number) {
    const text = watermarkText.value.trim()
    if (!text) return
    const alpha = Math.min(1, Math.max(0.08, watermarkOpacity.value / 100))
    const fontSize =
      watermarkFontSize.value > 0
        ? watermarkFontSize.value
        : Math.max(12, Math.round(Math.min(w, h) * 0.038))
    const spacingMult = watermarkSpacingMultiplier()
    const letterEm = ((100 - watermarkCompactness.value) / 100) * 0.12
    ctx.save()
    ctx.fillStyle = `rgba(255, 255, 255, ${alpha})`
    ctx.font = `600 ${fontSize}px system-ui, sans-serif`
    ctx.letterSpacing = `${letterEm}em`
    ctx.shadowColor = 'rgba(0,0,0,0.35)'
    ctx.shadowBlur = Math.max(2, Math.round(fontSize * 0.15))
    const pos = watermarkPosition.value
    if (pos === 'tile') {
      ctx.translate(w / 2, h / 2)
      ctx.rotate((watermarkRotation.value * Math.PI) / 180)
      const stepX = fontSize * Math.max(6, text.length * 0.55) * spacingMult
      const stepY = fontSize * 3.2 * spacingMult
      for (let y = -h; y < h * 1.5; y += stepY) {
        for (let x = -w; x < w * 1.5; x += stepX) {
          ctx.fillText(text, x - w / 2, y - h / 2)
        }
      }
      ctx.restore()
      return
    }
    const pad = Math.max(8, Math.round(Math.min(w, h) * 0.03))
    let x = pad
    let y = pad
    let align: CanvasTextAlign = 'left'
    let baseline: CanvasTextBaseline = 'top'
    if (pos === 'custom') {
      x = (watermarkCustomX.value / 100) * w
      y = (watermarkCustomY.value / 100) * h
      align = 'center'
      baseline = 'middle'
    } else if (pos === 'center') {
      x = w / 2
      y = h / 2
      align = 'center'
      baseline = 'middle'
    } else if (pos === 'bottom-right') {
      x = w - pad
      y = h - pad
      align = 'right'
      baseline = 'bottom'
    } else if (pos === 'bottom-left') {
      x = pad
      y = h - pad
      align = 'left'
      baseline = 'bottom'
    } else if (pos === 'top-right') {
      x = w - pad
      y = pad
      align = 'right'
      baseline = 'top'
    } else if (pos === 'top-left') {
      x = pad
      y = pad
      align = 'left'
      baseline = 'top'
    }
    ctx.textAlign = align
    ctx.textBaseline = baseline
    if (pos === 'custom') ctx.rotate((watermarkRotation.value * Math.PI) / 180)
    ctx.fillText(text, x, y)
    ctx.restore()
  }

  function hasEdits(): boolean {
    const cropChanged =
      crop.value.x > 0.001 ||
      crop.value.y > 0.001 ||
      crop.value.w < 0.999 ||
      crop.value.h < 0.999
    return (
      cropChanged ||
      flipH.value ||
      flipV.value ||
      rotationQuarter.value !== 0 ||
      presetFrame.value !== null ||
      watermarkText.value.trim() !== ''
    )
  }

  function paintOutput(canvas: HTMLCanvasElement, maxEdge = Infinity): boolean {
    const img = sourceImg.value
    if (!img) return false
    const { w: effNatW, h: effNatH } = effectiveNaturalSize(img, rotationQuarter.value)
    const c = crop.value
    const out = cropPixels.value
    if (!out) return false
    const { w: outW, h: outH } = out
    const scale = Math.min(1, maxEdge / Math.max(outW, outH))
    canvas.width = Math.max(1, Math.round(outW * scale))
    canvas.height = Math.max(1, Math.round(outH * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) return false
    ctx.scale(canvas.width / outW, canvas.height / outH)
    if (exportEncoding.value === 'jpeg') {
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, outW, outH)
    }
    ctx.imageSmoothingQuality = 'high'
    ctx.save()
    ctx.scale(outW / (effNatW * c.w), outH / (effNatH * c.h))
    ctx.translate(-c.x * effNatW, -c.y * effNatH)
    drawSourceWithTransforms(ctx, img, effNatW, effNatH, rotationQuarter.value, flipH.value, flipV.value)
    ctx.restore()
    drawWatermark(ctx, outW, outH)
    return true
  }

  async function renderEditedBlob(): Promise<Blob | null> {
    const canvas = document.createElement('canvas')
    try {
      if (!paintOutput(canvas)) return null
      const lossless = usePngLosslessExport(exportEncoding.value)
      const quality = lossless ? undefined : jpegQualityFromPercent(exportQualityPercent.value)
      return await new Promise<Blob | null>(resolve => {
        canvas.toBlob(resolve, exportMimeFromEncoding(exportEncoding.value), quality)
      })
    } finally {
      // Release the native backing store promptly on memory-constrained browsers.
      canvas.width = canvas.height = 0
    }
  }

  async function buildEditedFile(filenameHint: string, encoded?: Blob): Promise<File | null> {
    const encoding = exportEncoding.value
    const blob = encoded ?? await renderEditedBlob()
    if (!blob) return null
    const name = resolveEditedExportFilename(filenameHint, encoding)
    const mime = exportMimeFromEncoding(encoding)
    return new File([blob], name, { type: mime })
  }

  function resetCropInternal() {
    crop.value = { x: 0, y: 0, w: 1, h: 1 }
    enforceMinZoom()
    clampPanToCoverCrop()
  }

  function resetCrop() {
    recordEditHistory()
    presetFrame.value = null
    canvasZoomPercent.value = 100
    flipH.value = false
    flipV.value = false
    rotationQuarter.value = 0
    lockCropAspect.value = true
    resetCropInternal()
    resetZoom()
  }

  function setCropExtent(w: number, h: number) {
    const prev = crop.value
    const x = Math.max(0, Math.min(1 - w, prev.x + (prev.w - w) / 2))
    const y = Math.max(0, Math.min(1 - h, prev.y + (prev.h - h) / 2))
    crop.value = { x, y, w, h }
    enforceMinZoom()
    clampPanToCoverCrop()
  }

  function setCropAspect(ratio: number) {
    const src = sourcePixels.value
    if (!src) return
    const fraction = ratio / (src.w / src.h)
    setCropExtent(Math.min(1, fraction), Math.min(1, 1 / fraction))
    lockCropAspect.value = true
  }

  function applyCropAspect(ratio: number) {
    if (!sourcePixels.value || !Number.isFinite(ratio) || ratio <= 0) return
    recordEditHistory()
    presetFrame.value = null
    setCropAspect(ratio)
  }

  function setCropDimension(axis: 'w' | 'h', value: number, startHistory: boolean) {
    const src = sourcePixels.value
    if (!src || !Number.isInteger(value) || value < 1 || value > src[axis]) return false
    const other = axis === 'w' ? 'h' : 'w'
    const extent = { w: crop.value.w, h: crop.value.h }
    extent[axis] = value / src[axis]
    if (lockCropAspect.value) extent[other] *= extent[axis] / crop.value[axis]
    if (extent[other] > 1 + 1e-10) return false
    if (startHistory) recordEditHistory()
    presetFrame.value = null
    setCropExtent(Math.min(1, extent.w), Math.min(1, extent.h))
    return true
  }

  function centerPresetFrame(size: FrameSize) {
    const src = sourcePixels.value
    if (!src) return
    // If the source is smaller, sample the largest area that fills the preset.
    const sampleScale = Math.min(1, src.w / size.w, src.h / size.h)
    const w = Math.min(1, size.w * sampleScale / src.w)
    const h = Math.min(1, size.h * sampleScale / src.h)
    crop.value = { x: (1 - w) / 2, y: (1 - h) / 2, w, h }
    presetFrame.value = size
    lockCropAspect.value = true
    canvasZoomPercent.value = 100
    resetZoom()
  }

  function applyPreset(preset: SizePreset) {
    if (!sourcePixels.value) return
    recordEditHistory()
    centerPresetFrame({ w: preset.width, h: preset.height })
  }

  function applyWatermarkPreset(preset: WatermarkPreset) {
    recordEditHistory()
    watermarkText.value = preset.text
    if (preset.opacity != null) watermarkOpacity.value = preset.opacity
    if (preset.rotation != null) watermarkRotation.value = preset.rotation
    if (preset.position) watermarkPosition.value = preset.position
    if (preset.fontSize != null) watermarkFontSize.value = preset.fontSize
    if (preset.compactness != null) watermarkCompactness.value = preset.compactness
    if (preset.customX != null) watermarkCustomX.value = preset.customX
    if (preset.customY != null) watermarkCustomY.value = preset.customY
  }

  function clearWatermark() {
    recordEditHistory()
    watermarkText.value = ''
  }

  function snapshotWatermarkPreset(label: string): WatermarkPreset {
    return {
      id: `custom-wm-${Date.now()}`,
      label,
      text: watermarkText.value.trim() || 'WATERMARK',
      opacity: watermarkOpacity.value,
      rotation: watermarkRotation.value,
      position: watermarkPosition.value,
      fontSize: watermarkFontSize.value,
      compactness: watermarkCompactness.value,
      customX: watermarkCustomX.value,
      customY: watermarkCustomY.value,
      custom: true,
    }
  }

  function toggleFlipHorizontal(onRepaint: () => void) {
    recordEditHistory()
    const next = !flipH.value
    const from = ''
    const to = overlayCssToReachTarget(flipH.value, flipV.value, next, flipV.value)
    void runLayerTransformAnimation(from, to, () => {
      flipH.value = next
      onRepaint()
    })
  }

  function toggleFlipVertical(onRepaint: () => void) {
    recordEditHistory()
    const next = !flipV.value
    const from = ''
    const to = overlayCssToReachTarget(flipH.value, flipV.value, flipH.value, next)
    void runLayerTransformAnimation(from, to, () => {
      flipV.value = next
      onRepaint()
    })
  }

  function rotateCCW(onRepaint: () => void) {
    recordEditHistory()
    void runLayerTransformAnimation('rotate(0deg)', 'rotate(-90deg)', () => {
      rotationQuarter.value = (rotationQuarter.value + 1) % 4
      if (presetFrame.value) centerPresetFrame(presetFrame.value)
      else resetCropInternal()
      onRepaint()
    })
  }

  function resolveCropDragMode(target: EventTarget | null): CropDragMode {
    const el = target instanceof HTMLElement ? target.closest('.crop-handle') : null
    if (!el) return 'move'
    if (el.classList.contains('crop-handle--se')) return 'se'
    if (el.classList.contains('crop-handle--sw')) return 'sw'
    if (el.classList.contains('crop-handle--ne')) return 'ne'
    if (el.classList.contains('crop-handle--nw')) return 'nw'
    return 'move'
  }

  // Anchor the opposite handle (or edge midpoint) when resizing proportionally.
  function proportionalCrop(base: CropRect, next: CropRect, mode: CropDragMode): CropRect {
    const anchorX = mode.includes('w') ? 1 : mode.includes('e') ? 0 : 0.5
    const anchorY = mode.includes('n') ? 1 : mode.includes('s') ? 0 : 0.5
    const x = base.x + base.w * anchorX
    const y = base.y + base.h * anchorY
    const sx = next.w / base.w
    const sy = next.h / base.h
    const requested = Math.abs(sx - 1) >= Math.abs(sy - 1) ? sx : sy
    const maxScale = Math.min(
      anchorX > 0 ? x / (anchorX * base.w) : Infinity,
      anchorX < 1 ? (1 - x) / ((1 - anchorX) * base.w) : Infinity,
      anchorY > 0 ? y / (anchorY * base.h) : Infinity,
      anchorY < 1 ? (1 - y) / ((1 - anchorY) * base.h) : Infinity,
    )
    const minScale = Math.min(1, 0.04 / Math.min(base.w, base.h))
    const scale = Math.min(maxScale, Math.max(requested, minScale))
    const w = base.w * scale
    const h = base.h * scale
    return { x: x - anchorX * w, y: y - anchorY * h, w, h }
  }

  function onCropPointerDown(event: PointerEvent) {
    if (event.button !== 0) return
    if (stagePointers.size > 1 || pinchSession) return

    const mode = resolveCropDragMode(event.target)
    // Delay a single-finger frame drag so a second finger can start a pinch.
    if (event.pointerType !== 'mouse' && mode === 'move') {
      clearPendingCropTouch()
      event.preventDefault()
      pendingCropTouch = {
        mode,
        startX: event.clientX,
        startY: event.clientY,
        base: { ...crop.value },
        pointerId: event.pointerId,
      }
      window.addEventListener('pointermove', onPendingCropPointerMove)
      window.addEventListener('pointerup', onPendingCropPointerUp, { once: true })
      return
    }

    event.preventDefault()
    cropDrag = {
      mode,
      recorded: false,
      startX: event.clientX,
      startY: event.clientY,
      base: { ...crop.value },
    }
    window.addEventListener('pointermove', onCropPointerMove)
    window.addEventListener('pointerup', onCropPointerUp, { once: true })
  }

  function onCropPointerMove(event: PointerEvent) {
    if (!cropDrag) return
    const d = baseDisplay.value
    const z = zoom.value
    if (d.w <= 0 || d.h <= 0 || z <= 0) return
    const dx = (event.clientX - cropDrag.startX) / (d.w * z)
    const dy = (event.clientY - cropDrag.startY) / (d.h * z)
    const base = cropDrag.base
    if (!cropDrag.recorded) {
      if (dx === 0 && dy === 0) return
      recordEditHistory()
      cropDrag.recorded = true
    }
    if (cropDrag.mode === 'move') {
      crop.value = {
        ...base,
        x: Math.max(0, Math.min(1 - base.w, base.x + dx)),
        y: Math.max(0, Math.min(1 - base.h, base.y + dy)),
      }
      clampPanToCoverCrop()
      enforceMinZoom()
      return
    }
    presetFrame.value = null
    const next = { ...base }
    if (cropDrag.mode === 'se') {
      next.w = base.w + dx
      next.h = base.h + dy
    } else if (cropDrag.mode === 'sw') {
      next.x = base.x + dx
      next.w = base.w - dx
      next.h = base.h + dy
    } else if (cropDrag.mode === 'ne') {
      next.y = base.y + dy
      next.w = base.w + dx
      next.h = base.h - dy
    } else if (cropDrag.mode === 'nw') {
      next.x = base.x + dx
      next.y = base.y + dy
      next.w = base.w - dx
      next.h = base.h - dy
    }
    crop.value = lockCropAspect.value || event.shiftKey
      ? proportionalCrop(base, next, cropDrag.mode)
      : clampCrop(next)
    enforceMinZoom()
    clampPanToCoverCrop()
  }

  function onCropPointerUp() {
    cropDrag = null
    window.removeEventListener('pointermove', onCropPointerMove)
    enforceMinZoom()
    clampPanToCoverCrop()
  }

  /** 缩小下限：显示尺寸至少与选框等大，才能完全盖住选框 */
  function getMinZoomToCoverCrop(): number {
    const c = crop.value
    return Math.max(c.w, c.h, 1e-4)
  }

  function enforceMinZoom() {
    if (editingCrop.value) return
    const minZ = getMinZoomToCoverCrop()
    if (zoom.value < minZ - 1e-6) {
      zoom.value = minZ
      clampPanToCoverCrop()
    }
  }

  /** 保证缩放后的图层始终完全盖住选框（选框内不能露底） */
  function getPanBounds() {
    const d = baseDisplay.value
    const c = crop.value
    const z = zoom.value
    const w = d.w
    const h = d.h
    if (w <= 0 || h <= 0) {
      return { minPanX: 0, maxPanX: 0, minPanY: 0, maxPanY: 0, validX: true, validY: true }
    }
    const minPanX = (c.x + c.w) * w - w * z
    const maxPanX = c.x * w
    const minPanY = (c.y + c.h) * h - h * z
    const maxPanY = c.y * h
    return {
      minPanX,
      maxPanX,
      minPanY,
      maxPanY,
      validX: minPanX <= maxPanX,
      validY: minPanY <= maxPanY,
    }
  }

  function clampPanAxis(value: number, min: number, max: number, valid: boolean): number {
    if (!valid) return (min + max) / 2
    return Math.min(max, Math.max(min, value))
  }

  function clampPanToCoverCrop() {
    if (!cropReady.value || editingCrop.value) return
    const b = getPanBounds()
    panX.value = clampPanAxis(panX.value, b.minPanX, b.maxPanX, b.validX)
    panY.value = clampPanAxis(panY.value, b.minPanY, b.maxPanY, b.validY)
  }

  function dedupeSnapTargets(targets: number[]): number[] {
    const out: number[] = []
    for (const t of targets) {
      if (!out.some((u) => Math.abs(u - t) < 0.5)) out.push(t)
    }
    return out
  }

  /** 平移吸附目标：使缩放后图层上的裁切区域与选框叠合 */
  function getPanSnapTargets() {
    const d = baseDisplay.value
    const c = crop.value
    const z = zoom.value
    const w = d.w
    const h = d.h
    if (w <= 0 || h <= 0) return { panX: [] as number[], panY: [] as number[] }

    return {
      panX: dedupeSnapTargets([
        c.x * w * (1 - z),
        (c.x + c.w) * w * (1 - z),
        c.x * w,
        (c.x + c.w) * w - w * z,
      ]),
      panY: dedupeSnapTargets([
        c.y * h * (1 - z),
        (c.y + c.h) * h * (1 - z),
        c.y * h,
        (c.y + c.h) * h - h * z,
      ]),
    }
  }

  /** 松手时吸附到最近对齐点（拖动过程不吸附，避免与指针抢位） */
  function snapPanAxisOnRelease(value: number, targets: number[]): number {
    const first = targets[0]
    if (first === undefined) return value
    let nearest = first
    let minDist = Math.abs(nearest - value)
    for (let i = 1; i < targets.length; i += 1) {
      const t = targets[i]
      if (t === undefined) continue
      const dist = Math.abs(t - value)
      if (dist < minDist) {
        minDist = dist
        nearest = t
      }
    }
    return minDist <= PAN_SNAP_THRESHOLD_RELEASE ? nearest : value
  }

  function applyPanSnapOnRelease() {
    const b = getPanBounds()
    const { panX: targetsX, panY: targetsY } = getPanSnapTargets()
    const filterInBounds = (targets: number[], min: number, max: number, valid: boolean) => {
      if (!valid) return targets
      return targets.filter((t) => t >= min - 0.5 && t <= max + 0.5)
    }
    const snapX = filterInBounds(targetsX, b.minPanX, b.maxPanX, b.validX)
    const snapY = filterInBounds(targetsY, b.minPanY, b.maxPanY, b.validY)
    if (snapX.length) panX.value = snapPanAxisOnRelease(panX.value, snapX)
    if (snapY.length) panY.value = snapPanAxisOnRelease(panY.value, snapY)
    clampPanToCoverCrop()
  }

  function onStagePanPointerDown(event: PointerEvent) {
    const isRightMouse = event.button === 2
    const isTouchPan = event.button === 0 && event.pointerType !== 'mouse'
    if (!isRightMouse && !isTouchPan && !(editingCrop.value && event.button === 0)) return
    if (pinchSession || stagePointers.size > 1) return
    event.preventDefault()
    panning.value = true
    panDrag = {
      startX: event.clientX,
      startY: event.clientY,
      basePanX: panX.value,
      basePanY: panY.value,
      canvas: editingCrop.value && isCanvasBackground(event.target),
      recorded: false,
    }
    window.addEventListener('pointermove', onStagePanPointerMove)
    window.addEventListener('pointerup', onStagePanPointerUp)
  }

  function onStagePanPointerMove(event: PointerEvent) {
    if (!panDrag) return
    if (editingCrop.value && !panDrag.canvas) {
      const dx = event.clientX - panDrag.startX
      const dy = event.clientY - panDrag.startY
      const changed = moveImageUnderCrop(zoom.value, 0, 0, dx, dy, !panDrag.recorded)
      if (changed) panDrag.recorded = true
      panDrag.startX = event.clientX
      panDrag.startY = event.clientY
      return
    }
    panX.value = panDrag.basePanX + (event.clientX - panDrag.startX)
    panY.value = panDrag.basePanY + (event.clientY - panDrag.startY)
    clampPanToCoverCrop()
  }

  function onStagePanPointerUp(event?: PointerEvent) {
    if (panDrag && event && event.type !== 'pointercancel' && editingCrop.value) {
      onStagePanPointerMove(event)
    } else if (panDrag && event && event.type !== 'pointercancel') {
      panX.value = panDrag.basePanX + (event.clientX - panDrag.startX)
      panY.value = panDrag.basePanY + (event.clientY - panDrag.startY)
      clampPanToCoverCrop()
      applyPanSnapOnRelease()
    }
    panDrag = null
    panning.value = false
    window.removeEventListener('pointermove', onStagePanPointerMove)
    window.removeEventListener('pointerup', onStagePanPointerUp)
  }

  return {
    sourceImg,
    cropReady,
    crop,
    baseDisplay,
    sourcePixels,
    cropPixels,
    presetFrame,
    lockCropAspect,
    canvasZoomPercent,
    setCanvasZoom,
    flipH,
    flipV,
    rotationQuarter,
    watermarkText,
    watermarkOpacity,
    watermarkRotation,
    watermarkPosition,
    watermarkCustomX,
    watermarkCustomY,
    watermarkFontSize,
    watermarkCompactness,
    exportQualityPercent,
    exportEncoding,
    zoom,
    panX,
    panY,
    isPanning,
    isPinching,
    cropBoxStyle,
    layerStyle,
    layerInnerStyle,
    transformAnimating,
    toggleFlipHorizontal,
    toggleFlipVertical,
    naturalSizeText,
    cropSizeText,
    resetTransformState,
    loadSourceImage,
    paintStage,
    hasEdits,
    renderEditedBlob,
    buildEditedFile,
    resetCrop,
    rotateCCW,
    recordEditHistory,
    clearEditHistory,
    canUndo,
    canRedo,
    undoEdit,
    redoEdit,
    applyCropAspect,
    setCropDimension,
    applyPreset,
    applyWatermarkPreset,
    clearWatermark,
    outputPixels: cropPixels,
    onStageWheel,
    isCanvasBackground,
    onStagePointerCaptureDown,
    onStagePointerCaptureMove,
    onStagePointerCaptureEnd,
    clearStageInteraction,
    resetZoom,
    isZoomed,
    onStagePanPointerDown,
    onStagePanPointerUp,
    snapshotWatermarkPreset,
    onCropPointerDown,
    onCropPointerUp,
  }
}
