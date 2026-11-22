import { createApp } from 'vue'
import { createPinia } from 'pinia'
import '@/assets/styles/index.scss'

import App from './App.vue'
import router from './router'
import { useAuthStore } from '@/stores/auth'

const app = createApp(App)

app.use(createPinia())
router.beforeEach((to) => {
  const { duoyu_login: loginResult, ...query } = to.query
  if (!loginResult) return
  const message = loginResult === 'expired' ? '登录请求已过期，请重新登录。'
    : loginResult === 'incomplete' ? '本次授权未完成，可重新登录。' : '多鱼账号验证失败，请重新登录。'
  useAuthStore().openLoginModal(message)
  return { path: to.path, query, hash: to.hash, replace: true }
})
app.use(router)

app.mount('#app')
