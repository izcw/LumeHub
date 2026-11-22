<template>
  <Dialog
    :open="profileModalOpen"
    :show-actions="false"
    :body-padded="false"
    width="930px"
    height="650px"
    :z-index="2600"
    @close="close"
  >
    <div class="settings-modal">
      <div class="content-box" :class="{ 'is-mobile': isMobileSettings }" @click.stop>
        <div v-show="!isMobileSettings || mobileView === 'menu'" class="sidebar">
          <div class="avatar-box">
            <div class="avatar">
              <img :src="fallbackAvatar" alt="avatar" />
            </div>
            <div class="info">
              <p class="text">{{ userName }}</p>
              <p class="email">{{ userSubText }}</p>
            </div>
          </div>
          <div class="menu-box">
            <div class="menu-item" :class="{ active: tab === 'me' }" @click="onMenuSelect('me')">
              <img class="menu-item__icon" :src="personIconSrc" alt="" aria-hidden="true" />
              <span class="menu-item__text">个人资料</span>
            </div>
            <div
              class="menu-item"
              :class="{ active: tab === 'settings' }"
              @click="onMenuSelect('settings')"
            >
              <img class="menu-item__icon" :src="privacyIconSrc" alt="" aria-hidden="true" />
              <span class="menu-item__text">隐私设置</span>
            </div>
            <div
              v-if="canManageAccounts"
              class="menu-item"
              :class="{ active: tab === 'storage' }"
              @click="onMenuSelect('storage')"
            >
              <img class="menu-item__icon" :src="storageIconSrc" alt="" aria-hidden="true" />
              <span class="menu-item__text">存储管理</span>
            </div>
            <div
              v-if="canManageAccounts"
              class="menu-item"
              :class="{ active: tab === 'recycle' }"
              @click="onMenuSelect('recycle')"
            >
              <img class="menu-item__icon" :src="recycleIconSrc" alt="" aria-hidden="true" />
              <span class="menu-item__text">回收站</span>
            </div>
          </div>
          <div class="footer-box">
            <div class="footer-item" @click="onLogout">退出登录</div>
          </div>
        </div>
        <div v-show="!isMobileSettings || mobileView === 'content'" class="content">
          <div class="title">
            <button
              v-if="isMobileSettings"
              type="button"
              class="mobile-back-btn"
              aria-label="返回"
              @click="goBackToMenu"
            >
              <img :src="leftIconSrc" alt="" aria-hidden="true" />
            </button>
            <p>{{ mainTitle }}</p>
          </div>
          <div class="panel-box">
            <template v-if="tab === 'me'">
              <header class="profile-identity">
                <img :src="fallbackAvatar" alt="" class="profile-avatar" />
                <div class="profile-name">
                  <h2>{{ userName }}</h2>
                  <span v-if="user?.roles?.includes('admin')" class="profile-admin">管理员</span>
                </div>
              </header>
              <dl class="profile-fields">
                <dt>邮箱</dt>
                <dd>{{ user?.email?.trim() || '—' }}</dd>
              </dl>
              <div v-if="auth.accountCenter" class="profile-actions">
                <p>头像、昵称和登录方式由多鱼账号管理。</p>
                <Button size="small" type="info" @click="openAccountCenter">管理多鱼账号</Button>
              </div>
            </template>
            <template v-if="tab === 'settings'">
              <div class="privacy-box">
                <div class="privacy-head">
                  <p class="privacy-title">目录访问策略</p>
                  <div v-if="canManageLayout" class="privacy-head-actions">
                    <Button
                      size="small"
                      class="table-action-btn"
                      type="info"
                      native-type="button"
                      @click="openAddPrivacyDialog"
                    >
                      添加导航
                    </Button>
                    <Button
                      size="small"
                      class="table-action-btn"
                      native-type="button"
                      @click="openAddGalleryDialog"
                    >
                      添加画廊
                    </Button>
                  </div>
                </div>
                <p v-if="!canManageLayout" class="item-value">当前账号无目录管理权限。</p>
                <p v-else-if="!navDraft" class="item-value">正在准备编辑数据...</p>
                <Table
                  v-else
                  v-model:page="privacyTablePage"
                  :columns="privacyTableColumns"
                  :rows="privacyTableRows"
                  row-key="id"
                  tree
                  tree-column-key="name"
                  :max-height="460"
                  paginated
                  :page-size="12"
                >
                  <template #cell-type="{ row }">
                    {{ row.scope === 'major' ? '导航' : '画廊' }}
                  </template>
                  <template #cell-folderKey="{ row }">
                    <span class="is-mono">{{ row.folderKey || '-' }}</span>
                  </template>
                  <template #cell-actions="{ row }">
                    <div class="table-actions">
                      <Button
                        v-if="asPrivacyTableRow(row).scope === 'sub'"
                        size="small"
                        class="table-action-btn"
                        type="info"
                        native-type="button"
                        @click="openAPIDialog(asPrivacyTableRow(row))"
                      >
                        API
                      </Button>

                      <Button
                        size="small"
                        class="table-action-btn"
                        type="info"
                        native-type="button"
                        @click="onPrivacyRowEdit(asPrivacyTableRow(row))"
                      >
                        编辑
                      </Button>

                      <Popconfirm
                        :title="
                          asPrivacyTableRow(row).scope === 'major'
                            ? '确认删除该导航吗？其下所有画廊的文件将移入回收站。'
                            : '确认删除该画廊吗？目录内文件将移入回收站。'
                        "
                        confirm-text="删除"
                        @confirm="onPrivacyRowDelete(asPrivacyTableRow(row))"
                      >
                        <template #trigger>
                          <Button
                            size="small"
                            class="table-action-btn"
                            native-type="button"
                            :disabled="deletingCategory"
                          >
                            删除
                          </Button>
                        </template>
                      </Popconfirm>
                    </div>
                  </template>
                </Table>
              </div>
            </template>

            <template v-if="tab === 'storage' && canManageAccounts">
              <div class="storage-box">
                <p class="privacy-title">存储管理</p>
                <p class="item-value storage-desc">
                  单文件大小不设上限；总占用不得超过下方配额。大文件自动分片上传；视频封面由浏览器截取第一帧上传，服务器无需安装额外软件。
                </p>
                <div v-if="storageLoadErr" class="status-message is-error">
                  {{ storageLoadErr }}
                </div>
                <div v-else-if="!storageStatus" class="item-value">加载中...</div>
                <template v-else>
                  <StoragePieChart
                    :used-bytes="storageStatus.usedBytes"
                    :quota-bytes="storageStatus.quotaBytes"
                    :available-bytes="storageStatus.availableBytes"
                    :used-percent="storageStatus.usedPercent"
                  />
                  <p v-if="storageStatus.calculatedAt" class="storage-calculated-at">
                    统计时间：{{ formatDateText(storageStatus.calculatedAt) }}
                  </p>
                  <div class="setting-item mt-16">
                    <div class="item-left">
                      <p class="item-title">存储配额（GB）</p>
                      <Input
                        v-model="storageQuotaGbDraft"
                        type="number"
                        class="form-input storage-quota-input"
                        placeholder="默认 30"
                        min="1"
                        step="1"
                      />
                    </div>
                    <div class="item-right storage-actions">
                      <Button
                        size="small"
                        class="item-button"
                        type="info"
                        native-type="button"
                        :disabled="savingStorageQuota || !storageQuotaChanged"
                        @click="onSaveStorageQuota"
                      >
                        {{ savingStorageQuota ? '保存中...' : '保存配额' }}
                      </Button>
                      <Button
                        size="small"
                        class="table-action-btn"
                        native-type="button"
                        :disabled="recalculatingStorage"
                        @click="onRecalculateStorage"
                      >
                        {{ recalculatingStorage ? '统计中...' : '重新统计' }}
                      </Button>
                    </div>
                  </div>
                </template>
              </div>
            </template>

            <template v-if="tab === 'recycle' && canManageAccounts">
              <RecycleBinPanel ref="recycleBinRef" />
            </template>
          </div>
        </div>
      </div>
    </div>
  </Dialog>

  <Dialog
    :open="encryptedPwdDialogVisible"
    title="设置查看密码"
    :show-close="false"
    :close-on-mask="false"
    cancel-text="取消"
    confirm-text="确定"
    width="380px"
    height="250px"
    @cancel="cancelEncryptedPwdDialog"
    @confirm="confirmEncryptedPwdDialog"
    @close="cancelEncryptedPwdDialog"
  >
    <div class="inline-dialog">
      <p class="inline-dialog-desc">
        请为「{{ encryptedPwdDialogName }}」设置查看密码（至少 4 位）
      </p>
      <Input
        v-model="encryptedPwdInput"
        type="password"
        class="form-input"
        placeholder="请输入查看密码"
        @keydown.enter.prevent="confirmEncryptedPwdDialog"
      />
      <p v-if="encryptedPwdError" class="inline-dialog-error">{{ encryptedPwdError }}</p>
    </div>
  </Dialog>

  <NavAddModal
    :use-store="false"
    :open="privacyEditVisible"
    :title="privacyEditTargetScope === 'major' ? '编辑导航' : '编辑画廊'"
    :confirm-text="privacyEditing ? '保存中...' : '保存'"
    :confirm-disabled="privacyEditing"
    :mode="privacyEditTargetScope === 'major' ? 'primary' : 'gallery'"
    :show-folder-key="privacyEditTargetScope === 'sub'"
    :show-public="false"
    :show-major-select="privacyEditTargetScope === 'sub'"
    :major-options="addGalleryMajorOptions"
    v-model:major-id="privacyEditMajorIdStr"
    v-model:major-name="privacyEditName"
    v-model:gallery-name="privacyEditName"
    v-model:folder-key-value="privacyEditFolderKey"
    width="420px"
    :height="privacyEditTargetScope === 'major' ? '380px' : '520px'"
    @cancel="closePrivacyEditDialog"
    @confirm="savePrivacyEditDialog"
    @close="closePrivacyEditDialog"
  >
    <template #extra>
      <label class="nav-add__label">访问策略</label>
      <Select v-model="privacyEditPolicy" :options="accessPolicySelectOptions" />
      <template v-if="privacyEditIsEncryptedPolicy">
        <label class="nav-add__label">查看密码</label>
        <Input
          :model-value="privacyEditEncryptedPassword"
          type="password"
          class="form-input"
          placeholder="请输入查看密码（至少 4 位）"
          @focus="onPrivacyEditPasswordFocus"
          @update:model-value="onPrivacyEditPasswordModelUpdate"
        />
        <p
          v-if="privacyEditPasswordHint"
          class="inline-dialog-hint"
          :class="{ 'is-warn': privacyEditPasswordNeedsInput }"
        >
          {{ privacyEditPasswordHint }}
        </p>
      </template>
      <p v-if="privacyEditError" class="inline-dialog-error">{{ privacyEditError }}</p>
    </template>
  </NavAddModal>

  <NavAddModal
    :use-store="false"
    :open="addGalleryVisible"
    title="添加画廊"
    :confirm-text="addingGallery ? '创建中...' : '创建'"
    :confirm-disabled="addingGallery"
    mode="gallery"
    :show-major-select="true"
    :major-options="addGalleryMajorOptions"
    v-model:major-id="addGalleryMajorId"
    v-model:gallery-name="addGalleryName"
    v-model:folder-key-value="addGalleryFolderKey"
    v-model:public-value="addGalleryPublic"
    width="420px"
    height="420px"
    @cancel="closeAddGalleryDialog"
    @confirm="submitAddGalleryDialog"
    @close="closeAddGalleryDialog"
  >
    <template #extra>
      <p v-if="addGalleryError" class="inline-dialog-error">{{ addGalleryError }}</p>
    </template>
  </NavAddModal>

  <Dialog
    :open="apiDialogVisible"
    :title="'API管理 - ' + apiDialogTitle"
    :show-actions="false"
    :body-padded="true"
    :z-index="2700"
    width="520px"
    height="580px"
    @close="onAPIDialogClose"
  >
    <div class="api-dialog">
      <div class="api-dialog__row">
        <span class="api-dialog__row-label">启用 API</span>
        <ToggleSwitch
          :model-value="apiDialogEnabled"
          :disabled="apiDialogSaving"
          :label="apiDialogEnabled ? '已开启' : '已关闭'"
          @update:model-value="onAPIToggle"
        />
      </div>

      <template v-if="apiDialogEnabled">
        <div class="api-dialog__section">
          <p class="api-dialog__section-title">API Key</p>
          <div class="api-dialog__keybox">
            <code v-if="apiDialogKey" class="api-dialog__keyval">{{ apiDialogKey }}</code>
            <span v-else class="api-dialog__keyph">正在生成密钥...</span>
          </div>
          <div class="api-dialog__btns">
            <Button
              size="small"
              type="info"
              native-type="button"
              :disabled="apiDialogSaving"
              @click="onAPIRefreshKey"
            >
              {{ apiDialogSaving ? '处理中...' : '重新生成' }}
            </Button>
            <Button
              size="small"
              native-type="button"
              :disabled="apiDialogSaving || !apiDialogKey"
              @click="copyAPIKey"
              >复制 Key</Button
            >
          </div>
          <p class="api-dialog__warn">重新生成后旧密钥将立即失效。</p>
        </div>

        <div class="api-dialog__section">
          <p class="api-dialog__section-title">认证方式</p>
          <div class="api-dialog__auth">
            <code>Authorization: Bearer &lt;key&gt;</code>
            <code>X-API-Key: &lt;key&gt;</code>
            <code>?api_key=&lt;key&gt;</code>
          </div>
        </div>

        <div class="api-dialog__section">
          <p class="api-dialog__section-title">API 接口</p>
          <div class="api-dialog__table">
            <div class="api-dialog__tr" @click="copyEndpoint('')">
              <span class="api-badge api-badge--get">GET</span>
              <code>/api/v1/{{ apiDialogFolderKey }}</code>
              <span class="api-dialog__tr-desc">获取所有文件</span>
            </div>
            <div class="api-dialog__tr" @click="copyEndpoint('/{id}')">
              <span class="api-badge api-badge--get">GET</span>
              <code>/api/v1/{{ apiDialogFolderKey }}/{id}</code>
              <span class="api-dialog__tr-desc">按 ID 查询</span>
            </div>
            <div class="api-dialog__tr" @click="copyEndpoint('')">
              <span class="api-badge api-badge--post">POST</span>
              <code>/api/v1/{{ apiDialogFolderKey }}</code>
              <span class="api-dialog__tr-desc">上传文件</span>
            </div>
            <div class="api-dialog__tr" @click="copyEndpoint('/{id}')">
              <span class="api-badge api-badge--put">PUT</span>
              <code>/api/v1/{{ apiDialogFolderKey }}/{id}</code>
              <span class="api-dialog__tr-desc">按 ID 替换文件</span>
            </div>
            <div class="api-dialog__tr" @click="copyEndpoint('/{id}')">
              <span class="api-badge api-badge--del">DEL</span>
              <code>/api/v1/{{ apiDialogFolderKey }}/{id}</code>
              <span class="api-dialog__tr-desc">按 ID 删除</span>
            </div>
          </div>
        </div>

        <div class="api-dialog__section">
          <p class="api-dialog__section-title">使用说明</p>

          <DetailsCollapse summary="GET &mdash; 获取文件列表">
            <p class="api-dialog__doc-text">获取画廊中的所有文件。返回文件数组及总数。</p>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">请求</p>
              <pre class="api-dialog__code"><code>curl -H "Authorization: Bearer YOUR_KEY" \
  {{ apiBaseURL() }}</code></pre>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">响应</p>
              <pre class="api-dialog__code"><code>{
  "code": 200,
  "message": "ok",
  "data": {
    "items": [
      {
        "id": "a46a81eaa861_20260604",
        "original": "/resource/.../original/a46a81eaa861_20260604.jpg",
        "thumbnail": "/resource/.../thumb/a46a81eaa861_20260604.jpg",
        "title": "...",
        "tags": ["jpg"],
        "format": "jpg",
        "mediaKind": "image",
        "fileSize": 6174145,
        "uploadedAt": "2026-06-04T16:24:44Z"
      }
    ],
    "total": 1
  }
}</code></pre>
            </div>
          </DetailsCollapse>

          <DetailsCollapse summary="GET &mdash; 按 ID 查询单个文件">
            <p class="api-dialog__doc-text">根据文件 ID 查询单个文件详情。</p>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">请求</p>
              <pre class="api-dialog__code"><code>curl -H "Authorization: Bearer YOUR_KEY" \
  {{ apiBaseURL() }}/ITEM_ID</code></pre>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">响应</p>
              <pre class="api-dialog__code"><code>{
  "code": 200,
  "message": "ok",
  "data": {
    "id": "a46a81eaa861_20260604",
    "original": "/resource/.../original/a46a81eaa861_20260604.jpg",
    "thumbnail": "/resource/.../thumb/a46a81eaa861_20260604.jpg",
    "title": "...",
    "tags": ["jpg"],
    "format": "jpg",
    "mediaKind": "image",
    "fileSize": 6174145,
    "uploadedAt": "2026-06-04T16:24:44Z"
  }
}</code></pre>
            </div>
          </DetailsCollapse>

          <DetailsCollapse summary="POST &mdash; 上传文件">
            <p class="api-dialog__doc-text">上传文件到画廊。使用 multipart/form-data 格式。</p>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">请求</p>
              <pre class="api-dialog__code"><code>curl -X POST -H "Authorization: Bearer YOUR_KEY" \
  -F "file=@photo.jpg" \
  -F "title=My Photo" \
  -F "tags=cat,cute" \
  {{ apiBaseURL() }}</code></pre>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">参数说明</p>
              <div class="api-dialog__params">
                <div class="api-dialog__param">
                  <code>file</code>
                  <span class="api-dialog__param-tag">必填</span>
                  <span>上传的文件</span>
                </div>
                <div class="api-dialog__param">
                  <code>title</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>文件标题</span>
                </div>
                <div class="api-dialog__param">
                  <code>tags</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>标签，逗号分隔</span>
                </div>
                <div class="api-dialog__param">
                  <code>linkName</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>自定义短链接名</span>
                </div>
              </div>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">响应</p>
              <pre class="api-dialog__code"><code>{
  "code": 201,
  "message": "created",
  "data": {
    "id": "b7f3d2c1e4a0_20260605",
    "original": "/resource/.../original/b7f3d2c1e4a0_20260605.jpg",
    "title": "My Photo",
    "tags": ["cat", "cute"],
    "linkName": "b7f3d2c1e4a0_20260605.jpg",
    ...
  }
}</code></pre>
            </div>
          </DetailsCollapse>

          <DetailsCollapse summary="PUT &mdash; 按 ID 替换文件">
            <p class="api-dialog__doc-text">
              替换指定文件的原图，同时可更新元数据。使用 multipart/form-data 格式。
            </p>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">请求</p>
              <pre class="api-dialog__code"><code>curl -X PUT -H "Authorization: Bearer YOUR_KEY" \
  -F "file=@new-photo.jpg" \
  -F "title=Updated Title" \
  {{ apiBaseURL() }}/ITEM_ID</code></pre>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">参数说明</p>
              <div class="api-dialog__params">
                <div class="api-dialog__param">
                  <code>file</code>
                  <span class="api-dialog__param-tag">必填</span>
                  <span>替换的新文件</span>
                </div>
                <div class="api-dialog__param">
                  <code>title</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>更新标题</span>
                </div>
                <div class="api-dialog__param">
                  <code>tags</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>更新标签，逗号分隔</span>
                </div>
                <div class="api-dialog__param">
                  <code>linkName</code>
                  <span class="api-dialog__param-tag api-dialog__param-tag--opt">可选</span>
                  <span>更新短链接名</span>
                </div>
              </div>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">响应</p>
              <pre class="api-dialog__code"><code>{
  "code": 200,
  "message": "ok",
  "data": {
    "id": "a46a81eaa861_20260604",
    "original": "/resource/.../original/a46a81eaa861_20260604.jpg",
    "title": "Updated Title",
    ...
  }
}</code></pre>
            </div>
          </DetailsCollapse>

          <DetailsCollapse summary="DELETE &mdash; 按 ID 删除文件">
            <p class="api-dialog__doc-text">删除指定文件（移入回收站）。</p>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">请求</p>
              <pre
                class="api-dialog__code"
              ><code>curl -X DELETE -H "Authorization: Bearer YOUR_KEY" \
  {{ apiBaseURL() }}/ITEM_ID</code></pre>
            </div>
            <div class="api-dialog__doc-group">
              <p class="api-dialog__doc-label">响应</p>
              <pre class="api-dialog__code"><code>{
  "code": 200,
  "message": "ok",
  "data": { "ok": true }
}</code></pre>
            </div>
          </DetailsCollapse>
        </div>
      </template>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useAuthStore } from '@/stores/auth'
