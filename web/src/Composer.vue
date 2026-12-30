<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { ImagePlus, Paperclip, Send, X } from 'lucide-vue-next'
import { api, type Msg } from './api'
import { files } from './transfer'
const props = defineProps<{ to: number }>()
const emit = defineEmits<{ sent: [m: Msg]; error: [e: unknown] }>()
type Block = { text: string; file?: File; url?: string }
const drafts = ref<Record<number, Block[]>>({})
watch(
  () => props.to,
  (id) => {
    drafts.value[id] ??= [{ text: '' }]
  },
  { immediate: true, flush: 'sync' },
)
const blocks = computed(() => drafts.value[props.to])
onUnmounted(() => {
  for (const list of Object.values(drafts.value))
    for (const b of list) if (b.url) URL.revokeObjectURL(b.url)
})
const hasImages = computed(() => blocks.value.length > 1)
const canSend = computed(() => hasImages.value || blocks.value.some((b) => b.text.trim()))
const busy = ref(false),
  editor = ref<HTMLElement>(),
  imageInput = ref<HTMLInputElement>(),
  fileInput = ref<HTMLInputElement>()
let active = 0
watch(
  () => props.to,
  () => {
    active = 0
  },
)
function area(index: number) {
  return editor.value?.querySelectorAll('textarea')[index]
}
function focus(index: number, pos = 0) {
  active = index
  nextTick(() => {
    const t = area(index)
    t?.focus()
    t?.setSelectionRange(pos, pos)
  })
}
defineExpose({
  quote(text: string) {
    if (busy.value) return
    const first = blocks.value[0]
    const prefix = '> ' + Array.from(text.replace(/\s+/g, ' ')).slice(0, 160).join('') + '\n'
    if (Array.from(first.text + prefix).length > 4000) {
      emit('error', Error('引用后超过 4000 字'))
      return
    }
    first.text = prefix + first.text
    focus(0, first.text.length)
  },
})
function insert(pics: File[], index = active) {
  if (!pics.length || busy.value) return
  const list = blocks.value
  if (pics.length + list.length > 10) {
    emit('error', Error('一次最多添加 9 张图片'))
    return
  }
  if (pics.some((f) => !['image/png', 'image/jpeg', 'image/gif'].includes(f.type))) {
    emit('error', Error('只支持 PNG、JPEG 或 GIF'))
    return
  }
  if (
    list.reduce((s, b) => s + (b.file?.size || 0), 0) + pics.reduce((s, f) => s + f.size, 0) >
    10485760
  ) {
    emit('error', Error('图文总大小不能超过 10 MiB'))
    return
  }
  const t = area(index),
    b = list[index]
  const tail = b.text.slice(t?.selectionEnd ?? b.text.length)
  const next = pics.map(() => ({ text: '' }) as Block)
  const last = next[next.length - 1]
  last.text = tail
  last.file = b.file
  last.url = b.url
  b.text = b.text.slice(0, t?.selectionStart ?? b.text.length)
  pics.forEach((file, i) => {
    const target = i ? next[i - 1] : b
    target.file = file
    target.url = URL.createObjectURL(file)
  })
  list.splice(index + 1, 0, ...next)
  focus(index + pics.length)
}
function remove(i: number) {
  const list = blocks.value,
    b = list[i],
    pos = b.text.length
  if (b.url) URL.revokeObjectURL(b.url)
  const next = list.splice(i + 1, 1)[0]
  b.text += next.text
  b.file = next.file
  b.url = next.url
  focus(i, pos)
}
function paste(e: ClipboardEvent, index: number) {
  const pics = Array.from(e.clipboardData?.files || []).filter((f) => f.type.startsWith('image/'))
  if (pics.length) {
    e.preventDefault()
    insert(pics, index)
  }
}
function keydown(e: KeyboardEvent, i: number) {
  if (e.isComposing) return
  if (e.key === 'Enter' && !e.shiftKey && !hasImages.value) {
    e.preventDefault()
    void send()
  }
  if (e.key === 'Backspace' && i > 0 && area(i)?.selectionEnd === 0) {
    e.preventDefault()
    remove(i - 1)
  }
}
async function send() {
  if (!canSend.value || busy.value) return
  const to = props.to,
    list = blocks.value
  if (list.reduce((s, b) => s + Array.from(b.text).length, 0) > 4000) {
    emit('error', Error('最多输入 4000 字'))
    return
  }
  busy.value = true
  try {
    let m: Msg
    if (list.length === 1) m = await api<Msg>('send', { to, kind: 'text', body: list[0].text.trim() })
    else {
      const form = new FormData()
      for (const b of list) {
        if (b.text) form.append('text', b.text)
        if (b.file) form.append('image', b.file, 'image')
      }
      m = await api<Msg>('mixed/' + to, form)
    }
    for (const b of list) if (b.url) URL.revokeObjectURL(b.url)
    drafts.value[to] = [{ text: '' }]
    if (to === props.to) focus(0)
    emit('sent', m)
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
async function pick(e: Event, image: boolean) {
  const input = e.target as HTMLInputElement,
    chosen = Array.from(input.files || []),
    to = props.to
  input.value = ''
  if (image) {
    insert(chosen)
    return
  }
  const f = chosen[0]
  if (!f || busy.value) return
  busy.value = true
  try {
    const m = await api<Msg>('send', { to, kind: 'file', body: f.name, size: f.size })
    files.set(m.id, { file: f, to })
    emit('sent', m)
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="composer">
    <div class="tools">
      <button aria-label="发送图片" title="插入图片" :disabled="busy" @click="imageInput?.click()">
        <ImagePlus />
      </button>
      <input
        hidden
        ref="imageInput"
        type="file"
        accept="image/jpeg,image/png,image/gif"
        multiple
        @change="pick($event, true)"
      />
      <button aria-label="发送文件" title="发送文件" :disabled="busy" @click="fileInput?.click()">
        <Paperclip />
      </button>
      <input hidden ref="fileInput" type="file" @change="pick($event, false)" />
    </div>
    <div ref="editor" class="draft" :class="{ illustrated: hasImages }">
      <template v-for="(b, i) in blocks" :key="i">
        <textarea
          v-model="b.text"
          :readonly="busy"
          maxlength="4000"
          :placeholder="!hasImages ? '输入消息…' : i === blocks.length - 1 ? '继续输入文字…' : ''"
          @focus="active = i"
          @keydown="keydown($event, i)"
          @paste="paste($event, i)"
        />
        <div v-if="b.url" class="draft-pic">
          <img :src="b.url" alt="待发送图片" />
          <button :disabled="busy" aria-label="移除图片" @click="remove(i)"><X /></button>
        </div>
      </template>
    </div>
    <div class="actions">
      <small>{{ hasImages ? 'Enter 换行，点击发送图文' : 'Enter 发送，Shift + Enter 换行' }}</small>
      <button class="primary" :disabled="!canSend || busy" @click="send"><Send />发送</button>
    </div>
  </div>
</template>
