<script setup lang="ts">
import {
  Alert,
  Descriptions,
  DescriptionsItem,
  Modal,
  Spin,
} from 'ant-design-vue'
defineProps<{
  open: boolean
  title: string
  pending: boolean
  error: string
  fields: { label: string; value: string | number }[]
}>()
defineEmits<{ close: [] }>()
</script>
<template>
  <Modal :open="open" :title="title" :footer="null" @cancel="$emit('close')">
    <Spin v-if="pending" />
    <Alert v-else-if="error" :message="error" type="error" show-icon />
    <Descriptions v-else :column="1" bordered>
      <DescriptionsItem
        v-for="field in fields"
        :key="field.label"
        :label="field.label"
        >{{ field.value }}</DescriptionsItem
      >
    </Descriptions>
  </Modal>
</template>
