<template>
  <div class="upload-progress" :data-state="task.status">
    <div class="task-progress" role="progressbar" :aria-label="task.name" :aria-valuenow="task.progress">
      <span :style="{ transform: 'scaleX(' + task.progress / 100 + ')' }" />
    </div>
    <div class="task-caption">
      <span role="status" :title="caption">{{ caption }}</span>
      <span v-if="task.status === 'saving' && task.verified != null && task.verified < task.total">
        已校验 {{ formatSize(task.verified) }} / {{ formatSize(task.total) }}
      </span>
      <span v-else-if="task.status === 'uploading'">{{ formatSize(task.loaded) }} / {{ formatSize(task.total) }} · {{ task.progress }}%</span>
      <span v-else-if="task.status === 'waiting' || task.status === 'paused'">
        已传 {{ formatSize(task.confirmed) }} / {{ formatSize(task.total) }}
      </span>
      <span v-else>{{ formatSize(task.total) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { UploadTask, UploadTaskStatus } from '@/views/gallery/types'

const props = defineProps<{ task: UploadTask }>()
const caption = computed(() => {
  const { task } = props
  if (task.errorText) return task.errorText
  if (task.status === 'paused' && task.sourceStorage === 'saving') return '正在缓存，暂勿刷新'
  if (task.sourceStorage === 'memory') return statusLabels[task.status] + ' · 刷新后需重选'
  return statusLabels[task.status]
})

const statusLabels: Record<UploadTaskStatus, string> = {
  queued: '排队中', checking: '校验分片', uploading: '上传中', retrying: '正在重试',
  saving: '正在保存', offline: '网络恢复后继续', paused: '已暂停',
  restoring: '正在恢复本地文件', waiting: '重选原文件续传',
  success: '已完成', error: '上传失败', canceled: '已取消',
}
function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  return Number((bytes / 1024 ** i).toFixed(i ? 1 : 0)) + ' ' + units[i]
}
</script>

<style scoped lang="scss">
.upload-progress {
  min-width: 0;
  &[data-state='error'] {
    .task-caption span:first-child { color: #ac3125; }
    .task-progress span { background: #bc402d; }
  }
  &[data-state='paused'], &[data-state='waiting'], &[data-state='offline'] {
    .task-progress span { background: #999; }
  }
  &[data-state='canceled'] .task-progress span { background: transparent; }
}
.task-caption {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 26px;
  font-size: var(--upload-caption-size, 11px);
  color: #75757b;
  font-variant-numeric: tabular-nums;
  span:first-child {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: var(--upload-caption-wrap, nowrap);
  }
  span + span { flex: none; }
}
.task-progress {
  background: #ededee; border-radius: 4px; height: 3px; margin: 3px 0; overflow: hidden;
  span { display: block; height: 100%; background: #171719; transform-origin: left center; }
}
</style>
