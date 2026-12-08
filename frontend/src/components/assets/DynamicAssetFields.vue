<script setup lang="ts">
import { computed, reactive } from 'vue'
import {
  FormItem,
  Input,
  InputNumber,
  Select,
  Switch,
  Textarea,
} from 'ant-design-vue'
import { modelFields } from './modelFields'
const props = defineProps<{
  schema: Record<string, unknown>
  modelValue: Record<string, unknown>
}>()
const emit = defineEmits<{
  'update:modelValue': [value: Record<string, unknown>]
}>()
const errors = reactive<Record<string, string>>({})
function stringValue(key: string) {
  const value = props.modelValue[key]
  return typeof value === 'string' ? value : undefined
}
function numberValue(key: string) {
  const value = props.modelValue[key]
  return typeof value === 'number' ? value : undefined
}
const fields = computed(() => modelFields(props.schema))
function set(key: string, value: unknown) {
  const result = { ...props.modelValue }
  if (value === undefined || value === null || value === '') delete result[key]
  else result[key] = value
  emit('update:modelValue', result)
}
function complex(key: string, value: string) {
  try {
    const parsed: unknown = JSON.parse(value)
    set(key, parsed)
    errors[key] = ''
  } catch {
    errors[key] = '请输入有效 JSON'
  }
}
</script>
<template>
  <FormItem
    v-for="field in fields"
    :key="field.key"
    :label="field.title"
    :required="field.required"
    :extra="field.hint"
  >
    <Select
      v-if="field.options.length"
      :value="stringValue(field.key)"
      :options="field.options"
      allow-clear
      @update:value="set(field.key, $event)"
    />
    <Switch
      v-else-if="field.type === 'boolean'"
      :checked="modelValue[field.key] === true"
      @update:checked="set(field.key, $event)"
    />
    <InputNumber
      v-else-if="field.type === 'integer' || field.type === 'number'"
      :value="numberValue(field.key)"
      :min="field.minimum"
      :max="field.maximum"
      :precision="field.type === 'integer' ? 0 : undefined"
      style="width: 100%"
      @update:value="set(field.key, $event)"
    />
    <Textarea
      v-else-if="field.type === 'object' || field.type === 'array'"
      :value="JSON.stringify(modelValue[field.key], null, 2)"
      :rows="3"
      placeholder="JSON 格式"
      @update:value="complex(field.key, $event)"
    />
    <Input
      v-else
      :value="stringValue(field.key)"
      :maxlength="field.maxLength"
      @update:value="set(field.key, $event)"
    />
    <p v-if="errors[field.key]" class="field-error">{{ errors[field.key] }}</p>
  </FormItem>
</template>
