<template>
  <Dialog
    :open="open"
    title="编辑资源"
    fullscreen
    :body-padded="false"
    :show-actions="false"
    :z-index="zIndex"
    @close="emitClose"
  >
    <template #title>
      <div class="edit-heading">
        <strong>编辑资源</strong>
        <span class="edit-heading__name" :title="previewFileName">{{ previewFileName }}</span>
        <span v-if="replacementTask?.draftStorage && !replacementTask.stale" class="edit-heading__state" role="status">
          {{ replacementTask.draftStorage === 'local' ? '本地草稿' : '仅本页保留' }}
        </span>
        <span v-else-if="hasPendingChanges" class="edit-heading__state" role="status">未保存</span>
      </div>
    </template>
    <div
      ref="dialogRoot"
      class="item-edit"
      :class="{
        'is-stack-layout': isStackLayout,
        'is-crop-tab': editingCrop,
        'is-basic-tab': activeTab === 'basic',
        'is-document-tab':
          activeTab === 'text' || activeTab === 'archive' || activeTab === 'office',
      }"
      :aria-busy="busy"
      :inert="!!confirmation"
      tabindex="-1"
      @dragenter.stop.prevent
      @dragover.stop.prevent
      @drop.stop.prevent
    >
      <nav class="item-edit__nav-rail" aria-label="编辑导航">
        <button
          v-for="tab in visibleTabs"
          :key="tab.id"
          type="button"
          class="item-edit__nav-btn"
          :class="{ 'is-active': activeTab === tab.id }"
          :title="tab.label"
          :aria-pressed="activeTab === tab.id"
          :disabled="busy || ((!!replaceFile || !!replacementTask) && tab.id !== 'basic' && tab.id !== 'files')"
          @click="activeTab = tab.id"
        >
          <img class="item-edit__nav-icon" :src="tab.icon" alt="" width="20" height="20" />
          <span class="item-edit__nav-text">{{ tab.short }}</span>
        </button>
      </nav>

      <div class="item-edit__content">
        <div class="item-edit__content-head">
          <h3 class="item-edit__content-title">{{ activeTabLabel }}</h3>
          <p v-if="activeTabDesc" class="item-edit__content-desc">{{ activeTabDesc }}</p>
        </div>

        <div ref="contentBody" class="item-edit__content-body" :inert="busy">
          <p v-if="imageEditNote && activeTab !== 'files'" class="info-note">{{ imageEditNote }}</p>
          <div v-if="toolId" ref="toolPanel" v-show="activeTab === toolId"></div>
          <template v-if="activeTab === 'basic'">
            <div class="asset-summary">
              <span class="asset-format">{{ previewFormatLabel }}</span>
              <span>{{ previewKindLabel }}</span>
              <span>{{ previewSizeText }}</span>
              <span v-if="isImage && cropReady">{{ naturalSizeText }}</span>
              <span v-if="canRevertEdited">编辑版</span>
            </div>
            <div class="item-edit__section">
              <label class="item-edit__field">
                <span>标题</span>
                <Input v-model="titleModel" placeholder="为资源添加标题" />
              </label>
              <div class="item-edit__field">
                <label for="resource-alias">短链接别名</label>
                <Input
                  id="resource-alias"
                  v-model="linkStemModel"
                  placeholder="例如 report_v2.final"
                />
                <p v-if="aliasError" role="alert" class="edit-validation">{{ aliasError }}</p>
                <button
                  v-else-if="shareableShortLinkPreview"
                  type="button"
                  class="alias-link"
                  :title="shareableShortLinkPreview"
                  aria-label="复制短链接"
                  @click="copyShareableShortLink"
                >
                  <span>{{ shareableShortLinkPreview }}</span
                  ><img :src="iconCopy" alt="" width="15" height="15" />
                </button>
              </div>
              <div class="item-edit__field">
                <span>标签</span>
                <div class="tag-picker">
                  <div class="tag-picker__add">
                    <Input
                      v-model="newTagInput"
                      placeholder="输入新标签，回车添加"
                      @keydown.enter.prevent="addNewTag"
                    />
                    <Button type="info" :disabled="!newTagInput.trim()" @click="addNewTag"
                      >添加</Button
                    >
                  </div>
                  <div class="tag-picker__chips">
                    <button
                      v-for="tag in allTagOptions"
                      :key="tag"
                      type="button"
                      class="tag-picker__chip"
                      :class="{ 'is-selected': selectedTags.includes(tag) }"
                      :aria-pressed="selectedTags.includes(tag)"
                      @click="toggleTag(tag)"
                    >
                      {{ tag }}
                    </button>
                  </div>
                </div>
              </div>
              <div v-if="payload?.isLivePhoto" class="info-note">编辑静图时会保留实况视频。</div>
              <div v-if="folderAccessHint" class="info-note">{{ folderAccessHint }}</div>
            </div>
            <DetailsCollapse summary="详细信息">
              <div class="info-grid info-grid--compact">
                <div v-for="row in infoRows" :key="row.label" class="info-row">
                  <span class="info-row__label">{{ row.label }}</span>
                  <div class="info-row__value-wrap">
                    <button
                      v-if="row.copyable"
                      type="button"
                      class="info-link"
                      title="点击复制"
                      @click="copyInfoValue(row.value)"
                    >
                      {{ row.value }}
                    </button>
                    <span v-else class="info-row__value">{{ row.value }}</span>
                  </div>
                </div>
              </div>
            </DetailsCollapse>
            <DetailsCollapse
              v-if="isImage && cropReady && !replaceFile"
              v-model:open="exifOpen"
              summary="镜头信息"
            >
              <div v-if="exifRows.length" class="info-grid info-grid--compact">
                <div v-for="row in exifRows" :key="row.label" class="info-row">
                  <span class="info-row__label">{{ row.label }}</span>
                  <span class="info-row__value">{{ row.value }}</span>
                </div>
              </div>
              <p v-else class="tool-note">暂无镜头信息</p>
            </DetailsCollapse>
          </template>
          <template v-else-if="activeTab === 'files'">
            <div class="item-edit__section file-controls">
              <h4 class="item-edit__sub-title">{{ canRevertEdited ? '当前编辑版' : '原文件' }}</h4>
              <p class="file-controls__name">{{ downloadName }} · {{ previewSizeText }}</p>
              <div class="tool-actions">
                <Button type="info" :icon-src="iconDownload" @click="downloadCurrent"
                  >下载当前文件</Button
                >
                <Button v-if="canRevertEdited" type="info" @click="onOriginalDownload"
                  >下载原件</Button
                >
                <Button v-if="canRevertEdited" type="info" :disabled="busy || !!replacementTask" @click="ask('revert')">
                  {{ isImage ? '还原原图' : '还原原件' }}
                </Button>
              </div>
            </div>
            <div class="item-edit__divider" />
            <div class="item-edit__section file-controls">
              <h4 class="item-edit__sub-title">替换文件</h4>
              <input
                ref="replaceInputRef"
                class="item-edit__file-input"
                type="file"
                @change="onReplaceSelected"
              />
              <button
                type="button"
                class="file-drop"
                :disabled="busy || hasContentChanges || restoringSource || (!!replacementTask && !!replaceFile)"
                @click="openReplacePicker"
                @drop.stop.prevent="chooseReplacement($event.dataTransfer?.files[0])"
              >
                <img :src="iconUpload" width="22" height="22" alt="" />
                <strong>{{ replaceFile?.name || replacementTask?.name || '选择文件或拖到这里' }}</strong>
                <span v-if="replacementTask && !replaceFile">
                  {{ formatFileSize(replacementTask.total) }} · {{ pendingSourceLabel }}
                </span>
                <span v-else-if="replaceFile">
                  {{ formatFileSize(replaceFile.size) }}{{ sourceHint }}
                </span>
                <span v-else>支持同格式文件，默认保留原件</span>
              </button>
              <p v-if="hasContentChanges" class="tool-note">
                请先保存或复原正在编辑的内容，再替换文件。
              </p>
              <template v-if="replaceFile || replacementTask">
                <div v-if="!replacing" class="tool-actions">
                  <Checkbox v-if="canOverwriteOriginal" v-model="replaceOriginal" :disabled="!!replacementTask">
                    覆盖原件
                  </Checkbox>
                  <Button type="info" size="small" @click="cancelReplacement">取消替换</Button>
                </div>
                <p v-if="replaceFile" class="tool-note">
                  {{
                    replaceOriginal
                      ? '确认后会覆盖原件，并移除现有编辑版。'
                      : '将作为编辑版保存，可随时还原原件。'
                  }}
                </p>
              </template>
            </div>
            <template v-if="transferOptions.length">
              <div class="item-edit__divider" />
              <div class="item-edit__field">
                <span>转移到其他画廊</span>
                <div class="item-edit__transfer-row">
                  <Select
                    v-model="transferTargetFolderKey"
                    :options="transferOptions"
                    :menu-z-index="selectMenuZIndex"
                    trigger-label="目标画廊"
                    menu-aria-label="目标画廊选项"
                  />
                  <Button
                    type="info"
                    :disabled="!transferTargetFolderKey || busy || hasPendingChanges || !!replacementTask"
                    @click="ask('transfer')"
                  >
                    {{ transferSubmitting ? '转移中…' : '转移' }}
                  </Button>
                </div>
                <p v-if="hasPendingChanges" class="tool-note">请先保存修改，再转移资源。</p>
              </div>
            </template>
          </template>

          <template v-else-if="activeTab === 'crop'">
            <div v-if="cropSizeRows.length" class="info-grid item-edit__size-info">
              <div v-for="row in cropSizeRows" :key="row.label" class="info-row">
                <span class="info-row__label">{{ row.label }}</span>
                <span class="info-row__value">{{ row.value }}</span>
              </div>
            </div>

            <div class="item-edit__section item-edit__panel-actions">
              <Button type="info" size="small" native-type="button" @click="resetCrop">复原</Button>
            </div>

            <form class="item-edit__section" @submit.prevent="editor.applyCropAspect(cropRatio)">
              <h4 class="item-edit__sub-title">比例预设</h4>
              <div class="item-edit__chip-grid item-edit__ratio-presets">
                <button
                  v-for="ratio in ratioPresets"
                  :key="ratio"
                  type="button"
                  class="item-edit__chip-btn"
                  :class="{ 'is-active': isCropRatioActive(ratio) }"
                  :aria-pressed="isCropRatioActive(ratio)"
                  :disabled="!cropReady"
                  @click="selectCropRatio(ratio)"
                >
                  {{ ratio }}
                </button>
              </div>
              <label class="item-edit__field">
                <span>自定义比例</span>
                <Input v-model="cropRatioText" placeholder="例如 16:9" />
              </label>
              <p v-if="cropRatioText && !validCropRatio" class="item-edit__hint">
                请输入可在原图中框选的宽高比，例如 16:9。
              </p>
              <div class="item-edit__panel-actions">
                <Button type="info" size="small" native-type="submit" :disabled="!validCropRatio"
                  >应用比例</Button
                >
                <Button
                  v-if="!commonRatioSelected"
                  type="info"
                  size="small"
                  :disabled="!validCropRatio"
                  @click="toggleSavedRatio"
                >
                  {{ savedRatioSelected ? '删除比例预设' : '保存比例预设' }}
                </Button>
              </div>
            </form>

            <div class="item-edit__section" @focusout="endCropSizeEdit">
              <h4 class="item-edit__sub-title">选框尺寸（px）</h4>
              <div class="item-edit__size-row">
                <label class="item-edit__size-col">
                  <span class="item-edit__size-label">选框宽</span>
                  <Input
                    :model-value="cropDimensionText('w')"
                    type="number"
                    :disabled="!cropReady"
                    @update:model-value="editCropDimension('w', $event)"
                    @keydown.enter.prevent="endCropSizeEdit"
                  />
                </label>
                <span class="item-edit__size-sep" aria-hidden="true">×</span>
                <label class="item-edit__size-col">
                  <span class="item-edit__size-label">选框高</span>
                  <Input
                    :model-value="cropDimensionText('h')"
                    type="number"
                    :disabled="!cropReady"
                    @update:model-value="editCropDimension('h', $event)"
                    @keydown.enter.prevent="endCropSizeEdit"
                  />
                </label>
              </div>
              <label class="item-edit__field item-edit__field--check">
                <Checkbox
                  :model-value="editor.lockCropAspect.value"
                  :disabled="!cropReady"
                  @update:model-value="toggleCropLock"
                  >锁定宽高比</Checkbox
                >
              </label>
              <p v-if="cropDraft?.text" class="item-edit__hint">
                请输入正整数，选框宽高须在原图 {{ naturalSizeText }} 范围内。
              </p>
              <p v-if="outputSizeText" class="item-edit__hint">
                实际导出尺寸为 {{ outputSizeText }} px
              </p>
            </div>

            <div class="item-edit__section">
              <h4 class="item-edit__sub-title">变换</h4>
              <div class="item-edit__toggle-group item-edit__toggle-group--triple">
                <button
                  type="button"
                  class="item-edit__toggle-btn"
                  :class="{ 'is-active': flipH }"
                  @click="toggleFlipHEdit"
                >
                  水平镜像
                </button>
                <button
                  type="button"
                  class="item-edit__toggle-btn"
                  :class="{ 'is-active': flipV }"
                  @click="toggleFlipVEdit"
                >
                  垂直翻转
                </button>
                <button
                  type="button"
                  class="item-edit__toggle-btn"
                  :class="{ 'is-active': rotationQuarter !== 0 }"
                  @click="rotateImageCCW"
                >
                  逆时针旋转
                </button>
              </div>
              <div class="item-edit__panel-actions">
                <Button type="info" size="small" native-type="button" @click="resetTransformEdit"
                  >重置变换</Button
                >
              </div>
            </div>
          </template>

          <template v-if="activeTab === 'crop'">
            <div class="item-edit__section">
              <h4 class="item-edit__sub-title">尺寸预设</h4>
              <div class="item-edit__preset-grid">
                <button
                  v-for="preset in allSizePresets"
                  :key="preset.id"
                  type="button"
                  class="item-edit__preset-card"
                  :class="{ 'is-custom': preset.custom }"
                  :aria-pressed="
                    editor.presetFrame.value?.w === preset.width &&
                    editor.presetFrame.value?.h === preset.height
                  "
                  :disabled="!cropReady"
                  @click="applySizePreset(preset)"
                >
                  <span class="item-edit__preset-name">
                    {{ preset.label }}
                    <span v-if="preset.custom" class="item-edit__preset-badge">自定义</span>
                  </span>
                  <span class="item-edit__preset-size"
                    >{{ preset.width }} × {{ preset.height }}</span
                  >
                  <span v-if="preset.desc" class="item-edit__preset-desc">{{ preset.desc }}</span>
                  <span
                    v-if="preset.custom"
                    class="item-edit__preset-remove"
                    role="button"
                    tabindex="0"
                    title="删除预设"
                    @click.stop="removeCustomPreset(preset.id)"
                    @keydown.enter.prevent.stop="removeCustomPreset(preset.id)"
                  >
                    删除
                  </span>
                </button>
              </div>
            </div>

            <DetailsCollapse summary="添加自定义预设">
              <label class="item-edit__field">
                <span>预设名称</span>
                <Input v-model="customPresetLabel" type="text" placeholder="例如 我的证件照" />
              </label>
              <div class="item-edit__size-row">
                <label class="item-edit__size-col">
                  <span class="item-edit__size-label">宽</span>
                  <Input v-model="customPresetWidth" type="text" inputmode="numeric" />
                </label>
                <span class="item-edit__size-sep" aria-hidden="true">×</span>
                <label class="item-edit__size-col">
                  <span class="item-edit__size-label">高</span>
                  <Input v-model="customPresetHeight" type="text" inputmode="numeric" />
                </label>
              </div>
              <div class="item-edit__panel-actions">
                <Button type="info" native-type="button" @click="fillCustomPresetFromCurrent"
                  >使用当前</Button
                >
                <Button native-type="button" @click="saveCustomPreset">保存预设</Button>
              </div>
            </DetailsCollapse>
          </template>

          <template v-else-if="activeTab === 'watermark'">
            <label class="item-edit__field">
              <span>水印文字</span>
              <div class="tag-picker__add">
                <Input
                  v-model="watermarkText"
                  type="text"
                  placeholder="例如 LumeHub"
                  @focus="markEditHistory"
                />
                <Button type="info" native-type="button" @click="clearWatermarkView">清空</Button>
              </div>
            </label>

            <div class="item-edit__section">
              <span class="item-edit__field-label">预设</span>
              <div class="item-edit__chip-grid">
                <button
                  v-for="preset in allWatermarkPresets"
                  :key="preset.id"
                  type="button"
                  class="item-edit__chip-btn"
                  :class="{ 'is-custom': preset.custom }"
                  @click="applyWatermarkPreset(preset)"
                >
                  {{ preset.label }}
                  <span
                    v-if="preset.custom"
                    class="item-edit__chip-remove"
                    title="删除"
                    @click.stop="removeCustomWatermark(preset.id)"
                  >
                    ×
                  </span>
                </button>
              </div>
            </div>

            <DetailsCollapse summary="保存当前为自定义预设">
              <div class="tag-picker__add">
                <Input
                  v-model="customWatermarkLabel"
                  type="text"
                  placeholder="预设名称，留空则用当前文字"
                />
                <Button native-type="button" @click="saveCustomWatermarkPreset">保存</Button>
              </div>
            </DetailsCollapse>

            <label class="item-edit__field item-edit__field--slider">
              <span
                >字体大小
                <em>{{ watermarkFontSize > 0 ? `${watermarkFontSize}px` : '自动' }}</em></span
              >
              <RangeSlider
                v-model="watermarkFontSize"
                :min="0"
                :max="120"
                accent-color="#000"
                @pointerdown="markEditHistory"
              />
            </label>
            <label class="item-edit__field item-edit__field--slider">
              <span
                >文字紧凑度 <em>{{ watermarkCompactnessLabel }}</em></span
              >
              <RangeSlider
                v-model="watermarkCompactness"
                :min="50"
                :max="150"
                accent-color="#000"
                @pointerdown="markEditHistory"
              />
            </label>
            <label class="item-edit__field item-edit__field--slider">
              <span
                >透明度 <em>{{ watermarkOpacity }}%</em></span
              >
              <RangeSlider
                v-model="watermarkOpacity"
                :min="10"
                :max="100"
                accent-color="#000"
                @pointerdown="markEditHistory"
              />
            </label>
            <label class="item-edit__field item-edit__field--slider">
              <span
                >旋转 <em>{{ watermarkRotation }}°</em></span
              >
              <RangeSlider
                v-model="watermarkRotation"
                :min="-180"
                :max="180"
                accent-color="#000"
                @pointerdown="markEditHistory"
              />
            </label>
            <label class="item-edit__field">
              <span>位置</span>
              <Select
                v-model="watermarkPosition"
                :options="watermarkPositionOptions"
                :menu-z-index="selectMenuZIndex"
              />
            </label>
            <template v-if="watermarkPosition === 'custom'">
              <label class="item-edit__field item-edit__field--slider">
                <span
                  >水平 <em>{{ watermarkCustomX }}%</em></span
                >
                <RangeSlider
                  v-model="watermarkCustomX"
                  accent-color="#000"
                  @pointerdown="markEditHistory"
                />
              </label>
              <label class="item-edit__field item-edit__field--slider">
                <span
                  >垂直 <em>{{ watermarkCustomY }}%</em></span
                >
                <RangeSlider
                  v-model="watermarkCustomY"
                  accent-color="#000"
                  @pointerdown="markEditHistory"
                />
              </label>
            </template>
          </template>

          <template v-else-if="activeTab === 'export'">
            <p class="item-edit__hint">
              下载原图保留原始文件。下载编辑版会应用当前裁切、水印和质量设置。
              <template v-if="payload?.fileSize">
                当前{{ sourceVersionLabel }}约 {{ formatFileSize(payload.fileSize) }}。
              </template>
            </p>

            <label class="item-edit__field item-edit__field--slider">
              <span
                >图片质量 <em>{{ exportQualitySummaryText }}</em></span
              >
              <RangeSlider
                v-model="exportQualityPercent"
                :min="10"
                :max="100"
                accent-color="#000"
              />
            </label>

            <div class="item-edit__export-estimate" aria-live="polite">
              <span class="item-edit__field-label">预估大小</span>
              <span
                class="item-edit__export-estimate-value"
                :class="{ 'is-loading': exportEstimateLoading }"
              >
                {{ exportEstimateDisplay }}
              </span>
              <p class="item-edit__hint item-edit__hint--tight">
                <template v-if="exportEstimateLoading"
                  >正在生成 {{ exportEstimateFormatHint }} 预览…</template
                >
                <template v-else-if="exportPreviewUrl"
                  >保存和下载将使用当前 {{ exportEstimateFormatHint }} 预览。</template
                >
                <template v-else>暂时无法生成预览，请重试。</template>
              </p>
            </div>

            <div class="item-edit__section">
              <span class="item-edit__field-label">预设</span>
              <div class="item-edit__chip-grid">
                <button
                  v-for="preset in allExportQualityPresets"
                  :key="preset.id"
                  type="button"
                  class="item-edit__chip-btn"
                  :class="{
                    'is-active': isExportQualityPresetActive(preset),
                    'is-custom': preset.custom,
                  }"
                  @click="applyExportQualityPreset(preset)"
                >
                  {{ preset.label }}
                  <span v-if="preset.desc && !preset.custom" class="item-edit__chip-meta">{{
                    preset.desc
                  }}</span>
                  <span
                    v-if="preset.custom"
                    class="item-edit__chip-remove"
                    title="删除"
                    @click.stop="removeCustomExportQuality(preset.id)"
                  >
                    ×
                  </span>
                </button>
              </div>
            </div>

            <DetailsCollapse summary="保存当前为自定义预设">
              <div class="tag-picker__add">
                <Input v-model="customExportLabel" type="text" placeholder="预设名称" />
                <Button native-type="button" @click="saveCustomExportQualityPreset">保存</Button>
              </div>
            </DetailsCollapse>

            <div class="item-edit__panel-actions item-edit__panel-actions--export">
              <Button
                native-type="button"
                :disabled="!cropReady || saving"
                @click="onExportDownload"
              >
                {{ exportEncoding === 'png' ? '下载无损图片' : '下载压缩图片' }}
              </Button>
              <Button
                type="info"
                native-type="button"
                :disabled="saving"
                @click="onOriginalDownload"
              >
                下载原图<span v-if="payload?.fileSize && !payload.useEdited"
                  >（约 {{ formatFileSize(payload.fileSize) }}）</span
                >
              </Button>
            </div>
          </template>
        </div>
        <div class="item-edit__footer">
          <UploadTaskProgress
            v-if="replacementTask"
            class="item-edit__progress"
            :task="replacementTask"
          />
          <p v-if="errorText" class="item-edit__error" role="alert">{{ errorText }}</p>
          <template v-if="canPauseReplacement && replacementTask">
            <Button type="info" @click="cancelReplacement">取消替换</Button>
            <Button @click="uploadQueue.pause(replacementTask.id)">暂停上传</Button>
          </template>
          <template v-else>
            <Button type="info" :disabled="busy" @click="emitClose">关闭</Button>
            <Button
              v-if="replacementTask && !replaceFile && !replacing && !replacementTask.stale"
              :disabled="restoringSource"
              @click="pickReplacementFile"
            >{{ restoringSource ? '正在恢复…' : '重选文件' }}</Button>
            <Button
              v-else-if="!replacementTask?.stale"
              :disabled="busy || !hasPendingChanges || (!!aliasError && activeTab === 'basic') || !!activeTool?.blocked"
              @click="requestSave"
            >
              {{ replacing ? '正在保存…' : saving ? saveLabel : replacementTask ? '继续上传' : '应用编辑' }}
            </Button>
          </template>
        </div>
      </div>

      <section v-if="replacementPreview" class="item-edit__preview item-edit__preview--file">
        <div class="file-preview">
          <img
            v-if="isImage && replacementUrl"
            class="replacement-image"
            :src="replacementUrl"
            alt="待替换图片"
          />
          <video
            v-else-if="previewMediaKind === 'video' && replacementUrl"
            :src="replacementUrl"
            controls
            playsinline
            preload="metadata"
          />
          <audio
            v-else-if="previewMediaKind === 'audio' && replacementUrl"
            :src="replacementUrl"
            controls
            preload="metadata"
          />
          <GalleryFilePreview
            v-else
            :src="replacementPreview.name"
            :file-name="replacementPreview.name"
            :format="previewFormatLabel"
            :media-kind="previewMediaKind"
            :file-size="replacementPreview.size"
          />
          <span v-if="replaceFile">待替换 · {{ replaceFile.name }}</span>
          <span v-else role="status">{{ pendingSourceLabel }}</span>
        </div>
      </section>
      <section v-else-if="isImage" class="item-edit__preview" :inert="busy">
        <div v-if="!cropReady" class="image-loading" role="status">
          {{ imageError || '正在载入图片…' }}
          <Button v-if="imageError" type="info" @click="loadPreview">重试</Button>
        </div>
        <div class="item-edit__preview-head">
          <div class="item-edit__preview-meta">
            <span class="item-edit__preview-dim">
              <span class="item-edit__preview-dim-label">{{ sourceVersionLabel }}</span>
              <span class="item-edit__preview-dim-value">{{ naturalSizeText }}</span>
            </span>
            <span class="item-edit__preview-divider" aria-hidden="true" />
            <span class="item-edit__preview-dim">
              <span class="item-edit__preview-dim-label">裁切</span>
              <span class="item-edit__preview-dim-value">{{ cropSizeText }}</span>
            </span>
            <template v-if="outputSizeText">
              <span class="item-edit__preview-divider" aria-hidden="true" />
              <span class="item-edit__preview-dim">
                <span class="item-edit__preview-dim-label">输出</span>
                <span class="item-edit__preview-dim-value">{{ outputSizeText }}</span>
              </span>
            </template>
          </div>
          <div class="item-edit__preview-toolbar">
            <div class="item-edit__history">
              <button
                type="button"
                class="item-edit__history-btn"
                :disabled="!canUndo"
                title="撤回"
                aria-label="撤回"
                @click="undoEditStep"
              >
                <img :src="iconRevoke" alt="" width="16" height="16" />
              </button>
              <button
                type="button"
                class="item-edit__history-btn item-edit__history-btn--redo"
                :disabled="!canRedo"
                title="重做"
                aria-label="重做"
                @click="redoEditStep"
              >
                <img :src="iconRevoke" alt="" width="16" height="16" />
              </button>
            </div>
            <div v-if="editingCrop" class="item-edit__canvas-zoom">
              <RangeSlider
                :model-value="canvasZoomPercent"
                :min="1"
                :max="400"
                :disabled="!cropReady"
                aria-label="画布缩放"
                :aria-valuetext="canvasZoomPercent + '%'"
                @update:model-value="editor.setCanvasZoom"
              />
              <button
                type="button"
                class="item-edit__zoom-badge"
                title="恢复到 100%"
                :aria-label="`画布缩放 ${canvasZoomPercent}%，恢复到 100%`"
                @click="editor.setCanvasZoom(100)"
              >
                {{ canvasZoomPercent }}%
              </button>
            </div>
            <template
              v-if="(isZoomed || (editingCrop && canvasZoomPercent !== 100)) && !showOutputPreview"
            >
              <span v-if="!editingCrop" class="item-edit__zoom-badge"
                >{{ Math.round(zoom * 100) }}%</span
              >
              <button type="button" class="item-edit__zoom-reset" @click="resetZoomView">
                重置视图
              </button>
            </template>
          </div>
        </div>
        <div
          v-if="showOutputPreview"
          class="item-edit__output-stage"
          :aria-busy="exportEstimateLoading"
        >
          <img v-if="exportPreviewUrl" :src="exportPreviewUrl" alt="输出预览" />
          <span v-else-if="cropReady">{{
            exportEstimateLoading ? '正在生成预览…' : '当前浏览器无法生成预览，请减小裁切范围后再试'
          }}</span>
        </div>
        <div
          v-show="!showOutputPreview"
          class="item-edit__viewport"
          :class="{ 'is-compact-stage': isStackLayout }"
        >
          <div v-if="showPreviewRulers" class="item-edit__ruler-corner" aria-hidden="true">
            <span class="item-edit__ruler-unit">px</span>
          </div>
          <div
            v-if="showPreviewRulers"
            class="item-edit__ruler-band item-edit__ruler-band--top"
            title="向下拖动创建横向辅助线"
            @pointerdown="onTopRulerPointerDown"
          >
            <div class="item-edit__ruler-track" :style="topRulerTrackStyle">
              <span
                v-for="(mark, idx) in topRulerMarks"
                :key="`rt-${idx}`"
                class="item-edit__ruler-tick"
                :class="{ 'is-major': mark.major }"
                :style="{ left: `${mark.pos}px` }"
              >
                <i class="item-edit__ruler-tick-line" />
                <em v-if="mark.label">{{ mark.label }}</em>
              </span>
            </div>
          </div>
          <div
            v-if="showPreviewRulers"
            class="item-edit__ruler-band item-edit__ruler-band--left"
            title="向右拖动创建纵向辅助线"
            @pointerdown="onLeftRulerPointerDown"
          >
            <div
              class="item-edit__ruler-track item-edit__ruler-track--v"
              :style="leftRulerTrackStyle"
            >
              <span
                v-for="(mark, idx) in leftRulerMarks"
                :key="`rl-${idx}`"
                class="item-edit__ruler-tick item-edit__ruler-tick--v"
                :class="{ 'is-major': mark.major }"
                :style="{ top: `${mark.pos}px` }"
              >
                <i class="item-edit__ruler-tick-line" />
                <em v-if="mark.label">{{ mark.label }}</em>
              </span>
            </div>
          </div>
          <div
            ref="stageRef"
            class="item-edit__stage"
            :class="{
              'is-panning': isPanning,
              'is-pinching': isPinching,
              'is-cropping': editingCrop,
              'is-image-selected': editingCrop && cropSelection === 'image',
              'is-frame-selected': editingCrop && cropSelection === 'frame',
            }"
            @wheel.prevent="onStageWheel"
            @contextmenu.prevent
            @pointerdown.capture="onStagePointerCapture"
            @pointermove.capture="onStagePointerCaptureMove"
            @pointerup.capture="onStagePointerCaptureEnd"
            @pointercancel.capture="onStagePointerCaptureEnd"
            @pointerdown="onStagePointerDown"
          >
            <div v-if="cropReady" class="item-edit__guides" aria-hidden="true">
              <div
                v-for="guide in rulerGuides"
                :key="guide.id"
                class="item-edit__guide"
                :class="`item-edit__guide--${guide.axis}`"
                :style="guideLineStyle(guide)"
                title="拖动移动 · 双击删除"
                @pointerdown.stop.prevent="onGuideLinePointerDown($event, guide)"
                @dblclick.stop.prevent="removeRulerGuide(guide.id)"
              />
            </div>
            <div v-if="cropReady" class="item-edit__layer" :style="layerStyle">
              <div
                class="item-edit__layer-inner"
                :class="{ 'is-transform-anim': transformAnimating }"
                :style="layerInnerStyle"
              >
                <canvas
                  ref="canvasRef"
                  class="item-edit__canvas"
                  :aria-label="sourceVersionLabel + '预览'"
                />
                <div
                  v-if="showCropOverlay"
                  class="item-edit__crop"
                  :style="cropBoxStyle"
                  @pointerdown.stop="onCropOverlayPointerDown"
                >
                  <span class="item-edit__crop-shade" aria-hidden="true" />
                  <span class="item-edit__crop-grid" aria-hidden="true" />
                  <span class="item-edit__crop-frame" aria-hidden="true" />
                  <span class="crop-handle crop-handle--nw" />
                  <span class="crop-handle crop-handle--ne" />
                  <span class="crop-handle crop-handle--sw" />
                  <span class="crop-handle crop-handle--se" />
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section
        v-else-if="payload"
        class="item-edit__preview item-edit__preview--file"
        :inert="busy"
      >
        <component
          v-if="toolId && toolPanel"
          :is="tools[toolId]"
          :key="payload.folderKey + '/' + payload.itemId"
          ref="activeTool"
          :panel="toolPanel"
          :payload="payload"
          :active="activeTab === toolId"
          @select="selectTool"
        />
        <div v-else class="file-preview">
          <GalleryFilePreview
            :src="payload.fullSrc"
            :file-name="previewFileName"
            :format="payload.format"
            :media-kind="previewMediaKind"
            :file-size="payload.fileSize"
          />
          <div class="tool-actions">
            <Button type="info" :icon-src="iconDownload" @click="downloadCurrent">下载</Button>
            <Button @click="pickReplacementFile">替换文件</Button>
          </div>
        </div>
      </section>
    </div>
  </Dialog>
  <Dialog
    :open="!!confirmation"
    :title="confirmCopy.title"
    width="360px"
    height="auto"
    :z-index="zIndex + 100"
    :fullscreen-on-mobile="false"
    :confirm-text="confirmCopy.button"
    :cancel-text="confirmation === 'discard' ? '继续编辑' : '取消'"
    @close="cancelConfirm"
    @cancel="cancelConfirm"
    @confirm="confirmAction"
  >
    <p ref="confirmBody" class="edit-confirm">{{ confirmCopy.detail }}</p>
  </Dialog>
