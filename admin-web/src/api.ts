export interface Me {
  name: string
  owner: boolean
  csrf: string
}

export interface GameSpec {
  name: string
  label: string
  effects: string[]
  rounds: number[]
  boosts: number[]
  likes: boolean
}

export interface AdminApp {
  alias: string
  official_app_id: string
  game: string
  enabled: boolean
  secret_status: 'unset' | 'configured' | 'missing'
  revision: number
  published: number
  updated_at: number
  can_edit: boolean
}

export interface GiftMapping {
  official_id: string
  effect: string
}

export interface Config {
  gifts: GiftMapping[]
  rules: {
    likes_enabled: boolean
    allowed_rounds: number[]
    allowed_boosts: number[]
    max_gift_num: number
  }
}

export interface Release {
  version: number
  source: 'publish' | 'rollback'
  from_version: number
  note: string
  published_by: string
  published_at: number
  config: Config
}

export interface ConfigView {
  spec: GameSpec
  published: number
  draft: { revision: number; base: number; updated_by: string; updated_at: number; config: Config }
  history: Release[]
}

export interface Room {
  room: string
  version: number
  at: number
  match: string
  round: number
  phase: string
  config_version: number
  players: number
  state?: Record<string, unknown>
  config?: Config
}

export interface Review {
  id: string
  event_id: string
  category: string
  detail: string
  created_at: number
}

export interface Audit {
  id: number
  at: number
  actor: string
  action: string
  target: string
  outcome: string
  detail: string
}

export interface Listing<T> {
  connected?: boolean
  items: T[]
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

let csrf = ''
let onExpired = () => {}

export function setSession(token: string) {
  csrf = token
}

export function setExpiredHandler(fn: () => void) {
  onExpired = fn
}

export async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (method !== 'GET') {
    headers['Content-Type'] = 'application/json'
    headers['X-CSRF-Token'] = csrf
  }
  let res: Response
  try {
    res = await fetch('/admin/api' + path, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, '无法连接管理服务')
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401 && path !== '/login') onExpired()
    throw new ApiError(res.status, data?.error ?? (res.status >= 500 ? '管理服务不可用' : '请求失败'))
  }
  return data as T
}

export const appPath = (alias: string, rest = '') => `/apps/${encodeURIComponent(alias)}${rest}`

export function time(ms: number) {
  return ms ? new Date(ms).toLocaleString('zh-CN', { hour12: false }) : '—'
}

export function message(e: unknown) {
  return e instanceof Error ? e.message : '操作失败'
}
