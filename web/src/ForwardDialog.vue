<script setup lang="ts">
import { ref, computed, onBeforeUnmount } from 'vue'
import { Search, Forward, UsersRound, X, FileText, Image as Photo } from 'lucide-vue-next'
import { api, bytes, type Person, type Msg } from './api'
import { files, progress, forwardFile, cancel } from './transfer'
import Avatar from './Avatar.vue'
const props = defineProps<{ message: Msg; people: Person[]; me: number }>()
const emit = defineEmits<{ close: []; sent: [m: Msg]; done: [n: number] }>()
const search = ref(''),
  targets = ref<number[]>([]),
  busy = ref(false),
  error = ref('')
const completed = ref<number[]>([])
const m = props.message
let closed = false
let local = files.get(m.id)?.file
const ready = ref(!!local)
const list = computed(() =>
  props.people.filter(
    (p) =>
      p.enabled &&
      !(p.admin && !p.listed) &&
      !completed.value.includes(p.id) &&
      (p.name + p.username).toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
)
const summary = computed(() =>
  m.kind === 'mixed'
    ? (JSON.parse(m.body) as { text?: string }[]).map((p) => p.text || '[图片]').join(' ')
    : m.kind === 'image'
      ? '[图片]'
      : m.body,
)
function pick(e: Event) {
  const input = e.target as HTMLInputElement,
    file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (file.size !== m.size || file.name !== m.body) {
    error.value = '请选择名称和大小与原文件一致的本地文件'
    return
  }
  local = file
  ready.value = true
  error.value = ''
}
let receiving = false
function close() {
  closed = true
  if (receiving) cancel(m.id)
}
onBeforeUnmount(close)
async function forward() {
  if (!targets.value.length || busy.value) return
  error.value = ''
  busy.value = true
  try {
    if (m.kind === 'file' && !local) {
      if (m.from === props.me) throw Error('请先选择原始文件')
      receiving = true
      local = await forwardFile(m)
      receiving = false
      ready.value = true
    }
    for (const to of [...targets.value]) {
      if (closed) return
      const sent = await api<Msg>('forward', { id: m.id, to, revision: m.revision })
      if (local) files.set(sent.id, { file: local, to })
      completed.value.push(to)
      targets.value = targets.value.filter((id) => id !== to)
      emit('sent', sent)
    }
    if (!closed) emit('done', completed.value.length)
  } catch (e: any) {
    error.value = e.message
  } finally {
    receiving = false
    busy.value = false
  }
}
</script>
<template>
  <div class="shade" @click.self="!busy && emit('close')">
    <section class="panel forward-panel" role="dialog" aria-label="转发消息">
      <header>
        <h3>转发消息</h3>
        <button aria-label="关闭" @click="emit('close')"><X /></button>
      </header>
      <div class="forward-preview">
        <FileText v-if="m.kind === 'file'" /><Photo v-else-if="m.kind === 'image'" /><span>{{
          summary
        }}</span
        ><small v-if="m.kind === 'file'">{{ bytes(m.size) }}</small>
      </div>
      <template v-if="m.kind === 'file'">
        <small v-if="ready">转发后请保持本窗口打开，接收人将从你的设备下载。</small>
        <template v-else>
          <small
            >{{
              m.from === me
                ? '原文件未在本窗口共享，请重新选择。'
                : '转发前将从原发送者接收文件，也可选择已下载的同名文件。'
            }}
            转发后请保持本窗口打开。</small
          >
          <input type="file" aria-label="选择本地原文件" :disabled="busy" @change="pick" />
        </template>
      </template>
      <label class="search"
        ><Search /><input v-model="search" placeholder="搜索转发对象" autofocus
      /></label>
      <div class="forward-list">
        <label v-for="p in list" :key="p.id" class="member">
          <span v-if="p.id < 0" class="avatar group-icon"><UsersRound /></span
          ><Avatar v-else :person="p" />
          <span class="grow"
            >{{ p.name }} <small>{{ p.id < 0 ? '群聊' : '@' + p.username }}</small></span
          >
          <input v-model="targets" type="checkbox" :value="p.id" :disabled="busy" />
        </label>
        <p v-if="!list.length" class="muted">没有匹配的联系人或群聊</p>
      </div>
      <small v-if="completed.length">已转发到 {{ completed.length }} 个会话</small>
      <small v-if="progress[m.id]?.busy">{{ progress[m.id].status }} {{ progress[m.id].percent }}%</small>
      <span v-if="error" class="danger" role="alert">{{ error }}</span>
      <div class="panel-actions">
        <button @click="emit('close')">取消</button>
        <button class="primary" :disabled="busy || !targets.length" @click="forward">
          <Forward />{{ busy ? '转发中…' : '确认转发 (' + targets.length + ')' }}
        </button>
      </div>
    </section>
  </div>
</template>
