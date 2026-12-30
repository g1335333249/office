<script setup lang="ts">
import { ref, computed } from 'vue'
import { api } from './api'
import { directory, loadDepartments, type Department } from './directory'
import { Building2 } from 'lucide-vue-next'
const emit = defineEmits<{ error: [e: unknown] }>()
const empty = () => ({ id: 0, name: '', parent: 0 })
const draft = ref(empty()),
  busy = ref(false)
const parents = computed(() => directory.value.filter((d) => !d.ids.includes(draft.value.id)))
async function save(del = false) {
  if (del && !confirm('删除空部门“' + draft.value.name + '”？')) return
  busy.value = true
  try {
    await api('admin/department', { ...draft.value, delete: del })
    draft.value = empty()
    await loadDepartments()
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
function edit(d: Department) {
  draft.value = { id: d.id, name: d.name, parent: d.parent }
}
</script>
<template>
  <h3>部门管理</h3>
  <div class="table">
    <form class="dept-form" @submit.prevent="save()">
      <select aria-label="上级部门" v-model="draft.parent">
        <option :value="0">顶级部门</option>
        <option v-for="d in parents" :key="d.id" :value="d.id">{{ d.path }}</option>
      </select>
      <input v-model.trim="draft.name" placeholder="部门名称" required maxlength="60" />
      <button class="primary" :disabled="busy">{{ draft.id ? '保存部门' : '新增部门' }}</button>
      <template v-if="draft.id"
        ><button type="button" @click="draft = empty()">取消</button
        ><button type="button" class="danger" @click="save(true)">删除</button></template
      >
    </form>
    <div class="dept-list">
      <div class="dept-entry" v-for="d in directory" :key="d.id">
        <Building2 /><span class="grow">{{ d.path }}</span>
        <button @click="draft = { id: 0, name: '', parent: d.id }">添加下级</button>
        <button @click="edit(d)">编辑部门</button>
      </div>
    </div>
  </div>
</template>
