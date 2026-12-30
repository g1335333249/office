<script setup lang="ts">
import { ref, computed, nextTick, onMounted, watch } from 'vue'
import {
  MessagesSquare,
  SmilePlus,
  Reply,
  Pin,
  DownloadCloud,
  UsersRound,
  UserRoundPlus,
  Search,
  LogOut,
  Settings2,
  Download,
  FileText,
  ArrowLeft,
  ArrowRight,
  CheckCheck,
  Check,
  X,
  MessageCircleMore,
} from 'lucide-vue-next'
import { checkUpdates, promptOpen, appVersion, available } from './updates'
import EmojiPicker from './EmojiPicker.vue'
import ReplyCard from './ReplyCard.vue'
import ChatMenu from './ChatMenu.vue'
import {
  api,
  installed,
  bytes,
  time,
  type Msg,
  type MessageChange,
  type ReactionUpdate,
  type Person,
} from './api'
import { progress, files, signaling, signal, download, cancel, revokeShare } from './transfer'
import Avatar from './Avatar.vue'
import AvatarEdit from './AvatarEdit.vue'
import ForwardDialog from './ForwardDialog.vue'
import Composer from './Composer.vue'
import Mixed from './Mixed.vue'
import { announce, setUnread, onOpen } from './desktop'
import { directory, deptName, loadDepartments } from './directory'
import Admin from './Admin.vue'
import GroupPanel from './GroupPanel.vue'
import Readers from './Readers.vue'
const groupPanel = ref<number | null>(null),
  receipt = ref<Msg>(),
  revision = ref(0)
async function groupChanged(id: number) {
  groupPanel.value = null
  query.value = ''
  await sync()
  choose(id)
}
function senderOnline(id: number) {
  return people.value.some((p) => p.id === id && p.online)
}
function updateCount(n: number) {
  if (receipt.value) receipt.value.read = n
}

const me = ref<Person>(),
  ready = ref(false),
  username = ref(''),
  password = ref(''),
  busy = ref(false)
const people = ref<Person[]>([]),
  selected = ref(0),
  admin = ref(false),
  query = ref(''),
  online = ref(false)
const peer = computed(() => people.value.find((p) => p.id === selected.value))
const profile = ref(false),
  department = ref(0)
const hiddenAdmins = computed(() => people.value.filter((p) => p.admin && !p.listed))
async function refreshDirectory() {
  try {
    const [self] = await Promise.all([api<Person>('me'), loadDepartments(), sync()])
    me.value = self
    if (!directory.value.some((d) => d.id === department.value)) department.value = 0
  } catch (e) {
    warn(e)
  }
}
const searchBox = ref<HTMLInputElement>()
const composer = ref<InstanceType<typeof Composer>>()
const menu = ref<InstanceType<typeof ChatMenu>>()
const pins = ref<number[]>([])
const pinKey = computed(() => 'lanchat.pins.' + me.value?.id)
watch(pinKey, (key) => {
  try {
    const stored = JSON.parse(localStorage.getItem(key) || '[]')
    pins.value = Array.isArray(stored) ? stored : []
  } catch {
    pins.value = []
  }
})
function togglePin(id: number) {
  pins.value = pins.value.includes(id) ? pins.value.filter((x) => x !== id) : [id, ...pins.value]
  try {
    localStorage.setItem(pinKey.value, JSON.stringify(pins.value))
  } catch {
    warn('无法保存置顶设置')
  }
}
async function copyText(text: string) {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      return
    }
    const field = document.createElement('textarea')
    field.value = text
    document.body.appendChild(field)
    try {
      field.select()
      if (!document.execCommand('copy')) throw Error()
    } finally {
      field.remove()
    }
  } catch {
    warn('复制失败，请检查剪贴板权限')
  }
}
type Action = [string, () => void]
function personMenu(e: MouseEvent, p: Person) {
  const items: Action[] = [['打开会话', () => choose(p.id)]]
  if (!(p.admin && !p.listed))
    items.push([pins.value.includes(p.id) ? '取消置顶' : '置顶会话', () => togglePin(p.id)])
  if (p.id < 0)
    items.push([
      '群聊设置',
      () => {
        choose(p.id)
        groupPanel.value = -p.id
      },
    ])
  else items.push(['复制账号', () => copyText(p.username)])
  menu.value?.open(e, items)
}
const reactions = ref<InstanceType<typeof EmojiPicker>>()
const pending = ref(new Set<number>())
function updateReactions(change: ReactionUpdate) {
  const m =
    visibleMessages.value.find((x) => x.id === change.id) ||
    messages.value.find((x) => x.id === change.id)
  if (m && m.kind !== 'recalled' && (change.reactionVersion || 0) > (m.reactionVersion || 0)) {
    m.reactions = change.reactions
    m.reactionVersion = change.reactionVersion
  }
}
function badges(m: Msg) {
  const groups = new Map<string, { emoji: string; names: string[]; mine: boolean }>()
  for (const r of m.reactions || []) {
    const g = groups.get(r.emoji) || { emoji: r.emoji, names: [] as string[], mine: false }
    g.names.push(r.name)
    if (r.user === me.value?.id) g.mine = true
    groups.set(r.emoji, g)
  }
  return Array.from(groups.values())
}
async function react(m: Msg, emoji: string) {
  if (pending.value.has(m.id)) return
  pending.value.add(m.id)
  try {
    const active = !m.reactions?.some((r) => r.emoji === emoji && r.user === me.value?.id)
    updateReactions(await api<ReactionUpdate>('reaction', { id: m.id, emoji, active }))
  } catch (e) {
    warn(e)
  } finally {
    pending.value.delete(m.id)
  }
}
function showReactions(el: HTMLElement, m: Msg) {
  reactions.value?.open(
    el,
    (s) => react(m, s),
    badges(m)
      .filter((g) => g.mine)
      .map((g) => g.emoji),
  )
}
watch(selected, () => reactions.value?.close())
const editing = ref<Msg>(),
  forwarding = ref<Msg>()