import { useCategoryNavStore } from '@/stores/categoryNav'
import { useGalleryItemsSyncStore } from '@/stores/galleryItemsSync'
import { useNavAddModalStore } from '@/stores/navAddModal'
import { useMessageStore } from '@/stores/message'
import personIconSrc from '@/assets/icon/person.svg'
import privacyIconSrc from '@/assets/icon/privacy.svg'
import storageIconSrc from '@/assets/icon/database.svg'
import recycleIconSrc from '@/assets/icon/delete.svg'
import leftIconSrc from '@/assets/icon/left.svg'
import {
  deleteCategoryMajor,
  deleteCategorySub,
  fetchStorageStatus,
  patchStorageQuota,
  recalculateStorage,
  patchCategoriesFolderKeys,
  patchCategoriesNames,
  patchCategoriesSubMajor,
  patchCategoriesVisibility,
  patchCategoryAPISettings,
  postCategorySub,
  type CategoryFolderKeyPatch,
  type CategoryNamePatch,
  type CategorySubMajorPatch,
  type CategoryVisibilityPatch,
  type CategoryAPISettingsPatch,
} from '@/api/adminApi'
import type {
  ApiCategoriesDoc,
  ApiCategoryGroup,
  ApiSubcategory,
} from '@/api/types'
import {
  applyFolderAccessPolicy,
  FOLDER_ACCESS_POLICY_OPTIONS,
  folderAccessPolicyFrom,
  folderAccessPolicyLabel,
  type FolderAccessPolicy,
} from '@/utils/galleryAccess'
import Button from '@/components/shared-ui/Button.vue'
import DetailsCollapse from '@/components/shared-ui/DetailsCollapse.vue'
import Dialog from '@/components/shared-ui/Dialog.vue'
import Input from '@/components/shared-ui/Input.vue'
import Popconfirm from '@/components/shared-ui/Popconfirm.vue'
import ToggleSwitch from '@/components/shared-ui/ToggleSwitch.vue'
import Select from '@/components/shared-ui/Select.vue'
import Table from '@/components/shared-ui/Table.vue'
import StoragePieChart from '@/components/shared-ui/StoragePieChart.vue'
import NavAddModal from '@/components/modals/NavAddModal.vue'
import RecycleBinPanel from '@/components/settings/RecycleBinPanel.vue'
import { formatFileSize } from '@/utils/formatFileSize'
import { parseApiErrorMessage } from '@/utils/apiError'
import { isReservedGalleryFolderKey } from '@/utils/gallerySearchFolder'
import { clearGalleryViewGrant } from '@/utils/galleryViewGrant'
import type { ApiStorageStatus } from '@/api/types'

