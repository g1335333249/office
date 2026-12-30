const w = window as Window & { __LANCHAT_DESKTOP__?: boolean; __LANCHAT_VERSION__?: string }
export const installed = w.__LANCHAT_DESKTOP__ ? w.__LANCHAT_VERSION__ || '0.3.0' : ''
export const legacy = !!installed && !w.__LANCHAT_VERSION__
export type Person = {
  count?: number
  id: number
  name: string
  username: string
  department: number
  listed: boolean
  avatar: number
  admin: boolean
  enabled: boolean
  online: boolean
  unread: number
  last: string
  at: number
}
export type Reaction = { user: number; name: string; emoji: string }
export type ReactionUpdate = { id: number; reactionVersion?: number; reactions?: Reaction[] }
export type ReplyPreview = {
  revision?: number
  id: number
  author?: string
  kind?: string
  text?: string
}
export type Msg = ReactionUpdate & {
  revision: number
  forwarded?: boolean
  reply?: ReplyPreview
  author?: string
  total: number
  read: number
  id: number
  from: number
  to: number
  kind: 'text' | 'file' | 'image' | 'mixed' | 'recalled'
  body: string
  size: number
  seen: number
  at: number
}
export type MessageChange = Pick<Msg, 'id' | 'revision' | 'body' | 'kind' | 'size'> & {
  preview: ReplyPreview
}
export async function api<T = any>(path: string, body?: unknown): Promise<T> {
  const options: RequestInit =
    body === undefined
      ? {}
      : {
          method: 'POST',
          body: body instanceof Blob || body instanceof FormData ? body : JSON.stringify(body),
          headers:
            body instanceof Blob || body instanceof FormData
              ? {}
              : { 'Content-Type': 'application/json' },
        }
  if (installed) options.headers = { ...options.headers, 'X-LanChat-Version': installed }
  const res = await fetch('/api/' + path, options)
  if (res.status === 426 && path !== 'version') window.dispatchEvent(new Event('lanchat-check'))
  if (res.status === 401 && !['login', 'me'].includes(path)) location.reload()
  if (!res.ok) throw Error((await res.text()).trim() || '网络请求失败')
  return res.json()
}
export function bytes(n: number) {
  let i = 0
  while (n >= 1024 && i < 4) {
    i++
    n /= 1024
  }
  return n.toFixed(i ? 1 : 0) + ' ' + ['B', 'KiB', 'MiB', 'GiB', 'TiB'][i]
}
export function time(t: number) {
  const day = new Date(t)
  return day.toDateString() === new Date().toDateString()
    ? day.toTimeString().slice(0, 5)
    : day.toLocaleDateString('zh-CN', { month: 'short', day: 'numeric' })
}
