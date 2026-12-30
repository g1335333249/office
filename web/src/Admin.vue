<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import ReleaseForm from './ReleaseForm.vue'
import Departments from './Departments.vue'
import Avatar from './Avatar.vue'
import AvatarEdit from './AvatarEdit.vue'
import { directory, deptName } from './directory'
import { Activity, Users, HardDrive, ArrowDownUp, UserPlus } from 'lucide-vue-next'
import { api, bytes, type Person } from './api'
type Stats = {
  users: Person[]
  online: number
  sockets: number
  messages: number
  images: number
  db: number
  connections: number
  redis: boolean
  resources: { cpu: number; rss: number; heap: number; rx: number; tx: number }
}
const emit = defineEmits<{ error: [error: unknown] }>()
const data = ref<Stats>(),
  username = ref(''),
  name = ref(''),
  password = ref(''),
  busy = ref(false)
const department = ref(0),
  editing = ref<Person>(),
  newPassword = ref('')
function edit(u: Person) {
  editing.value = { ...u }
  newPassword.value = ''
}
async function save() {
  if (!editing.value || busy.value) return
  busy.value = true
  try {
    await api('admin/update', { ...editing.value, password: newPassword.value })
    const reset = editing.value.admin && newPassword.value
    editing.value = undefined
    newPassword.value = ''
    if (reset) {
      location.reload()
      return
    }
    await load()
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
async function avatarChanged() {
  await load()
  if (editing.value)
    editing.value.avatar = data.value?.users.find((u) => u.id === editing.value?.id)?.avatar || 0
}
let timer = 0
async function load() {
  try {
    data.value = await api('admin')
  } catch (e) {
    emit('error', e)
  }
}
async function create() {
  busy.value = true
  try {
    await api('admin/create', {
      name: name.value,
      username: username.value,
      password: password.value,
      department: department.value,
    })
    username.value = name.value = password.value = ''
    await load()
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
async function toggle(u: Person) {
  if (u.enabled && !confirm('停用 ' + u.name + ' 并断开所有已登录设备？')) return
  try {
    await api('admin/toggle', { id: u.id, enabled: !u.enabled })
    await load()
  } catch (e) {
    emit('error', e)
  }
}
onMounted(() => {
  void load()
  timer = window.setInterval(load, 10000)
})
onUnmounted(() => clearInterval(timer))
</script>
<template>
  <section class="admin">
    <header>
      <h2>管理后台</h2>
      <small>每 10 秒刷新</small>
    </header>
    <template v-if="data">
      <div class="metrics" v-if="data.resources">
        <div>
          <Users />在线人数<strong>{{ data.online }} / {{ data.users.length }}</strong
          ><small>{{ data.sockets }} 个连接 · {{ data.messages }} 条消息</small>
        </div>
        <div>
          <Activity />服务 CPU<strong>{{ data.resources.cpu.toFixed(1) }}%</strong
          ><small>单核为 100% · 常驻内存 {{ bytes(data.resources.rss) }}</small>
        </div>
        <div>
          <HardDrive />存储估算<strong>{{ bytes(data.db + data.images) }}</strong
          ><small>图片 {{ bytes(data.images) }} · MySQL {{ bytes(data.db) }}</small>
        </div>
        <div>
          <ArrowDownUp />容器累计流量<strong>{{ bytes(data.resources.rx + data.resources.tx) }}</strong
          ><small>收 {{ bytes(data.resources.rx) }} · 发 {{ bytes(data.resources.tx) }}</small>
        </div>
      </div>
      <small
        >MySQL 连接 {{ data.connections }}　·　登录限流使用{{
          data.redis ? ' Redis' : '进程内存'
        }}　·　流量不含点对点文件</small
      >
      <ReleaseForm @error="emit('error', $event)" />
      <Departments @error="emit('error', $event)" />
      <h3>添加成员</h3>
      <form @submit.prevent="create" class="add">
        <input v-model.trim="name" placeholder="姓名" maxlength="60" required />
        <input v-model.trim="username" placeholder="登录账号" autocomplete="off" required />
        <input
          v-model="password"
          placeholder="密码（至少 10 位）"
          autocomplete="new-password"
          type="password"
          minlength="10"
          required
        />
        <select aria-label="新成员部门" v-model="department">
          <option :value="0">未分配部门</option>
          <option v-for="d in directory" :key="d.id" :value="d.id">{{ d.path }}</option>
        </select>
        <button class="primary" :disabled="busy"><UserPlus />添加成员</button>
      </form>
      <h3>成员管理</h3>
      <div class="table">
        <div v-for="u in data.users" :key="u.id" class="row">
          <Avatar :person="u" />
          <div>
            <b>{{ u.name }}</b> <small>@{{ u.username }}</small
            ><br /><small>{{ deptName(u.department) || '未分配部门' }}</small>
          </div>
          <small :class="{ connected: u.online }">{{
            !u.enabled ? '已停用' : u.online ? '在线' : '离线'
          }}</small>
          <span v-if="u.admin">管理员</span
          ><button v-else @click="toggle(u)">{{ u.enabled ? '停用' : '启用' }}</button>
          <button @click="edit(u)">编辑</button>
        </div>
      </div>
    </template>
    <div v-if="editing" class="shade" @click.self="editing = undefined">
      <form class="panel edit-user" role="dialog" aria-label="编辑成员" @submit.prevent="save">
        <h2>编辑成员</h2>
        <AvatarEdit :person="editing" @changed="avatarChanged" @error="emit('error', $event)" />
        <small>头像更换后立即生效</small>
        <label>姓名<input v-model.trim="editing.name" required maxlength="60" /></label>
        <label
          >登录账号<input v-model.trim="editing.username" required maxlength="40" autocomplete="off"
        /></label>
        <label
          >所属部门<select aria-label="所属部门" v-model="editing.department">
            <option :value="0">未分配部门</option>
            <option v-for="d in directory" :key="d.id" :value="d.id">{{ d.path }}</option>
          </select></label
        >
        <label
          >重置密码<input
            type="password"
            v-model="newPassword"
            autocomplete="new-password"
            placeholder="留空保持原密码，修改后需重新登录"
            minlength="10"
        /></label>
        <label v-if="editing.admin" class="list-option"
          ><input type="checkbox" v-model="editing.listed" />在聊天列表显示管理员</label
        >
        <div class="panel-actions">
          <button type="button" @click="editing = undefined">取消</button
          ><button class="primary" :disabled="busy">保存修改</button>
        </div>
      </form>
    </div>
  </section>
</template>