const auth = useAuthStore()
const categoryNav = useCategoryNavStore()
const galleryItemsSync = useGalleryItemsSyncStore()
const navAddModalStore = useNavAddModalStore()
const appMessage = useMessageStore()
const router = useRouter()
const { profileModalOpen, currentUser } = storeToRefs(auth)

type SettingsTab = 'me' | 'settings' | 'storage' | 'recycle'
type MobileView = 'menu' | 'content'

const settingsMobileMq =
  typeof window !== 'undefined' ? window.matchMedia('(max-width: 640px)') : null
const isMobileSettings = ref(settingsMobileMq?.matches ?? false)
const mobileView = ref<MobileView>('menu')

const tab = ref<SettingsTab>('me')
const localError = ref('')
const successMsg = ref('')
const navDraft = ref<ApiCategoriesDoc | null>(null)
const privacyTablePage = ref(1)
const openPickerKey = ref<string | null>(null)
const encryptedPwdDialogVisible = ref(false)
const encryptedPwdDialogName = ref('')
const encryptedPwdInput = ref('')
const encryptedPwdError = ref('')
let encryptedPwdResolver: ((value: string | null) => void) | null = null
let successMsgTimer: ReturnType<typeof setTimeout> | null = null
const privacyEditVisible = ref(false)
const privacyEditTargetScope = ref<'major' | 'sub'>('major')
const privacyEditMajorId = ref<number | null>(null)
const privacyEditMajorIdStr = ref('')
const privacyEditSubId = ref<number | null>(null)
const privacyEditName = ref('')
const privacyEditFolderKey = ref('')
const privacyEditPolicy = ref<FolderAccessPolicy>('open')
const privacyEditEncryptedPassword = ref('')
const privacyEditHasStoredPassword = ref(false)
const privacyEditPasswordTouched = ref(false)
const privacyEditError = ref('')
const privacyEditing = ref(false)
const addGalleryVisible = ref(false)
const addGalleryMajorId = ref('')
const addGalleryName = ref('')
const addGalleryFolderKey = ref('')
const addGalleryPublic = ref(true)
const addGalleryError = ref('')
const addingGallery = ref(false)
const storageStatus = ref<ApiStorageStatus | null>(null)
const storageLoadErr = ref('')
const storageQuotaGbDraft = ref('30')
const savingStorageQuota = ref(false)
const recalculatingStorage = ref(false)
const storageTouched = ref(false)
const recycleBinRef = ref<InstanceType<typeof RecycleBinPanel> | null>(null)
const recycleTouched = ref(false)

const user = computed(() => currentUser.value)
const canManageLayout = computed(() => !!(user.value?.permissions ?? []).includes('manage_layout'))
const canManageAccounts = computed(
  () => !!(user.value?.permissions ?? []).includes('manage_accounts'),
)
const storageQuotaChanged = computed(() => {
  const status = storageStatus.value
  if (!status) return false
  const draft = Number.parseFloat(storageQuotaGbDraft.value.trim())
  const saved = Number.parseFloat(quotaGbFromBytes(status.quotaBytes))
  if (!Number.isFinite(draft) || !Number.isFinite(saved)) {
    return storageQuotaGbDraft.value.trim() !== quotaGbFromBytes(status.quotaBytes)
  }
  return draft !== saved
})
const userName = computed(
  () => user.value?.displayName?.trim() || user.value?.email || user.value?.username || '未登录',
)
const userSubText = computed(() => {
  const email = (user.value?.email ?? user.value?.username ?? '').trim()
  if (email) return email
  return `ID ${user.value?.id ?? '—'}`
})
const fallbackAvatar = computed(() => auth.resolvedAvatarUrl())
function openAccountCenter() {
  if (auth.accountCenter) window.open(auth.accountCenter, '_blank', 'noopener,noreferrer')
}
const mainTitle = computed(() => {
  if (tab.value === 'me') return '个人资料'
  if (tab.value === 'settings') return '隐私设置'
  if (tab.value === 'storage') return '存储管理'
  return '回收站'
})

const sortedMajorsForNav = computed(() => {
  const d = navDraft.value
  if (!d) return []
  return [...(d.categories ?? [])].sort((a, b) => {
    const sa = a.sort ?? Number.POSITIVE_INFINITY
    const sb = b.sort ?? Number.POSITIVE_INFINITY
    if (sa !== sb) return sa - sb
    return a.id - b.id
  })
})

type PrivacyTableRow = {
  id: string
  scope: 'major' | 'sub'
  name: string
  folderKey: string
  policyLabel: string
  majorRef: ApiCategoryGroup
  subRef?: ApiSubcategory
  children?: PrivacyTableRow[]
}

const privacyTableColumns = [
  { key: '__control', title: '', width: 70, type: 'control' as const, align: 'left' as const },
  {
    key: '__index',
    title: '#',
    width: 45,
    type: 'index' as const,
    align: 'left' as const,
  },
  { key: 'name', title: '目录名称', width: 100, ellipsis: true },
  { key: 'type', title: '类型', width: 80, align: 'left' as const },
  { key: 'folderKey', title: '目录键', width: 120, ellipsis: true },
  { key: 'policyLabel', title: '访问策略', width: 120, ellipsis: true },
  { key: 'actions', title: '操作', width: 180, fixed: 'right' as const, align: 'right' as const },
]

const deletingCategory = ref(false)
// --- API Settings Dialog ---
const LS_PREFIX = 'lh_api_key_'
const apiDialogVisible = ref(false)
const apiDialogMajorId = ref(0)
const apiDialogSubId = ref(0)
const apiDialogFolderKey = ref('')
const apiDialogTitle = ref('')
const apiDialogEnabled = ref(false)
const apiDialogHasKey = ref(false)
const apiDialogKey = ref('')
const apiDialogSaving = ref(false)

function apiKeyLS(fk: string) {
  return LS_PREFIX + fk
}
function saveKeyLS(fk: string, key: string) {
  try {
    localStorage.setItem(apiKeyLS(fk), key)
  } catch {}
}
function loadKeyLS(fk: string): string {
  try {
    return localStorage.getItem(apiKeyLS(fk)) || ''
  } catch {
    return ''
  }
}
function removeKeyLS(fk: string) {
  try {
    localStorage.removeItem(apiKeyLS(fk))
  } catch {}
}

function apiBaseURL() {
  return window.location.origin + '/api/v1/' + apiDialogFolderKey.value
}

