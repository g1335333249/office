<script setup lang="ts">
import { FileText, Image as ImageIcon, Reply, X } from 'lucide-vue-next'
import type { ReplyPreview } from './api'
defineProps<{ source: ReplyPreview; draft?: boolean; busy?: boolean }>()
const emit = defineEmits<{ cancel: []; locate: [] }>()
</script>
<template>
  <div class="reply-card" :class="{ 'reply-draft': draft }" contenteditable="false">
    <button
      type="button"
      class="reply-source"
      :disabled="!source.id || source.kind === 'recalled'"
      :title="source.id && source.kind !== 'recalled' ? '定位原消息' : ''"
      @click="emit('locate')"
    >
      <span v-if="source.kind === 'recalled'">原消息已撤回</span>
      <template v-else-if="source.id">
        <Reply v-if="draft" class="reply-arrow" />
        <b>{{ source.author }}</b>
        <FileText v-if="source.kind === 'file'" /><ImageIcon v-if="source.kind === 'image'" />
        <span>{{ source.text }}</span>
      </template>
      <span v-else>原消息不可见</span>
    </button>
    <button
      v-if="draft"
      type="button"
      class="cancel-reply"
      title="取消引用"
      aria-label="取消引用"
      :disabled="busy"
      @click="emit('cancel')"
    >
      <X />
    </button>
  </div>
</template>
