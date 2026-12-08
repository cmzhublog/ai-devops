<script setup lang="ts">
defineProps<{ name: string; code: string }>()
</script>
<template>
  <span v-if="name || code" class="asset-cloud-account">
    <span>{{ name || code }}</span>
    <small v-if="name && code" class="muted">{{ code }}</small>
  </span>
  <span v-else class="muted">—</span>
</template>
<style scoped>
.asset-cloud-account {
  display: inline-flex;
  flex-direction: column;
  gap: 3px;
  overflow-wrap: anywhere;
}
</style>