</template>

<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  watch,
} from 'vue'
import './editor/tools.scss'
import { editError, resourceFormat, resourceTool, type ResourceTool } from './editor/resourceTools'
import iconFile from '@/assets/icon/File.svg?url'
import iconUpload from '@/assets/icon/upload.svg?url'
import iconCopy from '@/assets/icon/copy.svg?url'
import iconArchive from '@/assets/icon/Compress.svg?url'
import iconEdit from '@/assets/icon/edit.svg?url'
import iconVideo from '@/assets/icon/video.svg?url'
import iconAudio from '@/assets/icon/Audio.svg?url'
import Dialog from '@/components/shared-ui/Dialog.vue'
import Input from '@/components/shared-ui/Input.vue'
import Button from '@/components/shared-ui/Button.vue'
import Checkbox from '@/components/shared-ui/Checkbox.vue'
import Select from '@/components/shared-ui/Select.vue'
import RangeSlider from '@/components/shared-ui/RangeSlider.vue'
import DetailsCollapse from '@/components/shared-ui/DetailsCollapse.vue'
import type { ApiCategoryItem } from '@/api/types'
import { saveResourceEdit, type ResourceEdit, revertCategoryItemEdit } from '@/api/gallery'
import GalleryFilePreview from '@/components/gallery/GalleryFilePreview.vue'
import {
  galleryMediaKindFromUrl,
  galleryExtFromUrl,
  galleryMediaKindLabel,
  type GalleryMediaKind,
} from '@/utils/galleryMedia'
import { formatFileSize } from '@/utils/formatFileSize'
import { readImageExif, exifToDisplayRows, type ExifResult } from '@/utils/imageExif'
import {
  toAbsoluteResourceUrl,
  buildShareableResourceUrl,
  buildShortLinkPreview,
  composeLinkName,
  linkNameExtension,
  resolveEditorOriginalUrl,
  resolveEditorThumbnailUrl,
  resolveLinkStem,
} from '@/utils/resourceUrl'
import iconInformation from '@/assets/icon/information.svg?url'
import iconCropping from '@/assets/icon/cropping.svg?url'
import iconWatermark from '@/assets/icon/watermark.svg?url'
import iconDownload from '@/assets/icon/download.svg?url'
import iconRevoke from '@/assets/icon/revoke.svg?url'
import {
  addCustomSizePreset,
  loadCustomSizePresets,
  removeCustomSizePreset,
} from '@/utils/customSizePresets'
import {
  addCustomWatermarkPreset,
  loadCustomWatermarkPresets,
  removeCustomWatermarkPreset,
} from '@/utils/customWatermarkPresets'
import {
  addCustomExportQualityPreset,
  loadCustomExportQualityPresets,
  removeCustomExportQualityPreset,
} from '@/utils/customExportQualityPresets'
import { buildRulerMarks } from '@/utils/imageRuler'
import {
  commonCropRatios,
  loadCropRatios,
  parseCropRatio,
  saveCropRatios,
} from '@/utils/cropRatioPresets'
import { copyTextToClipboard } from '@/utils/clipboard'
import {
  effectiveFolderAccessPolicy,
  folderAccessPolicyHint,
  folderResourceRequiresViewKey,
  lookupGalleryFolder,
} from '@/utils/galleryAccess'
import { getGalleryViewGrant } from '@/utils/galleryViewGrant'
import { linkNameFromResourceUrl } from '@/views/gallery/utils'
import { useMessageStore } from '@/stores/message'
import { CHUNK_THRESHOLD } from '@/api/upload'
import type { UploadFile } from '@/utils/uploadSource'
import { canPause, useUploadQueue, type ReplacementDraft } from '@/stores/uploadQueue'
import UploadTaskProgress from './UploadTaskProgress.vue'
import { useCategoryNavStore } from '@/stores/categoryNav'
import { GALLERY_TAG_OPTIONS } from '@/stores/gallerySearch'
import {
  IMAGE_PRESETS,
  WATERMARK_PRESETS,
  EXPORT_QUALITY_PRESETS,
  exportQualitySummary,
  isExportPresetActive as matchExportQualityPreset,
  useGalleryImageEditor,
  type SizePreset,
  type WatermarkPreset,
  type ExportQualityPreset,
} from '@/composables/useGalleryImageEditor'