async function openAPIDialog(row: PrivacyTableRow) {
  if (!row.subRef) return
  apiDialogMajorId.value = row.majorRef.id
  apiDialogSubId.value = row.subRef.id
  apiDialogFolderKey.value = row.folderKey
  apiDialogTitle.value = row.name
  apiDialogHasKey.value = !!row.subRef.apiKeyHash
  apiDialogKey.value = ''
  apiDialogSaving.value = false

  if (row.subRef.apiEnabled) {
    apiDialogEnabled.value = true
    apiDialogVisible.value = true
    const cached = loadKeyLS(row.folderKey)
    if (cached) {
      apiDialogKey.value = cached
    } else {
      // No cached key - generate one automatically
      await generateKeyForCurrentDialog()
    }
  } else {
    apiDialogEnabled.value = false
    apiDialogVisible.value = true
  }
}

async function generateKeyForCurrentDialog() {
  apiDialogSaving.value = true
  try {
    const patches: CategoryAPISettingsPatch[] = [
      {
        majorId: apiDialogMajorId.value,
        subId: apiDialogSubId.value,
        refreshKey: true,
      },
    ]
    const res = await patchCategoryAPISettings(patches)
    const newKey = res.newKeys[apiDialogMajorId.value + '_' + apiDialogSubId.value]
    if (newKey) {
      apiDialogKey.value = newKey
      apiDialogHasKey.value = true
      saveKeyLS(apiDialogFolderKey.value, newKey)
    }
    await categoryNav.reloadFromServer()
  } catch (e: any) {
    localError.value = parseApiErrorMessage(e, '密钥生成失败')
  } finally {
    apiDialogSaving.value = false
  }
}

async function onAPIToggle(val: boolean) {
  apiDialogSaving.value = true
  try {
    const needKey = val && !apiDialogHasKey.value
    const patches: CategoryAPISettingsPatch[] = [
      {
        majorId: apiDialogMajorId.value,
        subId: apiDialogSubId.value,
        enabled: val,
        refreshKey: needKey,
      },
    ]
    const res = await patchCategoryAPISettings(patches)
    const newKey = res.newKeys[apiDialogMajorId.value + '_' + apiDialogSubId.value]
    if (newKey) {
      apiDialogKey.value = newKey
      apiDialogHasKey.value = true
      saveKeyLS(apiDialogFolderKey.value, newKey)
    }
    apiDialogEnabled.value = val
    if (!val) {
      removeKeyLS(apiDialogFolderKey.value)
      apiDialogKey.value = ''
      apiDialogHasKey.value = false
    }
    await categoryNav.reloadFromServer()
    successMsg.value = val ? 'API 已开启' : 'API 已关闭'
  } catch (e: any) {
    apiDialogEnabled.value = !val
    localError.value = parseApiErrorMessage(e, '操作失败')
  } finally {
    apiDialogSaving.value = false
  }
}

async function onAPIRefreshKey() {
  await generateKeyForCurrentDialog()
  successMsg.value = 'API Key 已刷新，请妥善保管新密钥'
}

function onAPIDialogClose() {
  apiDialogVisible.value = false
}

function copyText(text: string, msg?: string) {
  if (!text) return
  const ta = document.createElement('textarea')
  ta.value = text
  ta.style.cssText = 'position:fixed;left:-9999px;top:-9999px;opacity:0'
  document.body.appendChild(ta)
  ta.select()
  try {
    document.execCommand('copy')
    successMsg.value = msg || '已复制'
  } catch {
    localError.value = '复制失败，请手动复制'
  } finally {
    document.body.removeChild(ta)
  }
}

function copyEndpoint(suffix: string) {
  copyText(apiBaseURL() + suffix, '已复制 ' + suffix)
}

function copyAPIKey() {
  copyText(apiDialogKey.value, 'API Key 已复制')
}
const apiSnippets = computed(() => {
  const base = apiBaseURL()
  const key = apiDialogKey.value || 'YOUR_KEY'
  const nl = '\n'
  return [
    {
      title: '获取所有文件',
      code: 'curl -H "Authorization: Bearer ' + key + '" \\' + nl + '  ' + base,
    },
    {
      title: '上传文件',
      code:
        'curl -X POST -H "Authorization: Bearer ' +
        key +
        '" \\' +
        nl +
        '  -F "file=@photo.jpg" \\' +
        nl +
        '  ' +
        base,
    },
    {
      title: '按 ID 删除',
      code:
        'curl -X DELETE -H "Authorization: Bearer ' + key + '" \\' + nl + '  ' + base + '/ITEM_ID',
    },
  ]
})

const privacyTableRows = computed<PrivacyTableRow[]>(() =>
  sortedMajorsForNav.value.map((major) => ({
    id: `major-${major.id}`,
    scope: 'major',
    name: major.name,
    folderKey: '',
    policyLabel: policyLabel(folderAccessPolicyFrom(major)),
    majorRef: major,
    children: sortedSubs(major).map((sub) => ({
      id: `sub-${major.id}-${sub.id}`,
      scope: 'sub',
      name: sub.name,
      folderKey: sub.folderKey,
      policyLabel: policyLabel(folderAccessPolicyFrom(sub)),
      majorRef: major,
      subRef: sub,
    })),
  })),
)

function sortedSubs(major: ApiCategoryGroup): ApiSubcategory[] {
  return [...(major.subcategories ?? [])].sort((a, b) => {
    const sa = a.sort ?? Number.POSITIVE_INFINITY
    const sb = b.sort ?? Number.POSITIVE_INFINITY
    if (sa !== sb) return sa - sb
    return a.id - b.id
  })
}

function onPrivacyRowEdit(row: PrivacyTableRow) {
  if (row.scope === 'major') {
    openPrivacyEditMajor(row.majorRef)
    return
  }
  if (row.subRef) openPrivacyEditSub(row.majorRef, row.subRef)
}

function categoryDeleteSuccessMessage(label: string, trashedItems: number): string {
  if (trashedItems > 0) {
    return `${label}已删除，${trashedItems} 个文件已移入回收站，可在回收站恢复或一键重建目录`
  }
  return `${label}已删除`
}

function folderKeysFromMajor(major: ApiCategoryGroup): string[] {
  return (major.subcategories ?? []).map((sub) => sub.folderKey.trim()).filter(Boolean)
}

async function refreshAfterCategoryDelete(deletedFolderKeys: string[], trashedItems: number) {
  for (const fk of deletedFolderKeys) {
    galleryItemsSync.markCategoryItemsChanged(fk)
  }
  await categoryNav.reloadFromServer()
  if (canManageLayout.value) initNavDraft()

  const currentFolderKey = String(router.currentRoute.value.params.folderKey ?? '').trim()
  if (currentFolderKey && deletedFolderKeys.includes(currentFolderKey)) {
    await router.replace({ name: 'home' })
  }

  if (trashedItems > 0 && canManageAccounts.value) {
    recycleTouched.value = true
    await nextTick()
    await recycleBinRef.value?.reload()
  }
}

async function onPrivacyRowDelete(row: PrivacyTableRow) {
  clearMessages()
  deletingCategory.value = true
  try {
    if (row.scope === 'major') {
      const deletedFolderKeys = folderKeysFromMajor(row.majorRef)
      const out = await deleteCategoryMajor(row.majorRef.id)
      successMsg.value = categoryDeleteSuccessMessage('导航', out.trashedItems)
      await refreshAfterCategoryDelete(deletedFolderKeys, out.trashedItems)
      return
    }
    if (row.subRef) {
      const deletedFolderKeys = [row.subRef.folderKey.trim()].filter(Boolean)
      const out = await deleteCategorySub(row.majorRef.id, row.subRef.id)
      successMsg.value = categoryDeleteSuccessMessage('画廊', out.trashedItems)
      await refreshAfterCategoryDelete(deletedFolderKeys, out.trashedItems)
    }
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '删除失败'
  } finally {
    deletingCategory.value = false
  }
}

function asPrivacyTableRow(row: Record<string, unknown>): PrivacyTableRow {
  return row as PrivacyTableRow
}

function syncSettingsMobileMq() {
  isMobileSettings.value = settingsMobileMq?.matches ?? false
}

function onSettingsMobileMqChange() {
  syncSettingsMobileMq()
  if (isMobileSettings.value && profileModalOpen.value) {
    mobileView.value = 'content'
  }
}

function onMenuSelect(nextTab: SettingsTab) {
  tab.value = nextTab
  if (isMobileSettings.value) {
    mobileView.value = 'content'
  }
}

function goBackToMenu() {
  mobileView.value = 'menu'
}

function close() {
  resolveEncryptedPwdDialog(null)
  openPickerKey.value = null
  auth.closeProfileModal()
}

function clearMessages() {
  localError.value = ''
  successMsg.value = ''
}

function clearSuccessMsgTimer() {
  if (successMsgTimer) {
    clearTimeout(successMsgTimer)
    successMsgTimer = null
  }
}

function pickerKeyOf(scope: 'major' | 'sub', id: string | number): string {
  return `${scope}-${String(id)}`
}

function isPickerOpen(key: string): boolean {
  return openPickerKey.value === key
}

function togglePicker(key: string) {
  openPickerKey.value = openPickerKey.value === key ? null : key
}

function closePicker() {
  openPickerKey.value = null
}

function initNavDraft() {
  if (!categoryNav.doc) return
  navDraft.value = JSON.parse(JSON.stringify(categoryNav.doc)) as ApiCategoriesDoc
}

function folderKeysForVisibilityPatch(
  doc: ApiCategoriesDoc,
  patch: CategoryVisibilityPatch,
): string[] {
  if (patch.scope === 'sub' && patch.subId != null) {
    const major = doc.categories.find((item) => item.id === patch.majorId)
    const sub = major?.subcategories.find((item) => item.id === patch.subId)
    const fk = sub?.folderKey?.trim()
    return fk ? [fk] : []
  }
  if (patch.scope === 'major') {
    const major = doc.categories.find((item) => item.id === patch.majorId)
    return (major?.subcategories ?? [])
      .map((sub) => sub.folderKey?.trim())
      .filter((fk): fk is string => !!fk)
  }
  return []
}