// WebSocket updates can overtake in-flight history, send and reply responses.
const recentChanges = new Map<number, MessageChange>()
function patchMessage(m: Msg, change: MessageChange) {
  if (m.reply?.id === change.id && (m.reply.revision || 0) <= change.revision) m.reply = change.preview
  if (m.id !== change.id || m.revision >= change.revision) return
  m.revision = change.revision
  m.kind = change.kind
  m.body = change.body
  m.size = change.size
  if (change.kind === 'recalled') {
    m.reply = undefined
    m.reactions = undefined
    m.forwarded = false
  }
}
function reconcile(m: Msg) {
  const own = recentChanges.get(m.id)
  if (own) patchMessage(m, own)
  const parent = m.reply && recentChanges.get(m.reply.id)
  if (parent) patchMessage(m, parent)
}
function applyChange(change: MessageChange) {
  if ((recentChanges.get(change.id)?.revision || 0) >= change.revision) return
  recentChanges.set(change.id, change)
  if (recentChanges.size > 128) recentChanges.delete(recentChanges.keys().next().value!)
  for (const row of messages.value) patchMessage(row, change)
  for (const row of contextPage.value || []) patchMessage(row, change)
  composer.value?.applyPreview(change.preview)
  if (editing.value?.id === change.id) editing.value = undefined
  if (forwarding.value?.id === change.id) {
    forwarding.value = undefined
    warn(change.kind === 'recalled' ? '原消息已撤回' : '原消息已编辑，请重新选择')
  }
  if (preview.value && new URL(preview.value, location.href).pathname === '/api/image/' + change.id)
    preview.value = ''
  if (change.kind === 'recalled') {
    revokeShare(change.id)
    if (receipt.value?.id === change.id) receipt.value = undefined
  }
  menu.value?.close()
  reactions.value?.close()
  refresh()
}
function saved(change: MessageChange) {
  editing.value = undefined
  applyChange(change)
}
function forwarded(count: number) {
  forwarding.value = undefined
  warn('已转发到 ' + count + ' 个会话')
}
async function recall(m: Msg) {
  if (!confirm('撤回这条消息？会话内的引用将显示“原消息已撤回”。已转发的副本和已下载的文件会保留。'))
    return
  try {
    applyChange(await api<MessageChange>('recall/' + m.id, {}))
  } catch (e) {
    warn(e)
  }
}
watch(selected, () => {
  editing.value = undefined
  forwarding.value = undefined
})
function quote(m: Msg) {
  if (m.kind === 'recalled') return
  const author = m.from === me.value?.id ? me.value.name : m.author || peer.value?.name
  const body =
    m.kind === 'mixed'
      ? (JSON.parse(m.body) as { text?: string }[]).map((p) => p.text || '[图片]').join(' ')
      : m.kind === 'image'
        ? '[图片]'
        : m.body
  const words = Array.from(body.trim().replace(/\s+/g, ' '))
  const text = words.slice(0, 160).join('') + (words.length > 160 ? '…' : '')
  composer.value?.quote({ id: m.id, author, kind: m.kind, text, revision: m.revision })
}
function messageMenu(e: MouseEvent, m: Msg) {
  if (m.kind === 'recalled') return
  const items: Action[] = []
  const root = e.currentTarget as HTMLElement
  items.push(['表情回应', () => showReactions(root.querySelector<HTMLElement>('.react-action')!, m)])
  const img =
    (e.target as HTMLElement).closest('.photo')?.querySelector('img') || root.querySelector('img')
  const text =
    m.kind === 'mixed'
      ? (JSON.parse(m.body) as { text?: string }[])
          .map((p) => p.text)
          .filter(Boolean)
          .join('\n')
      : m.kind === 'image'
        ? ''
        : m.body
  if (text) items.push([m.kind === 'file' ? '复制文件名' : '复制文字', () => copyText(text)])
  if (img) items.push(['查看原图', () => (preview.value = img.src)])
  if (m.kind === 'file' && m.from !== me.value?.id) {
    if (progress[m.id]?.busy) items.push(['取消下载', () => cancel(m.id)])
    else if (online.value && (m.to < 0 || senderOnline(m.from)))
      items.push(['下载文件', () => download(m)])
  }
  if (peer.value?.enabled) items.push(['引用回复', () => quote(m)])
  items.push(['转发', () => (forwarding.value = { ...m })])
  if (m.from === me.value?.id && m.kind !== 'file') items.push(['编辑', () => (editing.value = { ...m })])
  if (m.to < 0) items.push(['查看回执', () => (receipt.value = m)])
  items.push(['回到最新消息', scroll])
  if (m.from === me.value?.id) items.push(['撤回', () => recall(m)])
  menu.value?.open(e, items)
}
const matches = computed(() =>
  people.value
    .filter(
      (p) =>
        !(p.admin && !p.listed) &&
        (!department.value ||
          directory.value.some((d) => d.id === p.department && d.ids.includes(department.value))) &&
        (p.name + p.username + deptName(p.department))
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()),
    )
    .sort((a, b) => Number(pins.value.includes(b.id)) - Number(pins.value.includes(a.id))),
)
const messages = ref<Msg[]>([]),
  historyBox = ref<HTMLElement>(),
  more = ref(false),
  loading = ref(false),
  preview = ref(''),
  notice = ref('')
