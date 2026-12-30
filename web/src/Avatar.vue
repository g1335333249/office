<script setup lang="ts">
import type { Person } from './api'
defineProps<{ person: Person; presence?: boolean }>()
</script>
<template>
  <span :class="['avatar', 'color' + (person.id % 4)]" :title="person.name">
    <img v-if="person.avatar" :src="'/api/avatar/' + person.id + '?v=' + person.avatar" alt="头像" />
    <template v-else>{{ person.name[0] }}</template>
    <i v-if="presence && person.online" />
  </span>
</template>
