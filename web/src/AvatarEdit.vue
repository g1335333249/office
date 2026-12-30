<script setup lang="ts">
import { ref } from 'vue'
import { api, type Person } from './api'
import Avatar from './Avatar.vue'
const props = defineProps<{ person: Person }>()
const emit = defineEmits<{ error: [e: unknown]; changed: [] }>()
const picker = ref<HTMLInputElement>(),
  busy = ref(false)
async function save(file?: File) {
  busy.value = true
  try {
    if (file) {
      if (!/^image\/(png|jpeg|gif|webp)$/.test(file.type) || file.size > 10 * 1024 * 1024)
        throw Error('请选择 10 MiB 以内的图片')
      const bitmap = await createImageBitmap(file)
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 256
      const n = Math.min(bitmap.width, bitmap.height)
      canvas
        .getContext('2d')!
        .drawImage(bitmap, (bitmap.width - n) / 2, (bitmap.height - n) / 2, n, n, 0, 0, 256, 256)
      bitmap.close()
      const blob = await new Promise<Blob>((resolve, reject) =>
        canvas.toBlob((b) => (b ? resolve(b) : reject(Error('头像处理失败'))), 'image/png'),
      )
      await api('avatar/' + props.person.id, blob)
    } else await api('avatar/' + props.person.id + '?reset=1', {})
    emit('changed')
  } catch (e) {
    emit('error', e)
  } finally {
    busy.value = false
  }
}
function pick() {
  const f = picker.value?.files?.[0]
  if (f) void save(f)
  if (picker.value) picker.value.value = ''
}
</script>
<template>
  <div class="avatar-edit">
    <Avatar :person="person" /><input
      ref="picker"
      hidden
      type="file"
      accept="image/jpeg,image/png,image/gif,image/webp"
      @change="pick"
    />
    <button type="button" :disabled="busy" @click="picker?.click()">更换头像</button>
    <button v-if="person.avatar" type="button" :disabled="busy" @click="save()">恢复默认</button>
  </div>
</template>
