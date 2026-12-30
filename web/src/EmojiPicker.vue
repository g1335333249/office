<script setup lang="ts">
import { ref, nextTick, onMounted, onUnmounted } from 'vue'
const emojis =
  '👍 ❤️ 😂 🎉 👏 🙏 ✅ 👀 🤝 💪 🌹 😍 😊 🤔 😮 😢 😅 😄 🤣 😎 🤗 🥳 😭 😡 👌 💯 🚀 🔥 ☕ 🎂 🌟 💡'.split(
    ' ',
  )
const panel = ref<HTMLElement>(),
  active = ref<string[]>([]),
  shown = ref(false),
  left = ref(0),
  top = ref(0)
let select: (emoji: string) => void
async function open(anchor: HTMLElement, fn: (emoji: string) => void, mine: string[] = []) {
  const box = anchor.getBoundingClientRect()
  active.value = mine
  shown.value = true
  select = fn
  await nextTick()
  const el = panel.value
  if (!el) return
  left.value = Math.max(8, Math.min(innerWidth - el.offsetWidth - 8, box.left - 18))
  top.value = Math.max(
    8,
    box.top > el.offsetHeight + 12
      ? box.top - el.offsetHeight - 6
      : Math.min(box.bottom + 6, innerHeight - el.offsetHeight - 8),
  )
  el.querySelector('button')?.focus({ preventScroll: true })
}
function close() {
  shown.value = false
}
function outside(e: Event) {
  if (shown.value && !panel.value?.contains(e.target as Node)) close()
}
function pick(s: string) {
  close()
  select(s)
}
onMounted(() => {
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('scroll', outside, true)
  window.addEventListener('resize', close)
  window.addEventListener('blur', close)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('scroll', outside, true)
  window.removeEventListener('resize', close)
  window.removeEventListener('blur', close)
})
defineExpose({ open, close })
</script>
<template>
  <Teleport to="body">
    <div
      ref="panel"
      class="emoji-picker"
      role="dialog"
      aria-label="选择表情"
      v-if="shown"
      :style="{ left: left + 'px', top: top + 'px' }"
      @keydown.esc.stop="close"
    >
      <button v-for="e in emojis" :key="e" :aria-pressed="active.includes(e)" @click="pick(e)">
        {{ e }}
      </button>
    </div>
  </Teleport>
</template>