function notifyFolderViewCredentialChanged(doc: ApiCategoriesDoc, patch: CategoryVisibilityPatch) {
  if (!patch.encryptedPassword?.trim()) return
  for (const fk of folderKeysForVisibilityPatch(doc, patch)) {
    clearGalleryViewGrant(fk)
    galleryItemsSync.markCategoryItemsChanged(fk)
  }
}

async function persistNavPatch(patch: CategoryVisibilityPatch) {
  clearMessages()
  if (!navDraft.value || !categoryNav.doc) {
    localError.value = '无分类数据'
    return
  }
  try {
    const out = await patchCategoriesVisibility([patch])
    categoryNav.replaceDoc(out)
    navDraft.value = JSON.parse(JSON.stringify(out)) as ApiCategoriesDoc
    notifyFolderViewCredentialChanged(out, patch)
    successMsg.value = patch.encryptedPassword?.trim() ? '查看密码已更新' : '目录策略已保存'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '保存失败'
    initNavDraft()
  }
}

async function persistNamePatch(patch: CategoryNamePatch) {
  clearMessages()
  if (!navDraft.value || !categoryNav.doc) {
    localError.value = '无分类数据'
    return
  }
  try {
    const out = await patchCategoriesNames([patch])
    categoryNav.replaceDoc(out)
    navDraft.value = JSON.parse(JSON.stringify(out)) as ApiCategoriesDoc
    successMsg.value = '目录名称已保存'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '保存失败'
    initNavDraft()
  }
}

async function persistFolderKeyPatch(patch: CategoryFolderKeyPatch) {
  clearMessages()
  if (!navDraft.value || !categoryNav.doc) {
    localError.value = '无分类数据'
    return
  }
  try {
    const out = await patchCategoriesFolderKeys([patch])
    categoryNav.replaceDoc(out)
    navDraft.value = JSON.parse(JSON.stringify(out)) as ApiCategoriesDoc
    successMsg.value = '目录键已保存'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '保存失败'
    initNavDraft()
  }
}

async function persistSubMajorPatch(patch: CategorySubMajorPatch) {
  clearMessages()
  if (!navDraft.value || !categoryNav.doc) {
    localError.value = '无分类数据'
    return
  }
  try {
    const out = await patchCategoriesSubMajor([patch])
    categoryNav.replaceDoc(out)
    navDraft.value = JSON.parse(JSON.stringify(out)) as ApiCategoriesDoc
    successMsg.value = '所属导航已更新'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '保存失败'
    initNavDraft()
  }
}

function openEncryptedPwdDialog(name: string): Promise<string | null> {
  encryptedPwdDialogVisible.value = true
  encryptedPwdDialogName.value = name
  encryptedPwdInput.value = ''
  encryptedPwdError.value = ''
  return new Promise((resolve) => {
    encryptedPwdResolver = resolve
  })
}

function resolveEncryptedPwdDialog(value: string | null) {
  if (encryptedPwdResolver) {
    encryptedPwdResolver(value)
    encryptedPwdResolver = null
  }
  encryptedPwdDialogVisible.value = false
  encryptedPwdDialogName.value = ''
  encryptedPwdInput.value = ''
  encryptedPwdError.value = ''
}

function cancelEncryptedPwdDialog() {
  resolveEncryptedPwdDialog(null)
}

function confirmEncryptedPwdDialog() {
  const next = encryptedPwdInput.value.trim()
  if (next.length < 4) {
    encryptedPwdError.value = '查看密码至少 4 位'
    return
  }
  resolveEncryptedPwdDialog(next)
}

const accessPolicySelectOptions = computed(() =>
  FOLDER_ACCESS_POLICY_OPTIONS.map((item) => ({ label: item.label, value: item.value })),
)
const addGalleryMajorOptions = computed(() =>
  sortedMajorsForNav.value.map((major) => ({
    label: major.name,
    value: String(major.id),
  })),
)
const privacyEditIsEncryptedPolicy = computed(
  () =>
    privacyEditPolicy.value === 'encrypted_public' ||
    privacyEditPolicy.value === 'encrypted_hidden',
)

const STORED_VIEW_PASSWORD_MASK = '********'

function privacyEditTargetHasStoredPassword(): boolean {
  const majorId = privacyEditMajorId.value
  if (majorId == null) return false
  const major = sortedMajorsForNav.value.find((item) => item.id === majorId)
  if (!major) return false
  if (privacyEditTargetScope.value === 'major') {
    return !!major.encryptedPasswordHash?.trim()
  }
  const subId = privacyEditSubId.value
  const sub = major.subcategories.find((item) => item.id === subId)
  return !!sub?.encryptedPasswordHash?.trim()
}

function resetPrivacyEditPassword(hasStoredPassword: boolean) {
  privacyEditHasStoredPassword.value = hasStoredPassword
  privacyEditPasswordTouched.value = false
  privacyEditEncryptedPassword.value = hasStoredPassword ? STORED_VIEW_PASSWORD_MASK : ''
}

function resolvePrivacyEditPasswordInput(): string {
  const raw = privacyEditEncryptedPassword.value.trim()
  if (!privacyEditPasswordTouched.value && privacyEditHasStoredPassword.value) return ''
  if (raw === STORED_VIEW_PASSWORD_MASK) return ''
  return raw
}

function onPrivacyEditPasswordFocus() {
  if (!privacyEditPasswordTouched.value && privacyEditHasStoredPassword.value) {
    privacyEditEncryptedPassword.value = ''
    privacyEditPasswordTouched.value = true
  }
}

function onPrivacyEditPasswordModelUpdate(value: string) {
  privacyEditPasswordTouched.value = true
  privacyEditEncryptedPassword.value = value
}

const privacyEditPasswordNeedsInput = computed(() => {
  if (!privacyEditIsEncryptedPolicy.value) return false
  if (privacyEditHasStoredPassword.value && !privacyEditPasswordTouched.value) return false
  return !privacyEditEncryptedPassword.value.trim()
})

const privacyEditPasswordHint = computed(() => {
  if (!privacyEditIsEncryptedPolicy.value) return ''
  if (privacyEditHasStoredPassword.value && !privacyEditPasswordTouched.value) {
    return '已设置查看密码，输入新密码可修改'
  }
  if (privacyEditPasswordNeedsInput.value) {
    return '请设置查看密码（至少 4 位）'
  }
  return ''
})

watch(privacyEditPolicy, (policy, prev) => {
  if (!privacyEditVisible.value) return
  const nowEncrypted = policy === 'encrypted_public' || policy === 'encrypted_hidden'
  const wasEncrypted = prev === 'encrypted_public' || prev === 'encrypted_hidden'
  if (nowEncrypted && !wasEncrypted) {
    resetPrivacyEditPassword(privacyEditTargetHasStoredPassword())
  } else if (!nowEncrypted) {
    resetPrivacyEditPassword(false)
  }
})
function policyLabel(value: FolderAccessPolicy): string {
  return folderAccessPolicyLabel(value)
}

async function onMajorPolicyChange(
  major: ApiCategoryGroup,
  policy: FolderAccessPolicy,
  encryptedPassword?: string,
) {
  const before = folderAccessPolicyFrom(major)
  const nextPwd = encryptedPassword?.trim() ?? ''
  if (before === policy && !nextPwd) return
  const patch: CategoryVisibilityPatch = {
    scope: 'major',
    majorId: major.id,
    public: policy === 'open' || policy === 'encrypted_public',
    encrypted: policy === 'encrypted_public' || policy === 'encrypted_hidden',
  }
  if (patch.encrypted) {
    if (nextPwd) {
      patch.encryptedPassword = nextPwd
    } else if (!major.encryptedPasswordHash) {
      const pwd = await openEncryptedPwdDialog(major.name)
      if (!pwd) return
      patch.encryptedPassword = pwd
    }
  }
  if (before !== policy) {
    applyFolderAccessPolicy(major, policy)
  }
  await persistNavPatch(patch)
}

async function pickMajorPolicy(major: ApiCategoryGroup, policy: FolderAccessPolicy) {
  closePicker()
  await onMajorPolicyChange(major, policy)
}

async function onSubPolicyChange(
  sub: ApiSubcategory,
  policy: FolderAccessPolicy,
  encryptedPassword?: string,
) {
  const before = folderAccessPolicyFrom(sub)
  const nextPwd = encryptedPassword?.trim() ?? ''
  if (before === policy && !nextPwd) return
  const major = sortedMajorsForNav.value.find((it) => it.subcategories.some((x) => x.id === sub.id))
  if (!major) {
    localError.value = '无法定位目录所属分类'
    return
  }
  const patch: CategoryVisibilityPatch = {
    scope: 'sub',
    majorId: major.id,
    subId: sub.id,
    public: policy === 'open' || policy === 'encrypted_public',
    encrypted: policy === 'encrypted_public' || policy === 'encrypted_hidden',
  }
  if (patch.encrypted) {
    if (nextPwd) {
      patch.encryptedPassword = nextPwd
    } else if (!sub.encryptedPasswordHash) {
      const pwd = await openEncryptedPwdDialog(sub.name)
      if (!pwd) return
      patch.encryptedPassword = pwd
    }
  }
  if (before !== policy) {
    applyFolderAccessPolicy(sub, policy)
  }
  await persistNavPatch(patch)
}

async function pickSubPolicy(sub: ApiSubcategory, policy: FolderAccessPolicy) {
  closePicker()
  await onSubPolicyChange(sub, policy)
}

async function onSaveMajorName(major: ApiCategoryGroup) {
  const next = major.name.trim()
  if (!next) {
    localError.value = '目录名称不能为空'
    return
  }
  await persistNamePatch({
    scope: 'major',
    majorId: major.id,
    name: next,
  })
}

