import { computed, ref } from 'vue'
import { api } from './api'
export type Department = { id: number; name: string; parent: number }
export const departments = ref<Department[]>([])
export async function loadDepartments() {
  departments.value = await api<Department[]>('departments')
}
export const directory = computed(() => {
  const rows = departments.value
  const byId = new Map(rows.map((d) => [d.id, d]))
  return rows
    .map((d) => {
      const path = [d.name],
        ids = [d.id]
      let parent = byId.get(d.parent)
      while (parent && !ids.includes(parent.id)) {
        ids.unshift(parent.id)
        path.unshift(parent.name)
        parent = byId.get(parent.parent)
      }
      return { ...d, path: path.join(' / '), ids }
    })
    .sort((a, b) => a.path.localeCompare(b.path, 'zh-CN'))
})
export function deptName(id: number) {
  return directory.value.find((d) => d.id === id)?.path || ''
}