let socket: WebSocket,
  refreshTimer = 0,
  noticeTimer = 0,
  generation = 0,
  version = 0
function warn(e: any) {
  notice.value = e.message || String(e)
  clearTimeout(noticeTimer)
  noticeTimer = window.setTimeout(() => (notice.value = ''), 4500)
}
async function sync() {
  const n = ++version
  try {
    const list = await api<Person[]>('people')
    if (n !== version) return
    people.value = list
    if (selected.value < 0 && !peer.value) {
      groupPanel.value = null
      receipt.value = undefined
      preview.value = ''
      choose(0)
    }
  } catch (e) {
    warn(e)
  }
}
function refresh() {
  clearTimeout(refreshTimer)
  refreshTimer = window.setTimeout(sync, 120)
}
// For distant replies, keep the live conversation intact while showing a single page around the source.
const contextPage = ref<Msg[]>(),
  returnTo = ref(0),
  highlight = ref(0)
const visibleMessages = computed(() => contextPage.value ?? messages.value)
let jumpToken = 0,
  highlightTimer = 0
function clearJump() {
  jumpToken++
  clearTimeout(highlightTimer)
  highlight.value = 0
  contextPage.value = undefined
  returnTo.value = 0
}
watch(selected, clearJump)
function reveal(id: number) {
  const el = historyBox.value?.querySelector<HTMLElement>('[data-message="' + id + '"]')
  if (!el) return
  el.scrollIntoView({ block: 'center' })
  highlight.value = id
  clearTimeout(highlightTimer)
  highlightTimer = window.setTimeout(() => (highlight.value = 0), 2200)
  scheduleRead()
}
async function locate(id: number, replyId = 0) {
  if (!id) return
  const request = ++jumpToken
  try {
    if (messages.value.some((m) => m.id === id)) contextPage.value = undefined
    else if (!contextPage.value?.some((m) => m.id === id)) {
      const list = await api<Msg[]>('chat/' + selected.value + '?before=' + (id + 1))
      if (request !== jumpToken) return
      if (list[0]?.id !== id) return warn('原消息不可见')
      list.forEach(reconcile)
      contextPage.value = list.reverse()
    }
    if (!returnTo.value) returnTo.value = replyId || messages.value.at(-1)?.id || 0
    await nextTick()
    if (request === jumpToken) reveal(id)
  } catch (e) {
    if (request === jumpToken) warn(e)
  }
}
async function returnToReply() {
  const id = returnTo.value
  clearJump()
  await nextTick()
  if (messages.value.some((m) => m.id === id)) reveal(id)
  else scroll()
}
function scroll() {
  if (returnTo.value || contextPage.value) {
    clearJump()
    nextTick(scroll)
    return
  }
  const el = historyBox.value
  if (el) el.scrollTop = el.scrollHeight
}
function merge(list: Msg[]) {
  const byId = new Map(messages.value.map((m) => [m.id, m]))
  for (const m of list) {
    reconcile(m)
    const old = byId.get(m.id)
    if (old && old.revision > m.revision) continue
    if (old?.reply && m.reply && (old.reply.revision || 0) > (m.reply.revision || 0)) m.reply = old.reply
    if (m.kind !== 'recalled' && old && (old.reactionVersion || 0) > (m.reactionVersion || 0)) {
      m.reactions = old.reactions
      m.reactionVersion = old.reactionVersion
    }
    if (old) m.read = Math.max(old.read, m.read)
    if (old?.seen && !m.seen) m.seen = old.seen
    byId.set(m.id, m)
  }
  messages.value = [...byId.values()].sort((a, b) => a.id - b.id)
}
async function history(older = false) {
  const id = selected.value
  if (!id) return
  const n = ++generation
  loading.value = true
  const before = older ? messages.value[0]?.id : 0
  try {
    const list = await api<Msg[]>('chat/' + id + '?before=' + (before || 0))
    if (n !== generation) return
    const el = historyBox.value,
      h = el?.scrollHeight ?? 0
    if (!older && list.length)
      messages.value = messages.value.filter((m) => m.id >= list[list.length - 1].id)
    merge(list)
    more.value = list.length === 60
    await nextTick()
    if (older && el) el.scrollTop += el.scrollHeight - h
    else scroll()
    scheduleRead()
  } catch (e) {
    warn(e)
  } finally {
    if (n === generation) loading.value = false
  }
}
function choose(id: number) {
  admin.value = false
  if (id === selected.value) {
    scheduleRead()
    return
  }
  generation++
  selected.value = id
  messages.value = []
  more.value = false
  void history()
}
function receive(m: Msg) {
  const fromMe = m.from === me.value?.id
  if (
    !fromMe &&
    (document.hidden ||
      !document.hasFocus() ||
      admin.value ||
      profile.value ||
      groupPanel.value !== null ||
      receipt.value ||
      preview.value ||
      selected.value !== (m.to < 0 ? m.to : m.from))
  )
    announce(m)
  if ((m.to < 0 || fromMe ? m.to : m.from) === selected.value) {
    const el = historyBox.value
    const follow = fromMe || !el || el.scrollHeight - el.clientHeight - el.scrollTop < 100
    merge([m])
    nextTick(() => {
      if (fromMe || (follow && !returnTo.value)) scroll()
      scheduleRead()
    })
  }
  refresh()
}
function connect() {
  socket = new WebSocket(
    (location.protocol === 'https:' ? 'wss://' : 'ws://') +
      location.host +
      '/api/ws' +
      (installed ? '?windows=' + encodeURIComponent(installed) : ''),
  )
  signaling((s) => {
    if (!online.value) throw Error('连接已断开')
    socket.send(JSON.stringify(s))
  })
  socket.onopen = () => {
    online.value = true
    void refreshDirectory()
    void composer.value?.syncQuote()
    void history()
  }
  socket.onmessage = ({ data }) => {
    const e = JSON.parse(data)
    if (e.type === 'release') void checkUpdates()
    if (e.type === 'directory') {
      revision.value++
      void refreshDirectory()
    }
    if (e.type === 'sync') refresh()
    if (e.type === 'group') {
      if (groupPanel.value === -e.to) revision.value++
      void sync()
    }
    if (e.type === 'change') applyChange(e.change)
    if (e.type === 'reaction') updateReactions(e.reaction)
    if (e.type === 'message') receive(e.message)
    if (e.type === 'seen') {
      for (const m of contextPage.value ? [...contextPage.value, ...messages.value] : messages.value) {
        if (!e.ids.includes(m.id)) continue
        if (m.to < 0 && m.to === e.to) {
          if (me.value?.id === e.from) m.seen ||= e.seen
          else if (m.from === me.value?.id)
            m.read = Math.min(m.total, Math.max(m.read, e.counts?.[m.id] ?? m.read))
        } else if (m.to === e.from && m.from === e.to) m.seen ||= e.seen
      }
      refresh()
    }
    if (e.type === 'offer' || e.type === 'answer') void signal(e).catch(warn)
  }
  socket.onclose = () => {
    online.value = false
    void checkUpdates()
    setTimeout(async () => {
      try {
        const u = await api<Person>('me')
        if (u.id !== me.value?.id) location.reload()
        else connect()
      } catch {
        location.reload()
      }
    }, 2200)
  }
}
async function login() {
  busy.value = true
  try {
    await api('login', { username: username.value, password: password.value })
    password.value = ''
    me.value = await api('me')
    connect()
  } catch (e) {
    warn(e)
  } finally {
    busy.value = false
  }
}
async function logout() {
  try {
    await api('logout', {})
    location.reload()
  } catch (e) {
    warn(e)
  }
}
let readTimer = 0,
  reading = false
