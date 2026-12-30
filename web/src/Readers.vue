<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { CheckCheck, X } from 'lucide-vue-next'
import { api, type Msg } from './api'
type Reader = { id: number; name: string; username: string; seen: number }
const props = defineProps<{ message: Msg }>()
const emit = defineEmits<{ close: []; error: [e: unknown]; count: [n: number] }>()
const users = ref<Reader[]>([]),
  tab = ref<'seen' | 'pending'>('pending'),
  loaded = ref(false)
const seen = computed(() => users.value.filter((x) => x.seen))
const pending = computed(() => users.value.filter((x) => !x.seen))
let timer = 0,
  closed = false
async function fetchList() {
  try {
    const list = await api<Reader[]>('readers/' + props.message.id)
    if (closed) return
    users.value = list
    if (!loaded.value && !pending.value.length) tab.value = 'seen'
    loaded.value = true
    emit('count', seen.value.length)
    if (pending.value.length) timer = window.setTimeout(fetchList, 2500)
  } catch (e) {
    if (!closed) {
      emit('error', e)
      emit('close')
    }
  }
}
onMounted(fetchList)
onUnmounted(() => {
  closed = true
  clearTimeout(timer)
})
</script>
<template>
  <div class="shade" @click.self="emit('close')">
    <section role="dialog" aria-modal="true" class="panel" aria-label="消息回执">
      <header>
        <CheckCheck />
        <h3 class="grow">消息回执</h3>
        <button aria-label="关闭" @click="emit('close')"><X /></button>
      </header>
      <div class="quote">
        {{ message.kind === 'mixed' ? '[图文]' : message.kind === 'image' ? '[图片]' : message.body }}
      </div>
      <small>按发送时的接收人统计，不含发送者</small>
      <div class="read-tabs">
        <button :aria-pressed="tab === 'pending'" @click="tab = 'pending'">
          未读 {{ pending.length }}
        </button>
        <button :aria-pressed="tab === 'seen'" @click="tab = 'seen'">已读 {{ seen.length }}</button>
      </div>
      <div class="roster" v-if="loaded">
        <div v-for="p in tab === 'seen' ? seen : pending" :key="p.id" class="member">
          <span class="avatar">{{ p.name[0] }}</span>
          <div class="grow">
            <b>{{ p.name }}</b> <small>@{{ p.username }}</small>
          </div>
          <small>{{ p.seen ? new Date(p.seen).toLocaleString('zh-CN') : '未读' }}</small>
        </div>
        <div class="muted" v-if="tab === 'seen' ? !seen.length : !pending.length">
          {{ tab === 'seen' ? '暂时无人已读' : '全部已读' }}
        </div>
      </div>
    </section>
  </div>
</template>
