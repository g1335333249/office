<script setup lang="ts">
import { computed } from 'vue'
import type { Msg } from './api'
const props = defineProps<{ message: Msg }>()
const emit = defineEmits<{ preview: [url: string]; loaded: [] }>()
const parts = computed(() => JSON.parse(props.message.body) as { text?: string; image?: string }[])
function image(i: number) {
  return '/api/image/' + props.message.id + '?part=' + i
}
</script>
<template>
  <div class="bubble mixed">
    <template v-for="(p, i) in parts" :key="i">
      <span v-if="p.text">{{ p.text }}</span>
      <button class="photo" v-else @click="emit('preview', image(i))">
        <img :src="image(i)" alt="聊天图片" @load="emit('loaded')" />
      </button>
    </template>
  </div>
</template>
