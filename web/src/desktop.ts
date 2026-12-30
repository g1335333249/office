// Only the native shell consumes this short-lived title. No names or message bodies leave the view.
import type { Msg } from './api'
const instance = crypto.getRandomValues(new Uint32Array(1))[0] || 1
let total = 0,
  reset = 0
const desktop = Boolean((window as any).__LANCHAT_DESKTOP__)
function setTitle() {
  document.title = (total ? '(' + total + ') ' : '') + '蓝信 · LanChat'
}
export function setUnread(n: number) {
  total = n
  if (!reset) setTitle()
}
export function announce(m: Msg) {
  if (!desktop) return
  const target = m.to < 0 ? m.to : m.from
  document.title = 'LanChat:event:' + instance + ':' + target + ':' + m.id
  clearTimeout(reset)
  reset = window.setTimeout(() => {
    reset = 0
    setTitle()
  }, 250)
}
export function onOpen(fn: (target: number) => void) {
  window.addEventListener('lanchat-open', (e) => {
    const [key, target] = (e as CustomEvent).detail || []
    if (key === instance && Number.isSafeInteger(target) && target) fn(target)
  })
}