async function onSaveSubName(major: ApiCategoryGroup, sub: ApiSubcategory) {
  const next = sub.name.trim()
  if (!next) {
    localError.value = '目录名称不能为空'
    return
  }
  await persistNamePatch({
    scope: 'sub',
    majorId: major.id,
    subId: sub.id,
    name: next,
  })
}

async function onSaveSubFolderKey(major: ApiCategoryGroup, sub: ApiSubcategory) {
  const next = sub.folderKey.trim()
  if (!next) {
    localError.value = '目录键不能为空'
    return
  }
  if (!/^[A-Za-z_]+$/.test(next)) {
    localError.value = '目录键仅支持英文和下划线'
    return
  }
  if (isReservedGalleryFolderKey(next)) {
    localError.value = '目录键 search 为系统保留，不可使用'
    return
  }
  await persistFolderKeyPatch({
    majorId: major.id,
    subId: sub.id,
    folderKey: next,
  })
}

function formatDateText(raw?: string): string {
  const text = raw?.trim() || ''
  if (!text) return '—'
  const d = new Date(text)
  if (Number.isNaN(d.getTime())) return text
  return d.toLocaleString()
}

function quotaGbFromBytes(bytes: number): string {
  const gb = bytes / (1024 * 1024 * 1024)
  if (!Number.isFinite(gb) || gb <= 0) return '30'
  const rounded = Math.round(gb * 100) / 100
  return String(rounded)
}

async function loadStorageStatus() {
  storageLoadErr.value = ''
  try {
    const st = await fetchStorageStatus()
    storageStatus.value = st
    storageQuotaGbDraft.value = quotaGbFromBytes(st.quotaBytes)
  } catch (e: unknown) {
    storageLoadErr.value = e instanceof Error ? e.message : '加载失败'
    storageStatus.value = null
  }
}

async function onSaveStorageQuota() {
  clearMessages()
  const gb = Number.parseFloat(storageQuotaGbDraft.value.trim())
  if (!Number.isFinite(gb) || gb <= 0) {
    localError.value = '请输入有效的配额（GB）'
    return
  }
  savingStorageQuota.value = true
  try {
    storageStatus.value = await patchStorageQuota(gb)
    storageQuotaGbDraft.value = quotaGbFromBytes(storageStatus.value.quotaBytes)
    successMsg.value = '存储配额已更新'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    savingStorageQuota.value = false
  }
}

async function onRecalculateStorage() {
  clearMessages()
  recalculatingStorage.value = true
  try {
    storageStatus.value = await recalculateStorage()
    storageQuotaGbDraft.value = quotaGbFromBytes(storageStatus.value.quotaBytes)
    successMsg.value = '存储用量已重新统计'
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '统计失败'
  } finally {
    recalculatingStorage.value = false
  }
}

function openPrivacyEditMajor(major: ApiCategoryGroup) {
  privacyEditVisible.value = true
  privacyEditing.value = false
  privacyEditTargetScope.value = 'major'
  privacyEditMajorId.value = major.id
  privacyEditSubId.value = null
  privacyEditName.value = major.name
  privacyEditPolicy.value = folderAccessPolicyFrom(major)
  resetPrivacyEditPassword(!!major.encryptedPasswordHash?.trim())
  privacyEditError.value = ''
}

function openPrivacyEditSub(major: ApiCategoryGroup, sub: ApiSubcategory) {
  privacyEditVisible.value = true
  privacyEditing.value = false
  privacyEditTargetScope.value = 'sub'
  privacyEditMajorId.value = major.id
  privacyEditMajorIdStr.value = String(major.id)
  privacyEditSubId.value = sub.id
  privacyEditName.value = sub.name
  privacyEditFolderKey.value = sub.folderKey
  privacyEditPolicy.value = folderAccessPolicyFrom(sub)
  resetPrivacyEditPassword(!!sub.encryptedPasswordHash?.trim())
  privacyEditError.value = ''
}

function closePrivacyEditDialog() {
  privacyEditVisible.value = false
  privacyEditing.value = false
  resetPrivacyEditPassword(false)
  privacyEditError.value = ''
}

async function savePrivacyEditDialog() {
  if (privacyEditing.value) return
  privacyEditError.value = ''
  privacyEditing.value = true
  try {
    const majorId = privacyEditMajorId.value
    if (majorId == null) return
    const nextName = privacyEditName.value.trim()
    if (!nextName) {
      privacyEditError.value = '名称不能为空'
      return
    }
    if (privacyEditTargetScope.value === 'major') {
      const major = sortedMajorsForNav.value.find((item) => item.id === majorId)
      if (!major) return
      if (major.name.trim() !== nextName) {
        await persistNamePatch({ scope: 'major', majorId, name: nextName })
      }
      const nextPwd = resolvePrivacyEditPasswordInput()
      if (nextPwd && nextPwd.length < 4) {
        privacyEditError.value = '查看密码至少 4 位'
        return
      }
      if (privacyEditIsEncryptedPolicy.value && !privacyEditTargetHasStoredPassword() && !nextPwd) {
        privacyEditError.value = '请填写查看密码（至少 4 位）'
        return
      }
      if (folderAccessPolicyFrom(major) !== privacyEditPolicy.value || !!nextPwd) {
        await onMajorPolicyChange(major, privacyEditPolicy.value, nextPwd)
      }
      closePrivacyEditDialog()
      return
    }

    const subId = privacyEditSubId.value
    if (subId == null) return
    const targetMajorId = Number.parseInt(privacyEditMajorIdStr.value, 10)
    if (!Number.isFinite(targetMajorId)) {
      privacyEditError.value = '请选择所属导航'
      return
    }
    let effectiveMajorId = majorId
    const major = sortedMajorsForNav.value.find((item) => item.id === majorId)
    const sub = major?.subcategories.find((item) => item.id === subId)
    if (!major || !sub) return
    if (targetMajorId !== majorId) {
      await persistSubMajorPatch({ majorId, subId, targetMajorId })
      effectiveMajorId = targetMajorId
    }
    if (sub.name.trim() !== nextName) {
      await persistNamePatch({ scope: 'sub', majorId: effectiveMajorId, subId, name: nextName })
    }

    const nextFolderKey = privacyEditFolderKey.value.trim()
    if (!nextFolderKey) {
      privacyEditError.value = '目录键不能为空'
      return
    }
    if (!/^[A-Za-z_]+$/.test(nextFolderKey)) {
      privacyEditError.value = '目录键仅支持英文和下划线'
      return
    }
    if (sub.folderKey.trim() !== nextFolderKey) {
      await persistFolderKeyPatch({ majorId: effectiveMajorId, subId, folderKey: nextFolderKey })
    }

    const nextPwd = resolvePrivacyEditPasswordInput()
    if (nextPwd && nextPwd.length < 4) {
      privacyEditError.value = '查看密码至少 4 位'
      return
    }
    const subAfterMove =
      sortedMajorsForNav.value
        .find((item) => item.id === effectiveMajorId)
        ?.subcategories.find((item) => item.id === subId) ?? sub
    if (
      privacyEditIsEncryptedPolicy.value &&
      !subAfterMove.encryptedPasswordHash?.trim() &&
      !nextPwd
    ) {
      privacyEditError.value = '请填写查看密码（至少 4 位）'
      return
    }
    if (folderAccessPolicyFrom(subAfterMove) !== privacyEditPolicy.value || !!nextPwd) {
      await onSubPolicyChange(subAfterMove, privacyEditPolicy.value, nextPwd)
    }
    closePrivacyEditDialog()
  } finally {
    privacyEditing.value = false
  }
}

function openAddPrivacyDialog() {
  navAddModalStore.openPrimary()
}

function openAddGalleryDialog() {
  addGalleryVisible.value = true
  addGalleryMajorId.value = addGalleryMajorOptions.value[0]?.value ?? ''
  addGalleryName.value = ''
  addGalleryFolderKey.value = ''
  addGalleryPublic.value = true
  addGalleryError.value = ''
}

function closeAddGalleryDialog() {
  addGalleryVisible.value = false
}

const galleryFolderKeyPattern = /^[a-z0-9][a-z0-9_]{1,62}$/

async function submitAddGalleryDialog() {
  const majorId = Number.parseInt(addGalleryMajorId.value, 10)
  const name = addGalleryName.value.trim()
  const folderKey = addGalleryFolderKey.value.trim().toLowerCase()
  if (!Number.isFinite(majorId)) {
    addGalleryError.value = '请选择所属导航'
    return
  }
  if (!name) {
    addGalleryError.value = '画廊名称不能为空'
    return
  }
  if (!galleryFolderKeyPattern.test(folderKey)) {
    addGalleryError.value = '目录键格式错误，请使用 2-63 位小写字母/数字/下划线'
    return
  }
  if (isReservedGalleryFolderKey(folderKey)) {
    addGalleryError.value = '目录键 search 为系统保留，请换一个名称'
    return
  }
  addingGallery.value = true
  addGalleryError.value = ''
  try {
    const out = await postCategorySub({
      majorId,
      name,
      folderKey,
      public: addGalleryPublic.value,
    })
    categoryNav.replaceDoc(out)
    initNavDraft()
    successMsg.value = '画廊已添加'
    closeAddGalleryDialog()
  } catch (e: unknown) {
    addGalleryError.value = e instanceof Error ? e.message : '添加失败'
  } finally {
    addingGallery.value = false
  }
}

async function onLogout() {
  await auth.logout()
}

function onDocPointerdown(e: PointerEvent) {
  const t = e.target as HTMLElement | null
  if (!t?.closest('.settings-picker')) {
    closePicker()
  }
}

