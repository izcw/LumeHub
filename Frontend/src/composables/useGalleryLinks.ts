import { useCategoryNavStore } from '@/stores/categoryNav'
import { useMessageStore } from '@/stores/message'
import { copyTextToClipboard } from '@/utils/clipboard'
import { folderResourceRequiresViewKeyByFolderKey } from '@/utils/galleryAccess'
import { getGalleryViewGrant } from '@/utils/galleryViewGrant'
import { buildShareableResourceUrl, resourceLinkForDisplay } from '@/utils/resourceUrl'

/** 卡片、查看器与分享弹窗使用相同的加密相册复制规则。 */
export function useGalleryLinks() {
  const nav = useCategoryNavStore()
  const message = useMessageStore()
  const requiresKey = (folder: string) => folderResourceRequiresViewKeyByFolderKey(nav.doc, folder)

  async function copyLink(folder: string, raw: string) {
    if (!raw) return false
    const requiresViewKey = requiresKey(folder)
    const viewKey = requiresViewKey ? getGalleryViewGrant(folder) : ''
    const url = buildShareableResourceUrl(resourceLinkForDisplay(raw), { requiresViewKey, viewKey })
    const copied = await copyTextToClipboard(url)
    if (!copied) message.show('复制失败，请手动复制链接', 'error')
    else if (requiresViewKey && !viewKey)
      message.show('链接已复制，访问时需在链接后加 ?k=查看密码', 'success')
    else message.show('链接已复制', 'success')
    return copied
  }

  return { copyLink, requiresKey }
}
