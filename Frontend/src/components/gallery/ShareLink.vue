<template>
  <div class="share-link">
    <span dir="ltr">{{ url }}</span>
    <Button type="info" size="small" :icon-src="iconCopy" :aria-label="'复制' + label"
      @click="copyLink(folder, url)">复制</Button>
  </div>
</template>

<script setup lang="ts">
import Button from '@/components/shared-ui/Button.vue'
import iconCopy from '@/assets/icon/copy.svg?url'
import { useGalleryLinks } from '@/composables/useGalleryLinks'

defineProps<{ folder: string; url: string; label: string }>()
const { copyLink } = useGalleryLinks()
</script>

<style scoped lang="scss">
.share-link {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 7px 6px 12px;
  border-radius: 6px;
  background: #f5f5f7;
  span {
    min-width: 0;
    flex: 1;
    font: 12px/1.55 ui-monospace, Consolas, monospace;
    overflow-wrap: anywhere;
    user-select: all;
  }
  :deep(.ui-button) {
    background: white;
    border: 1px solid #e8e8ea;
    &:hover { background: #fafafa; }
  }
  :deep(.ui-button__icon) { width: 13px; height: 13px; }
}
</style>
