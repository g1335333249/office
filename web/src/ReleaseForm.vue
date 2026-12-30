<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from './api'
import { appVersion, type Policy } from './updates'
const emit = defineEmits<{ error: [e: unknown] }>()
const form = ref<Policy>(),
  saved = ref<Policy>(),
  busy = ref(false)
function display(p: Policy) {
  saved.value = p
  form.value = { ...p }
}
onMounted(async () => {
  try {
    display(await api('version'))
  } catch (e) {
    emit('error', e)
  }
})
async function save(remove = false) {
  if (!form.value) return
  if (remove && !confirm('撤回当前更新并取消强制限制？')) return
  if (
    !remove &&
    form.value.force &&
    !confirm('低于此版本的 Windows 客户端将立即停止聊天。请确认安装包与 .sig 已上传且可访问。')
  )
    return
  busy.value = true
  try {
    display(await api('admin/release', remove ? { version: '', url: '', force: false } : form.value))
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <h3>Windows 客户端更新</h3>
  <form v-if="form" class="table release-form" @submit.prevent="save()">
    <div>
      <b>{{ saved?.version ? '已发布 v' + saved.version : '暂未发布' }}</b>
      <small
        >{{ saved?.force ? ' · 强制更新' : '' }}　服务端 v{{ form.server }}　网页 v{{ appVersion }}</small
      >
    </div>
    <label
      >新版本号<input v-model.trim="form.version" placeholder="例如 0.4.18" required maxlength="20"
    /></label>
    <label
      >更新安装包下载地址<input
        v-model.trim="form.url"
        type="url"
        placeholder="https://jfrog.lan/artifactory/office/蓝信-setup.exe"
        required
    /></label>
    <small
      >填写 JFrog 的安装包直链，同目录需提供在文件名后追加 .sig
      的签名文件。两者均需允许客户端匿名下载。</small
    >
    <label class="list-option"
      ><input type="checkbox" v-model="form.force" />强制更新后才能使用客户端</label
    >
    <div class="panel-actions">
      <button type="button" v-if="saved?.version" :disabled="busy" @click="save(true)">撤回发布</button
      ><button class="primary" :disabled="busy">发布更新</button>
    </div>
  </form>
</template>