function scheduleRead() {
  clearTimeout(readTimer)
  readTimer = window.setTimeout(mark, 230)
}
async function mark() {
  const el = historyBox.value,
    from = selected.value
  if (
    !el ||
    !from ||
    admin.value ||
    document.hidden ||
    !document.hasFocus() ||
    profile.value ||
    preview.value ||
    groupPanel.value !== null ||
    receipt.value ||
    editing.value ||
    forwarding.value ||
    promptOpen.value ||
    reading
  )
    return
  const view = el.getBoundingClientRect()
  const ids = Array.from(el.querySelectorAll<HTMLElement>('[data-unseen]'))
    .filter((node) => {
      const b = node.getBoundingClientRect()
      return Math.min(b.bottom, view.bottom) - Math.max(b.top, view.top) >= Math.min(b.height * 0.5, 70)
    })
    .map((node) => Number(node.dataset.unseen))
    .slice(0, 100)
  if (!ids.length) return
  reading = true
  try {
    const seen = await api<number>('read', { ids, from })
    for (const m of visibleMessages.value) if (ids.includes(m.id)) m.seen = seen
    refresh()
  } catch (e) {
    warn(e)
  } finally {
    reading = false
    window.setTimeout(scheduleRead, 800)
  }
}
watch([admin, profile, preview, groupPanel, receipt, editing, forwarding, promptOpen], scheduleRead)
watch(() => people.value.reduce((sum, p) => sum + p.unread, 0), setUnread)
onOpen(async (id) => {
  if (!me.value) return
  if (!people.value.some((p) => p.id === id)) await sync()
  if (!people.value.some((p) => p.id === id)) return
  profile.value = false
  groupPanel.value = null
  receipt.value = undefined
  preview.value = ''
  department.value = 0
  query.value = ''
  choose(id)
  await nextTick()
  scroll()
  scheduleRead()
})
onMounted(async () => {
  try {
    if (location.search === '?login') window.history.replaceState(null, '', '/')
    else {
      me.value = await api('me')
      connect()
    }
  } catch {
  } finally {
    ready.value = true
  }
  window.addEventListener('focus', scheduleRead)
  document.addEventListener('visibilitychange', scheduleRead)
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      editing.value = undefined
      forwarding.value = undefined
      profile.value = false
      preview.value = ''
      groupPanel.value = null
      receipt.value = undefined
    }
  })
})
</script>
<template>
  <EmojiPicker ref="reactions" />
  <ChatMenu ref="menu" />
  <div v-if="notice" class="notice" role="alert">{{ notice }}</div>
  <div v-if="!ready" class="empty">正在连接…</div>
  <main v-else-if="!me" class="login">
    <form class="login-card" @submit.prevent="login">
      <div class="brand"><MessagesSquare /> 蓝信 <small>LanChat</small></div>
      <h1>登录内网工作台</h1>
      <label
        >账号<input v-model.trim="username" required autocomplete="username" placeholder="输入账号"
      /></label>
      <label
        >密码<input
          v-model="password"
          type="password"
          required
          autocomplete="current-password"
          placeholder="输入密码"
      /></label>
      <button class="primary" :disabled="busy">登录 <ArrowRight /></button>
      <button type="button" v-if="installed" @click="checkUpdates(true)">
        v{{ installed }} · 检查更新
      </button>
      <small>首次使用请联系管理员开通账号</small>
    </form>
  </main>
  <main v-else class="shell" :class="{ talking: selected && !admin }">
    <nav>
      <div class="brand" title="蓝信 LanChat"><MessagesSquare /></div>
      <button title="消息" aria-label="消息" :class="{ active: !admin }" @click="admin = false">
        <MessageCircleMore />
      </button>
      <button
        v-if="me.admin"
        title="管理后台"
        aria-label="管理后台"
        :class="{ active: admin }"
        @click="admin = true"
      >
        <Settings2 />
      </button>
      <span class="grow"></span>
      <button
        v-if="installed"
        :class="{ available }"
        :title="'检查更新 · v' + installed"
        aria-label="检查更新"
        @click="checkUpdates(true)"
      >
        <DownloadCloud />
      </button>
      <button class="self" aria-label="个人资料" @click="profile = true"><Avatar :person="me" /></button>
      <button title="退出登录" aria-label="退出登录" @click="logout"><LogOut /></button>
    </nav>
    <Admin v-if="admin" @error="warn" />
    <template v-else>
      <aside>
        <header>
          <h2 class="grow">消息</h2>
          <small :class="{ connected: online }">{{ online ? '已连接' : '重连中…' }}</small>
          <button class="group-action" title="创建群聊" aria-label="创建群聊" @click="groupPanel = 0">
            <UserRoundPlus />
          </button>
        </header>
        <label class="search"
          ><Search /><input ref="searchBox" v-model="query" placeholder="搜索联系人或群聊"
        /></label>
        <select v-if="directory.length" class="dept-filter" aria-label="筛选部门" v-model="department">
          <option :value="0">全部联系人和群聊</option>
          <option v-for="d in directory" :key="d.id" :value="d.id">{{ d.path }}</option>
        </select>
        <button
          v-for="p in hiddenAdmins"
          :key="p.id"
          class="admin-inbox"
          @contextmenu.prevent.stop="personMenu($event, p)"
          @click="choose(p.id)"
        >
          <Settings2 />管理消息<em v-if="p.unread">{{ p.unread }}</em>
        </button>
        <div
          class="people"
          @contextmenu.prevent="
            menu?.open($event, [
              ['创建群聊', () => (groupPanel = 0)],
              ['搜索会话', () => searchBox?.focus()],
            ])
          "
        >
          <button
            v-for="p in matches"
            :key="p.id"
            class="person"
            @contextmenu.prevent.stop="personMenu($event, p)"
            :class="{ chosen: selected === p.id }"
            @click="choose(p.id)"
          >
            <span v-if="p.id < 0" class="avatar group-icon"><UsersRound /></span>
            <Avatar v-else :person="p" presence />
            <span class="grow"
              ><b><Pin class="pin" v-if="pins.includes(p.id)" />{{ p.name }}</b
              ><small>{{
                p.last || (p.id < 0 ? p.count + ' 人群聊' : deptName(p.department) || '@' + p.username)
              }}</small></span
            >
            <span class="right"
              ><small>{{ p.at ? time(p.at) : '' }}</small
              ><em v-if="p.unread">{{ p.unread }}</em></span
            >
          </button>
          <p v-if="!matches.length" class="muted">
            {{ query ? '未找到联系人' : me.admin ? '请在管理后台添加同事' : '暂无联系人' }}
          </p>
        </div>
      </aside>
      <section v-if="!peer" class="empty welcome">
        <MessagesSquare />
        <h2>蓝信</h2>
        选择联系人开始聊天
      </section>
      <section v-else class="thread">
        <header>
          <button class="back" aria-label="返回" @click="choose(0)"><ArrowLeft /></button
          ><b>{{ peer.name }}</b>
          <template v-if="peer.id < 0"
            ><small>{{ peer.count }} 人</small><span class="grow" /><button
              class="group-action"
              aria-label="群聊设置"
              @click="groupPanel = -peer.id"
            >
              <UsersRound />群聊设置
            </button></template
          >
          <template v-else
            ><small :class="{ connected: peer.online }">{{
              !peer.enabled ? '已停用' : peer.online ? '在线' : '离线'
            }}</small
            ><span class="grow" /><small class="dept-label"
              >{{ deptName(peer.department) }} @{{ peer.username }}</small
            ></template
          >
        </header>
        <button class="return-reply" v-if="returnTo" @click="returnToReply"><Reply />返回回复位置</button>
        <div
          ref="historyBox"
          class="history"
          @contextmenu.prevent="menu?.open($event, [['回到最新消息', scroll]])"
          @scroll="scheduleRead"
        >
          <button v-if="more && !contextPage" class="older" :disabled="loading" @click="history(true)">
            加载更早消息
          </button>
          <div v-if="!messages.length && !loading" class="muted">和 {{ peer.name }} 打个招呼吧</div>
          <article
            v-for="m in visibleMessages"
            :data-message="m.id"
            :key="m.id"
            @contextmenu.prevent.stop="messageMenu($event, m)"
            :class="{ mine: m.from === me.id, highlighted: highlight === m.id }"
            :data-unseen="m.kind !== 'recalled' && m.from !== me.id && !m.seen ? m.id : undefined"
          >
            <div v-if="m.kind === 'recalled'" class="recalled">
              {{ m.from === me.id ? '你' : m.author || peer.name }}撤回了一条消息
            </div>
            <template v-else>
              <span class="author" v-if="m.to < 0 && m.from !== me.id">{{ m.author }}</span>
              <div v-if="m.kind === 'text'" class="bubble">{{ m.body }}</div>
              <button
                v-else-if="m.kind === 'image'"
                class="photo"
                @click="preview = '/api/image/' + m.id + '?v=' + m.revision"
              >
                <img
                  :src="'/api/image/' + m.id + '?v=' + m.revision"
                  alt="聊天图片"
                  @load="scheduleRead"
                />
              </button>
              <Mixed
                v-else-if="m.kind === 'mixed'"
                :message="m"
                @preview="preview = $event"
                @loaded="scheduleRead"
              />
              <div v-else class="file">
                <FileText />
                <div class="grow">
                  <b>{{ m.body }}</b
                  ><small>{{ bytes(m.size) }} · 点对点直传</small>
                </div>
                <template v-if="m.from !== me.id">
                  <button v-if="progress[m.id]?.busy" aria-label="取消" @click="cancel(m.id)">
                    <X />
                  </button>
                  <button
                    v-else
                    aria-label="下载"
                    title="下载"
                    :disabled="(!senderOnline(m.from) && m.to > 0) || !online"
                    @click="download(m)"
                  >
                    <Download />
                  </button>
                  <small
                    >{{
                      progress[m.id]?.status ||
                      (m.to < 0 || senderOnline(m.from) ? '点击下载，需发送页面保持打开' : '发送者离线')
                    }}
                    {{ progress[m.id]?.busy ? progress[m.id].percent + '%' : '' }}</small
                  >
                </template>
                <small v-else>{{
                  files.has(m.id) ? '请保持此窗口打开，供对方下载' : '本次会话中不可用，请重新发送'
                }}</small>
              </div>
              <ReplyCard v-if="m.reply" :source="m.reply" @locate="locate(m.reply?.id || 0, m.id)" />
              <div class="reaction-row" v-if="m.reactions?.length">
                <button
                  v-for="g in badges(m)"
                  :key="g.emoji"
                  :aria-pressed="g.mine"
                  :disabled="pending.has(m.id)"
                  :title="g.names.join('、')"
                  @click="react(m, g.emoji)"
                >
                  {{ g.emoji }} <span>{{ g.names.length }}</span>
                </button>
              </div>
              <footer>
                <button
                  v-if="peer.enabled"
                  aria-label="引用回复"
                  title="引用回复"
                  class="react-action"
                  @click="quote(m)"
                >
                  <Reply />
                </button>
                <button
                  aria-label="表情回应"
                  title="表情回应"
                  class="react-action"
                  :disabled="pending.has(m.id)"
                  @click="showReactions($event.currentTarget as HTMLElement, m)"
                >
                  <SmilePlus />
                </button>
                <span v-if="m.forwarded">已转发</span>
                <span v-if="m.revision">已编辑</span>
                {{ time(m.at) }}
                <button v-if="m.to < 0" class="receipt" @click="receipt = m" aria-label="查看回执">
                  <CheckCheck v-if="m.from === me.id && m.read === m.total" />
                  {{
                    m.from === me.id
                      ? m.read === m.total
                        ? '全部已读'
                        : m.read + ' 人已读 · ' + (m.total - m.read) + ' 人未读'
                      : '查看回执'
                  }}
                </button>
                <span
                  v-else-if="m.from === me.id"
                  :class="{ seen: m.seen }"
                  :title="m.seen ? new Date(m.seen).toLocaleString() : ''"
                  ><CheckCheck v-if="m.seen" /><Check v-else />{{ m.seen ? '已读' : '未读' }}</span
                >
              </footer>
            </template>
          </article>
        </div>
        <Composer
          ref="composer"
          v-if="peer.enabled"
          @locate="locate"
          :to="selected"
          @error="warn"
          @sent="receive"
        />
      </section>
    </template>
  </main>
  <ForwardDialog
    v-if="forwarding && me"
    :me="me.id"
    :message="forwarding"
    :people="people"
    @sent="receive"
    @close="forwarding = undefined"
    @done="forwarded"
  />
  <div v-if="editing" class="shade" @keydown.esc.stop="editing = undefined">
    <section class="panel edit-panel" role="dialog" aria-label="编辑消息">
      <header>
        <h3>编辑消息</h3>
        <button aria-label="取消编辑" @click="editing = undefined"><X /></button>
      </header>
      <Composer :original="editing" :to="selected" @changed="saved" @error="warn" />
    </section>
  </div>
  <div v-if="profile && me" class="shade" @click.self="profile = false">
    <section class="panel" role="dialog" aria-label="个人资料">
      <header>
        <h3>个人资料</h3>
        <button aria-label="关闭" @click="profile = false"><X /></button>
      </header>
      <AvatarEdit :person="me" @changed="refreshDirectory" @error="warn" />
      <b>{{ me.name }} · @{{ me.username }}</b
      ><small>{{ deptName(me.department) || '未分配部门' }}</small>
      <small>{{ installed ? 'Windows 客户端 v' + installed : '网页 v' + appVersion }}</small>
    </section>
  </div>
  <GroupPanel
    v-if="me && groupPanel !== null"
    :id="groupPanel"
    :revision="revision"
    :me="me.id"
    :people="people"
    @error="warn"
    @close="groupPanel = null"
    @changed="groupChanged"
  />
  <Readers
    v-if="receipt"
    :message="receipt"
    @count="updateCount"
    @error="warn"
    @close="receipt = undefined"
  />
  <div v-if="preview" class="preview" @click="preview = ''">
    <img :src="preview" alt="原图" /><button aria-label="关闭"><X /></button>
  </div>
</template>
