import { computed, ref } from 'vue'
import { api, installed } from './api'
export type Policy = { version: string; url: string; force: boolean; server: string }
export const appVersion = import.meta.env.VITE_APP_VERSION || '0.5.0'
export const policy = ref<Policy>(),
  checked = ref(!installed),
  promptOpen = ref(false),
  checkError = ref(''),
  checking = ref(false)
function newer(a: string, b: string) {
  const left = a.split('.').map(Number),
    right = b.split('.').map(Number)
  for (let i = 0; i < 3; i++) if (left[i] !== right[i]) return left[i] > right[i]
  return false
}
export const available = computed(
  () => !!installed && !!policy.value?.version && newer(policy.value.version, installed),
)
export const blocked = computed(
  () => !!installed && (!checked.value || !!(policy.value?.force && available.value)),
)
let notified = ''
export async function checkUpdates(manual = false) {
  if (!installed || checking.value) return
  checking.value = true
  checkError.value = ''
  if (manual) promptOpen.value = true
  try {
    const result = await api<Policy>('version')
    // Drop existing sockets and P2P transfers when enforcement starts mid-session.
    if (!blocked.value && result.force && newer(result.version, installed)) {
      location.reload()
      return
    }
    policy.value = result
    checked.value = true
    if (available.value && (manual || notified !== result.version)) {
      promptOpen.value = true
      notified = result.version
    } else if (!available.value && (!manual || notified)) {
      promptOpen.value = false
      notified = ''
    }
  } catch {
    checkError.value = '暂时无法连接版本服务，请检查内网连接后重试。'
  } finally {
    checking.value = false
  }
}
