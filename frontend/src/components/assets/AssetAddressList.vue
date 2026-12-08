<script setup lang="ts">
import { computed } from 'vue'
import { assetAddresses } from './assetAddresses'
const props = defineProps<{
  attributes: Record<string, unknown>
  fields: string[]
}>()
const addresses = computed(() =>
  assetAddresses(props.attributes, ...props.fields),
)
</script>
<template>
  <div v-for="address in addresses" :key="address">{{ address }}</div>
  <span v-if="!addresses.length" class="muted">—</span>
</template>
