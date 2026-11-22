import { defineStore } from 'pinia'
import { computed, nextTick, ref } from 'vue'
import axios from 'axios'
import { http } from '@/api/http'
import { fetchAuthMe, fetchAuthStatus } from '@/api/authApi'
import type { ApiAccountPublic } from '@/api/types'
import { useMessageStore } from '@/stores/message'
import defaultAvatar from '@/assets/icon/person.svg'

export const useAuthStore = defineStore('auth', () => {
  const authenticated = ref(false)
  const accountCenter = ref('')
  /** 是否已成功拉取过 /api/auth/status（与网络失败区分） */
  const authStatusLoaded = ref(false)
  /** 首次登录状态校验尚未结束（刷新后避免误判未登录） */
  const authBootstrapping = ref(true)
  /** 拉取登录状态时网络/服务端错误 */
  const authStatusError = ref('')
  const currentUser = ref<ApiAccountPublic | null>(null)

  /** 来自 GET /api/auth/status + accounts.json */
  const guestAvatarUrl = ref('')
  const loggedInFallbackAvatarUrl = ref('')

  const loginModalOpen = ref(false)
  const loginModalMessage = ref('')

  const profileModalOpen = ref(false)
  /** 打开资料弹窗时希望切换到的标签（在弹窗内消费一次后清空） */
  const pendingProfileTab = ref<'me' | 'nav' | 'recycle' | null>(null)

  let sessionExpiryTimer: number | undefined
  let statusInflight: Promise<void> | null = null

  function scheduleStatusCheck(delayMs: number) {
    window.clearTimeout(sessionExpiryTimer)
    sessionExpiryTimer = window.setTimeout(() => {
      if (!document.hidden) void refreshStatus()
    }, delayMs)
  }

  async function refreshStatus() {
    if (statusInflight) return statusInflight
    statusInflight = (async () => {
      authBootstrapping.value = !authStatusLoaded.value
      authStatusError.value = ''
      try {
        const data = await fetchAuthStatus()
        // During a rolling update older backends expose the profile only through /me.
        const profile = data.authenticated && data.user === undefined
          ? (await fetchAuthMe()).user
          : data.user
        accountCenter.value = data.accountCenter ?? ''
        window.clearTimeout(sessionExpiryTimer)
        if (data.authenticated && typeof data.expiresInMs === 'number') {
          const nextCheck = Math.min(data.expiresInMs, data.recheckInMs ?? data.expiresInMs)
          scheduleStatusCheck(Math.max(0, nextCheck) + 100)
        }
        authStatusLoaded.value = true
        currentUser.value = data.authenticated ? profile ?? null : null
        authenticated.value = !!currentUser.value
        guestAvatarUrl.value = (data.guestAvatarUrl ?? '').trim()
        loggedInFallbackAvatarUrl.value = (data.loggedInFallbackAvatarUrl ?? '').trim()
        if (!authenticated.value) closeProfileModal()
      } catch (e) {
        authStatusLoaded.value = false
        authStatusError.value =
          axios.isAxiosError(e) && !e.response
            ? '暂时无法连接 LumeHub，请稍后重试。'
            : '登录状态加载失败，请稍后重试。'
        authenticated.value = false
        currentUser.value = null
        closeProfileModal()
        guestAvatarUrl.value = ''
        loggedInFallbackAvatarUrl.value = ''
        scheduleStatusCheck(15_000)
      } finally {
        authBootstrapping.value = false
      }
    })().finally(() => {
      statusInflight = null
    })
    return statusInflight
  }

  function openLoginModal(message?: string) {
    if (authenticated.value) return
    loginModalMessage.value = message?.trim() ?? ''
    profileModalOpen.value = false
    loginModalOpen.value = true
    if (authBootstrapping.value || !authStatusLoaded.value || authStatusError.value) {
      void refreshStatus()
    }
  }

  function closeLoginModal() {
    loginModalOpen.value = false
  }

  async function openProfileModal(
    initialTab?: 'me' | 'nav' | 'recycle',
  ) {
    pendingProfileTab.value = initialTab ?? null
    if (!authenticated.value && (authBootstrapping.value || !authStatusLoaded.value)) {
      await refreshStatus()
    }
    if (!authenticated.value) {
      openLoginModal()
      return
    }
    loginModalOpen.value = false
    profileModalOpen.value = false
    await nextTick()
    profileModalOpen.value = true
  }

  function takePendingProfileTab(): 'me' | 'nav' | 'recycle' | null {
    const t = pendingProfileTab.value
    pendingProfileTab.value = null
    return t
  }

  function closeProfileModal() {
    profileModalOpen.value = false
    pendingProfileTab.value = null
  }

  async function logout() {
    try {
      await http.post('/api/auth/logout')
    } catch {
      useMessageStore().show('未能确认退出，请检查网络后重试。', 'error')
      return false
    }
    await statusInflight
    window.clearTimeout(sessionExpiryTimer)
    currentUser.value = null
    authenticated.value = false
    closeProfileModal()
    return true
  }

  function resolvedAvatarUrl() {
    return currentUser.value?.avatar?.trim() || loggedInFallbackAvatarUrl.value || defaultAvatar
  }

  // Remove bearer credentials left in the browser by older LumeHub versions.
  try {
    localStorage.removeItem('lumehub_session_token')
    localStorage.removeItem('lumehub_token_expires_at')
  } catch {
    // Cookie authentication also works when web storage is unavailable.
  }
  function checkOnResume() {
    if (!document.hidden && (authenticated.value || authStatusError.value)) void refreshStatus()
  }
  document.addEventListener('visibilitychange', checkOnResume)
  window.addEventListener('online', checkOnResume)
  void refreshStatus()

  return {
    authenticated,
    accountCenter,
    canEditGallery: computed(() => authenticated.value &&
      !!currentUser.value?.permissions?.includes('manage_layout')),
    authStatusLoaded,
    authStatusError,
    authBootstrapping,
    currentUser,
    guestAvatarUrl,
    loggedInFallbackAvatarUrl,
    loginModalOpen,
    loginModalMessage,
    profileModalOpen,
    canAccessPrivate: authenticated,
    refreshStatus,
    openLoginModal,
    closeLoginModal,
    openProfileModal,
    takePendingProfileTab,
    closeProfileModal,
    logout,
    resolvedAvatarUrl,
  }
})
