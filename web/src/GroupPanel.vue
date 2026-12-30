<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { X, UserPlus, Search, UsersRound, ArrowLeft } from 'lucide-vue-next'
import { api, type Person } from './api'
type Group = { id: number; name: string; owner: number; members: (Person & { manager: boolean })[] }
const props = defineProps<{ id: number; me: number; people: Person[]; revision: number }>()
const emit = defineEmits<{ close: []; changed: [id: number]; error: [e: unknown] }>()
const group = ref<Group>(),
  busy = ref(false),
  title = ref(''),
  query = ref(''),
  picked = ref<number[]>([])
const mode = ref<'create' | 'manage' | 'invite'>(props.id ? 'manage' : 'create')
const owner = computed(() => group.value?.owner === props.me)
const canManage = computed(
  () => owner.value || group.value?.members.some((p) => p.id === props.me && p.manager),
)
const candidates = computed(() => {
  const ids = new Set(group.value?.members.map((p) => p.id))
  return props.people.filter(
    (p) =>
      p.id > 0 &&
      p.enabled &&
      !ids.has(p.id) &&
      (p.name + ' ' + p.username).toLowerCase().includes(query.value.trim().toLowerCase()),
  )
})
let request = 0
async function load() {
  if (!props.id) return
  const n = ++request
  try {
    const g = await api<Group>('groups/' + props.id)
    if (n !== request) return
    if (!group.value || title.value === group.value.name) title.value = g.name
    group.value = g
  } catch (e) {
    emit('error', e)
    emit('close')
  }
}
watch(() => props.revision, load, { immediate: true })
async function update(action: string, target?: Person) {
  const question: Record<string, string> = {
    remove: '确定将 ' + target?.name + ' 移出群聊？',
    transfer: '确定将群主转让给 ' + target?.name + '？你将成为普通成员。',
    leave: '退出后将无法查看本群历史消息。确定退出？',
    dissolve: '解散后所有成员都将失去群聊访问权限。确定解散？',
  }
  if (busy.value || (question[action] && !confirm(question[action]))) return
  busy.value = true
  try {
    const id = await api<number>('groups', {
      action,
      id: props.id,
      target: target?.id,
      name: title.value,
      users: picked.value,
    })
    if (action === 'create' || action === 'leave' || action === 'dissolve') {
      emit('changed', action === 'create' ? -id : 0)
      return
    }
    picked.value = []
    query.value = ''
    mode.value = 'manage'
    await load()
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="shade" @click.self="emit('close')">
    <section role="dialog" aria-modal="true" class="panel" aria-label="群聊设置">
      <header>
        <button v-if="mode === 'invite'" aria-label="返回成员列表" @click="mode = 'manage'">
          <ArrowLeft />
        </button>
        <UsersRound v-else />
        <h3 class="grow">
          {{ mode === 'create' ? '创建群聊' : mode === 'invite' ? '邀请成员' : '群聊设置' }}
        </h3>
        <button aria-label="关闭" @click="emit('close')"><X /></button>
      </header>
      <template v-if="mode !== 'manage'">
        <input
          v-if="mode === 'create'"
          v-model.trim="title"
          maxlength="60"
          placeholder="输入群名称"
          autofocus
        />
        <label class="search"><Search /><input v-model="query" placeholder="搜索姓名或账号" /></label>
        <small>已选 {{ picked.length }} 人 · 确认后直接加入群聊</small>
        <div class="roster">
          <label v-for="p in candidates" :key="p.id" class="member">
            <input type="checkbox" v-model="picked" :value="p.id" />
            <span class="avatar">{{ p.name[0] }}</span
            ><b class="grow">{{ p.name }}</b
            ><small>@{{ p.username }}</small>
          </label>
          <div v-if="!candidates.length" class="muted">没有可邀请的成员</div>
        </div>
        <div class="panel-actions">
          <button @click="emit('close')">取消</button>
          <button
            class="primary"
            :disabled="!picked.length || busy || (mode === 'create' && !title)"
            @click="update(mode)"
          >
            {{ mode === 'create' ? '确认创建' : '确认邀请' }}
          </button>
        </div>
      </template>
      <template v-else-if="group">
        <form class="inline-form" @submit.prevent="update('rename')" v-if="canManage">
          <input v-model.trim="title" aria-label="群名称" maxlength="60" required />
          <button :disabled="title === group.name || !title || busy">保存群名</button>
        </form>
        <div class="panel-actions">
          <b class="grow">群成员 · {{ group.members.length }}</b>
          <button v-if="canManage" class="primary" @click="mode = 'invite'"><UserPlus />邀请成员</button>
        </div>
        <div class="roster">
          <div class="member" v-for="p in group.members" :key="p.id">
            <span class="avatar">{{ p.name[0] }}</span>
            <div class="grow">
              <b>{{ p.name }}</b> <small>@{{ p.username }}</small
              ><br />
              <small
                >{{ p.id === group.owner ? '群主' : p.manager ? '管理员' : '群成员' }} ·
                {{ p.enabled ? (p.online ? '在线' : '离线') : '已停用' }}</small
              >
            </div>
            <template v-if="p.id !== props.me && p.id !== group.owner">
              <template v-if="owner && p.enabled">
                <button :disabled="busy" @click="update(p.manager ? 'demote' : 'promote', p)">
                  {{ p.manager ? '取消管理' : '设为管理员' }}
                </button>
                <button :disabled="busy" @click="update('transfer', p)">转让</button>
              </template>
              <button
                v-if="owner || (canManage && !p.manager)"
                class="danger"
                :disabled="busy"
                @click="update('remove', p)"
              >
                移除
              </button>
            </template>
          </div>
        </div>
        <div class="panel-actions">
          <button class="danger" :disabled="busy" @click="update(owner ? 'dissolve' : 'leave')">
            {{ owner ? '解散群聊' : '退出群聊' }}
          </button>
        </div>
      </template>
    </section>
  </div>
</template>
