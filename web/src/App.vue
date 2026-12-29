<script setup lang="ts">
import { ref, computed, nextTick, onMounted, watch } from 'vue'
import {
  MessagesSquare,
  Search,
  LogOut,
  Settings2,
  Send,
  ImagePlus,
  Paperclip,
  Download,
  FileText,
  ArrowLeft,
  ArrowRight,
  CheckCheck,
  Check,
  X,
  MessageCircleMore,
} from 'lucide-vue-next'
import { api, bytes, time, type Msg, type Person } from './api'
import { progress, files, signaling, signal, download, cancel } from './transfer'
import Admin from './Admin.vue'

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
const matches = computed(() =>
  people.value.filter((p) =>
    (p.name + p.username).toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
)
const messages = ref<Msg[]>([]),
  historyBox = ref<HTMLElement>(),
  draft = ref(''),
  more = ref(false),
  loading = ref(false),
  preview = ref(''),
  notice = ref('')
const imageInput = ref<HTMLInputElement>(),
  fileInput = ref<HTMLInputElement>()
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
    if (n === version) people.value = list
  } catch (e) {
    warn(e)
  }
}
function refresh() {
  clearTimeout(refreshTimer)
  refreshTimer = window.setTimeout(sync, 120)
}
function scroll() {
  const el = historyBox.value
  if (el) el.scrollTop = el.scrollHeight
}
function merge(list: Msg[]) {
  const byId = new Map(messages.value.map((m) => [m.id, m]))
  for (const m of list) {
    const old = byId.get(m.id)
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
    if (!older) messages.value = messages.value.filter((m) => list.length && m.id > list[0].id)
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
  draft.value = ''
  more.value = false
  void history()
}
function receive(m: Msg) {
  const fromMe = m.from === me.value?.id
  if ((fromMe ? m.to : m.from) === selected.value) {
    const el = historyBox.value
    const follow = fromMe || !el || el.scrollHeight - el.clientHeight - el.scrollTop < 100
    merge([m])
    nextTick(() => {
      if (follow) scroll()
      scheduleRead()
    })
  }
  refresh()
}
function connect() {
  socket = new WebSocket(
    (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/ws',
  )
  signaling((s) => {
    if (!online.value) throw Error('连接已断开')
    socket.send(JSON.stringify(s))
  })
  socket.onopen = () => {
    online.value = true
    void sync()
    void history()
  }
  socket.onmessage = ({ data }) => {
    const e = JSON.parse(data)
    if (e.type === 'sync') refresh()
    if (e.type === 'message') receive(e.message)
    if (e.type === 'seen') {
      for (const m of messages.value)
        if (m.to === e.from && m.from === e.to && e.ids.includes(m.id)) m.seen ||= e.seen
      refresh()
    }
    if (e.type === 'offer' || e.type === 'answer') void signal(e).catch(warn)
  }
  socket.onclose = () => {
    online.value = false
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
async function sendText() {
  const body = draft.value.trim(),
    to = selected.value
  if (!body || busy.value || !to) return
  busy.value = true
  try {
    const m = await api<Msg>('send', { to, kind: 'text', body })
    if (to === selected.value && draft.value.trim() === body) draft.value = ''
    receive(m)
  } catch (e) {
    warn(e)
  } finally {
    busy.value = false
  }
}
function keydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    void sendText()
  }
}
async function attach(f?: File, image = false) {
  const to = selected.value
  if (!f || !to || busy.value) return
  busy.value = true
  try {
    if (image && f.size > 10485760) throw Error('图片最大 10 MiB')
    const m = await (image
      ? api<Msg>('image/' + to, f)
      : api<Msg>('send', { to, kind: 'file', body: f.name, size: f.size }))
    if (!image) files.set(m.id, { file: f, to })
    receive(m)
  } catch (e) {
    warn(e)
  } finally {
    busy.value = false
  }
}
function pick(e: Event, image: boolean) {
  const input = e.target as HTMLInputElement
  void attach(input.files?.[0], image)
  input.value = ''
}
function paste(e: ClipboardEvent) {
  const f = e.clipboardData?.files[0]
  if (f?.type.startsWith('image/')) {
    e.preventDefault()
    void attach(f, true)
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
  if (!el || !from || admin.value || document.hidden || !document.hasFocus() || preview.value || reading)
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
    for (const m of messages.value) if (ids.includes(m.id)) m.seen = seen
    refresh()
  } catch (e) {
    warn(e)
  } finally {
    reading = false
    window.setTimeout(scheduleRead, 800)
  }
}
watch([admin, preview], scheduleRead)
onMounted(async () => {
  try {
    me.value = await api('me')
    connect()
  } catch {
  } finally {
    ready.value = true
  }
  window.addEventListener('focus', scheduleRead)
  document.addEventListener('visibilitychange', scheduleRead)
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') preview.value = ''
  })
})
</script>
<template>
  <div v-if="notice" class="notice" role="alert">{{ notice }}</div>
  <div v-if="!ready" class="empty">正在连接…</div>
  <main v-else-if="!me" class="login">
    <form class="login-card" @submit.prevent="login">
      <div class="brand"><MessagesSquare /> 澜信 <small>LanChat</small></div>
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
      <small>首次使用请联系管理员开通账号</small>
    </form>
  </main>
  <main v-else class="shell" :class="{ talking: selected && !admin }">
    <nav>
      <div class="brand" title="澜信 LanChat"><MessagesSquare /></div>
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
      <span class="avatar" :title="me.name">{{ me.name[0] }}</span>
      <button title="退出登录" aria-label="退出登录" @click="logout"><LogOut /></button>
    </nav>
    <Admin v-if="admin" @error="warn" />
    <template v-else>
      <aside>
        <header>
          <h2>消息</h2>
          <small :class="{ connected: online }">{{ online ? '已连接' : '重连中…' }}</small>
        </header>
        <label class="search"><Search /><input v-model="query" placeholder="搜索联系人" /></label>
        <div class="people">
          <button
            v-for="p in matches"
            :key="p.id"
            class="person"
            :class="{ chosen: selected === p.id }"
            @click="choose(p.id)"
          >
            <span class="avatar" :class="'color' + (p.id % 4)">{{ p.name[0] }}<i v-if="p.online" /></span>
            <span class="grow"
              ><b>{{ p.name }}</b
              ><small>{{ p.last || '@' + p.username }}</small></span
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
        <h2>澜信</h2>
        选择联系人开始聊天
      </section>
      <section v-else class="thread">
        <header>
          <button class="back" aria-label="返回" @click="choose(0)"><ArrowLeft /></button
          ><b>{{ peer.name }}</b>
          <small :class="{ connected: peer.online }">{{
            !peer.enabled ? '已停用' : peer.online ? '在线' : '离线'
          }}</small
          ><span class="grow" /><small>@{{ peer.username }}</small>
        </header>
        <div ref="historyBox" class="history" @scroll="scheduleRead">
          <button v-if="more" class="older" :disabled="loading" @click="history(true)">
            加载更早消息
          </button>
          <div v-if="!messages.length && !loading" class="muted">和 {{ peer.name }} 打个招呼吧</div>
          <article
            v-for="m in messages"
            :key="m.id"
            :class="{ mine: m.from === me.id }"
            :data-unseen="m.to === me.id && !m.seen ? m.id : undefined"
          >
            <div v-if="m.kind === 'text'" class="bubble">{{ m.body }}</div>
            <button v-else-if="m.kind === 'image'" class="photo" @click="preview = '/api/image/' + m.id">
              <img :src="'/api/image/' + m.id" alt="聊天图片" @load="scheduleRead" />
            </button>
            <div v-else class="file">
              <FileText />
              <div class="grow">
                <b>{{ m.body }}</b
                ><small>{{ bytes(m.size) }} · 点对点直传</small>
              </div>
              <template v-if="m.to === me.id">
                <button v-if="progress[m.id]?.busy" aria-label="取消" @click="cancel(m.id)"><X /></button>
                <button
                  v-else
                  aria-label="下载"
                  title="下载"
                  :disabled="!peer.online || !online"
                  @click="download(m)"
                >
                  <Download />
                </button>
                <small
                  >{{
                    progress[m.id]?.status ||
                    (peer.online ? '点击下载，需发送页面保持打开' : '发送者离线')
                  }}
                  {{ progress[m.id]?.busy ? progress[m.id].percent + '%' : '' }}</small
                >
              </template>
              <small v-else>{{
                files.has(m.id) ? '请保持此窗口打开，供对方下载' : '本次会话中不可用，请重新发送'
              }}</small>
            </div>
            <footer>
              {{ time(m.at)
              }}<span
                v-if="m.from === me.id"
                :class="{ seen: m.seen }"
                :title="m.seen ? new Date(m.seen).toLocaleString() : ''"
                ><CheckCheck v-if="m.seen" /><Check v-else />{{ m.seen ? '已读' : '未读' }}</span
              >
            </footer>
          </article>
        </div>
        <div class="composer" v-if="peer.enabled">
          <div class="tools">
            <button aria-label="发送图片" title="发送图片" :disabled="busy" @click="imageInput?.click()">
              <ImagePlus />
            </button>
            <input
              hidden
              ref="imageInput"
              type="file"
              accept="image/jpeg,image/png,image/gif"
              @change="pick($event, true)"
            />
            <button aria-label="发送文件" title="发送文件" :disabled="busy" @click="fileInput?.click()">
              <Paperclip />
            </button>
            <input hidden ref="fileInput" type="file" @change="pick($event, false)" />
          </div>
          <textarea
            v-model="draft"
            maxlength="4000"
            placeholder="输入消息…"
            @keydown="keydown"
            @paste="paste"
          />
          <div class="actions">
            <small>Enter 发送，Shift + Enter 换行</small
            ><button class="primary" :disabled="!draft.trim() || busy" @click="sendText">
              <Send />发送
            </button>
          </div>
        </div>
      </section>
    </template>
  </main>
  <div v-if="preview" class="preview" @click="preview = ''">
    <img :src="preview" alt="原图" /><button aria-label="关闭"><X /></button>
  </div>
</template>