watch(profileModalOpen, async (visible) => {
  if (!visible) {
    mobileView.value = 'menu'
    navDraft.value = null
    privacyTablePage.value = 1
    addGalleryVisible.value = false
    closePicker()
    resolveEncryptedPwdDialog(null)
    recycleTouched.value = false
    return
  }
  clearMessages()
  mobileView.value = 'menu'
  tab.value = 'me'
  try {
    await categoryNav.fetchFromServer()
    await auth.refreshStatus()
    if (!auth.authenticated) return
    if (canManageLayout.value) initNavDraft()
    const pendingTab = auth.takePendingProfileTab()
    if (pendingTab === 'nav' && canManageLayout.value) tab.value = 'settings'
    if (pendingTab === 'recycle' && canManageAccounts.value) tab.value = 'recycle'
    if (pendingTab && isMobileSettings.value) {
      mobileView.value = 'content'
    }
  } catch (e: unknown) {
    localError.value = e instanceof Error ? e.message : '加载失败'
  }
})

watch(canManageAccounts, (allowed) => {
  if (!allowed && (tab.value === 'storage' || tab.value === 'recycle')) tab.value = 'me'
})

watch(canManageLayout, (allowed) => {
  if (allowed) return
  navDraft.value = null
  privacyEditVisible.value = false
  addGalleryVisible.value = false
  apiDialogVisible.value = false
  resolveEncryptedPwdDialog(null)
})

watch(tab, async (nextTab) => {
  if (!profileModalOpen.value) return
  closePicker()
  clearMessages()
  if (nextTab === 'settings') privacyTablePage.value = 1
  if (nextTab === 'storage' && canManageAccounts.value && !storageTouched.value) {
    storageTouched.value = true
    await loadStorageStatus()
  }
  if (nextTab === 'recycle' && canManageAccounts.value) {
    if (!recycleTouched.value) recycleTouched.value = true
    await nextTick()
    try {
      await recycleBinRef.value?.reload()
    } catch {
      /* RecycleBinPanel 自行展示 loadErr */
    }
  }
  if (nextTab === 'settings' && canManageLayout.value && !navDraft.value) {
    initNavDraft()
  }
})

watch(successMsg, (msg) => {
  clearSuccessMsgTimer()
  if (msg?.trim()) {
    appMessage.show(msg, {
      type: 'success',
      duration: 2400,
    })
  }
  if (!msg) return
  successMsgTimer = setTimeout(() => {
    successMsg.value = ''
    successMsgTimer = null
  }, 2600)
})

watch(localError, (msg) => {
  if (!msg?.trim()) return
  appMessage.show(msg, {
    type: 'error',
    duration: 2800,
  })
})

onMounted(() => {
  syncSettingsMobileMq()
  settingsMobileMq?.addEventListener('change', onSettingsMobileMqChange)
  document.addEventListener('pointerdown', onDocPointerdown)
})

onUnmounted(() => {
  clearSuccessMsgTimer()
  settingsMobileMq?.removeEventListener('change', onSettingsMobileMqChange)
  document.removeEventListener('pointerdown', onDocPointerdown)
})
</script>