export type GalleryItemEditPayload = {
  folderKey: string
  itemId: string
  categoryName?: string
  fullSrc: string
  /** 列表缩略图（视频封面等） */
  thumbSrc?: string
  originalUrl?: string
  editedUrl?: string
  useEdited?: boolean
  isLivePhoto?: boolean
  liveVideoUrl?: string
  linkName?: string
  shortUrl?: string
  title?: string
  tags?: readonly string[]
  uploadedAt?: string
  updatedAt?: string
  fileSize?: number
  format?: string
  mediaKind?: string
}

const tools = {
  media: defineAsyncComponent(() => import('./editor/MediaEditor.vue')),
  text: defineAsyncComponent(() => import('./editor/TextEditor.vue')),
  office: defineAsyncComponent(() => import('./editor/OfficeEditor.vue')),
  pages: defineAsyncComponent(() => import('./editor/PdfEditor.vue')),
  archive: defineAsyncComponent(() => import('./editor/ArchiveEditor.vue')),
}
type EditTab = 'basic' | 'crop' | 'watermark' | 'export' | 'files' | keyof typeof tools
type InfoRow = { label: string; value: string; copyable?: boolean }

type TransferOption = { label: string; value: string; disabled?: boolean }

const TAB_META: Record<EditTab, { label: string; short: string; icon: string; desc: string }> = {
  basic: { label: '基本信息', short: '基本', icon: iconInformation, desc: '' },
  files: { label: '文件管理', short: '文件', icon: iconFile, desc: '' },
  media: { label: '剪辑', short: '剪辑', icon: iconVideo, desc: '' },
  text: { label: '编辑正文', short: '正文', icon: iconEdit, desc: '' },
  office: { label: '文档文字', short: '文字', icon: iconEdit, desc: '' },
  archive: { label: '压缩包内容', short: '目录', icon: iconArchive, desc: '' },
  pages: { label: '整理页面', short: '页面', icon: iconFile, desc: '' },
  crop: {
    label: '裁切',
    short: '裁切',
    icon: iconCropping,
    desc: '拖选框移动，拖四角调整大小。在图片上拖动或缩放可调整构图，在空白处操作可移动或缩放画布。',
  },
  watermark: { label: '水印', short: '水印', icon: iconWatermark, desc: '文字水印、字号与位置' },
  export: {
    label: '导出',
    short: '导出',
    icon: iconDownload,
    desc: 'JPEG 压缩质量、预设与下载',
  },
}

const props = withDefaults(
  defineProps<{
    open: boolean
    payload: GalleryItemEditPayload | null
    zIndex?: number
    transferOptions?: TransferOption[]
    transferSubmitting?: boolean
  }>(),
  { zIndex: 2700 },
)

const selectMenuZIndex = computed(() => props.zIndex + 50)
const transferOptions = computed(() => props.transferOptions ?? [])
const transferSubmitting = computed(() => props.transferSubmitting === true)
const emit = defineEmits<{
  close: []
  saved: [item: ApiCategoryItem]
  transfer: [targetFolderKey: string]
}>()
const messageStore = useMessageStore()
const uploadQueue = useUploadQueue()
const replacement = computed(() => props.open && props.payload
  ? uploadQueue.replacementFor(props.payload) : undefined)
const replacementTask = computed(() => replacement.value?.task)
const restoringSource = computed(() => replacementTask.value?.status === 'restoring')
const canPauseReplacement = computed(() => !!replacementTask.value && canPause(replacementTask.value))
const replacing = computed(() => canPauseReplacement.value || replacementTask.value?.status === 'saving')
const categoryNavStore = useCategoryNavStore()

const folderAccessContext = computed(() => {
  const fk = props.payload?.folderKey?.trim()
  if (!fk) return null
  return lookupGalleryFolder(categoryNavStore.doc, fk)
})

const folderAccessHint = computed(() => {
  const ctx = folderAccessContext.value
  if (!ctx) return ''
  return folderAccessPolicyHint(effectiveFolderAccessPolicy(ctx.major, ctx.sub))
})

const folderRequiresViewKey = computed(() => {
  const ctx = folderAccessContext.value
  if (!ctx) return false
  return folderResourceRequiresViewKey(ctx.major, ctx.sub)
})

const shareableShortLinkPreview = computed(() => {
  const preview = shortLinkPreview.value
  if (!preview) return ''
  const fk = props.payload?.folderKey?.trim() ?? ''
  const viewKey = folderRequiresViewKey.value && fk ? getGalleryViewGrant(fk) : ''
  return buildShareableResourceUrl(preview, {
    requiresViewKey: folderRequiresViewKey.value,
    viewKey,
  })
})

const activeTab = ref<EditTab>('basic')
const editingCrop = computed(() => activeTab.value === 'crop')
const cropSelection = ref<'image' | 'frame' | 'canvas'>('image')
const editor = useGalleryImageEditor(editingCrop)
const {
  cropReady,
  cropBoxStyle,
  layerStyle,
  layerInnerStyle,
  transformAnimating,
  naturalSizeText,
  cropSizeText,
  outputPixels,
  canvasZoomPercent,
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
  crop,
  zoom,
  isZoomed,
  isPanning,
  isPinching,
  canUndo,
  canRedo,
} = editor
const linkStemModel = ref('')
const titleModel = ref('')
const selectedTags = ref<string[]>([])
const newTagInput = ref('')
const transferTargetFolderKey = ref('')
const activeTool = shallowRef<ResourceTool>()
const toolPanel = ref<HTMLElement>()
const dialogRoot = ref<HTMLElement>()
const confirmBody = ref<HTMLElement>()
const contentBody = ref<HTMLElement>()
const exifOpen = ref(false)
const imageError = ref('')
const replaceOriginal = ref(false)
const replacementUrl = ref('')
const uploadProgress = ref(0)
const busy = computed(() => saving.value || transferSubmitting.value || replacing.value)
const saveLabel = computed(() => {
  if (uploadProgress.value > 0 && uploadProgress.value < 100)
    return '上传 ' + uploadProgress.value + '%'
  return uploadProgress.value === 100 ? '处理中…' : '保存中…'
})
const customPresets = ref(loadCustomSizePresets())
const customPresetLabel = ref('')
const customPresetWidth = ref('')
const customPresetHeight = ref('')
const cropRatioText = ref('')
const customRatios = ref(loadCropRatios())
const ratioPresets = computed(() => [...commonCropRatios, ...customRatios.value])
const cropRatio = computed(() => parseCropRatio(cropRatioText.value))
const commonRatioSelected = computed(() =>
  commonCropRatios.some((r) => parseCropRatio(r) === cropRatio.value),
)
const savedRatioSelected = computed(() =>
  customRatios.value.find((r) => parseCropRatio(r) === cropRatio.value),
)
const validCropRatio = computed(() => {
  const src = editor.sourcePixels.value
  return src && cropRatio.value >= 1 / src.h && cropRatio.value <= src.w
})
function resetCrop() {
  cropRatioText.value = ''
  editor.resetCrop()
  repaint()
}

