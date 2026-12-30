<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import { Editor, Node, type JSONContent } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import {
  Bold,
  Strikethrough,
  Italic,
  Underline,
  ListOrdered,
  List,
  Quote,
  Link2,
  Braces,
  SquareCode,
  Smile,
  ImagePlus,
  Paperclip,
  Send,
  X,
} from 'lucide-vue-next'
import { api, type Msg, type ReplyPreview, type MessageChange } from './api'
import { files } from './transfer'
import ReplyCard from './ReplyCard.vue'
import EmojiPicker from './EmojiPicker.vue'
import { validLink } from './RichText'
const props = defineProps<{ to: number; original?: Msg }>()
const emit = defineEmits<{
  sent: [m: Msg]
  changed: [change: MessageChange]
  locate: [id: number]
  error: [e: unknown]
}>()
const busy = ref(false),
  canSend = ref(false),
  hasImages = ref(false),
  multiline = ref(false)
const host = ref<HTMLElement>(),
  imageInput = ref<HTMLInputElement>(),
  fileInput = ref<HTMLInputElement>(),
  picker = ref<InstanceType<typeof EmojiPicker>>()
const link = ref(''),
  linkLabel = ref(''),
  linkOpen = ref(false),
  linkInvalid = ref(false),
  linkInput = ref<HTMLInputElement>()
