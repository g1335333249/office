<script setup lang="ts">
import { ref, nextTick, onMounted, onUnmounted } from 'vue'
type Action = [string, () => void]
const items = ref<Action[]>([]),
  panel = ref<HTMLElement>(),
  left = ref(0),
  top = ref(0)
function close() {
  items.value = []
}
function choose(run: () => void) {
  close()
  run()
}
function outside(e: Event) {
  if (!panel.value?.contains(e.target as Node)) close()
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape') close()
}
onMounted(() => {
  window.addEventListener('blur', close)
  window.addEventListener('keydown', escape)
  document.addEventListener('scroll', outside, true)
  document.addEventListener('pointerdown', outside, true)
})
onUnmounted(() => {
  window.removeEventListener('blur', close)
  window.removeEventListener('keydown', escape)
  document.removeEventListener('scroll', outside, true)
  document.removeEventListener('pointerdown', outside, true)
})
defineExpose({
  close,
  async open(e: MouseEvent, list: Action[]) {
    items.value = list
    await nextTick()
    if (!panel.value) return
    left.value = Math.max(6, Math.min(e.clientX, innerWidth - panel.value.offsetWidth - 6))
    top.value = Math.max(6, Math.min(e.clientY, innerHeight - panel.value.offsetHeight - 6))
    panel.value.querySelector('button')?.focus({ preventScroll: true })
  },
})
</script>
<template>
  <div
    v-if="items.length"
    class="chat-menu"
    ref="panel"
    role="menu"
    :style="{ left: left + 'px', top: top + 'px' }"
    @contextmenu.prevent
  >
    <button
      v-for="[label, run] in items"
      :key="label"
      role="menuitem"
      :class="{ danger: label === '撤回' }"
      @click="choose(run)"
    >
      {{ label }}
    </button>
  </div>
</template>