<style scoped lang="scss">
.settings-modal {
  width: 100%;
  height: 100%;

  .content-box {
    width: 100%;
    height: 100%;
    background-color: #fff;
    position: relative;
    border-radius: 6px;
    overflow: hidden;
    display: flex;
    box-shadow: 0 28px 56px -24px rgba(0, 0, 0, 0.16);

    &.is-mobile {
      flex-direction: column;

      .sidebar,
      .content {
        width: 100%;
        flex: 1;
        min-height: 0;
      }
    }

    .sidebar {
      width: 220px;
      height: 100%;
      /* background-color: #fafafa; */
      display: flex;
      flex-direction: column;

      .avatar-box {
        display: flex;
        align-items: center;
        padding: 1rem;
        box-sizing: border-box;
        gap: 1rem;

        .avatar {
          width: 40px;
          height: 40px;
          border-radius: 50%;
          overflow: hidden;
          img {
            width: 100%;
            height: 100%;
            object-fit: cover;
          }
        }
        .info {
          font-size: 12px;
          line-height: 20px;

          .text {
            font-weight: bold;
            font-size: 14px;
          }
        }
      }
      .menu-box {
        width: 100%;
        height: 100%;
        margin-top: 1rem;
        .menu-item {
          display: flex;
          align-items: center;
          gap: 8px;
          padding: 6px 24px;
          font-size: 14px;
          color: #666;
          cursor: pointer;
          margin-bottom: 6px;

          &.active,
          &:hover {
            color: #333;
            background-color: #efefee;
          }

          &__icon {
            width: 16px;
            height: 16px;
            flex: 0 0 16px;
            display: block;
            object-fit: contain;
          }

          &__text {
            min-width: 0;
          }
        }
      }

      .footer-box {
        width: 100%;
        padding: 1rem;
        box-sizing: border-box;

        .footer-item {
          font-size: 12px;
          border-radius: 6px;
          border: 1px solid #e5e5e5;
          padding: 6px 1rem;
          cursor: pointer;
          user-select: none;

          &:active {
            background-color: #efefee;
          }
        }
      }
    }

    .content {
      padding: 1rem;
      box-sizing: border-box;
      flex: 1;
      min-width: 0;
      display: flex;
      flex-direction: column;

      .title {
        position: relative;
        display: flex;
        align-items: center;
        gap: 4px;
        font-size: 16px;
        color: #333;
        padding-bottom: 1rem;
        border-bottom: 1px solid #e5e5e5;
        margin-bottom: 1rem;

        .mobile-back-btn {
          display: inline-flex;
          align-items: center;
          justify-content: center;
          width: 26px;
          height: 26px;
          margin: 0;
          padding: 0;
          padding-top: 2px;
          padding-right: 4px;
          margin-right: 6px;
          border: none;
          border-radius: 6px;
          background: transparent;
          cursor: pointer;
          flex-shrink: 0;

          img {
            width: 24px;
            height: 24px;
            display: block;
          }

          &:active {
            background: #efefee;
          }
        }

        .close {
          width: 24px;
          height: 24px;
          border-radius: 50%;
          cursor: pointer;

          img {
            width: 100%;
            height: 100%;
          }
        }
      }

      .panel-box {
        width: 100%;
        height: 100%;
        min-width: 0;
        overflow-y: auto;
        overflow-x: hidden;
        padding-right: 2px;
        padding-bottom: 1rem;

        .mt-16 {
          margin-top: 16px;
        }

        .profile-identity {
          display: grid;
          justify-items: center;
          gap: 10px;
          padding: 10px 0 28px;
        }

        .profile-name {
          display: flex;
          align-items: center;
          justify-content: center;
          gap: 8px;
          max-width: 100%;

          h2 { margin: 0; font-size: 18px; line-height: 1.4; overflow-wrap: anywhere; }
        }

        .profile-admin {
          flex: none;
          padding: 2px 7px;
          border-radius: 4px;
          background: #111;
          color: #fff;
          font-size: 11px;
          line-height: 16px;
        }

        .profile-fields {
          margin: 0;

          dt { font-size: 14px; font-weight: 600; line-height: 24px; color: #333; }
          dd { margin: 4px 0 0; font-size: 14px; line-height: 22px; color: #555; overflow-wrap: anywhere; }
        }

        .profile-avatar {
          display: block;
          width: 64px;
          height: 64px;
          object-fit: cover;
          border-radius: 50%;
        }

        .profile-actions {
          display: flex;
          flex-wrap: wrap;
          align-items: center;
          justify-content: space-between;
          gap: 8px 16px;
          margin-top: 20px;

          p { margin: 0; font-size: 12px; line-height: 20px; color: #666; }
        }

        .status-message {
          margin: 0 0 12px;
          font-size: 12px;
          line-height: 18px;
          padding: 8px 10px;
          border-radius: 6px;
        }

        .is-error {
          color: #c53030;
          background: #fff5f5;
          border: 1px solid #fed7d7;
        }

        .is-success {
          color: #276749;
          background: #f0fff4;
          border: 1px solid #c6f6d5;
        }

        .setting-item {
          display: flex;
          justify-content: space-between;
          align-items: center;

          .item-left {
            .item-title {
              font-size: 14px;
              color: #333;
              font-weight: bold;
              line-height: 24px;
            }
            .item-value {
              font-size: 12px;
              color: #666;
              line-height: 20px;
            }
          }

          .item-right {
            display: flex;
            align-items: center;
            gap: 8px;
            margin-top: 24px;
          }
        }

        .form-box {
          margin-top: 8px;
          border: 1px solid #f0f0f0;
          border-radius: 6px;
          padding: 10px;
          display: flex;
          flex-direction: column;
          gap: 8px;
        }

        .form-actions {
          display: flex;
          justify-content: flex-end;
          margin-top: 10px;
        }

        .privacy-divider {
          border-top: 1px dashed #ececec;
          margin: 14px 0 10px;
        }

        .privacy-title {
          font-size: 14px;
          color: #333;
          font-weight: bold;
          line-height: 24px;
          margin-bottom: 8px;
        }

        .privacy-head {
          display: flex;
          align-items: center;
          justify-content: space-between;
          gap: 10px;
          margin-bottom: 10px;
        }

        .privacy-head-actions {
          display: inline-flex;
          align-items: center;
          gap: 6px;
          flex-wrap: wrap;
        }

        .storage-box {
          .storage-desc {
            margin: 8px 0 0;
            font-size: 12px;
            color: #666;
            line-height: 20px;
          }

          .storage-calculated-at {
            margin: 12px 0 0;
            font-size: 12px;
            color: #9ca3af;
          }

          .storage-quota-input {
            max-width: 160px;
          }

          .storage-actions {
            display: inline-flex;
            flex-wrap: wrap;
            gap: 6px;
            justify-content: flex-end;
          }
        }

        .privacy-name {
          font-size: 13px;
          color: #222;
          font-weight: 600;
        }

        .privacy-policy {
          font-size: 12px;
          color: #555;
        }

        .privacy-collapse {
          border: 1px solid #f0f0f0;
          border-radius: 6px;
          margin-bottom: 10px;
          overflow: hidden;
          background: #fff;
        }

        .privacy-collapse-summary {
          list-style: none;
          display: flex;
          justify-content: space-between;
          align-items: center;
          flex-wrap: wrap;
          gap: 12px;
          padding: 10px;
          background: #fafafa;
          cursor: pointer;

          &::-webkit-details-marker {
            display: none;
          }
        }

        .privacy-collapse-left {
          display: flex;
          align-items: center;
          flex-wrap: wrap;
          gap: 8px;
          min-width: 0;
          flex: 1;
        }

        .privacy-collapse-title {
          font-size: 14px;
          font-weight: bold;
          color: #333;
        }

        .privacy-collapse-right {
          min-width: 220px;
          display: flex;
          align-items: center;
          justify-content: flex-end;
          gap: 8px;
          margin-left: auto;
        }

        .privacy-collapse-body {
          border-top: 1px solid #f0f0f0;
          min-width: 0;
        }

        .privacy-table,
        .privacy-table .is-mono {
          font-family:
            ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New',
            monospace;
          color: #666;
        }

        .major-name-input {
          width: 180px;
        }

        .table-select {
          min-width: 110px;
        }

        .table-actions {
          display: flex;
          flex-wrap: wrap;
          gap: 6px;
        }

        .settings-picker {
          width: 100%;
          min-width: 0;
        }

        .masonry-cols-picker {
          position: relative;
          display: inline-flex;
          align-items: center;
          min-height: 32px;
          border-radius: 6px;
          border: 1px solid #e5e5e5;
          background: #fff;
          padding: 0 6px;
          box-sizing: border-box;

          &.is-menu-open {
            z-index: 30;
          }

          &__control {
            position: relative;
            width: 100%;
            min-width: 0;
          }

          &__trigger {
            display: inline-flex;
            align-items: center;
            justify-content: space-between;
            gap: 6px;
            width: 100%;
            min-width: 0;
            height: 30px;
            padding: 0 4px;
            margin: 0;
            border: 0;
            border-radius: 6px;
            background: transparent;
            font-size: 12px;
            color: #333;
            text-align: left;
            cursor: pointer;

            &:disabled {
              cursor: not-allowed;
              opacity: 0.6;
            }

            &:focus-visible {
              outline: none;
            }

            &.is-open .masonry-cols-picker__chevron {
              transform: rotate(180deg);
            }
          }

          &__value {
            flex: 1;
            min-width: 0;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
          }

          &__chevron {
            flex-shrink: 0;
            width: 10px;
            height: 6px;
            background: #9a9a9a;
            clip-path: polygon(0 0, 100% 0, 50% 100%);
            transition: transform 0.15s ease;
          }

          &__menu {
            position: absolute;
            top: calc(100% + 6px);
            left: -6px;
            right: -6px;
            margin: 0;
            padding: 4px;
            list-style: none;
            border: 1px solid #e9e9e9;
            border-radius: 8px;
            background: #fff;
            box-shadow: 0 12px 24px rgba(0, 0, 0, 0.12);
            box-sizing: border-box;
          }

          &__menu-item {
            margin: 0;
            padding: 0;
          }

          &__option {
            display: block;
            width: 100%;
            margin: 0;
            padding: 7px 8px;
            border: 0;
            border-radius: 6px;
            background: transparent;
            color: #555;
            font-size: 12px;
            text-align: left;
            cursor: pointer;

            &:hover {
              background: #f5f5f5;
              color: #222;
            }

            &[aria-selected='true'] {
              background: #efefee;
              color: #111;
              font-weight: 600;
            }
          }
        }

        .table-wrap {
          width: 100%;
          max-width: 100%;
          border: 1px solid #f0f0f0;
          border-radius: 6px;
          overflow-x: auto;
          scrollbar-gutter: stable both-edges;
        }

        .table-scroll-wrap {
          width: 100%;
          max-width: 100%;
          overflow-x: auto;
          scrollbar-gutter: stable both-edges;
        }

        .privacy-table {
          width: max-content;
          min-width: 100%;
          table-layout: auto;

          th,
          td {
            white-space: nowrap;
          }

          th:first-child,
          td:first-child {
            position: sticky;
            left: 0;
            min-width: 180px;
            z-index: 3;
            background: #fff;
            box-shadow: 1px 0 0 #f0f0f0;
          }

          th:last-child,
          td:last-child {
            position: sticky;
            right: 0;
            min-width: 152px;
            z-index: 3;
            background: #fff;
            box-shadow: -1px 0 0 #f0f0f0;
          }

          th:first-child,
          th:last-child {
            z-index: 4;
            background: #fafafa;
          }
        }

      }
    }
  }
}

.inline-dialog {
  width: 100%;
  height: auto;
  background: transparent;
  border-radius: 0;
  padding: 0;
  box-sizing: border-box;
  box-shadow: none;
  border: none;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.inline-dialog-title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 700;
  color: #333;
}

.inline-dialog-desc {
  margin: 0 0 10px;
  font-size: 12px;
  color: #666;
  line-height: 18px;
}

.inline-dialog-error {
  margin: 8px 0 0;
  font-size: 12px;
  color: #c53030;
}

.inline-dialog-hint {
  margin: 6px 0 0;
  font-size: 12px;
  color: #666;
  line-height: 18px;

  &.is-warn {
    color: #c53030;
  }
}

.inline-dialog-actions {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.nav-add__label {
  display: block;
  margin: 0.65rem 0 0.35rem;
  font-size: 12px;
  font-weight: 600;
  color: #000;
}

/* --- API Dialog --- */
.api-dialog {
  margin-bottom: 20px;
  &__fk {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    background: #f7f7f6;
    border-radius: 6px;
    margin-bottom: 16px;
    font-size: 12px;
    line-height: 20px;
    color: #999;
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 12px;
      color: #444;
    }
  }
  &__fk-label {
    flex-shrink: 0;
  }
  &__row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 10px 0;
    border-bottom: 1px solid #f0f0f0;
    margin-bottom: 16px;
  }
  &__row-label {
    font-size: 13px;
    font-weight: 600;
    color: #333;
  }
  &__section {
    margin-bottom: 18px;
  }
  &__section-title {
    font-size: 12px;
    font-weight: 600;
    color: #666;
    margin: 0 0 8px;
    line-height: 20px;
  }
  &__keybox {
    background: #fafafa;
    border: 1px solid #eee;
    border-radius: 6px;
    padding: 10px 12px;
    min-height: 18px;
    margin-bottom: 10px;
  }
  &__keyval {
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    font-size: 12px;
    color: #111;
    word-break: break-all;
    line-height: 18px;
    display: block;
    user-select: all;
    cursor: text;
  }
  &__keyph {
    font-size: 12px;
    color: #ccc;
    line-height: 18px;
  }
  &__btns {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
    margin-bottom: 8px;
  }
  &__warn {
    margin: 0;
    font-size: 12px;
    color: #92600a;
    line-height: 18px;
  }
  &__table {
    border: 1px solid #eee;
    border-radius: 6px;
    overflow: hidden;
  }
  &__tr {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 12px;
    font-size: 12px;
    line-height: 20px;
    background: #fff;
    cursor: pointer;
    transition: background 0.1s;
    &:hover {
      background: #f7f7f6;
    }
    &:nth-child(even) {
      background: #fafafa;
      &:hover {
        background: #f3f3f1;
      }
    }
    &:not(:last-child) {
      border-bottom: 1px solid #f0f0f0;
    }
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      color: #333;
    }
  }
  &__tr-desc {
    font-size: 11px;
    color: #bbb;
    margin-left: auto;
    white-space: nowrap;
  }
  &__auth {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      color: #555;
      background: #f7f7f6;
      padding: 3px 8px;
      border-radius: 4px;
      border: 1px solid #eee;
      line-height: 18px;
    }
  }
  &__tutorial {
    margin-top: 4px;
  }
  &__snippet {
    margin-bottom: 10px;
    &:last-child {
      margin-bottom: 0;
    }
  }
  &__snippet-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 4px;
  }
  &__snippet-title {
    font-size: 11px;
    font-weight: 600;
    color: #555;
  }
  &__snippet-copy {
    font-size: 11px;
    color: #888;
    cursor: pointer;
    &:hover {
      color: #333;
    }
  }
  &__doc {
    margin-bottom: 14px;
    &:last-child {
      margin-bottom: 0;
    }
  }
  &__doc-heading {
    font-size: 13px;
    font-weight: 600;
    color: #333;
    margin: 0 0 4px;
    line-height: 22px;
  }
  &__doc-text {
    font-size: 12px;
    color: #888;
    margin: 0 0 10px;
    line-height: 18px;
  }
  &__doc-group {
    margin-bottom: 10px;
    &:last-child {
      margin-bottom: 0;
    }
  }
  &__doc-label {
    font-size: 11px;
    font-weight: 600;
    color: #999;
    margin: 0 0 4px;
    line-height: 18px;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }
  &__code {
    margin: 0;
    padding: 10px 12px;
    background: #fafafa;
    border: 1px solid #eee;
    border-radius: 6px;
    overflow-x: auto;
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      color: #333;
      line-height: 20px;
      white-space: pre;
    }
  }
  &__params {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  &__param {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: #666;
    line-height: 20px;
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      color: #333;
      background: #f5f5f3;
      padding: 1px 5px;
      border-radius: 3px;
      border: 1px solid #eee;
    }
  }
  &__param-tag {
    font-size: 10px;
    font-weight: 600;
    padding: 1px 5px;
    border-radius: 3px;
    background: #dc2626;
    color: #fff;
    flex-shrink: 0;
    &--opt {
      background: #999;
    }
  }
  &__snippet-code {
    margin: 0;
    padding: 10px 12px;
    background: #fafafa;
    border: 1px solid #eee;
    border-radius: 6px;
    overflow-x: auto;
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      color: #333;
      line-height: 20px;
      white-space: pre;
    }
  }
}
.api-badge {
  font-size: 10px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 3px;
  color: #fff;
  flex-shrink: 0;
  min-width: 36px;
  text-align: center;
  line-height: 18px;
  &--get {
    background: #3b82f6;
  }
  &--post {
    background: #16a34a;
  }
  &--put {
    background: #8b5cf6;
  }
  &--del {
    background: #dc2626;
  }
}
</style>