function toggleCropLock(locked: boolean) {
  editor.recordEditHistory()
  editor.lockCropAspect.value = locked
}

function applySizePreset(preset: SizePreset) {
  cropRatioText.value = ''
  editor.applyPreset(preset)
}

function selectCropRatio(label: string) {
  cropRatioText.value = label
  if (validCropRatio.value) editor.applyCropAspect(cropRatio.value)
}

function isCropRatioActive(label: string) {
  const src = editor.sourcePixels.value
  if (!src || !editor.lockCropAspect.value) return false
  const actual = (crop.value.w * src.w) / (crop.value.h * src.h)
  return Math.abs(actual / parseCropRatio(label) - 1) < 1e-8
}

function toggleSavedRatio() {
  if (!validCropRatio.value || commonRatioSelected.value) return
  const existing = savedRatioSelected.value
  const next = existing
    ? customRatios.value.filter((r) => r !== existing)
    : [...customRatios.value, cropRatioText.value.trim().replace(/\s/g, '').replace('：', ':')]
  try {
    saveCropRatios(next)
    customRatios.value = next
  } catch {
    messageStore.show('无法保存比例预设，请检查浏览器存储权限', 'error')
  }
}

type CropAxis = 'w' | 'h'
const cropDraft = ref<{ axis: CropAxis; text: string } | null>(null)
let cropSizeEditStarted = false

function cropDimensionText(axis: CropAxis) {
  if (cropDraft.value?.axis === axis) return cropDraft.value.text
  return String(editor.cropPixels.value?.[axis] ?? '')
}

function editCropDimension(axis: CropAxis, text: string) {
  if (editor.setCropDimension(axis, Number(text), !cropSizeEditStarted)) {
    if (!editor.lockCropAspect.value) cropRatioText.value = ''
    cropSizeEditStarted = true
    cropDraft.value = null
  } else {
    cropDraft.value = { axis, text }
  }
}

function endCropSizeEdit() {
  cropSizeEditStarted = false
  cropDraft.value = null
}
const customWatermarkPresets = ref(loadCustomWatermarkPresets())
const customWatermarkLabel = ref('')
const customExportQualityPresets = ref(loadCustomExportQualityPresets())
const customExportLabel = ref('')
const exportEstimateBytes = ref<number | null>(null)
const exportEstimateLoading = ref(false)
const exportPreviewUrl = ref('')
let exportPreviewSession = 0
let exportTimer: number | undefined
let sharpnessTimer: number | undefined
let exportBlob: Blob | null = null
let encoding: Promise<Blob | null> | null = null
const replaceFile = shallowRef<UploadFile | null>(null)
const replacementPreview = computed(() => {
  const task = replacementTask.value
  return replaceFile.value ?? (task && { name: task.name, size: task.total })
})
const pendingSourceLabel = computed(() => {
  if (restoringSource.value) return '正在恢复本地文件…'
  if (replacing.value) return '正在保存…'
  return '请重选原文件以续传'
})
const sourceHint = computed(() => {
  const task = replacementTask.value
  if (task?.sourceStorage === 'saving') return ' · 正在缓存续传文件'
  if (task?.sourceStorage === 'memory') return ' · 刷新后需重选文件'
  if (task?.sourceStorage === 'local') return ' · 本地已缓存'
  return (replaceFile.value?.size ?? 0) > CHUNK_THRESHOLD ? ' · 支持断点续传' : ''
})
const replaceInputRef = ref<HTMLInputElement | null>(null)
const saving = ref(false)
const errorText = ref('')
const exifData = ref<ExifResult>({})
const stageRef = ref<HTMLDivElement | null>(null)
const showOutputPreview = computed(() => activeTab.value === 'export')

const stackLayoutMq =
  typeof window !== 'undefined'
    ? window.matchMedia('(max-width: 960px) and (min-height: 521px), (max-width: 659px)')
    : null
const isStackLayout = ref(stackLayoutMq?.matches ?? false)

function syncStackLayout() {
  isStackLayout.value = stackLayoutMq?.matches ?? false
}

const showPreviewRulers = computed(() => cropReady.value && !isStackLayout.value)
const canvasRef = ref<HTMLCanvasElement | null>(null)
let stageResizeObserver: ResizeObserver | null = null

type RulerGuide = { id: string; axis: 'v' | 'h'; pos: number }

const rulerGuides = ref<RulerGuide[]>([])
let rulerGuideDrag: { id: string; axis: 'v' | 'h' } | null = null

const watermarkPositionOptions = [
  { label: '右下角', value: 'bottom-right' },
  { label: '左下角', value: 'bottom-left' },
  { label: '右上角', value: 'top-right' },
  { label: '左上角', value: 'top-left' },
  { label: '居中', value: 'center' },
  { label: '满屏平铺', value: 'tile' },
  { label: '自定义位置', value: 'custom' },
]

const previewMediaKind = computed((): GalleryMediaKind => {
  const p = props.payload
  const fromSource = galleryMediaKindFromUrl(p?.fullSrc ?? '')
  const declared = p?.mediaKind?.trim().toLowerCase()
  if (
    declared === 'image' ||
    declared === 'audio' ||
    declared === 'video' ||
    declared === 'document' ||
    declared === 'archive'
  )
    return declared
  return fromSource
})
const isImage = computed(() => !!props.payload && previewMediaKind.value === 'image')
const supportsThumbnail = computed(() => isImage.value || previewMediaKind.value === 'video')
const previewKindLabel = computed(() => galleryMediaKindLabel(previewMediaKind.value))
const format = computed(() => (props.payload ? resourceFormat(props.payload) : ''))
const previewFormatLabel = computed(() => format.value.toUpperCase() || '—')
const previewSizeText = computed(() => formatFileSize(props.payload?.fileSize))
const previewFileName = computed(() => {
  const p = props.payload
  return p?.title?.trim() || p?.linkName?.trim() || linkNameFromResourceUrl(p?.fullSrc ?? '')
})
const downloadName = computed(() => {
  const p = props.payload
  const stem = p ? resolveLinkStem(p) || p.itemId : 'resource'
  const ext = linkNameExtension(p?.fullSrc ?? '') || linkNameExt.value
  return composeLinkName(stem, ext)
})
const toolId = computed(() => resourceTool(format.value, previewMediaKind.value))
const visibleTabs = computed(() => {
  const ids: EditTab[] = ['basic']
  if (isImage.value) ids.push('crop', 'watermark', 'export')
  else if (toolId.value) ids.push(toolId.value)
  ids.push('files')
  return ids.map((id) => ({
    id,
    ...TAB_META[id],
    icon: id === 'media' && previewMediaKind.value === 'audio' ? iconAudio : TAB_META[id].icon,
  }))
})
function selectTool(active: boolean) {
  if (!busy.value && toolId.value) activeTab.value = active ? toolId.value : 'basic'
}

const showCropOverlay = computed(
  () => cropReady.value && isImage.value && activeTab.value === 'crop',
)

const outputSizeText = computed(() => {
  const size = editor.outputPixels.value
  return size ? `${size.w} × ${size.h}` : ''
})

const exportQualitySummaryText = computed(() =>
  exportQualitySummary(exportQualityPercent.value, exportEncoding.value),
)

const exportEstimateFormatHint = computed(() =>
  exportEncoding.value === 'png' ? 'PNG 无损' : 'JPEG',
)

function isExportQualityPresetActive(preset: ExportQualityPreset): boolean {
  return matchExportQualityPreset(preset, exportQualityPercent.value, exportEncoding.value)
}

const exportEstimateDisplay = computed(() => {
  if (!cropReady.value) return '—'
  if (exportEstimateLoading.value) return '计算中…'
  if (exportEstimateBytes.value == null) return '—'
  return `约 ${formatFileSize(exportEstimateBytes.value)}`
})

const originalAbsoluteUrl = computed(() => {
  const p = props.payload
  return toAbsoluteResourceUrl(p?.originalUrl?.trim() || p?.fullSrc?.trim() || '')
})

const thumbnailAbsoluteUrl = computed(() => {
  const p = props.payload
  if (!p) return ''
  return toAbsoluteResourceUrl(resolveEditorThumbnailUrl(p))
})

const linkNameExt = computed(() => {
  const fromOriginal = linkNameExtension(props.payload?.originalUrl || props.payload?.fullSrc || '')
  if (fromOriginal) return fromOriginal
  return linkNameExtension(props.payload?.linkName || '') || '.jpg'
})

const allSizePresets = computed(() => [...IMAGE_PRESETS, ...customPresets.value])

const watermarkCompactnessLabel = computed(() => {
  const c = watermarkCompactness.value
  if (c === 100) return '标准'
  if (c < 100) return `松散 ${c}%`
  return `紧凑 ${c}%`
})

const allWatermarkPresets = computed(() => [...WATERMARK_PRESETS, ...customWatermarkPresets.value])
const allExportQualityPresets = computed(() => [
  ...EXPORT_QUALITY_PRESETS,
  ...customExportQualityPresets.value,
])

const topRulerMarks = computed(() => {
  const pixels = editor.sourcePixels.value
  const d = editor.baseDisplay.value
  if (!pixels || d.w <= 0) return []
  return buildRulerMarks(pixels.w, d.w * zoom.value)
})

const leftRulerMarks = computed(() => {
  const pixels = editor.sourcePixels.value
  const d = editor.baseDisplay.value
  if (!pixels || d.h <= 0) return []
  return buildRulerMarks(pixels.h, d.h * zoom.value)
})

const topRulerTrackStyle = computed(() => {
  const d = editor.baseDisplay.value
  return {
    width: `${Math.max(0, d.w * zoom.value)}px`,
    marginLeft: `${d.offsetX + editor.panX.value}px`,
  }
})

const leftRulerTrackStyle = computed(() => {
  const d = editor.baseDisplay.value
  return {
    height: `${Math.max(0, d.h * zoom.value)}px`,
    marginTop: `${d.offsetY + editor.panY.value}px`,
  }
})

function clearRulerGuides() {
  rulerGuides.value = []
  endRulerGuideDrag()
}

