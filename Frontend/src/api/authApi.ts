import { http } from '@/api/http'
import type { ApiAuthMeResponse, ApiAuthStatus } from '@/api/types'

export async function startDuoYuLogin(returnTo: string): Promise<string> {
  const { data } = await http.post<{ url: string }>('/api/auth/duoyu/start', { returnTo })
  if (typeof data?.url !== 'string' || !data.url) throw new Error('请检查服务端的多鱼账号登录配置。')
  return data.url
}

export async function fetchAuthStatus(): Promise<ApiAuthStatus> {
  const { data } = await http.get<ApiAuthStatus>('/api/auth/status')
  return data
}

export async function fetchAuthMe(): Promise<ApiAuthMeResponse> {
  const { data } = await http.get<ApiAuthMeResponse>('/api/auth/me')
  return data
}