const active = ref<string[]>([])
const buttons = [
  { name: 'bold', label: '加粗', icon: Bold, run: () => editor.chain().focus().toggleBold().run() },
  {
    name: 'strike',
    label: '删除线',
    icon: Strikethrough,
    run: () => editor.chain().focus().toggleStrike().run(),
  },
  { name: 'italic', label: '斜体', icon: Italic, run: () => editor.chain().focus().toggleItalic().run() },
  {
    name: 'underline',
    label: '下划线',
    icon: Underline,
    run: () => editor.chain().focus().toggleUnderline().run(),
  },
  {
    name: 'orderedList',
    label: '有序列表',
    icon: ListOrdered,
    run: () => editor.chain().focus().toggleOrderedList().run(),
  },
  {
    name: 'bulletList',
    label: '无序列表',
    icon: List,
    run: () => editor.chain().focus().toggleBulletList().run(),
  },
  {
    name: 'blockquote',
    label: '引用',
    icon: Quote,
    run: () => editor.chain().focus().toggleBlockquote().run(),
  },
  { name: 'link', label: '链接', icon: Link2, run: editLink },
  { name: 'code', label: '行内代码', icon: Braces, run: () => editor.chain().focus().toggleCode().run() },
  {
    name: 'codeBlock',
    label: '代码块',
    icon: SquareCode,
    run: () => editor.chain().focus().toggleCodeBlock().run(),
  },
]
let editor: Editor
let nextId = 0
const reply = ref<ReplyPreview>()
type Draft = { reply?: ReplyPreview; doc?: JSONContent; photos: Map<number, File> }
const drafts = new Map<number, Draft>()
function draft(id: number) {
  if (!drafts.has(id)) drafts.set(id, { photos: new Map() })
  return drafts.get(id)!
}
// Edits use a separate editor so cancel and save both preserve the conversation draft.
// Existing photos are referenced by their original part index, never by a storage path.
function loadOriginal(m: Msg) {
  const content: JSONContent[] = []
  const parts: { text?: string; doc?: JSONContent; image?: string }[] =
    m.kind === 'mixed'
      ? JSON.parse(m.body)
      : m.kind === 'image'
        ? [{ image: m.body }]
        : [{ text: m.body }]
  for (const [index, p] of parts.entries()) {
    if (p.image) content.push({ type: 'upload', attrs: { id: -(index + 1) } })
    else if (p.doc?.content) content.push(...p.doc.content)
    else
      for (const text of (p.text || '').split(/\r?\n/)) {
        content.push({ type: 'paragraph', content: text ? [{ type: 'text', text }] : [] })
      }
  }
  if (content.at(-1)?.type === 'upload') content.push({ type: 'paragraph' })
  draft(props.to).doc = { type: 'doc', content }
}
if (props.original) loadOriginal(props.original)
// Images are top-level blocks only. Their local IDs are never accepted as server image paths.
const doc = Node.create({ name: 'doc', topNode: true, content: '(block | upload)+' })
const upload = Node.create({
  name: 'upload',
  atom: true,
  selectable: true,
  addAttributes() {
    return { id: { default: 0 } }
  },
  renderHTML() {
    return ['div', { 'data-upload': '' }]
  },
  addNodeView() {
    return ({ node, getPos, editor: owner }) => {
      const dom = document.createElement('div'),
        img = document.createElement('img'),
        remove = document.createElement('button')
      dom.className = 'draft-pic'
      const file = draft(props.to).photos.get(node.attrs.id)
      const url = file ? URL.createObjectURL(file) : ''
      img.src =
        node.attrs.id < 0 && props.original
          ? '/api/image/' +
            props.original.id +
            '?part=' +
            (-node.attrs.id - 1) +
            '&v=' +
            props.original.revision
          : url
      img.alt = '待发送图片'
      remove.setAttribute('aria-label', '移除图片')
      remove.textContent = '×'
      remove.type = 'button'
      remove.onmousedown = (e) => e.preventDefault()
      remove.onclick = () => {
        const pos = getPos()
        if (!busy.value && pos != null)
          owner
            .chain()
            .focus()
            .deleteRange({ from: pos, to: pos + node.nodeSize })
            .run()
      }
      dom.append(img, remove)
      return { dom, stopEvent: (e) => e.target === remove, destroy: () => URL.revokeObjectURL(url) }
    }
  },
})
function refresh(e: Editor) {
  active.value = buttons.filter((b) => e.isActive(b.name)).map((b) => b.name)
  multiline.value = ['listItem', 'blockquote', 'codeBlock'].some((name) => e.isActive(name))
  hasImages.value = e.getJSON().content?.some((n) => n.type === 'upload') || false
  canSend.value = hasImages.value || !!e.state.doc.textContent.trim()
}
function mount() {
  editor = new Editor({
    element: host.value!,
    content: draft(props.to).doc,
    extensions: [
      doc,
      upload,
      StarterKit.configure({
        document: false,
        heading: false,
        horizontalRule: false,
        link: { openOnClick: false, autolink: false, linkOnPaste: false },
      }),
    ],
    editable: !busy.value,
    injectCSS: false,
    editorProps: {
      attributes: { class: 'rich', role: 'textbox', 'aria-label': '输入消息', 'aria-multiline': 'true' },
      handleKeyDown(view, e) {
        if (e.key !== 'Enter' || e.isComposing || view.composing || e.keyCode === 229) return false
        if (
          !e.ctrlKey &&
          !e.metaKey &&
          (props.original || e.shiftKey || multiline.value || hasImages.value)
        )
          return false
        void send()
        return true
      },
      handleDOMEvents: {
        paste(view, e) {
          if (!e.clipboardData) return false
          e.preventDefault()
          const pics = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith('image/'))
          if (pics.length) insert(pics)
          else if (e.clipboardData.getData('text/plain'))
            view.pasteText(e.clipboardData.getData('text/plain'))
          return true
        },
        drop(_, e) {
          e.preventDefault()
          return true
        },
      },
    },
    onTransaction: ({ editor: e }) => refresh(e),
  })
  refresh(editor)
}
onMounted(() => {
  mount()
  // A leading atom can otherwise become the initial selection and be replaced by typing.
  if (props.original) editor.commands.focus('end')
})
watch(
  () => props.to,
  (_, old) => {
    linkOpen.value = false
    picker.value?.close()
    draft(old).doc = editor.getJSON()
    draft(old).reply = reply.value
    reply.value = draft(props.to).reply
    editor.destroy()
    mount()
    void syncQuote()
  },
)
onBeforeUnmount(() => editor?.destroy())
function insert(pics: File[]) {
  if (!pics.length || busy.value) return
  const photos = draft(props.to).photos
  const images = editor.getJSON().content?.filter((n) => n.type === 'upload') || []
  if (images.length + pics.length > 9) return emit('error', Error('一次最多发送 9 张图片'))
  if (pics.some((f) => !['image/png', 'image/jpeg', 'image/gif'].includes(f.type)))
    return emit('error', Error('仅支持 PNG、JPEG 和 GIF'))
  if (
    pics.reduce((s, f) => s + f.size, 0) +
      images.reduce((s, n) => s + (photos.get(n.attrs!.id)?.size || 0), 0) >
    10485760
  )
    return emit('error', Error('图片总大小不能超过 10 MiB'))
  const nodes: JSONContent[] = pics.map((f) => {
    photos.set(++nextId, f)
    return { type: 'upload', attrs: { id: nextId } }
  })
  const { $to } = editor.state.selection
  if ($to.depth > 1 || editor.isActive('codeBlock'))
    editor.commands.setTextSelection(editor.state.doc.content.size - 1)
  const end = editor.state.selection.$to
  const append = end.pos === editor.state.doc.content.size - 1
  if (end.parentOffset === end.parent.content.size) nodes.push({ type: 'paragraph' })
  editor.commands.insertContent(nodes)
  editor.commands.focus(append ? 'end' : null)
}
function emoji(el: HTMLElement) {
  picker.value?.open(el, (s) => {
    if (busy.value) return
    editor.view.dispatch(editor.state.tr.insertText(s))
    editor.commands.focus()
  })
}
function editLink() {
  if (editor.isActive('link')) editor.commands.extendMarkRange('link')
  link.value = editor.getAttributes('link').href || ''
  const { from, to } = editor.state.selection
  linkLabel.value = editor.state.doc.textBetween(from, to, ' ')
  linkInvalid.value = false
  linkOpen.value = true
  nextTick(() => linkInput.value?.focus())
}
function saveLink() {
  if (!validLink(link.value)) {
    linkInvalid.value = true
    return
  }
  const { from, to } = editor.state.selection
  const text = linkLabel.value.trim() || link.value
  const chain = editor.chain().focus()
  if (editor.state.doc.textBetween(from, to, ' ') === text) chain.setLink({ href: link.value }).run()
  else
    chain
      .insertContent({ type: 'text', text, marks: [{ type: 'link', attrs: { href: link.value } }] })
      .run()
  linkOpen.value = false
}
function closeLink(remove = false) {
  linkOpen.value = false
  if (remove) editor.commands.unsetLink()
  editor.commands.focus()
}
function cancelReply() {
  if (busy.value) return
  reply.value = undefined
  editor.commands.focus()
}
function applyPreview(source: ReplyPreview) {
  const replace = (q?: ReplyPreview) =>
    q?.id === source.id && (q.revision || 0) <= (source.revision || 0) ? source : q
  reply.value = replace(reply.value)
  for (const d of drafts.values()) d.reply = replace(d.reply)
}
async function syncQuote() {
  const id = reply.value?.id
  if (!id) return
  try {
    const current = await api<ReplyPreview>('preview/' + id)
    if (current.id) applyPreview(current)
    else if (reply.value?.id === id) reply.value = undefined
  } catch (e) {
    emit('error', e)
  }
}
defineExpose({
  applyPreview,
  syncQuote,
  quote(source: ReplyPreview) {
    if (busy.value) return
    reply.value = source
    editor.commands.focus('end')
  },
})
function plain(nodes: JSONContent[]): string[] {
  return nodes.map((n) => (n.type === 'hardBreak' ? '\n' : (n.text ?? plain(n.content || []).join(''))))
}
// Preserve ordinary text messages, and send formatted blocks and images in document order.
function payload(to: number) {
  const content = editor.getJSON().content || []
  const form = new FormData()
  let chunk: JSONContent[] = [],
    length = 0,
    simple = ''
  function flush() {
    if (!chunk.length) return
    const text = chunk.map((n) => plain(n.content || []).join('')).join('\n')
    length += Array.from(text).length
    const basic = chunk.every(
      (n) => n.type === 'paragraph' && n.content?.every((c) => !c.marks?.length) !== false,
    )
    if (text.trim()) {
      if (basic) {
        form.append('text', text)
        simple = text.trim()
      } else form.append('rich', JSON.stringify({ type: 'doc', content: chunk }))
    }
    chunk = []
  }
  for (const n of content) {
    if (n.type !== 'upload') {
      chunk.push(n)
      continue
    }
    flush()
    if (props.original && n.attrs!.id < 0) {
      form.append('existing', String(-n.attrs!.id - 1))
      continue
    }
    const file = draft(to).photos.get(n.attrs!.id)
    if (!file) throw Error('请重新添加图片')
    form.append('image', file, 'image')
  }
  flush()
  if (length > 4000) throw Error('最多输入 4000 字')
  if (props.original)
    return { path: 'edit/' + props.original.id + '?revision=' + props.original.revision, data: form }
  const replyTo = reply.value?.id
  return simple && !hasImages.value
    ? { path: 'send', data: { to, kind: 'text', body: simple, replyTo } }
    : { path: 'mixed/' + to + (replyTo ? '?replyTo=' + replyTo : ''), data: form }
}
function lock(value: boolean) {
  busy.value = value
  if (!editor.isDestroyed) editor.setEditable(!value)
}
async function send() {
  if (!canSend.value || busy.value) return
  const to = props.to
  try {
    const { path, data } = payload(to)
    lock(true)
    if (props.original) {
      emit('changed', await api<MessageChange>(path, data))
      return
    }
    const m = await api<Msg>(path, data)
    drafts.delete(to)
    if (to === props.to && !editor.isDestroyed) {
      reply.value = undefined
      editor.destroy()
      mount()
      editor.commands.focus()
    }
    emit('sent', m)
  } catch (e) {
    emit('error', e)
  } finally {
    lock(false)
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
  lock(true)
  try {
    const m = await api<Msg>('send', {
      to,
      kind: 'file',
      body: f.name,
      size: f.size,
      replyTo: reply.value?.id,
    })
    files.set(m.id, { file: f, to })
    draft(to).reply = undefined
    if (to === props.to) reply.value = undefined
    emit('sent', m)
  } catch (e) {
    emit('error', e)
  } finally {
    lock(false)
  }
}
</script>
<template>
  <div class="composer">
    <ReplyCard
      v-if="reply"
      :source="reply"
      draft
      :busy="busy"
      @cancel="cancelReply"
      @locate="emit('locate', reply?.id || 0)"
    />
    <div ref="host" @keydown.esc="cancelReply" class="draft" :class="{ blank: !canSend }"></div>
    <div class="tools" role="toolbar" aria-label="文字格式">
      <button
        v-for="b in buttons"
        :key="b.name"
        :aria-label="b.label"
        :title="b.label"
        :aria-pressed="active.includes(b.name)"
        :disabled="busy"
        @mousedown.prevent
        @click="b.run"
      >
        <component :is="b.icon" />
      </button>
      <span class="tool-rule"></span>
      <button
        aria-label="插入表情"
        title="插入表情"
        :disabled="busy"
        @mousedown.prevent
        @click="emoji($event.currentTarget as HTMLElement)"
      >
        <Smile />
      </button>
      <button
        aria-label="发送图片"
        title="插入图片"
        :disabled="busy"
        @mousedown.prevent
        @click="imageInput?.click()"
      >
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
      <button
        v-if="!original"
        aria-label="发送文件"
        title="发送文件"
        :disabled="busy"
        @mousedown.prevent
        @click="fileInput?.click()"
      >
        <Paperclip />
      </button>
      <input v-if="!original" hidden ref="fileInput" type="file" @change="pick($event, false)" />
    </div>
    <div class="actions">
      <small>{{
        original
          ? 'Ctrl + Enter 保存修改'
          : multiline || hasImages
            ? 'Enter 换行，Ctrl + Enter 发送'
            : 'Enter 发送，Shift + Enter 换行'
      }}</small>
      <button class="primary" :disabled="!canSend || busy" @click="send">
        <Send />{{ original ? '保存修改' : '发送' }}
      </button>
    </div>
    <EmojiPicker ref="picker" />
    <div class="shade" v-if="linkOpen" @click.self="closeLink()" @keydown.esc.stop="closeLink()">
      <form class="panel link-dialog" role="dialog" aria-label="编辑链接" @submit.prevent="saveLink">
        <header>
          <h3>编辑链接</h3>
          <button type="button" aria-label="关闭" @click="closeLink()"><X /></button>
        </header>
        <label
          >显示文字<input v-model="linkLabel" placeholder="默认显示链接地址" maxlength="4000"
        /></label>
        <label
          >链接地址<input
            ref="linkInput"
            v-model.trim="link"
            placeholder="https://example.lan"
            required
            maxlength="2048"
        /></label>
        <small v-if="linkInvalid" role="alert">请填写完整的 http:// 或 https:// 地址</small>
        <div class="panel-actions">
          <button type="button" v-if="active.includes('link')" @click="closeLink(true)">移除链接</button
          ><button type="button" @click="closeLink()">取消</button><button class="primary">确定</button>
        </div>
      </form>
    </div>
  </div>
</template>
