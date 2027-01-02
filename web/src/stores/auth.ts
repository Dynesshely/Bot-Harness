import { reactive } from 'vue'
import { authApi } from '@/api'

interface AuthState {
  /** 是否已经完成过一次 /api/auth/me 探测 */
  checked: boolean
  authenticated: boolean
  username: string
  authMode: string
  role: string
  permissions: string[]
}

const state = reactive<AuthState>({
  checked: false,
  authenticated: false,
  username: '',
  authMode: '',
  role: '',
  permissions: [],
})

let inflight: Promise<boolean> | null = null

export function useAuthState(): AuthState {
  return state
}

/** 判断登录态；已探测过则直接复用结果，避免每次路由跳转都打接口。 */
export function ensureAuth(force = false): Promise<boolean> {
  if (!force && state.checked) return Promise.resolve(state.authenticated)
  if (inflight) return inflight
  inflight = (async () => {
    try {
      const me = await authApi.me()
      state.authenticated = Boolean(me?.authenticated)
      state.username = me?.username ?? ''
      state.authMode = me?.auth_mode ?? ''
      state.role = me?.role ?? ''
      state.permissions = Array.isArray(me?.permissions) ? me.permissions : []
    } catch {
      state.authenticated = false
    } finally {
      state.checked = true
      inflight = null
    }
    return state.authenticated
  })()
  return inflight
}

export type LoginInput = string | { token?: string; username?: string; password?: string }

export async function login(input: LoginInput): Promise<void> {
  await authApi.login(input)
  state.checked = true
  state.authenticated = true
  // 登录后补一次 me 以拿到 username / role / permissions（失败不影响登录结果）
  try {
    const me = await authApi.me()
    state.authenticated = Boolean(me?.authenticated)
    state.username = me?.username ?? ''
    state.authMode = me?.auth_mode ?? ''
    state.role = me?.role ?? ''
    state.permissions = Array.isArray(me?.permissions) ? me.permissions : []
  } catch {
    /* ignore */
  }
}

export async function logout(): Promise<void> {
  try {
    await authApi.logout()
  } finally {
    resetAuth()
  }
}

export function resetAuth(): void {
  state.checked = true
  state.authenticated = false
  state.username = ''
  state.authMode = ''
  state.role = ''
  state.permissions = []
}

/**
 * Keep the refresh token sliding while the page stays open. A transient network
 * failure is ignored; the next protected request's 401 handler decides whether
 * the session is genuinely gone.
 */
export async function keepSessionAlive(): Promise<boolean> {
  if (!state.authenticated) return false
  try {
    const result = await authApi.refresh()
    if (result?.authenticated) {
      state.authenticated = true
      return true
    }
  } catch {
    /* transient failure: let the next API call decide */
  }
  return false
}
/** 当前登录账号是否拥有某个后台权限。旧后端/测试没有权限列表时保持兼容放行。 */
export function can(permission: string): boolean {
  if (!state.permissions || state.permissions.length === 0) return true
  return state.permissions.includes(permission)
}
