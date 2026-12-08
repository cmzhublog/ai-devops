<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { Select } from 'ant-design-vue'
import { getUser, listUsers, type UserRecord } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
const props = defineProps<{
  value: string[]
  multiple?: boolean
  departmentId?: string
  activeOnly?: boolean
  disabled?: boolean
  placeholder?: string
}>()
const emit = defineEmits<{ 'update:value': [value: string[]] }>()
const search = shallowRef('')
const known = shallowRef<UserRecord[]>([])
const { items, pending, error, reload } = useRemoteList<UserRecord>(
  async (signal) =>
    (
      await listUsers(1, signal, search.value, 100, {
        departmentId: props.departmentId,
        activeOnly: props.activeOnly,
      })
    ).items,
)
watch(
  [search, () => props.departmentId, () => props.activeOnly],
  (_, __, cleanup) => {
    const timer = setTimeout(reload, 200)
    cleanup(() => clearTimeout(timer))
  },
  { immediate: true },
)
watch(
  () => props.value,
  async (ids, _, cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    const results = await Promise.all(
      ids
        .slice(0, 20)
        .map((id) => getUser(id, controller.signal).catch(() => null)),
    )
    if (!controller.signal.aborted)
      known.value = results.filter((user): user is UserRecord => user !== null)
  },
  { immediate: true },
)
const options = computed(() => {
  const combined = new Map(
    [...known.value, ...items.value]
      .filter(
        (user) =>
          (!props.departmentId || user.department_id === props.departmentId) &&
          (!props.activeOnly || user.active),
      )
      .map((user) => [
        user.id,
        {
          value: user.id,
          label: `${user.display_name}（${user.username}） · ${user.department_name}${user.active ? '' : ' · 已停用'}`,
        },
      ]),
  )
  for (const id of props.value)
    if (!combined.has(id)) combined.set(id, { value: id, label: id })
  return [...combined.values()]
})
function change(value: unknown) {
  if (typeof value === 'string') emit('update:value', [value])
  else if (Array.isArray(value))
    emit(
      'update:value',
      value.filter((item): item is string => typeof item === 'string'),
    )
  else emit('update:value', [])
}
</script>
<template>
  <Select
    :value="multiple ? value : value[0]"
    :mode="multiple ? 'multiple' : undefined"
    :options="options"
    :loading="pending"
    show-search
    :filter-option="false"
    allow-clear
    :disabled="disabled"
    :placeholder="placeholder ?? '搜索姓名或登录账号'"
    @search="search = $event"
    @change="change"
  />
  <p v-if="error" class="field-error" role="alert">{{ error }}</p>
</template>
