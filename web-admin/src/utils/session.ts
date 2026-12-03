/** 登录态存取：token 只放 sessionStorage（刷新即需重登，登出即清）。 */
export const TOKEN_KEY = 'milian_token'
export const USER_KEY = 'milian_user'

export interface SessionUser {
  id: number
  name: string
  role: string
  dept_id: number
  dept_name?: string
}

export function getToken(): string | null {
  return sessionStorage.getItem(TOKEN_KEY)
}

export function getRole(): string | null {
  const raw = sessionStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return (JSON.parse(raw) as SessionUser).role ?? null
  } catch {
    return null
  }
}

export function getUser(): SessionUser | null {
  const raw = sessionStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as SessionUser
  } catch {
    return null
  }
}

export function saveSession(token: string, user: SessionUser): void {
  sessionStorage.setItem(TOKEN_KEY, token)
  sessionStorage.setItem(USER_KEY, JSON.stringify(user))
}

export function clearSession(): void {
  sessionStorage.removeItem(TOKEN_KEY)
  sessionStorage.removeItem(USER_KEY)
}