function nextRulerGuideId() {
  return `guide-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
}

function clampGuidePos(axis: 'v' | 'h', pos: number): number {
  const pixels = editor.sourcePixels.value
  if (!pixels) return 0
  const max = axis === 'v' ? pixels.w : pixels.h
  return Math.min(max, Math.max(0, pos))
}

function roundGuidePos(axis: 'v' | 'h', pos: number): number {
  return clampGuidePos(axis, Math.round(pos))
}

function imageXFromClientX(clientX: number): number {
  const pixels = editor.sourcePixels.value
  const d = editor.baseDisplay.value
  const stage = stageRef.value
  if (!pixels || !stage || d.w <= 0) return 0
  const rect = stage.getBoundingClientRect()
  const rel = clientX - rect.left - d.offsetX - editor.panX.value
  const displayW = d.w * zoom.value
  if (displayW <= 0) return 0
  return clampGuidePos('v', (rel / displayW) * pixels.w)
}

function imageYFromClientY(clientY: number): number {
  const pixels = editor.sourcePixels.value
  const d = editor.baseDisplay.value
  const stage = stageRef.value
  if (!pixels || !stage || d.h <= 0) return 0
  const rect = stage.getBoundingClientRect()
  const rel = clientY - rect.top - d.offsetY - editor.panY.value
  const displayH = d.h * zoom.value
  if (displayH <= 0) return 0
  return clampGuidePos('h', (rel / displayH) * pixels.h)
}

function guideLineStyle(guide: RulerGuide): Record<string, string> {
  const pixels = editor.sourcePixels.value
  const d = editor.baseDisplay.value
  if (!pixels || d.w <= 0 || d.h <= 0) return { display: 'none' }

  if (guide.axis === 'v') {
    const left = d.offsetX + editor.panX.value + (guide.pos / pixels.w) * d.w * zoom.value
    return { left: `${left}px` }
  }
  const top = d.offsetY + editor.panY.value + (guide.pos / pixels.h) * d.h * zoom.value
  return { top: `${top}px` }
}

function endRulerGuideDrag() {
  if (!rulerGuideDrag) return
  rulerGuideDrag = null
  window.removeEventListener('pointermove', onRulerGuidePointerMove)
}

function onRulerGuidePointerMove(event: PointerEvent) {
  if (!rulerGuideDrag) return
  const guide = rulerGuides.value.find((g) => g.id === rulerGuideDrag!.id)
  if (!guide) return
  if (guide.axis === 'v') {
    guide.pos = roundGuidePos('v', imageXFromClientX(event.clientX))
  } else {
    guide.pos = roundGuidePos('h', imageYFromClientY(event.clientY))
  }
}

function onRulerGuidePointerUp(event: PointerEvent) {
  if (!rulerGuideDrag) return
  const guide = rulerGuides.value.find((g) => g.id === rulerGuideDrag!.id)
  const stage = stageRef.value
  if (guide && stage) {
    const rect = stage.getBoundingClientRect()
    const removeH = guide.axis === 'h' && event.clientY < rect.top - 4
    const removeV = guide.axis === 'v' && event.clientX < rect.left - 4
    if (removeH || removeV) removeRulerGuide(guide.id)
  }
  endRulerGuideDrag()
}

function beginRulerGuideDrag(id: string, axis: 'v' | 'h', _pointerId?: number) {
  endRulerGuideDrag()
  rulerGuideDrag = { id, axis }
  window.addEventListener('pointermove', onRulerGuidePointerMove)
  window.addEventListener('pointerup', onRulerGuidePointerUp, { once: true })
  window.addEventListener('pointercancel', onRulerGuidePointerUp, { once: true })
}

function removeRulerGuide(id: string) {
  const index = rulerGuides.value.findIndex((g) => g.id === id)
  if (index >= 0) rulerGuides.value.splice(index, 1)
}

function onTopRulerPointerDown(event: PointerEvent) {
  if (event.button !== 0 || !cropReady.value) return
  event.preventDefault()
  const el = event.currentTarget as HTMLElement
  el.setPointerCapture(event.pointerId)
  const id = nextRulerGuideId()
  rulerGuides.value.push({
    id,
    axis: 'h',
    pos: roundGuidePos('h', imageYFromClientY(event.clientY)),
  })
  beginRulerGuideDrag(id, 'h', event.pointerId)
}

function onLeftRulerPointerDown(event: PointerEvent) {
  if (event.button !== 0 || !cropReady.value) return
  event.preventDefault()
  const el = event.currentTarget as HTMLElement
  el.setPointerCapture(event.pointerId)
  const id = nextRulerGuideId()
  rulerGuides.value.push({
    id,
    axis: 'v',
    pos: roundGuidePos('v', imageXFromClientX(event.clientX)),
  })
  beginRulerGuideDrag(id, 'v', event.pointerId)
}

function onGuideLinePointerDown(event: PointerEvent, guide: RulerGuide) {
  if (event.button !== 0) return
  event.preventDefault()
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  beginRulerGuideDrag(guide.id, guide.axis, event.pointerId)
}

const shortLinkPreview = computed(() => {
  const alias = linkStemModel.value.trim()
  if (!alias) return ''
  return buildShortLinkPreview(alias)
})

const allTagOptions = computed(() => {
  const set = new Set<string>()
  GALLERY_TAG_OPTIONS.forEach((o) => set.add(o.label))
  ;(props.payload?.tags ?? []).forEach((t) => set.add(t))
  selectedTags.value.forEach((t) => set.add(t))
  return [...set]
})

const activeTabLabel = computed(() => TAB_META[activeTab.value].label)
const activeTabDesc = computed(() => TAB_META[activeTab.value].desc)

const canRevertEdited = computed(() => Boolean(props.payload?.useEdited))
const sourceVersionLabel = computed(() => (canRevertEdited.value ? '编辑版' : '原图'))

function normalizedTags(tags: readonly string[] | undefined): string[] {
  return (tags ?? []).map((tag) => tag.trim()).filter(Boolean)
}

const imageEditNote = computed(() => {
  if (format.value === 'svg') return '裁切或添加水印会生成位图，矢量原件会保留。'
  if (format.value === 'gif') return '编辑图片会生成静态版本，原动图会保留。'
  return ''
})
const defaultEncoding = computed(() =>
  ['png', 'svg', 'gif', 'ico'].includes(format.value) ? 'png' : 'jpeg',
)
const hasContentChanges = computed(() => {
  if (!isImage.value) return !!activeTool.value?.dirty
  return (
    cropReady.value &&
    (editor.hasEdits() ||
      exportQualityPercent.value !== 100 ||
      exportEncoding.value !== defaultEncoding.value)
  )
})
const aliasChanged = computed(
  () => !!props.payload && linkStemModel.value.trim() !== resolveLinkStem(props.payload).trim(),
)
const aliasError = computed(() => {
  if (!aliasChanged.value) return ''
  const value = linkStemModel.value.trim()
  if (!value) return '请输入短链接别名'
  if (value === '.' || value === '..' || /[\/\\\u0000-\u001f]/.test(value))
    return '别名不能包含路径或控制字符'
  return ''
})
const hasPendingChanges = computed(() => {
  const p = props.payload
  if (!p) return false
  return (
    aliasChanged.value ||
    titleModel.value.trim() !== (p.title?.trim() ?? '') ||
    JSON.stringify(normalizedTags(selectedTags.value)) !== JSON.stringify(normalizedTags(p.tags)) ||
    !!newTagInput.value.trim() ||
    !!replaceFile.value ||
    hasContentChanges.value
  )
})

function formatDate(iso?: string): string {
  const raw = iso?.trim()
  if (!raw) return '—'
  const t = Date.parse(raw)
  if (Number.isNaN(t)) return raw
  return new Date(t).toLocaleString('zh-CN', { hour12: false })
}

const cropSizeRows = computed(() => {
  const rows: { label: string; value: string }[] = [
    { label: sourceVersionLabel.value, value: naturalSizeText.value },
    { label: '裁切区', value: cropSizeText.value },
  ]
  if (outputSizeText.value) {
    rows.push({ label: '输出', value: outputSizeText.value })
  }
  return rows.filter((r) => r.value && r.value !== '—')
})

const infoRows = computed((): InfoRow[] => {
  const p = props.payload
  const rows: InfoRow[] = [
    { label: '资源 ID', value: p?.itemId || '—', copyable: true },
    { label: '画廊', value: p?.categoryName?.trim() || p?.folderKey || '—' },
    { label: '上传时间', value: formatDate(p?.uploadedAt) },
    { label: '更新时间', value: formatDate(p?.updatedAt) },
    { label: '原版链接', value: originalAbsoluteUrl.value, copyable: true },
  ]
  if (canRevertEdited.value && p)
    rows.push({ label: '编辑版链接', value: toAbsoluteResourceUrl(p.fullSrc), copyable: true })
  if (supportsThumbnail.value && p?.thumbSrc && p.thumbSrc !== p.fullSrc) {
    rows.push({ label: '缩略图链接', value: thumbnailAbsoluteUrl.value, copyable: true })
  }
  return rows
})

const exifRows = computed(() => {
  const img = editor.sourceImg.value
  return exifToDisplayRows(
    exifData.value,
    img ? { w: img.naturalWidth, h: img.naturalHeight } : undefined,
  )
})

type Confirmation = 'discard' | 'transfer' | 'overwrite' | 'revert'
const confirmation = ref<Confirmation>()
const confirmCopy = computed(() => {
  const name = transferOptions.value.find((o) => o.value === transferTargetFolderKey.value)?.label
  switch (confirmation.value) {
    case 'transfer':
      return {
        title: '转移资源',
        detail: '转移到「' + name + '」后，将使用目标画廊的访问权限。',
        button: '确认转移',
      }
    case 'overwrite':
      return {
        title: '覆盖原文件？',
        detail: '现有原件和编辑版都将被替换。此操作无法撤回。',
        button: '确认覆盖',
      }
    case 'revert':
      return {
        title: '还原原件？',
        detail: '画廊将重新显示原文件，本次未保存的修改会丢失。',
        button: '确认还原',
      }
    default:
      if (replacementTask.value?.stale) return {
        title: '关闭编辑器？',
        detail: '资源已变更，旧进度已失效。关闭后请从画廊重新打开资源。',
        button: '确认关闭',
      }
      if (replacementTask.value) return {
        title: '保留上传进度并关闭？',
        detail: replacementTask.value.draftStorage === 'memory'
          ? '浏览器无法写入本地存储。文件、进度和草稿仅在本页保留，刷新后会丢失。'
          : replacementTask.value.sourceStorage === 'local'
            ? '已保留文件、上传进度和基本资料。在此浏览器重新打开该资源，点击「继续上传」即可。'
            : replacementTask.value.sourceStorage === 'saving'
              ? '关闭后会继续缓存文件。缓存完成前刷新页面，可能需要重选文件。'
              : '进度和基本资料会保留在此浏览器。文件未能缓存，刷新后需重选原文件。',
        button: '保留进度并关闭',
      }
      return { title: '放弃未保存的修改？', detail: '关闭后，本次修改将丢失。', button: '放弃修改' }
  }
})
function ask(kind: Confirmation) {
  if (busy.value && !(kind === 'discard' && canPauseReplacement.value)) return
  confirmation.value = kind
  void nextTick(() =>
    confirmBody.value
      ?.closest('[role="dialog"]')
      ?.querySelector<HTMLButtonElement>('.dialog-actions button')
      ?.focus({ preventScroll: true }),
  )
}
function cancelConfirm() {
  confirmation.value = undefined
  void nextTick(() => dialogRoot.value?.focus({ preventScroll: true }))
}
function confirmAction() {
  const kind = confirmation.value
  cancelConfirm()
  if (kind === 'discard') emit('close')
  if (kind === 'revert') void onRevertEdited()
  if (kind === 'overwrite') void onSave()
  if (kind === 'transfer' && !hasPendingChanges.value)
    emit('transfer', transferTargetFolderKey.value)
}
function emitClose() {
  if (busy.value && !canPauseReplacement.value) return
  if (confirmation.value) cancelConfirm()
  else if (hasPendingChanges.value) ask('discard')
  else emit('close')
}
function onShortcut(e: KeyboardEvent) {
  if (!props.open || e.isComposing || e.defaultPrevented) return
  const panel = (confirmation.value ? confirmBody.value : dialogRoot.value)?.closest<HTMLElement>(
    '[role="dialog"]',
  )
  if (!panel) return
  // The underlying viewer also listens for arrows and Escape on window.
  if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') e.stopPropagation()
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    requestSave()
    return
  }
  const menu = panel.querySelector<HTMLButtonElement>('.ui-select__trigger[aria-expanded="true"]')
  if (e.key === 'Escape') {
    e.stopPropagation()
    e.preventDefault()
    if (menu) {
      menu.click()
      menu.focus({ preventScroll: true })
    } else emitClose()
    return
  }
  if (e.key !== 'Tab' || menu) return
  const controls = Array.from(
    panel.querySelectorAll<HTMLElement>(
      'a[href],button,input,textarea,select,[contenteditable="true"],[tabindex],audio[controls],video[controls]',
    ),
  ).filter(
    (el) =>
      !el.matches(':disabled, [tabindex="-1"]') &&
      !el.closest('[inert]') &&
      el.getClientRects().length,
  )
  const first = controls[0]
  const last = controls.at(-1)
  if (!first || !last) return
  if (
    !panel.contains(document.activeElement) ||
    document.activeElement === (e.shiftKey ? first : last)
  ) {
    e.preventDefault()
    ;(e.shiftKey ? last : first).focus()
  }
}

function currentReplacementDraft(): ReplacementDraft {
  return {
    title: titleModel.value,
    linkStem: linkStemModel.value,
    tags: [...selectedTags.value],
    pendingTag: newTagInput.value,
  }
}

function resetForm() {
  cropSelection.value = 'image'
  activeTab.value = replacementTask.value ? 'files' : 'basic'
  const draft = replacement.value?.draft
  linkStemModel.value = draft?.linkStem ?? resolveLinkStem(props.payload ?? {})
  titleModel.value = draft?.title ?? props.payload?.title?.trim() ?? ''
  selectedTags.value = [...(draft?.tags ?? props.payload?.tags ?? [])]
  newTagInput.value = draft?.pendingTag ?? ''
  transferTargetFolderKey.value = ''
  customPresets.value = loadCustomSizePresets()
  customPresetLabel.value = ''
  customPresetWidth.value = ''
  customPresetHeight.value = ''
  cropRatioText.value = ''
  customRatios.value = loadCropRatios()
  endCropSizeEdit()
  customWatermarkPresets.value = loadCustomWatermarkPresets()
  customWatermarkLabel.value = ''
  customExportQualityPresets.value = loadCustomExportQualityPresets()
  customExportLabel.value = ''
  clearReplacement()
  errorText.value = ''
  exifData.value = {}
  exifOpen.value = false
  imageError.value = ''
  confirmation.value = undefined
  clearRulerGuides()
  editor.resetTransformState()
  exportEncoding.value = defaultEncoding.value
  clearExportPreview()
}

function fullLinkName(): string {
  return composeLinkName(linkStemModel.value, linkNameExt.value)
}

async function copyInfoValue(raw: string) {
  const text = raw.trim()
  if (!text || text === '—') return
  const ok = await copyTextToClipboard(text)
  messageStore.show(ok ? '已复制到剪贴板' : '复制失败', ok ? 'success' : 'error')
}

async function copyShareableShortLink() {
  const url = shareableShortLinkPreview.value.trim()
  if (!url) return
  const ok = await copyTextToClipboard(url)
  if (!ok) {
    messageStore.show('复制失败', 'error')
    return
  }
  const fk = props.payload?.folderKey?.trim() ?? ''
  const needsKey = folderRequiresViewKey.value
  const hasGrant = needsKey && fk ? Boolean(getGalleryViewGrant(fk)) : true
  if (needsKey && !hasGrant) {
    messageStore.show('链接已复制；加密相册需在链接后加 ?k=查看密码', 'success')
    return
  }
  messageStore.show('链接已复制', 'success')
}

function markEditHistory() {
  editor.recordEditHistory()
}

function undoEditStep() {
  if (!editor.undoEdit()) return
  repaint()
}

function redoEditStep() {
  if (!editor.redoEdit()) return
  repaint()
}

function resetTransformEdit() {
  editor.recordEditHistory()
  resetTransform()
}

function toggleFlipHEdit() {
  editor.toggleFlipHorizontal(repaint)
}

function toggleFlipVEdit() {
  editor.toggleFlipVertical(repaint)
}

function resetZoomView() {
  if (editingCrop.value) editor.setCanvasZoom(100)
  editor.resetZoom()
  repaint()
}

function onStagePointerCapture(event: PointerEvent) {
  editor.onStagePointerCaptureDown(event, stageRef.value)
  if (editingCrop.value && isPinching.value && cropSelection.value === 'frame')
    cropSelection.value = 'image'
}

function onStagePointerCaptureMove(event: PointerEvent) {
  editor.onStagePointerCaptureMove(event, stageRef.value)
}

function onStagePointerCaptureEnd(event: PointerEvent) {
  editor.onStagePointerCaptureEnd(event, stageRef.value)
}

function onStagePointerDown(event: PointerEvent) {
  if (editingCrop.value)
    cropSelection.value = editor.isCanvasBackground(event.target) ? 'canvas' : 'image'
  editor.onStagePanPointerDown(event)
}

function onCropOverlayPointerDown(event: PointerEvent) {
  if (isPinching.value) return
  if (event.button === 2) {
    onStagePointerDown(event)
    return
  }
  if (event.button === 0) {
    cropSelection.value = 'frame'
    editor.onCropPointerDown(event)
  }
}

function toggleTag(tag: string) {
  const idx = selectedTags.value.indexOf(tag)
  if (idx >= 0) {
    selectedTags.value = selectedTags.value.filter((t) => t !== tag)
  } else {
    selectedTags.value = [...selectedTags.value, tag]
  }
}

function addNewTag() {
  const tag = newTagInput.value.trim()
  if (!tag) return
  if (!selectedTags.value.includes(tag)) {
    selectedTags.value = [...selectedTags.value, tag]
  }
  newTagInput.value = ''
}

const canOverwriteOriginal = computed(() => {
  if (!replaceFile.value || !props.payload) return false
  return galleryExtFromUrl(replaceFile.value.name) === galleryExtFromUrl(originalAbsoluteUrl.value)
})
function openReplacePicker() {
  if (restoringSource.value) return
  replaceInputRef.value?.click()
}
async function pickReplacementFile() {
  activeTab.value = 'files'
  await nextTick()
  openReplacePicker()
}
function cancelReplacement() {
  const task = replacementTask.value
  if (task?.status === 'saving') return
  if (task && props.payload) void uploadQueue.cancel(task.id, props.payload)
  clearReplacement()
  errorText.value = ''
}
function clearReplacement() {
  if (replacementUrl.value) URL.revokeObjectURL(replacementUrl.value)
  replacementUrl.value = ''
  replaceFile.value = null
  replaceOriginal.value = false
}
function chooseReplacement(file?: UploadFile) {
  if (!file || hasContentChanges.value || busy.value || restoringSource.value) return
  if (replacementTask.value && replaceFile.value) return
  const task = replacementTask.value
  if (task && (file.name !== task.name || file.size !== task.total)) {
    errorText.value = '请选择上次替换的文件，或先取消替换'
    return
  }
  errorText.value = ''
  if (!file.size) {
    errorText.value = '不能使用空文件替换'
    return
  }
  const ext = galleryExtFromUrl(file.name)
  if (!ext || (ext !== format.value && ext !== galleryExtFromUrl(originalAbsoluteUrl.value))) {
    errorText.value = '请选择与原件或当前版本相同格式的文件'
    return
  }
  clearReplacement()
  if (task?.status === 'waiting' && file instanceof File)
    uploadQueue.reattachReplacement(task.id, file)
  replaceFile.value = file
  replaceOriginal.value = replacement.value?.overwrite ?? false
  const preview = file instanceof File ? file : file.poster
  if (preview && (isImage.value || ['video', 'audio'].includes(previewMediaKind.value)))
    replacementUrl.value = URL.createObjectURL(preview)
}
function onReplaceSelected(e: Event) {
  const input = e.target as HTMLInputElement
  chooseReplacement(input.files?.[0])
  input.value = ''
}
function downloadCurrent() {
  if (!props.payload) return
  const a = document.createElement('a')
  a.href = props.payload.fullSrc
  a.download = downloadName.value
  a.click()
}

function rotateImageCCW() {
  editor.rotateCCW(repaint)
}

function resetTransform() {
  flipH.value = false
  flipV.value = false
  rotationQuarter.value = 0
  repaint()
}

function applyWatermarkPreset(preset: WatermarkPreset) {
  editor.applyWatermarkPreset(preset)
  repaint()
}

function clearWatermarkView() {
  editor.clearWatermark()
  repaint()
}

function fillCustomPresetFromCurrent() {
  const size = editor.outputPixels.value
  if (!size) return
  customPresetWidth.value = String(size.w)
  customPresetHeight.value = String(size.h)
}

function saveCustomPreset() {
  const width = Number.parseInt(customPresetWidth.value.trim(), 10)
  const height = Number.parseInt(customPresetHeight.value.trim(), 10)
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
    errorText.value = '请输入有效的预设宽高'
    return
  }
  const label = customPresetLabel.value.trim() || '自定义预设'
  customPresets.value = addCustomSizePreset({
    label,
    width,
    height,
    desc: '自定义预设',
  })
  customPresetLabel.value = ''
  errorText.value = ''
}

function removeCustomPreset(id: string) {
  customPresets.value = removeCustomSizePreset(id)
}

function saveCustomWatermarkPreset() {
  const label = customWatermarkLabel.value.trim() || watermarkText.value.trim() || '自定义水印'
  if (!watermarkText.value.trim()) {
    errorText.value = '请先填写水印文字'
    return
  }
  customWatermarkPresets.value = addCustomWatermarkPreset(editor.snapshotWatermarkPreset(label))
  customWatermarkLabel.value = ''
  errorText.value = ''
  messageStore.show('已保存水印预设', 'success')
}

function removeCustomWatermark(id: string) {
  customWatermarkPresets.value = removeCustomWatermarkPreset(id)
}

function setExportPreview(blob: Blob | null) {
  const previous = exportPreviewUrl.value
  exportPreviewUrl.value = blob ? URL.createObjectURL(blob) : ''
  exportEstimateBytes.value = blob?.size ?? null
  if (previous) URL.revokeObjectURL(previous)
}

function clearExportPreview() {
  exportPreviewSession++
  clearTimeout(exportTimer)
  exportEstimateLoading.value = false
  exportBlob = null
  setExportPreview(null)
}

// A slider drag can produce dozens of values. Encode the latest one at full
// resolution, sharing a single render with Download and Apply.
async function currentExport(session = exportPreviewSession): Promise<Blob | null> {
  while (encoding) await encoding
  if (session !== exportPreviewSession) return null
  if (exportBlob) return exportBlob
  const task = editor.renderEditedBlob().catch(() => null)
  encoding = task
  try {
    const result = await task
    if (session !== exportPreviewSession) return null
    exportBlob = result
    setExportPreview(result)
    return result
  } finally {
    encoding = null
    if (session === exportPreviewSession) exportEstimateLoading.value = false
  }
}

function refreshExportPreview() {
  clearTimeout(exportTimer)
  const session = ++exportPreviewSession
  exportBlob = null
  exportEstimateLoading.value = true
  exportTimer = window.setTimeout(() => {
    void currentExport(session)
  }, 100)
}

async function buildImageFile(filename: string) {
  if (!showOutputPreview.value) return editor.buildEditedFile(filename)
  clearTimeout(exportTimer)
  const blob = await currentExport()
  return blob ? editor.buildEditedFile(filename, blob) : null
}

function applyExportQualityPreset(preset: ExportQualityPreset) {
  exportQualityPercent.value = preset.percent
  if (preset.encoding) {
    exportEncoding.value = preset.encoding
  } else if (preset.percent < 100) {
    exportEncoding.value = 'jpeg'
  }
  errorText.value = ''
}

function saveCustomExportQualityPreset() {
  const label = customExportLabel.value.trim() || `${exportQualityPercent.value}%`
  const next: ExportQualityPreset = {
    id: `custom-export-${Date.now()}`,
    label,
    percent: exportQualityPercent.value,
    encoding: exportQualityPercent.value >= 100 ? exportEncoding.value : 'jpeg',
    custom: true,
  }
  customExportQualityPresets.value = addCustomExportQualityPreset(next)
  customExportLabel.value = ''
  errorText.value = ''
  messageStore.show('已保存导出质量预设', 'success')
}

function removeCustomExportQuality(id: string) {
  customExportQualityPresets.value = removeCustomExportQualityPreset(id)
}

async function onExportDownload() {
  const payload = props.payload
  if (!payload || !isImage.value) return
  if (!cropReady.value) {
    errorText.value = '请等待图片加载完成'
    return
  }
  saving.value = true
  errorText.value = ''
  try {
    const name = fullLinkName() || payload.linkName || 'export.jpg'
    const file = await buildImageFile(name)
    if (!file) throw new Error('无法生成导出文件')
    const url = URL.createObjectURL(file)
    const a = document.createElement('a')
    a.href = url
    a.download = file.name
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
    messageStore.show('已开始下载', 'success')
  } catch (e) {
    errorText.value = e instanceof Error ? e.message : '下载失败'
  } finally {
    saving.value = false
  }
}

function onOriginalDownload() {
  const payload = props.payload
  if (!payload) return
  const url = (payload.originalUrl?.trim() || resolveEditorOriginalUrl(payload)).trim()
  if (!url) return
  const a = document.createElement('a')
  a.href = url
  a.download = payload.linkName || linkNameFromResourceUrl(payload.shortUrl || payload.fullSrc)
  a.target = '_blank'
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
  messageStore.show('已开始下载', 'success')
}

function onStageWheel(event: WheelEvent) {
  if (editingCrop.value)
    cropSelection.value = editor.isCanvasBackground(event.target) ? 'canvas' : 'image'
  editor.onStageWheel(event, stageRef.value)
}

let paintFrame = 0
function repaint() {
  if (showOutputPreview.value || paintFrame) return
  paintFrame = requestAnimationFrame(() => {
    paintFrame = 0
    if (props.open && cropReady.value && !showOutputPreview.value)
      editor.paintStage(canvasRef.value, stageRef.value)
  })
}
let previewRequest: AbortController | undefined
async function loadPreview() {
  previewRequest?.abort()
  const p = props.payload
  if (!p || !isImage.value) return
  const controller = (previewRequest = new AbortController())
  imageError.value = ''
  const src = p.fullSrc.trim()
  if (!src || src.includes('/thumb/')) {
    imageError.value = '未找到完整图片，请刷新后重试'
    return
  }
  try {
    await editor.loadSourceImage(toAbsoluteResourceUrl(src), controller.signal)
    if (controller.signal.aborted) return
    editor.clearEditHistory()
    await nextTick()
    repaint()
  } catch {
    if (!controller.signal.aborted)
      imageError.value = '此图片无法在浏览器中打开，可以下载或替换文件'
  }
}
watch(exifOpen, async (open) => {
  if (!open || !props.payload || format.value !== 'jpg') return
  const signal = previewRequest?.signal
  const data = await readImageExif(toAbsoluteResourceUrl(props.payload.fullSrc), signal)
  if (!signal?.aborted) exifData.value = data
})
async function onRevertEdited() {
  const payload = props.payload
  if (!payload || busy.value) return
  saving.value = true
  errorText.value = ''
  try {
    const result = await revertCategoryItemEdit(payload)
    emit('saved', result)
    emit('close')
  } catch (e) {
    errorText.value = editError(e, '还原失败，请重试')
  } finally {
    saving.value = false
  }
}
function requestSave() {
  if (!hasPendingChanges.value || busy.value || activeTool.value?.blocked || confirmation.value)
    return
  if (aliasError.value) {
    activeTab.value = 'basic'
    return
  }
  if (replacementTask.value?.stale) return
  if (replacementTask.value && !replaceFile.value) {
    void pickReplacementFile()
    return
  }
  if (replaceFile.value && replaceOriginal.value) ask('overwrite')
  else void onSave()
}

function finishSave(result: ApiCategoryItem) {
  emit('saved', result)
  emit('close')
}

async function onSave() {
  const payload = props.payload
  if (!payload || busy.value) return
  addNewTag()
  saving.value = true
  uploadProgress.value = 0
  errorText.value = ''
  try {
    const fields = {
      linkName: aliasChanged.value ? fullLinkName() : undefined,
      title: titleModel.value.trim(),
      tags: [...selectedTags.value],
    }
    let edit: ResourceEdit | undefined
    if (replaceFile.value) {
      const replace = replaceOriginal.value && canOverwriteOriginal.value
      activeTab.value = 'files'
      uploadQueue.saveReplacement(
        replaceFile.value,
        { target: payload, saveMode: replace ? 'replace' : 'edit', fields },
        currentReplacementDraft(),
        finishSave,
      )
      return
    } else if (isImage.value && hasContentChanges.value) {
      const file = await buildImageFile(downloadName.value)
      if (!file) throw new Error('无法生成编辑文件')
      edit = { file }
    } else if (activeTool.value?.dirty) {
      edit = await activeTool.value.build()
    }
    const result = await saveResourceEdit(payload, fields, edit, (progress) => {
      uploadProgress.value = progress
    })
    finishSave(result)
  } catch (e) {
    const fallback =
      toolId.value === 'media'
        ? '剪辑失败，请检查视频或音频格式和选段'
        : toolId.value === 'archive'
          ? '无法保存压缩包，请检查文件路径和重名项'
          : '保存失败，请重试'
    errorText.value = editError(e, fallback)
  } finally {
    saving.value = false
    uploadProgress.value = 0
  }
}
watch(
  () => [props.open, props.payload?.folderKey, props.payload?.itemId] as const,
  async ([open], _, onCleanup) => {
    previewRequest?.abort()
    if (!open || !props.payload) return
    const target = props.payload
    resetForm()
    // Start after hydration so switching resources cannot overwrite a draft
    // with values from the previous form or with the server's defaults.
    const stopDraft = watch([titleModel, linkStemModel, selectedTags, newTagInput], () => {
      const task = replacementTask.value
      if (task && !task.stale && !replacing.value)
        uploadQueue.updateReplacementDraft(task.id, currentReplacementDraft())
    }, { flush: 'sync' })
    // When a task was restored asynchronously, bind the cached source without
    // opening a picker or starting a transfer. Overwrites still need confirmation.
    const stopSource = watch(() => replacement.value?.file, file => {
      if (file && !replaceFile.value) chooseReplacement(file)
    }, { immediate: true })
    onCleanup(() => {
      stopSource()
      stopDraft()
      uploadQueue.detachReplacement(target)
      clearReplacement()
    })
    await nextTick()
    dialogRoot.value?.focus({ preventScroll: true })
    if (!replacementTask.value) await loadPreview()
  },
  { immediate: true },
)
watch(() => replacementTask.value?.status, (status, previous) => {
  if (!props.open || !previous) return
  if (!status || status === 'waiting') {
    clearReplacement()
    if (!status && !cropReady.value) void loadPreview()
  }
})
watch(activeTab, () => {
  if (contentBody.value) contentBody.value.scrollTop = 0
})
watch(
  stageRef,
  () => {
    bindStageResizeObserver()
    repaint()
  },
  { flush: 'post' },
)

watch(
  () => activeTab.value,
  (_, prev) => {
    if (!props.open || !isImage.value) return
    if (prev === 'crop') {
      editor.resetZoom()
    }
    nextTick(() => repaint())
  },
)

watch([zoom, canvasZoomPercent], () => {
  if (!cropReady.value || showOutputPreview.value) return
  clearTimeout(sharpnessTimer)
  sharpnessTimer = window.setTimeout(repaint, 110)
})
watch(crop, () => {
  if (watermarkText.value.trim()) repaint()
})

watch(exportQualityPercent, (pct) => {
  if (!props.open || !isImage.value) return
  if (pct < 100) exportEncoding.value = 'jpeg'
})

watch(
  [
    () => props.open,
    activeTab,
    crop,
    exportQualityPercent,
    exportEncoding,
    outputPixels,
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
    cropReady,
  ],
  () => {
    if (props.open && isImage.value && showOutputPreview.value && cropReady.value) {
      void refreshExportPreview()
    } else {
      clearExportPreview()
    }
  },
  { flush: 'post' },
)

watch(
  [
    watermarkText,
    watermarkOpacity,
    watermarkRotation,
    watermarkPosition,
    watermarkCustomX,
    watermarkCustomY,
    watermarkFontSize,
    watermarkCompactness,
  ],
  () => {
    if (!props.open || !isImage.value) return
    repaint()
  },
)

function bindStageResizeObserver() {
  if (typeof ResizeObserver === 'undefined') return
  if (!stageResizeObserver) {
    stageResizeObserver = new ResizeObserver(() => {
      if (props.open && isImage.value) repaint()
    })
  }
  stageResizeObserver.disconnect()
  const stage = stageRef.value
  if (stage) stageResizeObserver.observe(stage)
}

onMounted(() => {
  document.addEventListener('keydown', onShortcut)
  syncStackLayout()
  stackLayoutMq?.addEventListener('change', onStackLayoutChange)
  bindStageResizeObserver()
})

function onStackLayoutChange() {
  syncStackLayout()
  if (props.open && isImage.value) {
    nextTick(() => repaint())
  }
}

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      editor.clearStageInteraction()
      return
    }
    await nextTick()
    bindStageResizeObserver()
    if (isImage.value) repaint()
  },
)

watch(isStackLayout, () => {
  if (!props.open || !isImage.value) return
  nextTick(() => repaint())
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onShortcut)
  clearTimeout(sharpnessTimer)
  previewRequest?.abort()
  cancelAnimationFrame(paintFrame)
  clearReplacement()
  editor.clearStageInteraction()
  editor.sourceImg.value = null
  clearExportPreview()
  stackLayoutMq?.removeEventListener('change', onStackLayoutChange)
  clearRulerGuides()
  editor.onCropPointerUp()
  editor.onStagePanPointerUp()
  stageResizeObserver?.disconnect()
})
</script>

<style scoped lang="scss">
$item-edit-accent: #000;
$item-edit-text: #1d1d1f;
$item-edit-muted: #888;
$item-edit-border: #e5e5e5;
$item-edit-surface: #eeeeee;
$item-edit-radius: 6px;
$item-edit-guide-green: rgba(72, 199, 104, 0.95);
$item-edit-crop-accent: #5fd68a;
$item-edit-crop-accent-soft: rgba(95, 214, 138, 0.45);
$item-edit-crop-line: rgba(255, 255, 255, 0.94);
$item-edit-crop-shade: rgba(5, 7, 11, 0.64);

.edit-heading {
  margin-right: 44px;
  display: flex;
  gap: 16px;
  align-items: center;
  font-size: 17px;
  line-height: 1.5;
  white-space: nowrap;
  strong {
    flex: none;
  }
  &__name {
    padding-left: 16px;
    border-left: 1px solid #ddd;
    color: #656565;
    font-size: 13px;
    font-weight: 400;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  &__state {
    flex: none;
    background: #f0f0f1;
    border-radius: 5px;
    padding: 3px 8px;
    font-size: 11px;
    font-weight: 500;
  }
}
.edit-confirm {
  padding: 0 6px 12px;
  font-size: 14px;
  line-height: 1.65;
  color: #595959;
}
.item-edit {
  display: grid;
  grid-template-columns: 78px clamp(320px, 26vw, 388px) minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  height: 100%;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  outline: none;
  background: #fff;
  border-top: 1px solid $item-edit-border;
  color: $item-edit-text;
  :focus-visible {
    outline: 2px solid #767676;
    outline-offset: 2px;
  }
}

.item-edit.is-basic-tab .item-edit__preview-head {
  display: none;
}

.item-edit__nav-rail {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 16px 8px;
  overflow-y: auto;
  background: #fff;
  border-right: 1px solid $item-edit-border;
}
.item-edit__nav-btn {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 60px;
  gap: 6px;
  padding: 10px 4px;
  border: none;
  border-radius: 8px;
  background: transparent;
  cursor: pointer;
  color: #727272;
  font: inherit;
  transition:
    background 0.15s ease,
    color 0.15s ease;
  &:hover:not(:disabled) {
    background: #f4f4f5;
    color: #222;
  }
  &:disabled {
    opacity: 0.4;
    cursor: default;
  }
  &.is-active,
  &.is-active:hover:not(:disabled) {
    background: #eeeef0;
    color: #111;
  }
}

.item-edit__nav-icon {
  display: block;
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  object-fit: contain;
  opacity: 0.55;
  transition:
    opacity 0.18s ease,
    filter 0.18s ease;
}

.item-edit__nav-btn:hover .item-edit__nav-icon,
.item-edit__nav-btn.is-active .item-edit__nav-icon {
  opacity: 1;
  filter: brightness(0);
}

.item-edit__nav-text {
  font-size: 11px;
  font-weight: 600;
  line-height: 1.2;
}

.item-edit__content {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: #fff;
  min-width: 0;
  overflow: hidden;
}

.item-edit__content-head {
  padding: 20px 22px 0;
}

.item-edit__content-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  color: $item-edit-accent;
}

.item-edit__content-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: $item-edit-muted;
  line-height: 1.45;
}

.item-edit__content-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 14px 22px 18px;
  overscroll-behavior: contain;
  scrollbar-width: thin;
}

.item-edit__progress {
  flex: 1 0 100%;
  --upload-caption-size: 12px;
  --upload-caption-wrap: normal;
}

.item-edit__footer {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 14px 20px;
  border-top: 1px solid #ebebeb;
  background: #fff;
  .ui-button:last-child {
    min-width: 104px;
  }
  .item-edit__error {
    max-height: min(64px, 8dvh);
  }
}

.item-edit__section {
  margin-bottom: 16px;
}

.item-edit__divider {
  height: 1px;
  margin: 4px 0 16px;
  background: #f0f0f0;
}

.item-edit__sub-title {
  margin: 0 0 10px;
  font-size: 12px;
  font-weight: 700;
  color: $item-edit-text;
}

.item-edit__field-label {
  display: block;
  margin-bottom: 8px;
  font-size: 12px;
  font-weight: 600;
  color: $item-edit-text;
}

.info-grid {
  display: grid;
  gap: 10px;
}

.info-grid--compact {
  padding-top: 4px;
}

.info-row {
  display: grid;
  grid-template-columns: 72px 1fr;
  gap: 8px;
  align-items: start;
  font-size: 12px;
}

.info-row__label {
  color: $item-edit-muted;
}

.info-row__value {
  color: $item-edit-text;
  word-break: break-all;
  line-height: 1.45;
}

.info-row__value-wrap {
  min-width: 0;
}

.info-link {
  display: block;
  width: 100%;
  padding: 0;
  border: 0;
  background: none;
  color: $item-edit-text;
  font: inherit;
  text-align: left;
  word-break: break-all;
  line-height: 1.45;
  cursor: pointer;
  transition: opacity 0.15s ease;

  &:hover {
    opacity: 0.65;
  }
}

.info-note {
  margin-top: 4px;
  padding: 10px 12px;
  border-radius: $item-edit-radius;
  background: #fafafa;
  border: 1px solid #ececec;
  color: #666;
  font-size: 12px;
  line-height: 1.5;
}

.item-edit__hint {
  margin: 6px 0 0;
  font-size: 11px;
  color: $item-edit-muted;
  line-height: 1.45;

  code {
    font-family: ui-monospace, monospace;
    font-size: 11px;
    color: #555;
  }

  &--tight {
    margin-top: 4px;
  }
}

.item-edit__export-estimate {
  margin-bottom: 14px;
}

.item-edit__export-estimate-value {
  display: block;
  margin-top: 6px;
  font-size: 18px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: $item-edit-text;

  &.is-loading {
    font-size: 13px;
    font-weight: 500;
    color: $item-edit-muted;
  }
}

.asset-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 5px 12px;
  align-items: center;
  color: #666;
  font-size: 12px;
  line-height: 1.6;
  margin-bottom: 24px;
}
.asset-format {
  padding: 3px 8px;
  max-width: 100%;
  overflow-wrap: anywhere;
  font:
    600 11px/1.5 ui-monospace,
    monospace;
  border-radius: 5px;
  letter-spacing: 0.03em;
  background: #f0f0f1;
  color: #161616;
}
.alias-link {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  text-align: left;
  font:
    11px/1.5 ui-monospace,
    Consolas,
    monospace;
  color: #676767;
  padding: 8px 0 2px;
  background: transparent;
  border: none;
  cursor: pointer;
  span {
    min-width: 0;
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  img {
    opacity: 0.6;
  }
  &:hover {
    color: #111;
    img {
      opacity: 1;
    }
  }
}
.file-controls {
  display: grid;
  gap: 12px;
  .item-edit__sub-title {
    margin: 0;
    font-size: 13px;
  }
  &__name {
    margin: 0;
    font-size: 12px;
    color: #656565;
    overflow-wrap: anywhere;
  }
}
.file-drop {
  border: 1px dashed #c9c9ca;
  border-radius: 8px;
  background: #fafafa;
  color: #222;
  cursor: pointer;
  font-size: 13px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 7px;
  padding: 20px 10px;
  overflow-wrap: anywhere;
  strong,
  span {
    max-width: 100%;
  }
  span {
    font-size: 12px;
    color: #707070;
  }
  &:hover {
    border-color: #888;
  }
  &:disabled {
    opacity: 0.5;
    cursor: default;
  }
}
.file-preview,
.image-loading {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 20px;
  gap: 16px;
  height: 100%;
  overflow: auto;
  font-size: 13px;
  color: #565656;
  text-align: center;
  overflow-wrap: anywhere;
  .gallery-file-preview {
    height: auto;
    max-width: 90%;
  }
  .replacement-image,
  video {
    min-height: 0;
    max-width: 100%;
    max-height: calc(100% - 40px);
    object-fit: contain;
  }
  audio {
    max-width: 100%;
  }
  span {
    max-width: 100%;
  }
}
.image-loading {
  position: absolute;
  z-index: 8;
  inset: 0;
  background: #f5f5f6;
}

.item-edit__layer {
  position: absolute;
  overflow: visible;
}

.item-edit__layer-inner {
  position: relative;
  width: 100%;
  height: 100%;
  transform-origin: center center;

  &.is-transform-anim {
    transition: transform 0.28s cubic-bezier(0.4, 0, 0.2, 1);
    pointer-events: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .item-edit__layer-inner.is-transform-anim {
    transition: none;
  }
}

.tag-picker {
  display: grid;
  gap: 10px;
}

.tag-picker__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tag-picker__chip {
  max-width: 100%;
  overflow-wrap: anywhere;
  padding: 6px 10px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: #eee;
  color: #303030;
  font-size: 12px;
  cursor: pointer;
  transition:
    background 0.15s ease,
    border-color 0.15s ease,
    color 0.15s ease;

  &:hover {
    background: #e5e5e5;
  }

  &.is-selected {
    border-color: $item-edit-accent;
    background: $item-edit-text;
    color: #fff;
  }
}

.tag-picker__add {
  :deep(.ui-input-wrap) {
    min-width: 0;
  }
  display: flex;
  gap: 8px;
  align-items: center;
}

.item-edit__field {
  display: block;
  margin-bottom: 18px;

  > label,
  > span {
    display: block;
    margin-bottom: 6px;
    font-size: 12px;
    font-weight: 600;
    color: $item-edit-text;

    em {
      font-style: normal;
      font-weight: 400;
      color: $item-edit-muted;
    }
  }
}

.item-edit__field--check {
  margin-top: 2px;
}

.item-edit__field--slider {
  margin-bottom: 10px;
}

.item-edit__size-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 24px minmax(0, 1fr);
  column-gap: 8px;
  align-items: end;
  margin-bottom: 12px;
}

.item-edit__size-col {
  display: grid;
  gap: 6px;
  min-width: 0;
}

.item-edit__size-label {
  font-size: 12px;
  font-weight: 600;
  color: $item-edit-text;
}

.item-edit__size-sep {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 40px;
  color: $item-edit-muted;
  font-size: 13px;
  line-height: 1;
  user-select: none;
}

.item-edit__panel-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
}

.item-edit__toggle-group {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin-bottom: 12px;

  &--triple {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

.item-edit__toggle-btn {
  padding: 10px 12px;
  border: 1px solid #ccc;
  border-radius: $item-edit-radius;
  background: #fff;
  color: $item-edit-text;
  font-size: 12px;
  cursor: pointer;
  transition:
    background 0.15s ease,
    border-color 0.15s ease,
    color 0.15s ease;

  &:hover {
    background: $item-edit-surface;
  }

  &.is-active {
    border-color: $item-edit-accent;
    background: $item-edit-accent;
    color: #fff;
  }
}

.item-edit__size-info {
  margin-bottom: 16px;
}

.item-edit__preset-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.item-edit__preset-card {
  position: relative;
  padding: 10px 12px;
  border: 1px solid #ececec;
  border-radius: $item-edit-radius;
  background: #fafafa;
  text-align: left;
  cursor: pointer;
  transition:
    border-color 0.15s ease,
    background 0.15s ease,
    box-shadow 0.15s ease;

  &:hover {
    border-color: #ccc;
    background: #fff;
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.04);
  }

  &.is-custom {
    border-color: #ddd;
    background: #fff;
  }

  &[aria-pressed='true'] {
    border-color: #171717;
    box-shadow: inset 0 0 0 1px #171717;
    background: #fff;
  }
}

.item-edit__preset-name {
  display: block;
  font-size: 12px;
  font-weight: 600;
  color: $item-edit-text;
}

.item-edit__preset-badge {
  margin-left: 4px;
  padding: 1px 5px;
  border-radius: 999px;
  background: #eee;
  color: #666;
  font-size: 10px;
  font-weight: 600;
}

.item-edit__preset-size {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  color: $item-edit-text;
  font-family: ui-monospace, monospace;
}

.item-edit__preset-desc {
  display: block;
  margin-top: 2px;
  font-size: 11px;
  color: $item-edit-muted;
}

.item-edit__preset-remove {
  display: inline-block;
  margin-top: 8px;
  font-size: 11px;
  color: $item-edit-muted;
  text-decoration: underline;
  cursor: pointer;

  &:hover {
    color: $item-edit-text;
  }
}

.item-edit__chip-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.item-edit__ratio-presets {
  margin-bottom: 12px;
}

.item-edit__chip-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 10px;
  border: 1px solid #ececec;
  border-radius: 999px;
  background: #fafafa;
  color: $item-edit-text;
  font-size: 12px;
  cursor: pointer;
  transition:
    background 0.15s ease,
    border-color 0.15s ease;

  &:hover {
    background: $item-edit-surface;
    border-color: #ccc;
  }

  &.is-active {
    border-color: $item-edit-accent;
    background: $item-edit-surface;
    font-weight: 600;
  }

  &.is-custom {
    padding-right: 6px;
  }
}

.item-edit__chip-meta {
  font-size: 10px;
  color: $item-edit-muted;
}

.item-edit__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  font-size: 14px;
  line-height: 1;
  color: $item-edit-muted;

  &:hover {
    background: #ececec;
    color: $item-edit-text;
  }
}

.item-edit__panel-actions--export {
  margin-top: 8px;
}

.item-edit__transfer-row {
  display: flex;
  align-items: center;
  gap: 8px;

  > :first-child {
    flex: 1;
    min-width: 0;
  }
}

.item-edit__file-input {
  display: none;
}

.item-edit__error,
.edit-validation {
  flex: 1 0 100%;
  max-height: 64px;
  overflow: auto;
  overflow-wrap: anywhere;
  margin: 0;
  padding: 8px 10px;
  border-radius: $item-edit-radius;
  background: #fef3f2;
  font-size: 12px;
  color: #b42318;
}

.item-edit__preview {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: #f4f4f5;
  border-left: 1px solid #ededee;
}

.item-edit__output-stage {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  place-items: center;
  padding: 8px;
  background: #323232;

  color: #fff;

  img {
    max-width: 100%;
    max-height: 100%;
    background: repeating-conic-gradient(#ddd 0 25%, #fff 0 50%) 0 0 / 12px 12px;
  }
}

.item-edit__viewport {
  display: grid;
  grid-template-columns: 24px minmax(0, 1fr);
  grid-template-rows: 24px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
  background: #323232;
}

.item-edit__ruler-corner {
  grid-column: 1;
  grid-row: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #2a2a2a;
  border-right: 1px solid #1a1a1a;
  border-bottom: 1px solid #1a1a1a;
  z-index: 4;
}

.item-edit__ruler-unit {
  font-size: 8px;
  font-weight: 600;
  color: #9a9a9a;
  letter-spacing: 0.02em;
}

.item-edit__ruler-band {
  overflow: hidden;
  background: #3d3d3d;
  z-index: 3;
  pointer-events: auto;
  touch-action: none;
}

.item-edit__ruler-band--top {
  grid-column: 2;
  grid-row: 1;
  border-bottom: 1px solid #1a1a1a;
  cursor: row-resize;
}

.item-edit__ruler-band--left {
  grid-column: 1;
  grid-row: 2;
  border-right: 1px solid #1a1a1a;
  cursor: col-resize;
}

.item-edit__ruler-track {
  position: relative;
  height: 100%;
  min-width: 0;
}

.item-edit__ruler-track--v {
  width: 100%;
}

.item-edit__ruler-tick {
  position: absolute;
  top: 0;
  height: 100%;
  display: flex;
  align-items: flex-end;
  transform: translateX(-0.5px);

  em {
    position: absolute;
    top: 3px;
    left: 4px;
    font-style: normal;
    font-size: 10px;
    line-height: 1;
    color: #dcdcdc;
    font-family: ui-monospace, 'Segoe UI', sans-serif;
    white-space: nowrap;
    user-select: none;
    pointer-events: none;
  }
}

.item-edit__ruler-tick--v {
  left: 0;
  width: 100%;
  height: auto;
  align-items: stretch;
  justify-content: flex-end;
  transform: translateY(-0.5px);

  em {
    top: auto;
    left: 3px;
    bottom: 2px;
    writing-mode: vertical-rl;
    text-orientation: mixed;
    transform: rotate(180deg);
  }
}

.item-edit__ruler-tick-line {
  display: block;
  flex-shrink: 0;
  background: #8a8a8a;
}

.item-edit__ruler-band--top .item-edit__ruler-tick-line {
  width: 1px;
  height: 5px;
}

.item-edit__ruler-band--top .item-edit__ruler-tick.is-major .item-edit__ruler-tick-line {
  height: 10px;
  background: #b0b0b0;
}

.item-edit__ruler-band--left .item-edit__ruler-tick-line {
  width: 5px;
  height: 1px;
}

.item-edit__ruler-band--left .item-edit__ruler-tick.is-major .item-edit__ruler-tick-line {
  width: 10px;
  background: #b0b0b0;
}

.item-edit__guides {
  position: absolute;
  inset: 0;
  z-index: 3;
  pointer-events: none;
  overflow: visible;
}

.item-edit__guide {
  position: absolute;
  pointer-events: auto;
  touch-action: none;

  &--v {
    top: 0;
    bottom: 0;
    width: 0;
    margin-left: -1px;
    border-left: 1px solid $item-edit-guide-green;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.28);
    cursor: col-resize;
  }

  &--h {
    left: 0;
    right: 0;
    height: 0;
    margin-top: -1px;
    border-top: 1px solid $item-edit-guide-green;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.28);
    cursor: row-resize;
  }

  &::after {
    content: '';
    position: absolute;
    pointer-events: auto;
  }

  &--v::after {
    left: -5px;
    top: 0;
    bottom: 0;
    width: 11px;
  }

  &--h::after {
    top: -5px;
    left: 0;
    right: 0;
    height: 11px;
  }
}

.item-edit__stage {
  grid-column: 2;
  grid-row: 2;
  position: relative;
  min-height: 0;
  overflow: hidden;
  touch-action: none;
  background-color: #ececef;
  background-image:
    linear-gradient(45deg, #ddd 25%, transparent 25%),
    linear-gradient(-45deg, #ddd 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, #ddd 75%),
    linear-gradient(-45deg, transparent 75%, #ddd 75%);
  background-size: 16px 16px;
  background-position:
    0 0,
    0 8px,
    8px -8px,
    -8px 0;

  &.is-panning {
    cursor: grabbing;
  }

  &.is-pinching .item-edit__crop {
    pointer-events: none;
  }
}

.item-edit__preview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 10px 14px;
  min-height: 44px;
  background: #fff;
  border-bottom: 1px solid $item-edit-border;
}

.item-edit__preview-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.item-edit__preview-dim {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.item-edit__preview-dim-label {
  flex-shrink: 0;
  font-size: 11px;
  color: $item-edit-muted;
}

.item-edit__preview-dim-value {
  font-size: 12px;
  font-weight: 500;
  font-family: ui-monospace, 'Consolas', monospace;
  color: $item-edit-text;
  white-space: nowrap;
}

.item-edit__preview-divider {
  flex-shrink: 0;
  width: 1px;
  height: 12px;
  background: $item-edit-border;
}

.item-edit__preview-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-left: auto;
  flex-shrink: 0;
}

.item-edit__history {
  display: inline-flex;
  overflow: hidden;
  border: 1px solid $item-edit-border;
  border-radius: $item-edit-radius;
}

.item-edit__history-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 28px;
  margin: 0;
  padding: 0;
  border: none;
  border-radius: 0;
  background: transparent;
  cursor: pointer;
  transition:
    background 0.15s ease,
    opacity 0.15s ease;

  &:not(:last-child) {
    border-right: 1px solid $item-edit-border;
  }

  &:hover:not(:disabled) {
    background: #f5f5f7;
  }

  &:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }

  img {
    display: block;
    width: 15px;
    height: 15px;
  }
}

.item-edit__history-btn--redo img {
  transform: scaleX(-1);
}

.item-edit__canvas-zoom {
  display: flex;
  align-items: center;
  gap: 6px;
  .ui-range-slider {
    width: clamp(60px, 15vw, 120px);
  }
  button {
    cursor: pointer;
  }
}

.item-edit__zoom-badge {
  padding: 2px 8px;
  border: 1px solid $item-edit-border;
  border-radius: 999px;
  background: $item-edit-surface;
  color: $item-edit-muted;
  font-size: 11px;
  font-family: ui-monospace, monospace;
  line-height: 1.4;
}

.item-edit__zoom-reset {
  margin: 0;
  padding: 0;
  border: none;
  background: none;
  color: $item-edit-muted;
  font-size: 11px;
  line-height: 1.4;
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
  transition: color 0.15s ease;

  &:hover {
    color: $item-edit-text;
  }
}

.item-edit__canvas {
  position: relative;
  display: block;
  width: 100%;
  height: 100%;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.12);
}

.item-edit__crop {
  position: absolute;
  border: none;
  background: transparent;
  cursor: move;
  touch-action: none;
  z-index: 2;
  overflow: visible;
}

.item-edit__stage.is-cropping {
  cursor: grab;
  &.is-panning {
    cursor: grabbing;
  }
  &.is-image-selected .item-edit__canvas {
    outline: 1px solid #fff;
  }
  &:not(.is-frame-selected) .item-edit__crop-grid {
    opacity: 0;
  }
}

.is-frame-selected .item-edit__crop-frame {
  border-color: #fff;
}

.item-edit__crop-shade {
  position: absolute;
  inset: 0;
  pointer-events: none;
  box-shadow: 0 0 0 9999px $item-edit-crop-shade;
}

.item-edit__crop-grid {
  position: absolute;
  inset: 0;
  pointer-events: none;
  opacity: 0.38;
  background-image:
    linear-gradient(
      to right,
      transparent calc(33.333% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(33.333% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(33.333% + 0.5px),
      transparent calc(33.333% + 0.5px)
    ),
    linear-gradient(
      to right,
      transparent calc(66.666% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(66.666% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(66.666% + 0.5px),
      transparent calc(66.666% + 0.5px)
    ),
    linear-gradient(
      to bottom,
      transparent calc(33.333% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(33.333% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(33.333% + 0.5px),
      transparent calc(33.333% + 0.5px)
    ),
    linear-gradient(
      to bottom,
      transparent calc(66.666% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(66.666% - 0.5px),
      rgba(255, 255, 255, 0.28) calc(66.666% + 0.5px),
      transparent calc(66.666% + 0.5px)
    );
}

.item-edit__crop-frame {
  position: absolute;
  inset: 0;
  pointer-events: none;
  border: 1px solid rgba(255, 255, 255, 0.88);
  box-shadow: 0 0 0 0.5px rgba(0, 0, 0, 0.5);
}

$crop-handle-stroke: 1px;
$crop-handle-arm: 8px;
$crop-corner-hit: 22px;

.crop-handle {
  position: absolute;
  pointer-events: auto;
  z-index: 2;
  touch-action: none;
}

%crop-handle-line {
  background: rgba(255, 255, 255, 0.92);
  box-shadow: 0 0 0 0.5px rgba(0, 0, 0, 0.45);
  transition:
    background 0.15s ease,
    box-shadow 0.15s ease;
}

%crop-handle-line-hover {
  background: #f6fff9;
  box-shadow:
    0 0 0 0.5px rgba(0, 0, 0, 0.45),
    0 0 0 1px rgba(95, 214, 138, 0.55);
}

.crop-handle--nw,
.crop-handle--ne,
.crop-handle--sw,
.crop-handle--se {
  width: min(30%, $crop-corner-hit);
  height: min(30%, $crop-corner-hit);

  &::before,
  &::after {
    content: '';
    position: absolute;
    left: auto;
    top: auto;
    transform: none;
    border-radius: 0;
    @extend %crop-handle-line;
  }

  &::before {
    width: min(100%, $crop-handle-arm);
    height: $crop-handle-stroke;
  }

  &::after {
    width: $crop-handle-stroke;
    height: min(100%, $crop-handle-arm);
  }

  &:hover::before,
  &:hover::after {
    @extend %crop-handle-line-hover;
  }
}

/* 直角顶点贴在选框四角，两臂沿边框延伸 */
.crop-handle--nw {
  left: 0;
  top: 0;
  cursor: nwse-resize;

  &::before,
  &::after {
    left: 0;
    top: 0;
  }
}

.crop-handle--ne {
  right: 0;
  top: 0;
  cursor: nesw-resize;

  &::before,
  &::after {
    right: 0;
    top: 0;
    left: auto;
  }
}

.crop-handle--sw {
  left: 0;
  bottom: 0;
  cursor: nesw-resize;

  &::before,
  &::after {
    left: 0;
    bottom: 0;
    top: auto;
  }
}

.crop-handle--se {
  right: 0;
  bottom: 0;
  cursor: nwse-resize;

  &::before,
  &::after {
    right: 0;
    bottom: 0;
    top: auto;
    left: auto;
  }
}

// Mobile keeps the preview, navigation, scrolling tools and footer in separate tracks.
.item-edit.is-stack-layout {
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: minmax(0, 0.94fr) auto minmax(0, 1fr);
  &.is-document-tab {
    grid-template-rows: minmax(0, 1.6fr) auto minmax(0, 1fr);
  }
  .item-edit__preview {
    grid-row: 1;
    border-left: none;
  }
  .item-edit__preview-meta {
    display: none;
  }
  .item-edit__preview-head {
    order: 1;
    min-height: 0;
    justify-content: flex-end;
    padding: 6px 12px;
    border: none;
  }
  .item-edit__preview-toolbar {
    gap: 8px;
    max-width: 100%;
    flex-shrink: 1;
    .item-edit__history {
      flex: none;
    }
    .item-edit__canvas-zoom {
      min-width: 0;
      .ui-range-slider {
        width: clamp(60px, 23vw, 136px);
      }
    }
  }
  .item-edit__viewport.is-compact-stage {
    display: block;
    .item-edit__stage {
      height: 100%;
    }
  }
  .item-edit__nav-rail {
    grid-row: 2;
    flex-direction: row;
    align-items: stretch;
    justify-content: center;
    border: solid #e9e9ea;
    border-width: 1px 0;
    padding: 6px 8px;
    gap: 4px;
    overflow: auto;
    .item-edit__nav-btn {
      flex: 1 1 0;
      flex-direction: row;
      gap: 5px;
      max-width: 160px;
      min-width: 0;
      min-height: 38px;
      padding: 4px 1px;
    }
    .item-edit__nav-icon {
      width: 16px;
      height: 16px;
    }
    .item-edit__nav-text {
      font-size: 12px;
      white-space: nowrap;
    }
  }
  .item-edit__content {
    grid-row: 3;
  }
  .item-edit__content-head {
    display: none;
  }
  .item-edit__content-body {
    padding: 16px;
  }
  .item-edit__hint + .item-edit__field {
    margin-top: 14px;
  }
  .item-edit__footer {
    padding: 10px 16px;
  }
  .item-edit__footer .ui-button {
    min-height: 40px;
  }
  .asset-summary {
    margin-bottom: 16px;
  }
  .item-edit__field {
    margin-bottom: 14px;
  }
  .item-edit__sub-title,
  .item-edit__field > span {
    font-size: 13px;
  }
  :deep(input:not([type='checkbox'], [type='range'])),
  :deep(textarea) {
    font-size: 16px;
  }
  .file-preview {
    padding: 8px;
    gap: 8px;
  }
  .file-preview .gallery-file-preview {
    min-height: 0;
    overflow: auto;
    padding: 8px;
  }
  .file-preview :deep(.gallery-file-preview__icon-wrap) {
    width: 60px;
    height: 60px;
  }
  .file-preview :deep(.gallery-file-preview__line) {
    display: none;
  }
}

@media (max-width: 540px) {
  .edit-heading {
    margin-right: 38px;
    gap: 10px;
    font-size: 16px;
  }
  .edit-heading__name {
    padding-left: 10px;
    font-size: 12px;
  }
  .edit-heading__state {
    padding: 2px 5px;
  }
  .item-edit.is-stack-layout .item-edit__nav-rail .item-edit__nav-btn {
    flex-direction: column;
    min-height: 44px;
    gap: 4px;
  }
}
@media (max-height: 520px) {
  .item-edit:not(.is-stack-layout) {
    grid-template-columns: 58px minmax(240px, 38vw) minmax(0, 1fr);
    .item-edit__nav-rail {
      padding: 8px 4px;
    }
    .item-edit__nav-btn {
      padding: 6px 2px;
      min-height: 48px;
    }
    .item-edit__preview-meta,
    .item-edit__content-head {
      display: none;
    }
    .item-edit__content-body {
      padding: 12px;
    }
    .item-edit__footer,
    .item-edit__preview-head {
      padding: 6px 10px;
      gap: 6px;
    }
    .item-edit__preview-toolbar {
      gap: 6px;
    }
    .item-edit__canvas-zoom .ui-range-slider {
      width: 68px;
    }
  }
  .item-edit.is-stack-layout {
    grid-template-rows: minmax(0, 0.7fr) auto minmax(0, 1fr);
    .item-edit__nav-rail {
      padding: 3px 6px;
    }
    .item-edit__footer {
      padding: 5px 10px;
    }
  }
}
</style>
